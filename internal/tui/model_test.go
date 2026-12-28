package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ManeFunction/lazyunity/internal/config"
	"github.com/ManeFunction/lazyunity/internal/launch"
	"github.com/ManeFunction/lazyunity/internal/openupm"
	"github.com/ManeFunction/lazyunity/internal/releasenotes"
	"github.com/ManeFunction/lazyunity/internal/selfupdate"
	"github.com/ManeFunction/lazyunity/internal/state"
	"github.com/ManeFunction/lazyunity/internal/unity"
	"github.com/ManeFunction/lazyunity/internal/unitycli"
)

var testNow = time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)

// testOptions is a deterministic starting point: a ready CLI, a few projects,
// two Editors on disk. Nothing is read from the real machine.
func testOptions(t *testing.T) Options {
	t.Helper()
	dir := t.TempDir()
	root := filepath.Join(dir, "Hub", "Editor")
	mk := func(ver string, meta string) unity.Installed {
		exe := filepath.Join(root, ver, unity.ExecutableRel("linux"))
		if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
			t.Fatal(err)
		}
		os.WriteFile(exe, nil, 0o755)
		os.WriteFile(filepath.Join(root, ver, "metadata.hub.json"), []byte(meta), 0o644)
		return unity.Installed{Version: ver, Dir: filepath.Join(root, ver), Location: exe, Root: root}
	}
	e1 := mk("6000.6.8f1", `{"architecture":"x86_64"}`)
	e2 := mk("2022.3.62f1", `{"architecture":"x86_64","isLTS":true}`)
	e1.Architecture, e2.Architecture, e2.LTS = "x86_64", "x86_64", true
	os.MkdirAll(filepath.Join(e2.Dir, "Editor", "Data", "PlaybackEngines", "AndroidPlayer"), 0o755)
	os.WriteFile(filepath.Join(e2.Dir, "Editor", "Data", "PlaybackEngines", "AndroidPlayer", "x"), nil, 0o644)

	ago := func(d time.Duration) int64 { return testNow.Add(-d).UnixMilli() }
	return Options{
		Config:    config.Default(),
		State:     state.Load(filepath.Join(dir, "cfg")),
		ConfigDir: filepath.Join(dir, "cfg"),
		Version:   "test",
		CLI:       unitycli.Status{State: unitycli.Ready, Path: "/usr/bin/unity", Version: unitycli.MinVersion},
		// nothing is looked up on, read from or started on the real machine
		Env: unitycli.Env{GOOS: "linux", Home: dir,
			Getenv:   func(string) string { return "" },
			LookPath: func(string) (string, error) { return "", exec.ErrNotFound },
			ReadFile: func(string) ([]byte, error) { return nil, os.ErrNotExist },
			IsFile:   func(string) bool { return false },
		},
		host: &hostRecorder{},
		GOOS: "linux",
		Now:  func() time.Time { return testNow },
		Projects: []unitycli.Project{
			{Title: "Space Shooter", Path: filepath.Join(dir, "p", "space"), Version: "6000.6.8f1", BuildTarget: "StandaloneLinux64", LastModified: ago(2 * time.Hour), IsFavorite: true},
			{Title: "Old Platformer", Path: filepath.Join(dir, "p", "old"), Version: "2022.3.62f1", BuildTarget: "Android", LastModified: ago(3 * 24 * time.Hour)},
			{Title: "Ancient Thing", Path: filepath.Join(dir, "p", "ancient"), Version: "2019.4.40f1", BuildTarget: "StandaloneLinux64", LastModified: ago(400 * 24 * time.Hour)},
		},
		Local:       []unity.Installed{e1, e2},
		InstallRoot: root,
	}
}

// hostRecorder is the machine in tests: it records what would have been
// started instead of starting it.
type hostRecorder struct {
	urls, folders []string
	editors       []string // exe, then the project, then the target, joined by spaces
	added         [][]string
	removed       [][]string
	known         map[string]openupm.Package      // what LookupPackage finds, by package
	openupm       string                          // the OpenUPM CLI found, if any
	openupmLatest string                          // what LatestOpenUPM answers
	verifiedCLI   string                          // what LatestVerifiedCLI answers; empty: the CDN could not tell
	openIssues    int                             // what OpenIssues answers; negative: GitHub could not tell
	latestSelf    string                          // what LatestSelf answers; empty: offline
	self          selfupdate.Install              // how lazyunity was installed
	selfUpdates   []string                        // the updates started: the version, or "after exit"
	verifySelf    error                           // what VerifySelfUpdate answers
	git           *memGit                         // the git Git answers; nil: git is not installed
	notes         map[string][]releasenotes.Block // what ReleaseNotes finds, by version
	notesAsked    [][2]string                     // the versions asked for: from (or ""), then to
	err           error                           // what every start answers
}

