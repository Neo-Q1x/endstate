## ADDED Requirements

### Requirement: One Saved Version Gets A Folder
For the saved versions of one config set, the engine SHALL give out the targets in this order: first the `--restore-target` mappings, then each target to the saved version that the same detector found with the same version, the one from this very target first. A mapped target SHALL go to no other version, also when the mapped one does not fit. A version that gets no target SHALL be `skipped` with the reason `other_version_chosen`, unless a later requirement gives another reason.

#### Scenario: The same version comes before a newer one
- **WHEN** a save holds 2024.3 and 2025.2 and the computer has the folder of 2024.3 alone
- **THEN** the settings of 2024.3 are written
- **AND** the row of 2025.2 has the reason `other_version_chosen`
- **AND** the outcome is `partial`, because the newer settings stayed out

#### Scenario: Each version has a folder
- **WHEN** a save holds 2025.2 and 2026.1 and the computer has the folders of 2025.2 and 2026.2
- **THEN** 2025.2 is written into 2025.2 and 2026.1 into 2026.2

### Requirement: Only The Newest Goes Into A Folder Of Another Version
Only the newest of all saved versions that a target can take SHALL get a target of another version. When it already has a target, an older one SHALL get nothing. Of two saved versions with the same number, the one that the detector of the target found comes first.

When several targets remain and no installed version decides, the newest and the older versions SHALL have the reason `ambiguous_target_instance`.

#### Scenario: The newest version has its own folder
- **WHEN** a save holds 2024.3 and 2025.2 and the computer has the folders of 2023.1 and 2025.2
- **THEN** 2025.2 is written into 2025.2 and nothing into 2023.1
- **AND** the row of 2024.3 has the reason `other_version_chosen`

#### Scenario: The installed version decides
- **WHEN** a save holds 2025.2, the computer has the folders of 2024.3 and 2026.1, and the package manager names 2026.1.3 alone
- **THEN** 2025.2 is written into 2026.1

#### Scenario: Nothing decides between two folders
- **WHEN** a save holds 2024.3 and 2025.2, the computer has the folders of 2023.1 and 2026.1, and no installed version is known
- **THEN** both rows have the reason `ambiguous_target_instance` and nothing is written

#### Scenario: Two saved versions and one newer folder
- **WHEN** a save holds 2024.3 and 2025.2 and the computer has the folder of 2026.1 alone
- **THEN** the settings of 2025.2 are written into the folder of 2026.1
- **AND** the row of 2024.3 has the reason `other_version_chosen` and names 2025.2

### Requirement: A Leftover Folder Gets Nothing
Without a mapping, settings of another version SHALL go only into a target of the only installed version. When the installed version is not known, they SHALL go into the newest target only if no other free target could take them. If several could, the reason SHALL be `ambiguous_target_instance`. An installed version that is older than every folder counts as not known. This holds for targets whose version comes from the name of the folder.

#### Scenario: The installed version is not known
- **WHEN** a save holds 2025.2 and 2026.1, the computer has the folders of 2024.1 and 2025.2, and no installed version is known
- **THEN** 2025.2 is written into 2025.2 and nothing into 2024.1
- **AND** the row of 2026.1 has the reason `other_version_chosen`

#### Scenario: Only an older folder and an unknown installed version
- **WHEN** a save holds 2025.2, the only folder is 2023.1, and no installed version is known
- **THEN** 2025.2 is written into 2023.1
- **AND** the remediation asks a person who uses a newer version to start it once, to close it and to restore again

#### Scenario: Only a newer folder and an unknown installed version
- **WHEN** a save holds 2025.2, the only folder is 2026.1, and no installed version is known
- **THEN** 2025.2 is written into 2026.1, and the row asks for no first start

#### Scenario: An older folder was left behind
- **WHEN** a save holds 2025.2 and 2026.1, the computer has the folders of 2024.1 and 2025.2, and the package manager names 2025.2.1 alone
- **THEN** 2025.2 is written into 2025.2 and nothing into 2024.1
- **AND** the row of 2026.1 has the reason `other_version_chosen` and the option for the folder of 2025.2
- **AND** the outcome is `partial`

### Requirement: An Older Folder Asks About A Newer App
When the installed version is not known and settings go by themselves into the folder of an older version, the remediation SHALL say to start a newer version once, if the person uses one, to close it and to restore again. This alone SHALL NOT make a run `partial`.

#### Scenario: A person chose the older folder by hand
- **WHEN** a mapping sends 2025.2 into 2023.1, and no installed version is known
- **THEN** the row does not ask for the first start of a newer version

