# Conformance review, first round (issue #762)

The reviewer's report, word for word, without its notes on its own runs and its list of programs. It read the tree at
`2ddbb0801`. What was done about each finding is in the [record](2026-12-25-run-error-unsaid.md).

**Does not conform yet.** Judged `2ddbb080153cd3dcceda3ea904a2d5e0b6bf107c` against specification 1.1.0.

**Reproduced**

- Green, `2ddbb0801`: the analyzers stage exits 0. A driver built from an export lists 102 rules, including all three, and
  their fixture tests pass (separate runs).
- Red, `a3c2a2f0d`: 18 `run_error_unsaid` in `src-go`, 0 in `qa`.
- Red, `d8b00aa24`: 4 `record_failure_unread`, 0 in `qa`.
- Final rules on `a3276df3a`: 1 unsaid, 2+1 record.
- Older rules on newer fixtures miss what they should: 9 (`d8b00aa24`), 8 (`1f64e0dcd`), 6 (`3a93cc55a`), 1 (`4ff7a2a75`),
  4 (before `ab7dcef42`).

**Findings**

1. WORK, 3.1/3.4/4. `wsi/record` is recorded as in the class and missed, but no rule was widened and it is not referred. The
   final rules report nothing in `wsi/record.go` at `a3c2a2f0d`. Widen, or refer it.
2. WORK, 3.1. Saturation is not shown. Search 3 found new places; search 4 is a trial form of the rule, which cannot count
   as a technique. Run another independent search.
3. WORK, 3.1/6. The branch adds no test reproducing `ErrWaitDelay`, and the record does not say whether any check pins it.
   Add one, or name the existing `metadeploy` tests and what they leave uncovered.
4. WORK, 3.1/3.3/4. Parts of the class go undetected without a referral or a sufficient reason:
   - The rules match only `Run` and `Combined`; `Foreground` runs are used and not mentioned.
   - A caller of a wrapper is not judged.
   - The other-package pointer record is left because none exists today, which is the owner's decision (section 4).
   - Test files are excluded with no sentence.
5. WORK, 4. Referral 1 is pending, yet the state says "fixed" and nothing says the rules stay unmerged. Referral 2 gives no
   count.
6. WORK, 3.3 Part A. `3a93cc55a` holds rule changes and the fixes together. The record admits uncommitted red runs but not
   the departure; state it.
7. RECORD, proof and gaps (lines 139, 144, 199):
   - "17 fixture cases" red: 9 were; 17 is the total.
   - "The commit after it" is `82ec5bfc2`, record only; the case is in `2ddbb0801`.
   - "No command that lists its rules or resolves an identifier" is false: `driver help [name]` does both.
   - `GoProjectRules.md:154` still says "a record a call gave".
8. RECORD, 3.4. No total before fixing is given. The final rules report 31 at `a3c2a2f0d` (22 unsaid, 8+1 record).
9. RECORD, 3.1 and scope decision:
   - It was first committed after the sweep.
   - `wsi/deliver.go:35` from search 1 is not placed.
   - "Outside" rows lack a Part B sentence confirmed by search.
   - It does not say the searches preceded any rule run.
   - Listed moved trees still hold Go here, and with places unlisted I cannot tell whether the rules missed any.

The four specification quotations are word for word. The 26 and 40 fixture counts are right.

**Not checked (untested)**

- The originating symptom; the whole gate, CI, `qa-changed`, `qa-all`.
- Green at intermediate commits.
- Red-before-fix for behaviour tests; "read one by one".
- Searchers' independence, owner reports, issue #796, the editing program.
- The fixes and rule code were read only in part for correctness.
