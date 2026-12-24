package toolrange_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/toolrange"
)

func TestStatusSaysWhatIsWrongWithAHost(t *testing.T) {
	good := entry(t, "0.1.80")
	good.KeyID = "id:" + releaseKey
	pinned, unlisted, old, ahead, next := good, good, good, good, entry(t, "0.1.81")
	pinned.KeyID, unlisted.KeyID = toolrange.LegacyPin, "id:"+otherKey
	old.Version, ahead.Version = entry(t, "0.1.71").Version, entry(t, "0.2.0").Version
	for name, tc := range map[string]struct {
		state toolrange.State
		red   bool
		says  string
	}{
		"in order":           {toolrange.State{Confirmed: &good}, false, "0.1.80"},
		"from the pin":       {toolrange.State{Confirmed: &pinned}, false, "legacy-pin"},
		"not installed":      {toolrange.State{}, false, "not on this host"},
		"held, not on":       {toolrange.State{}.Hold(next.Version), false, "holds back 0.1.81"},
		"first, cut short":   {toolrange.State{Pending: &next}, true, "0.1.81 was not finished"},
		"cut short":          {toolrange.State{Confirmed: &good, Pending: &next}, true, "0.1.81 was not finished"},
		"key not listed":     {toolrange.State{Confirmed: &unlisted}, true, "no longer listed"},
		"below the range":    {toolrange.State{Confirmed: &old}, true, "below the range"},
		"above the range":    {toolrange.State{Confirmed: &ahead}, true, "above the range"},
		"excepted":           {toolrange.State{Confirmed: &good}, true, "except list"},
		"holding":            {toolrange.State{Confirmed: &good}.Hold(next.Version), false, "holds back 0.1.81"},
		"previous one known": {toolrange.State{Confirmed: &good, Previous: &old}, false, "before it: 0.1.71"},
	} {
		r := row(t, "^0.1.72")
		if name == "excepted" {
			r = row(t, "^0.1.72", "0.1.80")
		}
		got, err := toolrange.Status([]toolrange.Row{r}, toolrange.Lock{"teamchat": tc.state}, fakeVerifier{})
		if err != nil || len(got) != 1 {
			t.Fatal(got, err)
		}
		if got[0].Red != tc.red || got[0].Tool != "teamchat" || !strings.Contains(got[0].Text, tc.says) {
			t.Errorf("%s: %+v, want red %v and %q", name, got[0], tc.red, tc.says)
		}
	}
}

func TestStatusNamesALockedToolThatHasNoRow(t *testing.T) {
	good := entry(t, "0.1.80")
	got, err := toolrange.Status(nil, toolrange.Lock{"gone": {Confirmed: &good}}, fakeVerifier{})
	if err != nil || len(got) != 1 || !got[0].Red || !strings.Contains(got[0].Text, "no range") {
		t.Fatalf("%+v %v", got, err)
	}
}
