# Hand-over: three rules that are built and not merged

For whoever finishes the rules of issues #771, #797 and #798. The fixes of all three are on the
protected line. The rules, tests and records are on their branches, unmerged until the owner has
decided what each record refers to them. This file is deleted before this branch is merged.

Read the record of a rule first, then its search and review files beside it, all in `CLAUDE/DBF/` on
its own branch. Nothing here replaces them.

## #798, `fix-798-download-fails-loudly`

- **Work commit:** `cc078a0ab`; the commits after it change only the catalogue's text and the record. Its
  record is `2026-12-26-download-without-fail.md`.
- **Shown:** 406 planted faults, all caught, run by another reader. One place left in the whole tree, a note
  in a finished plan. The tests of the packages it touches, and the project rules over both Go modules.
- **Read:** the seventh conformance review found that it conforms, and an independent reader of the work
  found nothing that blocks.
- **Left:** F44 merged in again if it has moved, the whole gates and CI on the landing merge.
- **The owner's:** that one note, to be changed or left out of the rule; until then no exclusion. The
  record's other referrals stand as built.

## #797, `fix-797-proc-read`

- **Work commit:** `00ded28d6`. Its record is `2026-12-25-proc-read-ends-with-process.md`.
- **Shown:** `scripts/qa-walk-open.bash` over the whole tree, 460 files passed and none failed, and the
  tests of `cmd/qa-walk-open` and `sttrules`. `qa-changed.bash` against F44 is red only for the known
  places of the record's second referral, in its Go part and its shell part.
- **Read:** the seventh review shows no defect in the work by reading. It does not yet conform, because
  clause 7 rests a verdict on runs repeated by a reader who wrote none of the branch. The branch's
  authors made the three runs, and the record holds their output; only the judge's own history was
  repeated by an independent reader.
- **Left, in order:** the owner's answers. Then F44 merged in if it has moved, and the whole gates and CI
  on the landing merge.
- **The owner's:** the five referrals of the record, and whether the authors' runs are enough for
  clause 7. The second and the fifth referral must be answered before a merge.

## #771, `fix-771-rules-in-step`

- **Work commit:** `c3b71e846`. Its record is `2026-12-26-rule-time-out-of-step.md`.
- **Shown:** the timing tests passed with the real semgrep, and the third review found that the work
  conforms.
- **Read:** once, by an independent reader, with no blocking finding; its questions are answered in the
  record. Before a merge, this file goes.
- **The owner's:** the two decisions in the record.

## Working on them

- One gate at a time on a machine, and none while its load is high: semgrep then gives no verdict.
- A run that gives no verdict is not a pass. Run it again when the machine is quiet.
- Issue #801's rule takes the count in `src-go/qa/rules/rules_test.go` to 102 when it lands. The branches
  of #797 and issue #762 each say 102 too: the first to merge after it makes the count 103, the second 104.
