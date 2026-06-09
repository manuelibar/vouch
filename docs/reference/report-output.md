# Report Output

`vouch report` is the single reporting surface for VOUCH state.

## Supported Views

```sh
vouch report --format table
vouch report --person "Ana Torres <ana@example.com>" --format markdown --no-fail
vouch report --path internal/payment --format json --no-fail
vouch report --policy tier-1-payment --format porcelain
```

Reports must support:

- knowledge distribution by person
- knowledge silos, where a scope is endorsed by only one person
- knowledge gaps, where critical scopes are below policy thresholds
- coverage by state
- per-person coverage
- per-path coverage
- per-policy coverage
- threshold comparison against `.vouch.yaml`
- default threshold comparison when no policy is configured

## Coverage States

```text
ignored
unknown/unreviewed
reviewed
endorsed
```

Ignored lines are outside the denominator for unknown coverage unless a report explicitly asks for raw repository totals.

## Table Example

```text
STATE                 LINES   RATIO
ignored                 530   0.08
unknown/unreviewed    3,900   0.59
reviewed              1,250   0.19
endorsed                910   0.14
```

## Porcelain Example

Porcelain output is stable for CI/CD.

```text
vouch.report.version 1
vouch.report.head 9c22e18
vouch.policy tier-1-payment
vouch.scope internal/payment
vouch.lines.total 1260
vouch.lines.ignored 20
vouch.lines.unknown 48
vouch.lines.reviewed 118
vouch.lines.endorsed 1074
vouch.people.total 4
vouch.silos.count 2
vouch.stale.count 0
vouch.gaps.count 1
vouch.threshold.min_reviewed 0.95
vouch.threshold.min_endorsed 0.90
vouch.threshold.max_unknown 0.05
vouch.threshold.min_endorsers 2
vouch.result pass
```

By default, the command exits non-zero when selected thresholds fail. Use `--no-fail` when a skill, dashboard, or artifact-generation job should consume the report even when `result` is `fail`.

## JSON Shape

```json
{
  "version": 1,
  "head": "9c22e18",
  "policy": "tier-1-payment",
  "scope": "internal/payment",
  "coverage": {
    "ignored": 20,
    "unknown": 48,
    "reviewed": 118,
    "endorsed": 1074
  },
  "thresholds": {
    "min_reviewed": 0.95,
    "min_endorsed": 0.9,
    "max_unknown": 0.05,
    "min_endorsers": 2
  },
  "scopes": [
    {
      "path": "internal/payment/webhook.go",
      "startLine": 44,
      "endLine": 63,
      "hash": "sha256:<hash>",
      "state": "endorsed",
      "ignored": false,
      "reviewers": ["Ana Torres <ana@example.com>"],
      "endorsers": ["Ana Torres <ana@example.com>"],
      "policies": ["tier-1-payment"]
    }
  ],
  "staleRecords": [
    {
      "commit": "9c22e18",
      "type": "endorsement",
      "human": "Ana Torres <ana@example.com>",
      "scope": "internal/payment/webhook.go#L44-L63",
      "reason": "recorded content has multiple exact current matches"
    }
  ],
  "result": "pass"
}
```

`scopes` gives agent workflows exact current line ranges, hashes, states, and people. `staleRecords` explains records that could not be rebound to the current tree. Additive fields may appear in JSON, but existing fields remain stable for the same major report version.
