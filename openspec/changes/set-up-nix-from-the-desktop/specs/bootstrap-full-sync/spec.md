## MODIFIED Requirements

### Requirement: Bootstrap never edits PATH or shell configuration on Unix

On Linux and macOS, bootstrap MUST NOT modify the user PATH or any shell configuration, and
`addedToPath` SHALL always be `false`. When `$HOME/.local/bin` is not on PATH, the human-readable
output SHALL give the line to type for the person's login shell, without changing the JSON payload
shape. The line SHALL only add to the files that this shell reads. For a shell that bootstrap does not
know, the output SHALL name the folder to add.

#### Scenario: addedToPath is always false on Unix

- **WHEN** `endstate bootstrap` completes successfully on Linux or macOS
- **THEN** the JSON envelope `data.addedToPath` SHALL be `false`
- **AND** no shell rc file SHALL have been modified

#### Scenario: PATH hint shown when symlink dir is off PATH

- **WHEN** `endstate bootstrap` runs on Unix and `$HOME/.local/bin` is not on PATH
- **THEN** the human-readable output SHALL have the line to type for zsh, bash or fish, and say to open a new terminal
- **AND** the JSON payload fields SHALL be unchanged

#### Scenario: Bash on a Mac with a .profile

- **WHEN** the login shell on macOS is bash, and the home folder has `.profile` and no `.bash_profile`
- **THEN** the line adds to `.bashrc` and `.profile`, because a new `.bash_profile` would hide it

#### Scenario: The line is typed

- **WHEN** a person typed the line, once or more often
- **THEN** a new sign-in and a new terminal find `endstate`, and each file has the line once
- **AND** bootstrap and `apply` SHALL NOT give it again, although a desktop session that is still open has the old PATH
