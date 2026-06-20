package repository

// CurrentState represents the current state of a GitLab project (basic settings).
type CurrentState struct {
	Owner       string
	Name        string
	IsNew       bool // true if the project does not exist yet
	Description string
	Archived    bool
	Visibility  string
	Topics      []string
}

func (r *CurrentState) FullName() string {
	return r.Owner + "/" + r.Name
}
