package ansible

import (
	"regexp"
	"strconv"
	"strings"
)

// The hardening-in-optional-play rule (CLAUDE/QA.md, "hardening-in-optional-play"). A kernel
// hardening setting belongs in a play every install runs (one playbook-main.yml imports). Set
// in an optional play, it reaches only the machines that run that play: play-self-update.yml,
// an opt-in server play, set kernel.yama.ptrace_scope=1, and a desktop that never ran it kept
// Fedora's 0. An optional play may still read the setting back and refuse to go on without it.
//
// The rule reports each line, other than a comment line, of a file under
// playbooks/imports/optional/ that sets one of hardeningKeys: as a sysctl module's name, as
// "key=value" text (a drop-in's content, a lineinfile line, `sysctl -w`), or by a redirect into
// its /proc/sys file. A line that only names the key (a message, a read) is not a setting.
// Which settings count as hardening is the list below; a new one is added to it.

// ruleOptionalHardening is the rule ID, printed with every finding and the anchor of its section.
const ruleOptionalHardening = "hardening-in-optional-play"

// optionalPlaysDir holds the plays playbook-main.yml does not import.
const optionalPlaysDir = "playbooks/imports/optional/"

// hardeningKeys are the kernel settings whose purpose is to restrict what a process can do.
const hardeningKeys = `kernel\.yama\.ptrace_scope|kernel\.kptr_restrict|kernel\.dmesg_restrict|` +
	`kernel\.unprivileged_bpf_disabled|kernel\.kexec_load_disabled|kernel\.perf_event_paranoid|` +
	`kernel\.randomize_va_space|kernel\.sysrq|fs\.protected_(?:hardlinks|symlinks|fifos|regular)|` +
	`fs\.suid_dumpable|net\.core\.bpf_jit_harden|dev\.tty\.ldisc_autoload`

var (
	// hardeningByName is a sysctl module's name argument, quoted or not.
	hardeningByName = regexp.MustCompile(`(?:^|\s)name:\s*["']?(` + hardeningKeys + `)["']?\s*(?:#|$)`)
	// hardeningByValue is "key = value" text, in a file, a line or a sysctl -w argument.
	hardeningByValue = regexp.MustCompile(`(?:^|[\s"'])(` + hardeningKeys + `)\s*=`)
	// hardeningByProc is a redirect into the key's /proc/sys file.
	hardeningByProc = regexp.MustCompile(`>>?\s*/proc/sys/(` + strings.ReplaceAll(hardeningKeys, `\.`, "/") + `)\b`)
)

// hardeningInOptionalPlay returns the rule's findings of one YAML file, "<rel>:<line>: <rule>:
// <why>", in line order; a file outside optionalPlaysDir has none.
func hardeningInOptionalPlay(rel string, data []byte) []string {
	if !strings.HasPrefix(rel, optionalPlaysDir) {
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
			"setting "+key+" in an optional play, so an install that never runs this play never gets it; set it in an "+
			"always-run play (one playbook-main.yml imports) and only read it back here")
	}
	return findings
}
