## ADDED Requirements

### Requirement: A command refuses an option that the engine does not know

A command SHALL refuse an option that the engine does not know, before it changes anything. `capabilities` SHALL answer without that option, because a client asks it before it knows the options. The error SHALL name the option and SHALL NOT repeat its value.

#### Scenario: Misspelt option of a command that writes

- **WHEN** `endstate backup delete --backup-id b1 --confrim` is run
- **THEN** the command fails with `MANIFEST_VALIDATION_ERROR`, and the message names `--confrim`
- **AND** nothing is deleted

#### Scenario: Misspelt option of a command that reads

- **WHEN** `endstate plan --manifest setup.jsonc --onyl apps.example` is run
- **THEN** the command fails, and the message names `--onyl`

#### Scenario: Handshake

- **WHEN** `endstate capabilities --json` is run with an option that the engine does not know
- **THEN** the command answers as it does without the option

### Requirement: A saved schedule goes on without an unknown option

`schedule run` SHALL go on without an option that the engine does not know, and SHALL write a warning to stderr that names the option without its value. Every command line that a released engine wrote into a scheduled task or timer SHALL stay valid.

#### Scenario: Saved task with an option of a newer engine

- **WHEN** a saved task starts `endstate schedule run --root <path> --newer-option --json`
- **THEN** the check runs, and stderr has a warning that names `--newer-option`
- **AND** stdout has only the envelope

### Requirement: Six commands that write refuse a selection that they do not have

`apply`, `capture`, `rebuild`, `restore`, `revert` and `export-config` SHALL refuse `--only`, `--exclude` and `--restore-filter` where the command does not limit itself by that option, except `capture --restore-filter`, which has no effect. The error SHALL name the option and SHALL NOT repeat its value.

#### Scenario: Misspelt preview

- **WHEN** `endstate apply --manifest setup.jsonc --dryrun` is run
- **THEN** the command fails with `MANIFEST_VALIDATION_ERROR`, and the message names `--dryrun`
- **AND** nothing is installed or written

#### Scenario: Selection that the command does not have

- **WHEN** `endstate restore --manifest setup.jsonc --enable-restore --only apps.example` is run
- **THEN** the command fails, and the message names `--only`
- **AND** no setting is restored

#### Scenario: Misspelt preview of an export

- **WHEN** `endstate export-config --manifest setup.jsonc --dryrun` is run
- **THEN** the command fails, and the message names `--dryrun`
- **AND** no file is exported

### Requirement: A command without a dry run refuses `--dry-run`

A command that writes and has no dry run (`capture`, `import`, `bootstrap`, `backup`, `account` and `schedule`) SHALL refuse `--dry-run` with the error for an unknown option, before it changes anything.

#### Scenario: Dry run that the command does not have

- **WHEN** `endstate capture --dry-run` is run
- **THEN** the command fails with `MANIFEST_VALIDATION_ERROR`, and the message names `--dry-run`
- **AND** no save is written
