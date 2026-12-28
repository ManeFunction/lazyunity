package launch

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func TestSplit(t *testing.T) {
	cases := []struct {
		in   string
		want []string
		err  bool
	}{
		{"code {{dir}}", []string{"code", "{{dir}}"}, false},
		{"  a   b\tc ", []string{"a", "b", "c"}, false},
		{`open -a "Visual Studio Code" {{dir}}`, []string{"open", "-a", "Visual Studio Code", "{{dir}}"}, false},
		{`echo 'it is' fine`, []string{"echo", "it is", "fine"}, false},
		{`echo "it's"`, []string{"echo", "it's"}, false},
		{`a\ b c`, []string{"a b", "c"}, false},
		{`echo ""`, []string{"echo", ""}, false},
		{"$HOME `x` *", []string{"$HOME", "`x`", "*"}, false}, // nothing is expanded
		{"", nil, false},
		{`echo "open`, nil, true},
		{`echo\`, nil, true},
	}
	for _, c := range cases {
		got, err := Split("linux", c.in)
		if (err != nil) != c.err {
			t.Errorf("Split(%q) error = %v, want error %v", c.in, err, c.err)
			continue
		}
		if !c.err && !reflect.DeepEqual(got, c.want) && !(len(got) == 0 && len(c.want) == 0) {
			t.Errorf("Split(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// On Windows a backslash separates folders: it escapes nothing.
func TestSplitKeepsWindowsPaths(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{`C:\Tools\nvim.exe {{dir}}`, []string{`C:\Tools\nvim.exe`, "{{dir}}"}},
		{`"C:\Program Files\Microsoft VS Code\Code.exe" -n {{dir}}`, []string{`C:\Program Files\Microsoft VS Code\Code.exe`, "-n", "{{dir}}"}},
		{`'C:\Program Files\x.exe' {{dir}}`, []string{`C:\Program Files\x.exe`, "{{dir}}"}},
		{`explorer \\server\share\`, []string{"explorer", `\\server\share\`}},
		{`code --goto "{{dir}}\Assets"`, []string{"code", "--goto", `{{dir}}\Assets`}},
	}
	for _, c := range cases {
		got, err := Split("windows", c.in)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("Split(windows, %q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
	if _, err := Split("windows", `"C:\open`); err == nil {
		t.Error("an unterminated quote is still an error on Windows")
	}
	// the same line on Unix escapes
	if got, _ := Split("linux", `C:\Tools\nvim.exe`); got[0] != "C:Toolsnvim.exe" {
		t.Errorf("Unix splitting changed: %q", got)
	}
}

func TestExpandKeepsFolderNamesWhole(t *testing.T) {
	got, err := Expand("linux", "code --goto {{dir}}/Assets", "/home/u/My Game")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"code", "--goto", "/home/u/My Game/Assets"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if _, err := Expand("linux", "   ", "/x"); err == nil {
		t.Error("an empty command must be an error")
	}
	if _, err := Expand("linux", `code "{{dir}}`, "/x"); err == nil {
		t.Error("a broken command must be an error")
	}
}

func TestFolderCommand(t *testing.T) {
	cases := []struct {
		goos, tmpl string
		want       []string
	}{
		{"linux", "", []string{"xdg-open", "/p/My Game"}},
		{"darwin", "", []string{"open", "/p/My Game"}},
		{"windows", "", []string{"explorer", "/p/My Game"}},
		{"linux", "nautilus {{dir}}", []string{"nautilus", "/p/My Game"}},
		{"darwin", "  ", []string{"open", "/p/My Game"}},
	}
	for _, c := range cases {
		got, err := FolderCommand(c.goos, c.tmpl, "/p/My Game")
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("FolderCommand(%q, %q) = %q, %v; want %q", c.goos, c.tmpl, got, err, c.want)
		}
	}
}

func waitForFile(t *testing.T, path string) []byte {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if b, err := os.ReadFile(path); err == nil && len(b) > 0 {
			return b
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s never appeared", path)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestRunStartsADetachedProcess(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell")
	}
	dir := t.TempDir()
	marker := filepath.Join(dir, "marker")
	if err := Run(runtime.GOOS, `sh -c "echo started > '`+marker+`'"`, dir); err != nil {
		t.Fatal(err)
	}
	waitForFile(t, marker)
}

func TestRunReportsAMissingProgram(t *testing.T) {
	if err := Run(runtime.GOOS, "definitely-not-a-program-xyz {{dir}}", "/x"); err == nil {
		t.Error("starting a missing program must fail")
	}
	if err := Editor("/definitely/not/here/Unity", "/p", ""); err == nil {
		t.Error("starting a missing Editor must fail")
	}
}

