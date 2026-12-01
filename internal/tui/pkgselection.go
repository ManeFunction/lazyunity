package tui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ManeFunction/lazyunity/internal/config"
)

// pkgSelection is what the OpenUPM packages popup offers and has ticked, and
// what applying it adds and removes. It keeps the ticks consistent with the
// dependencies: ticking a package ticks what it needs, unticking one unticks
// what needs it, and a package the project has only as a dependency stays
// ticked, locked, while something that stays needs it. The popup shows its
// rows; nothing else holds its state.
type pkgSelection struct {
	in   installedPackages
	pkgs []upmPackage // offered, in the order shown
	on   map[string]bool
	// change, when set, is the change of the project's packages under way.
	// The rows show it, and nothing can be ticked or unticked meanwhile.
	change *pkgChange
}

// newPkgSelection offers the packages config.yml and the project call for,
// ticking what the project has.
func newPkgSelection(o config.OpenUPM, in installedPackages) *pkgSelection {
	s := &pkgSelection{in: in, pkgs: offeredPackages(o, in), on: map[string]bool{}}
	for _, p := range s.pkgs {
		if in.has(p.id) {
			s.on[p.id] = true
		}
	}
	s.settle()
	return s
}

// showChange makes the selection show the change c, under way: packages it
// adds that are not offered join the last group.
func (s *pkgSelection) showChange(c *pkgChange) {
	s.change = c
	for _, id := range c.add {
		if _, ok := s.find(id); !ok {
			s.pkgs = append(s.pkgs, upmPackage{id: id, name: id, group: groupProject})
		}
	}
}

// find returns the offered package id.
func (s *pkgSelection) find(id string) (upmPackage, bool) {
	for _, p := range s.pkgs {
		if p.id == id {
			return p, true
		}
	}
	return upmPackage{}, false
}

// add offers a package the registry has, in the last group, ticked.
func (s *pkgSelection) add(p upmPackage) {
	p.group = groupProject
	s.pkgs = append(s.pkgs, p)
	s.tick(p.id)
}

// pin pins the version of an offered package the project does not have.
func (s *pkgSelection) pin(id, version string) {
	if version == "" || s.in.has(id) {
		return
	}
	for i := range s.pkgs {
		if s.pkgs[i].id == id {
			s.pkgs[i].version = version
		}
	}
}

// tick ticks a package, with what it needs, unless it is locked.
func (s *pkgSelection) tick(id string) {
	if s.lockedWhy(id) == "" {
		s.toggle(id, true)
	}
}

// toggle ticks or unticks a package. Ticking it ticks what it needs;
// unticking it unticks what needs it. The caller checks lockedWhy first.
func (s *pkgSelection) toggle(id string, on bool) {
	set := map[string]bool{id: true}
	if on {
		for todo := []string{id}; len(todo) > 0; {
			cur := todo[0]
			todo = todo[1:]
			p, _ := s.find(cur)
			for _, d := range p.deps {
				if !set[d] {
					set[d] = true
					todo = append(todo, d)
				}
			}
		}
	} else {
		for grew := true; grew; {
			grew = false
			for _, p := range s.pkgs {
				for _, d := range p.deps {
					if set[d] && !set[p.id] {
						set[p.id], grew = true, true
					}
				}
			}
		}
	}
	for x := range set {
		if _, ok := s.find(x); ok {
			s.on[x] = on
		}
	}
	s.settle()
}

// settle ticks the dependencies something that stays still needs.
func (s *pkgSelection) settle() {
	for _, p := range s.pkgs {
		if len(s.neededBy(p.id)) > 0 {
			s.on[p.id] = true
		}
	}
}

// neededBy names what needs id while id is in the project only as a
// dependency: a ticked package, or one of the manifest the popup does not
// offer. Those keep it, ticked and locked.
func (s *pkgSelection) neededBy(id string) []string {
	if _, dep := s.in.dependency(id); !dep {
		return nil
	}
	graph := map[string][]string{}
	offered := map[string]bool{}
	for _, p := range s.pkgs {
		graph[p.id] = append(graph[p.id], p.deps...)
		offered[p.id] = true
	}
	for x, lp := range s.in.lock {
		for d := range lp.Dependencies {
			graph[x] = append(graph[x], d)
		}
	}
	var roots []string // what stays whatever is ticked, then what is ticked
	for x := range s.in.direct {
		if !offered[x] {
			roots = append(roots, x)
		}
	}
	sort.Strings(roots)
	for _, p := range s.pkgs {
		if s.on[p.id] {
			roots = append(roots, p.id)
		}
	}
	var by []string
	for _, r := range roots {
		if r != id && needs(graph, r, id) {
			if p, ok := s.find(r); ok {
				by = append(by, p.name)
			} else {
				by = append(by, r)
			}
		}
	}
	return by
}

