---
title: Repository
sidebar:
  label: Overview
  order: 0
---

`Repository` manages a **single** GitLab project's basic settings: its
description, visibility, topics, and archived state.

:::tip[Example]
```yaml
apiVersion: gh-infra/v1
kind: Repository
metadata:
  name: my-project
  owner: babarot

spec:
  description: "My awesome project"
  visibility: public
  archived: false
  topics: [go, cli]
```
:::

## Metadata

```yaml
metadata:
  owner: babarot        # GitLab namespace (user or group)
  name: my-project      # Project name (path)
```

The combination of `owner` and `name` identifies the target project
(`babarot/my-project`). For projects in a nested group, `owner` is the full
group path (for example `my-group/sub-group`).

## Spec

```yaml
spec:
  description: "My awesome project"
  visibility: public          # public | internal | private
  archived: false
  topics:
    - go
    - cli
```

| Field | Type | Description |
|---|---|---|
| `description` | string | Project description |
| `visibility` | string | `public`, `internal`, or `private` |
| `archived` | bool | `true` to archive (read-only); reversible — set to `false` to unarchive |
| `topics` | list | Project topics (tags) for discoverability |

All fields are optional — declare only what you want to manage. Fields not
present in the YAML are left unchanged on GitLab.

### Visibility

GitLab projects use three visibility levels, which map directly to the
manifest values:

| Value | Meaning |
|---|---|
| `public` | Visible to everyone, without authentication |
| `internal` | Visible to any authenticated user on the instance |
| `private` | Visible only to project members |

`internal` is only meaningful on self-managed GitLab instances; GitLab.com
does not offer the internal level.

### Archiving

Set `archived: true` to mark a project as read-only:

```yaml
spec:
  archived: true
```

This is reversible — set it back to `false` to unarchive.

## When to Use

Use `Repository` when you want to manage one project's settings in a dedicated
YAML file. This is the simplest resource kind and the starting point for most
users.

It works best when:

- **Each project has its own distinct settings** — different topics, different
  visibility, different descriptions.
- **You want per-project change tracking** — each file maps to one project, so
  `git blame` tells you exactly who changed what and when.
- **You're managing a small number of projects** — for 1–5 projects, separate
  files are easy to maintain.

If you find yourself copying the same settings across many files, consider
[RepositorySet](../repository-set/) instead.

## Creating Projects

If a YAML manifest references a project that doesn't exist, `plan` shows it as
a new resource:

```
$ gh infra plan ./repos/

Plan: 1 to create, 0 to update, 0 to destroy

  + babarot/new-project (new)
      + repository: babarot/new-project
```

`apply` creates it under the configured namespace, then applies the declared
settings in a single pass.

## Deleting Projects

gh-infra does **not** support project deletion. Without a state file, there is
no way to distinguish "removed from YAML" from "never managed" — and project
deletion is irreversible.

To delete a project, use `glab` (or the GitLab UI) directly.
