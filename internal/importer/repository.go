package importer

import (
	"fmt"
	"sort"

	"github.com/babarot/gh-infra/internal/manifest"
	"github.com/babarot/gh-infra/internal/yamledit"
)

// DiffInput holds the inputs for planning a single repository's import.
type DiffInput struct {
	Repos         []*manifest.RepositoryDocument
	Imported      *manifest.Repository
	ManifestBytes map[string][]byte
}

// DiffRepository compares the local Repository spec against the GitLab-imported
// spec, generates FieldDiffs for display, and patches the YAML via yamledit.
func DiffRepository(input DiffInput) (RepoResult, error) {
	if len(input.Repos) == 0 {
		return RepoResult{}, nil
	}

	plan := RepoResult{ManifestEdits: make(map[string][]byte)}

	for _, doc := range input.Repos {
		local := doc.Resource.Spec
		imported := input.Imported.Spec

		diffs := compareSpecs(local, imported)
		if len(diffs) == 0 {
			continue
		}

		fullName := doc.Resource.Metadata.FullName()
		for i := range diffs {
			diffs[i].Target = fullName
			diffs[i].SourcePath = doc.SourcePath
		}
		plan.Diffs = append(plan.Diffs, diffs...)

		data, ok := input.ManifestBytes[doc.SourcePath]
		if !ok {
			return plan, fmt.Errorf("no manifest bytes for %s", doc.SourcePath)
		}

		updated, err := patchRepositorySpec(repositoryPatchInput{
			Data:     data,
			DocIndex: doc.DocIndex,
			BasePath: "$.spec",
			Diffs:    diffs,
			Desired:  imported,
		})
		if err != nil {
			return plan, fmt.Errorf("yamledit patch for %s doc %d: %w", doc.SourcePath, doc.DocIndex, err)
		}

		input.ManifestBytes[doc.SourcePath] = updated
		plan.ManifestEdits[doc.SourcePath] = updated
		plan.UpdatedDocs++
	}

	return plan, nil
}

// DiffRepositorySet compares a RepositorySet-derived repo, computing the
// minimal override relative to defaults, and patches $.repositories[N].spec.
func DiffRepositorySet(input DiffInput) (RepoResult, error) {
	if len(input.Repos) == 0 {
		return RepoResult{}, nil
	}

	plan := RepoResult{ManifestEdits: make(map[string][]byte)}

	for _, doc := range input.Repos {
		if !doc.FromSet || doc.DefaultsSpec == nil {
			continue
		}

		imported := input.Imported.Spec
		newOverride := minimalOverride(doc.DefaultsSpec.Spec, imported)

		var diffs []FieldDiff
		if doc.OriginalEntrySpec != nil {
			diffs = compareSpecs(*doc.OriginalEntrySpec, newOverride)
		} else {
			diffs = compareSpecs(manifest.RepositorySpec{}, newOverride)
		}

		if len(diffs) == 0 {
			continue
		}

		fullName := doc.Resource.Metadata.FullName()
		for i := range diffs {
			diffs[i].Target = fullName
			diffs[i].SourcePath = doc.SourcePath
		}
		plan.Diffs = append(plan.Diffs, diffs...)

		yamlPath := fmt.Sprintf("$.repositories[%d].spec", doc.SetEntryIndex)

		data, ok := input.ManifestBytes[doc.SourcePath]
		if !ok {
			return plan, fmt.Errorf("no manifest bytes for %s", doc.SourcePath)
		}
		specExists, err := repositorySetEntrySpecExists(data, doc.DocIndex, doc.SetEntryIndex)
		if err != nil {
			return plan, fmt.Errorf("check repositoryset spec for %s doc %d path %s: %w",
				doc.SourcePath, doc.DocIndex, yamlPath, err)
		}
		if !specExists {
			entryPath := fmt.Sprintf("$.repositories[%d]", doc.SetEntryIndex)
			updated, err := yamledit.Merge(data, doc.DocIndex, entryPath, map[string]any{
				"spec": newOverride,
			})
			if err != nil {
				return plan, fmt.Errorf("yamledit patch for %s doc %d path %s: %w",
					doc.SourcePath, doc.DocIndex, yamlPath, err)
			}
			input.ManifestBytes[doc.SourcePath] = updated
			plan.ManifestEdits[doc.SourcePath] = updated
			plan.UpdatedDocs++
			continue
		}

		updated, err := patchRepositorySpec(repositoryPatchInput{
			Data:     data,
			DocIndex: doc.DocIndex,
			BasePath: yamlPath,
			Diffs:    diffs,
			Desired:  newOverride,
		})
		if err != nil {
			return plan, fmt.Errorf("yamledit patch for %s doc %d path %s: %w",
				doc.SourcePath, doc.DocIndex, yamlPath, err)
		}

		input.ManifestBytes[doc.SourcePath] = updated
		plan.ManifestEdits[doc.SourcePath] = updated
		plan.UpdatedDocs++
	}

	return plan, nil
}

