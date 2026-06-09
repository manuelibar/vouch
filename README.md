# VOUCH CLI

VOUCH is a Cobra-based Go CLI for line-level human knowledge coverage.

The core CLI is agent-agnostic: it resolves scopes, writes Git trailer records, manages ignore/config state, and emits stable JSON or porcelain output for CI/CD and external skills. Review, learning, and transfer workflows should live outside the CLI and use the documented command/API surface.

## Build

```sh
make build
```

The local binary is written to `bin/vouch`.

## Verify

```sh
make test
make vet
make race
```

## Core Commands

```sh
vouch init
vouch config validate
vouch scope resolve --base main --head HEAD --format json
vouch record endorsement --scope internal/payment/webhook.go#L44-L63
vouch report --format porcelain
vouch ignore add --pattern "vendor/**"
```

See `docs/reference/cli-api.md` for the stable command contract.

## Agent Skills

Repo-local skills live under `skills/`:

- `vouch-review-session`
- `vouch-learning-roadmap`
- `vouch-transfer-roadmap`

Install them into the local Codex skills directory with:

```sh
make install-skills
```

The skills call the CLI JSON/porcelain APIs; they do not add agent behavior to the `vouch` binary.

The skills include deterministic Go helper scripts:

```sh
go run skills/vouch-review-session/scripts/build_review_record.go --help
go run skills/vouch-learning-roadmap/scripts/build_learning_packet.go --help
go run skills/vouch-transfer-roadmap/scripts/build_transfer_plan.go --help
```

Validate skill structure and scripts with:

```sh
make validate-skills
```
