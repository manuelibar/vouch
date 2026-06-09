# Use The Transfer Roadmap Skill

Use the knowledge-transfer skill to compare knowledge between people and build a knowledge-transfer plan.

## Gather VOUCH Context

```sh
vouch report --person "Manuel Ibar <manuel.ibar@gmail.com>" --path internal/payment --policy tier-1-payment --format json --no-fail
vouch report --person "Ana Torres <ana@example.com>" --path internal/payment --policy tier-1-payment --format json --no-fail
vouch scope resolve --path internal/payment --policy tier-1-payment --format json
```

The plan should prioritize:

- scopes endorsed by the source person and unknown to the target person
- policy-critical gaps
- knowledge silos where only one person endorses the lines
- entrypoints before leaf implementation details

## Generate A Pairing Packet

Ask the knowledge-transfer skill to emit a `skill-packet` when the output should drive an agent-assisted pairing session.

The packet should include suggested session order, prerequisite nodes, evidence commands, and target `vouch record endorsement` commands for the receiving person.
