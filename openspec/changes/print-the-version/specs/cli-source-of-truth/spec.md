## ADDED Requirements

### Requirement: The CLI prints its version

`endstate version` and `endstate --version` SHALL print one line with the version of the engine. With `--json` they SHALL give the standard envelope, whose `data.version` equals `cliVersion`. They SHALL NOT change anything.

#### Scenario: Version for a person

- **WHEN** `endstate --version` is run
- **THEN** stdout has the one line `endstate <version>`, and the exit code is 0

#### Scenario: Version for a program

- **WHEN** `endstate --version --json` is run
- **THEN** stdout has a success envelope with `command` `version` and the version in `data.version`

#### Scenario: Version with another command

- **WHEN** `endstate apply --manifest setup.jsonc --version` is run
- **THEN** the command fails as for an unknown option, and nothing is changed
