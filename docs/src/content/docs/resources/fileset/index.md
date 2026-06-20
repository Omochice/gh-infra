---
title: FileSet
sidebar:
  label: Overview
  order: 0
---

`FileSet` distributes **files** to **multiple** projects with shared defaults. Use this when you have many projects that should contain identical files and want to avoid repeating the same configuration in every file. Each project in the set receives the same files and can override specific ones.

:::tip[Example]
```yaml
apiVersion: gh-infra/v1
kind: FileSet
metadata:
  owner: babarot

spec:
  repositories:
    - my-cli
    - dotfiles
    - name: gh-infra
      overrides:
        - path: CODEOWNERS
          content: |
            * @babarot @co-maintainer

  files:
    - path: CODEOWNERS
      content: |
        * @babarot

    - path: go.mod
      content: |
        module gitlab.com/<% .Repo.FullName %>
        go 1.24.0

    - path: LICENSE
      source: ./templates/LICENSE

  via: push
  commit_message: "ci: sync shared files"
```
:::

## Metadata

```yaml
metadata:
  owner: babarot    # GitLab namespace (user or group)
```

All projects in the set belong to this namespace. Individual project names are listed in `spec.repositories`. For projects under a nested group, use the full group path as `owner`.

## Shared Features

All settings available in [File](../file/) — file sources, templating, reconcile modes, and delivery methods — work identically in `FileSet`. See the File documentation for details:

- [File Sources](../file/sources/) — Inline content, local files, directories, and `gitlab://` references
- [Templating](../file/templating/) — `<% %>` syntax, built-in variables, custom vars
- [Patches](../file/patches/) — Unified diff patches for per-project customization of shared templates
- [Reconcile](../file/reconcile/) — `additive` (add/update) vs `authoritative` (add/update/delete orphans)
- [Delivery Method](../file/delivery/) — `push` vs `pull_request`

## When to Use FileSet

### The Problem

Suppose you manage 20 projects that all need the same CODEOWNERS, LICENSE, and CI workflows. With individual `File` resources, you'd repeat those file definitions in every manifest:

```
repos/
├── my-cli-files.yaml          # CODEOWNERS, LICENSE, ci.yml...
├── dotfiles-files.yaml       # same CODEOWNERS, LICENSE, ci.yml...
├── blog-files.yaml    # same CODEOWNERS, LICENSE, ci.yml...
└── ... (17 more files with the same content)
```

When you need to change a shared file — say, update the CODEOWNERS to add a new team member — you have to edit all 20 files. Miss one, and your projects drift out of sync.

### The Solution

`FileSet` solves this by declaring files once and distributing them to all target projects. A single manifest replaces 20:

```yaml
spec:
  repositories:
    - my-cli
    - dotfiles
    - blog
    # ... 17 more projects

  files:
    # Change once, applies to all 20 projects
    - path: CODEOWNERS
      content: |
        * @babarot @new-team-member
```

### When Not to Use It

`FileSet` isn't always the right choice. Use separate `File` resources when:

- **Each project has mostly unique files** — the shared `files` block would be nearly empty, so there's no benefit.
- **You need clean per-project git blame** — with `FileSet`, all projects share one manifest, so `git blame` shows who changed the file, not which project was affected.
- **Different teams own different projects** — separate files let each team manage their own config independently.

### Comparison

| | FileSet | Separate File resources |
|---|---|---|
| Shared files | Write once in `files` | Repeated in every manifest |
| Adding a project | Add 1 line to `repositories` | Create a new file with full spec |
| Changing a shared file | Edit one place | Edit every manifest |
| Per-project git blame | All changes in one file | Clean, one file per project |
| Team ownership | Single file, shared ownership | Each team owns their manifest |
