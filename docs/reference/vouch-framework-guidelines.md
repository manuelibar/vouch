# VOUCH Framework Guidelines

This page is the normative reference for applying the VOUCH framework.

## Principles

1. Authorship is not endorsement.
2. Every line has a current knowledge state.
3. Human comprehension is the scarce resource.
4. Endorsement is a human declaration.
5. Strategic ignorance is valid when explicit.
6. Signals come before gates.
7. Endorsements are structurally bound to source.
8. Knowledge concentration is risk.

## Required States

Implementations must report these states:

```text
unknown/unreviewed
reviewed
endorsed
ignored
```

`unknown/unreviewed` is the default for code with no current valid record.

`reviewed` means a human examined the line but does not endorse it.

`endorsed` means a human claims current accountability for the line as a knowledge holder.

`ignored` means the line is intentionally outside the knowledge boundary and must be reported separately.

## Trust Levels

VOUCH trust levels map to report states:

```text
L0 unknown/unreviewed
L1 reviewed
L2 endorsed
L3 endorsed with evidence
```

L3 is optional in the MVP. When implemented, it must still include an L2 human endorsement plus durable evidence metadata. Evidence can include session notes, commands run, test outputs, prompts, answers, or review artifacts.

## Endorsement Rules

An endorsement must:

- name the human making the claim
- represent a human accountability claim
- identify exact source scopes
- bind scopes to content hashes at a recorded head
- record whether an agent participated
- be supersedable by later records for the same `(person, file, line)`

An endorsement must not:

- be created automatically by an agent
- be inferred from authorship
- be inferred from tests passing
- be copied automatically to duplicated code
- survive logic changes without rebinding and review

## Agent Metadata

Agent participation is record metadata.

Each review, endorsement, and withdrawal record must include:

```text
Vouch-Agent: <name>:<model>
```

or:

```text
Vouch-Agent: none
```

`Vouch-Agent` records the agent used for that record. It is not a global CLI flag, repository default, or substitute for `Vouch-Human`.

## Strategic Ignorance Rules

Ignored scopes must be explicit.

Good ignore candidates include:

- generated code with a reviewed source specification
- vendored dependencies maintained upstream
- lock files and generated manifests
- generated fixtures and snapshots
- code scheduled for deletion when ownership work would be wasteful

Bad ignore candidates include:

- security-sensitive paths
- critical business logic
- code nobody wants to understand
- brittle integration code
- unfamiliar production behavior

Ignored lines must not count as endorsed or reviewed. Reports should show ignored coverage separately from unknown coverage.

Review, endorsement, and withdrawal records must not be created for currently ignored scopes.

Ignore reasons are optional record metadata. `.vouchignore` comments are never parsed as metadata.

## Structural Binding Rules

VOUCH must derive current state from historical records and the current source tree.

Every source commit that changes tracked final-state lines should produce source-change invalidation records for the affected ranges. Invalidation is global for those current lines and must not be represented as a human withdrawal unless a person explicitly withdraws their own endorsement.

Records may remain current when:

- formatting changes but normalized hashes uniquely match
- files are renamed and Git history plus hashes uniquely rebind the scope
- lines move and the old content maps to exactly one current location

Records must become stale when:

- logic changes
- a later source-change invalidation covers the line
- rebinding is ambiguous
- recorded content no longer exists
- copied code creates a new location without a new review or endorsement

When in doubt, VOUCH must prefer stale over guessed.

## Signal Rules

VOUCH reports should help teams see:

- unknown critical paths
- reviewed-but-unendorsed cognitive debt
- single-person knowledge silos
- stale endorsements
- ignored critical code
- policy regressions

VOUCH reports should not be used to rank individual developers by endorsement volume.

CI integration should be path-specific and team-owned. A failing policy should identify a risk that needs triage, not create pressure to rubber-stamp endorsements.

## Policy Guidelines

Default policies should be broad and advisory.

Critical policies should be narrow and explicit:

- name the path or entrypoint
- set minimum reviewed coverage
- set minimum endorsed coverage
- set maximum unknown coverage
- set minimum endorser count for critical scopes

Avoid policies that require every line in a repository to be endorsed. Zero cognitive debt is not a realistic or useful target for non-trivial systems.

## Documentation Requirements

A useful VOUCH record should answer:

- who made the review or endorsement claim
- what source lines the claim covers
- what revision and hashes the claim was made against
- whether an agent participated
- whether the claim is review, endorsement, withdrawal, or ignore
- whether ignored code was excluded by pattern or record

The durable record should be inspectable with normal Git tooling.
