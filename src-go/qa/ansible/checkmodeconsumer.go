package ansible

import (
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The read-of-skipped-write-in-check-mode rule (CLAUDE/QA.md, "read-of-skipped-write-in-check-mode").
// A write skipped under ansible-playbook --check with when: not ansible_check_mode leaves its
// file unmade, so a later copy or unarchive with remote_src that reads that file on the host
// finds it missing and fails the dry run unless it is skipped too.
//
// The rule reports a copy or unarchive with remote_src whose src is the dest of an earlier
// dest-writing task of the same list that is skipped under --check, or a path below it, when
// the reader has no when naming ansible_check_mode and no check_mode: false. Paths are
// compared as written (see normalPath), so the rule is a lower bound.
//
// The same hazard has a second shape: a package repository. A task that adds one (see
// repoWriter) is only simulated under --check, so a later package install of the same list
// (see packageReader) asks dnf for a package of a repository that is not there and the dry run
// fails ("No package ... available"). Which repository a package comes from cannot be read
// from the play, so every install after a repository task is paired with it; one whose
// package comes from elsewhere is guarded at no cost, because on a host that already has the
// repository the repository task reports ok and the guard skips nothing. Such an install is
// reported unless a when of its own, or of a block or play around it, is the plain
// `not ansible_check_mode` or names ansible_check_mode together with the repository task's
// register (guardsWriteInto), and it has no check_mode: false.

// ruleReadOfSkippedWrite is the rule ID, printed with every finding and the anchor of its section.
const ruleReadOfSkippedWrite = "read-of-skipped-write-in-check-mode"

// repoDir is where dnf reads its repository files.
const repoDir = "/etc/yum.repos.d/"

// repoCommand is a command line that adds a repository: dnf config-manager addrepo, dnf copr enable.
var repoCommand = regexp.MustCompile(`config-manager\s+addrepo|copr\s+enable`)

// releasePackage is a release package named by its file or URL, which adds its vendor's repository.
var releasePackage = regexp.MustCompile(`-release\b.*\.rpm$`)

// readOfSkippedWrite returns the rule's findings of one YAML file, "<rel>:<line>: <rule>: <why>",
// in document order. A file the YAML library cannot parse is a finding.
func readOfSkippedWrite(rel string, data []byte) []string {
	return eachTaskList(rel, data, readsOfSkippedWrites)
}

// readsOfSkippedWrites is the findings of one task list, tasks in run order.
func readsOfSkippedWrites(rel string, tasks []uxTask) []string {
	var skipped, repos []madeDir
	var findings []string
	for _, t := range tasks {
		if repo, ok := repoWriter(t); ok {
			repos = append(repos, repo)
			continue
		}
		if f := unguardedRepoRead(rel, t, repos); f != "" {
			findings = append(findings, f)
		}
		if destWriters[t.module] && !runsInCheckMode(t) && guardedInCheckMode(t) {
			if dest := normalPath(argText(t, "dest")); dest != "" {
				skipped = append(skipped, madeDir{path: dest, line: t.line()})
			}
		}
		if !hostReader(t) || runsInCheckMode(t) || guardedInCheckMode(t) {
			continue
		}
		src := normalPath(argText(t, "src"))
		for _, w := range skipped {
			if src == w.path || strings.HasPrefix(src, w.path+"/") {
				findings = append(findings, rel+":"+t.line()+": "+ruleReadOfSkippedWrite+": this "+t.module+
					" reads on the host a file the task at line "+w.line+" writes, and that task is skipped "+
					"under ansible-playbook --check, so the dry run finds the file missing; skip this task "+
					"under --check too, with when: not ansible_check_mode")
				break
			}
		}
	}
	return findings
}

// unguardedRepoRead is the finding of a package install after a repository task it is not
// guarded against, naming the first such task, or "".
func unguardedRepoRead(rel string, t uxTask, repos []madeDir) string {
	if !packageReader(t) || runsInCheckMode(t) {
		return ""
	}
	for _, repo := range repos {
		if !guardsWriteInto(t, repo) {
			return rel + ":" + t.line() + ": " + ruleReadOfSkippedWrite + ": this " + t.module +
				" installs packages after the task at line " + repo.line + " adds a package repository, " +
				"which ansible-playbook --check only simulates, so the dry run cannot find a package " +
				"from it; give that task a register and skip this install only where the repository " +
				"would be added, with when: not (ansible_check_mode and <register> is changed)"
		}
	}
	return ""
}

// hostReader is whether the task is a copy or unarchive that reads its src on the host.
func hostReader(t uxTask) bool {
	if t.module != "copy" && t.module != "unarchive" {
		return false
	}
	switch strings.ToLower(argText(t, "remote_src")) {
	case "true", "yes":
		return true
	}
	return false
}

// repoWriter is the repository task's line and register, when the task adds a package
// repository that a dry run only simulates: a yum_repository or copr task not removing it, a
// release package installed by its file or URL, a file written into /etc/yum.repos.d, or a
// command that runs dnf config-manager addrepo or dnf copr enable, or that creates a file
// there. A task with check_mode: false runs for real and is not one.
func repoWriter(t uxTask) (madeDir, bool) {
	if runsInCheckMode(t) {
		return madeDir{}, false
	}
	repo := madeDir{line: t.line(), register: argRegister(t)}
	switch {
	case t.module == "yum_repository" || t.module == "copr":
		return repo, !takesAway(t)
	case packageModules[t.module]:
		if takesAway(t) {
			return madeDir{}, false
		}
		for _, name := range writtenPackageNames(t) {
			if releasePackage.MatchString(name) {
				return repo, true
			}
		}
	case destWriters[t.module]:
		return repo, strings.HasPrefix(argText(t, "dest"), repoDir)
	case unseenChangeModules[t.module]:
		return repo, strings.HasPrefix(createsPath(t), repoDir) || repoCommand.MatchString(scalarText(t.moduleValue()))
	}
	return madeDir{}, false
}

// createsPath is a command task's creates, given as a module argument or under args.
func createsPath(t uxTask) string {
	if creates := argText(t, "creates"); creates != "" {
		return creates
	}
	args := mappingValue(t.node, "args")
	if args == nil || args.Kind != yaml.MappingNode {
		return ""
	}
	return strings.TrimSpace(nodeText(mappingValue(args, "creates")))
}

// packageReader is whether a package task installs packages from the repositories: not a
// removal, not the upgrade of every package ("*", which finds what is there), and not an
// install of package files or URLs alone.
func packageReader(t uxTask) bool {
	if !packageModules[t.module] || takesAway(t) {
		return false
	}
	for _, name := range writtenPackageNames(t) {
		if name != "*" && !strings.HasSuffix(name, ".rpm") {
			return true
		}
	}
	return false
}

// takesAway is whether a task's state takes its thing away.
func takesAway(t uxTask) bool {
	switch argText(t, "state") {
	case "absent", "removed":
		return true
	}
	return false
}

// writtenPackageNames is a package task's names as written, templates and all: a list, or a
// comma-separated scalar.
func writtenPackageNames(t uxTask) []string {
	args := t.moduleValue()
	if args == nil || args.Kind != yaml.MappingNode {
		return nil
	}
	var names []string
	for _, key := range []string{"name", "pkg"} {
		for _, line := range strings.Split(nodeText(mappingValue(args, key)), "\n") {
			for _, name := range strings.Split(line, ",") {
				if name = strings.TrimSpace(name); name != "" {
					names = append(names, name)
				}
			}
		}
	}
	return names
}
