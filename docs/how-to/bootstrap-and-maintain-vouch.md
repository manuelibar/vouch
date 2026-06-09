# Bootstrap And Maintain VOUCH

Use `vouch init` to make a repository ready for VOUCH records and source-change invalidation.

## Initialize A Repository

From the repository root:

```sh
vouch init
```

This creates or updates the starter VOUCH files:

- `.vouch.yaml`
- `.vouchignore`
- documentation pointers
- a VOUCH-managed `commit-msg` hook

The hook appends source-change invalidation trailers to commits that affect tracked final-state lines. Reports use those trailers to make prior review and endorsement state non-current for the changed lines.

If a non-managed `commit-msg` hook already exists, `vouch init` must not overwrite it. Integrate the VOUCH command into that existing hook chain instead.

## Skip Local Hook Installation

Use this when another hook manager owns `.git/hooks`:

```sh
vouch init --no-hooks
```

The existing hook chain should call:

```sh
vouch record invalidation --staged --commit-msg "$1" --head self
```

`$1` is the commit message path passed by Git to a `commit-msg` hook.

## Repair VOUCH Bootstrap Files

Use repair after upgrading VOUCH or when the local hook is missing:

```sh
vouch init --repair
```

Repair re-creates missing starter files and updates outdated VOUCH-managed hook content. It must not overwrite existing policy decisions in `.vouch.yaml` or remove existing ignore patterns.

## Validate Local Maintenance State

```sh
vouch config validate
```

Validation checks `.vouch.yaml`, `.vouchignore`, and the expected local VOUCH hook installation. When `maintenance.invalidate_on_commit` is `true`, validation should report a missing or outdated hook.
