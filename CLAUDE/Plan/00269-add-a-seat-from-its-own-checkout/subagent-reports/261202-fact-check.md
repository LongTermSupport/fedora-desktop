# Fact check, 2 Dec: Plan 00269 PLAN.md and SPEC-seat-add.md, Plan 00209 diff

Scope: the claims the diffs add, checked against the worktree and origin/F44. Not exhaustive for
SPEC claims that describe intended behaviour (S1-S39 say what will be built; only claims about
the current tree were tested).

## REFUTED

1. SPEC-seat-add.md S40: "today `ccy-teams session add` fails as not joined after 10 s".
   No such message exists. `src-go/internal/teams/hot/add_test.go:165` gives
   `session: seat 3 not held after 10 s: no-bundle`; `hot.go:88` sets `Apply: 10 * time.Second`.
   "not joined" appears only in `pingbus/statusline/roles.go:298`, a different message.
   Change: reword to "not held after 10 s" (or name the failure actually seen in R5's live proof).
2. 00209 diff file `00209-agent-bus-v2-in-go.diff` is not this worktree's change. It would
   delete `DECISIONS.md` content, the STATUS section and the R93 wording, all of which exist in
   the worktree (`BUILT-n3.md` and `DESIGN-v2-A-protocol.md` hold the "+" side's opposite).
   `git diff origin/F44 -- CLAUDE/Plan/00209-agent-bus-v2-in-go` shows only SPEC-n2a.md (CC5, CC6)
   and SPEC-n2d.md (CV3); PLAN.md for 00209 is unchanged. Checked those two instead (below).

## Verified (table)

| #   | Claim                                                                                                                           | Verdict                                                               | Evidence                                                                                                                          |
| --- | ------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------- |
| 1   | Commit `fe1f9161f` is the SPEC commit                                                                                           | VERIFIED                                                              | `git cat-file -t fe1f9161f` = commit; HEAD of the worktree                                                                        |
| 2   | `apply.StateRefusal` exists                                                                                                     | VERIFIED                                                              | `apply/member.go:332`, fields Op, Handle, State                                                                                   |
| 3   | error class `state`                                                                                                             | VERIFIED                                                              | `admin/child.go:316`, exit 70 map at `:322`, strict decode `:606-621`                                                             |
| 4   | `seatadd.Refused{Handle, State}`                                                                                                | VERIFIED                                                              | `seatadd/seatadd.go:122`                                                                                                          |
| 5   | bounded retry of three tries, "another adder took each seat chosen; run this again"                                             | VERIFIED                                                              | `seatadd.go:305` `maxTakenTries = 3`, `:308` message                                                                              |
| 6   | SudoIssuer is today's local issue; SSHIssuer not built                                                                          | VERIFIED                                                              | `seatadd.go:92`; no `SSHIssuer` anywhere in src-go                                                                                |
| 7   | `guestfacts.RepoName`, `DefaultSite`, `system.ErrTeamGone`, `placeissued.Place`, `stdinread.PipedGiveUp`, `Adder.NewSeat` exist | VERIFIED                                                              | `guestfacts.go:33,340`; `seatadd.go:258`; `teams/app.go:196,201`; `ccylaunch/front.go:292`                                        |
| 8   | SPEC-n2d MO4 says there is no `--seat next`; n2d-D3, D15, D21 describe it                                                       | VERIFIED                                                              | `SPEC-n2d.md:71,154,159,163`                                                                                                      |
| 9   | SPEC-n2a CC5 and CC6 fix `class` and `message` and five classes; CV3 has no `error` member                                      | VERIFIED on origin/F44                                                | `git diff origin/F44` shows the old text on the "-" side                                                                          |
| 10  | CC5, CC6, CV3 amended as the diff says (sixth class `state`, `handle` and `state` keys, `error` on root's failure document)     | VERIFIED consistent                                                   | worktree SPEC-n2a.md:82-97, SPEC-n2d.md:121-132; code matches (`child.go`, `adapters.go:47`)                                      |
| 11  | Risk row: running container's policy holds only buses resolved at launch; `ccy --connect` widens it                             | UNVERIFIABLE-HERE                                                     | only `ccy --connect (interactive selection)` found in a golden text; the policy code is in the ccy launcher outside the greps run |
| 12  | R5, R59, R75, R90 are register entries                                                                                          | VERIFIED (R5 `REGISTER.md:77`, R59 `:932`); R75 and R90 not looked up |                                                                                                                                   |
