# Plan 00268 rethink: what leak, was it fixed, and a test with no human step

Research only. Sources: `origin/F44` (fetched 6 Dec), `gh` read-only on
LongTermSupport/lightning-lts, LongTermSupport/fedora-desktop and lightning-matrix/lightning.
"Unchecked" marks anything not verified here.

## 1. The leak, and whether a fix landed

**What it is.** Not a slow leak: a runaway. A Lightning instance sits flat at about 0.6 GB for
hours, then the GUI thread spins at 100% with the event loop stopped and anonymous memory
(QML/JS heap, thousands of `memfd:...QtQml` mappings) grows at about 2.7 GB/min until killed.

- 25 Nov: 84.7G, killed by systemd-oomd (PLAN.md:11-13).
- 26 Nov 11:10Z: 22.5 GB with the main thread at 100% of one core; the log went silent after a
  `thread open`, `thread subscription started` and a recurring TypeError
  (JOURNAL/2026-11-26/115314Z-finding-28f2ed.md).
- 26 Nov 11:59Z: reproduced on demand by opening a thread of about 30 or more replies
  (JOURNAL/2026-11-26/120111Z-finding-15451f.md).
- The slow-growth suspects (untrimmed live room, Rust queue snapshots) are code-read only, never
  measured (lightning-lts `docs/memory-audit-261203.md`). The owner took that line off the table
  on 4 Dec: "Our memory stuff is to do with fixing runaway crash inducing bugs, not micro
  optimisations" (lightning-lts `docs/ci-status-20261204.md`:38-42).

**The upstream fix.** https://github.com/lightning-matrix/lightning/issues/111 (still open)
reports the runaway. On 27 Nov the maintainer fixed it in commit `4189a7b32b`, "Follow a thread's
newest reply without rebuilding its rows" (`qml/ThreadPanel.qml`, plus a test in
`tests/ThreadPanelPaginationAnchorQmlTest.cpp`). The maintainer also wrote: "I couldn't reproduce
the exact never-returns-to-the-event-loop hang offscreen". Nobody has confirmed the fix on the
issue.

**Built and run, and the runaway came back on it.** Plan 00276 built upstream `58b90b7e`, which
contains `4189a7b3` (GitHub compare: 11 ahead, 0 behind), and the laptop ran it from 2 Dec
(lightning-lts `docs/build-log.md`; Plan 00276 PLAN.md:11-15). Issue
https://github.com/LongTermSupport/fedora-desktop/issues/541 (open) records what happened next:

- 4 Dec 13:34Z, on that build: the busiest team's instance went from about 0.6 GB to the 5 GiB
  cap in under 4 minutes and was OOM-killed. The window was unresponsive 7 s before the kill.
  The tripwire captured nothing; it was very likely never armed on that instance (the issue's
  inference, not yet confirmed on the host).
- The lead's analysis on the issue: "the runaway happened with that fix in place".
- 13:54Z, the same build relaunched: the instance died 8 s after a thread was opened, at a
  1.7 GB peak, with no OOM kill and no core. This is a second failure, of a different shape.

So **#111's fix was built and run, and it did not end the runaway**. Either #111 was a different
bug, or the fix misses this path. The owner's sense that it was fixed matches their 4 Dec remark
("It was stable until we did a lightinig rebuild at which point it came back", ci-status:34-35).
That remark is the owner's account and was not checked here. Plan 00276 Task 2.2 (the owner
opens thread A, then B, with no freeze) is still unticked (00276 PLAN.md:378).

