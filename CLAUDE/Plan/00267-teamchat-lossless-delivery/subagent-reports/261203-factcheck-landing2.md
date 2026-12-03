# Fact-check: Plan 00267, diff 00267-teamchat-lossless-delivery.diff

Scope: the one hunk, which replaces the builder sentence at PLAN.md:304-313. Checked against the tree at origin/F44 1f60aff34.

7 claims: 6 VERIFIED, 0 REFUTED, 1 UNVERIFIABLE-HERE.

| #   | Quoted claim                                                               | Verdict           | Evidence                                                                                                                                                                                                                                              |
| --- | -------------------------------------------------------------------------- | ----------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | "The builder's page write calls the same `commitWritten`"                  | VERIFIED          | `src-go/internal/teamchat/member/teamsync/builder.go:392` `s.commitWritten(j, err)`; `session.go:676` defines it                                                                                                                                      |
| 2   | "held by `TestQX1APagePartlyWrittenKeepsItsFloodSlots`"                    | VERIFIED          | `teamsync/builder_test.go:309`                                                                                                                                                                                                                        |
| 3   | "a questions page refused in part, through the fake engine's `writePart`"  | VERIFIED          | `builder_test.go:319` calls `w.eng.writePart(b, 5)`; `world_test.go:629` defines it on `fakeEngine`                                                                                                                                                   |
| 4   | "`writePart` models `writeFitting`: the posts past the limit counted once" | VERIFIED          | `world_test.go:627-628` says `writePart` is what `writeFitting` leaves; `builder_test.go:303-308` states the ten-past-limit count                                                                                                                     |
| 5   | "red at 5 of 10 with the builder's call removed"                           | UNVERIFIABLE-HERE | Needs a mutation run of `TestQX1APagePartlyWrittenKeepsItsFloodSlots` with `builder.go:392` removed. Read-only task, so not run.                                                                                                                      |
| 6   | "No teamsync test runs the real engine"                                    | VERIFIED          | `grep -rln '/member/engine"' teamsync/` returns nothing (negative search with a real match path)                                                                                                                                                      |
| 7   | "`writeFitting`'s own part is held by the engine's tests"                  | VERIFIED          | Indirect: `engine/serve_test.go:360-395` (`TestAPartWrittenNamesOnlyTheItemsTheNextFetchSees`) drives a batch owing more than the queue holds to a `PartWritten`, reaching `storewrite.go:289` `writeFitting`. No test names `writeFitting` directly. |

## REFUTED claims

None.
