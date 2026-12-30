package ansible

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// installsIt is a play that installs it into /usr/local/bin.
const installsIt = "- hosts: localhost\n  tasks:\n    - name: Install it\n      ansible.builtin.copy:\n" +
	"        src: it\n        dest: /usr/local/bin/it\n"

// checksScan reads it's --help and asserts scan is in it, naming the installing play.
const checksScan = "- name: Help\n  ansible.builtin.command: /usr/local/bin/it --help\n  register: it_help\n  changed_when: false\n" +
	"- name: Assert scan\n  ansible.builtin.assert:\n    that: \"'scan' in it_help.stdout\"\n" +
	"    fail_msg: run playbooks/play-b.yml first\n"

// reportedVerb is the command and verb a finding says the task runs.
var reportedVerb = regexp.MustCompile(`this task runs (\S+ \S+),`)

// verbsReported is the command and first verb of each finding over a play (play-c.yml, its text
// after "- hosts: localhost\n") and the task files it brings in, beside a play that installs it.
func verbsReported(t *testing.T, play string, tasks map[string]string) []string {
	t.Helper()
	sources := []yamlSource{
		{rel: "playbooks/play-b.yml", data: []byte(installsIt)},
		{rel: "playbooks/play-c.yml", data: []byte("- hosts: localhost\n" + play)},
	}
	for _, rel := range slices.Sorted(func(yield func(string) bool) {
		for rel := range tasks {
			if !yield(rel) {
				return
			}
		}
	}) {
		sources = append(sources, yamlSource{rel: rel, data: []byte(tasks[rel])})
	}
	var verbs []string
	for _, f := range deployedCommandVerbUnchecked(fstest.MapFS{}, sources) {
		m := reportedVerb.FindStringSubmatch(f)
		if m == nil {
			t.Errorf("a finding that names no call: %q", f)
			continue
		}
		verbs = append(verbs, m[1])
	}
	return verbs
}

// includes is a play whose one task includes tasks/inc.yml over a loop, with loop_control's
// loop_var when one is named.
func includes(loop, loopVar string) string {
	return "  tasks:\n" + indented(includeTask("tasks/inc.yml", loop, loopVar))
}

// includeTask is a task that includes a task file over a loop.
func includeTask(file, loop, loopVar string) string {
	task := "- name: Include\n  ansible.builtin.include_tasks:\n    file: " + file + "\n  loop: " + loop + "\n"
	if loopVar != "" {
		task += "  loop_control:\n    loop_var: " + loopVar + "\n"
	}
	return task
}

// indented is a task's text at a play's depth.
func indented(task string) string {
	return "    " + strings.ReplaceAll(strings.TrimSuffix(task, "\n"), "\n", "\n    ") + "\n"
}

// calls is a task running it with the arguments (YAML flow items), and more keys after it.
func calls(args, more string) string {
	return "- name: Call it\n  ansible.builtin.command:\n    argv: [/usr/local/bin/it, " + args + "]\n  changed_when: false\n" + more
}

