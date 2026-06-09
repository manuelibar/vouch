# Record Endorsed Scopes

Endorsed scope means a person claims current accountability for the lines as a knowledge holder. It maps to L2.

## Endorse Explicit Lines

```sh
vouch record endorsement --scope internal/payment/webhook.go#L44-L63
```

Default attach behavior comes from `.vouch.yaml`:

```yaml
records:
  default_attach: empty-commit

maintenance:
  invalidate_on_commit: true
```

## Endorse With A Human Override

```sh
vouch record endorsement \
  --human "Ana Torres <ana@example.com>" \
  --scope internal/payment/webhook.go#L44-L63
```

## Endorse A Branch Diff

```sh
vouch record endorsement --base main --head HEAD
```

Branch endorsement should be used only after the person has reviewed the final diff and can explain the affected behavior.

## Choose How The Record Is Attached

```sh
vouch record endorsement --scope internal/payment/webhook.go#L44-L63 --attach empty-commit
vouch record endorsement --scope internal/payment/webhook.go#L44-L63 --attach amend
vouch record endorsement --scope internal/payment/webhook.go#L44-L63 --attach print
```

`empty-commit` is the default because it keeps knowledge records visible, pushable, and reversible without changing source files.

## Withdraw An Endorsement Back To Reviewed

```sh
vouch record withdrawal \
  --scope internal/payment/webhook.go#L44-L63 \
  --reason "I reviewed the retry path again and no longer endorse the timeout behavior."
```

Withdrawal records move the person's current state for the scope from L2 to L1. They do not delete historical endorsements.
