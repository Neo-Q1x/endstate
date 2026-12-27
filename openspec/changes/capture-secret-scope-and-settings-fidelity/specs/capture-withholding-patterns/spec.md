## ADDED Requirements

### Requirement: A withholding pattern matches name by name at every depth

In `secrets.files` and `capture.excludeGlobs`, `**` SHALL stand for any number of folders, also for none, and also when the next name has a wildcard of its own. In such a pattern, `*` and `?` SHALL stay inside one name, and what lies below a matched folder SHALL match too. Letter case SHALL NOT count.

#### Scenario: A kind of file below any folder

- **WHEN** `secrets` names `**\*.example`
- **THEN** a save holds no file of that kind, neither directly in a captured folder nor in a folder below it

### Requirement: A pattern withholds all that lies below its match

A pattern in `secrets.files` that matches a folder SHALL withhold everything below that folder, with a wildcard in the pattern and without one. The test of the module catalog SHALL fail when such a pattern with a wildcard reaches a file or folder that the module captures by its own name.

#### Scenario: A folder that a wildcard matches

- **WHEN** `secrets` names `App\Unlock*` and `App\Unlock 2` is a folder
- **THEN** the save holds nothing of that folder

### Requirement: The value of a variable counts letter by letter

Capture SHALL put the values of the engine's variables and of an app instance into a pattern of `secrets.files`, for a module and for a config set. No character of a value SHALL count as a wildcard.

#### Scenario: A home folder with a bracket

- **WHEN** `secrets` names `${home}/app/login.json` and the home folder has a `[` in its name
- **THEN** the save does not hold that file

### Requirement: An exclude pattern of several names

An `excludeGlobs` pattern of several names SHALL match these names one after the other, at any depth below the captured folder.

#### Scenario: A file in a named folder

- **WHEN** `excludeGlobs` names `**\app\login.toml`
- **THEN** `app\login.toml` stays out at every depth, and `app\other\login.toml` does not

### Requirement: An exclude pattern can begin with the captured folder

An `excludeGlobs` pattern of several names MAY begin with the last names of the captured folder itself, one for one. A name with a wildcard SHALL NOT stand for a name of that folder. The pattern SHALL then leave out what its other names match directly from that folder on, and SHALL NOT leave out the captured folder itself. These other names alone SHALL NOT leave out anything elsewhere. The names of the folders above SHALL NOT count otherwise.

#### Scenario: A folder of one captured folder only

- **WHEN** a module captures `App\library` and `App\themes`, and `excludeGlobs` names `**\App\library\files\**`
- **THEN** the save does not hold `library\files`, and it holds `themes\dark\files`

#### Scenario: A shipped pattern that begins with its captured folder

- **WHEN** a pattern of a shipped module begins with the names of a folder that the module captures
- **THEN** the test of the module catalog fails unless a capture leaves out what the pattern names there

#### Scenario: A wildcard at the start

- **WHEN** a module captures `App`, and `excludeGlobs` names `**\*\x.dat`
- **THEN** the save holds `App\x.dat`, and it does not hold `App\sub\x.dat`

### Requirement: Capture, restore and validation read exclude patterns alike

The capture, the `exclude` of a restore, the platform mapping and the validation of the module catalog SHALL use one matcher. For a restore, the target folder SHALL take the part of the captured folder.

#### Scenario: A restore of an older save

- **WHEN** a save holds `library\files`, and the restore `exclude` with the target `App\library` names `**\App\library\files\**`
- **THEN** the restore does not write `library\files`, and it writes the other files

### Requirement: Every shipped withholding pattern can match

Each file pattern in the `secrets`, the `excludeGlobs` and the restore `exclude` of a shipped module SHALL match a path that can be on a computer. The test of the module catalog SHALL fail for one that cannot.

#### Scenario: A placeholder in a pattern

- **WHEN** a module names a secret with a text such as `<install folder>`
- **THEN** the test names the module and the pattern

### Requirement: A pattern has only variables that something knows

A module or a config set whose pattern has an instance variable without a value, or a `${name}` that neither the engine nor the environment knows, SHALL be refused. The test of the module catalog SHALL fail for a pattern whose variable can have no value, and for a pattern with a `%NAME%` that is no folder that the test knows.

#### Scenario: A misspelt variable

- **WHEN** `secrets` names `${xdg.confg}/app/login.json`
- **THEN** the save holds no settings of that module, the module has status `error` with reason `failed`, and `configsCaptureErrors` names the module and the variable
