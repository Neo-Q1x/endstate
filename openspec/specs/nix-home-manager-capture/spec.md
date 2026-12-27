# nix-home-manager-capture Specification

## Purpose
Makes capture round-trip the home-manager configuration the engine provisioned: it records the originally declared home-manager input in the captured manifest, without failing capture and without capturing the configuration's content.

## Requirements
### Requirement: Capture records the engine-provisioned home-manager config

The engine SHALL record, in a captured manifest, the home-manager configuration that the engine
itself activated. The configuration reference SHALL be recovered from the engine's provisioning history (the recorded
config activation), not from the live system, and SHALL be emitted in the manifest field the apply
config stage consumes. When no engine-activated configuration is on record, the manifest SHALL omit
the home-manager field.

#### Scenario: Captured manifest carries the activated config flake

- **WHEN** `capture` runs on a realizer host and the engine's provisioning history records an
  activated home-manager configuration
- **THEN** the written manifest SHALL include the home-manager configuration reference from that
  history
- **AND** that reference SHALL be the one the apply config stage uses to re-activate the configuration

#### Scenario: Most recently activated configuration is used

- **WHEN** the provisioning history contains a later generation that activated no home-manager
  configuration and an earlier generation that did
- **THEN** `capture` SHALL emit the configuration from the earlier generation (the one still in
  effect), not omit it

#### Scenario: No recorded configuration omits the field

- **WHEN** `capture` runs and the provisioning history records no activated home-manager configuration
- **THEN** the written manifest SHALL NOT include a home-manager field

#### Scenario: Capture then apply re-activates the same configuration

- **WHEN** a manifest produced by `capture` (carrying a home-manager flake reference) is
  applied on a realizer host with configuration enabled
- **THEN** the engine SHALL re-activate the same home-manager configuration

### Requirement: Home-manager config recovery is best-effort and non-destructive

Recovering the home-manager configuration for capture SHALL NOT fail the capture command. If the
provisioning history cannot be read, capture SHALL still produce a valid package manifest and simply
omit the home-manager field. Capture SHALL remain read-only with respect to system and home-manager
state.

#### Scenario: Provisioning history unreadable

- **WHEN** `capture` runs and the provisioning history cannot be read
- **THEN** the engine SHALL still write a valid manifest of the captured packages
- **AND** it SHALL omit the home-manager field rather than returning an error

#### Scenario: Updating a manifest preserves an existing config reference

- **WHEN** `capture` updates an existing manifest that declares a home-manager configuration, and the
  provisioning history records no activated configuration
- **THEN** the engine SHALL preserve the existing manifest's home-manager configuration reference

### Requirement: Home-manager config content is out of scope for capture

Capture SHALL NOT read home-manager configuration *content* (the managed files or a generated
configuration) from the computer. From there it SHALL record only what the setup that the engine
activated declares: its file reference, its flake reference or its settings. `capture --update` SHALL
keep each configuration file that the updated setup holds in its own folder, or name it in a warning.

#### Scenario: No config content in the capture output

- **WHEN** `capture` without `--update` records a configuration that was applied from a file or a flake
- **THEN** the output SHALL contain only the configuration reference that the engine activated
- **AND** it SHALL NOT contain captured home-manager file content or a generated home-manager
  configuration

### Requirement: Capture preserves the originally-declared home-manager input

When capture records a home-manager configuration, it SHALL emit the input the user originally
declared — a configuration-file reference when the configuration was applied from a user
configuration file, or a flake reference when it was applied from a flake — rather than an
engine-generated artifact. A configuration applied from a user configuration file SHALL NOT be
captured as an engine-generated, machine-local flake reference. When the captured save names
configuration files that it does not hold, capture SHALL say so.

#### Scenario: Config-declared configuration is captured as a config reference

- **WHEN** a home-manager configuration was applied from a user configuration file (a `home.nix` the
  engine wrapped into a generated flake) and `capture` then runs
- **THEN** the written manifest SHALL carry the user's declared configuration-file reference
- **AND** it SHALL NOT carry the engine-generated, machine-local flake reference

#### Scenario: Flake-declared configuration is captured as a flake reference

- **WHEN** a home-manager configuration was applied directly from a flake and `capture` then runs
- **THEN** the written manifest SHALL carry that flake reference (unchanged)

#### Scenario: Captured config-declared manifest re-applies

- **WHEN** a manifest captured from a config-declared machine is applied from a folder that has the
  declared configuration file at its path, on a realizer host with configuration enabled
- **THEN** the engine SHALL re-activate the same home-manager configuration from the declared
  configuration file

#### Scenario: The save does not hold the declared configuration file

- **WHEN** `capture` writes a save that names a declared configuration file by a plain path and does not
  hold it
- **THEN** one `config_not_carried` warning names the file
- **AND** the warning says that Endstate looks for the file only in the save, and that a run which sets
  up Home Manager can stop before it installs anything

#### Scenario: An update of one app keeps a file reference that the save does not hold

- **WHEN** `capture --update --only APP` updates a save that names a file in `homeManager.settings.files`
  and does not hold it
- **THEN** the new save names the file as before
- **AND** one `config_not_carried` warning names it
