# Tasks

## 1. The test with a real IDE

- [ ] 1.1 Try a folder made by hand, with the marker, in a real IDE on Windows, with the controls of part 5 of the design
- [ ] 1.2 Repeat it for each version and product of the table, with the commercial builds of `winget`
- [ ] 1.3 Try the special cases: another edition, an older folder, two older folders, an undo
- [ ] 1.4 Write down where `product-info.json` is after an installation with the installer and with JetBrains Toolbox
- [ ] 1.5 Decide for each product and release: make the folder, or keep `first_start_needed`

## 2. An older folder, in any case

- [ ] 2.1 Read the installed version from `product-info.json`
- [ ] 2.2 Without the file, take the version of the package manager; without both, say that the installed app may not read the older folder
- [ ] 2.3 Add as a target the older folder whose three files changed last, if that was in the last 180 days; test it with two older folders, of which the one with the lower version was used last

## 3. The made folder, only after 1.5

- [ ] 3.1 Read the folder name from `product-info.json`
- [ ] 3.2 Make the folder and the marker in one step, for the products and releases that were tried
- [ ] 3.3 Make none beside a folder of another edition
- [ ] 3.4 Say in the preview what depends on the installed release
- [ ] 3.5 Undo a made folder, also when the IDE has removed the marker

## 4. Documents

- [ ] 4.1 Update the contracts, `readme.md` and `docs/what-a-save-holds.md`
