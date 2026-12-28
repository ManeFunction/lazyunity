package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/ManeFunction/lazyunity/internal/selfupdate"
)

// latestSelfMsg is the newest lazyunity that this one can update to.
type latestSelfMsg struct {
	version string
	err     error
}

// selfUpdatedMsg is the end of an update of lazyunity. version is what is
// installed now.
type selfUpdatedMsg struct {
	want, version string
	err           error
}

// latestSelfCmd asks for the newest lazyunity that this one can update to.
func (m *Model) latestSelfCmd() tea.Cmd {
	h := m.host
	return func() tea.Msg {
		v, err := h.LatestSelf(context.Background())
		return latestSelfMsg{version: v, err: err}
	}
}

// aboutRow shows the version of lazyunity, and updates it when a newer one is out.
func (m *Model) aboutRow() toolRow {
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
		run: func(m *Model) tea.Cmd { return m.updateSelf(in, v) }}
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

func (m *Model) updateSelf(in selfupdate.Install, v string) tea.Cmd {
	if m.refuseFake("updating lazyunity") || m.refuseWhileBusy("updating lazyunity") {
		return nil
	}
	if in.AfterExit() {
		if err := m.host.UpdateSelfAfterExit(in); err != nil {
			m.showError("Updating lazyunity", err)
			return nil
		}
		m.quit = true
		return nil
	}
	cmd, err := in.Command(v)
	if err != nil {
		m.showError("Updating lazyunity", err)
		return nil
	}
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		msg := selfUpdatedMsg{want: v, err: err}
		if err == nil {
			msg.version = selfupdate.Version(context.Background(), in.Exe)
		}
		return msg
	})
}

// onSelfUpdated quits for main to start the new version. A package manager may
// succeed with nothing new to install, when it gets releases later than GitHub.
func (m *Model) onSelfUpdated(msg selfUpdatedMsg) {
	switch {
	case msg.err != nil:
		m.toastf(toastError, "lazyunity was not updated: %v", msg.err)
	case msg.version == "":
		m.toastf(toastError, "The updated lazyunity does not start: %s", m.host.Self().Exe)
	case !selfupdate.Newer(msg.version, m.version):
		m.toastf(toastWarn, "%s is not there yet for the way lazyunity was installed: try again later", msg.want)
	default:
		m.updated = m.host.Self().Exe
		m.quit = true
	}
}

// Updated is the program of the new version, when lazyunity quit because it
// was updated, for main to start it; empty otherwise.
func (m *Model) Updated() string { return m.updated }
