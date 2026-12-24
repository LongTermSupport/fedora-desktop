package ftpcamera

import (
	"slices"
	"strings"
	"testing"
)

func TestParseModesAndModifiers(t *testing.T) {
	o, help, problems := parse([]string{"--async", "--view", "--hotspot", "--debug-ftp"})
	if help || problems != nil || !o.async || o.asyncCopy || o.viewer != viewRAW || !o.hotspot || !o.debugFTP || !o.server() {
		t.Fatalf("%+v %v %v", o, help, problems)
	}
	o, help, problems = parse([]string{"--view-jpg"})
	if o.viewer != viewJPG || !o.server() || help || problems != nil {
		t.Fatalf("%+v", o)
	}
}

func TestParseNonServerModes(t *testing.T) {
	for _, flag := range []string{"--sort", "--pass", "--push", "--copy", "--copy-preflight", "--prune"} {
		o, help, problems := parse([]string{flag})
		if problems != nil || o.server() || help {
			t.Errorf("%s: %+v %v", flag, o, problems)
		}
	}
}

// Issue 720: a launch is read from the config's three keys; nothing set is the async copy with no
// hotspot and no viewer.
func TestReadLaunch(t *testing.T) {
	cases := []struct {
		name string
		cfg  map[string]string
		want launch
		flag []string
		row  string
	}{
		{"nothing set", nil, launch{mode: "async-copy"}, []string{"--async-copy"}, "Start: async-copy, no hotspot, no viewer"},
		{"async, RAW", map[string]string{"LAUNCH_MODE": "async", "LAUNCH_VIEWER": "RAW"}, launch{mode: "async", viewer: viewRAW}, []string{"--async", "--view"}, "Start: async, no hotspot, view RAW"},
		{"default, hotspot", map[string]string{"LAUNCH_MODE": "default", "LAUNCH_HOTSPOT": "yes"}, launch{mode: "default", hotspot: true}, []string{"--hotspot"}, "Start: default, use hotspot, no viewer"},
		{"explicit none and no", map[string]string{"LAUNCH_VIEWER": "none", "LAUNCH_HOTSPOT": "no"}, launch{mode: "async-copy"}, []string{"--async-copy"}, "Start: async-copy, no hotspot, no viewer"},
	}
	for _, tc := range cases {
		got, problem := readLaunch(tc.cfg)
		if problem != "" || got != tc.want {
			t.Errorf("%s: %+v %q, want %+v", tc.name, got, problem, tc.want)
			continue
		}
		if f := got.flags(); !slices.Equal(f, tc.flag) {
			t.Errorf("%s: flags %q, want %q", tc.name, f, tc.flag)
		}
		if row := launchStartRow(got.mode, got.hotspotWord(), got.viewerWord()); row != tc.row {
			t.Errorf("%s: row %q, want %q", tc.name, row, tc.row)
		}
	}
}

// Issue 720: each setting outside its words is a problem line naming the key, the value and the words.
func TestReadLaunchRefusesOtherWords(t *testing.T) {
	for key, bad := range map[string]string{"LAUNCH_MODE": "sort", "LAUNCH_VIEWER": "PNG", "LAUNCH_HOTSPOT": "maybe"} {
		_, problem := readLaunch(map[string]string{key: bad})
		if want := "ERROR: " + key + "=" + bad + " is not one of"; !strings.HasPrefix(problem, want) {
			t.Errorf("%s: %q, want it to start %q", key, problem, want)
		}
	}
}
