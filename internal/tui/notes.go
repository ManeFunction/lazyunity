package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ManeFunction/lazyunity/internal/releasenotes"
	"github.com/ManeFunction/lazyunity/internal/unity"
)

// notesTimeout bounds reading release notes: a release line can take a few
// dozen files.
const notesTimeout = 90 * time.Second

// notesWidth is the width the release notes popup asks for.
const notesWidth = 110

// releaseNotesURL is the page of a release's notes.
func releaseNotesURL(version string) string {
	return "https://unity.com/releases/editor/whats-new/" + version
}

// notesPopup opens a popup that loads release notes. o in it opens the
// release page of page in the browser; / searches the notes.
func (m *Model) notesPopup(title, page string) *infoPopup {
	p := &infoPopup{
		title:  title,
		wanted: notesWidth,
		lines:  []string{m.th.Dim.Render("Loading the release notes…")},
		hint:   "Filter: / · Release page: o",
		search: true,
		keys: map[string]func(m *Model) tea.Cmd{
			"o": func(m *Model) tea.Cmd { return m.openURL(releaseNotesURL(page)) },
		},
	}
	m.push(p)
	return p
}

// loadNotes reads notes in the background and shows them in p: nodes lays
// out what read returned.
func loadNotes[T any](m *Model, p *infoPopup, read func(ctx context.Context, h host) (T, error), nodes func(T) ([]noteNode, string)) tea.Cmd {
	h := m.host
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), notesTimeout)
		defer cancel()
		v, err := read(ctx, h)
		return thenMsg{run: func(m *Model) tea.Cmd {
			if err != nil {
				p.notesFailed(m, err)
				return nil
			}
			list, empty := nodes(v)
			if empty != "" {
				p.setLines(wrapText(empty+" Press o to open the release page.", 70))
				return nil
			}
			p.setRender(func(m *Model, w int, q string) []string { return m.drawNodes(list, w, q) })
			return nil
		}}
	}
}

// showReleaseNotes shows the notes of one Editor version.
func (m *Model) showReleaseNotes(version string) tea.Cmd {
	p := m.notesPopup("Release notes · "+version, version)
	return loadNotes(m, p,
		func(ctx context.Context, h host) (releasenotes.Notes, error) { return h.ReleaseNotes(ctx, version) },
		func(n releasenotes.Notes) ([]noteNode, string) {
			return notesNodes([]releasenotes.Notes{n}, false), ""
		})
}

// showChanges shows what changed from an installed Editor to a newer patch:
// the notes of every release in between, newest first, each under its version.
func (m *Model) showChanges(from, to string) tea.Cmd {
	p := m.notesPopup("Changes · "+from+" → "+to, to)
	return loadNotes(m, p,
		func(ctx context.Context, h host) ([]releasenotes.Notes, error) {
			return h.ReleaseNotesBetween(ctx, from, to)
		},
		func(list []releasenotes.Notes) ([]noteNode, string) {
			if len(list) == 0 {
				return nil, "No release notes were found between " + from + " and " + to + "."
			}
			return notesNodes(list, true), ""
		})
}

// showLineChanges shows every change of a release's line up to it, compiled:
// the line's .0f1 and every patch after it, each change once, under its kind.
func (m *Model) showLineChanges(version string) tea.Cmd {
	p := m.notesPopup("All changes up to "+version, version)
	return loadNotes(m, p,
		func(ctx context.Context, h host) ([]releasenotes.Notes, error) { return h.ReleaseLine(ctx, version) },
		func(list []releasenotes.Notes) ([]noteNode, string) {
			c := releasenotes.Compile(list)
			if len(c.Read) == 0 {
				return nil, "No release notes were found for " + version + "."
			}
			return compiledNodes(c, list, c.Base), ""
		})
}

