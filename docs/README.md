# VOUCH Documentation

VOUCH is a collaborative, line-level knowledge coverage framework for tracking what humans have reviewed, endorsed, or intentionally excluded from a codebase.

The future VOUCH CLI is designed for Go projects first, but the documentation model is language-agnostic: current state is derived from Git history per `(person, file, line)`, and the least endorsement unit is one complete line.

## Start Here

- New to VOUCH: [VOUCH framework](explanation/vouch-framework.md)
- Framework guidelines: [VOUCH framework guidelines](reference/vouch-framework-guidelines.md)
- First hands-on pass: [First knowledge coverage walkthrough](tutorials/first-knowledge-coverage-walkthrough.md)
- CLI contract: [CLI API](reference/cli-api.md)
- Product plan: [MVP PRD](artifacts/05062026-vouch-mvp-prd.md)
- Ledger decision: [Git trailers endorsement ledger ADR](artifacts/05062026-git-trailers-endorsement-ledger.md)

## Tutorials

Tutorials teach by walking through a complete first result.

- [First knowledge coverage walkthrough](tutorials/first-knowledge-coverage-walkthrough.md)
- [First agent-assisted review session](tutorials/first-agent-assisted-review-session.md)
- [First generated learning roadmap](tutorials/first-generated-learning-roadmap.md)

## How-To Guides

How-to guides solve specific operating tasks.

- [Configure VOUCH identity and policies](how-to/configure-vouch-identity-and-policies.md)
- [Bootstrap and maintain VOUCH](how-to/bootstrap-and-maintain-vouch.md)
- [Adopt the VOUCH framework](how-to/adopt-the-vouch-framework.md)
- [Record reviewed scopes](how-to/record-reviewed-scopes.md)
- [Record endorsed scopes](how-to/record-endorsed-scopes.md)
- [Document strategic ignorance](how-to/document-strategic-ignorance.md)
- [Use the learning roadmap skill](how-to/generate-learning-roadmaps.md)
- [Use the transfer roadmap skill](how-to/generate-transfer-roadmaps.md)
- [Run reports in CI/CD](how-to/run-reports-in-ci-cd.md)

## Reference

Reference pages define the stable surfaces the CLI must honor.

- [CLI API](reference/cli-api.md)
- [VOUCH framework guidelines](reference/vouch-framework-guidelines.md)
- [Skills API](reference/skills-api.md)
- [Git trailer format](reference/git-trailer-format.md)
- [.vouch.yaml](reference/vouch-yaml.md)
- [.vouchignore](reference/vouchignore.md)
- [Report output](reference/report-output.md)
- [Learning packet format](reference/learning-packet-format.md)
- [Endorsement lifecycle](reference/endorsement-lifecycle.md)

## Explanation

Explanation pages define the framework and tradeoffs.

- [Knowledge coverage](explanation/knowledge-coverage.md)
- [VOUCH framework](explanation/vouch-framework.md)
- [Unknown, reviewed, endorsed, and ignored code](explanation/unknown-reviewed-endorsed-and-ignored-code.md)
- [Strategic ignorance](explanation/strategic-ignorance.md)
- [Agent-assisted pair review](explanation/agent-assisted-pair-review.md)
- [Signal-first policies](explanation/signal-first-policies.md)

## Planning Artifacts

Durable planning artifacts live under `docs/artifacts`.

- [VOUCH MVP PRD](artifacts/05062026-vouch-mvp-prd.md)
- [Git trailers endorsement ledger ADR](artifacts/05062026-git-trailers-endorsement-ledger.md)

## Core Model

VOUCH tracks final-state LOC knowledge coverage. Historical records stay in Git; current interpretation changes as source lines change or later valid records supersede earlier ones.

States are:

- `L0 unknown/unreviewed`: no current review or endorsement exists for the person and line.
- `L1 reviewed`: the person reviewed the line but does not currently endorse it.
- `L2 endorsed`: the person currently endorses the line as a knowledge holder.
- `ignored`: the line is intentionally outside the knowledge boundary.

Multiple people can independently review or endorse the same LOC. Current state is computed per `(person, file, line)`, which means one person can be L2 while another remains L0 for the same line.
