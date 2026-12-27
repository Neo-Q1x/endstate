## Why

The engine ignores an option that it does not know. A misspelt `--dry-run` therefore runs live, and a misspelt `--sanitize` writes a save that was not sanitised. A command also ignores an option that only another command has: `capture --dry-run` writes a save. `restore --only` restores everything, because `restore` has no such option and nothing says so.

## What Changes

- `apply`, `capture`, `rebuild`, `restore`, `revert` and `export-config` refuse an option that the engine does not know. The error names the option without its value.
- `restore`, `revert` and `export-config` refuse `--only`. `apply`, `rebuild`, `restore`, `revert` and `export-config` refuse `--exclude`. `revert` and `export-config` refuse `--restore-filter`.
- Every command that writes and has no dry run refuses `--dry-run`: `capture`, `import`, `bootstrap`, `backup`, `account` and `schedule`.
- Every command but `plan` refuses `--target`, every command but `plan` and `apply` refuses `--show-left-out`, and every command but `apply` refuses `--expect-manifest-hash`.
- `rollback` and `native` refuse every argument that they do not have, as before. Every other command refuses an option that the engine does not know in the same way, also those that only read, because their answer would be to another question.
- Two commands go on without an unknown option. A client asks `capabilities` before it knows the options of the engine. A saved task starts `schedule run`, and nobody reads its error, so a refusal would end the daily check and its save. This run writes a warning to stderr.
- A command still ignores an option of another command that is not named here, for example `capture --prune`.

A script that passes a stray option, or `--dry-run` to a command without a dry run, now stops with an error before anything changes. No released desktop app sends such an option, and no released engine wrote one into a scheduled task or timer. A test runs all these command lines through the parser.

## Capabilities

### Modified Capabilities

- `cli-source-of-truth`: a command refuses an unknown option, a scheduled run goes on without it, and a command without a dry run refuses `--dry-run`.

## Impact

- `go-engine/cmd/endstate/main.go`
- `docs/contracts/cli-json-contract.md`
- `readme.md`
