package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// ---- menu ----------------------------------------------------------------

// menuItem is one row of a menu.
type menuItem struct {
	// id names the item: the menu selects and ticks items by it, and a multi
	// menu's submit tells what was ticked by it. newMenu gives an item without
	// one its label, made unique.
	id    string
	label string
	// desc explains the item in a box under the menu.
	desc string
	// key is a shortcut that picks the item.
	key string
	// right is dimmed text at the right edge, such as a size.
	right string
	// disabled, when not empty, is why the item cannot be picked.
	disabled string
	// locked, in a multi menu, when not empty, is why the item's tick cannot
	// be changed now.
	locked string
	// heading rows label a group and cannot be picked.
	heading bool
	checked bool
	// stock, in a multi menu of things to install, says whether the item is
	// installed, which changes what its tick shows: see mark.
	stock stock
	// group, in a multi menu, makes the items of the same group exclusive:
	// ticking one unticks the others.
	group string
	run   func(m *Model) tea.Cmd
}

// menuPopup is a list to choose from. In single mode Enter runs the item. In
// multi mode Space ticks items and Enter submits the ticked ones.
type menuPopup struct {
	title string
	list  *list[menuItem]
	multi bool
	// submit receives the ticked items in multi mode.
	submit func(m *Model, picked []menuItem) tea.Cmd
	// filterable menus filter as you type, like lazygit's keybindings menu.
	filterable bool
	filter     *input
	emptyMsg   string
	wanted     int // preferred inner width
	// hints, when set, are the menu's keys, shown in the box under the menu
	// in place of the items' descriptions.
	hints []hintItem
	// onToggle, in a multi menu, runs after an item is ticked (on) or
	// unticked, and may tick or untick others in items.
	onToggle func(items []menuItem, id string, on bool)
	// entry, when set, is a text field under the items of a multi menu.
	entry *menuEntry
}

// menuEntry is a text field at the bottom of a multi menu. Down on the last
// item, or tab, moves into it; up or tab moves back to the items.
type menuEntry struct {
	label       string // before the field, such as "Add: "
	placeholder string // shown dimmed while the field is empty and not focused
	in          *input
	focused     bool
	// hints replace the menu's while the field is focused.
	hints []hintItem
	// busy, when not empty, says what the menu is waiting for. Until it is
	// cleared the menu takes no keys and the app does not quit.
	busy string
	// submit gets the text when enter is pressed in the field with text in it.
	// With the field empty, enter submits the menu as usual.
	submit func(m *Model, text string) tea.Cmd
}

// holding says what the menu waits for before it can be closed, "" when
// nothing.
func (p *menuPopup) holding() string {
	if p.entry == nil {
		return ""
	}
	return p.entry.busy
}

// focusEntry moves the cursor into the text field, or back to the last item.
func (p *menuPopup) focusEntry(on bool) {
	p.entry.focused = on
	if !on {
		p.list.Bottom()
	}
}

// updateEntry handles a message while the text field is focused.
func (p *menuPopup) updateEntry(m *Model, msg tea.Msg) (func(*Model) tea.Cmd, bool) {
	e := p.entry
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "esc":
			if e.in.String() != "" {
				e.in.Set("")
				return nil, false
			}
			return nil, true
		case "enter":
			text := strings.TrimSpace(e.in.String())
			if text == "" || e.submit == nil {
				return p.activate(m)
			}
			return func(m *Model) tea.Cmd { return e.submit(m, text) }, false
		case "up", "ctrl+p", "tab", "shift+tab":
			p.focusEntry(false)
			return nil, false
		}
		e.in.Key(msg)
	case tea.PasteMsg:
		e.in.Paste(msg.Content)
	case tea.MouseWheelMsg:
		if msg.Button == tea.MouseWheelUp {
			p.focusEntry(false)
		}
	}
	return nil, false
}

func newMenu(title string, items []menuItem) *menuPopup {
	p := &menuPopup{title: title, filter: newInput(""), wanted: 40}
	p.list = newList(
		func(it menuItem) string {
			if it.heading {
				return ""
			}
			return it.label + " " + it.key + " " + it.desc
		},
		func(it menuItem) string { return it.id },
	).skipping(func(it menuItem) bool { return it.heading })
	items = append([]menuItem(nil), items...)
	seen := map[string]bool{}
	for i := range items {
		if items[i].id == "" {
			items[i].id = items[i].label
		}
		for base, n := items[i].id, 2; seen[items[i].id]; n++ {
			items[i].id = fmt.Sprintf("%s#%d", base, n)
		}
		seen[items[i].id] = true
	}
	// The real height is only known when the menu is drawn. Until then the window
	// is tall, so that moving off a first heading does not scroll it out of view.
	p.list.SetHeight(1 << 10)
	p.list.SetItems(items)
	return p
}

