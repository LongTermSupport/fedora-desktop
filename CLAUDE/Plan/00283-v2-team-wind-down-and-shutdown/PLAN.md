# Plan 00283: v2 team wind down and shutdown

**Status**: In Progress (Phase 2 built; Phase 3 under way; D1-D3 decided by the coordinator, D4-D7 open for the owner)
**Created**: 2026-12-02
**Owner**: dev
**Priority**: High

## Overview

Two GitHub issues ask for one capability. fedora-desktop#291: a team coordinator winds a member
down (clears its decks, reports ready, is compacted). fedora-desktop#290: before a planned reboot
every session compacts while its cache is warm. #290's machine-local half is built
(`ccy-sessions wind-down`, called by the self-update cycle; `set-going` no longer compacts). What is
missing is the **team** half, on every machine, under v2.

The owner's words, verbatim:

- "the coordinator shodl be able to trigger a wind down which means that every seat shouydl cancel
  its crons and do full comit push tidyup , journal, plan updates etc and then once all clean and
  done a compact. It can then sit idle until the team is in use again, or maybe seats can be fully
  stood down"
- "the ccy-session wind down approach worked for sessions on [the dev VM], but laptop level sessions
  were not wound down. Goal is full team wind down with option to shut down as well maybe as
  separate verb - shut down implying wind down then exit"

Today `ccy-sessions wind-down` compacts every live ccy session of **one machine** and asks no
session to tidy anything. `ccy-teams wind-down <team>` types the tidy-up instruction and the
compact, but for a **v1** team only (it refuses a v2 team; lts-agentic-ccy#65 is about a machine that runs
only a v2 team's seats not seeing the team, and about the refusal it should then give; Plan 00282
removes v1). `ccy-teams shutdown <team>` reaches a v2 team's ccy and LXC seats
**on the machine it runs on** only. Nothing reaches a seat on another machine, which is why the
laptop's sessions were missed: a command run on one machine cannot type into another's tmux.

The design in [DESIGN.md](DESIGN.md) makes the **room** the way across machines, as it already is
for every other thing a team does: the coordinator sends a closed-verb ping, each seat tidies and
answers, and a machine-local step (code, not the model) compacts the seats on that machine once
they have answered. Shut down is the same flow ending in `/exit` instead of idle.

## Goals

- One coordinator action winds down every seat of a v2 team on every machine (host, podman, LXC,
  laptop): each cancels its crons, commits, pushes, journals and updates its plans, starts nothing
  new, answers, and is then compacted. The compact is typed by code, not left to the model.
- The coordinator sees one report: per seat, clean and compacted, clean but not compacted (and
  why), not clean (and what is left), no answer, or offline.
- A wound-down seat idles until the team is used again, and its crons do not come back by
  themselves meanwhile.
- A separate shut-down action does the wind-down and then exits each session, keeping the record
  so a restore brings the seat back.
- The same flow is the one the planned-reboot path can call for a whole team, so #290 and #291 have
  one per-session step.

## Non-Goals

