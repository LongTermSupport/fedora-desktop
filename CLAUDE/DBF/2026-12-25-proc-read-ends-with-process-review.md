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