// needs reports whether root needs id in graph, directly or not.
func needs(graph map[string][]string, root, id string) bool {
	seen := map[string]bool{root: true}
	for todo := []string{root}; len(todo) > 0; {
		cur := todo[0]
		todo = todo[1:]
		for _, d := range graph[cur] {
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

// packagesBusy is why the packages popup cannot be edited while they change.
const packagesBusy = "Wait for the change of the packages to finish"

// lockedWhy says why a package cannot be ticked or unticked now, "" when it
// can.
func (s *pkgSelection) lockedWhy(id string) string {
	if s.change != nil {
		return packagesBusy
	}
	if by := s.neededBy(id); len(by) > 0 {
		p, _ := s.find(id)
		return fmt.Sprintf("%s is needed by %s: untick those to change it", p.name, strings.Join(by, ", "))
	}
	return ""
}

// changes is what applying the selection adds (with pinned versions) and
// removes.
func (s *pkgSelection) changes() (add, remove []string) {
	for _, p := range s.pkgs {
		on := s.on[p.id]
		_, direct := s.in.direct[p.id]
		depV, dep := s.in.dependency(p.id)
		switch {
		case on && dep && len(s.neededBy(p.id)) == 0:
			// nothing that stays needs it any more: keep it, at its version
			ref := p.ref()
			if p.version == "" && depV != "" && s.in.lock[p.id].Source == "registry" {
				ref = p.id + "@" + depV
			}
			add = append(add, ref)
		case on && !direct && !dep:
			add = append(add, p.ref())
		case !on && direct:
			remove = append(remove, p.id)
		}
	}
	return add, remove
}

// pending lists the changes, one per line, "" when there are none.
func (s *pkgSelection) pending() string {
	add, remove := s.changes()
	lines := make([]string, 0, len(add)+len(remove))
	for _, ref := range add {
		lines = append(lines, "- adding "+ref)
	}
	for _, id := range remove {
		lines = append(lines, "- removing "+id)
	}
	return strings.Join(lines, "\n")
}

// rows are the rows of the popup: the packages, under a heading per group
// that has any. While a change is under way, every row is locked, what it
// adds shows the arrow and what it removes the cross.
func (s *pkgSelection) rows() []menuItem {
	var adding, removing map[string]bool
	if c := s.change; c != nil {
		adding, removing = map[string]bool{}, map[string]bool{}
		for _, id := range c.add {
			adding[id] = true
		}
		for _, id := range c.remove {
			removing[id] = true
		}
	}
	items := make([]menuItem, 0, len(s.pkgs)+len(groupTitles))
	for i, p := range s.pkgs {
		if i == 0 || s.pkgs[i-1].group != p.group {
			items = append(items, groupHeadingItem(p.group))
		}
		it := s.row(p)
		switch {
		case adding[p.id]:
			it.checked, it.stock = true, stockMissing
		case removing[p.id]:
			it.checked, it.stock = false, stockHave
		}
		items = append(items, it)
	}
	return items
}

// row is the row of a package.
func (s *pkgSelection) row(p upmPackage) menuItem {
	in := s.in
	right := p.id
	if p.name == p.id {
		right = ""
	}
	v, direct := in.direct[p.id]
	depV, dep := in.dependency(p.id)
	switch {
	case direct:
		right = strings.TrimSpace(right + " " + v)
	case dep:
		right = strings.TrimSpace(right + " " + depV + " (dependency)")
	case p.version != "":
		right = strings.TrimSpace(right + " @" + p.version)
	}
	it := menuItem{id: p.id, label: p.name, right: right, checked: s.on[p.id], stock: stockMissing, locked: s.lockedWhy(p.id)}
	if in.has(p.id) {
		it.stock = stockHave
	}
	return it
}

// groupHeadingItem is the heading row of a group.
func groupHeadingItem(g pkgGroup) menuItem {
	return menuItem{id: "group:" + groupTitles[g], label: groupTitles[g], heading: true}
}
