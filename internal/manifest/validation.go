package manifest

import (
	"fmt"
)

// Validate checks that the Repository has valid field values.
func (r *Repository) Validate() error {
	// Recursive tag-based validation for metadata and spec.
	return ValidateStruct("", r)
}

// Validate checks that the File has valid field values.
func (f *File) Validate() error {
	// Recursive tag-based validation for metadata and spec
	if err := ValidateStruct("", f); err != nil {
		return err
	}
	fullName := f.Metadata.FullName()
	// File entries: element tag validation (exclusive handled by tags)
	for i, fe := range f.Spec.Files {
		if err := ValidateStruct(fmt.Sprintf("File %q: spec.files[%d]", fullName, i), &fe); err != nil {
			return err
		}
	}
	return nil
}

// Validate checks that the FileSet has valid field values.
func (fs *FileSet) Validate() error {
	// Recursive tag-based validation for metadata and spec
	// (unique on repositories handled by tags)
	if err := ValidateStruct("", fs); err != nil {
		return err
	}
	owner := fs.Metadata.Owner
	// Default via to push
	if fs.Spec.Via == "" {
		fs.Spec.Via = ViaPush
	}
	// File entries: element tag validation (exclusive handled by tags)
	for i, f := range fs.Spec.Files {
		if err := ValidateStruct(fmt.Sprintf("FileSet %q: spec.files[%d]", owner, i), &f); err != nil {
			return err
		}
	}
	// Repositories: element tag validation
	for i, r := range fs.Spec.Repositories {
		if err := ValidateStruct(fmt.Sprintf("FileSet %q: spec.repositories[%d]", owner, i), &r); err != nil {
			return err
		}
	}
	return nil
}