// A mention of an item belongs to the innermost loop whose variable has that name, so {{ item }}
// inside a loop that names its own variable is the item of the loop further out (review 10,
// N34).
func TestDeployedCommandVerbUncheckedReadsAnItemByTheLoopThatNamesIt(t *testing.T) {
	const inc, inner = "tasks/inc.yml", "tasks/inner.yml"
	ownLoop := "  loop: [a]\n  loop_control:\n    loop_var: own\n"
	for _, c := range []struct {
		name  string
		play  string
		tasks map[string]string
		want  []string
	}{
		{
			"the call's loop names its variable, the include's item is checked",
			includes("[scan]", ""),
			map[string]string{inc: checksScan + calls(`"{{ item }}", "{{ own }}"`, ownLoop)},
			nil,
		},
		{
			"the call's loop names its variable, the include's item is not checked",
			includes("[reap]", ""),
			map[string]string{inc: checksScan + calls(`"{{ item }}", "{{ own }}"`, ownLoop)},
			[]string{"it reap"},
		},
		{
			"the call's own variable is still its own loop's",
			includes("[scan]", ""),
			map[string]string{inc: checksScan + calls(`"{{ own }}", "{{ item }}"`, ownLoop)},
			[]string{"it a"},
		},
		{
			"the nearer include names its variable, the farther one's item is checked",
			includes("[scan]", ""),
			map[string]string{inc: includeTask(inner, "[a]", "own"), inner: checksScan + calls(`"{{ item }}"`, "")},
			nil,
		},
		{
			"the nearer include names its variable, the farther one's item is not checked",
			includes("[reap]", ""),
			map[string]string{inc: includeTask(inner, "[a]", "own"), inner: checksScan + calls(`"{{ item }}"`, "")},
			[]string{"it reap"},
		},
		{
			"the nearer of two loops of one variable is the item",
			includes("[reap]", ""),
			map[string]string{inc: includeTask(inner, "[scan]", ""), inner: checksScan + calls(`"{{ item }}"`, "")},
			nil,
		},
		{
			"the nearer loop's item is the farther loop's",
			includes("[reap]", "outer"),
			map[string]string{inc: checksScan + calls(`"{{ item }}"`, "  loop: [\"{{ outer }}\"]\n")},
			[]string{"it reap"},
		},
		{
			"no loop gives the item",
			"  tasks:\n    - ansible.builtin.import_tasks: " + inc + "\n",
			map[string]string{inc: calls(`"{{ item }}"`, ownLoop)},
			nil,
		},
		{
			"an assert whose loop names its variable tests the include's item",
			includes("[reap]", ""),
			map[string]string{inc: checksScan +
				"- name: Assert each\n  ansible.builtin.assert:\n    that: item in it_help.stdout\n" +
				"    fail_msg: run playbooks/play-b.yml first\n" + ownLoop + calls(`"{{ item }}"`, "")},
			nil,
		},
		{
			"an assert whose loop names its variable does not test another word",
			includes("[reap]", ""),
			map[string]string{inc: checksScan +
				"- name: Assert each\n  ansible.builtin.assert:\n    that: own in it_help.stdout\n" +
				"    fail_msg: run playbooks/play-b.yml first\n" + ownLoop + calls(`"{{ item }}"`, "")},
			[]string{"it reap"},
		},
	} {
		if got := verbsReported(t, c.play, c.tasks); !slices.Equal(got, c.want) {
			t.Errorf("%s: reported %q, want %q", c.name, got, c.want)
		}
	}
}

// An install inside a loop that names its own variable puts the farther include's item where
// {{ item }} is (review 10, N34, on the install side).
func TestDeployedCommandVerbUncheckedReadsAnInstallsItemByTheLoopThatNamesIt(t *testing.T) {
	install := "- name: Install each\n  ansible.builtin.copy:\n    src: \"{{ item }}\"\n    dest: \"/usr/local/bin/{{ item }}\"\n"
	for _, more := range []string{"", "  loop: [wrong]\n  loop_control:\n    loop_var: own\n"} {
		sources := []yamlSource{
			{rel: "playbooks/play-a.yml", data: []byte("- hosts: localhost\n" + includes("[given]", ""))},
			{rel: "playbooks/play-d.yml", data: []byte("- hosts: localhost\n  tasks:\n" +
				"    - ansible.builtin.command: /usr/local/bin/given --new\n    - ansible.builtin.command: /usr/local/bin/wrong --new\n")},
			{rel: "tasks/inc.yml", data: []byte(install + more)},
		}
		got := deployedCommandVerbUnchecked(fstest.MapFS{}, sources)
		if len(got) != 1 || !strings.HasPrefix(got[0], "playbooks/play-d.yml:3: ") || !strings.Contains(got[0], "this task runs given --new,") {
			t.Errorf("own loop %q: got %q", more, got)
		}
	}
}

