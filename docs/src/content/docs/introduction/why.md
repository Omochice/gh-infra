---
title: Why gh-infra
sidebar:
  order: 0
---

## The Problem

You have 10, 20, maybe 50 GitLab projects. You want consistent settings across all of them — the same description conventions, visibility, topics, and shared files like CODEOWNERS and LICENSE.

The obvious answer is **Infrastructure as Code**. And for GitLab, that usually means Terraform.

### Why not Terraform?

The [Terraform GitLab Provider](https://registry.terraform.io/providers/gitlabhq/gitlab/latest/docs) works. But for personal or small-team use, it comes with real overhead:

- **State file management** — You need a remote backend (S3, GCS, Terraform Cloud) to store and lock state. Without it, you risk state corruption or conflicts.
- **HCL learning curve** — Another language to learn and maintain. For simple project settings, HCL feels heavy.
- **Provider setup** — Installing the provider, configuring authentication, pinning versions.
- **CI/CD pipeline** — You need a pipeline to run `terraform plan` and `terraform apply`, with credentials for the backend and a GitLab token.
- **State drift** — If someone changes a setting through the GitLab UI, your state file is now out of sync. You need `terraform import` or `terraform refresh` to fix it.

All of this makes sense for managing cloud infrastructure at scale. But for managing **GitLab project settings**, it's too much.

## gh-infra's Approach

gh-infra takes a different path:

- **YAML instead of HCL** — Declare what your projects should look like in plain YAML. No new language to learn.
- **No state file** — GitLab itself is the source of truth. Every `plan` fetches the live state and diffs directly. There's nothing to store, lock, or lose.
- **`plan` before `apply`** — See exactly what will change before it happens. Review the diff, then apply with confidence.
- **No token to manage** — gh-infra never stores a token. Authentication is fully delegated to `glab` — whatever `glab auth login` configured. If you can run `glab`, you can run `gh infra`.

### Comparison

| | Terraform | gh-infra |
|---|---|---|
| Language | HCL | YAML |
| State file | Required (remote backend) | None |
| Preview changes | `terraform plan` | `gh infra plan` |
| Authentication | Provider config + token | `glab auth` (already set up) |
| State drift | Manual import/refresh | Automatic (always fetches live state) |
| Setup time | 30+ minutes | 1 command |

## Who is it for?

- **Individual developers** managing personal projects
- **Small teams** that want consistent project settings without Terraform overhead
- **Groups** that need to distribute shared files (LICENSE, CODEOWNERS, CI config) across many projects
- Anyone who thinks "I just want to change a project setting in code" shouldn't require a state backend

Ready to try it? Head to [Getting Started](../getting-started/).
