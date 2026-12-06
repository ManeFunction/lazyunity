package tui

import (
	"cmp"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// popup is a box drawn over the interface that takes the keyboard while it is open.
type popup interface {
	// update handles a message. next, if not nil, runs after the popup has been
	// closed (when done is true), so it may open another popup.
	update(m *Model, msg tea.Msg) (next func(*Model) tea.Cmd, done bool)
	// view draws the whole box, border included.
	view(m *Model) string
	// layers draws the box and, apart, what goes right under it (a menu
	// item's description). reserve is the height to keep free under the box
	// when it is placed, so that it does not move as below changes.
	layers(m *Model) (box, below string, reserve int)
	// click handles a click on a row of the box, 0 being the first row inside
	// the border. It answers as update does.
	click(m *Model, row int) (next func(*Model) tea.Cmd, done bool)
}

// boxWidth picks a popup width: wanted, but within the screen and at least min.
func (m *Model) boxWidth(wanted, minW int) int {
	return clamp(wanted, minW, max(m.w-4, minW))
}

// ---- confirm -------------------------------------------------------------

// confirmPopup asks a yes-or-no question.
type confirmPopup struct {
	title   string
	message string
	yes     string // label of the yes answer, "Yes" by default
	no      string // label of the no answer, "Cancel" by default
	danger  bool
	// warning, when set, follows the message after a blank line: its label
	// in red, then its text.
	warning *popupWarning
	onYes   func(m *Model) tea.Cmd
	onNo    func(m *Model) tea.Cmd
	// extra are more answers, each on a key of its own, shown between yes
	// and no.
	extra []confirmKey
}

// popupWarning is a labelled warning under a popup's message.
type popupWarning struct {
	label, text string
}

// confirmKey is an extra answer of a confirmPopup.
type confirmKey struct {
	key, label string
	run        func(m *Model) tea.Cmd
}

func (p *confirmPopup) update(m *Model, msg tea.Msg) (func(*Model) tea.Cmd, bool) {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil, false
	}
	switch k.String() {
	case "enter", "y":
		return p.onYes, true
	case "esc", "n", "q":
		return p.onNo, true
	}
	for _, x := range p.extra {
		if k.String() == x.key {
			return x.run, true
		}
	}
	return nil, false
}

func (p *confirmPopup) layers(m *Model) (string, string, int)          { return p.view(m), "", 0 }
func (p *confirmPopup) click(*Model, int) (func(*Model) tea.Cmd, bool) { return nil, false }

func (p *confirmPopup) view(m *Model) string {
	th := m.th
	w := m.boxWidth(64, 36)
	lines := wrapText(p.message, w-4)
	yes := p.yes
	if yes == "" {
		yes = "Yes"
	}
	no := p.no
	if no == "" {
		no = "Cancel"
	}
	keys := th.OptionsText.Render("enter") + ": " + yes + "   "
	for _, x := range p.extra {
		keys += th.OptionsText.Render(x.key) + ": " + x.label + "   "
	}
	keys += th.OptionsText.Render("esc") + ": " + no
	body := make([]string, 0, len(lines)+2)
	for _, l := range lines {
		body = append(body, " "+th.Bold.Render(l))
	}
	if wn := p.warning; wn != nil {
		body = append(body, "")
		for i, l := range wrapText(wn.label+" "+wn.text, w-4) {
			if i == 0 && strings.HasPrefix(l, wn.label) {
				body = append(body, " "+th.Error.Render(wn.label)+th.Bold.Render(strings.TrimPrefix(l, wn.label)))
				continue
			}
			body = append(body, " "+th.Bold.Render(l))
		}
	}
	body = append(body, "", " "+keys)
	t := th
	if p.danger {
		cp := *th
		cp.ActiveBorder = lipgloss.NewStyle().Foreground(lipgloss.Color("1")).Bold(true)
		t = &cp
	}
	return t.renderFrame(frame{w: w, h: len(body) + 2, tabs: []string{p.title}, focused: true, lines: body})
}

// ---- prompt --------------------------------------------------------------

// promptPopup asks for a line of text.
type promptPopup struct {
	title    string
	label    string
	in       *input
	validate func(text string) string // returns what is wrong, or ""
	onSubmit func(m *Model, text string) tea.Cmd
	// complete returns completions for the text; Tab applies the first.
	complete func(text string) []string
	err      string
}

