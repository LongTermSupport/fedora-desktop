# Search for issue #718: `proc.Result` read by `Code` with `Leftover` or `TimedOut` dropped

The independent search of the Defence Before Fix method for issue #718, made by the
`defence-before-fix:independent-searcher` agent before any rule for the class existed, and
committed as it returned it.

Tree: a worktree of this repository on branch `fix-718-runner-verdict-dropped`, at F44 `70bb0b3f8`. I did not open `src-go/qa/rules/`, `src-go/qa/go-qa.toml` or branch fix-713-leftover-status. I ran no detector or linter. I read `src-go/vendor/.../execx` for part (c) only. The dispatch did not contain the rule or its pattern.

## Counts

- **Run sites:** 22 sites in 21 places drop at least one verdict and read `Code`. Of those, 4 read `TimedOut` only and 1 reads `Leftover` only for Code 0.
- **Safe sites:** 17 `Run` sites or wrapper chains read both verdicts or hand the Result to something that does.
- **Beyond issue #718's list:**
  - `qa/nestedscratch/nestedscratch.go:135`
  - `qa/hookhandlers/run.go:320`
  - `qa/changed/run.go:598` (partial)
  - `qa/godeps/run.go:244,267,285`
  - `qa/internal/qalock/qalock.go:203` (the issue lists qalock, but only as an unexamined caller)
  - `qa/privatenames` beyond `main.go`
  - `qa/cmd/qa-lock/main.go:151` is still unfixed on this tree. The issue says it is fixed on the #713 branch.
- **Sibling class (execx):** 1 confident site (`internal/metadeploy/batch.go`) and 3 unsure ones.

## Method

1. I read `proc.go` and issue #718 first. In `proc.go`, `OS.Run` sets `Leftover` only when `ctx.Err()==nil` and the process ended on its own. `TimedOut` is set from `ctx.Err()`. A timeout normally gives `Code` -1. `TimedOut` with Code 0 is possible only if the process exits 0 just before the deadline is checked.
2. I wrote down the forms to look for before searching:
   - a direct `Runner.Run`, `proc.OS{}.Run` or `Git.Run` result whose `.Code` is compared, switched on or returned;
   - a wrapper that returns `(proc.Result, error)`;
   - a closure or struct field holding a runner (`app.run`, `Env.Git`, `Env.Runner`, `Env.Run`);
   - a wrapper that shrinks the Result to a string, bool, int or error;
   - a `Result` returned from a test helper.
3. Text searches, all with `git grep` over `src-go/qa` excluding `rules/`, `vendor/`, testdata and `_test.go`:
   - `\.Leftover|\.TimedOut`
   - `\.Code\b`
   - `\.Run\(` in several phrasings, then an inverse grep for `.Run(` calls matching none of those phrasings (it found only `m.Run` and `cmd.Run`)
   - `proc\.Result`
   - `proc\.(OS|Runner)` in `cmd/*/main.go`
   - the same `Result{` and fake-`Run` greps over `_test.go`
   - for `src-go` outside `qa`: `ErrWaitDelay`, `errors.AsType[*execx.ExitError]`, `ExitedNonZero`, and discarded-error forms (`, _ :=` on a Runner, Capture or Combined call)
4. Reading: I opened every `Run` site and each wrapper's callers.
5. A further search turned up nothing new. No first-party Go under `src-go/` outside `qa` imports `qa/internal/proc`.

## Findings in the `qa` module

Verdict key:

- **L0** is a Leftover run with Code 0.
- **L1** is a Leftover run with Code 1 or another non-zero status.
- **T** is a TimedOut run, normally Code -1.
- All are **confident** unless marked unsure.

