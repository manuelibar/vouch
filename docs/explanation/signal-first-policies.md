# Signal-First Policies

VOUCH policies are advisory signals before they are gates.

A policy should make risk visible, not reward meaningless endorsement volume. The default baseline is intentionally Pareto-shaped:

```yaml
defaults:
  min_reviewed: 0.80
  min_endorsed: 0.80
  max_unknown: 0.20
  min_endorsers: 1
```

Critical paths can require stricter thresholds:

```yaml
policies:
  - name: tier-1-payment
    paths:
      - internal/payment/**
    min_reviewed: 0.95
    min_endorsed: 0.90
    max_unknown: 0.05
    min_endorsers: 2
```

## Useful Signals

- high unknown coverage in production paths
- code endorsed by only one person
- ignored code in critical paths
- large reviewed-but-unendorsed areas
- policy regressions introduced by a branch

## Poor Signals

- counting stale endorsements as current knowledge
- treating ignored code as covered
- requiring broad endorsement on generated code
- using policies without path-specific risk context

## CI Gates

CI gates should be narrow, team-owned, and reserved for critical paths. A failing VOUCH policy should identify a risk that needs triage; it should not create pressure to endorse code without being ready to own it.

Use broad repository reports for visibility. Use blocking thresholds only when the team agrees the path is important enough to justify the operational cost.
