package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/ManeFunction/lazyunity/internal/unitycli"
)

func selectEditor(t *testing.T, m *Model, version string) editorRow {
	t.Helper()
	for _, e := range m.editorsTab.Items() {
		if e.Version == version {
			m.editorsTab.SelectKey(e.Location)
			return e
		}
	}
	t.Fatalf("no editor %s", version)
	return editorRow{}
}

func TestDrillIntoModulesAndBack(t *testing.T) {
	m := newTestModel(t)
	press(m, "2")
	selectEditor(t, m, "6000.6.8f1")
	f := useFakeCLI(t, m)
	f.modules = fixture[unitycli.Module](t, "modules.json")
	_, cmd := m.Update(keyMsg("enter"))
	if !strings.Contains(screenText(m), "[2]─Editors > 6000.6.8f1") || !strings.Contains(screenText(m), "Loading modules…") {
		t.Fatalf("drilling in shows the Editor in the title while loading:\n%s", screenText(m))
	}
	drain(m, cmd)
	if !f.called("Modules", "6000.6.8f1", "x86_64") {
		t.Errorf("the modules of the selected Editor are asked for: %v", f.Calls())
	}
	out := screenText(m)
	for _, want := range []string{"Android Build Support", "Platforms", "Web Build Support", "[ ]", "Documentation"} {
		if !strings.Contains(out, want) {
			t.Errorf("modules should show %q:\n%s", want, out)
		}
	}
	tab, _, ok := m.modulesTab()
	if !ok {
		t.Fatal("no modules tab")
	}
	if first, _ := tab.Selected(); first.Category != "Platforms" {
		t.Errorf("platforms come first, got %q", first.Category)
	}
	if m.focusCtx() != ctxModules {
		t.Errorf("keys now act on modules: %v", m.focusCtx())
	}
	// switching tabs is off while drilled in; esc goes back
	press(m, "]")
	if m.panels[panelEditors].drill == nil {
		t.Error("] must not leave the modules")
	}
	press(m, "esc")
	if m.panels[panelEditors].drill != nil || !strings.Contains(screenText(m), "[2]─Installed Editors - Releases") {
		t.Error("esc should go back to the Editors")
	}
}

func TestModulesListFailureIsShown(t *testing.T) {
	m := newTestModel(t)
	press(m, "2")
	selectEditor(t, m, "6000.6.8f1")
	f := useFakeCLI(t, m)
	f.err["Modules"] = cliError(unitycli.ExitNetwork, "no network")
	_, cmd := m.Update(keyMsg("enter"))
	drain(m, cmd)
	if !strings.Contains(screenText(m), "Could not list the modules") {
		t.Errorf("screen:\n%s", screenText(m))
	}
}

func TestInstallAModuleFromTheModulesList(t *testing.T) {
	m := newTestModel(t)
	press(m, "2")
	selectEditor(t, m, "6000.6.8f1")
	f := useFakeCLI(t, m)
	f.modules = fixture[unitycli.Module](t, "modules.json")
	pct := 40.0
	f.frames = []unitycli.Frame{{Type: "progress", Pct: &pct, Message: "Downloading Android Build Support...", Phase: "download"}}
	_, cmd := m.Update(keyMsg("enter"))
	drain(m, cmd)
	tab, _, _ := m.modulesTab()
	tab.SelectKey("android")
	if sel, _ := tab.Selected(); sel.ID != "android" {
		t.Fatalf("selected %q", sel.ID)
	}
	cmd = m.keymap.lookup(ctxModules, "space").run(m)
	if len(m.tasks) != 1 || !strings.Contains(m.tasks[0].title, "Adding Android Build Support to Unity 6000.6.8f1") {
		t.Fatalf("a task should start: %v", m.tasks)
	}
	drain(m, cmd)
	if !f.called("InstallModules", "6000.6.8f1", "x86_64", []string{"android"}) {
		t.Errorf("calls: %v", f.Calls())
	}
	// the open modules list is refreshed afterwards
	if n := f.count("Modules", "6000.6.8f1", "x86_64"); n < 2 {
		t.Errorf("the module list should be reloaded after the install: %v", f.Calls())
	}
}

func TestInstallingAnInstalledModuleIsRefused(t *testing.T) {
	m := newTestModel(t)
	press(m, "2")
	selectEditor(t, m, "6000.6.8f1")
	f := useFakeCLI(t, m)
	f.modules = fixture[unitycli.Module](t, "modules.json")
	_, cmd := m.Update(keyMsg("enter"))
	drain(m, cmd)
	// the fixture has nothing installed: mark one as installed
	tab, _, _ := m.modulesTab()
	items := append(tab.Items()[:0:0], tab.Items()...)
	items[0].IsInstalled = true
	tab.SetItems(items)
	tab.Top()
	m.keymap.lookup(ctxModules, "space").run(m)
	if len(m.tasks) != 0 || !strings.Contains(screenText(m), "is already installed") {
		t.Errorf("screen:\n%s", screenText(m))
	}
	// and removing a module that is not installed
	tab.Bottom()
	m.keymap.lookup(ctxModules, "d").run(m)
	if len(m.popups) != 0 || !strings.Contains(screenText(m), "is not installed") {
		t.Errorf("screen:\n%s", screenText(m))
	}
}

