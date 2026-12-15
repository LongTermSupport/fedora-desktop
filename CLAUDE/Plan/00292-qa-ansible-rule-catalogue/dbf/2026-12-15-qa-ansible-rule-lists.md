# Defence Before Fix report: qa-ansible rule lists (issue #659)

## Specification followed

Defence Before Fix specification, the copy the dbf skill's refresh script listed from its data
directory (cached `SPEC.md`), read for clauses 3.1, 3.3 and section 4 while writing this report.

## Toolchain

- Language: Go (the gate is the nested module `src-go/qa`, package `qa/ansible`), with Markdown
  and one bash wrapper that describe it. Guide used: the Go guide; Markdown and the wrapper have
  no guide of their own and are read by the same Go test.
- Rule host: the package's own Go tests (`src-go/qa/ansible/catalogue_test.go`). The class is a
  property of this one package (its hand lists against its own checks), so a package test
  reading the package's source with `go/parser` is the narrowest host that sees it; a
  `go/analysis` rule in `src-go/qa/rules` would have to know this package's report layout, which
  no other package shares.
- Entry point: `scripts/qa-go-qa.bash` (go-qa, `go test` over both modules), run by
  `qa-changed.bash` for a `src-go/` change and by `qa-all.bash`; CI runs both.

## Defect and class

- Defect (issue #659): the gate's pass line names only some of the checks it ran, so a pass
  reads as a narrower verdict than it is, and a reader cannot tell from it that a check ran.
- Class: **a hand-written list of the gate's checks** (the pass line, `--help`, the report's
  failure messages, the count line, comments and docs that list or count the checks) **kept apart
  from the checks the scan can report**.
- Hazard: a hand list falls behind when a check is added, so the gate's own words misstate what
  it checked: a pass that does not name a check, help that hides one, a failure reported under
  another check's name.

## Rule

Eight tests in `catalogue_test.go`. The checks the scan can report are read from the package's
source (every string constant named `rule*`, and the label of every literal `"  ERROR (X): "`),
so a new check is found without anyone listing it.

1. `TestThePassLineNamesEveryCheckTheScanCanReport`: the pass line names every check.
2. `TestTheHelpNamesEveryCheckTheScanCanReport`: `--help` names every check.
3. `TestEveryViolationLineIsBuiltFromARuleConstant`: every stdout violation line is built by
   one helper (`errorLine`) from a rule constant, or a group constant whose findings carry their
   rule; no other code writes the `ERROR (` prefix.
4. `TestNoCommentCountsTheChecks`: no comment in the package counts the checks.
5. `TestEachFailureInTheReportNamesItsOwnCheck`: every check run over one tree; each failure of
   the machine report starts with the check its stdout line names.
6. `TestTheQADocNamesEveryCheckTheScanCanReport`: CLAUDE/QA.md's gate row names every check.
7. `TestNoGateDocListsSomeOfTheChecks`: the command's `main.go`, the wrapper and src-go/CLAUDE.md's
   paragraph on the gate name every check or none, and count none.
8. `TestNoDocNamesACheckByNumber` (added after the conformance review, finding 1): no line that
   names the gate, in the top-level CLAUDE/ topic files, `docs/` or src-go/CLAUDE.md, and no line
   of the package's source, tests included, names a check by the word check and a number. The
   gate keeps no numbered list, so such a name is a hand-kept pointer the reader cannot resolve.

Next wider rule considered and not built: the "every or none" test of test 7 over every Markdown
file in the repository that mentions `qa-ansible`. Not built because the other mentions are the
per-rule sections of CLAUDE/QA.md and AnsibleStyle.md, plan records and journals. Each names the
one rule it is about, or records history, and none is a list of the gate's checks. The hazard of
test 7 (a reader taking a part list for the whole) cannot arise in a line naming the one rule it
describes. Confirmed by `git grep -l qa-ansible -- '*.md'` and reading each hit outside
`CLAUDE/Plan/`. That reading did not first notice that AnsibleStyle.md named its three rules by
number. The conformance review found it, and test 8 now covers that form.

## Proof

Red, each as a commit of its own before any instance was fixed:

- `16bbe7819` (tests 1-5): red on the code before the fix. The pass line left out 28 checks;
  `--help` left out 8; 11 violation lines were built by hand; 5 comments counted checks; the
  report misnamed six failures.
