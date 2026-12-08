# Plan 00266: seat restart after reboot

**Status**: In Progress (Tasks C.2 and C.3 are built and await the host deploy and a live reboot; Phase A's A.1-A.7 and the security reviews' fixes are built and await the host deploy; Phase B: B.1-B.7 built with their review findings fixed, B.8 built with its review findings fixed (ccy 3.124.541, container 2.84.540, merged with F44 a4526048e; the stat-error sweep merged with F44 90f24cd44 at ccy 3.124.651, container 2.84.651; at F44 6bbab2fb8 B.4's record was joined with Plan 00265's issue 444), one owner question open under B.8, one under B.4 (issue 444) and one under A.7 (v1's agent-bus-claude); Task C.4 after C.2 ships, by the coordinator's decision of 2026-11-26 19:01Z, journal 191831Z, which the owner may reverse)
**Created**: 2026-11-26
**Owner**: dev
**Priority**: High (Phase A is a security gap)

## Overview

After the nightly host reboot, the dev LXC containers and the Claude seats inside them do not
come back. The owner asked for three things. First, a host-level snapshot of which LXC
containers were running at reboot, and a start of exactly those (not autostart for all).
Second, a way to restart the Claude sessions inside them. Third, a judgement on whether
"each seat knows its own startup command" is safe.

The design reads the code to answer that last question. A stored free-form command is the
hazard, so the restart must be rebuilt from a structured record whose every field is
validated. `ccy-sessions restore` is already close to that, for ccy and for host `cc`
sessions. The research found something more urgent. A container can write files in its
checkout that the host launcher applies on the next launch without asking, and one of them
can widen the container's own mounts. That is closed first, as a class, by Defence Before
Fix.

The full findings, each with file and line, are in [DESIGN.md](DESIGN.md).

## Goals

- A container session can never cause code to run on the host through anything its checkout
  holds, at an attended launch or an unattended restore.
- Every field a restore replays is validated against a fixed rule. No field is executed as
  given.
- A host `cc` seat resumes its seats' conversation on restore, as a ccy seat does.
- After a reboot, the LXC containers that were running, and the member sessions that were
  active, are started again. Nothing else is started.

## Non-Goals

- Autostarting every LXC container.
- A free-form "startup command" stored per seat.
- Switching a session's sign-in token (Plan 00146).

## Tasks

### Phase A: checkout content the host applies (security; Defence Before Fix)

- [x] ✅ **Task A.1**: Name the class "host launcher applies container-writable checkout
  config". Write its detector, prove it red on `.claude/ccy/mounts` and the compose start,
  and sweep for every other instance. **Built:** `ccy-host-applies-checkout-config` and
  `project_checkout_config_pin`; the sweep's `.last-launch.conf` is fixed (ccy 3.124.107), host
  git is Task A.6, host `cc` is #445 ([PHASE-A-BUILT.md](PHASE-A-BUILT.md#task-a1-the-class-and-its-detectors)).
- [x] ✅ **Task A.2**: Make `.claude/ccy/mounts` an allowlist. Require approval of a changed
  file at an attended launch, with the approved file's hash kept outside the checkout. An
  unattended restore refuses a changed file. **Built:** `src-go/internal/checkoutpin` and
  `ccy-teams approve mounts` ([PHASE-A-BUILT.md](PHASE-A-BUILT.md#task-a2-claudeccymounts-as-an-allowlist)).
- [x] ✅ **Task A.3**: Under restore, `--compose start` refuses a compose file whose hash differs
  from the one recorded at the attended launch. **Built:** `ccy-teams internal checkout-pin compose` ([PHASE-A-BUILT.md](PHASE-A-BUILT.md#task-a3-the-compose-start-under-restore)).
- [x] ✅ **Task A.4**: Derive the record's `launcher` from its prefix (a fixed table), never
  executing a recorded path. **Built:** `registry.Launcher` and `project_record_launcher_exec`
  ([PHASE-A-BUILT.md](PHASE-A-BUILT.md#task-a4-the-records-launcher-from-a-fixed-table)).
- [x] ✅ **Task A.5**: Replay arguments through an allowlist of the launcher's own flags. No
  unknown flag, and no word after `--`, for cc above all. **Built:** `registry.ReplayRefusal`
  ([PHASE-A-BUILT.md](PHASE-A-BUILT.md#task-a5-the-replay-allowlist)).
- [x] ✅ **Task A.6**: Git that our tooling runs on the host in a checkout a container mounts
  starts no program that checkout's `.git/config` or `.git/hooks` names. **Built:** gitx's
  hardened `command` and `checkedRun`, `project_git_unhardened` and `ccy-host-git-unhardened`
  (ccy 3.124.128, container 2.84.111; [PHASE-A-BUILT.md](PHASE-A-BUILT.md#task-a6-git-in-a-mounted-checkout)).
- [x] ✅ **Review findings 2 and 12**: a replayed word ending in `;` no longer ends a tmux
  command; a value flag before `--` is refused on replay. **Built:** `tmuxccy.commandWord`,
  `project_tmux_command_word` and `tmux-command-word-unescaped` (ccy 3.124.129;
  [PHASE-A-BUILT.md](PHASE-A-BUILT.md#security-review-findings-2-and-12)).
- [x] ✅ **Task A.7** (#445, the owner's decision of 1 Dec: pin, #445's option 2; journal 2026-12-01): host `cc` starts as
  normal unless the checkout's hook settings (`.claude/settings.json` and
  `.claude/settings.local.json`, which cc loads the same way, so #445's list widens to it), its MCP list (`.mcp.json`) or its `CLAUDE.md` files changed
  since last approved; then it refuses, shows the diff, and names the one host command that
  approves it. Unconditional: every checkout may be mounted in a ccy container (the owner:
  "any repo can be run from cc or ccy"), so nothing tries to detect a mount. Built on the
  checkoutpin store and approval screens. Git a person runs in a checkout stays #445's open
  half. **Built:** `checkoutpin.CheckClaudeConfig` (A1-A5: the six files and their `@` imports,
  the approved content kept beside the digest for the diff), cc-claude's C8 (both cc launch
  paths, so attended, `--teams` and restore), `ccy-teams approve claude-config`, rule
  `project_claude_start_unpinned` ([GoProjectRules.md](../../GoProjectRules.md#project_claude_start_unpinned));
  takes effect with the queued `play-claude-yolo.yml` run. Its review's fixes (B1, B2, S1-S3)
  are in; reports in [subagent-reports/](subagent-reports/261203-review-a7-correctness.md).
- [x] ✅ **Task A.7, extended** (the owner's decision of 3 Dec, question Q10, verbatim: "1 is
  fine - though we do need to make sure we have a clear and human friendly escape hatch here";
  journal 2026-12-03): the approval also covers the programs the settings run from inside the
  checkout (hooks, the status line, MCP servers: A7), everything under `.claude/hooks|rules| agents|commands|skills/` and every CLAUDE.md in a sub-folder (A8), and `wsi-claude-process`
  starts claude through cc-claude, in its own folder. **The escape hatch** (A6): a refusal lists
  the changed files in words, each with what it is, and the one command,
  `ccy-teams approve claude-config <checkout>`; the approval lists them, shows the changed lines
  when asked, then asks `[y/N]` and records only a yes. **No one-off "start anyway"**, judged
  unsafe: it runs exactly the unread files an approval would, with nothing recorded, so it is
  the approval minus the record and the look; a flag on `cc` would be replayed by restore
  (A.5's allowlist would have to know it), and a variable would outlive the one start it was
  meant for. **Built:** `checkoutpin` A6-A8, the semgrep rule `host-claude-unpinned`
  ([QA.md](../../QA.md#host-claude-unpinned), red on `wsi-claude-process:144`), ccy 3.124.600.
  Every checkout is asked about once more after the deploy (the digest covers more).
- **A.7's known limits** (settled by the seat, journal 2026-12-03): (a) the hooks daemon each
  hook runs (`.claude/hooks-daemon/`: `init.sh`, the relay binary and venv under `untracked/`)
  is not pinned, issue #508. Measured: some 20,000 files and 350 MB, 0.8 s more per check
  (warm) and the approval's kept content would grow by the same 350 MB; git object ids are not
  sound (the index sits in the same writable checkout, and host git there runs its config); and
  the hooks reach the daemon through sockets under `untracked/` that a container can answer, so
  no file pin closes it. (b) The pin is judged at the start only: a covered file changed while
  claude runs (claude and both status lines read again) is not caught, nor is a CLAUDE.md in a
  nested checkout, nor imports above the checkout or through a link, issue #507.
- [x] ✅ **Owner question Q11, decided** (3 Dec, option 1; verbatim answer in journal
  2026-12-03): a `cc --teams` seat's restore refuses until its checkout's changed files are
  approved, listing them in words with the approve command (a46c743ed). The branch review's fixes (reports
  `subagent-reports/261203-w266pin2-*`): the import bound counts imports only, a program's bare
  argument (`bash stop.sh`, an MCP server's `server.js`) is covered, `$CLAUDE_PROJECT_DIR` is read
  as the checkout's own folder (a space in its path no longer splits it), a refusal with no file
  listed says why, `run.bash`'s log sanitiser starts claude through cc-claude (the semgrep rule's
  scope now holds `run.bash` and more wrapper forms), and the speech-to-text test can no longer
  reach a host's real cc-claude.
- [ ] ⬜ **Owner question (A.7, Defence Before Fix):** `files/opt/claude-yolo/optional/agent-bus/agent-bus-claude:99`,
  v1's member-kit launcher, starts claude with no approval check; the rule `host-claude-unpinned`
  leaves `files/opt/` out of scope. Routing it through cc-claude would break the LXC and VM
  members it runs in, which have no `/var/local/claude-code/`. (1) leave it until Plan 00282
  removes v1 (the seat's recommendation), or (2) fix it now and bring `files/opt/` into scope.
- [x] ✅ **Review 5, owner question 1** (#471; the owner chose 1a): `project_git_unhardened`
  tells `rev-parse --git-dir` (a query) from git's own `--git-dir` (a repository choice), with
  red and green fixtures, and the prompt's git answers `--git-dir` and `--git-common-dir` from
  the repository it pinned. **Built:** gitx's `revParseOperand` and the rule's catalogue entry
  ([GoProjectRules.md](../../GoProjectRules.md#project_git_unhardened)).
- [x] ✅ **Review 5, owner question 2** (#471): `project_child_exit` was stricter than its purpose
  for `git-prompt-git`, whose spec makes git's exit code its own
  ([review](subagent-reports/261202-review-child-exit.md)). Decided by the owner's standing rule
  of 2 Dec, "We should always fix a stricter than purpose problem" (source recorded on #471).
  **Built:** `term.PassThrough`, which the rule allows only in `internal/promptgit` and
  `internal/vmtest` ([GoProjectRules.md](../../GoProjectRules.md#project_child_exit)).
- [x] ✅ **Review 5, owner question 3** (#471; the owner's answer of 2 Dec 18:34Z, recorded on
  #471, taken by the coordinator as option 2): the host's git logins reach only a remote the host
  names. Trusted set: the root-owned `/etc/git-trusted-remotes`, written by
  `play-git-configure-and-tools.yml` from `git_trusted_remotes`, plus this repository's own ssh
  remote; the checkout's config cannot extend it. The gate is in git's own run, not a read before
  it: ssh behind a shell gate on the host, port and path git asks for, the host's credential
  helpers only under `credential.<trusted URL>.helper`; any other https remote is fetched with
  no login, any other ssh remote refused, local and file:// stay refused. The prompt fetch is
  bounded (`FetchBound`). The question of a hooks-daemon rule for changes arriving from a remote
  was not part of the answer and is not built. **Built:** gitx's `trusted.go`,
  `project_git_unhardened`'s login check ([GoProjectRules.md](../../GoProjectRules.md#project_git_unhardened));
  decision, measurement and residuals in
  [subagent-reports/261202-q3-trusted-remotes.md](subagent-reports/261202-q3-trusted-remotes.md).
  **Its review's fixes** (ccy 3.124.202): the gate judges where ssh really connects (the ssh
  command's own `-p`, `-l`, `-o HostName/Port/User`; `ssh.github.com:443` is `github.com`);
  https runs verified and unresolved unless the host's own config says otherwise, a checkout's
  URL-scoped `http.*` or own CA refuses the fetch, and the `GIT_SSL_*`/curl-trace variables are
  removed; a bad list trusts only the built-in remote, says so in every refusal and failed
  fetch, and is never read by a verb that reaches no remote; the play derives the default list
  from `github_accounts` (users, organisations they administer, alias hosts) and asserts each
  `git_trusted_remotes` entry is a forge then `org/*`, `org/name*` or `org/name`. The owner
  answered Q13 "trust by org", then "I'd suggest trust can be org/\* or org/name\* or org/name"
  (#471): gitx matches the three forms, the name prefix within one path segment and for ssh
  only; the play refuses an https `org/name*` ("list each https repo, or use org/\*": git's
  credential match cannot say a name prefix, and a helper wrapper waits for a real need).
  Choices in the journal entry of this review and in the 3 Dec entries. **The second
  review's fixes** (ccy 3.124.213): https also runs unproxied (`http.proxy` and
  `remote.origin.proxy` pinned), and a checkout's `remote.<name>.proxy` refuses the fetch.
  **The third review's fixes** (ccy 3.124.230): no cookie jar (`http.cookieFile` empty, `http.saveCookies`
  false, a URL-scoped one refuses the fetch), an inherited `GIT_CONFIG_PARAMETERS` (which git
  reads after the gate's own command-scope pairs) is removed, and with no list on the host a
  failed fetch names the file and the play; report
  [subagent-reports/261202-qa-review-trusted-remotes-3.md](subagent-reports/261202-qa-review-trusted-remotes-3.md).
  **Decided by the owner (Q14, "1"):** that refusal is a read before git's own, so a container
  rewriting `http.<url>.sslVerify` in between would still win; so the prompt's background fetch
  gives no checkout's https remote the host's logins (every checkout may be mounted; nothing
  detects a mount) and uses ssh keys only, saying so when an https fetch fails (gitx T6,
  promptfetch F10). **Decided by the lead (3 Dec, engineering, reversible):** (a) the other host
  fetches (run.bash's checkout gate, `FetchUpstream`; the watch list's `FetchAll`, whose clones
  sit under `untracked/` in a checkout a container mounts) get the same rule, no https logins,
  as a follow-up task by Defence Before Fix, not on this branch; (b) automatic trust stays each
  account's own user and administered organisations, the owner's "trust by org" and the three
  forms being read as the explicit `git_trusted_remotes` entries. An older `org/` entry is read
  as `org/*`, so no host_vars edit is needed.
- [ ] **Task A.8 (follow-up of Q14)**: give `FetchUpstream` and `FetchAll` no https logins either
  (the lead's decision (a) above), by Defence Before Fix: name the class (a host fetch handing
  https logins to a checkout a container can rewrite), a detector, then the fix, test first.

### Phase B: host cc seats and field validation

- [x] ✅ **Task B.1**: Resume by seat record for cc seats. **Built** (ccy 3.124.422): a seat
  record names its launcher (`"launcher":"cc"`, absent for ccy), `bySeats` takes a cc record
  and resumes only a cc seat record's conversation (`CaseOtherLauncher` names the other launcher's
  command), rule `project_transcript_launcher`.
- [x] ✅ **Task B.2**: In `judgeRestore`, validate the checkout (a real git work tree, not a
  link, not at or above `$HOME`), the token (a pool name, never a path) and the seats
  (declared for this machine, of the record's kind).
  - [x] ✅ Checkout and token built (ccy 3.124.424): `planRestore` asks `recordRefusal` first,
    so restore, `--check` and `declare` refuse `checkout-refused` and `token-not-a-name`.
  - [x] ✅ Seats built (ccy 3.124.428): each `--teams` seat of a teamchat record must be one of
    its checkout's pool seats of the record's kind (`seatsRefusal`: `seat-not-declared`,
    `seat-wrong-kind`); a team named alone needs a pool seat of that kind. An agent-bus team is
    not judged (v1 has no pool).
- [x] ✅ **Task B.3** (issue #431): a restore never starts a record fresh while its checkout
  records a conversation under another session name that no registry record owns (a rename
  leaves one); `conversation.StartPlan` refuses and names the repair. Rule
  `project_start_decision`. Detail and repairs:
  [subagent-reports/261126-issue-431.md](subagent-reports/261126-issue-431.md).

Issue #448 and the owner's directives with it (1 Dec, relayed by the coordinator) add B.4-B.8.
Each defect goes by Defence Before Fix.

- [ ] ⬜ **Task B.4** (#448 defect 1): a host `cc --teams` seat's record restores.
  `transcript.Dir` already finds a cc transcript under `~/.claude/projects/`; the gap is the
  seat-record path, which hardcodes `KindCcy` (`seatrecord.go` near lines 411 and 435) and the
  `.claude/ccy/seat-conversations` store. A record that cannot restore stops holding its seat,
  so the per-minute sweep frees it after a reboot. With B.1.

  - [x] ✅ First half built (ccy 3.124.422): host cc's end (`cc-run`, every status, a reboot's
    SIGTERM included) writes its seats' records as cc's; `SeatRan`, `TranscriptOf` and
    `seats conversation --set` read the launcher. A cc record whose checkout's claude
    configuration is unapproved (A.7) is refused by restore and `--check` as
    `claude-config-unapproved`, naming `ccy-teams approve claude-config <checkout>`.
  - [x] ✅ Second half built (ccy 3.124.423): `ccy-teams seats sweep` releases, with its notice
    and the reason on its line, a seat whose hold predates this boot, whose session's keeper is
    not running (a lock the probe will not open keeps it), and whose record
    `conversation.StartPlan` refuses (`seatsweep.Judge`, the `sweep.Stranded` seam). A cc record
    refused only for unapproved claude configuration keeps its seat: approving it restores the
    session. The boot time has one reader, `internal/boottime`.
  - [x] ✅ Review findings of f08302e80..9013eee28 fixed (ccy 3.124.427): the sweep asks the
    checkout and token refusals restore asks (`registry.CheckoutRefusal`,
    `registry.TokenNameRefusal`); a marked record whose seats ran the other launcher is refused;
    `seats conversation` answers for and repairs a cc seat (rule `project_transcript_launcher`,
    second shape); `cc-run` exits with claude's status and says a failed sync.
  - [x] ✅ Review of dc38de486..f40849da3 (reports `261203-correctness-review-phase-b-4.md`,
    `261203-qa-review-phase-b-4.md`), fixed in ccy 3.124.429: `seats conversation` with no seat
    record asks both launchers (`conversation.ForSeats`); the seat check's untested paths have a
    test; docs name the unjudged case of `seat-not-declared` and cc-run's exit status.
  - [x] ✅ From that review: the seat sweep asks the restore's own seat check, now one package
    both call (`internal/teams/seatdecl`), so it frees the seat of a record a restore refuses as
    `seat-not-declared` or `seat-wrong-kind`, and keeps it when the seats cannot be judged; a
    pool seat name that is no seat handle is an error, no longer skipped.
  - [x] ✅ `transcript.For` read any stat error as "not there", so `RepairLauncher` could take an
    unreadable transcript for an absent one. Class "a stat's error dropped and taken for
    absence": rule `project_stat_error_dropped` (red on its fixture, green after). **Decided**
    (the coordinator, option b): a separate worker sweeps all 49 findings, registers the rule and
    fixes `transcript.For` after this branch lands. Done on `ci/266-stat-sweep` (ccy 3.124.573,
    container 2.84.573): all 49 findings fixed test first (five groups, reports
    `subagent-reports/261203-stat-sweep-A.md` to `-E.md`), the rule registered and blocking, 0
    findings in both modules, `transcript.For` fails on a transcript it cannot read, and its four
    call sites in `internal/conversation` no longer fold that error into "no transcript" (the QA
    review's blocking finding; `transcript.ErrAbsent`, `fsx.Absent`). For the owner (journal of
    the sweep): `vmtest`'s `readable`, a yes-or-no with about 20 callers, satisfies the rule in
    form only and may be a false alarm; two stats only a race reaches have no test. The two
    follow-up classes are the next item.
  - [x] ✅ Defence Before Fix follow-ups of that sweep, on `ci/266-stat-sweep-2` (ccy 3.124.591,
    container 2.84.591; DBF report `subagent-reports/261203-dbf-report.md`). **Class 1**: the
    rule now also flags a stat whose error is only compared with `err == nil` (the shape of
    `isRegular` and `isDir` in `ftpcamera/sort.go` and `vmtest/lab.go`); red first, then 61
    findings (56 in `src-go`, 5 in `src-go/qa`) plus one under the `tuwunel` build tag, all fixed
    test first in five groups (`261203-stat2-group-A.md` to `-E.md`); bool helpers now return the
    failure, `ccyenv.InContainerAt` returns `(bool, error)` and `ccyenv.InContainer` refuses (is
    true) when `/workspace` cannot be looked at, `term.FileIsTerminal` asks the terminal when
    `/dev/null` cannot be looked at. **Class 2**, "a caller folds a distinct error into one"
    (the shape that kept `transcript.For`'s defect alive in `conversation`): rule
    `project_error_folded_to_absence` (an `if err != nil` whose body says a thing is absent while
    it never examines the error), red on its fixtures (the originating shape) and on the history
    (`5f561ee8c^`: four findings, the sites named above), 54 findings in the first sweep: 46 fixed
    in the code test first in four groups (`261203-fold-F1.md`, `-F2.md`, `-f3.md`,
    `-group-F4.md`), six that were the rule's own gaps (a generic `errors.AsType` call, a usage
    text counted as a claim) fixed in the rule with a fixture each, and two left, the pair in
    `keeper/seats.go`. The rule is defined and tested but
    **not registered in `All()`**: `keeper/seats.go:234` publishes the report code `missing` for
    any failure to watch the desired directory, which `membership_test.go` pins as the contract
    of B 2.10, so a new code is the owner's decision (below). What no analyzer can express about
    the class: a branch with no absence word (a silent `return false`), a message built by a
    function, an error examined only to pick another type while the rest still folds (`reread`).
  - [ ] ⬜ Owner decisions from those follow-ups: (1) register `project_error_folded_to_absence`
    (add it to `All()`, 86 rules) once `keeper/seats.go:234` and `:254` publish a refusal code
    that is not `missing` for an unreadable or unwatchable desired file (proposal: `unreadable`
    in `state.desiredCodes` and `wire.desiredOf`, a contract change; an older reader refuses it);
    (2) `vmtest`'s `readable` (above); (3) the stats through a function value (`qa/docs/links.go`
    `g.env.Lstat`, `nvidiastatus`' `env.Stat`) are outside what the analyzer can see.
  - [x] ✅ Merged with F44 90f24cd44 (ccy 3.124.651, container 2.84.651): every registered rule,
    `project_stat_error_dropped` among them, finds nothing in either module; class 2 found one
    new instance in F44's `qa/plandrift` (a failed resolve of origin/HEAD's target said as "does
    not exist"), fixed test first (`TestAFailedResolveOfTheDefaultIsNotAbsence`), so the
    `keeper/seats.go` pair is again its only finding.
  - [x] ✅ Merged with Plan 00265's issue 444 (F44 6bbab2fb8, ccy 3.124.518, container
    2.84.518), which built the same record: one record (`"launcher":"cc"` plus the directory cc
    ran in; a `"kind":"cc"` record is still read), one writer, one reader (`ForSeatsIn`).
    Decisions in journal 2026-12-03 `084903Z-decision-8c6724.md` and `085205Z-decision-063f06.md`.
    Review (`261203-f44-merge-correctness-review.md`, `261203-f44-merge-qa-review.md`) fixed: a
    restore of a cc session run below its checkout's top reads its seats' records in the
    checkout; a linked checkout finds a host transcript under its resolved path; the launcher
    key's refusals tested; `seats conversation`'s usage names cc (ccy 3.124.519, container
    unchanged: no image source changed).
  - [ ] ⬜ Known, not built: `seats conversation` (query and `--set`) works at the checkout's
    top only, so a cc seat that ran in a subdirectory cannot be queried or repaired there, and a
    `--set` rewrites its directory to the top. Nothing in app.go's cc-run wiring
    (`SyncSessionIn(KindCC, ...)`) is tested past the `Verbs` seam.
  - [x] ✅ Coordinator's ruling (a): a plain host `cc --teams` whose seats have no record starts
    a new conversation, as F44 did: its reader is `conversation.ForSeatsRecordedIn` (the seats'
    records only); a restore keeps `ForSeatsIn`'s session-record fallback. Test
    `TestAPlainHostLaunchWithNoSeatRecordStartsFresh`, red first (it was refused as no
    transcript).
  - [ ] ⬜ **Waits on the owner** (issue 444, on their list): whether a never-used host seat should
    refuse instead of starting fresh. Not built until they answer.
  - [x] ✅ Coordinator's ruling (b), accepted: ccy 3.124.515 to 3.124.517 (`DisallowUnknownFields`)
    refuse a record carrying `"launcher"` as not a seat record. That fails closed (a refusal,
    never a wrong conversation), and one deploy brings every reader to the same version.

- [x] ✅ **Task B.5** (#448 defect 2): a hold by an earlier-named session for the same seat (a
  rename, as ccy 3.124.55's session-name change made) is recognised as that seat's, and released once proven dead, so
  the renamed launch is not refused by its own predecessor. **Built** (ccy 3.124.493, container
  2.84.492): a take whose seat is held by another session asks `seat.Successors` (the registry's
  `RegistrySessions.Succeeds`, by `seatdecl.Renamed`: same launcher, same resolved checkout,
  both records naming the seat); when it is the taker's earlier name and its keeper does not hold
  the seat lock, the holding is released and the take goes on. Not a defect class of its own: the
  seat store had no notion of a rename, so there is nothing a detector could look for.
  Review fix (report `261203-correctness-review-phase-b-5.md`, finding 1): a rename needs the
  earlier name to predate the seat naming (`sessionname.Predates`, N8), so two copies of one seat
  (a restorable or starting session and a second launch) are never taken for a rename; tested
  through the real registry and seat store (`TestATakeReleasesOnlyAHoldUnderAnEarlierName`).
  Review fix (finding 4, ccy 3.124.503, container 2.84.503): a rename the session records cannot
  tell is refused as held (`ErrHeld` with the cause), so the launchers still give the ways on.

- [x] ✅ **Task B.6**: a seat-held refusal says in plain words which session holds the seat,
  how to reach it (the tmux session and its attach command), and to run from the checkout; not
  only an exit code. **Built**: the ways on of every seat refusal (`seatchoice.WaysOn`) name the
  holding session, the tmux session it runs in with the attach a person types
  (`tmuxccy.AttachLine`), and `cd <checkout>` before `ccy-sessions` and its restore.

- [x] ✅ **Task B.7**: a visible "starting up" seat state, so nobody starts a second copy of a
  seat while one is starting. **Built** (seatchoice S10): a held seat whose keeper is not running
  yet and whose take is under `StartingWindowMS` (10 minutes) old reads "Starting up in session
  X (it took the seat ...): wait for it, then re-attach it" in the chooser and every seat
  refusal, whose way on says not to start another copy; `system.PoolState` carries the hold time
  and whether the keeper runs. The take still refuses the second copy (ErrHeld).
  Review fix (findings 2 and 3, seatchoice S11): a hold from before this boot, after now, older
  than the window or of no known time is "Not running, held by session X: restore it", and its
  way on is the restore alone, with no tmux attach; the chooser and the launch refusals read the
  boot time (`boottime.ReadMS`).

- [ ] ⬜ **Task B.8**: a recent-seats command that lists the seats last run here and resumes the
  chosen one with its own launcher (ccy or cc) and its recorded conversation. **Built**:
  `ccy-teams seats recent` (`teams.SeatRecent`) lists this checkout's pool seats of both kinds
  that last ran here (`conversation.SeatRan`, as the chooser reads it), newest first, each as
  `seatchoice.Row` with its launcher, in a picker under a heading; a free seat picked is exec'd as
  `<launcher> --teams <seat>@<team>` in the checkout, whose plain launch resumes the recorded
  conversation. A held seat is never started: picking it prints its ways on (re-attach, or the
  restore of a session not running, S11) and exits 75. Nothing printed names a seat to type
  (`project_seat_number_text`); with no terminal the list goes to stdout and nothing starts. The
  restore's refusal of a host seat now names `ccy-teams seats recent` as its way on.
  Review fix (reports `261203-correctness-review-phase-b-8.md`, `261203-qa-review-phase-b-8.md`):
  the launcher is the installed one (`registry.LauncherOf`), since `ccy` and `cc` are shell
  aliases; `project_seam_commands` now flags a bare `ccy` or `cc`. A seat is listed only for its
  own launcher's record, and a host seat with nothing to resume gets the gone-transcript way on.

  - [ ] ⬜ **Owner question** (from the QA review): the `transcript.For` stat-error sweep above was
    deferred by the coordinator's decision; leaving a known instance is the owner's call under
    Defence Before Fix. Raised with the coordinator.

- [ ] ⬜ **Task B.9**: A restored ccy seat on a desktop uses the SSH agent already running in the
  owner's session, instead of stopping at `ssh-add`'s passphrase prompt. Owner's decision (7 Dec,
  questions room, verified): "keep the desktop restrictions. SSH agent that is running shoudl be
  useable for a restarted seat, but beyond that there should be no plain text SSH passwords
  anwyhere on the laptop". So the restore-only passphrase file of Plan 00135 Task 6.2 stays
  server-only, and nothing writes a passphrase to disk on a desktop. Background: Plan 00135's
  DONE-DETAIL.md Phase 6 and Task 6.2 (the server-only restore passphrase); on a desktop the ccy
  launcher prompts at `ssh-add`, and the container entrypoint prompts too for mounted key files
  when no agent is forwarded (with a forwarded agent it skips `ssh-add`). Acceptance: after a reboot and login, a restored desktop
  seat reaches its session with the keys from the running agent and no prompt; with no agent
  holding the key it still waits at the prompt; a test proves no passphrase file is read or
  written on a desktop profile.

### Phase C: LXC containers and member sessions

Owner (26 Nov): log what command starts each LXC seat and replay it; the threat model for LXC
is hardened later. The full route, sign-in and claude-lookup decisions (the supported route is the
`teamchat-admin lxc start --member` session unit; sign-in is the container user's own login; the
claude and node lookup runs at every start and is never frozen) are in
[PHASE-C.md](PHASE-C.md#lxc-seat-route-sign-in-and-claude-lookup). For LXC only, each seat's record is
the way in, the directory and the in-container launcher, written by the launch into a host-owned
file and replayed on restore; the Phase A and B validation is owed for LXC, recorded as owed, not blocking.

- [x] ✅ **Task C.0**: How an LXC seat starts and signs in: answered above.

- [ ] ⬜ **Task C.1**: Owner ruling, given 26 Nov: seats in LXC come back after a reboot, which
  reverses Plan 00257 Task B.12, "no LXC member session starts with its container", for the seats active at
  shutdown. Recorded; nothing more to decide.

- [ ] 🔄 **Task C.2**: `teamchat-admin lxc reconcile`, plus a root unit from
  `play-teamchat.yml` that calls it (decided below; the first draft named
  `play-lxc-install-config.yml`). The interface was agreed 26 Nov with a seat whose
  host's own IaC already starts the right containers at boot and after its maintenance runs.
  Detail (the record, the verb, the unit, tests, what was built, decisions and departures):
  [PHASE-C.md](PHASE-C.md#task-c2-detail). In short: `lxc reconcile` starts each recorded seat whose
  container runs and whose session does not, and never starts a container; a boot unit records the
  running containers at shutdown and starts exactly those at boot, then reconciles.

  - [x] ✅ The boot unit, its running-containers record and `teamchat_lxc_seat_restore_starts_containers` (built; [detail](PHASE-C.md#task-c2-detail)).
  - [x] ✅ **Decided:** a seat that leaves its team (`lxc apply --phase absent`) is a stop on purpose and leaves the started record ([detail](PHASE-C.md#task-c2-detail)).
  - [x] ✅ Whether the host's `lxc` package ships `lxc@.service` is checked, not assumed ([detail](PHASE-C.md#task-c2-detail)).
  - [ ] ⬜ Open, for C.3: after a boot start, the guest's systemd may not be ready when reconcile reaches it, so a seat may be `REFUSED`; the live reboot will show it.
  - [x] ✅ **Decided (26 Nov, the lead):** the variable is `teamchat_lxc_seat_restore_starts_containers` (paths rule D 3.1) ([detail](PHASE-C.md#task-c2-detail)).

- [x] ✅ **Task C.3**: verify-restore reports the LXC set. **Built (26 Nov):**

  - The boot unit's verb (`lxc boot`, or `lxc reconcile`) ends by writing
    `/var/lib/teamchat-status/lxc-set.json` (`lxcset`, root 0640 to the owner group, with the
    boot id): `_lxc-running.json` against the containers then, as `UP`, `DOWN <state|ABSENT>`,
    `UNRECORDED`, and `NO-RECORD` when the record was never written.
  - `ccy-sessions verify-restore` reads it, with no sudo, only where `teamchat-lxc-boot.service`
    is enabled (`systemctl is-enabled`, read as the user). It then prints `lxc:<c> RUNNING|NOT-RUNNING <state>|NOT-RECORDED`, `lxc NO-RECORD`,
    `lxc NO-STATUS` or `lxc STALE` after the session lines, whatever the sessions' half found.
  - `NOT-RUNNING`, `NO-RECORD`, `NO-STATUS` and `STALE` (another boot's status) fail. `--wait`
    looks again while the status is missing or stale. `NOT-RECORDED` is told on stderr and passes.
  - **Departures:**
    - The record and lxc-ls are root's, and verify-restore runs as the user (the self-update
      cycle runs it through runuser). So root writes the status file, which the owner group
      reads. A first build used a NOPASSWD sudoers rule for the owner group, which failed
      `installplay` and `qa-ansible`'s sudoers-rule. That rule is gone, and the play removes
      `/etc/sudoers.d/teamchat-lxc-check-running` where it was installed
      (subagent-reports/261126-task-c3.md).
    - The report is the set as the boot unit found it, not as it is when verify-restore runs.
    - A running container the record does not name passes. The boot unit promises at least
      the recorded set, and `lxc.start.auto` or a host's own IaC may start more.
    - verify-restore does not judge seats. `lxc boot`'s reconcile lines in the boot unit's
      journal do that, so the open item above (a guest not ready when reconcile reaches it)
      still waits for the live reboot.
    - A stale shutdown record (a shutdown whose record unit failed, leaving the one before)
      cannot be told from a fresh one. The status carries a boot id; the record does not.

- [ ] ⬜ **Task C.4**: a restarted LXC seat signs in from its team's own token pool, on the token
  it was on before. Asked for by another team's owner (26 Nov) for their containers, and agreed
  by the coordinator. Cleared to build (journal 191831Z); built after C.2 ships.

  - **The last-launch record:** the seat's launch writes, beside the record of its conversation,
    the token's pool name (a file's basename, never the secret, a descriptor or an inode) and its
    flags, checked against an allowlist. It sits in a host-owned or root-owned place, never in
    the checkout.
  - **The restart** reads that record and opens the named token from the pool inside the
    container (checked with that team: one token per file, `<team>_<name>.token`, under the
    agent user's `~/.claude-tokens/tokens/`, directories 0700 and files 0600, all owned by that
    user). It hands the token to claude through the root-written `/run` env file the seat unit
    already reads (that file is then 0600). The pool directory is recreated on every run of that
    team's play, so the record names a file, never a handle.
  - **Never a fallback:** a missing or emptied token is a refusal that names it. The restart
    never picks another token.
  - **Rotation** is deliberate only: a verb rewrites the record (that team prefers a command to a
    file). A restart never rotates.
  - **Sharing:** that team's owner has set no rule on two live seats using one token, so the
    design works either way. A rule, if one is wanted, is his to make.
  - **Later:** the same record is what a standalone cc/ccy would read. That is a separate plan,
    after batch 24 (agreed with the coordinator 26 Nov).

## Success Criteria

- [ ] A test plants each checkout-content change of Task A.1's class, and the launch and the
  restore both refuse it.
- [ ] A restore refuses a record with a launcher, flag, checkout, token or seat outside its rule.
- [ ] After a live reboot, the containers and seats that were running are back, and no others.

## Delivery & Milestones

- Design: [DESIGN.md](DESIGN.md), read in the code on 26 Nov.
