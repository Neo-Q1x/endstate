## ADDED Requirements

### Requirement: The engine keeps its own copy of the save

`saves keep --from <file>` SHALL store a copy of a file that `capture` wrote as the save of this computer. Only this command SHALL start the kept saves. The engine SHALL write only its own copies, never a file that the person saved or set up from. The copies SHALL be in one fixed folder of the user, not moved by a setting, and only the user SHALL be able to read them.

#### Scenario: The person changes their file

- **WHEN** the person deletes or changes the file of their save
- **THEN** the kept save is the same as before

#### Scenario: A set up is no save by hand

- **WHEN** a person sets up a computer and has not saved there
- **THEN** `saves refresh` answers `no_save`, and nothing is written

#### Scenario: The app and the scheduler

- **WHEN** the app uses another state folder than the terminal
- **THEN** both find the same kept save

### Requirement: A file is kept as it was made

`saves keep` SHALL take everything from the file, SHALL read nothing else on the computer and SHALL start no package manager. The save SHALL have the time of the capture, and a change that came after it SHALL stay open. A file older than the last save by hand SHALL go into the history, SHALL NOT become the newest save, and the answer SHALL say `newest` `false`. The same file twice SHALL give one save. The history SHALL have the path in `--from`.

#### Scenario: Look, then save later

- **WHEN** a client captures to show the apps, and the person never presses Save
- **THEN** no save is kept, and each open change stays open

#### Scenario: Saved long after the look

- **WHEN** a program was updated and saved by itself between the capture and `saves keep`
- **THEN** the kept save has the version of the file, and the next look finds the update again

#### Scenario: An older file

- **WHEN** the person keeps a file that was made before their last save by hand
- **THEN** the history has it, and the newest save stays the newest

### Requirement: A file that is no save of this computer is refused

`saves keep` SHALL refuse a file of another computer, a file that does not say on which computer it was made, a damaged file, and a file that `restore` and `apply` would refuse as a whole. It SHALL say why in a plain sentence, and SHALL leave the kept saves and the file as they were.

#### Scenario: A file to share

- **WHEN** the file was made with `--share`, `--portable` or `--sanitize`
- **THEN** the command fails with `MANIFEST_VALIDATION_ERROR`, and nothing changes

#### Scenario: A file that was cut off

- **WHEN** the file is not complete
- **THEN** the command fails with `MANIFEST_PARSE_ERROR`, and nothing changes

#### Scenario: A file that no restore takes

- **WHEN** the file is whole, but a restore of it would be refused before it changes anything
- **THEN** the command fails with `MANIFEST_VALIDATION_ERROR` and the reason of the restore, and nothing changes

### Requirement: A save by hand names what it could not read

When a source failed during the capture, the kept save SHALL have the apps of that source from the save before, except an app that waits. `notChecked` SHALL name the source, these apps, and the settings that an earlier save had and this one could not read, each with the newest kept save that has them. The answer and the history SHALL both have it. The file of the person SHALL stay what `capture` wrote.

#### Scenario: Chocolatey fails

- **WHEN** Chocolatey does not answer during a save by hand
- **THEN** its apps are in the kept save, and `notChecked` names them

#### Scenario: Settings cannot be read

- **WHEN** the engine cannot read the settings of an app during a save by hand
- **THEN** the answer names the app and the save that still has its settings

### Requirement: An app waits when nobody can say that the person left it out

A save by hand SHALL let an app of the save before wait when its source gave no answer and the person leaves out an entry of the uninstall list that can be the app: the entry that the save has for it, or, when its key is in no entry, the only entry with its publisher and name. The kept save SHALL have the app neither among its apps nor in `leftOut` or `also`. `notSaved` and the history SHALL name it with `may_be_left_out`, and `notChecked.apps` SHALL NOT.

#### Scenario: The person leaves out the entry that a saved app can be

- **WHEN** Winget does not answer during a save by hand, the uninstall entry of one of its saved packages is gone, and the person leaves out the one entry that has the publisher and the name of that package
- **THEN** the kept save has the package neither among its apps nor in `leftOut`, and `notSaved` names it with `may_be_left_out` and the key of that entry
- **AND** `leftOut` has the entry alone