- `8873235cf` (tests 6-7, the widening to the docs): red in a detached checkout of that commit.
  The QA.md row did not name audience, scope, fail-fast, self-ref var or sudoers-rule; `main.go`
  named 2 of the checks and the wrapper 6.
- `6a2eca4fa` (test 7 widened to src-go/CLAUDE.md): red in a detached checkout of that
  commit, on the paragraph's part list.
- `84577f43b` (test 8, the widening to checks named by number): red on 3 lines of
  CLAUDE/AnsibleStyle.md and 8 comments of `scenarios_test.go`.

The count line's labels (finding B, below) were seen red in `TestSummaryFailCountsEachList` and
`TestMainReportsEveryCheckInOrder`, before `c7d99f7d5` built them from the rule constants.

Green: at the final commit `99fd1ea81`, all eight tests pass with `go test ./ansible/ ./cmd/qa-ansible/`, golangci-lint is clean, and `./scripts/qa-ansible.bash` passes over the whole
tree with the new pass line. `qa-changed.bash` passed on that content. Tests 1-7 were first green
at the sweep commit `cb0cdb552`, where test 8 did not exist yet.

## Independent search

`search-qa-ansible-rule-lists.md` beside this report, made by the independent searcher before
any test existed. Techniques: a text search (every rule constant, emit site and failure message)
and a reading of the report, run, help and doc code paths. What each found that the other could
not have checked is the search file's section 5: text search closed the set of rule IDs and found
the zero counts of "sudoers" and "audience" in QA.md's long row; reading found that audience and
guessed-uid findings sit in other checks' slices and are worded as them, that scanPlayUX's doc
leaves out three rules its body calls, and that one JSON message serves twenty rules.

## Scope decision

Class sentence, unchanged from step 1: **a hand-written list of the gate's checks kept apart from
the checks the scan can report**.

Each part of the sentence, and whether the rule detects it:

| Part                                    | Detected by                 | Shown by                        |
| --------------------------------------- | --------------------------- | ------------------------------- |
| pass line                               | test 1                      | red at `16bbe7819`              |
| `--help`                                | test 2                      | red at `16bbe7819`              |
| a check's stdout label written by hand  | test 3                      | red at `16bbe7819` (11 sites)   |
| the report's failure messages           | test 5                      | red at `16bbe7819` (6 misnamed) |
| a comment that counts the checks        | test 4                      | red at `16bbe7819` (5 comments) |
| a comment that lists part of the checks | not by test 4 (counts only) | in-class miss, below            |
| the count line                          | not a list of checks        | outside, below                  |
| a check named by number in a doc        | test 8 (widened)            | red at `84577f43b`              |
| CLAUDE/QA.md's gate row                 | test 6                      | red at `8873235cf`              |
| `main.go` doc and the wrapper header    | test 7                      | red at `8873235cf`              |
| src-go/CLAUDE.md's paragraph            | test 7 (widened)            | red at `6a2eca4fa`              |

Every finding of the search file:

- A (pass line, 17 left out): caught by test 1.
- B (count line): **outside the class.** Sentence: the count line is a count per result list,
  not a list of the checks, so it cannot claim a check ran or did not; each result list has its
  count, which `TestSummaryFailCountsEachList` pins. Confirmed by reading `Summary` and the
  `Findings` fields: one count per field. Its two mislabels (audience inside scope, guessed uid
  inside fact var) were the report's slices, and are fixed with the slices (D). Its labels were
  still written by hand: `scope/guard`, `guessed uid` and `play ux` were not the IDs the pass
  line uses. That is a naming fault, not a check left out. The qa-reviewer pass found it, and in
  `c7d99f7d5` each label is built from its rule constant and pinned by the line's two tests.
- C (`--help`, 3 left out): caught by test 2.
- D (JSON messages; guessed uid and audience mislabelled; one play-ux message for twenty rules):
  caught by test 5.
- E, package comments (walk.go, run.go `Scan`, playux.go ×3 counting "eight"/"six"): caught by
  test 4. The scanPlayUX doc's part list with no count: **inside the class, missed by test 4.**
  Handled below.
