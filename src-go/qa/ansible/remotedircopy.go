package ansible

import (
	"strings"
)

// The remote-dir-copy rule (CLAUDE/QA.md, "remote-dir-copy"). A copy with remote_src copies a
// directory tree on the managed host, and no release of ansible-core lets the task's mode set
// the copied files. Before 2.21 the mode is applied to the directories as well as the files, so
// a mode without the owner execute bit leaves every directory untraversable (issue 619: the
// claude-yolo build context's plugin directories ended 0644). From 2.21 the files are copied
// with their source's modes and the mode reaches only the destination directory, so a source
// unpacked under umask 0077 stays 0600 (the build context's supervisor plugin ended root 0600,
// rootless podman could not read it, and the image build failed). The hosts' self-update cycle
// runs both kinds of release.
//
// The rule reports a copy task with remote_src true that copies a directory: a source ending in
// /, or a directory_mode given with a literal source. Whatever its mode, the copied files'
// modes are not the task's.
// The fix is a find of the source's files and a copy of each one with its own mode.

// ruleRemoteDirCopy is the rule ID, printed with every finding and the anchor of its section.
const ruleRemoteDirCopy = "remote-dir-copy"

// remoteDirCopy returns the rule's findings of one YAML file, "<rel>:<line>: <rule>: <why>", in
// document order. A file the YAML library cannot parse is skipped: command-always-changed
// reports it.
func remoteDirCopy(rel string, data []byte) []string {
	var findings []string
	for _, doc := range parsedDocs(data) {
		for _, top := range doc.Content {
			for _, t := range runTasks(top) {
				if copiesRemoteTree(t) {
					findings = append(findings, rel+":"+t.line()+": "+ruleRemoteDirCopy+": copies a directory on the "+
						"managed host, so no mode it gives sets the copied files: ansible-core 2.21 and later leave "+
						"each file at its source's mode (a source unpacked under umask 0077 is 0600), and earlier "+
						"releases give the files' mode to the directories too; find the source's files and copy each "+
						"one with its own mode")
				}
			}
		}
	}
	return findings
}

// copiesRemoteTree is whether the task is a remote_src copy of a directory.
func copiesRemoteTree(t uxTask) bool {
	if t.module != "copy" {
		return false
	}
	args := managedArgs(t)
	if remote, plain := boolOf(argNode(args, "remote_src")); !plain || !remote {
		return false
	}
	src := scalarArg(args, "src")
	if strings.HasSuffix(src, "/") {
		return true
	}
	// A directory_mode names a tree copy of a literal source. A templated source (a loop's item)
	// is the fix's one file, whose directory_mode sets the parent directories the copy creates.
	return argNode(args, "directory_mode") != nil && !strings.Contains(src, "{{")
}
