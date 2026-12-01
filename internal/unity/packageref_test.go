package unity

import "testing"

func TestPackageRef(t *testing.T) {
	for in, want := range map[string]PackageRef{
		"com.example.a":        {"com.example.a", ""},
		"com.example.b@v2.3.4": {"com.example.b", "2.3.4"},
		"com.example.c@1.0.0":  {"com.example.c", "1.0.0"},
		"com.example.d@vnext":  {"com.example.d", "vnext"},
	} {
		if got := ParsePackageRef(in); got != want {
			t.Errorf("ParsePackageRef(%q) = %+v", in, got)
		}
	}
	if got := (PackageRef{"com.example.a", "1.0.0"}).String(); got != "com.example.a@1.0.0" {
		t.Errorf("String = %q", got)
	}
	for _, bad := range []string{"-x", "com.example a", "com.example@", "@1.0.0"} {
		if ValidPackageRef(bad) {
			t.Errorf("%q is valid", bad)
		}
	}
	if got := PackageNames([]string{"a@1", "b"}); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Errorf("PackageNames = %v", got)
	}
}
