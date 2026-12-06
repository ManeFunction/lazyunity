// Package releasenotes reads the release notes of Unity Editor versions as
// text. Unity's Release API (services.api.unity.com) names, for each release,
// a Markdown file with its notes: Known Issues, the changes (Features,
// Improvements, API Changes, Changes, Fixes...) and the package changes. This
// package finds that file, downloads it and turns the Markdown into plain
// blocks for a terminal to draw.
package releasenotes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/ManeFunction/lazyunity/internal/unity"
)

// API is Unity's Release API, the list of Editor releases.
const API = "https://services.api.unity.com/unity/editor/release/v1/releases"

// apiPage is the most releases the API gives in one answer.
const apiPage = 25

// maxNotesSize bounds a notes file; the biggest (a .0f1) is a few hundred KB.
const maxNotesSize = 8 << 20

// parallel is how many notes files are downloaded at once.
const parallel = 6

// ErrNotFound is what Lookup answers for a version the API does not list, or
// lists without notes.
var ErrNotFound = errors.New("no release notes")

// Notes are the release notes of one version. Err is set, and Blocks empty,
// when they could not be read.
type Notes struct {
	Version string
	Blocks  []Block
	Err     error
}

// Client reads release notes, and keeps those it has read: a version's notes
// do not change once it is out.
type Client struct {
	HTTP *http.Client // nil means http.DefaultClient
	API  string       // "" means API

	mu    sync.Mutex
	cache map[string][]Block
}

func (c *Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return http.DefaultClient
}

func (c *Client) api() string {
	if c.API != "" {
		return c.API
	}
	return API
}

func (c *Client) cached(version string) ([]Block, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	b, ok := c.cache[version]
	return b, ok
}

func (c *Client) keep(version string, b []Block) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cache == nil {
		c.cache = map[string][]Block{}
	}
	c.cache[version] = b
}

// release is a release as the API lists it, with only what is used here.
type release struct {
	Version      string `json:"version"`
	ReleaseNotes struct {
		URL string `json:"url"`
	} `json:"releaseNotes"`
}

