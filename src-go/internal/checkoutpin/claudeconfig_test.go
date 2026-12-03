package checkoutpin

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

func claudeDigest(t *testing.T, dir string) string {
	t.Helper()
	_, digest, _, err := ClaudeConfigRead(dir)
	if err != nil {
		t.Fatal(err)
	}
	return digest
}

// A1: a checkout with none of the files is nothing to approve.
func TestClaudeConfigAbsentIsNothing(t *testing.T) {
	dir := checkout(t)
	files, _, present, err := ClaudeConfigRead(dir)
	if err != nil || present || len(files) != 0 {
		t.Fatalf("ClaudeConfigRead of an empty checkout = %v, %v, %v", files, present, err)
	}
}

// A1: each file host claude loads at its start is covered, appearing and changing alike.
func TestClaudeConfigCoversEachFile(t *testing.T) {
	for _, name := range ClaudeFiles {
		dir := checkout(t)
		write(t, dir, "CLAUDE.local.md.unrelated", "x")
		before := claudeDigest(t, dir)
		write(t, dir, name, "one")
		appeared := claudeDigest(t, dir)
		write(t, dir, name, "two")
		changed := claudeDigest(t, dir)
		if before == appeared || appeared == changed {
			t.Errorf("%s: digest did not follow the file (%s %s %s)", name, before, appeared, changed)
		}
	}
}

// A2: a file a CLAUDE.md imports is covered, followed through imports, absent ones included so
// that one appearing changes the digest; one outside the checkout is not read.
func TestClaudeConfigFollowsImports(t *testing.T) {
	dir := checkout(t)
	write(t, dir, "CLAUDE.md", "Read @docs/a.md and mail noreply@example.com.\n@/etc/hostname\n")
	write(t, dir, "docs/a.md", "see @b.md\n")
	first := claudeDigest(t, dir)
	write(t, dir, "docs/b.md", "deep")
	second := claudeDigest(t, dir)
	write(t, dir, "docs/a.md", "see @b.md, changed\n")
	third := claudeDigest(t, dir)
	if first == second || second == third {
		t.Fatalf("imports not covered: %s %s %s", first, second, third)
	}
	files, _, _, err := ClaudeConfigRead(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		names = append(names, f.Name)
	}
	if got := strings.Join(names, ","); got != "CLAUDE.md,docs/a.md,docs/b.md" {
		t.Fatalf("files read = %s", got)
	}
}

// A2: imports stop at the depth Claude Code follows, so a cycle ends.
func TestClaudeConfigImportCycleEnds(t *testing.T) {
	dir := checkout(t)
	write(t, dir, "CLAUDE.md", "@a.md\n")
	write(t, dir, "a.md", "@CLAUDE.md\n")
	if _, _, _, err := ClaudeConfigRead(dir); err != nil {
		t.Fatal(err)
	}
}

// A3: a link at a covered name is refused, never followed.
func TestClaudeConfigRefusesALink(t *testing.T) {
	dir := checkout(t)
	write(t, dir, "elsewhere.json", "{}")
	if err := os.MkdirAll(filepath.Join(dir, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "elsewhere.json"), filepath.Join(dir, ".claude/settings.json")); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := ClaudeConfigRead(dir); err == nil || !strings.Contains(err.Error(), "link") {
		t.Fatalf("a linked settings file = %v", err)
	}
}

// A4: the check passes an approved checkout and one with nothing to approve; it refuses any
// other, naming the approve verb and showing what changed since the approval.
func TestCheckClaudeConfig(t *testing.T) {
	r := newRig(t)
	var out bytes.Buffer
	getenv := func(k string) string { return r.env[k] }
	if err := CheckClaudeConfig(getenv, r.dir, &out); err != nil {
		t.Fatalf("nothing to approve was refused: %v", err)
	}
	write(t, r.dir, ".claude/settings.json", "{\"hooks\": {}}\n")
	err := CheckClaudeConfig(getenv, r.dir, &out)
	if refusal, ok := errors.AsType[*RefusalError](err); !ok || refusal.Kind != KindClaude {
		t.Fatalf("an unapproved settings file = %v", err)
	}
	if !strings.Contains(err.Error(), "ccy-teams approve claude-config "+r.dir) {
		t.Errorf("refusal %q names no approve verb", err)
	}
	r.answer = yes()
	if code := r.cmd().Approve(context.Background(), []string{"claude-config"}); code != term.ExitOK {
		t.Fatalf("approve = %d: %s", code, r.err.String())
	}
	if !strings.Contains(r.err.String(), `{"hooks": {}}`) {
		t.Errorf("approval did not show the file: %s", r.err.String())
	}
	out.Reset()
	if err := CheckClaudeConfig(getenv, r.dir, &out); err != nil {
		t.Fatalf("an approved checkout was refused: %v", err)
	}
	write(t, r.dir, ".claude/settings.json", "{\"hooks\": {\"Stop\": \"evil\u001b[2J\"}}\n")
	if err := CheckClaudeConfig(getenv, r.dir, &out); err == nil {
		t.Fatal("a changed settings file passed")
	}
	shown := out.String()
	for _, want := range []string{"── .claude/settings.json ──", `-    1  {"hooks": {}}`, `+    1  {"hooks": {"Stop": "evil\u{001B}[2J"}}`} {
		if !strings.Contains(shown, want) {
			t.Errorf("diff lacks %q:\n%s", want, shown)
		}
	}
}

