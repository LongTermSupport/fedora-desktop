package ansible

import (
	"regexp"
	"strconv"
	"strings"
)

// The remote-dir-copy-numeric-mode rule (CLAUDE/QA.md, "remote-dir-copy-numeric-mode"). A copy
// with remote_src copies a directory tree on the managed host, and ansible-core before 2.21
// applies the task's mode to the directories as well as the files (directory_mode only reaches
// directories the copy creates). A numeric mode without the owner execute bit, such as 0644,
// then leaves every existing directory of the tree untraversable on each run (issue 619: the
// claude-yolo build context's plugin directories ended 0644 and the image build failed).
// Fedora 44 ships ansible-core 2.20, so the hosts' self-update cycle runs the affected releases.
//
// The rule reports a copy task with remote_src true that copies a directory (a source ending
// in / or a directory_mode given) with a literal numeric mode whose owner digit has no execute
// bit. A symbolic mode with X sets execute on directories only, and is the fix.

// ruleRemoteDirMode is the rule ID, printed with every finding and the anchor of its section.
const ruleRemoteDirMode = "remote-dir-copy-numeric-mode"

// numericMode is a literal octal mode of three or four digits, with an optional leading 0o.
var numericMode = regexp.MustCompile(`^(?:0o)?[0-7]{3,4}$`)

// remoteDirCopyNumericMode returns the rule's findings of one YAML file, "<rel>:<line>: <rule>:
// <why>", in document order. A file the YAML library cannot parse is skipped:
// command-always-changed reports it.
func remoteDirCopyNumericMode(rel string, data []byte) []string {
	var findings []string
	for _, doc := range parsedDocs(data) {
		for _, top := range doc.Content {
			for _, t := range runTasks(top) {
				if mode, hit := numericModeOnRemoteTree(t); hit {
					findings = append(findings, rel+":"+t.line()+": "+ruleRemoteDirMode+": copies a directory on the "+
						"managed host with mode "+strconv.Quote(mode)+", which has no owner execute bit; ansible-core "+
						"before 2.21 applies it to the directories too, so they cannot be entered; use a symbolic mode "+
						"such as \"u=rwX,go=rX\" (X: execute on directories only)")
				}
			}
		}
	}
	return findings
}

// numericModeOnRemoteTree is the task's mode, and whether the task is a remote_src copy of a
// directory given a numeric mode without the owner execute bit.
func numericModeOnRemoteTree(t uxTask) (string, bool) {
	if t.module != "copy" {
		return "", false
	}
	args := managedArgs(t)
	if remote, plain := boolOf(argNode(args, "remote_src")); !plain || !remote {
		return "", false
	}
	if !strings.HasSuffix(scalarArg(args, "src"), "/") && argNode(args, "directory_mode") == nil {
		return "", false
	}
	mode := strings.TrimSpace(scalarArg(args, "mode"))
	if !numericMode.MatchString(mode) {
		return "", false
	}
	digits := strings.TrimPrefix(mode, "0o")
	owner := digits[len(digits)-3] - '0'
	return mode, owner&1 == 0
}
