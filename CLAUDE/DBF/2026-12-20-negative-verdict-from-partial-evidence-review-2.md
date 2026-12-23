# Conformance review, round 2: negative verdict from partial evidence (issue #711)

Reviewer: conformance-reviewer (Defence Before Fix 0.3.0), against method specification 1.1.0
sections 2, 3, 4, 7 and 8. Round 1: `2026-12-20-negative-verdict-from-partial-evidence-review.md`
(at `14a56e879`, range `b3fab14fe~1..8375d6fa2`, does not conform yet, 7 findings). This round:
the fix commits `14a56e879..1e8fb59ed` (`432fc8cfa` red, `c8d001101` red, `ea0f12af8`,
`440d94f15`, `9eccf96fb`, `1e8fb59ed` report revision), then the whole remediation
`b3fab14fe~1..1e8fb59ed` again. Scope as decided with the team coordinator: class A recorded
as no-detector and fixed conventionally, class B deferred to issue #719.

**Verdict: conforms.** Every round-1 finding is resolved: the three about the work by commits
that change the work, reproduced red and green below, and the four about the report by the
revision. No new finding about the work. Two open actions belong to the coordinator, not to
the remediation, and are listed under "Open before the report issues"; the owner referrals
(class A 5, 7, 24; 13 class B instances) remain open, as the method allows.

## Reproduction

Each commit was checked out in its own detached worktree under this review's scratch
directory, removed afterwards.

| Commit            | Run                                                                | Result                                                                                                                                                                  |
| ----------------- | ------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `432fc8cfa` red   | `go test -run 'TestModules\|TestVerdict' ./internal/nvidiastatus/` | `TestModules` fails, missing the three new lines (headline "NO NVIDIA MODULE FOUND FOR THE RUNNING KERNEL" and two body lines); `TestVerdict*` pass. Matches the report |
| `c8d001101` red   | `bash scripts/test-check-pinned-versions.bash`                     | exit 1, 6 passed, 3 failed (every automated row labelled: want 14 got 0; OUTDATED by tag order; up to date by tag order). Matches "3 of 9"                              |
| `ea0f12af8` green | `go test ./internal/nvidiastatus/`                                 | ok                                                                                                                                                                      |
| `440d94f15` green | `bash scripts/test-check-pinned-versions.bash`                     | exit 0, 9 passed                                                                                                                                                        |
| `1e8fb59ed` final | `go test ./internal/nvidiastatus/`, `go test ./all/` (qa module)   | ok, ok (`addedAfterPort` carries the new gate)                                                                                                                          |

Each red commit holds only the test; the fix commits change the test file only by renaming
the `building` cases to `moduleNotFound` in `report_test.go` (`ea0f12af8`), which weakens no
assertion. The red at `432fc8cfa` also asserts the absence of "STILL BUILDING", "5-10
minutes" and "When complete, reboot", so the residue round 1 named is pinned out.

The round-1 reds and greens (`ad5227910`, `20d237267`, `ce5102a30`, `101a79ee1` and their
fixes) are unchanged commits and were not rerun; round 1 reproduced them.

**Entry point:** see "Entry point run" at the end.

## Round-1 findings

### 1. Class B moved out with a sentence that is not Part B's; finding 24 is class A (REPORT, with work for 24). Resolved

