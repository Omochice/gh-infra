package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/babarot/gh-infra/internal/glab"
	"github.com/babarot/gh-infra/internal/manifest"
	"github.com/babarot/gh-infra/internal/parallel"
)

// Apply executes all changes in the plan result.
// Changes are grouped by repo and applied in parallel across repos.
// Within a single repo, changes are applied sequentially to maintain ordering.
func (p *Processor) Apply(ctx context.Context, changes []Change, repos []*manifest.Repository, reporter ProgressReporter) []ApplyResult {
	if reporter == nil {
		reporter = noopProgressReporter{}
	}
	repoMap := make(map[string]*manifest.Repository)
	for _, r := range repos {
		repoMap[r.Metadata.FullName()] = r
	}

	groups := groupByName(changes)
	if len(groups) == 0 {
		return nil
	}

	allResults := parallel.Map(ctx, groups, parallel.DefaultConcurrency, func(ctx context.Context, _ int, g changeGroup) []ApplyResult {
		fields := make([]string, 0, len(g.changes))
		for _, c := range g.changes {
			fields = append(fields, c.Field)
		}
		reporter.Start(g.name, fields)

		start := time.Now()
		var results []ApplyResult
		for _, c := range g.changes {
			reporter.UpdateStatus(g.name, "applying "+applyStatusTarget(c)+"...")
			result := p.applyChange(ctx, c, repoMap[c.Name])
			results = append(results, result)
		}
		elapsed := time.Since(start)

		var firstErr error
		for _, r := range results {
			if r.Err != nil {
				firstErr = r.Err
				break
			}
		}

		if firstErr != nil {
			reporter.Error(g.name, elapsed, firstErr)
		} else {
			reporter.Done(g.name, elapsed, len(results))
		}
		return results
	})
	reporter.Wait()

	var results []ApplyResult
	for _, r := range allResults {
		results = append(results, r...)
	}
	return results
}

func applyStatusTarget(c Change) string {
	if c.Resource == manifest.ResourceRepository {
		if c.Field == "" {
			return "repository settings"
		}
		return "repository " + c.Field
	}
	if c.Field == "" {
		return strings.ToLower(c.Resource)
	}
	return c.Field
}

type ApplyResult struct {
	Change Change
	Err    error
}

func (p *Processor) applyChange(ctx context.Context, c Change, repo *manifest.Repository) ApplyResult {
	var err error
	switch {
	case c.Resource == manifest.ResourceRepository && c.Type == ChangeCreate && c.Field == "repository":
		err = p.createRepo(ctx, repo)
	case c.Resource == manifest.ResourceRepository:
		err = p.applyRepoSetting(ctx, c, repo)
	default:
		err = fmt.Errorf("unknown resource type: %s", c.Resource)
	}
	return ApplyResult{Change: c, Err: err}
}

func (p *Processor) createRepo(ctx context.Context, repo *manifest.Repository) error {
	owner := repo.Metadata.Owner
	name := repo.Metadata.Name
	fullName := owner + "/" + name

	// GitLab requires the numeric namespace id (not the path) when creating a
	// project, so resolve the owner namespace first.
	namespaceID, err := p.resolveNamespaceID(ctx, owner)
	if err != nil {
		return wrapError(err, fullName, "create")
	}

	args := []string{
		"api", "projects", "--method", "POST",
		"-f", "name=" + name,
		"-f", "path=" + name,
		"-f", fmt.Sprintf("namespace_id=%d", namespaceID),
	}

	visibility := manifest.VisibilityPrivate
	if repo.Spec.Visibility != nil {
		visibility = *repo.Spec.Visibility
	}
	args = append(args, "-f", "visibility="+visibility)

	if repo.Spec.Description != nil {
		args = append(args, "-f", "description="+*repo.Spec.Description)
	}

	if _, err := p.runner.Run(ctx, args...); err != nil {
		return wrapError(err, fullName, "create")
	}

	// Apply settings that the create call does not cover (topics, archived).
	return p.applyAllSettings(ctx, repo)
}

