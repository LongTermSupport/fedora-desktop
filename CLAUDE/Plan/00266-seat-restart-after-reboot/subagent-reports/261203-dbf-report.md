# Defence Before Fix report: two classes, Plan 00266

Specification followed: SPEC.md 1.1.0, source `cached`, path printed by the refresh script `/root/.claude/plugins/data/defence-before-fix-defence-before-fix/spec/SPEC.md` (DETECTOR-SPEC.md 1.0.0, TOOLING-SPEC.md 0.2.0, also cached). Plugin skill version 0.3.0.

This report covers two classes, handled as one remediation in one plan:

- Class 1, `project_stat_error_dropped`, widened this round to the `err == nil` form. Blocking.
- Class 2, `project_error_folded_to_absence`, new. Defined and tested, deliberately NOT blocking (see Decisions referred to the owner).

Everything in this report was checked against the repository at the commit named in each place, except where a line says "not verified".

## Specification followed

- Refresh script output (step 0): SPEC.md `cached` 1.1.0; DETECTOR-SPEC.md `cached` 1.0.0; TOOLING-SPEC.md `cached` 0.2.0; project-prompt.md and register.json `cached`. The refresh script reported no fetch failure.
- Sections read for this report: clause 3.1 (lower bound and the search), clause 3.2, clause 3.3 Parts A and B, section 4. Quotations below are copied from that file. Section 7 and section 8 were not re-read for this draft; the conformance reviewer owns them.

## Toolchain

- Languages with first-party source in the repository: Go (the module `src-go` and the nested module `src-go/qa`), Python (`helpers/`), Bash (`scripts/`, `files/`, `run.bash`), and YAML (Ansible). Guide used: `references/toolchain/go.md`, with `CONTRACT.md` (read by its headings and its "Rule host" order only; not read in full). The class is a Go-source class (a stat or call error read in Go). The Python and Bash guides were not used to host a rule; see Scope decision for what was searched there.
- Entry point: `scripts/qa-go-qa.bash`, which runs go-qa-ci's `go-qa`, pinned by the `tool` directive of `src-go/qa/go.mod` and configured by `src-go/qa/go-qa.toml`, over both modules (format, golangci-lint, vet with the bundled analyzers and the project rules, dead code, govulncheck, module files, build, `go test -race`, a 90% coverage floor). It is the `go` row of `scripts/qa-gates.tsv` (line 31), so `qa-all.bash` runs it whole and `qa-changed.bash` in diff mode.
- Listing: the catalogue in `CLAUDE/GoProjectRules.md` (class 1 at the heading `project_stat_error_dropped`, class 2 at `project_error_folded_to_absence`), and `All()` in `src-go/qa/rules/table.go`. Identifier resolution: the analyzer's `Doc` text (the go.md guide's "multichecker prints it with help <name>" route) and the same name in `GoProjectRules.md`. Single-rule harness: `analysistest.Run` in `src-go/qa/rules/staterror_test.go` and `foldabsence_test.go`, over `testdata/staterror` and `testdata/foldabsence`; `go test ./rules -run 'TestStatErrorDropped|TestErrorFoldedToAbsence'` from `src-go/qa`.
- Rule host: the project's own rule host, project analyzers on `golang.org/x/tools/go/analysis` in `src-go/qa/rules`, where the project already hosts 85 rules. In the guide's table that host is graded Amber, "as go vet". It is second in the contract's rule-host order (an existing rule, then the project's own rule host). No existing rule detected either class. No new detector was added to the project, so no new entry-point invocation was needed.
- Manifest declaration of conformance and the project's known-gap record: not read for this report. Not verified.
- Project calibration: the project records its Go rules in `GoProjectRules.md`. It has a `register.json`-style grade only through the guide; no `register.json` exists in `src-go/qa/rules` (checked). The calibration assumed: no project-specific narrowing record beyond the analyzer `Doc` text of each rule.
- Host limitation: the host this ran on is arm64 and `go-qa` could not be run on it. The sweeps used a throwaway single-binary unitchecker runner (`src-go/qa/cmd/zz-foldscan`, never committed, deleted after the build) that runs both analyzers over both modules. The full `go-qa` run is CI's. The run is recorded in `untracked/scratch/final-check.txt` (local, uncommitted; quoted below).

## Defect and class

Originating defect (both classes): Plan 00266, `transcript.For`. A stat or read error of the transcript was folded into "the conversation has no transcript on this host: ... is not there", so `RepairLauncher` could take the other launcher's transcript. In history the sites are `5f561ee8c^:src-go/internal/conversation/seatrecord.go` (lines 658-660 and 711-715, per the class 2 search file) and `conversation.go` near line 267.

Class 1: a stat whose error is only ever compared with nil. Hazard: a path that could not be looked at (no permission above it, a link loop, an I/O error) is taken for one that is not there, so a decision taken on absence is taken on a failure to look. This round widened it to the `err == nil` direction (helpers returning `err == nil && info.IsDir()`, `if _, err := os.Stat(p); err == nil { ... }`, switches, `fs.FS`, `os.Root`, `DirEntry.Info`).

Class 2: a caller folding a distinct error back into one. The mechanism the rule reads: a failure branch (`err != nil` body, or the else of `err == nil`) that says a thing is absent while never examining the error. Hazard: the callee kept its kinds of failure apart (not there, could not be looked at, could not be read, malformed, could not start) and the caller says "not there" for every one, so an unreadable thing is reported and acted on as an absent one.

