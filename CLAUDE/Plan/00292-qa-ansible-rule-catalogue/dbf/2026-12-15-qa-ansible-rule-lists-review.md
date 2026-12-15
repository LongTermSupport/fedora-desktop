# Conformance review: qa-ansible rule lists (issue #659)

Reviewer: the Defence Before Fix conformance reviewer. All runs were made in detached worktrees
of the commits named, with the specification's sections 3, 4, 7 and 8 read first.

## Reproduction

Red, through the Go tests the gate runs (`go test` in the nested `src-go/qa` module):

| Commit      | Result                                                                                                         |
| ----------- | -------------------------------------------------------------------------------------------------------------- |
| `16bbe7819` | FAIL, five tests red: pass line, `--help`, violation lines, comment counts, report failure names               |
| `8873235cf` | FAIL, seven red: the five above plus the QA.md row test and the gate-doc test (tests 6 and 7 are new and fire) |
| `6a2eca4fa` | FAIL, the same seven red (test 7 reads src-go/CLAUDE.md and fires on it; no fix was in the history yet)        |

Green at `cb0cdb5527c811b7eb6ff602f2e94ed17351a270`: `go test -v ./ansible/ ./cmd/qa-ansible/` passes
and each of the seven catalogue tests is listed as run and PASS, so the rule was loaded.
`./scripts/qa-ansible.bash` over the tree exits 0 and prints the new pass line (31 checks, each
named). `./scripts/qa-ansible.bash --help` prints the list from the catalogue.
`./scripts/qa-go-qa.bash` (the project entry point) was started at the final commit. At the time
of writing its stages through lint, vet, deadcode, project rules, vuln and build had passed, and
the run was then ended by the reviewer's own 550 second limit (exit 124) during the whole-module
test stage. That stage is therefore unverified by this review; the coordinator should read the CI
result for it. The red/green claim therefore rests on the targeted
`go test` runs above, which are the same tests go-qa runs.

The originating symptom (pass line naming a part of the checks) was rerun at the final commit
through `qa-ansible.bash`: the pass line now names every check.

## Verdict

Conforms, with two findings against the work (low and medium) and one against the report (low).
None blocks.

## Findings

### 1. Medium, about the work: stale positional check references left in AnsibleStyle.md (clause 3.1, steps 2 and 3; clause 3.4)

