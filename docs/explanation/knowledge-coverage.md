# Knowledge Coverage

Knowledge coverage is a measure of human review and endorsement over the current final state of a repository.

Traditional coverage answers whether code executed. VOUCH answers which people currently endorse which lines as knowledge holders, which lines have only been reviewed, and which lines are intentionally ignored.

## Why Line-Level

The least endorsement unit is one complete line because Git history, diffs, and code review conversations naturally operate at line granularity. Function-level or file-level claims are useful summaries, but they hide the exact places where endorsement is missing.

## Current Final State

VOUCH does not ask whether someone endorsed a line last month. It asks whether a historical record can still be bound to a line in the current source tree.

Current state is derived per `(person, file, line)` from:

- Git trailer records
- current source content
- rebinding rules for renames, moves, and formatting
- `.vouchignore`
- later valid records for the same person and line

Historical records remain in Git. Reports interpret them against the present codebase.

## Team Semantics

Multiple people can review or endorse the same LOC independently. This supports both solo ownership and redundancy goals.

Examples:

- a feature line endorsed by one person is a knowledge silo
- a payment line endorsed by two people may satisfy a tier-1 policy
- a generated file can be ignored when its source spec is the real review target
