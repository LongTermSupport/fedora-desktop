# DBF record: a process's /proc file read without taking its end as an answer (issue #797)

**State: fixed in Python, with a blocking rule. The class's Go and shell parts have no rule; both are referred to the
owner (below).**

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

The original defect: a test helper looked whether a process's directory was there, then read a file in it, and failed
when the process ended in between.

**Class:** a program that reads a file under `/proc/<pid>` without taking the process's end as an answer.

**Hazard:** the process ends at the wrong moment, and the program fails, where the true answer was "it has ended".

The end shows in two ways: the path is missing when the file is opened, or the read of the open file finds no process.

## Rule

`proc-read-ends-with-process` in `.semgrep/walk-open.yml`. It follows a path built under `/proc`, with a part that is
not a literal, to a call that opens, lists or resolves it. It is satisfied where both errors are taken. Its message:

> this reads a file of a process that can end at any moment. Read it once, and take both the missing path and the ended
> process as the answer that it is gone: except (FileNotFoundError, ProcessLookupError).

**Left out as not carrying the hazard:** `/proc/self`, because the process that ends is the reader itself; and files such
as `/proc/stat`, because they belong to no process. The search looked at both and found no instance.

**The next wider rule, not built:** any file that another program can remove between a look and a read. There the true
answer is not always "gone", so it is another class.

What the rule does not see, and what it reports though it is sound, is listed under its section in QA.md.

## Proof

Each red run is a commit of its own, and `scripts/qa-walk-open.bash` exits 1 on it.

| Red commit  | What it holds                                              | What the gate says there                   |
| ----------- | ---------------------------------------------------------- | ------------------------------------------ |
| `7f10fd788` | the first rule, nothing fixed                              | six findings in three files                |
| `1367ac7e3` | the wider fixture, the rule as it was after a first review | 13 cases missed, five sound cases reported |

The rule of the commit after the second passes the same fixture. One widening between the two, for a handler that raises
the error again and for more names of the root, was committed with its fixture cases together; its red run was seen but
has no commit of its own. A test in the gate's command package runs the real engine over an unsound read and a sound one.

## Independent search

[2026-12-25-proc-read-ends-with-process-search.md](2026-12-25-proc-read-ends-with-process-search.md). It found nine reads
in four files: the rule's six, and three more in a program held in a string.

Two limits of it. The rule was drafted before the search ended, though the searcher was not told of a rule and judged a
commit where nothing was fixed. And reading was done on the files the text search named, so it found which handlers were
too narrow, but no place that text had not found first.

## Scope decision

Written with the first rule and corrected after the review; the review is right that it was not committed before the
fixes.

| Part of the class                            | Detected | Shown by                                                    |
| -------------------------------------------- | -------- | ----------------------------------------------------------- |
| a path under `/proc` with a varying part     | yes      | a fixture case for each way of building it                  |
| the same, under a root passed in             | by name  | the fixture; a root whose name says nothing is a known miss |
| a read of it, a link or a listing under it   | yes      | the fixture's readers                                       |
| the missing path not taken                   | yes      | the fixture's case with no `try`                            |
| the ended process not taken                  | yes      | the fixture's cases that name one error                     |
| the same, opened in the `try`, read after it | no       | a known miss in the fixture                                 |
| the same in a program held in a string       | no       | the three reads the search found                            |
| the same in Go, and in shell                 | no       | read by hand, below                                         |

- **Caught:** the six reads in the test helper, the agent filter and the container watch.
- **In the class and missed:** the three in `helpers/agent_bus_lxc/derive.py`, and two in Plan 00201's checker, which
  the searcher was not sure of. All five are fixed.
- **Outside the class, in Go:** the QA lock's walk up its own parents. The sentence for it: the question there is who
  holds the lock, never whether the parent runs, and an ended parent takes the link to its own parent with it, so no
  answer can be given and the lock says so. Taking "it has ended" as an answer could make the run wait for itself.
  Confirmed by reading every caller of that reader, and held by `TestAParentThatEndedStopsTheRunAndIsNotWaitedFor`.

