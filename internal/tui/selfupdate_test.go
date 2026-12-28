package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/ManeFunction/lazyunity/internal/selfupdate"
)

// withSelfUpdate is a model of 0.2.0 that found 0.3.0, installed with method.
func withSelfUpdate(t *testing.T, method selfupdate.Method) *Model {
	t.Helper()
	m := newTestModel(t)
	m.version = "0.2.0"
	h := recorder(m)
	h.latestSelf, h.self = "0.3.0", selfupdate.Install{Method: method, Exe: "/bin/lazyunity"}
	drain(m, m.reload(srcSelfUpdate))
	return m
}

func TestAboutRowShowsAnUpdate(t *testing.T) {
	m := newTestModel(t)
	m.version = "0.2.0"
	h := recorder(m)
	plain := "lazyunity 0.2.0 · by Mane Function"
	for _, c := range []struct{ latest, want string }{
		{"", plain}, // offline
		{"0.2.0", plain},
		{"0.1.0", plain}, // a build ahead of the releases
		{"0.3.0", "0.2.0 · update available: 0.3.0 · enter to update"},
		{"", "0.2.0 · update available: 0.3.0 · enter to update"}, // a failed check keeps it
		{"0.2.0", plain},
	} {
		h.latestSelf = c.latest
		drain(m, m.reload(srcSelfUpdate))
		if got := m.aboutRow().status; got != c.want {
			t.Errorf("GitHub has %q: %q", c.latest, got)
		}
	}
	if m.launchLoads()&srcSelfUpdate == 0 {
		t.Error("the check runs at launch")
	}
}

func TestSelfUpdateInPlace(t *testing.T) {
	m := withSelfUpdate(t, selfupdate.Homebrew)
	selectTool(t, m, "about")
	press(m, "enter")
	if out := screenText(m); !strings.Contains(out, "Update to 0.3.0") || !strings.Contains(out, "brew upgrade") {
		t.Fatalf("the menu names the command:\n%s", out)
	}
	h := recorder(m)
	if cmd := m.updateSelf("0.3.0"); cmd == nil || m.quit || !slices.Equal(h.selfUpdates, []string{"0.3.0"}) {
		t.Fatalf("the update runs with the terminal handed over: %v", h.selfUpdates)
	}

	end := m.verifySelfUpdate("0.3.0")
	m.Update(end(errors.New("exit status 1")))
	if m.quit || !strings.Contains(m.toast.text, "not updated: exit status 1") {
		t.Errorf("a failed update stays: %q", m.toast.text)
	}
	h.verifySelf = fmt.Errorf("0.3.0 %w", selfupdate.ErrNotYet)
	m.Update(end(nil))
	if m.quit || !strings.Contains(m.toast.text, "0.3.0 is not there yet") {
		t.Errorf("a package manager that is behind: %q", m.toast.text)
	}
	h.verifySelf = errors.New("does not start")
	m.Update(end(nil))
	if m.quit || !strings.Contains(m.toast.text, "does not start") {
		t.Errorf("a broken update stays: %q", m.toast.text)
	}
	h.verifySelf = nil
	m.Update(end(nil))
	if !m.quit || m.Next().Exec != "/bin/lazyunity" {
		t.Errorf("updated, main starts the new one: quit=%v %q", m.quit, m.Next().Exec)
	}
}

func TestSelfUpdateAfterExit(t *testing.T) {
	m := withSelfUpdate(t, selfupdate.Scoop)
	recorder(m).err = errors.New("no powershell")
	m.updateSelf("0.3.0")
	if m.quit {
		t.Error("without the window, lazyunity stays open")
	}
	m.popups = nil
	recorder(m).err = nil
	selectTool(t, m, "about")
	press(m, "enter", "enter")
	if !m.quit || m.Next() != (Next{}) || len(recorder(m).selfUpdates) != 2 {
		t.Errorf("it quits for the window to update it: quit=%v, started %v", m.quit, recorder(m).selfUpdates)
	}
}

func TestSelfUpdateOfASourceBuild(t *testing.T) {
	m := withSelfUpdate(t, selfupdate.Unknown)
	selectTool(t, m, "about")
	press(m, "enter", "enter")
	if m.quit || len(recorder(m).selfUpdates) != 0 {
		t.Error("a build from source is not updated")
	}
}

func TestSelfUpdateWaitsForTasks(t *testing.T) {
	m := withSelfUpdate(t, selfupdate.Scoop)
	m.tasks = []*task{{title: "Installing", status: taskRunning}}
	if m.updateSelf("0.3.0"); m.quit || len(recorder(m).selfUpdates) != 0 {
		t.Error("no update while a task runs")
	}
}

func TestSelfUpdateEndsWhileATaskRuns(t *testing.T) {
	m := withSelfUpdate(t, selfupdate.Homebrew)
	m.tasks = []*task{{title: "Installing", status: taskRunning}}
	m.Update(selfUpdatedMsg{})
	if m.quit || !strings.Contains(m.aboutRow().status, "enter to restart") {
		t.Fatalf("a task that started meanwhile goes on: quit=%v, %q", m.quit, m.aboutRow().status)
	}
	runToolRow(m, "about")
	if m.quit || len(m.popups) != 1 || !strings.Contains(screenText(m), "cancels it") {
		t.Fatalf("restarting over a task should be confirmed:\n%s", screenText(m))
	}
	m.popups, m.tasks = nil, nil
	runToolRow(m, "about")
	if !m.quit || m.Next().Exec != "/bin/lazyunity" {
		t.Errorf("once idle, enter starts the new version: quit=%v, %+v", m.quit, m.Next())
	}
}
