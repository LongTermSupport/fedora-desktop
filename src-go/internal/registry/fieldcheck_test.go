package registry

import (
	"os"
	"path/filepath"
	"testing"
)

// Plan 00266 Task B.2: a checkout a session starts in is a git work tree (its directory or one
// above it, below HOME, holds .git), never a symbolic link itself, and never the home directory
// or one above it, judged where its path resolves. What cannot be told now is an error, never a
// refusal and never a pass.
func TestCheckoutRefusal(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	good := filepath.Join(home, "good")
	for _, dir := range []string{filepath.Join(good, ".git"), filepath.Join(good, "sub"), filepath.Join(home, "plain")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(good, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(root, filepath.Join(root, "up")); err != nil {
		t.Fatal(err)
	}
	for dir, want := range map[string]string{
		good:                              "",
		filepath.Join(good, "sub"):        "",
		filepath.Join(home, "plain"):      "is not in a git work tree",
		filepath.Join(root, "link"):       "is a symbolic link; a session starts only in the checkout itself",
		home:                              "is the home directory or above it; a session starts only in a checkout",
		"/":                               "is the home directory or above it; a session starts only in a checkout",
		filepath.Join(root, "up", "home"): "is the home directory or above it; a session starts only in a checkout",
	} {
		got, err := CheckoutRefusal(dir, home)
		if got != want || err != nil {
			t.Errorf("%s: %q, %v; want %q", dir, got, err, want)
		}
	}
	for dir, h := range map[string]string{good: "", filepath.Join(home, "gone"): home} {
		if got, err := CheckoutRefusal(dir, h); got != "" || err == nil {
			t.Errorf("%s with HOME %q: %q, %v; want an error", dir, h, got, err)
		}
	}
}

// The recorded token is the last --token among the launcher's own arguments, its value whatever
// it is; a --token with no value, or one after --, is no token.
func TestRecordedToken(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--token", "work", "--no-ssh"}, "work"},
		{[]string{"--token", "a", "--token", "b"}, "b"},
		{[]string{"--token", "-c"}, "-c"},
		{[]string{"--no-ssh", "--token"}, ""},
		{[]string{"--", "--token", "work"}, ""},
		{nil, ""},
	} {
		got, ok := RecordedToken(c.args)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("%q: %q %v, want %q", c.args, got, ok, c.want)
		}
	}
}

// Plan 00266 Task B.2: a record's --token is a pool name, never a path; no --token is no refusal.
func TestTokenNameRefusal(t *testing.T) {
	for args, refused := range map[string]bool{"work": false, "/x/y.token": true, "..": true, "": false} {
		rec := Record{Args: []string{"--token", args}}
		if args == "" {
			rec.Args = nil
		}
		token, why := TokenNameRefusal(rec)
		if (why != "") != refused || (refused && token != args) {
			t.Errorf("%q: %q, %q", args, token, why)
		}
	}
}
