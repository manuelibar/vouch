# First Agent-Assisted Review Session

This tutorial shows the intended review loop when an agent helps a human inspect a branch.

## 1. Confirm Identity

```sh
vouch config identity show
```

A valid agent-assisted review must record the human identity and record-level agent metadata. If no agent participates, use `Vouch-Agent: none`; do not omit the field.

## 2. Start From The Branch Diff

```sh
vouch scope resolve --base main --head HEAD --format json
```

The review session skill asks the agent interaction to prepare a review path over the resolved final branch diff. The agent may summarize call paths, identify prerequisite files, propose evidence commands, and ask the human to explain behavior.

The human remains the source of endorsement. The agent can guide, challenge, and summarize, but it cannot endorse for a person.

## 3. Narrow The Scope When Needed

```sh
vouch scope resolve \
  --base main \
  --head HEAD \
  --path internal/payment/webhook.go \
  --lines 44:91 \
  --format json
```

Use a smaller scope when a file includes unrelated changes or the review needs domain context.

## 4. Explain, Verify, Endorse

A session should move through this loop:

1. The agent explains the selected scope and names dependencies.
2. The human asks follow-up questions until the behavior is clear.
3. The agent proposes evidence commands such as tests, traces, or `git show`.
4. The human explains the behavior back.
5. VOUCH records L1 for reviewed lines.
6. VOUCH records L2 only for lines the human explicitly endorses.

Example record payload:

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

The skill writes the record through the non-interactive API:

```sh
vouch record create --from-json .vouch/sessions/payment-review-record.json --attach empty-commit
```

Example record:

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

## 5. Inspect The Result

```sh
vouch report \
  --person "Manuel Ibar <manuel.ibar@gmail.com>" \
  --path internal/payment \
  --format table
```

Reviewed-only lines are L1. Endorsed lines are L2. Unknown lines remain L0 until a valid later record covers them.
