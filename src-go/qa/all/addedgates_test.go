package all

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/gates"
)

// addedAfterPort are the gates the table gained after the bash was recorded. The goldens are
// what the shipped bash printed, so they have no line for these; the replay answers them with a
// passing reply and takes their stage line and their log entry out of the Go side before the
// comparison. This is not a deviation: it is not a bash bug, only a gate the bash never had.
var addedAfterPort = []struct{ name, reason string }{
	{"meta-deploy-queue", "Plan 00192, meta-deploy.list: the queue suite gets its own row instead of running inside the planlib suite"},
	{"hidden-bindings", "Plan 00203, Defence Before Fix: project_hidden_bindings outside Go (shell fzf and Python Textual)"},
	{"nested-scratch", "Defence Before Fix: tool scratch under a nested untracked/ directory, and files over 5 MiB, never tracked"},
	{"go-deps", "Plan 00204 D2: src-go may have dependencies, vendored, pinned and allowlisted, and this gate holds them to that"},
	{"go-vuln", "Plan 00204 D2: govulncheck over src-go's vendored dependencies"},
	{"teamchat-keeps-off-v1", "Plan 00209 D 4.1: v2 of the agent-team bus touches nothing v1 uses, and no v2 file names v1"},
	{"seat-number-text", "Plan 00265 R90, Defence Before Fix: project_seat_number_text outside Go (docs, embedded help, launcher messages)"},
	{"command-class", "Plan 00286, Defence Before Fix: every command installed onto PATH declares its class, and a MACHINE one is named _<family>-<name>"},
	{"hook-handlers", "Plan 00191 Task 4.6: the project hooks-daemon handlers' tests, under the daemon's interpreter"},
	{"hook-handler-rules", "Plan 00191 Task 5.1: the semgrep rules for code the hooks daemon loads, moved out of the speech-to-text rules into a gate of their own"},
	{"run-bash-pipx-inject", "Plan 00188: run.bash injects only the missing Ansible dependencies, and its own suite proves it"},
	{"run-bash-consumer", "Plan 00228: run.bash hands a consumer install to the Go consumer-install command, and its own suite proves it"},
	{"run-bash-optional", "Plan 00228 Task 6.6: run.bash's optional plays go on past a failure and end in a summary, and its own suite proves it"},
	{"run-bash-upgrade-first", "Plan 00229 Task 2.2: run.bash upgrades every package before any Ansible process starts, and its own suite proves it"},
	{"run-bash-git-ref", "issue #225, Defence Before Fix: run.bash obtains the checkout only through fd_checkout, which honours RUN_BASH_GIT_REF on every path, and its own suite proves it"},
	{"plan-coherence", "Plan 00069: no PLAN.md task list holds a ticked task with an open child or an open box saying DEFERRED"},
	{"plan-tests", "the active plan folders' own Python tests, which the helper-tests gate never read, each folder run from itself"},
	{"lxc-attach-file-stream", "Plan 00211, Defence Before Fix: no command reaching lxc-attach has a standard stream on a file, which lxc-attach hands to root"},
	{"extracted-trees", "Plan 00270 Task 2.1: the freeze gate, no change to a tree moved to a repository of its own"},
	{"ccy-container-limits", "Defence Before Fix, the ccy pids limit: every container ccy runs is started with a bounded --pids-limit from CCY_PIDS_LIMIT, never the engine's default, and its own suite proves it"},
	{"git-prompt-hardened", "Plan 00266 review 4: the shell prompt's git runs no program a checkout names, and its own suite proves it"},
	{"host-prompt-git-unhardened", "Plan 00266 review 4, Defence Before Fix: no shell prompt is given a git that is not hardened"},
	{"path-run-import-unbootstrapped", "issue #708, Defence Before Fix: no Python file with a __main__ block imports this repository's helpers or tests package before putting the checkout root on sys.path"},
	{"download-without-fail", "issue #798, Defence Before Fix: no script, play, document or image build runs, pipes or unpacks what a curl without --fail brought"},
	{"statvfs-block-size", "Plan 00290, issue #657, Defence Before Fix: no Python sizes a statvfs block count by anything but the fragment size f_frsize"},
	{"exit-count-read-as-code", "Plan 00286 Task 3.2, Defence Before Fix: no Python hands rpm a list of arguments and reads its exit status, a count of the failures, as a fixed code"},
	{"repeated-notice-stacks", "issue #565, Defence Before Fix: no unit started again and again sends a new desktop notice each run instead of replacing the last"},
	{"colour-emoji-fallback", "Plan 00185: the colour emoji fallback play-fonts.yml deploys, run through fontconfig against fixture fonts"},
	{"private-names", "Plan 00245 Phase 3: no tracked file names an install (team, seat, container, host or client project); a ccy container fails rather than skip, CI without a term list says SKIPPED"},
	{"randfile", "the owner's randfile command, which prints a random file from a directory, and its own suite proves it"},
	{"find-race-negated-stat-test", "issue #152, Defence Before Fix: no find -ignore_readdir_race whose negated stat test matches an entry that vanished during the walk"},
	{"secret-in-argv", "issue #220, Defence Before Fix: no passphrase, password or other secret on a command line, or rendered by Ansible into one (a shell task's text, environment:)"},
	{"token-bundle-into-place-issued", "issue #248, Defence Before Fix: no token-credential bundle is piped into seat place-issued, which places only a pool seat's password"},
	{"secret-on-normal-screen", "issue #261, Defence Before Fix: no password, token or key written to the terminal's normal screen, where its scrollback and tmux history keep it"},
	{"temp-not-exclusive", "Plan 00265 R36, Defence Before Fix: no shell or Python temporary created without an exclusive create under a guessable name and renamed into place, which follows a planted link"},
	{"secret-screen-tests", "issue #261: scripts/secret-screen.bash shows a secret on the alternate screen on a terminal and writes it byte for byte otherwise"},
	{"unit-holds-boot-target", "issue #263, Defence Before Fix: no systemd unit a boot target wants declares a start longer than 90 s without being ordered after that target"},
	{"arch-pinned-artefact", "Plan 00243, Defence Before Fix: no download, package or image fixed to one CPU architecture with no selection by the architecture the build or host runs on"},
	{"walk-opens-non-regular-file", "issue #191, Defence Before Fix: no Python opens an entry a directory walk found without checking it is a regular file"},
	{"stdin-read-unbounded", "issue #260, Defence Before Fix: no Python reads stdin directly instead of through helpers/stdin_text, which says when it is waiting and takes a bound"},
	{"podman-store-probe-race", "issue #152: the rootless store ownership probe prints nothing for a file a container deletes during the walk, raced for real"},
	{"github-poll-too-often", "Defence Before Fix: no script or recipe polls GitHub more often than once a minute, which spent the shared API limit"},
	{"raw-prune-tests", "raw-prune deletes files and had no suite; the #295 sweep found it deleting a RAW whose JPG sat in a folder find could not read"},
	{"check-pinned-versions", "issue #711, Defence Before Fix: check-pinned-versions had no suite, and called a pin up to date against GitHub's tag order without saying so"},
	{"pre-commit-scan-scope", "the pre-commit secret scan's scope and the merge hook's name gates, proven by running the real hooks"},
	{"gitleaks", "issue #329: CI's gitleaks secret scan, run before the push over a copy of what a commit would carry"},
	{"gitleaks-tests", "issue #329: the local gitleaks gate fails on a planted fake token and never scans an ignored file, and its own suite proves it"},
	{"teamchat-play-jinja", "Plan 00209 Task 3.3: play-teamchat.yml's LXC Jinja rendered by the real ansible over good and bad inputs"},
	{"kickstart-sudo", "the kickstart's first-boot sudo lasts for first boot only, and passwordless sudo is the host's declared choice, set by the last play"},
	{"kickstart-preclone", "issue #791, Defence Before Fix: the kickstart's pre-clone step only makes a new checkout, and its own suite proves it"},
	{"ccy-token-failover-play", "Plan 00280 Task 1.2: the play installs the release's failover command with its timer, and retires the old names only behind a switch that defaults off"},
	{"shutdown-with-update", "Plan 00270 Task 4.4: shutdown-with-update's cases, which lived in the retired ccy-sessions-reboot suite, under fakes with a recording ccy-sessions stand-in"},
	{"ccy-restore-unlock-wiring", "Plan 00270 Task 4.4: the play's restore unlock-file wiring, which lived in the retired ccy-restore-askpass suite"},
	{"gshell-nested", "issue #719, Defence Before Fix: gshell-nested stops when a command it reads an answer from fails, and its own suite proves it"},
	{"lan-scan", "issue #719, Defence Before Fix: lan-scan stops when a command it reads the network from fails, and its own suite proves it"},
	{"qnap-finder", "issue #719, Defence Before Fix: qnap-finder stops when the command it reads the network from fails, and its own suite proves it"},
	{"probe-status-lib", "issue #719, Defence Before Fix: scripts/lib/probe-status.bash tells a probe's no from its failure without signalling $$, and its own suite proves it"},
	{"count-in-lib", "issue #719, Defence Before Fix: scripts/lib/count-in.bash tells no matching line from a grep that failed, and its own suite proves it"},
	{"probe-lib", "issue #719, Defence Before Fix: scripts/lib/probe.bash tells a probe's no from its failure, and its own suite proves it"},
	{"suite-work-lib", "issue #787, Defence Before Fix: scripts/lib/_suite-work.inc.bash gives a suite its own directory outside untracked/scratch, and its own suite proves it"},
	{"docker-in-lxc", "issue #719, Defence Before Fix: docker-in-lxc had no suite, and read a failed probe as its answer; its own suite proves each probe's no is told from its failure"},
	{"rdt", "issue #719, Defence Before Fix: rdt had no suite, and read a failed firewall-cmd or systemctl probe as its no (#754: off said OFF with a rule open); its own suite proves each probe's no is told from its failure"},
	{"collect-diagnostics", "issue #719, Defence Before Fix: collect-diagnostics had no suite, and its grep for a probe's clean words matched the header quoting them, so every failure read as clean; its own suite proves only the probe's own output makes a failure clean"},
	{"ssh-key-helpers", "issue #719, Defence Before Fix: ssh-agent-start, ssh-keys-rekey and ssh-with-agent.bash had no suite, and read an agent that could not be reached as empty and a key that could not be read as no key; its own suite proves each no is told from its failure"},
	{"run-bash-probes", "issue #719, Defence Before Fix: run.bash read a gh, lspci, lsmod or lsusb that failed as its no; its own suite proves each no is told from its failure"},
	{"setup-netinstall-boot", "issue #719, Defence Before Fix: setup-netinstall-boot.bash had no suite, and read a mountpoint or btrfs that failed as its no before touching a disk; its own suite proves each no is told from its failure"},
}

