# Patterns

## Central Management

Use a dedicated repository when one person or team manages many repositories.

Typical layout:

```text
gitlab-config/
  repos/
  files/
```

Use `Repository` / `RepositorySet` under `repos/` and `FileSet` under `files/`.

## Self-Managed

Use a per-project manifest when each team owns its own settings.

Typical layout:

```text
my-project/
  .gitlab/
    infra.yaml
```

Run `gh infra apply .gitlab/infra.yaml --auto-approve` on merge to the default branch.

## Choosing

Prefer central management when:

- you need org-wide consistency
- one team owns governance
- you want one audit trail

Prefer self-managed when:

- teams own their own project settings
- infra changes should be reviewed alongside code
