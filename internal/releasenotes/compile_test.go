package releasenotes

import (
	"reflect"
	"strings"
	"testing"
)

func notes(version, md string) Notes { return Notes{Version: version, Blocks: Parse(md)} }

func texts(es []Entry) []string {
	var out []string
	for _, e := range es {
		out = append(out, e.Blocks[0].Text+" @"+e.Version)
	}
	return out
}

func TestCompile(t *testing.T) {
	f1 := notes("6000.3.0f1", strings.Join([]string{
		"### Known Issues in 6000.3.0f1", "", "- Editor: Old issue", "",
		"### New 6000.3.0f1 Entries since 6000.3.0b10", "", "#### Fixes", "",
		"- Editor: Fixed late. (UUM-2)", "",
		"- Editor: Fixed a beta regression. (UUM-9)<br>", "    *First seen in 6000.3.0a5.*", "",
		"#### New 6000.3.0f1 Package Changes since 6000.3.0b10", "", "#### Packages updated", "",
		"- com.unity.render-pipelines.high-definition: [17.3.1](https://x) to [17.3.2](https://x)", "",
		"### Final 6000.3.0f1 Release Notes", "", "#### Features", "", "- Graphics: A feature.", "",
		"#### Fixes", "", "- Audio: Fixed audio. (UUM-1)", "", "- Editor: Fixed late. (UUM-2)", "",
		"#### Final 6000.3.0f1 Package changes", "", "#### Packages updated", "",
		"- com.unity.render-pipelines.high-definition: [17.2.0](https://x) to [17.3.2](https://x)", "",
		"- com.unity.inputsystem: [1.14.0](https://x) to [1.15.0](https://x)",
	}, "\n"))
	p1 := notes("6000.3.1f1", strings.Join([]string{
		"### Known Issues in 6000.3.1f1", "", "- Editor: New issue", "",
		"### 6000.3.1f1 Release Notes", "", "#### Fixes", "",
		"- Audio: Fixed audio again. (UUM-1)", "", "- 2D: Fixed sprites. (UUM-3)", "",
		"#### Package changes in 6000.3.1f1", "", "#### Packages updated", "",
		"- com.unity.inputsystem: [1.15.0](https://x) to [1.16.0](https://x)", "",
		"- com.unity.new: [1.0.0](https://x) to [1.0.1](https://x)", "",
		"**Packages added**", "", "- [com.unity.added@1.0.0](https://x)", "",
		"**Packages deprecated**", "", `- com.havok.physics - "No longer supported."`,
	}, "\n"))
	p2 := notes("6000.3.2f1", strings.Join([]string{
		"### 6000.3.2f1 Release Notes", "", "#### Packages updated", "",
		"- com.unity.inputsystem: [1.16.0](https://x) to [1.17.0](https://x)", "",
		"- com.unity.added: [1.0.0](https://x) to [1.1.0](https://x)", "",
		"**Packages deprecated**", "", `- com.havok.physics - "No longer supported."`,
	}, "\n"))
	c := Compile([]Notes{f1, p1, p2})
	if c.Base != "6000.3.0f1" || c.Version != "6000.3.2f1" || len(c.Read) != 3 {
		t.Errorf("compiled %s up to %s from %v", c.Base, c.Version, c.Read)
	}
	if len(c.Known) != 0 {
		t.Errorf("only the newest release's known issues are kept, and it has none: %v", texts(c.Known))
	}
	got := map[string][]string{}
	var titles []string
	for _, s := range c.Sections {
		titles = append(titles, s.Title)
		got[s.Title] = texts(s.Entries)
	}
	if want := []string{"Features", "Fixes", "Packages added", "Packages updated", "Packages deprecated"}; !reflect.DeepEqual(titles, want) {
		t.Errorf("sections = %v, want %v", titles, want)
	}
	want := map[string][]string{
		"Features": {"Graphics: A feature. @6000.3.0f1"},
		// each issue once, sorted, with the release that first listed it
		"Fixes": {
			"2D: Fixed sprites. (UUM-3) @6000.3.1f1",
			"Audio: Fixed audio. (UUM-1) @6000.3.0f1",
			"Editor: Fixed a beta regression. (UUM-9) @6000.3.0f1",
			"Editor: Fixed late. (UUM-2) @6000.3.0f1",
		},
		// added, then updated: listed as added, at the last version
		"Packages added": {"com.unity.added: 1.1.0 @6000.3.2f1"},
		// one line a package, from the first version to the last
		"Packages updated": {
			"com.unity.inputsystem: 1.14.0 → 1.17.0 @6000.3.2f1",
			"com.unity.new: 1.0.0 → 1.0.1 @6000.3.1f1",
			"com.unity.render-pipelines.high-definition: 17.2.0 → 17.3.2 @6000.3.0f1",
		},
		"Packages deprecated": {"com.havok.physics: \"No longer supported.\" @6000.3.2f1"},
	}
	for title, w := range want {
		if !reflect.DeepEqual(got[title], w) {
			t.Errorf("%s:\n got %q\nwant %q", title, got[title], w)
		}
	}

	if c := Compile([]Notes{f1, p1}); len(c.Known) != 1 || c.Known[0].Blocks[0].Text != "Editor: New issue" {
		t.Errorf("the known issues are the newest release's: %v", texts(c.Known))
	}
}
