package ansible

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// sudoersFixtureDir holds two small repository trees, flagged/ and clean/: the rule reads a
// play's sudoers source and the tasks that deploy its targets, so each case is a tree.
var sudoersFixtureDir = filepath.Join("..", "..", "..", "tests", "fixtures", "ansible-sudoers")

func expectedFindingLines(t *testing.T, path string) []int {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var want []int
	for i, line := range strings.Split(string(body), "\n") {
		if strings.HasSuffix(strings.TrimRight(line, " \r"), "# EXPECT-FINDING") {
			want = append(want, i+1)
		}
	}
	return want
}

func TestSudoersRuleProvesItselfAgainstTheFlaggedFixture(t *testing.T) {
	root := filepath.Join(sudoersFixtureDir, "flagged")
	want := expectedFindingLines(t, filepath.Join(root, "tasks", "main.yml"))
	if len(want) < 25 {
		t.Fatalf("the flagged fixture marks only %d findings; it lost cases", len(want))
	}
	findings, err := sudoersRule(os.DirFS(root), []string{"tasks"})
	if err != nil {
		t.Fatal(err)
	}
	if got := findingLines(t, "tasks/main.yml", findings); !slices.Equal(got, want) {
		t.Fatalf("finding lines\n got %v\nwant %v\n%s", got, want, strings.Join(findings, "\n"))
	}
}

func TestSudoersRuleIsSilentOnTheCleanFixture(t *testing.T) {
	findings, err := sudoersRule(os.DirFS(filepath.Join(sudoersFixtureDir, "clean")), []string{"tasks"})
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 0 {
		t.Fatalf("clean fixture reported:\n%s", strings.Join(findings, "\n"))
	}
}

// sudoersTree is a tree with one task list that installs the rule text, and a root-owned
// deploy of /usr/local/bin/tool, which every rule below names.
func sudoersTree(rule string) fstest.MapFS {
	return fstest.MapFS{
		"tasks/main.yml": {Data: []byte(`- ansible.builtin.copy:
    src: "{{ root_dir }}/files/tool"
    dest: /usr/local/bin/tool
    owner: root
    group: root
    mode: "0755"
- ansible.builtin.template:
    src: "{{ root_dir }}/files/rule.j2"
    dest: /etc/sudoers.d/rule
    owner: root
    group: root
    mode: "0440"
    validate: visudo -cf %s
  when: rule_sudoers | bool
- ansible.builtin.file:
    path: /etc/sudoers.d/rule
    state: absent
  when: not (rule_sudoers | bool)
`)},
		"files/rule.j2": {Data: []byte(rule)},
		"files/tool":    {Data: []byte("#!/bin/bash\n")},
	}
}

func TestSudoersRuleJudgesEverySpellingOfTheRuleText(t *testing.T) {
	cases := []struct {
		name, rule, want string
	}{
		{"pinned arguments", "{{ user_login }} ALL=(root) NOPASSWD: /usr/local/bin/tool run, /usr/local/bin/tool \"\"\n", ""},
		{"the user variable without spaces", "{{user_login}} ALL=(root) NOPASSWD: /usr/local/bin/tool \"\"\n", ""},
		{"no runas is root", "{{ user_login }} ALL= NOPASSWD: /usr/local/bin/tool \"\"\n", ""},
		{"a continuation joins the list", "{{ user_login }} ALL=(root) NOPASSWD: /usr/local/bin/tool \"\", \\\n    /usr/local/bin/tool\n", "admits any arguments"},
		{"SETENV after NOPASSWD", "{{ user_login }} ALL=(root) NOPASSWD:SETENV: /usr/local/bin/tool \"\"\n", "SETENV"},
		{"env_keep for the user", "Defaults:{{ user_login }} env_keep += \"PATH\"\n", "env_keep"},
		{"setenv for the command", "Defaults!/usr/local/bin/tool setenv\n", "setenv"},
		{"secure_path changed", "Defaults secure_path = /home/u/bin:/usr/bin\n", "secure_path"},
		{"env_reset off", "Defaults !env_reset\n", "env_reset"},
		{"an include", "@includedir /etc/sudoers.d/more\n", "include"},
		{"a user alias", "User_Alias ADMINS = a, b\n", "alias"},
		{"the user is ALL", "ALL ALL=(root) NOPASSWD: /usr/local/bin/tool \"\"\n", "names no fixed user"},
		{"the user is another variable", "{{ other_user }} ALL=(root) NOPASSWD: /usr/local/bin/tool \"\"\n", "names no fixed user"},
		{"runas a list with ALL", "{{ user_login }} ALL=(root, ALL) NOPASSWD: /usr/local/bin/tool \"\"\n", "runas"},
		{"a glob in the path", "{{ user_login }} ALL=(root) NOPASSWD: /usr/local/bin/to?l \"\"\n", "wildcard"},
		{"a relative path", "{{ user_login }} ALL=(root) NOPASSWD: tool \"\"\n", "absolute"},
		{"a regex anchored at one end", "{{ user_login }} ALL=(root) NOPASSWD: /usr/local/bin/tool ^run [a-z]*\n", "anchored"},
		{"a regex with a bare dot", "{{ user_login }} ALL=(root) NOPASSWD: /usr/local/bin/tool ^run [a-z]+.$\n", "any character"},
		{"an escaped dot is a dot", "{{ user_login }} ALL=(root) NOPASSWD: /usr/local/bin/tool ^run [a-z]+\\.conf$\n", ""},
		{"a dot in a bracket is a dot", "{{ user_login }} ALL=(root) NOPASSWD: /usr/local/bin/tool ^run [a-z.]+$\n", ""},
		{"sudoedit", "{{ user_login }} ALL=(root) NOPASSWD: sudoedit /etc/hosts\n", "sudoedit"},
		{"a full grant is not a scoped rule", "{{ user_login }} ALL=(ALL) NOPASSWD: ALL\n", ""},
		{"a comment is not read", "# {{ user_login }} ALL=(root) NOPASSWD: /usr/local/bin/tool\n", ""},
		{"Defaults that tighten", "Defaults!/usr/local/bin/tool !setenv, env_reset\n", ""},
	}
	for _, c := range cases {
		findings, err := sudoersRule(sudoersTree(c.rule), []string{"tasks"})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		joined := strings.Join(findings, "\n")
		switch {
		case c.want == "" && len(findings) != 0:
			t.Errorf("%s: want none, got\n%s", c.name, joined)
		case c.want != "" && (len(findings) != 1 || !strings.Contains(joined, c.want)):
			t.Errorf("%s: want one finding naming %q, got\n%s", c.name, c.want, joined)
		}
	}
}

