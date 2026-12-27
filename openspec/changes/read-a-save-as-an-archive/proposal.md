## Why

`plan`, `apply`, `verify` and `restore` take a save as its archive. `profile validate` and
`profile inspect` took only a manifest, so a client that wants to check a save or look into it had
to unpack it first and needed a reader of its own.

## What Changes

- `profile validate` takes an archive (`.endstate` or `.zip`). It is valid when `plan` can load
  its setup. Otherwise there is one error, with the code and the message of `plan`.
- `profile inspect` takes an archive and gives the same as for the manifest among its unpacked
  files. `profile.manifestPath` is the path that the command was given.
- `profile inspect` returns `sourceInventory`, as the setup has it.
- `capabilities` returns `features.profileArchives: true`. A client that sees it can give the archive to
  the commands that the contract names and unpacks nothing.
- The contracts say which form of a setup they mean: an archive, or a folder that a person wrote
  or unpacked. The list of setups in a client keeps every format of a name.

A path of a manifest gives the same answers as before, with `sourceInventory` added. An archive
used to be refused by both commands.

## Impact

- Engine: the commands `profile validate` and `profile inspect`, and `capabilities`
- Contracts: `cli-json-contract.md`, `profile-contract.md`, `gui-integration-contract.md`; `readme.md`
- A client changes when it wants to. The answers only gain fields.
