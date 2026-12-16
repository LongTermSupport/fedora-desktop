# Conformance review 2: probe-failure-permits (issue #640)

Reviewer: the DBF conformance reviewer, run as a general agent with the plugin's role definition.
Specification: SPEC.md (the cached copy). Defence commit `e86757693`; final work commit
`464a232f9`; final commit `cc79e928b`. Entry point: `./scripts/qa-ansible.bash`.

## Reproduction

Worktree I made: one detached checkout at `7df37345b`, since removed with `git worktree remove`
(no --force). Green runs were made in the branch worktree at `cc79e928b`. The earlier
reproduction of `e86757693`, `1a41e583f` and `dc0634c86` is relied on from the first review.

| Run                                                                        | Result                                                                                                                                                                                                                                                                       |
| -------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Red: `7df37345b`, `go test -count=1 -run ProbeFailure ./ansible/`          | exit 1. Three tests fail: `...KnowsAFailureTestFromOtherSides` 13 rows, `...JudgesWhatTheGatedTaskDoes` 26 rows (39 table rows, as reported), and the flagged fixture (got 12 of 25 expected finding lines, so 13 missed). The clean fixture test does not fail. Reproduced. |
| Green: `cc79e928b` (rule as at `464a232f9`), `go test -count=1 ./ansible/` | `ok`. Reproduced.                                                                                                                                                                                                                                                            |
| Green: `cc79e928b`, `./scripts/qa-ansible.bash` on the live tree           | exit 0, "no violation of the 32 checks", `probe-failure-permits` in the printed list (the rule is loaded). Reproduced.                                                                                                                                                       |

## Over-breadth check

I extracted every `command` and `shell` task text from `playbooks/` and `tasks/` (377 of them) and
ran the old and the new `stopsLiveCommand` pattern (copied verbatim from `b786645f8` and
`464a232f9`) against each. The new pattern matches three the old one did not:

- `distrobox rm <name> --force` in `play-claude-yolo.yml`: removes a container. Rightly destructive.
- `pkill -f <server>` in `play-speech-to-text.yml`: stops a process. Rightly destructive.
- A 25-line shell script in `play-github-cli-multi.yml` whose only hit is `trap 'rm -f "$tmp_key"' EXIT`,
  the removal of the task's own temporary key copy. Wrongly called destructive: it is not live state.

So the live tree has one false positive of the widened pattern; it is latent, because the task has
no failure-or `when:`. I also ran 30 synthetic lines. Wrongly matched (new true, old false):
`git rm --cached x`, `printf 'rm is not run'`, `rm -f "$tmp"`, `dnf rm foo`, `grep pkill-something`.
Correctly silent: `kill -0`, `systemctl --user status`, `-q is-enabled`, `podman image ls`,
`podman network ls`, `podman machine list`, `podman image exists`, `virsh list`, `lxc list`,
`command -v rm`, `docker compose up --force-recreate`. Missed (false negatives): a `reboot` on a
later line of a multi-line script (the command-position alternative has no `(?m)`), and
`sudo -n reboot`.

## First review's findings

| #   | First review's finding                                     | Result                                                                                                                                                                                                                                |
| --- | ---------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | Destructive forms missed                                   | Resolved: red `7df37345b`, green `464a232f9`; every form the review named is now in the table and fixture. The widening introduced the precision problem in finding A below.                                                          |
| 2   | Failure spellings narrower than "every"                    | Resolved: `rc == 1`, `default(n)`, `not in [0]`, zero-on-left, `not rc == 0`, `bool`, `is not successful` are in the table, red then green. The Scope row now claims only the listed spellings, with a recorded referral.             |
| 3   | Search shared the rule's blind spot                        | Resolved as a record: the destructive-side technique is recorded with its (empty) result. I did not rerun it, as the first review ran it.                                                                                             |
| 4   | `dc0634c86` labelled red but green; no red commit          | Resolved: the report gives the `--root` scan, which the first review reproduced.                                                                                                                                                      |
| 5   | Behaviour pinning not stated                               | Resolved: "The original defect" says no runner-executed check pins it, and why.                                                                                                                                                       |
| 6   | Pending section; referrals                                 | Resolved: the section records the first review and a second referral quotes the section 4 bullet with counts (fixed 2 of 2, remaining 0). That bullet's text appears in the report as quoted before, which the first review verified. |
| 7   | (first review's "work" item 4, the red proof's own commit) | See 4.                                                                                                                                                                                                                                |

## Findings

### A. The widened `rm` alternative is wider than the hazard (about the work), low-medium, clause 3.1

`\brm\s` matches any `rm` word: a task's own temporary file (`play-github-cli-multi.yml`, live,
not behind a failure `when:`), `git rm --cached`, `dnf rm`, and the word in prose or a `printf`.
The class sentence is "live state"; the rule's own comment excludes package removal as "reinstallable,
no live state", yet `dnf rm`/`git rm --cached` match. The report says "Drawn as wide as the hazard"
and "any `rm`", so the choice is disclosed, but no Part B or clause 3.1 sentence says why a
removed temporary file is live state, and the fixture has no clean case for a temporary-file `rm`
(the clean fixture's `rm` was removed). This is a rule broader than the hazard, not a missed
instance, and no live task is affected today. Resolve: either narrow it (an `rm` of a path under
`$tmp`, `/tmp` or a variable named `tmp*` is clean; `git rm`, `dnf rm` clean) with a clean-fixture
case, or state that any `rm` is deliberate and that a gated `rm` is meant to be reported, and
record the false-positive class beside the rule.

### B. Two destructive spellings still missed (about the work), low, clause 3.1

A `reboot` or `shutdown` on any line but the first of a multi-line script, and `sudo -n reboot`
(a flag after `sudo`), are not matched. No live instance (the sweep is green). The report's
Scope row lists "reboot, shutdown" as detected without that qualifier. Resolve: `(?m)` on the
command-position alternative and `sudo(?:\s+-\S+)*\s+`, or name the forms as an in-class miss
with the referral the report already has for the failure spellings.

### C. Report count off by one (about the report), low, clause 3 report template

Proof says the flagged fixture gains "14 new `EXPECT-FINDING` lines". `git diff 7df37345b~1 7df37345b`
adds 13, and the red run shows 12 found of 25 wanted. The "39 table rows" figure is right.
Resolve: say 13.

### D. The review verdict section is stale (about the report), low

The last paragraph says the reviewer is dispatched again and the verdict is recorded below;
nothing is below it. The coordinator records this review's verdict there.

## Checked and fine

The red commit stands alone (rule unchanged between `b786645f8` and `7df37345b`; only tests and
fixtures changed); the green commit changes the rule and its QA.md section; `kill -0`, `systemctl unmask`, `0 == rc`, `rc in [0]` are clean forms kept in the clean fixture and still silent; no
suppression or baseline; the live sweep is green with the rule loaded; the failure-spelling
widening matched what the report claims; the section 4 referrals quote the bullet and give counts.

## Verdict

Not yet conforming, narrowly: the first review's seven items are resolved, and the red and green
reproduce. The widening is drawn slightly wider than live state on `rm` (finding A) and slightly
narrower on two reboot forms (finding B), and the report carries a count error and a stale
verdict line. Findings: about the work 2 (A, B); about the report 2 (C, D). No live instance is
unfixed and none is falsely reported by the gate today.
