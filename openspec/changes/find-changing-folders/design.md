# Design

## 1. The detector that is there, and no second wildcard

A `path` detector already expands a glob, reads the version from the folder name
and gives each folder its own place in the save. Two files of the same name from
two folders can therefore not overwrite each other. Capture through a detector
also refuses a link in the source, on every system.

The alternative was to expand `*` in `capture.files`. It would need its own rule
for several matches, for the place inside the save and for the way back. A
restore has only the written path, so it would write into the folder name of the
old computer.

A wildcard stands in the last folder name of a detector only. An app that needs
more than that saves nothing.

**A link above the folder.** Some people move `%APPDATA%\JetBrains` to another
drive and leave a link. The released module of PyCharm Professional saved
through it, and that must not get lost. So the detector follows the links above
the version folder once, before it looks for folders, and works in the real
place. The restore uses the same detector and finds the same place. A link that
leads to a network share is refused without opening it. The version folder and
everything below it stay as strict as before: a link there is refused.

**An installed app without a folder.** When the package of an app is installed
and no folder fits, the module keeps its entry in the answer, with the status
`skipped` and the reason `not_found`, and its row in `configModuleMap`. The
first version of this change lost both.

## 2. Several versions in the save

A save holds every version that has settings, as the detector finds them. When
several of them fit the one folder of the new computer, the restore writes one,
names the others, and a person can choose another one. The old computer may be
gone by then, so the choice is made where it can still be changed.

Saving only the newest version was the first design. It needed a new field that
an earlier engine rejects, and what it left out was lost.

The rule applies to one config set of one module:

1. A saved version that a person mapped with `--restore-target` gets that folder.
   No other version goes there, also when the mapped one does not fit.
2. A saved version goes into the folder of the same version. "The same" is the
   version and the detector, so that one edition never counts as another one.
3. Of the saved versions, only the newest may go into a folder of another
   version. The newest is the newest of all saved versions that the target can
   take, also when it already has a target. An older one then gets nothing.
4. The folder of another version is that of the only installed version. When the
   installed version is not known, settings of another version go into the newest
   folder only if no other free folder could take them. If several could, the
   reason is `ambiguous_target_instance`, for the older saved versions too.
5. When the installed version is known and has no folder, nothing goes into the
   folder of another version. The newest settings wait with the reason
   `first_start_needed`, unless they went into the folder of their own version.
   The row can offer the option for a folder that is there, and the run is
   `partial`.
6. Every other saved version that gets no folder is `skipped` with the reason
   `other_version_chosen`. It is `only_another_folder_fits` when the settings do
   not fit the folder of rule 4, but fit another one.
7. A row names each folder of the installed version that gets nothing, and gives
   the finished option for it. The same holds for each folder of a version that is
   newer than the newest folder that got settings.

The rules serve one promise: a person who opens the app after the run finds the
settings there, or the answer says that this version got nothing, why, and how
to get them. The version that a person opens is the installed one. When the
engine does not know it, a newer folder counts as the one that a person can open.
The promise does not hold when the engine does not know the installed version and
only an older folder is there. The settings are then in that folder, and the app
may not read it: see part 12.

| In the save | On the new computer | What happens |
|---|---|---|
| 2024.3, 2025.2 | 2026.1 | 2025.2 goes into 2026.1. 2024.3 is named. |
| 2024.3, 2025.2 | 2024.3 | 2024.3 goes into 2024.3. 2025.2 is named. |
| 2025.2, 2026.1 | 2025.2, 2026.2 | 2025.2 goes into 2025.2, and 2026.1 into 2026.2. |
| 2024.3, 2025.2 | 2023.1, 2025.2 | 2025.2 goes into 2025.2. 2024.3 is named, and 2023.1 stays as it is. |
| 2025.2 | 2024.3, 2026.1, and the package manager names 2026.1.3 | 2025.2 goes into 2026.1. |
| 2024.3, 2025.2 | 2023.1, 2026.1, and no installed version decides | Nothing is written, and both rows are ambiguous. The person chooses. |
| 2025.2 | 2025.2, 2026.1 | 2025.2 goes into 2025.2. Its row names the folder of 2026.1, which gets nothing, and gives the option for it. |
| 2025.2, 2026.1 | 2024.1, 2025.2, and the package manager names 2025.2.1 | 2025.2 goes into 2025.2. 2026.1 is named and does not go into 2024.1. The run is `partial`. |
| 2025.2, 2026.1 | 2024.1, 2025.2, and no installed version is known | The same: 2024.1 is not the newest folder. |
| 2025.2 | 2023.1, and the package manager names 2026.1.3 | Nothing is written. The row asks for the first start of 2026.1.3 and offers the option for 2023.1. The run is `partial`. |
| 2025.2 | 2023.1, and no installed version is known | 2025.2 goes into 2023.1. The row names both versions and asks for the first start of a newer version, if the person uses one. |
| 2025.2, 2026.1 | 2025.2, and the package manager names 2026.1.3 | 2025.2 goes into 2025.2. 2026.1 waits for the first start. The run is `partial`. |
| 2025.2 | 2025.2, and the package manager names 2026.1.3 | 2025.2 goes into 2025.2. The run is `complete`, because the settings are back in their own folder. The row asks for the first start. |

