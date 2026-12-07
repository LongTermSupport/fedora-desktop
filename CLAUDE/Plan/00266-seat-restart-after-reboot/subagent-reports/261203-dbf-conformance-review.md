# DBF conformance review: Plan 00266, classes `project_stat_error_dropped` and `project_error_folded_to_absence`

Checked against SPEC.md sections 3, 4, 7 and 8 at the path the coordinator gave. Final commit `ec7236a22`. Clause numbers are SPEC.md's.

## Reproduction (section 7)

go-qa cannot run on this arm64 host, so the entry point itself (`scripts/qa-go-qa.bash`) was NOT run. What this reviewer ran:

| Run | Result |
| --- | --- |
| Class 1 red, `3e620324e`, `go test ./rules -run TestStatErrorDropped` in a separate detached worktree | FAIL, exit 1: ten "no diagnostic was reported" lines, all in the `badnil` fixture (`os.Stat`, `os.Lstat`, `fs.Stat`, `os.Root`, `DirEntry.Info`). Red reproduced. |
| Class 2 red, `7b4d45617`, `go test ./rules -run TestErrorFoldedToAbsence` | FAIL, exit 1: six "no diagnostic was reported" lines in `badfold`. This is a stub rule against fixtures, not the rule firing on real code (see W2). |
| Final `ec7236a22`, `go test ./rules -run "TestErrorFoldedToAbsence\|TestStatErrorDropped\|TestAllIsValid"` | `ok`. Both fixture tests ran and passed in that run, so both rules were loaded in it. |
| Final, both modules, both rules, via the prebuilt throwaway runner `untracked/scratch/foldscan` | `src-go`: exactly one finding, `internal/teamchat/member/keeper/seats.go:234:5 ... (project_error_folded_to_absence)`; `src-go/qa`: clean. Matches the expected sweep. Caveat: the runner binary was prebuilt by the remediation (its source is deleted by the recipe); I did not rebuild it. |
| Green through the project entry point (go-qa, `analyzers` stage loading `All()`) | NOT reproduced; unverified. Class 1 is in `All()` (last entry, `table.go:537`; count test wants 85, `rules_test.go:242`). Class 2 is not in `All()`, so go-qa will not run it. |

Cleanup note: my reproduction worktree `untracked/scratch/rv-red` could not be removed. The destructive-git guard refuses because no branch or tag holds its commits (see W1). It is ignored and untracked; the coordinator should remove it.

## Verdict

NOT CONFORMING YET. Class 1: defence, red proof, sweep and fixes are in good order; the open points are proof preservation (W1) and report items. Class 2: it cannot claim clause 3.5 (not blocking), it is merged in a form section 4 does not offer, and several known in-class instances are neither fixed nor referred with counts. Most points are the practitioner's to fix; owner decisions are named in W4, W6 and W7.

Quotation check: every verbatim quotation in the report was compared with SPEC.md and is exact: the clause 3.1 widening passage, the clause 3.3 Part B decision paragraph, the clause 3.2 gap passage, section 4's last bullet, "Accepting a known [Instance] as unfixed for any reason.", "Deciding that a [Class] will not be defended at all, where a [Rule] for it is achievable.", the section 4 "MAY merge at full width" allowance, and the section 4 list heading. No finding against clause 3.1 on quotation.

## Findings about the work

### W1. The red commits are reachable only from a detached HEAD (clause 3.3 Part A) - HIGH
`git branch -a --contains 7b4d45617` lists only the detached HEAD; `git tag --contains` is empty; the worktree guard confirmed no surviving ref holds the commits. Part A: "Both commits MUST remain individually reachable in the history the reviewer inspects ... MUST keep the [Defence] commit reachable by another recorded reference". Resolve: push the work to a named branch or tag the red commits, merge with `--no-ff` only, and record the reference in the report.

