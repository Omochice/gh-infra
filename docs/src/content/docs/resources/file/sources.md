---
title: File Sources
sidebar:
  order: 1
---

Each file entry specifies **where the content comes from** via `content` (inline) or `source` (external). There are four source types.

## Inline Content

Write the file content directly in YAML. Best for short files like CODEOWNERS or security policies.

```yaml
files:
  - path: CODEOWNERS
    content: |
      * @babarot
```

Inline content can also use `<% %>` template syntax to customize values per project:

```yaml
files:
  - path: go.mod
    content: |
      module gitlab.com/<% .Repo.FullName %>
      go 1.24.0
```

See [Templating](../templating/) for details on built-in variables, custom vars, and compatibility with other template systems.

## Local File

Read content from a file on disk. Paths are resolved relative to the YAML file's location.

```yaml
files:
  - path: LICENSE
    source: ./templates/LICENSE
```

## Local Directory

Sync an entire directory. A trailing slash on the source indicates a directory. All files under it are expanded with paths relative to `path`.

```yaml
files:
  - path: ci/
    source: ./templates/ci/
```

For example, if `./templates/ci/` contains `build.yml` and `deploy.yml`, this creates `ci/build.yml` and `ci/deploy.yml` in the target project.

Add `reconcile: authoritative` to delete files in the target directory that don't exist in the source:

```yaml
files:
  - path: ci/
    source: ./templates/ci/
    reconcile: authoritative
```

See [Reconcile](../reconcile/) for details.

## GitLab Project

Pull files directly from another GitLab project using the `gitlab://` scheme. This is useful when a central "shared-config" project holds your templates — no need to clone it locally.

The format is:

```
gitlab://<namespace>/<project>/<path>          # file (default branch)
gitlab://<namespace>/<project>/<path>/         # directory (trailing slash)
gitlab://<namespace>/<project>/<path>@<ref>    # file pinned to tag/branch
```

A source without `@ref` resolves the project's default branch. Authentication is delegated to `glab`.

### Single file

```yaml
files:
  - path: .goreleaser.yaml
    source: gitlab://my-org/shared-config/.goreleaser.yaml
```

### Directory

A trailing slash fetches **all files** in the directory, including subdirectories (recursively).

```yaml
files:
  # Sync all CI config from the shared-config project
  - path: ci/
    source: gitlab://my-org/shared-config/ci/
```

For example, if `ci/` in the source project contains:

```
ci/
├── build.yml
├── deploy.yml
└── checks/
    └── lint.yml
```

This creates `ci/build.yml`, `ci/deploy.yml`, and `ci/checks/lint.yml` in the target project.

Like local directories, `reconcile: authoritative` works with GitLab directory sources to delete orphan files. See [Reconcile](../reconcile/).

### Pinning to a version

By default, `gitlab://` fetches from the default branch. Append `@ref` to pin to a specific tag, branch, or commit:

```yaml
files:
  # Pin to a release tag
  - path: ci/build.yml
    source: gitlab://my-org/shared-config/ci/build.yml@v1.0.0

  # Pin to a branch
  - path: CODEOWNERS
    source: gitlab://my-org/shared-config/CODEOWNERS@main

  # Pin to a commit SHA
  - path: Makefile
    source: gitlab://my-org/shared-config/Makefile@a1b2c3d
```

:::tip
Pin to a tag (e.g., `@v1.0.0`) in production to avoid unexpected changes when the source project is updated. Use an unpinned reference during development to always get the latest.
:::

### Combining with other source types

You can mix `gitlab://` sources with local and inline sources in the same manifest:

```yaml
files:
  # From GitLab
  - path: ci/
    source: gitlab://my-org/shared-config/ci/

  # From local file
  - path: LICENSE
    source: ./templates/LICENSE

  # Inline
  - path: CODEOWNERS
    content: |
      * @babarot
```

## Keeping Content DRY with YAML Anchors

Use YAML anchors to avoid duplicating inline content within a single file:

```yaml
_templates:
  codeowners: &codeowners |
    * @babarot

  license: &license |
    MIT License
    Copyright (c) 2025 babarot

spec:
  files:
    - path: CODEOWNERS
      content: *codeowners
    - path: LICENSE
      content: *license
```

:::note
YAML anchors work within a single document only. They cannot cross document boundaries (`---`) or file boundaries — this is a YAML spec limitation. If you need to share content across files, use `source` to reference a local file instead.
:::