### Requirement: Settings Wait For The Folder Of The Installed Version
When the installed version is known and no folder belongs to it, the newest saved version that got no target and no mapping SHALL have the reason `first_start_needed`, unless a version that is as new or newer has one. The row SHALL name the installed version and have no `targetInstanceId`. The remediation SHALL give the command that restores this module alone, and MAY give the option for a folder that is there. The run SHALL be `partial`.

#### Scenario: The installed app is newer than the only folder
- **WHEN** a save holds 2025.2, 2026.1.3 is installed, and the only folder is 2023.1
- **THEN** nothing is written, and the row has the reason `first_start_needed` and names 2026.1.3
- **AND** the remediation has `--restore-filter` with the module, and the option for the folder of 2023.1
- **AND** the outcome is `partial`

#### Scenario: One of two versions has its folder
- **WHEN** a save holds 2025.2 and 2026.1, 2026.1.3 is installed, and the only folder is 2025.2
- **THEN** 2025.2 is written into 2025.2
- **AND** the row of 2026.1 has the reason `first_start_needed`

#### Scenario: A person chooses the older folder
- **WHEN** a person repeats the restore with the option for the folder of 2023.1
- **THEN** the settings are written into it after a backup

### Requirement: Settings That Fit Only Another Folder Say So
When a saved version does not fit the folder of the installed version, or the newest folder when the installed version is not known, but fits another one, the reason SHALL be `only_another_folder_fits`. Nothing SHALL be written there without a mapping, and the remediation SHALL give the option for that folder.

#### Scenario: One saved version and an older folder that fits
- **WHEN** the settings of 2025.2 fit the folder of 2024.1 but not that of the installed version 2026.1
- **THEN** nothing is written and the reason is `only_another_folder_fits`

### Requirement: Versions And Folders Have Fields Of Their Own
A row of `configResolutions[]` and its event SHALL give these facts in fields when the engine knows them: the version of a folder that differs from that of the settings, the installed version, that it has no folder, all saved versions when there are several, the folders that get nothing, and the folders that a person can choose. An absent field SHALL mean that the engine does not say it.

#### Scenario: A client shows a choice
- **WHEN** a row has `folderChoices[]`
- **THEN** each entry has the finished value for `--restore-target`, and that value works when it is used alone

#### Scenario: The installed version is not known
- **WHEN** the engine does not know the installed version
- **THEN** the row has neither `installedVersion` nor `installedWithoutFolder`

### Requirement: The Installed Version Has The Settings Or Is Named
A row SHALL name each target of the only installed version that gets no settings, and each target that is newer than the newest one that got settings. It SHALL say why nothing goes there by itself. This alone SHALL NOT make a run `partial`.

#### Scenario: Two newer folders and an unknown installed version
- **WHEN** a save holds 2025.2, the computer has the folders of 2025.2, 2025.3 and 2026.1, and no installed version is known
- **THEN** 2025.2 is written into 2025.2
- **AND** the row names the folders of 2025.3 and 2026.1

### Requirement: The Row Gives The Option For A Named Folder
The remediation SHALL give the finished `--restore-target` option of the newest intact saved version that the named target can take. When a mapping was given for that version, the remediation SHALL say that the option replaces it. When no saved version fits, the message SHALL say so, and the remediation SHALL give no option and say to set the settings there by hand.

#### Scenario: A person chose the older folder
- **WHEN** a mapping sends 2025.2 into 2023.1, and the folder of the installed version 2026.1 gets nothing
- **THEN** the remediation gives the option for 2026.1 and says that it takes the place of the earlier one

#### Scenario: A check after the restore
- **WHEN** `verify` checks settings that went into 2025.2, and the folder of 2026.1 got nothing
- **THEN** the message of the item names the folder of 2026.1 and the option for it

#### Scenario: The save has the older of two versions
- **WHEN** a save holds 2025.2 and the computer has the folders of 2025.2 and 2026.1
- **THEN** the settings are written into 2025.2 and nothing into 2026.1
- **AND** the row names the folder of 2026.1 and gives the option for it

#### Scenario: The settings are the same already
- **WHEN** the files in the folder of 2025.2 are the same as in the save, and the computer has the folder of 2026.1 too
- **THEN** the row has the reason `already_up_to_date`
- **AND** it still names the folder of 2026.1 and gives the option for it

#### Scenario: Files for the same version only
- **WHEN** a save holds layouts of 2025 and the computer has the folders of 2025 and 2026
- **THEN** the row says that the layouts do not fit the folder of 2026, and gives no option for it

