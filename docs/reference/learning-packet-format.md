# Learning Packet Format

The learning roadmap skill produces a temporary skill-shaped packet optimized for an agent-assisted learning session.

## Directory Shape

```text
learn-payment-webhook/
+-- SKILL.md
`-- references/
    +-- payment-webhook-entrypoint.md
    +-- retry-path.md
    +-- refund-reconciliation.md
    `-- outbound-events.md
```

`SKILL.md` is the graph frontier. `references/` is flat. Markdown links represent graph edges.

## `SKILL.md`

`SKILL.md` must include:

- packet title
- target person
- scope and policy
- ordered learning nodes
- links to reference files
- stop conditions
- evidence expectations

## Reference Files

Each reference file must include:

- exact source paths
- LOC ranges
- content hashes
- prerequisite nodes
- learning goals
- evidence commands
- suggested `vouch record endorsement` commands

Example:

```markdown
# Retry Path

Source:
- internal/payment/webhook.go#L44-L63 sha256:<hash>
- internal/payment/retry.go#L10-L41 sha256:<hash>

Prerequisites:
- [Payment Webhook Entrypoint](payment-webhook-entrypoint.md)

Learning Goals:
- Explain when retries are scheduled.
- Explain which errors are terminal.

Evidence Commands:
- go test ./internal/payment -run TestWebhookRetry
- git show HEAD -- internal/payment/webhook.go

Suggested Endorsement:
`vouch record endorsement --human "Ana Torres <ana@example.com>" --scope internal/payment/webhook.go#L44-L63`
```

The packet should minimize agent exploration by carrying enough source map, prerequisite, and evidence context for explain-then-evaluate sessions.
