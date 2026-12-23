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
		{name: "a suffixed changed-plays is a second, distinct entry", list: "changed-plays\nchanged-plays-after-pin\n", want: []string{"changed-plays", "changed-plays-after-pin"}},
		{name: "words after a suffixed changed-plays are malformed", list: "changed-plays-after-pin --all\n", wantErr: "line 1"},
		{name: "changed-plays twice is a duplicate", list: "changed-plays\n# later\nchanged-plays\n", wantErr: "duplicate entry changed-plays (lines 1 and 3)"},
		{name: "the same plan folder twice is a duplicate", list: "00001-demo\n00001-demo\n", wantErr: "duplicate entry"},
		{name: "the same playbook with other arguments is not a duplicate", list: "playbooks/demo.yml --tags a\nplaybooks/demo.yml --tags b\n", want: []string{"playbooks/demo.yml", "playbooks/demo.yml"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tr := newTree(t)
			if err := os.MkdirAll(filepath.Join(tr.root, "CLAUDE/Plan/00009-empty"), 0o755); err != nil {
				t.Fatal(err)
			}
			tr.file("run.bash", "#!/usr/bin/env bash\n", 0o755)
			tr.file("playbooks/demo.yml", "#!/usr/bin/env bash\n", 0o755)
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

// M10: a guard word says on which hosts an entry runs. It is read off the entry's words, so the
// unit never sees it, and kept in the entry's whole line, so --only and --list still name it.
func TestReadListGuardWord(t *testing.T) {
	tr := newTree(t)
	tr.file("playbooks/demo.yml", "#!/usr/bin/env bash\n", 0o755)
	tr.list("playbooks/demo.yml --tags a when-hostvar=teamchat_element_teams\n" +
		"00001-demo/deploy.bash when-hostvar=some_key\n00001-demo when-hostvar=k2 --flag\n")
	got, err := tr.read()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d entries", len(got))
	}
	for i, want := range []struct{ guard, words, line string }{
		{"teamchat_element_teams", "--tags a", "playbooks/demo.yml --tags a when-hostvar=teamchat_element_teams"},
		{"some_key", "", "00001-demo/deploy.bash when-hostvar=some_key"},
		{"k2", "--flag", "00001-demo when-hostvar=k2 --flag"},
	} {
		e := got[i]
		if e.Guard != want.guard || strings.Join(e.Words, " ") != want.words || e.Line != want.line {
			t.Errorf("entry %d = guard %q words %q line %q, want %+v", i, e.Guard, e.Words, e.Line, want)
		}
	}
}

func TestReadListRefusesABadGuardWord(t *testing.T) {
	for _, c := range []struct{ name, line, wantErr string }{
		{"an empty key", "playbooks/demo.yml when-hostvar=\n", "when-hostvar= names no host_vars key"},
		{"a key that is not a variable name", "playbooks/demo.yml when-hostvar=bad-key\n", "bad-key is not a host_vars variable name"},
		{"an unknown guard word", "playbooks/demo.yml when-host=x\n", "unknown guard word when-host=x"},
		{"a guard word without a value", "playbooks/demo.yml when-hostvar\n", "unknown guard word when-hostvar"},
		{"two guard words", "playbooks/demo.yml when-hostvar=a when-hostvar=b\n", "more than one guard word"},
	} {
		t.Run(c.name, func(t *testing.T) {
			tr := newTree(t)
			tr.file("playbooks/demo.yml", "#!/usr/bin/env bash\n", 0o755)
			tr.list(c.line)
			got, err := tr.read()
			checkRead(t, got, err, nil, c.wantErr)
			if !strings.Contains(err.Error(), "line 1") {
				t.Errorf("error %q does not name the line", err)
			}
		})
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

// M11: a script whose header says it is never queued is an owner-run tool (it asks the owner
// something), so an entry that would run it is refused, naming the line and the script.
func TestReadListRefusesAScriptThatSaysItIsNeverQueued(t *testing.T) {
	const byHand = "#!/usr/bin/env bash\n# consent.bash: RUN ON THE HOST, BY HAND.\n" +
		"# NEVER QUEUED in meta-deploy.list (issue #707): it asks in a tmux pane.\nset -euo pipefail\n"
	for _, c := range []struct{ name, script, line, at string }{
		{"a script entry", "00001-demo/consent.bash", "00001-demo/consent.bash\n", "line 1"},
		{"a plan folder whose deploy says so", "00001-demo/deploy.bash", "00001-demo\n", "line 1"},
		{"a plan folder whose acceptance says so", "00001-demo/acceptance.bash", "# why\n00001-demo\n", "line 2"},
	} {
		t.Run(c.name, func(t *testing.T) {
			tr := newTree(t)
			tr.file("CLAUDE/Plan/"+c.script, byHand, 0o755)
			tr.list(c.line)
			got, err := tr.read()
			checkRead(t, got, err, nil, "says it is never queued")
			for _, want := range []string{c.script, c.at} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not name %q", err, want)
				}
			}
		})
	}
}

func TestReadListReadsTheNeverQueuedMarkOnlyInTheHeader(t *testing.T) {
	for _, c := range []struct{ name, body string }{
		{"the mark below the header, in code", "#!/usr/bin/env bash\n# deploy\nset -e\n# never queued in meta-deploy: not a header\n"},
		{"a sibling script says it, not one the folder runs", ""},
		{"never queued said of something else", "#!/usr/bin/env bash\n# the old list was never queued twice\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			tr := newTree(t)
			if c.body != "" {
				tr.file("CLAUDE/Plan/00001-demo/deploy.bash", c.body, 0o755)
			}
			tr.file("CLAUDE/Plan/00001-demo/by-hand.bash", "#!/usr/bin/env bash\n# never queued in meta-deploy.list\n", 0o755)
			tr.list("00001-demo\n")
			got, err := tr.read()
			checkRead(t, got, err, []string{"00001-demo"}, "")
		})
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
	entries := []Entry{{Name: "a", Line: "a"}, {Name: "playbooks/x.yml", Words: []string{"--tags", "t"}, Line: "playbooks/x.yml --tags t"}, {Name: "b", Line: "b"}, {Name: "a", Line: "a"}}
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

func selectedLines(t *testing.T, got []Entry) string {
	t.Helper()
	var lines []string
	for _, e := range got {
		lines = append(lines, e.Line)
	}
	return strings.Join(lines, "|")
}

// An entry's whole line, the path and its arguments as listed, names it as well as its path does:
// a person copies the line from the list or from --list.
func TestSelectTakesTheWholeLine(t *testing.T) {
	tr := newTree(t)
	tr.script("playbooks/imports/play-x.yml")
	tr.script("CLAUDE/Plan/00001-demo/triage.bash")
	tr.list("playbooks/imports/play-x.yml   --tags  launchers\n00001-demo verbose\n")
	entries, err := ReadList(filepath.Join(tr.planRoot, "meta-deploy.list"), tr.planRoot, tr.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"playbooks/imports/play-x.yml --tags launchers",
		" playbooks/imports/play-x.yml\t--tags   launchers ",
		"playbooks/imports/play-x.yml",
	} {
		got, err := Select(entries, []string{name})
		if err != nil {
			t.Fatalf("--only %q: %v", name, err)
		}
		if s := selectedLines(t, got); s != "playbooks/imports/play-x.yml --tags launchers" {
			t.Errorf("--only %q selected %q", name, s)
		}
	}
	got, err := Select(entries, []string{"00001-demo verbose"})
	if err != nil || selectedLines(t, got) != "00001-demo verbose" {
		t.Errorf("a plan folder's whole line: %v, %v", got, err)
	}
	_, err = Select(entries, []string{"playbooks/imports/play-x.yml --tags other"})
	if err == nil {
		t.Fatal("a line with arguments the entry does not carry was accepted")
	}
	for _, want := range []string{"an entry's path, optionally followed by its arguments (a plan folder's triage words) exactly as listed", "playbooks/imports/play-x.yml --tags launchers"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
}

// A path two entries share with different arguments names neither: it is refused, listing the
// whole lines to choose from, and each whole line picks its own entry.
func TestSelectRefusesASharedPathAlone(t *testing.T) {
	entries := []Entry{
		{Name: "playbooks/x.yml", Line: "playbooks/x.yml --tags a"},
		{Name: "b", Line: "b"},
		{Name: "playbooks/x.yml", Line: "playbooks/x.yml --tags b"},
	}
	_, err := Select(entries, []string{"playbooks/x.yml"})
	if err == nil {
		t.Fatal("a path two entries share was accepted alone")
	}
	for _, want := range []string{"playbooks/x.yml --tags a", "playbooks/x.yml --tags b", "more than one"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	got, err := Select(entries, []string{"playbooks/x.yml --tags b"})
	if err != nil || selectedLines(t, got) != "playbooks/x.yml --tags b" {
		t.Errorf("the whole line: %q, %v", selectedLines(t, got), err)
	}
	// An unknown name and a shared path in one run are both reported.
	_, err = Select(entries, []string{"nope", "playbooks/x.yml"})
	if err == nil {
		t.Fatal("an unknown name and a shared path were accepted")
	}
	for _, want := range []string{"nope", "more than one", "playbooks/x.yml --tags a"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
}

// When one entry sharing a path is the bare path, that path is its whole line, so it names that
// entry alone; the entry with arguments is named by its own whole line.
func TestSelectBarePathIsAWholeLine(t *testing.T) {
	for _, c := range []struct{ script, list, bare, other string }{
		{"playbooks/x.yml", "playbooks/x.yml\nplaybooks/x.yml --tags a\n", "playbooks/x.yml", "playbooks/x.yml --tags a"},
		{"CLAUDE/Plan/00001-demo/triage.bash", "00001-demo\n00001-demo verbose\n", "00001-demo", "00001-demo verbose"},
	} {
		tr := newTree(t)
		tr.script(c.script)
		tr.list(c.list)
		entries, err := ReadList(filepath.Join(tr.planRoot, "meta-deploy.list"), tr.planRoot, tr.root)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Select(entries, []string{c.bare})
		if err != nil || selectedLines(t, got) != c.bare {
			t.Errorf("--only %q: %q, %v; want the bare entry alone", c.bare, selectedLines(t, got), err)
		}
		got, err = Select(entries, []string{c.other})
		if err != nil || selectedLines(t, got) != c.other {
			t.Errorf("--only %q: %q, %v", c.other, selectedLines(t, got), err)
		}
	}
}
