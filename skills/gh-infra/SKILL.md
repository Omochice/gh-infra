---
name: gh-infra
description: >
  Overview of gh-infra and command workflow (import, validate, plan, apply).
  Use when managing GitLab project basic settings (description, visibility,
  archived, topics) or files declaratively via YAML manifests.
---

# gh-infra

gh-infra is a declarative GitLab infrastructure tool for project basic settings and managed files. It is driven by the `glab` CLI.

Use this skill to choose the right resource kind, command flow, and operating pattern. Use the related skills for schema details.

Key characteristics:

- No state file. GitLab is the source of truth.
- No stored token. Authentication is fully delegated to `glab`.
- Selective management. Omitted fields are left untouched.
- Project basic settings are limited to `description`, `visibility`, `archived`, and `topics`.
- Four resource kinds: `Repository`, `RepositorySet`, `File`, `FileSet`. GitLab calls repositories "projects".
- Supports both bootstrap import and reverse import into existing manifests.

## Use This Skill For

- Choosing between `Repository` / `RepositorySet` / `File` / `FileSet`
- Running `import`, `validate`, `plan`, and `apply`
- Picking a central-management vs self-managed repo layout
- Finding the right manifest skill for a concrete edit
- Routing `import --into` work to the dedicated skill

## Related Skills

| Task | Skill |
|------|-------|
| Write/edit `Repository` or `RepositorySet` YAML | `repository-manifest` |
| Write/edit `File` or `FileSet` YAML | `file-manifest` |
| Set up CI workflows and auth | `ci-cd` |
| Pull live GitLab state back into existing manifests | `import-into` |

## Resource Selection

Use:

- `Repository` for one repository's settings in one file
- `RepositorySet` for many repositories with shared defaults
- `File` for files in one repository
- `FileSet` for distributing shared files to many repositories

Every manifest starts with `apiVersion` and `kind`.

`metadata.owner` is a GitLab namespace (a user or group). Nested groups use the full group path.

Single-repo resources:

```yaml
apiVersion: gh-infra/v1
kind: Repository
metadata:
  owner: <gitlab-namespace>
  name: <project-name>
spec:
  # ...
```

Set resources:

```yaml
apiVersion: gh-infra/v1
kind: RepositorySet
metadata:
  owner: <gitlab-namespace>    # no "name" field
defaults:                   # RepositorySet: shared defaults
  spec: { ... }
repositories:               # RepositorySet: per-repo entries
  - name: <project-name>
    spec: { ... }
```

```yaml
apiVersion: gh-infra/v1
kind: FileSet
metadata:
  owner: <gitlab-namespace>    # no "name" field
spec:
  repositories: [...]       # FileSet: target repos
  files: [...]              # FileSet: files to distribute
```

A single YAML file can contain multiple `---`-separated documents. Anchors do not cross document boundaries.

## Command Workflow

Default workflow:

```text
import -> edit YAML -> validate -> plan -> apply
```

### import

Bootstrap a manifest from live GitLab state:

```bash
gh infra import <namespace/project>
```

### validate

Validate syntax and schema without contacting GitLab:

```bash
gh infra validate [path...]
```

### plan

Show diff against live GitLab state:

```bash
gh infra plan [path...]
```

Use `--ci` for drift-detection workflows.

### apply

Apply changes to GitLab:

```bash
gh infra apply [path...]
```

Use `--auto-approve` in CI.

## Path Behavior

For `validate`, `plan`, and `apply`:

- No argument or `.`: read `*.yaml` and `*.yml` in the current directory
- File path: read that file only
- Directory path: read top-level `*.yaml` and `*.yml` only
- Multiple paths: `gh infra plan ./repos/ ./files/` — manifests from all paths are combined
- Overlapping paths (e.g., `.` and `./repos/`) are rejected
- Subdirectories are not scanned
- Unknown YAML kinds are skipped unless `--fail-on-unknown` is set

## Common Patterns

- Central management repo: keep org-wide manifests in `repos/` and `files/`
- Self-managed repo: keep one manifest inside the managed repository and auto-apply on merge

Read [references/patterns.md](./references/patterns.md) for layout guidance.

## Read Next

- Command details: [references/commands.md](./references/commands.md)
- Operating patterns: [references/patterns.md](./references/patterns.md)

## Example Multi-Doc File

```yaml
apiVersion: gh-infra/v1
kind: Repository
metadata:
  owner: my-group
  name: my-project
spec:
  visibility: public
---
apiVersion: gh-infra/v1
kind: File
metadata:
  owner: my-group
  name: my-project
spec:
  files:
    - path: CODEOWNERS
      content: |
        * @username
  via: push
```
