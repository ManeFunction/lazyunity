// Package selfupdate looks for newer releases of lazyunity, and updates it the
// way it was installed: with the package manager that owns it, with go
// install, or with the install script for a release binary.
package selfupdate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/ManeFunction/lazyunity/internal/launch"
)

// Releases is the page of lazyunity's releases.
const Releases = "https://github.com/ManeFunction/lazyunity/releases"

// release is "true" in the binaries GoReleaser builds: see .goreleaser.yaml.
var release string

// scripts is where the tags of lazyunity are, with install.sh and install.ps1
// in each. The app takes the script of the release it updates to, not main's,
// which may be ahead of any release.
var scripts = "https://raw.githubusercontent.com/ManeFunction/lazyunity"

// ---- the newest release --------------------------------------------------------

// latestRelease asks GitHub for the version of the newest release, such as "0.3.0";
// pre-releases do not count. It reads where releases/latest redirects to,
// which, unlike the API, has no hourly limit. page is the releases page.
func latestRelease(ctx context.Context, page string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, page+"/latest", nil)
	if err != nil {
		return "", err
	}
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	to := resp.Header.Get("Location")
	_, tag, ok := strings.Cut(to, "/releases/tag/v")
	if _, valid := parse(tag); !ok || !valid {
		return "", fmt.Errorf("GitHub answered %s, to %q", resp.Status, to)
	}
	return tag, nil
}

// wingetManifests lists the versions of lazyunity that Microsoft has accepted
// into WinGet, a folder for each.
const wingetManifests = "https://api.github.com/repos/microsoft/winget-pkgs/contents/manifests/m/ManeFunction/lazyunity"

// Latest asks for the newest version that in can update to. WinGet gets a
// release only once Microsoft has reviewed it, days or weeks later, so an
// install from there asks WinGet's repository instead of the releases.
func (in Install) Latest(ctx context.Context) (string, error) {
	if in.Method == WinGet {
		return latestWinGet(ctx, wingetManifests)
	}
	return latestRelease(ctx, Releases)
}

func latestWinGet(ctx context.Context, api string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, api, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK { // 404 until the first version is accepted
		return "", fmt.Errorf("GitHub answered %s", resp.Status)
	}
	var entries []struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&entries); err != nil {
		return "", err
	}
	latest := ""
	for _, e := range entries {
		if _, ok := parse(e.Name); ok && (latest == "" || Newer(e.Name, latest)) {
			latest = e.Name
		}
	}
	if latest == "" {
		return "", fmt.Errorf("WinGet has no version of lazyunity")
	}
	return latest, nil
}