Today the engine refuses all competing versions, picks a lone folder before it
looks for the same version, and `--restore-target` changes nothing about that.
So the rule needs one decision over all saved versions of a set, before the
check for collisions.

**The choice.** `--restore-target <captureId>=<targetInstanceId>` exists on
`apply`, `restore` and `rebuild`, the capabilities name it, and the desktop app
already sends it. Each row with `other_version_chosen` has the `captureId` of
its version and the `targetInstanceId` of the folder that it can take: that of
the installed version, or else the one that went to another saved version. Its
remediation is the finished option. An option for settings that have a choice
already says that it replaces that choice. A choice holds for one run. A later run
without the option decides by the rules again and can write another version over
it. The page says so.

**Every choice that is offered works.** An ambiguous row lists only the folders
that can take the version. When no folder can, the row has the reason of the
installed version's folder, or else of the newest one, and no choice.

**Why nothing goes into the empty folder.** It can hold settings that are newer
than the save, and nothing in it says so. A question costs less than lost work.
When the settings do not fit that folder, the row says so, gives no option, and
says to set them there by hand. The run stays `complete`, because the settings
are back in their own folder. `verify` names the empty folder too.

**Fields for an app.** The versions and folders of a row have fields of their
own, so that no app reads them from a sentence. An absent field means that the
engine does not say it. The rows of `restoreEntries[]` do not have them, because
that list comes from the file and the catalogue alone.

- **A damaged newest version** does not hand its place to an older one. Older
  settings would look like the current ones. The newest reports
  `payload_integrity_failed`, the others `other_version_chosen`, and a person can
  choose one. The text says that the folder gets nothing, and does not claim that
  the damaged version was written. The same holds for a mapping to a folder that
  is gone.
- **A version that the folder cannot take**, by the generations of the module,
  does not compete. The newest of the others gets the folder.
- **Two folders of one version**, as Cinema 4D can have, have no order. The very
  folder that was saved comes first, so on the same computer each goes back into
  its own. Then the one with the detector of the target wins. Otherwise both
  report `target_collision`, and each row gives the option that solves it.
- `target_collision` stays for everything else: two mappings to one folder, and
  sets whose files overlap.

An older version that stays out for a newer one is what a person would expect, so
it does not make a run `partial`. It makes the run `partial` when the version
that stayed out is newer than the one that was written, unless a mapping chose
so. An older layout that no folder can take does not make the run `partial`
either, when a newer one was written.

## 3. Another version than the one that is there

No source says that an older version reads the files of a newer one. The restore
writes them after a backup, and the preview says before that: "These settings are
from version 2026.1, and the folder on this computer is from 2025.2. The app may
ignore a part of them." The row keeps its status, because the settings are
written. Its label is "Other version" and not "Compatible".

The version is that of the folder and not of the app, which can be newer. When
the package manager names one installed version and no folder belongs to it, the
message says: "Endstate found no folder of the installed version 2026.1.3. Start
the app once and close it. Then restore again." Settings of another version then
go nowhere (rule 5). The sentence also stands beside settings that went into the
folder of their own version. The next run then names the new folder and gives the
option. When the named version is older than every folder, it counts as not
known, because the package manager can name a build number instead. Rule 4
then holds as for any version that is not known.