| #   | File:line                                                                                                                           | Reads Code                                  | Reads Leftover / TimedOut                                                     | Passed on?                                       | Verdict on a cut-short run                                                                                                                                                                                                                                                                  |
| --- | ----------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------- | ----------------------------------------------------------------------------- | ------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | `qa/godeps/run.go:330` `vuln`                                                                                                       | Yes, switch at :338                         | Neither                                                                       | No                                               | **L0 prints `GO-VULN-OK` and exits OK.** T cannot occur (`context.Background()`, no deadline); a signal kill gives Code -1 and ExitCannotRun.                                                                                                                                               |
| 2   | `qa/godeps/run.go:171` `goRun`, callers :244 (`go mod verify`, `go mod tidy -diff`), :267 (`go list -deps`), :285 (`go mod vendor`) | `Code != 0`                                 | Neither                                                                       | Result returned to callers, which read only Code | L0 means "tidy", "no keepout", "vendor written". At :285 an L0 run is then compared against a possibly incomplete tree.                                                                                                                                                                     |
| 3   | `qa/ccyversionbase/base.go:298` `git`, callers :254 `revParse`, :273 `mergeBase`, :287 `isAncestor`; `versions.go:55`               | Yes                                         | Neither                                                                       | Result returned to callers                       | L0 gives a commit or `true`. **L1 gives "no commit" or "not an ancestor", which is a verdict.** T gives an error mentioning exit -1.                                                                                                                                                        |
| 4   | `qa/cmd/qa-hooks-path/main.go:56`                                                                                                   | Yes, :61 and :63                            | Neither                                                                       | No                                               | L0 gives hooksPath with `true`. L1 with empty output gives "not set".                                                                                                                                                                                                                       |
| 5   | `qa/branchhygiene/run.go:131` `git`                                                                                                 | Yes, :149, :156, :197                       | `TimedOut` only (:135)                                                        | Returned to callers                              | L0 or L1 gives a branch list or a merged/not-merged answer. The `isMerged` bool at :197 is a verdict.                                                                                                                                                                                       |
| 6   | `qa/privatenames/main.go:160` (the `run` closure) and `main.go:201` `app.git`                                                       | `Code != 0`                                 | Neither                                                                       | `git` returns a string                           | L0 returns diff, log, tree or blob text as if complete. 13 callers, including `diff --cached`, `log`, `ls-tree` and `cat-file --batch`, feed the private-name scan.                                                                                                                         |
| 7   | `qa/privatenames/main.go:467` `askStatus`, readers :419 and :443; `publicrepos.go:112`, :161                                        | Yes                                         | Neither                                                                       | Result returned                                  | L0 gives a bus status or repo-name list as if answered. L1 with the no-team code is read as "no team".                                                                                                                                                                                      |
| 8   | `qa/untrackedaudit/gitwork.go:29`                                                                                                   | Yes, :33                                    | `TimedOut` only                                                               | Returns a string                                 | L0 or L1 gives git's output as an answer.                                                                                                                                                                                                                                                   |
| 9   | `qa/bashlimits/gitrun.go:36` `OSGit.Run`                                                                                            | Yes, :40                                    | Neither                                                                       | Returns a string                                 | L0 gives output as complete. Every `gitRepo` method inherits it.                                                                                                                                                                                                                            |
| 10  | `qa/internal/qaverdict/qaverdict.go:88` `ask`                                                                                       | Yes                                         | Neither                                                                       | Returns a string                                 | L0 gives a head or common-dir answer.                                                                                                                                                                                                                                                       |
| 11  | `qa/internal/qalock/qalock.go:203` `Path`                                                                                           | Yes                                         | Neither                                                                       | Returns a path                                   | L0 gives a lock path.                                                                                                                                                                                                                                                                       |
| 12  | `qa/hiddenbindings/run.go:368`                                                                                                      | Yes                                         | `TimedOut` only                                                               | No                                               | L0 means the helper's stdout is decoded as a full report.                                                                                                                                                                                                                                   |
| 13  | `qa/branchdelete/run.go:187` `askOrigin`                                                                                            | Yes                                         | `TimedOut` only                                                               | `ParseRemote(stdout)`                            | L0 parses the ls-remote output as the whole list.                                                                                                                                                                                                                                           |
| 14  | `qa/cmd/qa-ansible/main.go:56`                                                                                                      | Yes                                         | Neither                                                                       | Returns a file list                              | L0 gives a file list.                                                                                                                                                                                                                                                                       |
| 15  | `qa/cmd/qa-deployed-drift/main.go:65`                                                                                               | Yes                                         | Neither                                                                       | Returns a string                                 | Same as 14.                                                                                                                                                                                                                                                                                 |
| 16  | `qa/cmd/qa-extracted-trees/main.go:59`                                                                                              | Yes                                         | Neither                                                                       | Returns a string                                 | Same as 14.                                                                                                                                                                                                                                                                                 |
| 17  | `qa/cmd/qa-nokill-containerwatch/main.go:53`                                                                                        | Yes                                         | Neither                                                                       | Returns a list                                   | Same as 14.                                                                                                                                                                                                                                                                                 |
| 18  | `qa/cmd/qa-seat-text/main.go:52`                                                                                                    | Yes                                         | Neither                                                                       | Returns a list                                   | Same as 14.                                                                                                                                                                                                                                                                                 |
| 19  | `qa/cmd/qa-teamchat-separate/main.go:52`                                                                                            | Yes                                         | Neither                                                                       | Returns a list                                   | Same as 14.                                                                                                                                                                                                                                                                                 |
| 20  | `qa/cmd/qa-lock/main.go:151` `runCommand`                                                                                           | `Code<0` at :158, `return res.Code` at :162 | Neither; reads `ctx.Err()` only                                               | No                                               | **L0 exits 0, so `qa-go-qa` passes under the lock.** T gives -1, "killed by a signal", cannot-run. L1 passes its status through.                                                                                                                                                            |
| 21  | `qa/nestedscratch/nestedscratch.go:135` `app.git`                                                                                   | Yes                                         | Neither                                                                       | Returns a string                                 | L0 gives tree or diff text as complete. A truncated listing could hide a file.                                                                                                                                                                                                              |
| 22  | `qa/hookhandlers/run.go:320` `ask`                                                                                                  | Yes                                         | `TimedOut` only                                                               | Returns a string                                 | L0 gives a one-line answer (the Python path or version) taken as valid.                                                                                                                                                                                                                     |
| 23  | `qa/changed/run.go:598` `runCmd`, **partial**                                                                                       | `Code`                                      | Leftover only when Code is 0 (converted to Code 1, :607); `TimedOut` not read | Result returned                                  | L0 becomes 1, which is safe. **L1 stays as git's answer 1.** `ahead.go:46` and `collect.go:61` read Code 1 with empty stderr as "origin ref absent" or "no merge base". `ahead.go:56` and `ahead.go:58` read an `--is-ancestor` answer the same way. T gives -1, and the race case gives 0. |
| 24  | `qa/changed/checks.go:149` `exec`, :154                                                                                             | Passes `Code` on                            | Neither                                                                       | Wrapper into `checkResult{output, code}`         | Reads `T` only as Code -1. A raced Code 0 passes.                                                                                                                                                                                                                                           |
| 25  | `qa/changed/checks.go:600`, `:604`                                                                                                  | Passes `Code` to `js.Findings`              | Neither                                                                       | Code goes on                                     | T gives -1 into `readReport`. Not traced further (unsure).                                                                                                                                                                                                                                  |
| 26  | `qa/changed/ahead.go:41`, `:51`; `collect.go:24`, `:56`; `suites.go:103`                                                            | Yes                                         | Neither                                                                       | Callers of `runCmd`                              | These inherit the partial handling of #23 (L1 and T slip through).                                                                                                                                                                                                                          |

