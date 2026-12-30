# Conformance review, eleventh: deployed-command-verb-unchecked (issue #709)

Reviewer: an independent reader of the Defence Before Fix method, specification 1.1.0 (sha256 727ff29e...b2d5, 81171 bytes), sections 3, 4, 7 and 8.

- **Work reviewed:** `c9f29c14c` to `a6e4efafb`, and the record commit `5cf6e7ffa` (one file, this report), over the tenth review's `e2fb32930`. The F44 merge (`442555fe4`, the build repair `425417108`) sits between them.
- **Earlier reviews:** `-review.md` to `-review-10.md`.
- **Who did what.** I read the report, the specification, the round's code and test diffs and `CLAUDE/QA.md` through the forge's API, and ran no code. The reproduction was run by a team agent that is neither the practitioner nor me, each commit in its own detached worktree, nothing edited, `go test -p=1 -count=1 ./ansible/` in `src-go/qa`. Its output is quoted.

## Verdict

**Does not conform yet.** The reproduction confirms the reds and the final green, and contradicts one statement of the record: the record says the fix commit `75236c49d` is green, and it is not. Section 7 asks for red at the commit that introduced the defence and green at the final commit, which holds; clause 3.3 asks for the red and the fix as commits that show it, which holds for `25093ef29` and not for `75236c49d`.

- N34 to N37 are answered in the record and the answers match the code and tests I read.
- Four new findings, none with an instance in today's tree: N38 (REPORT, two readings that can report a call without the hazard are not recorded as decisions), N39 (REPORT, a departure not listed), N40 (REPORT, no independent count after the widening), N41 (REPORT, the record's green claim for `75236c49d` is false).

## Reproduction (section 7)

| Commit             | Run                            | The record says                             | Result                                                                                                                                                                                                                                              |
| ------------------ | ------------------------------ | ------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `c9f29c14c`        | the package                    | FAIL, 33 failing checks in 5 test functions | exit 1, **6** failing tests: ReadsAnItemByTheLoopThatNamesIt, ReadsAnInstallsItemByTheLoopThatNamesIt, ReadsAVerbATemplateWrites, GlobDirReadsAClassAsPythonsFnmatch, ReportsNoClassPythonReads, ProbeCensusClassifiesEveryRegisterAndReadOfTheTree |
| `c6ebcdb68`        | the package                    | FAIL, two tests, 11 rows                    | exit 1, 2 failing: JudgesEveryPairOfChoices, ReportsMoreChoicesThanItReads                                                                                                                                                                          |
| `75236c49d`        | the package                    | green                                       | exit 1, **1 failing**: ProbeCensusClassifiesEveryRegisterAndReadOfTheTree                                                                                                                                                                           |
| `25093ef29`        | the package                    | `ok`                                        | exit 0                                                                                                                                                                                                                                              |
| `5cf6e7ffa` (head) | `bash scripts/qa-ansible.bash` | exit 0, "no violation of the 40 checks"     | exit 0 (the pass line was not quoted to me)                                                                                                                                                                                                         |

Not rerun: the originating symptom at `828c9eb47` (the tenth review reproduced it; this round does not touch it), and the count of the 33 checks.

## The tenth review's findings

