package ccyenv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func lib(t *testing.T, withFile bool) string {
	t.Helper()
	dir := t.TempDir()
	if withFile {
		if err := os.WriteFile(filepath.Join(dir, SessionLib), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestMissingIsEmptyWhenTheLibraryIsInstalled(t *testing.T) {
	if got := Missing("ccy-teams", lib(t, true), func() bool { return true }); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestMissingInsideAContainerSaysTheToolIsInTheWrongPlace(t *testing.T) {
	want := "ccy-teams runs on the host, not inside a CCY container.\n"
	if got := Missing("ccy-teams", lib(t, false), func() bool { return true }); got != want {
		t.Fatalf("got %q", got)
	}
}

// When the workspace could not be looked at, InContainer refuses (true), but the message must not
// state that this is a container: it says it could not tell, with the cause.
func TestMissingSaysItCannotTellWhenTheWorkspaceCannotBeLookedAt(t *testing.T) {
	dir := t.TempDir()
	loop := filepath.Join(dir, "loop")
	if err := os.Symlink("loop", loop); err != nil {
		t.Fatal(err)
	}
	got := missingAt("ccy-teams", lib(t, false), filepath.Join(loop, "workspace"), func() bool { return true })
	if !strings.Contains(got, "cannot tell whether this is a CCY container") || !strings.Contains(got, filepath.Join(loop, "workspace")) ||
		strings.Contains(got, "not inside a CCY container") || !strings.HasSuffix(got, "\n") {
		t.Fatalf("got %q", got)
	}
}

func TestMissingOnTheHostNamesTheFileAndThePlay(t *testing.T) {
	dir := lib(t, false)
	got := Missing("ccy-sessions", dir, func() bool { return false })
	want := "CCY is not installed here (" + filepath.Join(dir, SessionLib) + " missing). Run playbooks/imports/play-claude-yolo.yml.\n"
	if got != want {
		t.Fatalf("got %q", got)
	}
}

func TestADirectoryIsNotTheLibrary(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, SessionLib), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := Missing("ccy-teams", dir, func() bool { return false }); !strings.Contains(got, "CCY is not installed here") {
		t.Fatalf("got %q", got)
	}
}

func inContainerAt(t *testing.T, dir string) bool {
	t.Helper()
	in, err := InContainerAt(dir)
	if err != nil {
		t.Fatalf("InContainerAt(%s): %v", dir, err)
	}
	return in
}

func TestInContainerIsTrueOnlyWhereTheWorkspaceIsMounted(t *testing.T) {
	root := t.TempDir()
	if inContainerAt(t, filepath.Join(root, "absent")) {
		t.Fatal("no workspace directory, no container")
	}
	if !inContainerAt(t, root) {
		t.Fatal("a workspace directory is a container")
	}
	file := filepath.Join(root, "f")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if inContainerAt(t, file) {
		t.Fatal("a file is not the workspace")
	}
	if inContainerAt(t, filepath.Join(file, "below")) {
		t.Fatal("a path below a file is not a workspace either")
	}
}

// A workspace that cannot be looked at is not "no container": the answer is the error, and the
// bool seam (InContainer) takes the refusing side, since the question guards a host tool.
func TestInContainerAtSaysAWorkspaceItCannotLookAt(t *testing.T) {
	dir := t.TempDir()
	loop := filepath.Join(dir, "loop")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	unlookable := filepath.Join(loop, "workspace")
	if _, err := InContainerAt(unlookable); err == nil {
		t.Fatal("a loop above the workspace was taken for no workspace")
	}
	if !containerAt(unlookable) {
		t.Fatal("the bool seam must refuse when it cannot tell")
	}
	if containerAt(filepath.Join(dir, "absent")) {
		t.Fatal("an absent workspace is no container")
	}
}

func TestMissingRefusesALibraryItCannotLookAt(t *testing.T) {
	dir := t.TempDir()
	loop := filepath.Join(dir, "loop")
	if err := os.Symlink("loop", loop); err != nil {
		t.Fatal(err)
	}
	got := Missing("ccy-teams", loop, func() bool { return false })
	if !strings.Contains(got, "cannot look at "+filepath.Join(loop, SessionLib)) || strings.Contains(got, "not installed") {
		t.Fatalf("got %q", got)
	}
	if !strings.HasSuffix(got, "\n") {
		t.Fatalf("the refusal ends in a newline: %q", got)
	}
}
