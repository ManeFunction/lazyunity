package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/ManeFunction/lazyunity/internal/config"
	"github.com/ManeFunction/lazyunity/internal/gitsetup"
	"github.com/ManeFunction/lazyunity/internal/unitycli"
)

// newProject is the state of the "new project" wizard: its steps, and what
// they have chosen so far. Each step is a popup; Esc anywhere cancels.
type newProject struct {
	// steps are the wizard's steps, in order, which depend on the tools
	// installed when it started.
	steps []string
	// git is the machine's git, nil when there is none: no git step.
	git gitOps
	// openupm is the OpenUPM CLI, "" when there is none: no packages step.
	openupm string

	name    string
	parent  string
	version string
	opts    unitycli.CreateOptions
	ng      newGit   // what to do with git
	adds    []string // the OpenUPM packages to add, with pinned versions
}

// The steps of the wizard.
const (
	stepName     = "name"
	stepFolder   = "folder"
	stepEditor   = "editor"
	stepTemplate = "template"
	stepOptions  = "options"
	stepGit      = "git"
	stepPackages = "packages"
)

// newWizard starts the wizard's state, with the steps the installed tools
// allow.
func (m *Model) newWizard() newProject {
	w := newProject{steps: []string{stepName, stepFolder, stepEditor, stepTemplate, stepOptions}, openupm: m.openupm.path}
	if g, ok := m.host.Git(); ok {
		w.git = g
		w.steps = append(w.steps, stepGit)
	}
	if w.openupm != "" {
		w.steps = append(w.steps, stepPackages)
	}
	return w
}

// step is the title of a step: "New project (3/6)".
func (w newProject) step(name string) string {
	return fmt.Sprintf("New project (%d/%d)", slices.Index(w.steps, name)+1, len(w.steps))
}

func (w newProject) path() string { return filepath.Join(w.parent, w.name) }

type templatesMsg struct {
	wiz   newProject
	items []unitycli.Template
	err   error
}

func (m *Model) startNewProject() tea.Cmd {
	if !m.needCLI() {
		return nil
	}
	if len(m.inv.editors()) == 0 {
		m.toastf(toastWarn, "Install a Unity Editor first")
		return m.showReleases()
	}
	w := m.newWizard()
	m.push(&promptPopup{
		title: w.step(stepName), label: "Name of the project:", in: newInput(""),
		validate: validateProjectName,
		onSubmit: func(m *Model, name string) tea.Cmd {
			w.name = name
			m.newProjectLocation(w)
			return nil
		},
	})
	return nil
}

