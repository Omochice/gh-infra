package fileset

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/babarot/gh-infra/internal/glab"
	"github.com/babarot/gh-infra/internal/manifest"
	"github.com/babarot/gh-infra/internal/ui"
)

func init() {
	ui.DisableStyles()
}

// helper: build a GitLab repository files API JSON response
func contentsJSON(content, blobID string) []byte {
	encoded := base64.StdEncoding.EncodeToString([]byte(content))
	resp := map[string]string{
		"content":  encoded,
		"encoding": "base64",
		"blob_id":  blobID,
	}
	b, _ := json.Marshal(resp)
	return b
}

// helper: build a mock key for the repository files fetch call
func contentsKey(repo, path string) string {
	return fmt.Sprintf("api projects/%s/repository/files/%s?ref=main",
		glab.EncodePath(repo), glab.EncodePath(path))
}

// helper: build a mock key for the project lookup (default branch / empty flag)
func projectKey(repo string) string {
	return "api projects/" + glab.EncodePath(repo)
}

// helper: build a GitLab project JSON response
func projectJSON(defaultBranch string, empty bool) []byte {
	b, _ := json.Marshal(map[string]any{
		"default_branch": defaultBranch,
		"empty_repo":     empty,
	})
	return b
}

// helper: build a mock key for the recursive tree listing (first page)
func treeKey(repo, dir string) string {
	return fmt.Sprintf("api projects/%s/repository/tree?path=%s&ref=main&recursive=true&per_page=100&page=1",
		glab.EncodePath(repo), url.QueryEscape(dir))
}

func makeFileSet(owner, repo string, files []manifest.FileEntry) []*manifest.FileSet {
	return []*manifest.FileSet{
		{
			Metadata: manifest.FileSetMetadata{Owner: owner},
			Spec: manifest.FileSetSpec{
				Repositories: []manifest.FileSetRepository{{Name: repo}},
				Files:        files,
			},
		},
	}
}

// ---------------------------------------------------------------------------
// Plan tests
// ---------------------------------------------------------------------------

func TestPlan_NewFile(t *testing.T) {
	mock := &glab.MockRunner{
		Responses: map[string][]byte{
			projectKey("owner/repo"): projectJSON("main", false),
		},
		Errors: map[string]error{
			contentsKey("owner/repo", ".github/ci.yml"): glab.ErrNotFound,
		},
	}
	p := NewProcessor(mock, ui.NewStandardPrinterWith(&bytes.Buffer{}, &bytes.Buffer{}))
	fileSets := makeFileSet("owner", "repo", []manifest.FileEntry{
		{Path: ".github/ci.yml", Content: "name: CI"},
	})

	changes, _ := p.Plan(context.Background(), fileSets, "", nil)

	if len(changes) != 1 {
		t.Fatalf("expected 1 change, got %d", len(changes))
	}
	if changes[0].Type != ChangeCreate {
		t.Errorf("expected ChangeCreate, got %s", changes[0].Type)
	}
	if changes[0].Desired != "name: CI" {
		t.Errorf("unexpected desired content: %q", changes[0].Desired)
	}
}

func TestPlan_NoChange(t *testing.T) {
	mock := &glab.MockRunner{
		Responses: map[string][]byte{
			projectKey("owner/repo"):                    projectJSON("main", false),
			contentsKey("owner/repo", ".github/ci.yml"): contentsJSON("name: CI", "abc123"),
		},
		Errors: map[string]error{},
	}
	p := NewProcessor(mock, ui.NewStandardPrinterWith(&bytes.Buffer{}, &bytes.Buffer{}))
	fileSets := makeFileSet("owner", "repo", []manifest.FileEntry{
		{Path: ".github/ci.yml", Content: "name: CI"},
	})

	changes, _ := p.Plan(context.Background(), fileSets, "", nil)

	if len(changes) != 1 {
		t.Fatalf("expected 1 change, got %d", len(changes))
	}
	if changes[0].Type != ChangeNoOp {
		t.Errorf("expected ChangeNoOp, got %s", changes[0].Type)
	}
}

func TestPlan_ContentDiffers(t *testing.T) {
	mock := &glab.MockRunner{
		Responses: map[string][]byte{
			projectKey("owner/repo"):                    projectJSON("main", false),
			contentsKey("owner/repo", ".github/ci.yml"): contentsJSON("old content", "sha1"),
		},
		Errors: map[string]error{},
	}
	p := NewProcessor(mock, ui.NewStandardPrinterWith(&bytes.Buffer{}, &bytes.Buffer{}))
	fileSets := makeFileSet("owner", "repo", []manifest.FileEntry{
		{Path: ".github/ci.yml", Content: "new content"},
	})

	changes, _ := p.Plan(context.Background(), fileSets, "", nil)

	if len(changes) != 1 {
		t.Fatalf("expected 1 change, got %d", len(changes))
	}
	c := changes[0]
	if c.Type != ChangeUpdate {
		t.Errorf("expected ChangeUpdate, got %s", c.Type)
	}
	if c.SHA != "sha1" {
		t.Errorf("expected SHA=sha1, got %s", c.SHA)
	}
}

