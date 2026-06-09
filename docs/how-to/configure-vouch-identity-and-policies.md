# Configure VOUCH Identity And Policies

Use this guide to set the human identity and policy thresholds used by reports and records.

## Configure Human Identity

```sh
vouch config identity set --name "Manuel Ibar" --email "manuel.ibar@gmail.com"
vouch config identity show
```

Identity precedence is:

1. Explicit CLI flags.
2. `.vouch.yaml`.
3. Git `user.name` and `user.email` for human identity only.
4. Error if a required identity remains unknown.

Example explicit override:

```sh
vouch record endorsement \
  --human "Ana Torres <ana@example.com>" \
  --scope internal/payment/webhook.go#L44-L63
```

## Agent Metadata

Agent identity is not configured globally. Each review, endorsement, and withdrawal record must capture `Vouch-Agent` as record metadata:

```text
Vouch-Agent: agent-name:model-id
```

or:

```text
Vouch-Agent: none
```

## Configure Defaults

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
```

The default thresholds compare current final-state LOC coverage. Ignored lines are reported separately and are not counted as unknown.

## Configure Critical Path Policies

```yaml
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

Validate changes:

```sh
vouch config validate
vouch config policy list
```
