package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"

	"github.com/ManeFunction/lazyunity/internal/gitsetup"
	"github.com/ManeFunction/lazyunity/internal/unity"
	"github.com/ManeFunction/lazyunity/internal/unitycli"
)

// gitOps is what the Git tools do to a repository. realGit runs git; the
// fake mode and the tests keep it in memory.
type gitOps interface {
	// Root is the top folder of the repository dir is in, "" when none.
	Root(ctx context.Context, dir string) (string, error)
	Init(ctx context.Context, dir string) error
	Merge(ctx context.Context, repo string) (gitsetup.MergeState, error)
	EnableMerge(ctx context.Context, repo string, l gitsetup.Link) error
	DisableMerge(ctx context.Context, repo string) error
	// WriteGitignore and WriteAttributes write the templates, as gitsetup's
	// functions do, and say how many lines they wrote or added.
	WriteGitignore(project string, replace bool) (int, error)
	WriteAttributes(repo string, replace bool) (int, error)
	Exists(path string) bool
}

// realGit is gitOps on the machine.
type realGit struct{ gitsetup.Git }

func (realGit) WriteGitignore(project string, replace bool) (int, error) {
	return gitsetup.WriteGitignore(project, replace)
}

func (realGit) WriteAttributes(repo string, replace bool) (int, error) {
	return gitsetup.WriteAttributes(repo, replace)
}

func (realGit) Exists(path string) bool { _, err := os.Stat(path); return err == nil }

// memGit is gitOps in memory, for the fake mode and the tests.
type memGit struct {
	mu    sync.Mutex
	repos map[string]bool
	files map[string]string
	merge map[string]gitsetup.MergeState
	err   error // what every change answers
}

func newMemGit() *memGit {
	return &memGit{repos: map[string]bool{}, files: map[string]string{}, merge: map[string]gitsetup.MergeState{}}
}

func (g *memGit) Root(_ context.Context, dir string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for d := filepath.Clean(dir); ; d = filepath.Dir(d) {
		if g.repos[d] {
			return d, nil
		}
		if filepath.Dir(d) == d {
			return "", nil
		}
	}
}

func (g *memGit) Init(_ context.Context, dir string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.err == nil {
		g.repos[filepath.Clean(dir)] = true
	}
	return g.err
}

func (g *memGit) Merge(_ context.Context, repo string) (gitsetup.MergeState, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.merge[repo], nil
}

func (g *memGit) EnableMerge(_ context.Context, repo string, l gitsetup.Link) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.err == nil {
		g.merge[repo] = gitsetup.MergeState{Enabled: true, Ours: true, Link: l}
	}
	return g.err
}

func (g *memGit) DisableMerge(_ context.Context, repo string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.err == nil {
		delete(g.merge, repo)
	}
	return g.err
}

func (g *memGit) WriteGitignore(project string, replace bool) (int, error) {
	return g.write(gitsetup.GitignorePath(project), gitsetup.Gitignore, replace, gitsetup.IgnoreStyle)
}

func (g *memGit) WriteAttributes(repo string, replace bool) (int, error) {
	return g.write(gitsetup.AttributesPath(repo), gitsetup.Gitattributes, replace, gitsetup.AttributesStyle)
}

// write adds the lines a file lacks, or replaces it, as gitsetup.Apply does.
func (g *memGit) write(path, content string, replace bool, s gitsetup.Style) (int, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.err != nil {
		return 0, g.err
	}
	old := g.files[path]
	if replace {
		old = ""
	}
	text, n := gitsetup.AddMissing(old, content, s)
	g.files[path] = text
	return n, nil
}

func (g *memGit) Exists(path string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	_, ok := g.files[path]
	return ok
}

// ---- the binary -----------------------------------------------------------------

// yamlMerge is the UnityYAMLMerge of an installed Editor, or "".
func (m *Model) yamlMerge(version string) string {
	ed := m.editorFor(version)
	if ed == nil {
		return ""
	}
	dir := ed.Dir
	if dir == "" {
		dir = unity.VersionDir(unity.NormalizeLocation(ed.Location, m.goos), m.goos)
	}
	if m.fake != nil {
		return filepath.Join(dir, "UnityYAMLMerge") // nothing is on the disk in the fake mode
	}
	return gitsetup.Find(m.goos, dir)
}

