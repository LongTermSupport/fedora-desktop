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
  `.github/workflows/qa.yml`). Listing: `scripts/qa-gates.tsv`, the `CLAUDE/QA.md` gate table,
  and the rule catalogue `CLAUDE/GoProjectRules.md`, whose "Defect classes that cannot be a rule"
  is where this project records a class with no rule (clause 8.7).
- **Rule hosts available:** Go analyzers in `src-go/qa/rules`; semgrep rules in `.semgrep/` for
  Bash. No rule was built (see Rule).
- **Calibration:** the project records none for this class.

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

No rule. No pattern exists (Defence Before Fix section 2). Whether a unit asks depends on the
host's sudo policy, on the variables its caller sets (`RUN_BASH_HEADLESS`, the password
descriptor) and on how long the batch has run, across a Go-to-bash dispatch. None of these is a
shape in the code.

Section 2: "The conclusion that no pattern exists MUST be stated in one sentence, naming at least
two independent techniques tried at expressing the [Rule], in the vocabulary clause 3.1 uses for a
search, and recorded where the project's other decisions are enumerable under clause 8.7". The
sentence, recorded in `CLAUDE/GoProjectRules.md` ("Defect classes that cannot be a rule"):

> No pattern exists: a text rule on the BECOME prompt (`--ask-become-pass`, every language)
> matched 10 sites in 2 files, each a path a person runs by hand at a terminal, where asking is
> right; and a text rule on sudo priming in plan and named scripts (`plan_prime_sudo`, `sudo -v`,
> `sudo -S`) matched 56 files, which ask nothing once their caller has made sudo's credential
> fresh. Neither tells a unit that asks from one that does not.

- **Technique 1, text, the BECOME prompt:**
  `git grep -E -e '--ask-become-pass|ask_become_pass' -- '*.bash' '*.sh' '*.yml' '*.cfg'`
  gave 10 lines in 2 files (`run.bash`, `scripts/make-playbooks-executable.bash`). The live ones
  are `run.bash:1991` (attended single play), `run.bash:3585` (the full install) and the comments
  about them. Each is the right behaviour for a person at a terminal. Whether meta-deploy is the
  caller is not in the text.
- **Technique 2, text, the priming in a unit slot:**
  `git grep -l -E 'plan_prime_sudo|sudo -v|sudo -S'` over the active plan and `scripts/` Bash gave
  56 files. With the fix, every one finds sudo's credential fresh when meta-deploy runs it. The
  same text is innocent and hazardous, depending on the run.
- **The next wider rule considered:** a data check over `meta-deploy.list` that refuses a
  `changed-plays` entry, the one entry kind still asking per play (see Decisions referred to the
  owner). It is expressible, but whether that entry carries the hazard depends on the host's
  sudo policy, which the list does not show. Making it blocking would forbid an entry kind the
  owner has not ruled on, so it is not built and goes to the owner with that choice.

What holds the class instead: the tests in `src-go/internal/metadeploy` (see The original
defect), and review.

## Proof

No rule, so there is no rule proof. The tests were written first and seen red:
`go test ./internal/metadeploy/` failed to build on the undefined `SudoAsker`, `TTYAsker`,
`Terminal` and `Env.Sudo` before the fix (fix commit `7a4a6d1b7`, whose tests and code are one
change: the red run was the build failure of the tests alone).

## Independent search

`CLAUDE/DBF/2026-12-23-meta-deploy-sudo-prompt-search.md` (commit `2c068b56b`), dispatched before
any fix and committed verbatim. It ran text searches over tracked files and read the call paths.
It found the four `run.bash` BECOME prompt sites (A1-A4), three cache-voiding candidates (B1-B3),
51 active `plan_prime_sudo` callers (C, one queued), six bare-`sudo` families (D1-D6), four Go
`sudo.Ready` users (E1-E4), and 24 queue entries that promise one priming.

