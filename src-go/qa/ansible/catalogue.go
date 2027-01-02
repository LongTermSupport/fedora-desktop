package ansible

import (
	"fmt"
	"strings"
)

// The gate's checks, each with its ID and what it reports (issue #659). The pass line, --help
// and the machine report's failure messages are all built from checkCatalogue, so none of them
// can leave a check out; catalogue_test.go holds every check the source can report to be here.
// A new rule's ID is a constant whose name starts with "rule", and gets a row below.

// The IDs of the checks that have no file of their own; each play-UX rule's is beside its code.
const (
	ruleFailFast     = "fail-fast"
	ruleHygiene      = "hygiene"
	ruleSelfRef      = "self-ref var"
	ruleScope        = "scope"
	ruleAudience     = "audience"
	ruleFactVar      = "deprecated fact var"
	ruleGuessedUID   = "guessed uid in a runtime path"
	ruleRegexBackref = "regex-backref-escape"
	ruleRegexEscape  = "regex-class-escape"
	ruleRootUmask    = "root-umask"
	ruleSudoers      = "sudoers-rule"
)

// groupPlayUX is the stdout label of every play-UX finding; each finding names its own rule.
const groupPlayUX = "play-ux"

// check is one check of the gate: its ID and what it reports.
type check struct {
	id, what string
}

// checkCatalogue is every check the scan runs, in the order it runs them.
var checkCatalogue = []check{
	{ruleFailFast, "an error-hiding directive (failed_when: false, ignore_errors, ...) without a FAIL-FAST-OK annotation"},
	{ruleHygiene, "a playbook without its shebang or its execute bit"},
	{ruleSelfRef, "a variable defaulted to itself (an Ansible 2.19 recursive-loop error at runtime)"},
	{ruleScope, "a playbook without a valid vars.scope or the canonical scope guard"},
	{ruleAudience, "a playbook without exactly one vars.audience of all or developer, a developer play without its one guard " +
		"as the first task the play runs, or an all play with a guard"},
	{ruleFactVar, "a top-level ansible_<fact> variable (removed in ansible-core 2.24)"},
	{ruleGuessedUID, "a /run/user path with a guessed uid instead of the user's own"},
	{ruleRegexBackref, "a regex backreference with the wrong backslash count for its YAML style and Jinja context"},
	{ruleRegexEscape, `a regex letter escape (\d, \s, \w ...) that reaches the regex as a literal backslash or a backspace`},
	{ruleRootUmask, "a file users read created as root under the inherited umask"},
	{ruleSettingLate, "a setting checked after the play has changed the system"},
	{ruleVaultByHand, "a secret demanded by hand"},
	{ruleCLIChdir, "an Ansible CLI run outside the checkout"},
	{ruleNoLogHides, "a failure no_log hides"},
	{ruleProbeFirst, "a probe of a program installed only later"},
	{ruleRunningKern, "a kernel module built for the running kernel"},
	{ruleCheckoutHome, "the checkout named by its usual clone path instead of root_dir"},
	{ruleOptionalHardening, "a kernel hardening setting in a play not every install runs"},
	{ruleCCYTree, "a play that reads one of ccy's trees from the checkout, not the pinned release"},
	{ruleAlwaysChanged, "a command task that reports changed on every run"},
	{ruleReadSkippedInCheck, "a read-only command a later task reads, with no check_mode: false, so --check skips it"},
	{ruleWriteIntoUncreatedDir, "a download, copy or template into a directory an earlier task makes, with no not ansible_check_mode, so --check fails for the missing directory"},
	{ruleReadOfSkippedWrite, "a copy or unarchive with remote_src that reads a file an earlier task writes, which --check skips, with no not ansible_check_mode of its own; or a package install after a task that adds a package repository, which --check only simulates, with no guard on that task's register"},
	{ruleDracutIntoBoot, "a dracut run with no output image outside /boot, which rewrites the image in /boot in place"},
	{ruleChangedOnSuccess, "a task whose changed_when is true on every run it succeeds"},
	{ruleRecordGuard, "an install skipped on its own record without a stat of what it installed"},
	{ruleFilterList, "an input list that picks by membership with no check that its names exist"},
	{rulePipxName, "a pipx task whose name is not the canonical one pipx keys its venv by"},
	{ruleNamedRemoval, "a container, image or volume removed by its name, with no label or stat showing this repository made it"},
	{ruleSystemWrite, "a task that writes a root-only path or gives a file to root without running as root"},
	{ruleRemoteDirCopy, "a remote_src directory copy, whose mode no ansible-core release applies to the copied files, with no recursive file task setting them"},
	{ruleManagedBlock, "two tasks that write the same block or line of a file with different content"},
	{ruleScratchChanged, "a task that only makes, fills or removes a scratch directory and reports changed"},
	{ruleBuildArgVolatile, "an image build given a build argument or label new on every commit or run"},
	{ruleSnapshotDropped, "a shell include function that leans on a name Claude Code's shell snapshot drops"},
	{ruleDeployedVerb, "a call of a command another play installs, with a verb, and no check that the installed copy has it"},
	{rulePlayGitDirectory, "git run by a play, in shell written in a play or in the installer's shell, but not in the scripts under files/, in a directory nothing showed to be the top of its own checkout"},
	{ruleSudoers, "a sudoers rule whose target its user can modify or steer, or a NOPASSWD rule no host variable can turn off"},
	{ruleProbeFailurePermits, "a task that stops, removes or resets live state, run when a probe failed as one side of an or"},
	{ruleProbeExitAnswer, "a probe run with failed_when: false or ignore_errors whose exit another task reads two ways, success one answer and any failure the other"},
	{rulePolicyUnit, "a policy unit (firewalld, sshd, avahi-daemon, docker ...) installed, started or enabled " +
		"(a comps group too, or pulled in by a unit's Wants=) in a file not recorded as owning it (policyowners.tsv)"},
}

// errorLine is a violation's stdout line under its check's (or group's) label.
func errorLine(label, text string) string {
	return "  ERROR (" + label + "): " + text
}

// checkWhat is what a check reports, or "" for an ID the catalogue does not hold.
func checkWhat(id string) string {
	for _, c := range checkCatalogue {
		if c.id == id {
			return c.what
		}
	}
	return ""
}

// checkIDs is every check's ID, in run order, comma-separated.
func checkIDs() string {
	ids := make([]string, 0, len(checkCatalogue))
	for _, c := range checkCatalogue {
		ids = append(ids, c.id)
	}
	return strings.Join(ids, ", ")
}

// checkHelp is the catalogue as --help lists it, one check to a line.
func checkHelp() string {
	var b strings.Builder
	for _, c := range checkCatalogue {
		fmt.Fprintf(&b, "  %-32s %s\n", c.id, c.what)
	}
	return b.String()
}