#### Scenario: A look gave the app that entry while its source was silent

- **WHEN** a look followed a saved package to a new entry while Winget gave no answer, and the person then leaves that entry out while Winget still gives no answer
- **THEN** the package waits, and it is not in `leftOut`

### Requirement: A waiting app loses nothing

A kept save SHALL hold a waiting app in `waitingApps` with its whole row and the entry that it can be. While it waits, the save that has its settings SHALL keep their files and `notChecked.settings` SHALL name them, and the app SHALL keep its ID and its hold.

#### Scenario: Settings and a hold

- **WHEN** an app with settings and a hold waits through more saves by hand than the store keeps
- **THEN** the save that has its settings still has their files, each answer names them, and the app comes back with its hold

### Requirement: A save with choices has its own version

A save with an app in `leftOut` or `waitingApps` SHALL have `version` 3 with `form`, from each command that writes it. A save with neither SHALL have version 1 or 2. Each command that reads a save SHALL read version 3 as its `form`. A save of version 1 or 2 that has `leftOut` SHALL be read, and SHALL be written as version 3 at the next save.

#### Scenario: An engine that does not know these lists

- **WHEN** an engine that knows only versions 1 and 2 reads a save in which an app is left out or waits
- **THEN** it refuses the save, does not read it as if the list were absent, and takes no left-out app into it

#### Scenario: The last left-out app comes back

- **WHEN** no app waits, and an update takes in the only app that was left out
- **THEN** the save has version 1 or 2 again

#### Scenario: A source could not be read

- **WHEN** a save has `unreadApps`, and no app is left out or waits
- **THEN** the save has version 1 or 2

### Requirement: A waiting app comes back or goes on waiting

A waiting app SHALL be in the save again, with its ID, once its source names it beside another package that has the left-out entry, or once a file by hand has it. It SHALL wait on while nothing new is known, and each save by hand SHALL name it. It SHALL be in `leftOut` only when the person names the app itself, or when a file by hand has it there with the key of the entry. After every step an app SHALL be in at most one of the apps, `leftOut` and `waitingApps`.

#### Scenario: The entry was another program

- **WHEN** an app waits, it is installed beside the entry that the person left out, and its source answers again
- **THEN** an update of the save adds the app, an automatic save takes it in as `new`, and `leftOut` still has the entry alone

#### Scenario: The entry was the app itself

- **WHEN** an app waits, and its source answers that its package has the entry that the person left out
- **THEN** a look changes nothing and does not name the app, and an update puts the package into the left-out entry, so that the app no longer waits

#### Scenario: The left-out entry is gone

- **WHEN** an app waits, the entry that the person left out is no longer on the computer, and the source still gives no answer
- **THEN** the app goes on waiting and is not in `leftOut`

#### Scenario: The source answers after the entry went

- **WHEN** an app waits, the entry that the person left out is gone or has another key, and the source of the app answers
- **THEN** a look names the app with `may_be_left_out`, an update names it with `uncertain_match_left_out`, and the app waits on outside `leftOut`

#### Scenario: The file of the person names the app in the entry

- **WHEN** an app waits, the left-out entry is gone, and the person keeps a file whose left-out entry has the name of the app without `person`
- **THEN** `leftOut` has the entry as the save before had it, the app waits on, and `notSaved` names it

#### Scenario: The file of the person names the app with the key of the entry

- **WHEN** an app waits, and the person keeps a file whose left-out entry names the package of the app with the key of that entry
- **THEN** a source read that the package has the entry, the app is in `leftOut` with it, and it no longer waits

#### Scenario: The file of the person has no word of the app

- **WHEN** an app waits, its source answers, and the person keeps a file that leaves the entry out and has the app in no list
- **THEN** the app waits on, and `notSaved` names it

#### Scenario: The entry has another key, and the person leaves it out again

- **WHEN** an app waits, its source gives no answer, the left-out entry has another key now, and the person keeps a new file that leaves out that entry
- **THEN** the app waits on with the entry of now, and `notSaved` names it

#### Scenario: The save by hand before left out the app itself

- **WHEN** an app waits in the newest save, the save by hand before left out its package, and its source gives no answer
- **THEN** a save by hand has the package in `leftOut`, and the app no longer waits

