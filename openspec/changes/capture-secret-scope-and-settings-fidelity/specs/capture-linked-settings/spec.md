## ADDED Requirements

### Requirement: A capture judges the open file

Capture SHALL open a file of the settings, ask the system which file that is and where it lies, and judge that. It SHALL copy from the same open file only. When another file takes the place of the judged one before that, capture SHALL judge the other one.

#### Scenario: A link takes the place of a file

- **WHEN** a link to a withheld file takes the place of a captured file while the capture runs
- **THEN** the save does not hold the content of the withheld file

### Requirement: A link counts as the file that it leads to

What the module or the engine keeps out of the save under its own name SHALL stay out under every link to it: in a captured folder, in place of a captured file, on the way to either, and over a further link. A link to any other file SHALL be saved with the content of that file.

#### Scenario: A link in a captured folder

- **WHEN** a captured folder has a link to a file that the module's `secrets` name
- **THEN** the save does not hold the content of that file, and `counts.sensitiveExcludedCount` counts the link

#### Scenario: A link in place of a captured file

- **WHEN** a file that the module captures is a link to a file that its `secrets` name
- **THEN** the save does not hold the content of that file

#### Scenario: A link to a settings file elsewhere

- **WHEN** a captured folder has a link to a file outside it that nothing withholds
- **THEN** the save holds the content of that file under the name of the link

#### Scenario: A link to a file that the module leaves out

- **WHEN** a link in one captured folder leads to a file in another one that `excludeGlobs` leaves out there or that `includeGlobs` does not name
- **THEN** the save holds the content under neither name
- **AND** a warning names the link when `includeGlobs` has the name of the link and not the one of the file

### Requirement: A withheld file stays out under each of its names

Capture SHALL know the files that the `secrets` of a module name by their identity. A file with such an identity SHALL stay out under every name: when the withheld name is itself a link, and under a hard link. This SHALL hold for each form of a pattern, with a root, with a wildcard, with `**` and with a name alone. A withheld link that leads up to a folder in which captured settings lie SHALL withhold nothing by itself.

#### Scenario: A withheld file that is itself a link

- **WHEN** a name in `secrets` is a link to a regular file in the captured folder
- **THEN** the save holds the content under neither name

#### Scenario: A withheld folder that is itself a link

- **WHEN** a name in `secrets` is a link to another folder in the captured folder
- **THEN** the save holds nothing of that folder

#### Scenario: A hard link

- **WHEN** a captured folder has a second name for a file that the `secrets` name
- **THEN** the save holds the content under neither name

### Requirement: A name behind links to folders counts

A file SHALL stay out when a pattern of `secrets` matches any name that leads to it, through any chain of links to folders, also when such links lead in a circle. A withheld link that leads to nothing at that moment SHALL withhold the place that it names.

#### Scenario: A name that only a link reaches

- **WHEN** a pattern with `**` matches a name behind a link to a folder in the captured folder, and the file has another name that is captured
- **THEN** the save holds the content under neither name

#### Scenario: A file that comes back

- **WHEN** a withheld link leads to a captured name where no file is, and a file appears there while the capture runs
- **THEN** the save does not hold that file

### Requirement: A search without an end leaves settings out

Capture SHALL end the search behind links to folders after a fixed number of names or a fixed time for each module. It SHALL then leave out the settings that it could not judge and name them and the link in `configModules[].warnings`, with the reason `unsafe_location`.

#### Scenario: A link to very many files

- **WHEN** a link in a captured folder leads to more names than the limit, and a pattern with `**` could match below it
- **THEN** the save holds nothing of the settings that could not be judged, and a warning names the link

### Requirement: A withheld link to a captured folder is named

When a withheld link leads to another folder that the module captures, capture SHALL leave that folder out and name it in `configModules[].warnings`, with the reason `withheld`. A folder that `secrets` names by its own name needs no warning.

#### Scenario: Two folders of one app

- **WHEN** a withheld name in one captured folder is a link to a second captured folder
- **THEN** the save holds the other settings of the first folder and nothing of the second one, and one warning names the second one

### Requirement: The search for withheld files stays near the settings

Capture SHALL look for the files that a pattern names only in the folders that the module captures, beside the files that it captures, at the places that the pattern itself names, and behind links to folders from there. It SHALL do so at most once for each module in a capture. On Windows it SHALL look at a network share that a link leads to only when captured settings of the module lie on that share, and then with the limit of what lies behind links.

#### Scenario: Settings on a network share