// ---- the popup ------------------------------------------------------------------

// gitInfo is what the Git tools popup shows about a project.
type gitInfo struct {
	root       string // "" when the project is in no repository
	gitignore  bool   // the project folder has a .gitignore
	attributes bool   // the root has a .gitattributes
	merge      gitsetup.MergeState
	rel        string // the project folder, relative to root
}

type gitInfoMsg struct {
	row  projectRow
	info gitInfo
	err  error
}

// gitDoneMsg is the end of a change the Git tools made; the popup opens
// again on it.
type gitDoneMsg struct {
	row      projectRow
	what, ok string
	err      error
}

// mergeSyncMsg says which projects' smart merge now uses another Editor.
type mergeSyncMsg struct{ moved []string }

// git is the machine's git, or nil with a toast when there is none.
func (m *Model) git() gitOps {
	g, ok := m.host.Git()
	if !ok {
		m.toastf(toastWarn, "git is not installed, or not on the PATH")
		return nil
	}
	return g
}

func readGitInfo(ctx context.Context, g gitOps, project string) (gitInfo, error) {
	root, err := g.Root(ctx, project)
	if err != nil || root == "" {
		return gitInfo{}, err
	}
	info := gitInfo{root: root, rel: gitsetup.ProjectRel(root, project),
		gitignore:  g.Exists(gitsetup.GitignorePath(project)),
		attributes: g.Exists(gitsetup.AttributesPath(root))}
	info.merge, err = g.Merge(ctx, root)
	return info, err
}

// gitTools opens the Git tools popup of a project, once git has answered.
func (m *Model) gitTools(r projectRow) tea.Cmd {
	if r.Missing {
		m.toastf(toastError, "The folder of %s is gone: %s", r.name(), displayPath(r.Path))
		return nil
	}
	g := m.git()
	if g == nil {
		return nil
	}
	return func() tea.Msg {
		info, err := readGitInfo(context.Background(), g, r.Path)
		return gitInfoMsg{row: r, info: info, err: err}
	}
}

func (m *Model) onGitInfo(msg gitInfoMsg) {
	if msg.err != nil {
		m.showError("Reading the git repository of "+msg.row.name(), msg.err)
		return
	}
	m.push(m.gitMenu(msg.row, msg.info))
}

const (
	gitDescIgnore = "Ignores what Unity generates (Library, Temp, Logs, UserSettings, Builds), IDE files " +
		"(.idea, .vscode, .vs, *.csproj, *.sln) and OS clutter (.DS_Store, Thumbs.db, desktop.ini). " +
		"Goes into the project folder."
	gitDescAttributes = "Keeps LF line endings in the repository and gives Windows checkouts CRLF. Marks textures, audio, video, 3D models, fonts, archives and libraries as binary. " +
		"Goes into the repository root."
	gitDescMerge = "Git merges scenes, prefabs and other Unity YAML with UnityYAMLMerge from the project's Editor."
)

