package fileset

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/babarot/gh-infra/internal/glab"
	"github.com/babarot/gh-infra/internal/manifest"
	"github.com/babarot/gh-infra/internal/parallel"
)

// Processor handles FileSet plan and apply operations.
type Processor struct {
	runner glab.Runner
	writer ProgressWriter
}

func NewProcessor(runner glab.Runner, writer ProgressWriter) *Processor {
	if writer == nil {
		writer = noopProgressWriter{}
	}
	return &Processor{runner: runner, writer: writer}
}

// planUnit represents one (fileSet, repository) pair to process.
type planUnit struct {
	fileSetName string
	target      manifest.FileSetRepository
	files       []manifest.FileEntry
	owner       string
	via         string
}

// fullName returns the full "owner/repo" name for this unit's target.
func (u planUnit) fullName() string {
	return u.owner + "/" + u.target.Name
}

// PlanTargetRepoNames returns the list of repo full names for all FileSet targets.
// If filterRepo is non-empty, only targets matching that repo are included.
func PlanTargetRepoNames(fileSets []*manifest.FileSet, filterRepo string) []string {
	var names []string
	for _, fs := range fileSets {
		for _, target := range fs.Spec.Repositories {
			fullName := fs.Metadata.Owner + "/" + target.Name
			if filterRepo != "" && fullName != filterRepo {
				continue
			}
			names = append(names, fullName)
		}
	}
	return names
}

// Plan computes changes for all FileSets concurrently.
// If filterRepo is non-empty, only targets matching that repo are processed.
func (p *Processor) Plan(ctx context.Context, fileSets []*manifest.FileSet, filterRepo string, tracker RefreshTracker) ([]Change, error) {
	if tracker == nil {
		tracker = noopRefreshTracker{}
	}
	// Build work units (order-preserving index).
	var units []planUnit
	for _, fs := range fileSets {
		for _, target := range fs.Spec.Repositories {
			fullName := fs.Metadata.Owner + "/" + target.Name
			if filterRepo != "" && fullName != filterRepo {
				continue
			}
			files := ResolveFiles(fs, target)
			units = append(units, planUnit{
				fileSetName: fs.Identity(),
				target:      target,
				files:       files,
				owner:       fs.Metadata.Owner,
				via:         fs.Spec.Via,
			})
		}
	}

	// Process each unit concurrently; collect results in order.
	type unitResult struct {
		changes []Change
		err     error
	}
	results := parallel.Map(ctx, units, 0, func(ctx context.Context, i int, u planUnit) unitResult {
		fullName := u.fullName()
		updateStatus := func(s string) {
			tracker.UpdateStatus(fullName, s)
		}
		// Resolve the default branch once per repo; all file lookups for this
		// unit read from it. An empty repo has no branch to read, so every
		// planned file becomes a create.
		ref, empty, _ := p.repoState(ctx, fullName)
		if empty {
			ref = ""
		}
		var out []Change
		for _, file := range u.files {
			updateStatus("fetching file " + file.Path + "...")
			// Template rendering (deep copy vars to avoid data races)
			needsTemplate := HasTemplate(file.Content, file.Vars) || HasTemplate(file.Path, nil)
			if needsTemplate {
				varsCopy := copyVars(file.Vars)
				// Render path
				if HasTemplate(file.Path, nil) {
					renderedPath, err := RenderTemplate(file.Path, fullName, varsCopy)
					if err != nil {
						tracker.Error(fullName, err)
						return unitResult{err: fmt.Errorf("template path %s for %s: %w", file.Path, fullName, err)}
					}
					file.Path = renderedPath
				}
				// Render content
				rendered, err := RenderTemplate(file.Content, fullName, varsCopy)
				if err != nil {
					tracker.Error(fullName, err)
					return unitResult{err: fmt.Errorf("template %s for %s: %w", file.Path, fullName, err)}
				}
				file.Content = rendered
			}
			// Apply unified diff patches (after template rendering)
			if len(file.Patches) > 0 {
				patched, err := ApplyPatches(EnsureTrailingNewline(file.Content), file.Patches)
				if err != nil {
					tracker.Error(fullName, err)
					return unitResult{err: fmt.Errorf("patch %s for %s: %w", file.Path, fullName, err)}
				}
				file.Content = patched
			}
			// create_only: create if missing, skip entirely if exists
			if file.Reconcile == manifest.ReconcileCreateOnly {
				change := p.planCreateOnly(ctx, u.fileSetName, fullName, file, ref)
				out = append(out, change)
				continue
			}
			change := p.planFile(ctx, u.fileSetName, fullName, file, ref)
			out = append(out, change)
		}
		// Authoritative mode: detect orphaned files in target repo
		allPlannedPaths := make(map[string]bool)
		for _, change := range out {
			allPlannedPaths[change.Path] = true
		}
		authoritativeDirs := make(map[string]bool)
		for _, file := range u.files {
			if file.Reconcile == manifest.ReconcileAuthoritative && file.DirScope != "" {
				authoritativeDirs[file.DirScope] = true
			}
		}
		for dirScope := range authoritativeDirs {
			updateStatus("scanning " + dirScope + "...")
			repoFiles, err := p.fetchDirectoryContents(ctx, fullName, dirScope, ref)
			if err != nil {
				// Directory doesn't exist in repo yet — nothing to delete
				continue
			}
			for _, repoFile := range repoFiles {
				if !allPlannedPaths[repoFile] {
					out = append(out, Change{
						Type:      ChangeDelete,
						Target:    fullName,
						Path:      repoFile,
						FileSetID: u.fileSetName,
					})
				}
			}
		}

		// Tag all changes with the commit strategy for display
		for i := range out {
			out[i].Via = u.via
		}

		tracker.Done(fullName)
		return unitResult{changes: out}
	})

	// If canceled, return immediately without surfacing errors.
	if ctx.Err() != nil {
		return nil, nil
	}

	// Flatten in original order; return first error.
	var changes []Change
	for _, r := range results {
		if r.err != nil {
			return nil, r.err
		}
		changes = append(changes, r.changes...)
	}
	return changes, nil
}