Rows 23 to 26 are one family and count as the single `changed` place in the totals above.

### Sites that are safe

These read both verdicts, or hand the Result only to code that does. I traced each.

- **`runTool` wrappers** in `ansiblesyntax/run.go:215`, `bash/run.go:249`, `js/run.go:192`, `python/run.go:222`, `patterns/run.go:187`, `ghscopes/run.go:564`, `readywait/run.go:214` and `sttrules/run.go:417`. Each turns TimedOut and Leftover into an error. Their callers (`check.go`, `machine.go`, `directives.go`, `discover.go`, `shellcheck.go`, `syntax.go`, `eslint.go`, `node.go`, `compile.go`, `ruff.go`, `scan.go`, `rules.go`) are safe by construction. `semgrepreport.SelfTest.judge` receives its Result from those wrappers.
- **`all/gate.go:29` and `:190`**
- **`ciscope/ciscope.go:348`**
- **`discovery/list.go:75`**
- **`helpertests/run.go:293`**
- **`plantests/run.go:375`**
- **`hookhandlers/run.go:345`** `runTests`
- **`pushgate/cibranch.go:112,148`, `mergeonly.go:51` and `pushgate.go:429`**
- **`toolchain/versions.go:77`**
- **`unsigned/unsigned.go:43`**
- **`vmtestmanifest/validator.go:39`**
- **`plandrift/plandrift.go:754`**
- **`internal/cmdmaintest` `Child`**, a test helper that runs its own test binary and reads Code only.

## (a) Wrappers that shrink a Result and drop the verdicts

- **To a string:** `bashlimits/gitrun.go:35`, `untrackedaudit/gitwork.go:25`, `qaverdict.go:87`, `nestedscratch.go:134`, `privatenames/main.go:200`, `changed/collect.go:23` `session.git`, and the `git ls-files` helpers in the six `cmd` mains.
- **To a path:** `qalock.Path`.
- **To a bool:** `ccyversionbase` `isAncestor` and `revParse`, `branchhygiene.isMerged`.
- **To an int:** `qa-lock` `runCommand`, and `changed.eachFile`, which collapses to code 0 or 1 at `checks.go:541`.
- **To a struct field:** `changed.exec` into `checkResult.code`.

