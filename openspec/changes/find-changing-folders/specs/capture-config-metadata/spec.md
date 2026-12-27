## ADDED Requirements

### Requirement: An Installed App Without A Settings Folder Stays In The Answer
When the package of a module is installed and no instance of its `path` detectors is found, capture SHALL list the module in `configModules[]` with the status `skipped` and the reason `not_found`. The package SHALL keep its row in `configModuleMap`.

#### Scenario: Only a backup folder is there
- **WHEN** the package of an app is installed and its only folder is `Example2026.1-backup`
- **THEN** `configModules[]` has an entry for the app with the status `skipped` and the reason `not_found`
- **AND** `configModuleMap` has the package

#### Scenario: Neither the app nor a folder is there
- **WHEN** no package and no folder of a module is found
- **THEN** `configModules[]` has no entry for it
