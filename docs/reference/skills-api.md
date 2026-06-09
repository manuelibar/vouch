# Skills API

Skills implement agent-assisted workflows outside the core VOUCH CLI.

The CLI is the stable local API. Skills may use any agent runtime, but they must use VOUCH commands for source scopes, current coverage, ignored state, policies, and record creation.

## Skills In Scope

The MVP defines three skills:

- review session skill
- learning roadmap skill
- transfer roadmap skill

These skills are product scope, but they are not top-level CLI commands.

## Required CLI Inputs

Skills should gather source context with:

```sh
vouch scope resolve --base main --head HEAD --format json
vouch scope resolve --scope internal/payment/webhook.go#L44-L63 --format json
vouch report --person "Ana Torres <ana@example.com>" --format json --no-fail
vouch report --policy tier-1-payment --format json --no-fail
vouch ignore list --format json
vouch config policy list
```

Skills should create records with:

```sh
vouch record create --from-json <file|-> --attach empty-commit
```

Payloads may carry `head` and `base` values from `vouch scope resolve`; the CLI resolves symbolic Git revisions before writing trailers. Skills must not use `head: "self"` for normal records.

## Scope JSON

`vouch scope resolve --format json` must return deterministic JSON:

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

The `ignored` field reflects the effective ignore set, including `.vouchignore` and Git ignore records.

## Report JSON

`vouch report --format json --no-fail` is the current-state input for learning and transfer skills. In addition to aggregate coverage, skills should use `scopes` and `staleRecords`:

```json
{
  "scopes": [
    {
      "path": "internal/payment/webhook.go",
      "startLine": 44,
      "endLine": 63,
      "hash": "sha256:<hash>",
      "state": "unknown/unreviewed",
      "ignored": false,
      "reviewers": [],
      "endorsers": [],
      "policies": ["tier-1-payment"]
    }
  ],
  "staleRecords": [
    {
      "type": "endorsement",
      "human": "Ana Torres <ana@example.com>",
      "scope": "internal/payment/webhook.go#L44-L63",
      "reason": "recorded content is not present in the current tree"
    }
  ]
}
```

Skills must treat stale records as re-review or re-endorsement work, not as current knowledge.

## Record JSON

`vouch record create --from-json` accepts a structured record payload:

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

The CLI rejects review, endorsement, and withdrawal payloads whose scopes are currently ignored by `.vouchignore` or Git ignore records.

For unaided records, use:

```json
{
  "agent": "none"
}
```

## Review Skill

The review skill should:

- call `vouch scope resolve`
- ask the agent to map dependencies, questions, and evidence commands
- ask the human to explain the relevant behavior
- emit a record JSON payload
- call `vouch record create --from-json`

The skill may create both L1 review scopes and L2 endorsed scopes in the same record payload when the human explicitly endorses part of the reviewed scope.

## Learning Skill

The learning skill should:

- call `vouch report --format json --no-fail` for the target person
- call `vouch scope resolve --format json` for entrypoints and policy paths
- build an ordered dependency-aware packet
- cite exact source paths, line ranges, and hashes
- suggest `vouch record review` or `vouch record endorsement` commands for completed nodes

## Transfer Skill

The transfer skill should:

- compare `vouch report --format json --no-fail` output for source and target people
- prioritize scopes endorsed by the source and unknown to the target
- highlight single-person silos
- cite exact source paths, line ranges, and hashes
- suggest pairing order and target record commands

## Compatibility

Skills should rely only on documented CLI commands and JSON fields. New CLI fields may be added, but existing fields must remain stable within the same major record version.
