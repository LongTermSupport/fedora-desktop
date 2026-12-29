package ansible

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"go.yaml.in/yaml/v3"
)

// deployedVerbFixtureDir is the repository's fixture tree for deployed-command-verb-unchecked:
// a play that installs the commands, and task files that call them.
var deployedVerbFixtureDir = filepath.Join("..", "..", "..", "tests", "fixtures", "ansible-deployed-command-verb-unchecked")

// deployedVerbSources is every YAML file of the fixture tree, by its path from the tree's root.
func deployedVerbSources(t *testing.T) []yamlSource {
	t.Helper()
	var sources []yamlSource
	err := fs.WalkDir(os.DirFS(deployedVerbFixtureDir), ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() || !strings.HasSuffix(rel, ".yml") {
			return err
		}
		data, err := os.ReadFile(filepath.Join(deployedVerbFixtureDir, filepath.FromSlash(rel)))
		if err != nil {
			return err
		}
		sources = append(sources, yamlSource{rel: rel, data: data})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(sources) < 4 {
		t.Fatalf("the fixture tree holds %d files; it lost some", len(sources))
	}
	return sources
}

func TestDeployedCommandVerbUncheckedProvesItselfAgainstTheFixtureTree(t *testing.T) {
	sources := deployedVerbSources(t)
	findings := deployedCommandVerbUnchecked(os.DirFS(deployedVerbFixtureDir), sources)
	leftOut := 0
	for _, src := range sources {
		var want []int
		for i, line := range strings.Split(string(src.data), "\n") {
			if strings.Contains(line, "# EXPECT-FINDING") {
				want = append(want, i+1)
			}
			// A record of what the rule leaves out: never a finding (the line is not in want).
			if strings.Contains(line, "# LEFT-OUT:") {
				leftOut++
			}
		}
		var mine []string
		for _, f := range findings {
			if strings.HasPrefix(f, src.rel+":") {
				mine = append(mine, f)
			}
		}
		if src.rel == "tasks/flagged.yml" && len(want) < 8 {
			t.Fatalf("the flagged fixture marks only %d findings; it lost cases", len(want))
		}
		if got := findingLines(t, src.rel, mine); !slices.Equal(got, want) {
			t.Errorf("%s: finding lines\n got %v\nwant %v\n%s", src.rel, got, want, strings.Join(mine, "\n"))
		}
	}
	if leftOut < 27 {
		t.Fatalf("the fixture tree marks only %d records of what the rule leaves out; it lost some", leftOut)
	}
}

func TestDeployedCommandVerbUncheckedNamesTheInstallingPlay(t *testing.T) {
	findings := deployedCommandVerbUnchecked(os.DirFS(deployedVerbFixtureDir), deployedVerbSources(t))
	for _, f := range findings {
		// The installing file: the play, or a task file of the play's that installs (tasks/install-*.yml).
		if !strings.Contains(f, ": "+ruleDeployedVerb+": ") ||
			!strings.Contains(f, "playbooks/play-installs.yml") && !strings.Contains(f, "installed by tasks/install-") {
			t.Errorf("finding does not carry its rule and the installing play: %q", f)
		}
	}
	if len(findings) == 0 {
		t.Fatal("no finding")
	}
}

// An include_tasks with apply gives its tasks the applied tags, so an untagged task inside runs
// under the include's tag alone, and an untagged install does not excuse it; without apply it
// runs under --tags untagged,beta, which runs the untagged install too.
func TestDeployedCommandVerbUncheckedReadsAnIncludesAppliedTags(t *testing.T) {
	play := func(apply string) []yamlSource {
		return []yamlSource{
			{rel: "playbooks/play-a.yml", data: []byte("- hosts: localhost\n  tasks:\n" +
				"    - name: Install it\n      ansible.builtin.copy:\n        src: it\n        dest: /usr/local/bin/it\n" +
				"    - name: Include\n      ansible.builtin.include_tasks:\n        file: tasks/inc.yml\n" + apply +
				"      tags: [beta]\n")},
			{rel: "tasks/inc.yml", data: []byte("- name: Call it\n  ansible.builtin.command: /usr/local/bin/it --verb\n" +
				"  changed_when: false\n")},
		}
	}
	if got := deployedCommandVerbUnchecked(fstest.MapFS{}, play("")); len(got) != 0 {
		t.Fatalf("without apply: got %q", got)
	}
	got := deployedCommandVerbUnchecked(fstest.MapFS{}, play("        apply:\n          tags: [beta]\n"))
	if len(got) != 1 || !strings.HasPrefix(got[0], "tasks/inc.yml:2: ") {
		t.Fatalf("with apply: got %q", got)
	}
}

// An install in a task file the play imports earlier counts only under the tag rule: an
// import tagged alpha does not run under --tags beta, which runs the call.
func TestDeployedCommandVerbUncheckedJudgesAnImportedInstallByItsTags(t *testing.T) {
	sources := func(callTag string) []yamlSource {
		return []yamlSource{
			{rel: "tasks/install.yml", data: []byte("- name: Install it\n  ansible.builtin.copy:\n" +
				"    src: it\n    dest: /usr/local/bin/it\n")},
			{rel: "playbooks/play-a.yml", data: []byte("- hosts: localhost\n  tasks:\n" +
				"    - name: Install\n      ansible.builtin.import_tasks: tasks/install.yml\n      tags: [alpha]\n" +
				"    - name: Call it\n      ansible.builtin.command: /usr/local/bin/it --verb\n" +
				"      changed_when: false\n      tags: [" + callTag + "]\n")},
		}
	}
	if got := deployedCommandVerbUnchecked(fstest.MapFS{}, sources("alpha")); len(got) != 0 {
		t.Fatalf("under the import's tag: got %q", got)
	}
	got := deployedCommandVerbUnchecked(fstest.MapFS{}, sources("beta"))
	if len(got) != 1 || !strings.HasPrefix(got[0], "playbooks/play-a.yml:7: ") || !strings.Contains(got[0], "tasks/install.yml") {
		t.Fatalf("under another tag: got %q", got)
	}
}

// An install two imports deep (play -> tasks/a.yml -> tasks/b.yml) pairs with a later call of
// the play only under the tag rule, the tags inherited along the chain: an import tagged alpha,
// the play's or tasks/a.yml's, does not run under --tags beta, which runs the call.
func TestDeployedCommandVerbUncheckedJudgesATransitiveImportedInstallByItsTags(t *testing.T) {
	sources := func(outerTag, innerTag, callTag string) []yamlSource {
		return []yamlSource{
			{rel: "tasks/b.yml", data: []byte("- name: Install it\n  ansible.builtin.copy:\n" +
				"    src: it\n    dest: /usr/local/bin/it\n")},
			{rel: "tasks/a.yml", data: []byte("- name: B\n  ansible.builtin.import_tasks: tasks/b.yml\n" +
				"  tags: [" + innerTag + "]\n")},
			{rel: "playbooks/play-a.yml", data: []byte("- hosts: localhost\n  tasks:\n" +
				"    - name: A\n      ansible.builtin.import_tasks: tasks/a.yml\n      tags: [" + outerTag + "]\n" +
				"    - name: Call it\n      ansible.builtin.command: /usr/local/bin/it --verb\n" +
				"      changed_when: false\n      tags: [" + callTag + "]\n")},
		}
	}
	for _, c := range []struct{ outer, inner string }{{"alpha", ""}, {"", "alpha"}, {"alpha", "alpha"}} {
		if got := deployedCommandVerbUnchecked(fstest.MapFS{}, sources(c.outer, c.inner, "alpha")); len(got) != 0 {
			t.Errorf("imports tagged %q then %q, call alpha: got %q", c.outer, c.inner, got)
		}
		got := deployedCommandVerbUnchecked(fstest.MapFS{}, sources(c.outer, c.inner, "beta"))
		if len(got) != 1 || !strings.HasPrefix(got[0], "playbooks/play-a.yml:7: ") || !strings.Contains(got[0], "tasks/b.yml") {
			t.Errorf("imports tagged %q then %q, call beta: got %q", c.outer, c.inner, got)
		}
	}
}

// An install by the call's file's importer's importer (play installs, then imports tasks/a.yml,
// which imports tasks/b.yml where the call is) pairs only under the tag rule, the tags of every
// import on the chain joined to the call's, and only when every importer chain makes it: a
// second play that imports tasks/a.yml with no install leaves the call reported.
func TestDeployedCommandVerbUncheckedPairsAnInstallUpTheImporterChain(t *testing.T) {
	sources := func(installTag, outerTag, innerTag, callTag string, second bool) []yamlSource {
		src := []yamlSource{
			{rel: "tasks/b.yml", data: []byte("- name: Call it\n  ansible.builtin.command: /usr/local/bin/it --verb\n" +
				"  changed_when: false\n  tags: [" + callTag + "]\n")},
			{rel: "tasks/a.yml", data: []byte("- name: B\n  ansible.builtin.import_tasks: tasks/b.yml\n" +
				"  tags: [" + innerTag + "]\n")},
			{rel: "playbooks/play-a.yml", data: []byte("- hosts: localhost\n  tasks:\n" +
				"    - name: Install it\n      ansible.builtin.copy:\n        src: it\n        dest: /usr/local/bin/it\n" +
				"      tags: [" + installTag + "]\n" +
				"    - name: A\n      ansible.builtin.import_tasks: tasks/a.yml\n      tags: [" + outerTag + "]\n")},
		}
		if second {
			src = append(src, yamlSource{rel: "playbooks/play-b.yml", data: []byte("- hosts: localhost\n  tasks:\n" +
				"    - name: A\n      ansible.builtin.import_tasks: tasks/a.yml\n")})
		}
		return src
	}
	reported := func(got []string) bool {
		return len(got) == 1 && strings.HasPrefix(got[0], "tasks/b.yml:2: ") && strings.Contains(got[0], "playbooks/play-a.yml")
	}
	for _, c := range []struct{ outer, inner, call string }{{"alpha", "", ""}, {"", "alpha", ""}, {"", "", "alpha"}} {
		if got := deployedCommandVerbUnchecked(fstest.MapFS{}, sources("alpha", c.outer, c.inner, c.call, false)); len(got) != 0 {
			t.Errorf("install alpha, chain %q %q, call %q: got %q", c.outer, c.inner, c.call, got)
		}
		if got := deployedCommandVerbUnchecked(fstest.MapFS{}, sources("delta", c.outer, c.inner, c.call, false)); !reported(got) {
			t.Errorf("install delta, chain %q %q, call %q: got %q", c.outer, c.inner, c.call, got)
		}
	}
	if got := deployedCommandVerbUnchecked(fstest.MapFS{}, sources("", "", "", "", true)); !reported(got) {
		t.Errorf("a second importer chain with no install: got %q", got)
	}
}

// deniedFS refuses every open, as a directory the gate may not read does.
type deniedFS struct{}

func (deniedFS) Open(name string) (fs.File, error) {
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
}

// A directory copy whose source could not be looked at is a finding, never taken for one that
// is not there.
func TestDeployedCommandVerbUncheckedReportsAnUnreadableCopiedDirectory(t *testing.T) {
	sources := []yamlSource{{rel: "playbooks/play-a.yml", data: []byte("- hosts: localhost\n  tasks:\n" +
		"    - name: Copy the commands\n      ansible.builtin.copy:\n" +
		"        src: \"{{ root_dir }}/files/bin/\"\n        dest: /usr/local/bin/\n")}}
	got := deployedCommandVerbUnchecked(deniedFS{}, sources)
	if len(got) != 1 || !strings.HasPrefix(got[0], "playbooks/play-a.yml:4: "+ruleDeployedVerb+": the directory") ||
		!strings.Contains(got[0], "permission denied") {
		t.Fatalf("got %q", got)
	}
}

// A fileglob loop whose directory could not be looked at is a finding, never taken for one that
// finds nothing (review 7, N22).
func TestDeployedCommandVerbUncheckedReportsAnUnreadableFileglob(t *testing.T) {
	sources := []yamlSource{{rel: "playbooks/play-a.yml", data: []byte("- hosts: localhost\n  tasks:\n" +
		"    - name: Copy the commands\n      ansible.builtin.copy:\n" +
		"        src: \"{{ item }}\"\n        dest: /usr/local/bin/\n" +
		"      with_fileglob: \"{{ root_dir }}/files/bin/*\"\n")}}
	got := deployedCommandVerbUnchecked(deniedFS{}, sources)
	if len(got) != 1 || !strings.HasPrefix(got[0], "playbooks/play-a.yml:4: "+ruleDeployedVerb+": the directory") ||
		!strings.Contains(got[0], "permission denied") {
		t.Fatalf("got %q", got)
	}
}

func TestJinjaArgvs(t *testing.T) {
	split := "{{item.split('t')[0]}}"
	for _, c := range []struct {
		in   string
		want [][]string
	}{
		{`{{ [cmd, 'a', '--b', x | join(',')] }}`, [][]string{{"{{cmd}}", "a", "--b", "{{x|join(',')}}"}}},
		{`{{ ['/bin/c', "d\"e"] + ([] if f else ['--g']) + [item.split('\t')[0]] }}`, [][]string{
			{"/bin/c", `d"e`, split}, {"/bin/c", `d"e`, "--g", split},
		}},
		{`{{ [t, 'status'] if c else [t, 'list'] }}`, [][]string{{"{{t}}", "status"}, {"{{t}}", "list"}}},
		{`{{ [t, 'a'] if x in ['y'] else [t] + ['b'] }}`, [][]string{{"{{t}}", "a"}, {"{{t}}", "b"}}},
		{`{{ [t] + (['a'] if c else ['b'] if d else []) }}`, [][]string{{"{{t}}", "a"}, {"{{t}}", "b"}, {"{{t}}"}}},
		{`{{ [cmd, ['--nested'], y] }}`, [][]string{{"{{cmd}}", "--nested", "{{y}}"}}},
		{`{{ [cmd, (a, 'b')] }}`, [][]string{{"{{cmd}}", "{{a,'b'}}"}}},
		{`{{ [cmd.path, 'x'] }}`, [][]string{{"{{cmd.path}}", "x"}}},
		{`{{ ['/home/' ~ u ~ '/.local/bin/c', 'x', '/a/' ~ b ~ '/d'] }}`, [][]string{
			{"/home/{{u}}/.local/bin/c", "x", "/a/{{b}}/d"},
		}},
		{`{{ ['/a/c' if d else '/b/c', 'x'] }}`, [][]string{{"/a/c", "x"}, {"/b/c", "x"}}},
		{`{{ [u ~ '/c' ~ w, 'x'] }}`, [][]string{{"{{u}}/c{{w}}", "x"}}},
		{`{{ [cmd, 'x'`, nil},
		{`{{ [cmd, 'x }}`, nil},
		{`{{ [cmd, 'x') }}`, nil},
		{`{{ [cmd, 'x']] }}`, nil},
		{`plain words`, nil},
		{`{{ args }}`, [][]string{{}}},
	} {
		if got := jinjaArgvs(c.in, nil); !slices.EqualFunc(got, c.want, slices.Equal) {
			t.Errorf("jinjaArgvs(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// A name that is a whole term of the sum is a list variable: each list it can be is an argv of
// its own, its items the words (review 4, N10).
func TestJinjaArgvsSpreadsAListVariable(t *testing.T) {
	scope := runScope{vars: map[string]string{}, exprs: map[string]string{}, lists: map[string]*yaml.Node{}}
	scope.exprs["yes"] = "{{ ['--yes'] if c else [] }}"
	scope.exprs["scalar"] = "{{ '--no' if c else '' }}"
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte("[--force, plain, \"{{ x }}\"]"), &doc); err != nil {
		t.Fatal(err)
	}
	scope.lists["force"] = doc.Content[0]
	lists := func(name string) [][]string { return listVariableWords(scope, name, 0) }
	for _, c := range []struct {
		in   string
		want [][]string
	}{
		{`{{ [t, 'reap', '/dev/stdin'] + yes }}`, [][]string{{"{{t}}", "reap", "/dev/stdin", "--yes"}, {"{{t}}", "reap", "/dev/stdin"}}},
		{`{{ [t, 'reap'] + force }}`, [][]string{{"{{t}}", "reap", "--force", "plain", "{{x}}"}}},
		{`{{ [t, 'reap'] + scalar + unknown }}`, [][]string{{"{{t}}", "reap"}}},
		{`{{ [t, 'reap', yes] }}`, [][]string{{"{{t}}", "reap", "{{yes}}"}}},
	} {
		if got := jinjaArgvs(c.in, lists); !slices.EqualFunc(got, c.want, slices.Equal) {
			t.Errorf("jinjaArgvs(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// A finding names the verbs and flags nothing checks, not only the call's first argument.
func TestDeployedCommandVerbUncheckedNamesTheUncheckedFlag(t *testing.T) {
	sources := []yamlSource{
		{rel: "playbooks/play-b.yml", data: []byte("- hosts: localhost\n  tasks:\n" +
			"    - name: Install it\n      ansible.builtin.copy:\n        src: it\n        dest: /usr/local/bin/it\n")},
		{rel: "tasks/use.yml", data: []byte("- name: Help\n  ansible.builtin.command: /usr/local/bin/it --help\n" +
			"  register: it_help\n  changed_when: false\n" +
			"- name: Assert reap\n  ansible.builtin.assert:\n    that: \"'reap' in it_help.stdout\"\n" +
			"    fail_msg: run playbooks/play-b.yml first\n" +
			"- name: Reap\n  ansible.builtin.command: /usr/local/bin/it reap --yes\n  changed_when: false\n")},
	}
	got := deployedCommandVerbUnchecked(fstest.MapFS{}, sources)
	if len(got) != 1 || !strings.Contains(got[0], "this task runs it reap,") ||
		!strings.Contains(got[0], "checking the installed copy has --yes:") {
		t.Fatalf("got %q", got)
	}
}

// A verb taken from the call's loop item is judged once per item, the item in place, so a
// finding names the item's verb, not the template (review 8, N28).
func TestDeployedCommandVerbUncheckedNamesALoopItemsVerb(t *testing.T) {
	sources := []yamlSource{
		{rel: "playbooks/play-b.yml", data: []byte("- hosts: localhost\n  tasks:\n" +
			"    - name: Install it\n      ansible.builtin.copy:\n        src: it\n        dest: /usr/local/bin/it\n")},
		{rel: "tasks/use.yml", data: []byte("- name: Help\n  ansible.builtin.command: /usr/local/bin/it --help\n" +
			"  register: it_help\n  changed_when: false\n" +
			"- name: Assert scan\n  ansible.builtin.assert:\n    that: \"'scan' in it_help.stdout\"\n" +
			"    fail_msg: run playbooks/play-b.yml first\n" +
			"- name: Scan and reap\n  ansible.builtin.command:\n    argv: [/usr/local/bin/it, \"{{ item }}\"]\n" +
			"  loop: [scan, reap]\n  changed_when: false\n")},
	}
	got := deployedCommandVerbUnchecked(fstest.MapFS{}, sources)
	if len(got) != 1 || !strings.Contains(got[0], "this task runs it reap,") ||
		!strings.Contains(got[0], "checking the installed copy has reap:") {
		t.Fatalf("got %q", got)
	}
}

// A call over a loop the gate reads (a Jinja list literal, a play variable holding one,
// dict2items over a literal dict, an include's loop over a literal list) is judged per item, so
// each item a looped or literal assert checks clears it (review 9, N29); the same calls with one
// item unchecked are reported.
func TestDeployedCommandVerbUncheckedClearsACheckedReadableLoop(t *testing.T) {
	sources := func(extra string) []yamlSource {
		check := "- name: Help\n  ansible.builtin.command: /usr/local/bin/it --help\n  register: it_help\n  changed_when: false\n" +
			"- name: Assert each\n  ansible.builtin.assert:\n    that: item in it_help.stdout\n" +
			"    fail_msg: run playbooks/play-b.yml first\n  loop: [scan, reap, sweep, tidy]\n"
		return []yamlSource{
			{rel: "playbooks/play-b.yml", data: []byte("- hosts: localhost\n  tasks:\n" +
				"    - name: Install it\n      ansible.builtin.copy:\n        src: it\n        dest: /usr/local/bin/it\n")},
			{rel: "playbooks/play-c.yml", data: []byte("- hosts: localhost\n  vars:\n    verbs: \"{{ ['reap'" + extra + "] }}\"\n  tasks:\n" +
				"    - name: Checks\n      ansible.builtin.import_tasks: tasks/use.yml\n" +
				"    - name: Included\n      ansible.builtin.include_tasks:\n        file: tasks/inc.yml\n      loop: [tidy]\n")},
			{rel: "tasks/use.yml", data: []byte(check +
				"- name: Literal\n  ansible.builtin.command:\n    argv: [/usr/local/bin/it, \"{{ item }}\"]\n" +
				"  loop: \"{{ ['scan'] }}\"\n  changed_when: false\n" +
				"- name: Variable\n  ansible.builtin.command: /usr/local/bin/it {{ item }}\n  loop: \"{{ verbs }}\"\n  changed_when: false\n" +
				"- name: Dict\n  ansible.builtin.command:\n    argv: [/usr/local/bin/it, \"{{ item.value }}\"]\n" +
				"  loop: \"{{ {'a': 'sweep'} | dict2items }}\"\n  changed_when: false\n")},
			{rel: "tasks/inc.yml", data: []byte(check +
				"- name: Include item\n  ansible.builtin.command:\n    argv: [/usr/local/bin/it, \"{{ item }}\"]\n  changed_when: false\n")},
		}
	}
	if got := deployedCommandVerbUnchecked(fstest.MapFS{}, sources("")); len(got) != 0 {
		t.Fatalf("checked: got %q", got)
	}
	got := deployedCommandVerbUnchecked(fstest.MapFS{}, sources(", 'purge'"))
	if len(got) != 1 || !strings.HasPrefix(got[0], "tasks/use.yml:16: ") || !strings.Contains(got[0], "this task runs it purge,") {
		t.Fatalf("one item unchecked: got %q", got)
	}
}

// A call's fileglob loop whose directory could not be looked at is a finding: its items, and so
// its verbs, are not known (review 9, N29).
func TestDeployedCommandVerbUncheckedReportsAnUnreadableCallFileglob(t *testing.T) {
	sources := []yamlSource{{rel: "playbooks/play-a.yml", data: []byte("- hosts: localhost\n  tasks:\n" +
		"    - name: Run each\n      ansible.builtin.command: /usr/local/bin/it {{ item }}\n" +
		"      with_fileglob: \"{{ root_dir }}/files/conf/*\"\n      changed_when: false\n")}}
	got := deployedCommandVerbUnchecked(deniedFS{}, sources)
	if len(got) != 1 || !strings.HasPrefix(got[0], "playbooks/play-a.yml:4: "+ruleDeployedVerb+": the directory") ||
		!strings.Contains(got[0], "permission denied") {
		t.Fatalf("got %q", got)
	}
}

// A fileglob part matches as Python's glob matches it: a dotfile only for a part starting with a
// dot, [!...] as negation, a ] first in a class as a member, a lone [ and a \ as themselves
// (review 9, N32).
func TestGlobDirMatchesAsPythonsGlob(t *testing.T) {
	fsys := fstest.MapFS{}
	for _, name := range []string{".dot", "bang", "a-tool", "]x", "[x", `\x`, "^x", "q"} {
		fsys["d/"+name] = &fstest.MapFile{Data: []byte("x")}
	}
	for _, c := range []struct {
		pattern string
		want    []string
	}{
		{"*", []string{"[x", `\x`, "]x", "^x", "a-tool", "bang", "q"}},
		{".*", []string{".dot"}},
		{"[!b]*", []string{"[x", `\x`, "]x", "^x", "a-tool", "q"}},
		{"[]]*", []string{"]x"}},
		{"[^b]*", []string{"^x", "bang"}},
		{"[x", []string{"[x"}},
		{"[[]x", []string{"[x"}},
		{`\x`, []string{`\x`}},
		{"?", []string{"q"}},
	} {
		nodes, err := globDir(fsys, "d", c.pattern)
		if err != nil {
			t.Fatalf("%q: %v", c.pattern, err)
		}
		var got []string
		for _, n := range nodes {
			got = append(got, strings.TrimPrefix(n.Value, "d/"))
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q: got %q, want %q", c.pattern, got, c.want)
		}
	}
}

func TestTagsCover(t *testing.T) {
	for _, c := range []struct {
		install, call []string
		want          bool
	}{
		{nil, nil, true},
		{[]string{"a"}, nil, false}, // --tags untagged runs the call and skips the install
		{[]string{"never", "always"}, nil, false},
		{[]string{"always"}, nil, true},
		{[]string{"a"}, []string{"never"}, false},
		{[]string{"never", "a"}, []string{"never"}, true},
		{[]string{"always"}, []string{"never"}, true},
		{[]string{"a", "b"}, []string{"never", "a"}, false},
		{[]string{"never", "a"}, nil, false},
		{[]string{"never", "a"}, []string{"never", "a"}, true},
		{[]string{"always"}, []string{"never", "b"}, true},
		{[]string{"never", "always"}, []string{"b"}, false},
		{[]string{"a"}, []string{"always"}, false},
		{[]string{"a"}, []string{"a", "b"}, false},
	} {
		if got := tagsCover(c.install, c.call); got != c.want {
			t.Errorf("tagsCover(%v, %v) = %v, want %v", c.install, c.call, got, c.want)
		}
	}
}

// The originating instance (issue #709): a task file included by plays that do not install
// update-only, which play-basic-configs installs, calling a verb a later commit added.
func TestDeployedCommandVerbUncheckedCatchesTheIssue709Shape(t *testing.T) {
	sources := []yamlSource{
		{rel: "playbooks/imports/play-basic-configs.yml", data: []byte("- hosts: localhost\n  tasks:\n" +
			"    - name: Build and Install the update-only Command\n" +
			"      ansible.builtin.import_tasks: \"{{ root_dir }}/tasks/build-go-command.yml\"\n" +
			"      vars:\n        go_command_name: update-only\n        go_command_dest: /usr/local/bin/update-only\n")},
		{rel: "tasks/nvidia-boot-image.yml", data: []byte("- name: Read the newest installed kernel\n" +
			"  ansible.builtin.command:\n    argv: [/usr/local/bin/update-only, --newest-kernel]\n  changed_when: false\n")},
	}
	got := deployedCommandVerbUnchecked(fstest.MapFS{}, sources)
	if len(got) != 1 || !strings.HasPrefix(got[0], "tasks/nvidia-boot-image.yml:2: "+ruleDeployedVerb+": ") ||
		!strings.Contains(got[0], "--newest-kernel") || !strings.Contains(got[0], "playbooks/imports/play-basic-configs.yml") {
		t.Fatalf("got %q", got)
	}
}

// A named limit: root_dir is never substituted, so a play that sets it to another folder is read
// as if it named the root of the scanned tree.
func TestDeployedCommandVerbUncheckedReadsAnyRootDirAsTheTreeRoot(t *testing.T) {
	sources := []yamlSource{
		{rel: "playbooks/play-a.yml", data: []byte("- hosts: localhost\n  vars:\n    root_dir: /elsewhere\n  tasks:\n" +
			"    - name: Build and Install the update-only Command\n" +
			"      ansible.builtin.import_tasks: \"{{ root_dir }}/tasks/build-go-command.yml\"\n" +
			"      vars:\n        go_command_name: update-only\n        go_command_dest: /usr/local/bin/update-only\n")},
		{rel: "tasks/nvidia-boot-image.yml", data: []byte("- name: Read the newest installed kernel\n" +
			"  ansible.builtin.command:\n    argv: [/usr/local/bin/update-only, --newest-kernel]\n  changed_when: false\n")},
	}
	got := deployedCommandVerbUnchecked(fstest.MapFS{}, sources)
	if len(got) != 1 || !strings.HasPrefix(got[0], "tasks/nvidia-boot-image.yml:2: "+ruleDeployedVerb+": ") {
		t.Fatalf("got %q", got)
	}
}

// A relative directory src of a task file is found beside the play that imports it, as Ansible
// searches the importing play's directory and its files/ (review 3, N6).
func TestDeployedCommandVerbUncheckedFindsARelativeDirectoryBesideItsImporter(t *testing.T) {
	fsys := fstest.MapFS{"playbooks/imports/files/relbin/relplay-tool": {Data: []byte("#!/bin/sh\n")}}
	sources := []yamlSource{
		{rel: "tasks/inst.yml", data: []byte("- name: Copy the commands\n  ansible.builtin.copy:\n" +
			"    src: relbin/\n    dest: /usr/local/bin/\n    mode: \"0755\"\n")},
		{rel: "playbooks/imports/play-installer.yml", data: []byte("- hosts: localhost\n  tasks:\n" +
			"    - name: Install\n      ansible.builtin.import_tasks: \"{{ root_dir }}/tasks/inst.yml\"\n")},
		{rel: "playbooks/play-caller.yml", data: []byte("- hosts: localhost\n  tasks:\n" +
			"    - name: Scan\n      ansible.builtin.command: /usr/local/bin/relplay-tool scan\n      changed_when: false\n")},
	}
	got := deployedCommandVerbUnchecked(fsys, sources)
	if len(got) != 1 || !strings.HasPrefix(got[0], "playbooks/play-caller.yml:4: "+ruleDeployedVerb+": this task runs relplay-tool scan") {
		t.Fatalf("got %q", got)
	}
}

// A directory copied into a directory of commands whose src is a template other than root_dir
// (a variable, an item) is not known until the play runs: no finding, a recorded miss.
func TestDeployedCommandVerbUncheckedLeavesOutATemplatedCopiedDirectory(t *testing.T) {
	for _, src := range []string{"\"{{ tools_dir }}/\"", "\"{{ item }}/\"", "\"{{ root_dir }}/{{ item }}/\""} {
		sources := []yamlSource{{rel: "playbooks/play-a.yml", data: []byte("- hosts: localhost\n  tasks:\n" +
			"    - name: Copy the commands\n      ansible.builtin.copy:\n" +
			"        src: " + src + "\n        dest: /usr/local/bin/\n      loop: \"{{ dirs }}\"\n")}}
		if got := deployedCommandVerbUnchecked(fstest.MapFS{}, sources); len(got) != 0 {
			t.Errorf("src %s: got %q", src, got)
		}
	}
}

// A directory copied into a directory of commands that the rule cannot place is a finding, as
// one it cannot read is: the commands it installs are not known (review 3, N6). A literal
// relative src, or one under root_dir, that names nowhere fails Ansible too.
func TestDeployedCommandVerbUncheckedReportsAnUnplacedCopiedDirectory(t *testing.T) {
	for _, src := range []string{"nowhere/", "\"{{ root_dir }}/files/nowhere/\""} {
		sources := []yamlSource{{rel: "playbooks/play-a.yml", data: []byte("- hosts: localhost\n  tasks:\n" +
			"    - name: Copy the commands\n      ansible.builtin.copy:\n" +
			"        src: " + src + "\n        dest: /usr/local/bin/\n")}}
		got := deployedCommandVerbUnchecked(fstest.MapFS{}, sources)
		if len(got) != 1 || !strings.HasPrefix(got[0], "playbooks/play-a.yml:4: "+ruleDeployedVerb+": the directory") ||
			!strings.Contains(got[0], "could not be found") {
			t.Errorf("src %s: got %q", src, got)
		}
	}
}

// Two task files that import each other end: a run is followed through maxImportDepth imports
// at most.
func TestDeployedCommandVerbUncheckedEndsAnImportCycle(t *testing.T) {
	sources := []yamlSource{
		{rel: "tasks/a.yml", data: []byte("- name: B\n  ansible.builtin.import_tasks: tasks/b.yml\n" +
			"- name: Install\n  ansible.builtin.copy:\n    src: x\n    dest: /usr/local/bin/{{ item }}\n  loop: \"{{ l }}\"\n")},
		{rel: "tasks/b.yml", data: []byte("- name: A\n  ansible.builtin.import_tasks: tasks/a.yml\n  vars:\n    l: [it]\n")},
		{rel: "playbooks/play-c.yml", data: []byte("- hosts: localhost\n  tasks:\n" +
			"    - name: Scan\n      ansible.builtin.command: /usr/local/bin/it scan\n      changed_when: false\n")},
	}
	got := deployedCommandVerbUnchecked(fstest.MapFS{}, sources)
	if len(got) != 1 || !strings.HasPrefix(got[0], "playbooks/play-c.yml:4: ") {
		t.Fatalf("got %q", got)
	}
}

// A loop two imports away installs per run: play-b's run through tasks/m.yml installs b, play-a's
// does not, so the call of b in tasks/m.yml, which both runs reach, is not covered.
func TestDeployedCommandVerbUncheckedPairsATransitiveInstallPerRun(t *testing.T) {
	play := func(rel, item string) yamlSource {
		return yamlSource{rel: rel, data: []byte("- hosts: localhost\n  vars:\n    l: [" + item + "]\n  tasks:\n" +
			"    - name: M\n      ansible.builtin.import_tasks: tasks/m.yml\n")}
	}
	sources := []yamlSource{
		play("playbooks/play-a.yml", "a"),
		play("playbooks/play-b.yml", "b"),
		{rel: "tasks/m.yml", data: []byte("- name: X\n  ansible.builtin.import_tasks: tasks/x.yml\n" +
			"- name: Scan a\n  ansible.builtin.command: /usr/local/bin/a scan\n  changed_when: false\n" +
			"- name: Scan b\n  ansible.builtin.command: /usr/local/bin/b scan\n  changed_when: false\n")},
		{rel: "tasks/x.yml", data: []byte("- name: Install\n  ansible.builtin.copy:\n    src: x\n" +
			"    dest: /usr/local/bin/{{ item }}\n  loop: \"{{ l }}\"\n")},
	}
	got := deployedCommandVerbUnchecked(fstest.MapFS{}, sources)
	if len(got) != 2 || !strings.HasPrefix(got[0], "tasks/m.yml:4: ") || !strings.HasPrefix(got[1], "tasks/m.yml:7: ") {
		t.Fatalf("got %q", got)
	}
}

// A call is judged once per run that reaches its file, its command read through that run's
// variables: one run names an installed command and another a command nothing installs, so the
// call is reported for the first (review 7, N21).
func TestDeployedCommandVerbUncheckedJudgesACallInEachRun(t *testing.T) {
	play := func(rel, bin string) yamlSource {
		return yamlSource{rel: rel, data: []byte("- hosts: localhost\n  tasks:\n" +
			"    - name: C\n      ansible.builtin.import_tasks: tasks/c.yml\n      vars:\n        tool_bin: " + bin + "\n")}
	}
	sources := []yamlSource{
		{rel: "playbooks/play-i.yml", data: []byte("- hosts: localhost\n  tasks:\n" +
			"    - name: Install a\n      ansible.builtin.copy:\n        src: a\n        dest: /usr/local/bin/a\n")},
		play("playbooks/play-x.yml", "/usr/local/bin/b"),
		play("playbooks/play-y.yml", "/usr/local/bin/a"),
		{rel: "tasks/c.yml", data: []byte("- name: Scan\n  ansible.builtin.command: \"{{ tool_bin }} scan\"\n  changed_when: false\n")},
	}
	got := deployedCommandVerbUnchecked(fstest.MapFS{}, sources)
	if len(got) != 1 || !strings.HasPrefix(got[0], "tasks/c.yml:2: "+ruleDeployedVerb+": this task runs a scan") {
		t.Fatalf("got %q", got)
	}
}

// Findings come in file then task order, whichever kind each is.
func TestDeployedCommandVerbUncheckedOrdersItsFindings(t *testing.T) {
	sources := []yamlSource{
		{rel: "playbooks/play-a.yml", data: []byte("- hosts: localhost\n  tasks:\n" +
			"    - name: Scan\n      ansible.builtin.command: /usr/local/bin/it scan\n      changed_when: false\n" +
			"    - name: Copy the commands\n      ansible.builtin.copy:\n        src: nowhere/\n        dest: /usr/local/bin/\n")},
		{rel: "playbooks/play-b.yml", data: []byte("- hosts: localhost\n  tasks:\n" +
			"    - name: Install it\n      ansible.builtin.copy:\n        src: it\n        dest: /usr/local/bin/it\n")},
	}
	got := deployedCommandVerbUnchecked(fstest.MapFS{}, sources)
	if len(got) != 2 || !strings.HasPrefix(got[0], "playbooks/play-a.yml:4: ") || !strings.HasPrefix(got[1], "playbooks/play-a.yml:7: ") {
		t.Fatalf("got %q", got)
	}
}

// A symlink in a copied directory is installed as a command, as copy installs it.
func TestDeployedCommandVerbUncheckedCountsASymlinkInACopiedDirectory(t *testing.T) {
	fsys := fstest.MapFS{
		"files/bin/real-tool": {Data: []byte("#!/bin/sh\n")},
		"files/bin/link-tool": {Data: []byte("real-tool"), Mode: fs.ModeSymlink},
	}
	sources := []yamlSource{
		{rel: "playbooks/play-a.yml", data: []byte("- hosts: localhost\n  tasks:\n" +
			"    - name: Copy the commands\n      ansible.builtin.copy:\n" +
			"        src: \"{{ root_dir }}/files/bin/\"\n        dest: /usr/local/bin/\n")},
		{rel: "playbooks/play-b.yml", data: []byte("- hosts: localhost\n  tasks:\n" +
			"    - name: Scan\n      ansible.builtin.command: /usr/local/bin/link-tool scan\n      changed_when: false\n")},
	}
	got := deployedCommandVerbUnchecked(fsys, sources)
	if len(got) != 1 || !strings.HasPrefix(got[0], "playbooks/play-b.yml:4: "+ruleDeployedVerb+": this task runs link-tool scan") {
		t.Fatalf("got %q", got)
	}
}
