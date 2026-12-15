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
// The rule reports a copy task with remote_src true that copies a directory (a source ending in
// /, or any directory_mode, which only a tree copy applies) unless a later task of the same file
// is the fix: a file task on the copy's destination with recurse true and a mode, which gives
// every file and directory under it that mode on every release. A source naming a directory
// without the slash and without a directory_mode cannot be told from a file by reading the task.

// ruleRemoteDirCopy is the rule ID, printed with every finding and the anchor of its section.
const ruleRemoteDirCopy = "remote-dir-copy"

// remoteDirCopy returns the rule's findings of one YAML file, "<rel>:<line>: <rule>: <why>", in
// document order. A file the YAML library cannot parse is skipped: command-always-changed
// reports it.
func remoteDirCopy(rel string, data []byte) []string {
	var findings []string
	for _, doc := range parsedDocs(data) {
		for _, top := range doc.Content {
			tasks := runTasks(top)
			for i, t := range tasks {
				if copiesRemoteTree(t) && !modeSetUnder(tasks[i+1:], destOf(t)) {
					findings = append(findings, rel+":"+t.line()+": "+ruleRemoteDirCopy+": copies a directory on the "+
						"managed host, so no mode it gives sets the copied files: ansible-core 2.21 and later leave "+
						"each file at its source's mode (a source unpacked under umask 0077 is 0600), and earlier "+
						"releases give the files' mode to the directories too; follow it with a file task on its "+
						"destination with recurse: true and the mode")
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
	return strings.HasSuffix(scalarArg(args, "src"), "/") || argNode(args, "directory_mode") != nil
}

// destOf is a copy task's destination without its trailing slash.
func destOf(t uxTask) string {
	return strings.TrimSuffix(scalarArg(managedArgs(t), "dest"), "/")
}

// modeSetUnder is whether one of the later tasks gives every path under dest a mode: a file task
// on dest (by any of its path names) with recurse true and a mode other than preserve.
func modeSetUnder(later []uxTask, dest string) bool {
	return dest != "" && hasTask(later, func(u uxTask) bool {
		if u.module != "file" {
			return false
		}
		args := managedArgs(u)
		if recurse, plain := boolOf(argNode(args, "recurse")); !plain || !recurse {
			return false
		}
		if mode := scalarArg(args, "mode"); mode == "" || mode == "preserve" {
			return false
		}
		for _, key := range []string{"path", "dest", "name"} {
			if strings.TrimSuffix(scalarArg(args, key), "/") == dest {
				return true
			}
		}
		return false
	})
}

// hasTask is whether any task satisfies match.
func hasTask(tasks []uxTask, match func(uxTask) bool) bool {
	for _, t := range tasks {
		if match(t) {
			return true
		}
	}
	return false
}