func TestRemoveAModule(t *testing.T) {
	m := newTestModel(t)
	press(m, "2")
	selectEditor(t, m, "6000.6.8f1")
	f := useFakeCLI(t, m)
	f.modules = fixture[unitycli.Module](t, "modules.json")
	_, cmd := m.Update(keyMsg("enter"))
	drain(m, cmd)
	tab, _, _ := m.modulesTab()
	items := append(tab.Items()[:0:0], tab.Items()...)
	for i := range items {
		if items[i].ID == "webgl" {
			items[i].IsInstalled = true
		}
	}
	tab.SetItems(items)
	tab.SelectKey("webgl")
	m.keymap.lookup(ctxModules, "d").run(m)
	if len(m.popups) != 1 || !strings.Contains(screenText(m), "Remove Web Build Support") {
		t.Fatalf("a confirmation first:\n%s", screenText(m))
	}
	_, cmd = m.Update(keyMsg("enter"))
	drain(m, cmd)
	if !f.called("RemoveModules", "6000.6.8f1", "x86_64", []string{"webgl"}) {
		t.Errorf("calls: %v", f.Calls())
	}
}

func TestAddModulesFromTheEditorList(t *testing.T) {
	m := newTestModel(t)
	press(m, "2")
	selectEditor(t, m, "6000.6.8f1")
	f := useFakeCLI(t, m)
	f.modules = fixture[unitycli.Module](t, "modules.json")
	drain(m, m.keymap.lookup(ctxEditors, "a").run(m))
	menu, ok := m.popups[len(m.popups)-1].(*menuPopup)
	if !ok || !menu.multi {
		t.Fatalf("a multi-select menu of modules should open:\n%s", screenText(m))
	}
	if !strings.Contains(screenText(m), "Add modules to Unity 6000.6.8f1") || !strings.Contains(screenText(m), "Android Build Support") {
		t.Errorf("screen:\n%s", screenText(m))
	}
	// tick Android and iOS, in the order they appear
	for _, it := range menu.list.Items() {
		if it.label == "Android Build Support" || it.label == "iOS Build Support" {
			menu.list.SelectKey(it.id)
			press(m, "space")
		}
	}
	_, cmd := m.Update(keyMsg("enter"))
	drain(m, cmd)
	if !f.called("InstallModules", "6000.6.8f1", "x86_64", []string{"android", "ios"}) {
		t.Errorf("calls: %v", f.Calls())
	}
}

func TestAddPlatformFromTheProjectPlatformMenu(t *testing.T) {
	m := newTestModel(t)
	selectProject(t, m, "Space Shooter")
	f := useFakeCLI(t, m)
	f.modules = fixture[unitycli.Module](t, "modules.json")
	press(m, "p")
	menu := m.popups[0].(*menuPopup)
	menu.list.SelectKey("Add a platform module…")
	_, cmd := m.Update(keyMsg("enter"))
	drain(m, cmd)
	out := screenText(m)
	if !strings.Contains(out, "Android Build Support") || strings.Contains(out, "Documentation") {
		t.Errorf("only platforms are offered from here:\n%s", out)
	}
}

func TestNothingLeftToAdd(t *testing.T) {
	m := newTestModel(t)
	e := m.inv.editors()[0]
	m.onAddModules(addModulesMsg{ed: e, mods: nil})
	if len(m.popups) != 0 || !strings.Contains(screenText(m), "already installed") {
		t.Errorf("screen:\n%s", screenText(m))
	}
}

