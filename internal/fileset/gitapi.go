package fileset

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/babarot/gh-infra/internal/glab"
	"github.com/babarot/gh-infra/internal/manifest"
)

// applyToRepo commits all file changes to a GitLab project in a single atomic
// commit via the Commits API. For via=pull_request it commits onto a dedicated
// source branch (freshly branched from the default branch) and opens a merge
// request. Returns (mrURL, error); mrURL is non-empty only for the
// pull_request strategy.
func (p *Processor) applyToRepo(ctx context.Context, repo string, changes []Change, opts ApplyOptions, statusFn func(string)) (string, error) {
	defaultBranch, empty, err := p.repoState(ctx, repo)
	if err != nil {
		return "", fmt.Errorf("get project state: %w", err)
	}

	message := resolveCommitMessage(opts)

	// An empty project has no base branch for a merge request; the first commit
	// creates the default branch directly. GitLab still reports a default branch
	// name (e.g. "main") for empty projects, so detect emptiness explicitly.
	if empty {
		target := defaultBranch
		if target == "" {
			target = "main"
		}
		statusFn("committing changes...")
		return "", p.commitFiles(ctx, repo, target, "", message, changes)
	}

	if opts.Via == manifest.ViaPullRequest {
		sourceBranch := opts.Branch
		if sourceBranch == "" {
			sourceBranch = fmt.Sprintf("gh-infra/sync-%s", sanitizeBranchName(opts.FileSetID))
		}

		// The change set was planned against the default branch, so the source
		// branch must start from it. Reset a leftover branch from a previous
		// run to keep the create/update actions consistent (GitLab rejects a
		// "create" action for a file that already exists on the branch).
		if p.branchExists(ctx, repo, sourceBranch) {
			if err := p.deleteBranch(ctx, repo, sourceBranch); err != nil {
				return "", fmt.Errorf("reset source branch %s: %w", sourceBranch, err)
			}
		}

		statusFn("committing changes...")
		if err := p.commitFiles(ctx, repo, sourceBranch, defaultBranch, message, changes); err != nil {
			return "", err
		}

		statusFn("creating merge request...")
		return p.createMergeRequest(ctx, repo, defaultBranch, sourceBranch, opts)
	}

	statusFn("committing changes...")
	return "", p.commitFiles(ctx, repo, defaultBranch, "", message, changes)
}

// commitFiles creates a single commit containing all file changes via the
// GitLab Commits API. When startBranch is non-empty the target branch is
// created from it as part of the commit.
func (p *Processor) commitFiles(ctx context.Context, repo, branch, startBranch, message string, changes []Change) error {
	type commitAction struct {
		Action   string `json:"action"`
		FilePath string `json:"file_path"`
		Content  string `json:"content,omitempty"`
		Encoding string `json:"encoding,omitempty"`
	}

	actions := make([]commitAction, 0, len(changes))
	for _, c := range changes {
		switch c.Type {
		case ChangeDelete:
			actions = append(actions, commitAction{Action: "delete", FilePath: c.Path})
		case ChangeCreate:
			actions = append(actions, commitAction{
				Action:   "create",
				FilePath: c.Path,
				Content:  base64.StdEncoding.EncodeToString([]byte(c.Desired)),
				Encoding: "base64",
			})
		default:
			actions = append(actions, commitAction{
				Action:   "update",
				FilePath: c.Path,
				Content:  base64.StdEncoding.EncodeToString([]byte(c.Desired)),
				Encoding: "base64",
			})
		}
	}

	body := map[string]any{
		"branch":         branch,
		"commit_message": message,
		"actions":        actions,
	}
	if startBranch != "" {
		body["start_branch"] = startBranch
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}

	endpoint := fmt.Sprintf("projects/%s/repository/commits", glab.EncodePath(repo))
	if _, err := p.runner.RunWithStdin(ctx, payload, "api", endpoint, "--method", "POST", "--input", "-"); err != nil {
		return fmt.Errorf("commit to %s: %w", repo, err)
	}
	return nil
}

