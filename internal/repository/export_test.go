package repository

import (
	"context"
	"testing"

	"github.com/babarot/gh-infra/internal/manifest"
)

func TestToManifest(t *testing.T) {
	state := &CurrentState{
		Owner:       "myorg",
		Name:        "myrepo",
		Description: "A test repository",
		Visibility:  "public",
		Archived:    false,
		Topics:      []string{"go", "cli"},
	}

	repo := ToManifest(context.Background(), state, nil)

	if repo.APIVersion != manifest.APIVersion {
		t.Errorf("APIVersion = %q, want %q", repo.APIVersion, manifest.APIVersion)
	}
	if repo.Kind != manifest.KindRepository {
		t.Errorf("Kind = %q, want %q", repo.Kind, manifest.KindRepository)
	}

	if repo.Metadata.Name != "myrepo" {
		t.Errorf("Metadata.Name = %q, want myrepo", repo.Metadata.Name)
	}
	if repo.Metadata.Owner != "myorg" {
		t.Errorf("Metadata.Owner = %q, want myorg", repo.Metadata.Owner)
	}

	if repo.Spec.Description == nil || *repo.Spec.Description != "A test repository" {
		t.Errorf("Description = %v, want 'A test repository'", repo.Spec.Description)
	}
	if repo.Spec.Visibility == nil || *repo.Spec.Visibility != "public" {
		t.Errorf("Visibility = %v, want 'public'", repo.Spec.Visibility)
	}
	if repo.Spec.Archived == nil || *repo.Spec.Archived {
		t.Errorf("Archived = %v, want false", repo.Spec.Archived)
	}
	if len(repo.Spec.Topics) != 2 || repo.Spec.Topics[0] != "go" || repo.Spec.Topics[1] != "cli" {
		t.Errorf("Topics = %v, want [go cli]", repo.Spec.Topics)
	}
}
