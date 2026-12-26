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
  1. The sixth conformance review, of that commit. A finding about the work needs a commit and a new
     review; one about the record needs a new text.
  2. The review and its answers into the review file, and the State line of the record.
  3. One independent read of the final commit.
- **The owner's:** that one note, to be changed or left out of the rule. Until then no exclusion.

## #797, `fix-797-proc-read`

- **Work commit:** `ebdf50df4`. Its record is `2026-12-25-proc-read-ends-with-process.md`. The last
  change clears a reader's own number held as text, and has not been run over the whole tree yet.
- **Left, in order:**
  1. `scripts/qa-walk-open.bash` with no paths. 459 files should pass and none fail.
  2. `go test ./cmd/qa-walk-open/` in `src-go/qa`.
  3. The record's section "Green through the entry point", which names an older commit.
  4. The sixth conformance review, then one independent read.
- **The owner's:** the known places that the record names.

## #771, `fix-771-rules-in-step`

- **Work commit:** `c3b71e846`. Its record is `2026-12-26-rule-time-out-of-step.md`.
- **Left, in order:**
  1. The timing tests with the real semgrep, on that commit, with the command in the record's section
     "Proof". They need a quiet machine. The tests that need no semgrep passed.
  2. The third conformance review, then one independent read.
- **The owner's:** the two decisions in the record.

## Working on them

- One gate at a time on a machine, and none while its load is high: semgrep then gives no verdict.
- A run that gives no verdict is not a pass. Run it again when the machine is quiet.
- Whichever of #797 and issue #762's branch merges second raises the count in
  `src-go/qa/rules/rules_test.go` by one more.
