package releasenotes

import (
	"regexp"
	"slices"
	"strings"
)

// Entry is a change, or a known issue: an item, or a paragraph, with the
// nested items and lines that follow it.
type Entry struct {
	Blocks  []Block
	Version string // the release whose notes first list it
}

// Text is all of the entry's text, for searching.
func (e Entry) Text() string {
	parts := make([]string, len(e.Blocks))
	for i, b := range e.Blocks {
		parts[i] = b.Text
	}
	return strings.Join(parts, "\n")
}

// Section is a kind of change, such as Fixes or Packages updated.
type Section struct {
	Title    string
	Entries  []Entry
	Packages bool // the entries are packages, one each
}

// Compiled is every change of a release line up to a release, in one list:
// each change once, under its kind, whichever release brought it.
type Compiled struct {
	Version string   // the release compiled up to
	Base    string   // the first release read: the line's .0f1, as a rule
	Read    []string // every release read, oldest first
	Known   []Entry  // the Known Issues of Version
	// Sections are the changes, then the package changes. Changes are sorted by
	// text, which groups them by area; packages by name.
	Sections []Section
}

// order is where each kind of change goes; others follow, as first seen.
var order = []string{
	"Features", "Improvements", "API Changes", "Changes", "Fixes",
	"Packages added", "Pre-release packages added", "Packages updated",
	"Packages deprecated", "Packages no longer available", "Packages removed",
}

// sectionTitle names the kind of change a heading opens, as in order. It is
// "" for a heading that only holds others, such as "6000.3.1f1 Release Notes".
func sectionTitle(heading string) string {
	h := strings.ToLower(strings.TrimSpace(heading))
	for _, t := range order {
		if h == strings.ToLower(t) {
			return t
		}
	}
	for _, c := range []string{"release notes", "entries since", "package changes"} {
		if strings.Contains(h, c) {
			return ""
		}
	}
	return strings.TrimSpace(heading)
}

func isPackageSection(title string) bool {
	return strings.Contains(strings.ToLower(title), "packages")
}

// entries groups blocks into entries, each under the heading of its kind.
// Known Issues are told apart with known.
func entries(blocks []Block, version string, add func(section string, known bool, e Entry)) {
	section, known := "", false
	var cur *Entry
	curSection, curKnown := "", false
	flush := func() {
		if cur != nil {
			add(curSection, curKnown, *cur)
			cur = nil
		}
	}
	for _, b := range blocks {
		if b.Kind == Heading {
			flush()
			known = b.IsKnownIssues()
			if known {
				continue
			}
			if t := sectionTitle(b.Text); t != "" {
				section = t
			} else if b.Level <= 3 {
				section = "" // a new part of the file, before its first kind
			}
			continue
		}
		if b.Level == 0 || cur == nil {
			flush()
			cur = &Entry{Version: version}
			curSection, curKnown = section, known
		}
		cur.Blocks = append(cur.Blocks, b)
	}
	flush()
}

// finalFirst puts the parts of a .0 release's notes that list the whole line
// ("Final ... Release Notes", "Preview of Final ...") before the part that
// lists what changed since the last beta, so that package versions are merged
// from the oldest.
func finalFirst(blocks []Block) []Block {
	var parts [][]Block
	for _, b := range blocks {
		if len(parts) == 0 || b.Kind == Heading && b.Level <= 3 {
			parts = append(parts, nil)
		}
		parts[len(parts)-1] = append(parts[len(parts)-1], b)
	}
	isFinalPart := func(p []Block) bool {
		h := p[0]
		return h.Kind == Heading && strings.Contains(strings.ToLower(h.Text), "final")
	}
	// The "Final ... Package changes" heading is a level-4 heading inside the
	// final part, so it comes along with it.
	slices.SortStableFunc(parts, func(a, b []Block) int {
		switch fa, fb := isFinalPart(a), isFinalPart(b); {
		case fa && !fb:
			return -1
		case fb && !fa:
			return 1
		}
		return 0
	})
	return slices.Concat(parts...)
}

var issueIDs = regexp.MustCompile(`\(([A-Z]+-\d+)\)`)

// key tells two entries apart: by the issues they name, else by their text.
func key(e Entry) string {
	text := e.Text()
	if ids := issueIDs.FindAllStringSubmatch(text, -1); len(ids) > 0 {
		var k []string
		for _, id := range ids {
			k = append(k, id[1])
		}
		slices.Sort(k)
		return "issue:" + strings.Join(slices.Compact(k), ",")
	}
	return "text:" + strings.ToLower(strings.Join(strings.Fields(text), " "))
}