func isAddedAfterPort(name string) bool {
	for _, a := range addedAfterPort {
		if a.name == name {
			return true
		}
	}
	return false
}

// passingReply is what an added gate prints when it passes: its captured wording for a gate read
// by a detail pattern, else a case count.
func passingReply(t *testing.T, g gates.Gate) string {
	t.Helper()
	if slices.ContainsFunc(g.Readers, func(r gates.Reader) bool { return r.Detail != nil }) {
		return realWording(t, g.Name)
	}
	return "passed: 1\n"
}

// withoutAddedGates removes the stage lines of the added gates from the runner's stdout.
func withoutAddedGates(stdout string) string {
	lines := strings.SplitAfter(stdout, "\n")
	kept := lines[:0]
	for _, l := range lines {
		drop := false
		for _, a := range addedAfterPort {
			drop = drop || strings.HasPrefix(l, "✓ "+a.name+":")
		}
		if !drop {
			kept = append(kept, l)
		}
	}
	return strings.Join(kept, "")
}

// retiredAfterPort are the gates the bash ran that the table has since dropped: their suites
// tested a bash tool a Go port replaced, and the port's Go tests are the proof now. The goldens
// are what the bash printed over the table it had, so the replay puts each row back where it
// stood (before the row named by before, in list order) and answers it as the capture did.
var retiredAfterPort = []struct{ row, before, reason string }{
	// The suites of the ccy tree left this repository with it. Each row goes in before a row the
	// table holds or one already placed, and the older rows below stand before some of these.
	{
		"gate\tccy-ssh-handling\tscripts/test-ccy-ssh-handling.bash\tccy ssh-handling unit tests failed\tcount",
		"git-signing-declared", ccyTreeRemoved,
	},
	{
		"gate\tccy-token-import-cleanup\tscripts/test-ccy-token-import-cleanup.bash\tccy token import cleanup tests failed\tcount",
		"ccy-ssh-handling", ccyTreeRemoved,
	},
	{
		"gate\tccy-token-usage-output\tscripts/test-ccy-token-usage-output.bash\tccy token usage view printed lines that are not part of its display\tcount",
		"ccy-token-import-cleanup", ccyTreeRemoved,
	},
	{
		"gate\tccy-browser-session-guard\tscripts/test-agent-browser-session-guard.bash\tccy browser session guard unit tests failed\tcount",
		"gh-scope-outside-ssot", ccyTreeRemoved,
	},
	{
		"gate\tccy-git-preflight\tscripts/test-ccy-git-preflight.bash\tccy entrypoint git preflight tests failed\tcount",
		"ccy-agent-bus", ccyTreeRemoved,
	},
	{
		"gate\tccy-session-registry\tscripts/test-ccy-session-registry.bash\tccy session-registry unit tests failed\tcount",
		"ccy-container-limits", ccyTreeRemoved,
	},
	{
		"gate\tccy-container-version-hook\tscripts/test-ccy-container-version-hook.bash\tccy container version hook tests failed\tcount",
		"pre-commit-scan-scope", "the ccy version gates left with the ccy tree; the suite's secret-scan cases are pre-commit-scan-scope",
	},
	{
		"gate\tccy-relabel-preflight\tscripts/test-ccy-relabel-preflight.bash\tccy relabel-preflight tests failed\tcount",
		"agent-mailbox-watch", "Plan 00270: ccy's repository carries it (internal/ccylaunch/relabelpreflight_test.go and internal/engine/relabel_test.go)",
	},
	// The ccy suites below drove code deleted with its trees (Plan 00270 Task 4.4).
	{
		"gate\tccy-token-mode\tscripts/test-ccy-token-mode.bash\tccy token-mode unit tests failed\tcount",
		"ccy-token-usage-output", ccyCovers,
	},
	{
		"gate\tccy-token-usage-command\tscripts/test-ccy-token-usage-command.bash\tccy --token-usage tests failed\tcount",
		"ccy-token-import-cleanup", ccyCovers,
	},
	{
		"gate\tccy-restart-request\tscripts/test-ccy-restart-request.bash\tccy restart-request unit tests failed\tcount",
		"ccy-container-version-hook", ccyCovers,
	},
	{
		"gate\tccy-teams\tscripts/test-ccy-teams.bash\tccy --teams launcher tests failed\tcount",
		"wsi-stop-grace", ccyCovers,
	},
	{
		"gate\tcc-teams\tscripts/test-cc-teams.bash\tcc --teams library tests failed\tcount",
		"wsi-stop-grace", ccyCovers,
	},
	{
		"gate\tccy-gitignore-safety\tscripts/test-ccy-gitignore-safety.bash\tccy .gitignore guard tests failed\tcount",
		"wsi-stop-grace", ccyCovers,
	},
	{
		"gate\tccy-env-local-dist\tscripts/test-ccy-env-local-dist.bash\tccy ccy.env.local.dist tests failed\tcount",
		"wsi-stop-grace", ccyCovers,
	},
	{
		"gate\tccy-lifecycle\tscripts/test-ccy-lifecycle.bash\tccy session-lifecycle unit tests failed\tcount",
		"wsi-stop-grace", ccyCovers,
	},
	{
		"gate\tccy-network-disconnect\tscripts/test-ccy-network-disconnect.bash\tccy --disconnect unit tests failed\tcount",
		"ccy-info-flags", ccyCovers,
	},
	{
		"gate\tccy-compose-restore\tscripts/test-ccy-compose-restore.bash\tccy compose-question / unanswerable-prompt unit tests failed\tcount",
		"ccy-container-limits", ccyCovers,
	},
	{
		"gate\tccy-sessions-reboot\tscripts/test-ccy-sessions-reboot.bash\tccy-sessions reboot/notify/restore unit tests failed\tcount",
		"ccy-container-limits", ccyCovers + "; its shutdown-with-update cases are the shutdown-with-update gate",
	},
	{
		"gate\tccy-sessions-take-over\tscripts/test-ccy-sessions-take-over.bash\tccy-sessions take-over unit tests failed\tcount",
		"ccy-container-limits", ccyCovers,
	},
	{
		"gate\tccy-tmux-targets\tscripts/test-ccy-tmux-targets.bash\tccy tmux exact-target tests failed\tcount",
		"ccy-container-limits", ccyCovers,
	},
	{
		"gate\tccy-teams-command\tscripts/test-ccy-teams-command.bash\tccy-teams command unit tests failed\tcount",
		"ccy-container-limits", ccyCovers + "; its sudoers case is in the agent-bus-install suite",
	},
	{
		"gate\tccy-restore-askpass\tscripts/test-ccy-restore-askpass.bash\tccy restore-askpass unit tests failed\tcount",
		"ccy-container-limits", ccyCovers + "; its play wiring cases are the ccy-restore-unlock-wiring gate",
	},
	{
		"gate\tvmtest-host-only-gate\tscripts/test-vmtest-host-only-gate.bash\tvmtest host-only gate unit tests failed\tcount",
		"vmtest-kernel-selection", "Plan 00192, vmtest port: the bash vmtest is gone; internal/vmtest TestE30* is the gate",
	},
	{
		"gate\tvmtest-reboot-dispatch\tscripts/test-vmtest-reboot-dispatch.bash\tvmtest reboot dispatch unit tests failed\tcount",
		"vmtest-kernel-selection", "Plan 00192, vmtest port: internal/vmtest TestE38*, TestE39* and TestE40* replace it",
	},
	{
		"gate\tvmtest-build-dir-cleanup\tscripts/test-vmtest-build-dir-cleanup.bash\tvmtest build directory cleanup tests failed\tcount",
		"vmtest-prepare-record", "Plan 00192, vmtest port: internal/vmtest TestE21* replaces it",
	},
	{
		"gate\tvmtest-member\tscripts/test-vmtest-member.bash\tvmtest member lifecycle tests failed\tcount",
		"vmtest-prepare-record", "Plan 00192, vmtest port: internal/vmtest TestE55* to TestE60* replace it",
	},
	{
		"gate\tccy-rootless-guard\tscripts/test-ccy-rootless-guard.bash\tccy rootless-engine guard unit tests failed\tcount",
		"ccy-token-mode", "Plan 00270 Task 4.3: ccy's repository carries it (internal/ccylaunch/rootlessverdict_test.go)",
	},
	{
		"gate\tccy-git-signing\tscripts/test-ccy-git-signing.bash\tccy commit-signing unit tests failed\tcount",
		"git-signing-declared", "Plan 00270 Task 4.3: ccy's repository carries it (internal/ccylaunch/gitsigning_test.go)",
	},
	{
		"gate\tccy-selinux-verdict\tscripts/test-ccy-selinux-verdict.bash\tccy selinux-verdict unit tests failed\tcount",
		"ccy-relabel-preflight", "Plan 00270 Task 4.3: ccy's repository carries it (the same scripts/test-ccy-selinux-verdict.bash)",
	},
	// Each row goes in before a row already placed: restart-request (above), then flag-check,
	// container-menus and gpu-device, each standing before the one placed just before it.
	{
		"gate\tccy-flag-check\tscripts/test-ccy-flag-check.bash\tccy flag check tests failed\tcount",
		"ccy-restart-request", "Plan 00270 Task 4.3: ccy's repository carries it (the same scripts/test-ccy-flag-check.bash)",
	},
	{
		"gate\tccy-container-menus\tscripts/test-ccy-container-menus.bash\tccy container menu tests failed\tcount",
		"ccy-flag-check", ccyCovers,
	},
	{
		"gate\tccy-gpu-device\tscripts/test-ccy-gpu-device.bash\tccy gpu-device unit tests failed\tcount",
		"ccy-container-menus", "Plan 00270 Task 4.3: ccy's repository carries it (internal/ccylaunch/gpudevice_test.go)",
	},
	{
		"gate\tccy-project-env\tscripts/test-ccy-project-env.bash\tccy project env tests failed\tcount",
		"ccy-git-preflight", "Plan 00270 Task 4.3: ccy's repository carries it (the same scripts/test-ccy-project-env.bash)",
	},
	{
		"gate\tccy-host-hostname\tscripts/test-ccy-host-hostname.bash\tccy host-hostname unit tests failed\tcount",
		"ccy-network-disconnect", "Plan 00270 Task 4.3: ccy's repository carries it (internal/ccylaunch/hosthostname_test.go)",
	},
	{
		"gate\tccy-host-time-zone\tscripts/test-ccy-host-time-zone.bash\tccy host time zone unit tests failed\tcount",
		"ccy-network-disconnect", "Plan 00270 Task 4.3: ccy's repository carries it (internal/ccylaunch/hosttimezone_test.go)",
	},
}

