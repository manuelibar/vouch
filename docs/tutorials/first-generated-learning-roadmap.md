# First Generated Learning Roadmap

This tutorial generates a temporary learning packet for one person and one entrypoint.

## 1. Choose The Human And Entry Point

The learning roadmap skill compares the target person's current coverage against the selected scope, policies, and dependency graph.

It gathers VOUCH context with commands such as:

```sh
vouch report --person "Ana Torres <ana@example.com>" --format json --no-fail
vouch scope resolve --scope internal/payment/webhook.go#L1-L200 --format json
```

## 2. Inspect The Packet

The packet is skill-shaped:

```text
learn-payment-webhook/
+-- SKILL.md
`-- references/
    +-- payment-webhook-entrypoint.md
    +-- retry-path.md
    +-- refund-reconciliation.md
    `-- outbound-events.md
```

`SKILL.md` is the graph frontier. It orders the learning path and links to flat files in `references/`.

Each reference includes:

- exact source paths and LOC ranges
- content hashes for the referenced lines
- prerequisite nodes
- learning goals
- evidence commands
- suggested `vouch record endorsement` commands

## 3. Use The Packet In A Session

Open `SKILL.md` first and follow the linked references. The intended loop is explain-then-evaluate:

1. The agent explains a node using only the packet and source.
2. The human asks questions.
3. The human runs evidence commands.
4. The human explains the behavior back.
5. The human records review or endorsement.

Suggested endorsement commands are included in the references, for example:

```sh
vouch record endorsement \
  --human "Ana Torres <ana@example.com>" \
  --scope internal/payment/webhook.go#L44-L63 \
  --attach empty-commit
```

## 4. Produce A Markdown Roadmap Instead

Ask the learning roadmap skill to emit Markdown when the roadmap should be reviewed or stored by people outside an agent session.
