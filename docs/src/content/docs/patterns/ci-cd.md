---
title: CI/CD Integration
sidebar:
  order: 2
---

gh-infra is designed to run in CI. The two most common patterns are **auto-apply on merge** and **scheduled drift detection**. Both work with either [central](../central/) or [self-managed](../self-managed/) setups.

## Auto-Apply on Merge

Automatically apply infrastructure changes when YAML files are merged to the default branch. This ensures the live GitLab state always matches the declared state.

```yaml
# .gitlab-ci.yml
infra-apply:
  rules:
    - if: $CI_COMMIT_BRANCH == $CI_DEFAULT_BRANCH
      changes:
        - "repos/**/*"
        - "files/**/*"
  script:
    - gh infra apply ./repos/ --auto-approve
```

The `--auto-approve` flag skips the interactive confirmation prompt, which is required in non-interactive environments like CI.

## Authentication

gh-infra never stores a token. Authentication is fully delegated to the `glab` CLI, so the runner must have `glab` authenticated before gh-infra runs.

In GitLab CI, the simplest approach is to authenticate `glab` with the job's `CI_JOB_TOKEN` or a project/group access token exposed as a CI/CD variable:

```yaml
infra-apply:
  before_script:
    - glab auth login --hostname gitlab.com --token "$GLAB_TOKEN"
```

### Self-Managed (single project)

A token scoped to the single project where the pipeline runs is sufficient. It needs permission to update that project's settings and push commits.

### Central Management (multiple projects)

A token scoped to a single project **cannot access other projects**. You need a token with broader reach:

- **Group access token** — Created on the group that owns the target projects, granting the `api` scope and at least the Maintainer role so settings can be updated.
- **Personal access token** — A token with the `api` scope belonging to a user who is a member of every target project.

Store the token as a masked, protected CI/CD variable (e.g., `GLAB_TOKEN`) and use it to authenticate `glab` in `before_script`.

:::caution
Grant the token the minimum scope and role required. A group access token scoped to only the projects you manage is preferable to a broadly scoped personal token.
:::

## Drift Detection

Run `plan` on a schedule to detect when the live GitLab state has drifted from your YAML — for example, when someone changes a setting through the GitLab UI.

```yaml
# .gitlab-ci.yml
infra-drift:
  rules:
    - if: $CI_PIPELINE_SOURCE == "schedule"
  script:
    - gh infra plan ./repos/ --ci
```

Configure a pipeline schedule in the GitLab project settings to run this job on a cadence (for example, every Monday morning).

The `--ci` flag makes `plan` exit with code 1 if any changes are detected. This turns the job into a pass/fail check that you can wire up to notifications or use as a required check.

## Combining Both

For a complete setup, use both jobs together:

- **Auto-apply** keeps the live state in sync after intentional changes
- **Drift detection** catches unintentional changes made outside of gh-infra

This gives you confidence that the YAML files are the true source of truth — not just a snapshot that may have drifted.
