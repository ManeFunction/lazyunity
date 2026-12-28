package tui

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/ManeFunction/lazyunity/internal/selfupdate"
)

// latestSelfMsg is the newest lazyunity that this one can update to.
type latestSelfMsg struct {
	version string
	err     error
}

// selfUpdatedMsg is the end of an update of lazyunity; err is why there is no
// new version to start.
type selfUpdatedMsg struct{ err error }

// latestSelfCmd asks for the newest lazyunity that this one can update to.
func (m *Model) latestSelfCmd() tea.Cmd {
	h := m.host
	return func() tea.Msg {
		v, err := h.LatestSelf(context.Background())
		return latestSelfMsg{version: v, err: err}
	}
}

// aboutRow shows the version of lazyunity, and updates it when a newer one is
// out, or restarts it once it was updated.
func (m *Model) aboutRow() toolRow {
	if m.selfPending {
		return toolRow{id: "about", label: "About", tone: toneWarn, status: "updated · enter to restart in the new version",
			run: func(m *Model) tea.Cmd { return m.askRelaunch("start the new version") }}
	}
	if m.selfUpdate != "" {
		return toolRow{id: "about", label: "About", tone: toneWarn,
			status: m.version + " · update available: " + m.selfUpdate + " · enter to update",
			run:    func(m *Model) tea.Cmd { m.selfUpdateMenu(); return nil }}
	}
	return toolRow{id: "about", label: "About", status: "lazyunity " + m.version + " · by Mane Function",
		run: func(m *Model) tea.Cmd { m.aboutPopup(); return nil }}
}

// selfUpdateMenu offers the update, the way lazyunity was installed.
func (m *Model) selfUpdateMenu() {
	in, v := m.host.Self(), m.selfUpdate
	update := menuItem{label: "Update to " + v,
		run: func(m *Model) tea.Cmd { return m.updateSelf(v) }}
	switch {
	case in.Method == selfupdate.Unknown:
		update.disabled = "lazyunity cannot tell how it was installed, or was built from source: update it the way you installed it"
	case in.AfterExit():
		update.desc = "Closes lazyunity and runs " + in.Describe(v) + " in a new window."
	default:
		update.desc = "Runs " + in.Describe(v) + ", then starts lazyunity again."
	}
	m.push(newMenu("lazyunity "+v+" is out", []menuItem{
		update,
		{label: "What's new", desc: "Opens the release page in the browser.",
			run: func(m *Model) tea.Cmd { return m.openURL(selfupdate.Releases + "/tag/v" + v) }},
		{label: "About lazyunity", run: func(m *Model) tea.Cmd { m.aboutPopup(); return nil }},
	}))
}

func (m *Model) updateSelf(v string) tea.Cmd {
	if m.refuseFake("updating lazyunity") || m.refuseWhileBusy("updating lazyunity") {
		return nil
	}
	if m.host.Self().AfterExit() {
		if err := m.host.UpdateSelfAfterExit(); err != nil {
			m.showError("Updating lazyunity", err)
			return nil
		}
		m.quit = true
		return nil
	}
	cmd, err := m.host.SelfUpdateCommand(v)
	if err != nil {
		m.showError("Updating lazyunity", err)
		return nil
	}
	return tea.ExecProcess(cmd, m.verifySelfUpdate(v))
}

// verifySelfUpdate handles the end of the command that updates lazyunity to v.
func (m *Model) verifySelfUpdate(v string) tea.ExecCallback {
	h, was := m.host, m.version
	return func(err error) tea.Msg {
		if err == nil {
			err = h.VerifySelfUpdate(context.Background(), was, v)
		}
		return selfUpdatedMsg{err: err}
	}
}

// onSelfUpdated relaunches lazyunity in the new version. A task may have
// started while the new version was checked: then the About row restarts it.
func (m *Model) onSelfUpdated(msg selfUpdatedMsg) {
	switch {
	case errors.Is(msg.err, selfupdate.ErrNotYet):
		m.toastf(toastWarn, "%v: try again later", msg.err)
	case msg.err != nil:
		m.toastf(toastError, "lazyunity was not updated: %v", msg.err)
	default:
		m.selfPending = true
		if m.busy() {
			m.refreshTools()
			m.toastf(toastInfo, "lazyunity is updated: restart from Tools › About to use the new version")
			return
		}
		m.relaunch()
	}
}
