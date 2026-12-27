# Verdict for each module

This table has every module that saves files or registry settings on Windows and whose
app installs on Linux. A module that saves nothing on Windows, such as btop, is not here.
It has nothing to bring. For the file of an app like that, the save on Windows comes
first.

51 modules are planned to cross, 33 need a check, and 55 do not cross.

**A planned module is not a proven one.** It gets its declaration only with the proof of
design part 3, for the version that it installs on Linux. The column "Proof" says what
that proof is:

- "source": the app only reads the files that a person writes. The maker's source or
  documentation shows that. The run has to show only that the first start leaves the file
  alone, and the list of the app's own files (design part 3).
- "run": the app makes, copies or moves files itself, or the source alone does not show
  that it reads the file. The run has to show the reading too.

Without its proof a module goes to "Needs a check". The link and the run stand in the
module's notes.

Short forms for Linux places:

- `config` is `~/.var/app/<app>/config` for a Flatpak, and `${xdg.config}` for every other
  copy.
- `data` is `~/.var/app/<app>/data` for a Flatpak, and `${xdg.data}` for every other copy.
- A path with `~` is the same for every copy.

"Stays" names what the module saves and leaves behind between systems. "Closed" means
that the app writes the file at its end, so it has to be closed.

## First slice

All of these need a run. The column "Shown by the run" says what two runs of task 1.1 have
shown. "Read" holds before the first start and after it.

- "read": the app opened the file and read it, and the file held its values after the end.
- "offered": the app reads the file only when a person chooses it (design part 3).
- "source": the maker's source reads it in the same way as a file that the run showed.

| Module | What crosses | Place on Linux | Shown by the run | Stays, and notes |
|---|---|---|---|---|
| bat | `config`, `themes`, `syntaxes` | `config/bat` | read: all three. bat lists the theme and the syntax after `bat cache --build`. Before it, bat calls the theme unknown | `themes` and `syntaxes` have no effect until `bat cache --build` has run, and the documentation says so. `config` works at once. If it names such a theme, bat takes its default theme until then |
| cursor | `settings.json`, `keybindings.json`, `snippets` | `config/Cursor/User` | read: `settings.json` and `keybindings.json`. source: `snippets`. Cursor asks for an account before it opens an editor, and looked into the folder. VS Code and VSCodium have the same code and read it | `rules`: the maker names no such folder. The file or its preferences. Cursor adds options of its own to `settings.json` while it starts, and keeps the others. It writes nothing at its end, so it need not be closed |
| joplin | `keymap-desktop.json`, `userstyle.css`, `userchrome.css`, `plugins` | `~/.config/joplin-desktop` | read: all four. Joplin loaded the plug-in | The Flatpak reads the person's own folder. Only `*.jpl` of `plugins` crosses, also from an older save |
| kdenlive | the folder `kdenlive` with effects, profiles, titles and library | `data/kdenlive` | read: an effect, which Kdenlive lists, and a profile. source: titles and library | The layouts and `kdenliveui.rc` hold window state. `resourceproviders` can hold a key (`clientkey`), so a save leaves the whole folder out |
| krita | `kritashortcutsrc` | `config` | read: the key that it sets ended Krita | Closed. Options: single preferences |
| krita | brushes, presets, palettes and the other resource folders, `input`, `shortcuts`, `color-schemes`, `templates`, `tags`, `workspaces` | `data/krita` | read: a palette and a gradient, which Krita lists, a colour scheme, a scheme in `shortcuts`, and a profile in `input`. source: the other folders | Closed. `kritadisplayrc`, `sessions` and `windowlayouts` hold the screen and opened files |
| shotcut | `presets`, `profiles`, `transitions` | `data/Meltytech/Shotcut` | read: a profile, and the project had its size. offered, by the source alone: `presets`. source: `transitions` | The registry options. `presets/NetworkProducerWidget` holds addresses of streams, so a save leaves the whole folder out |
| vscode | `settings.json`, `keybindings.json`, `snippets`, `tasks.json` | `config/Code/User` | read: all four | The file or its preferences |
| vscodium | `settings.json`, `keybindings.json`, `snippets`, `tasks.json` | `config/VSCodium/User` | read: all four | The file or its preferences |