## Rule

Class 1:

- Detector: Go analyzer `StatErrorDropped`, `src-go/qa/rules/staterror.go`; identifier `project_stat_error_dropped`; documentation in the analyzer `Doc` and `CLAUDE/GoProjectRules.md`, heading `project_stat_error_dropped`.
- Width: a stat (`os.Stat`, `os.Lstat`, `fs.Stat`, `Stat`/`Lstat` of an `os.Root` or `fs.FS`, `DirEntry.Info`) whose error is used only by comparison with nil in either direction and never otherwise read (not wrapped, printed, returned, stored, passed to any call), judged in the `if` or `switch` the stat starts and in the statements after it up to the next assignment of the same variable. Test files are skipped.
- Deliberately excluded: a stat of an open handle (`(*os.File).Stat`, `fs.File.Stat`), which names no path.
- Next wider rule considered, not built: any filesystem call (open, access, readlink) whose error is only compared with nil. It was not built because its code is a sibling class: `syscall.Access(...) == nil` and `os.Open ... err != nil -> false` carry the same shape without a stat; the search listed three such sites (`sessions/app.go:506`, `wsi/app.go:92`, `sessions/restore.go:738`) and they were not judged for hazard. This is an owner-level decision under section 4's fifth bullet; see the referrals.

Class 2:

- Detector: Go analyzer `ErrorFoldedToAbsence`, `src-go/qa/rules/foldabsence.go`; identifier `project_error_folded_to_absence`; message "error is read as absence: this branch says a thing is not there for every error of the call; tell absence from a failure (errors.Is(err, fs.ErrNotExist), fsx.Absent, the callee's sentinel) and say the failure with its cause (project_error_folded_to_absence)"; documentation in the analyzer `Doc` and `GoProjectRules.md`, heading `project_error_folded_to_absence`.
- Width: an `if` whose condition is exactly `err != nil` (the body is judged) or `err == nil` (the else block is judged), where the judged block holds a string constant (a literal, a format, or a named constant such as `msgNoSession`) with an absence word (the `absenceWords` expression in `foldabsence.go`) or an error value named for absence (`absenceNames`), and the block never examines the error: no `errors.Is`, `errors.As`, `errors.AsType`, `os.IsNotExist` or kin, function named `Absent` or starting `Is`, type assertion or switch, or comparison with a value. Test files are skipped.
- Excluded, with the Part B sentence (checked by the tightening commit 529aad847): `os/exec.LookPath` called with a constant name holding no `/`. Sentence: "its only errors are ErrNotFound and ErrDot, and both mean the program cannot be run from PATH, so 'not installed' is the whole truth." A `LookPath` through a field or variable, or with a name that may hold `/`, is flagged. The exclusion is by the function's package path (`isPkgFunc(..., "os/exec", "LookPath")`), not by name; the first version matched the name `LookPath` and the qa review (finding 2) rightly called that dishonest; 529aad847 is the fix.
- Next wider rule considered, not built: any call whose error is tested and never read, whatever the branch says. Not built because it would flag most of the tree's `if err != nil { return false }` and needs the callee's kinds of error to judge, which no syntactic rule has. It is the "silent folds" route in the Scope decision.

## Proof

Class 1 (commit-by-commit, `git log` verified):

- Red: `3e620324e` "Plan 00266 DBF class 1: the err == nil form of project_stat_error_dropped, red". It adds the fixtures `testdata/staterror/src/fix/internal/badnil/badnil.go` and `goodnil/goodnil.go` and the test line registering them, with the rule unchanged, so the fixture test fails. That commit stands on its own.
- Green (rule): `32879f171` "project_stat_error_dropped catches a stat whose error is only compared with nil" (`src-go/qa/rules/staterror.go` only).
- Fixes: `477617e25` "every instance of the err == nil stat form fixed" (fixed with tests; the commit message says sixty-one sites in five groups), then `c88689f3b` for the second-round sites (groups G, H1, H2, review fixes).
- Real-tree proof: per `GoProjectRules.md`, the rule alone as a `go vet -vettool` over both modules gave 49 findings for the `err != nil` form (42 in `src-go`, 7 in `src-go/qa`; earlier commits, not re-run here), then 61 for the `err == nil` form (56 and 5) and one under the `tuwunel` build tag. The 56/5 split is stated in the catalogue and the brief, not in any fix report (the plan fact-check, `261203-stat2-plan-factcheck.md` row 2, could not verify the split). The count 61 is in the commit message of `477617e25`.
- The first-round red/green commits for the `err != nil` form (Task B.5 and the stat-sweep reports `261203-stat-sweep-A.md` to `-E.md`) were not re-walked here.

Class 2:

