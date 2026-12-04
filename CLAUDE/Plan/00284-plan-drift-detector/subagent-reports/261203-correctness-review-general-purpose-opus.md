# Plan 00284: correctness review of 2172bc9e0..ea35b2951

Scope: correctness only, judged against the package doc (D1-D5) of `src-go/qa/plandrift` and
the plan's stated purpose. `go test -p 2 ./plandrift ./cmd/plan-drift` passes. To try the cases
below, the command was built into `untracked/scratch/review/plan-drift` and run over scratch
repositories that `untracked/scratch/review/cases.py` makes (S1-S7). Run over this worktree
(origin/HEAD is F44, with 11 unmerged non-ci origin branches), the detector exits 0 and prints
nothing.

Parts that checked out correct: the `ls-tree -z` record parse (tab split, three meta fields,
submodule `commit` entries skipped), the `cat-file --batch` framing (size+1 for the trailing LF,
a `missing` answer is exit 2), exit codes 0/1/2 through `emit.Finish`, the plan-folder split at
depth 0 and 1, ci/\* and merged-branch exclusion, the work tree read as the local copy, and the
handler's mapping of exit codes to advice (Python's `subprocess.run` timeout returns at once on
POSIX, which was checked).

## 1. bug: a legacy day-file journal appended on another line is never reported, and Coordinator.md says it is

