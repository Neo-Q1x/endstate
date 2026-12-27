# Find settings folders whose name changes

## Why

Some apps keep their settings in a folder whose name changes with the version
or the installation, such as `Example 2025.1`. Eighteen modules wrote such a
folder with a `*` in `capture.files`. A capture takes these paths as they are
written, so it found nothing, and it said nothing. A person believed that the
settings were in the save.

Two more modules had the same fault in another form. The module of PyCharm
Professional named the folder of one version, so it saved nothing of any other
version. The module of Studio One saved the folder of every version, and a
restore into one version refused all of them.

## What changes

**The save**

- The modules of fourteen apps find the folder through a `path` detector, which
  schema v2 already has. They save named files. So does the module of PyCharm
  Professional.
- A save holds the settings of every version whose folder is there.
- An installed app without a fitting folder stays in the answer.
- A link above the version folder is followed on this computer. The folder
  itself and everything below it must not be a link.
- A detector takes 64 folders at most.

**The restore**

- When several saved versions fit one folder, the restore writes the one with
  the same version, or else the newest. It names the others, and a person can
  choose another one with `--restore-target`. Today it refuses all of them.
- Settings go by themselves only into the folder of the same version, or into
  that of the installed version. When the installed version has no folder, they
  wait for its first start.
- When the installed version is not known, settings of another version go into
  the newest folder only if no other free folder could take them. If several
  could, the reason is `ambiguous_target_instance`.
- The answer says before the restore when the settings are of another version.
- An app that makes its folder at the first start gets the reason
  `first_start_needed`, with the command that restores this app alone.
- Settings of an app that the setup does not install, and that Endstate did not
  find, are named and do not make the run `partial`.
- Each saved version keeps its own `config-set` row with its `module` in
  `restoreEntries[]`. A client takes the modules that it offers from there.

For each JetBrains IDE and release that passes the test in
`make-first-start-folders`, the restore makes the folder. All others need a first
start. For PyCharm Professional on a computer with exactly
2026.1 that is one step more than in 2.39.0. Every other version of it gets its
settings back for the first time.

**The modules**

- One module, `apps.intellij-idea`, covers IntelliJ IDEA and its former two
  editions. The earlier name `apps.intellij-idea-ultimate` keeps working.
- The binary layouts of Cinema 4D go into the same version only. Those of a
  version that the module does not know are not saved.
- The modules of DxO PhotoLab, Premiere Pro and Thunderbird save nothing, and
  their notes and `docs/what-a-save-holds.md` give the reason. The module of
  Ableton Live keeps the User Library and drops its options file.
- A test walks the whole catalogue. A wildcard in a source, a target or a check
  fails it, and so does an app that the page does not name as not saved.

## Impact

- Affected specs: `config-generation-modules`, `config-generation-resolution`,
  `capture-config-metadata`.
- Affected code: `go-engine/internal/modules`, `internal/bundle`,
  `internal/commands`, `internal/planner`, `internal/validationharness`,
  `catalog/` and the modules named above.
- `configResolutions[].reason` has four new values: `other_version_chosen`,
  `only_another_folder_fits`, `first_start_needed` and `app_not_in_setup`. The
  desktop app offers the choice for `ambiguous_target_instance` only and shows an
  unknown reason as something to do. Its release with the four new reasons comes
  before this one, or together with it.
- The rows of `configResolutions[]` and the `config-resolution` event have new
  optional fields for the versions and folders.
- No new field in a module, so an engine of an earlier release reads the new
  saves, and the settings of other apps come back. It does not restore those of
  the fourteen apps and of PyCharm Professional, and says "Install the
  application", which does not help. The release notes tell people to update
  Endstate on the new computer first.
- A save that an earlier version made holds nothing of the fourteen apps. One
  with settings of PyCharm Professional still writes them into the folder that
  it names, and one of Studio One comes back as before.
