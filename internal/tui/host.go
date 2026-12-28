package tui

import (
	"context"
	"errors"
	"net/http"
	"os/exec"

	tea "charm.land/bubbletea/v2"

	"github.com/ManeFunction/lazyunity/internal/config"
	"github.com/ManeFunction/lazyunity/internal/github"
	"github.com/ManeFunction/lazyunity/internal/gitsetup"
	"github.com/ManeFunction/lazyunity/internal/issues"
	"github.com/ManeFunction/lazyunity/internal/launch"
	"github.com/ManeFunction/lazyunity/internal/openupm"
	"github.com/ManeFunction/lazyunity/internal/releasenotes"
	"github.com/ManeFunction/lazyunity/internal/selfupdate"
	"github.com/ManeFunction/lazyunity/internal/unitycli"
)

// host is what the interface does to the machine around it, other than
// through the Unity CLI: it starts the programs that outlive lazyunity, and it
// runs the OpenUPM CLI. machine is the real one; the tests record instead.
type host interface {
	OpenURL(url string) error
	// OpenFolder shows dir in the file manager; tmpl is os.openFolder.
	OpenFolder(tmpl, dir string) error
	// StartEditor starts a Unity Editor on a project, without the Unity CLI.
	StartEditor(exe, project, buildTarget string) error
	// Edit opens path in a code editor, as launch.Edit does.
	Edit(tmpl, path, dir string, getenv func(string) string) (*exec.Cmd, error)
	// FindOpenUPM looks for the OpenUPM CLI and asks for its version. path is
	// "" when it is not installed.
	FindOpenUPM(ctx context.Context) (path, version string)
	// LatestOpenUPM asks where src is now: the newest version in the npm
	// registry, or the commit the repository's branch points to.
	LatestOpenUPM(ctx context.Context, src config.OpenUPM) (string, error)
	// LatestVerifiedCLI asks Unity's CDN for the newest Unity CLI release in
	// the verified range; ok is false when it could not tell.
	LatestVerifiedCLI(ctx context.Context) (v unitycli.Version, ok bool)
	// OpenIssues asks GitHub how many issues of lazyunity are open.
	OpenIssues(ctx context.Context) (int, error)
	// LatestSelf asks for the newest lazyunity that this one can update to.
	LatestSelf(ctx context.Context) (string, error)
	// Self is how the running lazyunity was installed.
	Self() selfupdate.Install
	// SelfUpdateCommand is the process that updates lazyunity to version, to be
	// run with the terminal handed over.
	SelfUpdateCommand(version string) (*exec.Cmd, error)
	// VerifySelfUpdate checks that the command left a lazyunity newer than was.
	VerifySelfUpdate(ctx context.Context, was, want string) error
	// UpdateSelfAfterExit opens a window that updates lazyunity once it quits.
	UpdateSelfAfterExit() error
	// AddPackages adds packages to the project in dir with the OpenUPM CLI.
	AddPackages(ctx context.Context, exe, dir string, packages []string) error
	// RemovePackages removes packages from the project in dir with the OpenUPM CLI.
	RemovePackages(ctx context.Context, exe, dir string, packages []string) error
	// ReadPackages reads the packages the project in dir has.
	ReadPackages(dir string) (installedPackages, error)
	// LookupPackage asks the OpenUPM registry for a package.
	LookupPackage(ctx context.Context, id string) (openupm.Package, error)
	// ReleaseNotes reads the release notes of an Editor version.
	ReleaseNotes(ctx context.Context, version string) (releasenotes.Notes, error)
	// ReleaseNotesBetween reads the notes of every release after from, up to
	// to, of the same release line, newest first.
	ReleaseNotesBetween(ctx context.Context, from, to string) ([]releasenotes.Notes, error)
	// ReleaseLine reads the notes that make up a release: its line's .0f1 and
	// every patch after it, up to the release, oldest first.
	ReleaseLine(ctx context.Context, version string) ([]releasenotes.Notes, error)
	// Git is what the Git tools run on; ok is false when git is not installed.
	Git() (g gitOps, ok bool)
}

// machine is the host lazyunity runs on.
type machine struct {
	env   unitycli.Env
	notes *releasenotes.Client
	// self is told at the start: a binary replaced since has no path anymore
	self selfupdate.Install
}

func newMachine(env unitycli.Env) machine {
	return machine{env: env, notes: &releasenotes.Client{}, self: selfupdate.Current(env.GOOS)}
}

