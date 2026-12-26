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
- **What the five known reports are now.** The reader's own number held in an attribute, a tuple of errors held in a
  constant, one end raised again into an outer `try` that answers, and an inner `try` that answers inside an outer one that
  raises for another file are read correctly. A kernel file's name handed in as a value is read correctly when the
  function is private and every call of it in the file gives a name that is not a number; for any other function the name
  is unknown, and it stays a known report in the fixture and in QA.md. The misses it clears: a handle opened before the
  read, a read in a generator or a `lambda`, a path joined by `"/".join` of a list.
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

Semgrep could not tell five forms of sound code from unsound reads of the same shape (see the next section); the judge
on the syntax tree can, and replaced the semgrep rule.

On a loaded machine the engine can pass its time limit on a file. The gate then gives no verdict and says so. Issue #771
made the slowest rules quick.

## The original defect

The test helper now reads once and takes both errors as "ended". Its test gives it each of them.

## Conformance review

[2026-12-25-proc-read-ends-with-process-review.md](2026-12-25-proc-read-ends-with-process-review.md). None of the five
so far conformed. What resolved each finding of the first:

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

A review of the final commit is pending.
