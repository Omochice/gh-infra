# Self-Managed

Use this when each project owns its own gh-infra manifest.

Typical layout:

```text
my-project/
  .gitlab/
    infra.yaml
  .gitlab-ci.yml
```

Example pipeline:

```yaml
apply:
  rules:
    - if: '$CI_COMMIT_BRANCH == $CI_DEFAULT_BRANCH'
      changes:
        - .gitlab/infra.yaml
  script:
    - gh infra apply .gitlab/infra.yaml --auto-approve
  variables:
    GITLAB_TOKEN: $GITLAB_TOKEN
```

This is the simplest pattern because a single-project token (or the pipeline's `CI_JOB_TOKEN`) can manage the same project. `glab` consumes `GITLAB_TOKEN` for authentication.
