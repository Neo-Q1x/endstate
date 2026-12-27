## ADDED Requirements

### Requirement: The Catalogue Has No Wildcard That Nothing Resolves
A shipped module SHALL NOT have a wildcard in a source of `capture.files`, in the target of a restore that writes, or in the path of a check. A settings folder with a changing name SHALL be found by a `path` detector whose wildcard stands in the last folder name and whose `versionPattern` describes the whole name. An app whose folder cannot be found this way SHALL save nothing from it, and `docs/what-a-save-holds.md` SHALL name the app.

#### Scenario: A source with a wildcard
- **WHEN** a module of the catalogue has the source `%APPDATA%\Example*\options.xml`
- **THEN** the catalogue test fails and names the module and the source

#### Scenario: Two editions with names that begin alike
- **WHEN** one edition uses `PyCharmCE2025.2` and another one `PyCharm2025.2`
- **THEN** each folder fits the detector of one module only

### Requirement: A Path Detector Follows Links Above Its Folder Only
A `path` detector SHALL follow the links in the path above the last folder name before it expands the wildcard, and the instance SHALL have the real place as its root. A link that leads to a network share SHALL end the detection with a diagnostic, and the engine SHALL NOT open the share. A link at the matched folder or below it SHALL be refused, as before. Capture and restore SHALL use the same place.

#### Scenario: The parent folder is on another drive
- **WHEN** `%APPDATA%\Example` is a link to a folder on another local drive, and `Example 2.0` is in it
- **THEN** capture saves the settings of `Example 2.0`
- **AND** a restore through the same link writes them into that folder

#### Scenario: The version folder is a link
- **WHEN** `Example 2.0` itself is a link
- **THEN** capture saves nothing of it and gives the reason

#### Scenario: The parent folder leads to a network share
- **WHEN** `%APPDATA%\Example` is a link to a network share
- **THEN** capture saves nothing of the app and gives the reason
- **AND** the engine does not contact the share

### Requirement: Binary Settings Go Into The Same Version Only
A config set that holds binary files whose format no source describes SHALL have one generation for each version and no migration between them.

#### Scenario: A layout of an older version
- **WHEN** a save holds the layouts of Cinema 4D 2025 and the computer has the folder of 2026
- **THEN** the layouts are not written and the answer gives the reason
- **AND** the scripts are written

#### Scenario: A version that the module does not know
- **WHEN** the computer has the folder of a Cinema 4D version without a generation
- **THEN** its layouts are not saved and the answer names the version
- **AND** its scripts are saved

### Requirement: An Earlier Module Name Keeps Working
When two shipped modules become one, the engine SHALL accept the earlier name in `configModules`, in `--only`, in `--restore-filter` and in a save, and SHALL use the present module for it.

#### Scenario: A restore with the earlier name
- **WHEN** a person restores a save with `--restore-filter apps.intellij-idea-ultimate`
- **THEN** the settings of `apps.intellij-idea` are restored
- **AND** no warning says that the name is unknown

## MODIFIED Requirements

### Requirement: Engine-Owned Instance Detection Supports Package and Versioned Paths
Schema-v2 modules SHALL declare instance detectors from the engine-supported allowlist. The first release SHALL support `package` detectors and `path` detectors with engine-expanded globs and optional named version extraction. Detector results SHALL be normalized, deduplicated, deterministically ordered, and assigned stable instance IDs. A `path` detector SHALL emit 64 instances at most. When more folders match, detection SHALL fail with a diagnostic and emit none.

#### Scenario: Package detector preserves version evidence
- **WHEN** a matched package record includes a backend, package ref, and installed version
- **THEN** the detector emits an instance containing the backend/ref, raw version, normalized version when parseable, and a stable instance ID

#### Scenario: Path detector expands side-by-side versions
- **WHEN** a path detector glob matches two versioned configuration roots
- **THEN** the engine emits two separate instances and capture saves both

#### Scenario: Wildcard is not treated literally
- **WHEN** a path detector contains an engine-supported wildcard
- **THEN** the engine expands the wildcard before existence checks and capture

#### Scenario: Too many folders match
- **WHEN** 65 folders match the glob and the version pattern of a path detector
- **THEN** the engine saves none of them
- **AND** the answer says that too many folders match
