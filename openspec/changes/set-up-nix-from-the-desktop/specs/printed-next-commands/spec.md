# printed-next-commands

## Purpose

What a person can rely on when the text of a run names the next command.

## ADDED Requirements

### Requirement: A printed command covers what the run covered

Each command that the text of `plan`, `apply`, `rebuild`, `restore`, `verify` or `capture` prints SHALL have the options of that run that still apply, with the path of the setup as the person gave it, quoted for the shell of the system. It SHALL have `--confirm` where the step needs it. A path or a name that a terminal cannot show, or that the shell would change, SHALL be replaced by a word that the text explains.

#### Scenario: The run after a preview

- **WHEN** a person runs the command that a preview prints
- **THEN** it SHALL do what the preview showed, for the same apps and settings and no others

#### Scenario: A retry and a check

- **WHEN** a run with `--only` or another filter prints a command to try again or to check
- **THEN** that command SHALL have the same filter

#### Scenario: Another version is installed

- **WHEN** `verify` finds an app of a package driver in another version than the setup wants
- **THEN** the text SHALL name the `apply` command with `--repin --confirm`

### Requirement: A preview does not deny what its run brings back

The text of a preview SHALL say that settings would not come back, or stay as they are, only when the run that it shows does not bring them back. When only a later step of that run can tell, because the run installs the app first or the setup comes first, the text SHALL list the settings as waiting and name what they wait for. It SHALL NOT say that an app or Nix is missing when Endstate cannot know it. What the options leave out SHALL count once.

#### Scenario: A preview before the one-time setup

- **WHEN** a person previews `apply --enable-restore` or `rebuild` on a computer without Nix, and the printed command sets Nix up or follows the setup
- **THEN** the settings of each app that waits for the setup SHALL be listed as waiting
- **AND** none of them SHALL be listed under what would not come back

#### Scenario: The run goes without the setup

- **WHEN** the same preview has `--no-bootstrap` and Endstate could have set Nix up
- **THEN** the settings of these apps SHALL be listed under what would not come back
- **AND** the apps SHALL be listed as not installed, and not as waiting for the setup

#### Scenario: Nix and the app are there, and Nix does not answer

- **WHEN** a preview meets an installed Nix that does not answer
- **THEN** the settings of the apps from Nix SHALL be listed as waiting for the setup that the warning names
- **AND** the text SHALL NOT say that Nix or an app is not there

#### Scenario: The app comes from a package that its module does not name

- **WHEN** a preview shows a preference of such an app
- **THEN** the preference SHALL be listed as one that stays as it is, before and after the setup

### Requirement: A config set names the missing Nix

When `apply`, `rebuild`, `restore` or `verify` cannot look for an app because Nix is missing or does not answer, the config sets of that app SHALL keep the reason `target_detection_failed`. Their `message` SHALL say that Endstate cannot use Nix on this computer, and their `remediation` SHALL say to set Nix up, or to repair it if it is installed. The items of `verify` SHALL have both in `message`. The text SHALL give the same reason, unless it lists the settings as waiting for the setup.

#### Scenario: A preview in JSON without Nix

- **WHEN** `apply --enable-restore --dry-run --json` runs on a computer without Nix
- **THEN** the config sets of an app from Nix SHALL have the reason `target_detection_failed`
- **AND** their `message` SHALL say that Endstate cannot use Nix

#### Scenario: A restore or a check without Nix

- **WHEN** `restore --enable-restore`, with or without `--dry-run`, or `verify` runs on such a computer
- **THEN** the config sets, the items and the text SHALL give the same reason and the same remedy

#### Scenario: The remedy

- **WHEN** Nix answers again and the person runs the restore command that the text printed
- **THEN** the settings SHALL be written

### Requirement: The internet connection is named only without an answer

The text SHALL send the person to the internet connection for a package source or a Home Manager activation only when Nix ended because no server answered its download. After an answer with an HTTP error, or beside a warning about a download, it SHALL give Nix's own words.

#### Scenario: A server answers with an error

- **WHEN** Nix ends because a server answered with HTTP 503
- **THEN** the text SHALL give Nix's own words and SHALL NOT say that no server answered

### Requirement: An undo is offered only when Endstate can undo

The text SHALL name `rollback` only when the history of that run holds something to undo, and `revert` only when the run wrote a file or a desktop setting. For any other change it SHALL say that Endstate cannot undo it and what the person can do. A package-driver lane that cannot write the history of the run SHALL say so in a warning of the result.

#### Scenario: The history cannot be written

- **WHEN** an apply installs apps and cannot write its history
- **THEN** the text SHALL name no `rollback` command for these apps
- **AND** it SHALL name the apps that the person would have to remove

#### Scenario: A refusal after the installs

- **WHEN** an apply with `--prune` or `--repin` installs apps and then stops because `--confirm` is missing
- **THEN** the result SHALL stand beside the error with the installed apps
- **AND** the history of the run SHALL hold them, so that `rollback` can remove them

### Requirement: An app that is gone after its install has a reason

When the check at the end of an apply does not find an app that the run installed, the action of that app SHALL have the reason `missing`, or `check_failed` when the package manager gives no answer. Its `status`, the summary and the outcome SHALL stay as they are without that check.

#### Scenario: The installer reports success and the app is not there

- **WHEN** a package manager reports a successful install and the check does not find the app
- **THEN** the action SHALL have the status `installed` and the reason `missing`
- **AND** the text SHALL list the app with what failed
