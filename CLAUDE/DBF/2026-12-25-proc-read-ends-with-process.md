# DBF record: a process's /proc file read without taking its end as an answer (issue #797)

**State: the fixes land on a branch of their own. The rule is ready and stays unmerged, because decisions that are the
owner's are pending (below). Section 4: the practitioner "reports the blocked decision with the [Instance] count and what
it would cost to fix, and leaves the [Rule] unmerged rather than merged in a weakened form."**

## Specification followed

Defence Before Fix method specification 1.1.0, the cached copy the refresh script printed.

## Toolchain

The class can occur in Python, Go, shell and JavaScript, and was swept in all four. The rule covers Python, with the
guide `python.md`. Its host is semgrep through the project's own gate, `qa-walk-open.bash`, which already holds the rules
on opening files. `qa-changed.bash`, `qa-all.bash` and CI run that gate.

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

`proc-read-ends-with-process` in `.semgrep/walk-open.yml`. It follows a path built under `/proc`, with a part that is
not a literal, to a call that opens, lists or resolves it. It is satisfied where both errors are taken. Its message:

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
there that the engine can be shown has a case in the fixture, marked as a known miss or a known report. Five forms are
known to be such reports, and there may be others: a tuple of errors held in a constant, a kernel file's name handed in
as a value, the reader's own number held in an attribute, one end raised again into an outer `try` that answers, and an
inner `try` that answers inside an outer one that raises for another file. The sweep found none of them in the tree. To
clear the first two would clear unsound reads that look the same. QA.md says how to write each so that it passes. Clause
3.1 allows no such report, so whether the rule may land with them is part of referral 1.

## Proof

Each red run is a commit of its own, and `scripts/qa-walk-open.bash` exits 1 on it.

| Red commit  | What it holds                                                | What the gate says there                   |
| ----------- | ------------------------------------------------------------ | ------------------------------------------ |
| `7f10fd788` | the first rule, nothing fixed                                | six findings in three files                |
| `1367ac7e3` | the wider fixture, the rule as it was after a first review   | 13 cases missed, five sound cases reported |
| `f9ee2347d` | the fixture widened again, the rule as the second review saw | ten cases missed, ten sound cases reported |
| `104c18a66` | the fixture widened after the third review, the rule it saw  | 13 cases missed, seven sound ones reported |
| `41a60baa7` | the fixture widened after the fourth review, the rule it saw | four cases missed, 11 sound ones reported  |

The commit after each of the last four holds the rule that passes. Between `f9ee2347d` and `104c18a66`, a `try` with an
`else` and one with a `finally` were known reports, because the pattern that cleared them also hid a read inside the
`else` or the `finally`. The rule since then clears the body of the `try` alone, so those two pass and such a read is reported. One widening between the first two commits, for a handler that
raises the error again and for more names of the root, was committed with its fixture cases together; its red run was
seen but has no commit of its own. A test in the gate's command package runs the real engine over an unsound read and a
sound one.

**The rule's text was put in by a program,** in the last two rounds. It takes the text before the rule's `- id:` line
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

The rule file is blob `53adbe224` before the first of the two rounds, `d3cb8dc3e` after it and `a9a06046e` after the
second.

**Green through the entry point,** on `60f31e354`: `scripts/qa-walk-open.bash` proves all three rules
of the file on the fixture, and passes three of the fixed files given by name. The run over the whole tree is CI's, on
the landing merge, and the branch does not land without it. In the checkout where this was written that run gives no verdict:
the engine passes its time limit on a few files, different ones each time, with the file's oldest rule (issue #771).
Measured on three of them, this rule takes under half a second of the time and that one the rest.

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
| the same, joined from parts that do not name `/proc`      | no       | a known miss; owner, referral 1                                |
| the same, under a root passed in                          | by name  | the fixture; a root whose name says nothing: owner, referral 1 |
| the same, handed back by a function or opened in another  | no       | a known miss; owner, referral 1                                |
| a read of it, a link or a listing under it                | yes      | the fixture's readers                                          |
| a read by a reader handed over as a value                 | no       | QA.md; owner, referral 1                                       |
| the missing path not taken                                | yes      | the fixture's case with no `try`                               |
| the ended process not taken                               | yes      | the fixture's cases that name one error                        |
| the same, opened in the `try` and read after it, or later | no       | known misses; owner, referral 1                                |
| the same, raised again under an `if` that means the end   | no       | a known miss; owner, referral 1                                |
| a read by another program or by `shutil`                  | no       | QA.md; owner, referral 1                                       |
| the same in a program held in a string                    | no       | the three reads the search found; the gap below                |
| the same in shell                                         | yes      | `tests/fixtures/proc-read-shell`; its limits are in QA.md      |
| the same in Go                                            | no       | read by hand, below; owner, referral 3                         |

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