// list asks the API for a page of the releases whose version contains query,
// newest first.
func (c *Client) list(ctx context.Context, query string, offset int) (items []release, total int, err error) {
	q := url.Values{}
	q.Set("version", query)
	q.Set("limit", strconv.Itoa(apiPage))
	q.Set("offset", strconv.Itoa(offset))
	q.Set("order", "RELEASE_DATE_DESC")
	// The notes are the same on every platform; asking for one keeps the
	// answer small, as each release lists its downloads.
	q.Set("platform", "LINUX")
	q.Set("architecture", "X86_64")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.api()+"?"+q.Encode(), nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.http().Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("Unity Release API: %s", resp.Status)
	}
	var doc struct {
		Total   int       `json:"total"`
		Results []release `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return nil, 0, fmt.Errorf("Unity Release API: %w", err)
	}
	return doc.Results, doc.Total, nil
}

// lookup finds the notes file of a version. The API matches versions as text,
// so 6000.4.0b1 also finds 6000.4.0b10 and on: the exact one is picked out.
func (c *Client) lookup(ctx context.Context, version string) (string, error) {
	for offset := 0; ; offset += apiPage {
		items, total, err := c.list(ctx, version, offset)
		if err != nil {
			return "", err
		}
		for _, r := range items {
			if r.Version == version {
				if r.ReleaseNotes.URL == "" {
					return "", fmt.Errorf("%s: %w", version, ErrNotFound)
				}
				return r.ReleaseNotes.URL, nil
			}
		}
		if len(items) == 0 || offset+apiPage >= total {
			return "", fmt.Errorf("%s: %w", version, ErrNotFound)
		}
	}
}

// download reads a notes file and parses it.
func (c *Client) download(ctx context.Context, u string) ([]Block, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("release notes: %s", resp.Status)
	}
	md, err := io.ReadAll(io.LimitReader(resp.Body, maxNotesSize))
	if err != nil {
		return nil, err
	}
	return Parse(string(md)), nil
}

// Version reads the release notes of one version.
func (c *Client) Version(ctx context.Context, version string) (Notes, error) {
	if b, ok := c.cached(version); ok {
		return Notes{Version: version, Blocks: b}, nil
	}
	u, err := c.lookup(ctx, version)
	if err != nil {
		return Notes{}, err
	}
	b, err := c.download(ctx, u)
	if err != nil {
		return Notes{}, err
	}
	c.keep(version, b)
	return Notes{Version: version, Blocks: b}, nil
}

// Between reads the notes of every release of from's release line that is
// newer than from and not newer than to, newest first: what changes when an
// Editor is updated from from to to. A version whose notes could not be read
// is in the list with Err set; the error returned is for the list itself.
func (c *Client) Between(ctx context.Context, from, to string) ([]Notes, error) {
	vf, ok := unity.ParseVersion(from)
	if !ok {
		return nil, fmt.Errorf("not a Unity version: %q", from)
	}
	vt, ok := unity.ParseVersion(to)
	if !ok {
		return nil, fmt.Errorf("not a Unity version: %q", to)
	}
	if vt.Line() != vf.Line() {
		return nil, fmt.Errorf("%s and %s are not of the same release line", from, to)
	}
	list, err := c.scan(ctx, vf.Line(),
		func(v unity.Version) bool { return v.Compare(vf) > 0 && v.Compare(vt) <= 0 },
		func(v unity.Version) bool { return v.Compare(vf) <= 0 })
	if err != nil {
		return nil, err
	}
	sortVersions(list, true)
	return c.fetch(ctx, list), nil
}

// Line reads what makes up a release, oldest first: for a final or patch
// release, the notes of its line's first final release (the .0f1, which lists
// everything new in the line) and of every final or patch release after it,
// up to version. An alpha or beta stands alone: its notes already list what
// its line has so far.
func (c *Client) Line(ctx context.Context, version string) ([]Notes, error) {
	vt, ok := unity.ParseVersion(version)
	if !ok {
		return nil, fmt.Errorf("not a Unity version: %q", version)
	}
	if !isFinal(vt) {
		n, err := c.Version(ctx, version)
		if err != nil {
			return nil, err
		}
		return []Notes{n}, nil
	}
	list, err := c.scan(ctx, vt.Line(),
		func(v unity.Version) bool { return isFinal(v) && v.Compare(vt) <= 0 },
		// The list is newest first: once the .0 alphas and betas show, the
		// finals are all in.
		func(v unity.Version) bool { return v.Patch == 0 && !isFinal(v) })
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, fmt.Errorf("%s: %w", version, ErrNotFound)
	}
	sortVersions(list, false)
	return c.fetch(ctx, list), nil
}

// isFinal reports whether v is a final or patch release, not an alpha or beta.
func isFinal(v unity.Version) bool { return v.Type == 'f' || v.Type == 'p' }

// wanted is a release whose notes are to be read.
type wanted struct {
	v   unity.Version
	url string
}

// scan lists the releases of a line, newest first, keeping those keep accepts,
// until a release that stop accepts shows that the rest are older than needed.
func (c *Client) scan(ctx context.Context, line string, keep, stop func(unity.Version) bool) ([]wanted, error) {
	var list []wanted
	seen := map[string]bool{}
	for offset := 0; ; offset += apiPage {
		items, total, err := c.list(ctx, line+".", offset)
		if err != nil {
			return nil, err
		}
		done := false
		for _, r := range items {
			v, ok := unity.ParseVersion(r.Version)
			if !ok || v.Line() != line || seen[r.Version] {
				continue
			}
			if stop(v) {
				done = true
			}
			if !keep(v) {
				continue
			}
			seen[r.Version] = true
			list = append(list, wanted{v, r.ReleaseNotes.URL})
		}
		if done || len(items) == 0 || offset+apiPage >= total {
			return list, nil
		}
	}
}

// sortVersions orders releases by version, as release dates are not always in
// version order.
func sortVersions(list []wanted, newestFirst bool) {
	slices.SortStableFunc(list, func(a, b wanted) int {
		if newestFirst {
			return b.v.Compare(a.v)
		}
		return a.v.Compare(b.v)
	})
}

// fetch reads the notes of releases, a few at a time, in the list's order.
func (c *Client) fetch(ctx context.Context, list []wanted) []Notes {
	out := make([]Notes, len(list))
	var wg sync.WaitGroup
	sem := make(chan struct{}, parallel)
	for i, w := range list {
		version := w.v.String()
		out[i].Version = version
		if b, ok := c.cached(version); ok {
			out[i].Blocks = b
			continue
		}
		if w.url == "" {
			out[i].Err = fmt.Errorf("%s: %w", version, ErrNotFound)
			continue
		}
		wg.Add(1)
		go func(i int, version, u string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				out[i].Err = ctx.Err()
				return
			}
			defer func() { <-sem }()
			b, err := c.download(ctx, u)
			if err != nil {
				out[i].Err = err
				return
			}
			c.keep(version, b)
			out[i].Blocks = b
		}(i, version, w.url)
	}
	wg.Wait()
	return out
}

// ---- Markdown ----------------------------------------------------------------------

// Kind is what a block is.
type Kind int

const (
	Heading Kind = iota // a section title; Level says how deep
	Item                // a list item; Level 1 is nested in another
	Text                // a paragraph, or a line of an item after a <br>
)

// Block is a piece of the notes, as plain text.
type Block struct {
	Kind  Kind
	Level int
	Text  string
}

// IsKnownIssues reports whether a heading opens the Known Issues section.
func (b Block) IsKnownIssues() bool {
	return b.Kind == Heading && strings.HasPrefix(strings.ToLower(b.Text), "known issues")
}

// Parse turns a notes file into blocks. It knows the Markdown Unity writes:
// ### and #### headings, "- " items whose further lines are indented, <br>
// line breaks, links, emphasis, code spans and backslash escapes.
func Parse(md string) []Block {
	var out []Block
	var cur *Block  // the item or paragraph being read
	inItem := false // since the last item, until a blank line
	flush := func() {
		if cur != nil {
			cur.Text = inline(cur.Text)
			if cur.Kind == Item {
				// Some items name an area, or a version, that is left empty.
				cur.Text = strings.TrimPrefix(cur.Text, ": ")
			}
			if n := len(out); n > 0 && cur.Kind == Text && out[n-1].Kind == Item && isIssueRef(cur.Text) {
				// An issue link on its own line, after a <br>, belongs to the item.
				out[n-1].Text += " " + cur.Text
			} else if cur.Text != "" {
				out = append(out, *cur)
			}
			cur = nil
		}
	}
	// start opens a block for a line: an item when it is one.
	start := func(line string, level int) string {
		if s, ok := cutBullet(line); ok {
			cur = &Block{Kind: Item, Level: level}
			return s
		}
		cur = &Block{Kind: Text, Level: level}
		return line
	}
	nested := func() int {
		if inItem {
			return 1
		}
		return 0
	}
	// add puts a line into the block being read; a <br> in it breaks it into
	// lines, which follow as blocks of their own.
	add := func(line string) {
		for i, p := range splitBr(line) {
			p = strings.TrimSpace(p)
			if i > 0 {
				flush()
			}
			if p == "" {
				continue
			}
			if cur == nil {
				p = start(p, nested())
			}
			if cur.Text != "" {
				cur.Text += " "
			}
			cur.Text += p
		}
	}
	for _, raw := range strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n") {
		line := strings.TrimRight(raw, " \t")
		trimmed := strings.TrimLeft(line, " \t")
		indent := len(line) - len(trimmed)
		switch {
		case trimmed == "":
			flush()
			inItem = false
		case indent == 0 && strings.HasPrefix(trimmed, "#"):
			flush()
			inItem = false
			level := len(trimmed) - len(strings.TrimLeft(trimmed, "#"))
			out = append(out, Block{Kind: Heading, Level: level, Text: inline(strings.TrimSpace(trimmed[level:]))})
		case indent == 0 && isBoldLine(trimmed):
			flush()
			inItem = false
			out = append(out, Block{Kind: Heading, Level: 5, Text: inline(strings.Trim(trimmed, "*"))})
		case indent == 0:
			if _, ok := cutBullet(trimmed); ok {
				flush()
				inItem = false
				add(start(trimmed, 0))
				inItem = true
				continue
			}
			add(trimmed)
		default: // an indented line goes on with the block above
			if _, ok := cutBullet(trimmed); ok && inItem {
				flush()
			}
			add(trimmed)
		}
	}
	flush()
	return out
}

func cutBullet(s string) (string, bool) {
	for _, p := range []string{"- ", "* ", "+ "} {
		if strings.HasPrefix(s, p) {
			return s[len(p):], true
		}
	}
	return "", false
}

func isBoldLine(s string) bool {
	return len(s) > 4 && strings.HasPrefix(s, "**") && strings.HasSuffix(s, "**") && !strings.Contains(s[2:len(s)-2], "**")
}

func splitBr(s string) []string {
	for _, br := range []string{"<br/>", "<br />", "<BR>"} {
		s = strings.ReplaceAll(s, br, "<br>")
	}
	return strings.Split(s, "<br>")
}

// inline turns a line's Markdown into plain text.
func inline(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s) && isPunct(s[i+1]):
			b.WriteByte(s[i+1])
			i += 2
		case c == '`':
			// A code span is kept as it is, without the backticks.
			if j := strings.IndexByte(s[i+1:], '`'); j >= 0 {
				b.WriteString(s[i+1 : i+1+j])
				i += j + 2
			} else {
				i++
			}
		case c == '[':
			if text, u, n, ok := link(s[i:]); ok {
				b.WriteString(inline(text))
				if text == "" {
					b.WriteString(u)
				}
				i += n
			} else {
				b.WriteByte(c)
				i++
			}
		case c == '*' || c == '_' && emphasisEdge(s, i):
			// Emphasis marks are dropped; a lone * in text is kept.
			j := i
			for j < len(s) && s[j] == c {
				j++
			}
			if c == '*' && j-i == 1 && (j == len(s) || s[j] == ' ') && (i == 0 || s[i-1] == ' ') {
				b.WriteByte(c)
			}
			i = j
		case strings.HasPrefix(s[i:], "https://issuetracker.unity3d.com/") || strings.HasPrefix(s[i:], "http://issuetracker.unity3d.com/"):
			// A bare issue link is shown as its issue's ID.
			end := i
			for end < len(s) && s[end] != ' ' && s[end] != ')' {
				end++
			}
			u := s[i:end]
			if id := u[strings.LastIndexByte(u, '/')+1:]; isIssueID(id) {
				b.WriteString("(" + id + ")")
			} else {
				b.WriteString(u)
			}
			i = end
		default:
			b.WriteByte(c)
			i++
		}
	}
	// Unity's files sometimes escape a whole link, which then reads as text.
	out := escapedLink.ReplaceAllString(b.String(), "$1")
	return strings.Join(strings.Fields(out), " ")
}

