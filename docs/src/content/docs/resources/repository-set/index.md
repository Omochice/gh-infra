---
title: RepositorySet
sidebar:
  label: Overview
  order: 0
---

`RepositorySet` manages **multiple** projects with shared defaults. Use this when you have many projects with identical settings and want to avoid repeating the same configuration in every file. Each project in the set inherits from `defaults` and can override any value.

:::tip[Example]
```yaml
apiVersion: gh-infra/v1
kind: RepositorySet
metadata:
  owner: my-group

defaults:
  spec:
    visibility: public

repositories:
  - name: my-cli
    spec:
      description: "A command-line tool written in Go"
      topics: [go, cli]

  - name: dotfiles
    spec:
      description: "Personal configuration files"
      topics: [dotfiles, zsh, vim]

  - name: blog
    spec:
      description: "Personal blog and website"
      topics: [blog, hugo, markdown]
```
:::

## Metadata

```yaml
metadata:
  owner: my-group    # GitLab namespace (user or group)
```

All projects in the set belong to this namespace. For nested groups, use the full group path (e.g. `my-group/sub-group`). Individual project names are listed in `repositories`.

## Shared Settings

All basic settings available in [Repository](../repository/) work identically in `RepositorySet`. See the Repository documentation for the field reference:

- [General Settings](../repository/general/) — description, visibility, archived, topics

Only these four fields exist. The `defaults.spec` and each per-project `spec` may set any of them; per-project values override the defaults.

## When to Use RepositorySet

### The Problem

Suppose you manage 20 projects that all share the same basic settings. With individual `Repository` files, you'd repeat those settings in every file:

```
repos/
├── my-cli.yaml          # visibility, topics...
├── dotfiles.yaml        # same visibility...
├── blog.yaml            # same visibility...
└── ... (17 more files with the same boilerplate)
```

When you need to change a shared setting — say, switch `visibility` from `public` to `internal` — you have to edit all 20 files. Miss one, and your projects drift out of sync.

### The Solution

`RepositorySet` solves this by extracting shared settings into a `defaults` block. Each project only declares what's unique to it (description, topics, etc.). A single file replaces 20:

```yaml
defaults:
  spec:
    # Change once, applies to all 20 projects
    visibility: internal

repositories:
  - name: my-cli
    spec:
      description: "A command-line tool written in Go"
  - name: dotfiles
    spec:
      description: "Personal configuration files"
  # ...
```

### When Not to Use It

`RepositorySet` isn't always the right choice. Use separate `Repository` files when:

- **Each project has mostly unique settings** — the `defaults` block would be nearly empty, so there's no benefit.
- **You need clean per-project git blame** — with `RepositorySet`, all projects share one file, so `git blame` shows who changed the file, not which project was affected.
- **Different teams own different projects** — separate files let each team manage their own config independently.

### Comparison

| | RepositorySet | Separate Repository files |
|---|---|---|
| Shared settings | Write once in `defaults` | Repeated in every file |
| Adding a project | Add 3-5 lines | Create a new file with full spec |
| Changing a shared setting | Edit one place | Edit every file |
| Per-project git blame | All changes in one file | Clean, one file per project |
| Team ownership | Single file, shared ownership | Each team owns their file |
