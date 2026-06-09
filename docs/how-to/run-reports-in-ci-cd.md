# Run Reports In CI/CD

Use `vouch report --format porcelain` in automation. Porcelain output is the stable machine-readable contract.

Treat CI checks as team-level risk controls. Start with reports as artifacts, then add blocking thresholds only for critical paths where the team has agreed on the policy.

## Check Default Thresholds

```sh
vouch report --format porcelain
```

Example:

```text
vouch.report.version 1
vouch.report.head 9c22e18
vouch.policy defaults
vouch.scope repo
vouch.lines.total 6590
vouch.lines.ignored 530
vouch.lines.unknown 3900
vouch.lines.reviewed 1250
vouch.lines.endorsed 910
vouch.threshold.min_reviewed 0.80
vouch.threshold.min_endorsed 0.80
vouch.threshold.max_unknown 0.20
vouch.threshold.min_endorsers 1
vouch.result fail
```

## Check A Critical Policy

```sh
vouch report --policy tier-1-payment --format porcelain
```

## Check A Path

```sh
vouch report --path internal/payment --format porcelain
```

## CI Failure Rule

The command exits non-zero when a selected policy fails. CI should archive the full Markdown report as an artifact:

```sh
vouch report --policy tier-1-payment --format markdown --no-fail > vouch-report.md
vouch report --policy tier-1-payment --format porcelain
```

Avoid wiring broad repository coverage directly to release blocking. A failed policy should trigger triage, pairing, review, or a documented risk decision.