func TestInstallANewEditorEndToEnd(t *testing.T) {
	m := newTestModel(t)
	f := useFakeCLI(t, m)
	f.releaseModules = []unitycli.Module{
		{ID: "android", Name: "Android Build Support", Category: "Platforms", DownloadBytes: 1 << 30},
		{ID: "webgl", Name: "Web Build Support", Category: "Platforms", DownloadBytes: 1 << 29},
	}
	f.plan.TotalDownloadSize = 5996112104
	f.plan.Modules = append(f.plan.Modules, struct {
		ID           string `json:"id"`
		Name         string `json:"name"`
		DownloadSize int64  `json:"downloadSize"`
	}{ID: "webgl", Name: "Web Build Support"})
	pct := 10.0
	f.frames = []unitycli.Frame{{Type: "progress", Pct: &pct, Message: "Downloading Unity...", Phase: "download"}}
	f.editors = cliEditors(m)
	drain(m, m.installEditorFlow("6000.5.1f1", ""))
	menu, ok := m.popups[len(m.popups)-1].(*menuPopup)
	if !ok || !menu.multi || !strings.Contains(screenText(m), "Install Unity 6000.5.1f1: choose modules") {
		t.Fatalf("a module picker:\n%s", screenText(m))
	}
	if out := screenText(m); !strings.Contains(out, "Toggle: <space> | Confirm: <enter> | Cancel: <esc>") || strings.Contains(out, "│Platforms") {
		t.Errorf("the box under the picker shows its keys, not the category:\n%s", out)
	}
	menu.list.SelectKey("webgl")
	press(m, "space")
	_, cmd := m.Update(keyMsg("enter"))
	drain(m, cmd) // asks the CLI for the plan
	want := unitycli.InstallOptions{Version: "6000.5.1f1", Modules: []string{"webgl"}}
	if !f.called("PlanInstall", want) {
		t.Errorf("the plan is asked for the ticked modules: %v", f.Calls())
	}
	out := screenText(m)
	for _, want := range []string{"Install Unity 6000.5.1f1 and:", " - Web Build Support", "Download: 6.0 GB", "license terms"} {
		if !strings.Contains(out, want) {
			t.Errorf("the confirmation should contain %q:\n%s", want, out)
		}
	}
	if len(m.tasks) != 0 {
		t.Error("nothing is installed before the user confirms")
	}
	_, cmd = m.Update(keyMsg("enter")) // Install
	if len(m.tasks) != 1 || !strings.Contains(m.tasks[0].title, "Installing Unity 6000.5.1f1 + Web Build Support") {
		t.Fatalf("the install task: %v", m.tasks)
	}
	drain(m, cmd)
	if !f.called("Install", want) {
		t.Errorf("calls: %v", f.Calls())
	}
	if !f.called("Editors") {
		t.Error("the Editor list is refreshed when the install ends")
	}
	if !strings.Contains(screenText(m), "Installed Unity 6000.5.1f1") {
		t.Errorf("screen:\n%s", screenText(m))
	}
}

// An install that was stopped left part of its download in the cache: the
// confirmation says how much, since the CLI carries on from there.
func TestInstallConfirmationShowsTheCachedDownload(t *testing.T) {
	m := newTestModel(t)
	f := useFakeCLI(t, m)
	f.cache.Path = t.TempDir()
	if err := os.WriteFile(filepath.Join(f.cache.Path, "Unity-6000.5.1f1.tar.xz"), make([]byte, 2300), 0o644); err != nil {
		t.Fatal(err)
	}
	f.plan.TotalDownloadSize = 4100
	drain(m, m.planInstall(unitycli.InstallOptions{Version: "6000.5.1f1"}, nil))
	if out := screenText(m); !strings.Contains(out, "Downloaded: 2.3 of 4.1 kB (56%)") {
		t.Errorf("the confirmation should show the cached part:\n%s", out)
	}
	if !f.called("DownloadCache") {
		t.Errorf("the cache folder comes from the CLI: %v", f.Calls())
	}
}

func TestDownloadLine(t *testing.T) {
	for _, c := range []struct {
		total, cached int64
		want          string
	}{
		{4_100_000_000, 0, "Download: 4.1 GB."},
		{4_132_655_564, 2_325_821_862, "Downloaded: 2.3 of 4.1 GB (56%), the rest resumes from there."},
		{4_100_000_000, 512_000_000, "Downloaded: 512.0 MB of 4.1 GB (12%), the rest resumes from there."},
		{4_100_000_000, 4_100_000_000, "Downloaded: 4.1 GB, all of it."},
	} {
		if got := downloadLine(c.total, c.cached); got != c.want {
			t.Errorf("downloadLine(%d, %d) = %q, want %q", c.total, c.cached, got, c.want)
		}
	}
}

func TestInstallEditorAlreadyInstalled(t *testing.T) {
	m := newTestModel(t)
	useFakeCLI(t, m)
	if cmd := m.installEditorFlow("6000.6.8f1", ""); cmd != nil || !strings.Contains(screenText(m), "already installed") {
		t.Errorf("screen:\n%s", screenText(m))
	}
	// the CLI can also say so when asked for a plan
	m.toast = toast{}
	m.onPlan(planMsg{opts: unitycli.InstallOptions{Version: "6000.5.1f1"}, plan: unitycli.InstallPlan{AlreadyInstalled: true}})
	if len(m.popups) != 0 || !strings.Contains(screenText(m), "Unity 6000.5.1f1 is already installed") {
		t.Errorf("screen:\n%s", screenText(m))
	}
}

