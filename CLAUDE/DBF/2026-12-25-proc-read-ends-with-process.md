# DBF record: a process's /proc file read without taking its end as an answer (issue #797)

**State: the fixes are in the main line, merged from a branch of their own (`16d0f7df8`). The rule, for Python, shell and
Go, is ready on the branch `fix-797-proc-read`, which keeps every red commit named here. It stays unmerged, because
decisions that are the owner's are pending (below). Section 4: the practitioner "reports the blocked decision with the [Instance] count and what
it would cost to fix, and leaves the [Rule] unmerged rather than merged in a weakened form."**

## Specification followed

Defence Before Fix method specification 1.1.0, the cached copy the refresh script printed.

## Toolchain

The class can occur in Python, Go, shell and JavaScript, and was swept in all four. Three have a rule:

- **Python**, with the guide `python.md`: a judge over Python's own syntax tree (see "The Python part is judged on the
  syntax tree" below), run by the project's own gate `qa-walk-open.bash`, which already holds the rules on opening files.
- **Shell**, with `shell.md`: a judge on the syntax tree, run by the gate `qa-proc-read-shell.bash`.
- **Go**, with `go.md`: the analyzer `project_process_end`, one of the project's own rules, run by the Go gate.

`qa-changed.bash`, `qa-all.bash` and CI run all three gates. JavaScript has one reader, which is sound, and no rule.