func repositorySetEntrySpecExists(data []byte, docIndex, entryIndex int) (bool, error) {
	specPath := fmt.Sprintf("$.repositories[%d].spec", entryIndex)
	return yamledit.Exists(data, docIndex, specPath)
}

type repositoryPatchInput struct {
	Data     []byte
	DocIndex int
	BasePath string
	Diffs    []FieldDiff
	Desired  manifest.RepositorySpec
}

// patchRepositorySpec merges the changed basic-settings fields into the YAML
// document. A field whose desired value is empty/nil is deleted instead.
func patchRepositorySpec(input repositoryPatchInput) ([]byte, error) {
	merge := map[string]any{}
	var deletes []string

	for _, diff := range input.Diffs {
		switch diff.Field {
		case "description":
			if input.Desired.Description == nil {
				deletes = append(deletes, input.BasePath+".description")
			} else {
				merge["description"] = *input.Desired.Description
			}
		case "visibility":
			if input.Desired.Visibility == nil {
				deletes = append(deletes, input.BasePath+".visibility")
			} else {
				merge["visibility"] = *input.Desired.Visibility
			}
		case "archived":
			if input.Desired.Archived == nil {
				deletes = append(deletes, input.BasePath+".archived")
			} else {
				merge["archived"] = *input.Desired.Archived
			}
		case "topics":
			if len(input.Desired.Topics) == 0 {
				deletes = append(deletes, input.BasePath+".topics")
			} else {
				merge["topics"] = input.Desired.Topics
			}
		}
	}

	data := input.Data
	var err error
	if len(merge) > 0 {
		data, err = yamledit.Merge(data, input.DocIndex, input.BasePath, merge)
		if err != nil {
			return nil, err
		}
	}
	for _, path := range deletes {
		data, err = yamledit.Delete(data, input.DocIndex, path)
		if err != nil {
			return nil, err
		}
	}
	return data, nil
}

// compareSpecs compares two RepositorySpecs field by field and returns diffs.
func compareSpecs(local, imported manifest.RepositorySpec) []FieldDiff {
	var diffs []FieldDiff
	diffs = appendPtrDiff(diffs, "description", local.Description, imported.Description)
	diffs = appendPtrDiff(diffs, "visibility", local.Visibility, imported.Visibility)
	diffs = appendBoolPtrDiff(diffs, "archived", local.Archived, imported.Archived)
	if !stringSliceEqual(local.Topics, imported.Topics) {
		diffs = append(diffs, FieldDiff{Field: "topics", Old: local.Topics, New: imported.Topics})
	}
	return diffs
}

// minimalOverride returns the minimal spec override relative to defaults.
// Fields identical to defaults are left zero so omitempty drops them.
func minimalOverride(defaults, imported manifest.RepositorySpec) manifest.RepositorySpec {
	var override manifest.RepositorySpec
	if !ptrEqual(defaults.Description, imported.Description) {
		override.Description = imported.Description
	}
	if !ptrEqual(defaults.Visibility, imported.Visibility) {
		override.Visibility = imported.Visibility
	}
	if !boolPtrEqual(defaults.Archived, imported.Archived) {
		override.Archived = imported.Archived
	}
	if !stringSliceEqual(defaults.Topics, imported.Topics) {
		override.Topics = imported.Topics
	}
	return override
}

// --- helpers ---

func appendPtrDiff(diffs []FieldDiff, field string, local, imported *string) []FieldDiff {
	if ptrEqual(local, imported) {
		return diffs
	}
	return append(diffs, FieldDiff{Field: field, Old: derefStr(local), New: derefStr(imported)})
}

func appendBoolPtrDiff(diffs []FieldDiff, field string, local, imported *bool) []FieldDiff {
	if boolPtrEqual(local, imported) {
		return diffs
	}
	return append(diffs, FieldDiff{Field: field, Old: derefBool(local), New: derefBool(imported)})
}

func ptrEqual(a, b *string) bool {
	return derefStr(a) == derefStr(b)
}

func boolPtrEqual(a, b *bool) bool {
	return derefBool(a) == derefBool(b)
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func derefBool(p *bool) bool {
	if p == nil {
		return false
	}
	return *p
}

func stringSliceEqual(a, b []string) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	if len(a) != len(b) {
		return false
	}
	sa := make([]string, len(a))
	copy(sa, a)
	sort.Strings(sa)
	sb := make([]string, len(b))
	copy(sb, b)
	sort.Strings(sb)
	for i := range sa {
		if sa[i] != sb[i] {
			return false
		}
	}
	return true
}
