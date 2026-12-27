# Make the settings folder of a JetBrains IDE before its first start

## Why

A JetBrains IDE makes its settings folder at the first start. A setup that
installs the IDE and restores its settings in one run comes too early, so the
person starts the IDE, closes it and restores a second time. JetBrains publishes
how an IDE decides whether it is new, and that seems to allow a folder that is
made before.

That is read in the source. Two runs with one open-source PyCharm agree with it,
and nobody has tried a commercial build. If the IDE takes a made
folder for an old one, the person loses the import of their own settings or the
first steps of the IDE.

## What changes

Try a folder made by hand, with the marker, in a real IDE on Windows. Only if
that passes: make the folder in the engine.

The job that exists tries one open-source PyCharm. A green run is a first sign
and not the go. The go needs every row of the table in part 5 of the design, with
the commercial builds that `winget` installs, because their first window lets a
person choose a theme and a keymap.

The restore makes the folder only for the products and releases that passed the
test. All others need a first start. For PyCharm Professional that is
one step more than in 2.39.0, on a computer with exactly 2026.1.

No engine code for the made folder is written before the go. If the test fails,
only the made folder is dropped, and `first_start_needed` stays the answer. The
rule for an older folder (part 3 of the design) does not need the marker and is
built in any case. It adds the one older folder that the IDE imports from.
`find-changing-folders` writes into none when the installed version is known.

## Impact

- Affected specs: `config-generation-resolution`.
- Affected code: `go-engine/internal/planner`,
  `internal/configrestore`, `internal/arp`, `internal/commands`.
- Depends on `find-changing-folders`, which gives the reason
  `first_start_needed`.
- Not for Android Studio, the former Community editions, After Effects, Cinema 4D
  and Studio One. No source says how their first start decides.
