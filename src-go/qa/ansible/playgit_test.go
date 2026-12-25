package ansible

import (
	"strings"
	"testing"
	"testing/fstest"
)

func playGit(t *testing.T, tasks string) []string {
	t.Helper()
	return playGitDirectories(fstest.MapFS{}, []yamlSource{{rel: "p.yml", data: []byte("- hosts: localhost\n  tasks:\n" + tasks)}})
}

const (
	asksTop   = "    - ansible.builtin.command:\n        argv: [git, -C, '{{ d }}', rev-parse, --show-prefix]\n      register: top\n"
	answered  = "      register: top\n      failed_when: top.rc != 0 or top.stdout != ''\n"
	asksBelow = "    - ansible.builtin.command:\n        cmd: git -C /x/sub rev-parse --show-prefix\n" + answered
	asksFirst = asksTop + "      failed_when: top.rc != 0 or top.stdout != ''\n"
	readsLog  = "    - ansible.builtin.command:\n        argv: [git, -C, '{{ d }}', log]\n"
	hooksPath = "    - ansible.builtin.command:\n        cmd: git config core.hooksPath\n      args:\n        chdir: '{{ d }}'\n"
	gitClone  = "    - ansible.builtin.git:\n        repo: https://example.com/x.git\n        dest: /x\n"
	script    = "    - ansible.builtin.copy:\n        dest: /usr/local/bin/x\n        content: |\n"
	include   = "    - ansible.builtin.copy:\n        dest: /etc/profile.d/x.sh\n        content: |\n"
)

func TestPlayGitReportsADirectoryNoTaskChecked(t *testing.T) {
	for name, tasks := range map[string]string{
		"git module":        gitClone,
		"argv":              readsLog,
		"chdir":             hooksPath,
		"shell":             "    - ansible.builtin.shell: |\n        cd {{ d }}\n        git fetch\n",
		"git_config":        "    - community.general.git_config:\n        name: a.b\n        scope: local\n        repo: '{{ d }}'\n",
		"another directory": asksFirst + strings.ReplaceAll(readsLog, "{{ d }}", "{{ e }}"),
		"asked too late":    readsLog + asksFirst,
		"answer unused":     asksTop + readsLog,
		"written script":    script + "          #!/usr/bin/env bash\n          git -C \"$1\" log\n",
		"unreadable script": script + "          #!/bin/sh\n          if (\n",
		"include":           include + "          f() { git -C \"$1\" log; }\n",
		"cron job":          "    - ansible.builtin.cron:\n        name: x\n        job: cd /x && git fetch\n",
		"moved away":        asksFirst + "    - ansible.builtin.shell:\n        cmd: cd /x && git fetch\n        chdir: '{{ d }}'\n",
		"first of two":      asksFirst + "    - ansible.builtin.shell: git -C /x fetch; git -C '{{ d }}' log\n",
		"beside the check":  "    - ansible.builtin.shell: git -C '{{ d }}' rev-parse --show-prefix; git -C /x log\n" + answered,
		"in the check task": "    - ansible.builtin.shell: git -C '{{ d }}' push; git -C '{{ d }}' rev-parse --show-prefix\n" + answered,
		"check has a when":  asksFirst + "      when: a\n" + readsLog,
		"check in a play":   asksFirst + "- hosts: all\n  tasks:\n" + readsLog,
		"another made":      "    - ansible.builtin.shell: git clone u {{ e }}; git -C {{ d }} log\n",
		"empty ceiling":     gitClone + "      environment:\n        GIT_CEILING_DIRECTORIES: ''\n",
		"no value":          gitClone + "      environment:\n        GIT_CEILING_DIRECTORIES:\n",
		"empty, command":    readsLog + "      environment:\n        GIT_CEILING_DIRECTORIES: ''\n",
		"emptied in a block": "    - environment:\n        GIT_CEILING_DIRECTORIES: /\n      block:\n" +
			"        - ansible.builtin.git:\n            repo: https://example.com/x.git\n            dest: /x\n" +
			"          environment:\n            GIT_CEILING_DIRECTORIES: ''\n",
	} {
		if got := playGit(t, tasks); len(got) != 1 || !strings.Contains(got[0], rulePlayGitDirectory) {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestPlayGitLeavesACheckedDirectoryAlone(t *testing.T) {
	for name, tasks := range map[string]string{
		"ceiling":       gitClone + "      environment:\n        GIT_CEILING_DIRECTORIES: /\n",
		"argv":          asksFirst + readsLog,
		"chdir":         asksFirst + hooksPath,
		"git_config":    asksFirst + "    - community.general.git_config:\n        name: a.b\n        repo: '{{ d }}'\n",
		"global config": "    - community.general.git_config:\n        name: a.b\n        scope: global\n",
		"clone":         "    - ansible.builtin.command:\n        argv: [git, clone, 'https://example.com/x.git', /x]\n",
		"package":       "    - ansible.builtin.dnf:\n        name: git\n",
		"script":        script + "          #!/bin/bash\n          git clone \"$1\" \"$2\"\n          git -C \"$2\" log\n",
		"no script":     script + "          git log\n",
		"include":       include + "          git_here() { command git log \"$@\"; }\n",
		"same when":     asksFirst + "      when: a\n" + readsLog + "      when: a\n",
		"no when check": asksFirst + readsLog + "      when: a\n",
		"same expr":     "    - ansible.builtin.shell: git clone u {{ d }}; git -C {{ d | quote }} log\n",
		"below chdir":   asksBelow + "    - ansible.builtin.command:\n        cmd: git -C sub log\n        chdir: /x\n",
		"dnf command":   "    - ansible.builtin.command: dnf install -y git curl\n",
	} {
		if got := playGit(t, tasks); len(got) != 0 {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestPlayGitSaysWhyShellCannotBeJudged(t *testing.T) {
	missing := "    - ansible.builtin.copy:\n        dest: /etc/profile.d/x.sh\n        src: '{{ root_dir }}/files/x.sh'\n"
	for tasks, why := range map[string]string{
		missing:                      "files/x.sh cannot be read",
		include + "          if (\n": "must be followed by",
	} {
		if got := playGit(t, tasks); len(got) != 1 || !strings.Contains(got[0], "cannot judge it: ") || !strings.Contains(got[0], why) {
			t.Errorf("%q: %q", why, got)
		}
	}
}

func TestPlayGitReadsAnIncludeCopiedFromTheCheckout(t *testing.T) {
	tree := fstest.MapFS{"files/x.sh": {Data: []byte("true\nf() { git -C \"$1\" log; }\n")}}
	play := "- hosts: localhost\n  tasks:\n    - ansible.builtin.copy:\n        dest: /etc/profile.d/x.sh\n        src: '{{ root_dir }}/files/x.sh'\n"
	got := playGitDirectories(tree, []yamlSource{{rel: "p.yml", data: []byte(play)}})
	if len(got) != 1 || !strings.HasPrefix(got[0], "files/x.sh:2: ") {
		t.Errorf("%q", got)
	}
}

func TestPlayGitNamesTheLineInTheWrittenShell(t *testing.T) {
	got := playGit(t, include+"          true\n          f() { git -C \"$1\" log; }\n")
	if len(got) != 1 || !strings.HasPrefix(got[0], "p.yml:7: ") {
		t.Errorf("%q", got)
	}
}
