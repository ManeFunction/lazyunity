package tui

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/ManeFunction/lazyunity/internal/config"
	"github.com/ManeFunction/lazyunity/internal/openupm"
	"github.com/ManeFunction/lazyunity/internal/unity"
)

// The OpenUPM packages popup: a step of the new project wizard, and P on a
// project. It lists the built-in packages, those of config.yml and the other
// OpenUPM packages the project has, in groups, with a field at the bottom to
// add any package of the registry to the list. It ticks what the project
// already has, adds what is ticked with openupm add, and removes what is
// unticked with openupm remove.

// pkgGroup is the group of the popup a package is listed in.
type pkgGroup int

const (
	groupMine    pkgGroup = iota // ManeFunction's own packages
	groupPicks                   // others ManeFunction recommends
	groupConfig                  // openupm.packages of config.yml
	groupProject                 // the project's other OpenUPM packages, and those added in the popup
)

var groupTitles = [...]string{
	groupMine:    "Mane Packages",
	groupPicks:   "Often used",
	groupConfig:  "Your selection",
	groupProject: "Other installed",
}

// upmPackage is a package the popup offers.
type upmPackage struct {
	id      string
	name    string
	version string // pinned, or "" for the newest
	repo    string // its source on GitHub; "" asks the registry
	deps    []string
	group   pkgGroup
}

// ref is what openupm add is given: the name, with the pinned version.
func (p upmPackage) ref() string {
	if p.version == "" {
		return p.id
	}
	return p.id + "@" + p.version
}

const (
	pkgManeTools   = "com.manefunction.tools-unity"
	pkgManeToolsUI = "com.manefunction.tools-unity-ui"
)

// builtinPackages are offered first, in this order.
var builtinPackages = []upmPackage{
	{id: pkgManeTools, name: "ManeTools", repo: "https://github.com/ManeFunction/ManeTools-Unity", group: groupMine},
	{id: pkgManeToolsUI, name: "ManeTools for UI", repo: "https://github.com/ManeFunction/ManeTools-UnityUI", deps: []string{pkgManeTools}, group: groupMine},
	{id: "com.manefunction.sound-maneger", name: "Sound Maneger", repo: "https://github.com/ManeFunction/sound-maneger", deps: []string{pkgManeTools}, group: groupMine},
	{id: "com.cysharp.unitask", name: "UniTask", repo: "https://github.com/Cysharp/UniTask", group: groupPicks},
	{id: "com.coffee.ui-particle", name: "Particle Effect For UGUI", repo: "https://github.com/mob-sakai/ParticleEffectForUGUI", group: groupPicks},
	{id: "com.coffee.softmask-for-ugui", name: "SoftMask For UGUI", repo: "https://github.com/mob-sakai/SoftMaskForUGUI", group: groupPicks},
	{id: "com.coffee.ui-effect", name: "UIEffect", repo: "https://github.com/mob-sakai/UIEffect", group: groupPicks},
}

// offeredPackages are the built-in packages of the groups config.yml shows,
// then those of openupm.packages, then the other OpenUPM packages of the
// project's manifest, by name. A configured package that is already in the
// list only pins its version.
func offeredPackages(o config.OpenUPM, in installedPackages) []upmPackage {
	var out []upmPackage
	for _, p := range builtinPackages {
		if (p.group == groupMine && o.ShowManePackages) || (p.group == groupPicks && o.ShowOftenUsed) {
			out = append(out, p)
		}
	}
	extra := o.Packages
	at := map[string]int{}
	for i, p := range out {
		at[p.id] = i
	}
	for _, e := range extra {
		id, ver := config.ParsePackage(e)
		if id == "" {
			continue
		}
		if i, ok := at[id]; ok {
			if ver != "" {
				out[i].version = ver
			}
			continue
		}
		at[id] = len(out)
		out = append(out, upmPackage{id: id, name: id, version: ver, group: groupConfig})
	}
	var others []string
	for id := range in.direct {
		if _, ok := at[id]; !ok && in.openupm[id] {
			others = append(others, id)
		}
	}
	sort.Strings(others)
	for _, id := range others {
		out = append(out, upmPackage{id: id, name: id, group: groupProject})
	}
	return out
}

