# Agent-Assisted Pair Review

VOUCH assumes agents are useful review partners but not knowledge holders.

An agent can map a branch, explain call paths, find tests, compare diffs, and generate learning packets. The human still decides whether they can endorse the code.

## Explicit Agent Identity

Every record names agent involvement:

```text
Vouch-Agent: agent-name:model-id
```

or:

```text
Vouch-Agent: none
```

This keeps agent-assisted review distinct from unaided review without treating agent output as endorsement.

## Review Loop

The intended loop is:

1. Agent prepares the source map and questions.
2. Human reviews the relevant lines.
3. Agent proposes evidence commands.
4. Human explains the behavior back.
5. VOUCH records L1 or L2 based on the human's confidence.

The point is not to make review faster at any cost. The point is to create durable, queryable evidence of who endorses current code.
