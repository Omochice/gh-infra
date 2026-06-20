package manifest

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/babarot/gh-infra/internal/glab"
)

const gitlabScheme = "gitlab://"

// SourceResolver resolves file sources (local files, directories, GitLab URLs).
type SourceResolver struct {
	// RunGlab executes a glab CLI command and returns stdout.
	// Set by the caller to avoid importing the glab runner.
	RunGlab func(ctx context.Context, args ...string) ([]byte, error)
}

// NewSourceResolver creates a SourceResolver that delegates glab CLI calls to the given function.
func NewSourceResolver(runGlab func(ctx context.Context, args ...string) ([]byte, error)) *SourceResolver {
	return &SourceResolver{RunGlab: runGlab}
}

// ResolveFiles expands source references in FileSet entries.
func (r *SourceResolver) ResolveFiles(ctx context.Context, files []FileEntry, yamlDir string) ([]FileEntry, error) {
	var resolved []FileEntry
	for _, entry := range files {
		if entry.Source == "" || entry.Content != "" {
			resolved = append(resolved, entry)
			continue
		}

		// Resolve patch file paths to their contents before propagating
		patches, err := resolvePatches(entry.Patches, yamlDir)
		if err != nil {
			return nil, fmt.Errorf("resolve patches for %s: %w", entry.Path, err)
		}

		if strings.HasPrefix(entry.Source, gitlabScheme) {
			entries, err := r.resolveGitLab(ctx, entry.Source, entry.Path)
			if err != nil {
				return nil, fmt.Errorf("resolve %s: %w", entry.Source, err)
			}
			// Preserve metadata from the original entry
			isDir := len(entries) > 1 || strings.HasSuffix(entry.Source, "/")
			for i := range entries {
				entries[i].Vars = entry.Vars
				entries[i].Patches = patches
				entries[i].Reconcile = entry.Reconcile
				if isDir {
					entries[i].DirScope = entry.Path
				}
			}
			resolved = append(resolved, entries...)
		} else {
			entries, err := resolveLocal(entry.Source, entry.Path, yamlDir)
			if err != nil {
				return nil, fmt.Errorf("resolve %s: %w", entry.Source, err)
			}
			// Preserve metadata from the original entry
			isDir := len(entries) > 1 || strings.HasSuffix(entry.Source, "/")
			for i := range entries {
				entries[i].Vars = entry.Vars
				entries[i].Patches = patches
				entries[i].Reconcile = entry.Reconcile
				if isDir {
					entries[i].DirScope = entry.Path
				}
			}
			resolved = append(resolved, entries...)
		}
	}
	// Check for duplicate paths after source expansion
	if err := checkDuplicatePaths(resolved); err != nil {
		return nil, err
	}
	return resolved, nil
}

// checkDuplicatePaths returns an error if any file path appears more than once.
// This catches overlapping source directories (e.g. ".github" and ".github/workflows/").
func checkDuplicatePaths(files []FileEntry) error {
	seen := make(map[string]bool, len(files))
	for _, f := range files {
		if seen[f.Path] {
			return fmt.Errorf("duplicate file path %q (check for overlapping source directories)", f.Path)
		}
		seen[f.Path] = true
	}
	return nil
}

// resolveLocal handles local file and directory sources.
func resolveLocal(source, destPath, yamlDir string) ([]FileEntry, error) {
	srcPath := source
	if !filepath.IsAbs(srcPath) {
		srcPath = filepath.Join(yamlDir, srcPath)
	}
	info, err := os.Stat(srcPath)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return expandDir(srcPath, destPath)
	}
	content, err := os.ReadFile(srcPath)
	if err != nil {
		return nil, err
	}
	return []FileEntry{{Path: destPath, Content: string(content), OriginalSource: srcPath}}, nil
}

// parseGitLabSource parses "gitlab://namespace/project/path@ref" into
// components. The first two path segments form the project (namespace/project);
// everything after is the file or directory path. Nested groups are not
// supported in source references.
func parseGitLabSource(source string) (project, path, ref string, err error) {
	s := strings.TrimPrefix(source, gitlabScheme)

	// Split off @ref if present
	ref = "" // default branch
	if idx := strings.LastIndex(s, "@"); idx != -1 {
		ref = s[idx+1:]
		s = s[:idx]
	}

	parts := strings.SplitN(s, "/", 3)
	if len(parts) < 2 {
		return "", "", "", fmt.Errorf("invalid gitlab source %q (expected gitlab://namespace/project/path)", source)
	}
	project = parts[0] + "/" + parts[1]
	if len(parts) == 3 {
		path = parts[2]
	}
	return project, path, ref, nil
}

