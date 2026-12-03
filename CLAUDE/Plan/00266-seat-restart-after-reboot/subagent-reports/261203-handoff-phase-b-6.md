# Handoff: Plan 00266 Phase B, after B.5 to B.7

Branch `ci/266-phase-b`, detached worktree. ccy versions given above F44's 3.124.491: 3.124.492
to 3.124.499. ccy is at 3.124.495; container 2.84.492 (one image bump, for
`internal/teamchat/seat`). The next free `CCY_VERSION` is 3.124.496.

## Done

- `781325d5f`: origin/F44 b1edc954c merged (changelog and launcher version kept from both sides,
  ccy 3.124.492). `f81e38411`: the merge's hand-held rule count (TestAllIsValid) set to 83.
- `3421bb2d1`: Task B.5 (a take releases its own earlier name's hold once that name's keeper is
  gone: `seat.Successors`, `RegistrySessions.Succeeds`, `seatdecl.Renamed`) and the open review
  items: the seat check moved to `internal/teams/seatdecl`, which restore and the seat sweep both
  call. Rule `project_stat_error_dropped` written, red on its fixture and green, NOT registered
  (49 findings in both modules): its sweep's scope was sent to the coordinator; `transcript.For`
  waits on that decision (PLAN.md under B.4). Journals 061748Z and 062221Z.
- `feb55dcaa`: Task B.6 (`seatchoice.WaysOn` names the tmux session, `tmuxccy.AttachLine`, and
  `cd <checkout>`).
- `36d0696fa`: Task B.7 (`seatchoice` S10, starting-up state; `system.PoolState` carries
  `HeldSinceMS` and `Live`).

## Left, in order

- CI: everything is pushed. CI on f81e38411 failed in `QA (diff, rest)`:
  `test-ccy-restore-askpass.bash` (4 checks) because its fixture checkout sat under the
  repository, whose CLAUDE.md files made host cc's claude-config check (A.7) refuse the cc
  record. Fixed in `4673b4f17` (the checkout is made outside the repository; 90/90 locally).
  The class ("a suite's fixture checkout under this repository inherits its CLAUDE.md files") has
  no detector written; other suites placing a cc checkout under `untracked/scratch` were not
  swept. Watch CI on the pushed tip and send the coordinator the sha when green.
- Task B.8 as PLAN.md words it. `sessions/seatpass.go` still says the restore starts ccy seats
  only.
- The correctness review of 781325d5f..bc60ad1b0 is saved
  (`261203-correctness-review-phase-b-5.md`), not yet acted on. Its bug: `seatdecl.Renamed`
  takes any two records of one launcher in one checkout naming the same seat for a rename, so a
  second, distinct session can take the seat of a restorable (not yet restored) or starting
  session; B.5 needs a narrower proof of a rename (and a test of two distinct sessions). Its
  risks: B.7's 10-minute window shows "starting" for a hold from before a reboot (compare with
  the boot time, `internal/boottime`, as the sweep does); B.6 offers the tmux attach for a seat
  that is not running. Then the qa-reviewer.
- Reviews over fa1c6e4ab..tip: a general-purpose correctness review given only the diff, and the
  qa-reviewer; fix; save both reports here.
- The coordinator's answer on the stat-error sweep.

## Tooling faults met (unfiled; for the coordinator)

- A merge of two branches that each add a project rule keeps one side's hand-held count in
  `qa/rules/rules_test.go` (`TestAllIsValid`) without a conflict; only the test run shows it.
- The lint-on-edit hook lints `qa/rules/testdata` fixtures as code (package comments,
  indent-error-flow), though the gate never lints testdata.
