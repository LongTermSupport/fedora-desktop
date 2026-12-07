package registry

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const guardResumeID = "0a1b2c3d-0000-4000-8000-00000000abcd"

// writeRaw puts a record file in place as the bash writer would, past Write's own checks: the
// state a record of a launch with a bare --teams is in before its chooser has picked.
func writeRaw(t *testing.T, s *Store, prefix string, args ...string) string {
	t.Helper()
	if err := os.MkdirAll(s.Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	body := "ccy-session-record 1\nname=seat\ndir=/srv/proj\nlauncher=/usr/local/bin/" + prefix + "\nprefix=" + prefix + "\nrestore=yes\n"
	for _, a := range args {
		body += "arg=" + a + "\n"
	}
	if err := os.WriteFile(filepath.Join(s.Dir(), "seat"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return "seat"
}

// Issue lts-agentic-ccy#117, the class "a record written that its own restore refuses": the
// writer judges the arguments as the restore will (ReplayRefusal), and refuses them by name, so
// a session that runs today is never lost at the next boot to a record nobody was told about.
func TestWriteRefusesArgumentsItsRestoreRefuses(t *testing.T) {
	for _, c := range []struct {
		prefix string
		args   []string
		word   string
	}{
		{"cc", []string{"--teams"}, "--teams"},
		{"cc", []string{"--teams", "--resume", guardResumeID}, "--teams"},
		{"cc", []string{"--model"}, "--model"},
		{"ccy", []string{"--teams"}, "--teams"},
		{"ccy", []string{"--no-ssh", "--token"}, "--token"},
		{"ccy", []string{"--ssh-key"}, "--ssh-key"},
		{"ccy", []string{"--network"}, "--network"},
		{"ccy", []string{"--engine"}, "--engine"},
		{"ccy", []string{"--max-age"}, "--max-age"},
		{"ccy", []string{"--export-token", "work"}, "--export-token"},
	} {
		s := newStore(t)
		rec := sample()
		rec.Prefix, rec.Args = c.prefix, c.args
		err := s.Write(rec)
		var refused *ReplayWordError
		if !errors.As(err, &refused) || refused.Word != c.word {
			t.Fatalf("%s %q: err = %v; want the word %q refused", c.prefix, c.args, err, c.word)
		}
		if !strings.Contains(err.Error(), "'"+c.word+"'") || !strings.Contains(err.Error(), "not written") {
			t.Errorf("%s %q: %v; want the word named and the record said unwritten", c.prefix, c.args, err)
		}
		if _, statErr := os.Stat(filepath.Join(s.Dir(), rec.Name)); !errors.Is(statErr, os.ErrNotExist) {
			t.Errorf("%s %q: a refused record was written: %v", c.prefix, c.args, statErr)
		}
	}
}

// The launch's chooser picks the seats of a bare --teams; the record then holds them. Both
// launchers read an option where the list belongs as the list left out, so the word after a
// bare --teams is never taken as its value, and the record restores.
func TestSetTeamsGivesABareTeamsRecordItsSeats(t *testing.T) {
	for _, c := range []struct {
		prefix string
		args   []string
		want   []string
	}{
		{"cc", []string{"--teams"}, []string{"--teams", "1@alpha"}},
		{"cc", []string{"--teams", "--resume", guardResumeID}, []string{"--resume", guardResumeID, "--teams", "1@alpha"}},
		{"cc", []string{"--model", "opus", "--teams", "-c"}, []string{"--model", "opus", "-c", "--teams", "1@alpha"}},
		{"ccy", []string{"--teams"}, []string{"--teams", "1@alpha"}},
		{"ccy", []string{"--teams", "--token", "work", "--no-ssh"}, []string{"--token", "work", "--no-ssh", "--teams", "1@alpha"}},
		{"ccy", []string{"--teams", "--", "--model", "opus"}, []string{"--teams", "1@alpha", "--", "--model", "opus"}},
	} {
		s := newStore(t)
		name := writeRaw(t, s, c.prefix, c.args...)
		set := s.SetTeams
		if c.prefix == "cc" {
			set = s.SetCCTeams
		}
		if err := set(name, "1@alpha"); err != nil {
			t.Fatalf("%s %q: %v", c.prefix, c.args, err)
		}
		got, err := s.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got.Args, c.want) {
			t.Fatalf("%s %q: args %q, want %q", c.prefix, c.args, got.Args, c.want)
		}
		if err := ReplayRefusal(got); err != nil {
			t.Errorf("%s %q: the record does not restore: %v", c.prefix, got.Args, err)
		}
		if _, err := ResumeArgs("", c.prefix, t.TempDir(), got.Args, guardResumeID); err != nil {
			t.Errorf("%s %q: no resume: %v", c.prefix, got.Args, err)
		}
	}
}
