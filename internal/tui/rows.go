package tui

import (
	"path/filepath"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/ManeFunction/lazyunity/internal/state"
	"github.com/ManeFunction/lazyunity/internal/unity"
	"github.com/ManeFunction/lazyunity/internal/unitycli"
)

// ---- projects --------------------------------------------------------------

// projectRow is a project as the list shows it.
type projectRow struct {
	unitycli.Project
	// Missing is set when the project's folder is gone.
	Missing bool
	// Pending is the version or platform chosen but not applied yet.
	Pending state.Pending
}

func (r projectRow) name() string {
	if r.Title != "" {
		return r.Title
	}
	return filepath.Base(r.Path)
}

// effVersion is the Editor version the project opens with.
func (r projectRow) effVersion() string {
	if r.Pending.Version != "" {
		return r.Pending.Version
	}
	return r.Version
}

// effTarget is the build target the project is in, or will be switched to.
func (r projectRow) effTarget() string {
	if r.Pending.BuildTarget != "" {
		return r.Pending.BuildTarget
	}
	return r.BuildTarget
}

func (r projectRow) versionChanged() bool {
	return r.Pending.Version != "" && r.Pending.Version != r.Version
}

func (r projectRow) targetChanged() bool {
	return r.Pending.BuildTarget != "" && r.Pending.BuildTarget != r.BuildTarget
}

// sortProjects orders the list: pinned first, then by the chosen order.
func sortProjects(rows []projectRow, order string) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.IsFavorite != b.IsFavorite {
			return a.IsFavorite
		}
		switch order {
		case state.SortName:
			return strings.ToLower(a.name()) < strings.ToLower(b.name())
		case state.SortVersion:
			if c := unity.CompareStrings(a.effVersion(), b.effVersion()); c != 0 {
				return c > 0
			}
			return strings.ToLower(a.name()) < strings.ToLower(b.name())
		}
		return a.LastModified > b.LastModified
	})
}

// projectCols are the column widths of the project list.
type projectCols struct{ opened, version, platform int }

// measureProjects sizes the columns to the widest cell.
func (m *Model) measureProjects(rows []projectRow) projectCols {
	var opened, version, platform []string
	for _, r := range rows {
		opened = append(opened, m.openedText(r))
		version = append(version, versionCell(r))
		platform = append(platform, platformCell(r))
	}
	return projectCols{
		opened:   maxWidth(opened, 9),
		version:  maxWidth(version, 26),
		platform: maxWidth(platform, 18),
	}
}

func (m *Model) openedText(r projectRow) string {
	if r.Missing {
		return "✗ missing"
	}
	return relTime(m.now(), r.LastOpened())
}

func versionCell(r projectRow) string {
	if r.versionChanged() {
		return r.Version + "→" + r.Pending.Version
	}
	return r.Version
}

func platformCell(r projectRow) string {
	cur := unity.PlatformLabel(r.BuildTarget)
	if r.targetChanged() {
		return cur + "→" + unity.PlatformLabel(r.Pending.BuildTarget)
	}
	return cur
}

// drawProject draws one row of the project list.
func (m *Model) drawProject(r projectRow, w int, base lipgloss.Style, cols projectCols) string {
	th := m.th
	// drop columns, least important first, until the name has room
	const minName = 10
	showPlatform, showOpened := true, true
	need := func() int {
		n := 2 + cols.version + 1 + 1 // +1: a space at the end of the row
		if showOpened {
			n += cols.opened + 1
		}
		if showPlatform {
			n += cols.platform + 1
		}
		return n
	}
	if w-need() < minName {
		showPlatform = false
	}
	if w-need() < minName {
		showOpened = false
	}
	nameW := max(w-need(), 1)

	row := newRow(base)
	if r.IsFavorite {
		row.text("♥ ", th.Pinned)
	} else {
		row.gap(2)
	}
	nameStyle := th.Text
	if r.Missing {
		nameStyle = th.Dim
	}
	row.add(r.name(), nameStyle, nameW).gap(1)

	if showOpened {
		st := th.Dim
		if r.Missing {
			st = th.Missing
		}
		row.add(m.openedText(r), st, cols.opened).gap(1)
	}

	verStyle := th.Text
	switch {
	case r.versionChanged():
		verStyle = th.Pending
	case !m.editorInstalled(r.effVersion()):
		verStyle = th.Missing
	}
	row.add(versionCell(r), verStyle, cols.version)

	if showPlatform {
		platStyle := th.Text
		if r.targetChanged() {
			platStyle = th.Pending
		}
		row.gap(1).add(platformCell(r), platStyle, cols.platform)
	}
	return row.done(w)
}

// ---- editors ---------------------------------------------------------------

// editorRow is an installed Editor as the list shows it.
type editorRow struct {
	Version   string
	Arch      string
	Location  string // the executable
	Dir       string // the version folder, "" if unknown
	Default   bool
	LTS       bool
	Platforms []unity.Platform
	// Update is the newest patch of the Editor's release line, when a newer
	// one is out and not installed.
	Update string
}

func (r editorRow) key() string { return r.Location }

// updateLabel is how the list tells that a newer patch is out.
func (r editorRow) updateLabel() string {
	if r.Update == "" {
		return ""
	}
	return "· update " + r.Update + " available ·"
}

func (r editorRow) platformLabels() string {
	var out []string
	for _, p := range r.Platforms {
		out = append(out, p.Label)
	}
	return strings.Join(out, ", ")
}

