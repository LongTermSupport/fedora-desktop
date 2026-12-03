# R94 page caps: review disposition (range 95e3724c0..9b6c46de3)

Reports: `261203-r94caps-correctness-review.md` (general-purpose, given the diff range only) and
`261203-r94caps-qa-review.md` (qa-reviewer).

| Finding                                                            | Disposition                                                                                                                                                                             |
| ------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| EN3 close of an attempted end fails the take for ever (both, high) | Fixed: at the cap the end is re-sent by its recorded txn and said in `link.log`. `TestCloseAnAttemptedEndPastThePageCap`, red first (the take failed). SPEC-n3 EN3 and n3c-D19 amended. |
| `back` at the cap errors at every start (correctness, low)         | Fixed: no back, said in `link.log`; asserted in the same test.                                                                                                                          |
| `sent` shows the cap as an internal error (correctness, medium)    | Fixed: the receipts read refuses with a usage record naming the team, the events read and the next step.                                                                                |
| Health tick drops `Outcome.Why` (correctness, medium)              | Not fixed: it drops every Why, not only the new one, and predates R94. Recorded in REGISTER R94 as an owner call.                                                                       |
| Busy reports room hides every receipt (qa, should fix)             | Recorded as the decision's cost in REGISTER R94.                                                                                                                                        |
| Register says seven loops, lists six (correctness, low)            | Fixed: `traffic.readRoom` named.                                                                                                                                                        |
| `sessionSeats` is unexported (qa nit; v1 fallback, correctness)    | Fixed in REGISTER R87.                                                                                                                                                                  |
| No journal entry for the 00209 spec change (qa)                    | Fixed: journal entries in 00209 and 00265.                                                                                                                                              |
| No test of a normal end on page 10 (correctness, nit)              | Not added: the existing tests end on a page with no end token and on an older event, the two ways a read ends inside its cap.                                                           |