// resolveGitLab fetches file(s) from a GitLab project via the repository files
// and tree endpoints.
func (r *SourceResolver) resolveGitLab(ctx context.Context, source, destPath string) ([]FileEntry, error) {
	if r.RunGlab == nil {
		return nil, fmt.Errorf("GitLab source %q requires glab CLI", source)
	}

	project, path, ref, err := parseGitLabSource(source)
	if err != nil {
		return nil, err
	}

	isDir := strings.HasSuffix(path, "/")
	path = strings.TrimSuffix(path, "/")

	// The files and tree endpoints require an explicit ref.
	if ref == "" {
		ref, err = r.defaultBranch(ctx, project)
		if err != nil {
			return nil, fmt.Errorf("resolve default branch for %s: %w", project, err)
		}
	}

	if isDir {
		return r.resolveGitLabDir(ctx, project, path, ref, destPath)
	}
	entry, err := r.fetchGitLabFile(ctx, project, path, ref, destPath)
	if err != nil {
		return nil, err
	}
	return []FileEntry{entry}, nil
}

// defaultBranch returns the project's default branch.
func (r *SourceResolver) defaultBranch(ctx context.Context, project string) (string, error) {
	out, err := r.RunGlab(ctx, "api", "projects/"+glab.EncodePath(project))
	if err != nil {
		return "", err
	}
	var raw struct {
		DefaultBranch string `json:"default_branch"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return "", fmt.Errorf("parse project %s: %w", project, err)
	}
	if raw.DefaultBranch == "" {
		return "", fmt.Errorf("project %s has no default branch", project)
	}
	return raw.DefaultBranch, nil
}

// fetchGitLabFile fetches and decodes a single file from the repository files endpoint.
func (r *SourceResolver) fetchGitLabFile(ctx context.Context, project, path, ref, destPath string) (FileEntry, error) {
	endpoint := fmt.Sprintf("projects/%s/repository/files/%s?ref=%s",
		glab.EncodePath(project), glab.EncodePath(path), url.QueryEscape(ref))
	out, err := r.RunGlab(ctx, "api", endpoint)
	if err != nil {
		return FileEntry{}, fmt.Errorf("fetch %s/%s: %w", project, path, err)
	}
	content, err := decodeGitLabFile(out)
	if err != nil {
		return FileEntry{}, err
	}
	return FileEntry{Path: destPath, Content: content}, nil
}

// decodeGitLabFile parses a single file response from the repository files
// endpoint and returns its decoded content.
func decodeGitLabFile(data []byte) (string, error) {
	var file struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return "", fmt.Errorf("parse file response: %w", err)
	}
	content := file.Content
	if file.Encoding == "base64" {
		decoded, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(content, "\n", ""))
		if err != nil {
			return "", fmt.Errorf("decode base64: %w", err)
		}
		content = string(decoded)
	}
	return content, nil
}

// resolveGitLabDir lists a directory recursively via the tree endpoint and
// fetches each file. The tree endpoint returns every nested blob in a flat
// list, so no client-side recursion is needed; results are paginated manually
// because `glab api --paginate` concatenates pages into invalid JSON.
func (r *SourceResolver) resolveGitLabDir(ctx context.Context, project, dirPath, ref, destPrefix string) ([]FileEntry, error) {
	var blobs []string
	for page := 1; ; page++ {
		endpoint := fmt.Sprintf("projects/%s/repository/tree?path=%s&ref=%s&recursive=true&per_page=100&page=%d",
			glab.EncodePath(project), url.QueryEscape(dirPath), url.QueryEscape(ref), page)
		out, err := r.RunGlab(ctx, "api", endpoint)
		if err != nil {
			return nil, fmt.Errorf("list %s/%s: %w", project, dirPath, err)
		}

		var items []struct {
			Path string `json:"path"`
			Type string `json:"type"` // "blob" or "tree"
		}
		if err := json.Unmarshal(out, &items); err != nil {
			return nil, fmt.Errorf("parse directory response: %w", err)
		}
		for _, item := range items {
			if item.Type == "blob" {
				blobs = append(blobs, item.Path)
			}
		}
		if len(items) < 100 {
			break
		}
	}

	var entries []FileEntry
	for _, blob := range blobs {
		rel, _ := filepath.Rel(dirPath, blob)
		destPath := filepath.ToSlash(filepath.Join(destPrefix, rel))
		entry, err := r.fetchGitLabFile(ctx, project, blob, ref, destPath)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// resolvePatches resolves patch entries: file paths are read from disk,
// inline strings (containing newlines) are kept as-is.
func resolvePatches(patches []string, yamlDir string) ([]string, error) {
	if len(patches) == 0 {
		return nil, nil
	}
	resolved := make([]string, 0, len(patches))
	for i, p := range patches {
		if strings.ContainsRune(p, '\n') {
			// Inline patch content
			resolved = append(resolved, p)
			continue
		}
		// File path — resolve relative to YAML directory
		patchPath := p
		if !filepath.IsAbs(patchPath) {
			patchPath = filepath.Join(yamlDir, patchPath)
		}
		content, err := os.ReadFile(patchPath)
		if err != nil {
			return nil, fmt.Errorf("patches[%d]: %w", i, err)
		}
		resolved = append(resolved, string(content))
	}
	return resolved, nil
}
