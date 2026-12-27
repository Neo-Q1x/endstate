## ADDED Requirements

### Requirement: Copy strategy restores files and directories
The Go engine SHALL implement a copy restore strategy that copies source files/directories to target paths. For files, it copies source to target. For directories, it copies recursively. When backup=true and target exists, a backup SHALL be created before overwriting. Exclude glob patterns SHALL skip matching files silently during directory copy. A file that another program holds open SHALL fail the entry, which names the file; the other files of a folder are still copied. Up-to-date detection via SHA256 hash comparison SHALL skip files where source and target are identical.

#### Scenario: Copy file with backup
- **WHEN** a copy restore entry has backup=true and the target file exists
- **THEN** the engine creates a backup of the target, copies source to target, and reports action "restored" with backupCreated=true

#### Scenario: Copy directory with exclude patterns
- **WHEN** a copy restore entry targets a directory with exclude=["**\\Logs\\**"]
- **THEN** the engine copies all files except those matching the exclude pattern and skips excluded files silently

#### Scenario: Skip up-to-date file
- **WHEN** source and target files have identical SHA256 hashes
- **THEN** the engine skips the copy and reports action "skipped_up_to_date"

#### Scenario: Open file during directory copy
- **WHEN** another program holds a file of the target directory open
- **THEN** the engine leaves that file as it was, copies the other files, and reports the entry as "failed" with the name of the file

### Requirement: Merge-JSON strategy deep merges objects
The Go engine SHALL implement a merge-json restore strategy that deep merges a source JSON file into an existing target JSON file. Objects merge recursively (source keys overwrite target keys), arrays replace entirely, scalars overwrite from source. Output SHALL have sorted keys and 2-space indentation. Backup SHALL be created before merging when backup=true.

#### Scenario: Deep merge nested objects
- **WHEN** a merge-json entry merges source {"a":{"b":2,"c":3}} into target {"a":{"b":1,"d":4}}
- **THEN** the result is {"a":{"b":2,"c":3,"d":4}} with target keys preserved and source keys overwriting

#### Scenario: Array replacement in merge
- **WHEN** a merge-json entry merges source with an array field into target with a different array
- **THEN** the source array replaces the target array entirely

### Requirement: Merge-INI strategy performs section-aware merge
The Go engine SHALL implement a merge-ini strategy that merges source INI sections and keys into a target INI file. Keys in matching sections overwrite; new sections and keys are added. Existing keys not in source are preserved. Global keys (before any [section] header) SHALL be supported.

#### Scenario: Merge INI with new and existing sections
- **WHEN** source INI has [editor] font=Consolas and target has [editor] theme=dark
- **THEN** the result has [editor] with both font=Consolas and theme=dark

#### Scenario: Preserve keys not in source
- **WHEN** target INI has [settings] key1=val1 key2=val2 and source only has [settings] key1=newval
- **THEN** the result has [settings] key1=newval key2=val2

### Requirement: Merge-INI keeps each line of a repeated key
In a merge-ini restore, a key that repeats in its section SHALL be one list: the lines of the source replace all lines of that key in the target, in the order of the source. A repeated key that only the target has SHALL keep all its lines in their order.

#### Scenario: A repeated key in the source
- **WHEN** source INI has [keys] open[]=f5 open[]=ctrl+r and target has [keys] open[]=f6
- **THEN** the result has [keys] open[]=f5 open[]=ctrl+r

#### Scenario: A repeated key that only the target has
- **WHEN** target INI has [keys] open[]=f5 open[]=ctrl+r and source only has [keys] close=esc
- **THEN** the result has close=esc and both lines of open[]

### Requirement: Merge-INI changes only the lines of the saved keys
A merge-ini restore SHALL remove a line of the target only as a line of the old value of a key that the source has. Each other line SHALL keep its bytes, its order and its section, apart from the line end of the last line, and the encoding SHALL stay. New keys SHALL stand at the end of their section and new sections at the end of the file. A source of comments and section names SHALL leave an existing target unchanged. The time SHALL grow with the length of the files and not with its square.

#### Scenario: A file with comments
- **WHEN** target INI has a comment, an empty line, [view] zoom=1 and CRLF line ends, and source has [view] zoom=2 wide=yes
- **THEN** only the line of zoom changes, and wide=yes stands at the end of [view] with a CRLF line end

#### Scenario: A source of comments
- **WHEN** the source has only comments and section names
- **THEN** the target keeps its bytes and the entry is up to date