// installedPackages is what a project has: the packages of its manifest,
// and every package Unity resolved, with those pulled in by others.
type installedPackages struct {
	direct map[string]string              // Packages/manifest.json, by name
	lock   map[string]unity.LockedPackage // Packages/packages-lock.json, by name
	// openupm are the packages of the manifest that come from the OpenUPM
	// registry.
	openupm map[string]bool
}

// readInstalled reads what the project at path has.
func readInstalled(path string) (installedPackages, error) {
	mf, err := unity.LoadManifest(path)
	if err != nil {
		return installedPackages{}, err
	}
	lock, err := unity.ReadPackagesLock(path)
	if err != nil {
		return installedPackages{}, err
	}
	in := installedPackages{direct: mf.Dependencies, lock: lock, openupm: map[string]bool{}}
	for id := range mf.Dependencies {
		lp := lock[id]
		fromLock := lp.Source == "registry" && strings.TrimRight(lp.URL, "/") == openupm.Registry
		if mf.FromRegistry(id, openupm.Registry) || fromLock {
			in.openupm[id] = true
		}
	}
	return in, nil
}

// dependency reports whether a package is there only because another one
// needs it, and with which version. Only what a package of the manifest
// still needs counts: openupm remove changes the manifest alone, so until
// Unity opens the project again the lock file keeps what was removed, and
// what only that needed.
func (in installedPackages) dependency(id string) (string, bool) {
	if _, ok := in.direct[id]; ok {
		return "", false
	}
	lp, ok := in.lock[id]
	if !ok || !in.needed(id) {
		return "", false
	}
	return lp.Version, true
}

// needed reports whether a package of the manifest needs id, directly or
// not, as the lock file says.
func (in installedPackages) needed(id string) bool {
	seen := map[string]bool{}
	var todo []string
	for d := range in.direct {
		seen[d] = true
		todo = append(todo, d)
	}
	for len(todo) > 0 {
		cur := todo[0]
		todo = todo[1:]
		for d := range in.lock[cur].Dependencies {
			if d == id {
				return true
			}
			if !seen[d] {
				seen[d] = true
				todo = append(todo, d)
			}
		}
	}
	return false
}

func (in installedPackages) has(id string) bool {
	_, direct := in.direct[id]
	_, dep := in.dependency(id)
	return direct || dep
}

// packageLookupTimeout bounds asking the registry about a package typed in.
const packageLookupTimeout = 15 * time.Second

// packagesPopup is the OpenUPM packages popup: a multi menu showing a
// pkgSelection, with a field under it to look up a package of the registry.
// space ticks, o opens a package's page, enter applies and esc closes, asking
// first when changes are pending.
type packagesPopup struct {
	*menuPopup
	sel *pkgSelection
	// apply gets what to add (with pinned versions) and what to remove.
	apply func(m *Model, add, remove []string) tea.Cmd
	// confirm asks before applying the changes.
	confirm bool
	// task, when set, is the change the popup shows, under way; ended runs
	// once it ends.
	task  *task
	ended func(m *Model)
}

// packagesPicker is the popup. in is what the project already has.
func (m *Model) packagesPicker(title string, in installedPackages, apply func(m *Model, add, remove []string) tea.Cmd) *packagesPopup {
	p := &packagesPopup{sel: newPkgSelection(m.cfg.OpenUPM, in), apply: apply}
	p.menuPopup = newMenu(title, p.sel.rows())
	p.multi = true
	p.wanted = 64
	p.hints = []hintItem{{"Toggle", "<space>"}, {"GitHub", "o"}, {"Add", "<tab>"}, {"Apply", "<enter>"}, {"Cancel", "<esc>"}}
	p.entry = &menuEntry{
		label: "Add: ", placeholder: "type a package name, such as com.example.package@1.2.0",
		in:     newInput(""),
		hints:  []hintItem{{"Look up", "<enter>"}, {"Back to the list", "<tab>"}, {"Clear", "<esc>"}},
		submit: p.lookUp,
	}
	return p
}

