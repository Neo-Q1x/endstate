## Why

`endstate --version` prints the usage text, and `endstate version` is an unknown command. A person who reports a problem finds the version only in the JSON envelope of another command.

## What Changes

- `endstate version` and `endstate --version` print `endstate <version>`.
- With `--json` both give the standard envelope with `data.version`.
- `capabilities` lists `version`.

## Capabilities

### Modified Capabilities

- `cli-source-of-truth`: the CLI prints its version.

## Impact

- `go-engine/cmd/endstate/main.go`, `go-engine/internal/commands`
- `docs/contracts/cli-json-contract.md`
- `readme.md`
