## 03:00 · action · —

Duplicate-line fixes 01-09 (findings in subagent-reports/261203-check-duplicate-findings.md;
handoff 261203-fix267-handoff.md), each test first and seen red for its stated reason.

Fixes 05, 07 (1ba4f83b1), 08, 09 (8d3c507b8), 02, 04 (98d6f5158), 06 (ea4a5fdf8) and the
proto half of 01 (05a056d68) are recorded in the handoff's table with their tests.

Fix 01, teamsync half (207d76830): the delivery budget's `admit` reserves with
`Window.ReserveBy` under `proto.HoldBy`; a refused slot turns the Deliver into a drop (`rate`,
or `expired` at a ping's deadline), bounced, settling nothing. Red before the fix:
TestABudgetHeldPingPastItsDeadlineIsBouncedExpired "items 11, dropped map[]",
TestASustainedFloodIsHeldAtMostMaxHold "items 72, dropped map[]". Behaviour red of the bound
itself: HoldBy's bound widened a thousandfold made TestVerdictHoldIsBounded fail ("past the
bound = 1, not before 1800003660000"; "a refused slot was recorded: 3660 then 3661") and the
flood test fail; restored, green.

Every one of these is a logic defect of the delivery state machine (a slot with no horizon, a
list cap met by a whole batch, an outcome not settled): no src-go/qa/rules analyzer can
express it, so each is fixed conventionally.