1. **N34, `{{ item }}` inside a loop with its own `loop_var`: resolved.** An item is read by the loop that names it. `TestDeployedCommandVerbUncheckedReadsAnItemByTheLoopThatNamesIt` has ten rows through the whole rule (the call's own variable, the include's item checked and not, nearer and farther include, the same variable in two loops, no loop, a looped assert that does and does not test the include's item); the install side has its own test.
2. **N35, verbs the gate could read taken as values: resolved.** A word holding a template is judged as each text it can be. `TestDeployedCommandVerbUncheckedReadsAVerbATemplateWrites` has 26 rows, including the forms that must stay a value (a filter's default, a filtered conditional, a branch no file sets). `QA.md` and the report say a value is what only a run gives.
3. **N36, a fileglob class Python reads and Go's regexp refuses: resolved.** A class is matched as `fnmatch` matches it (`TestGlobDirReadsAClassAsPythonsFnmatch`, eight patterns), and a task that runs no installed command has no finding for such a pattern.
4. **N37, the stale reproduction sentence and the gap stated too widely: corrected** in the Proof section, the Scope table, `QA.md` and the package doc.

## New findings

### N38. Two readings that can report a call without the hazard are not recorded as decisions (REPORT; clause 3.1 upper bound, section 4)

- (a) A command written with the very template an install's dest names it by is judged as that install's command, even where the variable differs between the plays that run. (b) A command line, or a command's own name, with more than 1024 possible texts is a finding whatever it runs.
- Clause 3.1: "One report on code that does not carry the Hazard is enough; there is no tolerated rate." Each reading is a choice of a possible false report over a missed call. The choice may be right, but a known report class the practitioner cannot exclude is the owner's under section 4.
- The report names neither in the Scope decision, the departures or the referred decisions; the round account says only that a command a template names was tested and that past 1024 a finding is made.
- **Effect in the tree: none.**
- **To resolve:** state both in the Scope decision with the reason each cannot be excluded, and refer each under section 4 with the count (zero in the tree), or narrow it.

### N39. A departure from clause 3.3 Part A is not listed with the others (REPORT; low)

- The round's three fixtures arrived in the green commit `75236c49d`, not in the red. The report says each was seen red with a fault planted in a copy, which is not a commit a reviewer can check out. The unit tests, red in a commit of their own, catch the same three faults, so the proof survives; the fixtures are extra records.
- "Two departures in these rounds" does not list this. List it, with the sentence that the unit tests carry the red.

### N40. The zero count after this round's widening has no independent corroboration (REPORT; clauses 3.4 and 3.1)

- The sweep over the tree merged with F44 is "none", from the entry point, which is the rule's own run. The tenth review's argument covers the N35 forms; the two readings added in this round (every pair of a call's choices, the same-template pairing) are not covered by it.
- **To resolve:** one search by a technique that does not run the rule (calls of an installed command whose words hold a conditional, a `~` or a variable, read for a verb not checked), recorded with what it found.

### N41. The record says `75236c49d` is green, and it is not (REPORT; clauses 3.3 and 3.4, section 7)

- **Resolved at `6638d17a7`.**
- Reproduced: at `75236c49d` the package run exits 1, with one failing test, the census test, whose rows arrive in `583ae87c6`. `25093ef29` is the first commit where the package is green. The report names `75236c49d` as the green of `c9f29c14c`, and says the red is "33 failing checks in 5 test functions", where the run shows 6 failing tests at that commit (the census test is the sixth).
- **Effect on the code: none.** This is a finding of the record. Whether the failing census test at the fix commit makes a bisection land on a red commit is for the practitioner to say in the plan.
- **To resolve:** a new commit (no rewrite) that says the round turns green at `25093ef29`, that `75236c49d` is green except the census test which `583ae87c6` completes, and the count of 6 tests at `c9f29c14c`.

## What passed in this round

- **Clause 3.3.** `c9f29c14c` and `c6ebcdb68` are commits of their own and are red when rerun, each for the reason its message states. The choices tests build calls from real YAML and assert the rule's findings. The three rows of `a6e4efafb` each name a planted fault.
- **Clause 3.4.** Past 1024 texts a word is one mark and nothing is read in part. The count of 23, all fixed, is unchanged and no narrowing was applied to reduce it.
- **Clause 3.5.** The entry point exits 0 at the head (rerun). The rule files at the head are the blobs of `25093ef29`, so "the last change to the rule" holds.
- **Clauses 3.6, 8.4.** `QA.md` states the correct construction for each form and the two new readings; the identifier and its resolution are unchanged.
- **Section 4.** The four referrals are unchanged and stay the owner's.

## What I did not read or run

I ran no code. I did not read the fixture files, the earlier reviews or the independent searches in full, and the report only where this file cites it. I did not see the entry point's pass line.

## What would close this review

1. N41 corrected by a new commit, N38 stated and referred (or the readings narrowed), N39 listed, N40's search recorded.
2. The report's closing paragraph changed to name this review as the one that confirmed the round, only once the review has returned YES.
3. A reader's rerun of the head after those commits (the entry point, and the package at the commit that carries the correction).

Done since, added by the report's author: item 1 at `6638d17a7` (N41), `78f0ceab5` (N38, N39, and N41's count of tests) and `bc4b0058f` (N40); item 2 at `3f1069bf1`. Item 3 was not run again: the commits after `5cf6e7ffa`, which the entry point was rerun at, change only the reports, and the final verdict below was given on that ground.

## Verdict (final, at bc4b0058f)

**Partial conformance, not Conformance.** Every clause of section 3 was followed but for clause 3.1's ordering (the one search made before the rule was not independent) and clause 3.3 Part A in the three places the report lists. The record is accurate and the reproduction rests on a rerun by an agent that neither wrote the work nor this review. N38, N39, N40 and N41 are resolved: N38 stated and referred (referral 5), N39 listed, N40 by a third search recorded with what its searcher had seen, N41 corrected. The owner decides whether the codebase keeps the departures.