func (h machine) ReleaseNotes(ctx context.Context, version string) (releasenotes.Notes, error) {
	return h.notes.Version(ctx, version)
}

func (h machine) ReleaseNotesBetween(ctx context.Context, from, to string) ([]releasenotes.Notes, error) {
	return h.notes.Between(ctx, from, to)
}

func (h machine) ReleaseLine(ctx context.Context, version string) ([]releasenotes.Notes, error) {
	return h.notes.Line(ctx, version)
}

func (machine) ReadPackages(dir string) (installedPackages, error) { return readInstalled(dir) }

func (h machine) OpenURL(url string) error { return launch.OpenURL(h.env.GOOS, url) }

func (h machine) OpenFolder(tmpl, dir string) error { return launch.OpenFolder(h.env.GOOS, tmpl, dir) }

func (h machine) StartEditor(exe, project, buildTarget string) error {
	return launch.Editor(exe, project, buildTarget)
}

func (h machine) Edit(tmpl, path, dir string, getenv func(string) string) (*exec.Cmd, error) {
	return launch.Edit(h.env.GOOS, tmpl, path, dir, getenv)
}

func (h machine) FindOpenUPM(ctx context.Context) (string, string) {
	path, err := openupm.Find(h.env.LookPath, h.env.Home)
	if err != nil {
		return "", ""
	}
	return path, openupm.Version(ctx, path)
}

func (h machine) LatestVerifiedCLI(ctx context.Context) (unitycli.Version, bool) {
	return unitycli.LatestVerified(ctx, nil)
}

func (h machine) OpenIssues(ctx context.Context) (int, error) {
	return issues.CountOpen(ctx, nil, "", github.Repo)
}

func (h machine) LatestSelf(ctx context.Context) (string, error) { return h.self.Latest(ctx) }

func (h machine) Self() selfupdate.Install { return h.self }

func (h machine) SelfUpdateCommand(version string) (*exec.Cmd, error) { return h.self.Command(version) }

func (h machine) VerifySelfUpdate(ctx context.Context, was, want string) error {
	return h.self.Verify(ctx, was, want)
}

func (h machine) UpdateSelfAfterExit() error { return h.self.StartAfterExit() }

func (h machine) LatestOpenUPM(ctx context.Context, src config.OpenUPM) (string, error) {
	tool := "npm"
	if !src.FromRegistry() {
		tool = "git"
	}
	exe, err := h.env.LookPath(tool)
	if err != nil {
		return "", err
	}
	if src.FromRegistry() {
		return openupm.LatestRelease(ctx, exe)
	}
	return openupm.LatestCommit(ctx, exe, src.Repo, src.Ref)
}

func (h machine) AddPackages(ctx context.Context, exe, dir string, packages []string) error {
	return openupm.Add(ctx, exe, dir, packages)
}

func (h machine) RemovePackages(ctx context.Context, exe, dir string, packages []string) error {
	return openupm.Remove(ctx, exe, dir, packages)
}

func (h machine) LookupPackage(ctx context.Context, id string) (openupm.Package, error) {
	return openupm.Lookup(ctx, http.DefaultClient, openupm.Registry, id)
}

func (h machine) Git() (gitOps, bool) {
	exe, err := h.env.LookPath("git")
	if err != nil {
		return nil, false
	}
	return gitsetup.Git{Exe: exe}, true
}

// edit opens path in the code editor: os.edit from config.yml, started on its
// own, or else $VISUAL or $EDITOR, run in dir with the terminal handed over.
// noEditor runs when none is set; done, if not nil, is the message once a
// terminal editor has quit. An editor started on its own cannot be waited
// for, so done then comes when lazyunity's terminal is focused again: the
// user is back from the editor.
func (m *Model) edit(path, dir string, noEditor func(m *Model), done tea.Msg) tea.Cmd {
	cmd, err := m.host.Edit(m.cfg.OS.Edit, path, dir, m.getenv)
	switch {
	case errors.Is(err, launch.ErrNoEditor):
		noEditor(m)
		return nil
	case err != nil:
		m.toastf(toastError, "Could not start the editor: %v", err)
		return nil
	case cmd == nil: // started on its own
		m.onFocus = done
		return nil
	}
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		if err != nil {
			return errorMsg{what: "Editor", err: err}
		}
		return done
	})
}

// getenv reads an environment variable of the machine lazyunity runs on.
func (m *Model) getenv(key string) string { return m.env.Getenv(key) }
