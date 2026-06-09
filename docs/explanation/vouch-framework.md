# VOUCH Framework

VOUCH is a framework for tracking declared human knowledge coverage over code.

It separates a question teams already answer informally from the signals they usually have available:

- authorship says who changed the code
- provenance says where the code came from
- tests say what behavior was exercised
- review says someone looked at the code
- VOUCH says which humans currently endorse specific lines as knowledge holders

The framework is intentionally self-reported. A person endorses code when they can explain what it does, why it exists, and what can break if it changes. VOUCH makes those declarations visible, queryable, and bound to the current source tree.

## Why VOUCH Exists

Modern teams can produce code faster than they can build durable human mental models for it. This was already true before agent-assisted development; agents make the mismatch easier to ignore because more code can arrive with less direct human construction.

VOUCH treats human comprehension as the scarce resource. The goal is not to make every line green. The goal is to know where endorsed knowledge exists, where it does not exist, and where the team has deliberately chosen not to spend attention.

## Core Separation

Authorship is not endorsement.

A person can author code they do not understand. A person can understand code they did not author. An agent can produce useful code and still leave the team with no human who can explain it.

VOUCH therefore tracks knowledge coverage separately from authorship. It can sit beside provenance systems, review tools, test coverage, and ownership analysis, but it does not replace them.

## Code States

VOUCH uses four report states:

- `unknown`: no current valid human review or endorsement exists
- `reviewed`: a human examined the code, but does not endorse it
- `endorsed`: a human claims current accountability as a knowledge holder
- `ignored`: the code is intentionally outside the knowledge boundary

Unknown code is an absence of signal. Reviewed code is cognitive debt: someone saw it, but no one is endorsing it. Endorsed code has a named human knowledge holder. Ignored code is a documented boundary decision.

## Graduated Trust

The practical MVP tracks L0 through L2 plus ignored code:

- L0: unknown or unreviewed
- L1: reviewed
- L2: endorsed

The broader framework also leaves room for L3: endorsed with evidence. L3 means the endorsement is backed by an auditable evaluation, such as an agent-assisted walkthrough, recorded questions, evidence commands, test results, or review notes.

L3 is intentionally more expensive. It is appropriate for critical paths, regulated systems, or safety-sensitive code. Most teams should treat L2 as the normal target and reserve L3 for places where misunderstanding is materially costly.

## Endorsement

Endorsement is the irreducible human element.

No tool or agent can endorse on behalf of a person. An agent can guide, explain, challenge, summarize, and propose evidence commands. The human still decides whether they can stand behind the code as a knowledge holder.

Every endorsement has a human identity, a source scope, a current source hash, and agent metadata:

- `Vouch-Human` names the person making the declaration
- `Vouch-Agent` names the agent used during that record, or `none`
- scope trailers bind the declaration to exact lines and hashes

Agent identity is record metadata, not a repository default. The correct value is the agent that participated in creating that record.

## Strategic Ignorance

Strategic ignorance is a first-class part of the framework.

Generated code, vendored dependencies, lock files, snapshots, and boilerplate often should not consume human comprehension budget line by line. Excluding them is responsible when the team makes the boundary explicit and identifies the better source of truth.

An ignore rule is not a way to hide uncomfortable code. It is documentation of a knowledge boundary.

## Signal Before Gates

VOUCH is most valuable as a system-health signal. It can show unknown critical paths, single-person knowledge concentration, stale endorsements, and reviewed-but-unendorsed areas.

The framework should not be used as an individual performance metric. Once endorsement counts become a personal target, the signal becomes easy to game and loses value.

CI gates can exist for carefully selected critical policies, but they should be treated as a team-level risk control. The default posture is visibility, triage, and discussion.

## Structural Binding

Endorsements apply to specific source lines at specific revisions. When logic changes, the old claim may no longer apply. When formatting changes, a valid endorsement may still be current if VOUCH can rebind the old record to exactly one current line.

Source commits should make this explicit by carrying invalidation records for affected final-state lines. Invalidation is not a person saying they changed their mind; it is the repository saying previous review and endorsement records for changed lines are no longer current.

The framework favors conservative rebinding:

- preserve records through formatter-only changes when the match is unique
- preserve records through renames when history and hashes uniquely identify the line
- mark ambiguous matches stale
- never copy endorsements to duplicated code automatically
- invalidate changed logic until someone reviews or endorses it again

## Knowledge Concentration

Knowledge concentration is a risk even when coverage looks high.

If one person endorses every line of a payment module, the module is endorsed but siloed. If that person leaves, the team loses its only declared knowledge holder. VOUCH reports should surface both missing knowledge and concentrated knowledge.

Healthy teams use VOUCH to decide where pairing, onboarding, and review investment should go next.

## Limitations

VOUCH is honest about its limits:

- self-reported endorsement can be wrong
- teams can rubber-stamp endorsements
- maintaining records costs time
- not every codebase needs the same thresholds
- tools cannot fix a culture that punishes people for admitting ignorance

The framework is useful when the team wants a truthful signal. It is harmful when the team wants a vanity metric.
