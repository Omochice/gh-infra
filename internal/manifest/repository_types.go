package manifest

const (
	// Visibility values for project visibility. GitLab uses the same three
	// levels as the manifest schema.
	VisibilityPublic   = "public"
	VisibilityPrivate  = "private"
	VisibilityInternal = "internal"

	// ResourceRepository identifies repository/project-level plan changes.
	ResourceRepository = "Repository"

	// DefaultMaxRepoList is the maximum number of projects to list in import.
	DefaultMaxRepoList = "1000"
)

// Repository represents a single GitLab project declaration.
type Repository struct {
	APIVersion string             `yaml:"apiVersion"`
	Kind       string             `yaml:"kind"`
	Metadata   RepositoryMetadata `yaml:"metadata"`
	Spec       RepositorySpec     `yaml:"spec"`
}

type RepositoryMetadata struct {
	Name  string `yaml:"name"  validate:"required"`
	Owner string `yaml:"owner" validate:"required"`
}

func (m RepositoryMetadata) FullName() string {
	return m.Owner + "/" + m.Name
}

// RepositorySpec holds the GitLab project basic settings managed by the tool.
type RepositorySpec struct {
	Description *string  `yaml:"description,omitempty"`
	Visibility  *string  `yaml:"visibility,omitempty" validate:"omitempty,oneof=public private internal"`
	Archived    *bool    `yaml:"archived,omitempty"`
	Topics      []string `yaml:"topics,omitempty"`
}
