---
name: ci-cd
description: >
  CI/CD integration patterns for gh-infra on GitLab: auto-apply on merge,
  scheduled drift detection, self-managed vs central-management layouts, and
  authentication via glab in GitLab CI jobs.
---

# CI/CD Integration

Use this skill when the user wants GitLab CI pipelines around gh-infra. The core pattern is running `gh infra apply` in a GitLab CI job (`.gitlab-ci.yml`) authenticated via the `glab` CLI; gh-infra stores no token of its own.

## Choose A Pattern

- Self-managed: each project owns its own `.gitlab/infra.yaml`
- Central management: one config project manages many target projects

Read:

- Self-managed pipeline: [references/self-managed.md](./references/self-managed.md)
- Central management pipeline: [references/central.md](./references/central.md)

## Common Building Blocks

- `gh infra apply ... --auto-approve` on merge to the default branch
- `gh infra plan ... --ci` on a schedule for drift detection
- `glab` reads `GITLAB_TOKEN` (or the job's `CI_JOB_TOKEN`) for authentication

## Authentication

gh-infra delegates all authentication to `glab`. In GitLab CI, expose a token through the `GITLAB_TOKEN` environment variable so `glab` can authenticate:

```yaml
variables:
  GITLAB_TOKEN: $GITLAB_TOKEN   # CI/CD variable; a project/group access token or PAT
```

- Self-managed single-project jobs may use the pipeline's `CI_JOB_TOKEN`
- Cross-project central management needs a project/group access token (or PAT) with API scope for every managed namespace

## Important Constraints

- gh-infra reads only top-level `*.yaml` / `*.yml` in the target directory
- if manifests are split across `repos/` and `files/`, run once per directory
- `--auto-approve` is required in CI
- `--ci` makes `plan` exit 1 when drift exists

## Typical Flows

- MR review flow: run `plan` on merge requests touching manifests
- Auto-apply flow: run `apply --auto-approve` on merge to the default branch
- Drift detection flow: run `plan --ci` on a schedule

Use both auto-apply and drift detection unless the user explicitly wants review-only behavior.
