# Strategic Ignorance

Strategic ignorance is the explicit decision not to track human comprehension for a scope.

It exists because some code should not be reviewed as handwritten implementation. For example, generated clients should usually be governed through the schema or generator configuration, not by endorsing every generated line.

## Good Uses

- generated code whose source spec is reviewed
- vendored dependencies maintained upstream
- snapshots where the fixture generator is the source of truth
- code scheduled for deletion where ownership would waste review time

## Bad Uses

- code nobody wants to own
- brittle critical paths
- security-sensitive behavior
- unfamiliar code that still affects production decisions

## Optional Notes

`.vouchignore` contains patterns only. Comments are allowed for readability, but VOUCH does not parse comments as metadata:

```text
internal/generated/**
vendor/**
```

Teams that want an audit note can use the optional `--reason` flag on `vouch ignore add`. The note is metadata on the ignore record, not syntax inside `.vouchignore`.
