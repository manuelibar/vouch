# First Knowledge Coverage Walkthrough

This tutorial takes a repository from no VOUCH state to a first report with reviewed, endorsed, unknown, and ignored code.

## 1. Initialize VOUCH

From the repository root:

```sh
vouch init
```

This creates:

- `.vouch.yaml`
- `.vouchignore`
- starter documentation pointers
- a VOUCH-managed `commit-msg` hook for source-change invalidation

Set the human identity used in records:

```sh
vouch config identity set --name "Manuel Ibar" --email "manuel.ibar@gmail.com"
vouch config identity show
```

Agent involvement is always explicit at the record level. Agent-assisted records include `Vouch-Agent: agent-name:model-id`; unaided records include `Vouch-Agent: none`.

## 2. Add A Baseline Policy

Use the Pareto-shaped default policy first:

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

Validate it:

```sh
vouch config validate
```

## 3. Mark Intentional Exclusions

Generated and vendored code should not count against knowledge coverage when the team intentionally reviews a different source of truth.

```text
internal/generated/**
vendor/**
```

List ignored scopes:

```sh
vouch ignore list
```

## 4. Resolve And Record A Branch Diff

Resolve the branch diff:

```sh
vouch scope resolve --base main --head HEAD --format json
```

The default scope is the branch diff between `--base` and `--head`. After the human has reviewed the resolved scopes, record L1 coverage:

```sh
vouch record review --base main --head HEAD
```

To restrict the first session to one file:

```sh
vouch scope resolve --base main --head HEAD --path internal/payment/webhook.go --format json
vouch record review --base main --head HEAD --path internal/payment/webhook.go
```

## 5. Endorse A Scope

After the human can explain and defend a scope, record an endorsement:

```sh
vouch record endorsement --scope internal/payment/webhook.go#L44-L63
```

The default record vehicle is an empty Git commit:

```text
vouch record: payment retry endorsement

Vouch-Record: v1
Vouch-Type: endorsement
Vouch-Human: Manuel Ibar <manuel.ibar@gmail.com>
Vouch-Agent: none
Vouch-Head: 9c22e18
Vouch-Endorsed-Scope: internal/payment/webhook.go#L44-L63 sha256:<hash>
```

## 6. Generate A Report

```sh
vouch report --format table
```

Expected first report shape:

```text
STATE                 LINES   RATIO
ignored                 530   0.08
unknown/unreviewed    3,900   0.59
reviewed              1,250   0.19
endorsed                910   0.14
```

Get a person-specific view:

```sh
vouch report --person "Manuel Ibar <manuel.ibar@gmail.com>" --format markdown --no-fail
```

Generate stable CI output:

```sh
vouch report --policy defaults --format porcelain
```
