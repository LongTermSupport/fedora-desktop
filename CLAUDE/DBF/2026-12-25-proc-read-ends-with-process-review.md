# Conformance review: a process's /proc file read without taking its end as an answer (issue #797)

The record is [2026-12-25-proc-read-ends-with-process.md](2026-12-25-proc-read-ends-with-process.md), which says what
resolved each finding.

## First review, of commit 1ed04ed7a

**Verdict: does not conform.** Red and green reproduce, but the rule, the sweep and the referrals have gaps. The
reviewer's findings, shortened:

01. Work (3.1, 3.3). The rule is narrower than the class. It is silent on other ways to build the path, on a root named
    `proc`, on entries of a listing of `/proc`, on a link and a listing under a process, on `raise exc`, and on a file
    opened inside the `try` and read outside it.
02. Work (3.1, upper bound). It reports sound code: `contextlib.suppress` of both errors, two separate handlers, and
    `except Exception`.
03. Work (3.4, 4). The count of Go places in the moved tree is low.
04. Work (3.4, 4). A script of a finished plan has such a read in shell. It is neither fixed nor referred.
05. Work (3.1, 4). Go is part of the class, not a next wider rule. Build the analyzer or refer that part as undefended.
06. Work (3.4, 3.5). No whole-tree count is recorded, and no green run.
07. Record (3.1, 3.3 Part B). The scope decision was committed after the fixes. The QA lock and the plan checker lack a
    Part B sentence and a search that confirms it.
08. Record (3.1). The rule was drafted before the search ended, and the table shows no instance found by reading alone.
09. Record (3.2). The gap for a program held in a string gives no reason why a bespoke detector is not practical.
10. Record (template). The message, the listing and resolving commands, and a fix are not shown. The widening's red proof
    shares a commit with the rule's change.

**Reproduced:** red at 7f10fd788 over the five named files, six findings in three files; green at 1ed04ed7a over the
same files, all three rules proved; 171 tests of the three changed helper test files passed.

**Not verified by the reviewer:** the plan-drift test, whose package its checkout lacked; that the tests fail without
the fixes; the fixture's red run before the widening; issue #783; the gate over the whole tree.

## Second review, of commit 6f2490c95

**Verdict: does not conform.** Red and green reproduce, but the wider rule misses fixed instances and still reports sound
code. The reviewer's findings, shortened:

1. Work (3.1, 3.4). The final rule is silent on the two reads of Plan 00201's checker as they were. The path comes from
   another function. A widening or an owner route is owed; fixing by hand is not enough.
2. Work (3.1). Paths from `glob.glob` and `os.scandir` are missed, also under a check that the entry is a file.
3. Work (3.1). Also missed and not named: `%i`, a root as the first of two `%` values, `.joinpath`, `open(file=...)`, a
   handler that raises an error of another kind, and an `if` with a `raise` in another handler.
4. Work (3.1, upper bound). Sound code reported and not named: the kernel's own trees under `/proc`, the reader's own
   number, a tuple held in a constant, the other names of `OSError`, `BaseException`, a bare `except`, and the two errors
   split over nested statements.
5. Record (3.1, template). The scope table leaves out findings 1 to 3 and one of QA.md's limits, gives some misses no
   route, quotes no clause and does not repeat the class.
6. Work and record (3.4, 4). A script of an active plan has a shell read that is not tested, though the record says there
   is none. The finished plans' reads are a small edit: fix them, do not refer them.
7. Work (4). The record sets its own default for a decision that waits for the owner.
8. Record (template, 4). The Go and shell places, and the original one, have no file and line.
9. Record (3.5). No green run through the entry point is recorded, and the sweep's file list has no command.

Of the first review's ten it found 5, 7 and 10 resolved, 1 to 4, 6 and 9 partly or weakly, and 8 not.

**Reproduced:** `1367ac7e3` red, 13 cases missed and five unexpected; `7f10fd788` red, six findings in three files;
`6f2490c95` green on the same five files; its sweep set with no finding of this rule; 171 helper tests, 59 plan-checker
tests and two Go packages.

**Not verified by the reviewer:** the plan-drift test; that the new tests fail without the fixes; issue #783 and the
places in the moved tree; the gate over the whole tree.

## Third review, of commit 2cb7430a1

**Verdict: does not conform.** The review is partial: a guard refused the way the reviewer read the specification, which
it read up to clause 3.3, and one of its checkouts. Its findings, shortened:

1. Work (3.1). A root held in a name is missed in an f-string, `.format` and `%`, and a root passed in is missed with `+`
   and `.format`, though QA.md says they are followed. No live instance.