#### Scenario: The person names the app

- **WHEN** an app waits, and the person names it with `--exclude` in an update of the save
- **THEN** `leftOut` has the app in an entry of its own beside the first entry, and the app no longer waits

#### Scenario: The person names the app in their own file

- **WHEN** an app waits, the left-out entry is gone, and the person names the app with `--exclude` in an update of their own file
- **THEN** `leftOut` has the app in an entry of its own with `person`, the earlier entry stays as it is, and the app no longer waits

### Requirement: Commands name the apps that wait

`plan`, `apply`, `rebuild`, `restore` and `verify` SHALL leave a waiting app alone and SHALL name the waiting apps of the save in one warning `apps_wait`. `saves undo` SHALL name an app that waits in the save that becomes the newest with `may_be_left_out`.

#### Scenario: A setup from a save with a waiting app

- **WHEN** a person plans a setup from a save in which an app waits
- **THEN** the plan has no row for that app, and a warning names it

### Requirement: Each left-out name says what it is

An entry of `leftOut` SHALL have a source in small letters and a `ref` that is not empty. An app that the save names only by a package of another system SHALL be left out by that package. An app that the save names by nothing but its row SHALL be left out as `by_hand` with the ID of the row. An app that the person left out SHALL stay out of the kept save and of each later save on a computer of another system, and an app that the person takes in again SHALL leave `leftOut`.

#### Scenario: A save from Windows is kept on Linux

- **WHEN** a person leaves out an app that has only a package of Winget, in a save that they keep on Linux
- **THEN** `leftOut` names it as `winget` with that package, the kept save and the next daily save do not have the app, and no entry has a row ID under the name of a package manager

### Requirement: A row of a save has one name in the left-out list

One rule SHALL name a row of a save in `leftOut`, from the row alone: `capture --update`, `saves keep` and `saves refresh` SHALL write the same name for one row on every system. The rule SHALL read the packages of a row in the order `windows`, `linux`, `darwin` and SHALL prefer no system. A row without `seenSource` that has packages for several systems SHALL have the first as its name and the others in `also` with `source`.

#### Scenario: A row with a package for each of two systems

- **WHEN** a save has a row without `seenSource` with a package for Windows and one for Linux, and a person leaves it out with `capture --update --exclude` and keeps the file, once on Windows and once on Linux
- **THEN** the file and the kept save name it by the same two names on both systems

### Requirement: Each left-out name says who gave it

Each name that Endstate writes into `leftOut` or into `also` SHALL have `by` with one of two words: `person` for the name of an app that the person kept out of the save, and `source` for a name that a package manager, the uninstall list, the package catalogue or a row of the save gave for that installation. No command SHALL write a name for an app that only looks like a left-out one. A reader SHALL take a word that it does not know for a missing one.

#### Scenario: A left-out app has another key after an update

- **WHEN** a person leaves out an app, its uninstall entry gets another key, no package manager knows the app, and an update reads the computer
- **THEN** the entry keeps its one name with `person`, the installed app is in neither list, and the update asks with `uncertain_match_left_out`

#### Scenario: The person names the app that looks like a left-out one

- **WHEN** an installed app only looks like a left-out entry, and the person names that app with `--exclude` in an update
- **THEN** the app has an entry of its own with `person`, and the earlier entry stays as it is

#### Scenario: A save by hand writes the list itself

- **WHEN** a source gives no answer, and `saves keep` writes `leftOut` from the file and the save before
- **THEN** each name has the word that it had, and the entry that a waiting app can be has none

#### Scenario: A file without the word

- **WHEN** an update reads a file whose left-out name has no `by`, and a source reads that name
- **THEN** the name stays without `by`

### Requirement: An app that its source could not read stays in the kept save

An app in `unreadApps` of the file of the person SHALL stay in the kept save with the entry of the save before. A choice to leave it out SHALL stay too. The other apps of that source SHALL be those of the file.

#### Scenario: A damaged app of Flatpak

- **WHEN** Flatpak answers and could not read one app during a save by hand
- **THEN** the kept save still has the app of the save before, and no other app comes back

### Requirement: A failed source brings no app twice