func TestInstallFailsWithoutAnEditorList(t *testing.T) {
	m := newTestModel(t)
	f := useFakeCLI(t, m)
	f.err["ReleaseModules"] = cliError(unitycli.ExitNotFound, "No such release")
	drain(m, m.installEditorFlow("9999.1.1f1", ""))
	if len(m.popups) != 1 || !strings.Contains(screenText(m), "No such release") {
		t.Errorf("screen:\n%s", screenText(m))
	}
}

func TestUninstallListsTheProjectsThatUseIt(t *testing.T) {
	m := newTestModel(t)
	press(m, "2")
	selectEditor(t, m, "2022.3.62f1") // Old Platformer uses it
	f := useFakeCLI(t, m)
	f.editors = cliEditors(m)
	press(m, "d")
	out := screenText(m)
	if len(m.popups) != 1 || !strings.Contains(out, "Uninstall Unity 2022.3.62f1") || !strings.Contains(out, "1 project use it: Old Platformer") {
		t.Fatalf("the confirmation names the projects:\n%s", out)
	}
	if len(f.Calls()) != 0 {
		t.Error("nothing runs before the user agrees")
	}
	_, cmd := m.Update(keyMsg("enter"))
	if tk := m.running(); tk == nil || !tk.keep {
		t.Error("an uninstall must not be cancellable: stopped halfway, it breaks the Editor")
	}
	drain(m, cmd)
	if !f.called("Uninstall", "2022.3.62f1", "x86_64") || !f.called("Editors") {
		t.Errorf("calls: %v", f.Calls())
	}
}

func TestUninstallDeclined(t *testing.T) {
	m := newTestModel(t)
	press(m, "2")
	selectEditor(t, m, "6000.6.8f1")
	f := useFakeCLI(t, m)
	press(m, "d", "esc")
	if len(f.Calls()) != 0 || len(m.popups) != 0 {
		t.Error("declining does nothing")
	}
}

func TestSetDefaultEditor(t *testing.T) {
	m := newTestModel(t)
	press(m, "2")
	selectEditor(t, m, "2022.3.62f1")
	f := useFakeCLI(t, m)
	f.editors = cliEditors(m)
	drain(m, m.keymap.lookup(ctxEditors, "space").run(m))
	if !f.called("SetDefaultEditor", "2022.3.62f1") || !strings.Contains(screenText(m), "Unity 2022.3.62f1 is now the default") {
		t.Errorf("calls: %v", f.Calls())
	}
}

// withUpdate tells the model that a newer patch of 2022.3.62f1 is out, and
// selects that Editor.
func withUpdate(t *testing.T, m *Model) *fakeCLI {
	t.Helper()
	f := useFakeCLI(t, m)
	f.editors = cliEditors(m)
	f.projects = m.rawProjects
	m.Update(editorUpdatesMsg{updates: []unitycli.EditorUpdate{
		{Current: "6000.6.8f1", Architecture: "x86_64"},
		{Current: "2022.3.62f1", Architecture: "x86_64", Target: "2022.3.70f1", Available: true},
	}})
	press(m, "2")
	selectEditor(t, m, "2022.3.62f1")
	return f
}

func TestEditorUpdateIsShownAndOnlyThenOnTheBottomLine(t *testing.T) {
	m := newTestModel(t)
	withUpdate(t, m)
	out := screenText(m)
	if !strings.Contains(out, "· update 2022.3.70f1 available ·") {
		t.Fatalf("the Editor's row names the newer patch:\n%s", out)
	}
	if !strings.Contains(out, "Update: U") {
		t.Errorf("the bottom line offers the update:\n%s", out)
	}
	selectEditor(t, m, "6000.6.8f1")
	if out := screenText(m); strings.Contains(out, "Update: U") {
		t.Errorf("an Editor with no newer patch offers no update:\n%s", out)
	}
	press(m, "U")
	if len(m.popups) != 0 {
		t.Error("u does nothing on an Editor with no newer patch")
	}
}

func TestEditorUpdateHiddenWhenTheNewPatchIsInstalled(t *testing.T) {
	m := newTestModel(t)
	useFakeCLI(t, m)
	m.Update(editorUpdatesMsg{updates: []unitycli.EditorUpdate{
		{Current: "2022.3.62f1", Architecture: "x86_64", Target: "6000.6.8f1", Available: true},
	}})
	if strings.Contains(screenText(m), "available") {
		t.Errorf("a patch that is installed is not offered:\n%s", screenText(m))
	}
}

