package repository

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/babarot/gh-infra/internal/glab"
	"github.com/babarot/gh-infra/internal/manifest"
	"github.com/babarot/gh-infra/internal/ui"
)

func newTestRepo(owner, name string) *manifest.Repository {
	return &manifest.Repository{
		Metadata: manifest.RepositoryMetadata{
			Owner: owner,
			Name:  name,
		},
	}
}

func repoChange(field string, newValue any) Change {
	return Change{
		Type:     ChangeUpdate,
		Resource: manifest.ResourceRepository,
		Name:     "myorg/myrepo",
		Field:    field,
		NewValue: newValue,
	}
}

func applyOne(t *testing.T, mock *glab.MockRunner, repo *manifest.Repository, c Change) ApplyResult {
	t.Helper()
	proc := NewProcessor(mock)
	results := proc.Apply(context.Background(), []Change{c}, []*manifest.Repository{repo}, ui.NoopReporter{})
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	return results[0]
}

func TestApplyDescription(t *testing.T) {
	mock := &glab.MockRunner{}
	res := applyOne(t, mock, newTestRepo("myorg", "myrepo"), repoChange("description", "new desc"))
	if res.Err != nil {
		t.Fatalf("unexpected error: %v", res.Err)
	}
	want := []string{"api", "projects/myorg%2Fmyrepo", "--method", "PUT", "-f", "description=new desc"}
	if strings.Join(mock.Called[0], " ") != strings.Join(want, " ") {
		t.Errorf("args: got %v, want %v", mock.Called[0], want)
	}
}

func TestApplyVisibility(t *testing.T) {
	mock := &glab.MockRunner{}
	res := applyOne(t, mock, newTestRepo("myorg", "myrepo"), repoChange("visibility", "private"))
	if res.Err != nil {
		t.Fatalf("unexpected error: %v", res.Err)
	}
	want := []string{"api", "projects/myorg%2Fmyrepo", "--method", "PUT", "-f", "visibility=private"}
	if strings.Join(mock.Called[0], " ") != strings.Join(want, " ") {
		t.Errorf("args: got %v, want %v", mock.Called[0], want)
	}
}

func TestApplyArchived(t *testing.T) {
	for _, tt := range []struct {
		archived bool
		action   string
	}{{true, "archive"}, {false, "unarchive"}} {
		mock := &glab.MockRunner{}
		res := applyOne(t, mock, newTestRepo("myorg", "myrepo"), repoChange("archived", tt.archived))
		if res.Err != nil {
			t.Fatalf("unexpected error: %v", res.Err)
		}
		want := []string{"api", "projects/myorg%2Fmyrepo/" + tt.action, "--method", "POST"}
		if strings.Join(mock.Called[0], " ") != strings.Join(want, " ") {
			t.Errorf("archived=%v args: got %v, want %v", tt.archived, mock.Called[0], want)
		}
	}
}

func TestApplyTopics(t *testing.T) {
	mock := &glab.MockRunner{}
	repo := newTestRepo("myorg", "myrepo")
	repo.Spec.Topics = []string{"keep", "new"}

	res := applyOne(t, mock, repo, repoChange("topics", nil))
	if res.Err != nil {
		t.Fatalf("unexpected error: %v", res.Err)
	}
	want := []string{"api", "projects/myorg%2Fmyrepo", "--method", "PUT", "--header", "Content-Type: application/json", "--input", "-"}
	if strings.Join(mock.Called[0], " ") != strings.Join(want, " ") {
		t.Errorf("args: got %v, want %v", mock.Called[0], want)
	}
	body := string(mock.CalledStdin[0])
	if !strings.Contains(body, `"keep"`) || !strings.Contains(body, `"new"`) {
		t.Errorf("topics body = %q, want both keep and new", body)
	}
}

func TestApplyHomepageUnsupported(t *testing.T) {
	mock := &glab.MockRunner{}
	res := applyOne(t, mock, newTestRepo("myorg", "myrepo"), repoChange("homepage", "https://example.com"))
	if res.Err == nil {
		t.Fatal("expected error for unsupported homepage field, got nil")
	}
}

func TestApplyCreate(t *testing.T) {
	mock := &glab.MockRunner{
		Responses: map[string][]byte{
			"api namespaces/myorg --jq .id": []byte("42\n"),
		},
	}
	repo := newTestRepo("myorg", "myrepo")
	repo.Spec.Visibility = manifest.Ptr("public")
	repo.Spec.Description = manifest.Ptr("created repo")

	create := Change{
		Type:     ChangeCreate,
		Resource: manifest.ResourceRepository,
		Name:     "myorg/myrepo",
		Field:    "repository",
		NewValue: "myorg/myrepo",
	}
	res := applyOne(t, mock, repo, create)
	if res.Err != nil {
		t.Fatalf("unexpected error: %v", res.Err)
	}

	// First the namespace is resolved, then the project is created.
	if len(mock.Called) < 2 {
		t.Fatalf("expected at least 2 calls, got %d: %v", len(mock.Called), mock.Called)
	}
	if got := strings.Join(mock.Called[0], " "); got != "api namespaces/myorg --jq .id" {
		t.Errorf("first call = %q, want namespace resolution", got)
	}
	createCall := strings.Join(mock.Called[1], " ")
	for _, want := range []string{"api projects --method POST", "name=myrepo", "path=myrepo", "namespace_id=42", "visibility=public", "description=created repo"} {
		if !strings.Contains(createCall, want) {
			t.Errorf("create call %q missing %q", createCall, want)
		}
	}
}

func TestApplyErrorMapping(t *testing.T) {
	cases := []struct {
		name     string
		sentinel error
		wantMsg  string
	}{
		{"not found", glab.ErrNotFound, "not found"},
		{"forbidden", glab.ErrForbidden, "no permission"},
		{"validation", glab.ErrValidation, "validation failed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := &glab.MockRunner{
				Errors: map[string]error{
					"api projects/myorg%2Fmyrepo --method PUT -f description=new desc": fmt.Errorf("%w: boom", tc.sentinel),
				},
			}
			res := applyOne(t, mock, newTestRepo("myorg", "myrepo"), repoChange("description", "new desc"))
			if res.Err == nil {
				t.Fatal("expected error, got nil")
			}
			if !strings.Contains(res.Err.Error(), tc.wantMsg) {
				t.Errorf("error = %q, want it to contain %q", res.Err.Error(), tc.wantMsg)
			}
		})
	}
}

func TestApplyUnknownField(t *testing.T) {
	mock := &glab.MockRunner{}
	res := applyOne(t, mock, newTestRepo("myorg", "myrepo"), repoChange("bogus", "x"))
	if res.Err == nil || !strings.Contains(res.Err.Error(), "unknown field") {
		t.Errorf("expected unknown field error, got %v", res.Err)
	}
}
