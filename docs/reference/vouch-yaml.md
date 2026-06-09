# `.vouch.yaml`

`.vouch.yaml` configures human identity defaults, record attachment behavior, and advisory policy thresholds.

## Example

```yaml
version: 1
default_base: main

identity:
  name: Manuel Ibar
  email: manuel.ibar@gmail.com

records:
  default_attach: empty-commit

maintenance:
  invalidate_on_commit: true

defaults:
  min_reviewed: 0.80
  min_endorsed: 0.80
  max_unknown: 0.20
  min_endorsers: 1

policies:
  - name: tier-1-payment
    paths:
      - internal/payment/**
    entrypoints:
      - internal/payment/webhook.go
    min_reviewed: 0.95
    min_endorsed: 0.90
    max_unknown: 0.05
    min_endorsers: 2
```

## Fields

`version` is required and must be `1`.

`default_base` is the default base revision for branch-diff commands.

`identity` sets the default human identity. Git `user.name` and `user.email` may be used only if this section and explicit flags are absent.

`records.default_attach` controls how records are attached when commands do not pass `--attach`. Valid values are `empty-commit`, `amend`, and `print`.

`maintenance.invalidate_on_commit` controls whether the repository expects the VOUCH commit hook to append source-change invalidation trailers. When it is `true`, `vouch init` installs the hook and `vouch config validate` reports a missing or outdated local hook.

`defaults` defines the baseline advisory policy.

`policies` defines stricter named policies for critical paths and entrypoints.

## Default Policy

```yaml
defaults:
  min_reviewed: 0.80
  min_endorsed: 0.80
  max_unknown: 0.20
  min_endorsers: 1
```

The default policy is applied when no named policy matches or when reports explicitly select `--policy defaults`.