// showCompiledChanges shows what changed from an installed Editor to a newer
// patch, compiled: every release in between read as one list, each change
// once, under its kind, tagged with the release that brought it.
func (m *Model) showCompiledChanges(from, to string) tea.Cmd {
	p := m.notesPopup("All changes · "+from+" → "+to, to)
	return loadNotes(m, p,
		func(ctx context.Context, h host) ([]releasenotes.Notes, error) {
			return h.ReleaseNotesBetween(ctx, from, to)
		},
		func(list []releasenotes.Notes) ([]noteNode, string) {
			list = slices.Clone(list)
			slices.Reverse(list) // Between is newest first; Compile wants oldest first
			c := releasenotes.Compile(list)
			if len(c.Read) == 0 {
				return nil, "No release notes were found between " + from + " and " + to + "."
			}
			return compiledNodes(c, list, ""), ""
		})
}

// patchesBetween is how many patch numbers lie after from, up to to, or 0
// when they are not versions of the same release line.
func patchesBetween(from, to string) int {
	vf, ok1 := unity.ParseVersion(from)
	vt, ok2 := unity.ParseVersion(to)
	if !ok1 || !ok2 || vf.Line() != vt.Line() {
		return 0
	}
	return max(vt.Patch-vf.Patch, 0)
}

// setLines replaces the popup's text.
func (p *infoPopup) setLines(lines []string) {
	p.lines, p.render, p.wrapped, p.offset = lines, nil, nil, 0
}

func (p *infoPopup) notesFailed(m *Model, err error) {
	p.setLines(append([]string{m.th.Missing.Render("Could not load the release notes:")},
		append(wrapText(err.Error(), 70), "", "Press o to open the release page in the browser.")...))
}

// ---- what the popup shows -------------------------------------------------------

type nodeKind int

const (
	nodeVersion nodeKind = iota // a version's header line
	nodeHeading                 // a section title
	nodeEntry                   // a change or a known issue
	nodeNote                    // a line about the notes, such as an error
)

// noteNode is a piece of what the notes popup shows.
type noteNode struct {
	kind  nodeKind
	level int    // a heading's depth
	text  string // a header's, heading's or note's text
	entry releasenotes.Entry
	tag   string // drawn dim after the entry: the release that brought it
	error bool   // a note that is an error
}

// rank orders nodes by how much they hold: a heading holds what follows it, up
// to a node of the same rank or lower.
func (n noteNode) rank() int {
	switch n.kind {
	case nodeVersion:
		return 0
	case nodeHeading:
		return n.level
	}
	return 99
}

// notesNodes lays out release notes as they are. With headers, each version
// opens with a line of its own, and only the newest keeps its Known Issues:
// those of the releases before it are fixed or carried over.
func notesNodes(list []releasenotes.Notes, headers bool) []noteNode {
	var out []noteNode
	for i, n := range list {
		if headers {
			out = append(out, noteNode{kind: nodeVersion, text: n.Version})
		}
		if n.Err != nil {
			out = append(out, noteNode{kind: nodeNote, text: "Could not load: " + n.Err.Error(), error: true})
			continue
		}
		var cur *noteNode
		flush := func() {
			if cur != nil {
				out = append(out, *cur)
				cur = nil
			}
		}
		skip := 0 // the level of the heading whose section is left out, 0 for none
		for _, b := range n.Blocks {
			if b.Kind == releasenotes.Heading {
				flush()
				if skip > 0 && b.Level > skip {
					continue
				}
				skip = 0
				if headers && (i > 0 && b.IsKnownIssues() || b.Level <= 3 && strings.EqualFold(b.Text, n.Version+" Release Notes")) {
					if b.IsKnownIssues() {
						skip = b.Level
					}
					continue
				}
				out = append(out, noteNode{kind: nodeHeading, level: b.Level, text: b.Text})
				continue
			}
			if skip > 0 {
				continue
			}
			if b.Level == 0 || cur == nil {
				flush()
				cur = &noteNode{kind: nodeEntry}
			}
			cur.entry.Blocks = append(cur.entry.Blocks, b)
		}
		flush()
	}
	return out
}

