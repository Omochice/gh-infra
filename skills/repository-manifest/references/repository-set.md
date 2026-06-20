# RepositorySet

## Shape

```yaml
apiVersion: gh-infra/v1
kind: RepositorySet
metadata:
  owner: my-group
defaults:
  spec:
    visibility: internal
    topics: [shared]
repositories:
  - name: repo-a
    spec:
      description: "Repo A"
  - name: repo-b
    spec:
      visibility: private
      topics: [go, api]
```

## Merge Rules

Only four basic settings are managed: `description`, `visibility`, `archived`, and `topics`.

- `description`, `visibility`, `archived`: scalars, replaced by per-project value
- `topics`: list, replaced entirely (not merged)

If a repo entry omits a field, the default value remains active.
