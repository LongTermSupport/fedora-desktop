# Conformance review, second round (issue #762)

The reviewer's report, word for word, without its notes on calls it could not make and its list of programs. It read the tree at
`96249bbdb`. What was done about each finding is in the [record](2026-12-25-run-error-unsaid.md).

**Verdict: does not conform** (spec 1.1.0, judged at `96249bbdb`).

**Reproduced**

- Red: at `6ca8355b7`, `badunread/bad.go:203` and `badunsaid/bad.go:504` report nothing under the old rules. The fixture
  tests pass at `2436ce307` and `96249bbdb`.
- Green, final: `qa-go-qa.bash --no-wait -t analyzers` exits 0. A driver built from an export lists all three rules and
  reports nothing in either module.
- Final rules on `a3c2a2f0d`: `src-go` 22 unsaid and 8 record, `src-go/qa` 1 record. I did not rerun the red at the defence
  commits through the entry point.

**First review's findings**

- 1 (`wsi/record`): resolved, now referred.
- 2 (saturation): partly, see finding 5.
- 3 (original defect): resolved; the three named tests exist.
- 4 (parts unseen): the four points are resolved; other unseen forms remain (finding 2).
- 5 (referrals): the count is given, but the rules are still not held unmerged (finding 1).
- 6 (3.3 departure): resolved, now stated.
- 7 (false sentences): the four are corrected.
- 8 (total): not resolved (finding 6).
- 9 (order and placing): resolved, apart from what finding 3 covers.

**Findings**

1. **WORK, s.4.** Referral 1 is pending, yet the record says "Without an answer the rules stay as they are built, blocking."
   Section 4 says to leave the rule "unmerged rather than merged in a weakened form"; its exception covers only one matched
   case. Hold the branch for the owner's answer.
2. **WORK, 3.1/3.3/4.** The state line says three forms are unseen, but there are more. `recordunread.go` lists a record read
   straight from a list or map; some text fields; another package's method, taken to ask; and a failure used without telling
   anyone. A record passed through a parameter or interface also counts as asked. None is referred. Widen, or add them to a
   referral.
3. **WORK and RECORD, 3.1.** Referral 2's five places are in this repository and the rules report nothing in them. So the
   search found instances the rules miss, and the record does not say which form they are. "Every place found in this
   repository is fixed" is false; only the "may change" wording further down is true. The referral also gives no cost to fix
   (s.4).
4. **WORK, 3.3 Part B.** `2436ce307` stops the rule firing when a context's end is asked through two functions.
   - The record says only "That is sound", and the diff adds no sentence to the catalogue or the rule's doc.
   - The wider behaviour that named two places was never committed.
   - The `goodunsaid` cases are silent under the old rules too, because those did not judge `Foreground`.
   - Record why the hazard cannot arise. I did not check whether older catalogue text covers it.
5. **WORK, 3.1.** Saturation is weakly shown. The sixth search judged 151 of 1,965 branches, those not naming the error. It
   cannot see an error never tested, which is the class's main form, or branches that name it. Six ranges were read by the
   author, not an independent reader. Searches 1 and 2 also had only the narrower `ErrWaitDelay` brief.
6. **RECORD, 3.4.** "31 places in `src-go`, 22 ... and 9" is false: it is 30 in `src-go` (22 + 8) and 1 in `src-go/qa`. It is
   also not a total before fixing, since the first camera fixes and two record fixes were already in. The review table's
   "resolved" for finding 8 is therefore wrong.
7. **RECORD, s.4.** Referral 1 says the trial rule "catches none of the seven". The measurement covered the third search's
   four places (`ghaccount`, `transcribe`, `network`, `remote`). It does not show this for the three `vmtest` places or
   `wsi/record`.

**Checked:** the spec quotations in the record are word for word, though the first referral quotes only its bullet's first
sentence.

**Unchecked:** the catalogue's run-rule section; the `rclonerc`, `nord` and `convert` source lines; the fixture diffs; the log
before `a3c2a2f0d`; the 41 and 27 fixture counts; the owners' reports, searcher independence, the 20 test-file places, the
two `Foreground` places, and behaviour tests seen red. I read the fixes only in part.
