package metadeploy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tree is a throwaway checkout: the markers the root walk needs, one runnable plan folder, and a
// queue file written by the case.
type tree struct {
	t        *testing.T
	root     string
	planRoot string
}

func newTree(t *testing.T) tree {
	t.Helper()
	root := t.TempDir()
	tr := tree{t: t, root: root, planRoot: filepath.Join(root, "CLAUDE", "Plan")}
	for _, d := range []string{".git", "CLAUDE/Plan", "playbooks"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	tr.file("ansible.cfg", "", 0o644)
	tr.file("CLAUDE/Plan/00001-demo/deploy.bash", "#!/usr/bin/env bash\n", 0o755)
	return tr
}

func (tr tree) file(rel, body string, mode os.FileMode) {
	tr.t.Helper()
	p := filepath.Join(tr.root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		tr.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), mode); err != nil {
		tr.t.Fatal(err)
	}
}

func (tr tree) list(body string) {
	tr.t.Helper()
	tr.file("CLAUDE/Plan/meta-deploy.list", body, 0o644)
}

func (tr tree) read() ([]Entry, error) {
	return ReadList(filepath.Join(tr.planRoot, "meta-deploy.list"), tr.planRoot, tr.root)
}

func TestReadList(t *testing.T) {
	cases := []struct {
		name    string
		list    string
		want    []string // entry names, in order
		wantErr string
	}{
		{name: "comments and blank lines are ignored", list: "# why\n\n00001-demo\n# more\n", want: []string{"00001-demo"}},
		{name: "empty queue", list: "# nothing pending\n\n", want: nil},
		{name: "words after a plan folder are kept", list: "00001-demo --flag\n", want: []string{"00001-demo"}},
		{name: "missing plan folder is fatal", list: "00001-demo\n00002-gone\n", wantErr: "nothing runnable"},
		{name: "missing plan script is fatal", list: "00001-demo/nope.bash\n", wantErr: "nothing runnable"},
		{name: "missing playbook is fatal", list: "playbooks/imports/nope.yml\n", wantErr: "nothing runnable"},
		{name: "absolute path is malformed and names the line", list: "# c\n00001-demo\n/etc/passwd\n", wantErr: "line 3"},
		{name: "parent traversal is malformed and names the line", list: "00001-demo\n../x\n", wantErr: "line 2"},
		{name: "trailing comment is malformed", list: "00001-demo # why\n", wantErr: "line 1"},
		{name: "words after a script entry are malformed", list: "00001-demo/deploy.bash extra\n", wantErr: "line 1"},
		{name: "words after changed-plays are malformed", list: "changed-plays --all\n", wantErr: "line 1"},
		{name: "plan folder without a script is fatal", list: "00009-empty\n", wantErr: "nothing runnable"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tr := newTree(t)
			if err := os.MkdirAll(filepath.Join(tr.root, "CLAUDE/Plan/00009-empty"), 0o755); err != nil {
				t.Fatal(err)
			}
			tr.file("run.bash", "#!/usr/bin/env bash\n", 0o755)
			tr.list(c.list)
			got, err := tr.read()
			checkRead(t, got, err, c.want, c.wantErr)
		})
	}
}

