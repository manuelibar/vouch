---
id: 05062026-vouch-mvp-prd
type: prd
title: VOUCH MVP Product Requirements
status: draft
created: 2026-06-05
updated: 2026-06-05
---

# VOUCH MVP Product Requirements

## Problem

Teams regularly know which tests pass, which files changed, and who approved a pull request. They rarely know who currently endorses each critical line of code as a knowledge holder.

This creates hidden risk:

- code can be merged without durable knowledge ownership
- critical paths can depend on one person's memory
- generated or vendored code can distort coverage signals
- review history can become stale after edits, renames, and line moves
- onboarding produces informal notes that do not connect back to exact LOC

VOUCH addresses this by tracking line-level human knowledge coverage over the current final state of a repository.

## Goals

- Track reviewed, endorsed, unknown, and ignored LOC.
- Derive current state per `(person, file, line)` from Git history.
- Use ordinary Git commits with structured trailers as the canonical ledger.
- Expose agent-agnostic CLI primitives for scope resolution, record creation, ignore handling, and reporting.
- Define skills for agent-assisted review, learning, and transfer workflows.
- Generate useful reports for people, paths, policies, and CI/CD.
- Keep the first CLI small enough to implement as a Go command-line tool.

## Non-Goals

- VOUCH does not replace code review.
- The core CLI does not orchestrate agent sessions.
- VOUCH does not treat agents as knowledge holders.
- VOUCH does not require external databases for the MVP.
- VOUCH does not track sub-line semantic claims.
- VOUCH does not certify correctness or test coverage.
- VOUCH does not require ignore reasons in `.vouchignore`.

## Personas

Maintainer:
Uses VOUCH to see whether critical code has enough current human ownership before merge or release.

Reviewer:
Records reviewed or endorsed scopes after a human review, pairing session, or agent-assisted skill.

New team member:
Uses a VOUCH learning roadmap skill to follow a guided roadmap from entrypoints to dependencies.

Skill author:
Builds agent workflows on top of stable VOUCH CLI JSON and porcelain output.

Engineering manager:
Uses reports to find silos, gaps, and transfer priorities.

CI owner:
Uses stable porcelain output to gate critical policies without parsing human reports.

## Success Criteria

- A repository can initialize VOUCH with `vouch init`.
- `vouch init` can install or repair the local commit hook needed for automatic source-change invalidation.
- A person can record L1 reviewed LOC for a branch diff.
- A person can record L2 endorsed LOC for explicit scopes.
- A commit that changes tracked source lines can invalidate current review and endorsement state for affected final-state lines.
- Agent-assisted records always identify the agent; unaided records write `Vouch-Agent: none`.
- Reports show ignored, unknown, reviewed, and endorsed coverage.
- Reports can identify knowledge silos and policy gaps.
- CI can consume stable porcelain output and fail on policy violations.
- CLI JSON output can provide skills with exact paths, LOC ranges, hashes, ignored status, policies, and current coverage.
- The review session skill can guide a human through a branch or scope and then call CLI record APIs.
- The learning roadmap skill can generate a packet with exact paths, LOC ranges, hashes, prerequisites, evidence commands, and suggested endorsements.
- The transfer roadmap skill can compare two people and generate a knowledge-transfer roadmap.

## Core Model

VOUCH tracks final-state LOC knowledge coverage.

The least endorsement unit is one complete line.

Current state is derived per `(person, file, line)` from Git history and the current source tree.

States:

- L0 `unknown/unreviewed`: no current valid review or endorsement exists.
- L1 `reviewed`: the person reviewed the line but does not endorse it.
- L2 `endorsed`: the person endorses the line as a knowledge holder.
- `ignored`: the line is intentionally outside the knowledge boundary.

Multiple people can independently review or endorse the same LOC. Later valid records supersede earlier records for the same `(person, file, line)`. Historical records remain in Git; only current interpretation changes.

## CLI API

### `vouch init`

Creates starter `.vouch.yaml`, `.vouchignore`, documentation pointers, and the VOUCH-managed Git commit hook.

```text
vouch init
vouch init --no-hooks
vouch init --repair
```

