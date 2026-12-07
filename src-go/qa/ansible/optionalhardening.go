package ansible

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The hardening-in-optional-play rule (CLAUDE/QA.md, "hardening-in-optional-play"). A kernel
// hardening setting belongs in a play every install runs. Set in any other play, it reaches
// only the machines that run that play: play-self-update.yml, an opt-in server play, set
// kernel.yama.ptrace_scope=1, and a desktop that never ran it kept Fedora's 0. Another play may
// still read the setting back and refuse to go on without it.
//
// A play is always run when playbooks/playbook-main.yml imports it with no when, directly or
// through a play it so imports (alwaysRunPlays). Every other YAML file under playbooks/ is
// judged: each line, other than a comment line, that sets one of hardeningKeys as a sysctl
// name (name: KEY, name=KEY, or a loop item's name), as "KEY=value" text (a drop-in's content,
// a lineinfile line, `sysctl -w`), or by a redirect or tee into its /proc/sys file. A line that
// only names the key (a message, a read) is not a setting. A key held in a variable is not
// seen. Which settings count as hardening is the list below; a new one is added to it.

// ruleOptionalHardening is the rule ID, printed with every finding and the anchor of its section.
const ruleOptionalHardening = "hardening-in-optional-play"

// mainPlaybook is the playbook every install runs.
const mainPlaybook = "playbooks/playbook-main.yml"

// hardeningKeys are the kernel settings whose purpose is to restrict what a process can do.
const hardeningKeys = `kernel\.yama\.ptrace_scope|kernel\.kptr_restrict|kernel\.dmesg_restrict|` +
	`kernel\.unprivileged_bpf_disabled|kernel\.kexec_load_disabled|kernel\.perf_event_paranoid|` +
	`kernel\.randomize_va_space|kernel\.sysrq|fs\.protected_(?:hardlinks|symlinks|fifos|regular)|` +
	`fs\.suid_dumpable|net\.core\.bpf_jit_harden|dev\.tty\.ldisc_autoload`

var (
	// hardeningByName is a sysctl name argument: name: KEY (quoted or not, a task's or a loop
	// item's) or name=KEY (free-form arguments).
	hardeningByName = regexp.MustCompile(`(?:^|[\s{,])name\s*[:=]\s*["']?(` + hardeningKeys + `)["']?(?:[\s,}#]|$)`)
	// hardeningByValue is "KEY = value" text, in a file, a line or a sysctl -w argument.
	hardeningByValue = regexp.MustCompile(`(?:^|[\s"'])(` + hardeningKeys + `)\s*=`)
	// hardeningByProc is a redirect or a tee into the key's /proc/sys file.
	hardeningByProc = regexp.MustCompile(`(?:>>?|\btee(?:\s+-a)?)\s*/proc/sys/(` +
		strings.ReplaceAll(hardeningKeys, `\.`, "/") + `)\b`)
)

// alwaysRunPlays is the set of playbooks every install runs: mainPlaybook and what it imports
// with no when, followed through each play so imported. A tree with no mainPlaybook has none;
// an import that cannot be read or parsed is an error, since the set would be wrong.
func alwaysRunPlays(fsys fs.FS) (map[string]bool, error) {
	always := map[string]bool{}
	if _, err := fs.Stat(fsys, mainPlaybook); errors.Is(err, fs.ErrNotExist) {
		return always, nil
	}
	queue := []string{mainPlaybook}
	for len(queue) > 0 {
		rel := queue[0]
		queue = queue[1:]
		if always[rel] {
			continue
		}
		always[rel] = true
		data, err := fs.ReadFile(fsys, rel)
		if err != nil {
			return nil, fmt.Errorf("an always-run play could not be read: %w", err)
		}
		imports, err := unconditionalImports(data)
		if err != nil {
			return nil, fmt.Errorf("%s cannot be parsed as YAML: %w", rel, err)
		}
		for _, imp := range imports {
			queue = append(queue, path.Join(path.Dir(rel), imp))
		}
	}
	return always, nil
}

// unconditionalImports are the import_playbook targets of a playbook that carry no when.
func unconditionalImports(data []byte) ([]string, error) {
	var doc yaml.Node
	if err := yaml.NewDecoder(bytes.NewReader(data)).Decode(&doc); err != nil {
		return nil, err
	}
	var imports []string
	for _, top := range doc.Content {
		if top.Kind != yaml.SequenceNode {
			continue
		}
		for _, item := range top.Content {
			target := mappingValue(item, "import_playbook")
			if target == nil || target.Kind != yaml.ScalarNode || mappingValue(item, "when") != nil {
				continue
			}
			imports = append(imports, target.Value)
		}
	}
	return imports, nil
}

// hardeningInOptionalPlay returns the rule's findings of one YAML file, "<rel>:<line>: <rule>:
// <why>", in line order; a file outside playbooks/, or one of the always-run plays, has none.
func hardeningInOptionalPlay(rel string, data []byte, always map[string]bool) []string {
	if !strings.HasPrefix(rel, "playbooks/") || always[rel] {
		return nil
	}
	var findings []string
	for i, text := range splitLines(data) {
		if commentOnly(text) {
			continue
		}
		key := ""
		for _, re := range []*regexp.Regexp{hardeningByName, hardeningByValue, hardeningByProc} {
			if m := re.FindStringSubmatch(text); m != nil {
				key = strings.ReplaceAll(m[1], "/", ".")
				break
			}
		}
		if key == "" {
			continue
		}
		findings = append(findings, rel+":"+strconv.Itoa(i+1)+": "+ruleOptionalHardening+": sets the kernel hardening "+
			"setting "+key+" in a play playbook-main.yml does not always import, so an install that never runs this "+
			"play never gets it; set it in an always-run play and only read it back here")
	}
	return findings
}
