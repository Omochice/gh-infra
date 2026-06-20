---
title: Overview
sidebar:
  order: 0
---

gh-infra manages GitLab infrastructure through four resource kinds, organized in two pairs:

| | 1 project | N projects |
|---|---|---|
| **Project settings** | [Repository](../repository/) | [RepositorySet](../repository-set/) |
| **File management** | [File](../file/) | [FileSet](../fileset/) |

The single-project resource (`Repository`, `File`) manages one project in detail. The set resource (`RepositorySet`, `FileSet`) applies shared configuration across multiple projects — each entry can override specific values.

`Repository` manages a project's basic settings: description, visibility, archived state, and topics.

## Common Structure

All resources share the same top-level structure:

```yaml
apiVersion: gh-infra/v1
kind: <Repository | RepositorySet | File | FileSet>
metadata:
  owner: <gitlab-namespace>
  name: <project-name>       # single-project resources only

spec:
  # Resource-specific fields
```

`metadata.owner` is a GitLab namespace (a user or a group); for projects under a nested group, use the full group path.

### Metadata

| Resource | `metadata.owner` | `metadata.name` | Identifies |
|---|---|---|---|
| **Repository** | required | required | A single project (`owner/name`) |
| **File** | required | required | A single project (`owner/name`) |
| **RepositorySet** | required | — | All projects listed in `repositories` |
| **FileSet** | required | — | All projects listed in `repositories` |

## File Organization

You can organize YAML files however you like. gh-infra accepts a file or directory path:

```bash
gh infra plan ./repos/           # All YAML files in the directory
gh infra plan ./repos/my-cli.yaml  # A single file
```

Multiple resource kinds can coexist in the same directory. gh-infra processes each file based on its `kind`.

### Multi-Document YAML

A single YAML file can contain multiple documents separated by `---`. This lets you group related resources together without creating separate files:

```yaml
apiVersion: gh-infra/v1
kind: Repository
metadata:
  name: my-app
  owner: my-org
spec:
  description: "Application project"
  visibility: public
---
apiVersion: gh-infra/v1
kind: File
metadata:
  name: my-app
  owner: my-org
spec:
  files:
    - path: CODEOWNERS
      content: |
        * @my-org/platform
  via: push
```

You can mix any resource kinds within a single file. Each document is parsed independently, so they do not share YAML anchors or other state.

:::tip
Multi-document YAML works well for pairing a Repository with its File resource — everything about a single project lives in one place.
:::
