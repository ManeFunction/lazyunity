package gitsetup

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestCandidates(t *testing.T) {
	cases := map[string][]string{
		"windows": {filepath.Join("v", "Editor", "Data", "Tools", "UnityYAMLMerge.exe")},
		"darwin": {filepath.Join("v", "Unity.app", "Contents", "Helpers", "UnityYAMLMerge"),
			filepath.Join("v", "Unity.app", "Contents", "Tools", "UnityYAMLMerge")},
		"linux": {filepath.Join("v", "Editor", "Data", "Tools", "UnityYAMLMerge")},
	}
	for goos, want := range cases {
		if got := Candidates(goos, "v"); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v, want %v", goos, got, want)
		}
	}
}

func TestFindTakesTheOldMacLocationToo(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "Unity.app", "Contents", "Tools", "UnityYAMLMerge")
	os.MkdirAll(filepath.Dir(old), 0o755)
	os.WriteFile(old, nil, 0o755)
	if got := Find("darwin", dir); got != old {
		t.Fatalf("Find = %q, want %q", got, old)
	}
	if got := Find("darwin", ""); got != "" {
		t.Fatalf("no folder: %q", got)
	}
}

func TestApply(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "sub", ".gitignore")
	if n, err := Apply(p, "# c\na\nb\n", false, IgnoreStyle); err != nil || n != 2 {
		t.Fatalf("new file: %d %v", n, err)
	}
	os.WriteFile(p, []byte("a\r\nmine\r\n"), 0o644)
	if n, err := Apply(p, "a\nb\n", false, IgnoreStyle); err != nil || n != 1 {
		t.Fatalf("merge: %d %v", n, err)
	}
	got, _ := os.ReadFile(p)
	if want := "a\r\nmine\r\n\r\n# Added by lazyunity\r\nb\r\n"; string(got) != want {
		t.Fatalf("merged %q, want %q", got, want)
	}
	if n, _ := Apply(p, "a\nb\n", false, IgnoreStyle); n != 0 {
		t.Fatalf("again added %d", n)
	}
	Apply(p, "x\n", true, IgnoreStyle)
	if got, _ := os.ReadFile(p); string(got) != "x\n" {
		t.Fatalf("replace: %q", got)
	}
	// .gitattributes: a pattern already set is left alone
	a := filepath.Join(dir, ".gitattributes")
	os.WriteFile(a, []byte("*.png filter=lfs\n"), 0o644)
	if n, _ := Apply(a, "*.png binary\n*.wav binary\n", false, AttributesStyle); n != 1 {
		t.Fatalf("attributes added %d", n)
	}
}

// Added attribute lines go before the file's own rules, after its leading
// comments, so that its rules, coming later, still win.
func TestAddMissingAttributesGoFirst(t *testing.T) {
	old := "# mine\r\n\r\n*.png filter=lfs -text\r\n"
	got, n := AddMissing(old, "* text=auto\n*.png binary\n", AttributesStyle)
	want := "# mine\r\n\r\n# Added by lazyunity\r\n* text=auto\r\n\r\n*.png filter=lfs -text\r\n"
	if n != 1 || got != want {
		t.Fatalf("got %d %q, want %q", n, got, want)
	}
	if got, _ := AddMissing("*.dat binary", "* text=auto\n", AttributesStyle); got != "# Added by lazyunity\n* text=auto\n\n*.dat binary" {
		t.Fatalf("no leading comments: %q", got)
	}
	if got, _ := AddMissing("# only comments\n", "* text=auto\n", AttributesStyle); got != "# only comments\n\n# Added by lazyunity\n* text=auto\n" {
		t.Fatalf("only comments: %q", got)
	}
}

// With real git: the user's binary, LFS and -text rules keep winning over
// the template once its missing lines are added.
func TestWriteAttributesKeepsTheUsersRules(t *testing.T) {
	dir, g, run := repo(t)
	mine := "*.png filter=lfs diff=lfs merge=lfs -text\n*.dat binary\nAssets/Raw/** -text\n"
	os.WriteFile(AttributesPath(dir), []byte(mine), 0o644)
	if _, err := g.WriteAttributes(dir, false); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"a.png", "b.dat", "Assets/Raw/c.asset", "Assets/Raw/d.prefab"} {
		if got := run("check-attr", "text", "--", path); !strings.HasSuffix(got, ": text: unset") {
			t.Errorf("%s: %s", path, got)
		}
	}
	if got := run("check-attr", "text", "--", "e.cs"); !strings.HasSuffix(got, ": text: set") {
		t.Errorf("the template still applies elsewhere: %s", got)
	}
}

