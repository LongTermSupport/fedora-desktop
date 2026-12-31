package seattext

import (
	"slices"
	"testing"
)

// S3: the docs and the embedded help.
func TestScopeIsTheDocsAndTheHelp(t *testing.T) {
	for p, want := range map[string]Kind{
		"docs/a.md":                          KindText,
		"docs/sub/agent-bus.md":              KindText,
		"docs/image.png":                     KindNone,
		"src-go/internal/teams/usage.txt":    KindText,
		"src-go/internal/ccylaunch/help.txt": KindText,
		"src-go/internal/teams/other.txt":    KindNone,
		"files/var/local/other/x.bash":       KindNone,
		"README.md":                          KindNone,
	} {
		if got := InScope(p); got != want {
			t.Errorf("InScope(%q) = %v, want %v", p, got, want)
		}
	}
}

func findings(kind Kind, text string) []string {
	var got []string
	for _, l := range Lines(kind, text) {
		if f := Finding(l.Template, l.Operands, false); f != "" {
			got = append(got, f)
		}
	}
	return got
}

// S4: a doc line is judged whole; a handle's format and a path's directory are not a finding.
func TestADocLineIsJudgedWholeButAHandleOrPathIsNot(t *testing.T) {
	text := "run `ccy --teams <seat>@<team>`\n" +
		"the handle is `<repo>.<seat>+<host>.lxc`\n" +
		"in `.claude/ccy/pingbus/seats/<team>/<seat>/`\n" +
		"launch with `ccy --teams <team>`\n"
	if got := findings(KindText, text); !slices.Equal(got, []string{FindingLaunch}) {
		t.Fatalf("got %q", got)
	}
}
