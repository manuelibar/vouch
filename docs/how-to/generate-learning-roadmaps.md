# Use The Learning Roadmap Skill

Use the learning roadmap skill to generate a person-specific roadmap for moving from unknown or reviewed code toward endorsement.

## Gather VOUCH Context

```sh
vouch report --person "Ana Torres <ana@example.com>" --policy tier-1-payment --format json --no-fail
vouch scope resolve --scope internal/payment/webhook.go#L1-L200 --policy tier-1-payment --format json
```

The skill uses this context to build an ordered learning path with exact source ranges and hashes.

## Generate A Skill Packet

Ask the learning roadmap skill to emit a `skill-packet` when the next step is an agent-assisted learning session.

The packet should include:

- ordered learning nodes
- exact source paths and LOC ranges
- hashes for each referenced scope
- prerequisite nodes
- evidence commands
- suggested `vouch record review` or `vouch record endorsement` commands

## Generate Markdown

Use Markdown when the roadmap should be reviewed or stored by people outside an agent session.

## Generate JSON

JSON is intended for tooling. It must include the same nodes, source ranges, hashes, prerequisites, goals, evidence commands, and suggested record commands as the packet.
