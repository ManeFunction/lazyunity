package selfupdate

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"0.3.0", "0.2.0", true},
		{"0.10.0", "0.9.9", true},
		{"0.2.0", "0.2.0", false},
		{"0.1.0", "0.2.0", false},
		{"0.3.0", "0.3.0-rc1", true},
		{"0.3.0-rc1", "0.3.0", false},
		{"nonsense", "0.2.0", false},
		{"0.3.0", "", false},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func TestLatestRelease(t *testing.T) {
	to := "/x/releases/tag/v1.2.3"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/x/releases/latest" {
			t.Errorf("asked for %s", r.URL.Path)
		}
		http.Redirect(w, r, to, http.StatusFound)
	}))
	defer srv.Close()
	if v, err := latestRelease(context.Background(), srv.URL+"/x/releases"); v != "1.2.3" || err != nil {
		t.Errorf("got %q, %v", v, err)
	}
	to = "/x/releases" // what GitHub does without a release
	if v, err := latestRelease(context.Background(), srv.URL+"/x/releases"); err == nil {
		t.Errorf("no release is an error, got %q", v)
	}
}

func TestLatestOnWinGet(t *testing.T) {
	status, body := http.StatusOK, `[{"name":"0.9.0"},{"name":"0.10.0"},{"name":".validation"},{"name":"0.2.0"}]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	defer srv.Close()
	if v, err := latestWinGet(context.Background(), srv.URL); v != "0.10.0" || err != nil {
		t.Errorf("the newest accepted version: %q, %v", v, err)
	}
	body = `[]`
	if v, err := latestWinGet(context.Background(), srv.URL); err == nil {
		t.Errorf("no versions is an error, got %q", v)
	}
	status = http.StatusNotFound
	if v, err := latestWinGet(context.Background(), srv.URL); err == nil {
		t.Errorf("not accepted yet is an error, got %q", v)
	}
}

func TestDetect(t *testing.T) {
	for _, c := range []struct {
		name, goos, exe       string
		goInstalled, released bool
		method                Method
		start, dir            string // start "": exe
	}{
		{name: "brew on Linux", goos: "linux", exe: "/home/linuxbrew/.linuxbrew/Cellar/lazyunity/0.2.0/bin/lazyunity",
			method: Homebrew, start: "/home/linuxbrew/.linuxbrew/bin/lazyunity", dir: "/home/linuxbrew/.linuxbrew/bin"},
		{name: "brew on Apple Silicon", goos: "darwin", exe: "/opt/homebrew/Cellar/lazyunity/0.2.0/bin/lazyunity",
			method: Homebrew, start: "/opt/homebrew/bin/lazyunity", dir: "/opt/homebrew/bin"},
		{name: "scoop", goos: "windows", exe: `C:\Users\Me\scoop\apps\lazyunity\0.2.0\lazyunity.exe`, released: true,
			method: Scoop, dir: `C:\Users\Me\scoop\apps\lazyunity\0.2.0`},
		{name: "winget", goos: "windows", released: true, method: WinGet,
			exe: `C:\Users\Me\AppData\Local\Microsoft\WinGet\Packages\ManeFunction.lazyunity_Microsoft.Winget.Source_8wekyb3d8bbwe\lazyunity.exe`,
			dir: `C:\Users\Me\AppData\Local\Microsoft\WinGet\Packages\ManeFunction.lazyunity_Microsoft.Winget.Source_8wekyb3d8bbwe`},
		{name: "go install", goos: "linux", exe: "/home/me/go/bin/lazyunity", goInstalled: true, method: GoInstall, dir: "/home/me/go/bin"},
		{name: "install.sh", goos: "darwin", exe: "/Users/me/.local/bin/lazyunity", released: true, method: Script, dir: "/Users/me/.local/bin"},
		{name: "install.ps1", goos: "windows", exe: `C:\Users\Me\AppData\Local\Programs\lazyunity\lazyunity.exe`, released: true,
			method: Script, dir: `C:\Users\Me\AppData\Local\Programs\lazyunity`},
		{name: "renamed", goos: "linux", exe: "/home/me/bin/lu", released: true, method: Unknown, dir: "/home/me/bin"},
		{name: "from source", goos: "linux", exe: "/home/me/lazyunity/bin/lazyunity", method: Unknown, dir: "/home/me/lazyunity/bin"},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := detect(c.goos, c.exe, c.goInstalled, c.released)
			if c.start == "" {
				c.start = c.exe
			}
			if in.Method != c.method || in.Exe != c.start || in.dir() != c.dir {
				t.Errorf("got method %d, exe %q, dir %q", in.Method, in.Exe, in.dir())
			}
			if (in.Describe("1.2.3") == "") != (c.method == Unknown) {
				t.Errorf("described as %q", in.Describe("1.2.3"))
			}
		})
	}
}

// Every method updates lazyunity in one way on each system it is for, and no
// command is made for one that cannot.
func TestEveryMethodUpdates(t *testing.T) {
	for _, c := range []struct {
		goos    string
		methods []Method // the ones that update in place
	}{
		{"linux", []Method{Homebrew, GoInstall, Script}},
		{"windows", []Method{GoInstall, Script}},
	} {
		for m := Unknown; m <= Script; m++ {
			in := Install{Method: m, Exe: "/bin/lazyunity", goos: c.goos}
			cmd, err := in.Command("1.2.3")
			if want := slices.Contains(c.methods, m); (err == nil) != want || (cmd != nil) != want {
				t.Errorf("%s, method %d: %v, %v", c.goos, m, cmd, err)
			}
		}
	}
}

// fakeTool writes a program that logs its arguments and the variable env.
func fakeTool(t *testing.T, dir, name, env string) (log string) {
	t.Helper()
	log = filepath.Join(dir, name+".log")
	script := "#!/bin/sh\necho \"$* $" + env + "\" >> '" + log + "'\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return log
}

func TestCommandOnUnix(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("runs /bin/sh")
	}
	dir := filepath.Join(t.TempDir(), "with space")
	os.MkdirAll(dir, 0o755)
	run := func(in Install) error {
		t.Helper()
		cmd, err := in.Command("1.2.3")
		if err != nil {
			t.Fatal(err)
		}
		out, err := cmd.CombinedOutput()
		t.Logf("%s", out)
		return err
	}
	expect := func(log, want string) {
		t.Helper()
		if b, _ := os.ReadFile(log); string(b) != want {
			t.Errorf("ran %q, want %q", b, want)
		}
	}
	exe := dir + "/lazyunity"

	log := fakeTool(t, dir, "brew", "NONE")
	if err := run(Install{Method: Homebrew, Exe: exe, goos: "linux"}); err != nil {
		t.Error(err)
	}
	expect(log, "update \nupgrade "+formula+" \n")

	log = fakeTool(t, dir, "go", "GOBIN")
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	if err := run(Install{Method: GoInstall, Exe: exe, goos: "linux"}); err != nil {
		t.Error(err)
	}
	expect(log, "install "+module+"@v1.2.3 "+dir+"\n")

	if _, err := os.Stat("/usr/bin/curl"); err != nil {
		t.Skip("needs curl")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1.2.3/install.sh" {
			t.Errorf("the script of the release, not %s", r.URL.Path)
		}
		w.Write([]byte("echo \"$LAZYUNITY_INSTALL_DIR $LAZYUNITY_KEEP_PATH\" > \"$LAZYUNITY_INSTALL_DIR/script.log\"\n"))
	}))
	old := scripts
	defer func() { scripts = old }()
	scripts = srv.URL
	script := Install{Method: Script, Exe: exe, goos: "linux"}
	if err := run(script); err != nil {
		t.Error(err)
	}
	expect(filepath.Join(dir, "script.log"), dir+" 1\n")
	srv.Close()
	if run(script) == nil {
		t.Error("a script that cannot be downloaded is a failed update")
	}
}

// On Windows the running program cannot be replaced by Scoop and WinGet: a
// window waits for it.
func TestAfterExit(t *testing.T) {
	for m, want := range map[Method]string{Scoop: "scoop update lazyunity", WinGet: "winget upgrade --id ManeFunction.lazyunity"} {
		if !(Install{Method: m}).AfterExit() {
			t.Errorf("%d updates after the exit", m)
		}
		args := afterExit(m, 42).Args
		last := args[len(args)-1]
		_, enc, _ := strings.Cut(last, "'-EncodedCommand','")
		enc = strings.TrimSuffix(enc, "'")
		if enc == "" {
			t.Fatalf("no encoded script: %q", last)
		}
		script := decode(t, enc)
		if !strings.Contains(script, "The update failed") {
			t.Errorf("it should tell a failed update:\n%s", script)
		}
		wait, do := strings.Index(script, "Wait-Process -Id 42 "), strings.Index(script, want)
		if wait < 0 || do < wait {
			t.Errorf("it should wait, then run %q:\n%s", want, script)
		}
	}
	for _, m := range []Method{Homebrew, GoInstall, Script} {
		if (Install{Method: m}).AfterExit() {
			t.Errorf("%d updates in place", m)
		}
	}
}

func TestVerify(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("runs a shell script")
	}
	exe := filepath.Join(t.TempDir(), "lazyunity")
	os.WriteFile(exe, []byte("#!/bin/sh\necho lazyunity v1.2.3\n"), 0o755)
	in, ctx := Install{Method: Homebrew, Exe: exe}, context.Background()
	if err := in.Verify(ctx, "1.2.0", "1.2.3"); err != nil {
		t.Errorf("updated: %v", err)
	}
	if err := in.Verify(ctx, "1.2.3", "1.3.0"); !errors.Is(err, ErrNotYet) {
		t.Errorf("a package manager that is behind: %v", err)
	}
	in.Exe += "-gone"
	if err := in.Verify(ctx, "1.2.0", "1.2.3"); err == nil || errors.Is(err, ErrNotYet) {
		t.Errorf("a program that does not start: %v", err)
	}
}

func decode(t *testing.T, s string) string {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(slices.DeleteFunc(b, func(c byte) bool { return c == 0 })) // ASCII only
}
