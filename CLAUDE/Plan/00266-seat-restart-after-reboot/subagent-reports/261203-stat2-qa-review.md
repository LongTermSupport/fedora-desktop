**Verdict: FIX-BEFORE-MERGE.** I reviewed 1a728d682..e2b480cb7 in the lane's worktree.

**Blocking**

1. **Two class 1 instances are left unfixed, and the doc says they are clean.** Both stat errors are only compared with nil:

   - `src-go/qa/docs/links.go:233`: `g.env.Lstat(...); err == nil`
   - `src-go/internal/nvidiastatus/sections.go:191-192`: `f.keyFile = statErr == nil`

   The `CLAUDE/GoProjectRules.md` class 1 "Not flagged" text says these two "both [read] their error today". That is false. Under Defence Before Fix, leaving a known instance unfixed is the owner's call. So either fix both test first, or list them as open owner items with an honest sentence. The count "the two in the tree" is also short: `freeze/host.go:97` is a third, and it is clean.

**Should fix**
2\. **The `exec.LookPath` exclusion is not honest** (`foldabsence.go:36-38`, 125-142).

- It matches any function named `LookPath`. About 45 of the roughly 48 production sites are seam fields like `env.LookPath`, whose implementation the analyzer cannot see.
- `exec.LookPath` can also return `ErrDot` (the program was found, but in a relative PATH entry) and, for a name containing `/`, any stat or access error (`/usr/local/go/src/os/exec/lp_unix.go:53-58`). So "not installed" is not the whole truth.
- The cited precedent says the opposite: `internal/execx/exec.go:100-105` maps only `ErrNotFound` to not-installed and wraps every other error.
- Fix: limit the exclusion to `os/exec.LookPath` by its type identity, and rewrite the sentence to match.

3. **The multi-line-constant exclusion is narrowing, not a fix** (`foldabsence.go:32`, 177-182). The premise "a message that says a thing is absent is one line" is false in this tree: `ccystart.go:191`, `ftpcamera/server.go:177`, `qa/changed/run.go:276` and `ruff.go:22` are all multi-line absence claims. Under Defence Before Fix, narrowing a rule is the owner's decision; the uncommitted PLAN calls it fixing "the rule's own gaps". Fix: judge each line, or exempt only constants named as usage/help text, and put it to the owner.
4. **A clean fixture holds the hazard.** `goodfold.go` `Generic` says "is not there" for every `*fs.PathError`, which includes EACCES and ELOOP. The rule passes it because any `AsType` counts as examining the error. This is the same partial fold the doc admits for `reread`.
5. **A fixture comment is wrong and a gap is undocumented.** The comment on `badfold.go` `Else` says "else of an equality test", but the code is `if err != nil`. The rule only looks at `!=` (`foldabsence.go:85`), so `if err == nil {…} else {"not found"}` is never caught, and the Doc's "Not caught" list does not mention it.
6. **The catalogue row is stale.** `GoProjectRules.md:119` still says only `os.Stat`/`os.Lstat` with `err != nil`, and still counts 49.

**Plan and doc drift (all uncommitted in the worktree)**
7\. The PLAN.md edit, the class 2 section in GoProjectRules (+56 lines), `JOURNAL/2026-12-03/122321Z-decision-b10c2b.md` and `subagent-reports/261203-stat2-plan-factcheck.md` are not in the commits, which breaks the Plan Commit Rule. Still to write:

- the class 2 catalogue row (marked not registered);
- a fix for the class 2 Green bullet, which says "1 finding left" and then "the pair `:234`, `:254`" (54 = 46 + 6 + 2);
- items 1-3 above added as owner decisions;
- item (3) of the PLAN's owner decisions corrected: those function-value stats are unfixed instances, not merely outside what the analyzer can see.

**Notes**

- Because foldabsence is not registered, nothing stops the 46 fixed sites from regressing until the owner decides. The PLAN says this; keep it visible.
- `staterror.go` was not given the same line-by-line Doc-against-code check.

**Checked and clean**

- Version bumps: ccy 3.124.591 and container 2.84.591 match each other, and F44 is at 3.124.93 / 2.84.102.
- `go test ./rules -run 'TestErrorFoldedToAbsence|TestStatError'` passes.
- No `t.Skip`, `_ =` or `nolint` was added. No new bash or Python.
- No install-specific names in added lines (`/home/u` is a placeholder; `/workspace` is the generic container path).

**Not run**

- `qa-all.bash`, `plan-qa --sweep` and a real-tree run of the new rule. The sub-agent guard forbids a full QA run here, so the coordinator has to run these.
