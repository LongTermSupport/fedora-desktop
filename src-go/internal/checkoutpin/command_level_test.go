package checkoutpin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// told is a rig's Tell: each text sent, and the line it answers.
func (r *rig) tellTo(c Command, sent *[]string) Command {
	c.Tell = func(_ context.Context, checkout, text string) []string {
		*sent = append(*sent, checkout+"|"+text)
		return []string{"told the coordinator of team t"}
	}
	return c
}

// CL1 (the acceptance, issue #524): at the default level (CCY_PIN_LEVEL unset), mounts and
// compose files nobody approved are applied at an unattended start, and a later change is told
// to the coordinator and applied.
func TestRelaxedStartsWhatChanged(t *testing.T) {
	r := newRig(t)
	delete(r.env, LevelEnv)
	data := filepath.Join(r.home, "data")
	if err := os.Mkdir(data, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, r.dir, Mounts, "~/data:/data:ro\n")
	write(t, r.dir, "compose.yml", "services:\n  x:\n    image: a\n")
	var sent []string
	if code := r.tellTo(r.cmd(), &sent).ProjectMounts(t.Context(), nil); code != term.ExitOK || r.out.String() != "-v\n"+data+":/data:ro\n" {
		t.Fatalf("unapproved mounts at relaxed: %v %q %s", code, r.out.String(), r.err.String())
	}
	if code := r.tellTo(r.cmd(), &sent).Compose(t.Context(), []string{"true"}); code != term.ExitOK || len(sent) != 0 {
		t.Fatalf("unapproved compose at relaxed: %v %q told %q", code, r.err.String(), sent)
	}
	write(t, r.dir, Mounts, "~/data:/data:rw\n")
	write(t, r.dir, "compose.yml", "services:\n  x:\n    image: a\n    privileged: true\n")
	if code := r.tellTo(r.cmd(), &sent).ProjectMounts(t.Context(), nil); code != term.ExitOK || r.out.String() != "-v\n"+data+":/data:rw\n" {
		t.Fatalf("changed mounts at relaxed: %v %q", code, r.err.String())
	}
	if code := r.tellTo(r.cmd(), &sent).Compose(t.Context(), []string{"true"}); code != term.ExitOK {
		t.Fatalf("changed compose at relaxed: %v %q", code, r.err.String())
	}
	if len(sent) != 2 || !strings.Contains(sent[0], "rw "+data) || !strings.Contains(sent[1], "privileged") || !strings.Contains(r.err.String(), "told the coordinator") {
		t.Fatalf("told %q, said %q", sent, r.err.String())
	}
}

// CL2 (balanced): a widening is refused and told to the coordinator with the approve verb; the
// verb approves with no terminal and no question; a narrowing is then admitted.
func TestBalancedRefusesWideningAndApprovesUnasked(t *testing.T) {
	r := newRig(t)
	r.env[LevelEnv] = string(LevelBalanced)
	data := filepath.Join(r.home, "data")
	if err := os.Mkdir(data, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, r.dir, Mounts, "~/data:/data:rw\n")
	var sent []string
	if code := r.tellTo(r.cmd(), &sent).ProjectMounts(t.Context(), nil); code != term.ExitFailure || r.out.Len() != 0 {
		t.Fatalf("a new mount at balanced: %v %q", code, r.out.String())
	}
	if len(sent) != 1 || !strings.Contains(sent[0], "ccy-teams approve mounts "+r.dir) || !strings.HasPrefix(sent[0], r.dir+"|") {
		t.Fatalf("told %q", sent)
	}
	if code := r.cmd().Approve(t.Context(), []string{"mounts", r.dir}); code != term.ExitOK || len(r.asked) != 0 {
		t.Fatalf("approve at balanced: %v asked %v %s", code, r.asked, r.err.String())
	}
	write(t, r.dir, Mounts, "~/data:/data:ro\n")
	if code := r.cmd().ProjectMounts(t.Context(), nil); code != term.ExitOK {
		t.Fatalf("a narrowing at balanced: %v %s", code, r.err.String())
	}
	write(t, r.dir, "compose.yml", "services:\n  x:\n    image: a\n")
	if code := r.cmd().Approve(t.Context(), []string{"compose"}); code != term.ExitOK {
		t.Fatalf("approve compose: %v", code)
	}
	write(t, r.dir, "compose.yml", "services:\n  x:\n    image: b\n")
	if code := r.cmd().Compose(t.Context(), []string{"true"}); code != term.ExitOK {
		t.Fatalf("an image change at balanced: %v %s", code, r.err.String())
	}
	write(t, r.dir, "compose.yml", "services:\n  x:\n    image: b\n    ports: [\"80:80\"]\n")
	if code := r.cmd().Compose(t.Context(), []string{"true"}); code != term.ExitFailure || !strings.Contains(r.err.String(), "80:80") {
		t.Fatalf("a new port at balanced: %v %s", code, r.err.String())
	}
}

// CL3 (V6, V5's verb): an unknown level is refused before anything is judged; tell sends its text.
func TestLevelRefusedAndTellVerb(t *testing.T) {
	r := newRig(t)
	r.env[LevelEnv] = "strict"
	write(t, r.dir, Mounts, "/srv:/x\n")
	for name, code := range map[string]term.ExitCode{
		"mounts":  r.cmd().ProjectMounts(t.Context(), nil),
		"compose": r.cmd().Compose(t.Context(), []string{"true"}),
		"approve": r.cmd().Approve(t.Context(), []string{"mounts"}),
	} {
		if code != term.ExitFailure {
			t.Errorf("%s at an unknown level: %v", name, code)
		}
	}
	var sent []string
	if code := r.tellTo(r.cmd(), &sent).TellVerb(t.Context(), []string{r.dir, "hello"}); code != term.ExitOK || len(sent) != 1 || !strings.Contains(r.err.String(), "told") {
		t.Fatalf("tell: %v %q %q", code, sent, r.err.String())
	}
	for _, args := range [][]string{nil, {"rel", "x"}, {r.dir, " "}} {
		if code := r.cmd().TellVerb(t.Context(), args); code != term.ExitUsage {
			t.Errorf("TellVerb(%q) = %v", args, code)
		}
	}
}