2. Work (3.1, 3.3 Part B). An error of another kind raised in the handler clears a read, and no sentence says why the
   hazard cannot arise.
3. Work (3.1, upper bound). The reader's own number is reported in most forms, though the record says it is left out.
   The known false reports breach the bound too.
4. Work and record (3.1). The search is not shown complete: the reading covered only what the text search named.
5. Work (2, 3.2). No shell rule was attempted. The Go rule and the plan checker's two reads wait for the owner.
6. Work (3.1). `os.listdir(path=...)` and `os.readlink(path=...)` are missed and not listed.
7. Record (3.1). The scope table's first row is wrong because of finding 1, and it leaves out limits that QA.md names.
8. Record (3). It does not say where the list of Go places is, and cites no rule for leaving finished plans alone.
9. Record (3.5). There is no green run over the whole tree, and no issue is cited for the gate's time limit.

Of the second review's nine it found 2 and 7 resolved, 1 open with the owner, and the rest partly.

**Reproduced:** `7f10fd788` red, six findings in three files with the original among them; `2cb7430a1` green on the named
files; 230 helper and plan-checker tests; the shell lines; the count of files swept.

**Not verified by the reviewer:** red at `1367ac7e3` and `f9ee2347d`; the quotations of section 4 and clause 3.3 Part B;
the plan-drift test; that the new tests fail without the fixes; the Go places; the whole-tree gate.

## Fourth review, of commit 565e3b3e4

**Verdict: does not conform.** The red and green runs reproduce, but the rule still reports sound code, one narrowing
sentence does not hold, and the record makes a false claim. Its findings, shortened:

1. Work (3.1, upper bound). Sound code is reported beyond the four known forms: the kernel's own files under a named root,
   the reader's own number in `os.path.join`, `.joinpath`, `str()` and an imported `getpid`, a handler that raises in an
   `else` or after an early `return`, an inner `try` that answers inside an outer one that raises, and a program's name in
   a variable called `proc`.
2. Work (3.3 Part B, 4). The sentence for another error raised in the handler does not show the hazard absent. That goes
   to the owner.
3. Record and QA.md. The reader's own number is not left out as claimed, and the known reports are more than four.
4. Work and record (3.1). The second search found a read the first had missed, so a third technique is owed.
5. Record (4). It does not say that the rule stays unmerged while referrals are pending. The fixes may land without it.
6. Work (3.2, 4). Shell and Go stay undefended. To refer them is allowed, but a shell rule is the practitioner's to build.
7. Work (3.1), minor. A generator read after its `try` is missed and not named.

Of the third review's nine it found 1, 6, 8 and 9 resolved, 7 but for one limit, 3 and 4 partly, 2 not, and 5 open with
the owner.

**Reproduced:** all four red commits with the record's counts; `565e3b3e4` green on five files by name; the sweep, 57
files and seven findings in the one fixture; 230 helper and plan-checker tests; the quotations of sections 3 and 4.

**Not verified by the reviewer:** the original symptom and the plan-drift test; that the new tests fail without the fixes;
the Go places; the whole-tree gate; the timing figure.

## Fifth review, of commit 32c27c486

**Verdict: does not conform.** Leaving the rule unmerged is allowed, but only once all that is the practitioner's to do is
done. Its findings, shortened:

1. Work (3.1, upper bound). The rule still reports sound code, in five named forms. No bullet of section 4 lets the owner
   accept that: narrow the rule, or record a gap under clause 3.2.
2. Work (3.2, 4). The shell rule is not built, though the record says it is ours to build. The Go analyzer can be written
   and proved on fixtures now; only its blocking waits.
3. Work (3.3 Part B). `os.stat` and its family are left out, though a missing path from an ended process is the hazard.
4. Record (3.4). The third search found a read in vendored code, which the record's count leaves out.
5. Record (3.5, 3.3 Part A). There is no green run over the whole tree. The branch of the fixes and the ref that keeps the
   red commits are not named, nor the time limit among the gaps.
6. Record (4, template). Referrals 1 and 3 give no count and cost, and "no exclusion" does not fit referral 5.
7. Work (3.1, 3.3). The rule was drafted before the search ended, and one widening has no red commit. Not repairable.

Of the fourth review's seven it found 1, 3, 4, 5 and 7 resolved, 2 with the owner, and 6 not.

**Reproduced:** `7f10fd788` red, six findings in three files; `32c27c486` green on the same files; all four red fixtures
with the record's counts.

**Not verified by the reviewer:** the sweep; the original symptom; any test; the Go and shell places; the whole-tree gate.
