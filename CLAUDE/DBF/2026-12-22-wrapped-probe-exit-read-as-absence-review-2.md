**Verdict: slice 1 does not yet conform.** The Go work conforms. The report does not record the non-Go instances, so my previous finding 1 is not resolved by slicing.

I could not write the review file because I have no Write tool in this seat. The full review is below, and I did not create `/workspace/untracked/scratch/s-20261219T115819Z-8487a890/719-slice1-review.md`. The worktree `rv-719` is removed.

## Reproduction at 18dba5f89

- **Red commits:** the rule code, fixtures and fixes are unchanged since `ab1cc8048`. The diff `ab1cc8048..18dba5f89` touches only the report, the search file, the earlier review file and `GoProjectRules.md` prose. The previous red runs at `a9f8d9f7d` and `e946c72b9` therefore still stand, and I did not repeat them.
- **Final commit, rule alone:** I ran `go test ./rules -run 'TestExitFoldedToAbsence|TestAllIsValid'` in `src-go/qa`, and it passes. A scratch `unitchecker` built from `rules.ExitFoldedToAbsence`, run as `go vet -vettool`, gives 0 reports in `src-go/qa`. In `src-go` it gives 1, `internal/lightning/watch/tripwire.go:549:7`, with the rule's message and identifier. This matches the report.
- **Entry point:** I did not run `./scripts/qa-changed.bash --base origin/F44`, so it is unverified. The rule is not in `rules.All()` by design, so a green run could not show it loaded (3.5).

## Findings

1. **The report does not record the non-Go instances (3.1, 3.4, 4). It is about the report, high severity.**
   - `18dba5f89` added the second search to the search file only. That search found Ansible 14, shell 11 and Python 6.
   - The report still says "no bash, Python or YAML instance was in the search" in Sweep and count. It also says "Every instance the search found is Go" under Toolchain. Both are false against the search file in the same commit.
   - The report never mentions slices 2 or 3, the 31 non-Go instances, that none are fixed, or the semgrep rules still to be written. A grep for slice, ansible, semgrep and non-Go finds nothing relevant.
   - To resolve it, add a non-Go section giving counts and 0 fixed. Name slice 2 (Ansible) and slice 3 (shell and Python) as the fixes, each with its own rule. Correct the two false sentences. Record any owner decision on landing slice 1 first.
2. **The second search was not independent, and the report does not say so (3.1). It is about the work and the report, medium severity.** The practitioner ran it after the Go rule existed, because no agent could be dispatched from a sub-agent seat. Slices 2 and 3 must either run an independent search before their rules, or record this one as a named departure with the reason.
3. **The rule is not blocking and not in the toolchain listing (3.5, 3.6). It is about the work, and the report records it correctly.** The report quotes the right section 4 bullets and counts 1 found, 0 fixed, 1 remaining. It says what stopped the fix (the frozen tree) and what to try next. The rule must be registered in `rules.All()` once `tripwire.go:549` is gone, and the entry point run then. Until then slice 1 lands a rule that no gate runs.
4. **The handed-on exclusion ships although the Part B sentence cannot be written (3.3, 4). It is about the work, low severity.** It is referred as Decision 3, no search instance sits behind it, and the rule is unmerged. It needs an owner decision, or the exclusion narrowed to named reporting calls.
5. **The report is stale on two points (7). It is about the report, low severity.**
   - The Conformance review section still says "Pending".
   - The entry-point run it cites was at `dc0671f6d`, with `qa-js` failing for lack of `extensions/node_modules`. It should name issue #730.

## Previous findings

- **Previous 3 is resolved.** The exact-code part is now presented as the section 4 referral, not a toolchain gap. The clause 3.2 label stays only on the two parts a syntactic rule cannot express.
- **Previous 5 is resolved.** Row (9) says "no red proof".
- **Previous 6 is resolved.** The report says the red was observed in the working tree and is not recoverable from a commit.
- **Previous 2 and 4 still hold**, as findings 3 and 4 above.

## Checked and sound

- The rule, its width and the next-wider rule not built are stated, and the red commits stand on their own.
- The Go search ran before the rule, with two techniques compared, and the rule was widened for finding 6.
- The Scope decision was written before the sweep. It places all 8 Go findings and answers each part of the class sentence.
- The Go fixes carry reproducing tests, and the original defect was fixed last.
- Nothing was suppressed or baselined.
- `extracted-trees.tsv`, `table.go` and `rules_test.go` are untouched.