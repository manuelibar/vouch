---
name: knowledge-transfer
description: Build VOUCH knowledge-transfer plans by comparing source and target people. Use for offboarding, notice-period transfer, vacation handoff, silo reduction, or pairing plans driven by exact VOUCH coverage.
---

# VOUCH Knowledge Transfer

Compare two people’s current VOUCH coverage and produce a knowledge-transfer plan. The source person may teach; the target person must explicitly review or endorse before records are written.

## Gather Context

Run:

```sh
vouch report --person "Source <source@example.com>" --path path/or/glob --policy policy-name --format json --no-fail
vouch report --person "Target <target@example.com>" --path path/or/glob --policy policy-name --format json --no-fail
vouch scope resolve --path path/or/glob --policy policy-name --format json
vouch config policy list --format json
```

If the user gives a notice period, available hours, calendar constraints, or required meeting cadence, include them as planning constraints. Use calendar or scheduling tools only when the user explicitly asks and the tool is available.

For deterministic source-target comparison, use the included script:

```sh
go run scripts/build_transfer_plan.go \
  --source-report .vouch/reports/source.json \
  --target-report .vouch/reports/target.json \
  --source "Source <source@example.com>" \
  --target "Target <target@example.com>" \
  --out .vouch/packets/transfer-plan.json \
  --format json
```

Use `--format markdown` when the plan should be reviewed by people. The script compares current scopes at the same report head and exits if source and target reports do not match.

## Prioritize Transfer

Rank nodes by:

1. Source endorsed and target unknown.
2. Single-person silos where source is the only endorser.
3. Policy-critical gaps and entrypoints.
4. High fan-in dependencies before leaf scopes.
5. Reviewed-but-not-endorsed target scopes that need confidence building.

Exclude ignored scopes unless the user asks for raw inventory.

## Plan Format

For each node, include:

- exact source scope and hash
- source state and target state
- why the node matters
- prerequisite nodes
- suggested pairing/evidence commands
- suggested target record command

Suggested target command:

```sh
vouch record endorsement --human "Target <target@example.com>" --scope path/to/file.go#L10-L40 --attach empty-commit
```

When asked for a `skill-packet`, create `.vouch/packets/transfer-<topic>/SKILL.md` plus flat `references/` files using the same node fields.

## Output Rules

- Do not assume authorship is endorsement.
- Prefer the included script when source and target report JSON are available.
- Do not transfer endorsements automatically.
- Identify risks as scopes and policies, not personal performance rankings.
- If source and target reports use different heads, stop and re-run both reports at the same repository state.
