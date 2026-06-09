# Unknown, Reviewed, Endorsed, And Ignored Code

VOUCH uses four report states.

## L0 Unknown/Unreviewed

No current valid record says the person reviewed or endorsed the line.

Unknown code is not necessarily bad. It becomes a risk when it sits in critical paths or violates policy thresholds.

## L1 Reviewed

The person examined the line, but does not currently endorse it.

Reviewed state is useful because it records exposure without overstating endorsement. It can capture a first pass, a guided session, or a deliberate withdrawal from endorsement.

## L2 Endorsed

The person claims current accountability for the line as a knowledge holder.

Endorsement means the person can explain the behavior and is willing to be listed as a knowledge holder for that code. It is not a permanent claim; later edits, ambiguity, or withdrawal can change current state.

## Ignored

Ignored code is intentionally outside the knowledge boundary.

Generated code, vendored dependencies, snapshots, or machine-produced fixtures may be ignored when there is a better source of truth. Ignored code is reported separately.