// updateUpToConfirm goes through the update of 2022.3.62f1 to the install
// confirmation, and returns the command the Install answer gives.
func updateUpToConfirm(t *testing.T, m *Model, f *fakeCLI) tea.Cmd {
	t.Helper()
	f.modules = []unitycli.Module{
		{ID: "android", Name: "Android Build Support", Category: "Platforms", IsInstalled: true},
		{ID: "webgl", Name: "Web Build Support", Category: "Platforms"},
	}
	f.releaseModules = []unitycli.Module{
		{ID: "android", Name: "Android Build Support", Category: "Platforms", DownloadBytes: 1 << 30},
		{ID: "webgl", Name: "Web Build Support", Category: "Platforms", DownloadBytes: 1 << 29},
	}
	press(m, "U")
	if out := screenText(m); len(m.popups) != 1 || !strings.Contains(out, "Install Unity 2022.3.70f1, the newest patch") {
		t.Fatalf("u offers the newest patch:\n%s", out)
	}
	_, cmd := m.Update(keyMsg("enter"))
	drain(m, cmd)
	if !f.called("ReleaseModules", "2022.3.70f1") || !f.called("Modules", "2022.3.62f1", "x86_64") {
		t.Fatalf("the modules of both versions are listed: %v", f.Calls())
	}
	menu, ok := m.popups[len(m.popups)-1].(*menuPopup)
	if !ok || !menu.multi {
		t.Fatalf("a module picker:\n%s", screenText(m))
	}
	var ticked []string
	for _, it := range menu.picked() {
		ticked = append(ticked, it.id)
	}
	if strings.Join(ticked, ",") != "android" {
		t.Errorf("the old Editor's modules are ticked from the start, got %v", ticked)
	}
	_, cmd = m.Update(keyMsg("enter"))
	drain(m, cmd)
	want := unitycli.InstallOptions{Version: "2022.3.70f1", Architecture: "x86_64", Modules: []string{"android"}}
	if !f.called("PlanInstall", want) {
		t.Fatalf("the plan: %v", f.Calls())
	}
	if !strings.Contains(screenText(m), "Update Unity 2022.3.62f1 to 2022.3.70f1") {
		t.Errorf("the confirmation names the update:\n%s", screenText(m))
	}
	_, cmd = m.Update(keyMsg("enter")) // Install
	if len(m.tasks) != 1 {
		t.Fatalf("the install is queued: %v", m.tasks)
	}
	return cmd
}

func TestEditorUpdateEndToEnd(t *testing.T) {
	m := newTestModel(t)
	f := withUpdate(t, m)
	install := updateUpToConfirm(t, m, f)
	if !strings.Contains(screenText(m), "Uninstall Unity 2022.3.62f1 once") {
		t.Fatalf("asks about the old Editor:\n%s", screenText(m))
	}
	_, del := m.Update(keyMsg("enter"))
	if out := screenText(m); !strings.Contains(out, "Move projects to Unity 2022.3.70f1") || !strings.Contains(out, " - Old Platformer") {
		t.Fatalf("then about its projects:\n%s", out)
	}
	_, move := m.Update(keyMsg("enter"))
	if len(m.tasks) != 3 || m.tasks[1].waitFor != m.tasks[0] || m.tasks[2].waitFor != m.tasks[0] {
		t.Fatalf("the uninstall and the move wait for the install: %v", m.tasks)
	}
	if !strings.Contains(screenText(m), "queued, after") {
		t.Errorf("the queue says what they wait for:\n%s", screenText(m))
	}
	if r, _ := m.projectByPath(m.rawProjects[1].Path); r.Pending.Version != "" {
		t.Error("the projects move only once the install has succeeded")
	}
	drain(m, tea.Batch(install, del, move))
	if !f.called("Install", unitycli.InstallOptions{Version: "2022.3.70f1", Architecture: "x86_64", Modules: []string{"android"}}) ||
		!f.called("Uninstall", "2022.3.62f1", "x86_64") {
		t.Errorf("calls: %v", f.Calls())
	}
	calls := strings.Join(f.Calls(), "\n")
	if strings.Index(calls, "Uninstall") < strings.Index(calls, "Install {") {
		t.Errorf("the old Editor is uninstalled after the install: %v", f.Calls())
	}
	if r, _ := m.projectByPath(m.rawProjects[1].Path); r.Pending.Version != "2022.3.70f1" {
		t.Errorf("Old Platformer opens with the new patch: %+v", r.Pending)
	}
	if m.st.PendingFor(m.rawProjects[0].Path).Version != "" {
		t.Error("a project on another version is left alone")
	}
}

func TestEditorUpdateFollowUpsDroppedWhenTheInstallFails(t *testing.T) {
	m := newTestModel(t)
	f := withUpdate(t, m)
	f.err["Install"] = cliError(unitycli.ExitNetwork, "no network")
	install := updateUpToConfirm(t, m, f)
	_, del := m.Update(keyMsg("enter"))
	_, move := m.Update(keyMsg("enter"))
	drain(m, tea.Batch(install, del, move))
	if f.called("Uninstall", "2022.3.62f1", "x86_64") {
		t.Error("the old Editor stays when the new one did not install")
	}
	if r, _ := m.projectByPath(m.rawProjects[1].Path); r.Pending.Version != "" {
		t.Errorf("the projects stay too: %+v", r.Pending)
	}
	if len(m.tasks) != 0 {
		t.Errorf("the follow-ups are gone from the queue: %v", m.tasks)
	}
}

