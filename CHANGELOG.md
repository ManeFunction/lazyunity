# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/),
and this project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.2.0] - preparing for release

This one is about packages and git: a new OpenUPM package manager, git helpers and Unity YAML merge tool support. And you can finally read the release notes without leaving the app.
Verified on Unity CLI 1.0 - 1.4

### Added

- An OpenUPM packages popup, press `P` on a project to open it. Packages are split into four groups:
  - **Mane Packages:** ManeTools, ManeTools for UI and Sound Maneger.
  - **Often used:** UniTask, Particle Effect For UGUI, SoftMask For UGUI and UIEffect.
  - **Your selection:** the packages from your `config.yml`.
  - **Other installed:** all the other OpenUPM packages of the project, and you can remove any of them.

  Installed packages have a green check, and if you untick one, it will be removed with `openupm remove`. A package you ticked to add shows `[↓]`. `o` opens the GitHub page of a package. If you close the popup with changes that are not applied yet, it asks whether to apply or discard them. If another task is using the project at the moment you apply, you don't lose anything: the popup stays open with your ticks and asks you to wait. And if a change to the project's packages is already queued or running when you open the popup, you see that change, but locked: `[↓]` on what is being added and `[x]` on what is being removed. When it ends, the popup refreshes.
- A field at the bottom of that popup, to add any other package. lazyunity looks it up in the OpenUPM registry and puts it into the last group, already ticked, so it installs when you apply the popup. The popup and the app don't close during the lookup.
- `openupm.packages` in `config.yml`, to have your own packages in that popup, in their own group. You can also pin them to a version (`com.example.package@1.2.3`).
- `openupm.showManePackages` and `openupm.showOftenUsed` in `config.yml`, to show or hide the Mane Packages and Often used groups. Both are `true` by default.
- The module pickers (installing an Editor, adding modules, updating an Editor) now mark ticked modules with `[↓]` instead of `[x]`, because they are going to be installed.
- A Git tools popup, press `g` on a project to open it. If the project is not in a repository yet, it offers `git init` first. There are three items:
  - **Add .gitignore** writes a Unity `.gitignore` into the project folder. It covers Unity's generated folders, IDE files (`.idea`, `.vscode`, `.vs`, `*.csproj`, `*.sln`) and OS clutter (`.DS_Store`, `Thumbs.db`, `desktop.ini`).
  - **Add .gitattributes** writes a `.gitattributes` into the repository root. It keeps LF line endings in the repository, gives CRLF to Windows checkouts, and marks textures, audio, video, models, fonts, archives and libraries as binary. Scenes, prefabs, `.asset` and the other Unity YAML files are left to `* text=auto`, which never converts binary content.
  - **Enable / Disable YAML merge tool** takes Unity's UnityYAMLMerge from the project's Editor and sets it up as a merge driver and as a `git mergetool` tool, in the repository's own git config.

  If you already have one of these files, the popup asks whether to add the missing lines or replace the file. Lines added to a `.gitattributes` go before your own rules, so yours still win.
- The YAML merge tool follows its project: when you move the project to another Unity version, lazyunity points the tool at the new Editor.
- A git step in the new project wizard, to initialize a repository and add the same three items from Git tools. They stay locked until you tick the first box, unless the project's folder is already inside a repository. And if the root of that repository already has a `.gitattributes`, Add .gitattributes starts unticked.
- Release notes right in the app. On the Releases tab, `c` (`keybinding.releases.notes`) shows the notes of a release in a popup, as text from Unity's Release API, and `o` in the popup opens the release page.
- `c` also works on an installed Editor that has a newer patch, and shows what changed up to it: the notes of every version in between, newest first, each under its version. Known Issues are kept only for the newest version.
- `C` on the Releases tab (`keybinding.releases.compiled`), for when you don't want to read the patches one by one. It compiles every change of the release line up to that version into one list: the line's `.0f1` (its changes since the last beta and its final notes) and every patch after it. Each change is listed once, under its kind (Features, Improvements, API Changes, Changes, Fixes), sorted by area, and if a patch brought it, it's tagged with that patch. Packages take one line each: if a package was updated several times, you see its first and last version, and if it was added and then updated, it shows as added, at its last version. The Known Issues are those of the chosen version.
- `C` on an installed Editor that is more than 1 patch behind the newest (`keybinding.editors.compiled`) compiles every change up to the newest patch in the same way: each change once, under its kind, tagged with the patch that brought it.
- `/` in a release notes popup filters the notes: only the matching entries stay, under their headings, with the matches marked. `esc` clears the filter.
- A Report issue row in the Tools tab, between About and Donate. `enter` opens a new issue on lazyunity's GitHub, and the row also shows how many issues are open (`Unresolved issues: N`), as GitHub counts them at launch.
- lazyunity checks for its own updates at launch, and if there is a new version, the About line in the Tools tab shows it. `enter` on it opens a small menu, to update, to read what's new or to open the usual About popup. The update goes the same way you installed the app: `brew`, `scoop`, `winget`, `go install` or the install script (it also updates a binary you downloaded manually). After that lazyunity starts again, already on the new version. On Windows, Scoop and WinGet can't replace a running app, so lazyunity closes and the update runs in a new window. And if you use WinGet, you see a new version only when Microsoft has accepted it there, because the review can take a week or even more. A build from source is not updated, you need to do it yourself.
- Install scripts, if you don't want to use a package manager: `curl -fsSL https://lazyunity.dev/install.sh | sh` on macOS and Linux, and `irm https://lazyunity.dev/install.ps1 | iex` in PowerShell on Windows. Run the same command again to update.