func (p *menuPopup) picked() []menuItem {
	var out []menuItem
	for _, it := range p.list.Items() {
		if it.checked && !it.heading {
			out = append(out, it)
		}
	}
	return out
}

// toggle flips the tick of the selected item. It returns why it cannot,
// when the item is locked.
func (p *menuPopup) toggle() string {
	cur, ok := p.list.Selected()
	if !ok || cur.heading || cur.disabled != "" {
		return ""
	}
	if cur.locked != "" {
		return cur.locked
	}
	items := append([]menuItem(nil), p.list.Items()...)
	on := !cur.checked
	for i := range items {
		switch {
		case items[i].id == cur.id:
			items[i].checked = on
		case on && cur.group != "" && items[i].group == cur.group:
			items[i].checked = false
		}
	}
	if p.onToggle != nil {
		p.onToggle(items, cur.id, on)
	}
	p.list.SetItems(items)
	return ""
}

func (p *menuPopup) activate(m *Model) (func(*Model) tea.Cmd, bool) {
	if p.multi {
		picked := p.picked()
		if p.submit == nil {
			return nil, true
		}
		return func(m *Model) tea.Cmd { return p.submit(m, picked) }, true
	}
	it, ok := p.list.Selected()
	if !ok || it.heading {
		return nil, false
	}
	if it.disabled != "" {
		m.toastf(toastWarn, "%s", it.disabled)
		return nil, false
	}
	return it.run, true
}

func (p *menuPopup) update(m *Model, msg tea.Msg) (func(*Model) tea.Cmd, bool) {
	if e := p.entry; e != nil {
		switch {
		case e.busy != "":
			return nil, false
		case e.focused:
			return p.updateEntry(m, msg)
		}
		switch msg := msg.(type) {
		case tea.KeyPressMsg:
			switch msg.String() {
			case "tab":
				p.focusEntry(true)
				return nil, false
			case "down", "ctrl+n", "j":
				if p.list.AtBottom() {
					p.focusEntry(true)
					return nil, false
				}
			}
		case tea.PasteMsg:
			p.focusEntry(true)
			return p.updateEntry(m, msg)
		case tea.MouseWheelMsg:
			if msg.Button == tea.MouseWheelDown && p.list.AtBottom() {
				p.focusEntry(true)
				return nil, false
			}
		}
	}
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		key := msg.String()
		switch key {
		case "esc":
			if p.filterable && p.filter.String() != "" {
				p.filter.Set("")
				p.list.SetFilter("")
				return nil, false
			}
			return nil, true
		case "enter":
			return p.activate(m)
		case "up", "ctrl+p":
			p.list.Move(-1)
			return nil, false
		case "down", "ctrl+n":
			p.list.Move(1)
			return nil, false
		case "pgup":
			p.list.Page(-1)
			return nil, false
		case "pgdown":
			p.list.Page(1)
			return nil, false
		case "home":
			p.list.Top()
			return nil, false
		case "end":
			p.list.Bottom()
			return nil, false
		}
		if p.filterable {
			if p.filter.Key(msg) {
				p.list.SetFilter(p.filter.String())
			}
			return nil, false
		}
		switch key {
		case "j":
			p.list.Move(1)
			return nil, false
		case "k":
			p.list.Move(-1)
			return nil, false
		case "q":
			return nil, true
		case "space":
			if p.multi {
				if why := p.toggle(); why != "" {
					m.toastf(toastWarn, "%s", why)
				}
				return nil, false
			}
		}
		// an item's own shortcut
		if !p.multi {
			for _, it := range p.list.Items() {
				if it.key != "" && it.key == key && !it.heading {
					if it.disabled != "" {
						m.toastf(toastWarn, "%s", it.disabled)
						return nil, false
					}
					return it.run, true
				}
			}
		}
	case tea.MouseWheelMsg:
		if msg.Button == tea.MouseWheelUp {
			p.list.Move(-1)
		} else if msg.Button == tea.MouseWheelDown {
			p.list.Move(1)
		}
	case tea.PasteMsg:
		if p.filterable {
			p.filter.Paste(msg.Content)
			p.list.SetFilter(p.filter.String())
		}
	}
	return nil, false
}

