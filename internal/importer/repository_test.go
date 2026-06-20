package importer

import (
	"strings"
	"testing"

	"github.com/babarot/gh-infra/internal/manifest"
)

func TestDiffRepository_NoDiff(t *testing.T) {
	local := manifest.RepositorySpec{
		Description: manifest.Ptr("my repo"),
		Visibility:  manifest.Ptr("public"),
		Topics:      []string{"go", "cli"},
	}
	imported := manifest.Repository{
		Spec: manifest.RepositorySpec{
			Description: manifest.Ptr("my repo"),
			Visibility:  manifest.Ptr("public"),
			Topics:      []string{"cli", "go"}, // same set, different order
		},
	}

	doc := &manifest.RepositoryDocument{
		Resource:   &manifest.Repository{Spec: local},
		SourcePath: "/tmp/test.yaml",
		DocIndex:   0,
	}

	yamlData := []byte(`apiVersion: gh-infra/v1
kind: Repository
metadata:
  name: test
  owner: org
spec:
  description: my repo
  visibility: public
  topics:
    - go
    - cli
`)

	rp, err := DiffRepository(DiffInput{
		Repos:         []*manifest.RepositoryDocument{doc},
		Imported:      &imported,
		ManifestBytes: map[string][]byte{"/tmp/test.yaml": yamlData},
	})
	if err != nil {
		t.Fatalf("DiffRepository error: %v", err)
	}
	if rp.HasChanges() {
		t.Errorf("expected no changes, got %d diffs: %+v", len(rp.Diffs), rp.Diffs)
	}
}

func TestDiffRepository_ScalarAndTopicsDiff(t *testing.T) {
	local := manifest.RepositorySpec{
		Description: manifest.Ptr("old desc"),
		Visibility:  manifest.Ptr("private"),
		Topics:      []string{"old"},
	}
	imported := manifest.Repository{
		Spec: manifest.RepositorySpec{
			Description: manifest.Ptr("new desc"),
			Visibility:  manifest.Ptr("public"),
			Archived:    manifest.Ptr(true),
			Topics:      []string{"a", "b"},
		},
	}

	doc := &manifest.RepositoryDocument{
		Resource:   &manifest.Repository{Spec: local},
		SourcePath: "/tmp/test.yaml",
		DocIndex:   0,
	}

	yamlData := []byte(`apiVersion: gh-infra/v1
kind: Repository
metadata:
  name: test
  owner: org
spec:
  description: old desc
  visibility: private
  topics:
    - old
`)

	rp, err := DiffRepository(DiffInput{
		Repos:         []*manifest.RepositoryDocument{doc},
		Imported:      &imported,
		ManifestBytes: map[string][]byte{"/tmp/test.yaml": yamlData},
	})
	if err != nil {
		t.Fatalf("DiffRepository error: %v", err)
	}

	found := make(map[string]bool)
	for _, d := range rp.Diffs {
		found[d.Field] = true
	}
	for _, field := range []string{"description", "visibility", "archived", "topics"} {
		if !found[field] {
			t.Errorf("expected a diff for %q, got %+v", field, rp.Diffs)
		}
	}

	patched := string(rp.ManifestEdits["/tmp/test.yaml"])
	if !strings.Contains(patched, "new desc") || !strings.Contains(patched, "public") {
		t.Errorf("patched YAML missing updated values:\n%s", patched)
	}
}

func TestDiffRepositorySet_MinimalOverride(t *testing.T) {
	defaults := manifest.RepositorySpec{
		Visibility: manifest.Ptr("private"),
	}
	// Imported state differs from defaults only in description and visibility.
	imported := manifest.Repository{
		Spec: manifest.RepositorySpec{
			Description: manifest.Ptr("from gitlab"),
			Visibility:  manifest.Ptr("public"),
		},
	}

	doc := &manifest.RepositoryDocument{
		Resource:      &manifest.Repository{Metadata: manifest.RepositoryMetadata{Owner: "org", Name: "repo-a"}},
		SourcePath:    "/tmp/set.yaml",
		DocIndex:      0,
		FromSet:       true,
		SetEntryIndex: 0,
		DefaultsSpec:  &manifest.RepositorySetDefaults{Spec: defaults},
	}

	yamlData := []byte(`apiVersion: gh-infra/v1
kind: RepositorySet
metadata:
  owner: org
defaults:
  spec:
    visibility: private
repositories:
  - name: repo-a
`)

	rp, err := DiffRepositorySet(DiffInput{
		Repos:         []*manifest.RepositoryDocument{doc},
		Imported:      &imported,
		ManifestBytes: map[string][]byte{"/tmp/set.yaml": yamlData},
	})
	if err != nil {
		t.Fatalf("DiffRepositorySet error: %v", err)
	}
	if !rp.HasChanges() {
		t.Fatal("expected changes")
	}

	patched := string(rp.ManifestEdits["/tmp/set.yaml"])
	if !strings.Contains(patched, "from gitlab") {
		t.Errorf("patched YAML missing override description:\n%s", patched)
	}
}
