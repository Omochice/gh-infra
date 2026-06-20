package repository

import (
	"context"

	"github.com/babarot/gh-infra/internal/manifest"
)

// ToManifest converts current state to a manifest Repository for export (import
// command). Only the GitLab basic settings (description, visibility, archived,
// topics) are emitted. The resolver parameter is retained for signature
// compatibility and is currently unused.
func ToManifest(_ context.Context, r *CurrentState, _ *manifest.Resolver) *manifest.Repository {
	return &manifest.Repository{
		APIVersion: manifest.APIVersion,
		Kind:       manifest.KindRepository,
		Metadata: manifest.RepositoryMetadata{
			Name:  r.Name,
			Owner: r.Owner,
		},
		Spec: manifest.RepositorySpec{
			Description: manifest.Ptr(r.Description),
			Visibility:  manifest.Ptr(r.Visibility),
			Archived:    manifest.Ptr(r.Archived),
			Topics:      r.Topics,
		},
	}
}