When the engine does not know the installed version and the settings go by
themselves into an older folder than their own, the `remediation` says: "If you
use a newer version, start it once and close it. Then restore again." Settings
that are newer than the folder show that the person used a newer app. A newer
folder shows the usual case, an updated app, so its row does not ask. A folder
that a person chose does not ask either.

**Binary files** go into the same version only. The layouts of Cinema 4D
(`.l4d`) are the one case. They become a config set of their own, with one
generation for each version and no migration between them. The scripts stay in
the other set. A new version of Cinema 4D needs a new generation. Until then its
layouts are not saved, the capture names them with `version_not_supported`, and
the page says so.

## 4. The first run on a new computer

These apps make their folder at the first start. A setup that installs the app
and restores its settings in one run comes too early.

When the app is there, or this run installs it, and no folder fits, the reason is
`first_start_needed` and not `target_not_detected`. This holds for every module
with `path` detectors alone, also in the preview. It is something to do, so the
run is `partial`. The text says to start the app once and to close it, and gives
the command with `--restore-filter` that restores this app alone. A second full
run would write the settings of every other app again.

With `--only`, the run has no evidence for the apps that it leaves out, or for an
app that `--only` names as a module. The restore then asks the package manager
about the packages of the module itself, once for all such modules. So a preview
and the run give the same reason, and the installed version counts here too. When
the package manager does not answer, the engine does not know whether the app is
there. The reason stays `target_not_detected`, the text says why, and the run is
`partial`.

The restore makes no folder itself. For the JetBrains IDEs the maker publishes
enough to do that, but only a test with a real IDE can show that the IDE then
does its normal first start. The change `make-first-start-folders` starts with
that test. When the IDE is new and only the folder of an older version is there,
rule 5 of part 2 holds. The other change adds the one older folder that the IDE
imports from.

## 5. IntelliJ IDEA

Since 2025.3 there is one IntelliJ IDEA. JetBrains writes: "Updating from
Community Edition 2025.2 … will convert the product into the unified IntelliJ
IDEA". It uses `IntelliJIdea<version>`, and its package is
`JetBrains.IntelliJIDEA`, which no module named. Neither of the two modules has
ever saved anything.

So `apps.intellij-idea` takes both, with one detector for each folder name and
the three packages. `apps.intellij-idea-ultimate` goes away. With one module,
`--only` and `--restore-filter` need one name, and settings of the Community
edition can go into the one product. They do that by the rule in part 2, and the
answer names both versions.

The name `apps.intellij-idea-ultimate` was released, so it keeps working for
`--only`, for `--restore-filter`, in a setup and in an old save. The engine holds
the pair of names in its code. A field in the module would end up in the save,
and an earlier engine would reject it.

`apps.pycharm` keeps PyCharm Community alone, from `PyCharmCE<version>`. The
one PyCharm uses `PyCharm<version>` like the former Professional edition, and
`apps.pycharm-professional` was released with it. Joining them would change what
a released name means. Their patterns describe the whole name, so the two modules
never take one folder.

A backup is no target. A preview of a JetBrains IDE has the folder name of its
release, so it counts as that version.

## 6. A folder that an app left behind

The settings of an app that was removed are saved when its folder is still
there. Nothing in the folder says that the app is gone. On the new computer:

- **The app is there, with one folder.** A leftover older version costs one row
  with `other_version_chosen`.
- **The setup does not install the app, and Endstate did not find it.** The
  reason is `app_not_in_setup`: "This setup does not install the application, and
  Endstate did not find it on this computer." The text also says what to do when
  the person uses it. It does not make the run `partial`. Before it gives this
  reason, the restore asks the package manager also about the packages of the
  module that the setup does not name.

A module without a package cannot tell a removed app from one that a person
installs by hand. It reports `first_start_needed`, and the run is `partial`.
Adobe After Effects, Cinema 4D and Studio One are such modules.

## 7. One entry for each file

The restore entries of these modules name each file or folder below the root of
the instance. An entry for the whole root would restore the same files, but the
undo record copies the whole target of an entry. That would be every plug-in,
every cache and the files with the logins of the new computer.

The validation fixtures knew the root alone, so they now also take a path below
it. The guard that keeps a test inside its own folder is unchanged.

