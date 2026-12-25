# DBF record: a process's /proc file read without taking its end as an answer (issue #797)

**State: fixed in Python, with a blocking rule. One part is referred to the owner (below).**

## Specification followed

Defence Before Fix method specification 1.1.0, the cached copy the refresh script printed.

## Toolchain

Python, with the guide `python.md`. The rule host is semgrep through the project's own gate, `qa-walk-open.bash`, which
already holds the rules on opening files. `qa-changed.bash`, `qa-all.bash` and CI run that gate. The rule is listed in
[QA.md](../QA.md#proc-read-ends-with-process), which is also where its message points.

## Defect and class

The original defect: a test helper looked whether a process's directory was there, then read a file in it, and failed
when the process ended in between.

**Class:** a program that reads a file under `/proc/<pid>` without taking the process's end as an answer.

**Hazard:** the process ends at the wrong moment, and the program fails, where the true answer was "it has ended".

The end shows in two ways: the path is missing when the file is opened, or the read of the open file finds no process.

## Rule

`proc-read-ends-with-process` in `.semgrep/walk-open.yml`. It follows a path built under `/proc`, with a part that is
not a literal, to a call that opens it, and is satisfied by one `except` that names both errors, or `OSError`.

**Left out as not carrying the hazard:** `/proc/self`, because the process that ends is the reader itself; and files such
as `/proc/stat`, because they belong to no process. The search looked at both and found no instance.

**The next wider rule, not built:** the same over Go. See the referral.

What it does not see is listed under its section in QA.md, with what it reports though it is sound.

**Widened after a first review:** a handler that ends by raising the same error again no longer counts as an answer; the
pair caught under a name (`as exc`) does; and the names a `/proc` root goes by are more than `proc_root`. The fixture
held the new cases first and failed on five lines. A search of the tree finds three roots held under a name, each now
followed by the rule, and one more in the program held in a string.

## Proof

The commit "walk-open gate: a process's /proc file is read with its end as an answer" holds the rule alone. On that
commit `scripts/qa-walk-open.bash` exits 1 with six findings in three files. The rule's fixture,
`.semgrep/walk-open.py`, had six cases that must be reported and five that must not, and is checked on every run; it now
has eleven of the first and nine of the second. A test
in the gate's command package runs the real engine over one unsound read and one sound one.

## Independent search

[2026-12-25-proc-read-ends-with-process-search.md](2026-12-25-proc-read-ends-with-process-search.md). It found nine reads
in four files: the rule's six, and three more in a program held in a string.

The rule was drafted before the search ended. The searcher was not told of a rule, and nothing was fixed in the files it
judged on the commit it read.

## Scope decision

| Part of the class                        | Detected | Shown by                                            |
| ---------------------------------------- | -------- | --------------------------------------------------- |
| a path under `/proc` with a varying part | yes      | the fixture's cases, one per way of building it     |
| a read of it                             | yes      | the fixture's `open`, `read_text` and named readers |
| the missing path not taken               | yes      | the fixture's case with no `try`                    |
| the ended process not taken              | yes      | the fixture's case that names one error             |
| the same in a program held in a string   | no       | the three reads the search found                    |
| the same in Go                           | no       | read by hand, below                                 |

- **Caught:** the six reads in the test helper, the agent filter and the container watch.
- **In the class and missed:** the three in `derive.py`. Semgrep reads a string as one value and has no way to parse the
  program in it, so this is a gap of the detector (clause 3.2). The three reads are fixed, and a test runs that program
  with each error at each read.
- **Outside the class:** the plan checker the searcher was not sure of. A process that has ended there is a failed check,
  and the script says so, so the end is taken as an answer. The search file gives the handler of each place it judged
  sound.
- **Outside the class, in Go:** the QA lock's walk up its own parents. A parent that ended leaves it unable to say who
  holds the lock. It says exactly that and stops, on purpose: a guess could make it wait for itself.

## Sweep and count

- **Python:** six findings by the rule, three by the search, nine in all. The rule's whole run over every file git would
  publish is the gate's, in CI.
- **Shell:** read by hand. A read of a process's file there fails with one status, which covers both ends, and each place
  tests it.
- **JavaScript:** one reader, which takes any failure as "not running".
- **Go:** read by hand, tests included. The ssh commands, the media helper and the rclone client take any failure of the
  read as "gone" or "not a parent"; the QA lock is above. One moved tree has two places that take only the first end.

## Fixes

All nine Python reads, each examined on its own. Eight had a handler that named one error and now name both. The test
helper lost its look beforehand and got a handler. No suppression, and no exclusion was added to the rule.

## Decisions referred to the owner

- "Accepting a known [Instance] as unfixed for any reason." Two places in Go, in a tree that has moved to its own
  repository. The gate on moved trees refuses a change there, so they go when the tree is deleted (issue #783). Fixed: 9.
  Remaining: 2.
- "Leaving unbuilt the next wider [Rule] that clause 3.1 required the [Practitioner] to name, where it was rejected
  because no [Instance] of it exists today rather than because the [Hazard] cannot arise there." The Go rule. Outside the
  moved tree there is no instance today. To build it is one analyzer with its fixtures; it could block once that tree is
  gone.

The Python rule merges at its full width.

## Permanence

The gate is one of `scripts/qa-gates.tsv`, so the full run and CI run it, and `qa-changed.bash` runs it on each changed
Python file. CI's configuration was read and not changed.

## Toolchain and detector gaps

Semgrep cannot read a program held in a string.

## The original defect

The test helper now reads once and takes both errors as "ended". Its test gives it each of them.

## Conformance review

Pending.