func TestPlan_CreateOnly_FileNotExists(t *testing.T) {
	mock := &glab.MockRunner{
		Responses: map[string][]byte{
			projectKey("owner/repo"): projectJSON("main", false),
		},
		Errors: map[string]error{
			contentsKey("owner/repo", "VERSION"): glab.ErrNotFound,
		},
	}
	p := NewProcessor(mock, ui.NewStandardPrinterWith(&bytes.Buffer{}, &bytes.Buffer{}))
	fileSets := makeFileSet("owner", "repo", []manifest.FileEntry{
		{Path: "VERSION", Content: "0.1.0", Reconcile: manifest.ReconcileCreateOnly},
	})

	changes, _ := p.Plan(context.Background(), fileSets, "", nil)

	if len(changes) != 1 {
		t.Fatalf("expected 1 change, got %d", len(changes))
	}
	if changes[0].Type != ChangeCreate {
		t.Errorf("expected ChangeCreate, got %s", changes[0].Type)
	}
}

func TestPlan_CreateOnly_FileExists(t *testing.T) {
	mock := &glab.MockRunner{
		Responses: map[string][]byte{
			projectKey("owner/repo"):             projectJSON("main", false),
			contentsKey("owner/repo", "VERSION"): contentsJSON("0.2.0", "sha1"),
		},
		Errors: map[string]error{},
	}
	p := NewProcessor(mock, ui.NewStandardPrinterWith(&bytes.Buffer{}, &bytes.Buffer{}))
	fileSets := makeFileSet("owner", "repo", []manifest.FileEntry{
		{Path: "VERSION", Content: "0.1.0", Reconcile: manifest.ReconcileCreateOnly},
	})

	changes, _ := p.Plan(context.Background(), fileSets, "", nil)

	if len(changes) != 1 {
		t.Fatalf("expected 1 change, got %d", len(changes))
	}
	if changes[0].Type != ChangeNoOp {
		t.Errorf("expected ChangeNoOp (file exists, create_only ignores), got %s", changes[0].Type)
	}
}

