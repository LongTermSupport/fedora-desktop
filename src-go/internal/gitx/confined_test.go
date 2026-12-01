package gitx_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/gitx"
)

func TestConfinedNamesTheRepositoryAndOverridesTheKeysThatRunPrograms(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"git"}, execx.Result{})
	if err := gitx.Confined(f, dir).CommitAll(context.Background(), dir, "snapshot"); err != nil {
		t.Fatal(err)
	}
	global := []string{
		"--git-dir=" + dir + "/.git", "--work-tree=" + dir,
		"-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "core.worktree=",
		"-c", "core.sshCommand=", "-c", "core.pager=cat",
	}
	if !slices.Equal(gitx.ConfinedArgs(dir), global) {
		t.Fatalf("ConfinedArgs %q", gitx.ConfinedArgs(dir))
	}
	want := [][]string{
		slices.Concat(global, []string{"add", "--all"}),
		slices.Concat(global, []string{"-c", "commit.gpgsign=false", "commit", "--no-verify", "--quiet", "--message", "snapshot"}),
	}
	if got := argvs(f); !slices.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

// TestConfinedRealGitIgnoresWhatASessionPlantsInDotGit runs the real git: a pre-commit hook
// planted in the folder's .git does not run, and a core.worktree there pointing at another
// directory does not get that directory committed.
func TestConfinedRealGitIgnoresWhatASessionPlantsInDotGit(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	ctx := context.Background()
	base := t.TempDir()
	folder := filepath.Join(base, "folder")
	other := filepath.Join(base, "other")
	marker := filepath.Join(base, "hook-ran")
	for _, d := range []string{folder, other} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	git := gitx.Confined(execx.OS{}, folder)
	if err := git.InitRepo(ctx, folder, "main"); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"user.name": "A B", "user.email": "a@localhost"} {
		if err := git.SetLocalConfig(ctx, folder, k, v); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(other, "secret"), "kept out\n", 0o600)
	write(t, filepath.Join(folder, "notes.txt"), "hello\n", 0o600)
	write(t, filepath.Join(folder, ".git", "hooks", "pre-commit"), "#!/bin/sh\ntouch '"+marker+"'\n", 0o700)
	write(t, filepath.Join(folder, ".git", "hooks", "post-commit"), "#!/bin/sh\ntouch '"+marker+"'\n", 0o700)
	plant := execx.Cmd{Name: "git", Args: []string{"-C", folder, "config", "core.worktree", other}}
	if _, err := (execx.OS{}).Run(ctx, plant); err != nil {
		t.Fatalf("plant core.worktree: %v", err)
	}
	dirty, err := git.Dirty(ctx, folder)
	if err != nil || !dirty {
		t.Fatalf("dirty %v, %v", dirty, err)
	}
	if err := git.CommitAll(ctx, folder, "snapshot"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(marker); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a planted hook ran on the host (%v)", err)
	}
	files, err := git.ListFiles(ctx, folder)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(files, ",") != "notes.txt" {
		t.Fatalf("committed %q, want only notes.txt", files)
	}
}

func write(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}
