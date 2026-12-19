package incontainer

import (
	"os"
	"path/filepath"
	"testing"
)

func inContainerAt(t *testing.T, dir string) bool {
	t.Helper()
	in, err := At(dir)
	if err != nil {
		t.Fatalf("At(%s): %v", dir, err)
	}
	return in
}

func TestAContainerIsWhereTheWorkspaceIsMounted(t *testing.T) {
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
// bool seam takes the refusing side, since the question guards a host tool.
func TestAWorkspaceItCannotLookAtIsAnErrorAndTheBoolRefuses(t *testing.T) {
	dir := t.TempDir()
	loop := filepath.Join(dir, "loop")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	unlookable := filepath.Join(loop, "workspace")
	if _, err := At(unlookable); err == nil {
		t.Fatal("a loop above the workspace was taken for no workspace")
	}
	if !refusing(unlookable) {
		t.Fatal("the bool seam must refuse when it cannot tell")
	}
	if refusing(filepath.Join(dir, "absent")) {
		t.Fatal("an absent workspace is no container")
	}
}
