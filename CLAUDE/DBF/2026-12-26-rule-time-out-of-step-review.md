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
