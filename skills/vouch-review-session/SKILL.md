---
name: vouch-review-session
description: Agent-assisted human review workflow for VOUCH repositories. Use when asked to review a branch, changed scopes, or explicit source ranges and produce VOUCH-compliant review or endorsement records through the agent-agnostic `vouch` CLI.
---

# VOUCH Review Session

Guide a human review without treating the agent as the knowledge holder. The CLI is the only record API; the agent may explain, challenge, summarize, and prepare JSON, but L2 endorsement requires an explicit human statement.

## Workflow

1. Validate local VOUCH state:

```sh
vouch config validate
vouch config identity show
```

2. Resolve scopes from the branch or explicit selector:

```sh
vouch scope resolve --base main --head HEAD --format json
vouch scope resolve --scope path/to/file.go#L10-L40 --format json
```

Use only the returned `path`, `startLine`, `endLine`, `hash`, `ignored`, and `policies` fields when preparing records.

For deterministic payload generation, use the included script after resolving scopes:

```sh
go run scripts/build_review_record.go \
  --scopes .vouch/sessions/resolved-scopes.json \
  --out .vouch/sessions/review-record.json \
  --human "Name <email@example.com>" \
  --agent "agent-name:model-id" \
  --endorsed-scope path/to/file.go#L10-L40
```

Use `--endorse-all` only after the human explicitly endorses every resolved non-ignored scope.

3. Build the review path:

- Start with policy entrypoints and changed scopes.
- Name dependencies that must be understood before endorsement.
- Propose evidence commands such as tests, `git show`, `rg`, or targeted build commands.
- Mark ignored scopes as outside the knowledge boundary; do not review or endorse them.

4. Run the explain-then-evaluate loop:

- Explain the selected scope and its dependencies.
- Ask the human to describe the behavior back.
- Run or request evidence commands.
- Record L1 review for scopes the human has examined.
- Record L2 endorsement only for scopes the human explicitly endorses.

5. Emit a record payload. Agent-assisted records must set `agent` to the current agent/model identifier. Unaided records use `none`.

```json
{
  "type": "review",
  "human": "Name <email@example.com>",
  "agent": "agent-name:model-id",
  "base": "resolved-base",
  "head": "resolved-head",
  "reviewedScopes": [
    {
      "path": "path/to/file.go",
      "startLine": 10,
      "endLine": 40,
      "hash": "sha256:..."
    }
  ],
  "endorsedScopes": []
}
```

6. Write the record through the CLI:

```sh
vouch record create --from-json .vouch/sessions/review-record.json --attach empty-commit
```

Use `--attach print` first when the human wants to inspect the trailers before committing.

## Output Rules

- Do not invent hashes, policies, or line ranges.
- Prefer the included script when scope JSON is available and a record payload is needed.
- Do not call any agent from the CLI or imply the agent endorsed code.
- Keep unreviewed, reviewed, endorsed, ignored, and stale/unknown states separate.
- If a scope changed while reviewing, re-run `vouch scope resolve` before writing the payload.
