# Record Reviewed Scopes

Reviewed scope means a person has examined the current lines but does not necessarily endorse them. It maps to L1.

## Review The Branch Diff

```sh
vouch scope resolve --base main --head HEAD --format json
vouch record review --base main --head HEAD
```

The first command resolves the source map. The second records that the human reviewed the resolved lines. VOUCH records:

- `Vouch-Type: review`
- `Vouch-Human`
- `Vouch-Agent`
- `Vouch-Base`
- `Vouch-Head`
- one or more `Vouch-Reviewed-Scope` trailers

## Review Specific Files Or Lines

```sh
vouch record review --scope internal/payment/webhook.go#L44-L63

vouch record review \
  --base main \
  --head HEAD \
  --path internal/payment/webhook.go \
  --lines 44:91
```

Line ranges are inclusive. The least review unit is one complete line.

## Review Without Agent Assistance

```sh
vouch record review \
  --path internal/payment/webhook.go \
  --lines 44:91
```

The record must include:

```text
Vouch-Agent: none
```

Agent-assisted review sessions should use a skill and write record metadata through `vouch record create --from-json`.

## Print Instead Of Committing

```sh
vouch record review \
  --path internal/payment/webhook.go \
  --lines 44:91 \
  --attach print
```

Use `--attach print` when another process will create the commit. Printed records must still be ordinary Git commit messages with valid trailers.
