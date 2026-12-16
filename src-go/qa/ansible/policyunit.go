package ansible

import (
	_ "embed"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The policy-unit-by-side-effect rule (CLAUDE/QA.md, "policy-unit-by-side-effect"). A policy
// unit is one Fedora's vendor preset (90-default.preset) enables at install and whose start
// filters, opens or exposes the host's network, lets another machine act on the host, or sets a
// host-wide access, audit, memory, power or update policy (policyunits.tsv). Installing,
// starting or enabling one turns that policy on; done by a play whose purpose is something else,
// the host's policy changes without anyone deciding it. play-vpn installed firewalld for one
// openvpn rule and play-lxc-install-config started it for one zone bind, so a host that had no
// firewall came up behind firewalld's default zone (issue 641).
//
// A file owns a policy unit only where policyowners.tsv records it: a play's purpose cannot be
// read from its tasks, and a play's own claim proves nothing, so the record is one reviewed table
// whose every row cites a recorded owner decision. The rule reports, in a file that does not own
// the unit:
//   - a package task (any state but absent or removed) naming a package of policyunits.tsv, or
//     a comps group of policygroups.tsv (less the task's exclude),
//   - a systemd or service task (a handler too) that starts, restarts, reloads or enables a
//     policy unit (a state or enabled value that is a template counts as starting),
//   - a copy or template task writing a unit or drop-in whose Wants=, Requires=, BindsTo=,
//     Upholds=, OnFailure=, OnSuccess=, Unit= or Also= names a policy unit, from its content
//     or the repository file its src names;
//
// and, in a file that owns one, an owned unit whose enabled or masked state no unit task of the
// file sets. A literal name is judged, and one that reads the loop item, once per item of a
// literal loop list; any other template is not resolved.

// rulePolicyUnit is the rule ID, printed with every finding and the anchor of its section.
const rulePolicyUnit = "policy-unit-by-side-effect"

// policyUnitFix is the remedy every install or start finding ends with.
const policyUnitFix = "act only where it is already there (branch on a probe of it, or fail where the feature cannot " +
	"work without it); a play whose purpose is the policy is recorded as owning it in src-go/qa/ansible/policyowners.tsv, " +
	"a row citing a recorded owner decision, never an agent's judgement; with no such record, refer it to the owner"

//go:embed policyunits.tsv
var policyUnitsTSV string

//go:embed policyowners.tsv
var policyOwnersTSV string

// policyUnitPackages maps each package of policyunits.tsv to the policy units it brings, in
// the table's order.
var policyUnitPackages = mustTable(parsePolicyUnits(policyUnitsTSV))

// policyUnits is the policy units themselves.
var policyUnits = func() map[string]bool {
	units := map[string]bool{}
	for _, brought := range policyUnitPackages {
		for _, unit := range brought {
			units[unit] = true
		}
	}
	return units
}()

// policyOwners maps each file of policyowners.tsv to the policy units the owner recorded it as
// owning.
var policyOwners = mustTable(parsePolicyOwners(policyOwnersTSV, policyUnits))

//go:embed policygroups.tsv
var policyGroupsTSV string

// policyGroups maps each comps group or environment of policygroups.tsv (as a task names it,
// @group or @^environment) to its members there: packages of policyunits.tsv, or groups.
var policyGroups = mustTable(parsePolicyGroups(policyGroupsTSV, policyUnitPackages))

// unitStateModules set a unit's state and its enabled state.
var unitStateModules = map[string]bool{"systemd": true, "systemd_service": true, "service": true, "sysvinit": true}

// startingStates are the unit states that leave a stopped unit running: the systemd module
// starts a stopped unit for reloaded too.
var startingStates = map[string]bool{"started": true, "restarted": true, "reloaded": true}

// contentWriteModules write a whole file from content or src; a unit file they write can pull a
// policy unit in.
var contentWriteModules = map[string]bool{"copy": true, "template": true}

// unitDependencyKeys are the unit settings that start or enable the units they name: with the
// unit (Wants, Requires, BindsTo, Upholds), when it fails or succeeds (OnFailure, OnSuccess),
// when a timer or path unit fires (Unit), or when it is enabled (Also). Requisite= is not one:
// it fails the unit when the named one is not already active, and never starts it.
var unitDependencyKeys = []string{"Wants", "Requires", "BindsTo", "Upholds", "OnFailure", "OnSuccess", "Unit", "Also"}

// unitFileSuffixes are the file names of systemd units, with or without a template's .j2.
var unitFileSuffixes = []string{
	".service", ".socket", ".timer", ".path", ".target", ".mount", ".automount", ".swap", ".slice",
}

// unitLinkDirs are the directories whose links systemctl enable writes: a link in one pulls its
// unit in with the target or unit the directory belongs to.
var unitLinkDirs = []string{".wants/", ".requires/", ".upholds/"}

// mustTable is an embedded table; a malformed one is a defect of this package, which the table
// tests hold.
func mustTable(table map[string][]string, err error) map[string][]string {
	if err != nil {
		panic(err.Error())
	}
	return table
}

// parsePolicyUnits reads policyunits.tsv: "package<TAB>unit" rows, # comments and blank lines.
func parsePolicyUnits(text string) (map[string][]string, error) {
	table := map[string][]string{}
	err := tableRows(text, 2, func(fields []string) error {
		if slices.Contains(table[fields[0]], fields[1]) {
			return fmt.Errorf("repeats the row %s %s", fields[0], fields[1])
		}
		table[fields[0]] = append(table[fields[0]], fields[1])
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("policyunits.tsv: %w", err)
	}
	return table, nil
}

// parsePolicyOwners reads policyowners.tsv: "file<TAB>unit<TAB>the owner's decision" rows, each
// unit one of units.
func parsePolicyOwners(text string, units map[string]bool) (map[string][]string, error) {
	table := map[string][]string{}
	err := tableRows(text, 3, func(fields []string) error {
		switch {
		case !units[fields[1]]:
			return fmt.Errorf("%s is not a policy unit of policyunits.tsv", fields[1])
		case slices.Contains(table[fields[0]], fields[1]):
			return fmt.Errorf("repeats the row %s %s", fields[0], fields[1])
		}
		table[fields[0]] = append(table[fields[0]], fields[1])
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("policyowners.tsv: %w", err)
	}
	return table, nil
}

// parsePolicyGroups reads policygroups.tsv: "group<TAB>member" rows, each group named @group or
// @^environment and each member a package of packages or a group of the table itself.
func parsePolicyGroups(text string, packages map[string][]string) (map[string][]string, error) {
	table := map[string][]string{}
	err := tableRows(text, 2, func(fields []string) error {
		switch {
		case !strings.HasPrefix(fields[0], "@"):
			return fmt.Errorf("names %s, which is not a @group", fields[0])
		case slices.Contains(table[fields[0]], fields[1]):
			return fmt.Errorf("repeats the row %s %s", fields[0], fields[1])
		}
		table[fields[0]] = append(table[fields[0]], fields[1])
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("policygroups.tsv: %w", err)
	}
	for group, members := range table {
		for _, member := range members {
			if packages[member] == nil && table[member] == nil {
				return nil, fmt.Errorf("policygroups.tsv: %s has the member %s, which is neither a package of "+
					"policyunits.tsv nor a group of this table", group, member)
			}
		}
	}
	return table, nil
}

// tableRows hands each row of a tab-separated table to row, after checking it has width
// non-empty fields; # comments and blank lines are skipped.
func tableRows(text string, width int, row func([]string) error) error {
	for i, line := range strings.Split(text, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != width || slices.Contains(fields, "") {
			return fmt.Errorf("line %d is not %d tab-separated fields: %q", i+1, width, line)
		}
		if err := row(fields); err != nil {
			return fmt.Errorf("line %d %w", i+1, err)
		}
	}
	return nil
}

// policyUnitBySideEffect returns the rule's findings of one YAML file, "<rel>:<line>: <rule>:
// <why>", in line order, judged against the owners the owner recorded for rel. A file the YAML
// library cannot parse is skipped: command-always-changed reports it.
func policyUnitBySideEffect(rel string, data []byte, fsys fs.FS) []string {
	return policyUnitFindings(rel, data, policyOwners[rel], fsys)
}

// policyUnitFindings is the rule over one file whose owned policy units are owns; fsys is the
// repository, from which a unit file a task copies by src is read.
func policyUnitFindings(rel string, data []byte, owns []string, fsys fs.FS) []string {
	docs := parsedDocs(data)
	if docs == nil {
		return nil
	}
	var tasks []uxTask
	for _, doc := range docs {
		for _, top := range doc.Content {
			tasks = append(tasks, policyTasks(top)...)
		}
	}
	owned := map[string]bool{}
	for _, unit := range owns {
		owned[unit] = true
	}
	type finding struct {
		line int
		text string
	}
	var found []finding
	decided := map[string]bool{}
	for _, t := range tasks {
		if why := sideEffect(t, owned, decided, fsys); why != "" {
			found = append(found, finding{t.moduleKey.Line, why + ", in a file not recorded as owning it; " + policyUnitFix})
		}
	}
	for _, unit := range owns {
		if !decided[unit] {
			found = append(found, finding{1, "this file is recorded as owning the policy unit " + unit +
				" (src-go/qa/ansible/policyowners.tsv), but no systemd or service task of it sets its enabled or masked " +
				"state; the file that owns a policy unit decides its boot state"})
		}
	}
	slices.SortStableFunc(found, func(a, b finding) int { return a.line - b.line })
	findings := make([]string, 0, len(found))
	for _, f := range found {
		findings = append(findings, fmt.Sprintf("%s:%d: %s: %s", rel, f.line, rulePolicyUnit, f.text))
	}
	return findings
}

// policyTasks is every task of a document's top-level list: each play's pre_tasks, tasks,
// post_tasks and handlers, and a task file's own tasks.
func policyTasks(top *yaml.Node) []uxTask {
	if top.Kind != yaml.SequenceNode {
		return nil
	}
	var tasks []uxTask
	for _, item := range top.Content {
		switch {
		case item.Kind != yaml.MappingNode || mappingValue(item, "import_playbook") != nil:
		case mappingValue(item, "hosts") == nil:
			flatten(&yaml.Node{Kind: yaml.SequenceNode, Content: []*yaml.Node{item}}, false, &tasks)
		default:
			for _, key := range []string{keyPreTasks, tasksKey, keyPostTasks, "handlers"} {
				flattenUnder(mappingValue(item, key), item, false, &tasks)
			}
		}
	}
	return tasks
}

// sideEffect is why one task turns on a policy unit the file does not own, or "". It records
// in decided each unit whose enabled or masked state the task sets.
func sideEffect(t uxTask, owned, decided map[string]bool, fsys fs.FS) string {
	args := managedArgs(t)
	if contentWriteModules[t.module] || t.module == "file" || unitStateModules[t.module] {
		items, literal := loopItems(t.node)
		if !literal {
			items = []*yaml.Node{nil}
		}
		first := ""
		for _, item := range items {
			// Every item is judged, so each one's boot decision is recorded in decided.
			if why := unitSideEffect(t.module, argsWithItem(args, item), owned, decided, fsys); first == "" {
				first = why
			}
		}
		return first
	}
	if !packageModules[t.module] {
		return ""
	}
	if state := scalarArg(args, "state"); state == "absent" || state == "removed" {
		return ""
	}
	for _, pkg := range packageNames(t) {
		for _, unit := range policyUnitPackages[pkg] {
			if !owned[unit] {
				return "installs " + pkg + ", which brings the policy unit " + unit + " that Fedora's preset enables"
			}
		}
	}
	return ""
}

// unitSideEffect is sideEffect for a unit, link or unit-file task, with its arguments for one
// loop item.
func unitSideEffect(module string, args []*yaml.Node, owned, decided map[string]bool, fsys fs.FS) string {
	switch {
	case contentWriteModules[module]:
		return unitFileDependency(args, owned, fsys)
	case module == "file":
		return unitEnableLink(args, owned)
	}
	unit, starts := unitTask(args, decided)
	if policyUnits[unit] && starts && !owned[unit] {
		return "starts or enables the policy unit " + unit
	}
	return ""
}

// argsWithItem is a task's argument mappings with a loop item's values in place of the
// references to it in their scalar values (sequence items too); a nil item leaves them as they
// are.
func argsWithItem(args []*yaml.Node, item *yaml.Node) []*yaml.Node {
	if item == nil {
		return args
	}
	out := make([]*yaml.Node, 0, len(args))
	for _, holder := range args {
		out = append(out, nodeWithItem(holder, item))
	}
	return out
}

// nodeWithItem is a copy of a node whose scalars have a loop item's values in place of the
// references to it.
func nodeWithItem(node, item *yaml.Node) *yaml.Node {
	copied := *node
	if node.Kind == yaml.ScalarNode {
		copied.Value = withItem(node.Value, item)
		return &copied
	}
	copied.Content = make([]*yaml.Node, 0, len(node.Content))
	for _, child := range node.Content {
		copied.Content = append(copied.Content, nodeWithItem(child, item))
	}
	return &copied
}

// unitTask is the unit a systemd or service task names and whether the task starts or enables
// it (an enabled value that is a template counts as enabling). It records the unit in decided
// when the task sets its enabled or masked state.
func unitTask(args []*yaml.Node, decided map[string]bool) (string, bool) {
	unit := unitName(firstArg(args, "name", "unit", "service"))
	state := scalarArg(args, "state")
	starts := startingStates[state] || strings.Contains(state, "{{")
	for _, holder := range args {
		if v := mappingValue(holder, "enabled"); v != nil {
			decided[unit] = true
			value, literal := boolOf(v)
			starts = starts || value || !literal
		}
		if mappingValue(holder, "masked") != nil {
			decided[unit] = true
		}
	}
	return unit, starts
}

// unitName is a unit's name without its .service or .socket suffix.
func unitName(name string) string {
	return strings.TrimSuffix(strings.TrimSuffix(name, ".service"), ".socket")
}

// packageNames is each package a package task names: its name's list items or comma-separated
// words, once per loop item where a word is the item; none where a template is not resolved. A
// comps group or environment of policygroups.tsv stands for its members there, less those the
// task's exclude names.
func packageNames(t uxTask) []string {
	args := managedArgs(t)
	text := firstArg(args, "name", "pkg")
	items, literal := loopItems(t.node)
	if text == "" || !literal {
		return nil
	}
	excluded := map[string]bool{}
	for _, word := range packageWords(argWords(args, "exclude")) {
		excluded[word] = true
	}
	var out []string
	for _, item := range items {
		for _, word := range packageWords(withItem(text, item)) {
			out = append(out, groupMembers(word, excluded, map[string]bool{})...)
		}
	}
	return out
}

// firstArg is the text of the first of a task's argument keys (a name and its aliases) that it
// gives, or "".
func firstArg(args []*yaml.Node, keys ...string) string {
	for _, key := range keys {
		if text := argWords(args, key); text != "" {
			return text
		}
	}
	return ""
}

// unitFileDependency is why a copy or template task writes a unit that starts a policy unit the
// file does not own, or "": a setting of unitDependencyKeys naming it, spaced or not around its
// =, in the task's content or in the repository file its src names under {{ root_dir }}/. A unit file
// src that cannot be read is reported, since it cannot be judged.
func unitFileDependency(args []*yaml.Node, owned map[string]bool, fsys fs.FS) string {
	text := argWords(args, "content")
	src := argWords(args, "src")
	if path, inRepo := strings.CutPrefix(src, "{{ root_dir }}/"); text == "" && inRepo && isUnitFile(path) {
		body, err := fs.ReadFile(fsys, path)
		if err != nil {
			return "copies the unit file " + path + ", which could not be read to judge it (" + err.Error() + ")"
		}
		text = string(body)
	}
	for _, line := range strings.Split(text, "\n") {
		key, value, setting := strings.Cut(strings.TrimSpace(line), "=")
		key = strings.TrimSpace(key)
		if !setting || !slices.Contains(unitDependencyKeys, key) {
			continue
		}
		for _, name := range strings.Fields(value) {
			if unit := unitName(name); policyUnits[unit] && !owned[unit] {
				return "writes a unit with " + key + "=" + name + ", which starts or enables the policy unit " + unit +
					" with that unit, whatever its own boot state"
			}
		}
	}
	return ""
}

// unitEnableLink is why a file task enables a policy unit the file does not own by the link
// systemctl enable would write (state link, its dest in a .wants/, .requires/ or .upholds/
// directory and named for the unit), or "".
func unitEnableLink(args []*yaml.Node, owned map[string]bool) string {
	dest := firstArg(args, "dest", "path", "name")
	if scalarArg(args, "state") != "link" || !slices.ContainsFunc(unitLinkDirs, func(dir string) bool {
		return strings.Contains(dest, dir)
	}) {
		return ""
	}
	if unit := unitName(dest[strings.LastIndex(dest, "/")+1:]); policyUnits[unit] && !owned[unit] {
		return "links " + dest + ", which enables the policy unit " + unit + " as systemctl enable would"
	}
	return ""
}

// isUnitFile is whether a path names a systemd unit file, a drop-in of one (a .conf under a
// unit's .d/ directory), or a template of either.
func isUnitFile(path string) bool {
	path = strings.TrimSuffix(path, ".j2")
	if at := strings.LastIndex(path, ".d/"); at >= 0 && strings.HasSuffix(path, ".conf") {
		path = path[:at]
	}
	return slices.ContainsFunc(unitFileSuffixes, func(suffix string) bool { return strings.HasSuffix(path, suffix) })
}

// argWords is the text of a task's argument key, or "".
func argWords(args []*yaml.Node, key string) string {
	for _, holder := range args {
		if v := mappingValue(holder, key); v != nil {
			return nodeText(v)
		}
	}
	return ""
}

// packageWords is the list items or comma-separated words of a package argument's text, less
// any that hold a template.
func packageWords(text string) []string {
	var out []string
	for _, word := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == ',' }) {
		if word = strings.TrimSpace(word); word != "" && !strings.Contains(word, "{{") {
			out = append(out, word)
		}
	}
	return out
}

// groupMembers is word itself, or, for a group of policygroups.tsv, its members' packages, less
// the excluded ones; seen stops a group being expanded twice.
func groupMembers(word string, excluded, seen map[string]bool) []string {
	if excluded[word] || seen[word] {
		return nil
	}
	members, group := policyGroups[word]
	if !group {
		return []string{word}
	}
	seen[word] = true
	var out []string
	for _, member := range members {
		out = append(out, groupMembers(member, excluded, seen)...)
	}
	return out
}