// Unity YAML files are left to text=auto, which never converts binary
// content: an .asset or a scene can be binary.
func TestTemplateLeavesUnityFilesToTextAuto(t *testing.T) {
	dir, g, run := repo(t)
	if _, err := g.WriteAttributes(dir, false); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{"a.asset": "auto", "b.prefab": "auto", "c.unity": "auto", "d.meta": "set", "LightingData.asset": "unset"} {
		if got := run("check-attr", "text", "--", path); !strings.HasSuffix(got, ": text: "+want) {
			t.Errorf("%s: %s, want %s", path, got, want)
		}
	}
}

func TestMergeBlock(t *testing.T) {
	dir := t.TempDir()
	p := AttributesPath(dir)
	if err := writeMergeBlock(p, true); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if !HasMergeBlock(string(b)) || !strings.Contains(string(b), "*.prefab") {
		t.Fatalf("no block: %s", b)
	}
	if err := writeMergeBlock(p, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("an empty file stayed")
	}
	os.WriteFile(p, []byte("* text=auto\n"), 0o644)
	writeMergeBlock(p, true)
	writeMergeBlock(p, true) // once only
	b, _ = os.ReadFile(p)
	if strings.Count(string(b), mergeBegin) != 1 {
		t.Fatalf("twice: %s", b)
	}
	writeMergeBlock(p, false)
	if b, _ = os.ReadFile(p); string(b) != "* text=auto\n" {
		t.Fatalf("left %q", b)
	}
}

