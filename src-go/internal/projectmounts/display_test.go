package projectmounts

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// rlo is RIGHT-TO-LEFT OVERRIDE, a format character (Cf) that makes a terminal draw the text
// after it backwards, so a message would show a value other than the one the file holds.
const rlo = "\u202e"

// D1: Shown writes every rune that is not printable as an escape, keeps the printable ones
// (symbols and accents included), and keeps tabs; a newline is escaped too, so a value can never
// add a line of its own (security review 2, N5): a file is shown one say per line.
func TestShownEscapesWhatAScreenWouldNotShow(t *testing.T) {
	for in, want := range map[string]string{
		"plain ✓ → é":     "plain ✓ → é",
		"a" + rlo + "b":   `a\u{202E}b`,
		"zero\u200bwidth": `zero\u{200B}width`,
		"bell\a":          `bell\u{0007}`,
		"bad\xffbyte":     `bad\x{FF}byte`,
		"two\nlines\t":    `two\u{000A}lines` + "\t",
		"esc\x1b[31m":     `esc\u{001B}[31m`,
	} {
		if got := Shown(in); got != want {
			t.Errorf("Shown(%q) = %q, want %q", in, got, want)
		}
	}
}

// D2 (the hazard): every line the verb prints goes through Shown, so a format character in a
// checkout's text is seen as an escape, never drawn.
func TestMessagesEscapeFormatCharacters(t *testing.T) {
	r := newRig(t)
	writeMounts(t, r.dir, "/srv/"+rlo+"evil:/x\n")
	if code := r.cmd().ProjectMounts(nil); code != term.ExitFailure {
		t.Fatalf("project-mounts: %v", code)
	}
	if strings.Contains(r.err.String(), rlo) || !strings.Contains(r.err.String(), `\u{202E}evil`) {
		t.Fatalf("the message drew the override: %q", r.err.String())
	}
}

// D3: the mounts paths refuse a format character outright, as they refuse a control character:
// no person writes one.
func TestFormatCharactersAreRefusedInValues(t *testing.T) {
	if _, problems := parse(t, "/srv/a"+rlo+"b:/x\n"); len(problems) == 0 {
		t.Error("a format character in a mounts path passed")
	}
	if _, problems := parse(t, "/srv/a\xffb:/x\n"); len(problems) == 0 {
		t.Error("a byte that is not UTF-8 in a mounts path passed")
	}
}
