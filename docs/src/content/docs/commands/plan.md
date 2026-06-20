---
title: plan
sidebar:
  order: 2
---

Show diff between YAML and current GitLab state. No mutations are made.

```bash
gh infra plan [path...]
```

## Path

One or more paths can be given. When multiple paths are provided, manifests from all paths are collected and planned together.

| Argument | Example | Behavior |
|----------|---------|----------|
| *(none)* or `.` | `gh infra plan` | All `*.yaml` / `*.yml` in the current directory |
| File | `gh infra plan repos/my-cli.yaml` | That file only |
| Directory | `gh infra plan repos/` | All `*.yaml` / `*.yml` directly under it (subdirectories are ignored) |
| Multiple | `gh infra plan repos/ files/` | Manifests from all listed paths combined |

Overlapping paths (e.g., `.` and `./repos/`) are rejected to prevent duplicate processing.

YAML files that are not gh-infra manifests are silently skipped. Use `--fail-on-unknown` to treat them as errors.

## Flags

| Flag | Description |
|------|-------------|
| `-r, --repo <owner/repo>` | Target a specific project |
| `--ci` | Exit with code 1 if changes detected (useful for CI drift detection) |
| `--fail-on-unknown` | Error on YAML files with unknown Kind (default: silently skip) |

## Examples

```bash
# Plan all YAML files in a directory
gh infra plan ./repos/

# Plan multiple directories at once
gh infra plan ./repos/ ./files/

# Plan a single file
gh infra plan ./repos/my-cli.yaml

# Plan a specific project
gh infra plan ./repos/ --repo babarot/my-cli

# CI drift detection
gh infra plan ./repos/ --ci
```
