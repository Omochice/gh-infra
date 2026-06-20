package repository

import (
	"sort"

	"github.com/babarot/gh-infra/internal/manifest"
)

// Diff compares desired state with current state and returns changes.
// If the project does not exist (current.IsNew), a single ChangeCreate is returned.
func Diff(desired *manifest.Repository, current *CurrentState) []Change {
	name := desired.Metadata.FullName()

	if current.IsNew {
		return []Change{{
			Type:     ChangeCreate,
			Resource: manifest.ResourceRepository,
			Name:     name,
			Field:    "repository",
			NewValue: name,
		}}
	}

	return diffRepoSettings(name, desired, current)
}

func diffRepoSettings(name string, desired *manifest.Repository, current *CurrentState) []Change {
	var changes []Change

	appendChanged(&changes, name, "description", desired.Spec.Description, current.Description)
	appendChanged(&changes, name, "visibility", desired.Spec.Visibility, current.Visibility)
	appendChanged(&changes, name, "archived", desired.Spec.Archived, current.Archived)

	// Topics use omitempty, so an absent list (nil) means "leave as-is", mirroring
	// the pointer-typed scalar fields. Only diff when the manifest declares topics.
	if len(desired.Spec.Topics) > 0 {
		if !stringSliceEqual(desired.Spec.Topics, current.Topics) {
			changes = append(changes, Change{
				Type:     ChangeUpdate,
				Resource: manifest.ResourceRepository,
				Name:     name,
				Field:    "topics",
				OldValue: current.Topics,
				NewValue: desired.Spec.Topics,
			})
		}
	}

	return changes
}

// appendChanged appends an update Change if desired is set and differs from current.
func appendChanged[T comparable](changes *[]Change, name, field string, desired *T, current T) {
	if desired != nil && *desired != current {
		*changes = append(*changes, Change{
			Type:     ChangeUpdate,
			Resource: manifest.ResourceRepository,
			Name:     name,
			Field:    field,
			OldValue: current,
			NewValue: *desired,
		})
	}
}

func stringSliceEqual(a, b []string) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	if len(a) != len(b) {
		return false
	}
	sa := make([]string, len(a))
	sb := make([]string, len(b))
	copy(sa, a)
	copy(sb, b)
	sort.Strings(sa)
	sort.Strings(sb)
	for i := range sa {
		if sa[i] != sb[i] {
			return false
		}
	}
	return true
}
