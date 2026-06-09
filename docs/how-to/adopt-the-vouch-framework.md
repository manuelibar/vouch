# Adopt The VOUCH Framework

Use this guide to introduce VOUCH to a repository without turning it into a vanity metric.

## 1. Name The Knowledge Boundary

Decide which code the team expects humans to endorse line by line.

Include:

- production business logic
- security-sensitive behavior
- data migration and reconciliation code
- incident-prone integrations
- critical entrypoints and dependency paths

Exclude only when there is a better source of truth, such as a schema, generator, upstream dependency, or fixture generator.

## 2. Configure Human Identity

Set the human identity used in records:

```sh
vouch config identity set --name "Manuel Ibar" --email "manuel.ibar@gmail.com"
vouch config identity show
```

Agent identity is not configured globally. Each record stores the agent used for that record in `Vouch-Agent`, or `none` when no agent participated.

## 3. Document Strategic Ignorance

Add intentional exclusions to `.vouchignore`:

```text
internal/generated/**
vendor/**
```

Review the ignore file as a boundary list. If the team wants audit notes, use `vouch ignore add --reason`, but do not make reasons part of the `.vouchignore` format.

## 4. Start With A Baseline Report

Run a report before adding policy pressure:

```sh
vouch report --format table
```

Use the first report to learn the shape of the codebase:

- where unknown code is concentrated
- which critical paths have no endorser
- which ignored scopes overlap critical paths
- which areas are reviewed but not endorsed

## 5. Review Before Endorsing

Use review records for exposure:

```sh
vouch scope resolve --base main --head HEAD --format json
vouch record review --base main --head HEAD
```

Use endorsement only when the human can explain the behavior and likely failure modes:

```sh
vouch record endorsement --scope internal/payment/webhook.go#L44-L63
```

Direct record commands are suitable for unaided records:

```text
Vouch-Agent: none
```

For agent-assisted sessions, use a skill that writes record metadata through `vouch record create --from-json`:

```text
Vouch-Agent: agent-name:model-id
```

## 6. Use Agents In Inquiry Mode

An agent-assisted session should help the human build a mental model.

Ask the agent to:

- map call paths and dependencies
- explain data flow
- identify edge cases
- propose evidence commands
- challenge the human with questions
- summarize unresolved gaps

Do not treat the agent's answer as endorsement. The endorsement belongs to the human who is willing to stand behind the scope as a knowledge holder.

## 7. Add Critical Policies Last

After the team has a baseline, add narrow policies for the paths where missing knowledge is costly:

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

Use broad defaults as advisory signals. Reserve strict thresholds for critical paths.

## 8. Watch For Gaming

VOUCH becomes harmful when endorsement numbers become individual targets.

Healthy signs:

- people withdraw endorsements when confidence changes
- ignored scopes are explicit and reviewed
- reports trigger pairing and learning work
- critical policies are discussed as team risk

Unhealthy signs:

- people endorse code they cannot explain
- managers compare endorsement counts between people
- ignore rules hide uncomfortable code
- CI failures are fixed by rubber-stamping records

## 9. Maintain Current State

Treat VOUCH as a living signal.

When logic changes, review or endorse the affected scope again. When a record cannot be rebound safely, accept that it is stale. When one person is the only endorser for critical code, plan transfer before the risk becomes an incident.