// createMergeRequest opens a merge request from sourceBranch into targetBranch,
// returning its web URL. If a merge request already exists for the source
// branch, its URL is returned instead.
func (p *Processor) createMergeRequest(ctx context.Context, repo, targetBranch, sourceBranch string, opts ApplyOptions) (string, error) {
	title := opts.PRTitle
	if title == "" {
		title = resolveCommitMessage(opts)
	}
	description := opts.PRBody
	if description == "" {
		description = fmt.Sprintf("Automated file sync by gh-infra FileSet `%s`.", opts.FileSetID)
	}

	payload, err := json.Marshal(map[string]string{
		"source_branch": sourceBranch,
		"target_branch": targetBranch,
		"title":         title,
		"description":   description,
	})
	if err != nil {
		return "", err
	}

	endpoint := fmt.Sprintf("projects/%s/merge_requests", glab.EncodePath(repo))
	out, err := p.runner.RunWithStdin(ctx, payload, "api", endpoint, "--method", "POST", "--input", "-")
	if err != nil {
		if existing := p.findOpenMergeRequest(ctx, repo, sourceBranch); existing != "" {
			return existing, nil
		}
		return "", err
	}

	var resp struct {
		WebURL string `json:"web_url"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		return "", fmt.Errorf("parse merge request response: %w", err)
	}
	return resp.WebURL, nil
}

// findOpenMergeRequest returns the web URL of an open merge request for the
// given source branch, or "" if none exists.
func (p *Processor) findOpenMergeRequest(ctx context.Context, repo, sourceBranch string) string {
	endpoint := fmt.Sprintf("projects/%s/merge_requests?source_branch=%s&state=opened",
		glab.EncodePath(repo), url.QueryEscape(sourceBranch))
	out, err := p.runner.Run(ctx, "api", endpoint)
	if err != nil {
		return ""
	}
	var mrs []struct {
		WebURL string `json:"web_url"`
	}
	if err := json.Unmarshal(out, &mrs); err != nil || len(mrs) == 0 {
		return ""
	}
	return mrs[0].WebURL
}

// repoState returns the project's default branch and whether the repository is
// empty (has no commits yet). GitLab reports a default branch name even for
// empty projects, so emptiness is taken from the dedicated empty_repo flag.
func (p *Processor) repoState(ctx context.Context, repo string) (defaultBranch string, empty bool, err error) {
	out, err := p.runner.Run(ctx, "api", "projects/"+glab.EncodePath(repo))
	if err != nil {
		return "", false, err
	}
	var raw struct {
		DefaultBranch string `json:"default_branch"`
		EmptyRepo     bool   `json:"empty_repo"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return "", false, fmt.Errorf("parse project %s: %w", repo, err)
	}
	return raw.DefaultBranch, raw.EmptyRepo, nil
}

// branchExists reports whether the given branch exists in the project.
func (p *Processor) branchExists(ctx context.Context, repo, branch string) bool {
	_, err := p.runner.Run(ctx, "api",
		fmt.Sprintf("projects/%s/repository/branches/%s", glab.EncodePath(repo), glab.EncodePath(branch)))
	return err == nil
}

// deleteBranch removes a branch from the project.
func (p *Processor) deleteBranch(ctx context.Context, repo, branch string) error {
	_, err := p.runner.Run(ctx, "api",
		fmt.Sprintf("projects/%s/repository/branches/%s", glab.EncodePath(repo), glab.EncodePath(branch)),
		"--method", "DELETE")
	return err
}

// sanitizeBranchName converts an identity string into a valid Git branch name component.
func sanitizeBranchName(s string) string {
	s = strings.ReplaceAll(s, "/", "-")
	s = strings.ReplaceAll(s, " ", "-")
	s = strings.ReplaceAll(s, "..", "")
	s = strings.Map(func(r rune) rune {
		switch r {
		case '~', '^', ':', '?', '*', '[', '\\':
			return -1
		}
		return r
	}, s)
	s = strings.Trim(s, "-.")
	return s
}