- Red: `7b4d45617` "project_error_folded_to_absence, red". It adds `foldabsence.go` as a 13-line stub with an empty `Run`, `foldabsence_test.go` and the fixtures `badfold` and `goodfold`; the fixture test fails because the stub reports nothing. Standing on its own.
- Green (rule and fixes): `e2b480cb7` "green; its 52 findings fixed" (the rule, its tests, the GoProjectRules section and the fixes of the first sweep).
- Tightening: `c88689f3b` fixed the second-round sites; `529aad847` tightened the rule (the `LookPath` exclusion cut to a constant bare name, the help-page exclusion removed, the else branch judged), with fixtures for each (`badfold`: +48 lines, `goodfold`).
- Proven red on history: per `GoProjectRules.md`, the rule over `internal/conversation` at `5f561ee8c^` gives four findings (`conversation.go:267`, `seatrecord.go:236`, `:659`, `:711`). The plan fact-check (row 14) confirms only that `5f561ee8c^` resolves; the run itself was not repeated for this draft. Not re-verified.
- Real tree: 54 findings in the first sweep (40 in `src-go`, 14 in `src-go/qa`; the split is not in any report read, the total matches the commit body), as reported in the brief.
- Fixture test: both fixtures are in `go test ./rules`, and `untracked/scratch/final-check.txt` records "ok ... src-go/qa/rules" and "rules-tests ok".

## Independent search

Both searches ran before the rule they judge and without sight of it (their own preambles say the rule file, fixtures and catalogue were not opened and no detector was run):

- Class 1: `CLAUDE/Plan/00266-seat-restart-after-reboot/subagent-reports/261203-dbf-stat-nil-form-search.md`. Techniques: text search for every stat call (313 non-test hits, 507 test hits) and for wrapper names with their callers; reading (scratch filters, then every flagged hit and the callers). 56 numbered instances (30 helper-shaped, 26 inline), 7 unsure rows, a list of looked-like-but-read cases.
- Class 2: `CLAUDE/Plan/00266-seat-restart-after-reboot/subagent-reports/261203-dbf-fold-absence-search.md`. Techniques: text search for absence words and sentinel names (about 900 literal hits, most guarded or validation text); reading through three AST scans the searcher wrote (not the rule), then reading about 45 callees and sites. 26 numbered rows plus the LookPath set of about 38 sites, boolean helpers and silent skips.

What text search found that reading could not have checked: complete counts (every stat call, every literal), the Python and Bash counts. What reading found that text search could not: class 1: `DirEntry.Info()` (no `Stat` in the name), function-value stats (`env.Stat`), the wrapper chain `readable` -> `readableErr`; class 2: messages held in named constants (`msgNoSession`, `msgNoStatus`, `msgNoAccount`), branches whose literal has no usual absence word, and the boolean and `continue` variants.

Instances the search found that the rule initially missed, and the widening: class 1, the `err == nil` form itself (items 1-30 are helper-shaped bools) was the red of `3e620324e`/`32879f171`; the function-value items 51 and 56 are a toolchain gap (below). Class 2: the originating rule caught the shape with literal messages; the named constants (rows 14, 15), a `LookPath` field, the `else` of `err == nil`, and the usage page were widened in `e2b480cb7`/`529aad847`. The search wins over the rule: where the rule still misses (silent folds, built messages, the keeper reread), it is said below as an in-class miss, not as outside.

## Scope decision

Written at reconciliation, before the sweep. The class sentences as named at attribution, unchanged:

- Class 1: "a stat whose error is only ever compared with nil".
- Class 2: "a caller folding a distinct error back into one".

### Clause text relied on (verbatim from the copy named above)

Clause 3.1:

> If an independent
> search finds [Instances] the [Rule] missed, the [Class] was drawn too narrowly and the [Rule]
> MUST be widened until it catches them. Fixing those [Instances] by hand does not discharge the
> widening: they are still [Instances] the [Rule] missed, and where the [Practitioner] leaves the
> [Rule] unwidened because the wider check is harder to build without [False positives], that is
> the [Owner]'s decision under section 4 and is recorded as one.

Clause 3.3 Part B:

> **The decision comes first, and it turns on one sentence.** Can the [Practitioner] write down why
> the [Hazard] cannot arise in the code being excluded? If they can, the exclusion is a [Narrowing],
> it is theirs to make, and they record that sentence. If they cannot, or are not sure, the exclusion
> is a [Suppression] and belongs to the [Owner] under section 4. Doubt is [Suppression].

Clause 3.2:

> Only where a bespoke [Detector] is not practical either is the [Class] undefended. That is a
> **[Toolchain] gap and MUST be recorded as one**, with the reason a bespoke [Detector] was not
> practical, rather than treated as the [Defect] being out of scope.

Section 4, last bullet:

> - Leaving a [Rule] narrower than an independent search under clause 3.1 showed it should be, where
>   the reason is that the wider check is harder to build without [False positives] rather
>   than that the [Hazard] is absent from what it would add. The [Instances] the search found are
>   fixed regardless; what stays with the [Owner] is the [Class] left partly undefended.

### Class 1: each part of the sentence against the rule

| Part of the sentence                                                       | Detected? | How shown                                                                                                 |
| -------------------------------------------------------------------------- | --------- | --------------------------------------------------------------------------------------------------------- |
| a stat (os.Stat, os.Lstat, fs.Stat, Root/FS Stat and Lstat, DirEntry.Info) | yes       | fixtures `badstat`, `badnil` (helper, if, else, switch, `fs.FS`, `os.Root`, `DirEntry.Info`); `3e620324e` |
| whose error is compared with nil, either direction                         | yes       | `err != nil` in `badstat`, `err == nil` in `badnil`                                                       |
| only (never read: not wrapped, printed, returned, stored, passed)          | yes       | clean fixtures `goodstat`, `goodnil` (wrapped, `errors.Is`, `os.IsNotExist`, returned, stored, passed)    |
| a stat reached through a function value or struct field                    | no        | analyzer cannot see the callee; toolchain gap, clause 3.2 (referral 4)                                    |
| a stat of an open file                                                     | excluded  | no path to be absent; fixture clean                                                                       |