func (m *Model) gitMenu(r projectRow, info gitInfo) *menuPopup {
	var items []menuItem
	noRepo := ""
	if info.root == "" {
		noRepo = "Initialize a git repository first"
		items = append(items, menuItem{id: "init", label: "Initialize a git repository", key: "i",
			desc: "Runs git init in " + displayPath(r.Path) + ". The project is in no git repository yet.",
			run:  func(m *Model) tea.Cmd { return m.gitInit(r) }})
	}
	state := func(have bool) string {
		if info.root == "" {
			return ""
		}
		if have {
			return "present"
		}
		return "missing"
	}
	items = append(items,
		menuItem{id: "ignore", label: "Add .gitignore", key: "1", right: state(info.gitignore), desc: gitDescIgnore,
			disabled: noRepo, run: func(m *Model) tea.Cmd { return m.gitAddIgnore(r, info) }},
		menuItem{id: "attributes", label: "Add .gitattributes", key: "2", right: state(info.attributes), desc: gitDescAttributes,
			disabled: noRepo, run: func(m *Model) tea.Cmd { return m.gitAddAttributes(r, info) }},
	)
	merge := menuItem{id: "merge", key: "3", disabled: noRepo, desc: gitDescMerge}
	if info.merge.Enabled {
		merge.label = "Disable YAML merge tool"
		merge.right = "on"
		if info.merge.Ours && info.merge.Link.Editor != "" {
			merge.right = "on · " + info.merge.Link.Editor
		}
		merge.run = func(m *Model) tea.Cmd { return m.gitDisableMerge(r, info) }
	} else {
		merge.label = "Enable YAML merge tool"
		if info.root != "" {
			merge.right = "off"
		}
		merge.run = func(m *Model) tea.Cmd { return m.gitEnableMerge(r, info) }
		if noRepo == "" && m.yamlMerge(r.Version) == "" {
			merge.disabled = fmt.Sprintf("UnityYAMLMerge comes with the Editor: install Unity %s first", r.Version)
		}
	}
	items = append(items, merge)
	title := "Git tools · " + r.name()
	menu := newMenu(title, items)
	menu.wanted = 56
	return menu
}

// gitRun runs a change of the Git tools in the background.
func (m *Model) gitRun(r projectRow, what, ok string, f func(ctx context.Context) error) tea.Cmd {
	return func() tea.Msg {
		return gitDoneMsg{row: r, what: what, ok: ok, err: f(context.Background())}
	}
}

func (m *Model) onGitDone(msg gitDoneMsg) tea.Cmd {
	if msg.err != nil {
		m.showError(msg.what, msg.err)
		return nil
	}
	m.toastf(toastOK, "%s", msg.ok)
	return m.gitTools(msg.row) // the popup again, up to date
}

func (m *Model) gitInit(r projectRow) tea.Cmd {
	g := m.git()
	if g == nil {
		return nil
	}
	return m.gitRun(r, "git init", "Initialized a git repository in "+displayPath(r.Path),
		func(ctx context.Context) error { return g.Init(ctx, r.Path) })
}

// gitWrite writes a template with write, asking first when the file is there.
func (m *Model) gitWrite(r projectRow, name, path string, have bool, write func(g gitOps, replace bool) (int, error)) tea.Cmd {
	g := m.git()
	if g == nil {
		return nil
	}
	run := func(replace bool) func(*Model) tea.Cmd {
		return func(m *Model) tea.Cmd {
			return func() tea.Msg {
				n, err := write(g, replace)
				ok := "Wrote " + displayPath(path)
				switch {
				case !replace && have && n == 0:
					ok = name + " already has every line"
				case !replace && have:
					ok = fmt.Sprintf("Added %d lines to %s", n, displayPath(path))
				}
				return gitDoneMsg{row: r, what: "Writing " + name, ok: ok, err: err}
			}
		}
	}
	if !have {
		return run(false)(m)
	}
	m.push(&confirmPopup{
		title: name + " is there", yes: "Add missing lines",
		message: displayPath(path) + " exists. Add only the lines it lacks, or replace the whole file?",
		onYes:   run(false),
		onNo:    func(m *Model) tea.Cmd { return m.gitTools(r) }, // back to the popup
		extra:   []confirmKey{{key: "r", label: "Replace", run: run(true)}},
	})
	return nil
}

func (m *Model) gitAddIgnore(r projectRow, info gitInfo) tea.Cmd {
	return m.gitWrite(r, ".gitignore", gitsetup.GitignorePath(r.Path), info.gitignore,
		func(g gitOps, replace bool) (int, error) { return g.WriteGitignore(r.Path, replace) })
}

func (m *Model) gitAddAttributes(r projectRow, info gitInfo) tea.Cmd {
	return m.gitWrite(r, ".gitattributes", gitsetup.AttributesPath(info.root), info.attributes,
		func(g gitOps, replace bool) (int, error) { return g.WriteAttributes(info.root, replace) })
}

func (m *Model) mergeLink(r projectRow, root string) (gitsetup.Link, bool) {
	bin := m.yamlMerge(r.Version)
	return gitsetup.Link{Project: gitsetup.ProjectRel(root, r.Path), Editor: r.Version, Binary: bin}, bin != ""
}

