# CLI API

This page defines the stable command surface for the VOUCH CLI.

## Global Options

```text
--repo <path>              Repository root. Defaults to current Git repository.
--human <identity>         Human identity as "Name <email>".
--config <path>            Path to .vouch.yaml.
--format <format>          Command-specific output format.
```

Identity precedence is explicit flags, `.vouch.yaml`, Git human identity fallback, then error.

## `vouch init`

Creates starter `.vouch.yaml`, `.vouchignore`, documentation pointers, and the VOUCH-managed Git commit hook.

```text
vouch init
vouch init --no-hooks
vouch init --repair
```

By default, `vouch init` installs or updates a managed `commit-msg` hook that records source-change invalidations for affected final-state lines. Use `--no-hooks` when another hook manager will call the VOUCH invalidation command itself. Use `--repair` to re-create missing starter files and update an outdated managed hook without changing existing policy decisions.

If a non-managed `commit-msg` hook already exists, `vouch init` must not overwrite it. It may add a managed block only when it can do so safely; otherwise it should report the hook command that the existing chain must call.

## `vouch config`

```sh
vouch config identity set --name <name> --email <email>
vouch config identity show
vouch config policy list
vouch config validate
```

`config validate` validates `.vouch.yaml`, `.vouchignore`, and the expected local VOUCH hook installation.

## `vouch scope`

Resolves selectors into canonical source scopes with hashes.

```text
vouch scope resolve [--scope <path#Lstart-Lend>]
                    [--base <rev>] [--head <rev>] [--branch <name>]
                    [--path <glob>] [--lines <start:end>]
                    [--policy <name>]
                    [--format table|json|porcelain]
```

If omitted, `--base` defaults to `.vouch.yaml` `default_base`, and `--head` defaults to `HEAD`.

Examples:

```sh
vouch scope resolve --base main --head HEAD --format json
vouch scope resolve --path internal/payment/webhook.go --lines 44:91 --format json
vouch scope resolve --scope internal/payment/webhook.go#L44-L63 --format json
```

Resolved scopes include `ignored` status from the effective ignore set: `.vouchignore` plus committed `Vouch-Type: ignore` records.

## `vouch record`

Creates review, endorsement, and withdrawal records. The command records human knowledge state; it does not conduct a review session.

Direct human record subcommands create unaided records with `Vouch-Agent: none`. Agent-assisted records should use `vouch record create --from-json` so the payload can carry the agent used for that session.

Review, endorsement, and withdrawal records reject scopes that are currently ignored, whether they come from direct subcommands or `record create --from-json`. Remove or narrow the ignore entry first if the code should re-enter the knowledge boundary.

```text
vouch record review [--scope <path#Lstart-Lend>] [--base <rev>] [--head <rev>]
                    [--path <glob>] [--lines <start:end>]
                    [--attach empty-commit|amend|print]

vouch record endorsement [--scope <path#Lstart-Lend>] [--base <rev>] [--head <rev>]
                         [--path <glob>] [--lines <start:end>]
                         [--attach empty-commit|amend|print]

vouch record withdrawal [--scope <path#Lstart-Lend>] [--reason <text>]
                        [--attach empty-commit|amend|print]

vouch record invalidation --staged --commit-msg <path>
                          [--base <rev>] [--head self|<rev>]

vouch record create --from-json <file|->
                    [--attach empty-commit|amend|print]
```

Examples:

```sh
vouch record review --base main --head HEAD --path internal/payment/webhook.go
vouch record endorsement --scope internal/payment/webhook.go#L44-L63
vouch record withdrawal --scope internal/payment/webhook.go#L44-L63 --reason "No longer confident in retry behavior."
vouch record invalidation --staged --commit-msg .git/COMMIT_EDITMSG --head self
vouch record create --from-json .vouch/sessions/payment-review-record.json
```

`vouch record invalidation` is the low-level command used by the hook installed through `vouch init`. It computes affected final-state line ranges from the staged source diff and appends `Vouch-Type: invalidation` trailers to the commit message. It resolves `--base` to a concrete revision before writing trailers and uses `Vouch-Head: self` when the trailers belong to the commit being created. It is not a human withdrawal and does not require `Vouch-Human`.

`vouch record create --from-json` resolves symbolic `head` and `base` values such as `HEAD` or `main` to concrete Git revisions before rendering trailers. It also rejects currently ignored review, endorsement, and withdrawal scopes. `head: "self"` is rejected for normal records; it is reserved for invalidation trailers embedded in the source commit they describe.

## `vouch report`

Single reporting surface for repository, person, path, and policy views.

```text
vouch report [--person <person>] [--path <glob>] [--policy <name>] [--no-fail]
             [--format table|markdown|json|porcelain]
```

Reports include knowledge distribution by person, silos, gaps, state coverage, per-person coverage, per-path coverage, per-policy coverage, and threshold comparisons.

Examples:

```sh
vouch report --format table
vouch report --person "Ana Torres <ana@example.com>" --format markdown --no-fail
vouch report --policy tier-1-payment --format porcelain
vouch report --person "Ana Torres <ana@example.com>" --format json --no-fail
```

By default, `vouch report` exits non-zero when selected thresholds fail. Use `--no-fail` for exploratory, agent, or artifact-generation workflows that need the report body even when the current state is below thresholds.

## `vouch ignore`

Adds or lists strategic ignorance entries.

```text
vouch ignore add --pattern <glob> [--reason <text>]
                 [--attach empty-commit|amend|print]
vouch ignore list [--path <glob>] [--format table|markdown|json]
```

Examples:

```sh
vouch ignore add --pattern "vendor/**"
vouch ignore add --pattern "internal/generated/**" --reason "generated from schema"
vouch ignore list --format table
```

`ignore add` always updates `.vouchignore`. When `--reason` is provided, it also creates a `Vouch-Type: ignore` record with `Vouch-Ignored-Scope` and `Vouch-Reason`; `--attach` controls whether that record is committed, amended, or printed.

## Commands Not Included

There are no core CLI commands named `review`, `learn`, `transfer`, `status`, `explain`, or `hooks`. Use `vouch init` for bootstrap and hook repair, `vouch scope resolve` for source maps, `vouch report` for state, `vouch record` for record creation, and skills for guided workflows.
