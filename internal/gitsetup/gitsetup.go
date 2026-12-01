// Package gitsetup prepares a git repository for a Unity project: a
// .gitignore, a .gitattributes and Unity's smart merge (UnityYAMLMerge) as
// a merge driver and a merge tool.
package gitsetup

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Git runs the git executable at Exe.
type Git struct{ Exe string }

// run runs git in dir and returns its output, trimmed.
func (g Git) run(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, g.Exe, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	text := strings.TrimSpace(out.String())
	if err != nil {
		if text != "" {
			return text, fmt.Errorf("git %s: %w: %s", args[0], err, text)
		}
		return text, fmt.Errorf("git %s: %w", args[0], err)
	}
	return text, nil
}

// exitCode is the exit code in err, or -1.
func exitCode(err error) int {
	if e, ok := errors.AsType[*exec.ExitError](err); ok {
		return e.ExitCode()
	}
	return -1
}

// Root returns the top folder of the git repository dir is in, or "" when it
// is in none. A dir that does not exist is in none.
func (g Git) Root(ctx context.Context, dir string) (string, error) {
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return "", nil
	}
	out, err := g.run(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		if notARepository(out, err) {
			return "", nil
		}
		return "", err
	}
	return filepath.Clean(filepath.FromSlash(out)), nil
}

// notARepository reports whether git failed because there is no repository.
// Other failures exit with 128 too, such as a repository of another user
// ("dubious ownership") or a .git/config git cannot read: those are errors,
// with git's own hint. git runs with LC_ALL=C, so its messages are English.
func notARepository(out string, err error) bool {
	return exitCode(err) == 128 && strings.Contains(strings.ToLower(out), "not a git repository")
}

// Init makes dir, creating it if needed, a git repository.
func (g Git) Init(ctx context.Context, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	_, err := g.run(ctx, dir, "init", "-q")
	return err
}

// ---- files ----------------------------------------------------------------------

// Style is how Apply adds the lines a file lacks.
type Style struct {
	// Key says which lines count as the same (nil: equal text).
	Key func(string) string
	// Top puts the added lines before the file's own rules, after its
	// leading comments, instead of at its end. In a .gitattributes the last
	// line for a path wins, so this keeps the user's rules winning.
	Top bool
}

// The styles of the two files.
var (
	IgnoreStyle     = Style{}
	AttributesStyle = Style{Key: AttributePattern, Top: true}
)

// Apply writes content to path. With replace, or when path is not there, the
// file becomes content. Otherwise the lines of content the file lacks are
// added to it, as AddMissing does. It returns how many lines it added, or
// wrote.
func Apply(path, content string, replace bool, s Style) (int, error) {
	old, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) || (err == nil && replace) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return 0, err
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return 0, err
		}
		return len(rules(content)), nil
	}
	if err != nil {
		return 0, err
	}
	text, n := AddMissing(string(old), content, s)
	if n == 0 {
		return 0, nil
	}
	return n, os.WriteFile(path, []byte(text), 0o644)
}

// AddMissing returns old with the rules of content it lacks added under a
// "# Added by lazyunity" comment, in old's line endings, and how many it
// added. An empty old becomes content.
func AddMissing(old, content string, s Style) (string, int) {
	if old == "" {
		return content, len(rules(content))
	}
	key := s.Key
	if key == nil {
		key = strings.TrimSpace
	}
	have := map[string]bool{}
	for _, l := range rules(old) {
		have[key(l)] = true
	}
	var add []string
	for _, l := range rules(content) {
		if k := key(l); !have[k] {
			have[k] = true
			add = append(add, l)
		}
	}
	if len(add) == 0 {
		return old, 0
	}
	nl := newline([]byte(old))
	block := "# Added by lazyunity" + nl + strings.Join(add, nl) + nl
	if s.Top {
		lines := strings.SplitAfter(old, "\n")
		i := 0
		for i < len(lines) {
			if t := strings.TrimSpace(lines[i]); t != "" && !strings.HasPrefix(t, "#") {
				break
			}
			i++
		}
		if i < len(lines) { // a rule follows: go before it
			head := strings.Join(lines[:i], "")
			if head != "" && strings.TrimSpace(lines[i-1]) != "" {
				head += nl
			}
			return head + block + nl + strings.Join(lines[i:], ""), len(add)
		}
	}
	text := old
	if !strings.HasSuffix(text, "\n") {
		text += nl
	}
	return text + nl + block, len(add)
}