- **Listing:** the gate names every rule it proved on each run; `scripts/qa-gates.tsv` lists the gates.
- **Resolving the identifier:** the message names the rule and its section, [QA.md](../QA.md#proc-read-ends-with-process).
- **One rule alone:** `scripts/qa-walk-open.bash PATH...` judges the named files.

## Defect and class

The original defect, in `.claude/hooks/handlers/session_start/tests/test_plan_drift.py`: the helper that waits for a
process looked whether its directory was there, then read a file in it, and failed when the process ended in between.

**Class:** a program that reads a file under `/proc/<pid>` without taking the process's end as an answer.

**Hazard:** the process ends at the wrong moment, and the program fails, where the true answer was "it has ended".

The end shows in two ways: the path is missing when the file is opened, or the read of the open file finds no process.

## Rule

`proc-read-ends-with-process`. For Python it is the judge `src-go/qa/sttrules/procread.py`; it follows a path built under
`/proc`, with a part that is not a literal, to a call that opens, lists or resolves it. It is satisfied where both errors are taken. Its message:

> this reads a file of a process that can end at any moment. Read it once, and take both the missing path and the ended
> process as the answer that it is gone: except (FileNotFoundError, ProcessLookupError).

**Left out as not carrying the hazard:** `/proc/self` and the reader's own number in the spellings the fixture holds,
because the process that ends is the reader itself (its threads are judged, since one can end alone); and files such as
`/proc/stat`, because they belong to no process. The search looked at both and found no instance.

**A look that reads nothing** (`os.stat` and its family) is judged for the missing path alone, the one end it can meet.

**The next wider rule, not built:** any file that another program can remove between a look and a read. There the true
answer is not always "gone", so it is another class.

**An error of another kind raised in the handler clears the read.** That does not show the hazard absent: a loop over all
processes that raises its own error when one of them ends still fails, where it should have gone on. The rule cannot tell
that from a program that cannot do without the process, so this exclusion is the owner's (referral 5). Every handler of
that kind in the swept files was read: one stands around a read of a process, in Plan 00201's checker, which cannot go on
without it and says that it ended.

What the rule does not see, and what it reports though it is sound, is listed under its section in QA.md. Each entry
there that the judge can be shown has a case in the fixture `.semgrep/proc-read.py`, marked as a known miss or a known
report.

## Proof

Each red run is a commit of its own, and `scripts/qa-walk-open.bash` exits 1 on it.

| Red commit  | What it holds                                                | What the gate says there                   |
| ----------- | ------------------------------------------------------------ | ------------------------------------------ |
| `7f10fd788` | the first rule, nothing fixed                                | six findings in three files, command below |
| `1367ac7e3` | the wider fixture, the rule as it was after a first review   | 13 cases missed, five sound cases reported |
| `f9ee2347d` | the fixture widened again, the rule as the second review saw | ten cases missed, ten sound cases reported |
| `104c18a66` | the fixture widened after the third review, the rule it saw  | 13 cases missed, seven sound ones reported |
| `41a60baa7` | the fixture widened after the fourth review, the rule it saw | four cases missed, 11 sound ones reported  |
| `993b0de70` | the looks added after the fifth review, the rule it saw      | ten cases missed                           |
| `3740c7685` | more held roots, and a test of a file ending in a handler    | one case missed; no verdict on that file   |

A last red commit, `bab0e7201`, holds four sound reads of the reader's own number held as text, all four reported by the
rule it saw. The commit after it, `ebdf50df4`, clears them, and the whole tree was judged again on it (below).

The next commit to the rule after each of the first four widened fixtures holds the rule that passes, and `d288cd629`
passes both of the last two. At `3740c7685` the missed case stops the gate's test before the
small file is reached; what the engine says of that file was seen by running the rule on it alone. Between `f9ee2347d` and `104c18a66`, a `try` with an
`else` and one with a `finally` were known reports, because the pattern that cleared them also hid a read inside the
`else` or the `finally`. The rule since then clears the body of the `try` alone, so those two pass and such a read is reported. One widening between the first two commits, for a handler that
raises the error again and for more names of the root, was committed with its fixture cases together; its red run was
seen but has no commit of its own. A test in the gate's command package runs the real engine over an unsound read and a
sound one.

**The rule's text was put in by a program,** in the rounds after the third and the fourth review. The round after the
fifth was edited by hand. The program takes the text before the rule's `- id:` line
from the rule file, and what follows that line from the draft. Each time it ran on a copy first, the edit guards were
asked about the copy (one file, none refused), it ran once on the real file, and the whole diff was read. This is it:

```python
HEAD = "  - id: proc-read-ends-with-process\n"
text = target.read_text(encoding="utf-8")
rule = new.read_text(encoding="utf-8")
if text.count(HEAD) != 1 or rule.count(HEAD) != 1:
    sys.exit("the rule must stand once in each file")
before, old = text.split(HEAD)
if "\n  - id:" in old:
    sys.exit("another rule follows the one to replace")
target.write_text(before + HEAD + rule.split(HEAD)[1], encoding="utf-8")
```

The Semgrep rule file held this rule only until the judge replaced it: its blobs were `53adbe224` before the first of the
two rounds, `d3cb8dc3e` after it and `a9a06046e` after the second, and the rule's present home is
`src-go/qa/sttrules/procread.py`.

**Green through the entry point,** on `ebdf50df4`, the last change to the Semgrep rule: `scripts/qa-walk-open.bash`, given no
file, proves all three rules of the file on the fixture and judges the whole tree: 459 passed, none failed. It gave the
same on `d288cd629`.

**Green through the entry point, for the judge,** on the final work commit `00ded28d6` (the record changes after it):
`scripts/qa-walk-open.bash` with no path proves the three rules and passes 460 files, none failed (the same on
`5949e3f3f` and `f967d31fe`); `go test ./cmd/qa-walk-open ./sttrules` is ok in both packages; and `scripts/qa-changed.bash --base origin/F44` fails only on the two gates referral 2 holds, `project_process_end` (three reads, one moved tree) and
`proc-read-shell` (five reads of finished plans), with every other gate green. The judge over every tracked Python
file outside `.semgrep/` gives no finding. The three runs were made by the author, one after another, under the team's
one-slot rule, and are repeated by the next reviewer who reproduces.

**The run on `d288cd629` was the first whole one of this rule.** The earlier rounds judged named files, and the sweep's 57, and left the
whole tree to CI, because the file's oldest rule passed the engine's time limit here (issue #771, since fixed). The
whole run showed what they could not: the rule as it stood gave no verdict on one file that has nothing to do with
`/proc`. The gate says so and exits 2, so it was never a wrong pass, but the rule could not have landed. The cause was
the engine's option that follows held values. The rule now follows a held root by patterns of its own.

## Independent search

[2026-12-25-proc-read-ends-with-process-search.md](2026-12-25-proc-read-ends-with-process-search.md). It found nine reads
in four files: the first rule's six, and three more in a program held in a string.

- **Text search** found every file the reading then went through. Reading alone could not have covered a tree of this
  size, so it could not have shown that no other file names `/proc`.
- **Reading** found which handlers were too narrow, the readers behind another name, and that one program is a string.
  Text cannot tell a sound handler from an unsound one.

Two limits of it. The rule was drafted before the search ended, though the searcher was not told of a rule and judged a
commit where nothing was fixed. And reading was done on the files the text search named, so it found no place that text
had not found first.

A second search, by another searcher on the same commit, answers the second limit. It started from the names of a
process's files and from every place that holds a process number, not from `/proc`. It found the same Python and Go files
and no other, and one shell read that the first reading had missed.

A find of the second that the first had missed calls for a third technique. A third searcher went by the syntax tree: every
call that reads a path, with the handlers around it. It found no further place in this repository's own code.

## Scope decision

Written with the first rule and corrected after each review; the first review is right that it was not committed before
the fixes. The class, unchanged: a program that reads a file under `/proc/<pid>` without taking the process's end as an
answer.

| Part of the class                                         | Detected | Shown by, or where it went                                     |
| --------------------------------------------------------- | -------- | -------------------------------------------------------------- |
| a path under `/proc` with a varying part, or a held root  | yes      | a fixture case for each way of building it that QA.md names    |
| the same, from `os.walk`, `dir_fd` or a held pattern      | no       | QA.md; owner, referral 1                                       |
| the same, joined from parts that do not name `/proc`      | partly   | `"/".join` of a list written out: yes; the rest, referral 1    |
| the same, under a root passed in                          | by name  | the fixture; a root whose name says nothing: owner, referral 1 |
| the same, handed back by a function or opened in another  | no       | a known miss; owner, referral 1                                |
| a read of it, a link or a listing under it                | yes      | the fixture's readers                                          |
| a read by a reader handed over as a value                 | no       | QA.md; owner, referral 1                                       |
| the missing path not taken                                | yes      | the fixture's case with no `try`                               |
| the ended process not taken                               | yes      | the fixture's cases that name one error                        |
| the same, opened in the `try` and read after it, or later | yes      | the fixture's handle, generator and `lambda` cases             |
| the same, raised again under an `if` that means the end   | no       | a known miss; owner, referral 1                                |
| a read by another program or by `shutil`                  | no       | QA.md; owner, referral 1                                       |
| the same in a program held in a string                    | no       | the three reads the search found; the gap below                |
| the same in shell                                         | yes      | `tests/fixtures/proc-read-shell`; its limits are in QA.md      |
| a look at the path that reads nothing                     | yes      | the fixture's looks; `exists()` and its like answer "no"       |
| the same in Go                                            | yes      | `testdata/processend`; its limits are in GoProjectRules.md     |

- **Caught:** the six reads in the test helper, the agent filter and the container watch.
- **In the class and missed:** the three in `helpers/agent_bus_lxc/derive.py`, and two in Plan 00201's checker,
  `m7_check.py`, which the searcher was not sure of. All five are fixed. The fix by hand does not settle the rule.
  Clause 3.1: "Fixing those [Instances] by hand does not discharge the widening". The first three are the gap below, the
  other two are in referral 1.
- **Outside the class, in Go:** the QA lock's walk up its own parents. The sentence for it: the question there is who
  holds the lock, never whether the parent runs, and an ended parent takes the link to its own parent with it, so no
  answer can be given and the lock says so. Taking "it has ended" as an answer could make the run wait for itself.
  Confirmed by reading every caller of that reader, and held by `TestAParentThatEndedStopsTheRunAndIsNotWaitedFor`.

The clauses these rest on. For each widening, clause 3.1: "If an independent search finds [Instances] the [Rule] missed,
the [Class] was drawn too narrowly and the [Rule] MUST be widened until it catches them." For what is left out as not
carrying the hazard, clause 3.3 Part B: "If the excluded code **does not carry the [Hazard]**, the exclusion is precision
and is required by clause 3.1's upper bound." For what stays narrower, section 4's bullet, quoted under referral 1.

## Sweep and count

- **Python:** the rule of `ebdf50df4` was run over the whole tree through the gate, above, with no finding. The rule of
  `60f31e354` was run, alone, over every tracked Python file it can match: the 50 that
  `git grep -l -i -E '/proc|proc_?(root|dir|path|fs)|\bproc\b' -- '*.py'` lists, less this rule's own fixture, and the
  eight commands without that ending. The engine scanned all 57 with no error. The one file with findings, seven, is
  another gate's fixture, `.semgrep/speech-to-text.py`, whose bad examples read a process's file on purpose. Before the
  fixes the first rule had six findings; the search added three, and reading its one unsure place added two. Eleven in
  all.
- **JavaScript:** one reader, which takes any failure as "not running".
- **Shell:** read by hand, then judged by the shell gate over the whole tree. A failed read there gives one status for
  both ends. One script of an active plan, `probe-pointer.bash` of Plan 00143, had a read that was not tested; it is
  fixed. Three scripts of finished plans have five. The reading had counted a sixth, line 121 of Plan 00157's
  `reap-stuck-triage.bash`. It is sound: that read is the last command of its function, and the function's one caller
  tests the status. The gate does not report it.
- **Go:** read by hand, tests included. The ssh commands, the media helper and the rclone client take any failure of the
  read as "gone" or "not a parent"; the QA lock is above. One moved tree has four places that take only the first end.
  The analyzer, run over both modules, reports three of the four and nothing else; the fourth is known from reading. (An earlier
  count said five: its fifth asks whether a launcher file exists, not about a process, and was taken in without a check.)
- **Vendored code** is outside the sweep's scope: it is another repository's, and is changed there. The third search
  read it too and found one place, which its file names.

| Language | Instances | Fixed | Remaining |
| -------- | --------- | ----- | --------- |
| Python   | 11        | 11    | 0         |
| Go       | 4         | 0     | 4         |
| Shell    | 6         | 1     | 5         |

The five in shell, none of which runs again:

- Plan 00157, `reap-stuck-triage.bash`, lines 118, 119 and 144.
- Plan 00111, `probe-mass-terminal-death.bash`, line 340, and `insulation-steps.bash`, line 177.

The four in Go are in code this repository no longer owns. Their files and lines are in the coordinator's private list of
four, which the owner reads, and are not repeated in this public file.

## Fixes

All eleven Python reads and the one in shell, each examined on its own. The usual fix is one read, with both errors as
the answer:

```python
try:
    text = (proc / str(pid) / "stat").read_text()
except (FileNotFoundError, ProcessLookupError):
    return None
```

The test helper lost its look beforehand and got such a handler. Plan 00201's checker cannot go on without the process,
so it says that the process ended. Nothing is suppressed, and no file or folder is excluded from the rule. The one kind of
handler it passes without being sure is referral 5.

## Decisions referred to the owner

The rule waits for all five.

1. "Leaving a [Rule] narrower than an independent search under clause 3.1 showed it should be, where the reason is that
   the wider check is harder to build without [False positives] rather than that the [Hazard] is absent from what it
   would add." The forms the table marks so. The judge follows a value inside one function, and a private function's parameter through its calls in the same file. A source
   that takes whatever a function handed the root gives back was measured. It finds both reads of Plan 00201's checker
   as they were, and it also reports the settings file whose path that function's result names (`m7_check.py`, line 537),
   which belongs to no process and must fail when it is missing. The
   others need a name that says nothing, or the time at which a line runs, to be known. Fixed: every read the searches
   found in these forms, two. Remaining: none. Cost of going further: an engine that follows a value between functions.
2. "Accepting a known [Instance] as unfixed for any reason." Four places in Go, in a tree that has moved to its own
   repository. The gate on moved trees refuses a change there, so they go when the tree is deleted (issue #783). The same
   bullet, for the five shell reads named above, which the shell gate reports. The project's
   [documentation strategy](../core/DocumentationStrategy.core.md) says of an archived file that "it is never
   retro-edited", and to fix them would be a small edit to each.
3. The Go part is built: the analyzer `project_process_end`, proved on its fixtures. Fixed: none. Remaining: the four of
   referral 2, of which it reports three. The fourth is a place that asks for the missing path alone of an error that came
   back from a read of a process's file through an interface (the process is signalled through one, and the read is behind
   it): the analyzer's known limit "an error returned ... through ... an interface" leaves it unread. Reason it was not
   widened: the four are in a tree that issue #783 deletes, so a wider analyzer would be built for code that is about to
   go, and a bespoke detector is the last resort of clause 3.2. Counted for the owner under the same bullet as referral 2:
   fixed 0, remaining 4 of 4, three reported and one named by its limit. Cost of widening: an analyzer that follows an
   error through an interface's implementations, for code that issue #783 deletes; cost of leaving it: that one place
   stays unreported until then. Route: referral 2, with the three reported ones. Until then it cannot be green, so it waits
   with the rest. Pending.
4. The shell part is built: `scripts/qa-proc-read-shell.bash`, a judge on the syntax tree. Over the whole tree it reports
   the five reads of finished plans and nothing else, and no exclusion was added. While referral 2 is open it cannot be
   green, so it waits with the rest. What to do with the five is that referral's question. Pending.
5. "Where the [Practitioner] is not confident that code they are about to exclude is free of the [Hazard], that exclusion
   is a [Suppression] and belongs to the [Owner], whatever it is called." The handler that raises an error of another kind.
   To report it would report Plan 00201's checker, which is right to stop. One place in the tree. The rule as built
   already counts such a handler as an answer, so the branch must not merge before the owner has answered; if the owner
   wants it reported, the judge changes in one place and the checker's read is then a finding to fix or to refer. Pending.

## The Python part is judged on the syntax tree

The fifth review (finding 1) said the five known reports were routed as a gap of the toolchain with no reason a detector of
our own was not practical. They are cases of scope and flow, which a syntax tree answers and semgrep's patterns did not.
So the Python half is now a judge of its own, and the semgrep rule is gone from `.semgrep/walk-open.yml`.

- **What it is.** `src-go/qa/sttrules/procread.py`, over the standard library's `ast`. It is embedded in the Go command
  `qa-walk-open` and run with `python3 -I`, as the project's `qa-python` gate already runs python3 from Go. For each read
  it takes the `try` blocks around it, innermost first, and an error is answered at the first level whose handler takes it
  without raising it again. The other way would be Go with a Python parser as a dependency; that adds a vendored module
  for one rule, and the language of a judge is a decision for the owner, so it is named here for them.
- **Red.** `6899c51ca` turns the fixture's known-report and known-miss marks into real marks and adds the cases for a
  private function given only literal names. Run through `scripts/qa-walk-open.bash` with the semgrep rule still in, the
  fixture fails on exactly those lines: missed 767 1326 1445 1465 1590, unexpected 1018 1309 1434 1476.
- **Green.** The same gate with the judge in place proves all three rules on every run (the judge against
  `.semgrep/proc-read.py`, moved out of `walk-open.py`, which keeps the cases of the other two rules) and passes 460 files
  with no finding, as the semgrep rule did. A fixture that marks a read the judge cannot report fails the run, never a
  clean tree; a file that is not Python is an error naming it.
- **What the five known reports are now.** Four of the five had a red line: the reader's own number held in an attribute,
  a tuple of errors held in a constant, an inner `try` that answers inside an outer one that raises for another file, and
  a kernel file's name handed in as a value. The fifth, one end raised again into an outer `try` that answers
  (`raised_again_into_an_answer`), was already marked `ok` before the red commit and the old gate read it right; the
  earlier lists named it in error. The first three are read correctly now. The kernel name is read correctly when the
  function is private and every call of it in the file gives a name whose first part is not a number or a glob that matches numbers (every call was already judged; what the earlier
  test did not refuse was a glob that matches numbers given by a later call, red at `d6b2bf2c3`); for any other function the name
  is unknown, and it stays a known report in the fixture and in QA.md.
- **The misses it clears:** a handle opened before the read, a read in a generator or a `lambda`, a path joined by
  `"/".join` of a list, and a thread of the reader joined to the root part by part (`its_own_thread_by_a_slash`). The case
  `sorted_by_a_lambda` was added with the judge, not in the red commit, so it has no red run against the old gate.
- **The judge's file set** is the files no rule of the language excludes, as for the other rules (`run.go`). The judge has
  no `paths.exclude` of its own, so a file excluded later for the other rules is also taken from the judge.
- **Found by the seventh read, red at `1b7612f5c`**, and fixed after it: a handler whose raise sits inside a `with` or a
  `try` (the handler was taken for an answer), a private function's name counted from its calls while a reference such as a
  thread's target may hand it a number, a call through a module read as a bound method, and a value too long to follow that
  was passed over without a word (now reported). The judge's three failure branches have tests with a planted script.
- **Found by the second read, red at `80843c5a9`:** a name that holds more than one value was taken as unknown, so a path
  built up in steps or chosen by a branch was passed over; it is now judged by any value that is a process's path, which
  reports a name that holds one in one place and another path elsewhere (a widening, listed in QA.md). A handler whose
  raise is the body of a `while True` with no `break` was taken to fall through.
- **Still not seen**, each with a case marked as such: a root under an unrelated name, the condition of a raise, and a
  path handed back by a function.

## Permanence

Once merged, each part blocks. `qa-walk-open.bash` (Python) and `qa-proc-read-shell.bash` (shell, the gate
`proc-read-shell`) are in `scripts/qa-gates.tsv`, so the full run and CI run them, and `qa-changed.bash` runs them for a
change they judge. `project_process_end` is one of the project's rules, which the Go gate runs over both modules. CI's
configuration was read and not changed.

## Toolchain and detector gaps

Semgrep cannot read a program held in a string (clause 3.2). A detector of our own could try each string as Python, but
it would not find these reads: the one such program opens its files relative to a directory it holds open, so no path
under `/proc` stands at the read. Its test runs it with each error at each read.

Semgrep could not tell five forms of sound code from unsound reads of the same shape (see "The Python part is judged on
the syntax tree"); the judge on the syntax tree can, and replaced the semgrep rule.

On a loaded machine the engine can pass its time limit on a file. The gate then gives no verdict and says so. Issue #771
made the slowest rules quick.

## Bringing the branch level with the protected line

The merge of the protected line's tip into this branch had conflicts where each side had added one gate to the same
text. 59 recorded-scenario files (`src-go/qa/changed/testdata/deviations.json` and the JSON files under
`testdata/deviation/`) and `CLAUDE/QA.md` were resolved by throwaway programs that were read before their results were
kept; the programs are not committed. The JSON program took only additions from each side, the protected line's first,
and refused a file otherwise; it refused none. The other conflicted files were resolved by hand.

## The original defect

The test helper now reads once and takes both errors as "ended". Its test gives it each of them.

## Conformance review

[2026-12-25-proc-read-ends-with-process-review.md](2026-12-25-proc-read-ends-with-process-review.md). None of the five
conformance reviews so far conformed (the reads after the sixth are listed under the commit table at the end). What resolved each finding of the first:

| Finding | Resolved by                                                                                           |
| ------- | ----------------------------------------------------------------------------------------------------- |
| 1, 2    | the wider rule, red at `1367ac7e3` and again at `f9ee2347d`; the rest is in QA.md and the scope table |
| 3, 4    | both counts corrected; the active plan's read fixed, the others referred                              |
| 5       | the Go and shell parts referred as undefended                                                         |
| 6       | the sweep and the green run above                                                                     |
| 7       | the QA lock's sentence and its test; the plan checker fixed; the order of the scope decision stated   |
| 8, 9    | stated above, with what each technique could not have found, and why a detector would stay silent     |
| 10      | the message, the commands and a fix added; the shared commit stated under Proof                       |

And of the second:

| Finding | Resolved by                                                                                               |
| ------- | --------------------------------------------------------------------------------------------------------- |
| 1       | referral 1, with what the wider source was measured to report                                             |
| 2, 3    | the wider rule, red at `f9ee2347d`; an error of another kind raised in its place counts as an answer      |
| 4       | the kernel's own trees and the other names of `OSError` cleared; the rest are known reports in QA.md      |
| 5       | the scope table, each miss with its route, and the clauses quoted                                         |
| 6       | the active plan's read fixed; the finished plans' reads referred, as the project leaves those files alone |
| 7       | the Go part stated as pending                                                                             |
| 8       | the shell places and the original one named; the Go places given to the owner directly                    |
| 9       | the green run and the sweep's file list, above                                                            |

And of the third:

| Finding | Resolved by                                                                                                                             |
| ------- | --------------------------------------------------------------------------------------------------------------------------------------- |
| 1, 6    | the wider rule, red at `104c18a66`                                                                                                      |
| 2       | the sentence under Rule, and the handlers read to confirm it                                                                            |
| 3       | the reader's own number cleared in every form but `/`; `else`, `finally` and nested `try` cleared; the four reports left are under Rule |
| 4       | the second search                                                                                                                       |
| 5       | referrals 3 and 4, with what a shell rule would take and find; the plan checker's reads are referral 1                                  |
| 7       | the scope table                                                                                                                         |
| 8       | the tracker named; the rule on archived files quoted under referral 2                                                                   |
| 9       | issue #771 cited; the whole-tree run is CI's, and the branch waits for it                                                               |

And of the fourth:

| Finding | Resolved by                                                                                           |
| ------- | ----------------------------------------------------------------------------------------------------- |
| 1       | the rule, red at `41a60baa7`; the two forms still reported though sound are named, and are referral 1 |
| 2       | referral 5; the sentence it did not accept is gone                                                    |
| 3       | what is left out, and the count of known reports, corrected here and in QA.md                         |
| 4       | a third search, by the syntax tree                                                                    |
| 5       | the State above: the fixes land on a branch of their own, and the rule waits                          |
| 6       | referral 4 now says that a shell rule is ours to build, and what it waits for                         |
| 7       | the generator, a known miss with its case; the pattern held in a name was in QA.md                    |

Two readers of the same commit found one more: a handler that raises at its end after an `if` that raises was cleared.
It is reported since `60f31e354`.

And of the fifth:

| Finding | Resolved by                                                                                               |
| ------- | --------------------------------------------------------------------------------------------------------- |
| 1       | the five known reports are recorded as a gap of the toolchain, no longer as the owner's to accept         |
| 2       | the shell gate and the Go analyzer, both built and proved on fixtures; referrals 3 and 4 say what waits   |
| 3       | the looks are judged, red at `993b0de70`; in Go one that asks for the missing path asked for its only end |
| 4       | the vendored read, under the sweep                                                                        |
| 5       | the whole run on `d288cd629`; the State names the branch that keeps the red commits; the time limit       |
| 6       | fixed, remaining and cost in referrals 1 and 3; the sentence on exclusions says what referral 5 is        |
| 7       | cannot be repaired; stated under Proof and under the search                                               |

The command that gives the first red: check out `7f10fd788` and run `./scripts/qa-walk-open.bash` with no path, over the
whole tree. It proves the three rules, reports six findings in three files (one plan-drift test, `helpers/containerwatch/core.py`
four times, `helpers/ssh_agent_filter/ssh_agent_filter.py` once), passes 456 files, fails 3, and exits 1. An earlier
version of this table gave a list of 46 files that cannot be rebuilt from git; the whole-tree run needs none.

Three runs, each from a detached checkout of its own with nothing edited, made by the branch's earlier author and, for the
first two, by its present one, with the same output. They are the authors' runs: no reviewer who wrote none of the branch
has made them, because no other seat has the engine, so clause 7's reproduction by an independent reader stays open and
is for the owner to accept or to ask for. It is not one of the decisions of section 4, so it is not numbered
as a referral; it is reported here, with what was and was not reproduced.

| Run | At          | Command                                                                                     | Output                                                                                          |
| --- | ----------- | ------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------- |
| 1   | `6899c51ca` | `./scripts/qa-walk-open.bash .semgrep/walk-open.py`                                         | the fixture failed: five lines missed, four reported though sound; exit 1                       |
| 2   | `00ded28d6` | `./scripts/qa-walk-open.bash` (no path)                                                     | the three rules proved; passed 460, failed 0; exit 0                                            |
| 3   | `7f10fd788` | `./scripts/qa-walk-open.bash .claude/hooks/handlers/session_start/tests/test_plan_drift.py` | the read at line 60 of that test reported; passed 0, failed 1; exit 1 (the originating symptom) |

The reads since the sixth review, each a static reading of the commits named, none a reproduction:

| Read                            | Commits read      | Verdict and what followed                                                                                          |
| ------------------------------- | ----------------- | ------------------------------------------------------------------------------------------------------------------ |
| first read of the answers       | up to `518864e26` | nothing lost in the split; ten items, answered by `65bf6eb91` and `5949e3f3f`                                      |
| second read                     | `5949e3f3f`       | conforms; five items, answered by red `80843c5a9` and `f967d31fe`                                                  |
| third read, of the whole branch | `f967d31fe`       | yes for the Python judge and its driver; one item (a later caller's glob unseen), red `d6b2bf2c3`, fix `00ded28d6` |

And of the sixth review, whose findings are in the review file:

| Finding                                            | Answered by                                                                                                                                                   |
| -------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1. the judge's language is not named as a decision | the record says Python's `ast` run from Go was chosen, and Go with a parser dependency is the other; the owner's call                                         |
| 2. two Go places not reported, no reason, no limit | the two were read again: one is no place at all (a launcher file lookup), the other falls under the limit through an interface; referral 3 counts four places |
| 3. referral 5 says an exclusion was added          | referral 5 now says what the rule counts as an answer, and that the branch must not merge before the owner answers                                            |
| 4. the review line names no review                 | the review line names the reads, and the review file holds all seven                                                                                          |
| 5. the first-red command and the 46 files          | the command, run over the whole tree at `7f10fd788`, is under the table of the first red; no list of files is needed                                          |

The seventh review, of `00ded28d6` and this record's tip before it, is in the review file with its verdict: the work shows
no defect by reading, and the review does not yet conform, because clause 7 rests a verdict on reproduction. It
reproduced the judge's red-then-green history case for case. What answers its findings:

| Finding                                         | Answered by                                                                                                     |
| ----------------------------------------------- | --------------------------------------------------------------------------------------------------------------- |
| 1. which limit the two Go places fall under     | answered: one of the two is not a place (a file lookup), the other is named by its limit; counted in referral 3 |
| 2. the sixth review is not in the review file   | the review file, "Sixth review"                                                                                 |
| 3. the runs of the final judge are only in chat | "Green through the entry point, for the judge", above; the stale blob line corrected                            |
| 4. wrong history for the later caller's glob    | this record's sentence and the fixture's comment, corrected                                                     |
| 5. the closing paragraph                        | this paragraph                                                                                                  |

The red against the old Semgrep gate at `6899c51ca` and the originating symptom are shown under the table of the first red.
What remains is not the author's work: the runs of the entry point and of the symptom repeated by a reviewer who has
the engine (clause 7), and the owner's answers to referrals 2 and 5.
