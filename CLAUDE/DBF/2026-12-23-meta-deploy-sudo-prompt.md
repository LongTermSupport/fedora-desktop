# Defence Before Fix report: a meta-deploy unit that reaches its own sudo prompt (issue #707)

## Specification followed

Defence Before Fix method specification `SPEC.md` 1.1.0, `DETECTOR-SPEC.md` 1.0.0 and
`TOOLING-SPEC.md` 0.2.0. The refresh script read all three from its cache. The project prompt
was the copy generated from that `SPEC.md`.

## Toolchain

- **Languages:** the class spans Go (`src-go/internal/metadeploy`, the batch runner) and Bash
  (`run.bash`, `CLAUDE/Plan/_planlib.inc.bash` and the plan scripts the batch runs). The guides
  used were `references/toolchain/go.md` and `references/toolchain/shell.md`.
- **Manifest declaration:** none for either language beyond `src-go/go.mod` and `.qa-versions`.
- **Entry point:** `scripts/qa-changed.bash` while iterating, and `scripts/qa-all.bash` (CI
  `.github/workflows/qa.yml`). Listing: `scripts/qa-gates.tsv`, the `CLAUDE/QA.md` gate table
  and rule sections.
- **Rule hosts used:** a semgrep rule in `.semgrep/bash-conventions.yml` (the `qa-patterns`
  gate, `scripts/qa-patterns.bash`) for the plan scripts, and a validation of the queue in
  `src-go/internal/metadeploy` (meta-deploy refuses the list before anything runs) for the
  queue's data.
- **Calibration:** the project recorded none for this class; the rule's scope is recorded as
  this remediation's decision (see Sweep and count).

## Defect and class

- **Originating instance:** on a host whose sudo needs a password, every `playbooks/...` entry of
  `CLAUDE/Plan/meta-deploy.list` asked for the password again. meta-deploy ran each one with
  `RUN_BASH_HEADLESS=0`, so `run.bash` took its attended single-play path
  (`run.bash:2347` to `run_playbook_with_issue_option`, `run.bash:1986-1991`), whose
  `sudo -k -n true` probe fails on such a host and adds `--ask-become-pass`. A batch of N
  playbook entries asked N times. The queue promises "no prompt beyond the run's (one) sudo
  priming", and the standing rule says no meta-deploy entry prompts the owner.
- **Class:** a unit that the meta-deploy batch runs unattended reaches a sudo or BECOME password
  prompt of its own on a host whose sudo needs a password, so the batch asks more than once.
- **Hazard:** the owner is asked for the password once per unit (or not at all, where the unit's
  prompt opens a terminal that nobody is watching), against the queue's promise and the "meta
  should not be interactive" rule; and any fix must not put the password anywhere an agent can
  read it.

## Rule

Two defences, each with its red commit, and the original fix in meta-deploy itself.