func TestSudoersRuleNamesTheRuleLineAndTheFix(t *testing.T) {
	findings, err := sudoersRule(sudoersTree("# a comment\n{{ user_login }} ALL=(root) NOPASSWD: /usr/local/bin/tool\n"), []string{"tasks"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"tasks/main.yml:7: files/rule.j2 line 2: /usr/local/bin/tool admits any arguments; " +
		"pin each argument list the target accepts (\"\" for none, a literal, or an anchored ^...$ expression)"}
	if !slices.Equal(findings, want) {
		t.Fatalf("got %q", findings)
	}
}

func TestSudoersRuleIsReportedByTheGate(t *testing.T) {
	tree := sudoersTree("{{ user_login }} ALL=(root) NOPASSWD: /usr/local/bin/ghost \"\"\n")
	tree["playbooks/p.yml"] = &fstest.MapFile{Data: []byte("- hosts: all\n  tasks: []\n")}
	var f Findings
	if err := scanSudoers(tree, []string{"playbooks", "tasks"}, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Sudoers) != 1 || f.Errors() != 1 || !slices.Contains(f.Out, sudoersAdvice) ||
		!strings.Contains(f.Out[0], "  ERROR (sudoers-rule): tasks/main.yml:7: ") {
		t.Fatalf("%+v", f)
	}
}

// switchTree is a tree whose one rule is installed by install and removed by removal, both
// task lists in the same file; the rule and its target are otherwise clean.
func switchTree(install, removal string) fstest.MapFS {
	return fstest.MapFS{
		"tasks/main.yml": {Data: []byte(`- ansible.builtin.copy:
    src: "{{ root_dir }}/files/tool"
    dest: /usr/local/bin/tool
    owner: root
    group: root
    mode: "0755"
` + install + removal)},
		"files/rule.j2": {Data: []byte("{{ user_login }} ALL=(root) NOPASSWD: /usr/local/bin/tool \"\"\n")},
		"files/tool":    {Data: []byte("#!/bin/bash\n")},
	}
}

const ruleTask = `- ansible.builtin.template:
    src: "{{ root_dir }}/files/rule.j2"
    dest: /etc/sudoers.d/rule
    owner: root
    group: root
    mode: "0440"
    validate: visudo -cf %s
`

func TestSudoersRuleWantsASwitchAHostCanTurnOff(t *testing.T) {
	cases := []struct {
		name, install, removal, want string
	}{
		{"no switch", ruleTask, "", "no host variable can turn off"},
		{
			"a constant switch", ruleTask + "  when: true\n",
			"- ansible.builtin.file:\n    path: /etc/sudoers.d/rule\n    state: absent\n  when: not true\n", "no host variable can turn off",
		},
		{"a switch with no removal", ruleTask + "  when: rule_sudoers | bool\n", "", "no task in this file removes it"},
		{
			"a removal that is not negated", ruleTask + "  when: rule_sudoers | bool\n",
			"- ansible.builtin.file:\n    path: /etc/sudoers.d/rule\n    state: absent\n  when: rule_sudoers | bool\n", "no task in this file removes it",
		},
		{
			"a removal of something else", ruleTask + "  when: rule_sudoers | bool\n",
			"- ansible.builtin.file:\n    path: /etc/sudoers.d/other\n    state: absent\n  when: not (rule_sudoers | bool)\n", "no task in this file removes it",
		},
		{
			"a negated removal, spaced differently", ruleTask + "  when: rule_sudoers|bool\n",
			"- ansible.builtin.file:\n    path: /etc/sudoers.d/rule\n    state: absent\n  when: not ( rule_sudoers | bool )\n", "",
		},
		{
			"a removal through a loop", ruleTask + "  when: rule_on\n",
			"- ansible.builtin.file:\n    path: \"{{ item }}\"\n    state: absent\n  loop:\n    - /etc/sudoers.d/rule\n  when: not rule_on\n", "",
		},
		{
			"the switch on the enclosing block", "- when: rule_on\n  block:\n" + indent(ruleTask),
			"- ansible.builtin.file:\n    path: /etc/sudoers.d/rule\n    state: absent\n  when: not rule_on\n", "",
		},
		{
			"two conditions, removed under not both", ruleTask + "  when:\n    - a_on\n    - b_on\n",
			"- ansible.builtin.file:\n    path: /etc/sudoers.d/rule\n    state: absent\n  when: not ((a_on) and (b_on))\n", "",
		},
		{
			"a line edit whose state is the switch",
			"- ansible.builtin.lineinfile:\n    path: /etc/sudoers.d/rule\n    line: '{{ user_login }} ALL=(root) NOPASSWD: /usr/local/bin/tool \"\"'\n" +
				"    state: \"{{ 'present' if rule_on else 'absent' }}\"\n    validate: visudo -cf %s\n", "", "",
		},
		{"a rule that asks for the password needs no switch", strings.ReplaceAll(ruleTask, "rule.j2", "pw.j2"), "", ""},
	}
	for _, c := range cases {
		tree := switchTree(c.install, c.removal)
		tree["files/pw.j2"] = &fstest.MapFile{Data: []byte("{{ user_login }} ALL=(root) /usr/local/bin/tool \"\"\n# NOPASSWD in a comment is not read\n")}
		findings, err := sudoersRule(tree, []string{"tasks"})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		joined := strings.Join(findings, "\n")
		switch {
		case c.want == "" && len(findings) != 0:
			t.Errorf("%s: want none, got\n%s", c.name, joined)
		case c.want != "" && (len(findings) != 1 || !strings.Contains(joined, c.want)):
			t.Errorf("%s: want one finding naming %q, got\n%s", c.name, c.want, joined)
		}
	}
}

// goBuildTree installs the rule text and deploys /usr/local/bin/tool the way every Go command
// is: by importing tasks/build-go-command.yml with the install's owner and mode as vars.
func goBuildTree(vars string) fstest.MapFS {
	tree := sudoersTree("{{ user_login }} ALL=(root) NOPASSWD: /usr/local/bin/tool \"\"\n")
	tree["tasks/main.yml"] = &fstest.MapFile{Data: []byte(`- ansible.builtin.import_tasks: "{{ root_dir }}/tasks/build-go-command.yml"
  vars:
    go_command_name: tool
    go_command_dest: /usr/local/bin/tool
` + vars + `- ansible.builtin.template:
    src: "{{ root_dir }}/files/rule.j2"
    dest: /etc/sudoers.d/rule
    owner: root
    group: root
    mode: "0440"
    validate: visudo -cf %s
  when: rule_sudoers | bool
- ansible.builtin.file:
    path: /etc/sudoers.d/rule
    state: absent
  when: not (rule_sudoers | bool)
`)}
	return tree
}

func TestSudoersRuleSeesAGoCommandImportAsTheDeployOfItsDest(t *testing.T) {
	cases := []struct {
		name, vars, want string
	}{
		{"root and 0755", "    go_command_mode: \"0755\"\n    go_command_owner: root\n", ""},
		{"no owner is the login user", "    go_command_mode: \"0755\"\n", "not root"},
		{"another owner", "    go_command_mode: \"0755\"\n    go_command_owner: alice\n", "not root"},
		{"no mode", "    go_command_owner: root\n", "no mode"},
		{"group writable", "    go_command_mode: \"0775\"\n    go_command_owner: root\n", "group or others can write"},
	}
	for _, c := range cases {
		findings, err := sudoersRule(goBuildTree(c.vars), []string{"tasks"})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		joined := strings.Join(findings, "\n")
		switch {
		case c.want == "" && len(findings) != 0:
			t.Errorf("%s: want none, got\n%s", c.name, joined)
		case c.want != "" && (len(findings) != 1 || !strings.Contains(joined, c.want)):
			t.Errorf("%s: want one finding naming %q, got\n%s", c.name, c.want, joined)
		}
	}
}

func indent(s string) string {
	lines := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	for i, l := range lines {
		lines[i] = "    " + l
	}
	return strings.Join(lines, "\n") + "\n"
}
