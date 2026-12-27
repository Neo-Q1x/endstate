## 1. Setup step

- [x] 1.1 Treat Nix on Linux as present only when its store answers, with a short retry after a setup
- [x] 1.2 Add the Fedora step: unprivileged checks, one fixed command with absolute paths, safe to repeat, shown in the consent details
- [x] 1.3 Run it as root, through `sudo` or through `pkexec`, and tell a closed window, a missing authorization and a failed step apart
- [x] 1.4 Add the six warning codes to plan, dry run, verify and apply, with contract text
- [x] 1.5 Give an apply without a bootstrap flag the warning of its preview
- [x] 1.6 Add the openSUSE step with its own package, group and access, and name a setup that SELinux stops
- [x] 1.7 Give the line that puts `~/.local/bin` on the PATH of the person's shell, in bootstrap and in the note of an apply
- [x] 1.8 Say that the rights on openSUSE last, give the commands that take them back, and take the account name from the user ID
- [x] 1.9 Use the client of the package for each call of Nix after a packaged setup
- [x] 1.10 Print text for a person from `apply`, `rebuild`, `restore` and `bootstrap`, with commands that can be copied

## 2. Desktop app

- [ ] 2.1 Show the setup as one step before the run, where the restore-flow design places it, and pass the person's answer as `--bootstrap-backends` or `--no-bootstrap`
- [ ] 2.2 Start the engine without a terminal, and show each outcome in plain words
- [ ] 2.3 Show the settings of an app with `backend_unavailable` as waiting for the setup, and not as settings that will not come back, unless the run goes without the setup

## 2a. Printed next commands

- [ ] 2a.1 Refuse `--prune` and `--repin` without `--confirm` before the first install, and not after it
- [ ] 2a.2 For a setup with only Home Manager settings on a computer without Nix, print a next step that can help, because "To try again" gives a command that fails the same way

## 3. Proof

- [x] 3.1 On a clean Fedora desktop system without Nix: the preview shows the warning, one password sets Nix up, and the same run installs the Nix programs
- [x] 3.2 On the same system: a closed window leaves the other programs installed and no Nix behind, a stopped daemon is repaired by the next run, and an offline host is not asked
- [x] 3.3 On a clean Ubuntu system: the preview shows the command, and running it makes the next run install the Nix programs
- [ ] 3.4 On a clean openSUSE Tumbleweed system: one password sets Nix up, the same run installs the Nix programs, and SELinux refuses nothing
- [ ] 3.5 On a clean Arch system: bootstrap gives the line, and after it a new terminal finds `endstate` and a program from Nix
