---
name: repository-manifest
description: >
  Complete YAML schema reference for Repository and RepositorySet resources on
  GitLab. Use when writing or editing manifests for project basic settings
  (description, visibility, archived, topics) or project defaults.
---

# Repository Manifest Reference

Use this skill when editing repository-side manifests. gh-infra is GitLab-only and drives the `glab` CLI; authentication is fully delegated to `glab` and no token is stored by the tool. GitLab calls repositories "projects". Keep the body small and load references only as needed.

## Core Rules

- All `spec` fields are optional. Omitted fields are left unchanged on GitLab.
- `Repository` manages one project.
- `RepositorySet` manages many projects with shared `defaults`.
- The only managed basic settings are `description`, `visibility`, `archived`, and `topics`.

## Repository

```yaml
apiVersion: gh-infra/v1
kind: Repository
metadata:
  owner: my-group      # GitLab namespace (user or group); nested groups use full group path
  name: my-project
spec:
  # declare only managed fields
```

Read these references as needed:

- General settings and lifecycle: [references/general.md](./references/general.md)
- Project defaults and overrides: [references/repository-set.md](./references/repository-set.md)

## RepositorySet

Use `RepositorySet` when many projects share defaults.

```yaml
apiVersion: gh-infra/v1
kind: RepositorySet
metadata:
  owner: my-group

defaults:
  spec:
    visibility: internal

repositories:
  - name: repo-a
    spec:
      description: "Service A"
      topics: [go, api]

  - name: repo-b
    spec:
      description: "Service B"
      topics: [python, cli]
      visibility: private
```

Override behavior matters:

- Scalars are replaced (`description`, `visibility`, `archived`)
- `topics` is a list and is replaced entirely (not an additive merge)

Read [references/repository-set.md](./references/repository-set.md) for the exact merge rules.

## High-Value Gotchas

- `visibility` accepts only `public`, `internal`, or `private`
- `topics` replaces the default list rather than merging
- `metadata.owner` is a GitLab namespace; nested groups use the full group path
- for `gh infra import --into`, use the dedicated `import-into` skill
- Project deletion is not supported

## Verification

```bash
gh infra validate <path>
gh infra plan <path>
```
