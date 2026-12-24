package hostgit_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/hostgit"
)

// says answers every question of the top level with one directory, or an error.
type says struct {
	top string
	err error
}

func (s says) TopLevel(context.Context, string) (string, error) { return s.top, s.err }

func TestCheckTop(t *testing.T) {
	outer := t.TempDir()
	inner := filepath.Join(outer, "copy")
	if err := os.Mkdir(inner, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(outer, link); err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(outer, "gone")
	broken := errors.New("fatal: broken")
	for name, c := range map[string]struct {
		dir  string
		git  says
		want func(error) bool
	}{
		"the top level":              {outer, says{top: outer}, func(err error) bool { return err == nil }},
		"a symlink to it":            {link, says{top: outer}, func(err error) bool { return err == nil }},
		"a copy inside another tree": {inner, says{top: outer}, isNotTop},
		"a directory that is gone":   {gone, says{top: outer}, isMissing},
		"a top level that is gone":   {outer, says{top: gone}, isMissing},
		"a git that cannot answer":   {outer, says{err: broken}, func(err error) bool { return errors.Is(err, broken) }},
	} {
		if err := hostgit.CheckTop(t.Context(), c.git, c.dir); !c.want(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func isNotTop(err error) bool {
	var notTop *hostgit.NotTopError
	return errors.As(err, &notTop)
}

func isMissing(err error) bool { return errors.Is(err, os.ErrNotExist) }
