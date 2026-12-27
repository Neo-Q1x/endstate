## Context

The engine has one reader for archives, with the limits of `INV-BUNDLE-11`. The two commands use it,
and get its errors with it.

## Decisions

### 1. Validate asks the loader

For an archive, `profile validate` loads the setup as `plan` does. So "valid" means that `plan` can load
the setup, and a client shows one sentence for one reason. The separate codes of a manifest
file (`PARSE_ERROR`, `MISSING_VERSION` and others) stay for manifest files. One answer differs: a manifest
file without `apps` has the error `MISSING_APPS`, and an archive with such a manifest is valid,
because the other commands run it as a setup without apps.

### 2. Inspect unpacks as the other commands do

Inspection reads module snapshots and metadata beside the manifest. It unpacks the archive with the
function that `apply` uses, reads the folder, and removes it. The setup is the one that the loader
gave, so includes, which an archive cannot have, are not looked for. Reading the few files straight
from the archive would save the disk work; it is a later step if a large save takes too long.

A second run can work beside the inspection. Each has a folder of its own.

The place is `unpacked` below the state folder, on every system. The folder for temporary files can be in
memory, and then a large save takes the memory of the computer. What `capture` puts together for a save
and the copies of a config set are there too, because they hold files of the save. So a preview and an
inspection need a state folder that they can write to.

### 3. One feature flag

`features.profileInspection` stays as it is, so an older client works on. `features.profileArchives`
says that the commands that the contract names take the archive.

### 4. What the statement about a save covers

An archive brings its files along: the engine takes them from there, refuses the archive, or leaves that
part out. This is about where files come from, not about what a setup does. A folder or a plain setup file
is one that a person wrote or unpacked.

### 5. What the limit of the files read as a whole is for

`maxReads` counts each file that a run reads as a whole, each time that a row names it: the lines of
every kind of file, or the values of JSON. It prevents a run that needs more time and memory than a
computer has when the lists of a save are long. When it refuses a save wrongly, the person cannot set up a computer from their own save, perhaps on the day that they need it.
So it has room for the largest module file of the catalogue in every config set, and a test holds that.

Each test that guards a property has a cost too, which the people who change the engine pay:

- `TestTheLinesOfEachKindOfFileCount` prevents a kind of file whose lines the limit does not count. A
  wrong failure costs a look at one small test.
- `TestTheWorkGrowsWithTheSizeOfASetup` prevents a list that a command compares row by row with itself or
  with another. A wrong failure stops a change that is good, and each CI run on Linux and macOS pays its time. So it
  compares the least time of several runs, and four times the rows.
- `TestTheNamesOfAPayloadTakeTimeInLine` and `TestTheLookupOfAPayloadRootTakesTimeInLine` prevent the same
  for the two longest lists, where the other work of a command hides a comparison of each with each. They
  take a moment. A wrong failure costs the same people a second run.
- `TestTheMemoryForTheLargestSaveHasABound` guards the saves that it builds against a regression, and
  names no promise. It costs the same people the same, and more time in each CI run.
- `TestAnUpdateNamesEachHomeFileThatItDrops` prevents a file of a person that leaves a save without a word.
  A wrong failure costs a look at one warning.