**Current build: unchecked.** lightning-lts `lts` has since merged upstream `c8ae4d7a` (4 Dec,
1,935 commits past `58b90b7e`). Whether the laptop now runs that build (Plan 00276's install was
deferred while windows were open, issue #543), and whether any runaway has happened on it, is
not recorded anywhere I found.

**Plan drift.** Plan 268's PLAN.md does not mention #111, the fix, or the 4 Dec recurrence. Issue
541 appears only as the reason for "armed by default" (PLAN.md:156). Its Phase 2-4 still read as
if no fix and no repro existed.

## 2. What the plan still needs to prove, and is it worth it

Still open:

- **(a)** Does the runaway still happen on the current `lts` build?
- **(b)** If it does, which trigger? Thread open of a long thread, or the 25 Nov case, where the
  last thread open was 23 minutes before the stall (JOURNAL 120111Z).
- **(c)** An upstream issue or fix that survives, with a test.
- **(d)** That the new 13:54Z crash (a death under the cap, no core) is understood.

The memory side is largely done: the cap (Task 1.9) works, and the tripwire (Task 1.8) is armed
by default. What remains is a regression test for the runaway.

This is worth doing: the runaway kills the owner's main team client, and the only fix so far did
not hold. But Task 2.2/2.3's way of doing it is not. A VM, a real homeserver and a human sign-in
are aimed at sampling RSS, and the question is now "does the GUI thread ever stop returning
under teamchat-shaped threads". A deterministic test inside the Lightning tree answers that
better.

## 3. A strategy with no human step

Upstream already has almost everything a headless integration test needs. These were read on
upstream `main`; I did not build or run them:

- `AppController(AppController::MockBackend)` with `MockMatrixClient`. Sign-in is a mock login
  to `https://mock.local`, with no keyring and no real account. Tests load the real QML in a
  `QQmlApplicationEngine` (`tests/ThreadPanelPaginationAnchorQmlTest.cpp`:47, 98-138), and
  `resetTimelineForTest` and `setPaginationDelayForTest` script the data.
- `app/GuiStallTracer.h`, with `stalltrace::stallCount()` and `lastStallMs()`
  (`tests/GuiStallTraceTest.cpp`). It detects a blocked event loop. Today it reports only after
  the stall ends.
- `tests/support/FakeRustBridge.h` and `LabsAppHarness.h` (a scripted bridge).
- lightning-lts CI already builds and runs the full ctest suite in a Fedora 44 / Qt 6.11
  container: 529 of 534 pass, 5 baseline failures (ci-status:51-59). The manual "lts focused
  tests" workflow builds named targets and can run a test under gdb (`debug_bin`).

**Proposed: a "thread runaway" stress test in the lightning-lts fork.**

1. **Data and scenario.** MockBackend, with rooms shaped like teamchat's: threads of 25, 33 and
   100+ replies, image rows that start 1 px wide, a 7.6 KB reply, edits and read-state changes.

   - Open thread A, close it, open B (the #111 sequence).
   - Then stream replies into an open thread at teamchat's rates, with the thread list open.
   - Replay the 25 Nov 17:00-17:15 event shapes, which plan 268's Task 1.3a already captured as
     shapes only, no bodies.

2. **Pass or fail.** A watchdog thread fails the test, and prints the QML JS stack where it can
   (`QQmlEngine`/`QV4` stack) plus a gdb backtrace through `debug_bin`, when either:

   - the GUI thread does not return to the event loop for N seconds, or
   - anon RSS grows past a threshold (for example 1.5 GB) during the scenario.

   A hard ctest TIMEOUT backs this up, so a hang cannot eat the runner.

3. **Two display tiers.** First `QT_QPA_PLATFORM=offscreen`, which is cheap and runs in CI.
   Because the maintainer could not reproduce the hang offscreen, also run the same test under
   Xvfb with real scene-graph rendering (software GL) in the CI container, where delegates get
   real geometry.

4. **Proof.** The test must go red on a commit before `4189a7b3`, so it is shown to catch #111.
   Then it is run on `58b90b7e` and on current `lts`. If it is green on `58b90b7e`, the test
   misses the 4 Dec trigger and the scenario needs widening (event replay, idle trim, timers).

5. **Optional real-backend tier, no human.** The Rust backend against a loopback Tuwunel. Plan
   268 already has `teamchat-loadgen setup` making `.test` accounts, plus the pinned Tuwunel.
   Sign-in would need a non-GUI path:

   - Lightning's `LIGHTNING_TEST_*` variables sign in only the `--rust-sdk-smoke-test` harness
     (JOURNAL 2026-12-05/015700Z).
   - So this needs either an env-driven auto-login, or a test that drives the login form through
     QML. Neither exists. Unchecked whether a pre-seeded session store would do.

**Does not exist yet:**

- the teamchat-shaped mock fixture and scenario;
- an in-flight stall watchdog that fails and dumps while the stall is still going (the tracer
  today reports only after the stall ends; issue 541 asks upstream for this);
- an RSS/anon assertion helper;
- an Xvfb tier in `lts-ci-build.sh`;
- for tier 5, a headless sign-in.

**Who builds it:** the Lightning repo's seat. The fixture, test and CI live in
lightning-lts (fork `lts`, with the CI pieces in the carry list), and the test goes upstream with
any fix, as the upstream maintainer's own #111 test did.

**fedora-desktop's part (plan 268):**

- Retire Tasks 2.2/2.3: the VM lab, the sign-in, and `repro-*.bash`.
- Keep the armed tripwire as the passive field signal. It runs in the owner's normal use and
  needs no human step.
- Give the Lightning repo's seat the 25 Nov and 4 Dec event shapes (from the Task 1.3 probe) as fixture input.

## 4. Recommendation

The leak was not fixed. Upstream's #111 fix (`4189a7b3`) was built and run on the laptop, and
the same runaway hit on 4 Dec (issue 541). So the work is to get a test that reproduces it, as
the owner guessed, but inside Lightning, not in a VM that needs a sign-in.

Steps:

1. Rewrite plan 268's Phase 2:
   - Drop Tasks 2.2/2.3 and their guest.
   - Fold in #111, `4189a7b3`, issue 541 and the 13:54Z crash.
   - Hand the Lightning repo's seat one task: a headless MockBackend "thread runaway" stress test in
     lightning-lts. It needs an in-flight GUI-stall watchdog and an anon-memory bound, runs
     offscreen and under Xvfb in the existing Fedora 44 CI, must go red before `4189a7b3`, and
     is fed teamchat-shaped threads and the recorded 25 Nov and 4 Dec event shapes.
2. Meanwhile the armed tripwire stays the field detector on whatever `lts` build the laptop runs.
3. If the test reproduces the hang, the fix and the test go upstream together, on #111 or a new
   issue.
4. If it stays green and the field stays quiet for an agreed period on current `lts`, close the
   memory side of plan 268 (Task 6.2/6.3), and keep the 13:54Z crash as its own issue.
