## MODIFIED Requirements

### Requirement: The engine orchestrates the official installer, never a vendored fork
The engine SHALL set up a backend only through its official installer: the Determinate installer for Nix, the upstream script for Homebrew, or Chocolatey's PowerShell endpoint. On a Linux distribution whose packaged Nix the engine supports, it SHALL use the distribution's signed packages instead. It SHALL NOT vendor, fork or reimplement an installer, hide the privileged step, bypass a system prompt, or change Chocolatey's sources.

#### Scenario: Homebrew bootstrap runs the official installer
- **WHEN** the engine bootstraps Homebrew
- **THEN** it SHALL run the official upstream installer
- **AND** it SHALL NOT use a vendored, forked, or reimplemented installer

#### Scenario: Nix bootstrap runs the official installer
- **WHEN** the engine bootstraps Nix on macOS, or on a Linux distribution other than package-based Fedora and openSUSE Tumbleweed or Slowroll
- **THEN** it SHALL run the official Determinate installer
- **AND** it SHALL NOT use a vendored, forked, or reimplemented installer

#### Scenario: Chocolatey bootstrap runs the official installer
- **WHEN** the engine bootstraps Chocolatey
- **THEN** it SHALL invoke Chocolatey's official PowerShell bootstrap path
- **AND** it SHALL NOT use a vendored, forked, or reimplemented installer
- **AND** it SHALL NOT add or change package sources

#### Scenario: Operating-system prompts are not suppressed
- **WHEN** an official installer triggers a credential or component prompt
- **THEN** the engine SHALL let that prompt proceed
- **AND** it SHALL NOT suppress or bypass the prompt

#### Scenario: A supported distribution package is preferred
- **WHEN** the engine bootstraps Nix on a package-based Fedora
- **THEN** it SHALL install the signed Nix and daemon packages from Fedora's own repositories and enable the daemon service
- **AND** it SHALL NOT download or run an installer script

#### Scenario: openSUSE's package is preferred
- **WHEN** the engine bootstraps Nix on an openSUSE Tumbleweed or Slowroll that installs packages
- **THEN** it SHALL install the signed Nix package of openSUSE and enable the daemon service
- **AND** it SHALL NOT download or run an installer script

#### Scenario: A read-only system keeps the official installer
- **WHEN** the engine bootstraps Nix on a Fedora system that boots from an image, or on an openSUSE system that updates by transaction
- **THEN** it SHALL use the official Determinate installer

### Requirement: The Nix backend bootstrap accounts for its heavier footprint and is never silently removed
The engine SHALL set up Nix as a multi-user installation with a background daemon and, on macOS, a dedicated store volume. When Nix stays unavailable, it SHALL visibly skip the Nix lane and continue the others without a top-level error. It SHALL NOT silently remove a backend it installed. Winget SHALL never be bootstrapped; Chocolatey MAY be, on Windows, when a selected lane needs it and consent allows it.

#### Scenario: Nix is bootstrapped as a multi-user system change
- **WHEN** the engine bootstraps Nix on macOS or Linux
- **THEN** it SHALL use a multi-user installation with a background daemon
- **AND** on macOS it SHALL use the installer's dedicated store volume

#### Scenario: Declined Nix skips the realizer lane but available Brew still runs
- **WHEN** Nix remains unavailable while Brew is available in the same apply
- **THEN** the engine SHALL skip Nix apps and continue Brew apps
- **AND** the run SHALL NOT return a top-level error solely because the Nix lane was skipped

#### Scenario: The engine does not silently remove a backend it installed
- **WHEN** a backend was bootstrapped by the engine
- **THEN** the engine SHALL NOT silently uninstall it as part of a later run
- **AND** removing it SHALL require a separate explicit user-owned action

#### Scenario: Windows bootstraps only optional Chocolatey
- **WHEN** a Windows run needs Winget and Chocolatey but Chocolatey is absent
- **THEN** Winget SHALL be used directly
- **AND** only Chocolatey SHALL enter the consent-gated bootstrap flow

### Requirement: Backend bootstrap consent is flag-driven with a streamed consent request
The engine SHALL use the `--bootstrap-backends` opt-in and `--no-bootstrap` opt-out flags for every supported backend. When neither is given and apply needs absent backends, it SHALL emit one consent-request event for the combined set in plain, product-neutral language, with the exact installer commands in its details, and SHALL visibly skip those lanes instead of installing. Rebuild SHALL propagate the same flags to its apply stage.