// compiledNodes lays out compiled release notes: what was read, the Known
// Issues of the newest release, then each kind of change. A change, or a
// package change, is tagged with the release that brought it, unless that is
// untagged: the line's .0f1 when a whole line is compiled, "" to tag them all.
func compiledNodes(c releasenotes.Compiled, list []releasenotes.Notes, untagged string) []noteNode {
	var head string
	switch {
	case untagged == "":
		head = fmt.Sprintf("Compiled from %s, %s to %s. Each change is tagged with the release that brought it.",
			plural(len(c.Read), "release"), c.Base, c.Version)
	case len(c.Read) > 1:
		head = fmt.Sprintf("Compiled from %s and %s after it, up to %s. What a later release brought is tagged with it.",
			c.Base, plural(len(c.Read)-1, "release"), c.Version)
	default:
		head = "Compiled from " + c.Base + ". What a later release brought is tagged with it."
	}
	out := []noteNode{{kind: nodeNote, text: head}}
	for _, n := range list {
		if n.Err != nil {
			out = append(out, noteNode{kind: nodeNote, text: "Could not load " + n.Version + ": " + n.Err.Error(), error: true})
		}
	}
	if len(c.Known) > 0 {
		out = append(out, noteNode{kind: nodeHeading, level: 3, text: "Known Issues in " + c.Version})
		for _, e := range c.Known {
			out = append(out, noteNode{kind: nodeEntry, entry: e})
		}
	}
	for _, s := range c.Sections {
		out = append(out, noteNode{kind: nodeHeading, level: 3, text: s.Title})
		for _, e := range s.Entries {
			n := noteNode{kind: nodeEntry, entry: e}
			if e.Version != untagged {
				n.tag = e.Version
			}
			out = append(out, n)
		}
	}
	return out
}

// drawNodes lays nodes out in w cells. With a search, only the entries that
// match are shown, under their headings, the matches marked.
func (m *Model) drawNodes(nodes []noteNode, w int, query string) []string {
	th := m.th
	keep := make([]bool, len(nodes))
	q := strings.ToLower(query)
	matches := 0
	for i, n := range nodes {
		switch {
		case n.kind == nodeEntry:
			keep[i] = q == "" || strings.Contains(strings.ToLower(n.entry.Text()+" "+n.tag), q)
			if keep[i] {
				matches++
			}
		case n.kind == nodeNote:
			keep[i] = q == ""
		}
	}
	// A heading is kept when something it holds is.
	for i, n := range nodes {
		if n.kind != nodeVersion && n.kind != nodeHeading {
			continue
		}
		keep[i] = q == ""
		for j := i + 1; j < len(nodes) && !keep[i] && nodes[j].rank() > n.rank(); j++ {
			keep[i] = nodes[j].kind == nodeEntry && keep[j]
		}
	}
	if q != "" && matches == 0 {
		return []string{th.Dim.Render("Nothing matches “" + query + "”.")}
	}

	var out []string
	if q != "" {
		found := fmt.Sprintf("%d entries match", matches)
		if matches == 1 {
			found = "1 entry matches"
		}
		out = append(out, th.Dim.Render(found+" “"+query+"”. Esc shows everything."), "")
	}
	blank := func() {
		if len(out) > 0 && out[len(out)-1] != "" {
			out = append(out, "")
		}
	}
	for i, n := range nodes {
		if !keep[i] {
			continue
		}
		switch n.kind {
		case nodeVersion:
			blank()
			label := " " + n.text + " "
			out = append(out, th.Key.Render("──")+th.Bold.Render(label)+th.Key.Render(strings.Repeat("─", max(w-2-width(label), 0))))
		case nodeHeading:
			blank()
			st := th.Bold
			if n.level <= 3 {
				st = th.Bold.Underline(true)
			}
			for _, l := range wrapLine(n.text, w) {
				out = append(out, st.Render(l))
			}
		case nodeNote:
			st := th.Dim
			if n.error {
				st = th.Missing
			}
			for _, l := range wrapLine(n.text, w) {
				out = append(out, st.Render(l))
			}
		case nodeEntry:
			out = append(out, m.drawEntry(n, w, query)...)
		}
	}
	return out
}