func (m *Model) gitEnableMerge(r projectRow, info gitInfo) tea.Cmd {
	g := m.git()
	if g == nil {
		return nil
	}
	l, ok := m.mergeLink(r, info.root)
	if !ok {
		m.toastf(toastWarn, "UnityYAMLMerge comes with the Editor: install Unity %s first", r.Version)
		return nil
	}
	return m.gitRun(r, "Setting up the YAML merge tool",
		fmt.Sprintf("YAML merge tool on (%s). Commit .gitattributes.", r.Version),
		func(ctx context.Context) error { return g.EnableMerge(ctx, info.root, l) })
}

func (m *Model) gitDisableMerge(r projectRow, info gitInfo) tea.Cmd {
	g := m.git()
	if g == nil {
		return nil
	}
	return m.gitRun(r, "Turning off the YAML merge tool", "YAML merge tool off",
		func(ctx context.Context) error { return g.DisableMerge(ctx, info.root) })
}

// ---- following the project's Editor -----------------------------------------

// syncMergeCmd points the smart merge of each project's repository at the
// UnityYAMLMerge of the Editor the project uses now, when lazyunity set it
// up for that project and the project moved to another installed Editor.
func (m *Model) syncMergeCmd(ps []unitycli.Project) tea.Cmd {
	g, ok := m.host.Git()
	if !ok {
		return nil
	}
	type want struct {
		r   projectRow
		bin string
	}
	var todo []want
	for _, p := range ps {
		if m.missing[p.Path] {
			continue
		}
		if bin := m.yamlMerge(p.Version); bin != "" {
			todo = append(todo, want{projectRow{Project: p}, bin})
		}
	}
	if len(todo) == 0 {
		return nil
	}
	return func() tea.Msg {
		ctx := context.Background()
		var moved []string
		for _, w := range todo {
			root, err := g.Root(ctx, w.r.Path)
			if err != nil || root == "" {
				continue
			}
			st, err := g.Merge(ctx, root)
			rel := gitsetup.ProjectRel(root, w.r.Path)
			if err != nil || !st.Ours || st.Link.Project != rel {
				continue
			}
			if st.Link.Editor == w.r.Version && st.Link.Binary == filepath.ToSlash(w.bin) {
				continue
			}
			l := gitsetup.Link{Project: rel, Editor: w.r.Version, Binary: w.bin}
			if g.EnableMerge(ctx, root, l) == nil {
				moved = append(moved, fmt.Sprintf("%s → Unity %s", w.r.name(), w.r.Version))
			}
		}
		return mergeSyncMsg{moved: moved}
	}
}

func (m *Model) onMergeSync(msg mergeSyncMsg) {
	if len(msg.moved) > 0 {
		m.toastf(toastInfo, "YAML merge tool follows %s", strings.Join(msg.moved, ", "))
	}
}

// ---- new projects -----------------------------------------------------------------

// newGit is what the new project wizard does with git.
type newGit struct {
	init, ignore, attributes, merge bool
	// root is the repository the parent folder is in, "" when none.
	root string
	bin  string // UnityYAMLMerge of the project's Editor
}

func (n newGit) any() bool { return n.init || n.ignore || n.attributes || n.merge }

// apply runs the git steps on the new project in dir.
func (n newGit) apply(ctx context.Context, g gitOps, dir, version string) error {
	root := n.root
	if n.init {
		if err := g.Init(ctx, dir); err != nil {
			return err
		}
		root = dir
	}
	if root == "" {
		return nil
	}
	if n.ignore {
		if _, err := g.WriteGitignore(dir, false); err != nil {
			return err
		}
	}
	if n.attributes {
		if _, err := g.WriteAttributes(root, false); err != nil {
			return err
		}
	}
	if n.merge && n.bin != "" {
		l := gitsetup.Link{Project: gitsetup.ProjectRel(root, dir), Editor: version, Binary: n.bin}
		if err := g.EnableMerge(ctx, root, l); err != nil {
			return err
		}
	}
	return nil
}