// ccyCovers is why a ccy suite left with the frozen trees it drove.
const ccyCovers = "Plan 00270 Task 4.4: the trees it drove are lts-agentic-ccy's, which covers or has ported every case (its Plan 00015)"

// ccyTreeRemoved is why a suite of the ccy tree left with it.
const ccyTreeRemoved = "the ccy tree it drove is removed; ccy's repository, lts-agentic-ccy, holds the program and its tests"

// replacedAfterPort are the gate rows the table has changed since the bash was recorded: the same
// gate, in the same place, run by another command. The goldens are what the bash printed over the
// row it had, so the replay puts the recorded row back in place of the current one.
var replacedAfterPort = []struct{ row, reason string }{
	{
		"gate\tgo\tscripts/qa-go.bash\tGo format, vet, tests or golangci-lint failed (or go/golangci-lint missing)\tdetail:GO-OK [0-9]+ package[(]s[)]",
		"Plan 00191 Task 3.3: the interim scripts/qa-go.bash is retired for go-qa-ci's go-qa (scripts/qa-go-qa.bash)",
	},
}

// A replaced row that is the table's row again, or names a gate the table no longer has, is rot.
func TestEveryGateReplacedAfterThePortStillDiffersFromItsRecordedRow(t *testing.T) {
	body, gs := realTable(t)
	for _, r := range replacedAfterPort {
		name := gateName(r.row)
		if name == "" || r.reason == "" {
			t.Errorf("%q is listed with no gate name or no reason", r.row)
		}
		if !slices.ContainsFunc(gs, func(g gates.Gate) bool { return g.Name == name }) {
			t.Errorf("%s is listed as replaced but is no longer in scripts/qa-gates.tsv", name)
		}
		if slices.Contains(strings.Split(body, "\n"), r.row) {
			t.Errorf("%s is as recorded again: drop it from replacedAfterPort", name)
		}
	}
}