#### Scenario: A second run
- **WHEN** the same source is merged a second time
- **THEN** nothing is written, and a revert of the first run gives back the bytes of before

#### Scenario: Names that start with a bracket
- **WHEN** the target has k=1 and further in below it only [x]=1, and the source has k=2
- **THEN** the result has k=2, and [x]=1 keeps its bytes

### Requirement: Merge-INI keeps a value over several lines whole
In a merge-ini restore, the lines below a key that are further in SHALL belong to its value when the key has no value beside it, and below a value unless all of them have a name before `=`. An address or an option SHALL count as a line without a name here. A value SHALL be replaced whole, or the entry SHALL fail. A name before `:` SHALL be the same key as before `=`. A line that is no key SHALL be added, unless the target has it. A source SHALL be written as it is when the target does not exist.

#### Scenario: A value over several lines
- **WHEN** both files have a key find-links with folders in the lines below it
- **THEN** the result has the key with the lines of the source below it, and no line of the old value

#### Scenario: Options below a key
- **WHEN** source INI has config-settings without a value and mode=compat further in below it
- **THEN** mode=compat stays the value of config-settings and is no key of its own

#### Scenario: The same keys below an empty key
- **WHEN** target INI has an empty key k with j=1 further in below it, and source has k with j=2 below it
- **THEN** the result has k with j=2 below it

#### Scenario: A colon in one file
- **WHEN** target INI has index-url: one and source has index-url=two
- **THEN** the result has index-url once, with two

#### Scenario: A file of key bindings
- **WHEN** no line of the source is a key and the target does not exist
- **THEN** the target gets the bytes of the source

### Requirement: Merge-INI refuses a line that would go with a value
A merge-ini restore SHALL fail and write nothing when it would replace or remove a value of the target, a line of that value below its first one, also a comment, can have a name before `=` or before a `:` that comes first, and the source does not have the same setting in its value for the key or as a key of the section.

#### Scenario: Two settings with one start
- **WHEN** target INI has k=1 and further in below it editor:font: 12 and editor:size: 10, and source has k=2 and below it only editor:font: 14
- **THEN** the entry is failed and the target keeps its bytes

#### Scenario: Keys below an empty key
- **WHEN** target INI has an empty key k with j=1 further in below it, and source has k=2 and no j
- **THEN** the entry is failed and the target keeps its bytes

#### Scenario: A colon without a space
- **WHEN** target INI has k=1 and further in below it red:1, and source has k=2 and no red
- **THEN** the entry is failed and the target keeps its bytes

#### Scenario: An address with a sign
- **WHEN** a line below a key of the target is https://one.example/?x=1, and the source has the key with other lines and without that address
- **THEN** the entry is failed and the target keeps its bytes

### Requirement: Merge-INI tells settings apart by name and separator
A line below a value of the target and a line of the source SHALL be the same setting only when they have the same names separated in the same way: before `=`, before the first `:`, before the first `:` with a space behind it, and before the last `:` when none has a space. At the start of a line, a drive letter with `\`, and the scheme and the port of an address, SHALL be no names.

#### Scenario: One name with two separators
- **WHEN** target INI has k=1 and further in below it x=1 and then a line without a name, and source has k=2 and below it only x:2
- **THEN** the entry is failed and the target keeps its bytes

#### Scenario: Folders and addresses
- **WHEN** the lines below a key of the target are C:\one and https://one.example, and the source has the key with another value
- **THEN** the value is replaced whole

### Requirement: Merge-INI refuses a file with lines that it cannot tell apart
A merge that has to read both files SHALL fail and write nothing when either file has a value that starts with `<<<`, a value that starts with `"`, has an odd number of these marks and does not end with one or has nothing else, or a line that ends with a backslash right above a line of text, an option or an address that does not belong to the same value. A line that seems to stand in a quotation SHALL be checked too.

#### Scenario: A quotation over several lines
- **WHEN** one file has k=" and below it x = 1 and a line that ends the quotation
- **THEN** the entry is failed and the target keeps its bytes

#### Scenario: A mark that nothing ends
- **WHEN** the target has size="5 and the source has another key
- **THEN** the entry is failed and the target keeps its bytes

#### Scenario: A marked text
- **WHEN** one file has k=<<<END, two lines and END
- **THEN** the entry is failed and the target keeps its bytes

#### Scenario: A folder that ends with a backslash
- **WHEN** the target has k=C:\one\ above j=1, and the source has j=2
- **THEN** the files are merged and k keeps its bytes