var escapedLink = regexp.MustCompile(`\[([^\[\]]+)\]\(https?://[^()\s]+\)`)

// emphasisEdge reports whether the _ at i opens or closes emphasis rather than
// sitting inside a word, as in snake_case names.
func emphasisEdge(s string, i int) bool {
	before := i == 0 || !isWord(s[i-1])
	after := i+1 >= len(s) || !isWord(s[i+1])
	return before || after
}

func isWord(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isIssueID(s string) bool {
	k := strings.LastIndexByte(s, '-')
	if k <= 0 || k == len(s)-1 {
		return false
	}
	for _, c := range []byte(s[:k]) {
		if c < 'A' || c > 'Z' {
			return false
		}
	}
	_, err := strconv.Atoi(s[k+1:])
	return err == nil
}

// link reads a Markdown link, [text](url), at the start of s.
func link(s string) (text, u string, n int, ok bool) {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				if i+1 >= len(s) || s[i+1] != '(' {
					return "", "", 0, false
				}
				end := strings.IndexByte(s[i+2:], ')')
				if end < 0 {
					return "", "", 0, false
				}
				return s[1:i], s[i+2 : i+2+end], i + 3 + end, true
			}
		}
	}
	return "", "", 0, false
}

// isIssueRef reports whether s is an issue's ID in brackets, as "(UUM-84610)".
func isIssueRef(s string) bool {
	return len(s) > 2 && s[0] == '(' && s[len(s)-1] == ')' && isIssueID(s[1:len(s)-1])
}

func isPunct(c byte) bool {
	return strings.IndexByte("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", c) >= 0
}
