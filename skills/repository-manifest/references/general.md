# General

## Basic Fields

```yaml
spec:
  description: "My awesome project"
  visibility: internal
  archived: false
  topics: [go, cli]
```

- `description`: project description
- `visibility`: `public`, `internal`, or `private`
- `archived`: reversible; set `false` to unarchive
- `topics`: full list, not additive merge

These four fields are the only managed project basic settings.

## Lifecycle

- Missing project in GitLab: `plan` shows create, `apply` creates it
- Archiving is supported
- Deletion is not supported by gh-infra