The apps of a failed source SHALL come into the kept save with what that save knew of the source: that it was read, and which of its apps the person left out. An entry of the uninstall list SHALL NOT come in when it is such an app. A save by hand SHALL take each other entry of the file of the person.

#### Scenario: Only one source of Winget fails

- **WHEN** the community source of Winget does not answer during a save by hand, and the Store does
- **THEN** the apps of the community source are in the kept save once, as apps of `winget`, and `notChecked` names `winget`

#### Scenario: Winget fails

- **WHEN** Winget does not answer during a save by hand
- **THEN** each of its apps is in the kept save once, and an app of Winget that the person left out stays left out

#### Scenario: A new app while Winget fails

- **WHEN** a person installed an app, and Winget does not answer during a save by hand
- **THEN** the app is in the kept save as an entry of the uninstall list
- **AND** an automatic save in the same moment leaves it out and names it with `needs_full_look`

### Requirement: An automatic save waits for what nobody can assign

While Winget or Chocolatey fails, or a package does not say which uninstall entries it has, an automatic save SHALL take no entry of the uninstall list that no package names, and SHALL name it with `needs_full_look`. A new package without a name SHALL wait in the same way. A source that this computer cannot have SHALL NOT count as one that fails, also when the save has or leaves out an app of it.

#### Scenario: An app of another system in the save

- **WHEN** the save of a Windows PC has an app that only Flatpak installs, each source of the PC answers, and the uninstall list has a new program
- **THEN** the automatic save has the program
- **AND** the app of Flatpak stays in the save

#### Scenario: Winget gives no details

- **WHEN** Winget gives its list without details, and the uninstall list has a new entry
- **THEN** the look does not save the entry, and `notSaved` names it with `needs_full_look`
- **AND** an app of the save still gets its new version

### Requirement: One app under a new key

An entry with the key and publisher of a known app SHALL be that app. Under another key it SHALL be that app only when publisher and name without version are equal, no entry of the whole uninstall list has the old key, exactly one fits, and no second saved app of that name lost its key too. This SHALL hold in a save by hand and in each look. An entry without a publisher SHALL count by its key alone when nothing else has that key.

#### Scenario: Two versions side by side

- **WHEN** the save has version 3.11 of a program, and the person installs version 3.12 beside it
- **THEN** 3.12 is another app, and the entry of 3.11 in the save stays as it is

#### Scenario: A part of the uninstall list

- **WHEN** both versions are installed, and a look gets the uninstall list as not complete, or the entry of the older one cannot be opened
- **THEN** the older one stays in the save, and the newer one takes the place of no app

#### Scenario: Both change their key at once

- **WHEN** two versions of one program have new keys, and a source fails during a save by hand
- **THEN** no entry takes the place of another one

### Requirement: An entry waits when it could be a left-out or an undone app

A look SHALL let a new entry wait when an app that the person left out or undid is gone and the entry could be it: with the same publisher, the same key, or the same name without each word that has a digit. It SHALL name the entry with `may_be_left_out` or `undone`, also when the entry fits a saved app under a new key. This rule SHALL give the entry no place in the save. `capture --update` SHALL NOT wait for the publisher alone, because a person sees its result.

#### Scenario: A new key and a new name

- **WHEN** a left-out app updates itself, and its new entry has another key and another date in its name
- **THEN** no look saves the entry, and `notSaved` names it with `may_be_left_out`

#### Scenario: The left-out app is still there

- **WHEN** a person installs another app of the publisher of a left-out app, and the left-out app is there
- **THEN** the new app does not wait for that reason

### Requirement: A package of the file takes in the left-out entry that it has

When the file of a save by hand has a package among its apps with the key and the publisher of an entry of the uninstall list that the person left out before, the kept save SHALL have the package and SHALL NOT leave that entry out, also while its package manager gives no answer or the uninstall list was not read whole. While the file has no key for the package, the entry SHALL stay in `leftOut`.

#### Scenario: Left out while its package manager was silent

- **WHEN** a person left out an entry of the uninstall list while Chocolatey gave no answer, and later saves by hand a file that has the package of Chocolatey with the key of that entry among its apps
- **THEN** the kept save has the package once, and `leftOut` no longer has the entry

#### Scenario: The uninstall list cannot be read