// click picks the clicked row, as Enter would. A multi menu ignores clicks:
// a click there would mean ticking, which is not what Enter does.
func (p *menuPopup) click(m *Model, row int) (func(*Model) tea.Cmd, bool) {
	if p.multi || !p.list.Click(row) {
		return nil, false
	}
	return p.activate(m)
}

func (p *menuPopup) view(m *Model) string {
	box, tip, _ := p.layers(m)
	if tip != "" {
		box += "\n" + tip
	}
	return box
}

// maxTipLines is the most lines an item's description takes under a menu.
const maxTipLines = 4

// tipLines wraps a description for the box under the menu.
func tipLines(desc string, inner int) []string {
	dl := wrapText(desc, inner)
	if len(dl) > maxTipLines {
		dl = append(dl[:maxTipLines-1], truncate(dl[maxTipLines-1], inner))
	}
	return dl
}

// layers draws the menu and, apart, the description box of the selected item.
// reserve is the height of the tallest description box any item has: the
// menu is placed as if that box were always there, so that it stays put
// while the cursor moves between items with and without descriptions.
func (p *menuPopup) layers(m *Model) (box, tip string, reserve int) {
	th := m.th
	items := p.list.Items()
	// size the box to its content
	keyW, rightW, labelW := 0, 0, 0
	for _, it := range items {
		keyW = max(keyW, width(it.key))
		rightW = max(rightW, width(it.right))
		if !it.heading {
			labelW = max(labelW, width(it.label))
		}
	}
	if p.multi {
		labelW += 4 // "[✓] "
	}
	inner := keyW + labelW + rightW + 2
	if keyW > 0 {
		inner++
	}
	if rightW > 0 {
		inner += 2
	}
	inner = max(inner, p.wanted, width(p.title)+4)
	w := m.boxWidth(inner+2, 30)
	inner = w - 2

	maxRows := max(m.h-8, 3)
	if p.filterable {
		maxRows--
	}
	if p.entry != nil {
		maxRows--
	}
	entryFocused := p.entry != nil && p.entry.focused
	rows := min(max(p.list.Len(), 1), maxRows)
	p.list.SetHeight(rows)

	var lines []string
	if p.list.Len() == 0 {
		msg := p.emptyMsg
		if msg == "" {
			msg = "Nothing to choose from"
		}
		lines = append(lines, th.Dim.Render(fit(msg, inner)))
	} else {
		lines = p.list.renderRows(inner, !entryFocused, th, func(it menuItem, wd int, base lipgloss.Style) string {
			if entryFocused {
				// the cursor is in the field: no row of the list looks selected
				base = lipgloss.NewStyle()
			}
			return p.drawItem(th, it, wd, base, keyW, rightW)
		})
	}

	box = th.renderFrame(frame{
		w: w, h: rows + 2 + b2i(p.filterable) + b2i(p.entry != nil), tabs: []string{p.title}, focused: true,
		lines: p.withEntryRow(m, p.withFilterRow(lines, rows, inner), inner), footer: p.list.footer(), scroll: p.list.scrollbar(),
	})
	if hints := p.hints; hints != nil {
		if entryFocused && p.entry.hints != nil {
			hints = p.entry.hints
		}
		tip = th.renderFrame(frame{w: w, h: 3, lines: []string{renderHints(th, hints, inner)}})
		return box, tip, 3
	}
	for _, it := range items {
		if it.desc != "" && !it.heading {
			reserve = max(reserve, len(tipLines(it.desc, inner))+2)
		}
	}
	// the selected item's description, in a box underneath
	if cur, ok := p.list.Selected(); ok && cur.desc != "" {
		dl := tipLines(cur.desc, inner)
		tip = th.renderFrame(frame{w: w, h: len(dl) + 2, lines: dl})
	}
	return box, tip, reserve
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// withFilterRow pads the item rows to the menu height and adds the filter row.
func (p *menuPopup) withFilterRow(lines []string, rows, inner int) []string {
	for len(lines) < rows {
		lines = append(lines, "")
	}
	if !p.filterable {
		return lines
	}
	label := "Filter: "
	return append(lines, label+p.filter.View(inner-width(label)))
}

// withEntryRow adds the text field's row, when the menu has one.
func (p *menuPopup) withEntryRow(m *Model, lines []string, inner int) []string {
	e := p.entry
	if e == nil {
		return lines
	}
	th := m.th
	label := th.ActiveBorder.Render(e.label)
	rest := inner - width(e.label)
	var field string
	switch {
	case e.busy != "":
		field = th.ActiveBorder.Render(m.spinnerFrame()) + " " + th.Dim.Render(truncate(e.busy, max(rest-2, 1)))
	case e.focused:
		field = e.in.View(max(rest, 2))
	case e.in.String() == "":
		field = th.Dim.Render(truncate(e.placeholder, max(rest, 1)))
	default:
		field = th.Dim.Render(truncate(e.in.String(), max(rest, 1)))
	}
	return append(lines, label+field)
}

// stock is whether an item of a menu of things to install is installed.
type stock uint8

const (
	stockNone    stock = iota // not a thing to install: a plain tick
	stockMissing              // not installed: ticked, it is to be installed
	stockHave                 // installed: unticked, it is to be removed
)

// mark is the tick an item shows.
func (it menuItem) mark() tickMark {
	switch {
	case it.stock == stockHave && it.checked:
		return tickHave
	case it.stock == stockHave:
		return tickRemove
	case it.stock == stockMissing && it.checked:
		return tickAdd
	case it.checked:
		return tickOn
	}
	return tickOff
}

// tickMark is the box in front of a row that can be ticked, here and in the
// modules list.
type tickMark uint8

const (
	tickOff    tickMark = iota // [ ]
	tickOn                     // [✓], a plain tick
	tickHave                   // [✓] in green: installed, and stays
	tickRemove                 // [x] in red: installed, and to be removed
	tickAdd                    // [↓]: to be installed
)

// glyph is the box, with the space after it.
func (t tickMark) glyph() string {
	switch t {
	case tickOn, tickHave:
		return "[✓] "
	case tickRemove:
		return "[x] "
	case tickAdd:
		return "[↓] "
	}
	return "[ ] "
}

// coloured reports whether the box has a colour of its own, and which;
// otherwise it takes the style of the text it is in front of.
func (t tickMark) coloured(th *Theme) (lipgloss.Style, bool) {
	switch t {
	case tickHave:
		return th.Success, true
	case tickRemove:
		return th.Missing, true
	case tickAdd:
		return th.Pending, true
	}
	return lipgloss.Style{}, false
}

func (p *menuPopup) drawItem(th *Theme, it menuItem, w int, base lipgloss.Style, keyW, rightW int) string {
	if it.heading {
		return th.ActiveBorder.Render(fit("─── "+it.label, w))
	}
	label := it.label
	mark := ""
	var markStyle lipgloss.Style
	if p.multi {
		t := it.mark()
		if st, ok := t.coloured(th); ok {
			mark, markStyle = t.glyph(), st.Inherit(base)
		} else {
			label = t.glyph() + label
		}
	}
	labelStyle := base
	switch {
	case it.disabled != "":
		labelStyle = base.Strikethrough(true).Faint(true)
	case it.locked != "":
		labelStyle = base.Faint(true)
	}
	var sb strings.Builder
	used := 0
	if keyW > 0 {
		sb.WriteString(th.Key.Inherit(base).Render(padRight(it.key, keyW) + " "))
		used += keyW + 1
	}
	if mark != "" {
		sb.WriteString(markStyle.Render(mark))
		used += width(mark)
	}
	avail := w - used
	if rightW > 0 {
		avail -= rightW + 2
	}
	sb.WriteString(labelStyle.Render(fit(label, max(avail, 1))))
	if rightW > 0 {
		sb.WriteString(base.Render("  "))
		sb.WriteString(th.Dim.Inherit(base).Render(padRight(it.right, rightW)))
	}
	return sb.String()
}

// choice is one option of a choiceMenu.
type choice struct{ id, label, desc string }

// choiceMenu offers one of several choices, with the current one marked and
// selected. Picking one calls onPick with its id.
func (m *Model) choiceMenu(title string, choices []choice, cur string, onPick func(m *Model, id string) tea.Cmd) {
	items := make([]menuItem, len(choices))
	at := 0
	for i, c := range choices {
		items[i] = menuItem{id: c.id, label: c.label, desc: c.desc, run: func(m *Model) tea.Cmd { return onPick(m, c.id) }}
		if c.id == cur {
			items[i].right, at = "current", i
		}
	}
	menu := newMenu(title, items)
	menu.wanted = 36
	// by position: newMenu names an item with an empty id after its label
	menu.list.SelectKey(menu.list.Items()[at].id)
	m.push(menu)
}
