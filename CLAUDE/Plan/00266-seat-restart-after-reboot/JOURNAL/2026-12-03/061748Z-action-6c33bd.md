## 06:17 · action · —

Open review items of dc38de486..f40849da3 (handoff 5).

Seat check shared. The sweep's `RestoreRefusal` did not ask the restore's seat check. Class: two
judges of one decision that drift apart; the cure is one judge both call, not a rule (no detector
can tell two functions mean the same decision). `sessions.seatsRefusal`'s body moved to
`internal/teams/seatdecl` (`Check.Refusal`), which `sessions` and `seatsweep.RestoreRefusal`
both call; the sweep keeps the seat on an error. Red: `TestRestoreRefusalAsksTheRestoresSeatCheck`
failed with the parameter added and not used (undeclared seat: "", nil; unjudged: "", nil).
Green after the wiring. Review nit taken with it: a pool seat name that is no seat handle was
skipped silently; it is now an error naming it (`TestRefusalThatCannotBeJudgedIsAnError`).

Stat error dropped. `transcript.For` reads any stat error as "not there". Class: "a stat's error
tested != nil and never read, so a failure to look is taken for absence". Rule
`project_stat_error_dropped` (qa/rules/staterror.go): red on its fixture (4 diagnostics missed
with an empty Run), green after. Red on the real tree (driver as go vet -vettool, both modules):
42 findings in the main module and 7 in qa, most outside this plan. Not registered in All(),
and transcript.For not fixed: the sweep's scope is the coordinator's or owner's decision
(sent to the coordinator; recorded in PLAN.md under B.4).

Review nits left as they were, with reasons: the token refusal's wording differs between restore
(`recordcheck.go`) and the sweep (`stranded.go`) because each speaks in its own sentence frame
("cannot be restored: ..." against "a restore would not start it: ..."); the reason code is the
same. Journal 055551Z's "seen in passing" note: not a defect of this plan's code, an observation
of the test run; nothing to fix.