## (b) Test fakes that hide the defect

- **Structurally unable to carry either verdict:**
  - `bashlimits/gitrun_test.go:13` `fakeGit` returns `(string, error)`.
  - `toolchain/helpers_test.go:74` builds a Result from `stdout`, `stderr`, `code` and `timedOut`. It has no `leftover` field, although `toolchain/versions.go:84` reads `Leftover`, so that branch is untestable there.
- **Can build the verdicts but never do** (no `Leftover` or `TimedOut` appears in their tests):
  - `godeps/run_test.go:61`
  - `ccyversionbase/base_test.go:42`
  - `branchhygiene/run_test.go:25`
  - `branchdelete/run_test.go:36` (the code reads `TimedOut`, but no test sets it)
  - `privatenames/main_test.go:198`
  - `untrackedaudit/audit_test.go:35`
  - `nestedscratch/nestedscratch_test.go:21`
  - `internal/qalock/qalock_test.go:433`
  - `ciscope/ciscope_test.go:65` for Leftover only
  - the `cmd` mains' tests
- **Tests that do exercise it:** `changed/run_test.go:309` covers Leftover with Code 0 only, and `hookhandlers/run_test.go:187` covers `runTests` but not `ask`.

## (c) Sibling class: kit `execx` and `exec.ErrWaitDelay`

How `execx` reports it, from `execx/execx.go:214-217`:

- `OS.Run` returns the Result (ExitCode 0, complete output) beside `fmt.Errorf("run %s: a process it started still held its output: %w", ..., ErrWaitDelay)`.
- That error is not an `*ExitError`.
- Nothing kills a leftover process group here, unlike `proc`.
- The `NewSession` path (`session.go`) does not use `ErrWaitDelay`. It joins copy and close errors instead.
- `execx.Combined` (`exec.go:37`) returns the text with the error and drops nothing.

Callers: 117 non-test files outside `qa` use `execx`. A caller that treats any `err != nil` as failure is safe by construction. I read the roughly 45 sites that inspect `*ExitError` or `ExitedNonZero`, and grepped for discarded errors (none found).

- **Confident:** `internal/metadeploy/batch.go:130-141` takes `ErrWaitDelay` as status 0, "finished, output complete, not a failure to start". `app_test.go:598-606` pins that. On this tree it is the only site that names `ErrWaitDelay`, and it accepts a leftover as success. The issue says it was changed on the #713 branch, which I did not read.
- **Unsure:**
  - `internal/pingbus/statusline/statusline.go:290-295` maps a non-exit error to `notStarted` and discards the complete stdout. It is mislabelled, not a success.
  - `internal/ftpcamera/network.go:141` and `remote.go:158` print a warning and continue with "unknown" or no hint.
- **Benign:** `ftpcamera/sort.go:60` returns an empty string for a non-exit error. `ghaccount/app.go:945`, `vmtest/*`, `sysupdate/*`, `wsi`, `wsipost`, `wsitoken`, `nord`, `engine`, `open`, `tmuxccy`, `rclonerc` and the rest fold it into failure.
- **Not read:** callers that use `res` after `err != nil` without returning and without inspecting the error type. None turned up in the greps, but I did not read every one of the 117 files.

## What each technique found

- **Text search only:**
  - The exhaustive list of `.Run(` sites and `.Code` readers. Reading could not enumerate over 100 files.
  - The complete set of `.Leftover` and `.TimedOut` readers. The negative-space comparison against the `.Code` list showed which packages never mention them: godeps, ccyversionbase, qa-hooks-path, qaverdict, qalock, bashlimits and the six cmd mains.
  - The test-fake census.
  - The fact that `ErrWaitDelay` is named in exactly one place outside `execx` and `proc`.
- **Reading only:**
  - The `runTool` wrapper chains, which showed that the many `res.Code` hits in `bash`, `js`, `python` and the other gates are safe.
  - The closure and struct-field runners: `privatenames` `app.run` and `askStatus`, and `Env.Git`, `Env.Runner` and `Env.Run`.
  - Partial handling in `changed.runCmd` (reads `Leftover` only for Code 0), `branchhygiene.git`, `hookhandlers.ask` and `hiddenbindings`, which a read-or-not grep marks as "reads a verdict".
  - The verdict each wrapper maps to, such as Code 1 meaning "absent" or "not an ancestor", and the shrinking wrappers of (a).
  - The `execx` result-beside-error contract and the `batch.go` comment.
- **False positives from text search that reading cleared:** `Code` fields on `bashlimits.Measure`, ESLint `fields.Code`, and `m.Code` in `allowlist.go` and `measure.go`.