// resolveNamespaceID resolves a GitLab namespace path (user, group, or nested
// subgroup) to its numeric id.
func (p *Processor) resolveNamespaceID(ctx context.Context, owner string) (int, error) {
	out, err := p.runner.Run(ctx, "api", "namespaces/"+strings.ReplaceAll(owner, "/", "%2F"), "--jq", ".id")
	if err != nil {
		return 0, err
	}
	id, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		return 0, fmt.Errorf("parse namespace id for %q: %w", owner, err)
	}
	return id, nil
}

func (p *Processor) applyAllSettings(ctx context.Context, repo *manifest.Repository) error {
	if len(repo.Spec.Topics) > 0 {
		if err := p.applyTopics(ctx, repo); err != nil {
			return err
		}
	}

	if repo.Spec.Archived != nil && *repo.Spec.Archived {
		if err := p.setArchived(ctx, repo.Metadata.Owner, repo.Metadata.Name, true); err != nil {
			return err
		}
	}

	return nil
}

func (p *Processor) applyRepoSetting(ctx context.Context, c Change, repo *manifest.Repository) error {
	owner := repo.Metadata.Owner
	name := repo.Metadata.Name

	switch c.Field {
	case "description":
		return p.putProjectField(ctx, owner, name, "description", fmt.Sprintf("%v", c.NewValue))

	case "homepage":
		return fmt.Errorf("homepage is not supported on GitLab")

	case "visibility":
		return p.putProjectField(ctx, owner, name, "visibility", fmt.Sprintf("%v", c.NewValue))

	case "archived":
		archived, ok := c.NewValue.(bool)
		if !ok {
			return fmt.Errorf("unexpected type for archived: %T", c.NewValue)
		}
		return p.setArchived(ctx, owner, name, archived)

	case "topics":
		return p.applyTopics(ctx, repo)

	default:
		return fmt.Errorf("unknown field: %s", c.Field)
	}
}

// putProjectField updates a single scalar field of a GitLab project via a
// PUT to the projects endpoint.
func (p *Processor) putProjectField(ctx context.Context, owner, name, field, value string) error {
	_, err := p.runner.Run(ctx,
		"api", "projects/"+projectID(owner, name),
		"--method", "PUT",
		"-f", field+"="+value,
	)
	return wrapError(err, owner+"/"+name, field)
}

// setArchived archives or unarchives a GitLab project. Unlike other settings,
// the archived state is toggled through dedicated endpoints rather than a PUT.
func (p *Processor) setArchived(ctx context.Context, owner, name string, archived bool) error {
	action := "archive"
	if !archived {
		action = "unarchive"
	}
	_, err := p.runner.Run(ctx,
		"api", "projects/"+projectID(owner, name)+"/"+action,
		"--method", "POST",
	)
	return wrapError(err, owner+"/"+name, "archived")
}

// applyTopics replaces the full topic list of a GitLab project. GitLab's
// projects PUT performs a full replacement of topics, so the desired list is
// sent as-is (an empty list clears all topics).
func (p *Processor) applyTopics(ctx context.Context, repo *manifest.Repository) error {
	owner := repo.Metadata.Owner
	name := repo.Metadata.Name

	topics := repo.Spec.Topics
	if topics == nil {
		topics = []string{}
	}
	body, err := json.Marshal(map[string]any{"topics": topics})
	if err != nil {
		return err
	}
	_, err = p.runner.RunWithStdin(ctx, body,
		"api", "projects/"+projectID(owner, name),
		"--method", "PUT",
		"--header", "Content-Type: application/json",
		"--input", "-",
	)
	return wrapError(err, owner+"/"+name, "topics")
}

func wrapError(err error, repo, field string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, glab.ErrNotFound) {
		return fmt.Errorf("%s not found", repo)
	}
	if errors.Is(err, glab.ErrForbidden) {
		return fmt.Errorf("no permission to edit %s: check token scopes", repo)
	}
	if errors.Is(err, glab.ErrValidation) {
		return fmt.Errorf("validation failed for %s %s: %w", repo, field, err)
	}
	return fmt.Errorf("update %s %s: %w", repo, field, err)
}