// rules are the lines of a .gitignore or .gitattributes that are not blank
// or comments.
func rules(text string) []string {
	var out []string
	for l := range strings.SplitSeq(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if t := strings.TrimSpace(l); t != "" && !strings.HasPrefix(t, "#") {
			out = append(out, strings.TrimRight(l, " \t"))
		}
	}
	return out
}

// newline is the line ending text uses.
func newline(text []byte) string {
	if bytes.Contains(text, []byte("\r\n")) {
		return "\r\n"
	}
	return "\n"
}

// WriteGitignore writes Gitignore into the project folder, as Apply does.
func (Git) WriteGitignore(project string, replace bool) (int, error) {
	return Apply(GitignorePath(project), Gitignore, replace, IgnoreStyle)
}

// WriteAttributes writes Gitattributes into the repository root, as Apply
// does, leaving a pattern the file sets alone. Added lines go before the
// file's own rules, so that those still win; the smart merge lines stay, and
// stay last, where they win.
func (Git) WriteAttributes(repo string, replace bool) (int, error) {
	path := AttributesPath(repo)
	old, err := os.ReadFile(path)
	had := err == nil && HasMergeBlock(string(old))
	if had {
		rest := StripMergeBlock(string(old))
		if strings.TrimSpace(rest) == "" {
			err = os.Remove(path)
		} else {
			err = os.WriteFile(path, []byte(rest), 0o644)
		}
		if err != nil {
			return 0, err
		}
	}
	n, err := Apply(path, Gitattributes, replace, AttributesStyle)
	if err != nil || !had {
		return n, err
	}
	return n, writeMergeBlock(path, true)
}

// Exists reports whether there is something at path.
func (Git) Exists(path string) bool { _, err := os.Stat(path); return err == nil }

// AttributePattern is the pattern of a .gitattributes line, so that Apply
// leaves a pattern the file already sets alone.
func AttributePattern(line string) string {
	if f := strings.Fields(line); len(f) > 0 {
		return f[0]
	}
	return ""
}

// GitignorePath and AttributesPath are where the files go.
func GitignorePath(project string) string { return filepath.Join(project, ".gitignore") }
func AttributesPath(repo string) string   { return filepath.Join(repo, ".gitattributes") }

// ---- smart merge ----------------------------------------------------------------

// Driver is the name of the merge driver and of the merge tool.
const Driver = "unityyamlmerge"

// Link ties the smart merge of a repository to one Unity project in it and
// the Editor that project uses.
type Link struct {
	// Project is the project's folder, relative to the repository root, in
	// git's slashes; "." when it is the root.
	Project string
	// Editor is the project's Unity version, and Binary its UnityYAMLMerge.
	Editor string
	Binary string
}

// NewLink is the link of the project at project, in the repository at repo,
// to the UnityYAMLMerge at binary of its Editor, editor. It keeps the binary
// in git's slashes, as the git config has it.
func NewLink(repo, project, editor, binary string) Link {
	return Link{Project: ProjectRel(repo, project), Editor: editor, Binary: filepath.ToSlash(binary)}
}

// MergeState is what a repository's git config says about smart merge.
type MergeState struct {
	// Enabled is true when the repository has a merge driver called
	// unityyamlmerge, whoever set it up.
	Enabled bool
	// Ours is true when lazyunity set it up, Link then saying for which
	// project and Editor.
	Ours bool
	Link Link
}

// Merge reads the smart merge setup of the repository at repo.
func (g Git) Merge(ctx context.Context, repo string) (MergeState, error) {
	out, err := g.run(ctx, repo, "config", "--local", "--get-regexp", `^merge\.`+Driver+`\.`)
	if err != nil {
		if exitCode(err) == 1 { // nothing found
			return MergeState{}, nil
		}
		return MergeState{}, err
	}
	var st MergeState
	for line := range strings.SplitSeq(out, "\n") {
		k, v, _ := strings.Cut(line, " ")
		switch strings.TrimPrefix(strings.ToLower(k), "merge."+Driver+".") {
		case "driver":
			st.Enabled = true
		case "lazyunityproject":
			st.Ours, st.Link.Project = true, v
		case "lazyunityeditor":
			st.Link.Editor = v
		case "lazyunitybinary":
			st.Link.Binary = v
		}
	}
	st.Ours = st.Ours && st.Enabled
	return st, nil
}