// recorder is the model's host recorder.
func recorder(m *Model) *hostRecorder { return m.host.(*hostRecorder) }

func (h *hostRecorder) ReleaseNotes(_ context.Context, version string) (releasenotes.Notes, error) {
	h.notesAsked = append(h.notesAsked, [2]string{"", version})
	b, ok := h.notes[version]
	if !ok {
		return releasenotes.Notes{}, fmt.Errorf("%s: %w", version, releasenotes.ErrNotFound)
	}
	return releasenotes.Notes{Version: version, Blocks: b}, nil
}

func (h *hostRecorder) ReleaseNotesBetween(_ context.Context, from, to string) ([]releasenotes.Notes, error) {
	h.notesAsked = append(h.notesAsked, [2]string{from, to})
	var out []releasenotes.Notes
	for v, b := range h.notes {
		if unity.CompareStrings(v, from) > 0 && unity.CompareStrings(v, to) <= 0 {
			out = append(out, releasenotes.Notes{Version: v, Blocks: b})
		}
	}
	sort.Slice(out, func(i, j int) bool { return unity.CompareStrings(out[i].Version, out[j].Version) > 0 })
	return out, nil
}

func (h *hostRecorder) ReleaseLine(_ context.Context, version string) ([]releasenotes.Notes, error) {
	h.notesAsked = append(h.notesAsked, [2]string{"line", version})
	var out []releasenotes.Notes
	for v, b := range h.notes {
		if unity.CompareStrings(v, version) <= 0 {
			out = append(out, releasenotes.Notes{Version: v, Blocks: b})
		}
	}
	sort.Slice(out, func(i, j int) bool { return unity.CompareStrings(out[i].Version, out[j].Version) < 0 })
	return out, nil
}

func (h *hostRecorder) OpenURL(url string) error { h.urls = append(h.urls, url); return h.err }

func (h *hostRecorder) OpenFolder(tmpl, dir string) error {
	h.folders = append(h.folders, dir)
	return h.err
}

func (h *hostRecorder) StartEditor(exe, project, target string) error {
	h.editors = append(h.editors, strings.TrimSpace(exe+" "+project+" "+target))
	return h.err
}

// Edit builds the terminal editor's command, which starts nothing; an os.edit
// template would start a program, so it is only recorded.
func (h *hostRecorder) Edit(tmpl, path, dir string, getenv func(string) string) (*exec.Cmd, error) {
	if tmpl != "" {
		h.editors = append(h.editors, tmpl+" "+path)
		return nil, h.err
	}
	return launch.Edit("linux", "", path, dir, getenv) // Unix splitting on every host, as the tests expect
}

func (h *hostRecorder) FindOpenUPM(context.Context) (string, string) {
	if h.openupm == "" {
		return "", ""
	}
	return h.openupm, "4.5.3"
}

func (h *hostRecorder) LatestOpenUPM(context.Context, config.OpenUPM) (string, error) {
	return h.openupmLatest, nil
}

func (h *hostRecorder) LatestVerifiedCLI(context.Context) (unitycli.Version, bool) {
	return unitycli.ParseVersion(h.verifiedCLI)
}

func (h *hostRecorder) OpenIssues(context.Context) (int, error) {
	if h.openIssues < 0 {
		return 0, errors.New("offline")
	}
	return h.openIssues, nil
}

func (h *hostRecorder) LatestSelf(context.Context) (string, error) {
	if h.latestSelf == "" {
		return "", errors.New("offline")
	}
	return h.latestSelf, nil
}

func (h *hostRecorder) Self() selfupdate.Install { return h.self }

func (h *hostRecorder) SelfUpdateCommand(version string) (*exec.Cmd, error) {
	h.selfUpdates = append(h.selfUpdates, version)
	return exec.Command("true"), h.err
}

func (h *hostRecorder) VerifySelfUpdate(context.Context, string, string) error { return h.verifySelf }

func (h *hostRecorder) UpdateSelfAfterExit() error {
	h.selfUpdates = append(h.selfUpdates, "after exit")
	return h.err
}

func (h *hostRecorder) AddPackages(_ context.Context, exe, dir string, packages []string) error {
	h.added = append(h.added, packages)
	return h.err
}

func (h *hostRecorder) ReadPackages(dir string) (installedPackages, error) { return readInstalled(dir) }

func (h *hostRecorder) RemovePackages(_ context.Context, exe, dir string, packages []string) error {
	h.removed = append(h.removed, packages)
	return h.err
}

func (h *hostRecorder) LookupPackage(_ context.Context, id string) (openupm.Package, error) {
	if p, ok := h.known[id]; ok {
		return p, nil
	}
	return openupm.Package{}, fmt.Errorf("%s: %w", id, openupm.ErrNoPackage)
}