// planCreateOnly handles reconcile: create_only — create if missing, NoOp if exists.
func (p *Processor) planCreateOnly(ctx context.Context, fileSetName, repo string, file manifest.FileEntry, ref string) Change {
	current, err := p.fetchFileContent(ctx, repo, file.Path, ref)
	if err != nil || !current.Exists {
		return Change{
			FileSetID: fileSetName,
			Target:    repo,
			Path:      file.Path,
			Type:      ChangeCreate,
			Desired:   file.Content,
		}
	}
	return Change{
		FileSetID: fileSetName,
		Target:    repo,
		Path:      file.Path,
		Type:      ChangeNoOp,
	}
}

func (p *Processor) planFile(ctx context.Context, fileSetName, repo string, file manifest.FileEntry, ref string) Change {
	current, err := p.fetchFileContent(ctx, repo, file.Path, ref)
	if err != nil || !current.Exists {
		return Change{
			FileSetID: fileSetName,
			Target:    repo,
			Path:      file.Path,
			Type:      ChangeCreate,
			Desired:   file.Content,
		}
	}

	// Normalize for comparison (trim trailing newlines)
	currentContent := strings.TrimRight(current.Content, "\n")
	desiredContent := strings.TrimRight(file.Content, "\n")

	if currentContent == desiredContent {
		return Change{
			FileSetID: fileSetName,
			Target:    repo,
			Path:      file.Path,
			Type:      ChangeNoOp,
		}
	}

	// Content differs — update
	return Change{
		FileSetID: fileSetName,
		Target:    repo,
		Path:      file.Path,
		Type:      ChangeUpdate,
		Current:   current.Content,
		Desired:   file.Content,
		SHA:       current.SHA,
	}
}

func (p *Processor) fetchFileContent(ctx context.Context, repo, path, ref string) (*State, error) {
	if ref == "" {
		return &State{Path: path, Exists: false}, nil
	}

	endpoint := fmt.Sprintf("projects/%s/repository/files/%s?ref=%s",
		glab.EncodePath(repo), glab.EncodePath(path), url.QueryEscape(ref))
	out, err := p.runner.Run(ctx, "api", endpoint)
	if err != nil {
		if errors.Is(err, glab.ErrNotFound) {
			return &State{Path: path, Exists: false}, nil
		}
		return &State{Path: path, Exists: false}, err
	}

	var raw struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
		BlobID   string `json:"blob_id"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return &State{Path: path, Exists: false}, err
	}

	content := raw.Content
	if raw.Encoding == "base64" {
		decoded, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(content, "\n", ""))
		if err != nil {
			return nil, fmt.Errorf("decode base64 for %s: %w", path, err)
		}
		content = string(decoded)
	}

	return &State{
		Path:    path,
		Content: content,
		SHA:     raw.BlobID,
		Exists:  true,
	}, nil
}

// fetchDirectoryContents returns all file paths under a directory in a repo.
// The GitLab tree endpoint with recursive=true returns every nested blob in a
// flat list, so no client-side recursion is needed; results are paginated
// manually because `glab api --paginate` concatenates pages into invalid JSON.
func (p *Processor) fetchDirectoryContents(ctx context.Context, repo, dirPath, ref string) ([]string, error) {
	if ref == "" {
		return nil, nil
	}

	var files []string
	for page := 1; ; page++ {
		endpoint := fmt.Sprintf("projects/%s/repository/tree?path=%s&ref=%s&recursive=true&per_page=100&page=%d",
			glab.EncodePath(repo), url.QueryEscape(dirPath), url.QueryEscape(ref), page)
		out, err := p.runner.Run(ctx, "api", endpoint)
		if err != nil {
			return nil, err
		}

		var items []struct {
			Path string `json:"path"`
			Type string `json:"type"` // "blob" or "tree"
		}
		if err := json.Unmarshal(out, &items); err != nil {
			return nil, err
		}
		for _, item := range items {
			if item.Type == "blob" {
				files = append(files, item.Path)
			}
		}
		if len(items) < 100 {
			break
		}
	}
	return files, nil
}
