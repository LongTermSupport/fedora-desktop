package watchlist_test

import (
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/watchlist"
)

// Every verb path the dispatcher routes, nested run verbs included, answers --help (or -h) with
// the usage on stdout and exit 0, before its arguments are read: `run status --help` is not a
// run id. Nothing runs and nothing is written.
func TestEveryVerbAnswersHelp(t *testing.T) {
	for _, verb := range watchlist.HelpVerbs() {
		for _, flag := range []string{"--help", "-h"} {
			w := newWorld(t, "")
			before := files(t, w.root)
			code := w.run(append(slices.Clone(verb), flag)...)
			if code != term.ExitOK || !strings.Contains(w.out.String(), strings.Join(verb, " ")) || w.err.Len() != 0 {
				t.Errorf("%v %s: exit %d stdout %q stderr %q", verb, flag, code, w.out.String(), w.err.String())
			}
			if calls := w.fake.Calls(); len(calls) != 0 {
				t.Errorf("%v %s ran %d commands", verb, flag, len(calls))
			}
			if after := files(t, w.root); !slices.Equal(before, after) {
				t.Errorf("%v %s wrote: before %q after %q", verb, flag, before, after)
			}
		}
	}
}

// The help list names every verb and run sub-verb the dispatcher routes.
func TestHelpVerbsAreTheDispatchTables(t *testing.T) {
	want := [][]string{
		{"sync"},
		{"add"},
		{"set"},
		{"run"},
		{"run", "new"},
		{"run", "rows"},
		{"run", "mark"},
		{"run", "status"},
	}
	if got := watchlist.HelpVerbs(); !slices.EqualFunc(got, want, slices.Equal[[]string]) {
		t.Fatalf("HelpVerbs() = %q, want %q", got, want)
	}
}

// files is every path under root, so a run that wrote anything is seen.
func files(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(p string, _ fs.DirEntry, err error) error {
		out = append(out, p)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