### Requirement: The Answer Offers The Other Saved Versions
The reason `other_version_chosen` SHALL come only when the save holds several versions of the config set. A row with it SHALL have its `captureId` and the `targetInstanceId` of the folder that it can take instead. The message SHALL name its version and, when another one comes first, that version too. The remediation SHALL give the finished `--restore-target` option. Each option and each candidate that a row offers SHALL lead to that target when it is used alone.

#### Scenario: A client lists what a save can restore
- **WHEN** a save holds the versions 2024.3 and 2025.2 of one config set
- **THEN** `restoreEntries[]` has a `config-set` row for each, with its own `captureId` and the same `module`

#### Scenario: A person chooses the older version
- **WHEN** a person repeats the restore with the option that the row of 2024.3 gives
- **THEN** the settings of 2024.3 are written after a backup
- **AND** the row of 2025.2 has the reason `other_version_chosen`

### Requirement: A Newer Version That Stayed Out Counts
An apply SHALL be `partial` when a saved version stayed out that is newer than the one that was written, unless a mapping chose so. It SHALL NOT be `partial` for one that is not newer. A saved version whose payload is damaged SHALL keep its place in the order, and no older one SHALL be written in its stead.

#### Scenario: The older version stayed out
- **WHEN** 2025.2 is written and 2024.3 has the reason `other_version_chosen`
- **THEN** the outcome of an otherwise complete run is `complete`

#### Scenario: The newest version is damaged
- **WHEN** the files of the newest saved version fail the integrity check
- **THEN** its row has the reason `payload_integrity_failed` and nothing is written
- **AND** the row of an older version says that the folder gets nothing, and gives the option that writes the older one

### Requirement: The Answer Names Another Version Before The Restore
When settings go into a folder of another version, the message of the row SHALL name the version of the settings and the version of the folder, in the preview too. Neither the message nor the label SHALL claim that the versions are compatible.

#### Scenario: Newer settings for an older app
- **WHEN** a preview plans the settings of 2026.1 for the folder of 2025.2
- **THEN** the status is `planned`
- **AND** the message names 2026.1 and 2025.2 and says that the app may ignore a part

### Requirement: The Answer Names An Installed Version Without A Folder
When the package manager names one installed version and no folder belongs to it, a message SHALL name it and ask for the first start of the app and another restore, also when the settings go into the folder of their own version. It SHALL NOT do so for a version that is older than every folder, because that can be a build number.

#### Scenario: The settings are back in the folder of their own version
- **WHEN** 2026.1.3 is installed, the only folder is 2025.2, and the settings of 2025.2 go into it
- **THEN** the message says that no folder of 2026.1.3 was found
- **AND** it says to start the app once, to close it and to restore again

### Requirement: The Answer Asks For The First Start Of An App
When a module finds its folder with `path` detectors alone, no folder fits, and the app is installed, this run installs it or the module names no package, the reason SHALL be `first_start_needed`. The remediation SHALL say to start the application once and to close it, and SHALL give the command that restores this module alone. The reason SHALL make the run `partial`, in the preview too.

#### Scenario: A new computer
- **WHEN** a run installs an app that makes its settings folder at the first start
- **THEN** the reason is `first_start_needed`
- **AND** the remediation has `--restore-filter` with the module of this app
- **AND** the outcome is `partial`

#### Scenario: A preview and a run with --only
- **WHEN** an installed app has no folder yet, and `--only` names its module, in a preview and in a run
- **THEN** both give the reason `first_start_needed` and the outcome `partial`

#### Scenario: A module without a package
- **WHEN** a module names no package and no folder fits
- **THEN** the reason is `first_start_needed` and the outcome is `partial`

### Requirement: Files Of LibreOffice Wait For Its First Start
The first start of LibreOffice replaces files in its profile and then sets a sign in its settings file. While that sign is missing on the computer, a restore SHALL write no whole file of a module into the profile, and the reason SHALL be `first_start_needed`, in the preview too. The files SHALL NOT wait when an entry of the module restores exactly that file with the sign. The engine SHALL NOT write the sign itself.

#### Scenario: LibreOffice was never started
- **WHEN** a save has the AutoText of LibreOffice, and the options file on the computer is missing or has no sign
- **THEN** nothing of the module is written, and the outcome is `partial`
- **AND** the remediation has `--restore-filter` with the module
- **AND** that command restores the files after the start, from a save, a `.zip` file and a plain setup file
- **AND** the module has exactly one event with its resolution
- **AND** the check of `rebuild` for the missing profile folder is `skipped` with this reason and is no failure

