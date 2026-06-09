# `.vouchignore`

`.vouchignore` declares code that is intentionally outside the knowledge boundary.

## Format

```text
internal/generated/**
vendor/**
```

Rules:

- Patterns use Git-style globs relative to the repository root.
- Empty lines are ignored.
- Comments are allowed for readability, but VOUCH does not interpret them.

## Semantics

Ignored lines are reported as `ignored`, not `unknown/unreviewed`. Scope resolution also marks returned scopes as ignored when they match either `.vouchignore` or a committed ignore record.

Review, endorsement, and withdrawal record creation refuses ignored scopes, including structured JSON payloads from skills. Ignored code must be brought back into scope before it can receive human knowledge records.

Ignoring a path is a knowledge boundary decision. Use it when the team has a different source of truth, such as generated code, vendored dependencies, snapshots, or generated fixtures.

The optional `vouch ignore add --reason <text>` flag stores a note in a Git ignore record. Use `--attach print` to inspect the record before committing it. `.vouchignore` itself remains only a pattern file.

Do not use `.vouchignore` to hide code that still needs ownership.