// changing makes the popup show the change of task t, under way, and run
// ended once it ends. It cannot be edited meanwhile.
func (p *packagesPopup) changing(t *task, ended func(m *Model)) {
	p.task, p.ended = t, ended
	p.sel.showChange(t.pkgs)
	p.entry, p.confirm = nil, false
	p.hints = []hintItem{{"GitHub", "o"}, {"Close", "<esc>"}}
	p.refresh()
}

// refresh shows the selection as it is now.
func (p *packagesPopup) refresh() { p.list.SetItems(p.sel.rows()) }

func (p *packagesPopup) update(m *Model, msg tea.Msg) (func(*Model) tea.Cmd, bool) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok || (p.entry != nil && p.entry.busy != "") {
		return p.menuPopup.update(m, msg)
	}
	k := key.String()
	if p.entry != nil && p.entry.focused {
		// keys type into the field; enter or esc in an empty one act on the
		// popup, as they do in the list
		if (k != "enter" && k != "esc") || strings.TrimSpace(p.entry.in.String()) != "" {
			return p.menuPopup.update(m, msg)
		}
	}
	switch k {
	case "space":
		if cur, ok := p.list.Selected(); ok && !cur.heading {
			if why := p.sel.lockedWhy(cur.id); why != "" {
				m.toastf(toastWarn, "%s", why)
			} else {
				p.sel.toggle(cur.id, !cur.checked)
				p.refresh()
			}
		}
		return nil, false
	case "o":
		if cur, ok := p.list.Selected(); ok && !cur.heading {
			pkg, _ := p.sel.find(cur.id)
			return func(m *Model) tea.Cmd { return m.openPackagePage(pkg) }, false
		}
		return nil, false
	case "enter":
		if p.task != nil || p.apply == nil {
			return nil, true
		}
		if what := p.sel.pending(); p.confirm && what != "" {
			return p.ask("Apply changes", what, false), false
		}
		return p.applyNow, true
	case "esc", "q":
		if what := p.sel.pending(); p.task == nil && what != "" {
			return p.ask("Unapplied changes", what, true), false
		}
		return nil, true
	}
	return p.menuPopup.update(m, msg)
}

// applyNow applies the selection; the popup is closed by then.
func (p *packagesPopup) applyNow(m *Model) tea.Cmd {
	if p.apply == nil {
		return nil
	}
	add, remove := p.sel.changes()
	return p.apply(m, add, remove)
}

// ask asks whether to apply the pending changes, listed in what; back
// returns to the popup, which stays open meanwhile. With discard, it offers
// to close the popup without applying them too.
func (p *packagesPopup) ask(title, what string, discard bool) func(*Model) tea.Cmd {
	return func(m *Model) tea.Cmd {
		c := &confirmPopup{
			title: title, yes: "Apply", no: "Back",
			message: what + "\n\nApply the changes?",
			onYes: func(m *Model) tea.Cmd {
				m.pop() // the popup
				return p.applyNow(m)
			},
		}
		if discard {
			c.message = what + "\n\nApply the changes, or discard them?"
			c.extra = []confirmKey{{key: "d", label: "Discard", run: func(m *Model) tea.Cmd {
				m.pop() // the popup
				return nil
			}}}
		}
		m.push(c)
		return nil
	}
}

// taskEnded shows the packages afresh once the change the popup shows ends.
func (p *packagesPopup) taskEnded(m *Model, t *task) {
	if p.task != nil && t == p.task && p.ended != nil {
		p.ended(m)
	}
}

