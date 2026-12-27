## MODIFIED Requirements

### Requirement: Selection tokens are namespaced by kind

A bare `--only` token SHALL select a detected app by its capture id. A token prefixed `apps.` SHALL select a config module by its catalog id. A bare token SHALL NOT be interpreted as a config module id. With `--update`, a token SHALL also select an entry of `leftOut` by `<source>:<ref>`, where `%2C` stands for a comma.

#### Scenario: A bare token selects an app

- **WHEN** `--only vscode` is parsed
- **THEN** `vscode` is treated as an app id and not as a config module id

#### Scenario: A prefixed token selects a config module

- **WHEN** `--only git-git,apps.vscode` is parsed
- **THEN** `git-git` is an app selection and `apps.vscode` is a config module selection

#### Scenario: A token names an app that the save left out

- **WHEN** `capture --update --only winget:Example.Mixer` runs, and `leftOut` names that app
- **THEN** the save holds the app when it is installed, and `leftOut` no longer names it

### Requirement: Capture selection is validated before anything is written

A selection SHALL be rejected with `MANIFEST_VALIDATION_ERROR` before any manifest or bundle is written when: it names app ids that were not detected and that no entry of an updated save has; it names config module ids absent from the catalog; it is empty after normalisation; or it names config modules without naming any app.

A capture must contain at least one app, so a module-only selection has no valid result.

#### Scenario: An undetected app id is rejected

- **WHEN** `capture --only <detected app>,<undetected app>` runs
- **THEN** the run fails with `MANIFEST_VALIDATION_ERROR` naming the undetected id
- **AND** no manifest file is written

#### Scenario: An unknown config module id is rejected

- **WHEN** `capture --only <detected app>,apps.<unknown module>` runs
- **THEN** the run fails with `MANIFEST_VALIDATION_ERROR` naming the unknown module id

#### Scenario: A module-only selection is rejected

- **WHEN** `capture --only apps.<module>` runs with no app token
- **THEN** the run fails with `MANIFEST_VALIDATION_ERROR`
- **AND** no manifest file is written

#### Scenario: A blank selection is rejected

- **WHEN** `capture --only "  ,  "` runs
- **THEN** the run fails with `MANIFEST_VALIDATION_ERROR`
