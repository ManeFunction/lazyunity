package tui

import (
	"strings"
	"testing"

	"github.com/ManeFunction/lazyunity/internal/config"
	"github.com/ManeFunction/lazyunity/internal/unity"
)

var showAll = config.OpenUPM{ShowManePackages: true, ShowOftenUsed: true}

func tickedIDs(s *pkgSelection) string {
	var out []string
	for _, p := range s.pkgs {
		if s.on[p.id] {
			out = append(out, p.id)
		}
	}
	return strings.Join(out, ",")
}

// A dependency the project has only through others stays ticked and locked
// while one of them stays; once none does, it unlocks, and kept, it is added
// to the manifest at its version.
func TestSelectionKeepsNeededDependencies(t *testing.T) {
	in := installedPackages{
		direct: map[string]string{pkgManeToolsUI: "2.0.0", "com.manefunction.sound-maneger": "1.0.0"},
		lock: map[string]unity.LockedPackage{
			pkgManeTools:                     {Version: "2.1.0", Depth: 1, Source: "registry"},
			pkgManeToolsUI:                   {Version: "2.0.0", Source: "registry", Dependencies: map[string]string{pkgManeTools: "2.1.0"}},
			"com.manefunction.sound-maneger": {Version: "1.0.0", Source: "registry", Dependencies: map[string]string{pkgManeTools: "2.1.0"}},
		},
	}
	s := newPkgSelection(showAll, in)
	if why := s.lockedWhy(pkgManeTools); !strings.Contains(why, "needed by ManeTools for UI, Sound Maneger") {
		t.Fatalf("locked: %q", why)
	}
	s.toggle(pkgManeToolsUI, false)
	if s.lockedWhy(pkgManeTools) == "" || !s.on[pkgManeTools] {
		t.Fatal("Sound Maneger still needs ManeTools")
	}
	s.toggle("com.manefunction.sound-maneger", false)
	if s.lockedWhy(pkgManeTools) != "" || !s.on[pkgManeTools] {
		t.Fatal("with nothing needing it, ManeTools unlocks, ticked")
	}
	add, remove := s.changes()
	if strings.Join(add, ",") != pkgManeTools+"@2.1.0" || strings.Join(remove, ",") != pkgManeToolsUI+",com.manefunction.sound-maneger" {
		t.Errorf("add %v, remove %v", add, remove)
	}
}

// Ticking follows the offered dependencies both ways.
func TestSelectionFollowsDependencies(t *testing.T) {
	s := newPkgSelection(showAll, installedPackages{})
	for _, tc := range []struct {
		id   string
		on   bool
		want string
	}{
		{pkgManeToolsUI, true, pkgManeTools + "," + pkgManeToolsUI},
		{"com.manefunction.sound-maneger", true, pkgManeTools + "," + pkgManeToolsUI + ",com.manefunction.sound-maneger"},
		{pkgManeTools, false, ""},
		{"com.cysharp.unitask", true, "com.cysharp.unitask"},
	} {
		s.toggle(tc.id, tc.on)
		if got := tickedIDs(s); got != tc.want {
			t.Errorf("toggle %s %v: %s, want %s", tc.id, tc.on, got, tc.want)
		}
	}
}

// A package typed in joins the last group, ticked; an offered one typed with
// a version is pinned.
func TestSelectionAddsAndPins(t *testing.T) {
	s := newPkgSelection(showAll, installedPackages{})
	s.add(upmPackage{id: "com.example.found", name: "Found", version: "1.0.0"})
	s.pin("com.cysharp.unitask", "2.5.0")
	s.tick("com.cysharp.unitask")
	rows := s.rows()
	if last, heading := rows[len(rows)-1], rows[len(rows)-2]; last.id != "com.example.found" || !last.checked || heading.label != "Other installed" {
		t.Fatalf("rows end with %+v %+v", heading, last)
	}
	if add, _ := s.changes(); strings.Join(add, ",") != "com.cysharp.unitask@2.5.0,com.example.found@1.0.0" {
		t.Errorf("add %v", add)
	}
}

// A change under way locks every row, with the arrow on what it adds, an
// unlisted package among them, and the cross on what it removes.
func TestSelectionShowsAChange(t *testing.T) {
	s := newPkgSelection(showAll, installedPackages{direct: map[string]string{pkgManeTools: "2.0.0"}})
	s.showChange(&pkgChange{add: []string{"com.cysharp.unitask", "com.example.typed"}, remove: []string{pkgManeTools}})
	marks := map[string]tickMark{}
	for _, it := range s.rows() {
		if !it.heading {
			marks[it.id] = it.mark()
			if it.locked != packagesBusy {
				t.Errorf("%s is not locked: %q", it.id, it.locked)
			}
		}
	}
	if marks["com.cysharp.unitask"] != tickAdd || marks["com.example.typed"] != tickAdd || marks[pkgManeTools] != tickRemove {
		t.Errorf("marks: %v", marks)
	}
}
