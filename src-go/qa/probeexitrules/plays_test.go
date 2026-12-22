package probeexitrules

import (
	"slices"
	"testing"
)

const play = `- hosts: all
  tasks:
    - name: A shell block
      ansible.builtin.shell: |
        set -e
        if ! pgrep -x {{ name }} >/dev/null; then
          echo gone
        fi
    - name: A one-line command
      shell: modinfo nvidia || echo NONE
    - name: A cmd under args form
      ansible.builtin.command:
        cmd: true
    - name: Generated bash
      ansible.builtin.copy:
        dest: "{{ home }}/.bashrc.d/x.bash"
        content: |
          f() {
            lpass status | grep -q x || echo "Not logged in"
          }
    - name: A config file, not bash
      ansible.builtin.copy:
        dest: /etc/x.conf
        content: |
          if ! pgrep x; then echo no; fi
    - name: A block in a bashrc
      ansible.builtin.blockinfile:
        path: "{{ home }}/.bashrc"
        block: |
          if ! ssh-add -l >/dev/null 2>&1; then
            echo "start an agent"
          fi
    - name: A script by shebang
      copy:
        dest: /usr/local/bin/tool
        content: "#!/bin/bash\nif ! pgrep x; then echo none; fi\n"
`

func TestEveryScriptAPlayRunsOrWritesAsBashIsJudgedAtItsLineInThePlay(t *testing.T) {
	found, err := playFindings("playbooks/p.yml", []byte(play))
	if err != nil {
		t.Fatal(err)
	}
	var got []int
	for _, f := range found {
		got = append(got, f.Line)
	}
	// A literal block maps each script line to its line in the play; a quoted or plain scalar
	// is one source line, so its findings are reported on the line it starts.
	want := []int{6, 10, 19, 30, 36}
	if !slices.Equal(got, want) {
		t.Fatalf("lines %v, want %v (%v)", got, want, found)
	}
}

func TestAPlayThatIsNotYAMLIsAnError(t *testing.T) {
	if _, err := playFindings("playbooks/p.yml", []byte("- a: [")); err == nil {
		t.Fatal("a broken play was judged")
	}
}

func TestAScriptThatIsNotBashIsAnError(t *testing.T) {
	if _, err := playFindings("playbooks/p.yml", []byte("- shell: \"if then (( fi\"\n")); err == nil {
		t.Fatal("an unparsable script was judged")
	}
}