### Class 1: every finding in the search file

- Items 1-50, 52, 53, 55 (helpers, inline `err == nil`, assigned-then-tested, compound `if`, `fs.FS`, loops with `continue`, `err != nil || ...`): caught by the widened rule, fixed (`477617e25`, group reports `261203-stat2-group-A.md` to `-E.md`). The searcher marked these as found by text and confirmed by reading; whether the rule's real-tree run produced exactly these sites was not cross-checked item by item here.
- Item 54 (`DirEntry.Info()` in `ftpcamera/server.go:486`): `DirEntry.Info` is in the rule's list; caught.
- Items 51 (`qa/docs/links.go:233`, `g.env.Lstat`) and 56 (`nvidiastatus/sections.go:191`, `env.Stat`): in-class misses, the stat goes through a function value. Route: toolchain gap under clause 3.2 (referral 4). Both instances were fixed in group G (`261203-stat2-group-G.md`, in `c88689f3b`) with tests seen red. The qa review's blocking finding 1 (these two left unfixed with docs calling them clean) is addressed by that commit; the catalogue text now says both read their error. Not re-verified by a rule run, because no rule can see them.
- Section B (unsure): `(*os.File).Stat` handles at `term/term.go:147` and `qa/internal/stdinread/stdinread.go:163`: outside the class. Sentence (clause 3.3 Part B): an open handle's stat cannot report the path absent, since the open already succeeded. Confirmed by the searcher's reading of the two sites only; a repo-wide search for further `f.Stat()` handle uses was not run for this report. `registry/restore.go:359`: the sibling stat at `:363` reads its own error; this is the race-only case below (referral 3). `playlock.go:276`, `kit/place.go:105`: the searcher's reasons (only wording; a safe default) were not independently re-judged here. `vmtest/lab.go:136 readable`: referral 2. `syscall.Access`/`os.Open` forms: not stats; not judged (see Next wider rule).
- Section C (looked like the class, error read): outside the class by definition; confirmed by the searcher's reading.
- Python and Bash (search section E): counts only (Python 81 `os.path.exists` family, 76 `Path.exists` family, 46 `os.stat`; Bash 1605 test lines in 409 files). Recorded as outside THIS rule's host: the rule is a Go analyzer and does not run over those files. It is not recorded as hazard-free: `os.path.exists` returns False on an OSError by construction, so the hazard can arise there, and I could not write a clause 3.3 Part B sentence saying otherwise. This is therefore an owner decision (referral 6), not a Narrowing.

### Class 2: each part of the sentence against the rule

| Part of the sentence                                                          | Detected?                                                                                                    | How shown                                                                                                                                                         |
| ----------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| a caller (the branch, not the callee)                                         | yes                                                                                                          | the rule judges the failure branch                                                                                                                                |
| folding ... into one: a failure branch saying "absent"                        | yes, when an absence word, an absence-named error value, or a named constant holding either is in the branch | `badfold` fixtures: literal, sentinel wrapped beside the cause, named constant, a `say` function, an `os.Stat` message, `LookPath` field, else branch, usage page |
| ... for every error: the branch never examines `err`                          | yes                                                                                                          | clean fixtures `goodfold`: `errors.Is`, `errors.As`, `errors.AsType`, `os.IsNotExist`, a validation message, a failure claiming no absence                        |
| the fold is silent (no absence word: a `return false`, a state, a zero value) | no                                                                                                           | in-class miss; see below                                                                                                                                          |
| the message is built by a function from the error                             | no                                                                                                           | in-class miss                                                                                                                                                     |
| the error is examined only to pick one type, the rest still folds             | no                                                                                                           | in-class miss (the keeper `reread`)                                                                                                                               |
| a claim made after the `if`, or a `switch` on the error                       | no                                                                                                           | in-class miss                                                                                                                                                     |

### Class 2: decisions, each with its reason

