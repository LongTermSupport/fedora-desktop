# Plan 00286: machine only command prefix

**Status**: Blocked (Task 3.3 waits for the owner's next 44.x release; nothing else is open)
**Created**: 2026-12-03
**Owner**: dev
**Priority**: Medium

## Overview

The owner, 3 Dec: "lets ensure that "binaries not intended for humans" are moved to the
\_ccy etc prefix". A command on PATH that only programs call (a launcher, hook, systemd unit,
keybinding script or the status line) gets a machine-only name starting with `_`, so tab
completion of a family offers only the commands a person types, and a reader can see that the
`_` name is not a user command.

The convention was already set for the ccy family. On 2 Dec the owner asked whether
"non human facing tooling can be \_ccy prefixed instead of ccy - so that the naming is clear
and also implies binary on path but not really intended for humans", and
[#484](https://github.com/LongTermSupport/fedora-desktop/issues/484) records it: "a command on
PATH that only programs call is named `_ccy-<name>`; `ccy-<name>` is kept for commands a
person types". [Plan 00280](../00280-ccy-tooling-takeover-from-the-infrastructure-repo/PLAN.md)
applies it ("Machine-facing names take `_ccy-`") to its failover tool. No installed name starts
with `_` today. This plan widens that rule from ccy to every family and holds it with a QA
detector. It takes over #484's two ccy renames.

[inventory.md](inventory.md) classifies the 123 executables this repository installs: 55
HUMAN, 38 MACHINE, 19 BOTH (a person and a program both call it), 11 not installed. Counted per
install location, 29 MACHINE installs are executables on PATH. The rest are off PATH
(libexec, `/var/local`, kit directories) or are sourced libraries with mode 0644. The
inventory also corrects #484: `ccy-network-policy` is BOTH, since `docs/ccy.md` tells the owner
to run `ccy-network-policy where`.

## Goals

- Every MACHINE executable in a PATH directory (host `~/.local/bin`, `/usr/local/bin`,
  `/usr/local/sbin`, `/usr/bin`; the ccy image's `/usr/local/bin` and `/usr/bin`) carries a
  `_<family>-` name, unless it is exempt by kind.
- Every caller (plays, units, desktop files, keybindings, shell functions, PS1, the GNOME
  extensions, launchers, Go code, tests, docs) names the new command, and no stale old name
  stays on PATH once its compatibility window closes.
- A blocking QA rule makes every installed command declare its class, and fails a MACHINE
  command on PATH without the `_` prefix.

## Non-Goals

- Renaming HUMAN or BOTH commands (Q3 covers BOTH).
- Renaming systemd units, desktop files or keybinding IDs. Only the executable they run changes.
- The v1 bus tools (`agent-bus`, `agent-bus-install`, `agent-bus-claude`,
  `agent-bus-lightning`, `pingbus-status-line`, v1 `pingbus`).
  [Plan 00282](../00282-v1-agent-bus-removal/PLAN.md) deletes them.
- Bus members' hosts (LXC, VM and docker members). The only things this repository links
  onto their PATH are HUMAN commands (`teamchat`) or v1 tools.
- `_ccy-session-token-failover`, which Plan 00280 builds under its new name.

## The proposed convention

- **Name:** `_<family>-<name>`, where the family is the human command the helper serves
  (`_ccy-token-usable`, `_wsi-postprocess`, `_git-prompt-fetch`). A helper that serves no
  family takes `_fd-` (fedora-desktop). The file keeps its extension (`.bash`, `.py`), because
  ruff, the Python test loaders and the semgrep rules select files by suffix.

- **Source and destination are renamed together.** A file under `files/` is renamed to its
  `_` name in the same commit that renames its `dest:`. `qa-deployed-drift` compares a repo
  path with the deployed path of the same name, and it skips a file whose deployed copy is
  missing. A dest-only rename would therefore drop the file from drift checking while still
  printing a pass.

- **Where:** each helper stays in the directory it is in today. Under Q1's recommendation,
  helpers already off PATH keep their names, and so do the two sourced 0644 libraries in
  `~/.local/bin` (`rclone-rc-auth.bash`, `ssh-with-agent.bash`). Those two are not commands.

- **Exempt by kind:** the detector lists every exemption by name, with its reason, and never
  matches by pattern. There are three kinds:

  - A wrapper that impersonates another program keeps that program's name, because callers
    find it by that name: the image's `wl-paste`, and `git-prompt-git`, which lands as `git`.
  - A container `ENTRYPOINT` (`entrypoint.sh`) is run by the engine, not completed. Images that
    projects build `FROM claude-yolo:base` name it.
  - An upstream program installed under its upstream name, such as
    `gnome-shell-extension-installer`, the image's `yq`, or `fzf`.

- **Go source directories keep their names.** The Go tool ignores any directory starting with
  `_`, so `./...`, `go vet`, golangci-lint and `internal/helpcheck` would silently skip a
  `src-go/cmd/_ccy-token-usable`. Plan 00280's failover tool needs the same care. The `_` name
  exists only at install time. It is set by `go_command_dest` in `tasks/build-go-command.yml`,
  and by the image's Dockerfile `COPY` (for `ccy-start-claude`; the builder's `-o` keeps the
  source name). Each rename also sweeps the tests that assert a dest
  string or `go_command_name == basename(dest)`, for example `chatclientinfo/hole_test.go`.

- **`--help` test:** `internal/helpcheck` keys on `src-go/cmd` directory names, so a rename
  does not change it. MACHINE commands keep answering `--help` for whoever maintains them, and
  each rename updates the usage line to the installed name. The test checks for the directory
  name only as a substring, so it would not catch a stale usage line. The five `notOurs`
  exclusions are unchanged.

- **Bash-limits gate:** it finds bash by content, not name, so it measures a renamed file the
  same way. An allowlisted file that is renamed has its row in `scripts/bash-limits.allowlist`
  renamed in the same commit, so the ratchet keeps its numbers. Today that applies to
  `bash-history-rank`, `vmtest-bridge-watcher` and `wsi-claude-process`.

- **Compatibility (Q4):** some callers live in processes that a play run does not refresh:

  - the `PS1` in every open terminal runs `$(git-fetch-age)`;
  - shell functions already defined in open shells call `bash-history-rank`,
    `git-prompt-fetch` and `gh-print-auth-url`;
  - the loaded GNOME extension calls `wsi-postprocess`, `wsi-lower-media-volume` and
    `wsi-article-window`, and it stays in memory until the next login;
  - running user units.

  For a name with such a caller, the old name stays for a while as a forwarding shim (an
  exec to the new name, which notes the move on stderr only when stderr is a terminal, so
  prompts stay clean). The next release removes the shim, with an absent-state task and a
  check that the old path is gone. A name whose every caller is refreshed by the play run is
  removed in the same run, as #484 and the `podfreeze` rename in Plan 00079 did.

## Detector (Defence Before Fix)

- **Class:** an installed command whose class (HUMAN, MACHINE, BOTH) has never been decided,
  or a MACHINE command on PATH whose name does not say so.

- **Hazard:** machine-only commands crowd a person's tab completion, and there is no record of
  who calls what, so a rename or removal breaks a caller that nobody knew about.

- **Detector (as built, Task 1.2):** a repository QA gate in `src-go/qa/commandclass`. It
  reads one declared table, `src-go/command-classes.tsv` (install path, class, family,
  exemption reason, runtime linker), and compares it with the installs it can find:

  - `go_command_dest`;
  - `copy`, `template`, `get_url`, `unarchive` and `file: state: link` tasks into a PATH
    directory, with the file's and the task's `vars` and literal loops resolved;
  - Dockerfile `COPY`, `install`, redirects, `ln -s` and `tar -C` into a PATH directory, with
    a `for` loop over literal words expanded;
  - Dockerfile global npm installs, whose commands `src-go/command-classes-npm.tsv` declares
    per package (an installed package with no line, or a line nothing installs, fails).

  It fails when an install is missing from the table, when a row names no install found, and
  when a MACHINE row installs onto PATH under a name without `_<family>-`. A name it cannot
  resolve (a loop over a variable, a variable an including play passes) is matched by its
  template text. A dest whose directory is itself a template cannot be placed: it is counted
  in the `COVERAGE` line and left to Task 3.2. `shell:` and `command:` tasks are not read
  (the v1 `agent-bus-install` links that way and goes with Plan 00282); the `COVERAGE` line
  says so. Names linked at run time by programs (`ccystart`'s `pingbus` and `teamchat` links,
  `entrypoint.sh`'s `ccy-claude`) are rows the gate cannot discover. The table marks them with
  the linking file, and the gate checks that file holds the row's path. The gate prints `COVERAGE: n of m` rows matched to an install it found.
  Whether a command is "only called by programs" cannot be decided mechanically, so a person
  declares it. The gate makes that declaration mandatory and holds the name to it.

- **Completeness proof:** a gate that reads source can miss an install route. Task 3.2's
  `triage.bash` lists the real PATH directories on the host and in a fresh ccy container, and
  diffs them against the table.

- **Order:** the gate is proved red on today's tree: 29 unprefixed MACHINE installs on PATH.
  Of those, `wl-paste` and `entrypoint.sh` are exempt by kind, and `pingbus-status-line` and
  `agent-bus-install` go with Plan 00282, which leaves 25 to rename. The sweep renames them
  family by family. #484's own `ccy-token-usable` goes last, in the commit that makes the gate
  blocking, as Defence Before Fix orders.

## Owner questions

- **Q1: Do helpers that are already off PATH get the prefix too?** Some MACHINE helpers live
  in libexec, `/var/local` or kit directories, where nobody's completion sees them.
  Options: **(a, recommended)** no, the rule covers executables in PATH directories only,
  which avoids churn that buys nothing; (b) yes, every MACHINE executable is `_`-named wherever
  it lives, which is more uniform but means more renames and unit edits.
- **Q2: What shape does the prefix take?** Options: **(a, recommended)** `_<family>-`
  (`_ccy-`, `_wsi-`, `_git-prompt-`), with `_fd-` for helpers that belong to no family. This
  matches the owner's `_ccy` and #484, and `_wsi-<tab>` lists one family's helpers. (b) one
  `_fd-` prefix for everything; (c) a bare `_` before today's name (`_wsi-postprocess`), which
  reads the same as (a) for most names but gives no family to helpers without one.
- **Q3: What happens to BOTH commands?** 19 commands have human and program callers
  (`ccy-network-policy`, `claude-yolo` via `ccy`, `wsi-stream`, `rdt`, `container-watch`,
  `fedora-desktop-self-update`, and others). Options: **(a, recommended)** they keep their
  human names. Where a person uses only one diagnostic verb (`ccy-network-policy where`), that
  verb moves to the human command (`ccy`), and the rest becomes `_ccy-network-policy` in a
  later task. (b) they keep their names as they are, with no split; (c) the machine verbs move
  into new `_` commands everywhere.
- **Q4: Do renamed commands get a compatibility window?** Options: **(a, recommended)** a
  forwarding shim for one release, only for names with a caller that the play run cannot
  refresh (open shells, the loaded extension, running units, downstream images); every other
  old name is removed in the same run. (b) every renamed command gets a shim for one release;
  (c) no shims, and the owner restarts shells and logs in again after the deploy.
- **Q5: Does a command an agent is told to type count as human?** `teamchat`, `pingbus` and
  `chat-client-info` inside ccy are typed by agents from their instructions. Options:
  **(a, recommended)** yes, anything a person or an agent types from instructions or `--help`
  is HUMAN, and `_` means only called by programs; (b) no, agent-only commands also take `_`.

## Tasks

### Phase 0: decisions

- [x] ✅ **Task 0.1**: Owner answers Q1 to Q5. Record the answers here and in #484.
  "Decided by the coordinator on the plan's recommendation, 8 Dec; the owner was told and may
  reverse any": each question takes its option (a), because it follows from the owner's own
  words.

  - Q1 (a): only executables in PATH directories take the prefix.
  - Q2 (a): `_<family>-` (`_ccy-`, `_wsi-`, ...), `_fd-` for helpers with no family.
  - Q3 (a): BOTH commands keep their human names; a lone human diagnostic verb moves to the
    human command later (Task 2.5).
  - Q4 (a): a forwarding shim for one release only for names whose callers a play run cannot
    refresh; every other old name is removed in the same run.
  - Q5 (a): a command an agent types from instructions or `--help` is HUMAN.

  #484 now lives at lts-agentic-ccy#96 (moved with the ccy extraction); the answers are
  recorded there as a comment.

### Phase 1: the class table and its detector

- [x] ✅ **Task 1.1**: Write the class table from [inventory.md](inventory.md). Settle the
  uncertain rows with evidence: `clean-paste`, `git-account-helper`, `wsi-resolve-model`, and
  `faster-whisper-transcribe`, whose doc tells a person to run it by hand. Add the installs
  the inventory missed: `gnome-shell-extension-installer` and the image's `yq`.
  Done: `src-go/command-classes.tsv`, PATH installs only (Q1). Settled: `clean-paste` MACHINE
  (a keybinding runs it, no doc tells a person to type it), `git-account-helper` MACHINE
  (generated shell functions call it), `wsi-resolve-model` MACHINE (the docs describe it, none
  tells a person to run it), `faster-whisper-transcribe` BOTH (docs/features/speech-to-text.md
  "when you run that script by hand"); its `.py` stays MACHINE. Also added: `ouch`, the three
  QA tools `play-python.yml` unpacks, and the runtime links `ccy-claude` and the image's
  `teamchat`. The v1 `pingbus-status-line` image link is already gone (Plan 00282).
- [x] ✅ **Task 1.2**: Write the gate test first, then prove the gate red on today's tree. The
  convention and the gate's entry go in `CLAUDE/QA.md`, pointed to from the bash-scripts and
  Ansible rules. The gate is not blocking yet.
  Done: `scripts/qa-command-class.bash` (Go `src-go/qa/commandclass`). Red on the tree before
  the sweep: 24 findings, every one an unprefixed MACHINE command on PATH, `COVERAGE: 104 of 104`. A dest whose directory is a template is not placed; Task 3.2's triage covers that.

### Phase 2: the sweep, one family per commit

Each rename covers:

- the source file and the play's install name;
- the shim or the absent-state removal of the old name, per Q4;
- every caller, tests that assert the dest, the usage line, docs, and the bash-limits
  allowlist row.

Each family's plays are queued in `CLAUDE/Plan/meta-deploy.list` as a `changed-plays` entry
(this plan has no `deploy.bash`).

- [x] ✅ **Task 2.1**: ccy image: `ccy-start-claude`. This changes the image, so the commit
  takes the ccy and container version bumps.
  Done with Task 3.1's rename of `ccy-token-usable` (the ccy family together, ccy 3.124.712,
  container 2.84.709): the image installs `/usr/local/bin/_ccy-start-claude`, which
  `entrypoint.sh` execs; the builder's `go build -o` and `src-go/cmd/ccy-start-claude` keep
  their names. No shim: entrypoint and command are in the same image. The host run is the
  `changed-plays` entry of `meta-deploy.list` (play-claude-yolo.yml); the image rebuilds on
  the next ccy launch, as for every container version bump.
- [x] ✅ **Task 2.2**: git and ssh: `git-fetch-age`, `git-prompt-fetch`, `gh-print-auth-url`,
  `bash-history-rank`, `git-account-helper` (if MACHINE).
  Done: `_git-fetch-age`, `_git-prompt-fetch`, `_gh-print-auth-url` (family `gh`, the command
  it serves), `_bash-history-rank` (family `bash`) and `_git-account-helper`. Every one has a
  caller in open shells, so each old name is a forwarding shim (a two-line `copy` that execs the
  new path), listed in the class table with its reason. The shims print nothing: the PS1 runs
  `git-fetch-age` with the terminal as its stderr, so a notice would print at every prompt.
  The sweep met two QA faults, fixed first: the bash-limits ratchet read a renamed allowlisted
  file as a new entry, and `shell-snapshot-dropped-name` took a `_` PATH command for a function.
- [x] ✅ **Task 2.3**: wsi: the wsi helpers, and `faster-whisper-transcribe` if it is MACHINE.
  Done: `_wsi-article`, `_wsi-article-window`, `_wsi-claude-process`, `_wsi-claude-token`,
  `_wsi-lower-media-volume`, `_wsi-postprocess`, `_wsi-resolve-model`, `_wsi-setting`,
  `_wsi-stop-grace`, `_wsi-stream-server` and `_wsi-faster-whisper-transcribe.py` (the BOTH
  wrapper `faster-whisper-transcribe` keeps its name and calls it): sources and dests renamed
  together, every caller (the extension, `wsi`, `wsi-stream`, `stt`, the sibling lookups, the
  tests, docs and the allowlist row), usage lines and error prefixes. The Go source directories
  keep their names. The four names the loaded extension calls (`wsi-article-window`,
  `wsi-lower-media-volume`, `wsi-postprocess`, `wsi-resolve-model`) stay one release as
  forwarding shims; the other seven old names are removed in the same run, since every caller
  is deployed by it. The server restart handler still matches the old name, so a server
  started before the run is stopped.
- [x] ✅ **Task 2.4**: other: `vmtest-bridge-watcher`, `abrt-prune-stale.bash`,
  `lxc-docker-user-iptables-reconcile.bash`, `manage-kernel-versions.py`,
  `ssh-suspend-guard`, `clean-paste` (if MACHINE).
  Done: `_vmtest-bridge-watcher`, and `_fd-` for the other five. Every caller (a unit, the
  keybinding, the play itself) is rewritten by the run that installs the new name, so each old
  name but `clean-paste` is removed in that run (an absent-state task), with no shim. Unit names, syslog tags and
  the `clean-paste` lib directory keep their names. Corrected after review: `clean-paste` keeps
  a one-release forwarding shim after all, because the registrar writes the keybinding through
  a private D-Bus session and the logged-in GNOME session runs the old command until the next
  login; and the registrar now also finds its slot by the former path (`CP_FORMER_BINARY`),
  where it had added a second Ctrl+Alt+V slot beside the old one (a test of `main()` was red on
  the old registrar, which added `custom1`, and is green on the fix).
- [x] ✅ **Task 2.5**: BOTH splits, as Q3 decides (first `ccy-network-policy where`).
  Done: `where` moved to `ccy --network-policy-file` (F28, answered by the launcher's Go front;
  the bash refuses it and its help names it), and the rest is `_ccy-network-policy` (`launch`,
  `refresh`), MACHINE, with its callers (lib/network-policy.bash, the ccy-sessions process probe,
  the launcher's harness and goldens, the agent-choice suite), docs and ccy 3.125.0. The old name
  is removed in the same run: both callers are deployed by it. The other 18 BOTH commands keep
  their names: each has a person's whole use, not one diagnostic verb (JOURNAL, 8 Dec).

### Phase 3: hold it

- [x] ✅ **Task 3.1**: In one commit, rename #484's `ccy-token-usable` (which takes the ccy
  launcher version bump) and make the gate blocking in `qa-all.bash`, `qa-changed.bash` and
  CI. Proof: a fixture that adds an unprefixed MACHINE install fails the gate.
  The rename is done (the coordinator asked for the ccy family first, 8 Dec, so it lands
  before ccy leaves this repository): `~/.local/bin/_ccy-token-usable`, its caller
  `lib/token-usable.bash`, the usage line, the launcher harness's goldens and the two bash
  suites' stubs; the play removes the old `~/.local/bin/ccy-token-usable` in the same run
  (Q4: its one caller is deployed by that run). The gate is blocking: green on the tree after
  Tasks 2.1 to 2.5 (`COVERAGE: 117 of 117`), it is the `command-class` row of
  `scripts/qa-gates.tsv` (so `qa-all.bash` and CI's full runs) and the `command-class` check of
  `qa-changed.bash` (CI's diff runs), routed from a play or task file, the ccy Dockerfile, the
  table and its own sources (SPEC-qa-changed B72). Its rule section is QA.md `command-class`.
  Red/green proof: `TestMainIsRedOnAnUnprefixedMachineCommandAndGreenOnceRenamed`, and
  `TestTheRepositoryIsGreenAndOneUnprefixedMachineInstallTurnsItRed` (the real tree green, then
  red on one added unprefixed MACHINE install).
- [x] ✅ **Task 3.2**: `triage.bash`, run after each deploy, lists the real PATH directories
  on the host and in a fresh ccy container. It diffs them against the table, and proves that
  no old name is left once its window closes.
  The image leg's open questions are decided (`subagent-reports/261209-image-leg-policy.md`):
  npm installs, the agent-browser loop and the runtime rows are now the gate's. The image leg
  subtracts what the base image shipped unchanged, by a manifest the image build writes
  (`/opt/claude-yolo/base-path.manifest`), and fails without it. The manifest's RUN is a
  request to lts-agentic-ccy, which builds the image
  ([lts-agentic-ccy#162](https://github.com/LongTermSupport/lts-agentic-ccy/issues/162)); until
  a release writes it, the image leg exits 2 by design.
  The gate's image half (the `image:` rows and the npm list) reads this tree's Dockerfile, which
  no longer builds the shipped image (F44 installs ccy from the lts-agentic-ccy release), so it
  can stay green while the shipped image drifts. Follow-up: the check moves to, or is mirrored
  in, the ccy repository after the freeze
  ([#615](https://github.com/LongTermSupport/fedora-desktop/issues/615)).
  Review fixes (`subagent-reports/261209-image-leg-review-fixes.md`): every runtime linker is
  held routed to the check (`TestEveryRealCommandClassLinkerRunsTheCommandClassCheck`; a change
  to `src-go/command-classes.tsv` alone does not yet rerun that test in diff mode, tracked as
  [#616](https://github.com/LongTermSupport/fedora-desktop/issues/616)), and an
  npm install's flag value or shell variable is refused, never read as a package.
  Written: `triage.bash` over `path_probe.py` (tests `test_path_probe.py`), queued in
  `meta-deploy.list` after changed-plays. Its image half was tried in a ccy container of the
  image before the rename: it named `/usr/local/bin/ccy-start-claude` as an old name past its
  window, as it should for that image. Done after its first clean host run.
  First host run (F44 61327f4d5): both host legs failed, `rpm -qf exited 147`, because the
  probe read rpm's exit status (the count of unowned arguments, capped at 254) as a 0-or-1 code.
  Fixed under Defence Before Fix: rule `exit-count-read-as-code` (`.semgrep/exit-count.yml`,
  gate `scripts/qa-exit-count.bash`, blocking), then `path_probe.py` reads ownership from
  rpm's and dpkg's output in the C locale and accepts the status only as the count that output
  shows; a row with a run-time linker is reported apart from the absent rows. The image leg's
  findings and the questions they leave are in `subagent-reports/task-3.2-probe-fix.md`.
  Done: its first clean host run was on 10 Dec, through `meta-deploy.bash`.
- [x] ✅ **Task 3.4**: Clear the unclassified names of the first clean host triage. Done
  (`subagent-reports/261211-task-3.4.md`): `path_probe.py` expands the templated rows from the
  repository (`expand_rows`: `freeze_tool`'s values in the plays, `*-push` for the rclone loop
  over host data, each `<unarchive …>` row's `include:` names), and exits 2 on a template with
  no rule. Commands installed by routes the gate cannot read (pipx, pip, shell downloads) are
  classified in the probe's `UNREAD_INSTALLS`, in the table's format, since the gate refuses a
  row with no install it found. Dependency entry points (DEP), names with no install here (OUT)
  and the v1 leftovers are listed once, with their reasons, in `KNOWN_UNCLASSIFIED`. The v1
  leftovers on PATH (`agent-bus`, `agent-bus-claude`, `pingbus`) are handed to Plan 00282.
- [ ] ⬜ **Task 3.3**: In the release after the renames, remove each forwarding shim (the class
  table's "forwarding shim" rows) with an absent-state task, and drop its row.

## Coordination

- Plan 00270 (the Go repository split): #484 says to rename "before or with that extraction
  rather than twice", so the ccy renames should land before ccy leaves this repository.
- Plan 00280 already uses `_ccy-`. Its failover tool joins the class table when it lands, and
  its Go source directory takes a name without `_`.
- Plan 00282 deletes the v1 tools. This plan renames none of them.

## Success Criteria

- [x] The class table covers every installed executable. The gate fails on an unclassified
  install or on an unprefixed MACHINE one on PATH, and `triage.bash` finds nothing on PATH
  that the table lacks. Met by the host run of 11 Dec at F44 f5c3a611c, on the laptop through
  the triage entry: exit 0, every leg OK.
  - Host leg: 0 old names past their window, 10 forwarding shims in it, 122 rows on PATH.
  - Image leg: 255 base names, 0 findings.
  - Its unclassified names are the DEP, OUT and v1 names `KNOWN_UNCLASSIFIED` lists. The v1 ones
    are Plan 00282's.
  - Two strays in `/usr/local/bin` that no play installs (`teamchat-admin`, which shadows the
    managed `/usr/local/sbin` link, and `agent-bus-install`) are issue #632.
- [ ] No MACHINE command outside the exemption list is on PATH under a name without `_`, on
  the host or in the ccy image, once the compatibility windows close.
- [ ] Every caller found by the inventory names the new command; no caller of an old name is
  left.

## Delivery & Milestones

- Plan filed with its inventory and two reviews (`subagent-reports/`).
