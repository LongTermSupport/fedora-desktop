package ansible

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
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
//
// The fix counts only when it leaves the hazard nowhere (issue #653). Its mode, worked out on a
// file at 0600 and a directory at 0700 (a source unpacked under umask 0077), lets others read
// the file and enter the directory. It runs on every run that runs the copy: each of its gates
// (a when, a loop, delegate_to, check_mode, run_once, a play's hosts), its own or inherited from
// a block or play, is one the copy has too; its tags, own and inherited, are exactly the copy's,
// since --tags and --skip-tags each skip a task whose tags differ; it is not in a rescue, which
// runs only when its block fails; and its failure stops the run (no ignore_errors or
// ignore_unreachable, its own or a block's, and no failed_when).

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
				if copiesRemoteTree(t) && !modeSetUnder(tasks[i+1:], t) {
					findings = append(findings, rel+":"+t.line()+": "+ruleRemoteDirCopy+": copies a directory on the "+
						"managed host, so no mode it gives sets the copied files: ansible-core 2.21 and later leave "+
						"each file at its source's mode (a source unpacked under umask 0077 is 0600), and earlier "+
						"releases give the files' mode to the directories too; follow it with a file task on its "+
						"destination with recurse: true and a mode that lets others read the files and enter the "+
						"directories, run on every run that runs the copy (no when, loop or tag of its own)")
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

// modeSetUnder is whether one of the later tasks repairs the copy's tree: a file task on its
// destination (by any of its path names) with recurse true and a mode that opens the tree to
// others, run on every run that runs the copy.
func modeSetUnder(later []uxTask, copyTask uxTask) bool {
	dest := destOf(copyTask)
	return dest != "" && hasTask(later, func(u uxTask) bool {
		if u.module != "file" {
			return false
		}
		args := managedArgs(u)
		if recurse, plain := boolOf(argNode(args, "recurse")); !plain || !recurse {
			return false
		}
		mode := argNode(args, "mode")
		if mode == nil || mode.Kind != yaml.ScalarNode || !modeOpensTree(mode.Value, mode.Tag) {
			return false
		}
		if !runsWith(u, copyTask) {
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

// gateKeys are the keywords that can stop a task, or run it elsewhere, on a run that runs
// another: a when, a loop (an empty one runs it no times), delegate_to, check_mode, run_once
// (the first host only), and a play's hosts.
var gateKeys = map[string]bool{
	"when": true, "loop": true, "delegate_to": true, "check_mode": true, "run_once": true, "hosts": true,
}

// runsWith is whether the repair runs on every run that runs the copy: not in a rescue the copy
// is not in, every gate of its own one the copy has too, and the same tags.
func runsWith(repair, copyTask uxTask) bool {
	if repair.inRescue && !copyTask.inRescue || hidesFailure(repair) {
		return false
	}
	copyGates := map[string]bool{}
	for _, g := range gatesOf(copyTask) {
		copyGates[g] = true
	}
	for _, g := range gatesOf(repair) {
		if !copyGates[g] {
			return false
		}
	}
	return slices.Equal(tagsOf(repair), tagsOf(copyTask))
}

// hidesFailure is whether a run can go on past the task failing: an ignore_errors or
// ignore_unreachable other than false, its own or a block's, or any failed_when, which decides
// failure instead of the module.
func hidesFailure(t uxTask) bool {
	if mappingValue(t.node, "failed_when") != nil {
		return true
	}
	for _, m := range append(append([]*yaml.Node{}, t.enclosing...), t.node) {
		for _, key := range []string{"ignore_errors", "ignore_unreachable"} {
			if v := mappingValue(m, key); v != nil && !isFalse(v) {
				return true
			}
		}
	}
	return false
}

// gatesOf is a task's gates, its own and those it inherits, each as "keyword: text"; a when
// list is one gate per item, and check_mode false is no gate.
func gatesOf(t uxTask) []string {
	var gates []string
	for _, m := range append(append([]*yaml.Node{}, t.enclosing...), t.node) {
		for i := 0; i+1 < len(m.Content); i += 2 {
			key, value := m.Content[i].Value, m.Content[i+1]
			if !gateKeys[key] && !strings.HasPrefix(key, "with_") {
				continue
			}
			if (key == "check_mode" || key == "run_once") && isFalse(value) {
				continue
			}
			for _, item := range itemsOf(value) {
				gates = append(gates, key+": "+strings.Join(strings.Fields(nodeText(item)), " "))
			}
		}
	}
	return gates
}

// tagsOf is the sorted set of a task's tags, its own and those it inherits.
func tagsOf(t uxTask) []string {
	return tagsIn(append(append([]*yaml.Node{}, t.enclosing...), t.node))
}

// tagsIn is the sorted set of the tags the mappings carry under their tags keys.
func tagsIn(mappings []*yaml.Node) []string {
	var tags []string
	for _, m := range mappings {
		for _, item := range itemsOf(mappingValue(m, "tags")) {
			for _, tag := range strings.Split(nodeText(item), ",") {
				if tag = strings.TrimSpace(tag); tag != "" && !slices.Contains(tags, tag) {
					tags = append(tags, tag)
				}
			}
		}
	}
	slices.Sort(tags)
	return tags
}

// itemsOf is a sequence's items, or the node itself; nothing for nil.
func itemsOf(v *yaml.Node) []*yaml.Node {
	switch {
	case v == nil:
		return nil
	case v.Kind == yaml.SequenceNode:
		return v.Content
	}
	return []*yaml.Node{v}
}

// Permission bits of the others class, and the bases a recursive mode is worked out on: a
// source unpacked under umask 0077.
const (
	permRead     = 4
	permExec     = 1
	baseFileMode = 0o600
	baseDirMode  = 0o700
)

// octalMode is a numeric mode written as a string, which Ansible reads as octal.
var octalMode = regexp.MustCompile(`^0?[0-7]{3,4}$`)

// modeOpensTree is whether a recursive mode lets others read every file and enter every
// directory under it. tag is the YAML node's tag: an unquoted 0755 is the integer 493.
func modeOpensTree(mode, tag string) bool {
	var file, dir uint64
	switch {
	case tag == "!!int":
		n, err := strconv.ParseUint(mode, 0, 32)
		if err != nil {
			return false
		}
		file, dir = n, n
	case octalMode.MatchString(mode):
		n, err := strconv.ParseUint(mode, 8, 32)
		if err != nil {
			return false
		}
		file, dir = n, n
	default:
		var okFile, okDir bool
		file, okFile = applySymbolic(mode, baseFileMode, false)
		dir, okDir = applySymbolic(mode, baseDirMode, true)
		if !okFile || !okDir {
			return false
		}
	}
	return file&permRead != 0 && dir&permRead != 0 && dir&permExec != 0
}

// symbolicClause is one clause of a symbolic mode: who, then one or more operations.
var symbolicClause = regexp.MustCompile(`^([ugoa]*)((?:[-+=](?:[rwxXst]*|[ugo]))+)$`)

// symbolicOp is one operation of a clause.
var symbolicOp = regexp.MustCompile(`([-+=])([ugo]|[rwxXst]*)`)

// classShift is each class's place in a mode.
var classShift = map[byte]uint{'u': 6, 'g': 3, 'o': 0}

// applySymbolic works a symbolic mode out on a file or directory of mode base, as Ansible does:
// no who is all three classes, and X is execute for a directory or a file some class may
// execute. Special bits are left out: they do not open a tree to others.
func applySymbolic(mode string, base uint64, isDir bool) (uint64, bool) {
	current := base
	for _, clause := range strings.Split(mode, ",") {
		m := symbolicClause.FindStringSubmatch(clause)
		if m == nil {
			return 0, false
		}
		who := m[1]
		if who == "" || strings.Contains(who, "a") {
			who = "ugo"
		}
		for _, op := range symbolicOp.FindAllStringSubmatch(m[2], -1) {
			current = applyOp(current, who, op[1], op[2], isDir)
		}
	}
	return current, true
}

// applyOp applies one operation (+, - or =) of a clause to the classes in who.
func applyOp(current uint64, who, op, perms string, isDir bool) uint64 {
	perm := permsOf(perms, current, isDir)
	if len(perms) == 1 {
		if shift, copied := classShift[perms[0]]; copied {
			perm = (current >> shift) & 7
		}
	}
	for i := range len(who) {
		shift := classShift[who[i]]
		switch op {
		case "+":
			current |= perm << shift
		case "-":
			current &^= perm << shift
		default:
			current = current&^(7<<shift) | perm<<shift
		}
	}
	return current
}

// permsOf is the rwx bits a symbolic permission list grants.
func permsOf(perms string, current uint64, isDir bool) uint64 {
	var bits uint64
	for i := range len(perms) {
		switch perms[i] {
		case 'r':
			bits |= permRead
		case 'w':
			bits |= 2
		case 'x':
			bits |= permExec
		case 'X':
			if isDir || current&0o111 != 0 {
				bits |= permExec
			}
		}
	}
	return bits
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
