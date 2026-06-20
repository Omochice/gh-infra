---
title: File
sidebar:
  label: Overview
  order: 0
---

`File` manages **files** in a **single** project — CODEOWNERS, LICENSE, CI workflows, security policies, and any other files you want to keep in a declared state.

:::tip[Example]
```yaml
apiVersion: gh-infra/v1
kind: File
metadata:
  owner: babarot
  name: my-cli

spec:
  files:
    # Inline content
    - path: CODEOWNERS
      content: |
        * @babarot

    # Inline content with templating (<% %> expanded per project)
    - path: go.mod
      content: |
        module gitlab.com/<% .Repo.FullName %>
        go 1.24.0

    # From local file
    - path: LICENSE
      source: ./templates/LICENSE

    # From GitLab project
    - path: ci/build.yml
      source: gitlab://babarot/shared-config/ci/build.yml

  via: push                               # push | pull_request
  commit_message: "ci: sync managed files"
  # pr_title: "chore: sync files"         # pull_request only
  # pr_body: |                            # pull_request only
  #   ## Summary
  #   Automated file sync.
```
:::

## Metadata

```yaml
metadata:
  owner: babarot    # GitLab namespace (user or group)
  name: my-cli        # Project name
```

The combination of `owner` and `name` identifies the target project (`babarot/my-cli`). For projects under a nested group, use the full group path as `owner`.

## Spec

| Field | Default | Description |
|---|---|---|
| `files` | *(required)* | List of files to manage — see [File Sources](./sources/) |
| `files[].patches` | *(none)* | List of unified diff patches (file paths or inline) applied after template expansion — see [Patches](./patches/). |
| `files[].reconcile` | `additive` | Per-entry reconcile mode: `additive` (add/update), `authoritative` (add/update/delete), or `create_only` (create if missing, never update) — see [Reconcile](./reconcile/). |
| `via` | `push` | Delivery method: `push` or `pull_request` — see [Delivery Method](./delivery/). |
| `commit_message` | auto | Custom commit message |
| `branch` | auto | Source branch name for `pull_request` mode |
| `pr_title` | `commit_message` | Custom merge request title (`pull_request` only) |
| `pr_body` | auto | Custom merge request description (`pull_request` only) |

File content supports `<% %>` template syntax for per-repo customization — see [Templating](./templating/).

## When to Use

Use `File` when you want to manage files in one project's YAML file. This is the simplest file management resource and the starting point for most users.

It works best when:

- **Each project has its own distinct files** — different CODEOWNERS, different CI workflows, different licenses.
- **You want per-project change tracking** — each file maps to one project, so `git blame` tells you exactly who changed what and when.
- **You're managing files in a small number of projects** — for 1–5 projects, separate files are easy to maintain.

If you find yourself copying the same files across many projects, consider [FileSet](../fileset/) instead.