### W2. Class 2: rule-green and the first fixes share one commit; the red on real code is not a commit (clause 3.3 Part A, 3.4) - HIGH
`7b4d45617` is a 13-line stub plus fixtures: fixture red only. `e2b480cb7` bundles the full rule, the catalogue section and the fixes (78 files). The 54-finding first sweep exists only as a number in a commit message and the catalogue; no commit shows the rule firing on the tree with the instances present. Part A: that commit "is the only record that the [Rule] fired on real code rather than on a [Fixture] alone". The report's "red on history" (four findings at `5f561ee8c^`) was not re-run by the practitioner and I did not reproduce it; unverified. Resolve: record the fixture proof as the chosen route and say so, or reproduce the rule-only run over the pre-fix tree on a retained reference.

### W3. Class 2 tightening and widening landed without their own red (clause 3.3 Parts A and B) - MEDIUM
`529aad847` changes the rule (LookPath exclusion cut, usage-page exclusion removed, else branch added) and the fixtures together (3 files). The else-branch widening has no red commit. The Part B two-way proof for each narrowing (fires before, not after, retained fixture still fires) is not documented per exclusion.

### W4. Class 2 rule is merged but not blocking, which is not a route section 4 offers (clauses 3.5, 4 "What to do whilst waiting") - HIGH
Section 4: leave "the [Rule] unmerged rather than merged in a weakened form"; the merge-at-full-width allowance applies only where "the only thing pending is whether one matched case carries the [Hazard]". The report concedes the allowance does not apply (`seats.go:234` plainly carries it). Source, fixtures and test are on the line but the rule is not in `All()`, so nothing stops the 72 fixed sites regressing. Section 4 does allow delivery across changes while the rule is not yet blocking, so the state is defensible only as a recorded owner-visible hold. Resolve: keep it unmerged on a named reference until the owner decides, or obtain the owner's explicit acceptance of the hybrid.

### W5. Known in-class instances still in the tree, neither fixed nor counted nor correctly referred (clauses 3.4, 4) - HIGH
- `keeper/seats.go:254` `reread`: not flagged. Known, unfixed (referral 1 covers it). The headline "exactly one finding" hides that two are unfixed.
- Boolean LookPath helpers: `internal/open/handlers.go` `onPath` (lines 210-213) and `internal/ccylaunch/tokenusage.go` `Front.found` (lines 210-213) return `err == nil` from `LookPath`. `onPath` takes `prog` as a variable through the `r.env` seam, so the Part B sentence used for the bare-constant exclusion ("its only errors are ErrNotFound and ErrDot") cannot be written for it. Referral 5 says "none of those four confirmed fixed (not verified)". Section 3.4 needs fixed count, remaining count, what stopped the fixing, what next.
- Search rows 16 and 17 (`client/nolink.go:48`, `statusline/segment.go:105`): the report could not confirm a change. `client/nolink.go` and `pingbus/statusline/segment.go` do not exist at those paths in this tree (a `teamchat/member/statusline/segment.go` does), so I could not trace them. Unverified.
Fixing these is within the practitioner's authority (section 4, "what the correct behaviour is at each [Instance]"). Resolve: fix them, or give the referral its counts.

### W6. Class 2 narrower than its class sentence; the stated reason is thin for one shape (clause 3.1, section 4 last bullet) - MEDIUM
Four of the class-2 sentence parts are marked "no" (silent folds, built messages, examine-one-type-only, claim after the `if` or `switch`). The last-bullet route is legitimate, but the `reread` shape (`errors.AsType[T]` picks a type and the default still says absent) is narrow and buildable without the broad false-positive cost the report cites; that reason fits "any error tested and never read", not this shape. A widening for it is the practitioner's. Resolve: widen for it or state why it cannot be done.