func TestEditorUpdateFollowUpsDeclined(t *testing.T) {
	m := newTestModel(t)
	f := withUpdate(t, m)
	install := updateUpToConfirm(t, m, f)
	press(m, "esc", "esc")
	if len(m.popups) != 0 || len(m.tasks) != 1 {
		t.Fatalf("only the install is queued: %v", m.tasks)
	}
	drain(m, install)
	if f.called("Uninstall", "2022.3.62f1", "x86_64") || m.st.PendingFor(m.rawProjects[1].Path).Version != "" {
		t.Errorf("declined follow-ups do not run: %v", f.Calls())
	}
}

func TestEditorCopyMenu(t *testing.T) {
	m := newTestModel(t)
	press(m, "2", "y")
	out := screenText(m)
	for _, want := range []string{"Version", "Editor path", "Folder", "6000.6.8f1"} {
		if !strings.Contains(out, want) {
			t.Errorf("should contain %q", want)
		}
	}
}

func TestReleasesLoadFilterAndPage(t *testing.T) {
	m := newTestModel(t)
	f := useFakeCLI(t, m)
	f.releases = map[string]unitycli.ReleasePage{
		releasesKey("tech", 0, 25): {Items: fixture[unitycli.Release](t, "releases.json"), NextOffset: 3},
		releasesKey("tech", 3, 25): {Items: []unitycli.Release{{Version: "2021.3.1f1", Architecture: "x86_64", Stream: "LTS", LTS: true}}},
		releasesKey("lts", 0, 25):  {Items: []unitycli.Release{{Version: "6000.0.85f2", Architecture: "x86_64", Stream: "LTS", LTS: true}}},
	}
	press(m, "2")
	cmd := m.switchTab(1)
	if !strings.Contains(screenText(m), "Loading releases…") {
		t.Error("the tab says it is loading")
	}
	drain(m, cmd)
	if m.releasesTab.Len() != 3 || m.releasesTab.nextOffset != 3 {
		t.Fatalf("%d releases, next offset %d", m.releasesTab.Len(), m.releasesTab.nextOffset)
	}
	if strings.Contains(screenText(m), "Loading releases…") {
		t.Error("loaded")
	}
	// moving to the end loads the next page
	drain(m, m.keymap.lookup(ctxReleases, "j").run(m))
	drain(m, m.keymap.lookup(ctxReleases, "j").run(m))
	if m.releasesTab.Len() != 4 || m.releasesTab.nextOffset != 0 {
		t.Errorf("the next page should be appended: %d releases, next offset %d (calls %v)", m.releasesTab.Len(), m.releasesTab.nextOffset, f.Calls())
	}
	// the stream filter starts the list over
	press(m, "ctrl+s")
	if !strings.Contains(screenText(m), "Release stream") {
		t.Fatal("stream menu")
	}
	_, cmd = m.Update(keyMsg("j")) // LTS is the second item
	_, cmd = m.Update(keyMsg("enter"))
	drain(m, cmd)
	if m.releasesTab.Len() != 1 || m.releasesTab.stream != "lts" || m.st.ReleaseStream != "lts" {
		t.Errorf("filtered: %d releases, stream %q, remembered %q (calls %v)", m.releasesTab.Len(), m.releasesTab.stream, m.st.ReleaseStream, f.Calls())
	}
	if item, _ := m.releasesTab.Selected(); item.Version != "6000.0.85f2" {
		t.Errorf("the list was replaced, got %q", item.Version)
	}
}

func TestReleasesStartOnSupported(t *testing.T) {
	m := newTestModel(t)
	if m.releasesTab.stream != "tech" {
		t.Errorf("a fresh install lists Supported releases, stream = %q", m.releasesTab.stream)
	}
	press(m, "2", "]", "ctrl+s")
	out := screenText(m)
	if !strings.Contains(out, "Supported") || strings.Contains(out, "Tech") {
		t.Errorf("the stream is called Supported:\n%s", out)
	}
	// "All" is remembered as such, not as the default
	m.st.SetStream("")
	if m.st.ReleaseStream != "all" || m.st.Stream() != "" {
		t.Errorf("all: %q %q", m.st.ReleaseStream, m.st.Stream())
	}
}