- **WHEN** a link takes the captured folder to a network share, and a link in it leads to another share
- **THEN** capture looks through the first share for the files that `secrets` names, and not through the other one

#### Scenario: A pattern without a root

- **WHEN** `secrets` names `**\login.json`
- **THEN** capture looks through the captured folders of the module and what their links lead to, and through no other folder tree

### Requirement: A file without an identity stays out

When the system does not say which file an open file is, or where it lies, capture SHALL leave it out and name it in `configModules[].warnings`, with the reason `unsafe_location`. When the settings need the file, the module SHALL be `failed`.

#### Scenario: A file that keeps moving

- **WHEN** a file of a captured folder lies at another place each time that capture asks
- **THEN** the save holds the other files, and one warning of the module names this one

### Requirement: An unreadable file leaves the rest of the settings alone

When a file or folder in a captured folder cannot be read, capture SHALL save the other files and name it in `configModules[].warnings`, with the reason `not_readable`. The module SHALL be `failed` when it needs the unreadable file by its own name, or when nothing of the captured folder can be read. A config set refuses the settings instead.

#### Scenario: One unreadable file

- **WHEN** a captured folder has a file that the account cannot read and one that it can
- **THEN** the save holds the second one, the module is `captured`, and one warning names the first one

### Requirement: What a save never holds needs no name

Capture SHALL NOT name an unreadable file or folder that the save would not hold anyway: a withheld one, an excluded one or a cache. It SHALL NOT name a file that is gone when capture opens it.

#### Scenario: A closed cache

- **WHEN** a captured folder has a cache folder that the account cannot read, and other settings
- **THEN** the save holds the other settings, and no warning names the cache

### Requirement: A link to a folder leaves the rest of the settings alone

Capture SHALL NOT follow a link to a folder in a captured folder. It SHALL save the other files and name the link in `configModules[].warnings`, with the reason `unsafe_location`. It SHALL do the same with a link that leads to no file, also with one in place of a captured file or folder. A link that the module keeps out anyway needs no name.

#### Scenario: A link to a folder beside other settings

- **WHEN** a captured folder has a file and a link to another folder
- **THEN** the save holds the file, the module is `captured`, and one warning of the module names the link

#### Scenario: A link that leads to no file

- **WHEN** a captured folder has a file and a link to a place where nothing is
- **THEN** the save holds the file, and one warning of the module names the link

#### Scenario: A link that leads to no file, in place of a captured file

- **WHEN** an optional file that the module captures is a link to a place where nothing is
- **THEN** one warning of the module names the link

### Requirement: A captured folder that is itself a link

When a captured folder is itself a link to a folder, capture SHALL NOT follow it. If the module calls the folder optional, capture SHALL leave it out and name it. Otherwise it SHALL report the module as `failed` with the reason `unsafe_location`.

#### Scenario: The captured folder is a link

- **WHEN** the only settings of a module are an optional folder that is a link to another folder
- **THEN** the module is `skipped` with the reason `unsafe_location`, and one warning names the link

### Requirement: A connection or a device leaves the rest of the settings alone

Capture SHALL read nothing from a socket, a pipe or a device, and SHALL NOT wait for one, also when it takes the place of a file while the capture runs. In a captured folder it SHALL save the other files and name it in `configModules[].warnings`, with the reason `unsafe_location`. A link that leads to one counts as one. One that the module keeps out anyway needs no name. A config set refuses it instead.

#### Scenario: A socket beside other settings

- **WHEN** a captured folder has a file and a socket of a running program
- **THEN** the save holds the file, the module is `captured`, and one warning of the module names the socket

#### Scenario: A pipe on which nothing writes

- **WHEN** a captured folder has a file and a pipe
- **THEN** the capture ends without waiting for the pipe, and one warning of the module names it

### Requirement: A connection or a device in place of a captured file

When a captured file is a socket, a pipe or a device, capture SHALL leave it out and name it if the module calls the file optional. Otherwise it SHALL report the module as `failed` with the reason `unsafe_location`.

#### Scenario: A pipe that a module needs

- **WHEN** the only settings of a module are a file that is not optional, and a pipe is in its place
- **THEN** the module is `failed` with the reason `unsafe_location`, and nothing waits for the pipe

### Requirement: A warning names settings by their place in the module

A capture message about settings SHALL name them by the app and by the place that the module gives. It SHALL NOT hold the full path on this computer, because the save carries the message.

#### Scenario: A file that is missing

- **WHEN** a file that a module needs is not there
- **THEN** the message names the path as the module writes it, without the name of the account
