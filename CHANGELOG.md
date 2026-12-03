# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/),
and this project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.2.0] - preparing for release

### Added

- An OpenUPM packages popup: press `P` on a project. It lists packages in four groups:
  - **Mane Packages:** ManeTools, ManeTools for UI and Sound Maneger.
  - **Often used:** UniTask, Particle Effect For UGUI, SoftMask For UGUI and UIEffect.
  - **Your selection:** the packages from your `config.yml`.
  - **Other installed:** the project's other OpenUPM packages, any of which you can remove.

  Installed packages show a green check; untick one to remove it with `openupm remove`. A package ticked to be added shows `[↓]`. `o` opens a package's GitHub page. If you close the popup with changes not applied, it asks whether to apply or discard them. If another task is using the project when you apply, the popup stays open with your ticks and asks you to wait. If you open the popup while a change to the project's packages is queued or running, it shows that change, locked: `[↓]` on what is being added and `[x]` on what is being removed. When the change ends, the popup refreshes.
- The module pickers (installing an Editor, adding modules, updating an Editor) mark ticked modules with `[↓]`, as they are to be installed, instead of `[x]`.
- A field at the bottom of that popup adds any package. lazyunity looks it up in the OpenUPM registry and adds it to the last group, ticked; the package installs when you apply the popup. During the lookup, the popup and the app don't close.
- Dependencies in that popup. Ticking a ManeTools module ticks ManeTools, and unticking ManeTools unticks its modules. A package the project has only as a dependency of another one (from `Packages/packages-lock.json`) shows as installed and stays locked while a ticked package needs it. A package `openupm remove` took out, which the lock file keeps until Unity opens the project, is not counted, nor is what only it needed. Once nothing needs it, it unlocks; if you leave it ticked, lazyunity adds it to the manifest at its current version. So you can remove Sound Maneger and keep ManeTools in one pass.
- `openupm.packages` in `config.yml` adds your own packages to that popup, in their own group, optionally pinned to a version (`com.example.package@1.2.3`).
- `openupm.showManePackages` and `openupm.showOftenUsed` in `config.yml` show or hide the Mane Packages and Often used groups. Both are `true` by default.
- A Git tools popup: press `g` on a project. If the project is in no repository, it offers `git init` first. Its three items:
  - **Add .gitignore** writes a Unity `.gitignore` into the project folder. It covers Unity's generated folders, IDE files (`.idea`, `.vscode`, `.vs`, `*.csproj`, `*.sln`) and OS clutter (`.DS_Store`, `Thumbs.db`, `desktop.ini`).
  - **Add .gitattributes** writes a `.gitattributes` into the repository root. It keeps LF line endings in the repository, gives Windows checkouts CRLF, and marks textures, audio, video, models, fonts, archives and libraries as binary. Scenes, prefabs, `.asset` and the other Unity YAML files are left to `* text=auto`, which never converts binary content.
  - **Enable / Disable YAML merge tool** sets up Unity's UnityYAMLMerge from the project's Editor as a merge driver and a `git mergetool` tool, in the repository's own git config.

  When a file is already there, the popup asks whether to add the missing lines or replace the file. Lines added to a `.gitattributes` go before your own rules, so that yours still win.
- The YAML merge tool follows its project: when the project moves to another Unity version, lazyunity points the tool at the new Editor.
- A git step in the new project wizard: initialize a repository, and add the three Git tools items. They stay locked until the first box is ticked, unless the project's folder is already inside a repository. Inside one whose root already has a `.gitattributes`, Add .gitattributes starts unticked.

### Changed

- With the OpenUPM CLI installed, the new project wizard ends with a step for the OpenUPM packages popup: the sixth, or the seventh after the git step. The ManeTools options moved there from the options step.
- The Editor install confirmation lists the modules one per line, and the offer to move projects after an Editor update lists the projects the same way, instead of in one comma-separated sentence.
- Pinned projects are marked with `♥` instead of `★`. The star now marks only the default Editor.
- When a project's folder is gone, the remove menu (`d`) shows "Delete the folder from disk…" crossed out, since there is nothing left to delete.
- "Show the license status" in the Tools tab gives the licensing client's real size: about 10 MB to download and 25 MB on disk, instead of "about 110 MB".
- Updating an Editor to the newest patch of its release line moved from `u` to `U` (`keybinding.editors.upgrade`).
- `keybinding.projects.addPackage` (`ctrl+a`) is now `keybinding.projects.packages` (`P`), which opens the OpenUPM packages popup: a `config.yml` that rebinds the old name needs the new one.
- lazyunity is verified with Unity CLI 1.0 – 1.3, instead of 1.0 only: 1.1, 1.2 and 1.3 changed none of the commands, flags or output fields it uses. A 1.1, 1.2 or 1.3 CLI shows as `ready` instead of `not verified`, and the Unity CLI row offers updates up to the newest 1.3 release.
- The `openupm` block of the config template offers the official openupm-cli repository (`master`) as a sample, instead of recommending the ManeFunction fork: its fixes were merged upstream in [openupm/openupm-cli#430](https://github.com/openupm/openupm-cli/pull/430).

### Removed

- `ctrl+a` (add an OpenUPM package) in Projects: use the field at the bottom of the `P` popup instead.

## [0.1.0] - 2026-11-24
First public release of lazyunity: a lazygit-style terminal interface for Unity projects and Editors,
born of an urge to get rid of the slow, bloated, half-a-gig official Unity Hub. Built on top of the official Unity CLI.
Install it with Homebrew from `manefunction/tap`, with Scoop from the `manefunction` bucket,
or with WinGet as `ManeFunction.lazyunity` once Microsoft has reviewed it.