- E, `main.go` doc and the wrapper header: caught by test 7 (widened at `8873235cf`).
- E, src-go/CLAUDE.md paragraph (marked out of scope by the searcher): inside the class; caught by
  test 7 once widened (`6a2eca4fa`).
- F (QA.md row 190: sudoers-rule, scope, audience left out): caught by test 6 (widened at
  `8873235cf`).
- Finding 32, the not-YAML finding with no ID: **outside the class.** Sentence: it is not a
  check but a file no check could judge, and it is reported under the label of the check that
  tried to parse the file (`play-ux`, or a rule's own label), so no list of checks is wrong for
  leaving it out. Confirmed by search: `grep -n "cannot be parsed as YAML"` gives the five sites,
  each appending to its own check's result list.

Found by the conformance review, not by the search: checks named by a number ("Check" and a
digit), a numbering from the bash gate that the Go gate does not keep. There were 3 lines in
CLAUDE/AnsibleStyle.md and 8 comments in `scenarios_test.go`. These are **inside the class**
(a hand-kept name for a check, apart from the catalogue). Test 8 was added to catch them, and
committed red at `84577f43b`.

Test 8 does not read plan folders. Sentence: a plan folder is a dated record of the work as it
stood. Its journals are append-only and its completed plans are history, so a reader takes a
check named there to be the gate of its date, not of today. Confirmed by search:
`git grep -nE '[Cc]heck [0-9]' -- 'CLAUDE/Plan/*' | grep -i ansible`, run at `84577f43b`, gives
30 lines. They are in the active plans 00061 (12), 00065, 00109, 00137, 00153 and 00192 (1 each),
and in the completed plans 00076 (1), 00077 (10) and 00228 (1), plus 1 in the Completed index.
Those in 00109, 00137 and 00153 are not the gate's checks: they are acceptance-script checks and
a test count. The rest are records of the bash gate's numbering. The completed plans are history
and were left as they are; the first count of this search, before the second review, missed them.
The one active plan whose text describes the gate as it is today (00065, PLAN.md line 57) was
fixed regardless.

The in-class miss, a comment listing part of the checks without counting them (scanPlayUX's doc):
test 4 reads counts, not lists, because a comment that names a few rules is how a function
documents which of them it runs, and "every or none" over every comment would flag each such
doc. That is the ground of section 4's last bullet, a wider check harder to build without false
positives, and so the owner's decision: referred below. The instance is fixed regardless: the
doc now names no rule and points at the catalogue.

Clauses relied on, quoted verbatim:

- Clause 3.1: "If an independent search finds [Instances] the [Rule] missed, the [Class] was drawn
  too narrowly and the [Rule] MUST be widened until it catches them." Hence the two widenings
  (QA.md, the wrapper, `main.go`, src-go/CLAUDE.md).
- Clause 3.3 Part B: "Can the [Practitioner] write down why the [Hazard] cannot arise in the code
  being excluded? If they can, the exclusion is a [Narrowing], it is theirs to make, and they
  record that sentence." Hence the count line and the not-YAML finding, each with its sentence
  and its confirming search.
- Section 4: "Leaving a [Rule] narrower than an independent search under clause 3.1 showed it
  should be, where the reason is that the wider check is harder to build without \[False
  positives\] rather than that the [Hazard] is absent from what it would add. The [Instances] the
  search found are fixed regardless; what stays with the [Owner] is the [Class] left partly
  undefended." Hence the referral of the comment part lists.

## Sweep and count

Order, stated as it happened: the code half of the fix was drafted in the working tree after the
first red commit and before this Scope decision was written; the decision led to two widenings,
each committed red before any of that draft was committed. This report, with the decision, is
committed before the sweep commit.

Scope: the package `src-go/qa/ansible` (non-test source), its command `src-go/qa/cmd/qa-ansible`,
`scripts/qa-ansible.bash`, CLAUDE/QA.md's gate row, src-go/CLAUDE.md's paragraph, and the gate's
spec (`SPEC-qa-ansible.md` E18, E19), which pinned the old pass line and report keys.
Instances: 1 pass line, 1 help text, 11 hand-built labels, 6 misnamed report failures (from 3
causes: a shared fact-var message, audience in the scope slice, one play-ux message), 5 counting
comments plus 1 part-list comment, 2 code docs (`main.go`, the wrapper), 2 Markdown lists (QA.md,
src-go/CLAUDE.md), and the spec's E18 and E19. After the conformance review, with test 8:
3 numbered check names in CLAUDE/AnsibleStyle.md, 8 in `scenarios_test.go`, and 1 in plan
00065's PLAN.md, which is outside test 8's scope and was fixed by hand.

## Fixes

One answer is right for all: a catalogue in the package (`catalogue.go`, `checkCatalogue`: each
check's ID and what it reports) from which the pass line, `--help` and each failure message are
built; the `rule*` constants for the checks that had none; `errorLine` for every stdout label;
their own result lists for audience and guessed uid (report keys `audience`, `guessedUid`). The
comments and docs name no check and point at the catalogue or `--help`; QA.md's row keeps its
links to the rule sections and names every check by its ID. Each instance was examined
individually; none received a fix by pattern alone.

## Decisions referred to the owner

1. Under section 4: "Leaving a [Rule] narrower than an independent search under clause 3.1 showed
   it should be, where the reason is that the wider check is harder to build without \[False
   positives\] rather than that the [Hazard] is absent from what it would add. The [Instances] the
   search found are fixed regardless; what stays with the [Owner] is the [Class] left partly
   undefended." A comment in the package that lists part of the checks without counting them is
   not detected (test 4 reads counts). Fixed: 1 (scanPlayUX's doc). Remaining: 0. What would
   catch it: "every or none" over each comment. That check was measured with a throwaway
   program over the package's non-test source, run after the conformance review (finding 3).
   It flags 62 comment groups that name some but not all of the 31 checks, and each one read is
   the doc of a function, file or field for the one or few checks it implements. To try next: an
   allowlist of the functions that run a named subset.

## Permanence

The tests run in the Go gate (`scripts/qa-go-qa.bash`) on every `src-go/` change, locally through
`qa-changed.bash` and in CI. A failure names the check and the place, and points at the catalogue
or `qa-ansible --help`.

## Toolchain and detector gaps

None beyond the referral above.

## The original defect

Issue #659's pass line now reads `✓ ansible: no violation of the 31 checks (<every ID>); …`, built
from the catalogue; `TestSummaryPass` and test 1 pin it.

## Conformance review

Review file: `2026-12-15-qa-ansible-rule-lists-review.md` beside this report. It reviewed the
work from `16bbe7819` to `cb0cdb552`.

Verdict as returned: conforms, with three non-blocking findings. Red was reproduced at
`16bbe7819`, `8873235cf` and `6a2eca4fa`, and green at `cb0cdb552`, with all seven tests of that
commit and `qa-ansible.bash` passing. The reviewer's run of `qa-go-qa.bash` was stopped by its
own time limit in the test stage, after the earlier stages had passed. The reviewer left it as
unverified; this session's `qa-changed.bash` runs, which include the go stage, passed.

1. Medium, about the work: numbered check names in CLAUDE/AnsibleStyle.md and
   `scenarios_test.go`. Resolved by widening the rule (test 8, red at `84577f43b`) and fixing
   every instance in `99fd1ea81`.
2. Low, about the report: the next-wider-rule paragraph said no other Markdown mention could
   carry the hazard. Resolved by revising that paragraph and the Scope decision in this report.
3. Low, about the work: the referral's claim about false positives was untested. Resolved by
   measuring it (62 comment groups), recorded in the referral. The rule is unchanged, so this
   changes no commit of the work.

A finding about the work called for a second review, of the new final commit `99fd1ea81`. It is
the "Second review" section of the review file.

Second verdict as returned: conforms. Findings 1 to 3 were resolved, and the reviewer found
nothing new against the work. Red was reproduced at `84577f43b` on exactly the 11 lines, and
green at `99fd1ea81` (all eight tests, and `qa-ansible.bash`). The full `qa-go-qa.bash` was not
re-run by the reviewer. The false-positive measurement came out at 61 against this report's 62,
which the reviewer took as reproduced in size. Two low findings were about the report:

- A. The plan-folder search result left out three completed plans. Resolved by revising that
  paragraph of the Scope decision.
- B. The Proof section's green line named no commit. Resolved by naming `99fd1ea81` there.

Both are findings about the report alone, and the commits of the work are unchanged.