func TestEditorPassesProjectAndTarget(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell")
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "args")
	script := filepath.Join(dir, "Unity")
	os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > '"+out+"'\n"), 0o755)
	if err := Editor(script, "/p/My Game", "android"); err != nil {
		t.Fatal(err)
	}
	want := "-projectPath\n/p/My Game\n-buildTarget\nandroid\n"
	if got := string(waitForFile(t, out)); got != want {
		t.Errorf("arguments = %q, want %q", got, want)
	}
}

// A program started on its own is reaped once it exits, so it does not stay a
// zombie child of lazyunity.
func TestStartedProgramsAreReaped(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("reads /proc")
	}
	for range 3 {
		if err := Run(runtime.GOOS, "true", ""); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		n := zombieChildren(t)
		if n == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d launched programs are still zombies", n)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func zombieChildren(t *testing.T) int {
	t.Helper()
	me := strconv.Itoa(os.Getpid())
	stats, _ := filepath.Glob("/proc/[0-9]*/stat")
	n := 0
	for _, s := range stats {
		b, err := os.ReadFile(s)
		if err != nil {
			continue
		}
		f := string(b)
		fields := strings.Fields(f[strings.LastIndexByte(f, ')')+2:])
		if len(fields) > 1 && fields[0] == "Z" && fields[1] == me {
			n++
		}
	}
	return n
}

func TestEdit(t *testing.T) {
	env := func(vars map[string]string) func(string) string {
		return func(k string) string { return vars[k] }
	}
	cmd, err := Edit("linux", "", "/p/config.yml", "/p", env(map[string]string{"EDITOR": `nvim -c "set nu"`}))
	if err != nil || !reflect.DeepEqual(cmd.Args, []string{"nvim", "-c", "set nu", "/p/config.yml"}) || cmd.Dir != "/p" {
		t.Errorf("$EDITOR runs on the path, in dir: %v %v", cmd, err)
	}
	cmd, _ = Edit("linux", "", "/p", "/p", env(map[string]string{"EDITOR": "nano", "VISUAL": "code -w"}))
	if cmd.Args[0] != "code" {
		t.Errorf("$VISUAL comes first: %v", cmd.Args)
	}
	cmd, _ = Edit("windows", "", `C:\p\config.yml`, `C:\p`, env(map[string]string{"EDITOR": `C:\Tools\nvim.exe`}))
	if !reflect.DeepEqual(cmd.Args, []string{`C:\Tools\nvim.exe`, `C:\p\config.yml`}) {
		t.Errorf("a Windows $EDITOR keeps its backslashes: %v", cmd.Args)
	}
	if _, err := Edit("linux", "", "/p", "/p", env(nil)); !errors.Is(err, ErrNoEditor) {
		t.Errorf("no editor set: %v", err)
	}
	if _, err := Edit("linux", "", "/p", "/p", env(map[string]string{"EDITOR": `vim "`})); err == nil || errors.Is(err, ErrNoEditor) {
		t.Errorf("a broken $EDITOR is an error of its own: %v", err)
	}
	if runtime.GOOS != "windows" {
		if cmd, err := Edit("linux", "true {{dir}}", "/p", "/p", env(map[string]string{"EDITOR": "vim"})); cmd != nil || err != nil {
			t.Errorf("os.edit starts the editor on its own and wins over $EDITOR: %v %v", cmd, err)
		}
	}
}

func TestShellCommand(t *testing.T) {
	noEnv := func(string) string { return "" }
	unix := ShellCommand("linux", "/bin/zsh", "ls -la", "/p", noEnv)
	if unix.Path != "/bin/zsh" || unix.Args[1] != "-c" || !strings.HasPrefix(unix.Args[2], "ls -la;") || !strings.Contains(unix.Args[2], "$"+returnPromptVar) || !slices.Contains(unix.Env, returnPromptVar+"="+returnPrompt) || unix.Dir != "/p" {
		t.Errorf("unix: %v (dir %q)", unix.Args, unix.Dir)
	}
	if c := ShellCommand("linux", "", "x", "/p", func(string) string { return "/usr/bin/fish" }); c.Args[0] != "/usr/bin/fish" {
		t.Errorf("then $SHELL: %v", c.Args)
	}
	if c := ShellCommand("linux", "", "x", "/p", noEnv); c.Args[0] != "/bin/sh" {
		t.Errorf("falls back to /bin/sh: %v", c.Args)
	}
	win := ShellCommand("windows", "", `dir "C:\Program Files"`, `C:\p`, noEnv)
	if win.Args[0] != "cmd" || !slices.Contains(win.Args, "/C") || !strings.HasPrefix(win.Args[len(win.Args)-1], `dir "C:\Program Files" &`) {
		t.Errorf("windows: %v", win.Args)
	}
}

