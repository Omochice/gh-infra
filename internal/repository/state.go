package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/babarot/gh-infra/internal/glab"
	"github.com/babarot/gh-infra/internal/manifest"
)

// Processor handles repository plan and apply operations.
type Processor struct {
	runner   glab.Runner
	resolver *manifest.Resolver
}

func NewProcessor(runner glab.Runner, resolver *manifest.Resolver) *Processor {
	return &Processor{runner: runner, resolver: resolver}
}

// projectID returns the URL-encoded GitLab project identifier (the
// namespace/path pair with "/" percent-encoded), suitable for embedding in a
// `glab api projects/:id` endpoint. GitLab groups may be nested, so owner can
// itself contain slashes.
func projectID(owner, name string) string {
	return strings.ReplaceAll(owner+"/"+name, "/", "%2F")
}

// FetchRepository fetches the current state of a single GitLab project.
// If the project does not exist (404), it returns an empty CurrentState with
// IsNew=true. The optional onStatus callback is invoked with a human-readable
// label before the fetch.
func (p *Processor) FetchRepository(ctx context.Context, owner, name string, onStatus func(string)) (*CurrentState, error) {
	if onStatus != nil {
		onStatus("fetching settings...")
	}

	repo, err := p.fetchRepoSettings(ctx, owner, name)
	if err != nil {
		if errors.Is(err, glab.ErrNotFound) {
			return &CurrentState{Owner: owner, Name: name, IsNew: true}, nil
		}
		return nil, err
	}
	return repo, nil
}

// fetchRepoSettings fetches the basic settings of a GitLab project via the
// projects REST endpoint.
func (p *Processor) fetchRepoSettings(ctx context.Context, owner, name string) (*CurrentState, error) {
	out, err := p.runner.Run(ctx, "api", "projects/"+projectID(owner, name))
	if err != nil {
		if errors.Is(err, glab.ErrNotFound) {
			return nil, glab.ErrNotFound
		}
		return nil, fmt.Errorf("fetch project %s/%s: %w", owner, name, err)
	}

	var raw struct {
		Description string   `json:"description"`
		Visibility  string   `json:"visibility"`
		Topics      []string `json:"topics"`
		Archived    bool     `json:"archived"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, fmt.Errorf("parse project for %s/%s: %w", owner, name, err)
	}

	return &CurrentState{
		Owner:       owner,
		Name:        name,
		Description: raw.Description,
		Archived:    raw.Archived,
		Visibility:  raw.Visibility,
		Topics:      raw.Topics,
	}, nil
}