// repo makes a git repository and returns it with a git runner in it.
func repo(t *testing.T) (string, Git, func(args ...string) string) {
	t.Helper()
	exe, err := exec.LookPath("git")
	if err != nil {
		t.Skip("needs git")
	}
	dir := t.TempDir()
	g := Git{Exe: exe}
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(exe, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t",
			"GIT_COMMITTER_EMAIL=t@t", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
		out, _ := cmd.CombinedOutput()
		return strings.TrimSpace(string(out))
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	if err := g.Init(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	run("checkout", "-q", "-b", "main")
	return dir, g, run
}

func TestRootAndInit(t *testing.T) {
	dir, g, _ := repo(t)
	ctx := context.Background()
	sub := filepath.Join(dir, "Game")
	os.MkdirAll(sub, 0o755)
	root, err := g.Root(ctx, sub)
	if err != nil || root == "" {
		t.Fatalf("Root = %q, %v", root, err)
	}
	if rel := ProjectRel(root, sub); rel != "Game" {
		t.Fatalf("ProjectRel = %q", rel)
	}
	if root, err := g.Root(ctx, t.TempDir()); err != nil || root != "" {
		t.Fatalf("outside a repo: %q, %v", root, err)
	}
	if root, err := g.Root(ctx, filepath.Join(dir, "missing")); err != nil || root != "" {
		t.Fatalf("missing folder: %q, %v", root, err)
	}
}

// The link lazyunity set up follows its project's Editor; another project's
// link is left alone.
func TestMergeFollowsTheProjectsEditor(t *testing.T) {
	dir, g, _ := repo(t)
	ctx := context.Background()
	game := filepath.Join(dir, "Game")
	os.MkdirAll(game, 0o755)
	l := NewLink(dir, game, "6000.0.1f1", filepath.Join(dir, "a", "UnityYAMLMerge"))
	if l.Project != "Game" || strings.Contains(l.Binary, `\`) {
		t.Fatalf("link %+v", l)
	}
	if err := g.EnableMerge(ctx, dir, l); err != nil {
		t.Fatal(err)
	}
	st, err := g.Merge(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if st.Outdated(l) {
		t.Errorf("the same link is outdated: %+v vs %+v", st.Link, l)
	}
	if moved := NewLink(dir, game, "6000.1.0f1", filepath.Join(dir, "b", "UnityYAMLMerge")); !st.Outdated(moved) {
		t.Error("another Editor is not followed")
	}
	if other := NewLink(dir, dir, "6000.1.0f1", "x"); st.Outdated(other) {
		t.Error("another project's link would move")
	}
}

// Only "not a git repository" means none: git exits with 128 for other
// failures too, and those are errors.
func TestDubiousOwnershipIsAnError(t *testing.T) {
	exe, err := exec.LookPath("git")
	if err != nil {
		t.Skip("needs git")
	}
	dir := t.TempDir()
	cmd := exec.Command(exe, "rev-parse", "--show-toplevel")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if !notARepository(string(out), err) {
		t.Fatalf("outside a repository: %q %v", out, err)
	}
	dubious := "fatal: detected dubious ownership in repository at '/x'\nTo add an exception for this directory, call: ..."
	if notARepository(dubious, err) { // the same exit code, 128
		t.Error("dubious ownership counts as no repository")
	}
}

func TestEnableAndDisableMerge(t *testing.T) {
	dir, g, run := repo(t)
	ctx := context.Background()
	l := Link{Project: ".", Editor: "6000.3.1f1", Binary: "/Apps/Unity 6/UnityYAMLMerge"}
	if err := g.EnableMerge(ctx, dir, l); err != nil {
		t.Fatal(err)
	}
	st, err := g.Merge(ctx, dir)
	if err != nil || !st.Enabled || !st.Ours || st.Link != l {
		t.Fatalf("Merge = %+v, %v", st, err)
	}
	if tool := run("config", "--local", "merge.tool"); tool != Driver {
		t.Fatalf("merge.tool = %q", tool)
	}
	if cmd := run("config", "--local", "mergetool."+Driver+".cmd"); !strings.HasPrefix(cmd, "'/Apps/Unity 6/UnityYAMLMerge' merge -p") {
		t.Fatalf("tool cmd = %q", cmd)
	}
	if err := g.DisableMerge(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if st, _ := g.Merge(ctx, dir); st.Enabled {
		t.Fatalf("still enabled: %+v", st)
	}
	if tool := run("config", "--local", "merge.tool"); tool != "" {
		t.Fatalf("merge.tool left: %q", tool)
	}
	if _, err := os.Stat(AttributesPath(dir)); !os.IsNotExist(err) {
		t.Fatal(".gitattributes left behind")
	}

	// a merge tool of the user's own stays
	run("config", "--local", "merge.tool", "vimdiff")
	g.EnableMerge(ctx, dir, l)
	g.DisableMerge(ctx, dir)
	if tool := run("config", "--local", "merge.tool"); tool != "vimdiff" {
		t.Fatalf("merge.tool = %q", tool)
	}
}

// TestDriverInAMerge runs real merges through the driver, with a stand-in
// for UnityYAMLMerge.
func TestDriverInAMerge(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in is a shell script")
	}
	dir, g, run := repo(t)
	ctx := context.Background()
	// the stand-in merges cleanly unless theirs says CONFLICT: it writes "merged"
	fake := filepath.Join(t.TempDir(), "Unity YAMLMerge")
	os.WriteFile(fake, []byte("#!/bin/sh\n# merge -h --fallback none --force base theirs mine out\n"+
		"if grep -q CONFLICT \"$7\"; then exit 2; fi\necho merged > \"$9\"\n"), 0o755)
	if err := g.EnableMerge(ctx, dir, Link{Project: ".", Editor: "v", Binary: fake}); err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) { os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644) }
	write("a.prefab", "base\n")
	run("add", ".")
	run("commit", "-q", "-m", "base")
	run("checkout", "-q", "-b", "other")
	write("a.prefab", "theirs\n")
	run("commit", "-q", "-am", "theirs")
	run("checkout", "-q", "main")
	write("a.prefab", "mine\n")
	run("commit", "-q", "-am", "mine")
	run("merge", "-q", "--no-edit", "other")
	if b, _ := os.ReadFile(filepath.Join(dir, "a.prefab")); string(b) != "merged\n" {
		t.Fatalf("clean merge gave %q; status %s", b, run("status", "--short"))
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.lazyunity")); len(left) > 0 {
		t.Fatalf("left behind: %v", left)
	}

	// conflicts left: git's markers, and the file is conflicted
	run("checkout", "-q", "-b", "other2", "HEAD~1")
	write("a.prefab", "CONFLICT\n")
	run("commit", "-q", "-am", "theirs2")
	run("checkout", "-q", "main")
	run("merge", "-q", "--no-edit", "other2")
	b, _ := os.ReadFile(filepath.Join(dir, "a.prefab"))
	if !strings.Contains(string(b), "<<<<<<< ours") || !strings.HasPrefix(run("status", "--short", "a.prefab"), "UU") {
		t.Fatalf("conflict gave %q; status %s", b, run("status", "--short"))
	}
}