- **Python:** the final rule was run, alone, over every tracked Python file it can match: the 50 that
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
  read as "gone" or "not a parent"; the QA lock is above. One moved tree has five places that take only the first end.

| Language | Instances | Fixed | Remaining |
| -------- | --------- | ----- | --------- |
| Python   | 11        | 11    | 0         |
| Go       | 5         | 0     | 5         |
| Shell    | 6         | 1     | 5         |

The five in shell, none of which runs again:

- Plan 00157, `reap-stuck-triage.bash`, lines 118, 119 and 144.
- Plan 00111, `probe-mass-terminal-death.bash`, line 340, and `insulation-steps.bash`, line 177.

The five in Go are in code this repository no longer owns. Their files and lines are in the team's private tracker, which
the coordinator keeps and the owner reads, and are not repeated in this public file.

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
so it says that the process ended. No suppression, and no exclusion was added to the rule.

## Decisions referred to the owner

The rule waits for all five.

1. "Leaving a [Rule] narrower than an independent search under clause 3.1 showed it should be, where the reason is that
   the wider check is harder to build without [False positives] rather than that the [Hazard] is absent from what it
   would add." The forms the table marks so. The engine follows a value inside one function only. A source
   that takes whatever a function handed the root gives back was measured. It finds both reads of Plan 00201's checker
   as they were, and it also reports the settings file whose path that function's result names (`m7_check.py`, line 537),
   which belongs to no process and must fail when it is missing. The
   others need a name that says nothing, or the time at which a line runs, to be known. With it goes the question whether
   the rule may land with the five known reports of sound code.
2. "Accepting a known [Instance] as unfixed for any reason." Five places in Go, in a tree that has moved to its own
   repository. The gate on moved trees refuses a change there, so they go when the tree is deleted (issue #783). The same
   bullet, for the five shell reads named above, which the shell gate reports. The project's
   [documentation strategy](../core/DocumentationStrategy.core.md) says of an archived file that "it is never
   retro-edited", and to fix them would be a small edit to each.
3. "Deciding that a [Class] will not be defended at all, where a [Rule] for it is achievable." The Go part. An analyzer
   with its fixtures would do it, and could block only once the moved tree is gone. Pending.
4. The shell part is built: `scripts/qa-proc-read-shell.bash`, a judge on the syntax tree. Over the whole tree it reports
   the five reads of finished plans and nothing else, and no exclusion was added. While referral 2 is open it cannot be
   green, so it waits with the rest. What to do with the five is that referral's question. Pending.
5. "Where the [Practitioner] is not confident that code they are about to exclude is free of the [Hazard], that exclusion
   is a [Suppression] and belongs to the [Owner], whatever it is called." The handler that raises an error of another kind.
   To report it would report Plan 00201's checker, which is right to stop. One place in the tree. Pending.

## Permanence

The gate is one of `scripts/qa-gates.tsv`, so the full run and CI run it, and `qa-changed.bash` runs it on each changed
Python file. CI's configuration was read and not changed.

## Toolchain and detector gaps

Semgrep cannot read a program held in a string (clause 3.2). A detector of our own could try each string as Python, but
it would not find these reads: the one such program opens its files relative to a directory it holds open, so no path
under `/proc` stands at the read. Its test runs it with each error at each read.

## The original defect

The test helper now reads once and takes both errors as "ended". Its test gives it each of them.

## Conformance review

[2026-12-25-proc-read-ends-with-process-review.md](2026-12-25-proc-read-ends-with-process-review.md). None of the four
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

A review of the final commit is pending.