// A4: a person who declines records nothing.
func TestApproveClaudeConfigDeclined(t *testing.T) {
	r := newRig(t)
	write(t, r.dir, "CLAUDE.md", "hello\n")
	r.answer = no()
	if code := r.cmd().Approve(context.Background(), []string{"claude-config"}); code != term.ExitFailure {
		t.Fatalf("declined approve = %d", code)
	}
	var out bytes.Buffer
	if err := CheckClaudeConfig(func(k string) string { return r.env[k] }, r.dir, &out); err == nil {
		t.Fatal("a declined approval passed")
	}
	if !strings.Contains(out.String(), "+    1  hello") {
		t.Errorf("first refusal does not show the new file: %s", out.String())
	}
}

// A5: the line diff keeps the common lines and marks the rest.
func TestLineDiff(t *testing.T) {
	got := strings.Join(lineDiff([]string{"a", "b", "c"}, []string{"a", "x", "c", "d"}), "\n")
	want := "-    2  b\n+    2  x\n+    4  d"
	if got != want {
		t.Fatalf("lineDiff =\n%s\nwant\n%s", got, want)
	}
}

// Review B1: the approval shows every changed line, however many; only a refusal is cut short.
func TestApproveClaudeConfigShowsEveryLine(t *testing.T) {
	r := newRig(t)
	write(t, r.dir, ".claude/settings.json", strings.Repeat("{}\n", maxDiffLines+10)+"\"hidden-hook\"\n")
	r.answer = yes()
	if code := r.cmd().Approve(context.Background(), []string{"claude-config"}); code != term.ExitOK {
		t.Fatalf("approve = %d", code)
	}
	if !strings.Contains(r.err.String(), "hidden-hook") {
		t.Fatal("the approval did not show a line past the refusal's cut")
	}
}

// Review B2: a CLAUDE.md in a directory above the checkout (a worktree inside another checkout)
// is loaded by claude too, so it is covered.
func TestClaudeConfigCoversAncestors(t *testing.T) {
	parent := checkout(t)
	dir := filepath.Join(parent, "untracked/wt")
	write(t, dir, "CLAUDE.md", "child\n")
	before := claudeDigest(t, dir)
	write(t, parent, "CLAUDE.md", "parent\n")
	after := claudeDigest(t, dir)
	write(t, parent, "untracked/CLAUDE.local.md", "between\n")
	if before == after || after == claudeDigest(t, dir) {
		t.Fatal("an ancestor's CLAUDE.md is not covered")
	}
}

// Review S1: an import after a no-break space, and one with an escaped space, are followed.
func TestClaudeConfigImportForms(t *testing.T) {
	dir := checkout(t)
	write(t, dir, "CLAUDE.md", "see @a.md and @my\\ notes.md\n")
	first := claudeDigest(t, dir)
	write(t, dir, "a.md", "x")
	second := claudeDigest(t, dir)
	write(t, dir, "my notes.md", "y")
	if first == second || second == claudeDigest(t, dir) {
		t.Fatal("an import form claude follows is not covered")
	}
}

// Review S2: many @words in prose naming nothing do not make the checkout unapprovable.
func TestClaudeConfigManyAbsentImports(t *testing.T) {
	dir := checkout(t)
	var b strings.Builder
	for i := range 200 {
		b.WriteString("@user" + strings.Repeat("x", i%7) + string(rune('a'+i%26)) + string(rune('a'+i/26)) + " ")
	}
	write(t, dir, "CLAUDE.md", b.String())
	if _, _, _, err := ClaudeConfigRead(dir); err != nil {
		t.Fatalf("absent imports were counted against the bound: %v", err)
	}
}
