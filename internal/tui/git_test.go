package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ManeFunction/lazyunity/internal/gitsetup"
)

// withGit gives the test model a git in memory and returns it.
func withGit(m *Model) *memGit {
	g := newMemGit()
	recorder(m).git = g
	return g
}

// yamlMergeIn puts a UnityYAMLMerge into an installed Editor and returns its path
// with forward slashes, the form a gitsetup.Link keeps it in (it goes into git config).
func yamlMergeIn(t *testing.T, m *Model, version string) string {
	t.Helper()
	bin := gitsetup.Candidates("linux", m.editorFor(version).Dir)[0]
	os.MkdirAll(filepath.Dir(bin), 0o755)
	os.WriteFile(bin, nil, 0o755)
	return filepath.ToSlash(bin)
}

// wizard is the new project wizard's state at the options step.
func wizard(m *Model, name, parent, version string) newProject {
	w := m.newWizard()
	w.name, w.parent, w.version = name, parent, version
	return w
}

func pressDrain(m *Model, k string) {
	_, cmd := m.Update(keyMsg(k))
	drain(m, cmd)
}

func TestGitToolsNeedGit(t *testing.T) {
	m := newTestModel(t)
	selectProject(t, m, "Space Shooter")
	pressDrain(m, "g")
	if len(m.popups) != 0 || !strings.Contains(m.toast.text, "git is not installed") {
		t.Fatalf("popups %d, toast %q", len(m.popups), m.toast.text)
	}
}

func TestGitToolsOfferGitInitFirst(t *testing.T) {
	m := newTestModel(t)
	g := withGit(m)
	r := selectProject(t, m, "Space Shooter")
	pressDrain(m, "g")
	out := screenText(m)
	if !strings.Contains(out, "Git tools · Space Shooter") || !strings.Contains(out, "Initialize a git repository") {
		t.Fatalf("screen:\n%s", out)
	}
	pressDrain(m, "1") // locked until there is a repository
	if !strings.Contains(m.toast.text, "Initialize a git repository first") || g.Exists(gitsetup.GitignorePath(r.Path)) {
		t.Fatalf("toast %q", m.toast.text)
	}
	pressDrain(m, "i")
	if root, _ := g.Root(t.Context(), r.Path); root != r.Path {
		t.Fatalf("no repository: %q", root)
	}
	out = screenText(m)
	if strings.Contains(out, "Initialize a git repository") || !strings.Contains(out, "missing") {
		t.Fatalf("after git init:\n%s", out)
	}
}

func TestGitToolsWriteTheFiles(t *testing.T) {
	m := newTestModel(t)
	g := withGit(m)
	r := selectProject(t, m, "Space Shooter")
	g.Init(t.Context(), r.Path)
	pressDrain(m, "g")
	pressDrain(m, "1")
	pressDrain(m, "2")
	if g.files[gitsetup.GitignorePath(r.Path)] != gitsetup.Gitignore || g.files[gitsetup.AttributesPath(r.Path)] != gitsetup.Gitattributes {
		t.Fatalf("files: %v", len(g.files))
	}
	// the file is there now: ask before touching it
	pressDrain(m, "1")
	if !strings.Contains(screenText(m), ".gitignore is there") {
		t.Fatalf("no question:\n%s", screenText(m))
	}
	pressDrain(m, "esc")
	// and the description of the selected item is under the menu
	if !strings.Contains(screenText(m), "Ignores what Unity generates") {
		t.Fatalf("no description:\n%s", screenText(m))
	}
}

func TestGitToolsYAMLMerge(t *testing.T) {
	m := newTestModel(t)
	g := withGit(m)
	r := selectProject(t, m, "Space Shooter")
	g.Init(t.Context(), r.Path)
	pressDrain(m, "g")
	pressDrain(m, "3") // no UnityYAMLMerge in the Editor
	if !strings.Contains(m.toast.text, "install Unity") || g.merge[r.Path].Enabled {
		t.Fatalf("toast %q", m.toast.text)
	}
	m.popups = nil
	bin := yamlMergeIn(t, m, r.Version)
	pressDrain(m, "g")
	pressDrain(m, "3")
	want := gitsetup.Link{Project: ".", Editor: r.Version, Binary: bin}
	if st := g.merge[r.Path]; !st.Ours || st.Link != want {
		t.Fatalf("merge = %+v, want %+v", st, want)
	}
	if out := screenText(m); !strings.Contains(out, "Disable YAML merge tool") || !strings.Contains(out, "on · "+r.Version) {
		t.Fatalf("screen:\n%s", out)
	}
	pressDrain(m, "3")
	if g.merge[r.Path].Enabled || !strings.Contains(screenText(m), "Enable YAML merge tool") {
		t.Fatalf("still on: %+v", g.merge[r.Path])
	}
}

// When a project moves to another Editor, its smart merge follows.
func TestYAMLMergeFollowsTheProject(t *testing.T) {
	m := newTestModel(t)
	g := withGit(m)
	r := selectProject(t, m, "Space Shooter")
	g.Init(t.Context(), r.Path)
	bin := yamlMergeIn(t, m, r.Version)
	g.EnableMerge(t.Context(), r.Path, gitsetup.Link{Project: ".", Editor: "2022.3.62f1", Binary: "/old/UnityYAMLMerge"})
	drain(m, m.syncMergeCmd(m.rawProjects))
	if st := g.merge[r.Path]; st.Link.Editor != r.Version || st.Link.Binary != bin {
		t.Fatalf("merge = %+v", st)
	}
	if !strings.Contains(m.toast.text, "Space Shooter → Unity "+r.Version) {
		t.Fatalf("toast %q", m.toast.text)
	}
	// another project's setup, or someone else's, is left alone
	g.merge[r.Path] = gitsetup.MergeState{Enabled: true, Ours: true, Link: gitsetup.Link{Project: "Other", Editor: "x"}}
	drain(m, m.syncMergeCmd(m.rawProjects))
	if g.merge[r.Path].Link.Editor != "x" {
		t.Fatalf("moved another project's link: %+v", g.merge[r.Path])
	}
}