#### Scenario: Opt-in flag authorizes installation
- **WHEN** apply or rebuild runs with `--bootstrap-backends` and a needed backend is absent
- **THEN** the engine SHALL install and verify that backend before use
- **AND** the exception is a Linux host whose setup needs a terminal, when the engine is not root and has none

#### Scenario: Opt-out flag forces a skip
- **WHEN** apply or rebuild runs with `--no-bootstrap` and a needed backend is absent
- **THEN** it SHALL skip the absent backend's lane and continue without installing

#### Scenario: No flag — combined consent requested and lanes skipped
- **WHEN** apply needs absent backends and neither flag is given
- **THEN** it SHALL emit one consent-request event covering the combined set with a plain-language, product-neutral message
- **AND** the inspectable details SHALL include the exact installer commands
- **AND** it SHALL default to skipping the absent lanes rather than installing silently

## ADDED Requirements

### Requirement: Fedora sets up Nix in one privileged call
On package-based Fedora, with consent, the engine SHALL install and start Nix in one privileged call: directly when it is already root, through `sudo` when a terminal is attached, and through `pkexec` otherwise. Before the call it SHALL check, without privilege, with fresh repository metadata, that Fedora's repositories offer both packages, and that no system update is staged. It SHALL NOT read, forward or store a password, and SHALL NOT run a file that the user can write as root.

#### Scenario: The desktop app starts the setup
- **WHEN** an apply with `--bootstrap-backends` needs Nix, Nix does not work and no terminal is attached
- **THEN** the system's authorization window SHALL ask for the administrator password once
- **AND** after a successful setup and verification the same run SHALL install the Nix programs

#### Scenario: A setup stopped half-way
- **WHEN** the packages are installed but the daemon does not answer, and a consented apply runs
- **THEN** the engine SHALL run the step again and start the daemon

#### Scenario: The step cannot succeed
- **WHEN** Fedora's repositories cannot be reached or a system update is staged or downloaded by dnf
- **THEN** the engine SHALL NOT ask for authorization
- **AND** it SHALL report `backend_setup_failed` for the repositories and `backend_setup_blocked` for the update
- **AND** the message SHALL say to restart only when a restart installs the update, and otherwise give the commands that install or discard it

### Requirement: openSUSE sets up Nix in one privileged call
On an openSUSE Tumbleweed or Slowroll that installs packages, with consent, the engine SHALL install and start Nix in one privileged call, as on Fedora. openSUSE lets only one group reach the daemon, so the call SHALL add the person to that group and SHALL give the same person an access entry on the folder of the daemon's socket, so that the same run can install programs. Both rights last. It SHALL give access to nobody else.

#### Scenario: A new openSUSE system
- **WHEN** an apply with `--bootstrap-backends` needs Nix on openSUSE Tumbleweed
- **THEN** the person enters the administrator password in one step
- **AND** the same run installs the Nix programs

#### Scenario: The package is installed, and the person cannot reach the daemon
- **WHEN** Nix came from openSUSE's package, and the person is not in its group
- **THEN** the engine reports that a setup is required
- **AND** the setup gives the person access and installs no package, unless the program that sets the access entry is missing

#### Scenario: The rights last
- **WHEN** a preview or an apply names this setup
- **THEN** the message SHALL say that the account gets a lasting right
- **AND** `undoCommands` of the warning SHALL list the two commands that take the group and the access entry back
- **AND** a consented run in a terminal SHALL print, before the password, the two commands that take the group and the access entry back

#### Scenario: The account name
- **WHEN** the setup needs the name of the account
- **THEN** it SHALL take the name from the user ID and not from the environment
- **AND** when the user ID has no name, it SHALL stop before the password with one sentence and the code `backend_setup_failed`

#### Scenario: The package manager reports a problem after the installation
- **WHEN** `zypper` ends with a failure and the client of the package is there
- **THEN** the setup SHALL continue

#### Scenario: The official installer stopped before
- **WHEN** the official installer left its client without a daemon service, because SELinux refused its rules
- **THEN** the setup installs openSUSE's package

### Requirement: The packaged client serves the engine after a packaged setup
On a Linux distribution whose packaged Nix the engine supports, the engine SHALL use the client of the package for each call of Nix when that client is there and no finished installation of the official installer is. It SHALL do so whatever `PATH` says, in the run of the setup and in later runs. `ENDSTATE_NIX_BIN` SHALL go before it.

#### Scenario: The client of a stopped installer is first on the PATH
- **WHEN** the official installer stopped before, its client is first on the `PATH`, and a consented apply sets Nix up from packages
- **THEN** the check after the setup SHALL ask the client of the package
- **AND** a later run SHALL find Nix present and ask for no password

