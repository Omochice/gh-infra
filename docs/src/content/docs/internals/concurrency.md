---
title: Concurrency Model
---

gh-infra parallelizes API calls across projects to minimize execution time, while maintaining sequential ordering where correctness requires it. This page documents the concurrency design in detail.

## Design Principles

1. **Projects are independent** — operations on different projects never conflict, so they can run in parallel
2. **Settings within a project are ordered** — creating a project must precede setting its description, visibility, etc.
3. **Output order is deterministic** — even though work runs in parallel, plan/apply results are always printed in a consistent order
4. **Concurrency is bounded** — a worker pool limits parallelism (default 10) to stay within GitLab rate limits

## Phase Overview

Every `plan` and `apply` execution follows the same phases:

```mermaid
flowchart LR
    A[Parse YAML] --> B[Fetch current state]
    B --> C[Diff]
    C --> D[Display plan]
    D --> E[Apply]

    style B fill:#4dabf7,stroke:#339af0,color:#fff
    style E fill:#4dabf7,stroke:#339af0,color:#fff
    style C fill:#868e96,stroke:#495057,color:#fff
    style A fill:#868e96,stroke:#495057,color:#fff
    style D fill:#868e96,stroke:#495057,color:#fff
```

Blue = parallelized (per project), Gray = sequential.

## Fetch Phase (plan + apply)

### Project Fetch — `FetchAllChanges`

Fetches the current state of all projects from the GitLab API in parallel.

```mermaid
flowchart TB
    subgraph pool["Worker Pool (max 10 concurrent)"]
        direction TB
        subgraph g1["worker: project-A"]
            a1[glab api projects/:id]
        end
        subgraph g2["worker: project-B"]
            b1[glab api projects/:id]
        end
    end

    pool --> results["Collect results by index"]
```

**Implementation:** `internal/repository/orchestrate.go` via `parallel.Map`

- `parallel.Map` spawns a fixed pool of 10 worker goroutines that pull jobs from a channel
- Each worker calls `Fetcher.FetchRepository()`, which issues a single `glab api projects/:id` call and reads the basic settings (description, visibility, topics, archived)
- Spinner display via `ui.RunRefresh` shows per-project progress (✓/✗)
- Results are written to a pre-allocated slice by index — no mutex needed for the result array itself
- Errors are non-fatal: failed projects are skipped and reported after all fetches complete

### FileSet Fetch — `Processor.Plan`

Fetches current file content for each (fileset, project) pair.

```mermaid
flowchart TB
    subgraph units["Goroutines (one per plan unit)"]
        direction TB
        subgraph u0["fileset=ci, project=group/proj-a"]
            f1[fetch ci.yml] --> d1[diff]
            f2[fetch lint.yml] --> d1
        end
        subgraph u1["fileset=ci, project=group/proj-b"]
            f3[fetch ci.yml] --> d2[diff]
        end
    end
    units --> collect["Collect in order"]
```

**Implementation:** `internal/fileset/fileset.go` `Plan()`

- One goroutine per (fileset × target project) pair
- Each file is read with `glab api projects/:id/repository/files/:file_path?ref=:branch`; the default branch is resolved first because `ref` is required
- Directory listings use `projects/:id/repository/tree` with manual pagination (`per_page=100&page=N`), because `glab api --paginate` concatenates pages into invalid JSON
- Spinner display via `ui.RunRefresh` per target project
- Results collected in order-preserving indexed slice

## Diff Phase

Diffing is **purely sequential and CPU-bound** — no API calls. Each project's desired state is compared against its fetched current state to produce a list of `Change` entries.

The diff runs immediately after each project fetch completes (within the same goroutine), before the fetch goroutine signals done.

## Apply Phase

### Project Apply — `Executor.Apply`

```mermaid
flowchart TB
    subgraph pool["Worker Pool (max 10 concurrent)"]
        direction TB
        subgraph ga["worker: project-A"]
            direction TB
            a1[create project] --> a2[set description]
            a2 --> a3[set visibility]
            a3 --> a4[set topics]
            a4 --> a5[archive]
        end
        subgraph gb["worker: project-B"]
            direction TB
            b1[update description] --> b2[update visibility]
        end
    end

    pool --> flat["Flatten results in order"]
```

**Implementation:** `internal/repository/apply.go` `Apply()` via `parallel.Map`

- Changes are grouped by project name using `groupByName()`
- **Project groups run in parallel** — bounded by worker pool (max 10)
- **Changes within a project run sequentially** — this is critical because:
  - `create project` must complete before any settings can be applied
  - Each basic-setting update targets a project that must already exist