**`sudo-may-ask-in-unit`** (`.semgrep/bash-conventions.yml`, red in `0143d4aeb`): in a plan
script outside `Completed/`, `Cancelled/`, `Archive/`, journals and subagent reports, a `sudo` in
command position whose first word after it is not `-n`, `-S` or `-V`, and that is not a bare
`sudo -k`. Command position is the line start, after `;`, `&`, `|`, `(`, `!`, `{`, `$(` or `<(`,
after a shell keyword, `timeout N`, `env` or `command`, or after a quoted argument
(`best_effort_rm "label" sudo ...`). Its message names the fix: prime once and run root commands
as `sudo -n`, `-n` first. It is a regex, as the rest of the file is: a parsed rule over
`CLAUDE/Plan/` makes the gate refuse the two plan scripts semgrep's bash grammar cannot read
(`00256/probe-idle.bash` and `00276/_lightning-local-build.inc.bash`, a whole-file syntax error
each, seen when a parsed draft ran through the gate; issue #389).

**The queue check, M11** (`src-go/internal/metadeploy/list.go`): an entry that would run a plan
script whose header says it is "never queued in meta-deploy" is refused before anything runs,
naming its line and the script. That is the project's existing mark for an owner-run tool
(`CLAUDE/AgentNotes.md`: a step that asks "is an owner-run tool, run by hand in one line at a
terminal, whose header says it is never queued"); three scripts carry it today.

**Not caught, and why each is not a narrowing:**

- A sudo reached through a variable (`"${SUDO}" cmd`) or a wrapper function that calls it on the
  caller's behalf. The one sudo through a variable in the active plans is `plan_prime_sudo`'s own
  `"${PLAN_SUDO_CMD[@]}" -n` probes (`_planlib.inc.bash:377,389`; `git grep -n -E 'SUDO_CMD|\$\{?SUDO\}?[ "]' -- CLAUDE/Plan/` outside the excluded folders), and the search's D
  families, read, hold no wrapper that asks; a regex cannot follow a value or a call. In class and missed: recorded under Toolchain and detector gaps.
- A sudo in a Go command that a unit runs: the kit's `sudo.Ready` asks on the terminal after
  `sudo -n -v` and `sudo -n true` both fail (`vendor/.../sudo/sudo.go:86-110`), so after a lapse
  inside a long unit it would ask. In class and missed: recorded under Toolchain and detector
  gaps. No queued unit runs one today (E1-E4 below).
- `pkexec` and `su`, which ask in the same way. In class; none is in an active plan script
  (`git grep -n -E '\b(pkexec|su) ' -- 'CLAUDE/Plan/*.bash'` outside the excluded folders, read).
- A sudo in a file outside `CLAUDE/Plan/` (`files/`, `run.bash`, playbooks). meta-deploy runs
  those only through `run.bash`, whose BECOME question is the `changed-plays` referral below.

**The next wider rule considered:** a queue check that refuses a `changed-plays` entry, the one
entry kind still asking (once per changed play) on a password host. It is not built: refusing
the entry is option (a) undone before the owner has chosen among (a), (b) and (c). It goes to
the owner with that choice (Decisions referred to the owner).

## Proof

- **`sudo-may-ask-in-unit`:** the fixture `.semgrep/bash-conventions.bash` passes (31 of 31 rules,
  `semgrep --test`): 10 `ruleid` lines (bare, in `$(...)`, `-u`, in `if`, after a quoted label,
  `-u` with a later `-n`, `-v`, a quoted `"$(sudo ...)"`, a function body, under `timeout`) and
  12 `ok` lines (`-n`, `-n -u`, `-S`, bare `-k`, `-V`, quoted message, a string sent over ssh, a
  heredoc to a guest, multi-line usage text, the `plan_prime_sudo` body). On Plan 00055's
  `acceptance.bash` as it stands on F44 (the search's D1) it fires on all 12 sudo calls (lines
  192, 194, 224, 227, 429, 440, 446, 463, 480, 520, 522, 569). The gate run at `0143d4aeb` is
  red on 5 instances in 4 files of 625 scanned.
- **M11:** `TestReadListRefusesAScriptThatSaysItIsNeverQueued` (a script entry, a plan folder
  whose deploy says so, one whose acceptance says so) failed in `7e4c7fc29` with the error nil,
  and passes in the commit after it (M11's code, with this report); `TestReadListReadsTheNeverQueuedMarkOnlyInTheHeader` (the words
  below the header, a sibling script the folder does not run, "never queued" said of something
  else) passed in both.
- **The original fix:** its tests and code are one commit, `7a4a6d1b7`, so git holds no red
  commit for them; the red run was the tests failing to build on the undefined `SudoAsker`,
  `TTYAsker`, `Terminal` and `Env.Sudo`. The two defences above are what hold the class, and
  each has its red commit.

## Independent search

`CLAUDE/DBF/2026-12-23-meta-deploy-sudo-prompt-search.md` (commit `2c068b56b`), dispatched before
any fix and committed verbatim. It ran text searches over tracked files and read the call paths.
It found the four `run.bash` BECOME prompt sites (A1-A4), three cache-voiding candidates (B1-B3),
51 active `plan_prime_sudo` callers (C, one queued), six bare-`sudo` families (D1-D6), four Go
`sudo.Ready` users (E1-E4), and 24 queue entries that promise one priming.

- **Text search alone** found the `--ask-become-pass` sites, the 51 callers, the bare `sudo`
  lines and the queue's promise comments.
- **Reading alone** found which branch each entry takes (A2, A3), that `plan_ansible_playbook`
  fails rather than asks (N), that 00201's consent run waits on a tmux pane (D4), and that D3's
  `sudo` runs in a guest.

## Scope decision

The class sentence, unchanged: a unit that the meta-deploy batch runs unattended reaches a sudo
or BECOME password prompt of its own on a host whose sudo needs a password, so the batch asks
more than once.

Its parts, and what detects each:

- **A unit's own `sudo` that may ask:** `sudo-may-ask-in-unit`, a fixture line per form (Proof).
- **A unit that asks the owner by design (an owner-run tool) put in the queue:** M11, its tests.
- **A playbook entry's BECOME question:** the original fix; held by
  `TestPasswordHostAsksOnceForTwoPlaybooks` and `TestARealUnitReadsTheValueFromItsStdinPipe`.
- **A credential that is not fresh when a unit starts** (lapsed, or dropped by an earlier unit):
  the original fix's refresh before each plan or named script; `TestPlanScriptFindsSudoFresh`.
- **The `changed-plays` entry's BECOME question:** not detected and not fixed; referred.

Each finding of the search:

| Finding                                    | Verdict                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| ------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| A1, A2: playbook entries (21 promised, 2)  | In class. Fixed by the original fix: each runs as run.bash's unattended single play with the password fed on its stdin pipe.                                                                                                                                                                                                                                                                                                                                                                        |
| A3: `changed-plays` (queue line 396)       | In class. Referred to the owner.                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| A4: optional plays in `run_playbook`       | In class where reached: a `playbooks/` entry for an optional play takes A2 and is fixed; through `changed-plays` it is A3.                                                                                                                                                                                                                                                                                                                                                                          |
| A5: the main playbook                      | In class if queued: no entry runs it today, but a line `playbooks/playbook-main.yml` is a playbook entry (`list.go`, `unitName`), and a playbook entry is fed the password on its pipe (`batch.go`, `exec` with `playbook` true), so it is held by the original fix as A1 is.                                                                                                                                                                                                                       |
| A6: headless paths                         | Outside: the hazard is a prompt, and these paths ask nothing (read: `run.bash` headless branch feeds `--become-password-file -`).                                                                                                                                                                                                                                                                                                                                                                   |
| B1: `sudo -k -n true` voids the priming    | Overturned, by the manual's text as quoted, not by a run: sudo(8) on `-k`: "When used in conjunction with a command or an option that may require a password, this option will cause sudo to ignore the user's cached credentials ... and will not update the user's cached credentials." Unchecked here: the manual page is not installed in this container.                                                                                                                                       |
| B2: 00137 `acceptance.bash:219` `sudo -k`  | In class for later units (a plain `-k` drops the cache). Fixed by the per-unit refresh (`TestPlanScriptFindsSudoFresh`). Inside its own script it is deliberate: what follows uses `sudo -n` to judge a grant.                                                                                                                                                                                                                                                                                      |
| B3: the timestamp lapses in a long batch   | In class. Between units: fixed by the per-unit refresh; playbook entries are fed, so no lapse reaches them. Inside one long plan script: `sudo-may-ask-in-unit` makes each root command `sudo -n`, so a lapse fails the step instead of asking.                                                                                                                                                                                                                                                     |
| C: 51 `plan_prime_sudo` callers (1 queued) | In class. Fixed by the per-unit refresh: `plan_prime_sudo` probes `sudo -n -v`, then `sudo -n true`, and returns on either (`_planlib.inc.bash:377-392`), so on a fresh credential it never reaches its `sudo -v`. One answer for all, by pattern; `00282/triage.bash` (the queued one) and 00161 were read individually. Unchecked on a host: that the refreshed credential is the unit's under sudo's `tty_tickets` (meta-deploy and the unit share the terminal); no password-host run was made. |
| D1: 00055 `acceptance.bash` bare `sudo`    | In class. Fixed individually in `a9e9a3b10`: `sudo -n` throughout, as its `have_lxc` gate already requires; the rule's red proof.                                                                                                                                                                                                                                                                                                                                                                   |
| D2: 00235 `old-range-steps.bash`           | In class. Fixed individually in `a9e9a3b10`: `sudo -n`; every caller primes first.                                                                                                                                                                                                                                                                                                                                                                                                                  |
| D3: 00246 `x30-lab.bash:471`               | Outside: the `sudo cat` is text in a quoted heredoc that `gssh` sends to the lab guest (lines 465-476); the hazard is a prompt to the owner on the host, and the guest's sudo has no terminal of the host's to ask on. The rule reads no heredoc body; fixture case.                                                                                                                                                                                                                                |
| D4: 00201 `acceptance-consent.bash`        | In class: its `cc --teams` can stop for a person to type sudo's password in a tmux pane. Its header says it is never queued, and M11 now refuses any entry that would run it.                                                                                                                                                                                                                                                                                                                       |
| D5: `sudo -u` drop-user sandboxes          | In class: 00063 and 00073's `drop_run` fallback (`sudo -u USER`) asks as any other sudo when the caller is not root. Fixed individually: `sudo -n -u`. The search's guest-only installs: 00246 `x30-guest.bash:131` and 00268 `repro-guest.bash:81,83`, fixed individually: `sudo -n` (the first runs as root, the second over ssh with no terminal, where a prompt could only hang).                                                                                                               |
| D6: a Cancelled folder                     | Outside: the hazard is a prompt in a unit meta-deploy runs, and it cannot run one from here. An entry is a plan folder or `<folder>/<script>.bash`, one level under `CLAUDE/Plan/`, so `Cancelled/00066-…/triage.bash` is refused as "is not an entry" (`list.go`, `unitName`). Outside the rule's scope for the same reason.                                                                                                                                                                       |
| E1-E4: Go `sudo.Ready` users               | In class: `Ready` asks on the terminal when `sudo -n -v` and `sudo -n true` both fail. Held between units by the per-unit refresh, as C. A lapse inside a long unit that runs one is missed: recorded as a detector gap.                                                                                                                                                                                                                                                                            |
| Queue promise comments (24)                | The preamble of `meta-deploy.list` says what the one question is and that `changed-plays` still asks once per changed play until the owner rules; the `changed-plays` entry's description says so; `lxc-podman-proof.bash`'s header claim is made true.                                                                                                                                                                                                                                             |

The clause each decision relies on, verbatim. For every Outside row, clause 3.3 Part B: "Can the
[Practitioner] write down why the [Hazard] cannot arise in the code being excluded? If they can,
the exclusion is a [Narrowing], it is theirs to make, and they record that sentence." Each Outside
row's sentence is the hazard's, never the absence of an instance. For the rule's misses, clause
3.1: "If an independent search finds [Instances] the [Rule] missed, the [Class] was drawn too
narrowly and the [Rule] MUST be widened until it catches them." The rule was widened, during its
drafting, to catch D1's `"$(sudo ...)"` lines and D5's `sudo -u`, which a first draft missed; the
misses that remain cannot be expressed by this detector (Toolchain and detector gaps).

## Sweep and count

- **Scope, the project's decision now:** the shell files of `CLAUDE/Plan/` outside the excluded
  folders, as git would publish them: 223 files (`git ls-files CLAUDE/Plan/` less `Completed/`,
  `Cancelled/`, `Archive/`, `JOURNAL/` and `subagent-reports/`, then files named `.bash` or `.sh`
  or opening with a bash or sh shebang; all 223 are named). The gate itself scanned 625 files,
  every file of every rule's scope, and reported no file it could not read.
- **Count:** 5 instances in 4 files at the red commit (00063:34, 00073:81, 00246 x30-guest:131,
  00268 repro-guest:81 and :83), plus D1's 12 and D2's 2 fixed earlier in `a9e9a3b10`.
- **Fixed:** the 5 in `75a97546a`, each examined individually; none received its fix by pattern.
  Remaining: 0. The gate is green on the tree after it.
- **The queue check over today's list:** 0 entries refused (`scripts/test-meta-deploy.bash` and
  `meta-deploy --list`, run after M11).

## Fixes

- `src-go/internal/metadeploy`: one sudo question per run (`sudoask.go`, `app.go`, `batch.go`),
  and M11 (`list.go`).
- `CLAUDE/Plan/meta-deploy.list` (preamble and the `changed-plays` description),
  `CLAUDE/AgentNotes.md` (the meta-deploy rule's sudo sentence), `scripts/test-meta-deploy.bash`
  (a passwordless sudo stub: its cases judge the queue).
- `sudo -n`: Plan 00055 `acceptance.bash`, Plan 00235 `old-range-steps.bash`, Plan 00063 and
  00073 `acceptance.bash`, Plan 00246 `x30-guest.bash`, Plan 00268 `repro-guest.bash`.
- Headers: Plan 00201 `acceptance-consent.bash` and Plan 00270 `lxc-podman-proof.bash`.

## Decisions referred to the owner

**A `changed-plays` entry on a password host still asks once per changed play.**
`run.bash --changed --yes` reaches `--ask-become-pass` for each play (`play_batch_run`,
`run.bash:2094-2110`). Count: 1 entry kind, 1 queued entry (line 396). Fixed: 0; remaining: 1.
What stops the fix: `run.bash`'s only unattended route for a batch of plays writes the password
to a file (below), and the two other routes are refused by the coordinator. The meta-deploy run
says so before that unit, and the list's preamble and the entry's description say so.

The section 4 bullets it falls under, verbatim:

- "Accepting a known [Instance] as unfixed for any reason."
- "Deciding that a [Class] will not be defended at all, where a [Rule] for it is achievable."
- "Leaving unbuilt the next wider [Rule] that clause 3.1 required the [Practitioner] to name, where
  it was rejected because no [Instance] of it exists today rather than because the [Hazard] cannot
  arise there."

The third applies to the queue check that would refuse a `changed-plays` entry (the next wider
rule above). It was not rejected for want of an instance, there is one, but because building it
would decide the owner's choice for him; it is quoted because the coordinator directed that all
three be.

Options, the first recommended:

- **(a) Leave it as it is, said plainly** (recommended). Cost: nothing more to build; the owner
  types the password once per changed play in that one unit. Next try: port the changed-plays
  batch out of `run.bash` into Go, where meta-deploy can feed each play the value on a pipe as it
  does a playbook entry; that removes the instance and the file route below together.
- **(b) A 0600 file for the password.** Refused by the coordinator as his 19 December standing
  rule applied: the value is never in a file. Cost if the owner relaxed that rule: a small change
  in meta-deploy (hand `run.bash`'s existing batch route a file it removes after the unit). Next
  try: none while the rule stands; only the owner can relax it.
- **(c) meta-deploy runs the changed plays itself, one by one, each fed.** Refused by the
  coordinator as duplication: it would keep a second copy of `run.bash`'s play lock and play
  order. Cost: that copy, kept in step with `run.bash` by hand, in a file on the bash-limits
  ratchet. Next try: the port in (a)'s next try, which moves the one copy rather than adding a
  second.

**Finding, recorded only:** `run.bash`'s only unattended route for a batch of plays,
`hl_sudo_askpass_start` (`run.bash:243-246`), writes the sudo password to a 0600 `mktemp` file and
an askpass script that reads it. That is against the standing rule that the value is never in a
file. `run.bash` is unchanged (it is on the bash-limits ratchet), and the finding is on #707.

## Permanence

- `sudo-may-ask-in-unit` is blocking: an `ERROR` rule of `.semgrep/bash-conventions.yml`, which
  `scripts/qa-patterns.bash` runs in `qa-changed.bash` (for a shell change) and in `qa-all.bash`.
  The identifier resolves to `CLAUDE/QA.md` "sudo-may-ask-in-unit", named in the message. The
  gate's self-test proves the rule against its fixture on every run.
- M11 and the original fix's tests run in the Go gate (`scripts/qa-go-qa.bash`, in `qa-changed`
  for a `src-go/` change and in `qa-all`), and the end-to-end suite `scripts/test-meta-deploy.bash`
  runs in `qa-changed` for a change to meta-deploy.
- CI (`.github/workflows/qa.yml`) runs `qa-changed.bash` on a `ci/` branch and on F44's push.

## Toolchain and detector gaps

Clause 3.2. Two in-class misses no detector here can express, recorded here and in the rule's
`CLAUDE/QA.md` section ("Not caught"):

- **A sudo through a variable or a wrapper function.** semgrep's bash grammar would follow
  neither a value nor a call, and the regex host reads lines. The rule is built as far as it can
  go: every literal `sudo` in command position.
- **A Go command's `sudo.Ready` after a lapse inside a long unit.** The plan script runs a binary
  whose sudo calls are in another module; no rule over the plan script sees them. A widening
  would be in the kit (a `Ready` that never asks when its caller says it runs unattended), which
  is another repository's change.

## The original defect

Fixed in `7a4a6d1b7`. meta-deploy asks once, before the first unit, and only when an entry this
host runs can use the answer:

- **Where it asks:** on `/dev/tty` only, with the echo off. sudo checks the answer from a feed
  (the kit's `CheckPassword`), and a wrong one is asked again within the prompt's bound. With no
  terminal the run stops, "Nothing ran", naming the step.
- **Playbook entries:** each runs with `RUN_BASH_HEADLESS=1` and
  `RUN_BASH_SUDO_PASSWORD_FILE=/dev/fd/0`, the value fed on its own stdin pipe, which `run.bash`
  reads once.
- **Plan folders and named scripts:** before each one, `sudo -S -p "" -v`, fed, makes the
  credential fresh. A refused refresh fails the unit, and the unit does not run.
- **Where the value goes:** it is never in argv, the environment, a file or a log, and it lives
  only in the meta-deploy process.

The tests, all on fakes with a throwaway value:

- `TestPasswordHostAsksOnceForTwoPlaybooks`
- `TestNoPasswordHostAsksNothing`
- `TestPasswordIsWrittenNowhere` (argv, environment, stdout, stderr and every file under the
  tree)
- `TestNoPasswordRunsNothing`
- `TestPlanScriptFindsSudoFresh`
- `TestPlanScriptNotRunWhenSudoRefuses`
- `TestChangedPlaysOnAPasswordHostSaysItAsksPerPlay`
- `TestListAsksNothing`
- `TestARealUnitReadsTheValueFromItsStdinPipe` (a real child through `execx.OS`)
- the `TTYAsker` tests: the probe, no terminal fails closed, a retry, giving up, a sudo that did
  not run, and the echo off and restored with the terminal never shown the value

Results at `ea72ce5b2`:

- `go test -race -cover`: metadeploy 91.5%, cmd/meta-deploy 81.8%.
- golangci-lint: 0 issues.
- `scripts/test-meta-deploy.bash`: 57 of 57 passed.

Residuals named by the Go QA seat's review of the password path (approved), and what was done:

- **The real pipe was tested only through a fake runner.** Closed:
  `TestARealUnitReadsTheValueFromItsStdinPipe` runs a real child through `execx.OS`. The child
  checks it was handed `/dev/fd/0` and reads the value from that path, as `run.bash` reads an
  inherited descriptor. It prints only a digest of what it read, and the test matches the
  digest against the throwaway value.
- **A child that echoes what it reads would put the value in its unit log.** execx does not
  scrub a child's output, and "written nowhere" sees only meta-deploy's own writes. By reading,
  not by a test: `run.bash` never turns on xtrace, and it hands the value to Ansible only as
  `--become-password-file -`. A unit that ran under `set -x`, or a script that printed what it
  read, would still log it. Stated here, not scrubbed.
- **The value is a Go string, so it cannot be wiped from memory after use.** "Only in memory"
  claims no more than that: the value is dropped when the process exits.

**Pending, before landing:** metadeploy runs two sudo commands itself (the probe and the
refresh), which the project rule `project_seam_commands` gives to the kit's `sudo` package.
The kit's v0.7.0 adds `NeedsPassword` and a `CheckPassword` that caches the ticket; this branch
moves both calls there at the kit bump, and lands after it.

## Conformance review

First review: `CLAUDE/DBF/2026-12-23-meta-deploy-sudo-prompt-review.md`, DOES NOT CONFORM, seven
findings. Each, and what resolved it:

- **F1 (a rule was achievable):** the work changed. `sudo-may-ask-in-unit` (red `0143d4aeb`) and
  M11 (red `7e4c7fc29`) built and swept; the "no pattern exists" record is withdrawn from
  `CLAUDE/GoProjectRules.md`.
- **F2 (the referral's bullets, cost and next try):** the referral quotes the three bullets and
  gives each option's cost and next try, and says what each refusal rests on.
- **F3 (the one sentence):** moot: no "no pattern exists" conclusion is claimed.
- **F4 (Part B quoted, E1-E4 and D4):** Part B quoted verbatim; E1-E4 moved inside the class;
  D4 held by M11; A5, A6, D3 and D6 argued on the hazard.
- **F5 (no red commit):** each defence has its red commit; the original fix's single commit is
  stated as such.
- **F6 (unchecked claims):** B1 and C are labelled unchecked where they are; B3 split into the
  lapse between units and the one inside a unit.
- **F7 (counts):** the scope's pathspec and count, the count fixed, and individually versus by
  pattern, are stated per row.

Second review: pending, on the final commit.
