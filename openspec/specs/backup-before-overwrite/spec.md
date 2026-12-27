# backup-before-overwrite Specification

## Purpose
Guarantees that existing files are backed up before any restore operation overwrites them, enabling rollback.

## Requirements
### Requirement: Pre-Overwrite Backup

The system SHALL create a backup of any existing file before a restore operation overwrites it.

#### Scenario: Existing config file is backed up before restore
- **WHEN** `apply --EnableRestore` overwrites an existing config file
- **THEN** the original file is copied to `state/backups/<timestamp>/` before the overwrite
- **AND** the backup preserves the original file's relative path structure

#### Scenario: No backup when target does not exist
- **WHEN** `apply --EnableRestore` writes a config file to a path where no file previously existed
- **THEN** no backup entry is created for that file

#### Scenario: Backup occurs for every overwrite strategy
- **WHEN** a restore entry uses any strategy (copy, merge-json, merge-ini, append)
- **THEN** the existing target file is backed up before the strategy executes
- **AND** the backup is a complete copy, not a diff or partial snapshot

### Requirement: A file that is open in another program is named and stays as it was

A restore entry that cannot write or delete a file because another program holds it open SHALL be `failed`, SHALL leave that file as it was, and SHALL name it in a plain sentence. The engine SHALL go by the error number of the system, not by its text.

#### Scenario: One file is open
- **WHEN** a restore entry of any type that writes files has a target that another program holds open
- **THEN** the entry is `failed` with an `error` that names the file and says to close it
- **AND** the outcome of the run is not complete

#### Scenario: A file of a folder is open
- **WHEN** a `copy` entry writes a folder and another program holds one of its files open
- **THEN** the other files are written, the entry is `failed` and names the open file by its path in the folder
- **AND** a revert undoes what the entry wrote

#### Scenario: A file that nobody else may read
- **WHEN** a program does not let others read a file that an entry changes, so that no backup can be made
- **THEN** the entry writes nothing and names that file

#### Scenario: An open file in a config set
- **WHEN** another program holds a file open that a config set changes
- **THEN** the set is rolled back and its items name the file
- **AND** the rollback does not write a file that the set had not changed
