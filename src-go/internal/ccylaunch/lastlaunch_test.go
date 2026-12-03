package ccylaunch

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

const savedChoices = "# CCY Launch Configuration\nSAVED_CONFIG_VERSION=2\nLAST_TOKEN=\"work\"\n" +
	"LAST_SSH_KEYS=\"/keys/id_a\"\nLAST_NETWORK=\"proj_net\"\nLAST_TEAMS=\"\"\n"

// rlo is RIGHT-TO-LEFT OVERRIDE, a format character a saved value must not hold.
var rlo = string(rune(0x202e))

// realTemp is a fresh directory, its real path.
func realTemp(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// L1: the launcher's write is the file, private.
func TestWriteLastLaunchIsPrivate(t *testing.T) {
	dir := realTemp(t)
	if err := writeLastLaunch(dir, []byte(savedChoices)); err != nil {
		t.Fatalf("writeLastLaunch: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, LastLaunch))
	if err != nil || string(raw) != savedChoices {
		t.Fatalf("the file holds %q, %v", raw, err)
	}
	if info, err := os.Stat(filepath.Join(dir, LastLaunch)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the file is not private: %v %v", info, err)
	}
}

// L2: the write refuses text the reader would refuse, and never follows a link a container put
// in the file's place or the directory's.
func TestWriteLastLaunchRefusesBadTextAndLinks(t *testing.T) {
	dir := realTemp(t)
	if err := os.MkdirAll(filepath.Join(dir, ".claude/ccy"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeLastLaunch(dir, []byte("LAST_TOKEN=\"$(id)\"\n")); err == nil {
		t.Fatal("a value bash would expand was written")
	}
	outside := realTemp(t)
	if err := os.Symlink(filepath.Join(outside, "f"), filepath.Join(dir, LastLaunch)); err != nil {
		t.Fatal(err)
	}
	if err := writeLastLaunch(dir, []byte(savedChoices)); err == nil {
		t.Fatal("a link in the file's place was written through")
	}
	if _, err := os.Stat(filepath.Join(outside, "f")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the write followed the link: %v", err)
	}
	other := realTemp(t)
	if err := os.MkdirAll(filepath.Join(other, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(other, ".claude/ccy")); err != nil {
		t.Fatal(err)
	}
	if err := writeLastLaunch(other, []byte(savedChoices)); err == nil {
		t.Fatal("a write through a linked .claude/ccy left the checkout")
	}
	if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
		t.Fatalf("the write reached %s: %v %v", outside, entries, err)
	}
}

// L3: the parser is the reader's: KEY="value" lines of known keys, nothing bash would expand,
// no control or format character.
func TestParseLastLaunch(t *testing.T) {
	got, err := parseLastLaunch([]byte(savedChoices))
	if err != nil || len(got) != 5 || got[0] != (setting{"SAVED_CONFIG_VERSION", "2"}) || got[2] != (setting{"LAST_SSH_KEYS", "/keys/id_a"}) {
		t.Fatalf("parseLastLaunch = %v, %v", got, err)
	}
	for _, bad := range []string{
		"LAST_SHELL=\"zsh\"\n", "LAST_TOKEN=\"`id`\"\n", "LAST_TOKEN=\"a\"", "LAST_TOKEN=\"a\"\nLAST_TOKEN=\"b\"\n",
		"LAST_NETWORK=\"a" + rlo + "b\"\n", "LAST_NETWORK=\"a\xffb\"\n", "SAVED_CONFIG_VERSION=\"2\"\n",
	} {
		if _, err := parseLastLaunch([]byte(bad)); err == nil {
			t.Errorf("parseLastLaunch(%q) passed", bad)
		}
	}
}
