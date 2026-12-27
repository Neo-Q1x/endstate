## ADDED Requirements

### Requirement: A save is read as its archive

`profile validate` and `profile inspect` SHALL take the path of a save, `.endstate` or `.zip`. `profile inspect` SHALL give for a save that it can read what it gives for the manifest among its unpacked files, with the given path as `profile.manifestPath`. It SHALL remove everything that it unpacked before it answers.

#### Scenario: Inspect a save

- **WHEN** `profile inspect` runs with a save that it can read, and again with the manifest among the unpacked files of that save
- **THEN** both answers are the same except for `profile.manifestPath`
- **AND** the folder for unpacked saves holds nothing of the save

#### Scenario: Validate a save

- **WHEN** `profile validate` runs with a save that `plan` can read
- **THEN** `valid` is true, `errors` is empty and `summary` describes its setup

### Requirement: A save is unpacked below the state folder

A command that unpacks a save SHALL do so below the state folder of the engine and not in the system's folder for temporary files.

#### Scenario: The folder for temporary files

- **WHEN** `profile inspect`, `verify`, `apply`, `restore`, `rebuild` or `capture --update` runs with a save, and the system's folder for temporary files has one marked file or is not there
- **THEN** the command does its work
- **AND** that folder is as it was

#### Scenario: A run that was ended

- **WHEN** a run was ended before it removed its folders with the files of a save, collected settings or a preview, below the state folder or, by an earlier version, in the system's folder for temporary files
- **THEN** a later command that unpacks a save removes them, those of an earlier version once they are a day old
- **AND** the files of a run that still works stay

### Requirement: An answer does not name the unpack folder

For an archive, a successful answer SHALL NOT hold the path of the folder where the engine unpacked it. `manifest.path` SHALL be the path that the command was given, and the `source` of a result SHALL be the path as the setup has it.

#### Scenario: Files of an archive

- **WHEN** `profile inspect`, `verify`, `apply`, `restore` or `rebuild` succeeds with an archive, as a preview or as a run
- **THEN** no field of the answer and of the events holds the unpack folder
- **AND** a restored file has the `source` of its entry in the setup

### Requirement: A save that cannot be read has one reason

For a save that `plan` refuses, `profile validate` SHALL return `valid: false` and exactly one entry in `errors`, and `profile inspect` SHALL fail. Both SHALL have the code and the message of `plan`.

#### Scenario: Damaged save

- **WHEN** a file with the extension `.endstate` is no archive
- **THEN** both commands answer with `MANIFEST_PARSE_ERROR` and the message that `plan` has for it

### Requirement: A refused setup gets a message for a save

When the loader refuses the setup in an archive, the message and the advice SHALL be among those that the CLI contract lists for a save.

#### Scenario: Setup with an include

- **WHEN** a command reads an archive whose setup has `includes`
- **THEN** it fails with `MANIFEST_VALIDATION_ERROR` and the message "Endstate cannot read this save."
- **AND** the advice is about the save, and does not ask the person to correct its text

### Requirement: Inspection names the packages of the source

`profile inspect` SHALL return `sourceInventory` as the setup has it, and leave the field out when the setup has none.

#### Scenario: Setup with a list of packages

- **WHEN** a setup has a `sourceInventory` with a list for one package manager
- **THEN** the answer has the same object

### Requirement: Clients can ask for archive support

`capabilities` SHALL return `features.profileArchives: true` when `profile validate` and `profile inspect` take an archive and `plan`, `apply`, `verify` and `restore` use the files in it.

#### Scenario: Client with an older engine

- **WHEN** `capabilities` has no `features.profileArchives`
- **THEN** the client refuses the archive with a sentence that names the update
- **AND** it does not unpack the archive

### Requirement: The files of a setup in an archive come from the archive

For a setup in an archive, the engine SHALL take the eight kinds of file of the profile contract from the archive, refuse the archive, or leave that part out. With `--export DIR` in `restore` or `apply`, the source of a `restore` entry comes from DIR when DIR has it. Each text field of a setup SHALL be in the test's list, either as one of the eight or as none of them.

#### Scenario: A file outside the archive

- **WHEN** a setup in an archive names one of the eight with `..`, `~`, a variable, an absolute path, a drive or a share
- **THEN** the engine refuses the archive or leaves that part out
- **AND** the eight are an include, the source of a `restore` entry, a file in `homeManager.settings.files`, the file of `homeManager.config`, the payload of a captured set, a file in that payload, the module copy of a captured set, and the payload of an earlier kind of captured set (`legacyConfigLanes`).

#### Scenario: A new text field

- **WHEN** a setup gets a text field that is not in the test's list
- **THEN** the test fails until the field is in it
