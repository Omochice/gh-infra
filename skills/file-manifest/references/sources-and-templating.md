# Sources And Templating

## Source Types

Inline content:

```yaml
files:
  - path: CODEOWNERS
    content: |
      * @username
```

Local file:

```yaml
files:
  - path: LICENSE
    source: ./templates/LICENSE
```

Local directory:

```yaml
files:
  - path: .gitlab/ci
    source: ./templates/ci/
```

GitLab source:

```text
gitlab://<namespace>/<project>/<path>
gitlab://<namespace>/<project>/<path>/
gitlab://<namespace>/<project>/<path>@<ref>
```

A source without `@ref` resolves the project's default branch. Pin GitLab sources in production.

## Templating

gh-infra uses `<% %>`.

Built-in variables:

- `<% .Repo.Name %>`
- `<% .Repo.Owner %>`
- `<% .Repo.FullName %>`

Custom vars:

```yaml
files:
  - path: Makefile
    source: ./templates/Makefile
    vars:
      binary_name: "<% .Repo.Name %>"
```

Two-pass expansion:

1. `vars` values may reference `.Repo`
2. file content may reference `.Repo` and `.Vars`

Undefined variables are errors.
