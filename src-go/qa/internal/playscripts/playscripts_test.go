package playscripts_test

import (
	"slices"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/playscripts"
)

const play = `- hosts: all
  tasks:
    - name: A shell block
      ansible.builtin.shell: |
        first {{ name }}
        second
    - name: A one-line command
      shell: one || two
    - name: A cmd under args form
      ansible.builtin.command:
        cmd: three
    - name: Generated bash
      ansible.builtin.copy:
        dest: "{{ home }}/.bashrc.d/x.bash"
        content: |
          four
    - name: A config file, not bash
      ansible.builtin.copy:
        dest: /etc/x.conf
        content: |
          five
    - name: A block in a bashrc
      ansible.builtin.blockinfile:
        path: "{{ home }}/.bashrc"
        block: |
          six
    - name: A script by shebang
      copy:
        dest: /usr/local/bin/tool
        content: "#!/bin/bash\nseven\n"
`

func TestEveryScriptAPlayRunsOrWritesIsGivenWithItsLines(t *testing.T) {
	t.Parallel()
	scripts, err := playscripts.Of([]byte(play))
	if err != nil {
		t.Fatal(err)
	}
	type first struct {
		line, next int
		text       string
	}
	var got []first
	for _, s := range scripts {
		got = append(got, first{s.LineOf(1), s.LineOf(2), s.Text})
	}
	// A literal block's lines are the file's own; every line of a scalar written on one source
	// line is that line.
	want := []first{
		{5, 6, "first {{ name }}\nsecond\n"},
		{8, 8, "one || two"},
		{11, 11, "three"},
		{16, 17, "four\n"},
		{26, 27, "six\n"},
		{30, 30, "#!/bin/bash\nseven\n"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got  %v\nwant %v", got, want)
	}
}

func TestAFileThatIsNoYAMLIsAnError(t *testing.T) {
	t.Parallel()
	if scripts, err := playscripts.Of([]byte("- a: [")); err == nil {
		t.Fatalf("got %v and no error", scripts)
	}
}

func TestAPlayIsKnownByItsPath(t *testing.T) {
	t.Parallel()
	for rel, want := range map[string]bool{
		"playbooks/a.yml": true, "tasks/a.yaml": true, "roles/r/tasks/a.yml": true,
		"roles/vendor/v/tasks/a.yml": false, "vars/a.yml": false, "playbooks/a.md": false,
	} {
		if got := playscripts.IsPlay(rel); got != want {
			t.Errorf("IsPlay(%q) = %t", rel, got)
		}
	}
}

func TestAShellTemplateIsKnownByNameOrShebang(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		rel, text string
		want      bool
	}{
		{"files/x.bash.j2", "", true},
		{"files/x.sh.j2", "", true},
		{"files/x.j2", "#!/usr/bin/env bash\ntrue\n", true},
		{"files/x.j2", "[section]\n", false},
		{"files/x.bash", "", false},
	} {
		if got := playscripts.IsShellTemplate(c.rel, []byte(c.text)); got != c.want {
			t.Errorf("IsShellTemplate(%q, %q) = %t", c.rel, c.text, got)
		}
	}
}
