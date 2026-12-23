# Fact-check: Plan 00269, diff 00269-add-a-seat-from-its-own-checkout.diff

Scope: the added lines of PLAN.md (status line, Task 4.1, Task 4.2, Task 4.5, journal line) and SPEC-seat-add.md S28. Checked against the tree at origin/F44 1f60aff34.

16 claims: 13 VERIFIED, 0 REFUTED, 3 UNVERIFIABLE-HERE. One note on the plan text is below the table.

| #   | Quoted claim                                                                          | Verdict           | Evidence                                                                                                                                                                    |
| --- | ------------------------------------------------------------------------------------- | ----------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | Status: "decisions ... 4.1-a (handle commands held pending the owner)"                | VERIFIED          | Cited at PLAN.md:3, 270, 281, 312, 390. Note: 4.1-a is not listed in the `## Owner questions` section (PLAN.md:314 onward).                                                 |
| 2   | Picker's new-seat row goes to `Teamchat.NewSeat`, wired as `Adder.NewSeat`            | VERIFIED          | `src-go/internal/teams/app.go:231` `NewSeat: adder.NewSeat(...)`; `seatadd/seatadd.go:352` defines it                                                                       |
| 3   | `TestChooseTeamsRecoversALostSeatThroughTheRealAdder` drives it through the App       | VERIFIED          | Defined at `src-go/internal/teams/seatadd_test.go:179`; `Wire(w.Host)` at :184                                                                                              |
| 4   | Gate `seat-number-text` / `project_seat_number_text` gained the `--handle` shape      | VERIFIED          | `src-go/qa/rules/seatnumbertext.go:53` ("--handle followed by a handle to type")                                                                                            |
| 5   | "red on the issued-not-placed pipe"                                                   | UNVERIFIABLE-HERE | Needs a mutation run of the rule against the old message. Not run (read-only).                                                                                              |
| 6   | S28 words: `notPlaced`                                                                | VERIFIED          | `seatadd/seatadd.go:179-187` `notPlaced` returns "...could not be placed here: %w. Run %s again at a terminal; it offers to recover that seat"; `lost.go:197` also calls it |
| 7   | `hot`'s park text: `v2ParkNoAdmin`, `parkCommand`, the refusal built from them        | VERIFIED          | `src-go/internal/teams/hot/teamchat.go:53` (`v2ParkNoAdmin`), `:170` (`parkCommand`), `:185` (refusal)                                                                      |
| 8   | Open: `parkCommand` and the LXC hand pipe in `docs/agent-bus-lxc-members.md`          | VERIFIED          | `parkCommand` at `qa/rules/seatnumbertext.go:26`; pipe at `docs/agent-bus-lxc-members.md:555` (`member reissue --team <team> --handle <handle> --credential token`)         |
| 9   | Each is held by an allowance row "pending the owner"                                  | VERIFIED          | `seatnumbertext.go:26`; `src-go/qa/seattext/allowed.tsv:12`                                                                                                                 |
| 10  | Outside the rule's trees, `admin/rotate.go` and `reissue.Command` give the same pipes | VERIFIED          | `src-go/internal/teamchat/admin/rotate.go` matches \`reissue.Command                                                                                                        |
| 11  | Task 4.2: "the docs' pipes are gone" (cross-network, agent-bus, usage text)           | VERIFIED          | No `member reissue` / `reissue --handle` in `docs/agent-bus*.md`; the one remaining pipe is in `agent-bus-lxc-members.md`, which is outside Task 4.2's named docs           |
| 12  | Task 4.5 files: `261203-qa-review-task41.md`, `261203-task41-correctness-review.md`   | VERIFIED          | Both exist in `subagent-reports/`                                                                                                                                           |
| 13  | S28: `ccy-teams seats add A --host` for a host seat                                   | VERIFIED          | `seatadd.go:179-185` appends ` --host` for `kindHost`; `seatadd_test.go:560` asserts "Run ccy-teams seats add alpha --host again at a terminal"                             |
| 14  | S28: "headless it is S33's refusal"                                                   | VERIFIED          | `seatadd/lost.go:72-75` `LostHeadless` ("S33, 78"); `seatadd.go:107` "headless, LostHeadless"                                                                               |
| 15  | Task 4.1: "one remote list per add"                                                   | UNVERIFIABLE-HERE | Needs a call-count test or trace of the adder's remote list; not checked.                                                                                                   |
| 16  | S28: "the run refuses 1"                                                              | UNVERIFIABLE-HERE | The exit code path was not traced to its return.                                                                                                                            |

## Note (not a refutation)

Decision 4.1-a is cited in the Task 4.1 text and the journal line (PLAN.md:390 "decision 4.1-a raised") but is missing from the `## Owner questions` list. If the owner reads only that list, the decision is not raised with them. Consider adding it there.

## REFUTED claims

None.
