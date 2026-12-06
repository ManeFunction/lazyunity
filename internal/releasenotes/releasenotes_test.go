package releasenotes

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	md := strings.Join([]string{
		"### Known Issues in 6000.0.30f1",
		"",
		"- Asset - Database: Crash on `Load<T>` \\(sometimes\\)",
		"    ([UUM-14959](https://issuetracker.unity3d.com/issues/crash))",
		"",
		"- HDRP: Compositor breaks.<br>",
		"    https://issuetracker.unity3d.com/product/unity/issues/guid/UUM-84610",
		"",
		"#### Fixes",
		"",
		"- Build: Removed APIs:<br>",
		"    - `BuildOptions.A`<br>",
		"    - `BuildOptions.B`",
		"    *First seen in 6000.3.0a1.*",
		"",
		"**Packages deprecated**",
		"",
		"- Renamed \\[`Node.selected`\\]\\(https://docs.unity3d.com/x.html\\) to `Node.invoked`.",
		"- com.unity.x: [3.4.1](https://docs/a) to [3.5.0](https://docs/b)",
		"- : Crash with no area",
	}, "\n")
	want := []Block{
		{Heading, 3, "Known Issues in 6000.0.30f1"},
		{Item, 0, "Asset - Database: Crash on Load<T> (sometimes) (UUM-14959)"},
		{Item, 0, "HDRP: Compositor breaks. (UUM-84610)"},
		{Heading, 4, "Fixes"},
		{Item, 0, "Build: Removed APIs:"},
		{Item, 1, "BuildOptions.A"},
		{Item, 1, "BuildOptions.B First seen in 6000.3.0a1."},
		{Heading, 5, "Packages deprecated"},
		{Item, 0, "Renamed Node.selected to Node.invoked."},
		{Item, 0, "com.unity.x: 3.4.1 to 3.5.0"},
		{Item, 0, "Crash with no area"},
	}
	if got := Parse(md); !reflect.DeepEqual(got, want) {
		t.Errorf("Parse:\n got %+v\nwant %+v", got, want)
	}
}

// api serves a release list and the notes files it names.
func api(t *testing.T, versions ...string) (*Client, *[]string) {
	t.Helper()
	var asked []string
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/releases", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("version")
		asked = append(asked, q+"@"+r.URL.Query().Get("offset"))
		var items []string
		for _, v := range versions {
			if strings.Contains(v, q) {
				items = append(items, fmt.Sprintf(`{"version":%q,"releaseNotes":{"url":%q}}`, v, srv.URL+"/notes/"+v))
			}
		}
		fmt.Fprintf(w, `{"total":%d,"results":[%s]}`, len(items), strings.Join(items, ","))
	})
	mux.HandleFunc("/notes/", func(w http.ResponseWriter, r *http.Request) {
		v := strings.TrimPrefix(r.URL.Path, "/notes/")
		fmt.Fprintf(w, "### %s Release Notes\n\n- Editor: Fixed in %s.\n", v, v)
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &Client{HTTP: srv.Client(), API: srv.URL + "/releases"}, &asked
}

func TestVersionPicksTheExactRelease(t *testing.T) {
	c, _ := api(t, "6000.4.0b11", "6000.4.0b10", "6000.4.0b1")
	n, err := c.Version(context.Background(), "6000.4.0b1")
	if err != nil || len(n.Blocks) != 2 || n.Blocks[1].Text != "Editor: Fixed in 6000.4.0b1." {
		t.Errorf("Version: %+v %v", n, err)
	}
	if _, err := c.Version(context.Background(), "6000.4.0b2"); err == nil {
		t.Errorf("a version the API does not list is an error")
	}
}

func TestBetween(t *testing.T) {
	c, _ := api(t, "6000.0.32f1", "6000.0.31f2", "6000.0.31f1", "6000.0.30f1", "6000.0.29f1", "6000.1.0f1")
	list, err := c.Between(context.Background(), "6000.0.30f1", "6000.0.31f2")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, n := range list {
		if n.Err != nil || len(n.Blocks) == 0 {
			t.Errorf("%s: %v", n.Version, n.Err)
		}
		got = append(got, n.Version)
	}
	if want := []string{"6000.0.31f2", "6000.0.31f1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Between = %v, want %v", got, want)
	}
	if _, err := c.Between(context.Background(), "6000.0.30f1", "6000.1.0f1"); err == nil {
		t.Errorf("versions of two release lines are an error")
	}
}

func TestLineReadsTheFirstFinalAndEveryPatchUpToTheRelease(t *testing.T) {
	c, _ := api(t, "6000.3.3f1", "6000.3.2f1", "6000.3.1f2", "6000.3.1f1", "6000.3.0f1", "6000.3.0b10", "6000.3.0b9")
	list, err := c.Line(context.Background(), "6000.3.2f1")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, n := range list {
		got = append(got, n.Version)
	}
	if want := []string{"6000.3.0f1", "6000.3.1f1", "6000.3.1f2", "6000.3.2f1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Line = %v, want %v", got, want)
	}
	// a beta stands alone
	list, err = c.Line(context.Background(), "6000.3.0b10")
	if err != nil || len(list) != 1 || list[0].Version != "6000.3.0b10" {
		t.Errorf("Line of a beta = %+v %v", list, err)
	}
}
