# Plan 00268: Lightning memory leak

**Status**: In Progress: Tasks 1.3a and 2.1 are done and Tasks 1.3 and 1.8 (the memory tripwire, armed by default and queued for the laptop; its live trip is owed there) are built; the laptop's Phase 1 evidence is in, less what its session refused. Tasks 2.2 and 2.3 (a VM guest that needed the owner's sign-in) are dropped at the owner's word of 6 Dec; Task 2.4, a headless runaway test inside the Lightning repo, replaces them (RETHINK-261206.md) and is done: it catches the issue-111 runaway but not the 4 Dec one, and Task 2.5's six variants toward 4 Dec were all green, so Task 2.6 built a GUI-thread stall watchdog, now in the fork's `lts` and turned on by the launcher for diagnostics teams; the next laptop runaway it logs is the trigger
**Created**: 2026-11-26
**Owner**: dev
**Priority**: High

## Overview

Lightning (`org.lightning_matrix.Lightning`, Flatpak), the Matrix client the team's humans use to
watch agent teams (Plan 00254), grew to 84.7G in the busy team's instance and was killed by
systemd-oomd on 2026-11-25 at 18:08:56Z, while a quieter team's instance of the same build stayed
at 0.35G for 21 h (reported by the laptop's host seat, unchecked here). The owner's top priority
(2026-11-26): find the leak and fix it, upstream where it lives; the owner suspects teamchat's
traffic triggers a latent defect in the client.

The reported rate (about 200 MiB a minute on average) is far beyond what upstream measured per
message, so the leading suspects are a client loop that a teamchat pattern starts, or per-event
work that grows with history. [RESEARCH.md](RESEARCH.md) holds the evidence, what teamchat sends
that a human room does not, and the ranked hypotheses H1-H7 with a test for each.

A memory cap on the instance's scope (MemoryHigh 6G / MemoryMax 8G) is a separate stopgap in
another batch; this plan decides at the end whether it stays.

## Goals

- Name the mechanism that grows the busy team's Lightning, with a measurement that shows it.
- Reproduce it away from the owner's laptop, one traffic pattern at a time.
- Get it fixed upstream (an issue with evidence and a reproduction; a pull request where we can),
  and change teamchat only if teamchat's traffic is shown to be the trigger.
- A busy team's Lightning holds steady memory over a working day.

## Non-Goals

- The memory cap itself (another batch; referenced here only for the keep-or-remove decision).
- A standing fork of Lightning (Plan 00254 rejected it; a short-lived patched build only if
  upstream cannot take a fix and the owner asks).
- Changing teamchat's protocol on a guess.

## Tasks

### Phase 1: Evidence from the laptop

- [x] ✅ **Task 1.1**: Research: Lightning's stack, upstream issues, teamchat's traffic, ranked
  hypotheses, reproduction design ([RESEARCH.md](RESEARCH.md)).

- [x] ✅ **Task 1.2**: The laptop's host seat runs the read-only commands in
  [laptop-commands.md](laptop-commands.md) (build and update history, which process and which
  memory class, busy thread, growth per instance over an hour, logs, data sizes). Record the
  anonymised results in RESEARCH.md section 1 and re-rank the hypotheses. Recorded in
  RESEARCH.md 1.1. **Not collected:** the build and update history and the data sizes (the
  seat's session refuses commands naming the app id; with the owner).

- [ ] 🔄 **Task 1.3**: A read-only traffic probe (Go): a team's event counts by room, type,
  relation (thread, reply, edit), receipt and presence change, per hour, over a window, with no
  content. Run on the busy team for 25 Nov and on a quieter team for comparison.

  - **Built, not run:** `teamchat-admin team traffic --team T --since --until [--json]` (package
    `internal/teamchat/traffic`, the child op `team.traffic`). A verb of the existing admin
    program, not a new binary: the `teamchat-ctl` child already holds the admin token and the
    rooms record, so the token never reaches root or any argv. Receipts are counted as
    `teamchat.receipt` events, and membership changes as `m.room.member` events. `m.read` and
    presence are ephemeral and in no room history, so presence is not counted. Usage:
    [bus-host-commands.md](bus-host-commands.md#the-traffic-probe-counts-per-hour-task-13).
  - **Still owed:** the runs on the busy team for 25 Nov and on a quieter team, by the bus
    host's admin seat, after the teamchat play's `admin` tag installs the new binary.

- [x] ✅ **Task 1.3a**: The stall window first: the bus host's admin seat runs
  [bus-host-commands.md](bus-host-commands.md) for 25 Nov 17:00:00Z-17:15:00Z in the busy team's
  main, questions and reports rooms (event shapes only, no bodies). Name the event shape at or
  just before 17:09:12Z that could start a GUI-thread runaway (RESEARCH.md 8.1). Read, and
  re-read with every team: RESEARCH.md 8.3.

- [x] ✅ **Task 1.4**: Owner decision D1, then IaC: a per-team key `lightning_diagnostics` in an
  `agent_bus_element_teams` entry. When true, the launcher's Exec line adds
  `LIGHTNING_SCROLL_MEMORY_TRACE=1 LIGHTNING_SYNC_TRACE=100` and
  `--log-file <team>/cache/lightning-diagnostic.log` (RESEARCH.md 7.3, 7.4, 7.5; `=100` logs
  each event slower than 100 ms, since the Flathub build compiles the per-event line out). Test first in
  `src-go/internal/lightning` (`entries.go` key, `lightning.go` `execLine`) and in
  `helpers/agent_bus/element.py` (`PROFILE_KEYS`), the key in `localhost.yml.dist` and
  `docs/agent-bus.md`. Deployed by the play's `agent-bus-lightning` tag through
  `meta-deploy.bash`; on for the busy team, only on Lightning 0.10.7 or later (its `--log-file`
  cap; the laptop's version is unchecked: laptop-commands.md step 1). Built; the owner sets the
  key in host_vars and runs the queued play.

- [x] ✅ **Task 1.5**: Owner question Q20: what the incident left behind. The laptop's host seat
  runs [laptop-commands.md](laptop-commands.md) section 10 (systemd's CPU and peak accounting of
  the killed scope, Lightning's stderr in the journal or the ccy-teams log, any rolling log).
  Answer: [Q20-answer.md](Q20-answer.md). **Not collected:** the scope's CPU and peak
  accounting and the rolling log (the same refusal as Task 1.2).

- [x] ✅ **Task 1.6**: Dogfooding fault: `systemd.LaunchClient` appends a client's stderr to
  `<ccy-teams state dir>/<client>-<team>.log` with no cap or rotation. Log it as a GitHub issue
  before Task 1.4 turns tracing on. Logged: issue #429 (the fix is that issue's, not this plan's).

- [x] ✅ **Task 1.7**: Catch the trigger next time (RESEARCH.md 7.5): slow-event sync tracing in
  Task 1.4's key, and a user-level watchdog (IaC) that, when the instance's log is silent for
  60 s while its RSS climbs past a threshold, records per-thread CPU and an all-threads
  backtrace once. Lightning's own stall tracer logs only when a stall ends, so it cannot. Built:
  `agent-bus-lightning watch` (`internal/lightning/watch`, W1-W13; L17), the user service
  `agent-bus-lightning-watch`, run by the play only while a team has the key true.

- [ ] 🔄 **Task 1.8**: The owner's Q20 follow-up, 26 Nov 11:08Z (verbatim): "if we set a memory
  limit, can we have something that kills and dumps loads of useful info when it hits the
  limit? so we by definition catch it and get all the details when we need it?". A memory
  tripwire that captures everything before it kills. It extends Task 1.7's watch, which
  already finds the instance's process and appends to one capped file,
  `lightning-watchdog.log`, beside its log. The dated capture folder below is new.

  - **The limit:** a hard `MemoryMax` on the instance's own cgroup, with a trip line well below
    it and well above normal. The laptop's instances differ (journal 101655Z): the busier
    team's is about 650 MB, growing about 12 MiB/h, the other's about 410 MB, growing about
    1.8 MiB/h. So a trip line of a few GB, set per team: both values come from the team's key
    in host_vars, never hard-coded.
  - **Evidence first:** `flatpak run` moves the app into its own `app-flatpak-<id>-<pid>.scope`,
    so a limit on a wrapping scope may not follow it. Find where the process really lands, then
    set the limit on that scope (`systemctl --user set-property`) from the watch, or from the
    launcher if a launch-time property holds.
  - **On trip** (`memory.events` high, or `memory.current` past the line), before any kill, the
    watch captures into one dated folder: `smaps_rollup`, the map count with the memfd and
    QtQml mapping counts, the fd list, `/proc/<pid>/status`, each thread's state and CPU,
    Lightning's own log tail, and the last minutes of the sync and read-receipt trace lines.
  - **Then the kill, of the one pid the watch found:** SIGABRT, so systemd-coredump keeps a core
    and a backtrace, then SIGKILL after a short grace if the pid still lives. No ptrace is
    needed, so ptrace_scope stays 1 (D3). Whether the core is symbolised depends on Lightning's
    Flatpak debug extension being installed; check that and record the answer.
    - Never `flatpak kill`: it stops every instance of the app, the other team's included.
    - Never rely on SIGTERM: in the 26 Nov runaway (coordinator's host-seat report, 11:18Z) the
      spinning main thread ignored it at 27.6 GB, and only SIGKILL stopped it. A busy event
      loop never runs a graceful-quit handler, and a crash handler the app installs for
      SIGABRT could stall too, so the grace is bounded.
    - The trip line must sit well below `MemoryMax`, or the kernel's OOM kill (SIGKILL, no core)
      comes first and the capture is lost.
  - **Tell the team:** a teamchat notice to the team that the instance was caught, naming the
    folder.
  - **Acceptance:** a test trips it on a stand-in process and shows the folder and the
    coredump entry. Go, test first, in `internal/lightning/watch`.
  - **Order:** after batch 23 lands, in the batch with 00266's C.2 (batch 24). Its plain memory
    cap is pulled forward as Task 1.9.
  - **Built** (`watch` W14-W21, `lightning` L20; `element.py` checks the key): the per-team key
    `lightning_tripwire: {trip, max}` (whole M or G, max at least 1G above trip, only with
    `lightning_diagnostics: true`; the play refuses a max above `agent_bus_lightning_memory_max`).
    `apply` writes it in bytes to `lightning-tripwire.conf` in the instance's folder; the watch
    sets `MemoryMax=max` and `MemoryHigh` halfway from trip to max on the instance's own
    `app-flatpak-<id>-<n>.scope` (`systemctl --user set-property --runtime`, read back from the
    cgroup, set again whenever it differs, as after a reload). It trips when the scope's
    unreclaimable memory (`memory.stat` anon plus shmem) reaches the line, so page cache never
    trips it; MemoryHigh above the line slows the runaway while it is caught.
    The capture folder holds the parts listed above, `summary.txt`, `slow-lines.txt` (the
    `SLOW` sync trace lines of the log's last 1 MiB; Lightning has no read-receipt trace,
    RESEARCH.md 7.1, so none is captured), `end.txt` and `coredump.txt` (coredumpctl's entry
    and whether `<id>.Debug` is installed). The signals go through a pidfd checked against the
    start time; the grace is 15 s, the core-dump wait 600 s. Defaults recorded, not
    hard-coded: **3G trip, 4G max**, the plays' defaults (normal 0.41-0.65 GB, busy-day peak
    2.2 GB, 1 GB of margin under the 5G cap).
  - **Armed by default** (issue 541; the owner ruled out a host_vars edit): the v1 and v2
    plays give every Lightning team diagnostics and a 3G/4G tripwire unless its entry says
    otherwise (`lightning_diagnostics: false` turns both off, `lightning_tripwire: false` the
    tripwire alone, the team's own values win), so the watch unit is enabled wherever a
    Lightning team is declared. Each path disarms and watches only the teams it owns (its own
    launcher in place, or named by its list with no launcher of the other path), so v1 and v2
    never disarm or watch each other's instances, and a dropped team whose launcher stays is
    disarmed; a team on both lists is the v2 path's alone (watch W22, L17, L20). The v2 path
    carries the tripwire (Plan 00282 Task 1.2). Queued: the `changed-plays` entry of
    `meta-deploy.list`, which runs `play-agent-bus-element.yml` in full; then each instance is
    reopened from its launcher (issue 542 covers restarting the running ones).
  - **Owed on the laptop** (not proven here): a live trip on a stand-in or a real instance,
    showing the folder and `coredumpctl` entry; that `set-property --runtime` overrides the
    Task 1.9 prefix drop-in on a running scope; that systemd-coredump keeps a Flatpak
    process's core; whether the debug extension is installed (recorded by the first trip).
  - **Known limit:** removing the key (or turning diagnostics off) leaves a running instance's
    MemoryHigh and MemoryMax in place until that instance is closed; reopen it after the change.
    A process that survives SIGKILL makes the watch exit and, restarted, trip it again.
  - **Owner questions:** the trip and max are the play's default, 3G and 4G, per team overridable; the teamchat
    notice is still not built, for Task 1.9's reason (the desktop user holds no bus identity),
    so the notice is the desktop notification only, and a teamchat one needs the owner's
    choice of identity.

- [x] ✅ **Task 1.9**: A plain memory cap now (5 GB), ahead of 1.8's capture. **Accepted on the
  laptop, 26 Nov** (reported by the coordinating team's host seat, from its own report; not
  re-checked here): checks 3, 4 and 5 of report section 4 passed. A live stand-in was
  OOM-killed at 5G and raised the notification, which the owner confirmed. An instance started
  before the deploy picked up the cap, a normal close raised nothing, and the live repro (a long
  thread) ran under the cap. Checks 1 and 2 (the systemd version, `systemctl show` on the
  scope) were not reported separately. The teamchat notice is **deferred** by the owner's
  decision (via the coordinator, 26 Nov): not now, revisited with Task 1.8. Owner (Q20, 26 Nov 11:40Z,
  verbatim): "but for now lets also mitigate this with flatpak limits etc. I thin there's no
  reason for it to need more than 1GB so a 2GB cap is probably OK. If it could crash and
  restart automtically that would be handy, with some kind of reporting somehow so we know its
  happend. Or jsut crash and I have to restart manually woudl be OK". He also ruled out pinning
  an older Lightning build: the upstream fix is in the hands of the coordinating team's own investigation.
  The size is the owner's, revised at 11:58Z (verbatim): "on the 2.2 basis id cap at 5GB", the
  2.2 GB being the busy-day peak of the older builds with no runaway. The default is 5G.

  - **The cap:** a user systemd prefix drop-in on the app's Flatpak scopes
    (`app-flatpak-<app id>-.scope.d/`) setting `MemoryMax`, with the value from host_vars
    (default 5G), installed by the play that installs the Lightning watch. Every instance gets
    it, whichever team launched it. The host seat checks on the laptop that systemd applies a
    prefix drop-in to these transient scopes.
  - **The notice:** when the kernel kills an instance at the cap, the team is told: a teamchat
    notice naming the instance and the time, plus a desktop notification. The exact source
    (the scope's `oom-kill` result, or the watch seeing the pid gone with the slice's
    `memory.events` oom_kill count risen) is chosen test first.
  - **No automatic restart:** the owner accepts a manual one, and an automatic one would hide a
    runaway loop.
  - **Acceptance:** the drop-in is in place on the laptop, `systemctl --user show` on a running
    instance's scope reports the cap, and a stand-in kill produces the notice.
  - **Order:** its own CI build after batch 23 lands, ahead of batch 24.
  - **Built** (report `subagent-reports/261126-task-1-9.md`): the play's `agent-bus-lightning` tag
    places `app-flatpak-<app id>-.scope.d/agent-bus-memory-cap.conf` (`MemoryMax`, `MemorySwapMax=0`
    so zram cannot stretch it, `OnFailure=agent-bus-lightning-capped@%n.service`), the app id read
    from the Matrix client list; `agent_bus_lightning_memory_max` (home-level, default 5G, `false`
    removes it) is checked before anything is installed. On for every host that runs the play,
    not gated like `lightning_diagnostics`. The notice is the oneshot user unit
    `agent-bus-lightning-capped@.service`: a critical desktop notification naming the scope.
    The teamchat notice is not built (the desktop user holds no bus identity, so it cannot
    post); deferred to Task 1.8, as above.

### Phase 2: Reproduce

- [x] ✅ **Task 2.1**: A load generator (Go, `src-go/`): N agent accounts and a human on a test team
  made by the real rooms engine on Tuwunel (`tuwunelhs`), sending through `proto.Composer`; one
  switch and rate per pattern (pings with thread answers, question threads, notices, reports,
  `m.read` receipts, presence flaps, big bodies), and a replay of Task 1.3's counts. Unit tests on
  `fakehs`.
  - **Built:** `teamchat-loadgen setup|run` (`cmd/teamchat-loadgen`, `internal/teamchat/loadgen`,
    LG1-LG8 in its package doc), run from the checkout, never deployed: a command of its own, not
    a verb of `teamchat-admin`, which ships to bus hosts with admin authority. The target is
    explicit (`--homeserver`, `--server-name`) and refused unless the name is under `.test`
    (RFC 6761), the URL plain http to a loopback IP, and the server's registration answer is on
    that name. The replay reads the probe's JSON (`traffic.FromJSON`). Its round-trip test reads
    the generated rooms back with the probe. The `tuwunel`-tagged test is built, linted and
    rule-checked but **not run** (no Tuwunel binary in the container). Report:
    `subagent-reports/261126-task-2-1-loadgen.md`.
- [x] ⏭️ **Tasks 2.2 and 2.3 dropped** (owner, 6 Dec: "lab stuff can't be human gatges or need
  human sign in. Find another strategy"). Their guest is down (repro-down, 5 Dec). Kept below
  as the record of what was built. Upstream's fix for the runaway (lightning-matrix/lightning
  issue 111, commit `4189a7b3`) was built and run on the laptop from 2 Dec, and the runaway
  came back on it on 4 Dec (issue 541): see [RETHINK-261206.md](RETHINK-261206.md).
- [x] ✅ **Task 2.4**: A headless "thread runaway" stress test in the Lightning fork, built by
  its repository's seat: MockBackend with teamchat-shaped threads and the 25 Nov and 4 Dec event
  shapes; an in-flight GUI-stall watchdog and an anon-memory bound; offscreen and under Xvfb in
  the fork's Fedora 44 CI; proven red on a commit before `4189a7b3`, then run on `58b90b7e` and
  on current `lts`. No human step. Design: RETHINK-261206.md section 3.
  - **Result (7 Dec):** runs on the home self-hosted runners (private repos may not use hosted
    ones). Red on `4189a7b3^` in both tiers, but only for a case that feeds upstream's ten-row
    reproducer verbatim (a followed thread with tall image rows never comes to rest); the
    teamchat-shaped stress case alone was green there. Green on `58b90b7e` and current `lts`.
  - **So:** the test guards against the issue-111 runaway, and **does not reproduce the 4 Dec
    runaway** ([issue 541](https://github.com/LongTermSupport/fedora-desktop/issues/541)), which ran on `58b90b7e`. The fork's run file lists the shapes fed and
    the candidates not yet fed.
- [x] ✅ **Task 2.5**: Variants toward the 4 Dec runaway, one case each, run on `58b90b7e` first
  and kept when red: tall images in the last rows while following; images arriving live as the
  newest rows with dimensions changing after load; edits that change a row's height; reactions
  and receipts growing a row; a thread opened while replies stream in (the second 4 Dec crash
  died about 8 s after a thread open); the panel resized or hidden mid-stream. Built by the
  fork's seat. Acceptance: a case red on `58b90b7e`, or every candidate run and recorded green.
  - **Result (7 Dec):** all six green on `58b90b7e` and on `4189a7b3^`, in both tiers; dropped.
    On `58b90b7e` the log gives only totals; the record infers all cases ran from the source and
    the wall time. The ten-row case stays red on `4189a7b3^` and is the only variant kept, beside
    the first stress scenario. None reproduces the 4 Dec runaway
    ([issue 541](https://github.com/LongTermSupport/fedora-desktop/issues/541)). The fork's seat reads the issue-111 trigger as tall images at the start of the
    loaded set while the viewport follows the end, which `4189a7b3` fixed, so 4 Dec has another
    trigger: Task 2.6 is how it is caught. Record: the fork's
    `docs/thread-runaway-stress-20261207.md`.
- [x] ✅ **Task 2.6**: A GUI-thread stall watchdog in the fork, off by default and on under the
  diagnostics environment: a helper thread that notices the event loop stalled for N seconds and
  logs the stall before memory runs away (the request
  [issue 541](https://github.com/LongTermSupport/fedora-desktop/issues/541) makes upstream). It turns the next real runaway on the laptop into its trigger,
  which no test guess can. Acceptance: a unit test drives a deliberate stall and sees the stall
  logged and the resume line say whether JavaScript was running; the launcher's diagnostics
  environment turns it on.
  - **No JS stack:** Qt 6.11 unwinds an interrupted engine with no exception object, so the
    public API gives no stack (the fork's probe printed an empty one), and reading it from the
    watchdog thread would be a data race. The dump logs the stall and interrupts running
    JavaScript; a second line says it resumed N ms after the interrupt (JavaScript was running)
    or ended on its own or is still stalled (not JavaScript).
  - **Result (7 Dec):** merged into the fork's `lts` at `95ca377b` (signed; three independent
    reviews, the last approving). On CI before the merge, whose only later change is a comment,
    the gui-stall-dump test's five cases passed, and the stress test in both tiers. The launcher sets `LIGHTNING_GUI_STALL_TRACE=1000` for
    diagnostics teams (`src-go/internal/lightning`), and **not** `LIGHTNING_GUI_STALL_DUMP`
    (decision of 8 Dec, in the journal): the dump's interrupt calls
    `QJSEngine::setInterrupted(true)`, and while it holds every JavaScript evaluation aborts, so
    on the laptop a long stall left thousands of binding errors, an emptied main timeline and
    some process deaths. The dump turned a stall into a wrecked or dead window; the stall itself
    is separate and still open. Not run
    on the merged `lts`: the full build and test, flatpak, resync. The laptop runs it once a
    build with the watchdog is installed there. Record: the fork's `docs/gui-stall-dump.md`.
- [ ] ⏭️ **Task 2.2 (dropped)**: Lightning from Flathub in the VM lab (or a headless nested compositor with a
  D-Bus session and a Secret Service), signed in to the test team; a sampler writing RSS, PSS,
  `memory.stat`, CPU time and cumulative event counts every 30 s.
  - **Up once; waits for the owner's sign-in.** The owner chose the laptop's VM lab (5 Dec, the
    recommended option). `repro-up.bash` (`repro.bash up`; a meta-deploy script entry takes no
    words) passed on the laptop on 5 Dec: every leg OK, Lightning 0.10.7 from Flathub running
    under Xvfb, the test team on the guest's Tuwunel, the keyring unlocked. Not signed in: the
    owner is away until next week, so `repro-down.bash` is queued to stop the guest meanwhile,
    and `repro-up.bash` brings it back for the sign-in. `repro.bash up|sample|status|fetch|down`
    in this folder, prompting nothing, with `_repro.inc.bash` (its legs) and `repro-guest.bash`
    (what runs in the guest). The guest is a VM-lab member (`vmtest member-up lightning-repro server-fast`, driven by `member-ssh`), so no second VM tool: in it, the pinned Tuwunel
    (`tuwunel.pin`, sha256 checked) on its loopback as `repro.test`, the test team made by
    `teamchat-loadgen setup`, Xvfb with openbox, gnome-keyring as the Secret Service, x11vnc on
    the guest's loopback, and Flathub's Lightning with the diagnostics traces and log of L16.
    The sampler is the loadgen's `sample` verb (LG10-LG15, test first on fake `/proc` and
    cgroup trees): one CSV row every 30 s; `run --tally-file` (LG9) gives it the run's
    cumulative events. Nothing starts on the host that builds it but the guest.
  - **Not automatic: the sign-in.** Lightning's `LIGHTNING_TEST_*` variables sign in only its
    smoke harness, so `up` ends with one human login over VNC (an SSH tunnel with the lab key);
    the account is in `sign-in.txt` (0600) in the run's log folder. `sample` is refused until
    Lightning holds the account (L15's folder).
  - **Owed on the host Q60 names:** the first `up` (the package names, the keyring unlocked
    with an empty password and the Flatpak under Xvfb are unchecked), the sign-in, `sample`.
    Xvfb is X11, not the laptop's Wayland session, and its window focus is openbox's.
- [ ] ⏭️ **Task 2.3 (dropped)**: First, replay Task 1.3a's window (its event shapes in order and spacing)
  with a thread panel open, then the rest of the busy day. First candidates (RESEARCH.md 8.3):
  the questions-room thread post at 17:06:16Z, its read-state marking, and the 7.6 KB reply just
  before it; then the deferred-work arm: replay the window, then (a) an idle trim at once
  against (b) trims suppressed. Confirmed only when the event loop stops
  (the 300 s timers go silent) and the JS heap climbs, as on the laptop.

### Phase 3: Isolate

- [ ] ⬜ **Task 3.1**: One pattern at a time (RESEARCH.md 5.2 arms), each with the window focused,
  unfocused and a thread panel open; growth against events (H2) and against time with traffic
  stopped (H1).
- [ ] ⬜ **Task 3.2**: Profile the triggering arm: heaptrack on a source build (or the Flatpak's
  `--devel` SDK), Qt's QML GC statistics, `LIGHTNING_RUST_LOG`; name the allocation site.
- [ ] ⬜ **Task 3.3**: Audit the QML the trigger points at (0.10.7's thread panel, edit following,
  `MessageDragSelection.qml`) for an unbounded loop or a re-entrant model or signal cycle (H8).

### Phase 4: Fix upstream

- [ ] ⬜ **Task 4.1**: Search upstream again, then file the issue on `lightning-matrix/lightning`
  with the measurements, the memory class, the triggering pattern and the generator to run it;
  link it here and in Plan 00254 Task 2.7.
- [ ] ⬜ **Task 4.2**: A pull request with a failing test first, where the cause is in code we can
  reach (Plan 00254's build-test route, extended with Rust if needed).
- [ ] ⬜ **Task 4.3**: The fix reaches a release on Flathub (the play updates Lightning each run).

### Phase 5: teamchat's side (only if teamchat's traffic is shown to be the trigger)

- [ ] ⬜ **Task 5.1**: Change the triggering pattern in teamchat (for example fewer threads in main,
  fewer receipts, no presence flaps), as its own design note and Defence Before Fix, with the
  reproduction as the test; check Plan 00267's `teamchat.receipt` events against it before they go
  live.

### Phase 6: Verify live and decide the cap

- [ ] ⬜ **Task 6.1**: The reproduction holds steady memory on the fixed build (and the teamchat
  change, if any).
- [ ] ⬜ **Task 6.2**: The busy team's instance on the laptop over a working day: growth sampled with
  laptop-commands.md step 6. PASS, FAIL or NOT TESTED.
- [ ] ⬜ **Task 6.3**: Owner decision D2: keep or remove the stopgap cap.
- [ ] ⬜ **Task 6.4**: Run the `qa-reviewer` agent over the plan's diff; resolve its findings.

## Owner decisions

| ID  | Question                                                                                                                      | Recommendation                                                                         |
| --- | ----------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------- |
| D1  | Launch the busy team's Lightning with its traces and a log file?                                                              | Yes, Task 1.4's memory tracing                                                         |
| D2  | Keep the memory cap once the fix is verified?                                                                                 | Decide after Task 6.2                                                                  |
| D3  | Where `kernel.yama.ptrace_scope` is 1 (play-self-update.yml), lower it while tracing, so the watchdog's backtrace can attach? | No: it guards the become password; the per-thread lines still record (RESEARCH.md 7.5) |

## Dependencies

- Plan 00254 (Lightning as the default team client): the launcher, the per-team instances, the
  upstream relationship and its build-test route. This plan does not change 00254's tasks.
- Plan 00267 (lossless delivery): its `teamchat.receipt` events add reports-room traffic; Task 5.1
  checks them.
- Plan 00181 (ccy session limits) covers containers, not desktop clients: no overlap.

## Success Criteria

- [ ] The mechanism is named and shown by a measurement, on the laptop or in the reproduction.
- [ ] An upstream issue (and a pull request where we could) carries the evidence; a release
  carries the fix.
- [ ] A busy team's Lightning stays within a steady band over a working day on the laptop.
- [ ] Any teamchat change is tested by the reproduction.

## Delivery & Milestones

<!-- Curated milestones + delivery commit hashes only (git is the SSoT for
     "when" — do not add dates). The blow-by-blow activity log lives in
     JOURNAL/00268-Journal-YY-MM-DD.md — see CLAUDE/PlanJournalling.md. -->

- Research and plan (this plan's first commit).
