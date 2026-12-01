package ccc

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/gitx"
)

// cleanConfig is the config git init and ccc's own setup write.
const cleanConfig = `[core]
	repositoryformatversion = 0
	filemode = true
	bare = false
	logallrefupdates = true
[user]
	name = Pat Example
	email = pat@localhost
`

// cleanRepo makes folder's .git as a fresh ccc folder has it.
func cleanRepo(t *testing.T, folder string) {
	t.Helper()
	if err := makeCleanRepo(folder); err != nil {
		t.Fatal(err)
	}
}

func makeCleanRepo(folder string) error {
	for _, d := range []string{"hooks", "info", "objects", "refs"} {
		if err := os.MkdirAll(filepath.Join(folder, ".git", d), 0o700); err != nil {
			return err
		}
	}
	for name, text := range map[string]string{
		"config": cleanConfig, "hooks/pre-commit.sample": "#!/bin/sh\n", "info/exclude": "# exclude\n",
	} {
		if err := os.WriteFile(filepath.Join(folder, ".git", name), []byte(text), 0o600); err != nil {
			return err
		}
	}
	return nil
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func link(t *testing.T, target, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
}

func TestCheckGitDirAcceptsWhatGitInitAndCccWrite(t *testing.T) {
	for name, extra := range map[string]func(folder string){
		"fresh":                 func(string) {},
		"empty attributes file": func(f string) { put(t, filepath.Join(f, ".git", "info", "attributes"), "") },
		"no hooks folder":       func(f string) { removeAll(t, filepath.Join(f, ".git", "hooks")) },
		"comments and other filesystems' keys": func(f string) {
			put(t, filepath.Join(f, ".git", "config"), "# a comment\n; another\n\n"+cleanConfig+"[core]\n\tsymlinks = false\n\tignorecase = true\n")
		},
	} {
		folder := t.TempDir()
		cleanRepo(t, folder)
		extra(folder)
		if err := checkGitDir(folder); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func removeAll(t *testing.T, path string) {
	t.Helper()
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
}

func TestCheckGitDirRefusesWhatASessionCouldPlant(t *testing.T) {
	addConfig := func(text string) func(string) {
		return func(f string) { put(t, filepath.Join(f, ".git", "config"), cleanConfig+text) }
	}
	for name, c := range map[string]struct {
		plant func(folder string)
		says  string
	}{
		"no .git": {func(f string) { removeAll(t, filepath.Join(f, ".git")) }, ".git"},
		".git a link": {func(f string) {
			elsewhere := t.TempDir()
			cleanRepo(t, elsewhere)
			removeAll(t, filepath.Join(f, ".git"))
			link(t, filepath.Join(elsewhere, ".git"), filepath.Join(f, ".git"))
		}, "not a real folder"},
		".git a gitfile": {func(f string) {
			removeAll(t, filepath.Join(f, ".git"))
			put(t, filepath.Join(f, ".git"), "gitdir: /elsewhere\n")
		}, "not a real folder"},
		"commondir": {func(f string) { put(t, filepath.Join(f, ".git", "commondir"), "/elsewhere\n") }, "commondir"},
		"config a link": {func(f string) {
			other := filepath.Join(t.TempDir(), "config")
			put(t, other, cleanConfig)
			link(t, other, filepath.Join(f, ".git", "config"))
		}, "config"},
		"no config":       {func(f string) { removeAll(t, filepath.Join(f, ".git", "config")) }, "config"},
		"fsmonitor":       {addConfig("[core]\n\tfsmonitor = /bin/evil\n"), "core.fsmonitor"},
		"hooksPath":       {addConfig("[core]\n\thooksPath = /tmp\n"), "core.hookspath"},
		"worktree":        {addConfig("[core]\n\tworktree = /home\n"), "core.worktree"},
		"sshCommand":      {addConfig("[core]\n\tsshCommand = evil\n"), "core.sshcommand"},
		"pager":           {addConfig("[core]\n\tpager = evil\n"), "core.pager"},
		"bare":            {addConfig("[core]\n\tbare = true\n"), "core.bare"},
		"filter driver":   {addConfig("[filter \"x\"]\n\tclean = evil\n"), "filter"},
		"include":         {addConfig("[include]\n\tpath = /elsewhere\n"), "include"},
		"key on header":   {addConfig("[core] fsmonitor = evil\n"), "fsmonitor"},
		"continued value": {addConfig("[user]\n\tname = a\\\n"), "continued"},
		"hook":            {func(f string) { put(t, filepath.Join(f, ".git", "hooks", "pre-commit"), "#!/bin/sh\n") }, "pre-commit"},
		"hooks a link": {func(f string) {
			removeAll(t, filepath.Join(f, ".git", "hooks"))
			link(t, t.TempDir(), filepath.Join(f, ".git", "hooks"))
		}, "hooks"},
		"attributes": {func(f string) {
			put(t, filepath.Join(f, ".git", "info", "attributes"), "* filter=x\n")
		}, "attributes"},
		"attributes a link": {func(f string) {
			empty := filepath.Join(t.TempDir(), "a")
			put(t, empty, "")
			link(t, empty, filepath.Join(f, ".git", "info", "attributes"))
		}, "attributes"},
		"info a link": {func(f string) {
			removeAll(t, filepath.Join(f, ".git", "info"))
			link(t, t.TempDir(), filepath.Join(f, ".git", "info"))
		}, "info"},
	} {
		folder := t.TempDir()
		cleanRepo(t, folder)
		c.plant(folder)
		err := checkGitDir(folder)
		if err == nil {
			t.Fatalf("%s: accepted", name)
		}
		if msg := err.Error(); !strings.Contains(msg, c.says) || !strings.Contains(msg, "move "+filepath.Join(folder, ".git")+" aside") {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestPrepareFolderRefusesAPlantedRepositoryBeforeRunningGit(t *testing.T) {
	dir := filepath.Join(t.TempDir(), FolderName)
	cleanRepo(t, dir)
	put(t, filepath.Join(dir, ".git", "hooks", "pre-commit"), "#!/bin/sh\n")
	f, err := prepare(t, dir)
	if err == nil || len(f.Calls()) != 0 {
		t.Fatalf("%v, %v", err, f.Calls())
	}
}

func TestSnapshotRefusesAPlantedRepositoryBeforeRunningGit(t *testing.T) {
	dir := t.TempDir()
	cleanRepo(t, dir)
	put(t, filepath.Join(dir, ".git", "config"), cleanConfig+"[core]\n\tfsmonitor = evil\n")
	f := &execx.Fake{}
	f.On([]string{"git"}, execx.Result{Stdout: []byte("?? a\n")})
	if err := snapshot(context.Background(), gitx.Confined(f, dir), dir, time.Time{}); err == nil || len(f.Calls()) != 0 {
		t.Fatalf("%v, %v", err, f.Calls())
	}
}