- **Text search alone** found the `--ask-become-pass` sites, the 51 callers and the queue's
  promise comments.
- **Reading alone** found which branch each entry takes (A2, A3), that `plan_ansible_playbook`
  fails rather than asks (N), and that 00201's consent run waits on a tmux pane (D4).

## Scope decision

The class sentence, unchanged: a unit that the meta-deploy batch runs unattended reaches a sudo
or BECOME password prompt of its own on a host whose sudo needs a password, so the batch asks
more than once.

No rule exists, so no part is detected; every in-class finding is fixed or referred below. Each
finding of the search:

| Finding                                    | Verdict                                                                                                                                                                                                                                                                                                                                |
| ------------------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| A1, A2: playbook entries (21 promised, 2)  | In class. Fixed: each runs as run.bash's unattended single play with the password fed on its stdin pipe (`TestPasswordHostAsksOnceForTwoPlaybooks`).                                                                                                                                                                                   |
| A3: `changed-plays` (queue line 396)       | In class. Referred to the owner (see Decisions referred to the owner).                                                                                                                                                                                                                                                                 |
| A4: optional plays in `run_playbook`       | In class where reached: a `playbooks/` entry for an optional play takes A2 and is fixed; through `changed-plays` it is A3.                                                                                                                                                                                                             |
| A5: the main playbook                      | Outside: only the full install reaches it; no queue entry kind runs it. Confirmed by reading `internal/metadeploy/list.go` (the four entry kinds).                                                                                                                                                                                     |
| A6: headless paths                         | Outside: they ask nothing (the fix uses the single-play one).                                                                                                                                                                                                                                                                          |
| B1: `sudo -k -n true` voids the priming    | Overturned. sudo's manual on `-k`: "When used in conjunction with a command or an option that may require a password, this option will cause sudo to ignore the user's cached credentials ... and will not update the user's cached credentials." The cache is left as it was.                                                         |
| B2: 00137 `acceptance.bash:219` `sudo -k`  | In class for later units (a plain `-k` drops the cache). Fixed by the per-unit refresh: meta-deploy makes the credential fresh before each plan or named script (`TestPlanScriptFindsSudoFresh`). Inside its own script it is deliberate: what follows uses `sudo -n` to judge a grant.                                                |
| B3: the timestamp lapses in a long batch   | In class. Fixed by the same per-unit refresh, and playbook entries are fed, so a lapse cannot reach them.                                                                                                                                                                                                                              |
| C: 51 `plan_prime_sudo` callers (1 queued) | In class. Fixed by the per-unit refresh: `plan_prime_sudo`'s `sudo -n -v` passes on a fresh credential, so it never reaches its `/dev/tty` question. One answer for all, by pattern; `00282/triage.bash` (the queued one) and 00161 (triage, deploy and acceptance all prime) were read individually.                                  |
| D1: 00055 `acceptance.bash` bare `sudo`    | In class on a lapse within the unit. Fixed: `sudo -n` throughout, as its `have_lxc` gate (`sudo -n id`) already requires, so a lapse fails instead of asking.                                                                                                                                                                          |
| D2: 00235 `old-range-steps.bash`           | In class on a lapse. Fixed: `sudo -n`; every caller primes first.                                                                                                                                                                                                                                                                      |
| D3: 00246 `x30-lab.bash:471`               | Outside: the `sudo cat` runs in the lab guest, inside a heredoc sent through `gssh` (read at lines 465-476); the hazard is the host's prompt.                                                                                                                                                                                          |
| D4: 00201 `acceptance-consent.bash`        | In class if queued: its `cc --teams` can stop for a person to type sudo's password in a tmux pane, another terminal, which meta-deploy's credential does not reach. Fixed: its header named meta-deploy as a route; it now says run by hand, never queued, as the standing rule for a step that asks requires. It is not in the queue. |
| D5, D6                                     | Outside: `sudo -u` drop-user sandboxes and guest-only installs (D5), a Cancelled folder (D6); confirmed by the search's reading.                                                                                                                                                                                                       |
| E1-E4: Go `sudo.Ready` users               | Outside today: no queue entry kind runs these commands; the plays only build and install them (read each play's entry point). A queued unit that ran one would find the credential fresh.                                                                                                                                              |
| Queue promise comments (24)                | The preamble of `meta-deploy.list` now says what the one priming is and that `changed-plays` still asks once per changed play until the owner rules; the `changed-plays` entry's description says so; `lxc-podman-proof.bash`'s header claim is made true.                                                                             |

Clause 3.3 Part B asks for each outside finding "why the hazard cannot arise there"; the reason
is in each row. Section 4: "What [Class] the [Defect] belongs to, and where its bounds sit (clause
3.1)" is the practitioner's.

