# Confirming review: a gate that asks git about a root it did not check (issue #752)

Judged: final commit `27b00afad` on top of `f8ddec32f` (`e150795cf` red, `552c9bacd` fixes, `27b00afad`
record), the record, the second search file, issue #791. Method specification 1.1.0. The rules' red runs
at the earlier commits were reproduced by the third review and were not repeated.

## Verdict

**Part one does not conform as part one, with its four rules blocking.** The fixes in the new commits are
sound where they were made. What stops it:

1. The specification allows a remediation in several changes only while its rules do not block (finding 1
   below). That needs the owner's decision, or a change to how part one lands.
2. Four root checks written by hand in this remediation still accept a copy when `GIT_DIR` is set (N1).

The specification also has no conforming part: "Partial [Conformance] MUST NOT be described as
[Conformance]." (section 7). The record says "Not finished" and claims none, which is right.

## Can part one land in this form?

The sentence the record relies on (section 4):

> A remediation MAY be delivered across several changes where the volume warrants it, **provided the
> [Rule] does not become [Blocking] until every [Instance] is fixed**, since a [Blocking] [Rule] merged over a
> codebase that still violates it either fails continuously or has been weakened to avoid doing so.
> No [Instance] may be knowingly left unfixed at the end without the [Owner]'s decision.

The record reads "the Rule" as the wider rules not yet built. I do not read it so. There is one class and
48 of its instances are unfixed. The four rules block now and are green because their paths stop short of
those instances, which is the second case the sentence gives. Part two arriving later is allowed; blocking
before it is not. The terminology says the same: "[Narrowing] that excludes code which does carry the
[Hazard] is a [Suppression]", and 3.5 does not accept a green run that depends on a suppression no
recorded decision covers.

The 48 being pending is not itself a breach: the last sentence speaks of "at the end", and they are
recorded with their class in #791 (section 2). Three ways out:

- **Ask the owner** whether the four rules may block over what they read while the 48 wait for #791, and
  record the answer. This is the cheapest, and nothing in the work has to change for it.
- Land the fixes with the four rules not yet blocking, and make them blocking with #791.
- Finish #791 before landing.

## The third review's findings

| # | State | Evidence |
| - | ----- | -------- |
| 1, 48 sites | **Open.** Reframed honestly, not resolved | The record and #791 call them in class and to be fixed. The rules still block. See above |
| 2, Python outside `tests/` | **Open, recorded** | Named in #791 with its three red cases. No rule reads it; same condition as 1 |
| 3, list of what is missed | Resolved, with one small gap (N3) | The probed forms are in the record, `QA.md`, `GoProjectRules.md`, the analyzer's text and #791. "Closed" and the `gitWrites` sentence are gone |
| 4, `GIT_DIR` | Resolved for the three shared checks. **Open** elsewhere (N1) | Red at `e150795cf`, green at `27b00afad`; probes below |
| 5, `disk-triage`, `release-plan` | Resolved | Both help texts say the top directory only; `decide`, `prepare` and `notes` all check it; the record says it under Fixes |
| 6, release tools | Resolved | `--help` test red at `e150795cf`, green now; the refusal names the tool and what it needs; `test-release.bash` now pins the refusal of `mark-branches-superseded.bash` |
| 7, saturation | **Open, disclosed** | The record calls the count uncorroborated and owes a third technique in #791. 3.4's "The count MUST be corroborated independently" is not met until then |
| 8, late scope decision | **Open** | The order cannot be repaired. "Proof" still gives commands without their output |

### Red and green of the new tests

| Test | `e150795cf` | `27b00afad` |
| ---- | ----------- | ----------- |
| `go test ./internal/gittree/` (QA module) | fail, 2 cases | pass |
| `python3 -m unittest tests.helpers.test_git_top` | fail, 2 cases | 6 tests, OK |
| `scripts/test-qa-gitleaks.bash` | 21 passed, 2 failed | 23 passed |
| `scripts/test-release.bash` | 69 passed, 1 failed (`--help`) | 70 passed |

The `mark-branches-superseded.bash` case passes at both commits, as the red commit's message says: it pins
behaviour that was already there.

### The `GIT_DIR` check, probed

`checked_top` (bash), `checked_top` (Python) and `qa-bash-limits --root` (gittree) agreed in every case.

- **Refused, rightly:** a copy inside a checkout, plain and with `GIT_DIR` absolute, `GIT_DIR` relative,
  `GIT_WORK_TREE` alone (absolute and `.`), both together, `GIT_COMMON_DIR`, and `core.worktree` given
  through `GIT_CONFIG_*`.