By default, `vouch init` installs or updates a managed `commit-msg` hook that records source-change invalidations for affected final-state lines. Use `--no-hooks` when another hook manager will call the VOUCH invalidation command itself. Use `--repair` to re-create missing starter files and update an outdated managed hook without changing existing policy decisions.

If a non-managed `commit-msg` hook already exists, `vouch init` must not overwrite it. It may add a managed block only when it can do so safely; otherwise it should report the hook command that the existing chain must call.

### `vouch config`

```sh
vouch config identity set --name <name> --email <email>
vouch config identity show
vouch config policy list
vouch config validate
```

Identity precedence:

1. Explicit CLI flags.
2. `.vouch.yaml`.
3. Git `user.name` and `user.email` for human identity only.
4. Error if a required identity remains unknown.

### Agent And Skill Boundary

The core CLI is agent-agnostic. It never selects an agent, starts an agent session, asks review questions, or generates learning and transfer roadmaps.

Agent-required workflows live in skills. A skill may use any agent runtime, but it must interact with VOUCH through stable CLI inputs and outputs. The CLI supplies source scopes, hashes, current coverage, ignore state, policies, and record-writing primitives. The skill supplies orchestration, questions, explanations, roadmaps, and evidence suggestions.

Each review, endorsement, and withdrawal record captures `Vouch-Agent` as record metadata in the record payload: `<name>:<model>` when an agent participated, or `none` when no agent participated. Agent output is advisory; human endorsements remain human-authored.

### `vouch scope`

Resolves explicit scopes, branch diffs, paths, and line filters into canonical line ranges with hashes. This is the primary source-map API for skills.

```text
vouch scope resolve [--scope <path#Lstart-Lend>]
                    [--base <rev>] [--head <rev>] [--branch <name>]
                    [--path <glob>] [--lines <start:end>]
                    [--policy <name>]
                    [--format table|json|porcelain]
```

Examples:

```sh
vouch scope resolve --base main --head HEAD --format json
vouch scope resolve --scope internal/payment/webhook.go#L44-L63 --format json
vouch scope resolve --policy tier-1-payment --path internal/payment/** --format json
```

JSON output must include canonical path, line range, head revision, content hash, ignored status, matching policies, and whether the scope came from a diff or explicit selector.

### `vouch record`

Creates review, endorsement, and withdrawal records from explicit scopes or structured payloads. This command records human knowledge state; it does not conduct a review.

```text
vouch record review [--scope <path#Lstart-Lend>] [--base <rev>] [--head <rev>]
                    [--path <glob>] [--lines <start:end>]
                    [--attach empty-commit|amend|print]

vouch record endorsement [--scope <path#Lstart-Lend>] [--base <rev>] [--head <rev>]
                         [--path <glob>] [--lines <start:end>]
                         [--attach empty-commit|amend|print]

vouch record withdrawal [--scope <path#Lstart-Lend>] [--reason <text>]
                        [--attach empty-commit|amend|print]

vouch record invalidation --staged --commit-msg <path>
                          [--base <rev>] [--head self|<rev>]

vouch record create --from-json <file|->
                    [--attach empty-commit|amend|print]
```

Examples:

```sh
vouch record review --base main --head HEAD --path internal/payment/webhook.go
vouch record endorsement --scope internal/payment/webhook.go#L44-L63
vouch record withdrawal --scope internal/payment/webhook.go#L44-L63 --reason "No longer confident in retry behavior."
vouch record invalidation --staged --commit-msg .git/COMMIT_EDITMSG --head self
vouch record create --from-json .vouch/sessions/payment-review-record.json
```

Direct human record subcommands are for unaided human records and write `Vouch-Agent: none`. Agent-assisted records use `vouch record create --from-json`. The JSON payload must contain record type, human identity, agent metadata, head revision, scopes, hashes, and optional reason. Review, endorsement, and withdrawal records reject currently ignored scopes for both direct commands and structured JSON payloads.

`vouch record invalidation` is the low-level command used by the hook installed through `vouch init`. It computes affected final-state line ranges from the staged source diff and appends `Vouch-Type: invalidation` trailers to the commit message. It resolves `--base` to a concrete revision before writing trailers and uses `Vouch-Head: self` when the trailers belong to the commit being created. It is not a human withdrawal and does not require `Vouch-Human`.

