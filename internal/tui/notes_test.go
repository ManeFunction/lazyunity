package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/ManeFunction/lazyunity/internal/releasenotes"
	"github.com/ManeFunction/lazyunity/internal/unitycli"
)

func notesOf(version string) []releasenotes.Block {
	return releasenotes.Parse("### Known Issues in " + version + "\n\n- Editor: Known issue of " + version + "\n\n" +
		"### " + version + " Release Notes\n\n#### Fixes\n\n- Editor: Fixed a bug in " + version + ".\n    (UUM-1)\n")
}

// c on a release shows its notes in a popup; o there opens the release page.
func TestReleaseNotesPopup(t *testing.T) {
	m := newTestModel(t)
	recorder(m).notes = map[string][]releasenotes.Block{"6000.5.1f1": notesOf("6000.5.1f1")}
	m.releasesTab.SetItems([]unitycli.Release{{Version: "6000.5.1f1", Architecture: "x86_64"}})
	press(m, "2", "]")
	pressDrain(m, "c")
	out := screenText(m)
	for _, want := range []string{"Release notes · 6000.5.1f1", "Known Issues in 6000.5.1f1", "• Editor: Fixed a bug in 6000.5.1f1. (UUM-1)", "Filter: / · Release page: o"} {
		if !strings.Contains(out, want) {
			t.Errorf("the popup should show %q:\n%s", want, out)
		}
	}
	if len(recorder(m).urls) != 0 {
		t.Errorf("c opens no browser: %v", recorder(m).urls)
	}
	pressDrain(m, "o")
	if urls := recorder(m).urls; len(urls) != 1 || urls[0] != releaseNotesURL("6000.5.1f1") {
		t.Errorf("o in the popup opens the release page: %v", urls)
	}
	if len(m.popups) != 1 {
		t.Errorf("o leaves the popup open")
	}
}

func TestReleaseNotesPopupError(t *testing.T) {
	m := newTestModel(t)
	m.releasesTab.SetItems([]unitycli.Release{{Version: "6000.5.1f1", Architecture: "x86_64"}})
	press(m, "2", "]")
	pressDrain(m, "c")
	if out := screenText(m); !strings.Contains(out, "Could not load the release notes") {
		t.Errorf("a failed load says so:\n%s", out)
	}
}

// c on an Editor with a newer patch shows the notes of every release up to
// it, newest first, each under its version; only the newest keeps its Known
// Issues.
func TestEditorChangesPopup(t *testing.T) {
	m := newTestModel(t)
	withUpdate(t, m)
	recorder(m).notes = map[string][]releasenotes.Block{}
	for _, v := range []string{"2022.3.62f1", "2022.3.63f1", "2022.3.64f1", "2022.3.70f1", "2022.3.71f1"} {
		recorder(m).notes[v] = notesOf(v)
	}
	if out := screenText(m); !strings.Contains(out, "Changes: c") {
		t.Errorf("the bottom line offers the changes:\n%s", out)
	}
	pressDrain(m, "c")
	if got := recorder(m).notesAsked; len(got) != 1 || got[0] != [2]string{"2022.3.62f1", "2022.3.70f1"} {
		t.Fatalf("c asks for the notes after the installed patch, up to the newest: %v", got)
	}
	text := ansi.Strip(strings.Join(m.popups[0].(*infoPopup).rows(m, notesWidth-4), "\n"))
	var order []int
	for _, v := range []string{"── 2022.3.70f1", "── 2022.3.64f1", "── 2022.3.63f1"} {
		order = append(order, strings.Index(text, v))
	}
	if order[0] < 0 || order[0] > order[1] || order[1] > order[2] {
		t.Errorf("each version has a header, newest first: %v\n%s", order, text)
	}
	for _, not := range []string{"2022.3.62f1", "2022.3.71f1", "Known issue of 2022.3.64f1", "2022.3.70f1 Release Notes"} {
		if strings.Contains(text, not) {
			t.Errorf("%q should not be shown:\n%s", not, text)
		}
	}
	if !strings.Contains(text, "Known issue of 2022.3.70f1") {
		t.Errorf("the newest keeps its known issues:\n%s", text)
	}
	if !strings.Contains(screenText(m), "Changes · 2022.3.62f1 → 2022.3.70f1") {
		t.Errorf("the popup names the range:\n%s", screenText(m))
	}
}