func TestReleasesFilterRowSearchesEveryPage(t *testing.T) {
	m := newTestModel(t)
	rel := func(v string) unitycli.Release {
		return unitycli.Release{Version: v, Architecture: "x86_64", Stream: "SUPPORTED"}
	}
	f := useFakeCLI(t, m)
	f.releases = map[string]unitycli.ReleasePage{
		releasesKey("tech", 0, 25):  {Items: []unitycli.Release{rel("6000.6.8f1"), rel("6000.6.7f1")}, NextOffset: 2},
		releasesKey("tech", 2, 200): {Items: []unitycli.Release{rel("6000.5.3f1")}, NextOffset: 3},
		releasesKey("tech", 3, 200): {Items: []unitycli.Release{rel("6000.4.1f1")}},
	}
	press(m, "2")
	drain(m, m.switchTab(1))
	out := screenText(m)
	if !strings.Contains(out, "Filter:") || !strings.Contains(out, "press / to type a version") {
		t.Fatalf("the Releases tab has a filter row:\n%s", out)
	}
	press(m, "/")
	if strings.Contains(screen(m)[len(screen(m))-1], "Filter:") {
		t.Error("the filter is typed in the tab, not on the bottom line")
	}
	for _, k := range []string{"6", "0", "0", "0", ".", "4"} {
		_, cmd := m.Update(keyMsg(k))
		drain(m, cmd)
	}
	if m.releasesTab.Len() != 1 || m.releasesTab.nextOffset != 0 {
		t.Fatalf("every page is searched: %d matches, next offset %d (calls %v)", m.releasesTab.Len(), m.releasesTab.nextOffset, f.Calls())
	}
	if r, _ := m.releasesTab.Selected(); r.Version != "6000.4.1f1" {
		t.Errorf("match = %q", r.Version)
	}
	press(m, "enter")
	if m.filter.active || m.releasesTab.filter() != "6000.4" || !strings.Contains(screenText(m), "6000.4") {
		t.Errorf("enter keeps the filter:\n%s", screenText(m))
	}
}

func TestReleasesShowWhenMoreIsLoading(t *testing.T) {
	m := newTestModel(t)
	press(m, "2", "]")
	m.releasesTab.busy = true
	if !strings.Contains(screenText(m), "loading more") {
		t.Errorf("a line under the list says more is loading:\n%s", screenText(m))
	}
	m.releasesTab.busy = false
	if strings.Contains(screenText(m), "loading more") || !strings.Contains(screenText(m), "Supported") {
		t.Errorf("then names the stream:\n%s", screenText(m))
	}
}

func TestReleasesInstallAlreadyInstalled(t *testing.T) {
	m := newTestModel(t)
	m.releasesTab.onPage(m, releasesMsg{stream: m.releasesTab.stream, page: unitycli.ReleasePage{Items: []unitycli.Release{
		{Version: "6000.6.8f1", Architecture: "x86_64", Stream: "SUPPORTED", Installed: true},
	}}})
	press(m, "2", "]")
	m.keymap.lookup(ctxReleases, "enter").run(m)
	if !strings.Contains(screenText(m), "already installed") || len(m.popups) != 0 {
		t.Errorf("screen:\n%s", screenText(m))
	}
	if !strings.Contains(screenText(m), "✓ installed") {
		t.Error("installed releases are marked in the list")
	}
}

func TestStreamLabels(t *testing.T) {
	m := newTestModel(t)
	cases := map[string]string{"LTS": "LTS", "BETA": "Beta", "ALPHA": "Alpha", "TECH": "Supported", "SUPPORTED": "Supported", "weird": "Weird", "": ""}
	for in, want := range cases {
		if got, _ := m.th.streamLabel(unitycli.Release{Stream: in}); got != want {
			t.Errorf("streamLabel(%q) = %q, want %q", in, got, want)
		}
	}
	if got, _ := m.th.streamLabel(unitycli.Release{Stream: "X", LTS: true}); got != "LTS" {
		t.Errorf("a release flagged LTS is labelled LTS: %q", got)
	}
}

func TestCompleteDirKeepsTilde(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if err := os.Mkdir(filepath.Join(home, "Projects"), 0o755); err != nil {
		t.Fatal(err)
	}
	got := completeDir("~/Pro")
	want := filepath.FromSlash("~/Projects/")
	if len(got) != 1 || got[0] != want {
		t.Errorf("completeDir = %q, want %q", got, want)
	}
}