1. `exec.LookPath` exclusion. Kept only for a constant name with no `/`, by `os/exec` package path. Part B sentence: "its only errors are ErrNotFound and ErrDot, and both mean the program cannot be run from PATH, so 'not installed' is the whole truth." Confirmed by the qa reviewer reading the Go source `lp_unix.go:53-58` (a name containing `/` gives a stat or access error) and by the search file's note that the constant names it checked were bare. The wide first form (any function named LookPath, about 38 sites through `env.LookPath` seams) was removed by `529aad847`, and the 14 plus 12 sites that tightening found were fixed (`261203-fold-H1.md`, `261203-fold-H2.md`). Note: `wsi/prepare.go` `missingDeps` printed `NOT FOUND` for any LookPath error and was not flagged (the error is not tested in an `if err != nil` body); the H1 report left it for the owner. The task brief says `wsi missingDeps` was later fixed ("could not look" for a failed LookPath, commit `69fe216d7`, per the git log subject); I did not open the code to verify.
2. Else-branch widening. The first version only judged `if err != nil` bodies (qa review finding 5). The else of `err == nil` is now judged (`529aad847`, fixture `ElseBranch` in `badfold`). Caught.
3. Help-page exclusion removed. The first version excluded multi-line usage text from "claims absence" (qa review finding 3: this was a narrowing for which the premise, that an absence claim is one line, is false in this tree). It was removed in `529aad847`; `branchdelete` and `deployeddrift` were changed to print the usage page only for a usage error (`261203-fold-H2.md`).
4. Silent folds (no absence word). Rows 16 and 17 (`client/nolink.go:48`, `statusline/segment.go:105`: a state or zero value), the boolean forms over LookPath (`open/handlers.go:212`, `ccylaunch/tokenusage.go:206`), and silent skips: in-class misses, not widened. Reason: the wider check, any error tested and never read, would match most `if err != nil { return false }` in the tree and needs the callee's kinds of error to judge. Route: section 4's last bullet (harder to build without false positives); the instances the search found are fixed regardless where they are stat-shaped (class 1 fixed the helpers `isDir` and kin). Rows 16 and 17 themselves I could not confirm were changed; not verified.
5. Messages built by a function from the error. In-class miss, same route. The searcher's own scans could not see them either (search file section 7).
6. An error examined only to pick one type while the rest folds. `keeper/seats.go` `reread` (line 254) sets `code := state.CodeMissing` and overrides it only for `*state.InvalidError`, found by `errors.AsType`, so the rule treats the error as examined. In-class instance the rule misses. It is one of the two left at the end of the first sweep (`:234`, `:254`), after the rule's own gap (a generic `errors.AsType[T](err)` not counted as examining) was fixed; the later sweep flags only `:234`. Route: the keeper contract decision (referral 1) and the section 4 last-bullet route.
7. Python and Bash. Outside this rule's host (a Go analyzer). What the searcher covered: Python, an ast scan of broad `except` handlers with absence-word literals over `helpers/`, `files/`, `scripts/`, `playbooks/` (3 hits, all examine errno, 0 unexamined); narrow handlers, `CalledProcessError` and tuple handlers not scanned. Bash, a grep, not a parse: 3 `[ ! -f ... ]` then "is missing/not installed" shapes outside tests (`container-limits.bash:86-87`, `host-paths.bash:42-43`, `cc-teams.bash:116`), one `command -v ... || die`, and about 19 test assertions. Recorded as outside the host, not as hazard-free; the bash twin of `ccylimits.go:192` exists. Referral 6.

### Class 2: every finding in the search file

