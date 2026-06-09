---
name: teacher
description: Generate person-specific VOUCH learning packets and roadmaps from CLI report and scope JSON. Use for onboarding, return-from-vacation catch-up, re-endorsement planning, or moving unknown/reviewed scopes toward human endorsement.
---

# VOUCH Teacher

Teach a person the source areas they do not currently know according to VOUCH state. The output may be Markdown, JSON, or a temporary skill-shaped packet. Do not create endorsements; suggest exact CLI commands for the human to run after review.

## Gather Context

Run the stable CLI APIs:

```sh
vouch report --person "Name <email@example.com>" --format json --no-fail
vouch report --person "Name <email@example.com>" --policy policy-name --format json --no-fail
vouch scope resolve --policy policy-name --format json
vouch ignore list --format json
vouch config policy list --format json
```

Use report `scopes` as the source of current state. Treat `unknown/unreviewed` as the default learning target, `reviewed` as re-evaluation debt, `endorsed` as already known for that person, and `ignored` as outside the roadmap unless the user asks for raw inventory.

For deterministic packet generation, use the included script:

```sh
go run scripts/build_learning_packet.go \
  --report .vouch/reports/person-report.json \
  --out .vouch/packets/learn-topic \
  --person "Name <email@example.com>" \
  --title "Topic Learning Roadmap" \
  --force
```

The script writes `SKILL.md`, flat `references/`, and `plan.json`. Use it when the user asks for a packet, onboarding roadmap, or re-endorsement path that should be reproducible.

## Prioritize Nodes

Order the roadmap by:

1. Policy-critical gaps and entrypoints.
2. Scopes changed since the person last endorsed them, now reported as unknown.
3. Single-person silos that need a second endorser.
4. Dependencies required to understand entrypoints.
5. Leaf implementation details.

When source dependency order is unclear, inspect source locally and cite the commands used. Keep the packet honest about inferred dependencies.

## Packet Shape

When asked for a `skill-packet`, create:

```text
.vouch/packets/learn-<topic>/
+-- SKILL.md
`-- references/
    +-- 01-entrypoint.md
    +-- 02-dependency.md
```

`SKILL.md` must include target person, scope/policy, ordered nodes, stop conditions, and links to references. Each reference must include exact source paths, line ranges, hashes, prerequisite nodes, learning goals, evidence commands, and suggested VOUCH record commands.

Reference template:

```markdown
# Node Title

Source:
- path/to/file.go#L10-L40 sha256:...

Prerequisites:
- None

Learning Goals:
- Explain the behavior this scope owns.

Evidence Commands:
- go test ./...
- git show HEAD -- path/to/file.go

Suggested Record:
`vouch record endorsement --human "Name <email@example.com>" --scope path/to/file.go#L10-L40 --attach empty-commit`
```

## Output Rules

- Use exact hashes and ranges from `vouch` output.
- Prefer the included script when report JSON is available and the task is roadmap generation.
- Do not rank people by volume; frame gaps as team risk.
- Keep suggested commands non-destructive unless the user asks to record immediately.
- Re-run `vouch report --format json --no-fail` if the worktree or records changed during the session.