### W7. Sweep scope omits Python, Bash and YAML without instance counts (clause 3.4 "every language where the pattern can occur") - MEDIUM
The report says `os.path.exists` returns False on an OSError by construction, so class 1 can occur there; Bash `[ -e ]` tests carry the shape. Referring this under "Deciding that a [Class] will not be defended at all, where a [Rule] for it is achievable" is defensible and the quotation is exact, but the referral gives only candidate counts (Python 81/76/46, Bash 1605 lines), not instances fixed or remaining, what stopped the fixing, or what next. The three Bash `[ ! -f ]` shapes outside tests were named but not judged. Resolve: judge the named sites and fix them, or give the referral the counts.

### W8. "Did the tool scan every file in scope" not answered (clause 3.4, go.md) - LOW
No comparison with `git ls-files '*.go'`; the tagged builds that go-qa's `project-rules-tagged` stage runs (`busfailpoints`, `ccyteamstest`, `difftest`) are not stated as swept for class 2, and only `tuwunel` for class 1.

### W9. Counts - LOW
Class 1: 49 + 61 + 1 + 2 function-value = 113; the 56/5 split and the 49 appear only in the catalogue and the brief. Class 2: 54 + 14 + 12 = 80, plus `:254`, consistent with the final sweep; the 46 fixed + 6 rule gaps + 2 open = 54 accounting is consistent.

## Findings about the report

### R1. "Written at reconciliation, before the sweep" is not shown (clauses 3.1, 7) - MEDIUM
The Scope decision claims it preceded the sweep, but it sits in one draft with post-sweep counts, first committed in `ec7236a22`. Drop the claim or point to an earlier commit that holds it.

### R2. Referral 2 (`vmtest/lab.go readable`) is a decision section 4 leaves to the practitioner - MEDIUM
"Owner confirms the callers" is investigation the practitioner can do (about 20 callers). Read them, then fix or write the Part B sentence.

### R3. Referral 3 (race-only stats) is unverified and quotes the wrong bullet - MEDIUM
The report did not open `exporttoken` and could not locate it. A fixed-without-test instance is not "accepting a known [Instance] as unfixed". State the actual code state of both sites first.

### R4. Referral 5 hedges its own classification - LOW
"Confirm or remove" leaves it open. State it (with W6).

### R5. Toolchain-gap record location - LOW
Clause 3.2 allows the blocked-decision channel only where the practitioner cannot write the toolchain's own record. The report says the record "was not found or written"; say whether a location was searched for and what it is.

### R6. Many items marked "not verified" that are cheap to check (section 7) - MEDIUM
`wsi` `missingDeps` (a commit subject only), rows 16, 17, 21-26, `ftpcamera/prune.go:45`, `reclaim/actions.go` messages, the 56/5 and 40/14 splits, the `fs.ErrNotExist` sites, the toml `analyzers` stage loading `All()` (I saw `[analyzers]` at `go-qa.toml:41` and the tagged stage near line 106; not read in full). Replace "not verified" with results.

### R7. Headline "exactly one finding" can mislead - LOW
Say "one flagged, N known unflagged" in the Sweep and count section.

### R8. Open `fs.ErrNotExist` sites listed "for the owner" - LOW
Choosing the correct behaviour at an instance is the practitioner's; judge them.

### R9. Section 8 - LOW
Both identifiers resolve to headings in `CLAUDE/GoProjectRules.md` (lines 5093 and 5139, confirmed) and the analyzer `Doc`. The class 2 catalogue section should state in its first lines that the rule is not in `All()` and why, so the known instance is enumerable (clause 8.7); I confirmed only the headings.

## In good order

- Class 1 red `3e620324e` (fixtures and test line, rule unchanged) reproduces; green `32879f171` touches the rule only; fixes are separate commits with tests (a self-pointing link makes the stat fail with a loop).
- Both searches name two techniques, say what each could find that the other could not, and state the rule was not opened; the widening followed the search.
- The LookPath exclusion is by package path with a Part B sentence and was cut back after review.
- The final sweep reproduces: one flagged site.
- No suppression, baseline, `nolint` or skipped test found.