// pkg is a package change being merged.
type pkg struct {
	id, from, to, note string
	version            string
}

var (
	pkgUpdated = regexp.MustCompile(`^(\S+): (\S+) to (\S+)$`)
	pkgAdded   = regexp.MustCompile(`^([a-z0-9][\w.-]*)@(\S+)$`)
	pkgNote    = regexp.MustCompile(`^([a-z0-9][\w.-]*) - (.+)$`)
)

// Compile merges the notes of a release line, oldest first, as Client.Line
// reads them, into one list. A change listed by more than one release is kept
// once, with the release that listed it first. A package updated more than
// once is one line, from its first version to its last; one added and then
// updated is listed as added, at its last version.
func Compile(list []Notes) Compiled {
	var c Compiled
	if len(list) == 0 {
		return c
	}
	c.Base, c.Version = list[0].Version, list[len(list)-1].Version
	seen := map[string]bool{}
	changes := map[string][]Entry{}
	var titles []string
	pkgs := map[string]map[string]*pkg{} // by section, then by package
	addTitle := func(t string) {
		if !slices.Contains(titles, t) {
			titles = append(titles, t)
		}
	}
	findPkg := func(id string, sections ...string) *pkg {
		for _, s := range sections {
			if p := pkgs[s][id]; p != nil {
				return p
			}
		}
		return nil
	}
	putPkg := func(section string, p *pkg) {
		if pkgs[section] == nil {
			pkgs[section] = map[string]*pkg{}
			addTitle(section)
		}
		pkgs[section][p.id] = p
	}

	for i, n := range list {
		if n.Err != nil {
			continue
		}
		c.Read = append(c.Read, n.Version)
		last := i == len(list)-1
		entries(finalFirst(n.Blocks), n.Version, func(section string, known bool, e Entry) {
			switch {
			case known:
				if last {
					c.Known = append(c.Known, e)
				}
				return
			case section == "":
				return
			case isPackageSection(section) && len(e.Blocks) == 1:
				text := e.Blocks[0].Text
				if m := pkgUpdated.FindStringSubmatch(text); m != nil {
					if p := findPkg(m[1], "Packages added", "Pre-release packages added"); p != nil {
						p.to, p.version = m[3], n.Version
						return
					}
					if p := findPkg(m[1], section); p != nil {
						p.to, p.version = m[3], n.Version
						return
					}
					putPkg(section, &pkg{id: m[1], from: m[2], to: m[3], version: n.Version})
					return
				}
				if m := pkgAdded.FindStringSubmatch(text); m != nil {
					putPkg(section, &pkg{id: m[1], to: m[2], version: n.Version})
					return
				}
				if m := pkgNote.FindStringSubmatch(text); m != nil {
					putPkg(section, &pkg{id: m[1], note: m[2], version: n.Version})
					return
				}
				putPkg(section, &pkg{id: text, version: n.Version})
				return
			}
			k := key(e)
			if seen[k] {
				return
			}
			seen[k] = true
			addTitle(section)
			changes[section] = append(changes[section], e)
		})
	}

	rank := func(t string) int {
		if i := slices.Index(order, t); i >= 0 {
			return i
		}
		return len(order)
	}
	slices.SortStableFunc(titles, func(a, b string) int {
		// Changes first, packages last; in each, as in order, then as seen.
		if pa, pb := isPackageSection(a), isPackageSection(b); pa != pb {
			if pa {
				return 1
			}
			return -1
		}
		return rank(a) - rank(b)
	})
	for _, t := range titles {
		if m := pkgs[t]; m != nil {
			var ids []string
			for id := range m {
				ids = append(ids, id)
			}
			slices.Sort(ids)
			s := Section{Title: t, Packages: true}
			for _, id := range ids {
				p := m[id]
				s.Entries = append(s.Entries, Entry{Version: p.version, Blocks: []Block{{Kind: Item, Text: p.text()}}})
			}
			c.Sections = append(c.Sections, s)
			continue
		}
		es := changes[t]
		slices.SortStableFunc(es, func(a, b Entry) int {
			return strings.Compare(strings.ToLower(a.Blocks[0].Text), strings.ToLower(b.Blocks[0].Text))
		})
		c.Sections = append(c.Sections, Section{Title: t, Entries: es})
	}
	return c
}

func (p *pkg) text() string {
	switch {
	case p.from != "":
		return p.id + ": " + p.from + " → " + p.to
	case p.to != "":
		return p.id + ": " + p.to
	case p.note != "":
		return p.id + ": " + p.note
	}
	return p.id
}