func (h *hostRecorder) Git() (gitOps, bool) {
	if h.git == nil {
		return nil, false
	}
	return h.git, true
}

// newTestModel builds a Model at 120x36 with its first layout done.
func newTestModel(t *testing.T) *Model {
	t.Helper()
	m, err := New(testOptions(t))
	if err != nil {
		t.Fatal(err)
	}
	// the test projects' folders exist, except the last
	for _, p := range m.rawProjects[:2] {
		os.MkdirAll(p.Path, 0o755)
	}
	m.missing = map[string]bool{m.rawProjects[2].Path: true}
	m.refreshProjects()
	resize(m, 120, 36)
	return m
}

func resize(m *Model, w, h int) {
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
}

// press sends keys: single characters are typed, names such as "enter" or
// "ctrl+s" are sent as that key.
func press(m *Model, keys ...string) {
	for _, k := range keys {
		m.Update(keyMsg(k))
	}
}

func keyMsg(k string) tea.KeyPressMsg {
	special := map[string]rune{
		"enter": tea.KeyEnter, "esc": tea.KeyEscape, "tab": tea.KeyTab, "up": tea.KeyUp, "down": tea.KeyDown,
		"left": tea.KeyLeft, "right": tea.KeyRight, "pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown,
		"home": tea.KeyHome, "end": tea.KeyEnd, "backspace": tea.KeyBackspace,
	}
	if r, ok := special[k]; ok {
		return tea.KeyPressMsg{Code: r}
	}
	if k == "shift+tab" {
		return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	}
	if k == "space" {
		return tea.KeyPressMsg{Code: ' ', Text: " "}
	}
	if rest, ok := strings.CutPrefix(k, "ctrl+"); ok {
		return tea.KeyPressMsg{Code: rune(rest[0]), Mod: tea.ModCtrl}
	}
	r := []rune(k)[0]
	return tea.KeyPressMsg{Code: r, Text: k}
}

// screen is the rendered interface without colours, one string per line.
func screen(m *Model) []string {
	return strings.Split(ansi.Strip(m.View().Content), "\n")
}

func screenText(m *Model) string { return strings.Join(screen(m), "\n") }

func TestRenderOverview(t *testing.T) {
	m := newTestModel(t)
	out := screenText(m)
	t.Log("\n" + out)
	if len(screen(m)) != 36 {
		t.Errorf("the screen is %d lines tall, want 36", len(screen(m)))
	}
	for i, l := range screen(m) {
		if width(l) != 120 {
			t.Errorf("line %d is %d cells wide, want 120: %q", i, width(l), l)
		}
	}
}

func authInfo(loggedIn bool) unitycli.AuthInfo { return unitycli.AuthInfo{LoggedIn: loggedIn} }

// drain executes a command, and every command its messages lead to, feeding the
// messages back into the model. Clock ticks are dropped: they only reschedule
// themselves.
func drain(m *Model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	msg := cmd()
	switch msg := msg.(type) {
	case nil:
		return
	case tickMsg, spinMsg:
		return
	case tea.QuitMsg:
		m.quit = true
		return
	case tea.BatchMsg:
		for _, c := range msg {
			drain(m, c)
		}
		return
	}
	// tea.Sequence and similar wrap their commands in an unexported message
	if seq := sequenceOf(msg); seq != nil {
		for _, c := range seq {
			drain(m, c)
		}
		return
	}
	_, next := m.Update(msg)
	drain(m, next)
}

func TestListFooterCanBeTurnedOff(t *testing.T) {
	m := newTestModel(t)
	if !strings.Contains(screenText(m), "1 of 3") {
		t.Fatalf("the Projects panel shows where the cursor is:\n%s", screenText(m))
	}
	m.cfg.GUI.ShowListFooter = false
	if strings.Contains(screenText(m), "1 of 3") {
		t.Errorf("gui.showListFooter: false hides it:\n%s", screenText(m))
	}
}

func TestNewScansTheEditorsFolderItself(t *testing.T) {
	o := testOptions(t)
	o.Local = nil
	m, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	if eds := m.inv.editors(); len(eds) != 2 {
		t.Errorf("both Editors of the Editors folder are found: %+v", eds)
	}
}

// Without a state, New loads it from the config folder, and never from
// wherever lazyunity happens to run.
func TestNewLoadsStateFromTheConfigFolder(t *testing.T) {
	o := testOptions(t)
	o.State = nil
	m, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	m.saveState()
	if _, err := os.Stat(filepath.Join(o.ConfigDir, "state.yml")); err != nil {
		t.Errorf("state.yml should be in the config folder: %v", err)
	}
	o.ConfigDir = ""
	if _, err := New(o); err == nil {
		t.Error("with neither a state nor a config folder, New must refuse")
	}
}
