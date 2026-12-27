## ADDED Requirements

### Requirement: A field whose absence changes the outcome needs its own version

A new manifest field SHALL come with a new version of the file when its absence changes what is installed, saved, left out or removed. The engine SHALL write that version only for a file that has the field, so that an engine that does not know the field refuses the file. A field that only says more about what the file holds SHALL need no new version.

#### Scenario: A save leaves an app out

- **WHEN** a save has an app in `leftOut` or in `waitingApps`
- **THEN** it has `version` 3, and `form` has the version by which the rest of the file is read

#### Scenario: A save that uses no such field

- **WHEN** a save has no app in `leftOut` or `waitingApps`
- **THEN** it has version 1 or 2, and an engine that knows only those reads it

## MODIFIED Requirements

### Requirement: Breaking Changes Require Major Version Bump

Any change that removes, renames, or changes the type of an existing schema field SHALL be accompanied by a major version increment.

#### Scenario: Removed field triggers major version bump
- **WHEN** a previously required field is removed from the manifest schema
- **THEN** the schema major version is incremented
- **AND** the changelog documents the breaking change

#### Scenario: Renamed field triggers major version bump
- **WHEN** an existing field is renamed in the manifest or envelope schema
- **THEN** the schema major version is incremented
- **AND** consumers relying on the old field name receive a clear error

#### Scenario: Additive changes do not require major bump
- **WHEN** a new optional field is added to the schema, and its absence does not change what is installed, saved, left out or removed
- **THEN** the major version is not incremented
- **AND** existing consumers continue to function without modification