- **WHEN** the same person makes that save while the uninstall list cannot be read, and the record of Chocolatey names the key
- **THEN** the kept save has the package once, and `leftOut` no longer has the entry

#### Scenario: Nothing gives the package a key

- **WHEN** the file of that save has the package without a key, and the uninstall list was not read whole
- **THEN** the kept save has the package, and the entry stays in `leftOut`

### Requirement: The kept save says what it lacks

When a source fails during a save by hand and the kept save does not have an entry of the file of the person, `notChecked.notKept` SHALL name it, unless `apps` has it by its key. An entry that the person takes in under the same name under which they left it out SHALL come in, also when they left it out under a second name too.

#### Scenario: A left-out app under another name

- **WHEN** a person left out an app of Winget, and saves by hand while Winget fails, with the entry of the uninstall list in their file
- **THEN** the kept save still leaves the app out, and `notKept` names the entry

### Requirement: One app is replaced and the rest stays

A new save SHALL be the save before it with the parts of the changed apps replaced or added. Every other app, setting, file and field SHALL keep its content, also a field that this engine does not know. An app that is gone or held SHALL stay as it was, with its settings. An app that the person left out SHALL stay left out.

#### Scenario: A removed app

- **WHEN** a person removes one app and updates another
- **THEN** the next automatic save has the new version, and still has the removed app with its settings files

#### Scenario: A field from a newer engine

- **WHEN** the save has a field that this engine does not know
- **THEN** the next save has the same field with the same value

### Requirement: An app is gone only when it could have been found

A look and a run SHALL call an app `gone` only when the comparison of `scan` does: its own source and each other one that can have it were read well, and none has it. A whole uninstall list without its entry SHALL replace the answer of the other sources. A gone app SHALL keep its entry, its recorded version and its settings in both saves, until a save by hand. `notSaved` SHALL name it with `gone`.

#### Scenario: A source that was read in part

- **WHEN** the person removed an app, and its source was read only in part
- **THEN** the app is not `gone`, and the save keeps it as it was

#### Scenario: An update after an app was removed

- **WHEN** the person removes one app by hand and then updates another one
- **THEN** both saves still have the removed app with its old version, and it still waits as `gone`

### Requirement: A stop leaves the old save whole

The engine SHALL write a new save beside the old one under a new name, and SHALL then replace the list of saves in one step. Until that step the old save SHALL be the newest. A file that the list does not name SHALL never be used.

#### Scenario: The computer switches off while it writes

- **WHEN** the computer switches off at any moment of `saves refresh`
- **THEN** `saves list` shows either the save before or the whole new one

### Requirement: A wrong clock and a lost copy cost no save

A kept save whose time lies after the present time SHALL not count as later than a new one. When the person keeps a file again that the engine kept before, and the copy of it is lost or is not the one that the list names, `saves keep` SHALL make the copy again. The current save SHALL stay the current one, unless its own files are lost or damaged too. An error while the engine writes its copy SHALL not say that the file of the person is damaged.

#### Scenario: A clock that was ahead

- **WHEN** a save was kept while the clock was a year ahead, the clock is right again, and the person keeps a new save
- **THEN** the new save is the newest one

#### Scenario: The copy is lost

- **WHEN** the person keeps the file of the newest save again and the copy of the engine is gone
- **THEN** the engine has the copy again, and the save is still the newest one

#### Scenario: No room on the disk

- **WHEN** the disk has no room for the copy
- **THEN** `saves keep` fails with `MANIFEST_WRITE_FAILED` and nothing has changed

### Requirement: A new save builds on the last one that can be read

When the engine cannot read the save before, `saves keep` SHALL build on the nearest earlier save that it can read. The new save SHALL then have the apps and name the settings that it would have without the damage, as far as that earlier save has them. When that steps over the last save by hand, the apps that the person left out of it SHALL stay out, and an app that they had taken in again SHALL not count as left out.

#### Scenario: A silent source after a lost copy

- **WHEN** the copy of the newest save is lost, and the person keeps a file for which Chocolatey did not answer
- **THEN** the new save has the Chocolatey apps of the save before the lost one, and names them as not checked

#### Scenario: An app that the lost save had left out