### Changed

- The Report an issue row of safe mode is now called Report issue. It opens a new issue instead of the issues list, and shows the count of open issues too.
- If you have the OpenUPM CLI installed, the new project wizard now ends with the OpenUPM packages popup as its last step (the sixth, or the seventh after the git step). The ManeTools options moved there from the options step.
- The Editor install confirmation now lists the modules one per line, instead of one comma-separated sentence. The offer to move projects after an Editor update lists the projects in the same way.
- Pinned projects are now marked with `♥` instead of `★`, so the star means only one thing, the default Editor.
- When a project's folder is gone, the remove menu (`d`) shows "Delete the folder from disk…" crossed out, since there is nothing left to delete.
- "Show the license status" in the Tools tab now tells the real size of the licensing client: about 10 MB to download and 25 MB on disk, and not "about 110 MB".
- Updating an Editor to the newest patch of its release line moved from `u` to `U` (`keybinding.editors.upgrade`).
- `keybinding.projects.addPackage` (`ctrl+a`) is now `keybinding.projects.packages` (`P`), and it opens the OpenUPM packages popup. **If you rebind the old name in your `config.yml`, you need to change it to the new one.**
- lazyunity is now verified with Unity CLI 1.0 - 1.4, and not only with 1.0: none of the commands, flags or output fields it uses changed in 1.1, 1.2, 1.3 and 1.4. So a CLI of any of these versions shows as `ready` instead of `not verified`, and the Unity CLI row offers updates up to the newest 1.4 release.

  The only thing is that CLI 1.4 deprecates `projects create --path` in favour of `--output-dir`. `--path` still works, so the new project wizard keeps using it in this release, to stay compatible with CLI 1.0 - 1.3. The next lazyunity version moves to `--output-dir`.
- The `openupm` block of the config template now has the official openupm-cli repository (`master`) as a sample, and doesn't recommend the ManeFunction fork anymore, because its fixes were merged upstream in [openupm/openupm-cli#430](https://github.com/openupm/openupm-cli/pull/430).
- `o` on the Releases tab still opens the release page in the browser, but its action is now `keybinding.releases.page`. **If you rebind `keybinding.releases.notes` in your `config.yml`, it now rebinds the popup.**
- Cleaning the download cache moved from `C` to `ctrl+x` everywhere in the Editors panel (`keybinding.editors.cleanCache`, `keybinding.modules.cleanCache`, `keybinding.releases.cleanCache`), because `C` on the Releases tab now compiles the changes of the release line.

### Removed

- `ctrl+a` (add an OpenUPM package) in Projects. Use the field at the bottom of the `P` popup instead.

## [0.1.0] - 2026-11-24
First public release of lazyunity: a lazygit-style terminal interface for Unity projects and Editors,
born of an urge to get rid of the slow, bloated, half-a-gig official Unity Hub. It's built on top of the official Unity CLI.
You can install it with Homebrew from `manefunction/tap`, with Scoop from the `manefunction` bucket,
or with WinGet as `ManeFunction.lazyunity`, but only after Microsoft has reviewed it.