// C on an Editor more than one patch behind compiles every release up to
// the newest into one list, each change tagged with the release that brought it.
func TestEditorCompiledChangesPopup(t *testing.T) {
	m := newTestModel(t)
	withUpdate(t, m)
	recorder(m).notes = map[string][]releasenotes.Block{
		"2022.3.63f1": releasenotes.Parse("### 2022.3.63f1 Release Notes\n\n#### Fixes\n\n- Editor: Fixed early. (UUM-1)\n"),
		"2022.3.64f1": releasenotes.Parse("### 2022.3.64f1 Release Notes\n\n#### Fixes\n\n- Editor: Fixed early. (UUM-1)\n\n- Audio: Fixed later. (UUM-2)\n"),
		"2022.3.70f1": notesOf("2022.3.70f1"),
	}
	if a := m.keymap.lookup(ctxEditors, "C"); a == nil || a.id != "editors.compiled" || !a.enabled(m) {
		t.Errorf("C in Editors = %v", a)
	}
	pressDrain(m, "C")
	if got := recorder(m).notesAsked; len(got) != 1 || got[0] != [2]string{"2022.3.62f1", "2022.3.70f1"} {
		t.Fatalf("C asks for the notes after the installed patch, up to the newest: %v", got)
	}
	text := ansi.Strip(strings.Join(m.popups[0].(*infoPopup).rows(m, notesWidth-4), "\n"))
	for _, want := range []string{
		"Compiled from 3 releases, 2022.3.63f1 to 2022.3.70f1.",
		"Known Issues in 2022.3.70f1",
		"• Editor: Fixed early. (UUM-1) · 2022.3.63f1",
		"• Audio: Fixed later. (UUM-2) · 2022.3.64f1",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the popup should show %q:\n%s", want, text)
		}
	}
	if strings.Count(text, "Fixed early") != 1 || strings.Contains(text, "── ") {
		t.Errorf("a change is shown once, with no version headers:\n%s", text)
	}
	if !strings.Contains(screenText(m), "All changes · 2022.3.62f1 → 2022.3.70f1") {
		t.Errorf("the popup names the range:\n%s", screenText(m))
	}
}

// C needs more than one patch to compile: with one, c shows it.
func TestEditorCompiledChangesNeedMoreThanOnePatch(t *testing.T) {
	m := newTestModel(t)
	withUpdate(t, m)
	m.Update(editorUpdatesMsg{updates: []unitycli.EditorUpdate{
		{Current: "2022.3.62f1", Architecture: "x86_64", Target: "2022.3.63f1", Available: true},
	}})
	selectEditor(t, m, "2022.3.62f1")
	if a := m.keymap.lookup(ctxEditors, "C"); a == nil || a.enabled(m) {
		t.Errorf("one patch behind, C is off: %v", a)
	}
	pressDrain(m, "C")
	if len(m.popups) != 0 || len(recorder(m).notesAsked) != 0 {
		t.Errorf("C does nothing one patch behind")
	}
	m.Update(editorUpdatesMsg{updates: []unitycli.EditorUpdate{
		{Current: "2022.3.62f1", Architecture: "x86_64", Target: "2022.3.64f1", Available: true},
	}})
	selectEditor(t, m, "2022.3.62f1")
	if a := m.keymap.lookup(ctxEditors, "C"); a == nil || !a.enabled(m) {
		t.Errorf("two patches behind, C is on: %v", a)
	}
	if n := patchesBetween("2022.3.62f1", "2022.3.65f1"); n != 3 {
		t.Errorf("patchesBetween = %d", n)
	}
	if n := patchesBetween("2022.3.62f1", "6000.0.65f1"); n != 0 {
		t.Errorf("different lines have no patches between them: %d", n)
	}
}

func TestEditorChangesNeedAnUpdate(t *testing.T) {
	m := newTestModel(t)
	withUpdate(t, m)
	selectEditor(t, m, "6000.6.8f1")
	pressDrain(m, "c")
	if len(m.popups) != 0 || len(recorder(m).notesAsked) != 0 {
		t.Errorf("an Editor with no newer patch has no changes to show")
	}
}