func checkRead(t *testing.T, got []Entry, err error, want []string, wantErr string) {
	t.Helper()
	if wantErr != "" {
		if err == nil || !strings.Contains(err.Error(), wantErr) {
			t.Fatalf("error = %v, want one containing %q", err, wantErr)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range got {
		names = append(names, e.Name)
	}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("entries = %v, want %v", names, want)
	}
}

func TestReadListKinds(t *testing.T) {
	tr := newTree(t)
	tr.file("run.bash", "#!/usr/bin/env bash\n", 0o755)
	tr.file("playbooks/demo.yml", "#!/usr/bin/env bash\n", 0o755)
	tr.file("CLAUDE/Plan/00001-demo/acceptance.bash", "#!/usr/bin/env bash\n", 0o755)
	tr.list("playbooks/demo.yml --tags sometag\nchanged-plays\n00001-demo/acceptance.bash\n00001-demo\n")
	got, err := tr.read()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 {
		t.Fatalf("got %d entries", len(got))
	}
	if got[0].Path != filepath.Join(tr.root, "playbooks/demo.yml") || strings.Join(got[0].Words, " ") != "--tags sometag" {
		t.Errorf("playbook entry = %+v", got[0])
	}
	if got[1].Path != filepath.Join(tr.root, "run.bash") || strings.Join(got[1].Words, " ") != "--changed --yes" {
		t.Errorf("changed-plays entry = %+v", got[1])
	}
	if got[2].IsPlanFolder() || !got[3].IsPlanFolder() {
		t.Errorf("IsPlanFolder: script %v, folder %v", got[2].IsPlanFolder(), got[3].IsPlanFolder())
	}
}

// loopTree is a checkout whose "loop" entry is a symlink to itself, so looking at anything below
// it fails with ELOOP: a path that cannot be looked at, which is not one that is not there.
func loopTree(t *testing.T) tree {
	t.Helper()
	tr := newTree(t)
	if err := os.Symlink("loop", filepath.Join(tr.root, "loop")); err != nil {
		t.Fatal(err)
	}
	return tr
}

func TestFindRepoRootRefusesAPathItCannotLookAt(t *testing.T) {
	tr := loopTree(t)
	got, err := findRepoRoot(filepath.Join(tr.root, "loop", "Plan"))
	if err == nil {
		t.Fatalf("findRepoRoot = %q, nil; want the failure to look", got)
	}
	if !strings.Contains(err.Error(), "too many levels of symbolic links") {
		t.Errorf("error %q does not say why the path could not be looked at", err)
	}
}

func TestReadListRefusesAnEntryItCannotLookAt(t *testing.T) {
	tr := loopTree(t)
	tr.list("00001-demo\n")
	loopRoot := filepath.Join(tr.root, "loop", "Plan")
	_, err := ReadList(filepath.Join(tr.planRoot, "meta-deploy.list"), loopRoot, tr.root)
	if err == nil || !strings.Contains(err.Error(), "too many levels of symbolic links") {
		t.Fatalf("ReadList error = %v; want the failure to look at the entry", err)
	}
}

func TestPlanFolderThatCannotBeLookedAtFailsTheBatch(t *testing.T) {
	tr := loopTree(t)
	b := &batch{env: Env{Stdout: new(strings.Builder)}}
	b.planFolder(t.Context(), Entry{Name: "00001-demo", Path: filepath.Join(tr.root, "loop", "00001-demo"), dir: true})
	if b.fault == nil || !strings.Contains(b.fault.Error(), "too many levels of symbolic links") {
		t.Fatalf("fault = %v; want the failure to look at the plan's scripts", b.fault)
	}
}

func TestSelect(t *testing.T) {
	entries := []Entry{{Name: "a"}, {Name: "playbooks/x.yml", Words: []string{"--tags", "t"}}, {Name: "b"}, {Name: "a"}}
	got, err := Select(entries, []string{"b", "a"})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range got {
		names = append(names, e.Name)
	}
	if strings.Join(names, ",") != "a,b,a" {
		t.Errorf("selected %v, want list order a,b,a", names)
	}
	all, err := Select(entries, nil)
	if err != nil || len(all) != 4 {
		t.Errorf("no --only keeps all: %d, %v", len(all), err)
	}
	_, err = Select(entries, []string{"a", "nope", "zzz"})
	if err == nil {
		t.Fatal("an unknown name was accepted")
	}
	for _, want := range []string{"nope", "zzz", "queued entries", "playbooks/x.yml", "b"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	_, err = Select(nil, []string{"a"})
	if err == nil || !strings.Contains(err.Error(), "queue is empty") {
		t.Errorf("an empty queue with --only: %v", err)
	}
}
