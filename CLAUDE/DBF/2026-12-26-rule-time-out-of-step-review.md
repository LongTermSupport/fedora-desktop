# Conformance review: a semgrep rule whose time grows faster than the file (issue #771)

A separate agent judged `1273287f5` against the method specification, with the report as it then was.
**Verdict: does not conform.** It ran the test on the red and the green commits and confirmed both. It
ran no whole gate.

| Finding                                                                                                         | Kind   | What resolved it                                                                                                                              |
| --------------------------------------------------------------------------------------------------------------- | ------ | --------------------------------------------------------------------------------------------------------------------------------------------- |
| 1. `path-run-import` no longer found seven spellings of the main block that the old rule found (3.3, 3.4)       | work   | cases red in `c92b544c5` and `383db756c`, rule changed in `f4a197514` and `0185df36d`                                                         |
| 2. `exit-count` no longer found a status read in a nested default value or a decorator (3.3, 3.4)               | work   | the same two commits                                                                                                                          |
| 3. The checkout-path rule still read to the end of the file for each `<<` that nothing closes (3.1, 3.4)        | work   | a row red in `c92b544c5`, a bound of 300 lines in `f4a197514`                                                                                 |
| 4. The joins the report called bounded are in the class: "The test is the [Hazard], never the count" (3.3, 3.4) | work   | counted as instances; `exit-count` fixed in part; all four referred to the owner                                                              |
| 5. A test is not a detector, and the message named no document (3.2, 3.6)                                       | both   | the report claims no conformance and records the gap; the message names the rule and the section of QA.md                                     |
| 6. The referral was incomplete (section 4)                                                                      | record | rewritten, with the instances, the cost, what to try next and the state                                                                       |
| 7. The search had not ended, and `secret-screen.yml` was not searched (3.1)                                     | work   | a third technique over every rule file; it named no new rule                                                                                  |
| 8. Missing: a whole gate run, the reading of CI, the proof's output, the test that pins the behaviour (3.5)     | record | the growth table; `TestATimeoutOnOneFileIsExitTwoNamingTheFile`, new; the whole gates run on the merge that lands this, and its text says how |

On the search file: it says the searcher was kept out of the new test. The test existed when the search
ran. The searcher had not seen it.

## Second review

Another separate agent judged `51cd963d5`. **Verdict: does not conform**, over and above the recorded
gap that a test holds the class. It saw the red commits `c92b544c5` and `383db756c` red and the
reviewed commit green on the tests it ran, and it did not run the whole gate.

| Finding                                                                                            | Kind   | What resolved it                                                                                  |
| -------------------------------------------------------------------------------------------------- | ------ | ------------------------------------------------------------------------------------------------- |
| 1. `exit-count` had become slower on results handed on, and that row had been taken out (3.4, 3.5) | work   | the row back and red in `f9fd7088c`; the rule split in two, so the row passes; the text corrected |
| 2. "Leave the four" is no default of the practitioner's, and three had no next step (section 4)    | both   | the tests stay unmerged until the owner decides; count, reason and next step for each             |
| 3. `path-run-import` missed three more spellings: two comments and a form feed (3.3)               | work   | cases red in `f9fd7088c`, then the rule's text condition widened                                  |
| 4. The search was not shown to be saturated, and one technique was not named (3.1)                 | record | the fourth technique named; the report says that the search is not shown to be saturated          |
| 5. QA.md said that a joined test is not seen (3.6)                                                 | record | rewritten                                                                                         |
| 6. The longest here-document is 221 lines, not 209                                                 | record | corrected                                                                                         |
| 7. What `exit-count` newly sees was described wrongly                                              | record | corrected                                                                                         |
| 8. An empty here-document hid the lines after it                                                   | work   | a case red in `f9fd7088c`, then the rule changed                                                  |

## Third review

A third reader judged `928431af7` by reading, and ran nothing. The same reader had read two earlier
commits of the branch. **Verdict: conforms, once findings 1 and 2 are in the record**, over and above the
recorded gap that a test holds the class.

| Finding                                                                                   | Kind   | What resolved it                                                                |
| ----------------------------------------------------------------------------------------- | ------ | ------------------------------------------------------------------------------- |
| 1. The green run of the timing tests on the reviewed commit is not in the record          | record | the commit, the command and the growth, under "Proof"                           |
| 2. Nothing says that the hand-over file, which also describes two other rules, has to go  | record | the State of the record says so                                                 |
| 3. The most growth measured is not beside the limit, so load could be read as a new fault | record | said beside the limit                                                           |
| 4. The test compares semgrep's own spelling of a time-out                                 | work   | no change asked for; `TestRanIntoTheTimeLimitReadsTheReport` pins that spelling |
