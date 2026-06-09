---
id: 05062026-git-trailers-endorsement-ledger
type: adr
title: Use Git Trailers As The Canonical Endorsement Ledger
status: accepted
created: 2026-06-05
updated: 2026-06-05
---

# Use Git Trailers As The Canonical Endorsement Ledger

## Status

Accepted for the MVP.

## Context

VOUCH needs a durable ledger for human knowledge records:

- who reviewed or endorsed code
- which exact source lines were covered
- which Git head the claim applies to
- whether an agent participated
- which source commits invalidate prior current knowledge records
- how current records should be rebound or marked stale

The ledger must work in ordinary developer workflows, survive collaboration, and support current-state reports without requiring a central service.

## Decision

VOUCH records are ordinary Git commits with structured trailers. Empty commits are the default record vehicle.

Example:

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

Source commits may also carry invalidation trailers:

```text
feat: adjust payment retry timeout

Vouch-Record: v1
Vouch-Type: invalidation
Vouch-Base: 3b1a45c
Vouch-Head: self
Vouch-Invalidated-Scope: internal/payment/webhook.go#L44-L63 old=sha256:<old-hash> new=sha256:<new-hash>
```

Invalidation trailers are source-change maintenance records. They are not human withdrawals and do not require `Vouch-Human` or `Vouch-Agent`.

Git notes are not used as the canonical ledger.

A tracked CODEOWNERS-like endorsement ledger is not canonical.

External databases are deferred.

## Rationale

Git commit trailers are:

- already replicated through normal fetch and push workflows
- visible in code review and audit history
- append-only in the same history that changes source code
- parseable by local tools
- compatible with empty commits, amended commits, and printed messages
- easy to sign when teams already sign commits

Empty commits are the default because they create a clear record without touching source files. They can be pushed, reviewed, reverted, cherry-picked, or filtered like any other commit.

## Consequences

### Collaboration

Knowledge records move with branches. A teammate who fetches the branch can compute VOUCH state without asking a service for hidden metadata.

Merge conflicts are avoided for ordinary record creation because empty commits do not edit a shared ledger file.

### Pushing And Review

Teams must push VOUCH record commits for others to see them. A local endorsement that is not pushed remains local, just like an unpushed source commit.

Review tools can display VOUCH records as normal commits. Teams may choose to keep record commits in feature branches, merge them, or squash with trailers preserved according to their workflow.

### Indexing

Reports must scan Git history for `Vouch-Record: v1` trailers. Implementations may cache parsed records for speed, but the cache is not canonical.

The canonical source of truth is the reachable Git history selected by the report command.

### Stale Records

A historical record can become stale when its scoped lines cannot be rebound to the current source tree.

Stale records remain in Git. They are excluded from current L1/L2 state and should be surfaced in reports when useful.

### Source-Change Invalidation

A source commit that changes tracked final-state lines should include `Vouch-Type: invalidation` trailers for the affected ranges. The normal bootstrap path is `vouch init`, which installs a VOUCH-managed `commit-msg` hook. Repositories with another hook manager can call `vouch record invalidation --staged --commit-msg "$1" --head self` from that hook chain.

Invalidation is global for the affected current lines: it supersedes prior reviewed and endorsed state for every person on those lines. This avoids generating one withdrawal record per endorser and keeps human withdrawal reserved for explicit person-specific confidence changes.

### Line Rebinding

VOUCH records include path, line range, Git head, and content hash. Current-state generation attempts to rebind historical records through:

- exact path and hash match
- Git rename information
- unique normalized hash match for formatter-only changes
- unique content move detection

When rebinding is ambiguous, VOUCH must not guess. The record is stale for current reporting.

Historical records with symbolic non-`self` heads are also stale for reporting. Only `self` and concrete object IDs are stable enough for current-state rebinding.

### Current-State Report Generation

Current reports are derived, not stored.

The report algorithm:

1. Select reachable Git history.
2. Parse VOUCH trailers.
3. Validate identities, heads, types, and scopes.
4. Load current source lines.
5. Apply `.vouchignore`.
6. Rebind historical records to current lines.
7. Sort valid records by history order.
8. Rebind later invalidation records by their `new=` hashes and apply them to affected current lines.
9. Apply later-record supersession per `(person, file, line)`.
10. Compute ignored, unknown, reviewed, and endorsed coverage.
11. Compare selected policies.

## Alternatives Considered

### Git Notes

Rejected as canonical.

Git notes are not transferred by default in many workflows, are easy to miss in review, and can create hidden state that diverges from the branch being evaluated. They may be useful as an optional cache or annotation layer later, but not as the ledger.

### Tracked CODEOWNERS-Like Ledger

Rejected as canonical.

A tracked ledger file would make state visible, but it creates frequent merge conflicts and separates the knowledge claim from the Git head and diff that motivated it. It also tempts tools to edit large central files for small line-level updates.

### External Database

Deferred.

A database can support search, dashboards, and cross-repository analytics, but it adds deployment, authentication, replication, and trust questions. The MVP should work offline and locally with Git as the durable system of record.

### Source Comments

Rejected.

Source comments would pollute implementation files, change blame for non-code reasons, and fail for generated or vendored files.

## Open Questions

- How aggressive should normalized hashing be for language-specific formatter changes?
- Should report generation default to first-parent history, all reachable commits, or a configurable mode?
- Should signed VOUCH record commits be required for some policies?
- How should squash-merge workflows preserve useful trailers without creating noisy history?
- Should projects require server-side validation that source commits include invalidation trailers?