// Newer reports whether version a is newer than b. A version that cannot be
// read is never newer, nor older.
func Newer(a, b string) bool {
	x, ok := parse(a)
	y, ok2 := parse(b)
	if !ok || !ok2 {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

// parse reads X.Y.Z, with an optional -suffix, which sorts before the release
// itself.
func parse(v string) (n [4]int, ok bool) {
	v, _, pre := strings.Cut(v, "-")
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return n, false
	}
	for i, p := range parts {
		x, err := strconv.ParseUint(p, 10, 31)
		if err != nil {
			return n, false
		}
		n[i] = int(x)
	}
	if !pre {
		n[3] = 1
	}
	return n, true
}

// ---- how lazyunity was installed -----------------------------------------------

// Method is the way lazyunity was installed.
type Method int

const (
	// Unknown is a build lazyunity cannot update, such as one from source.
	Unknown Method = iota
	Homebrew
	Scoop
	WinGet
	GoInstall
	// Script is a release binary that no package manager owns: put there by
	// the install script, or by hand.
	Script
)

// Install is an installed lazyunity.
type Install struct {
	Method Method
	// Exe is the program to start once updated.
	Exe  string
	goos string
}

// Current is the lazyunity that runs now.
func Current(goos string) Install {
	exe, err := os.Executable()
	if err != nil {
		return Install{goos: goos}
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	// only go install of a published version records the module's checksum
	info, ok := debug.ReadBuildInfo()
	return detect(goos, exe, ok && info.Main.Sum != "", release == "true")
}

// detect tells the method by where exe, a path without symlinks, is, and by
// how it was built.
func detect(goos, exe string, goInstalled, released bool) Install {
	in := Install{Exe: exe, goos: goos}
	p, name := exe, "lazyunity"
	if goos == "windows" {
		p, name = strings.ToLower(strings.ReplaceAll(exe, `\`, "/")), "lazyunity.exe"
	}
	if prefix, _, ok := strings.Cut(p, "/Cellar/lazyunity/"); ok {
		// the folder of this version goes away with the update, the link stays
		in.Method, in.Exe = Homebrew, prefix+"/bin/lazyunity"
		return in
	}
	switch {
	case goos == "windows" && strings.Contains(p, "/apps/lazyunity/"):
		in.Method = Scoop
	case goos == "windows" && strings.Contains(p, "/winget/packages/"):
		in.Method = WinGet
	case path.Base(p) != name: // the updates below write a file of this name
	case goInstalled:
		in.Method = GoInstall
	case released:
		in.Method = Script
	}
	return in
}

// dir is the folder of the program, spelled as the system does.
func (in Install) dir() string {
	i := strings.LastIndex(in.Exe, "/")
	if in.goos == "windows" {
		i = strings.LastIndexAny(in.Exe, `/\`)
	}
	return in.Exe[:max(i, 0)]
}

// AfterExit reports whether the update can run only once lazyunity has quit:
// Scoop refuses to update a running program, and WinGet cannot replace one.
func (in Install) AfterExit() bool { return recipes[in.Method].afterExit != "" }

// Describe says what updates lazyunity to version. It is "" for Unknown.
func (in Install) Describe(version string) string {
	if d := recipes[in.Method].describe; d != nil {
		return d(in, version)
	}
	return ""
}

// ---- updating ------------------------------------------------------------------

const (
	formula  = "manefunction/tap/lazyunity"
	wingetID = "ManeFunction.lazyunity"
	module   = "github.com/ManeFunction/lazyunity/cmd/lazyunity"
)

// recipe is how a method updates lazyunity. The scripts take paths and versions
// from the environment, so that a shell never parses them. The PowerShell ones
// throw when they fail.
type recipe struct {
	describe func(in Install, version string) string
	// sh and ps update lazyunity while it runs, on Unix and on Windows; "" when
	// the method cannot do that there.
	sh, ps string
	env    func(in Install, version string) []string // what sh and ps read
	// afterExit is the PowerShell that updates lazyunity once it has quit.
	afterExit string
}

// recipes has every method but Unknown.
var recipes = map[Method]recipe{
	Homebrew: {
		describe: func(Install, string) string { return "brew upgrade " + formula },
		sh:       `"$LAZYUNITY_BREW" update && "$LAZYUNITY_BREW" upgrade ` + formula,
		env:      func(in Install, _ string) []string { return []string{"LAZYUNITY_BREW=" + in.dir() + "/brew"} },
	},
	Scoop: {
		describe: func(Install, string) string { return "scoop update lazyunity" },
		// Scoop exits with 0 even when it did not update, so the version tells.
		afterExit: `function Installed { & (Join-Path (scoop prefix lazyunity) 'lazyunity.exe') --version }
$was = Installed
scoop update
scoop update lazyunity
$now = Installed
if (-not $now) { throw 'the updated lazyunity does not start' }
if ($now -eq $was) { throw "Scoop left $was in place" }`,
	},
	WinGet: {
		describe:  func(Install, string) string { return "winget upgrade " + wingetID },
		afterExit: `winget upgrade --id ` + wingetID + ` --exact; if ($LASTEXITCODE) { throw "winget failed (exit code $LASTEXITCODE)" }`,
	},
	GoInstall: {
		describe: func(_ Install, version string) string { return "go install " + module + "@v" + version },
		sh:       `go install "$LAZYUNITY_MODULE"`,
		ps:       `go install $env:LAZYUNITY_MODULE; if ($LASTEXITCODE) { throw "go failed (exit code $LASTEXITCODE)" }`,
		env: func(in Install, version string) []string {
			// over the running binary, wherever GOBIN points now
			return []string{"LAZYUNITY_MODULE=" + module + "@v" + version, "GOBIN=" + in.dir()}
		},
	},
	Script: {
		describe: func(in Install, _ string) string { return "the install script, " + in.script() },
		sh:       `f=$(mktemp) && trap 'rm -f "$f"' EXIT && curl -fsSL -o "$f" "$LAZYUNITY_SCRIPT" && sh "$f"`,
		ps:       `$ErrorActionPreference = 'Stop'; Invoke-Expression (Invoke-RestMethod -UseBasicParsing $env:LAZYUNITY_SCRIPT)`,
		env: func(in Install, version string) []string {
			return []string{"LAZYUNITY_INSTALL_DIR=" + in.dir(), "LAZYUNITY_KEEP_PATH=1", "LAZYUNITY_SCRIPT=" + scripts + "/v" + version + "/" + in.script()}
		},
	},
}

// script is the install script for the system.
func (in Install) script() string {
	if in.goos == "windows" {
		return "install.ps1"
	}
	return "install.sh"
}

// Command is the process that updates lazyunity to version while it runs, to
// be run with the terminal handed over: when the update fails, it says so and
// waits for Enter. It is an error for an install that cannot do that: an
// Unknown one, and one that is AfterExit.
func (in Install) Command(version string) (*exec.Cmd, error) {
	r := recipes[in.Method]
	do := r.sh
	if in.goos == "windows" {
		do = r.ps
	}
	if do == "" {
		return nil, errors.New("lazyunity cannot update this install while it runs")
	}
	return launch.Script{Text: do, Env: r.env(in, version), Failed: "The update failed"}.Command(in.goos), nil
}

// StartAfterExit opens a console window that waits for this process to quit,
// then updates lazyunity and says how it went. For an install that is AfterExit.
func (in Install) StartAfterExit() error {
	out, err := afterExit(in.Method, os.Getpid()).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func afterExit(method Method, pid int) *exec.Cmd {
	script := fmt.Sprintf(`Write-Host 'Waiting for lazyunity to close...'
Wait-Process -Id %d -ErrorAction SilentlyContinue
try {
%s
Write-Host ''
Write-Host 'Start lazyunity again to use the new version.'
} catch {
Write-Host ''
Write-Host "The update failed: $_"
}
Write-Host 'Press enter to close this window... ' -ForegroundColor Blue -NoNewline
Read-Host | Out-Null`, pid, recipes[method].afterExit)
	// Start-Process gives the window a console of its own; a child of Go's
	// exec would write to the handles it got from lazyunity instead.
	return exec.Command("powershell.exe", "-NoProfile", "-Command",
		"Start-Process powershell.exe -ArgumentList '-NoProfile','-ExecutionPolicy','Bypass','-EncodedCommand','"+launch.EncodePowerShell(script)+"'")
}

// ErrNotYet is an update that ran and changed nothing: a package manager may get
// a release later than GitHub.
var ErrNotYet = errors.New("is not there yet for the way lazyunity was installed")

// Verify checks what Command left: nil when the lazyunity to start next is
// newer than was, the version that asked for want.
func (in Install) Verify(ctx context.Context, was, want string) error {
	switch v := version(ctx, in.Exe); {
	case v == "":
		return fmt.Errorf("its new version does not start: %s", in.Exe)
	case !Newer(v, was):
		return fmt.Errorf("%s %w", want, ErrNotYet)
	}
	return nil
}

// version asks the lazyunity at exe for its version. It is "" when it does not
// say.
func version(ctx context.Context, exe string) string {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, exe, "--version").Output()
	v, ok := strings.CutPrefix(strings.TrimSpace(string(out)), "lazyunity v")
	if !ok {
		return ""
	}
	return v
}
