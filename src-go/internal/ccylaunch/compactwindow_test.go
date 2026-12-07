package ccylaunch

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// F27 (lts-agentic-ccy issue 119): --compact-window prints the window entry the launcher passes
// into the container, or nothing when the project's own autoCompactWindow is to apply; the
// window in force and where it came from go to stderr.
func TestCompactWindow(t *testing.T) {
	cases := []struct {
		name     string
		export   string
		files    map[string]string
		stdout   string
		inStderr []string
	}{
		{"no setting", "", nil, "CLAUDE_CODE_AUTO_COMPACT_WINDOW=600000\n", []string{"600000 tokens, the ccy default"}},
		{
			"project", "",
			map[string]string{".claude/settings.json": `{"autoCompactWindow": 480000}`},
			"",
			[]string{"480000 tokens, the project's autoCompactWindow in .claude/settings.json"},
		},
		{
			"export", "500000",
			map[string]string{".claude/settings.json": `{"autoCompactWindow": 480000}`},
			"CLAUDE_CODE_AUTO_COMPACT_WINDOW=500000\n",
			[]string{"500000 tokens, from CLAUDE_CODE_AUTO_COMPACT_WINDOW exported"},
		},
		{
			"ccy.env", "",
			map[string]string{".claude/ccy/ccy.env": "# a note\nexport CLAUDE_CODE_AUTO_COMPACT_WINDOW=400000\n"},
			"CLAUDE_CODE_AUTO_COMPACT_WINDOW=600000\n",
			[]string{"600000 tokens", ".claude/ccy/ccy.env sets CLAUDE_CODE_AUTO_COMPACT_WINDOW", "wins"},
		},
		{
			"ccy.env comment", "",
			map[string]string{".claude/ccy/ccy.env.local": "# export CLAUDE_CODE_AUTO_COMPACT_WINDOW=400000\n"},
			"CLAUDE_CODE_AUTO_COMPACT_WINDOW=600000\n", nil,
		},
	}
	for _, c := range cases {
		r := filesRun(t, compactWindowFlag, "CHECKOUT")
		if c.export != "" {
			r.front.Environ = append(r.front.Environ, "CLAUDE_CODE_AUTO_COMPACT_WINDOW="+c.export)
		}
		for rel, text := range c.files {
			r.write(t, rel, text)
		}
		r.answered(t, term.ExitOK)
		if r.stdout.String() != c.stdout {
			t.Errorf("%s: stdout %q, want %q", c.name, r.stdout, c.stdout)
		}
		if !strings.HasPrefix(r.stderr.String(), "Auto-compact window: ") {
			t.Errorf("%s: stderr %q", c.name, r.stderr)
		}
		for _, want := range c.inStderr {
			if !strings.Contains(r.stderr.String(), want) {
				t.Errorf("%s: stderr %q lacks %q", c.name, r.stderr, want)
			}
		}
		if c.name == "ccy.env comment" && strings.Contains(r.stderr.String(), "ccy.env") {
			t.Errorf("a comment counted: %q", r.stderr)
		}
	}
}

// F27: settings that cannot be read, or a link at them, are exit 1 naming the file; a bad
// argument list is exit 64.
func TestCompactWindowRefuses(t *testing.T) {
	r := filesRun(t, compactWindowFlag, "CHECKOUT")
	r.write(t, ".claude/settings.json", "{")
	r.answered(t, term.ExitFailure)
	if r.stdout.Len() != 0 || !strings.Contains(r.stderr.String(), ".claude/settings.json") {
		t.Errorf("stdout %q stderr %q", r.stdout, r.stderr)
	}
	r = filesRun(t, compactWindowFlag, "CHECKOUT")
	r.link(t, ".claude/settings.local.json", hostFile(t))
	r.refused(t, ".claude/settings.local.json")
	for _, args := range [][]string{{compactWindowFlag}, {compactWindowFlag, "rel"}, {compactWindowFlag, "CHECKOUT", "x"}} {
		filesRun(t, args...).answered(t, term.ExitUsage)
	}
}