// gateName is a table row's gate name, or "" for a line that is not a gate row.
func gateName(line string) string {
	fields := strings.Split(line, "\t")
	if len(fields) < 2 || fields[0] != "gate" {
		return ""
	}
	return fields[1]
}

// tableAsRecorded is the real table with the retired rows put back where they stood and the
// replaced rows as they were.
func tableAsRecorded(t *testing.T) (string, []gates.Gate) {
	t.Helper()
	body, current := realTable(t)
	lines := strings.Split(body, "\n")
	for _, r := range replacedAfterPort {
		at := slices.IndexFunc(lines, func(l string) bool { return gateName(l) == gateName(r.row) })
		if at < 0 {
			t.Fatalf("replaced row %s is no longer in the table", gateName(r.row))
		}
		lines[at] = r.row
	}
	for _, r := range retiredAfterPort {
		at := slices.IndexFunc(lines, func(l string) bool { return gateName(l) == r.before })
		if at < 0 {
			t.Fatalf("retired row %s stood before %s, which is no longer in the table", gateName(r.row), r.before)
		}
		lines = slices.Insert(lines, at, r.row)
	}
	restored := strings.Join(lines, "\n")
	path := filepath.Join(t.TempDir(), "qa-gates.tsv")
	if err := os.WriteFile(path, []byte(restored), 0o600); err != nil {
		t.Fatal(err)
	}
	gs, err := gates.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(gs) != len(current)+len(retiredAfterPort) {
		t.Fatalf("restored %d gates from %d and %d retired", len(gs), len(current), len(retiredAfterPort))
	}
	return restored, gs
}

