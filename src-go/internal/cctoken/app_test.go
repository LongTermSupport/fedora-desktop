package cctoken

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// world is a home with the shared token pool in it, and one run's output.
type world struct {
	t        *testing.T
	home     string
	pool     string
	out, err bytes.Buffer
}

func newWorld(t *testing.T) *world {
	t.Helper()
	home := t.TempDir()
	w := &world{t: t, home: home, pool: filepath.Join(home, ".claude-tokens", "ccy", "tokens")}
	if err := os.MkdirAll(w.pool, 0o700); err != nil {
		t.Fatal(err)
	}
	return w
}

// token writes a file of the pool holding value.
func (w *world) token(file, value string) string {
	w.t.Helper()
	path := filepath.Join(w.pool, file)
	if err := os.WriteFile(path, []byte(value), 0o600); err != nil {
		w.t.Fatal(err)
	}
	return path
}

func (w *world) run(args ...string) term.ExitCode {
	w.out.Reset()
	w.err.Reset()
	app := App{
		Stdout: &w.out, Stderr: &w.err, Getenv: func(k string) string { return map[string]string{"HOME": w.home}[k] },
		Now: func() time.Time { return time.Date(2030, 3, 4, 12, 0, 0, 0, time.UTC) },
	}
	return app.Run(args)
}

// goodValue is a token's shape: the prefix and 100 bytes in all.
var goodValue = "sk-ant-oat01-" + strings.Repeat("a", 100-len("sk-ant-oat01-"))

// K1: --token NAME is taken out of the launch's words; the name comes first, then the rest, then ".".
func TestArgsTakesTheTokenOut(t *testing.T) {
	w := newWorld(t)
	for _, c := range []struct {
		args []string
		want string
	}{
		{nil, "\n.\n"},
		{[]string{"--teams", "1@a", "--resume", "x"}, "\n--teams\n1@a\n--resume\nx\n.\n"},
		{[]string{"--token", "work"}, "work\n.\n"},
		{[]string{"--teams", "--token", "work", "--model", "opus", ""}, "work\n--teams\n--model\nopus\n\n.\n"},
	} {
		if code := w.run(append([]string{"args"}, c.args...)...); code != term.ExitOK || w.out.String() != c.want {
			t.Errorf("args %q: exit %d, stdout %q, want %q; stderr %q", c.args, code, w.out.String(), c.want, w.err.String())
		}
	}
}

// K2: a --token that names no token is refused, naming the word, before anything is asked.
func TestArgsRefusesATokenWithNoName(t *testing.T) {
	w := newWorld(t)
	for _, c := range []struct {
		args []string
		says string
	}{
		{[]string{"--token"}, "--token needs a token's name"},
		{[]string{"--token", "--teams"}, "--token needs a token's name"},
		{[]string{"--token=work"}, "--token NAME"},
		{[]string{"--token", "a", "--token", "b"}, "given once"},
		{[]string{"--token", "../x"}, "letters, digits"},
		{[]string{"two\nlines"}, "newline"},
	} {
		if code := w.run(append([]string{"args"}, c.args...)...); code != term.ExitUsage || w.out.Len() != 0 || !strings.Contains(w.err.String(), c.says) {
			t.Errorf("args %q: exit %d, stdout %q, stderr %q; want 64 saying %q", c.args, code, w.out.String(), w.err.String(), c.says)
		}
	}
}

// K3: a name starts on its earliest-dated file of the pool, as ccy's --token NAME does; the
// others are warned of.
func TestFileIsTheNamesEarliestFile(t *testing.T) {
	w := newWorld(t)
	want := w.token("work.2030-06-01.token", goodValue)
	w.token("work.2031-01-01.token", goodValue)
	w.token("workday.2030-05-01.token", goodValue)
	if code := w.run("file", "work"); code != term.ExitOK || w.out.String() != want+"\n" {
		t.Fatalf("exit %d, stdout %q; stderr %q", code, w.out.String(), w.err.String())
	}
	if !strings.Contains(w.err.String(), "work.2031-01-01.token") {
		t.Errorf("no shadow warning: %q", w.err.String())
	}
}

// K4, K5: a name with no file, or whose file has expired, is refused with the fix; never a prompt.
func TestFileRefusesAMissingOrExpiredToken(t *testing.T) {
	w := newWorld(t)
	w.token("old.2030-03-04.token", goodValue)
	w.token("other.2030-06-01.token", goodValue)
	for _, c := range []struct{ name, says string }{
		{"gone", "no token named gone"},
		{"gone", "ccy --create-token"},
		{"old", "old.2030-03-04.token has expired or expires today"},
		{"old", "ccy --update-token=old"},
	} {
		if code := w.run("file", c.name); code != term.ExitFailure || w.out.Len() != 0 || !strings.Contains(w.err.String(), c.says) {
			t.Errorf("file %s: exit %d, stdout %q, stderr %q; want 1 saying %q", c.name, code, w.out.String(), w.err.String(), c.says)
		}
	}
}

// K6: the chosen file must hold a token; its value is never printed.
func TestCheckJudgesTheFilesValue(t *testing.T) {
	w := newWorld(t)
	good := w.token("good.2030-06-01.token", goodValue+"\n")
	if code := w.run("check", good); code != term.ExitOK || w.out.Len() != 0 || w.err.Len() != 0 {
		t.Fatalf("good: exit %d, %q %q", code, w.out.String(), w.err.String())
	}
	for _, c := range []struct{ value, says string }{
		{"sk-ant-api03-" + strings.Repeat("a", 90), "invalid token format"},
		{"sk-ant-oat01-short", "invalid token length"},
		{goodValue + strings.Repeat("b", 30), "invalid token length"},
	} {
		path := w.token("bad.2030-06-01.token", c.value)
		code := w.run("check", path)
		if code != term.ExitFailure || !strings.Contains(w.err.String(), c.says) || strings.Contains(w.err.String(), c.value) {
			t.Errorf("%q: exit %d, stderr %q; want 1 saying %q without the value", c.value, code, w.err.String(), c.says)
		}
	}
	if code := w.run("check", filepath.Join(w.pool, "none.token")); code != term.ExitFailure {
		t.Errorf("a missing file: exit %d", code)
	}
}

// K7: usage.
func TestUsage(t *testing.T) {
	w := newWorld(t)
	if code := w.run("--help"); code != term.ExitOK || !strings.Contains(w.out.String(), "cc-token args") {
		t.Fatalf("--help: exit %d, %q", code, w.out.String())
	}
	for _, args := range [][]string{nil, {"nope"}, {"file"}, {"file", "a", "b"}, {"check"}} {
		if code := w.run(args...); code != term.ExitUsage {
			t.Errorf("%q: exit %d", args, code)
		}
	}
}