#### Scenario: A stopped installer on Fedora
- **WHEN** the official installer stopped before on package-based Fedora
- **THEN** the setup SHALL install Fedora's packages
- **AND** a failure of that step SHALL NOT be reported as a refusal of SELinux

### Requirement: A setup that did not succeed says how it ended
When a consented setup on Linux does not end with a working backend, apply SHALL skip the programs that depend on it, continue the other lanes, and add one warning whose code names the outcome.

#### Scenario: The person closes the authorization window
- **WHEN** the authorization window is dismissed and the desktop reports that
- **THEN** the code SHALL be `backend_setup_cancelled`
- **AND** on a desktop that reports a dismissed window as a refusal, as KDE does, the code SHALL be `backend_setup_not_authorized`

#### Scenario: Authorization cannot be obtained
- **WHEN** `pkexec` is missing, no authorization agent answers, or authorization is refused
- **THEN** the code SHALL be `backend_setup_not_authorized`
- **AND** the message SHALL say to apply again and give the command that the person can run in a terminal

#### Scenario: The step or its verification fails
- **WHEN** the authorized step fails, or the daemon does not answer after it
- **THEN** the code SHALL be `backend_setup_failed`

#### Scenario: The password for the official installer is refused
- **WHEN** a person with a terminal does not give the administrator password for the official installer
- **THEN** the code SHALL be `backend_setup_not_authorized`, and the installer SHALL NOT start

#### Scenario: SELinux refuses the rules of the official installer
- **WHEN** the official installer leaves its client without a daemon service on a system with SELinux
- **THEN** the code SHALL be `backend_setup_failed`, and one message SHALL say that the setup does not work with the SELinux of this system yet, that a repetition does not help, and which command of the installer takes its unfinished Nix away
- **AND** the engine SHALL remove nothing by itself
- **AND** apps from Flathub, settings and packages of the system SHALL still be handled

### Requirement: Nix counts as present on Linux only when its store answers
On Linux the engine SHALL treat Nix as present only when a request succeeds to the store that its own installs use, through the daemon or directly, both before a run and after a setup. A host without the system store directory SHALL count as having no Nix. A request that fails only because the daemon is still starting SHALL be retried for a short bounded time after a setup.

#### Scenario: A single-user installation has no daemon
- **WHEN** Nix can use its store directly and no daemon runs
- **THEN** the engine SHALL report Nix as present and SHALL NOT ask for a setup

#### Scenario: Nix is installed and its daemon is silent
- **WHEN** a read-only command needs Nix and the daemon does not answer
- **THEN** the engine SHALL report Nix as absent and warn that a setup is required

### Requirement: A command that sets up no backend says once that one has to be set up
When programs need Nix and it does not work on a Linux host, `plan`, `apply --dry-run`, `verify` and an `apply` without a bootstrap flag SHALL add one warning with the number of those programs. The message SHALL say that the setup happens once and needs the administrator password. It SHALL NOT name a backend product outside a command.

#### Scenario: Preview on a new Fedora system
- **WHEN** a manifest with programs for Nix and for Flatpak is previewed on package-based Fedora without Nix
- **THEN** the result SHALL carry one `backend_setup_required` warning with the number of Nix programs
- **AND** each of those programs SHALL still be listed as skipped with reason `backend_unavailable`

#### Scenario: Preview where the setup needs a terminal
- **WHEN** the same manifest is previewed on image-based Fedora or another distribution, without root and without a terminal
- **THEN** the code SHALL be `backend_setup_manual` and the message SHALL give a command that uses a downloader the host has

#### Scenario: Nix is installed there and its daemon is silent
- **WHEN** a preview runs on such a host with Nix installed and its daemon silent
- **THEN** the message SHALL give the command that starts the daemon, not the installer

#### Scenario: A consented run where the setup needs a terminal
- **WHEN** an apply with `--bootstrap-backends` runs there without root and without a terminal
- **THEN** the engine SHALL NOT start the installer
- **AND** it SHALL add the same `backend_setup_manual` warning and continue the other lanes

#### Scenario: An apply without an answer
- **WHEN** an apply runs without `--bootstrap-backends` and `--no-bootstrap`
- **THEN** it SHALL add the warning that its preview gave, with the same number and the same command
- **AND** with `--no-bootstrap` it SHALL add none

#### Scenario: Nothing depends on the absent backend
- **WHEN** no selected program needs Nix
- **THEN** the result SHALL NOT carry the warning