type editorCols struct{ version, arch, update int }

func measureEditors(rows []editorRow) editorCols {
	var v, a, u []string
	for _, r := range rows {
		v = append(v, r.Version)
		a = append(a, r.Arch)
		u = append(u, r.updateLabel())
	}
	return editorCols{version: maxWidth(v, 16), arch: maxWidth(a, 8), update: maxWidth(u, 36)}
}

func (m *Model) drawEditor(r editorRow, w int, base lipgloss.Style, cols editorCols) string {
	th := m.th
	row := newRow(base)
	if r.Default {
		row.text("★ ", th.Pinned)
	} else {
		row.gap(2)
	}
	row.add(r.Version, th.Text, cols.version).gap(1)
	if r.LTS {
		row.add("LTS", th.Success, 3)
	} else {
		row.gap(3)
	}
	row.gap(1).add(r.Arch, th.Dim, cols.arch).gap(1)
	if cols.update > 0 {
		row.add(r.updateLabel(), th.Text, cols.update).gap(1)
	}
	rest := w - row.used
	if rest > 0 {
		row.add(r.platformLabels(), th.Dim, rest)
	}
	return row.done(w)
}

// ---- modules ---------------------------------------------------------------

func (m *Model) drawModule(mod unitycli.Module, w int, base lipgloss.Style, cols moduleCols) string {
	th := m.th
	row := newRow(base)
	// A finished task lingers in the list after the modules reload, so the
	// icon follows what the task does, not only whether there is one.
	t := m.moduleTask(mod)
	mark := tickOff
	switch {
	case t != nil && t.removing && mod.IsInstalled:
		mark = tickRemove // being removed
	case t != nil && !t.removing && !mod.IsInstalled:
		mark = tickAdd // being installed
	case mod.IsInstalled:
		mark = tickHave
	}
	st, ok := mark.coloured(th)
	if !ok {
		st = th.Dim
	}
	row.text(mark.glyph(), st)
	nameW := max(w-4-cols.category-cols.size-2, 8)
	row.add(mod.Name, th.Text, nameW).gap(1)
	row.add(mod.Category, th.Dim, cols.category).gap(1)
	size := ""
	if !mod.IsInstalled && mod.DownloadBytes > 0 {
		size = humanBytes(mod.DownloadBytes)
	} else if mod.InstalledBytes > 0 {
		size = humanBytes(mod.InstalledBytes)
	}
	row.add(padLeft(size, cols.size), th.Dim, cols.size)
	return row.done(w)
}

// moduleTask returns the task installing or removing a module of the Editor
// drilled into, or nil.
func (m *Model) moduleTask(mod unitycli.Module) *task {
	_, e, ok := m.modulesTab()
	if !ok {
		return nil
	}
	return m.taskOn(workModule(e.Version, mod.ID))
}

type moduleCols struct{ category, size int }

func measureModules(mods []unitycli.Module) moduleCols {
	var c, s []string
	for _, m := range mods {
		c = append(c, m.Category)
		s = append(s, humanBytes(max(m.DownloadBytes, m.InstalledBytes)))
	}
	return moduleCols{category: maxWidth(c, 16), size: maxWidth(s, 9)}
}

// sortModules puts platforms first, then the rest by name.
func sortModules(mods []unitycli.Module) {
	rank := func(m unitycli.Module) int {
		if m.Category == "Platforms" {
			return 0
		}
		return 1
	}
	sort.SliceStable(mods, func(i, j int) bool {
		if rank(mods[i]) != rank(mods[j]) {
			return rank(mods[i]) < rank(mods[j])
		}
		return strings.ToLower(mods[i].Name) < strings.ToLower(mods[j].Name)
	})
}

// ---- tools -----------------------------------------------------------------

// displayPath shortens the home folder to ~.
func displayPath(p string) string {
	if home := homeDir(); home != "" && (p == home || strings.HasPrefix(p, home+string(filepath.Separator))) {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}

// tone is how a tool's status is coloured.
type tone int

const (
	tonePlain tone = iota
	toneGood       // green: ready, signed in
	toneWarn       // yellow: something to do
	toneBad        // red: must be fixed
)

// toolRow is a line of the Tools tab.
type toolRow struct {
	id     string
	label  string
	status string
	tone   tone
	// run is what enter does on the row.
	run func(m *Model) tea.Cmd
	// spacer draws as a faint dashed rule that groups the rows; the cursor
	// does not rest on it.
	spacer bool
}

// spacerRule is the pattern a spacer row repeats: light dashes with gaps.
const spacerRule = "╌ "

func (m *Model) drawTool(r toolRow, w int, base lipgloss.Style) string {
	if r.spacer {
		row := newRow(base).gap(1)
		n := max(w-2, 0)
		dashes := strings.TrimRight(strings.Repeat(spacerRule, (n+1)/2), " ")
		row.add(dashes, m.th.InactiveBorder.Faint(true), n)
		return row.gap(1).done(w)
	}
	th := m.th
	row := newRow(base)
	labelW := 24
	row.add(r.label, th.Text, labelW).gap(1)
	st := th.Dim
	switch r.tone {
	case toneGood:
		st = th.Success
	case toneWarn:
		st = th.Warning
	case toneBad:
		st = th.Missing
	}
	row.add(r.status, st, max(w-labelW-1, 1))
	return row.done(w)
}