func (p *promptPopup) update(m *Model, msg tea.Msg) (func(*Model) tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "esc":
			return nil, true
		case "enter":
			text := strings.TrimSpace(p.in.String())
			if p.validate != nil {
				if e := p.validate(text); e != "" {
					p.err = e
					return nil, false
				}
			}
			return func(m *Model) tea.Cmd { return p.onSubmit(m, text) }, true
		case "tab":
			if p.complete != nil {
				if c := p.complete(p.in.String()); len(c) > 0 {
					p.in.Set(c[0])
				}
			}
			return nil, false
		case "right", "end":
			// at the end of the text, accept the ghost completion
			if p.complete != nil && p.in.cur == len(p.in.value) {
				if c := p.complete(p.in.String()); len(c) > 0 && len(c[0]) > len(p.in.String()) {
					p.in.Set(c[0])
					return nil, false
				}
			}
		}
		if p.in.Key(msg) {
			p.err = ""
		}
	case tea.PasteMsg:
		p.in.Paste(msg.Content)
		p.err = ""
	}
	return nil, false
}

func (p *promptPopup) layers(m *Model) (string, string, int)          { return p.view(m), "", 0 }
func (p *promptPopup) click(*Model, int) (func(*Model) tea.Cmd, bool) { return nil, false }

func (p *promptPopup) view(m *Model) string {
	th := m.th
	w := m.boxWidth(70, 40)
	inner := w - 2
	var lines []string
	if p.label != "" {
		for _, l := range wrapText(p.label, inner-2) {
			lines = append(lines, " "+l)
		}
	}
	ghost := ""
	if p.complete != nil {
		text := p.in.String()
		if c := p.complete(text); len(c) > 0 && len(c[0]) > len(text) && strings.HasPrefix(c[0], text) {
			ghost = c[0][len(text):]
		}
	}
	lines = append(lines, " "+p.in.ViewGhost(inner-2, ghost, th.Dim))
	if p.err != "" {
		lines = append(lines, " "+th.Missing.Render(truncate(p.err, inner-2)))
	} else {
		lines = append(lines, "")
	}
	hint := "enter: Confirm   esc: Cancel"
	if p.complete != nil {
		hint = "enter: Confirm   tab/→: Complete   esc: Cancel"
	}
	lines = append(lines, " "+th.OptionsText.Render(hint))
	return th.renderFrame(frame{w: w, h: len(lines) + 2, tabs: []string{p.title}, focused: true, lines: lines})
}

// ---- info ----------------------------------------------------------------

// infoPopup shows scrollable text. Long lines are wrapped, never cut: what it
// shows is often a path or the output of a command.
type infoPopup struct {
	title  string
	lines  []string
	danger bool // the text is an error: drawn in red
	offset int
	height int
	// wanted is the box width asked for, 80 when 0.
	wanted int
	// render, when set, draws the text instead of lines, to a width: for text
	// that wraps in its own way, such as indented items. With search, it is
	// given what is searched for, and shows only what matches. Set it with
	// setRender.
	render func(m *Model, w int, query string) []string
	// search lets / search the text, in a field at the bottom of the box.
	search bool
	typing bool   // the search field has the keyboard
	query  *input // what is searched for; nil until / is first pressed
	// keys are the popup's own keys besides scrolling and closing; hint names
	// them at the bottom of the box.
	keys map[string]func(m *Model) tea.Cmd
	hint string

	wrapped []string // lines wrapped to the width of the last drawing
	wrapW   int
	wrapQ   string // and to the search then
}

// setRender changes how the text is drawn, as when what it shows has loaded.
func (p *infoPopup) setRender(render func(m *Model, w int, query string) []string) {
	p.render, p.wrapped = render, nil
}

// searched is what is searched for, "" when nothing is.
func (p *infoPopup) searched() string {
	if p.query == nil {
		return ""
	}
	return strings.TrimSpace(p.query.String())
}

// searchRow reports whether the box shows the search field.
func (p *infoPopup) searchRow() bool { return p.typing || p.searched() != "" }

// rows is the text as drawn, wrapped to w cells.
func (p *infoPopup) rows(m *Model, w int) []string {
	q := p.searched()
	if p.wrapped != nil && p.wrapW == w && p.wrapQ == q {
		return p.wrapped
	}
	p.wrapW, p.wrapQ = w, q
	if p.render != nil {
		p.wrapped = p.render(m, w, q)
		return p.wrapped
	}
	p.wrapped = make([]string, 0, len(p.lines))
	for _, l := range p.lines {
		if width(l) <= w {
			p.wrapped = append(p.wrapped, l)
			continue
		}
		p.wrapped = append(p.wrapped, strings.Split(ansi.Wrap(l, w, " /\\-"), "\n")...)
	}
	return p.wrapped
}