## 8. Bounds

The parent folder is listed once, by name. No folder below it is opened to look
for more names. More than 64 fitting folders end the detection with an error in
the answer. What a capture reads below one folder has the limits of every other
source.

## 9. Logins

Nobody had checked these files, because they were never saved. A file travels
only when a primary source says what it holds. The notes of each module name the
source.

| App | Travels | Stays behind |
|---|---|---|
| JetBrains IDEs, Android Studio | Ten named option files (editor, fonts, look, theme, colours, code style, keymap, menus, postfix templates), and the folders `keymaps`, `templates`, `codestyles` and `colors` by type | Every other option file, because a plug-in can write any value there. Also the password store, the proxy, the accounts and the plug-ins |
| Rider | The same | Also `GlobalSettingsStorage.DotSettings`, with the C# code style. Export it in Rider |
| After Effects | Workspaces | The preferences, which no source lists. Shortcuts and presets |
| Cinema 4D | Layouts and scripts by type | The preferences, which can hold a security token |
| Ableton Live | Presets and defaults of the User Library | `Preferences.cfg`, which no source lists |

`apps.pycharm-professional` was released, so it keeps what it saved: also the
file templates, the inspection profiles and the list of switched-off plug-ins.
The IDE names a file template after the file that it makes, so this folder has
no list of types. It leaves out `token`, `port` and `*.lock`, as before.

With every version in the save, an old folder can hold a key that the person has
since deleted from a template or a script. The page says so. It also names every
file that holds typed text, and says that a live template can run code when the
person expands it.

## 10. Limits of the sources

- The public list of JetBrains covers the shared part of the IDEs and some
  plug-ins. For the rest of Rider, CLion and RustRover no public source was
  found, so their confidence is medium. The list names `JSCodeFoldingSettings` in
  `editor.xml` without its fields. `customization.xml` can hold the path or the
  address of an icon.
- The folder of the Cinema 4D layouts has no source; only the file type has one.
  The names of the version folders are in public code: R21, R23, R25, R26 and 2023
  to 2026. R25 and R26 are there in paths of macOS, which have the same form. R26
  belongs to the version that Maxon calls S26: public code of a render service
  names the program folder on Windows `Maxon Cinema 4D R26`. For S22 and S24 no name was
  found. If their name has an S, the detector does not take it, and the answer has
  no row for it. Only the notes of the module say so: Cinema 4D has no package, so
  the engine cannot tell this case from a computer without the app.
- Adobe says that a workspace travels "with some caveats regarding monitor size
  and layout".
- Fender Studio Pro, which followed Studio One 7, is not looked for.

## 11. Apps that save nothing

- **Thunderbird:** the profile has a random name, and `profiles.ini` says which
  one is in use. That is more than a wildcard in one folder name. `prefs.js` and
  `user.js` can also hold the secret address of a calendar.
- **Premiere Pro:** two folder names change, the version and the profile.
- **DxO PhotoLab:** no source that can be read says what its files hold.

## 12. What is not solved

- The engine does not know whether the app is running. An app that is open can
  write its options over the restored ones. The notes and the page say to close
  it.
- When the package manager names a build number or no version, the engine does not
  know the installed version. The same happens when the installed version really is
  older than every folder. Settings of another version can then go into an older
  folder than the app needs (rule 4). If nobody used that folder for 180 days, a
  JetBrains IDE does not take them over at its first start. The answer names the
  version of the folder, and asks for the first start of a newer version, if the
  person uses one. `make-first-start-folders` reads the version from the IDE
  itself.
- Endstate never knows the installed version of After Effects, Cinema 4D and
  Studio One. No source says whether they take over an older folder. So start the
  version that you use once before you restore.
- A save of 2.38.1, 2.39.0 or 2.39.1 with PyCharm Professional names the folder of
  version 2026.1 in plain entries, without a version of the settings. A restore
  writes them there and names no newer folder. To name one, the engine would have
  to look for folders for entries that no config set stands behind. The contract
  states the exception.
- No restore of Endstate was tried with a real app. One open-source PyCharm was
  started with files that a test had put there: see `make-first-start-folders`.
  For every other app, what it does with the restored files comes from the sources
  that the notes name.