func TestCleanDownloadCache(t *testing.T) {
	info := unitycli.CacheInfo{Path: "/home/u/.config/unityhub/downloads", SizeBytes: 1509051525, FileCount: 3}

	m := newTestModel(t)
	press(m, "2")
	f := useFakeCLI(t, m)
	f.cache = info
	_, cmd := m.Update(keyMsg("ctrl+x"))
	drain(m, cmd)
	out := screenText(m)
	for _, want := range []string{"Clean download cache", "3 files", "1.5 GB", "/home/u/.config/unityhub/downloads"} {
		if !strings.Contains(out, want) {
			t.Errorf("the confirmation should show %q:\n%s", want, out)
		}
	}
	if _, ok := m.popups[len(m.popups)-1].(*confirmPopup); !ok {
		t.Fatalf("ctrl+x asks first")
	}
	_, cmd = m.Update(keyMsg("enter"))
	drain(m, cmd)
	if len(m.popups) != 0 || !strings.Contains(screenText(m), "Freed 1.5 GB") || !f.called("CleanDownloadCache") {
		t.Errorf("confirming cleans the cache:\n%s", screenText(m))
	}

	// the Releases tab has the key too; an empty cache needs no popup
	m = newTestModel(t)
	press(m, "2")
	press(m, "2")
	if m.focusCtx() != ctxReleases {
		t.Fatalf("context = %v, want releases", m.focusCtx())
	}
	f = useFakeCLI(t, m)
	f.cache = unitycli.CacheInfo{Path: info.Path}
	_, cmd = m.Update(keyMsg("ctrl+x"))
	drain(m, cmd)
	if len(m.popups) != 0 || !strings.Contains(screenText(m), "The download cache is empty") {
		t.Errorf("an empty cache is only reported:\n%s", screenText(m))
	}

	// not while an install is downloading into it
	m = newTestModel(t)
	press(m, "2")
	useFakeCLI(t, m)
	m.enqueue(&task{title: "Installing", do: func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }})
	if cmd := m.cleanCacheFlow(); cmd != nil || !strings.Contains(screenText(m), "Wait for the tasks to finish") {
		t.Errorf("cleaning while busy is refused:\n%s", screenText(m))
	}
	m.cancelTasks()

	// the Projects panel keeps C for cleaning a project
	if a := m.keymap.lookup(ctxProjects, "C"); a == nil || a.id != "projects.clean" {
		t.Errorf("C in Projects = %v", a)
	}
	for _, c := range []ctxID{ctxEditors, ctxModules, ctxReleases} {
		if a := m.keymap.lookup(c, "ctrl+x"); a == nil || a.name() != "cleanCache" {
			t.Errorf("ctrl+x in %s = %v", c.group(), a)
		}
	}
	// C on the Releases tab compiles the release line's changes
	if a := m.keymap.lookup(ctxReleases, "C"); a == nil || a.id != "releases.compiled" {
		t.Errorf("C in Releases = %v", a)
	}
}

func TestStreamMenuStartsOnTheCurrentStream(t *testing.T) {
	for stream, label := range map[string]string{"lts": "LTS", "": "All", "tech": "Supported"} {
		m := newTestModel(t)
		m.releasesTab.stream = stream
		m.streamMenu()
		menu := m.popups[len(m.popups)-1].(*menuPopup)
		if it, _ := menu.list.Selected(); it.label != label || it.right != "current" {
			t.Errorf("stream %q: the cursor starts on %q (%q), want %q marked current", stream, it.label, it.right, label)
		}
	}
}

func TestRefreshReloadsTheReleases(t *testing.T) {
	m := newTestModel(t)
	f := useFakeCLI(t, m)
	f.releases = map[string]unitycli.ReleasePage{
		releasesKey("tech", 0, 25): {Items: fixture[unitycli.Release](t, "releases.json"), NextOffset: 3},
	}
	if cmd := m.releasesTab.refresh(m); cmd != nil {
		t.Error("releases never looked at are not loaded by a refresh")
	}
	press(m, "2")
	drain(m, m.switchTab(1))
	drain(m, m.reload(srcAll))
	if n := f.count("Releases", "tech", 0, 25); n != 2 {
		t.Errorf("R loads the first page again: %d loads (%v)", n, f.Calls())
	}
	if m.releasesTab.Len() != 3 || m.releasesTab.nextOffset != 3 {
		t.Errorf("the list starts over: %d releases, next offset %d", m.releasesTab.Len(), m.releasesTab.nextOffset)
	}
}

// A page asked for before the stream changed is dropped when it arrives.
func TestReleasesDropAPageOfAnotherStream(t *testing.T) {
	m := newTestModel(t)
	f := useFakeCLI(t, m)
	f.releases = map[string]unitycli.ReleasePage{
		releasesKey("tech", 0, 25): {Items: fixture[unitycli.Release](t, "releases.json")},
		releasesKey("lts", 0, 25):  {Items: []unitycli.Release{{Version: "6000.0.85f2", Stream: "LTS", LTS: true}}},
	}
	press(m, "2")
	stale := m.switchTab(1) // the Supported page is on its way...
	drain(m, m.releasesTab.restart(m, "lts"))
	drain(m, stale) // ...and arrives after the switch to LTS
	if m.releasesTab.Len() != 1 || m.releasesTab.stream != "lts" {
		t.Errorf("only the LTS page is shown: %d releases of %q", m.releasesTab.Len(), m.releasesTab.stream)
	}
}
