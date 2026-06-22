# Reconcile And Delivery

## Reconcile

Modes:

- `additive`: create and update only
- `authoritative`: create, update, and delete orphans under the managed directory
- `create_only`: create if missing, never update on apply

Examples:

```yaml
files:
  - path: CODEOWNERS
    content: "* @platform-team"
```

```yaml
files:
  - path: .gitlab/ci
    source: ./templates/ci/
    reconcile: authoritative
```

```yaml
files:
  - path: VERSION
    content: "0.1.0"
    reconcile: create_only
```

## Delivery

`push` performs an atomic multi-file commit via the GitLab Commits API (`POST projects/:id/repository/commits` with an `actions` array):

```yaml
spec:
  via: push
  commit_message: "ci: sync managed files"
```

`pull_request` commits onto a source branch (branched from the default branch) and opens a GitLab merge request (`POST projects/:id/merge_requests`). The literal manifest value stays `pull_request`:

```yaml
spec:
  via: pull_request
  branch: gh-infra/sync
  pr_title: "Sync shared files"
```

The default source branch name is `gh-infra/sync-<id>`. If the source branch already exists, gh-infra updates that merge request.
