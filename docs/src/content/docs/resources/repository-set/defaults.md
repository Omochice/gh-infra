---
title: Defaults & Overrides
---

The `defaults` block defines shared settings applied to all projects in the set. Individual projects can override any default value.

```yaml
defaults:
  spec:
    visibility: public
    archived: false

repositories:
  - name: my-repo
    spec:
      description: "A project"
      visibility: internal    # overrides the default (public → internal)
```

The `defaults.spec` and each per-project `spec` may set any of the four basic settings: `description`, `visibility`, `archived`, and `topics`.

## Merge Behavior

How overrides are applied depends on the field type.

### Scalars — replaced

`description`, `visibility`, and `archived` are scalars and are simply replaced by the per-project value.

```yaml
defaults:
  spec:
    visibility: private       # default

repositories:
  - name: public-repo
    spec:
      visibility: public      # overrides to public
  - name: private-repo
    spec:
      description: "Internal"  # visibility stays private (not specified)
```

`visibility` accepts `public`, `internal`, or `private`.

### Lists — replaced entirely

`topics` is a list and is **not merged** — the per-project list replaces the default list entirely.

```yaml
defaults:
  spec:
    topics: [go, cli]

repositories:
  - name: web-app
    spec:
      topics: [typescript, react]   # replaces with [typescript, react], NOT [go, cli, typescript, react]
  - name: cli-tool
    spec:
      description: "A CLI tool"     # topics stays [go, cli] (not specified)
```

Any field not specified in a per-project `spec` inherits its value from `defaults`.