// A verb the repository's text gives through a template (a conditional's branches, a string
// literal, a name the run's variables hold, a loop item that is one of these) is that verb; only
// what the play works out when it runs is a value (review 10, N35).
func TestDeployedCommandVerbUncheckedReadsAVerbATemplateWrites(t *testing.T) {
	loop := func(items string) string { return "  loop: " + items + "\n" }
	for _, c := range []struct {
		name, vars, task string
		want             []string
	}{
		{"a conditional's first branch", "", calls(`"{{ 'reap' if go | bool else 'scan' }}"`, ""), []string{"it reap"}},
		{"a conditional's second branch", "", calls(`"{{ 'scan' if go | bool else 'reap' }}"`, ""), []string{"it reap"}},
		{"a conditional's branches, both checked", "", calls(`"{{ 'scan' if go | bool else 'scan' }}"`, ""), nil},
		{"a conditional in a conditional", "", calls(`"{{ 'scan' if a else ('scan' if b == 'x' else 'reap') }}"`, ""), []string{"it reap"}},
		{"a string literal", "", calls(`"{{ 'reap' }}"`, ""), []string{"it reap"}},
		{"string literals joined with ~", "", calls(`"{{ 're' ~ 'ap' }}"`, ""), []string{"it reap"}},
		{"a flag a conditional picks", "", calls(`scan, "{{ '--yes' if go else '--no' }}"`, ""), []string{"it scan"}},
		{"a command line's conditional", "", "- name: Call it\n  ansible.builtin.command: /usr/local/bin/it {{ 'reap' if go | bool else 'scan' }} x\n", []string{"it reap"}},
		{"a command line's string literal", "", "- name: Call it\n  ansible.builtin.command: /usr/local/bin/it {{ 'reap' }}\n", []string{"it reap"}},
		{"a variable holding a conditional", "verb: \"{{ 'reap' if go else 'scan' }}\"", calls(`"{{ verb }}"`, ""), []string{"it reap"}},
		{"a conditional's branch that is a variable", "verb: reap", calls(`"{{ verb if go else 'scan' }}"`, ""), []string{"it reap"}},
		{"a list item naming a variable", "verb: reap", calls(`"{{ item }}"`, loop(`["{{ verb }}"]`)), []string{"it reap"}},
		{"a list item naming a variable, checked", "verb: scan", calls(`"{{ item }}"`, loop(`["{{ verb }}"]`)), nil},
		{"a mapping item's key naming a variable", "verb: reap", calls(`"{{ item.verb }}"`, loop(`[{verb: "{{ verb }}"}]`)), []string{"it reap"}},
		{"a list item that is a conditional", "", calls(`"{{ item }}"`, loop(`["{{ 'reap' if go else 'scan' }}"]`)), []string{"it reap"}},
		{"a Jinja list's element that is a variable", "verb: reap", calls(`"{{ item }}"`, loop(`"{{ [verb] }}"`)), []string{"it reap"}},
		{"a Jinja list's element that is a conditional", "", calls(`"{{ item }}"`, loop(`"{{ ['reap' if go in ['x'] else 'scan'] }}"`)), []string{"it reap"}},
		{"a Jinja list joined to a list variable", "more: [reap]", calls(`"{{ item }}"`, loop(`"{{ ['scan'] + more }}"`)), []string{"it reap"}},
		{"a literal dict's value that is a variable", "verb: reap", calls(`"{{ item.value }}"`, loop(`"{{ {'a': verb} | dict2items }}"`)), []string{"it reap"}},
		{"an argv template's element that is a variable", "verb: reap", "- name: Call it\n  ansible.builtin.command:\n    argv: \"{{ ['/usr/local/bin/it', verb] }}\"\n", []string{"it reap"}},
		{"an argv template's element that is a conditional", "", "- name: Call it\n  ansible.builtin.command:\n    argv: \"{{ ['/usr/local/bin/it', 'reap' if go else 'scan'] }}\"\n", []string{"it reap"}},
		{"an argv template's first argument from a list variable", "args: [reap]", "- name: Call it\n  ansible.builtin.command:\n    argv: \"{{ ['/usr/local/bin/it'] + args }}\"\n", []string{"it reap"}},
		{"a filter's default stays a value", "", calls(`"{{ verb | default('reap') }}"`, ""), nil},
		{"a filtered conditional stays a value", "", calls(`"{{ ('reap' if go else 'scan') | upper }}"`, ""), nil},
		{"a branch no file sets stays a value", "", calls(`"{{ verb if go else 'scan' }}"`, ""), nil},
		{"a conditional with no else stays checked by its branch", "", calls(`"{{ 'scan' if go }}"`, ""), nil},
	} {
		play := "  tasks:\n    - ansible.builtin.import_tasks: tasks/inc.yml\n"
		if c.vars != "" {
			play = "  vars:\n    " + c.vars + "\n" + play
		}
		if got := verbsReported(t, play, map[string]string{"tasks/inc.yml": checksScan + c.task}); !slices.Equal(got, c.want) {
			t.Errorf("%s: reported %q, want %q", c.name, got, c.want)
		}
	}
}