**Files of the app itself.** A third run started each app once in an empty home, and
listed the files that the app made.

| Module | Made at a place that crosses | What happens to the file of the person there |
|---|---|---|
| bat, joplin, kdenlive, shotcut, vscode, vscodium | none | nothing to keep |
| cursor | `settings.json` | read and kept in both rounds, with options that Cursor adds |
| krita | files in `gradients` and `palettes` | `default.gpl` has the name of such a file, and Krita read and kept it in both rounds |

Joplin, Cursor, VS Code and VSCodium also keep databases, cookies and a key in the
same folder. No module names them, so they do not cross. Two rows were not read in
either round, and both have their proof from the source: the snippets of Cursor and the
presets of Shotcut.

## Second slice

Eight of these are declared: calibre, github-cli, helix, inkscape, powershell-profile,
rawtherapee, starship and sublime-text.
[A hosted run](https://github.com/substrate-systems/endstate/actions/runs/51729710157) read
their files before the first start and after it. Only RawTherapee made a file of its own,
`options`, and that file does not cross.

Nineteen more are declared: cherrytree, copyq, darktable, emacs, eza, fastfetch, gajim, godot,
k9s, lazydocker, lazygit, marktext, nushell, openscad, smplayer, wireshark, yazi, zellij and
zettlr. The hosted run of 25 December 2026 read their files before the first start and after
it. `sources.md` lists the files that these apps made themselves. Each app that made a file at
such a place read and kept the one of the person.

Four more are declared: alacritty, neovim, rstudio and vagrant. A second hosted run of
25 December 2026 read their files before the first start and after it. RStudio read the template
only after the first start, because before it a window with news lay over the editor. None of the
four made a file at a declared place.

Five more are declared: arduino-ide, dolphin-emulator, handbrake, mixxx and typora. The same run
read their files before the first start and after it. `sources.md` lists the files that they made
themselves.

The same run read the files of zed, which is declared too. Its three files stood in
`platforms.linux.restore` before, and `across` has taken their place.

Two more are declared: espanso and mongodb-compass. A third hosted run of 25 December 2026 read
their files before the first start and after it. It read the file of beekeeper-studio too, which
is in the last table: the entry that restores it does not keep the whole file.

| Module | What crosses | Place on Linux | Proof | Stays, and notes |
|---|---|---|---|---|
| alacritty | `alacritty.toml`, `themes` | `config/alacritty` | read: all | `alacritty.yml`: version 0.13 replaced this format. `alacritty migrate` on the old computer makes the new file |
| arduino-ide | `keymaps.json` | `~/.arduinoIDE` | read: all | `settings.json` can hold a login |
| bitwig-studio | `Controller Scripts` | `~/Bitwig Studio` | run | The Flatpak has access to the home folder and reads the same place. The options can hold a login |
| calibre | `shortcuts` | `config/calibre` | read: all | `gui.json` names libraries by path |
| cherrytree | `styles` | `config/cherrytree` | read: all | `print.cfg` names a printer; `lang`; `language-specs`: see below |
| claude-code | `CLAUDE.md`, `commands` | `~/.claude` | source | |
| copyq | `themes` | `config/copyq` | read: all | `copyq.ini` has another name on Linux and names programs |
| darktable | `shortcutsrc`, `user.css`, `luarc`, `lua` | `config/darktable` | read: all | Closed. `data.db` fits one version of the program. darktable only writes to `styles`, when a person exports one |
| dolphin-emulator | `GameSettings`, `Styles`, `Themes` | `data/dolphin-emu` | read: all | Two places on Windows. When both have files, those of `Documents` come, because Dolphin reads them first. The other files name graphics drivers and controllers |
| emacs | `early-init.el`, `abbrev_defs`, `user-lisp` | `~/.emacs.d` | read: all | Closed. Emacs reads `user-lisp` since version 31. `lisp`, `themes`, `snippets`: only an init file names them, and the save has none. `bookmarks` names files |
| espanso | `config`, `match` | `config/espanso` | read: all | A text can run a command, on Linux in Bash and not in PowerShell. The page says so |
| eza | `theme.yml` | `config/eza` | read: all | Two places on Windows |
| fastfetch | `config.jsonc` | `config/fastfetch` | read: all | Two places on Windows. The app reads the one below `.config` first |
| gajim | `shortcuts.json`, `theme` | `config/gajim` | read: `shortcuts.json`. offered: `theme` | |
| github-cli | `config.yml` | `config/gh` | read: all | |
| godot | `text_editor_themes`, `script_templates`, `feature_profiles` | `config/godot` | read: all | `editor_layouts.cfg` holds positions |
| handbrake | `presets.json` | `config/ghb` | read: all | `settings.json` belongs to the program for Windows |
| helix | `config.toml`, `languages.toml`, `themes` | `config/helix` | read: all | |
| inkscape | `keys`, `templates` | `config/inkscape` | read: `keys` and the template `default.svg`. offered: the other templates | |
| k9s | `aliases.yaml`, `hotkeys.yaml`, `views.yaml`, `skins` | `config/k9s` | read: all | `config.yaml` names a folder of the computer. `plugins.yaml`: see below |
| lazydocker | `config.yml` | `config/lazydocker` | read: all | |
| lazygit | `config.yml` | `config/lazygit` | read: all | Three places on Windows. The file comes that lazygit reads: `%APPDATA%\jesseduffield\lazygit` first, then `%LOCALAPPDATA%\lazygit`, then `%APPDATA%\lazygit` |
| marktext | `keybindings.json` | `config/marktext` | read: all | `preferences.json` can name a start folder. The app does not read `themes`: the folder is for the export |
| mixxx | `Custom.kbd.cfg`, `controllers`, `effects.xml` | `~/.var/app/org.mixxx.Mixxx/.mixxx`, else `~/.mixxx` | read: all | Closed. `soundconfig.xml` names sound devices, `samplers.xml` names files |
| mongodb-compass | `FavoriteQueries`, `SavedPipelines` | `config/MongoDB Compass` | read: all | A query holds what the person typed, and the name of its server. The page says so |
| neovim | `init.lua`, `filetype.lua`, `lua`, `lsp`, `queries` | `config/nvim` | read: all | Every folder that can hold a Vim script that Neovim runs by itself: Windows line endings stop such a script at its first command. `lua` can hold one too, but Neovim runs it only when another script names it. A scheme that `init.lua` names and that stays in `colors` stops `init.lua` at that line |
| nextcloud | `sync-exclude.lst` | `config/Nextcloud` | run | |
| nushell | `config.nu`, `env.nu`, `login.nu`, `autoload` | `config/nushell` | read: all | |
| openscad | `libraries` | `~/.local/share/OpenSCAD` | read: all | The app asks for no `XDG_DATA_HOME`, so every copy reads one folder |
| openscad | `templates`, `color-schemes` | `config/OpenSCAD` | read: all | The registry options |
| pcsx2 | `gamesettings`, `cheats`, `patches` | `config/PCSX2` | run | `inputprofiles` names controllers |
| powershell-profile | the two profiles of PowerShell 7 | `config/powershell` | read: all | Windows PowerShell 5 is not on Linux |
| rawtherapee | `profiles`, `camconst.json` | `config/RawTherapee` | read: all | `options` names folders and screen profiles |
| retroarch | `config`, `retroarch-core-options.cfg` | `config/retroarch` | run | Closed. `remaps` outside `config` has no place on Linux |
| rstudio | `rstudio-prefs.json`, `keybindings`, `snippets`, `templates`, `themes` | `config/rstudio` | read: all | The options can name programs, a start folder and a key file. `dictionaries`: see below |
| smplayer | `themes` | `config/smplayer` | read: all | SMPlayer makes `styles.ass` again from its options, and looks for `shortcuts` in the folder of the program. `hdpi.ini` is for one screen |
| starship | `starship.toml` | `~/.config` | read: all | |
| sublime-text | the options, the key map and the mouse map | `config/sublime-text/Packages/User` | read: all | Both maps have `(Linux)` in the name there |
| typora | `conf.user.json`, `themes` | `config/Typora` | read: `conf.user.json`. offered: `themes` | No page of the maker names the folder. A saved theme with the name of one of its own gives way to it at the first start |
| vagrant | `Vagrantfile`, `aliases` | `~/.vagrant.d` | read: all | The `Vagrantfile` is a program of the person, as a start script of Nushell is, and the page says so |
| wireshark | `cfilters`, `dfilters`, `dmacros`, `dfilter_buttons`, `colorfilters`, `disabled_protos`, `hosts`, `ethers`, `services`, `manuf` | `config/wireshark` | read: all | `vlans`: see below |
| yazi | `yazi.toml`, `keymap.toml`, `theme.toml` | `config/yazi` | read: all | `init.lua` stays: it loads plugins that a save does not hold, and Yazi does not start without them |
| zed | `keymap.json`, `themes`, `snippets` | `config/zed` | read: all | The options: single preferences |
| zellij | `config.kdl`, `layouts`, `themes` | `~/.config/zellij` | read: all | |
| zettlr | `custom.css`, `dict` | `config/Zettlr` | read: all | |

## Needs a check

These can cross later. The last column says what is open.

| Module | Open question |
|---|---|
| ardour | The version is in the path. Which older folders does a new version take over? |
| audacity | Version 4.0.2 has another folder and no macros. Only version 3 reads what the module saves. Does a later version 4 read the macros of version 3? |
| avidemux | Linux has another folder name, and `config3` can name folders |
| beekeeper-studio | The app reads `user.config.ini` on Linux. But the module restores it with `merge-ini`, which keeps only the last line of a list such as `refresh[]` or `allow[]`. The entry has to keep the whole list first, on Windows too |
| biglybt | Do the column files name nothing but columns? |
| blender | The module names version 4.0 only, and a newer Blender asks before it takes older settings |
| cherrytree, `language-specs` | CherryTree gives the folder to its editor, which reads a file there only for a note with code in that language. No run has shown it |
| code-blocks | A hosted run ended at the question for a folder, and Code::Blocks reads the files of a template in `UserTemplates` only after the answer. `default.conf` can hold a login |
| dbeaver | Does the first start take a script folder that is there already? |
| duckstation | Is the package on Flathub still maintained, and which folder does it read? |
| freecad | Newer versions have a macro folder for each version |
| freeplane | The version is in the path. Does a newer version take the older folder over? |
| gimp, `brushes` | GIMP 3 takes the folder `config/GIMP/2.10` over at its first start only, and the hosted run of 25 December 2026 showed it: a file that comes later is not read. A place that holds only before the first start is no rule of the engine. The module `gimp-3` saves no files |
| gimp, `scripts` | GIMP 3 leaves the scripts of older versions where they are. It needs its own folder in the module |
| heidisql | The snippet folder of the Linux build |
| jdownloader | Which of the four files name a folder? |
| jellyfin-server | `branding.xml` alone could cross; the other two name programs and network devices |
| k9s, `plugins.yaml` | k9s reads the file only while it is connected to a cluster. No run has shown it |
| kicad | The version is in the path. A newer KiCad takes an older folder only with a file that holds windows, and leaves the key bindings and the library tables there |
| kodi | The Flatpak and the distribution package differ in more than the start of the path |
| lapce | The name of its Linux folder |
| libreoffice | Its first start replaces the AutoText and the macro lists that are there. Its files cross in a later slice, after the separate correction for its first start is released. Its preferences cross as today |
| logseq | The module names a folder that Logseq does not read, on Windows too. It has to be right there first |
| mgba | `config.ini` and `qt.ini` mix options with controllers and windows |
| mysql-workbench | Which options name a program or a folder? |
| netbeans | The version is in the path, and the import asks the person |
| okular | The place of `okularpartrc` on Windows, and the list of opened files in it |
| openshot | Which options belong to the graphics card? |
| pidgin | `accels` and `smileys` could cross; the other two name accounts |
| podman-desktop | On Linux the file replaces the list of the whole system |
| ppsspp | Do the numbers of keys and controllers mean the same? |
| reaper | Do the numbers in `reaper-kb.ini` mean the same keys? |
| rstudio, `dictionaries` | RStudio looked into the folder, but did not read the list of words, also not after a wrong word in a comment |
| scribus | The Linux folders of swatches, palettes and scripts |
| snipaste | Its Linux folder and the form of its shortcuts |
| wireshark, `vlans` | Wireshark reads the file only when an option of the preferences is on, and the preferences stay |
| xnviewmp | `default.keys` and `default.bar` could cross, but a hosted run did not see the app read them. `bookmark.ini` names folders |

The rows that name a file or a folder are about a part of a planned module, so they are not in the count.

## Does not cross

| Module | Reason |
|---|---|
| 7zip, filebot, meshlab, moonlight, putty, realvnc-viewer, tigervnc | Only registry settings |
| dbgate, mullvad-browser, parsec, qownnotes, redisinsight, spyder, vorta | No restore entry on Windows either |
| deluge | `console.conf` is for the console program, which the Linux package does not start, and it names a folder. `autoadd.conf` names folders |
| drawio-desktop | One file holds the options, the size of the window and a list of opened files |
| filezilla | The file holds positions of windows and columns |
| flameshot | One file holds everything. Its single preferences cross |
| freefilesync | Both files name folders of the old computer |
| frostwire | The file holds the state of one computer |
| gradle, npm, pip | The files can hold the login of a package registry |
| losslesscut | One file holds the options, the place of the window and the output folders. Single preferences could cross |
| mailspring | The file holds the mail accounts |
| mediainfo | The programs for Windows and Linux have different settings |
| minikube | The file names the virtual machines of Windows |
| mkvtoolnix | One file holds the options, the sizes of the window parts, the last output folders and programs. Single preferences could cross |
| obsidian | The file lists the vaults by path. The settings are in the vault and move with it |
| openrgb | The profiles name the devices of the computer |
| pgadmin | The file holds the window and the port |
| plex | The file holds the login of the server |
| rustup-cargo | The file names the Windows toolchain |
| sunshine | The files name the graphics card and programs |
| transmission | The file holds the password of the remote control |
| unity-hub | The files name the editors on the computer |
| veracrypt | The options are about drive letters and the Windows driver |
| winrar | The themes are for the Windows program. Linux has only the command line |
| zoxide | The file is a list of folders of the old computer |
| zotero | The profile folder has a random name |
| poetry, ripgrep | Version 3 modules with a declaration for each system |
| android-studio, clion, datagrip, goland, intellij-idea, phpstorm, pycharm, pycharm-professional, rider, rubymine, rustrover, webstorm, owncloud | Config sets of version 2. A change of its own |

## Apps on both systems without a Linux package in the module

Some modules save files on Windows and name no package for Linux, so the app itself
does not come over. The package comes first, then the question of its files. Examples
are aseprite, claws-mail, hexchat, lmms, mpv, renoise, tabby, wezterm and windsurf.