## Sweep and count

- **Python:** the rule as it now stands was run over every tracked Python file it can match: the 46 `.py` files that name
  `/proc` or one of the root's names, and the nine commands without that ending. It finds nothing. The fixture, scanned
  the same way as a control, gives its 25 findings. Before the fixes the first rule had six findings; the search added
  three, and reading its one unsure place added two. Eleven in all.
- **JavaScript:** one reader, which takes any failure as "not running".
- **Shell:** read by hand. A failed read there gives one status for both ends. In every script in use the read is
  tested. Two one-off scripts of finished plans have five reads that are not.
- **Go:** read by hand, tests included. The ssh commands, the media helper and the rclone client take any failure of the
  read as "gone" or "not a parent"; the QA lock is above. One moved tree has five places that take only the first end.

| Language | Instances | Fixed | Remaining |
| -------- | --------- | ----- | --------- |
| Python   | 11        | 11    | 0         |
| Go       | 5         | 0     | 5         |
| Shell    | 5         | 0     | 5         |

## Fixes

All eleven Python reads, each examined on its own. The usual fix is one read, with both errors as the answer:

```python
try:
    text = (proc / str(pid) / "stat").read_text()
except (FileNotFoundError, ProcessLookupError):
    return None
```

The test helper lost its look beforehand and got such a handler. Plan 00201's checker cannot go on without the process,
so it says that the process ended. No suppression, and no exclusion was added to the rule.

## Decisions referred to the owner

- "Accepting a known [Instance] as unfixed for any reason." Five places in Go, in a tree that has moved to its own
  repository. The gate on moved trees refuses a change there, so they go when the tree is deleted (issue #783).
- The same bullet, for the five reads in the scripts of two finished plans. The scripts were run once and are kept as
  the record of what was run. To fix them is a small edit to each.
- "Deciding that a [Class] will not be defended at all, where a [Rule] for it is achievable." The Go part. An analyzer
  with its fixtures would do it, and could block only once the moved tree is gone. The default taken until the owner
  answers: it is not built now, and is built with the first Go place found outside that tree.
- "Leaving a [Rule] narrower than an independent search under clause 3.1 showed it should be, where the reason is that
  the wider check is harder to build without [False positives] rather than that the [Hazard] is absent from what it
  would add." The shell part. Whether a failed read in shell is taken depends on where the command stands (an `if`, an
  `||`, a substitution inside another command) and on `set -e`, so a rule would report sound reads.

The Python rule merges at its full width.

## Permanence

The gate is one of `scripts/qa-gates.tsv`, so the full run and CI run it, and `qa-changed.bash` runs it on each changed
Python file. CI's configuration was read and not changed.

## Toolchain and detector gaps

Semgrep cannot read a program held in a string (clause 3.2). A detector of our own is not practical either: it would
have to tell which strings are programs, and nothing in the string says so. The one such program with these reads has a
test that runs it with each error at each read.

## The original defect

The test helper now reads once and takes both errors as "ended". Its test gives it each of them.

## Conformance review

[2026-12-25-proc-read-ends-with-process-review.md](2026-12-25-proc-read-ends-with-process-review.md). The first review
did not conform. What resolved each of its findings:

| Finding | Resolved by                                                                                         |
| ------- | --------------------------------------------------------------------------------------------------- |
| 1, 2    | the wider rule, red at `1367ac7e3`; what is still not seen is in QA.md and in the scope table       |
| 3, 4    | both counts corrected and referred                                                                  |
| 5       | the Go and shell parts referred as undefended                                                       |
| 6       | the sweep above, over every Python file the rule can match                                          |
| 7       | the QA lock's sentence and its test; the plan checker fixed; the order of the scope decision stated |
| 8, 9    | stated above                                                                                        |
| 10      | the message, the commands and a fix added; the shared commit stated under Proof                     |

A second review, of the final commit, is pending.