- **WHEN** the person left an app out of the save whose copy is lost, and its source does not answer for the next save
- **THEN** the app is still left out, also when an earlier save has it

### Requirement: A damaged list costs no save

When the list of saves is damaged, `saves keep` SHALL put it and its files into a folder beside, SHALL delete none of them, SHALL start a new list and SHALL say `startedOver`. A list that is missing beside its files SHALL count as damaged for every command. Every other command that needs the list SHALL fail and change nothing.

#### Scenario: The way out

- **WHEN** the list is damaged and the person saves by hand
- **THEN** the new save counts, automatic saves work again, and each older file is still on the disk

#### Scenario: Only the list is gone

- **WHEN** `index.json` is missing and kept files are there
- **THEN** `saves list` fails like for a damaged list, and a save by hand moves the files aside with `startedOver`

#### Scenario: A stop during the first save

- **WHEN** the computer switches off during the very first save by hand
- **THEN** `saves list` shows no save, and no error

### Requirement: An older engine leaves a newer list alone

When a newer engine wrote the list of saves, `saves list` SHALL give what it knows of it. Each command that writes SHALL fail with `SCHEMA_INCOMPATIBLE`, SHALL advise to update Endstate, and SHALL change nothing.

#### Scenario: Back to an older engine

- **WHEN** an engine meets a list with a higher version number
- **THEN** the list and the saves have the same bytes afterwards

### Requirement: An automatic save is written only when something changed

`saves refresh` without `--by-hand` SHALL save new apps and other versions of apps that are not held. It SHALL NOT save settings, and `saves list` SHALL say `settings` `by_hand`. With no such change it SHALL write no save. While the switch is off it SHALL answer `switched_off`. Apps of a source that fails SHALL stay as they were, and the other changes SHALL be saved. An uncertain comparison SHALL NOT count as a change.

#### Scenario: The same change on three days

- **WHEN** an app is installed and the daily run follows on three days
- **THEN** only the first run writes a save

#### Scenario: One source fails

- **WHEN** Chocolatey fails and Winget has a new app
- **THEN** the new app is saved, and the Chocolatey apps are still in the save

#### Scenario: Settings changed

- **WHEN** an app has other settings and another version than the save
- **THEN** the next automatic save has the new version and the settings of the last save by hand

### Requirement: A look that cannot compare says so

When the ID of this computer is lost or is another one than in the save, `saves refresh` SHALL answer `computer_unknown` and SHALL save nothing. It SHALL NOT answer `unchanged`.

#### Scenario: The ID is lost

- **WHEN** the file with the ID of the computer is gone and the daily run starts
- **THEN** the status is `computer_unknown`, and a save by hand ends it

### Requirement: The local look uses no package source

With `--local-only`, the engine SHALL start neither Winget nor `choco`, and nothing that contacts another computer. On Windows it SHALL read the uninstall list and the records in the folder of Chocolatey. On Linux it SHALL read the local lists of Flatpak, Nix and the distribution.

#### Scenario: Without a network

- **WHEN** the local look runs on a computer without a network, and an app has a new version
- **THEN** the save has the new version
- **AND** a test proves that no package manager was started on Windows, and on Linux no program that is not on the list of local ones

### Requirement: A new entry waits until somebody can say what it is

With `--local-only`, an entry of the uninstall list that belongs to no saved app SHALL NOT be saved. When the last look with Winget did not see it, `notSaved` SHALL name it with `needs_full_look`, and the next look with Winget SHALL decide. An entry that could be a left-out app SHALL wait with `may_be_left_out` in every look, until a save by hand.

#### Scenario: A new app on Windows

- **WHEN** a person installs an app, the daily run follows, and the person opens Manage on the next day
- **THEN** the daily run names the entry with `needs_full_look`, and the look with Winget saves the app

#### Scenario: A left-out app gets a new key

- **WHEN** an app that the person left out updates itself and gets another key in the uninstall list
- **THEN** no look saves it, and `notSaved` names the new entry with `may_be_left_out`

#### Scenario: A runtime that was there before

- **WHEN** a runtime was in the uninstall list during the last look with Winget, and the daily run follows
- **THEN** `notSaved` does not name it, also when that look was the first save by hand

### Requirement: Automatic saves never push out a save by hand