// lookUp is the field's enter: a package of the list is ticked, another is
// looked up in the registry and, found, joins the list, ticked.
func (p *packagesPopup) lookUp(m *Model, text string) tea.Cmd {
	e := p.entry
	if cut := trimAddCommand(text); cut != text {
		text = cut
		e.in.Set(text) // the field shows what is looked up
	}
	if !config.ValidPackage(text) {
		m.toastf(toastWarn, "%q is not a package name, optionally with @version", text)
		return nil
	}
	id, ver := config.ParsePackage(text)
	if pkg, ok := p.sel.find(id); ok {
		p.sel.pin(id, ver)
		p.sel.tick(id)
		p.refresh()
		e.in.Set("")
		m.toastf(toastInfo, "%s is already in the list: ticked", pkg.name)
		return nil
	}
	e.busy = "Looking up " + id + " in the OpenUPM registry…"
	h := m.host
	lookup := func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), packageLookupTimeout)
		defer cancel()
		info, err := h.LookupPackage(ctx, id)
		return thenMsg{run: func(m *Model) tea.Cmd {
			e.busy = ""
			switch {
			case errors.Is(err, openupm.ErrNoPackage):
				m.toastf(toastWarn, "%s is not in the OpenUPM registry", id)
				return nil
			case err != nil:
				m.toastf(toastError, "Could not look up %s: %v", id, err)
				return nil
			case ver != "" && !info.Versions[ver]:
				m.toastf(toastWarn, "%s has no version %s (the newest is %s)", id, ver, info.Latest)
				return nil
			}
			name := info.DisplayName
			if name == "" {
				name = id
			}
			p.sel.add(upmPackage{id: id, name: name, version: ver, repo: info.Repo})
			p.refresh()
			e.in.Set("")
			m.toastf(toastOK, "%s is in the list: it is added when you apply", name)
			return nil
		}}
	}
	return tea.Batch(m.startSpinner(), lookup)
}

// trimAddCommand turns a command copied from the OpenUPM site, such as
// "openupm add com.example.package", into the package it adds. Other text is
// returned as it is.
func trimAddCommand(text string) string {
	f := strings.Fields(text)
	if len(f) > 0 && f[0] == "npx" {
		f = f[1:]
	}
	if len(f) < 3 || (f[0] != "openupm" && f[0] != "openupm-cli") || f[1] != "add" {
		return text
	}
	for _, w := range f[2:] {
		if !strings.HasPrefix(w, "-") {
			return w
		}
	}
	return text
}

// openPackagePage opens a package's source repository in the browser. One
// that is not built in is looked up in the OpenUPM registry, and without a
// repository there, its OpenUPM page opens instead.
func (m *Model) openPackagePage(p upmPackage) tea.Cmd {
	if p.repo != "" {
		if err := m.host.OpenURL(p.repo); err != nil {
			m.toastf(toastError, "Could not open the browser: %v", err)
		}
		return nil
	}
	h := m.host
	m.toastf(toastInfo, "Looking up %s…", p.id)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		u, err := h.PackageRepo(ctx, p.id)
		if err != nil || u == "" {
			u = "https://openupm.com/packages/" + p.id + "/"
		}
		if err := h.OpenURL(u); err != nil {
			return errorMsg{what: "Opening the browser", err: err}
		}
		return nil
	}
}

// projectPackages opens the popup for a project.
func (m *Model) projectPackages(r projectRow) tea.Cmd {
	if r.Missing {
		m.toastf(toastError, "The folder of %s is gone: %s", r.name(), displayPath(r.Path))
		return nil
	}
	exe := m.openupm.path
	if exe == "" {
		m.toastf(toastWarn, "Install the OpenUPM CLI first (Options, Tools)")
		return nil
	}
	in, err := readInstalled(r.Path)
	if err != nil {
		m.showError("Reading the packages of "+r.name(), err)
		return nil
	}
	return m.pushProjectPackages(r, exe, in)
}