### `vouch report`

Single reporting surface.

```text
vouch report [--person <person>] [--path <glob>] [--policy <name>]
             [--format table|markdown|json|porcelain]
```

Reports support:

- knowledge distribution by person
- knowledge silos
- knowledge gaps
- coverage by state
- per-person coverage
- per-path coverage
- per-policy coverage
- threshold comparison against `.vouch.yaml`
- default threshold comparison when no policy is configured

Examples:

```sh
vouch report --format table
vouch report --person "Ana Torres <ana@example.com>" --format markdown --no-fail
vouch report --policy tier-1-payment --format porcelain
```

### `vouch ignore`

Adds or lists strategic ignorance entries.

```text
vouch ignore add --pattern <glob> [--reason <text>]
vouch ignore list [--path <glob>] [--format table|markdown|json]
```

`--reason` is optional record metadata for teams that want an audit note. `.vouchignore` comments are never parsed as metadata.

No separate `status`, `explain`, or `hooks` command is included. Use `vouch init` for bootstrap and hook repair, `vouch report` for state, and skills for guided explanation workflows.

## Skills API Requirements

Skills are in scope for the MVP, but they are not implemented as core CLI commands. The CLI must provide enough stable machine-readable API for external skills to orchestrate review, learning, and transfer workflows.

Required CLI capabilities:

- resolve source selectors and branch diffs into canonical scopes with hashes
- export current coverage by person, path, policy, and state
- export ignored status for scopes
- list policy names, thresholds, paths, and entrypoints
- create review, endorsement, and withdrawal records from structured JSON
- print records without committing when a skill wants to hand the commit to another process

`vouch scope resolve --format json` must include:

```json
{
  "version": 1,
  "head": "9c22e18",
  "base": "3b1a45c",
  "selector": {
    "kind": "diff",
    "path": "internal/payment/webhook.go"
  },
  "scopes": [
    {
      "path": "internal/payment/webhook.go",
      "startLine": 44,
      "endLine": 91,
      "hash": "sha256:<hash>",
      "ignored": false,
      "policies": ["tier-1-payment"]
    }
  ]
}
```

`vouch record create --from-json` must accept:

```json
{
  "type": "review",
  "human": "Manuel Ibar <manuel.ibar@gmail.com>",
  "agent": "agent-name:model-id",
  "base": "3b1a45c",
  "head": "9c22e18",
  "reviewedScopes": [
    {
      "path": "internal/payment/webhook.go",
      "startLine": 44,
      "endLine": 91,
      "hash": "sha256:<hash>"
    }
  ],
  "endorsedScopes": [
    {
      "path": "internal/payment/webhook.go",
      "startLine": 44,
      "endLine": 63,
      "hash": "sha256:<hash>"
    }
  ]
}
```

The review session skill uses these APIs to conduct agent-assisted review sessions. The learning roadmap skill uses them to build source-cited learning packets. The transfer roadmap skill uses them to compare two people's current coverage and propose a transfer path.

## Configuration

Example `.vouch.yaml`:

```yaml
version: 1
default_base: main

identity:
  name: Manuel Ibar
  email: manuel.ibar@gmail.com

records:
  default_attach: empty-commit

maintenance:
  invalidate_on_commit: true

defaults:
  min_reviewed: 0.80
  min_endorsed: 0.80
  max_unknown: 0.20
  min_endorsers: 1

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

Example `.vouchignore`:

```text
internal/generated/**
vendor/**
```

## Git Trailer Records

Canonical records are ordinary Git commits with trailers.

Review record:

```text
vouch record: payment webhook review

Agent-assisted review for the branch diff.

Vouch-Record: v1
Vouch-Type: review
Vouch-Session: 20260605T183000Z-7f3a
Vouch-Human: Manuel Ibar <manuel.ibar@gmail.com>
Vouch-Agent: agent-name:model-id
Vouch-Base: 3b1a45c
Vouch-Head: 9c22e18
Vouch-Reviewed-Scope: internal/payment/webhook.go#L44-L91 sha256:<hash>
Vouch-Endorsed-Scope: internal/payment/webhook.go#L44-L63 sha256:<hash>
```

Endorsement record:

```text
vouch record: payment retry endorsement

Vouch-Record: v1
Vouch-Type: endorsement
Vouch-Human: Ana Torres <ana@example.com>
Vouch-Agent: agent-name:model-id
Vouch-Head: 9c22e18
Vouch-Endorsed-Scope: internal/payment/webhook.go#L44-L63 sha256:<hash>
```

Withdrawal record:

```text
vouch record: payment retry withdrawal

Vouch-Record: v1
Vouch-Type: withdrawal
Vouch-Human: Ana Torres <ana@example.com>
Vouch-Agent: none
Vouch-Head: 9c22e18
Vouch-Withdrawn-Scope: internal/payment/webhook.go#L44-L63 sha256:<hash>
Vouch-Reason: No longer confident in retry behavior.
```

Source-change invalidation record:

```text
feat: adjust payment retry timeout

Vouch-Record: v1
Vouch-Type: invalidation
Vouch-Base: 3b1a45c
Vouch-Head: self
Vouch-Invalidated-Scope: internal/payment/webhook.go#L44-L63 old=sha256:<old-hash> new=sha256:<new-hash>
```

## Workflows

### Initialize Or Repair

1. Create missing starter `.vouch.yaml` and `.vouchignore` files.
2. Add documentation pointers.
3. Install or update the VOUCH-managed `commit-msg` hook unless `--no-hooks` is set.
4. Preserve existing policy decisions and ignore patterns.
5. Report any custom hook integration steps that cannot be applied automatically.

### Scope Resolution

1. Read branch, file, LOC, and policy selectors.
2. Resolve selectors to canonical current scopes.
3. Compute hashes at `HEAD` or the selected head.
4. Mark ignored scopes separately.
5. Emit deterministic table, JSON, or porcelain output.

### Record Review

1. Resolve human identity.
2. Resolve explicit scopes or read structured JSON.
3. Capture `Vouch-Agent` metadata for the record.
4. Create a review record for L1 lines.
5. Attach the record by empty commit, amend, or print.

### Record Endorsement

1. Resolve explicit scopes.
2. Compute canonical hashes at `HEAD`.
3. Capture `Vouch-Agent` metadata for the record.
4. Create an endorsement record for L2 lines.
5. Supersede earlier records for the same `(person, file, line)` in current reports.

### Record Withdrawal

1. Resolve explicit scopes.
2. Compute canonical hashes at `HEAD`.
3. Capture `Vouch-Agent` metadata and optional withdrawal reason.
4. Create a withdrawal record that moves the person's current state from L2 to L1.

### Record Source-Change Invalidation

1. Read the staged source diff.
2. Resolve affected final-state line ranges.
3. Compute old and new canonical hashes when both sides exist.
4. Append invalidation trailers to the commit message with `Vouch-Head: self`.
5. Do not require human or agent metadata.

### Skill: Review Session

1. Call `vouch scope resolve` for the selected branch or scope.
2. Use an agent interaction to map dependencies, questions, and evidence commands.
3. Ask the human to explain behavior and identify endorsed scopes.
4. Call `vouch record create --from-json` to create review and endorsement records.

### Skill: Learning Roadmap

1. Call `vouch report --format json --no-fail` for the target person, path, and policy.
2. Call `vouch scope resolve --format json` for entrypoints and policy paths.
3. Use an agent interaction to build a dependency-aware learning graph.
4. Emit `skill-packet`, Markdown, or JSON outside the core CLI.
5. Include exact source ranges, hashes, goals, evidence, and suggested record commands.

### Skill: Transfer Roadmap

1. Call `vouch report --format json --no-fail` for source and target people.
2. Prioritize scopes endorsed by the source and unknown to the target.
3. Highlight silos and policy-critical gaps.
4. Generate a roadmap or packet for pair transfer outside the core CLI.

### Report

1. Read Git history for VOUCH trailers.
2. Rebind historical records to current source.
3. Apply later invalidation records to affected current lines.
4. Apply `.vouchignore`.
5. Compute state by person, path, and policy.
6. Compare thresholds.
7. Emit table, Markdown, JSON, or porcelain.

### Ignore

1. Add a glob pattern.
2. Optionally attach a reason to the ignore record.
3. Validate `.vouchignore`.
4. Report ignored lines separately.

### Config

1. Write identity and policy defaults.
2. Validate identity precedence.
3. Validate expected source-change invalidation hook state.
4. List policy names and thresholds.

## Multi-User Knowledge Reports

Example Markdown summary:

```markdown
| Person | Reviewed | Endorsed | Unknown | Siloed Endorsements |
| --- | ---: | ---: | ---: | ---: |
| Manuel Ibar <manuel.ibar@gmail.com> | 0.84 | 0.72 | 0.16 | 420 |
| Ana Torres <ana@example.com> | 0.51 | 0.37 | 0.49 | 90 |
```

Knowledge silo example:

```text
internal/payment/webhook.go#L44-L63 endorsed_by=Manuel Ibar <manuel.ibar@gmail.com> endorsers=1 required=2
```

Knowledge gap example:

```text
policy=tier-1-payment path=internal/payment/refunds.go unknown=0.18 max_unknown=0.05 result=fail
```

## CI/CD Porcelain

Porcelain output is stable and line-oriented:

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
vouch.gaps.count 1
vouch.threshold.min_reviewed 0.95
vouch.threshold.min_endorsed 0.90
vouch.threshold.max_unknown 0.05
vouch.threshold.min_endorsers 2
vouch.result pass
```

The command exits non-zero when selected thresholds fail.

## Endorsement Lifecycle

Formatter-only changes:
Preserve endorsements when normalized hashes uniquely match current lines.

File renames:
Preserve endorsements when Git history and content hashes can uniquely rebind the old path to the new path.

Line moves:
Preserve endorsements when a recorded line maps to exactly one current line.

Logic changes:
Invalidate affected LOC. Changed lines become L0 for every person until reviewed again.

Source-change invalidation:
Commits that change tracked source lines should carry `Vouch-Type: invalidation` trailers. Invalidation is global for the affected final-state lines and is not a human withdrawal.

Ambiguous rebinding:
Mark records stale. VOUCH must not guess.

Duplicate copied blocks:
Do not inherit endorsements. Copied lines start as L0 unless explicitly reviewed or endorsed.

L1 to L2:

```sh
vouch record review --scope internal/payment/webhook.go#L44-L63
vouch record endorsement --scope internal/payment/webhook.go#L44-L63
```

L2 to L1:

```sh
vouch record withdrawal --scope internal/payment/webhook.go#L44-L63 --reason "No longer confident in timeout behavior."
```

Multiple endorsers:

```sh
vouch record endorsement --human "Manuel Ibar <manuel.ibar@gmail.com>" --scope internal/payment/webhook.go#L44-L63
vouch record endorsement --human "Ana Torres <ana@example.com>" --scope internal/payment/webhook.go#L44-L63
```

## Stable Roadmap

### Phase 1: Documentation And CLI Skeleton

- Docs under `docs/`.
- Go CLI with command parsing.
- `.vouch.yaml` and `.vouchignore` validation.
- Git trailer parsing, empty commit writing, and managed commit hook bootstrap.

### Phase 2: Current-State Index

- Read VOUCH trailers from Git history.
- Compute line hashes at recorded heads.
- Rebind records to current source.
- Mark stale and ambiguous records.
- Generate table, Markdown, JSON, and porcelain reports.

### Phase 3: Scope And Record Primitives

- Implement `scope`, `record`, `ignore`, and `config`.
- Support branch, file, and LOC filters.
- Support attach modes.
- Support endorsement withdrawal.
- Support staged source-change invalidation trailers.

### Phase 4: Skill Workflows

- Define review, learning, and transfer skills outside the core CLI.
- Pass constrained source maps, policies, current coverage, and evidence expectations through CLI JSON.
- Require generated outputs to cite exact source ranges and hashes.
- Keep the human as the only authority for endorsement.

### Phase 5: Policy Integration

- CI-friendly porcelain stability.
- Policy regression detection.
- Silo and gap prioritization.
- Optional cache files for faster local reports without making caches canonical.
