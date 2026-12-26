# Hand-over: three rules that are built and not merged

For whoever finishes the rules of issues #771, #797 and #798. The fixes of all three are on the
protected line. The rules, tests and records are on their branches, unmerged until the owner has
decided what each record refers to them. This file is deleted before this branch is merged.

Read the record of a rule first, then its search and review files beside it, all in `CLAUDE/DBF/` on
its own branch. Nothing here replaces them.

## #798, `fix-798-download-fails-loudly`

- **Work commit:** `48520f6b9`. Its record is `2026-12-26-download-without-fail.md`.
- **Shown:** 333 planted faults, all caught, in a second run by another reader. The whole tree has one
  place left, a note in a finished plan.
- **Left, in order:**
  1. The answers to the sixth conformance review of that commit: two findings about the work, three
     about the record. The record on that branch says how each is resolved.
  2. The whole-tree run, the planted faults and a seventh review, all on the new commit. A finding about
     the work needs a commit and a new review; one about the record needs a new text.
  3. One independent read of the final commit.
- **The owner's:** that one note, to be changed or left out of the rule. Until then no exclusion.

## #797, `fix-797-proc-read`

- **Work commit:** `ebdf50df4`. Its record is `2026-12-25-proc-read-ends-with-process.md`.
- **Shown:** `scripts/qa-walk-open.bash` over the whole tree, 459 files passed and none failed, and the
  tests of `cmd/qa-walk-open`.
- **Left, in order:** the sixth conformance review, its answers into the review file, then one
  independent read.
- **The owner's:** the known places that the record names.

## #771, `fix-771-rules-in-step`

- **Work commit:** `c3b71e846`. Its record is `2026-12-26-rule-time-out-of-step.md`.
- **Shown:** the timing tests passed with the real semgrep, and the third review found that the work
  conforms.
- **Left:** one independent read of the branch. Before a merge, this file goes.
- **The owner's:** the two decisions in the record.

## Working on them

- One gate at a time on a machine, and none while its load is high: semgrep then gives no verdict.
- A run that gives no verdict is not a pass. Run it again when the machine is quiet.
- Whichever of #797 and issue #762's branch merges second raises the count in
  `src-go/qa/rules/rules_test.go` by one more.