- 2a rows 1-15, 18-20 (literal or named-constant absence message, error dropped or only printed): caught; fixed in `e2b480cb7` and `c88689f3b` (fold group reports). Rows 18 and 19 (`ghlogin`, `ftpcamera/upload.go`) are non-filesystem callees; caught by the same shape.
- Rows 16, 17: silent folds, in-class miss (decision 4).
- Rows 21-23 (unsure, callee unread): caught by the absence words; I did not independently read the callees.
- Rows 24-26 (`qa/bash`, `qa/js`, `qa/python` "not installed" for a probe by running): caught where the message has the words; fixed in the qa module group (`261203-fold-H2.md` lists `toolchain/versions.go`; the search's rows 24-26 were not individually traced here). Not verified per row.
- 2c `LookPath` set (about 38 sites, many of them `env.LookPath` fields): after tightening, all flagged unless a constant bare `exec.LookPath`; fixed in H1 and H2 (26 sites in total per the two reports; the 38 count includes sites not flagged because they were constant bare names or used as booleans).
- 2d boolean exists helpers and silent skips: the stat-shaped ones are class 1 instances, fixed there; the rest are silent folds (decision 4). `ftpcamera/prune.go:45` was not opened by the searcher and not re-checked here.
- Hedged messages that print both readings (`reclaim/actions.go:304`, `:412`): outside the class. Sentence: the message names both readings ("nothing unused, or preview unavailable"), so it does not claim absence for a failure. The searcher marked them unsure; I did not read them. Not verified.
- Section 3 (checked and not an instance): outside, by the searcher's reading.
- Python and Bash (search section 6): decision 7.

### Next wider rule considered, not built

Class 2: "any filesystem or call error tested and never read". It would flag most `if err != nil { return false }` in the tree, so a recorded false-positive cost; it needs the callee's kinds of error to judge. Section 4's last bullet puts leaving it unbuilt with the owner.

Class 1: any filesystem call (open, access) whose error is only compared with nil; same reasoning, not judged.

## Sweep and count

Scope: first-party Go in `src-go` and `src-go/qa`, test files skipped by both rules, vendored code excluded (`go vet ./...` skips `vendor/` and `testdata/`), the `tuwunel` build tag included for class 1 by a separate run (`GoProjectRules.md`: one finding under the tag that the untagged sweep cannot see). Python, Bash and YAML not swept by these rules (see Scope decision). The project had no recorded sweep scope for this class; this is recorded as the decision.

Counts (from the brief, the catalogue and the reports; no sweep was re-run for this draft apart from the final one below):

- Class 1: 49 (`err != nil` form, earlier round) + 61 (`err == nil` form: 56 `src-go`, 5 `src-go/qa`) + 1 under `tuwunel` = 111, plus two function-value sites outside the analyzer's reach (items 51 and 56, fixed in group G).
- Class 2: 54 in the first sweep (40 `src-go`, 14 `src-go/qa`), then 14 (`261203-fold-H1.md`) and 12 (`261203-fold-H2.md`) found by the tightening, 80 flagged sites in total, plus one unflagged known instance (`keeper/seats.go:254`).
- Final run of both modules with both rules (`untracked/scratch/final-check.txt`, uncommitted, from the throwaway runner): relevant lines, verbatim:

```
ok  	github.com/LongTermSupport/fedora-desktop/src-go/qa/rules	2.182s
rules-tests ok
--- fold/stat findings main
internal/teamchat/member/keeper/seats.go:234:5: error is read as absence: this branch says a thing is not there for every error of the call; tell absence from a failure (errors.Is(err, fs.ErrNotExist), fsx.Absent, the callee's sentinel) and say the failure with its cause (project_error_folded_to_absence)
--- fold/stat findings qa
clean
build main ok
vet main ok
build qa ok
vet qa ok
```

So: exactly one finding across both rules, both modules, which is the one owner decision. The file prints the `main` module label for `src-go` and `qa` for the nested module.

- Narrowing applied: class 2's `LookPath` constant-bare-name exclusion only (sentence above). No other narrowing; none to reduce a count.
- Did the tool scan every file in scope? The runner is a unitchecker over `./...` of each module, so it covers the packages `go vet ./...` covers; I did not compare against `git ls-files '*.go'` as the guide asks. Not verified.

## Fixes

Class 1: every instance fixed by examining it (each helper's contract changed so the failure is returned or printed, with a test made red first, using a symbolic link that points at itself, so the stat fails with a loop rather than absence; works as root). No instance suppressed. Reports: `261203-stat2-group-A.md` to `-E.md` (commit `477617e25`), `-group-G.md`, `-review-fixes.md` (`c88689f3b`).

Class 2: each site examined individually (reports `261203-fold-F1.md`, `-F2.md`, `-f3.md`, `-group-F4.md`, `-H1.md`, `-H2.md`). The pattern applied by group, not blindly: "not installed" only for `errors.Is(err, exec.ErrNotFound)`, otherwise "could not look for <program>: <cause>", with fakes updated to return the real not-found error. Accounting of the first sweep: 46 fixed in code and 6 rule gaps fixed in the rule (a generic `errors.AsType[T](err)` not seen as examining, a multi-line usage text counted as a claim, and others, with a fixture each), 2 left open (`seats.go:234`, `:254`) = 54. The commit title of `e2b480cb7` says "52 findings fixed" and its body "53 of its 54"; the plan fact-check (REFUTED 1) flagged the inconsistency. 46 + 6 = 52 matches the title; the "53 of 54" does not reconcile with two left open. Use the 46/6/2 split.

Sample check: the qa-reviewer and the correctness review read about 60 sites (`261203-stat2-correctness-review.md`: "Blocking: None found", 8 should-fix items, several of which were then fixed in `c88689f3b`, see `261203-stat2-review-fixes.md`: declare verdict, promptgit dead mount, whoami and keeper `fsx.Absent`, ccyenv, tuwunelhs, metadeploy laziness).

Open items I confirmed by grep in this checkout: remaining `fs.ErrNotExist` tests where `fsx.Absent` (which also treats ENOTDIR as absent) was named in the review notes: `src-go/internal/teamchat/member/keeper/prepare.go:377` and `:597`; `src-go/internal/vmtest/freshness.go:72` and `:82`; `src-go/internal/teamchat/migrate/v1/record.go:65`, `:194` and `:329`. `261203-stat2-review-fixes.md` says `prepare.go:376, 596` were left on purpose (treating ENOTDIR as absent there would change cleanup behaviour); the line numbers have moved by one. I did not judge whether the others need `fsx.Absent`. Also noted by the correctness review and still present as far as I know: `ghaccount/app.go:1022` uses `errors.Is(err, fs.ErrNotExist)` for the key (not re-grepped). These are listed as open and for the owner, not fixed.

Confirmation: no instance was satisfied by suppressing a rule, a `nolint`, a `t.Skip`, or `_ =` (qa review, "Checked and clean"), nor by leaving the hazard in place except the items under Decisions referred to the owner.

## Decisions referred to the owner

Each of these is an exception or a decision outside the practitioner's authority. Section 4's list "Decisions that MUST go to whoever owns the codebase:" is the source of each quoted bullet.

### 1. `keeper/seats.go:234` (and `:254`): the report-code contract, and the unregistered fold rule

> - Accepting a known [Instance] as unfixed for any reason.

- What: `rewatch` publishes `state.CodeMissing` (a desired-membership refusal code) for any failure to watch the desired directory; `reread` does the same for any read failure that is not a `*state.InvalidError`. `membership_test.go` pins it as the B 2.10 contract (lines 41, 45, 116). A fix needs a new code (proposed `unreadable`, added to `state.desiredCodes` and `wire.desiredOf`, which are the closed sets: `state/report.go:28`, `wire/control.go:269`), which is a wire-contract change. That is the owner's decision.
- Counts: fixed 0 of 2 (`:234` flagged by the rule, `:254` not flagged: see decision 6 above); remaining 2.
- What stopped the fixing: the contract and the closed wire set.
- Next: owner decides the code; then fix both sites test first, register `ErrorFoldedToAbsence` in `All()` (`table.go:537`, count 85 to 86 in `rules_test.go:242`) so it blocks.
- The rule is left unmerged rather than weakened for blocking purposes. It is merged as source and tested (`foldabsence.go`, its fixtures and `TestErrorFoldedToAbsence` run in `go test ./rules`), at full width, but it is not in `All()`. Registering it now would make the tree red, since the one known instance remains. Section 4's allowance reads: "Where the only thing pending is whether one matched case carries the [Hazard], the [Rule] MAY merge at full width with that case recorded as a known [Instance] awaiting the [Owner]". Here the pending thing is not whether `:234` carries the hazard (it does) but the contract; the allowance is the nearest one, and the choice of not registering is the practitioner's reading, to be confirmed by the owner. Class 1's rule is in `All()` and blocking.
- Consequence to keep visible (qa review note): nothing stops the 72 fixed class 2 sites from regressing until the rule is registered.

### 2. `vmtest/lab.go` `readable`: a possible false alarm

> - Accepting a known [Instance] as unfixed for any reason.

- What: `readable(path) bool` is `readableErr(path) == nil`; the stat error is read in `readableErr` (absent and unlookable stay apart there), then thrown away by the boolean. About 20 callers each refuse on false either way. It is satisfied in form only. Possibly a false alarm: whether a caller needing to tell absence from failure exists was not confirmed.
- Counts: fixed 0, remaining 1 (the rule does not currently flag it).
- Next: owner confirms the callers; if one needs the distinction, return the error.

### 3. Two race-only stats with no test: `registry.SetRestore`, `exporttoken`'s second stat

> - Accepting a known [Instance] as unfixed for any reason.

- What: `GoProjectRules.md` records that two sites have no failing-first test because only a race reaches them. Whether they are fixed in code or only recorded is as the catalogue says ("Two sites have no test because only a race reaches them ... and one is fixed by reading the file info the entry's own `Lstat` already gave"). I did not open `exporttoken` and could not locate a package of that name under `src-go/internal` in a quick listing; `SetRestore` exists in `registry` (tests at `registry_test.go:124`, `:271`). Not verified: the exact code state of either site.
- Counts: the catalogue gives fixed without test 2, remaining 0; owner to confirm that an untested fix is accepted.

### 4. Toolchain gap: function-value and field stats and LookPath are invisible to the analyzer

Clause 3.2 text: "Only where a bespoke [Detector] is not practical either is the [Class] undefended. That is a **[Toolchain] gap and MUST be recorded as one**, with the reason a bespoke [Detector] was not practical, rather than treated as the [Defect] being out of scope." The record location the toolchain defines (its conformance declaration, TOOLING-SPEC 9.2, or DETECTOR-SPEC 8.1) was not found or written by this work; reported here as a blocked decision, citing clause 3.2.

- What: a stat or `LookPath` called through a function value or struct field (`env.Stat`, `env.Lstat`, `env.LookPath`) hides the callee, which the analyzer cannot read. Two class 1 instances were of this form (`qa/docs/links.go:233`, `nvidiastatus/sections.go:191`), both fixed in group G. About 45 `env.LookPath` sites are of this form; the rule flags them by assuming the callee may be any function. A new such site elsewhere (for example a differently-named stat field) would not be seen.
- Counts: instances found 2 (class 1) fixed 2, remaining 0; the class is partly undefended for a future site.
- Practicality: a type-based approach would need a whole-program callee analysis (SSA and pointer analysis), not a syntactic analyzer; not attempted.

### 5. Silent folds, built messages, and examine-one-type-only (added by this report, not in the brief)

> - Leaving a [Rule] narrower than an independent search under clause 3.1 showed it should be, where
>   the reason is that the wider check is harder to build without [False positives] rather
>   than that the [Hazard] is absent from what it would add. The [Instances] the search found are
>   fixed regardless; what stays with the [Owner] is the [Class] left partly undefended.

- What: class 2 does not catch a fold with no absence word, a message built by a function, a claim after the `if`, a switch on the error, or an error examined to pick one type while the rest folds. Search rows 16 and 17 and the boolean LookPath forms are instances. Reason: the wider rule would match most `return false` branches.
- Counts: not counted by the rule; known instances: rows 16, 17, `open/handlers.go:212`, `ccylaunch/tokenusage.go:206` (and `keeper reread`, decision 1). Fixed: none of those four confirmed fixed (not verified).
- The coordinator briefed this as a Scope decision, not a referral; I record it as a referral too because the clause text says a rule left narrower for the false-positive reason "stays with the [Owner]". Confirm or remove.

### 6. Python and Bash (added by this report, not in the brief)

> - Deciding that a [Class] will not be defended at all, where a [Rule] for it is achievable.

- What: neither class was hosted in a Python or Bash rule (semgrep). The Python `os.path.exists` family and Bash `[ -e ]` tests carry the stat shape by construction, and Bash has a twin of `ccylimits.go:192`. A semgrep rule is achievable for the Python family; I did not build one and no Part B sentence says the hazard cannot arise there.
- Counts: not counted; the searches counted candidates only (Python 81, 76 and 46 call sites, Bash 1605 test lines in 409 files).

### Open items noted for the owner if still present

The remaining `fs.ErrNotExist` uses listed under Fixes (`keeper/prepare.go`, `vmtest/freshness.go`, `migrate/v1/record.go`, and the unconfirmed `ghaccount/app.go:1022`), each ENOTDIR-sensitive.

## Permanence

- Class 1: in the blocking set. `StatErrorDropped` is the last entry of the list at `src-go/qa/rules/table.go:537`, the count test at `rules_test.go:242` wants 85, and the rule's fixtures run in `go test`. Through the entry point: not verified on this host (arm64, go-qa cannot run); the final go-qa run is CI's. The throwaway unitchecker run recorded above is not the entry point.
- Class 2: not in `All()`, therefore not blocking, by the decision above. It runs only in its own `go test` (`TestErrorFoldedToAbsence`). Registration is the one step left.
- CI: `.github/workflows/qa.yml` runs `qa-all.bash` for a protected push and `qa-changed.bash` in diff mode for a `ci/<topic>` branch (header comments, lines 8 to 15); the `go` gate (`scripts/qa-go-qa.bash`) is a row of `scripts/qa-gates.tsv` (line 31), and the workflow comments at line 184 and line 374 name go-qa. I did not change any CI file. That the `analyzers` stage of `qa/go-qa.toml` loads `All()` was read from `src-go/CLAUDE.md`, not from the toml itself. Not verified in the toml.

## Toolchain and detector gaps

- No `register.json`-style per-rule resolver for project analyzers: identifiers resolve through the analyzer `Doc` and `GoProjectRules.md` by name only.
- go-qa cannot run on the arm64 host used for this work (the sweep needed a throwaway runner). Not a DBF-spec failure; reported as a limitation.
- The detector cannot see through function values and struct fields (decision 4).
- The detector is syntactic: it has no callee knowledge (decision 5).
- The project's known-gap record (TOOLING-SPEC 9.2): not located; the gaps are recorded here only.

## The original defect

The originating defect, `transcript.For`'s unreadable transcript reported as an absent one in `conversation`, was fixed conventionally earlier in Plan 00266 (the current tree tests `errors.Is(err, transcript.ErrAbsent)` at `seatrecord.go:663`, `:724` and `conversation.go:268`, per the class 2 search file), with the conversation tests (`conversation_test.go` in `477617e25`, `seatrecord.go` in `e2b480cb7`). The method requires the defence red before the fix; for this originating defect that order is shown by the rule being red on `5f561ee8c^` (see Proof; not re-run for this draft). I did not verify the ordering of the original fix commit relative to the first-round class 1 rule commit. Not verified.

## Conformance review

Pending: dispatched after this draft. The coordinator fills this section with the commits the reviewer reproduced, its verdict and findings as returned, and its review file path, and marks each finding as about the work or about the report.

Reviews already held (earlier than this report, of the second-round work only, range `1a728d682..e2b480cb7`; they are not the conformance review):

- Correctness review: `CLAUDE/Plan/00266-seat-restart-after-reboot/subagent-reports/261203-stat2-correctness-review.md`: no blocking finding; eight should-fix items (the declare verdict, promptgit dead-mount, whoami/keeper `fsx.Absent`, message wording, ccyenv, tuwunelhs, metadeploy eager `executable`), resolved in `c88689f3b` per `261203-stat2-review-fixes.md`. The resolution of each item was read in that fix report only, not reproduced.
- QA review: `CLAUDE/Plan/00266-seat-restart-after-reboot/subagent-reports/261203-stat2-qa-review.md` (copied from the review store, one checkout path replaced by a generic phrase), verdict "FIX-BEFORE-MERGE". Findings and what later changed, as far as I verified: (1) two class 1 instances unfixed and docs false: fixed in group G (`c88689f3b`); (2) `LookPath` exclusion dishonest: `529aad847`; (3) multi-line help-page exclusion was a narrowing: removed in `529aad847`; (4) the `Generic` clean fixture: still in `goodfold.go` (it returns the error unless the type matches, and I did not re-judge it); (5) the `else` fixture comment and the `err == nil` gap: the else branch is judged now (`529aad847`; the fixture `ElseBranch` is described as the else of a nil test), the fixture comment text was not re-read; (6) stale catalogue row: `GoProjectRules.md:119` still counts 49 and `err != nil` only, a stale row remains (the section further down is current); this should be fixed by the coordinator or noted. Plan and doc drift items 7: the class 2 catalogue section is in `GoProjectRules.md` now; `PLAN.md` and the journal were not checked.
- Plan fact-check: `CLAUDE/Plan/00266-seat-restart-after-reboot/subagent-reports/261203-stat2-plan-factcheck.md`: one REFUTED (the 54-and-fixed count, resolved here as 46/6/2), the 56/5 and 40/14 splits unverified.

## Could not verify

- That the sweeps reproduce today (no run was repeated for this draft; the only run recorded is `final-check.txt`, which is an uncommitted local file).
- The 56/5 and 40/14 splits (stated only in the catalogue and the brief).
- The first-round class 1 commits (`err != nil` form) and its 49 count.
- Red on history at `5f561ee8c^` (re-run).
- The exact code state of `registry.SetRestore` and the second stat of `exporttoken` (referral 3).
- Per-row fixes for search rows 16, 17, 21-26 and `ftpcamera/prune.go:45`.
- That `wsi` `missingDeps` is fixed (named by a commit subject only).
- The toml's `analyzers` stage loading `All()`; the manifest declaration and the project's known-gap record; whether the tool scanned every file (`git ls-files` comparison).
- Whether the throwaway runner's output equals what go-qa will print in CI.
