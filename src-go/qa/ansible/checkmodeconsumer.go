package ansible

import "strings"

// The read-of-skipped-write-in-check-mode rule (CLAUDE/QA.md, "read-of-skipped-write-in-check-mode").
// A write skipped under ansible-playbook --check with when: not ansible_check_mode leaves its
// file unmade, so a later copy or unarchive with remote_src that reads that file on the host
// finds it missing and fails the dry run unless it is skipped too.
//
// The rule reports a copy or unarchive with remote_src whose src is the dest of an earlier
// dest-writing task of the same list that is skipped under --check, or a path below it, when
// the reader has no when naming ansible_check_mode and no check_mode: false. Paths are
// compared as written (see normalPath), so the rule is a lower bound.

// ruleReadOfSkippedWrite is the rule ID, printed with every finding and the anchor of its section.
const ruleReadOfSkippedWrite = "read-of-skipped-write-in-check-mode"

// readOfSkippedWrite returns the rule's findings of one YAML file, "<rel>:<line>: <rule>: <why>",
// in document order. A file the YAML library cannot parse is a finding.
func readOfSkippedWrite(rel string, data []byte) []string {
	return eachTaskList(rel, data, readsOfSkippedWrites)
}

// readsOfSkippedWrites is the findings of one task list, tasks in run order.
func readsOfSkippedWrites(rel string, tasks []uxTask) []string {
	var skipped []madeDir
	var findings []string
	for _, t := range tasks {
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