// A retired gate still in the table, or one listed with no reason, is rot.
func TestEveryGateRetiredAfterThePortIsGoneFromTheTable(t *testing.T) {
	body, gs := realTable(t)
	for _, r := range retiredAfterPort {
		name := gateName(r.row)
		if name == "" || r.reason == "" {
			t.Errorf("%q is listed with no gate name or no reason", r.row)
		}
		if slices.ContainsFunc(gs, func(g gates.Gate) bool { return g.Name == name }) {
			t.Errorf("%s is listed as retired but is still in scripts/qa-gates.tsv: drop it from retiredAfterPort", name)
		}
	}
	restored, all := tableAsRecorded(t)
	replaced := func(line string) bool {
		return slices.ContainsFunc(replacedAfterPort, func(r struct{ row, reason string }) bool { return gateName(r.row) == gateName(line) })
	}
	for line := range strings.SplitSeq(body, "\n") {
		if !replaced(line) && !strings.Contains(restored, line) {
			t.Fatalf("the restored table lost %q", line)
		}
	}
	if len(all) != len(gs)+len(retiredAfterPort) {
		t.Fatalf("restored %d gates", len(all))
	}
}

// A listed gate that left the table, or a list entry with no reason, is rot.
func TestEveryGateAddedAfterThePortIsStillInTheTable(t *testing.T) {
	_, gs := realTable(t)
	for _, a := range addedAfterPort {
		if a.reason == "" {
			t.Errorf("%s is listed with no reason", a.name)
		}
		found := false
		for _, g := range gs {
			found = found || g.Name == a.name
		}
		if !found {
			t.Errorf("%s is listed as added after the port but is no longer in scripts/qa-gates.tsv: drop it from addedAfterPort", a.name)
		}
	}
}