- v1 (agent-bus) teams: v1 is being removed (Plan 00282). Nothing here is built for it.
- Idle detection: nothing measures idleness (Plan 00256's scope decision). The wind-down is asked
  for.
- Changing the compose-services stand-down (Plan 00256). This plan leaves a hook for it (D6).
- Waking a seat when a message arrives for a stood-down one (Plan 00256 non-goal).

## Tasks

### Phase 1: settle the facts the design leans on

- [ ] ⬜ **Task 1.1**: Prove, with a probe in the plan folder, which machines have a deterministic
  machine-local component that can act on a room event (a unit, the keeper, the link) and which
  have only seats. DESIGN.md section 5 is written for the answer "only the seats' keepers, which
  run inside the container or the session's own process".
- [ ] ⬜ **Task 1.2**: Establish how a host `cc` session on a laptop is started and found: in
  ccy's tmux, in another tmux, or in a bare terminal. `sessclose` types into a tmux pane; a
  session in a bare terminal cannot be compacted by code (D3).
- [ ] ⬜ **Task 1.3**: Read the hooks-daemon's persistent-cron assertor and session modes
  (`CLAUDE/core/SessionModes.core.md`, the modes' home) and state exactly what a wound-down mode would suppress and what ends
  it (D4). The daemon is a vendored upstream: a change there is an upstream issue, not an edit.
- [ ] ⬜ **Task 1.4**: Confirm what lts-agentic-ccy#65 (v2 team seen on a machine with seats only) and Plan 00282
  port 1 (wind-down on v2) already cover, so this plan owns the verbs and the cross-machine step
  and does not rebuild the machine-local seat finding. Plan 00282 Task 2.1 (port 1) and this
  plan's Task 3.3 both replace the v2 refusal in `ccy-teams wind-down`: settle with that plan's
  owner that 00282 takes the machine-local reuse of `resolveV2Host`/`resolveV2Lxc` and this plan
  takes the verbs and the cross-machine step, so the refusal is replaced once.

### Phase 2: the protocol (needs D1, D2)

- [x] ✅ **Task 2.1** (also in the protocol document's 8.1 and 11.1 tables): the new closed verbs `wind-down` and `shut-down` in
  `tc/proto`'s verb table (coordinator-only, no reference, answer expected), the new limit
  `wind_down_ack_timeout_s` (default 1800, bounds 60 to 7200) and each verb's fixed authority
  sentence, tests first. Addressing "every member" needed no new rule: a ping goes to the
  addressable (non-parked) coordinators and workers it names, as any ping does, and a test sends
  both verbs through the engine. A wind-down ping is coalesced like any non-halt ping (only
  `halt` skips the window); it is not urgent. The mirrored tables in `internal/bus/seat/member.go` and
  `internal/pingbus/statusline/member.go` are v1's own limit set (they carry `wait_timeout_s`,
  which v2 has not), so they gain nothing.
- [x] ✅ **Task 2.2**: The receiving side: the PING envelope's authority sentence for each verb
  (what the seat is told to do, in the fixed words of the verb), tested in `envelope_test.go`.
  The answer forms (`done`, `blocked`) and the TIMEOUT notice for a seat that never answers are
  the generic ones, driven by the verb's deadline, so they needed no change.
- [x] ✅ **Task 2.3** (reduced): the coordinator sends the verbs with the existing
  `teamchat ping wind-down --to <members>` (and `shut-down`), which `help ping` now lists from the
  verb table; the answers and TIMEOUT notices are its report. A fan-out command that waits and
  prints one line per seat is not built in teamchat: the report belongs to the owner's local entry
  (Task 3.3), which also knows the machine-local result, so it is built once there.

### Phase 3: the machine-local step (needs D2, D3)

- [x] ✅ **Task 3.1**: `ccy-sessions wind-down --team <team>`: the machine's compact limited to
  the live sessions whose record's `--teams` joins a seat of the team (the same reading
  `ccy-teams` uses), through `sessclose.CompactAll`; the others are neither compacted nor listed.
  It leaves out the session that runs it. The machine's host seat starts it after its
  team-mates there have answered (D2, in the verbs' authority sentence); the command itself
  only compacts.
- [ ] ⬜ **Task 3.2** (waits for Plan 00282 Task 2.1): LXC seats on the machine: the same step
  through `lxc-attach`, as `shutdown`'s v2 LXC resolver does. Task 3.1's `--team` reaches the
  sessions on ccy's tmux of this machine only; an LXC seat's session is inside its container, so
  it is not compacted until this task lands. Task 1.4 proposes that 00282 takes the machine-local reuse
  of `resolveV2Host` and `resolveV2Lxc`, so building it here as well would replace the refusal
  twice; it is left for that plan's owner to settle.
- [ ] ⬜ **Task 3.3** (waits for Plan 00282 Task 2.1, as 3.2): `ccy-teams wind-down <team>` and `ccy-teams shutdown <team>` for a v2 team
  become the owner's local entry to the same flow (replacing the v1 refusal), and say which
  machines they did not reach. This is where the one report is built (moved from Task 2.3): it
  prints per seat clean and compacted, clean but not compacted (and why), not clean (what is
  left), no answer, or offline, from the answers and TIMEOUT notices the room holds and the
  machine-local result of Task 3.1.
- [ ] ⬜ **Task 3.4** (stopped: needs D5): Shut down: the same step with `/exit` after the
  compact (`sessclose.Close`), record kept (D5). Not built until the owner decides whether a
  shut-down keeps the restore record.

### Phase 4: crons, idle state and wake (needs D4)

- [ ] ⬜ **Task 4.1** (stopped: needs D4, upstream-or-project choice): Cancelling crons survives the compact and the next session start: a
  wound-down state that the cron assertor reads. Built where D4 decides (project handler, or an
  upstream hooks-daemon issue).
- [ ] ⬜ **Task 4.2**: What ends the state (a human message, a coordinator ping) and what a seat
  does first on waking (read its journal and plan).

### Phase 5: skill, docs, acceptance

- [x] ✅ **Task 5.1** (for the verbs built so far): the coordinator skill and the member skill carry
  the procedure; the member skill carries the fixed wind-down checklist (crons, commit, push,
  journal, plan updates) and what an answer takes as its reference. The skills change again when
  the machine-local step's trigger (D2) is built out.
- [x] ✅ **Task 5.2** (for what is built): `docs/ccy.md` describes `ccy-sessions wind-down --team`, the protocol document's tables carry the verbs and the limit, and each ccy change has
  its changelog entry and version bump. The rest follows the tasks still open.
- [ ] ⬜ **Task 5.3**: Acceptance on a real two-machine team: a wind-down reaches the seat on the
  second machine; a shut-down ends it and a restore brings it back. Run by a host agent through
  `meta-deploy.bash` where it needs the host.

## Where the build stopped

Built and tested: the two verbs, their limit and authority sentences, the protocol document's
rows, the skills' procedure, and `ccy-sessions wind-down --team` (Phases 2 and 3.1, Tasks 5.1 and
5.2 for these). Stopped, with the reason each:

- Task 3.4 (shut-down's exit) needs D5; Phase 4 (crons stay off) needs D4. Both are the owner's.
- Tasks 3.2 and 3.3 reuse Plan 00282's Task 2.1 resolvers and wait for that plan's owner (Task 1.4).
- Task 1.1 to 1.3 (probes: a machine-local component, bare-terminal sessions, the cron assertor)
  are facts to establish on a real machine and are not built unattended.
- Task 5.3 (acceptance on a real two-machine team) needs the host and the laptop.

## Open decisions for the owner

Each has a recommendation in DESIGN.md section 7. D1 to D3 are **decided by the coordinator on
the recommended answer, so the build can proceed unattended; the owner can reverse any of them**.
Nothing that needs D4 to D7 is built until the owner answers them.

- **D1 (decided by the coordinator, reversible)**: two separate closed verbs, `wind-down` and
  `shut-down` (the owner said "maybe as separate verb").
- **D2 (decided by the coordinator, reversible)**: on a machine where the seats cannot reach the
  tmux, the machine's host seat runs `ccy-sessions wind-down --team <team>` once its team-mates
  there have answered; no new service. The per-machine service stays the alternative.
- **D3 (decided by the coordinator, reversible)**: a session in a bare terminal, outside any
  tmux, tidies up and answers, and is reported "clean, not compacted: no tmux pane"; ccy's tmux
  is not required for every seat.
- **D4**: Where "wound down" lives so crons stay off: a hooks-daemon session mode (upstream
  change) or a project handler of this repository.
- **D5**: Does shut-down keep the restore record (recommended, so a restore brings the seat back)
  or retire the seat?
- **D6**: Does a shut-down also stop the seat's compose services (Plan 00256's end state)?
- **D7**: What a coordinator does about a seat that never answers: proceed and report it
  (recommended), or hold the whole compact until a human decides.

## Related plans

A search of the plan tree found these neighbours; none is the same deliverable, because none
winds down a seat on another machine.

- **Plan 00203** (In Progress): the host-local team wind-down, shut-down, compact and resume of
  `ccy-teams`. This plan reuses its per-session steps and adds the cross-machine ask.
- **Plan 00257** (In Progress): its Task B.13 closes every seat of a team with `/compact` then
  `/exit` on the local host, the local half of this plan's shut-down.
- **Plan 00135** (In Progress): the warning before a reboot and the restore of sessions
  after it. The pre-reboot compact itself is #290's `ccy-sessions wind-down`, which no plan
  owns.
- **Plan 00256** (Dormant): the idle stand-down; its end state is inside this plan's shut-down,
  and it names the #290 and #291 wind-down as its trigger.
- **Plan 00266** (In Progress): restores LXC seats after a reboot, which D5's restore relies on.
- **Plan 00282** (v1 removal): its ports 1 and 2 (wind-down and restart on v2) point here for
  design; Task 1.4 splits the work between the two.

## Success Criteria

- [ ] A wind-down sent by the coordinator reaches every v2 seat on at least two machines, one of
  them not the coordinator's, and the report names each seat's outcome.
- [ ] A seat's crons are gone and stay gone after its compact and a session restart.
- [ ] A shut-down ends every session and a restore brings the same seats back.
- [ ] Every new verb, limit and refusal has a test written first, and the protocol document and
  `teamchat help` state them.

## Delivery & Milestones

- Plan drafted and fact-checked.
- Phase 2 (verbs, limit, authority sentences, doc tables): built and reviewed.
- Phase 3: Task 3.1 built; 3.2 to 3.4 next.