func TestPlan_MultipleFilesDiffer(t *testing.T) {
	mock := &glab.MockRunner{
		Responses: map[string][]byte{
			projectKey("owner/repo"):           projectJSON("main", false),
			contentsKey("owner/repo", "a.txt"): contentsJSON("old a", "sha-a"),
			contentsKey("owner/repo", "b.txt"): contentsJSON("old b", "sha-b"),
		},
		Errors: map[string]error{},
	}
	p := NewProcessor(mock, ui.NewStandardPrinterWith(&bytes.Buffer{}, &bytes.Buffer{}))

	fileSets := makeFileSet("owner", "repo", []manifest.FileEntry{
		{Path: "a.txt", Content: "new a"},
		{Path: "b.txt", Content: "new b"},
	})

	changes, err := p.Plan(context.Background(), fileSets, "", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(changes) != 2 {
		t.Fatalf("expected 2 changes, got %d", len(changes))
	}

	// Both files differ → ChangeUpdate
	if changes[0].Type != ChangeUpdate {
		t.Errorf("a.txt: expected ChangeUpdate, got %s", changes[0].Type)
	}
	if changes[1].Type != ChangeUpdate {
		t.Errorf("b.txt: expected ChangeUpdate, got %s", changes[1].Type)
	}
}

// ---------------------------------------------------------------------------
// Apply tests
// ---------------------------------------------------------------------------

// WildcardMockRunner extends MockRunner to return a default response for unmatched keys.
type WildcardMockRunner struct {
	glab.MockRunner
	DefaultResponse []byte
}

func (m *WildcardMockRunner) Run(_ context.Context, args ...string) ([]byte, error) {
	key := strings.Join(args, " ")
	m.Called = append(m.Called, args)
	if err, ok := m.Errors[key]; ok {
		return nil, err
	}
	if resp, ok := m.Responses[key]; ok {
		return resp, nil
	}
	// Return default response for unmatched calls (Git Data API calls with dynamic args)
	return m.DefaultResponse, nil
}

// setupCommitMock creates a WildcardMockRunner for the GitLab Commits API path.
func setupCommitMock(repo string) *WildcardMockRunner {
	mock := &WildcardMockRunner{
		MockRunner: glab.MockRunner{
			Responses: map[string][]byte{
				projectKey(repo): projectJSON("main", false),
			},
			Errors: map[string]error{},
		},
	}
	return mock
}

func TestApply_CreateFile(t *testing.T) {
	mock := setupCommitMock("owner/repo")
	p := NewProcessor(mock, ui.NewStandardPrinterWith(&bytes.Buffer{}, &bytes.Buffer{}))

	changes := []Change{
		{
			FileSetID: "ci-files",
			Target:    "owner/repo",
			Path:      ".github/ci.yml",
			Type:      ChangeCreate,
			Desired:   "name: CI",
		},
	}

	results := p.Apply(context.Background(), changes, ApplyOptions{FileSetID: "test"}, ui.NoopReporter{})

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Err != nil {
		t.Errorf("unexpected error: %v", results[0].Err)
	}

	// Verify the Commits API was called
	callLog := strings.Join(flattenCalls(mock.Called), " | ")
	if !strings.Contains(callLog, "repository/commits") {
		t.Errorf("expected Commits API call, got: %s", callLog)
	}
}

func TestApply_UpdateFile(t *testing.T) {
	mock := setupCommitMock("owner/repo")
	p := NewProcessor(mock, ui.NewStandardPrinterWith(&bytes.Buffer{}, &bytes.Buffer{}))

	changes := []Change{
		{
			FileSetID: "ci-files",
			Target:    "owner/repo",
			Path:      ".github/ci.yml",
			Type:      ChangeUpdate,
			Desired:   "name: CI v2",
			SHA:       "old123",
		},
	}

	results := p.Apply(context.Background(), changes, ApplyOptions{FileSetID: "test"}, ui.NoopReporter{})

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Err != nil {
		t.Errorf("unexpected error: %v", results[0].Err)
	}
}

func flattenCalls(calls [][]string) []string {
	var flat []string
	for _, call := range calls {
		flat = append(flat, strings.Join(call, " "))
	}
	return flat
}

func TestApply_NoOpNotApplied(t *testing.T) {
	mock := &glab.MockRunner{
		Responses: map[string][]byte{},
		Errors:    map[string]error{},
	}
	p := NewProcessor(mock, ui.NewStandardPrinterWith(&bytes.Buffer{}, &bytes.Buffer{}))

	changes := []Change{
		{Type: ChangeNoOp, Target: "owner/repo", Path: "a.txt"},
		{Type: ChangeNoOp, Target: "owner/repo", Path: "b.txt"},
	}

	results := p.Apply(context.Background(), changes, ApplyOptions{FileSetID: "test"}, ui.NoopReporter{})

	if len(results) != 0 {
		t.Errorf("expected 0 results for noop, got %d", len(results))
	}
	if len(mock.Called) != 0 {
		t.Errorf("expected no runner calls, got %d", len(mock.Called))
	}
}

// ---------------------------------------------------------------------------
// HasChanges tests
// ---------------------------------------------------------------------------

func TestHasChanges_AllNoOp(t *testing.T) {
	changes := []Change{
		{Type: ChangeNoOp},
		{Type: ChangeNoOp},
		{Type: ChangeNoOp},
	}
	if HasChanges(changes) {
		t.Error("expected HasChanges=false for all noop")
	}
}

func TestHasChanges_WithCreateOrUpdate(t *testing.T) {
	tests := []struct {
		name    string
		changes []Change
		want    bool
	}{
		{
			name:    "with create",
			changes: []Change{{Type: ChangeNoOp}, {Type: ChangeCreate}},
			want:    true,
		},
		{
			name:    "with update",
			changes: []Change{{Type: ChangeUpdate}},
			want:    true,
		},
		{
			name:    "empty",
			changes: []Change{},
			want:    false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := HasChanges(tt.changes)
			if got != tt.want {
				t.Errorf("HasChanges() = %v, want %v", got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// CountChanges tests
// ---------------------------------------------------------------------------

func TestCountChanges(t *testing.T) {
	changes := []Change{
		{Type: ChangeCreate},
		{Type: ChangeCreate},
		{Type: ChangeUpdate},
		{Type: ChangeNoOp},
	}

	creates, updates, deletes := CountChanges(changes)

	if creates != 2 {
		t.Errorf("creates: got %d, want 2", creates)
	}
	if updates != 1 {
		t.Errorf("updates: got %d, want 1", updates)
	}
	if deletes != 0 {
		t.Errorf("deletes: got %d, want 0", deletes)
	}
}

// ---------------------------------------------------------------------------
// Authoritative mode tests
// ---------------------------------------------------------------------------

// treeJSON builds a GitLab repository tree JSON response for a directory listing.
func treeJSON(files []struct{ Path, Type string }) []byte {
	type item struct {
		Path string `json:"path"`
		Type string `json:"type"`
	}
	var items []item
	for _, f := range files {
		items = append(items, item{Path: f.Path, Type: f.Type})
	}
	b, _ := json.Marshal(items)
	return b
}

func TestPlan_MirrorDetectsOrphans(t *testing.T) {
	// file1.yml is declared in YAML, file2.yml is NOT → file2.yml should be ChangeDelete
	dirFiles := []struct{ Path, Type string }{
		{Path: "config/file1.yml", Type: "blob"},
		{Path: "config/file2.yml", Type: "blob"},
	}

	mock := &glab.MockRunner{
		Responses: map[string][]byte{
			projectKey("owner/repo"): projectJSON("main", false),
			// file1.yml exists in repo with same content → NoOp
			contentsKey("owner/repo", "config/file1.yml"): contentsJSON("content1", "sha1"),
			// recursive tree listing for authoritative orphan detection
			treeKey("owner/repo", "config"): treeJSON(dirFiles),
		},
		Errors: map[string]error{},
	}
	p := NewProcessor(mock, ui.NewStandardPrinterWith(&bytes.Buffer{}, &bytes.Buffer{}))

	fileSets := []*manifest.FileSet{
		{
			Metadata: manifest.FileSetMetadata{Owner: "owner"},
			Spec: manifest.FileSetSpec{
				Repositories: []manifest.FileSetRepository{{Name: "repo"}},
				Files: []manifest.FileEntry{
					{
						Path:      "config/file1.yml",
						Content:   "content1",
						Reconcile: manifest.ReconcileAuthoritative,
						DirScope:  "config",
					},
				},
			},
		},
	}

	changes, err := p.Plan(context.Background(), fileSets, "", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Expect 2 changes: NoOp for file1.yml, Delete for file2.yml
	if len(changes) != 2 {
		t.Fatalf("expected 2 changes, got %d: %+v", len(changes), changes)
	}

	var foundDelete bool
	for _, c := range changes {
		if c.Path == "config/file2.yml" && c.Type == ChangeDelete {
			foundDelete = true
		}
	}
	if !foundDelete {
		t.Errorf("expected ChangeDelete for config/file2.yml, changes: %+v", changes)
	}
}

func TestPlan_AdditiveIgnoresOrphans(t *testing.T) {
	// Same setup but with additive mode — no deletes should be generated
	dirFiles := []struct{ Path, Type string }{
		{Path: "config/file1.yml", Type: "blob"},
		{Path: "config/file2.yml", Type: "blob"},
	}

	mock := &glab.MockRunner{
		Responses: map[string][]byte{
			projectKey("owner/repo"):                      projectJSON("main", false),
			contentsKey("owner/repo", "config/file1.yml"): contentsJSON("content1", "sha1"),
			// tree listing should NOT be called for additive mode, but include it to be safe
			treeKey("owner/repo", "config"): treeJSON(dirFiles),
		},
		Errors: map[string]error{},
	}
	p := NewProcessor(mock, ui.NewStandardPrinterWith(&bytes.Buffer{}, &bytes.Buffer{}))

	fileSets := []*manifest.FileSet{
		{
			Metadata: manifest.FileSetMetadata{Owner: "owner"},
			Spec: manifest.FileSetSpec{
				Repositories: []manifest.FileSetRepository{{Name: "repo"}},
				Files: []manifest.FileEntry{
					{
						Path:      "config/file1.yml",
						Content:   "content1",
						Reconcile: manifest.ReconcileAdditive,
						DirScope:  "config",
					},
				},
			},
		},
	}

	changes, err := p.Plan(context.Background(), fileSets, "", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, c := range changes {
		if c.Type == ChangeDelete {
			t.Errorf("additive mode should not generate ChangeDelete, got delete for %s", c.Path)
		}
	}
}

func TestCountChanges_WithDeletes(t *testing.T) {
	changes := []Change{
		{Type: ChangeCreate},
		{Type: ChangeUpdate},
		{Type: ChangeDelete},
		{Type: ChangeDelete},
		{Type: ChangeNoOp},
	}

	creates, updates, deletes := CountChanges(changes)

	if creates != 1 {
		t.Errorf("creates: got %d, want 1", creates)
	}
	if updates != 1 {
		t.Errorf("updates: got %d, want 1", updates)
	}
	if deletes != 2 {
		t.Errorf("deletes: got %d, want 2", deletes)
	}
}

func TestHasChanges_ChangeDelete(t *testing.T) {
	changes := []Change{
		{Type: ChangeNoOp},
		{Type: ChangeDelete},
	}
	if !HasChanges(changes) {
		t.Error("expected HasChanges=true when ChangeDelete is present")
	}
}

func TestHasChanges_OnlyDeletes(t *testing.T) {
	changes := []Change{
		{Type: ChangeDelete},
	}
	if !HasChanges(changes) {
		t.Error("expected HasChanges=true when only ChangeDelete changes exist")
	}
}