CLAUDE/AnsibleStyle.md lines 179, 347 and 375 say the gate enforces a rule as "Check 5",
"Check 4" and "Check 4b". The gate has no numbered checks any more (the pass line and `--help`
use the catalogue's IDs), so these are hand-written pointers to checks by a position that no
list carries. This is a hand-written reference to the gate's checks apart from the catalogue:
the same hazard (a reader cannot map the words to what the gate runs), and it will drift again
when a check is added. The report's Next-wider-rule paragraph says every other Markdown hit was
read and found to name one rule; these three hits name a rule by ordinal and were not
mentioned, and neither the search file nor the report lists AnsibleStyle.md. Also
`scenarios_test.go` carries "Check 1" to "Check 7" comments, which the numbering of the same
vanished scheme.
Resolve: replace the ordinals with the rule IDs (they resolve through `qa-ansible --help` and
CLAUDE/QA.md), then record in the report that these hits were examined and fixed; consider
widening test 7's list of docs, or recording why the wider "every Markdown file" rule was not
built given that an instance of the hazard exists outside the three files it reads (the report
presently says none exists, which this refutes for that rule's narrower sentence).

### 2. Low, about the report: the "next wider rule not built" sentence is contradicted by finding 1 (clause 3.1 lower-bound paragraph; section 4, fifth bullet)

The report rejects the all-Markdown rule because "neither is a list of the gate's checks, so the
hazard cannot arise there, confirmed by `git grep`". The grep shows AnsibleStyle.md names
checks by ordinal. The sentence is not true as written; once finding 1 is fixed the report
should say what was found and fixed, or the rule should be widened. If it stays unbuilt for
a harder-to-build reason, that is the owner's decision under section 4.

### 3. Low, about the work: the referral on part-list comments rests on an untested claim (clause 3.3 Part B, section 4)

The report refers to the owner that "every or none" over each comment "flags every function doc
that names the rules it runs". That claim was not shown (no run of such a check over the package
is recorded). The referral is within section 4's last bullet only if the wider check was
actually found hard to build without false positives. A short recorded attempt (count of
comments such a check flags in the package) would back it. The one found instance is fixed, so
this does not leave a known instance unfixed.

## Checked and found conforming

- Rule: seven Go tests that read the package's own source with `go/parser`; a Go test is the
  detector host the project's Go guide allows for a class tied to one package. It reads code, it
  does not execute the thing it judges, except test 5, which runs the scan over a tree to
  compare two outputs (acceptable: that part is the behaviour pin under section 6).
- Red proofs survive as three commits of their own, each before the sweep; the sweep commit
  `cb0cdb552` is the only fix commit.
- Independent search was written before any test existed (`16bbe7819` adds the search with the
  first test, the search file states it read no rule), names two techniques and what each
  found that the other could not.
- Scope decision exists, is committed (`32fb7ed66`) before the sweep (`cb0cdb552`), places every
  search finding, and its quoted clauses match the specification text (checked against
  clauses 3.1, 3.3 Part B and section 4's last bullet). The two in-class misses that the search
  showed (QA.md, wrapper, `main.go`, src-go/CLAUDE.md) widened the rule before the fix.
- The count line and the not-YAML finding are outside the class with a Part B sentence and a
  confirming search; both sentences are plausible (one count per result list; the not-YAML
  finding is under another check's label).
- Permanence: the tests run in `qa-go-qa.bash` on a `src-go/` change, so the rule is blocking
  through the project's entry point. Message: each failure names the check and the place and
  points at the catalogue or `qa-ansible --help`, which resolves mechanically. The tests are
  Go tests, so the project rule's own identifier scheme (a rule-ID doc section) does not
  apply; the failure text carries the remedy.
- Sweep scope covers every language the class occurs in here (Go, Markdown, the bash
  wrapper); AnsibleStyle.md is the miss in finding 1.
- Fixes address the hazard (one catalogue builds the lists) and were examined individually, per
  the report.

## Report template

Filled in full. The Conformance review section should now record this review and the fix or
answer to findings 1 to 3.

## Second review (final commit 99fd1ea81)

Dispatched because finding 1 was about the work. The new commits are `c7d99f7d5` (count line
built from the rule constants), `84577f43b` (test 8, red) and `99fd1ea81` (the instances, green).
The draft report read is the working-tree file.

### Reproduction

Run in a detached worktree (removed afterwards without force):

- Red at `84577f43b`: `go test ./ansible/ -run TestNoDocNamesACheckByNumber` from the nested
  `src-go/qa` module FAILS on exactly 11 lines: three in CLAUDE/AnsibleStyle.md ("Check 5",
  "Check 4", "Check 4b") and eight comments in `scenarios_test.go` ("check 4b", "Check 7",
  "Check 1" to "Check 6"). This matches the report's "3 lines and 8 comments".
- Green at `99fd1ea81`: `go test -v ./ansible/ ./cmd/qa-ansible/` passes (exit 0). Tests 1, 6, 7
  and 8 are each listed as run and PASS, so the rule was loaded. `./scripts/qa-ansible.bash`
  over the tree exits 0 and prints the pass line for the 31 checks.
- `qa-go-qa.bash` (the full entry point) was NOT run by me, as instructed. The coordinator states
  this session's `qa-changed.bash` passed on the content of `99fd1ea81`; that is not reproduced
  by this review.
- Extra, for finding 3: a throwaway test (not kept, nothing committed) applying "every or none"
  over each comment group of the package's loaded source, with the test suite's own matching,
  gave 31 checks, 61 groups naming some but not all, 0 naming all. The report says 62. The
  difference of one is within what the choice of source set (test files in or out) and comment
  grouping can make, so I take the measurement as reproduced in size; the "each one read is a
  function doc for the one or few checks it implements" part is the report's reading and I did
  not redo it.

### Findings 1 to 3 of the first review

1. Resolved (work). Test 8 is permanent, was committed red alone, and `99fd1ea81` fixes all 11
   hits with catalogue IDs, replacing "Check 5/4/4b" with `deprecated fact var`, `scope` and
   `audience`, which are three of the catalogue's IDs (`ruleFactVar`, `ruleScope`,
   `ruleAudience`). The sweep that I repeated at the final commit over CLAUDE/ topic files,
   `docs/`, src-go/CLAUDE.md, the wrapper, the package and the command finds no remaining
   ordinal name of a check on a line naming the gate, and none in the other Markdown files that
   mention `qa-ansible` (AgentNotes, ContainerRules, GoProjectRules, QA.md, the qa-reviewer agent
   definition). The rule's lower bound is as wide as its stated class: the docs are read only on
   lines that name `qa-ansible`, a limit the report states ("no line that names the gate"). A
   check named by ordinal on a line that does not repeat the gate's name would be missed; the
   fixed instances all carry the name, and I found no such line outside plan folders, so this is
   a remark, not a finding.
2. Resolved (report). The next-wider-rule paragraph now says what was found and that test 8
   covers the form. Its remaining claim, that the other mentions name one rule or record
   history, held when I re-read the non-plan hits.
3. Resolved (work), with a caveat on the record, see new finding A. The referral now carries a
   measurement and I reproduced its size (61 against 62).

### Claims of the revised report against the commits

Checked and found true: eight tests, test 8's scope (CLAUDE/ topic files, `docs/` two levels
deep, src-go/CLAUDE.md, the package's `*.go`), the red commit hash and counts, the 3 + 8 + 1
instances (the diff of `99fd1ea81` shows 3 doc lines, 16 changed lines of `scenarios_test.go`
for 8 comments and one line of plan 00065's PLAN.md), the order red before fix, the count line
built from the rule constants in `c7d99f7d5`, and the three clauses quoted in the Scope
decision, each of which I compared with the specification text and found verbatim (line breaks
aside). The referral's quotation of section 4's last bullet is also verbatim.

### New findings

A. Low, about the report. The plan-folder exclusion sentence in the Scope decision gives a
confirming search whose result is incomplete. It says `git grep -nE '[Cc]heck [0-9]' -- 'CLAUDE/Plan/*' | grep -i ansible` "gives hits in plans 00061, 00065, 00109, 00137, 00153 and
00192". Run at `84577f43b`, that command also hits three completed plans: 00076, 00077 (ten
lines) and 00228 (one line, which reads "the gate is Check 4b of `qa-ansible`"), and the
Completed index. The exclusion's sentence (dated records, append-only) holds for these as well,
so the narrowing stands under clause 3.3 Part B, but a quoted search result that omits hits is
not a confirmation. Resolve: correct the list of plans, or say the list covers active plans
only and why the completed ones are history. The same paragraph says 00065's PLAN.md was
fixed regardless, which the diff of `99fd1ea81` confirms; no completed plan was edited, which
is consistent with treating them as history.

B. Low, about the report. The Proof section's "Green" line still reads "the sweep commit,
`go test ... `", which names no commit and predates the final one; it should name `99fd1ea81`
as the commit where all eight tests pass, since the earlier sweep commit `cb0cdb552` has test 8
red by construction. Also, the Conformance review section is correct that a second review is
needed; once this section is committed it should record that this second review found
nothing against the work.

No new finding against the work. The count-line change in `c7d99f7d5` is built from the rule
constants and pinned by its two tests, which the report says were seen red; I did not rerun
that red, as the instruction limited reproduction to test 8 and the final state.

### Verdict

Conforms. Findings 1 to 3 are resolved. Two low findings about the report (A, B), none about
the work, none blocking.

## Record confirmation (report at 9ef958d40)

Dispatched again with the revised report; record findings only, nothing reproduced (the work
commits are unchanged, final `99fd1ea81`). `9ef958d40` changes only the report and this review
file.

- A resolved. The Scope decision now lists active plans 00061 (12), 00065, 00109, 00137, 00153
  and 00192 (1 each), completed plans 00076 (1), 00077 (10) and 00228 (1), and 1 in the
  Completed index, 30 lines in all. I re-ran the search at `84577f43b` and the per-plan counts
  and the total of 30 match exactly. The report says the first count missed the completed plans,
  gives the ground for leaving them (history, clause 3.3 Part B), and the claim that 00109, 00137
  and 00153 hit acceptance-script checks and a test count holds (the hits are `check 8`,
  `check 2` and a count of test cases). The 00192 hit is a subagent report that records the bash
  gate's numbering, so "records of the bash gate's numbering" holds for the rest.
- B resolved. The Proof section's green line names `99fd1ea81`, eight tests, lint, the wrapper
  and `qa-changed.bash`, and says tests 1 to 7 were first green at `cb0cdb552` when test 8 did not
  exist. Both statements match the commit history I read.
- Claims against the commits: nothing claimed that the commits do not show. The 3 + 8 + 1
  instance count, the red hashes and counts, the commit that built the count line from the rule
  constants, and the order stated in "Sweep and count" agree with what the second review
  reproduced.
- Conformance review section: it records the first verdict (conforms, three non-blocking findings:
  medium about the work, low about the report, low about the work) and its limit (the go-qa run
  stopped by the reviewer's time limit, left unverified), matching the first review. It records
  the second verdict (conforms, findings 1 to 3 resolved, nothing new against the work, the full
  go-qa not re-run, 61 against 62 taken as reproduced in size) and findings A and B, matching the
  second review. It correctly says the two new findings are about the report alone.

One remark, not a finding: the report says the 62 measurement was over the package's non-test
source, and the second review's 61 is over a source set the review itself says may differ by one;
the report states both numbers, so the record is truthful.

No new record finding. The report at `9ef958d40` conforms.