The engine SHALL keep the last three saves by hand, by when the person made them or went back to them, and always the newest one that they made. It SHALL keep the last five automatic saves, and the last five of kind `update` or `answer`, of both without the undone ones. It SHALL also keep the last save of these kinds that the person went back to.

#### Scenario: Six automatic saves

- **WHEN** six automatic saves followed a save by hand
- **THEN** the oldest automatic file is gone, and the save by hand is still there

#### Scenario: Back to an automatic save

- **WHEN** the person has three saves by hand, goes back to an automatic one, and seven automatic saves follow
- **THEN** the three saves by hand and the one that the person went back to still have their files

#### Scenario: Settings broke yesterday

- **WHEN** the settings of an app broke yesterday and the person saves by hand today
- **THEN** the save by hand of before is still there with the good settings, and `undo --to` brings it back

#### Scenario: Back to the last good save

- **WHEN** the first save by hand is good and the next two are broken, the person goes back to the first one and saves by hand again
- **THEN** the first one still has its file, and `canGoBack` is `true`

### Requirement: A save that is needed stays

The engine SHALL keep each file that `newest`, `compareWith` or an undo needs, and until the next save by hand the save that the person last went back from. An older entry SHALL stay in the history without its file, and the history SHALL hold the last 50.

#### Scenario: An old entry

- **WHEN** a save is older than those that the engine keeps
- **THEN** the history still names it, and its `places` do not have `this_computer`

### Requirement: A named save stays

Each save that a `savedIn` names in the newest save, or in one of the last three that the person chose, SHALL keep its file. `savedIn` SHALL name the save with these settings that the person chose last, else the newest one. When a `savedIn` in another save names one that is gone, the answer SHALL leave that `savedIn` out and SHALL still name the settings.

#### Scenario: The only saves with some settings

- **WHEN** the settings of two apps could not be read in the last four saves by hand, and two different older saves have them
- **THEN** both older saves are still there, and each `savedIn` of the last three saves by hand names one that has the settings

#### Scenario: Broken settings are not named

- **WHEN** the person went back from broken settings to a good save, and the next save by hand cannot read these settings
- **THEN** `savedIn` names the good one

### Requirement: Only the person answers a change

`compareWith` SHALL be the last state that the person made or answered, and no automatic save SHALL change it. `install-updates` SHALL renew in it the version of each well-read app that does not wait with `held`, `undone` or `may_be_left_out`. `unanswered` SHALL list what `newest` has beyond it. `refresh --by-hand` SHALL save and answer what changed and everything in `unanswered`, with an `answer` entry and the status `saved`, also when `newest` stays. A save by hand SHALL answer all.

#### Scenario: Three days without a look

- **WHEN** three changes were saved by themselves on three days and the person opens Manage
- **THEN** `newest` holds all three, and `scan` with `compareWith` still shows all three

#### Scenario: The person presses `Save them`

- **WHEN** automatic saves hold two changes, a third app is gone, and the person runs `refresh --by-hand`
- **THEN** the two are answered and no longer shown, and the gone app still waits

#### Scenario: A second press

- **WHEN** nothing changed and nothing is unanswered
- **THEN** the status is `unchanged`, and the history has no new entry

### Requirement: The newest change can be taken back

`saves undo --id <id>` SHALL make the save that the newest one was built on the newest again, with the `compareWith` of that time. It SHALL work for each kind of save but one by hand, and only while Endstate still has the earlier save. `canUndo` SHALL say so. The undone save SHALL stay in the history with `undoneAt`. When `--id` is not the newest save or cannot be undone, the command SHALL fail with `SAVE_NOT_NEWEST`. It SHALL change nothing else on the computer.

#### Scenario: Undo an update of the save

- **WHEN** a run updated an app and the person undoes that save
- **THEN** the save names the old version, and the app on the computer keeps the new one

#### Scenario: An undo after an earlier undo

- **WHEN** a second save is undone, a third one follows, and the person undoes that one too
- **THEN** the first save is the newest, and the change of the second one does not come back

#### Scenario: A press on an old screen

- **WHEN** an automatic save came after the screen was drawn
- **THEN** the undo fails with `SAVE_NOT_NEWEST`, and nothing changes