// os.shell picks the shell on Windows too; $SHELL does not.
func TestShellCommandOnWindows(t *testing.T) {
	gitBash := func(string) string { return "/usr/bin/bash" } // what Git Bash sets
	for _, sh := range []string{"", "cmd", `C:\Windows\System32\CMD.EXE`} {
		if c := ShellCommand("windows", sh, "dir", `C:\p`, gitBash); c.Args[0] != "cmd" {
			t.Errorf("shell %q: %v", sh, c.Args)
		}
	}
	for _, sh := range []string{"pwsh", "powershell.exe", `C:\Program Files\PowerShell\7\pwsh.exe`} {
		c := ShellCommand("windows", sh, "Get-ChildItem", `C:\p`, gitBash)
		if c.Args[0] != sh || !slices.Contains(c.Args, "-EncodedCommand") || !slices.Contains(c.Env, returnPromptVar+"="+returnPrompt) || c.Dir != `C:\p` {
			t.Errorf("shell %q: %v", sh, c.Args)
		}
		script := decodePowerShell(t, c.Args[len(c.Args)-1])
		if !strings.HasPrefix(script, "Get-ChildItem\n") || !strings.Contains(script, "$env:"+returnPromptVar) {
			t.Errorf("shell %q runs %q", sh, script)
		}
	}
	bash := `C:\Program Files\Git\bin\bash.exe`
	if c := ShellCommand("windows", bash, "ls", `C:\p`, gitBash); c.Args[0] != bash || c.Args[1] != "-c" || !strings.HasPrefix(c.Args[2], "ls;") {
		t.Errorf("another shell is a Unix one: %v", c.Args)
	}
}

// The script survives the encoding whole, quotes and all non-ASCII text.
func TestEncodePowerShell(t *testing.T) {
	in := `Write-Host "it's" 'ok' & | % $x; ✓ 𝄞`
	if got := decodePowerShell(t, EncodePowerShell(in)); got != in {
		t.Errorf("round trip = %q, want %q", got, in)
	}
}

func decodePowerShell(t *testing.T, s string) string {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(b)%2 != 0 {
		t.Fatalf("not base64 of UTF-16: %q %v", s, err)
	}
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	return string(utf16.Decode(u))
}

// The prompt reaches the terminal through the environment, whatever it holds.
func TestShellCommandPrintsThePrompt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("runs a Unix shell")
	}
	for _, sh := range []string{"sh", "bash", "zsh", "fish"} {
		path, err := exec.LookPath(sh)
		if err != nil {
			continue
		}
		cmd := ShellCommand("linux", path, "echo hi", t.TempDir(), func(string) string { return "" })
		cmd.Stdin = strings.NewReader("\n")
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil || stderr.Len() > 0 {
			t.Errorf("%s: %v %s", sh, err, stderr.String())
		}
		if want := "hi\n\n" + returnPrompt; string(out) != want {
			t.Errorf("%s: output = %q, want %q", sh, out, want)
		}
	}
}

// A script of lazyunity's own keeps its exit code, cleans up after itself, and
// waits for Enter after a failure, or when it has something to say at the end.
func TestScriptOnUnix(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("runs /bin/sh")
	}
	for _, c := range []struct {
		name, text, done, want string
		code                   int
	}{
		{name: "quiet success", text: "echo hi", want: "hi\n"},
		{name: "success", text: "echo hi", done: "It's \"in\"", want: "hi\n\nIt's \"in\".\n" + returnPrompt},
		{name: "failure", text: "trap 'echo cleaned' EXIT\nexit 3", done: "In", code: 3,
			want: "cleaned\n\nIt failed (exit code 3).\n" + returnPrompt},
		{name: "environment", text: `echo "$X"`, want: "$(id) \"\n"},
	} {
		cmd := Script{Text: c.text, Env: []string{`X=$(id) "`}, Done: c.done, Failed: "It failed"}.Command("linux")
		cmd.Stdin = strings.NewReader("\n")
		out, _ := cmd.Output()
		if string(out) != c.want || cmd.ProcessState.ExitCode() != c.code {
			t.Errorf("%s: exit code %d, %q, want %q", c.name, cmd.ProcessState.ExitCode(), out, c.want)
		}
	}
}

// cmd.exe gets the prompt in the line it parses: none of its special
// characters may be in it.
func TestReturnPromptIsSafeForCmd(t *testing.T) {
	if strings.ContainsAny(returnPrompt, `"&|<>^%!()`) {
		t.Errorf("returnPrompt %q has a character cmd.exe would read", returnPrompt)
	}
}