func TestNewProjectGitStep(t *testing.T) {
	m := newTestModel(t)
	f := useFakeCLI(t, m)
	g := withGit(m)
	yamlMergeIn(t, m, "6000.6.8f1")
	w := wizard(m, "G", t.TempDir(), "6000.6.8f1")
	m.newProjectOptions(w, "3d")
	if !strings.Contains(screenText(m), "New project (5/6)") {
		t.Fatalf("step 5:\n%s", screenText(m))
	}
	pressDrain(m, "enter")
	out := screenText(m)
	for _, want := range []string{"New project (6/6): git", "[✓] Initialize a git repository", "[✓] Add .gitignore",
		"[✓] Add .gitattributes", "[ ] Enable YAML merge tool"} {
		if !strings.Contains(out, want) {
			t.Fatalf("no %q:\n%s", want, out)
		}
	}
	// without a repository, the rest goes off and stays off
	press(m, "space")
	out = screenText(m)
	if !strings.Contains(out, "[ ] Add .gitignore") || !strings.Contains(out, "[ ] Enable YAML merge tool") {
		t.Fatalf("not unticked:\n%s", out)
	}
	press(m, "down", "space")
	if !strings.Contains(m.toast.text, "Initialize a git repository first") {
		t.Fatalf("toast %q", m.toast.text)
	}
	press(m, "up", "space") // back on, all but the merge tool
	if out := screenText(m); !strings.Contains(out, "[✓] Add .gitignore") || !strings.Contains(out, "[ ] Enable YAML merge tool") {
		t.Fatalf("not ticked back:\n%s", out)
	}
	press(m, "down", "down", "down", "space") // the merge tool too
	_, cmd := m.Update(keyMsg("enter"))
	drain(m, cmd)
	if len(f.Calls()) == 0 {
		t.Fatal("not created")
	}
	if root, _ := g.Root(t.Context(), w.path()); root != w.path() {
		t.Fatalf("no repository: %q", root)
	}
	if !g.Exists(gitsetup.GitignorePath(w.path())) || !g.Exists(gitsetup.AttributesPath(w.path())) || !g.merge[w.path()].Ours {
		t.Fatalf("files %v, merge %+v", g.files, g.merge)
	}
}

// A project created inside a repository uses it, unless asked for its own.
func TestNewProjectInARepository(t *testing.T) {
	m := newTestModel(t)
	useFakeCLI(t, m)
	g := withGit(m)
	parent := t.TempDir()
	g.Init(t.Context(), parent)
	w := wizard(m, "G", parent, "6000.6.8f1")
	m.newProjectOptions(w, "3d")
	pressDrain(m, "enter")
	out := screenText(m)
	if !strings.Contains(out, "[ ] Initialize a git repository") || !strings.Contains(out, "[✓] Add .gitignore") ||
		!strings.Contains(out, "[ ] Enable YAML merge tool") { // no UnityYAMLMerge in that Editor
		t.Fatalf("screen:\n%s", out)
	}
	_, cmd := m.Update(keyMsg("enter"))
	drain(m, cmd)
	if g.repos[w.path()] || !g.Exists(gitsetup.AttributesPath(parent)) || !g.Exists(gitsetup.GitignorePath(w.path())) {
		t.Fatalf("repos %v files %v", g.repos, g.files)
	}
}

// In a repository whose root has a .gitattributes, the wizard leaves that
// file alone unless ticked.
func TestNewProjectLeavesTheRepositorysAttributes(t *testing.T) {
	m := newTestModel(t)
	useFakeCLI(t, m)
	g := withGit(m)
	parent := t.TempDir()
	g.Init(t.Context(), parent)
	g.files[gitsetup.AttributesPath(parent)] = "*.dat binary\n"
	w := wizard(m, "G", parent, "6000.6.8f1")
	m.newProjectOptions(w, "3d")
	pressDrain(m, "enter")
	if out := screenText(m); !strings.Contains(out, "[ ] Add .gitattributes") || !strings.Contains(out, "[✓] Add .gitignore") {
		t.Fatalf("screen:\n%s", out)
	}
	_, cmd := m.Update(keyMsg("enter"))
	drain(m, cmd)
	if got := g.files[gitsetup.AttributesPath(parent)]; got != "*.dat binary\n" {
		t.Fatalf("the repository's .gitattributes changed: %q", got)
	}
}

// The wizard numbers its steps from the tools installed when it started:
// with git and the OpenUPM CLI, the packages step is the seventh.
func TestNewProjectStepsWithGitAndOpenUPM(t *testing.T) {
	m := newTestModel(t)
	withGit(m)
	m.openupm = openupmState{checked: true, path: "/usr/bin/openupm"}
	w := wizard(m, "G", t.TempDir(), "6000.6.8f1")
	for step, want := range map[string]string{stepName: "(1/7)", stepOptions: "(5/7)", stepGit: "(6/7)", stepPackages: "(7/7)"} {
		if got := w.step(step); got != "New project "+want {
			t.Errorf("%s: %q", step, got)
		}
	}
	m.newProjectOptions(w, "3d")
	pressDrain(m, "enter")
	press(m, "enter")
	if out := screenText(m); !strings.Contains(out, "New project (7/7): OpenUPM packages") {
		t.Fatalf("the last step:\n%s", out)
	}
}