- **Accepted, rightly:** a top level with no variable, its own `GIT_DIR` (absolute, relative, through a
  symlink), its own `GIT_WORK_TREE`; a linked worktree, also with `GIT_DIR` naming its `.git` file; a
  submodule, with `GIT_DIR` naming its modules directory or its `.git` file; a separate git directory named
  by both variables.
- **Real `pre-commit` hooks:** main checkout (git sets only `GIT_INDEX_FILE`), a commit of a named path,
  linked worktree and submodule (git sets `GIT_DIR`). Each accepted the hook's top level and refused a
  directory made inside it.
- **Refused by design:** a bare repository with `GIT_WORK_TREE` naming a plain directory. I found no
  caller that does this.

I found no way to fool these three and no checkout they wrongly refuse. Not probed: a relative `GIT_DIR`
that climbs with two dots (a guard refused the command).

### release.bash, disk-triage, release-plan

They do what their help says. `release.bash` now parses its arguments before it changes directory, and
nothing after that change reads a path relative to where it was started. The release workflow starts
`release-plan` at the checkout's top.

## New findings

### N1. Work. Medium. Four hand-written root checks still accept a copy with `GIT_DIR` set

- `helpers/play_ledger/repo.py`, `head_commit` (`--show-prefix`)
- `helpers/play_ledger/git_history.py`, `fetch` (`--show-prefix`)
- `.claude/hooks/handlers/session_start/hooks_path.py`, `_hooks_path` (`--show-prefix`)
- `scripts/git-hooks/lib/secret-scan.bash:242-245`, the embedded Python (`--show-toplevel`)

With `GIT_DIR` naming the outer repository, in a copy inside it: `head_commit` returned the outer
repository's HEAD and `fetch` fetched without raising. Without the variable both raise. For the other two I
asked git their question in the same copy: the prefix is empty and the top level is the copy, so both
checks pass.

All four are fixes this remediation made. "**Each fix MUST address the [Hazard] rather than the [Rule].**"
(3.4). The record's paragraph on `GIT_DIR` names `checked_top`, `gittree.Open` and `gitx`, and not these;
#791 calls the three Python sites fixed. Resolve: ask again without the two variables, or drop them, with a
test each.

### N2. Report. Low. The daemon-owned `mkplan.bash` is not put to the owner

The 48 include `CLAUDE/Plan/mkplan.bash` (one of the "Plan shell (41)" in the second search). #791 says its
fix belongs upstream. The record lists it among the sites to be fixed there and says "Decisions referred to
the owner: None". "An [Instance] in code the [Practitioner] is not permitted to change is reported the same
way, as a blocked decision with its count" (section 4). No upstream report is named. Resolve: list it under
that heading with the upstream issue.

### N3. Report. Low. Two sentences claim a little more than the diff

- "Every form is listed" (Conformance review, row 3): `qa-gate-bare-git` reads `scripts/*.bash` only, so
  `scripts/lint`, `scripts/vault`, `scripts/desktop-symlinks` and `scripts/check-displaylink-status.sh` are
  unread too. The third review named extensionless scripts. None of the four runs git today.
- "This part defends and fixes ... `scripts/`" (State): the files below a subdirectory of `scripts/` are
  not defended against bare git. "Not caught" says so further down.

## Record, QA.md and GoProjectRules.md

I checked their new sentences on part one against the diff, the rule configuration, the second search file
and #791. The counts agree (46 places in the plan folder and 2 in `run.bash`). Apart from N1 to N3 and the
reading of section 4, I found them true. The clause quotations in the record are verbatim.

## What I ran, and what I did not check

Ran, in a detached worktree: the four tests above at both commits; `go test ./rules/ -run GitTree`, the
`disktriage` and `release` packages, and `qa-patterns.bash` (648 files, exit 0) at `27b00afad`; the
`GIT_DIR` and hook probes in throwaway repositories, since removed.

Not checked: the red runs of the rules at earlier commits; `qa-changed.bash`, `qa-all.bash` and CI;
`disk-triage` and `release-plan` by running them; the hooks-handler tests; that #791's 48 sites are all
there are.

Guard refusals met: `sed` (used `awk`); a probe path with two dots (case dropped); a command the
protected-path guard judged to reach from the filesystem root, and a write outside the repository (the
probes were moved into the review worktree's `untracked/`). No file-writing tool was available, so this file
was written with a shell heredoc.

**The analyzers at `27b00afad`:** `qa-go-qa.bash -t analyzers` did not run. Another run held the QA lock
while I waited, and I stopped my waiting run. I ran the rule by itself instead, as the record's "Proof"
table does (`go vet -vettool=<driver> -project_qa_git_tree ./...`): no finding in either Go module, exit 0.
So the record's "Green through the entry point" is confirmed here for `qa-patterns.bash` and the Python
rule, and for the Go rule only by itself.
