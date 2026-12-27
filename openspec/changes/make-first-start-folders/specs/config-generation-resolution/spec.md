## ADDED Requirements

### Requirement: A Restore Makes The Folder Of A JetBrains IDE
When a JetBrains IDE is installed and has no settings folder, a restore SHALL make the folder with the name `dataDirectoryName` from the `product-info.json` of the installed IDE, and SHALL write the marker `migrate.config` with the text `merge-configs` in one step.

#### Scenario: A new computer
- **WHEN** a run installs an IDE of a tried version and restores its settings
- **THEN** the folder has the settings and the marker
- **AND** the first start of the IDE keeps the settings and removes the marker

### Requirement: No Folder Without A Known Name And A Tried Version
A restore SHALL make a folder only for a product and a release that were tried with a real IDE. A tried release, such as 2026.3, SHALL include all its updates. When `product-info.json` is not found, the name in it does not fit the `versionPattern` of the module, or the release was not tried, no folder SHALL be made and the reason SHALL be `first_start_needed`.

#### Scenario: A version that was not tried
- **WHEN** the installed IDE is newer than every tried release
- **THEN** no folder is made and the reason is `first_start_needed`

#### Scenario: An update of a tried release
- **WHEN** 2026.3 was tried and 2026.3.2 of the same product is installed
- **THEN** the folder is made

#### Scenario: The name does not fit
- **WHEN** `dataDirectoryName` does not fit the `versionPattern` of the module
- **THEN** no folder is made and the reason is `first_start_needed`

### Requirement: A Preview Says What Depends On The Installed Release
In the preview of a run that installs the IDE, the row SHALL say that the folder is made after the installation if the installed release was tried, and that a first start is needed otherwise.

#### Scenario: A preview before the installation
- **WHEN** a preview plans the installation of an IDE and the restore of its settings
- **THEN** the row names both outcomes and claims neither

### Requirement: A Made Folder Does Not Stop An Import
A restore SHALL make no folder when a folder that only another module finds is there for another edition of the product, and the reason SHALL be `first_start_needed`. A folder that a detector of the module finds SHALL count as an older folder, also when it is from another edition.

#### Scenario: The folder of another edition
- **WHEN** PyCharm is installed without a folder and `PyCharmCE2025.2` is there
- **THEN** no folder is made and the reason is `first_start_needed`

### Requirement: The IDE Names Its Installed Version
The installed version SHALL be `version` in the `product-info.json` of the installed IDE. When that file is not found, it SHALL be the version that the package manager names, if that is newer than the folder. An installed version belongs to the folder whose number it begins with, so 2025.2.1 is not newer than the folder of 2025.2.

#### Scenario: The package manager names a build number
- **WHEN** the package manager names the build 261.22158, and `product-info.json` names 2026.1.3
- **THEN** the installed version is 2026.1.3

### Requirement: An Older Folder Gets Settings Only When The IDE Imports From It
When a JetBrains IDE of a known version has no folder, the settings SHALL go into the older folder whose `options/other.xml`, `options/ide.general.xml` or `options/options.xml` changed last, if that was in the last 180 days. A higher version SHALL count only when the times are equal. This adds one target to *A Leftover Folder Gets Nothing*. Otherwise nothing SHALL be written, and the reason SHALL be `first_start_needed`.

#### Scenario: Only the package manager knows the version
- **WHEN** `product-info.json` is not found, the package manager names 2026.3.2, and the only folder is 2025.2, unused for 200 days
- **THEN** nothing is written and the reason is `first_start_needed`

#### Scenario: Two older folders
- **WHEN** 2026.1 is installed without a folder, the three files of 2024.3 changed last week, and those of 2025.2 changed 100 days ago
- **THEN** the settings are written into 2024.3 and not into 2025.2

#### Scenario: The folder of the former Community edition
- **WHEN** IntelliJ IDEA 2026.1 is installed, the only folder is `IdeaIC2025.2`, and its `options/other.xml` changed a week ago
- **THEN** the settings are written into `IdeaIC2025.2`

#### Scenario: An older folder that was used last week
- **WHEN** 2026.1 is installed, the only folder is 2025.2, and its `options/other.xml` changed a week ago
- **THEN** the settings are written into 2025.2

#### Scenario: An older folder that nobody uses
- **WHEN** 2026.1 is installed, the only folder is 2023.1, and none of its three files changed in the last 180 days
- **THEN** nothing is written and the reason is `first_start_needed`

### Requirement: An Unknown Installed Version Is Said
When the installed version is not known and settings go into an older folder, the answer SHALL say that the installed app may not read it.

#### Scenario: Nothing names the version
- **WHEN** neither `product-info.json` nor the package manager names the installed version, a save holds 2026.1, and the only folder is 2025.2
- **THEN** the settings are written into 2025.2
- **AND** the answer says that the installed app may not read it

### Requirement: An Undo Of A Made Folder
An undo SHALL remove the files that the restore wrote, and the made folder only when nothing else is in it. A marker that the IDE has already removed SHALL be no error.

#### Scenario: An undo after the first start
- **WHEN** the IDE has started, removed the marker and written files of its own
- **THEN** the undo removes the files of the restore and keeps the folder with the files of the IDE