- The class sentence is restated by mechanism ("where the probe behind it succeeded and the
  check does not observe every route by which the negative could be false"), matching the
  Calibration line and the listing entry.
- The Part B quotation is gone. Class B is drawn apart under section 4's bounds bullet and
  deferred under section 2's "Deferring the fix is not a fourth", both quoted verbatim
  (checked against SPEC.md 1.1.0), with the explicit statement that these sites carry the
  hazard and are not excluded from it.
- The 13 class B instances left unfixed are referred to the owner under "Accepting a known
  [Instance] as unfixed for any reason", with the count (13-20, 22, 25-27 and finding 10's
  probe; 11 and 12 on another branch; 24's pgrep error upstream with 24). The arithmetic holds:
  8 + 1 + 3 + 1 = 13.
- Findings 22 and 10's probe are listed under "To add to #719" with file and line. Issue #719
  as read for this review does not carry them yet (see "Open before the report issues").
- Finding 24 is marked class A and referred upstream. The reason is checked: the zombie scan is
  in `files/var/local/claude-yolo/lib/docker-health.bash`, which the `claude-yolo` entry script
  sources from its own directory, and `play-claude-yolo.yml` installs that script from
  `{{ ccy_release_tree }}`, the pinned release (`files/usr/local/share/ccy/ccy-release.pin`),
  so an edit here reaches no host. The referral says what to try (ask the engine which
  containers have a client attached, or word the verdict as "no attached `run` process
  found"). This is within section 4: a fix in a repository the practitioner does not work in
  is not one they can land.

### 2. No-detector conclusion routed as clause 3.2, one technique, not enumerable (WORK). Resolved

- **Route.** Now section 2's "No pattern exists", quoted verbatim, and the report states why it
  is not clause 3.2 (both detectors the project runs are extensible).
- **Two techniques, attempted.** A text search for negative phrases and a structural search for
  a lookup miss returned as the negative, drafted as semgrep rules and run over
  `ad5227910~1`. These are independent in clause 3.1's sense ("Two techniques are independent
  when they would miss different things"): the report shows the structural one reaching
  finding 6 and 30's miss branches without a negative word, and missing finding 1 and every
  reading-only finding, which the text one reaches or which neither does.
  - Technique 1 reproduced: the regex given in the report, as a `generic` semgrep rule over a
    `git archive` of `ad5227910~1`, gives 402 results in first-party `.py`, `.go`, `.bash`,
    `.sh`, `.yml`, `.yaml` and `.j2` files outside vendor, untracked, the hooks-daemon tree and
    plan folders (2344 over every file, docs included), with
    `src-go/qa/deployeddrift/run.go` among them; line 509 there is the
    `"%d not installed on this host"` count, accurate for the paths stat'ed. The report's 400
    is the same order, and the upper-bound refusal holds on one such hit.
  - Technique 2: its rule text is described but was not kept, so its 95 and 0 counts were not
    rerun. The three counter-examples it names exist where cited
    (`open/desktop.go:181 isEntryFile`, `qa/changed/collect.go:130 isRegular`,
    `play_lock/lock.py:145 _is_symlink`) and each reports on the one path it asks about.
    Unverified by rerun; nothing in the report depends on the exact count.
- **One sentence, enumerable.** `9eccf96fb` adds an entry under "Defect classes that cannot be
  a rule" in CLAUDE/GoProjectRules.md (a heading the listing already indexes), stating "No
  pattern exists", naming both techniques with their results, and linking this report. That is
  the clause 8.7 record section 2 asks for.

### 3. Finding 9 half fixed (WORK). Resolved

`432fc8cfa` red, `ea0f12af8` green, reproduced above. The headline is "NO NVIDIA MODULE FOUND
FOR THE RUNNING KERNEL"; the body says what modinfo saw, names akmods still compiling as one
cause and a failed build as reading the same, and gives `modinfo -F version nvidia` and
`journalctl -b -u akmods` to look; no wait and no reboot is promised. The constant is
`moduleNotFound`. `SPEC-nvidia-status.md` E25 item 4 is updated in the same commit. A
`git grep` for "STILL BUILDING" and "5-10 minutes" at `1e8fb59ed` finds only the tests' negative
assertions and plan history (SPEC B8, PORTS.md, subagent reports), none of it a shown string.

### 4. Finding 29 referred for size (WORK). Resolved

`c8d001101` red, `440d94f15` green, reproduced above. A verdict reached through GitHub's tag
list reads "up-to-date (latest by GitHub's tag order)" or ">> OUTDATED (latest by GitHub's tag
order)"; the LATEST column holds the tag alone; a verdict from `releases/latest` carries no
label. The suite runs the real script against the real manifest with only `gh` stubbed, and is
a new blocking gate (`scripts/qa-gates.tsv`, CLAUDE/QA.md row, `addedAfterPort`). The script
stays at its allowlist row (`scripts/bash-limits.allowlist`: 137 code lines, 3 functions, 127
statements). Finding 29 has left the referrals.

### 5. "Owner decision on record" for finding 5 (REPORT). Resolved

The referral for 5 now cites DESIGN-server-route.md §5 and §5.1 and says it rests on the
silent-server requirement, "not on a recorded owner decision about #5 itself"; 7 quotes the
owner's dated decision.

### 6. "Each fixed site has a unit test" (REPORT). Resolved

The Defect and class section now says every fixed site has a test except site 4 (docstrings)
and site 10 (a playbook template no runner renders), matching the Fixes section.

### 7. Permanence and the entry-point run (REPORT). Resolved

Permanence now lists the gates each earlier run passed, says ansible-syntax cannot run in a
linked worktree and ansible-lint is not in the container, and names GitHub CI as where the run
completes. This review's own run is below.

## The whole, checked again

- Every specification quotation in the revised report is verbatim in SPEC.md 1.1.0: the
  section 2 "Attempt rather than pre-judge" sentence, "There are three ways out ...", "Deferring
  the fix is not a fourth ...", the section 4 bounds bullet, "Accepting a known [Instance] as
  unfixed for any reason.", the clause 3.1 widening sentence and the upper-bound sentence.
- Counts agree: 20 class A instances, 17 fixed (1, 1b, 1c, 2, 3, 4, 6, 6b, 8, 9, 10, 21, 23,
  28, 29, 30, 31), 3 referred (5, 7, 24); 13 class B deferred and referred.
- The search file is unchanged since `b3fab14fe`, before any rule attempt or fix.
- The Proof section's descriptions of `432fc8cfa` and `c8d001101` match what the runs showed.
- The round-1 table in the report's "Conformance review" section describes each finding and
  its resolution as the commits show.
- No suppression, baseline or `noqa`-style directive is added anywhere in
  `b3fab14fe~1..1e8fb59ed`.
- The CLAUDE/QA.md change in `440d94f15` other than the new row is table padding only.

## Open before the report issues (coordinator actions, not findings)

These are things the report says the coordinator does; it does not claim them done, so the
report is accurate, but section 2's record of a deferral and the upstream referral are not
complete until they are:

1. **Issue #719** does not yet list finding 22 (`helpers/agent_bus/checkout.py`) or finding
   10's probe (`play-nvidia.yml`, `modinfo ... || echo NONE`). It also still describes #711's
   class with the first-draft sentence and lists finding 24 among class B; after the revision
   only 24's pgrep error is class B. Adding the two instances and correcting those two points
   keeps #719 a true record of the deferral.
2. **The ccy-repository issue for finding 24** is not filed yet. Once filed, linking it from the
   report's referral (and from #719 for the pgrep-error half) makes the upstream route
   enumerable from here.

## Entry point run

`./scripts/qa-changed.bash --base b3fab14fe~1` at `1e8fb59ed` in the remediation's worktree,
`GOFLAGS=-p=4 GOMAXPROCS=4`, under a 1500-second limit. It was cut off by the limit
(`✗ qa-changed interrupted`) before its summary, as both earlier runs were. Up to that point:

- **Passed:** toolchain, bash-syntax, shellcheck, shell-directives, semgrep, the
  ready-wait/stt/hook-handler/walk-open/stdin-wait file checks, ruff, unit-tests (26 modules),
  ansible-patterns, docs, bash-limits, every rule gate listed (seat-number-text through
  version-pins), plan-tests, vmtest-manifest, gitleaks, nested-scratch, ccy-version-bump,
  hooks-path, and the routed suites: `test-check-pinned-versions.bash` (9, the new gate, so it
  ran in the entry point), `test-meta-deploy.bash` (47), `test-run-bash-changed.bash` (66),
  `test-run-bash-rerun.bash` (83), and six more naming `run.bash` or the ledger.
- **Could not run:** ansible-syntax (exit 2, no vault password file in a linked worktree), so
  `be14beb0e` (play-nvidia.yml) is still not syntax-checked locally.
- **go-qa** (diff mode, both modules): every stage passed (fmt, golangci, analyzers, deadcode,
  vuln, mod, build) except test, which failed in `qa/cmd/qa-js` only: four `TestReal*` tests
  stop on "the checkout's extensions/node_modules (cd extensions && npm ci) is needed for this
  test". The linked worktree has no `extensions/node_modules` (an ignored directory), and no
  file under `extensions/` or the qa-js packages changes in `b3fab14fe~1..1e8fb59ed`. This is
  the review's environment, not the remediation; it was not installed, since this review
  changes nothing but its own file. Every other package in the test stage passed, including
  `internal/nvidiastatus` and `qa/all`.

So the entry point has still not been seen to finish locally on this range; GitHub CI's run on
the `ci/` branch is where it completes. The run's length (over 25 minutes for this diff) is the tool fault round 1 already
reported to the coordinator; nothing new to log from this run.
