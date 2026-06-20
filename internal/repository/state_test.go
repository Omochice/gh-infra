package repository

import (
	"context"
	"testing"

	"github.com/babarot/gh-infra/internal/glab"
)

func TestNewProcessor(t *testing.T) {
	mock := &glab.MockRunner{}
	p := NewProcessor(mock, nil)
	if p == nil {
		t.Fatal("expected non-nil Processor")
		return
	}
	if p.runner != mock {
		t.Error("expected runner to be the mock")
	}
}

func TestProjectID(t *testing.T) {
	tests := []struct {
		owner string
		name  string
		want  string
	}{
		{"myorg", "myrepo", "myorg%2Fmyrepo"},
		{"group/subgroup", "proj", "group%2Fsubgroup%2Fproj"},
	}
	for _, tt := range tests {
		if got := projectID(tt.owner, tt.name); got != tt.want {
			t.Errorf("projectID(%q, %q) = %q, want %q", tt.owner, tt.name, got, tt.want)
		}
	}
}

func TestFetchRepository(t *testing.T) {
	mock := &glab.MockRunner{
		Responses: map[string][]byte{
			"api projects/myorg%2Fmyrepo": []byte(`{
				"description": "A test repo",
				"visibility": "public",
				"archived": false,
				"topics": ["go", "cli"]
			}`),
		},
	}

	p := NewProcessor(mock, nil)
	state, err := p.FetchRepository(context.Background(), "myorg", "myrepo", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if state.Owner != "myorg" {
		t.Errorf("Owner = %q, want myorg", state.Owner)
	}
	if state.Name != "myrepo" {
		t.Errorf("Name = %q, want myrepo", state.Name)
	}
	if state.IsNew {
		t.Error("expected IsNew = false for an existing project")
	}
	if state.Description != "A test repo" {
		t.Errorf("Description = %q, want 'A test repo'", state.Description)
	}
	if state.Visibility != "public" {
		t.Errorf("Visibility = %q, want 'public'", state.Visibility)
	}
	if state.Archived {
		t.Error("expected Archived = false")
	}
	if len(state.Topics) != 2 || state.Topics[0] != "go" || state.Topics[1] != "cli" {
		t.Errorf("Topics = %v, want [go cli]", state.Topics)
	}
}

func TestFetchRepository_NotFound(t *testing.T) {
	mock := &glab.MockRunner{
		Errors: map[string]error{
			"api projects/myorg%2Fmissing": glab.ErrNotFound,
		},
	}

	p := NewProcessor(mock, nil)
	state, err := p.FetchRepository(context.Background(), "myorg", "missing", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !state.IsNew {
		t.Error("expected IsNew = true for a missing project")
	}
}