### Requirement: The person can go back to a save by hand

`saves undo --id <newest> --to <id>` SHALL make a kept save by hand the newest again, also behind many other saves. It SHALL also take the save that was the newest before the last such step, until the next save by hand. `canGoBack` SHALL mark each of them, and for any other save the command SHALL fail with `SAVE_NOT_KEPT`. It SHALL block no app and lift no block.

#### Scenario: Broken settings were saved by hand

- **WHEN** the person saved broken settings by hand, ten automatic saves followed, and the person goes back to the save of last month
- **THEN** that save with its settings is the newest, and the next look saves the versions that the computer has now

#### Scenario: The wrong date

- **WHEN** the newest save was an automatic one and the person went back to a save by hand by mistake
- **THEN** the same step leads to the automatic save again

### Requirement: An undo says what becomes another

The answer of `saves undo` SHALL name each app and each module of settings that becomes another in the save. An app that gets or loses its hold SHALL have `held` or `not_held`, and one that the other save leaves out SHALL have `left_out`, not `gone`. With `--dry-run` the answer SHALL be the same, and nothing SHALL be written.

#### Scenario: Look before the step

- **WHEN** the person chooses a save by its date
- **THEN** a dry run names the apps and settings that change in the save, and writes nothing

### Requirement: What the person left out stays out after going back

The engine SHALL remember which apps the person left out of their last save by hand, also when they go back to an older one. An app there that the newest save does not know SHALL NOT come in by itself. The same SHALL hold for an app that the newest save leaves out and that their last save by hand had. `notSaved` SHALL name each of them with `may_be_left_out`, until the next save by hand.

#### Scenario: Left out after the chosen save

- **WHEN** a person leaves out an app that they installed after the first save, and goes back to the first save
- **THEN** the next look does not save the app, and names it with `may_be_left_out`

#### Scenario: Taken in after the chosen save

- **WHEN** a person left out an app, took it in with their last save by hand, and goes back to the save before
- **THEN** the dry run names the app with `left_out`, and each look names it with `may_be_left_out`

### Requirement: An undone change waits for an answer

After an undo without `--to`, no automatic save SHALL save another version or the arrival of the same app again, also when the app changes further. `notSaved` SHALL name it with `undone`. A save by hand, `refresh --by-hand`, or an update of that app through `install-updates` SHALL end this. An update of another app SHALL NOT end it. A file that the person made before the undo SHALL NOT end it, and an undo of a change that waits already SHALL count from that undo.

#### Scenario: The next day

- **WHEN** a person undoes a new version, and the app gets one more version on the next day
- **THEN** the daily run does not save it, and `notSaved` says `undone`

#### Scenario: An update of another app

- **WHEN** a person undoes a new version, and then updates a different app through Manage
- **THEN** both saves keep the undone app with its old version, and `notSaved` still says `undone`

#### Scenario: A file from between two undos

- **WHEN** two automatic saves each took in a new version of an app, the person undoes the later save and then the earlier one, and keeps a file that they made between the two undos
- **THEN** the next version of the app still waits with `undone`, and `since` is the time of the second undo

### Requirement: The history names each save

`saves list` SHALL give each save with its date, its kind, what it changed and each place that the engine knows. It SHALL work while another command runs, and SHALL change nothing. It SHALL NOT open a path of the person to check it.

#### Scenario: A look during an update

- **WHEN** `install-updates` runs and the person opens the history
- **THEN** `saves list` answers at once with the saves of before

### Requirement: One run at a time changes the computer or the saves

`install-updates`, `saves refresh`, `saves undo`, `saves keep` and the daily run SHALL hold the lock of the package managers from their first read to their last write. They SHALL wait like every other command, and a running `updates` SHALL end for them. When the lock cannot be used, the engine SHALL write nothing to the saves and SHALL say `lock_unavailable`. A writer that finds a list of saves that another run changed since it was read SHALL start its change again from that list.

#### Scenario: The daily run during an update

- **WHEN** the daily run starts while an app updates
- **THEN** it waits, and then saves what is still different

#### Scenario: Two presses

- **WHEN** a person starts the same update from the app and the terminal
- **THEN** the second run waits, and then finds each app `present`
