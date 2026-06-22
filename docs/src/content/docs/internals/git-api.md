---
title: Commits API & Merge Requests
sidebar:
  order: 4
---

gh-infra writes files to GitLab projects using the **Commits API**, optionally followed by the **Merge Requests API**. All requests are issued through the `glab` CLI; no GraphQL is involved.

## Commits API (single atomic commit)

For every file distribution, gh-infra builds one request to the GitLab Commits API:

```
POST projects/:id/repository/commits
```

The JSON body bundles all file changes into a single atomic commit:

```json
{
  "branch": "main",
  "commit_message": "chore: sync files via gh-infra",
  "actions": [
    { "action": "create", "file_path": ".gitlab/CODEOWNERS", "content": "<base64>", "encoding": "base64" },
    { "action": "update", "file_path": ".gitlab-ci.yml", "content": "<base64>", "encoding": "base64" },
    { "action": "delete", "file_path": "LICENSE" }
  ],
  "start_branch": "main"
}
```

Each entry in `actions` carries an `action` of `create`, `update`, or `delete`. Created and updated content is base64-encoded with `encoding: "base64"`. The whole set lands as one commit regardless of how many files are modified.

The request body is passed to `glab` over stdin with `--input -` and `--method POST`.

## Delivery Methods

The `via` setting on a File/FileSet selects how the commit reaches the project.

### `via: push`

gh-infra commits straight to the default branch. The `branch` field of the request is the default branch, and no merge request is created.

### `via: pull_request`

gh-infra first (re)creates a source branch off the default branch, then commits to it, then opens a merge request:

1. Recreate the source branch — the existing branch is deleted and recreated from the default branch (using `start_branch`) so the planned `create`/`update` actions stay consistent on re-runs.
2. Commit all file changes to that branch via the Commits API.
3. Open a merge request:
   ```
   POST projects/:id/merge_requests
   ```

Deleting and recreating the branch on each run keeps the action set valid: a file planned as `create` will not collide with a leftover copy from a previous run.

## Empty Projects

A freshly created project has no commits yet. GitLab still reports a `default_branch` name for such a project, so gh-infra detects emptiness via the `empty_repo` flag returned by the project API rather than by inspecting the branch.

When `empty_repo` is true, the first Commits API call creates the default branch. The single-commit flow is otherwise unchanged — gh-infra does not need a separate fallback path for empty projects.

```
# Project with existing commits (via: push)
commit abc123: "chore: sync files via gh-infra"
  - .gitlab/CODEOWNERS  (created)
  - .gitlab-ci.yml      (created)
  - LICENSE             (created)

# Empty project — first commit creates the default branch
commit abc123: "chore: sync files via gh-infra"
  - .gitlab/CODEOWNERS  (created)
```

All file changes land in a single commit in every case, with no per-file fallback.
