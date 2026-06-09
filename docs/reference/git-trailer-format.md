# Git Trailer Format

VOUCH records are ordinary Git commits, usually empty commits, with structured trailers.

## Common Trailers

```text
Vouch-Record: v1
Vouch-Type: review|endorsement|withdrawal|invalidation|ignore
Vouch-Session: <session-id>
Vouch-Human: <name> <email>
Vouch-Agent: <name>:<model>|none
Vouch-Base: <git-rev>
Vouch-Head: <git-rev>|self
```

`Vouch-Record`, `Vouch-Type`, and `Vouch-Head` are required for review, endorsement, withdrawal, and invalidation records. `Vouch-Human` and `Vouch-Agent` are required for review, endorsement, and withdrawal records. `Vouch-Base` is required when the scope is derived from a diff.

`Vouch-Head: self` is valid only when the VOUCH trailers are embedded in the same source commit they describe. Report parsing resolves `self` to the commit that contains the trailers. Empty VOUCH record commits use a concrete Git revision; `vouch record create --from-json` resolves symbolic `head` and `base` values before writing trailers.

Reports treat historical records with symbolic non-`self` heads such as `HEAD` or branch names as stale. They must not resolve those names at report time because the reference may have moved since the record was written.

`Vouch-Agent` is record metadata. Use `<name>:<model>` for the agent that participated in creating the record, or `none` when no agent participated.

## Scope Trailers

```text
Vouch-Reviewed-Scope: <path>#L<start>-L<end> sha256:<hash>
Vouch-Endorsed-Scope: <path>#L<start>-L<end> sha256:<hash>
Vouch-Withdrawn-Scope: <path>#L<start>-L<end> sha256:<hash>
Vouch-Invalidated-Scope: <path>#L<start>-L<end> old=sha256:<hash>|none new=sha256:<hash>
Vouch-Ignored-Scope: <path-or-glob>
Vouch-Reason: <text>
```

Line ranges are inclusive. The least review and endorsement unit is one complete line.

`Vouch-Reason` is optional metadata for withdrawal and ignore records.

The hash is computed over the canonical representation of the scoped current lines at `Vouch-Head`. Rebinding may use normalized hashes to preserve records through formatter-only changes when the semantic line content is uniquely recoverable.

`Vouch-Invalidated-Scope` records source lines affected by a source change. It is not person-specific: a later invalidation supersedes current review and endorsement state for all people on the covered final-state lines. Deleted lines do not need current final-state invalidation because they no longer appear in reports.

## Review Commit Example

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

## Endorsement Commit Example

```text
vouch record: payment retry endorsement

Vouch-Record: v1
Vouch-Type: endorsement
Vouch-Human: Ana Torres <ana@example.com>
Vouch-Agent: agent-name:model-id
Vouch-Head: 9c22e18
Vouch-Endorsed-Scope: internal/payment/webhook.go#L44-L63 sha256:<hash>
```

## Source-Change Invalidation Example

```text
feat: adjust payment retry timeout

Vouch-Record: v1
Vouch-Type: invalidation
Vouch-Base: 3b1a45c
Vouch-Head: self
Vouch-Invalidated-Scope: internal/payment/webhook.go#L44-L63 old=sha256:<old-hash> new=sha256:<new-hash>
```

This form is intended for a `commit-msg` hook. The hook computes changed final-state line ranges from the staged diff and appends invalidation trailers to the source commit message.

## Ignore Record Example

```text
vouch record: ignore

generated from schema

Vouch-Record: v1
Vouch-Type: ignore
Vouch-Session: 20260605T183000Z-7f3a
Vouch-Head: 9c22e18
Vouch-Ignored-Scope: internal/generated/**
Vouch-Reason: generated from schema
```

Ignore records are repository boundary metadata. They do not require `Vouch-Human` or `Vouch-Agent`, and they must not be treated as human knowledge endorsements.

## Current-State Rule

Historical records remain in Git. Later valid records supersede earlier records for the same `(person, file, line)`. Later valid invalidation records supersede earlier review and endorsement state for every person on the invalidated lines. Source edits can also make records stale when VOUCH cannot rebind a recorded line to the current final state.
