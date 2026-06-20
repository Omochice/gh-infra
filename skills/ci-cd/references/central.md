# Central Management

Use this when one project manages many target projects.

Typical layout:

```text
gitlab-config/
  repos/
  files/
  .gitlab-ci.yml
```

Auto-apply example:

```yaml
apply:
  rules:
    - if: '$CI_COMMIT_BRANCH == $CI_DEFAULT_BRANCH'
      changes:
        - repos/**/*
        - files/**/*
  script:
    - gh infra apply ./repos/ --auto-approve
    - gh infra apply ./files/ --auto-approve
  variables:
    GITLAB_TOKEN: $GITLAB_TOKEN
```

Drift detection example (run as a scheduled pipeline):

```yaml
drift:
  rules:
    - if: '$CI_PIPELINE_SOURCE == "schedule"'
  script:
    - gh infra plan ./repos/ --ci
    - gh infra plan ./files/ --ci
  variables:
    GITLAB_TOKEN: $GITLAB_TOKEN
```

Use a project/group access token (or PAT) with API scope for every managed namespace. The pipeline's `CI_JOB_TOKEN` cannot manage other projects.