#### Scenario: An entry of the person
- **WHEN** a restore entry without a module writes into the profile, and LibreOffice was never started
- **THEN** a restore writes it, and one warning says that the first start can replace it

#### Scenario: LibreOffice was started
- **WHEN** the options file on the computer has the sign
- **THEN** a restore writes the files as before

#### Scenario: The settings file cannot be understood
- **WHEN** the options file on the computer is there and the engine cannot read or understand it
- **THEN** nothing of the module is written, and the message says that the engine cannot read the file
- **AND** the remediation says that a start can write the file anew

#### Scenario: An older save brings the sign
- **WHEN** a save holds the options file with the sign, and LibreOffice was never started
- **THEN** a restore writes all files of the module

### Requirement: Settings Of An App That Is Not In The Setup
When a module has a package and finds its folder with `path` detectors alone, the setup does not install that package, and the engine finds neither the package nor a folder, the reason SHALL be `app_not_in_setup`. The message SHALL say that the setup does not install the application and that Endstate did not find it, and the remediation SHALL say what to do when the person uses it. The reason SHALL NOT make a run `partial`.

#### Scenario: The folder of a removed app was saved
- **WHEN** the old computer still had the settings folder of an app that was removed
- **THEN** the row on the new computer has the reason `app_not_in_setup`
- **AND** the outcome of an otherwise complete run is `complete`

### Requirement: A Failed Query Is Not An Absent App
When the package manager does not answer, a module without a fitting folder that the setup does not install SHALL keep the reason `target_not_detected`. The remediation SHALL say that the package manager did not answer, and the reason SHALL make the run `partial`.

#### Scenario: The package manager does not answer
- **WHEN** the setup does not install the app, no folder fits, and the query for its package fails
- **THEN** the reason is `target_not_detected` and the outcome is `partial`

### Requirement: Every Candidate Of A Question Works
The candidates of a row with the reason `ambiguous_target_instance` SHALL be the viable targets alone. When no target is viable, the row SHALL have the reason of the target of the installed version, or else of the newest target.

#### Scenario: Layouts without a folder of their version
- **WHEN** a save holds layouts of 2025 and the computer has the folders of 2024 and 2026
- **THEN** no row has the reason `ambiguous_target_instance`
- **AND** the remediation says to install version 2025 of the app, if possible, and to start it once

## MODIFIED Requirements

### Requirement: Target Instance Selection Never Guesses Latest
The engine SHALL automatically select a target instance only when there is one viable target, one unique exact-version target, or one viable target that belongs to the only installed version of the app. A target that another saved version gets, or that *A Leftover Folder Gets Nothing* rules out, SHALL NOT count as viable. Multiple viable targets SHALL produce `ambiguous_target_instance` until the caller gives a valid mapping. The remediation SHALL name `--restore-target`.

#### Scenario: One target is selected automatically
- **WHEN** exactly one compatible target instance exists and one saved version competes for it
- **THEN** the engine selects it without requiring an explicit mapping

#### Scenario: Two compatible targets are ambiguous
- **WHEN** two side-by-side target instances can accept a captured config set, and no installed version decides
- **THEN** resolution is `unknown`
- **AND** reason is `ambiguous_target_instance`
- **AND** the engine does not select the highest version

#### Scenario: Unique exact version wins over non-exact candidate
- **WHEN** exactly one target instance matches the captured raw/normalized app version and another target is only generation-compatible
- **THEN** the unique exact-version instance is selected

### Requirement: Restore Planning Detects Target Collisions
The engine SHALL reject selected config sets whose resolved target paths are equal, or whose target directories overlap by parent/child containment. Several saved versions of one config set that fit one target are no collision: *One Saved Version Gets A Folder* decides. They SHALL be rejected only when two mappings name the same target, or when two of them have the same version, the same detector and no mapping.

#### Scenario: Exact target collision is blocked
- **WHEN** two selected config sets resolve to the same target file
- **THEN** both are blocked with reason `target_collision`
- **AND** neither target action executes

#### Scenario: Parent-child target overlap is blocked
- **WHEN** one selected action targets a directory containing another selected action's target
- **THEN** the overlapping sets are blocked before mutation

#### Scenario: Two folders of one version
- **WHEN** a save holds two folders of Cinema 4D 2025 and the computer has one other folder of 2025
- **THEN** both report `target_collision` with the option for each, and nothing is written
- **AND** a mapping of one of them writes that one

#### Scenario: The same two folders
- **WHEN** a save holds two folders of Cinema 4D 2025 and the computer has the same two
- **THEN** each goes back into its own folder