### Requirement: Merge-INI refuses a section that can be a part of a value
A merge that has to read both files SHALL fail and write nothing when either file has a section name, or another line that starts with `[` and has no `=`, that is further in than a line above it in its section that is no comment.

#### Scenario: A section that is further in
- **WHEN** the target has name=x and further in below it the section [ Colors ] with red=1
- **THEN** the entry is failed and the target keeps its bytes

#### Scenario: A command that is further in
- **WHEN** the source has a key with the command [ -f one ] further in below it
- **THEN** the entry is failed and the target keeps its bytes

### Requirement: Merge-INI refuses what it cannot merge safely
A merge that has to read both files SHALL fail and write nothing when a file is not readable as text, only one is in UTF-16, one is UTF-8 throughout with letters outside ASCII and the other is not UTF-8 throughout, a lone carriage return stands inside a line or in a comment before a name or a section, or the merged text, read again, does not have the values of the source and all other values of the target.

#### Scenario: Two encodings
- **WHEN** the target is in UTF-16 and the source is in UTF-8
- **THEN** the entry is failed and the target keeps its bytes

#### Scenario: A colon and another name
- **WHEN** the target has note: x and main: two=2, and the source has main: one=3
- **THEN** the entry is failed and the target keeps its bytes

#### Scenario: A carriage return in a comment
- **WHEN** a comment of the target has a lone carriage return with plain words after it
- **THEN** the files are merged and the comment keeps its bytes

### Requirement: Merge-INI gives one answer for each refusal
Each refusal of a merge-ini step SHALL have the same text. It SHALL say that the step left the file as it is and wrote nothing, and what to do to use the saved file as it is. It SHALL NOT name a cause. A refusal SHALL make no backup. The preview SHALL give the same status and the same text as the run, for the same two files. A config set SHALL give its general message for staged settings that failed their check in the place of this text.

#### Scenario: Preview and run
- **WHEN** a merge is refused in the preview and the files stay the same
- **THEN** the run has the same status and the same text, writes nothing and makes no backup

#### Scenario: The next step
- **WHEN** a merge was refused, and the file on this computer is renamed before the next restore
- **THEN** the target gets the bytes of the source

### Requirement: Append strategy adds content to files
The Go engine SHALL implement an append strategy that reads source content and appends it to the target file. If the target does not exist, it SHALL be created. Backup SHALL be created before appending when backup=true and target exists.

#### Scenario: Append to existing file
- **WHEN** an append entry targets an existing file
- **THEN** the source content is appended to the end of the target file and a backup is created

#### Scenario: Append creates new file
- **WHEN** an append entry targets a non-existent file
- **THEN** the target file is created with the source content and no backup is created

### Requirement: Restore orchestrator dispatches by strategy type
The Go engine SHALL provide a RunRestore function that iterates restore entries, dispatches each to the correct strategy by type field (copy, merge-json, merge-ini, append), and collects RestoreResult structs. It SHALL expand environment variables in source and target paths. It SHALL resolve sources per Model B (ExportRoot first, then ManifestDir fallback). Optional entries with missing sources SHALL be skipped with "skipped_missing_source" status. Sensitive target paths (.ssh, .aws, .gnupg, credentials, secrets, tokens) SHALL trigger a warning but not block restore.

#### Scenario: Dispatch to correct strategy
- **WHEN** a restore entry has type "merge-json"
- **THEN** the orchestrator dispatches to the merge-json strategy handler

#### Scenario: Optional entry with missing source
- **WHEN** a restore entry has optional=true and the source file does not exist
- **THEN** the result has action "skipped_missing_source" and no error

#### Scenario: Sensitive path detection
- **WHEN** a restore entry targets a path containing ".ssh"
- **THEN** the result includes a warning about sensitive path but restore proceeds

#### Scenario: Environment variable expansion
- **WHEN** a restore entry has target "%APPDATA%\\App\\config.json"
- **THEN** the engine expands %APPDATA% to the actual path before processing

### Requirement: Dry-run mode previews without modifying
The Go engine restore SHALL support a DryRun option. When DryRun=true, the engine SHALL report what would happen (which entries would be restored, skipped, or backed up) without creating backups, copying files, or modifying the filesystem.

#### Scenario: Dry-run reports preview
- **WHEN** RunRestore is called with DryRun=true
- **THEN** results are returned with expected actions but no filesystem modifications occur