func (m *Model) pushProjectPackages(r projectRow, exe string, in installedPackages) tea.Cmd {
	m.push(m.projectPackagesMenu(r, exe, in))
	return nil
}

// projectPackagesMenu is the popup of a project's packages. While a change
// to them is queued or runs, it shows that change and cannot be edited, and
// once the change ends it shows the packages afresh.
func (m *Model) projectPackagesMenu(r projectRow, exe string, in installedPackages) *packagesPopup {
	var p *packagesPopup
	p = m.packagesPicker("OpenUPM packages for "+r.name(), in, func(m *Model, add, remove []string) tea.Cmd {
		if len(add) == 0 && len(remove) == 0 {
			return nil
		}
		if other := m.taskOn(workProject(r.Path)); other != nil {
			if other.status != taskDone {
				// the project takes one task at a time: keep the selection
				m.toastf(toastInfo, "Wait for %q to finish, then apply", other.title)
				m.push(p)
				return nil
			}
			// done, and what it did is what the popup was read from
			m.removeTask(other)
			m.relayout()
		}
		return m.changePackages(r, exe, add, remove)
	})
	p.confirm = true // the project changes at once: ask first
	t := m.packagesTask(r.Path)
	if t == nil {
		return p
	}
	p.changing(t, func(m *Model) {
		in, err := readInstalled(r.Path)
		if err != nil {
			// the locked view would stay: close it and say why
			m.popups = slices.DeleteFunc(m.popups, func(x popup) bool { return x == popup(p) })
			m.showError("Reading the packages of "+r.name(), err)
			return
		}
		fresh := m.projectPackagesMenu(r, exe, in)
		if cur, ok := p.list.Selected(); ok {
			fresh.list.SelectKey(cur.id)
		}
		for i, x := range m.popups {
			if x == popup(p) {
				m.popups[i] = fresh
			}
		}
	})
	return p
}

// pkgChange is what a task changing a project's packages adds and removes,
// by package id.
type pkgChange struct{ add, remove []string }

// packagesTask is the queued or running task changing a project's packages.
func (m *Model) packagesTask(path string) *task {
	t := m.taskOn(workProject(path))
	if t == nil || t.pkgs == nil || t.status == taskDone {
		return nil
	}
	return t
}

// refIDs are the package ids of refs such as "com.example.package@1.2.0".
func refIDs(refs []string) []string {
	out := make([]string, len(refs))
	for i, ref := range refs {
		out[i], _ = config.ParsePackage(ref)
	}
	return out
}

// changePackages removes, then adds, packages of a project, as a task.
func (m *Model) changePackages(r projectRow, exe string, add, remove []string) tea.Cmd {
	h := m.host
	var parts []string
	if len(add) > 0 {
		parts = append(parts, "add "+strings.Join(add, ", "))
	}
	if len(remove) > 0 {
		parts = append(parts, "remove "+strings.Join(remove, ", "))
	}
	what := strings.Join(parts, "; ")
	return m.enqueue(&task{
		title:    "Packages of " + r.name() + ": " + what,
		label:    r.name() + ": " + what,
		works:    []string{workProject(r.Path)},
		removing: len(add) == 0,
		pkgs:     &pkgChange{add: refIDs(add), remove: remove},
		msg:      "OpenUPM is changing the packages",
		do: func(ctx context.Context) error {
			if len(remove) > 0 {
				if err := h.RemovePackages(ctx, exe, r.Path, remove); err != nil {
					return err
				}
			}
			if len(add) > 0 {
				return h.AddPackages(ctx, exe, r.Path, add)
			}
			return nil
		},
		after: func(m *Model, err error) tea.Cmd {
			if err == nil {
				m.toastf(toastOK, "Packages of %s: %s", r.name(), what)
			}
			return nil
		},
	})
}