// C on a release compiles its line: the .0f1 and every patch up to it, each
// change once, a patch's changes tagged with it.
func TestReleaseLinePopup(t *testing.T) {
	m := newTestModel(t)
	recorder(m).notes = map[string][]releasenotes.Block{
		"6000.5.0f1": releasenotes.Parse("### Final 6000.5.0f1 Release Notes\n\n#### Fixes\n\n- Editor: Fixed old. (UUM-1)\n"),
		"6000.5.1f1": releasenotes.Parse("### Known Issues in 6000.5.1f1\n\n- Editor: Known now\n\n### 6000.5.1f1 Release Notes\n\n#### Fixes\n\n- Editor: Fixed old. (UUM-1)\n\n- Audio: Fixed new. (UUM-2)\n\n#### Packages updated\n\n- com.unity.render-pipelines.high-definition: [1.0.0](https://x) to [1.1.0](https://x)\n"),
		"6000.5.2f1": releasenotes.Parse("### 6000.5.2f1 Release Notes\n\n#### Fixes\n\n- 2D: Fixed later. (UUM-3)\n"),
	}
	m.releasesTab.SetItems([]unitycli.Release{{Version: "6000.5.1f1", Architecture: "x86_64"}})
	press(m, "2", "]")
	pressDrain(m, "C")
	if got := recorder(m).notesAsked; len(got) != 1 || got[0] != [2]string{"line", "6000.5.1f1"} {
		t.Fatalf("C reads the release line up to the release: %v", got)
	}
	p := m.popups[0].(*infoPopup)
	raw := strings.Join(p.rows(m, notesWidth-4), "\n")
	text := ansi.Strip(raw)
	for _, want := range []string{
		"Compiled from 6000.5.0f1 and 1 release after it, up to 6000.5.1f1.",
		"Known Issues in 6000.5.1f1", "• Editor: Known now",
		"• Audio: Fixed new. (UUM-2) · 6000.5.1f1",
		"• com.unity.render-pipelines.high-definition: 1.0.0 → 1.1.0 · 6000.5.1f1",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the popup should show %q:\n%s", want, text)
		}
	}
	if strings.Count(text, "Fixed old") != 1 || strings.Contains(text, "Fixed old. (UUM-1) ·") || strings.Contains(text, "Fixed later") {
		t.Errorf("a change is shown once, untagged when the .0f1 has it, and nothing after the release:\n%s", text)
	}
	// a package name is coloured as an area, however many dashes it has
	if !strings.Contains(raw, m.th.Key.Render("com.unity.render-pipelines.high-definition:")) {
		t.Errorf("the package name should be coloured:\n%q", raw)
	}
	if !strings.Contains(screenText(m), "All changes up to 6000.5.1f1") {
		t.Errorf("the popup names the release:\n%s", screenText(m))
	}
}

// / searches the notes: only the matching entries stay, under their headings;
// esc in the field, or after it, shows everything again.
func TestNotesSearch(t *testing.T) {
	m := newTestModel(t)
	recorder(m).notes = map[string][]releasenotes.Block{"6000.5.1f1": releasenotes.Parse(
		"### 6000.5.1f1 Release Notes\n\n#### Improvements\n\n- Editor: Faster import.\n\n#### Fixes\n\n- Audio: Fixed a crash.\n\n- 2D: Fixed sprites.\n")}
	m.releasesTab.SetItems([]unitycli.Release{{Version: "6000.5.1f1", Architecture: "x86_64"}})
	press(m, "2", "]")
	pressDrain(m, "c")
	press(m, "/", "f", "i", "x", "e", "d", " ", "a")
	out := screenText(m)
	for _, want := range []string{"Filter: fixed a", "1 entry matches", "Fixes", "Audio: Fixed a crash."} {
		if !strings.Contains(out, want) {
			t.Errorf("the search should show %q:\n%s", want, out)
		}
	}
	for _, not := range []string{"Improvements", "Faster import", "Fixed sprites"} {
		if strings.Contains(out, not) {
			t.Errorf("the search should hide %q:\n%s", not, out)
		}
	}
	// enter keeps the search; o then is the popup's key again
	press(m, "enter", "o")
	if urls := recorder(m).urls; len(urls) != 1 {
		t.Errorf("after enter, o opens the release page: %v", urls)
	}
	if !strings.Contains(screenText(m), "Audio: Fixed a crash.") || strings.Contains(screenText(m), "Faster import") {
		t.Errorf("enter keeps the search:\n%s", screenText(m))
	}
	press(m, "esc")
	if out := screenText(m); len(m.popups) != 1 || !strings.Contains(out, "Faster import") || strings.Contains(out, "Filter: fixed") {
		t.Errorf("esc drops the search first, leaving the popup open:\n%s", out)
	}
	press(m, "/", "z", "z", "z")
	if !strings.Contains(screenText(m), "Nothing matches “zzz”.") {
		t.Errorf("no match says so:\n%s", screenText(m))
	}
	press(m, "esc", "esc")
	if len(m.popups) != 0 {
		t.Errorf("esc in the field drops the search, esc again closes")
	}
}

func TestWrapLineKeepsHyphenatedWords(t *testing.T) {
	got := wrapLine("aaaa bbbb cccc (UUM-132182) dd", 22)
	if want := []string{"aaaa bbbb cccc", "(UUM-132182) dd"}; strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("wrapLine = %q, want %q", got, want)
	}
	if got := wrapLine("x abcdefghij y", 4); strings.Join(got, "|") != "x|abcd|efgh|ij y" {
		t.Errorf("a word longer than a line is split: %q", got)
	}
}
