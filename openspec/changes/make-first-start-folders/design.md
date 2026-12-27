# Design

## 1. What the source of the IDE says

`isConfigImportNeeded` in `Main.kt` asks only whether the settings folder is
missing or holds the marker `migrate.config`. With the text `merge-configs` in
the marker, the IDE does its normal first start and keeps the files that are
there. `CustomConfigMigrationOption.kt` describes this as "the same as it happens
if the config directory is absent". The option is there since 2024.3 at least.

- A folder without the marker counts as one of an earlier start. The IDE then
  skips the steps for a new person. The source reads as if the new look goes with
  them, but the first run of the test had the new look in every case (part 6).
- An empty marker means "start clean", and the IDE deletes the folder. So the
  engine writes the marker in one step, with its text, and never empty.
- The marker is internal to the IDE. JetBrains promises nothing about it. The
  engine keeps a list of the products and versions that were tried, and gives
  `first_start_needed` for every other one.
- A tried version is a release such as 2026.3, with all its updates. Each new
  release needs a new run of the test and a new release of Endstate. Until then
  people get `first_start_needed`.

## 2. The name of the folder

The name is `dataDirectoryName` from the `product-info.json` of the installed
IDE. If the file is not found, or the name does not fit the `versionPattern`, the
reason is `first_start_needed`.

A table of product numbers in the engine was the first idea. It would be wrong
for each new release until the engine knows it.

The installer registers `InstallLocation`, and `internal/arp` reads that key
already. Three things are open until the test: where the file is on Windows,
what JetBrains Toolbox registers, and what a folder with the name
`<selector>-<flavor>` is, which newer sources have.

In the preview of a run that installs the IDE, the file is not there yet. The row
then says that the folder is made after the installation if the installed release
was tried, and that a first start is needed otherwise.

## 3. When no folder is made

- **Another edition is there.** The restore makes no folder when a folder of
  another edition of the product is there. The IDE would import from it, and a
  made `options` folder stops that. The reason is then `first_start_needed`.
- **An older folder is there.** When the installed version is known and has no
  folder, `find-changing-folders` writes settings of another version into no older
  folder. This change adds one, by the change of three files:
  `options/other.xml`, `options/ide.general.xml` and `options/options.xml`. Of the
  older folders, the one whose three files changed last gets the settings, if that
  was in the last 180 days. The IDE imports from that one, also when another
  folder has a higher version. `findConfigDirectories` in `ConfigImportHelper`
  sorts the folders by the latest change of these files, and by the name only when
  the times are equal. Otherwise the reason stays `first_start_needed`.

A folder that a detector of the module finds is an older folder, also when it is
from another edition. "Another edition" means a folder that only another module
finds, such as `PyCharmCE` for PyCharm.

The installed version is `version` from `product-info.json`, because the package
manager can name the build instead. When the file is not found, the version
that the package manager names counts, if it is newer than the folder. When
neither is known, rule 4 of `find-changing-folders` holds, and the answer says
that the installed app may not read an older folder that got settings.

## 4. The undo

An undo removes the files that the restore wrote, and the folder only when
nothing else is in it. A marker that the IDE has already removed is no error.

The engine records the parent folders that a restore makes, and removes them on
this rule already.

## 5. What the test must show

The workflow `jetbrains-first-start` starts an IDE on a Windows runner, by hand
only. It installs nothing on a computer of a person. An IDE without a window
skips the import, so the test needs a window and gets through the agreement and
the first steps with their defaults.

The job that exists tries one open-source PyCharm. A green run is a first sign
and not the go. The go needs every row of the table below, with the commercial
builds that `winget` installs. Their first window lets a person choose a theme
and a keymap, and nobody knows whether that changes the restored settings. A
product that waits for a licence before its first window counts as not tried, so
it stays with `first_start_needed`.

The test passes when all of this is true:

- the log of the IDE names `merge-configs`;
- the marker is gone after the start;
- the keymap, the font and the code style of the restore are still in use after
  a normal close and a second start.

It does not look at the themes Light, Dark and Darcula. The IDE itself changes
them at a first start (`Islands.kt`).

| Part | Cases |
|---|---|
| Controls | No folder. A folder without the marker |
| Versions | 2024.3, the current release, the newest preview |
| Products | IntelliJ IDEA, PyCharm, Rider and one more, each as the commercial build of `winget` |
| Special cases | A `PyCharmCE` folder beside it. An older folder of more than 180 days. Two older folders, of which the one with the lower version was used last. An undo after the first start |

A run on Linux with a virtual display is a cheap addition for the logic. It does
not replace the one on Windows.

## 6. What the first two runs showed

Two runs of the workflow, on a Windows runner, with the open-source PyCharm
2026.3.2 (folder `PyCharmCE2026.3`). The first had four cases: no folder, the
folder without the marker, the folder with it, and the folder with it beside a
folder of WebStorm. The second also had an older folder, in use and not.

Both runs ended red only because the check compares the text of the key. The IDE
writes the same key in another order, and the key worked. The check now takes
each order.

**Proven, for this one build:**

- The IDE reads the marker and removes it. The log names `merge-configs`.
- It then does the first steps, as without a folder. No import was offered.
- The files that were there before stay, and the restored keymap is in use after
  the first and the second start.
- The font and the code style stay in the files after two starts. The picture
  shows the restored size of the font.
- A folder of 2025.2 that was used 7 days ago is taken over at the first start.
  The same folder, unused for 200 days, is ignored.
- The control works: with the folder and without the marker, the IDE skips the
  first steps. So the marker makes the difference.

**Disproven:** without the marker the new look is not lost. It was on in all four
cases of the first run. For the look alone the marker is not needed.

**Open:**

| Case | Why it is open |
|---|---|
| Code style in use | The runs saw it only in the files |
| Another JetBrains IDE beside it | The IDE found no folder to import from, so this case showed nothing about the choice between two |
| Commercial builds | Not tried. Their first window asks for a theme and a keymap, and can ask for a licence |
| Other versions and products | Not tried: 2024.3, the preview, IntelliJ IDEA, Rider and one more |
| A `PyCharmCE` folder beside PyCharm | Not tried, because it needs the commercial build |
| Two older folders | Not tried. Each case had one, so only the source says which one the IDE takes |
| An undo after the first start | Not tried |

This is a first sign and not the go of part 5. `first_start_needed` stays the
answer for every product.