// drawEntry lays out an entry's blocks, its tag after the last.
func (m *Model) drawEntry(n noteNode, w int, query string) []string {
	var lines []string
	for i, b := range n.entry.Blocks {
		tag := ""
		if i == len(n.entry.Blocks)-1 {
			tag = n.tag
		}
		lines = append(lines, m.drawNoteBlock(b, w, query, tag)...)
	}
	return lines
}

// drawNoteBlock lays out an item or a paragraph, with a hanging indent. An
// item's area, as "Editor:" in "Editor: Fixed ...", or a package's name, is
// coloured. Matches of query are marked; tag goes at the end, dim.
func (m *Model) drawNoteBlock(b releasenotes.Block, w int, query, tag string) []string {
	th := m.th
	indent := 2 * b.Level
	lead := ""
	if b.Kind == releasenotes.Item {
		lead = "• "
		if b.Level > 0 {
			lead = "◦ "
		}
	} else if b.Level > 0 {
		indent += 2 // under the item's text
	}
	pad := strings.Repeat(" ", indent+width(lead))
	text := b.Text
	if tag != "" {
		text += " · " + tag
	}
	plain := wrapLine(text, max(w-len(pad), 10))
	lines := make([]string, len(plain))
	// The tag is at the end of the text: what wraps onto the last lines from
	// its start is drawn dim.
	tagFrom := len(text) - len(tag) - len(" · ")
	pos := 0 // where the line starts in text, give or take the spaces wrapping ate
	for i, l := range plain {
		start := strings.Index(text[pos:], l)
		if start >= 0 {
			start += pos
			pos = start + len(l)
		}
		body, dim := l, ""
		if tag != "" && start >= 0 && start+len(l) > tagFrom {
			cut := max(tagFrom-start, 0)
			body, dim = l[:cut], l[cut:]
		}
		s := ""
		if i == 0 {
			if area, rest, ok := strings.Cut(body, ": "); ok && b.Kind == releasenotes.Item && b.Level == 0 && (len(area) <= 40 || !strings.Contains(area, " ")) {
				s = mark(area+":", th.Key, th, query) + " " + mark(rest, lipgloss.Style{}, th, query)
			} else {
				s = mark(body, lipgloss.Style{}, th, query)
			}
			s = strings.Repeat(" ", indent) + th.Dim.Render(lead) + s
		} else {
			s = pad + mark(body, lipgloss.Style{}, th, query)
		}
		lines[i] = s + th.Dim.Render(dim)
	}
	return lines
}

// mark draws s in st, with the matches of query marked as a selected line is.
func mark(s string, st lipgloss.Style, th *Theme, query string) string {
	lower := strings.ToLower(s)
	q := strings.ToLower(query)
	if q == "" || len(lower) != len(s) {
		return st.Render(s)
	}
	var b strings.Builder
	for {
		i := strings.Index(lower, q)
		if i < 0 {
			b.WriteString(st.Render(s))
			return b.String()
		}
		if i > 0 {
			b.WriteString(st.Render(s[:i]))
		}
		b.WriteString(th.Selected.Render(s[i : i+len(q)]))
		s, lower = s[i+len(q):], lower[i+len(q):]
	}
}

// wrapLine wraps plain text to w cells at spaces, splitting a word only when
// it is longer than a line. It never breaks at hyphens, as ansi.Wrap does,
// which would split issue IDs such as UUM-121294 and package names.
func wrapLine(s string, w int) []string {
	w = max(w, 1)
	var lines []string
	cur := ""
	for _, word := range strings.Fields(s) {
		switch {
		case cur != "" && width(cur)+1+width(word) <= w:
			cur += " " + word
			continue
		case cur != "":
			lines = append(lines, cur)
		}
		cur = word
		for width(cur) > w {
			head := ansi.Truncate(cur, w, "")
			lines = append(lines, head)
			cur = cur[len(head):]
		}
	}
	return append(lines, cur)
}