// Outdated reports whether the smart merge should move to l: lazyunity set
// it up for l's project, and that project now uses another Editor, or that
// Editor's UnityYAMLMerge moved. Someone else's setup, or another project's,
// is never moved.
func (st MergeState) Outdated(l Link) bool {
	if !st.Ours || st.Link.Project != l.Project {
		return false
	}
	return st.Link.Editor != l.Editor || filepath.ToSlash(st.Link.Binary) != filepath.ToSlash(l.Binary)
}

// shellQuote quotes s for sh, which git runs drivers and tools with, on
// Windows too.
func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// DriverCommand is the merge driver: UnityYAMLMerge, headless and without
// its fallback GUI tools, so that git merge, rebase and pull never wait for
// a window. When it merges cleanly, its result is taken; when conflicts are
// left, or the Editor is gone, git's own text merge writes the conflict
// markers, and git marks the file as conflicted, for git mergetool.
func DriverCommand(binary string) string {
	b := shellQuote(filepath.ToSlash(binary))
	return "b=" + b + "; if [ -x \"$b\" ] && \"$b\" merge -h --fallback none --force %O %B %A %A.lazyunity; " +
		"then mv -f %A.lazyunity %A; " +
		"else rm -f %A.lazyunity; git merge-file -L ours -L base -L theirs %A %O %B; fi"
}

// ToolCommand is the merge tool: UnityYAMLMerge merges what it can, then
// opens a fallback tool from its mergespecfile.txt for what is left.
func ToolCommand(binary string) string {
	return shellQuote(filepath.ToSlash(binary)) + ` merge -p "$BASE" "$REMOTE" "$LOCAL" "$MERGED"`
}

// EnableMerge sets up smart merge in the repository at repo: the merge
// driver and the merge tool in its own git config (never the global one), and
// the lines that route Unity YAML files to the driver in .gitattributes.
// merge.tool is set only when no git config names a merge tool yet. Run
// again, it updates the link.
func (g Git) EnableMerge(ctx context.Context, repo string, l Link) error {
	set := func(k, v string) error {
		_, err := g.run(ctx, repo, "config", "--local", k, v)
		return err
	}
	pairs := [][2]string{
		{"merge." + Driver + ".name", "Unity smart merge (UnityYAMLMerge, set up by lazyunity)"},
		{"merge." + Driver + ".driver", DriverCommand(l.Binary)},
		{"merge." + Driver + ".lazyunityProject", l.Project},
		{"merge." + Driver + ".lazyunityEditor", l.Editor},
		{"merge." + Driver + ".lazyunityBinary", filepath.ToSlash(l.Binary)},
		{"mergetool." + Driver + ".cmd", ToolCommand(l.Binary)},
		{"mergetool." + Driver + ".trustExitCode", "false"},
	}
	for _, p := range pairs {
		if err := set(p[0], p[1]); err != nil {
			return err
		}
	}
	if tool, _ := g.run(ctx, repo, "config", "--get", "merge.tool"); tool == "" {
		if err := set("merge.tool", Driver); err != nil {
			return err
		}
		if err := set("mergetool."+Driver+".lazyunitySetTool", "true"); err != nil {
			return err
		}
	}
	return writeMergeBlock(AttributesPath(repo), true)
}

// DisableMerge undoes EnableMerge, and takes out a merge driver or tool
// called unityyamlmerge that someone else set up too.
func (g Git) DisableMerge(ctx context.Context, repo string) error {
	setTool, _ := g.run(ctx, repo, "config", "--local", "--get", "mergetool."+Driver+".lazyunitySetTool")
	if setTool == "true" {
		if tool, _ := g.run(ctx, repo, "config", "--local", "--get", "merge.tool"); tool == Driver {
			if _, err := g.run(ctx, repo, "config", "--local", "--unset", "merge.tool"); err != nil {
				return err
			}
		}
	}
	for _, section := range []string{"merge." + Driver, "mergetool." + Driver} {
		if _, err := g.run(ctx, repo, "config", "--local", "--get-regexp", "^"+strings.ReplaceAll(section, ".", `\.`)+`\.`); err != nil {
			continue // no such section
		}
		if _, err := g.run(ctx, repo, "config", "--local", "--remove-section", section); err != nil {
			return err
		}
	}
	return writeMergeBlock(AttributesPath(repo), false)
}

