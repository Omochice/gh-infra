package repository

import (
	"testing"

	"github.com/babarot/gh-infra/internal/manifest"
)

func diffRepo(spec manifest.RepositorySpec) *manifest.Repository {
	return &manifest.Repository{
		Metadata: manifest.RepositoryMetadata{Owner: "o", Name: "r"},
		Spec:     spec,
	}
}

func TestDiff_NewRepository(t *testing.T) {
	desired := diffRepo(manifest.RepositorySpec{})
	current := &CurrentState{Owner: "o", Name: "r", IsNew: true}

	changes := Diff(desired, current)
	if len(changes) != 1 {
		t.Fatalf("expected 1 change, got %d", len(changes))
	}
	if changes[0].Type != ChangeCreate || changes[0].Field != "repository" {
		t.Errorf("expected create repository change, got %+v", changes[0])
	}
}

func TestDiff_BasicSettings(t *testing.T) {
	desired := diffRepo(manifest.RepositorySpec{
		Description: manifest.Ptr("new desc"),
		Visibility:  manifest.Ptr("public"),
		Archived:    manifest.Ptr(true),
		Topics:      []string{"a", "b"},
	})
	current := &CurrentState{
		Owner: "o", Name: "r",
		Description: "old desc",
		Visibility:  "private",
		Archived:    false,
		Topics:      []string{"a"},
	}

	changes := Diff(desired, current)

	got := map[string]bool{}
	for _, c := range changes {
		if c.Type != ChangeUpdate {
			t.Errorf("expected update, got %v for %s", c.Type, c.Field)
		}
		got[c.Field] = true
	}
	for _, field := range []string{"description", "visibility", "archived", "topics"} {
		if !got[field] {
			t.Errorf("expected a change for %q", field)
		}
	}
	if len(changes) != 4 {
		t.Errorf("expected 4 changes, got %d: %+v", len(changes), changes)
	}
}

func TestDiff_NoChanges(t *testing.T) {
	desired := diffRepo(manifest.RepositorySpec{
		Description: manifest.Ptr("same"),
		Visibility:  manifest.Ptr("private"),
		Archived:    manifest.Ptr(false),
		Topics:      []string{"a", "b"},
	})
	current := &CurrentState{
		Owner: "o", Name: "r",
		Description: "same",
		Visibility:  "private",
		Archived:    false,
		Topics:      []string{"b", "a"}, // order-insensitive
	}

	if changes := Diff(desired, current); len(changes) != 0 {
		t.Errorf("expected no changes, got %+v", changes)
	}
}

func TestDiff_OmittedFieldsIgnored(t *testing.T) {
	// A spec that sets nothing must produce no changes against any current state.
	desired := diffRepo(manifest.RepositorySpec{})
	current := &CurrentState{
		Owner: "o", Name: "r",
		Description: "anything",
		Visibility:  "public",
		Archived:    true,
		Topics:      []string{"x"},
	}

	if changes := Diff(desired, current); len(changes) != 0 {
		t.Errorf("expected no changes for an empty spec, got %+v", changes)
	}
}