- `src-go/qa/plandrift/plandrift.go:344-348` (journal compared by file name only);
  `CLAUDE/Coordinator.md` (the new paragraph: "a rewritten (not appended) journal day-file are
  not caught").
- Evidence: 115 active plans (for example 00209, 00191 and 00192) still hold
  `JOURNAL/NNNNN-Journal-YY-MM-DD.md` day-files, which `CLAUDE/PlanJournalling.md` says are
  appended to ("Multiple entries append to that day's file"). S1 appends an entry to an
  existing day-file on `origin/F44-arm`:
  ```
  == S1 origin/F44-arm appends an entry to an existing legacy day-file
  exit 0
  stdout: ''
  ```
  D3 says "has a JOURNAL/ file this tree lacks", which is accurate. The Coordinator.md sentence
  tells the reader that appends are caught, and they are not.
- Fix: write a test first (the same day-file, longer on the line). Then, for a journal file
  both sides have, compare the line's blob id with the local file's git blob hash
  (`git hash-object` on the local paths in one batch, or hash `"blob <len>\0"+body` with
  SHA-1/SHA-256 to match the repo's object format). Report the file when the line's blob is
  different and the local text is a strict prefix of the line's (appended there). At minimum,
  correct the Coordinator.md sentence to "an entry added to an existing journal file".

## 2. risk: "newer copy" is a set difference, not an ordering, so a task re-opened here is reported against every older unmerged branch

- `plandrift.go:229-256` (D2: every unmerged origin branch is a line) and `:425-436`.
- Evidence (S2): this tree (and F44) re-opens Task 1.2. An unrelated branch forked earlier,
  `origin/some-old-work`, never touched the plan:
  ```
  exit 1
  Plan 00009 (00009-p): origin/some-old-work: ticked there, open here: Task 1.2
  ```
  The report says that line "holds a newer copy", but its copy is older. A journal file deleted
  or renamed here does the same. Every stale work branch stays a "line" until it is merged or
  deleted. The PLAN.md Overview speaks of "the long-lived remote lines", while D2 takes every
  unmerged origin branch.
- Fix: test first. Skip a plan on a line when the line's copy is an ancestor of this tree's
  committed copy: `git merge-base --is-ancestor <line> HEAD`, then compare the plan's subtree
  at `HEAD` with the local work tree, or more simply skip a line that is an ancestor of HEAD.
  Either way, state the rule in D2/D3.

## 3. bug: when a line holds one plan twice (active and Completed/), the ticks come from one copy and the "read it" path names the other

- `plandrift.go:309-316` and `:372-378`: `entry` keeps the first folder seen, and `c.plan` is
  overwritten by the last PLAN.md seen. ls-tree order puts `CLAUDE/Plan/00009-p` before
  `CLAUDE/Plan/Completed/00009-p`. `localPlans` (`:290-299`) has the same merge on the local
  side.
- Evidence (S3): the line holds an open active copy plus a ticked Completed/ copy (a merge
  leftover):
  ```
  Plan 00009 (00009-p): origin/F44-arm: ticked there, open here: Task 1.1
      read it: git show origin/F44-arm:CLAUDE/Plan/00009-p/PLAN.md   <- shows Task 1.1 OPEN
  ```
  The journal sets of both copies are also merged into one.
- Fix: test first. When one name appears in two folders on one side, refuse (exit 2, naming
  both folders), or report the duplicate itself as a finding. Do not merge the two copies
  silently.

## 4. risk: a checkbox inside a fenced code block counts as a task, so a real tick can go silent as "ambiguous"

- `plandrift.go:449-463`: `tasks` does not track code fences.
- Evidence (S6): both copies hold a fenced example `- [ ] ⬜ **Task 1.1**: example`. The line
  ticks the real Task 1.1:
  ```
  == S6 a fenced example checkbox shares a key with a real task
  exit 0
  stdout: ''
  ```
  The key now counts 2, D3 calls it ambiguous, and the real drift is dropped. Plans that
  document their own task format, such as this repository's plan-tooling plans, are the ones
  likely to hold such examples.
- Fix: test first. Skip lines between \`\`\` / \~~~ fence openers and closers (CommonMark fence
  rules: the same character, at least as many).

## 5. nit: the same --line given twice prints every finding twice

- `plandrift.go:230-236`: explicit lines are not de-duplicated. The default list cannot repeat
  a ref.
- Evidence (S7): `--line origin/F44-arm --line origin/F44-arm` prints the Plan 00009 finding
  twice.
- Fix: de-duplicate `lines` after resolving them, ideally by the commit they resolve to.

## 6. nit: a dangling origin/HEAD fails correctly but with a misleading reason

- `plandrift.go:238-246`: `symbolic-ref` succeeds for a symref to a pruned branch, and the
  failure surfaces later from `for-each-ref`.
- Evidence (S4): exit 2 (correct), with the message `listing origin's branches: ... fatal: malformed object name refs/remotes/origin/gone`. The hint `git remote set-head origin --auto` is not shown.
- Fix: `rev-parse --verify --quiet def^{commit}` after the symbolic-ref, with the set-head
  hint in its error.

## 7. nit: the session-start bound and the build share 20 s, and a timeout leaks

- `.claude/hooks/handlers/session_start/plan_drift.py:28,38` together with
  `scripts/lib/go-tool.bash` (`run_go_tool` builds on every run and runs the binary as a child,
  not by exec).
- With a cold Go build cache (after a toolchain update), the build alone can take most of the
  20 s, so the session start shows "could not be checked". That is loud, so it is not a silent
  pass. On a timeout, Python SIGKILLs bash only: the `go build` or `plan-drift` grandchild keeps
  running orphaned, and the EXIT trap never removes the `mktemp -d` directory under
  `~/.cache/fedora-desktop-qa`.
- Fix: run the handler's command under `start_new_session=True` and kill the process group on
  timeout. Consider a longer bound or a prebuilt binary for the session-start path.

## 8. nit (test gap): the test of D3's "a plan only one side has is not drift" never runs that case

- `plandrift_test.go`: 00008 exists on both sides. No test adds a plan only on the line, or a
  plan whose PLAN.md is missing on one side (`findingFor` skips the tick comparison there).
- Fix: add both cases.

## Hook false positive met during the review (dogfooding)

`R-PLAN-FOLDER-MKDIR` denied `mkdir` of a fixture folder
`untracked/scratch/review/s1/CLAUDE/Plan/00009-p` inside a scratch git repository: it is not this
repository's plan tree. `R-SECRET-BASH-MENTION` and `R-SECRET-SCRIPT-AUTHOR` denied a scratch
bash script that used `cd "$r"` and `$B/...` paths, with the reason "could not be worked out",
not a real protected path. The fixtures were then built from a Python scratch script. These
should be logged by the coordinator.
