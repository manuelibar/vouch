# Endorsement Lifecycle

VOUCH derives current state from historical Git records and the current final source tree.

## State Transitions

- L0 to L1: a valid review record covers the person and line.
- L1 to L2: a valid endorsement record covers the person and line.
- L2 to L1: a valid withdrawal record covers the person and line.
- L1 or L2 to L0: a valid source-change invalidation covers the current line.
- L1 or L2 to L0: the recorded line cannot be rebound to the current source.
- Any state to ignored: `.vouchignore` or an ignore record places the line outside the knowledge boundary.

## Formatter-Only Changes

A formatter-only change may preserve endorsements when VOUCH can match the original line to a unique current line using normalized hashes.

Outcome: state is preserved.

## File Renames

A file rename may preserve endorsements when Git history and content hashes can uniquely rebind the old path to the new path.

Outcome: state is preserved under the new path.

## Line Moves

A line move may preserve endorsements when the content can be rebound to exactly one current line.

Outcome: state is preserved at the new line number.

## Logic Changes

When a line's behavior changes, the old endorsement no longer applies to the changed line.

Outcome: affected LOC becomes L0 for every person until reviewed again.

## Source-Change Invalidation

Every commit that changes tracked source lines should carry invalidation trailers for the affected final-state line ranges.

```text
Vouch-Record: v1
Vouch-Type: invalidation
Vouch-Base: 3b1a45c
Vouch-Head: self
Vouch-Invalidated-Scope: internal/payment/webhook.go#L44-L63 old=sha256:<old-hash> new=sha256:<new-hash>
```

Outcome: prior reviewed and endorsed state for the affected current lines becomes L0 for every person until those lines are reviewed or endorsed again.

When later edits move or reformat the invalidated content, reports use the invalidation trailer's `new=` hash to locate the current affected lines before clearing state. If that hash cannot be uniquely located, VOUCH must not guess.

The invalidation record is not a human withdrawal. A withdrawal is a person's explicit statement about their own endorsement; an invalidation is a source-change maintenance record.

## Ambiguous Rebinding

If a recorded line can map to multiple current lines, VOUCH must not guess.

Outcome: the record is marked stale for current-state reporting.

## Duplicate Copied Blocks

Copied code must not silently inherit endorsements from the original block.

Outcome: original lines may remain endorsed; copied lines start as L0 unless explicitly reviewed or endorsed.

## Moving From L1 To L2

```sh
vouch record review --scope internal/payment/webhook.go#L44-L63
vouch record endorsement --scope internal/payment/webhook.go#L44-L63
```

Outcome: the person's current state moves from reviewed to endorsed for the scope.

## Withdrawing From L2 Back To L1

```sh
vouch record withdrawal \
  --scope internal/payment/webhook.go#L44-L63 \
  --reason "No longer confident in the timeout behavior."
```

Outcome: the person's current state is reviewed but not endorsed.

## Multiple Endorsers

Multiple people can independently endorse the same LOC:

```sh
vouch record endorsement --human "Manuel Ibar <manuel.ibar@gmail.com>" --scope internal/payment/webhook.go#L44-L63
vouch record endorsement --human "Ana Torres <ana@example.com>" --scope internal/payment/webhook.go#L44-L63
```

Outcome: both people have L2 for the same current lines. Reports can satisfy policies such as `min_endorsers: 2`.