// validateProjectName rejects names that are not a single, plain folder name.
func validateProjectName(name string) string {
	switch {
	case name == "":
		return "Give the project a name"
	case name == "." || name == "..":
		return "That is not a usable name"
	case strings.ContainsAny(name, `/\`):
		return "A name cannot contain / or \\"
	case strings.ContainsAny(name, `<>:"|?*`) || strings.ContainsRune(name, 0):
		return `A name cannot contain < > : " | ? *`
	case strings.TrimSpace(name) != name || strings.HasSuffix(name, "."):
		return "A name cannot start with a space or end with a space or dot"
	case strings.HasPrefix(name, "-"):
		// the name is a positional argument of the CLI, which would read it as an option
		return "A name cannot start with -"
	}
	return ""
}

func (m *Model) newProjectLocation(w newProject) {
	p := &promptPopup{
		title: w.step(stepFolder), label: "Create it in this folder:",
		in:       newInput(displayPath(m.projectsDir()) + string(filepath.Separator)),
		complete: completeDir,
		validate: func(text string) string {
			if why := validNewFolder(text); why != "" {
				return why
			}
			if _, err := os.Stat(filepath.Join(config.ExpandHome(text), w.name)); err == nil {
				return "There is already something called " + w.name + " there"
			}
			return ""
		},
	}
	p.onSubmit = func(m *Model, text string) tea.Cmd {
		w.parent = filepath.Clean(config.ExpandHome(text))
		return m.withFolder(w.parent, p, func(m *Model) tea.Cmd {
			m.newProjectEditor(w)
			return nil
		})
	}
	m.push(p)
}

func (m *Model) newProjectEditor(w newProject) {
	var items []menuItem
	pick := ""
	for _, e := range m.inv.editors() {
		tags := []string{}
		if e.Default {
			tags = append(tags, "default")
			pick = e.Version
		}
		if e.LTS {
			tags = append(tags, "LTS")
		}
		v := e.Version
		items = append(items, menuItem{
			label: e.Version, right: strings.Join(tags, ", "),
			run: func(m *Model) tea.Cmd {
				w := w
				w.version = v
				return m.loadTemplatesCmd(w)
			},
		})
	}
	menu := newMenu(w.step(stepEditor)+": Unity version", items)
	menu.wanted = 44
	menu.list.SelectKey(pick) // start on the default Editor
	m.push(menu)
}

func (m *Model) loadTemplatesCmd(w newProject) tea.Cmd {
	return m.withCLI(func(c unityCLI) tea.Cmd {
		m.toastf(toastInfo, "Looking up templates…")
		return func() tea.Msg {
			items, err := c.Templates(context.Background(), w.version)
			return templatesMsg{wiz: w, items: items, err: err}
		}
	})
}

func (m *Model) onTemplates(msg templatesMsg) {
	if msg.err != nil {
		m.showError("Listing templates", msg.err)
		return
	}
	if len(msg.items) == 0 {
		m.toastf(toastWarn, "Unity %s has no project templates installed", msg.wiz.version)
		return
	}
	var items []menuItem
	for _, t := range msg.items {
		tpl := t
		name := t.DisplayName
		if name == "" {
			name = t.Name
		}
		items = append(items, menuItem{
			label: name, right: t.Version, desc: t.Name,
			run: func(m *Model) tea.Cmd { m.newProjectOptions(msg.wiz, tpl.Name); return nil },
		})
	}
	menu := newMenu(msg.wiz.step(stepTemplate)+": template", items)
	menu.wanted = 44
	m.push(menu)
}

func (m *Model) newProjectOptions(w newProject, template string) {
	const (
		optCloud       = "cloud"
		optRecommended = "recommended"
	)
	items := []menuItem{
		{id: optCloud, label: "Link to Unity Cloud", desc: "Create a Unity Cloud project for it. Needs you to be signed in."},
		{id: optRecommended, label: "Add Unity's recommended packages and settings", desc: "Without this, the project is just the template.", checked: true},
	}
	menu := newMenu(w.step(stepOptions)+": options", items)
	menu.multi = true
	menu.wanted = 56
	menu.submit = func(m *Model, picked []menuItem) tea.Cmd {
		w.opts = unitycli.CreateOptions{
			Name: w.name, ParentDir: w.parent, EditorVersion: w.version, Template: template,
			Cloud: unitycli.CloudOff, Bare: true, Open: true,
		}
		for _, p := range picked {
			switch p.id {
			case optCloud:
				w.opts.Cloud = unitycli.CloudNew
			case optRecommended:
				w.opts.Bare = false
			}
		}
		if w.git != nil {
			return m.readNewProjectGit(w)
		}
		return m.newProjectPackages(w)
	}
	m.push(menu)
}

// newGitInfo is what the git step needs to know of the parent folder.
type newGitInfo struct {
	root       string // the repository the parent folder is in, "" when none
	attributes bool   // that repository's root has a .gitattributes
	bin        string // UnityYAMLMerge of the project's Editor
}

// readNewProjectGit asks git about the parent folder, in the background, then
// shows the git step.
func (m *Model) readNewProjectGit(w newProject) tea.Cmd {
	g, goos, dir := w.git, m.goos, m.editorDir(w.version)
	return func() tea.Msg {
		root, err := g.Root(context.Background(), w.parent)
		info := newGitInfo{root: root, bin: g.FindYAMLMerge(goos, dir)}
		if root != "" {
			info.attributes = g.Exists(gitsetup.AttributesPath(root))
		}
		return thenMsg{run: func(m *Model) tea.Cmd {
			if err != nil {
				m.showError("Reading the git repository of "+displayPath(w.parent), err)
				return nil
			}
			m.newProjectGit(w, info)
			return nil
		}}
	}
}

// newProjectGit is the git step: a repository and the Git tools' three files
// and settings. Without a repository to put them in, the three are locked.
func (m *Model) newProjectGit(w newProject, info newGitInfo) {
	const (
		optInit       = "init"
		optIgnore     = "ignore"
		optAttributes = "attributes"
		optMerge      = "merge"
	)
	const needRepo = "Tick Initialize a git repository first"
	root, bin := info.root, info.bin
	initItem := menuItem{id: optInit, label: "Initialize a git repository", checked: root == "",
		desc: "Runs git init in the new project's folder."}
	if root != "" {
		initItem.desc = displayPath(w.parent) + " is already in the git repository " + displayPath(root) +
			". Leave this off to use it, or tick it to give the project its own repository."
	}
	items := []menuItem{
		initItem,
		{id: optIgnore, label: "Add .gitignore", checked: true, desc: gitDescIgnore},
		{id: optAttributes, label: "Add .gitattributes", checked: true, desc: gitDescAttributes},
		{id: optMerge, label: "Enable YAML merge tool", desc: gitDescMerge},
	}
	if info.attributes {
		// the repository's own file: changing it is for the user to choose
		items[2].checked = false
		items[2].desc = displayPath(gitsetup.AttributesPath(root)) + " is there. Tick this to add the lines it lacks, " +
			"before its own rules, so that those still win."
	}
	if bin == "" {
		items[3].disabled = "UnityYAMLMerge is not in Unity " + w.version
	}
	menu := newMenu(w.step(stepGit)+": git", items)
	menu.multi = true
	menu.wanted = 56
	// with no repository to go into, the other three are off and locked;
	// with one, they unlock, and all but the YAML merge tool are ticked
	lock := func(items []menuItem, on bool) {
		if root != "" {
			return
		}
		for i := range items {
			if items[i].id == optInit || items[i].disabled != "" {
				continue
			}
			if on {
				items[i].locked, items[i].checked = "", items[i].id != optMerge
			} else {
				items[i].locked, items[i].checked = needRepo, false
			}
		}
	}
	lock(items, initItem.checked)
	menu.list.SetItems(items)
	menu.onToggle = func(items []menuItem, id string, on bool) {
		if id == optInit {
			lock(items, on)
		}
	}
	menu.submit = func(m *Model, picked []menuItem) tea.Cmd {
		w.ng = newGit{root: root, bin: bin}
		for _, p := range picked {
			switch p.id {
			case optInit:
				w.ng.init = true
			case optIgnore:
				w.ng.ignore = true
			case optAttributes:
				w.ng.attributes = true
			case optMerge:
				w.ng.merge = true
			}
		}
		return m.newProjectPackages(w)
	}
	m.push(menu)
}

// newProjectPackages is the OpenUPM step, when the OpenUPM CLI is installed,
// and then the project is created.
func (m *Model) newProjectPackages(w newProject) tea.Cmd {
	if w.openupm == "" {
		return m.createProject(w)
	}
	m.push(m.packagesPicker(w.step(stepPackages)+": OpenUPM packages", installedPackages{}, func(m *Model, add, _ []string) tea.Cmd {
		w.adds = add
		return m.createProject(w)
	}))
	return nil
}

// createProject creates the project, then sets up git as w.ng says. With
// packages, they are added with the OpenUPM CLI before the Editor opens, so
// Unity resolves everything at once.
func (m *Model) createProject(w newProject) tea.Cmd {
	return m.withCLI(func(c unityCLI) tea.Cmd { return m.queueCreate(c, w) })
}

func (m *Model) queueCreate(c unityCLI, w newProject) tea.Cmd {
	h := m.host
	opts, packages := w.opts, w.adds
	open := opts.Open
	if len(packages) > 0 {
		opts.Open = false
	}
	return m.enqueue(&task{
		title: "Creating " + w.name,
		label: "create " + w.name,
		works: []string{workProject(w.path())},
		msg:   "Unity is creating the project; it opens when ready",
		do: func(ctx context.Context) error {
			if err := c.CreateProject(ctx, opts); err != nil {
				return err
			}
			if w.git != nil && w.ng.any() {
				if err := w.ng.apply(ctx, w.git, w.path(), w.version); err != nil {
					return fmt.Errorf("the project was created, but setting up git failed: %w", err)
				}
			}
			if len(packages) == 0 {
				return nil
			}
			if err := h.AddPackages(ctx, w.openupm, w.path(), packages); err != nil {
				return fmt.Errorf("the project was created, but the OpenUPM packages were not added: %w", err)
			}
			if open {
				_, err := c.Open(ctx, unitycli.OpenOptions{Project: w.path(), EditorVersion: w.version})
				return err
			}
			return nil
		},
		after: func(m *Model, err error) tea.Cmd {
			if err == nil {
				m.toastf(toastOK, "Created %s", w.name)
				m.selectAfterLoad = w.path()
			}
			return m.loadProjectsCmd()
		},
	})
}