func (p *infoPopup) total() int {
	if p.wrapped != nil {
		return len(p.wrapped)
	}
	return len(p.lines)
}

// updateSearch handles a key while the search field has the keyboard: enter
// keeps the search and goes back to scrolling, esc drops it.
func (p *infoPopup) updateSearch(msg tea.Msg) {
	before := p.query.String()
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "enter":
			p.typing = false
		case "esc":
			p.query.Set("")
			p.typing = false
		case "down", "ctrl+n":
			p.offset++
		case "up", "ctrl+p":
			p.offset--
		case "pgdown":
			p.offset += max(p.height-1, 1)
		case "pgup":
			p.offset -= max(p.height-1, 1)
		default:
			p.query.Key(msg)
		}
	case tea.PasteMsg:
		p.query.Paste(msg.Content)
	}
	if p.query.String() != before {
		p.offset = 0
	}
}

func (p *infoPopup) update(m *Model, msg tea.Msg) (func(*Model) tea.Cmd, bool) {
	if p.typing {
		switch msg.(type) {
		case tea.KeyPressMsg, tea.PasteMsg:
			p.updateSearch(msg)
			p.offset = clamp(p.offset, 0, max(p.total()-p.height, 0))
			return nil, false
		}
	}
	maxOff := max(p.total()-p.height, 0)
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "esc":
			if p.searched() != "" {
				p.query.Set("")
				p.offset = 0
				return nil, false
			}
			return nil, true
		case "q", "enter":
			return nil, true
		case "/":
			if p.search {
				if p.query == nil {
					p.query = newInput("")
				}
				p.typing = true
				return nil, false
			}
		case "j", "down":
			p.offset++
		case "k", "up":
			p.offset--
		case "pgdown", "ctrl+d", "space":
			p.offset += max(p.height-1, 1)
		case "pgup", "ctrl+u":
			p.offset -= max(p.height-1, 1)
		case "home", "<":
			p.offset = 0
		case "end", ">":
			p.offset = maxOff
		default:
			if run, ok := p.keys[msg.String()]; ok {
				return run, false
			}
		}
	case tea.MouseWheelMsg:
		if msg.Button == tea.MouseWheelUp {
			p.offset -= 3
		} else if msg.Button == tea.MouseWheelDown {
			p.offset += 3
		}
	}
	p.offset = clamp(p.offset, 0, maxOff)
	return nil, false
}

func (p *infoPopup) layers(m *Model) (string, string, int)          { return p.view(m), "", 0 }
func (p *infoPopup) click(*Model, int) (func(*Model) tea.Cmd, bool) { return nil, false }

func (p *infoPopup) view(m *Model) string {
	w := m.boxWidth(cmp.Or(p.wanted, 80), 40)
	inner := w - 2
	rows := p.rows(m, inner-2)
	extra := b2i(p.searchRow())
	p.height = clamp(len(rows), 1, max(m.h-6-extra, 3))
	p.offset = clamp(p.offset, 0, max(len(rows)-p.height, 0))
	end := min(p.offset+p.height, len(rows))
	shown := make([]string, 0, p.height)
	for _, l := range rows[p.offset:end] {
		if p.danger {
			l = m.th.Missing.Render(l)
		}
		shown = append(shown, " "+l)
	}
	if extra > 0 {
		for len(shown) < p.height {
			shown = append(shown, "")
		}
		label := "Filter: "
		field := m.th.Dim.Render(p.query.String())
		if p.typing {
			field = p.query.View(inner - 2 - width(label))
		}
		shown = append(shown, " "+label+field)
	}
	footer := p.hint
	if len(rows) > p.height {
		footer = strings.TrimPrefix(p.hint+" · ", " · ") + fmt.Sprintf("%d of %d", min(p.offset+p.height, len(rows)), len(rows))
	}
	return m.th.renderFrame(frame{
		w: w, h: p.height + 2 + extra, tabs: []string{p.title}, focused: true, lines: shown, footer: footer,
		scroll: scrollbar{offset: p.offset, visible: p.height, total: len(rows)},
	})
}

// copyChoices opens a Copy menu of label and value pairs; picking one puts its
// value on the clipboard.
func (m *Model) copyChoices(wanted int, choices [][2]string) {
	var items []menuItem
	for _, c := range choices {
		label, value := c[0], c[1]
		items = append(items, menuItem{label: label, right: truncate(value, wanted-16), run: func(m *Model) tea.Cmd {
			m.toastf(toastOK, "Copied the %s", strings.ToLower(label))
			return tea.SetClipboard(value)
		}})
	}
	menu := newMenu("Copy", items)
	menu.wanted = wanted
	m.push(menu)
}