## Sweep and count

No rule to sweep with. The search's text and reading over all tracked Bash, YAML and Go stand
in: 11 in-class sites or families (A1-A4, B2, B3, C, D1, D2, D4, and the queue's promise text),
10 fixed, 1 referred (A3, `changed-plays`).

## Fixes

- `src-go/internal/metadeploy`: one sudo question per run (`sudoask.go`, `app.go`, `batch.go`).
- `CLAUDE/Plan/meta-deploy.list` (preamble and the `changed-plays` description),
  `CLAUDE/AgentNotes.md` (the meta-deploy rule's sudo sentence), `scripts/test-meta-deploy.bash`
  (a passwordless sudo stub: its cases judge the queue).
- `CLAUDE/Plan/00055-container-process-watchdog/acceptance.bash` and
  `CLAUDE/Plan/00235-podman-images-cleaned-up-automatically/old-range-steps.bash`: `sudo -n`.
- `CLAUDE/Plan/00201-.../acceptance-consent.bash` and `CLAUDE/Plan/00270-go-repo-split/lxc-podman-proof.bash`:
  their headers.

## Decisions referred to the owner

**A `changed-plays` entry on a password host still asks once per changed play.**
`run.bash --changed --yes` reaches `--ask-become-pass` for each play (`play_batch_run`,
`run.bash:2094-2110`). Count: 1 entry kind, 1 queued entry (line 396). Section 4's bullet:
"Accepting a known [Instance] as unfixed for any reason."

Options, the first recommended:

- **(a) Leave it as it is, said plainly** (recommended): the run says so before that unit, and
  the list's preamble and the entry's description say so. Nothing else changes.
- **(b) A 0600 file for the password:** refused by the coordinator, because the standing rule
  says the value is never in a file.
- **(c) meta-deploy runs the changed plays itself, one by one:** refused by the coordinator,
  because it duplicates `run.bash`'s play lock and order.

**Finding, recorded only:** `run.bash`'s only unattended route for a batch of plays,
`hl_sudo_askpass_start` (`run.bash:243-246`), writes the sudo password to a 0600 `mktemp` file and
an askpass script that reads it. That is against the standing rule that the value is never in a
file. `run.bash` is unchanged (it is on the bash-limits ratchet), and the finding is on #707.

## Permanence

No rule, so nothing is made blocking. The tests run in the Go gate (`scripts/qa-go-qa.bash`, in
`qa-changed` for a `src-go/` change and in `qa-all`), and the end-to-end suite
`scripts/test-meta-deploy.bash` runs in `qa-changed` for a change to meta-deploy. CI runs both
through `qa-changed.bash` on a `ci/` branch.

## Toolchain and detector gaps

None. This is not a toolchain gap under clause 3.2, because no pattern exists (section 2): a
detector of any kind, bespoke included, reads code, and the hazard is decided at run time.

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
- the `TTYAsker` tests: the probe, no terminal fails closed, a retry, giving up, a sudo that did
  not run, and the echo off and restored with the terminal never shown the value

Results:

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

## Conformance review

Pending: the conformance reviewer, and the review by the Go QA seat that the coordinator asked
for (the password path).