// A looped assert's items are read as a call's are, so the same list checks what it calls
// (review 10, N35).
func TestDeployedCommandVerbUncheckedChecksAnItemATemplateWrites(t *testing.T) {
	assert := func(loop string) string {
		return "- name: Assert each\n  ansible.builtin.assert:\n    that: item in it_help.stdout\n" +
			"    fail_msg: run playbooks/play-b.yml first\n  loop: " + loop + "\n"
	}
	play := "  vars:\n    verb: reap\n  tasks:\n    - ansible.builtin.import_tasks: tasks/inc.yml\n"
	for _, loop := range []string{`["{{ verb }}"]`, `"{{ [verb] }}"`, `["{{ 'reap' if go else 'scan' }}"]`} {
		got := verbsReported(t, play, map[string]string{"tasks/inc.yml": checksScan + assert(loop) + calls(`"{{ item }}"`, "  loop: "+loop+"\n")})
		if len(got) != 0 {
			t.Errorf("loop %s, checked by itself: reported %q", loop, got)
		}
	}
}

// A fileglob class reads as Python's fnmatch reads it: a range that runs backwards holds
// nothing, a class left with no member matches no name, and its negation any one (review 10,
// N36).
func TestGlobDirReadsAClassAsPythonsFnmatch(t *testing.T) {
	fsys := fstest.MapFS{}
	for _, name := range []string{"a-tool", "b-tool", "c-tool", "-tool", "z-tool"} {
		fsys["d/"+name] = &fstest.MapFile{Data: []byte("x")}
	}
	for _, c := range []struct {
		pattern string
		want    []string
	}{
		{"[z-a]*", nil},
		{"[!z-a]*", []string{"-tool", "a-tool", "b-tool", "c-tool", "z-tool"}},
		{"[z-ab]*", []string{"b-tool"}},
		{"[a-b]*", []string{"a-tool", "b-tool"}},
		{"[!a-b]*", []string{"-tool", "c-tool", "z-tool"}},
		{"[a-]*", []string{"-tool", "a-tool"}},
		{"[-a]*", []string{"-tool", "a-tool"}},
		{"[a-b-c]*", []string{"-tool", "a-tool", "b-tool", "c-tool"}},
	} {
		nodes, err := globDir(fsys, "d", c.pattern)
		if err != nil {
			t.Errorf("%q: %v", c.pattern, err)
			continue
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

// A task that runs no installed command is no finding for its fileglob's pattern (review 10,
// N36).
func TestDeployedCommandVerbUncheckedReportsNoClassPythonReads(t *testing.T) {
	sources := []yamlSource{{rel: "playbooks/play-a.yml", data: []byte("- hosts: localhost\n  tasks:\n" +
		"    - name: Print each\n      ansible.builtin.command: /usr/bin/printf {{ item }}\n" +
		"      with_fileglob: \"{{ root_dir }}/files/conf/[z-a]*\"\n      changed_when: false\n")}}
	fsys := fstest.MapFS{"files/conf/a.conf": &fstest.MapFile{Data: []byte("x")}}
	if got := deployedCommandVerbUnchecked(fsys, sources); len(got) != 0 {
		t.Fatalf("got %q", got)
	}
}
