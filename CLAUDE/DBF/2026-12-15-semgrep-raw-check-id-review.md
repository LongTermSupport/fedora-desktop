# Conformance review: semgrep raw check_id (issue #646), 9519be355..a4cdb8fa8

Written by a separately dispatched conformance reviewer. The resolution of each finding is in the
report's Conformance review section.

## Reproduction (SPEC section 7)

- Red, 9519be355 (detached worktree, driver built there): the rule's analysistest passes
  (`go test ./rules -run SemgrepCheckID|TestAll`), and `go vet -vettool=<driver> -project_semgrep_check_id ./...`
  gives 0 findings in `src-go` and 8 in `src-go/qa` (changed/checks.go:710, ghscopes/scan.go:150 and :236,
  patterns/semgrep.go:189, readywait/scan.go:220, sttrules/scan.go:89, semgrepreport selftest.go:175 and
  report_test.go:14). Matches the report's 8.
- Green, a4cdb8fa8: same analysistest passes, same driver flag gives 0 findings in both modules. The rule was
  loaded: the flag exists in the driver, the identical driver build fires 8 times at the red commit, and
  `<driver> help project_semgrep_check_id` prints the doc with "How to fix" (identifier resolves).
- NOT reproduced: the project entry point (`./scripts/qa-changed.bash`) red and green, which clause 3.5/7 name.
  I ran the driver over both modules instead, as the coordinator directed. The report's entry-point claims are
  unverified by me. The original symptom (qa-changed's printed output) was not rerun either.
- A text search of tracked files at a4cdb8fa8 finds no other reader of check_id outside Go, and no remaining
  Go reader: the sweep count (8) is consistent.

## Verdict

The rule and its proof are sound and the sweep is complete. Not yet conforming as reported: the findings below
(C and D are the ones that need a decision or a record change).

## Findings about the work

A. Independent search not independent (3.1, 3.4). The practitioner ran both techniques itself and the report says
so. The search file's first commit is the red commit that also adds the rule, so "before the rule, without
sight of it" cannot be shown from history. Resolve: the separately dispatched independent search, reconciled
against the rule.
B. The search missed an instance the rule caught (3.1). The search file lists
`semgrepreport/report_test.go:9` as a "fake (not an instance)", but the rule flags a read at report_test.go:14.
The report says the search is saturated at 7 and the rule "missed none"; the truer account is that the search
under-read test code. Technique 1 should have caught it. Not a widening problem (the rule is wider), but the
saturation claim is overstated. Resolve: say it in the report.
C. Rule narrower than the class sentence (3.1, 3.2, 4). The class says "read anywhere"; the rule does not catch
reflection, json.RawMessage or a generic walker, or a variable key, and no search finding covers them. The
report calls these "in-class misses" recorded only in the rule's doc string. That is neither a widening, an
owner referral (section 4 bullets), nor a 3.2 gap recorded where the toolchain keeps gaps. Either redraw the
class sentence to what the rule reads (a practitioner decision, with the Part B-style reason), or record the
gap in the toolchain's record and refer it.
D. Original defect not fixed last, test not shown red (3.4, section 6, 7). Commit a4cdb8fa8 bundles the 8 sweep
fixes, the original qa-changed fix, a second non-class defect (mirror-name path) and a pinned deviation. The
report admits the reproducing test (TestSemgrepMirrors...) was never run against the old code. Resolve: split
the original fix into its own commit after the sweep and show the test failing before it.
E. Rule() default (3.4 "default" paragraph). `Rule()` returns the whole string when it has no dot and the last
segment otherwise; it assumes no rule id contains a dot, checked only against the 19 `.semgrep/*.yml` files by
search. A future dotted id would be silently misnamed, and no rule or test guards the assumption. Resolve: a
test over the tracked configs asserting no dotted id (or the sentence in the code and report saying why it is
safe).
F. Entry point evidence (3.5). The report's own green was not one run: a 25-minute timeout stopped it, remaining
checks ran with --except/--only, two timed out under load then passed alone. Acceptable only as stated;
unverified here.

## Findings about the report

G. Scope decision section: exists, restates class, places every search finding, has per-part table. Quotations of
3.1, 3.3 Part B and section 4 are verbatim (only the bold markup of 3.3 Part B is dropped). The two
"outside the class" rows carry Part B sentences. OK, but the rows for the 8th instance (report_test.go) is not
in the search findings table (see B). Not shown that the section was written before the sweep (single report
commit after the fix).
H. Referral of the next wider rule quotes the section 4 bullet and gives count 0/0, what to try next. OK.
I. "Conformance review: Pending" and "Independent search: run by the practitioner" need updating when the
independent search and this review land. The Fixes section says "each examined individually"; given the
Rule() assumption (E) say what was examined at each site (the fakes now carrying qualified ids is good).
J. Toolchain gaps recorded (go-qa-ci docs pages; markdown guard location). Fine.