// mergeBlock is the fenced part of .gitattributes, with nl line endings.
func mergeBlock(nl string) string {
	lines := []string{mergeBegin}
	for _, p := range mergePatterns {
		lines = append(lines, fmt.Sprintf("%-22s merge=%s", p, Driver))
	}
	// binary, even if it is an .asset; the lines above would override that
	lines = append(lines, fmt.Sprintf("%-22s binary", "LightingData.asset"), mergeEnd)
	return strings.Join(lines, nl) + nl
}

// writeMergeBlock puts the fenced lines at the end of the .gitattributes at
// path (on), or takes them out. A file left with nothing in it is removed.
func writeMergeBlock(path string, on bool) error {
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	nl := newline(old)
	text := StripMergeBlock(string(old))
	if on {
		if text != "" && !strings.HasSuffix(text, "\n") {
			text += nl
		}
		if strings.TrimSpace(text) != "" {
			text += nl
		}
		text += mergeBlock(nl)
	}
	if strings.TrimSpace(text) == "" {
		if old == nil {
			return nil
		}
		return os.Remove(path)
	}
	return os.WriteFile(path, []byte(text), 0o644)
}

// StripMergeBlock returns text without the fenced smart merge lines, and
// without the blank lines that were right before them.
func StripMergeBlock(text string) string {
	i := strings.Index(text, mergeBegin)
	if i < 0 {
		return text
	}
	rest := text[i:]
	end := len(text)
	if j := strings.Index(rest, mergeEnd); j >= 0 {
		end = i + j + len(mergeEnd)
		if strings.HasPrefix(text[end:], "\r\n") {
			end += 2
		} else if strings.HasPrefix(text[end:], "\n") {
			end++
		}
	}
	before := strings.TrimRight(text[:i], "\r\n")
	if before != "" {
		before += newline([]byte(text))
	}
	return before + text[end:]
}

// HasMergeBlock reports whether a .gitattributes text routes files to the
// driver through the fenced lines.
func HasMergeBlock(text string) bool { return strings.Contains(text, mergeBegin) }

// ---- the binary -----------------------------------------------------------------

// Candidates are where UnityYAMLMerge can be in an Editor's version folder,
// most likely first. On macOS it moved from Contents/Tools to
// Contents/Helpers in Unity 6.3.
func Candidates(goos, versionDir string) []string {
	switch goos {
	case "windows":
		return []string{filepath.Join(versionDir, "Editor", "Data", "Tools", "UnityYAMLMerge.exe")}
	case "darwin":
		app := filepath.Join(versionDir, "Unity.app", "Contents")
		return []string{filepath.Join(app, "Helpers", "UnityYAMLMerge"), filepath.Join(app, "Tools", "UnityYAMLMerge")}
	default:
		return []string{filepath.Join(versionDir, "Editor", "Data", "Tools", "UnityYAMLMerge")}
	}
}

// FindYAMLMerge is Find, for the Git tools.
func (Git) FindYAMLMerge(goos, versionDir string) string { return Find(goos, versionDir) }

// Find returns the UnityYAMLMerge of the Editor in versionDir, or "".
func Find(goos, versionDir string) string {
	if versionDir == "" {
		return ""
	}
	for _, c := range Candidates(goos, versionDir) {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

// ProjectRel is project's folder relative to repo, as Link.Project has it.
func ProjectRel(repo, project string) string {
	// git reports the root with symlinks resolved (/private/var on macOS)
	if r, err := filepath.EvalSymlinks(repo); err == nil {
		repo = r
	}
	if p, err := filepath.EvalSymlinks(project); err == nil {
		project = p
	}
	rel, err := filepath.Rel(repo, project)
	if err != nil {
		return filepath.ToSlash(project)
	}
	return filepath.ToSlash(rel)
}
