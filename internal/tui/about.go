package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/ManeFunction/lazyunity/internal/github"
)

const (
	authorName  = "Ilia Petrov-Komotskii (Mane Function)"
	repoURL     = github.URL
	issuesURL   = repoURL + "/issues"
	newIssueURL = issuesURL + "/new"
	sponsorURL  = "https://github.com/sponsors/ManeFunction"
)

// openURL opens a web page in the browser.
func (m *Model) openURL(url string) tea.Cmd {
	if err := m.host.OpenURL(url); err != nil {
		m.toastf(toastError, "Could not open the browser: %v", err)
		return nil
	}
	m.toastf(toastInfo, "Opened %s", url)
	return nil
}

// openIssuesMsg is what GitHub said about the open issues of lazyunity.
type openIssuesMsg struct {
	n   int
	err error
}

// openIssuesCmd asks GitHub how many issues of lazyunity are open.
func (m *Model) openIssuesCmd() tea.Cmd {
	h := m.host
	return func() tea.Msg {
		n, err := h.OpenIssues(context.Background())
		return openIssuesMsg{n: n, err: err}
	}
}

// issuesRow is the Tools tab's row that opens a new issue on GitHub.
func (m *Model) issuesRow() toolRow {
	status := "new issue on GitHub · enter to open"
	if m.openIssues >= 0 {
		status = fmt.Sprintf("Unresolved issues: %d · enter to open", m.openIssues)
	}
	return toolRow{id: "issues", label: "Report issue", status: status,
		run: func(m *Model) tea.Cmd { return m.openURL(newIssueURL) }}
}