- Description/visibility/topics are updated via `glab api projects/:id` (PUT); archival uses the dedicated archive/unarchive endpoints
- Spinner display shows per-project progress
- Results are collected in a pre-allocated `[][]ApplyResult` by group index, then flattened in order

### FileSet Apply — `Processor.Apply`

```mermaid
flowchart TB
    subgraph pool["Worker Pool (max 10 concurrent)"]
        direction TB
        subgraph ga["worker: project-A (push)"]
            direction TB
            a1[commit via Commits API]
        end
        subgraph gb["worker: project-B (merge request)"]
            direction TB
            b1[recreate source branch] --> b2[commit via Commits API] --> b3[open merge request]
        end
    end
    pool --> flat["Flatten results in order"]
```

**Implementation:** `internal/fileset/fileset.go` `Apply()` via `parallel.Map`

- Changes are grouped by target project using `groupChangesByTarget()`
- **Projects run in parallel** — bounded by worker pool (max 10)
- **Within each project, all operations are sequential** — the Commits API call bundles every file addition/update/deletion into one atomic commit:
  1. For `via: push`, commit straight to the default branch
  2. For `via: pull_request`, recreate the source branch off the default branch, commit, then open a merge request
- A single commit bundles all file changes for one project
- Spinner display shows per-project progress

### Import — `importMultipleRepos`

```mermaid
flowchart TB
    subgraph pool["Worker Pool (max 10 concurrent)"]
        direction TB
        subgraph ga["worker: project-A"]
            a1[FetchRepository] --> a2[ToManifest + Marshal]
        end
        subgraph gb["worker: project-B"]
            b1[FetchRepository] --> b2[ToManifest + Marshal]
        end
    end
    pool --> ordered["Output YAML to stdout in argument order"]
```

**Implementation:** `cmd/import.go` via `parallel.Map`

- Each project is fetched and marshaled to YAML in parallel
- Results stored in indexed slice, output in order after all goroutines complete
- Ensures piped output (`gh infra import a/b c/d > repos.yaml`) is deterministic

## Synchronization Points

| Point | Mechanism | Why |
|-------|-----------|-----|
| Bounded parallelism | `parallel.Map` with worker pool (10 goroutines) | Stay within GitLab rate limits |
| Wait for all fetches | `parallel.Map` blocks until all workers finish | Plan cannot proceed until all projects are fetched |
| Result ordering | Pre-allocated `[]T` by index | Goroutines write to their own slot; no mutex needed |
| Spinner display | `bubbletea.Program` + `p.Send()` | Thread-safe message passing from goroutines to TUI model |
| Spinner → plan output | `tracker.Wait()` | Blocks until all spinners complete before printing plan |

## Error Handling

- **Fetch errors are non-fatal**: a failed project is skipped and reported; other projects continue
- **Apply errors are per-project**: if project-A fails, project-B still applies; errors are collected and reported at the end
- **Import errors are per-project**: failed projects are listed with ⚠ warnings; successful projects are still output

## API Call Budget

The worker pool caps concurrent requests (default 10) to avoid bursts that GitLab may throttle. GitLab applies per-user and per-IP rate limits that vary by instance configuration; bounding concurrency keeps gh-infra comfortably within the defaults of gitlab.com and typical self-managed instances.

### API Calls Per Project (Plan)

During `plan`, each project triggers the following API calls:

| API Call | Count | Notes |
|----------|-------|-------|
| `glab api projects/:id` | 1 | Basic settings: description, visibility, topics, archived |
| `projects/:id/repository/files/:file_path?ref=:branch` | F | One per file (FileSet) |
| `projects/:id/repository/tree` | P | One per page when a directory must be listed |

**Fixed cost per project:** 1 call for basic settings, plus one default-branch resolution when files are read.

**Variable cost:** F (files) + P (tree pages).

:::caution
These estimates cover the **plan phase only**. An `apply` run executes the plan fetch first, then makes additional API calls to mutate state (update settings via `glab api projects/:id`, archive endpoints, and the Commits API for file commits). Budget accordingly.
:::

### Strategies for Large-Scale Usage

If you manage hundreds of projects and approach a rate limit:

- **Split runs across multiple manifest files** — run `plan` on subsets to spread load over time
- **Reduce file count per fileset** — fewer files means fewer file-read API calls

## What Is NOT Parallelized

| Operation | Reason |
|-----------|--------|
| YAML parsing | CPU-bound, fast, no benefit from parallelism |
| Diff computation | CPU-bound, runs within fetch goroutine |
| Plan output rendering | Must be sequential for readable terminal output |
| Confirm prompt | Blocks on user input |
| Settings within a project | API ordering dependencies (create → configure) |
| Commit within a project | Single atomic commit; for merge requests the source branch must be recreated first |
