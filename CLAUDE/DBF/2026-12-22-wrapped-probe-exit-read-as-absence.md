# Defence Before Fix report: a wrapped probe's exit read as absence (issue #719, part 2)

## Specification followed

Method specification 1.1.0, fetched by `refresh-spec.bash` on 2026-12-22. Skill
`defence-before-fix:dbf` 0.3.0.

## Toolchain

- **Language of this slice:** Go, both modules (`src-go` and the nested `src-go/qa`). In Go the
  class needs a command run and its exit status, which these modules reach only through `execx`
  and `qa/internal/proc`. The class also occurs in bash, Python and Ansible YAML. The second search
  found 31 instances there, left to slices 2 and 3 (Independent search).
- **Manifest declaration:** none. No file of the project declares a Defence Before Fix toolchain
  version or a known-gap record.
- **Entry point:** `./scripts/qa-changed.bash` while iterating, `./scripts/qa-all.bash` on the
  release flow (CLAUDE/QA.md); the Go gate in both is `scripts/qa-go-qa.bash` (go-qa-ci's go-qa),
  which runs `src-go/qa/driver` (`rules.All()`) as `go vet -vettool` over both modules.
- **Rule host:** a `go/analysis` analyzer in `src-go/qa/rules`, the project's own rule host and
  the one CLAUDE.md names for Go; no existing rule covered the class (`project_error_folded_to_absence`
  judges a bare `err != nil` with an absence word, not an exit status, and is not in `All()`).
- **Listing and identifier resolution:** `CLAUDE/GoProjectRules.md` is the catalogue; the
  identifier `project_exit_folded_to_absence` resolves to its section there, and the analyzer's
  `Doc` carries the same facts.
- **Single-rule harness:** `analysistest` (`TestExitFoldedToAbsence`); for the real tree, a
  scratch `unitchecker.Main(rules.ExitFoldedToAbsence)` built under an ignored `untracked/`
  directory and used as `go vet -vettool` over both modules, since the driver only runs `All()`.
- **Calibration:** none recorded for this class; the bounds are those written in the Rule and
  Scope decision sections.

## Defect and class

**Originating instance:** `src-go/internal/sysupdate/sysupdate.go:235-238`, `userTool`: the
probe `command -v <tool> >/dev/null` ran through `sudo -n -u <user> -H bash -lc`, and any
non-zero exit printed "<tool> not installed for <user>, skipping."

**Class:** "A probe whose answer is read from its exit status alone, where a non-zero status (any
non-zero, or one code the probe's carrier can also produce) is taken as the negative answer
(absent, not installed, not running), although the command that carries the probe can fail for
its own reasons with the same status."

**Hazard:** "could not say" becomes "not there", and the code skips, removes or changes
something on that reading.

**Why not `exec.LookPath`.** Issue #719 first proposed a rule requiring
`errors.Is(err, exec.ErrNotFound)` after `exec.LookPath`. For a bare name, Go 1.27's `lookPath`
returns only `ErrNotFound`, `ErrDot` or a name-validation error (a stat failure in a `PATH`
directory is passed over), so "not installed" is the whole truth there, as
`project_error_folded_to_absence` already records. That rule would flag correct code (issue
comment 7950958697 on #719).

## Rule

- **Detector:** a `go/analysis` analyzer, `src-go/qa/rules/exitfold.go`
  (`ExitFoldedToAbsence`), tested by `exitfold_test.go` over `testdata/exitfold`.
- **Identifier:** `project_exit_folded_to_absence`.
- **Message:** "a non-zero exit is read as the negative answer, but the command carrying the probe
  can fail with the same status; give the probe an answer no carrier produces (a distinct code,
  its stderr) and return any other exit as an error (project_exit_folded_to_absence)".
- **Documentation:** `CLAUDE/GoProjectRules.md`, section `project_exit_folded_to_absence`: what
  it is about, why it exists, what it flags and does not, its Known limits and how to fix.
- **Width.** Outside test files: a test of any non-zero exit (`execx.ExitedNonZero`, `Code` or
  `ExitCode` `!= 0`, `> 0`, `>= 1` on an `ExitError` or a `Result`) whose non-zero path (the
  `if` body or switch case; for a negated test the `else`, the statements after a terminating
  `if`, or the fall-through of a success test whose answer is set only inside it) gives a negative
  answer: an absence or skip word, `continue`, `break`, a bare `return`, or a `return` with a nil
  error and values that are not a stated default. And the bare form: a command run's
  `err != nil` whose branch says a thing is absent, ends in no failure and tests the error's kind
  nowhere.
- **Excluded as hazard-free** (each sentence is in the Scope decision): a path returning a
  non-nil error; a stated default; a condition that also reads the probe's `Stderr`; a success
  test that sets nothing declared before it. The handed-on exclusion is referred (Decisions).
- **Next wider rule considered, not built:** any exact exit code compared as an answer
  (`Code == k` with a negative path), for every probe. It would flag the tree's sound exact-code
  probes (`getent` 2, `podman exists` 1, `git rev-parse --verify` 1 under no wrapper), and telling
  them from unsound ones needs each program's exit table and its carrier. It is not built because
  it is harder to build without false positives (section 4, referred under Decisions, item 2), not
  because no detector could express it.

## Proof

- **Fixture:** `go test ./rules/ -run TestExitFoldedToAbsence` in `src-go/qa` passes with every
  `// want` of `testdata/exitfold/src/fix/internal/badexit` met and no diagnostic in `goodexit`
  or `beyondexit`.
- **Real tree, the defence commit `a9f8d9f7d`** (the rule, its fixtures and test, before any
  fix): the rule alone as `go vet -vettool` over `src-go` and `src-go/qa` reported
  `internal/sysupdate/sysupdate.go:236:6` (the originating `userTool`, the `ExitedNonZero` test
  inside the `if` on line 235), `internal/sysupdate/sysupdate.go:255:5`, `changed/ahead.go:40:6`
  and `privatenames/publicrepos.go:113:5`, each "a non-zero exit is read as the negative answer,
  ... (project_exit_folded_to_absence)".
- **The widened rule, commit `e946c72b9`:** the same run reported those four and
  `internal/lightning/watch/tripwire.go:549:7`.
- Both red commits are on the branch `fix-719-lookpath`, pushed, and reachable on their own; the
  fixes are commit `dc0671f6d`, after them.

## Independent search

The `defence-before-fix:independent-searcher` agent searched before the rule existed and without
sight of `src-go/qa/rules`, `.semgrep/` or `CLAUDE/DBF/`, by text search (every `ExitedNonZero`,
every `.Code` comparison, every absence word) and by reading every runner, `Capture` and
`Sudo.*` caller to saturation. File:
`CLAUDE/DBF/2026-12-22-wrapped-probe-exit-read-as-absence-search.md`, committed in `a9f8d9f7d`.
It found 8 instances and about 20 near-misses judged outside.

- **Text search found** the qa-module sites (finding 7 and the `.Code` comparisons) and the
  `findmnt` constants (4, 5), which reading the runners alone would have passed.
- **Reading found** what text search could not: finding 2's carrier is hidden behind
  `rootCapture` and the vendored `sudo` wrapper; finding 6 is a bare `err != nil`; finding 8 is
  `err == nil && Code == 0` with no absence word near it.
- **Missed by the rule at first:** finding 6. The rule was widened to the bare form of a command
  run's error (commit `e946c72b9`). Findings 2, 4 and 5 (one exact code) stay beyond the rule;
  see the Scope decision.

**The first search covered Go only.** The class is not tied to Go, and the conformance review
(finding 1) said so. A second search, of bash, Python and Ansible YAML, is in the same search file
("second search"). It found **31 instances: 14 Ansible (A1-A14), 11 shell (S1-S11) and 6 Python
(P1-P6). None is fixed by this slice.**

**That second search is not independent.** The practitioner ran it after the Go rule existed,
because the independent-searcher agent could not be dispatched from a sub-agent seat. No rule for
those languages existed then, and the search did not open `.semgrep/` or `src-go/qa/ansible/`.
This is a named departure from clause 3.1's independent search for those languages. Slices 2 and 3
each run their own independent search before writing their rule, and reconcile with this one.

**Landed in slices** (the team coordinator's direction; issue #719):

1. Go: this rule, its 7 Go fixes and this report.
2. Ansible: A1-A14, with a qa-ansible rule.
3. Shell and Python: S1-S11 and P1-P6, with a semgrep rule for bash. Python gets a rule, or the
   reason it has none.

Each slice has its own rule, its own fixes and its own conformance review. Until slices 2 and 3
land, those 31 instances are known, counted and unfixed.

## Scope decision

Written at the reconciliation step, before the sweep, against the rule as of commit `e946c72b9`.

**The class, as named at attribution:** "A probe whose answer is read from its exit status alone,
where a non-zero status (any non-zero, or one code the probe's carrier can also produce) is taken
as the negative answer (absent, not installed, not running), although the command that carries
the probe can fail for its own reasons with the same status."

**Each part of the sentence, and whether the rule detects it:**

- "any non-zero ... taken as the negative answer": detected, in the `if`, `else`, after-the-`if`
  and tagless switch case forms, for `execx.ExitedNonZero` and `Code`/`ExitCode` `!= 0`, `> 0`,
  `>= 1` on an `ExitError` or a `Result`, and for a success test (`Code == 0`) whose answer is set
  only inside it. Shown by the `badexit` fixture (red) and the real tree (findings 1, 3, 7, 8).
- A command run's bare `err != nil` read as absence (any non-zero, and any failure to run):
  detected when the branch says so in words. Added after the search (finding 6); shown by the
  `badexit` fixtures `DebugInfo` and `BareIf` and the real tree (`tripwire.go:549`).
- "one code the probe's carrier can also produce": not detected. An in-class miss (findings 2, 4,
  5). Kept as the `beyondexit` fixture `ExactCode`.
- A non-zero test outside an `if` or a switch case (a returned or assigned boolean), a tagged
  switch on the code, and a bare `err != nil` behind a function that returns the error alone: not
  detected; in-class misses with no instance in the search. Kept in `beyondexit`.
- A path that hands the error to a call and still answers negative: not detected (the rule takes
  the call for a report). In-class where the call does not report; no instance in the search.
  Kept in `beyondexit` (`HandedOn`).

**Every finding of the search file**
(`CLAUDE/DBF/2026-12-22-wrapped-probe-exit-read-as-absence-search.md`):

| #   | Site                                                       | Marked                                                                                    |
| --- | ---------------------------------------------------------- | ----------------------------------------------------------------------------------------- |
| 1   | `internal/sysupdate/sysupdate.go:235-238` `userTool`       | caught (`sysupdate.go:236`), the originating instance                                     |
| 2   | `internal/ftpcamera/teardown.go:105-110` `firewallHas`     | inside the class, missed by the rule (exact code 1)                                       |
| 3   | `internal/sysupdate/sysupdate.go:250-263` `akmodsBuilding` | caught (`sysupdate.go:255`, the negated form)                                             |
| 4   | `internal/ftpcamera/remote.go:110-116` `findMount`         | inside the class, missed by the rule (exact code `findmntNone`, 1)                        |
| 5   | `internal/rclonerc/mounts.go:30-33` `Mounts`               | inside the class, missed by the rule (exact code 1 with empty stdout)                     |
| 6   | `internal/lightning/watch/tripwire.go:545-554`             | inside the class, missed by the first form; caught after the widening (`tripwire.go:549`) |
| 7   | `qa/changed/ahead.go:36-42`                                | caught (`ahead.go:40`)                                                                    |
| 8   | `qa/privatenames/publicrepos.go:108-118`                   | caught (`publicrepos.go:113`, the success test whose answer is set only inside it)        |

No finding is outside the class, so no Part B sentence is owed for one.

**Finding 6, widened.** The search found an instance the rule missed, and a rule can express it
(a command run's error is known by the call's result type). Clause 3.1, step 3: "Widen the
[Class] if the search found [Instances] the [Rule] would miss; narrow it if the [Rule] would match
code that does not carry the [Hazard]." The widening is commit `e946c72b9`, red on its own
fixtures and on `tripwire.go:549`.

**Findings 2, 4 and 5: narrower than the search showed, for fear of false positives.** An
exact code is the answer only when no carrier produces it: firewall-cmd's `--query-*` and
findmnt exit 1 for a plain "no", and sudo and findmnt also exit 1 for their own failures, while
`getent` 2 or `podman exists` 1 under no wrapper are sound. A rule flagging every exact code with
a negative path and no stderr test is expressible (the fixes themselves introduce that shape,
`quietNo`), but it would flag those sound sites; telling them apart needs each program's exit
table and the carrier the call goes through. This is not a toolchain gap under clause 3.2: the
project's Go rule host could carry the wider rule. The rule's Known limits in
`CLAUDE/GoProjectRules.md` say so. The part left undefended is referred under section 4: "Leaving a [Rule]
narrower than an independent search under clause 3.1 showed it should be, where the reason is
that the wider check is harder to build without [False positives] rather than that the [Hazard]
is absent from what it would add. The [Instances] the search found are fixed regardless; what
stays with the [Owner] is the [Class] left partly undefended." The three instances are fixed and
counted under Fixes.

**The handed-on exclusion.** The rule passes over a path that hands the error or the result to a
call. That is precision where the call reports the failure (`r.failed(line, err)`, `v.failed(..., res.Stdout)`), but I cannot write that the hazard cannot arise where the call only prints it
beside a negative answer, so it is not a Narrowing. Section 4: "Uncertainty is itself an
[Escalation] trigger. Where the [Practitioner] is not confident that code they are about to
exclude is free of the [Hazard], that exclusion is a [Suppression] and belongs to the [Owner],
whatever it is called." It is referred, with no instance found by the search there.

**Exclusions written as Narrowings** (clause 3.3 Part B: "Can the [Practitioner] write down why
the [Hazard] cannot arise in the code being excluded? If they can, the exclusion is a
[Narrowing], it is theirs to make, and they record that sentence."):

- A path ending in a `return` with a non-nil error: "the non-zero exit is returned as a failure,
  so no negative answer is given on it." Confirmed by the sweep: every such path in both modules
  returns or wraps the exit.
- A stated default (constants, none `false`, `0` or `""`): "the value is not a negative answer, so
  nothing is skipped, removed or changed as absent on it" (`open`'s tput width 80, `"unknown"`, an
  exit status such as `ExitCannotRun`). Confirmed by reading the sites the first sweep reported
  and this exclusion clears (`qa/helpertests/run.go:304`, `qa/plantests/run.go:386`).
- A condition that also reads the probe's `Stderr`: "the second test is the one the carrier
  cannot pass, so the exit alone is not read as the answer." Confirmed by search: the sites
  (`chatclientinfo`, `nvidiastatus`, `sudo`'s password case) test a phrase the tool prints.
- A success test with no `else` whose body assigns nothing declared before it
  (`qa/changed/run.go:607` marks a result in place): "no answer is set on success alone, so the
  other exits leave nothing at a negative value." Confirmed by reading the one site.

## Sweep and count

**Scope:** first-party Go in both modules, `src-go` and `src-go/qa`, every package (`./...`),
untagged build; `src-go/vendor/` (the kit's `execx`, `sudo`, `systemd`, `ui`) is excluded as
vendored, and `testdata/` and `_test.go` files by the rule. This slice's sweep is Go. The class
also occurs in bash, Python and Ansible YAML. The second search found 31 instances there, which
slices 2 and 3 sweep and fix (Independent search, above). **Counts across languages: 39 instances
found (8 Go, 31 other), 7 fixed (Go), 1 Go referred to ccy (lts-agentic-ccy#243), 31 remaining
for slices 2 and 3.**

**Count:** the rule alone, `go vet -vettool=<scratch tool> ./...` in each module: **5 findings**
before the fixes (3 in `src-go`: `sysupdate.go:236`, `:255`, `lightning/watch/tripwire.go:549`;
2 in `src-go/qa`: `changed/ahead.go:40`, `privatenames/publicrepos.go:113`), **1 after**
(`tripwire.go:549`). With the 3 exact-code instances the search found and the rule cannot see,
8 instances, as the search counted; a ninth, `ahead.go`'s `git merge-base --is-ancestor` read as
"not an ancestor" for any non-zero exit, was seen while fixing finding 7 and fixed with it.

**Narrowing during calibration**, before the sweep was counted (each excludes hazard-free code
only; sentences in the Scope decision): the first run over the tree also reported
`qa/all/gate.go:75`, `qa/changed/run.go:607`, `qa/helpertests/run.go:304`,
`qa/godeps/run.go:271` and `:289`, `qa/plantests/run.go:386` and `internal/promptgit/promptgit.go:73`.
Each was read: each returns or records the exit as a failure with its output (a `bad` struct,
`v.failed(..., res.Stdout)`, an exit status `ExitCannotRun`, `term.PassThrough(exitErr.Code)`
after writing git's stderr), or marks a result in place (`run.go:607`). The rule was changed to
pass a path that hands the result to a call or a return, a stated-default return and a success
test that sets nothing outside it, and the `goodexit` fixtures `Failure`, `Patched`, `Recorded`
and `CannotRun` keep those shapes clean.

## Fixes

All in commit `dc0671f6d`, each examined individually and each with a test that reproduces the
wrong reading, seen red before the fix and green after, except row (9), whose test was written
with the fix and has no red proof:

| Finding | Site                                     | Fix                                                                                                                            | Test                                                                                                                    |
| ------- | ---------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------- |
| 1       | `sysupdate` `userTool`                   | the probe is `command -v X >/dev/null \|\| exit 3`; only 3 is "not installed", any other exit fails the step                   | `TestAProbeWhoseCarrierFailsIsAFailureNotASkip` (exits 1, 2, 126, 127), `TestAToolTheUserDoesNotHaveIsSkippedNotFailed` |
| 3       | `sysupdate` `akmodsBuilding`             | only pgrep's 1 is no match; 2 and 3 fail the build check                                                                       | `TestAPgrepThatCannotLookIsAFailureOfTheWait`                                                                           |
| 7       | `qa/changed` `emptyDiffError`            | only a quiet 1 of `git rev-parse --verify --quiet` is a missing line; any other exit is "nothing was checked" with git's error | `TestARevParseThatFailsIsNotALineAbsentOnOrigin`                                                                        |
| (9)     | the same, `git merge-base --is-ancestor` | only a quiet 1 is "not an ancestor"                                                                                            | `TestAMergeBaseThatFailsIsNotHeadAhead` (written with the fix, not seen red on its own)                                 |
| 8       | `qa/privatenames` `publicRepoNames`      | only `git remote get-url`'s 2 is no origin; any other exit is an error, so the gate cannot run rather than skip the refresh    | `TestARemoteGitCannotNameIsAFailureNotNoRemote`, `TestACheckoutWithNoOriginIsNoComplaint`                               |
| 2       | `ftpcamera` `firewallHas`                | exit 1 is "absent" only with nothing on stderr (`quietNo`); sudo's failures stop the teardown                                  | `TestTeardownQueryWhoseCarrierFailsIsNotAbsent`                                                                         |
| 4       | `ftpcamera` `findMount`                  | the same `quietNo`; a findmnt failure is "could not list the rclone mounts", not "No rclone mount found"                       | `TestPreflightMountListingExitOneWithAnErrorIsNotNoMount`                                                               |
| 5       | `rclonerc` `Mounts`                      | exit 1 is no mount only with nothing on stdout or stderr                                                                       | `TestMountsNoneAndFailures` ("exit 1 with an error")                                                                    |
| 6       | `lightning/watch` tripwire               | **not fixed**: frozen tree; referred below                                                                                     | none                                                                                                                    |

The messages for real absence are kept. No instance was satisfied by suppressing the rule (there
is no suppression route) or by leaving the hazard in place; the one left is unfixed and referred.

## Decisions referred to the owner

1. **Finding 6, `src-go/internal/lightning/watch/tripwire.go:549`, in a frozen tree.** The tree
   moved to ccy's repository (`src-go/extracted-trees.tsv`) and `qa-extracted-trees` refuses an
   added or modified line under it, yet `play-teamchat-element.yml` still builds `teamchat-lightning`
   from it. The case `err != nil` after `execx.IsNotInstalled(err)` writes "debug extension ...:
   not installed, so the backtrace has no symbols" for every other exit and failure of
   `flatpak info <app>.Debug`; the fix is to say "not installed" only when flatpak's stderr says
   so and report any other failure as one. Section 4: "An [Instance] in code the [Practitioner] is
   not permitted to change is reported the same way, as a blocked decision with its count, and is
   never a reason to narrow the [Rule] so that it stops seeing it." And: "Accepting a known
   [Instance] as unfixed for any reason." Count: 1 found, 0 fixed, 1 remaining. What fixing it
   takes: either the owner allows that one edit under the freeze, or the fix lands in ccy's
   repository and this tree is removed (Plan 00270 Task 4.4) or switched to the release. **The rule
   is therefore left out of `rules.All()`**, defined, tested and catalogued, not merged in a weaker
   form; registering it is one entry in `All()`, a `ruleScopes` row, a catalogue row and the count
   in `rules_test.go` (96 to 97), once that finding is gone.
2. **One exact code (findings 2, 4, 5) left undefended**, because the wider check is harder to
   build without false positives (not a toolchain gap: the Go rule host could express it). Section 4:
   "Leaving a [Rule] narrower than an independent search under clause 3.1 showed it should be,
   where the reason is that the wider check is harder to build without [False positives] rather
   than that the [Hazard] is absent from what it would add. The [Instances] the search found are
   fixed regardless; what stays with the [Owner] is the [Class] left partly undefended." Count: 3
   found, 3 fixed, 0 remaining; the class's exact-code part stays undefended.
3. **The handed-on exclusion.** A path that hands the error or the result to a call and still
   answers negative is not flagged, because the rule cannot tell a call that reports from one that
   prints beside the answer. Section 4: "Uncertainty is itself an [Escalation] trigger. Where the
   [Practitioner] is not confident that code they are about to exclude is free of the [Hazard],
   that exclusion is a [Suppression] and belongs to the [Owner], whatever it is called." Count: no
   instance found there by the search or by reading the sites the exclusion clears.
4. **Noted, not changed:** `project_error_folded_to_absence` (`foldabsence.go`) is defined but
   not in `All()`; its catalogue entry says why (one site, `keeper/seats.go:234`, awaits an owner
   decision, Plan 00266). Found during this work; this remediation does not touch it.

## Permanence

**Not yet blocking.** The rule is not in `rules.All()`, so the Go gate does not run it: registering
it while it still reports the frozen `tripwire.go:549` would fail the gate on every full run, and
the method forbids merging it weakened (Decisions, item 1). Once that finding is gone, adding
`ExitFoldedToAbsence` to `All()` (with its `ruleScopes` row, `scopeGeneric`, its catalogue row and
the count 97 in `TestAllIsValid`) makes it blocking in `scripts/qa-go-qa.bash`, which
`qa-changed.bash` and `qa-all.bash` run, and which `.github/workflows/qa.yml` runs through them;
this run did not change that configuration.

**Entry point run on the fixes** (`./scripts/qa-changed.bash --base origin/F44` in the worktree,
at `dc0671f6d`): docs passed; go-qa over both modules passed fmt, record, suppression, docs,
golangci, analyzers (the 96 registered rules), deadcode, vuln, mod and build; its test stage
failed only in `qa/cmd/qa-js`, whose four real-ESLint tests need `extensions/node_modules`, which a
fresh worktree does not have ("the checkout's extensions/node_modules (cd extensions && npm ci) is
needed for this test"). Every package this remediation changed passed, `qa/rules`
(`TestExitFoldedToAbsence`) included. The missing `node_modules` is an environment gap of the
worktree, filed as issue #730 and not fixed here. A second entry-point run, started on `18dba5f89` (the
work commits since are only `CLAUDE/DBF/` records), passed docs and was ended by its own 50-minute limit while the machine's load
stood near 60, so it gave no verdict. GitHub CI judges the merge commit that lands this slice.

## Toolchain and detector gaps

- **The exact-code part of the class** (findings 2, 4, 5) is not a toolchain gap: a wider rule is
  expressible, and is left unbuilt for its false positives, which is section 4's referral
  (Decisions, item 2), recorded in the rule's Known limits.
- **No single-rule harness over the real tree:** the driver runs only `rules.All()`, so a rule
  not yet registered can be run over the tree only through a scratch `unitchecker` main, which
  the TDD hook makes need a scratch test file too. A mechanism gap of the toolchain, worked round
  here, reported to the coordinator for logging.
- **No manifest declaration** of the method or toolchain versions, and no known-gap record; not
  added (the declaration is the owner's).

## The original defect

`userTool` now probes with `command -v <tool> >/dev/null || exit 3` and reads only exit 3 as
"not installed, skipping"; sudo's own exit 1 and a shell's 2, 126 or 127 fail the step
("Warning: <line> failed (...)", journalled, and counted in `Result.Failed`).
`TestAProbeWhoseCarrierFailsIsAFailureNotASkip` reproduces the wrong reading for each of those
exits. It was observed failing in the working tree, on the code of `e946c72b9` before the fix was
written ("a probe that could not answer must fail the step, got failed []"); the test itself is
added in `dc0671f6d`, so that red state is not recoverable from a commit. It passes at
`dc0671f6d`, with
`TestAToolTheUserDoesNotHaveIsSkippedNotFailed` holding the real absence and its message.

## Conformance review

**Review 1, at `ab1cc8048`: not yet conformant.** Its record is
`2026-12-22-wrapped-probe-exit-read-as-absence-review.md`, committed as returned in `b9a0d92b8`.

- Finding 1, the search and sweep were Go only: this was answered by the second search and by
  slicing.
- Findings 3 and 6, the record: fixed in `18dba5f89`.
- Finding 5, row 9 has no red proof: stated under Fixes.
- Findings 2 and 4 stand as recorded: the rule is not yet blocking (Permanence), and the
  handed-on exclusion is referred (Decisions, item 3).

**Review 2, at `18dba5f89` (slice 1, Go): not yet conformant.** Its record is
`2026-12-22-wrapped-probe-exit-read-as-absence-review-2.md`. It found the Go work conformant and
reproduced it: the rule alone reports 1 finding (`tripwire.go:549`), 0 in `src-go/qa`.

- Its finding 1, the non-Go instances missing from this report, is fixed in this revision: see
  Toolchain, Independent search, and Sweep and count.
- Its finding 2, the second search not independent, is recorded under Independent search.
- Its finding 5, a stale record, is fixed here.
- Its findings 3 and 4 are review 1's findings 2 and 4, unchanged.

**Review 3, at `0ebd3ffdf`, of the record only: conformant on the record findings.** Its record is
`2026-12-22-wrapped-probe-exit-read-as-absence-review-3.md`. It confirmed review 2's findings 1, 2
and 5 resolved, and its findings 3 and 4 accurately recorded as referred. It raised one minor
point: the claim of a second entry-point run was not shown. That sentence now gives the run's
real result, under Permanence.
