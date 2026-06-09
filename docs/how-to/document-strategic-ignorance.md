# Document Strategic Ignorance

Strategic ignorance marks code as intentionally outside the knowledge boundary. Ignored code is not unknown; it is reported separately.

## Add A Pattern To `.vouchignore`

```text
internal/generated/**
vendor/**
```

`.vouchignore` is pattern-based. Comments are allowed for readability, but VOUCH does not parse comments as metadata.

## Add An Ignore Entry With The CLI

```sh
vouch ignore add \
  --pattern "internal/generated/**"
```

Optionally attach a note to the ignore record:

```sh
vouch ignore add \
  --pattern "internal/generated/**" \
  --reason "generated from schema"
```

Use `--attach print` when you want to inspect the generated ignore trailers before committing:

```sh
vouch ignore add \
  --pattern "internal/generated/**" \
  --reason "generated from schema" \
  --attach print
```

## List Ignored Code

```sh
vouch ignore list
```

## Report Ignored Coverage

```sh
vouch report --format table
```

Ignored lines appear as their own state:

```text
STATE                 LINES   RATIO
ignored                 530   0.08
unknown/unreviewed    3,900   0.59
reviewed              1,250   0.19
endorsed                910   0.14
```

Use strategic ignorance for code with a real alternate review source, not for uncomfortable code that still needs ownership.
