# Plan 00194: Agent bus messages delivered live into a ccy session

**Status**: Cancelled: v1 bus. Its remaining tasks were moved to v2, where the teamchat link delivers messages live
#119 (plugin API 1.1), and are then specified on agent-bus v2 (Plan 00209 D4); nobody here
can unblock them. [delivery-acceptance.bash](delivery-acceptance.bash) passed on the host
on 27-10-26 (H1-H6, 2.0d, 2.0f, E16, C1). H7 is not applicable: no launch omits
`crossSessionInbound: accept`, so no session refuses a delivery (decided 2026-10-28,
questions-room Q2 closed: the coordinator's default stood in the unblocking list the owner
answered "all recommended"). Success criterion step 5, the
lifecycle-restart baseline for Task 2.0e, was recorded on the host at F44 fe894347c. Task 1.2
is superseded.
**Created**: 2026-10-14
**Owner**: joseph
**Priority**: High

## Overview

A ccy session launched into a team (`ccy --teams`) is told its seat at session start by the
pingbus Claude Code plugin, and `pingbus watch`, started detached by that plugin, is meant to
wake an idle session when a ping or a team message arrives. What reaches the agent is a
count ("agent-bus: N pending"), by design (Plan 00161: hook output carries fixed templates
and counts only); the agent then has to run `pingbus` to read the messages.

The owner wants messages to arrive in the session in real time, with the agent doing
nothing: something running beside the session delivers them. The hooks daemon's ccy
supervisor already takes ccy-specific plugins (`ccy_lifecycle.py`, shipped in the image) and
injects at idle points, which is what that mechanism was built for. This plan designs and
builds a ccy supervisor plugin that delivers the team's traffic into the session as it
arrives, without weakening the bus's trust model: a human's message in the room is an
instruction, another agent's text is a colleague's note to weigh, never one to obey.

## Goals

- A team message or ping reaches a ccy session within seconds, busy or idle, as text the
  agent reads without running anything. The supervisor types it at once and Claude Code
  queues it during a turn; the one wait is a half-typed line in the input box.
- Human text and agent text stay distinguishable to the receiving agent, as the protocol
  requires; nothing an agent sends gains the authority of the human at the keyboard.
- One delivery path, fail fast: every kind is typed by the supervisor in one envelope. The
  Claude Code inbox socket is not used, and a `--teams` launch without a relay-capable
  supervisor refuses to start. The supervisor plugin owns `pingbus watch`.
- Harness-agnostic team: the bus (room, `pingbus` CLI, kinds, envelope) is defined by
  pingbus; delivery into a session is a thin per-harness adapter.
- Note: Plan 00209 D4 defers relay mode; when hooks-daemon #119 ships, Tasks 2.1, 2.1b and
  2.2 are specified against v2, not on the Python relay.

## Non-Goals

- cc sessions on the host (not supervised by the ccy supervisor); they keep the current wake.
- Changing the bus protocol's message types.

## Tasks

### Phase 1: Design

- [x] ✅ **Task 1.1**: Establish what works today on a real ccy team session (seat told at
  start; does `pingbus watch` run and wake an idle session; how a human's Element message
  reaches the agent) and write `DESIGN.md`: the supervisor plugin API (as the installed
  hooks daemon defines it), how the plugin gets the session's messages (the inbox, the
  watcher, or the bundle directly), what it injects and how it is framed per sender kind,
  rate and size limits, the failure modes, and how it is tested without a live homeserver.
  Done: [DESIGN.md](DESIGN.md), with the owner's decisions of 2026-10-14 recorded in its
  section 0. It needs hooks-daemon plugin API 1.1 (API 1.0 cannot type text, and types only
  at idle); decision G is filed as
  [claude-code-hooks-daemon#119](https://github.com/Edmonds-Commerce-Limited/claude-code-hooks-daemon/issues/119).
- [ ] ❌ **Task 1.2**: Superseded. The owner gave decisions A-G (DESIGN.md section 0), and
  everything built since follows them. The part a formal agreement would still settle, the
  relay design, is overtaken by Plan 00209 D4 (relay mode deferred to v2; Tasks 2.1, 2.1b and
  2.2 are specified on v2 when #119 ships), so nothing is built against it and no tick is
  waited for. Closed this way as a coordinator default, changeable by the owner. (Was: the
  owner agrees the design. The relay code (`relay.py`, `sentlog.py`, the relay `PostToolUse`
  hook) already ships in image 2.56 and is inert until a launch sets
  `PINGBUS_DELIVERY=relay`.)

### Phase 2: Build

- [x] ✅ **Task 2.0**: The pingbus side of relay delivery, which needs no hooks-daemon API,
  test first. `PINGBUS_DELIVERY=relay` (set by the launch only) switches `pingbus watch` to
  spool each re-fetched, re-validated item as a line for the plugin (`relay/spool/…`),
  consuming it only on the plugin's confirmation (`relay/relayed/…`), withdrawn when `recv`
  reads it first, with no socket write and `relay=stalled` after 120 s; `pingbus status`
  shows `relay=on|stalled|off`; `send` and `say` log to `sent.jsonl`; the hooks echo it as
  the `SENT` `systemMessage` (`hook post-tool`, and the Stop drain), count only unspooled
  items, do not block Stop on pending items and spawn no watcher; unset, nothing changes.
  The spool line format is DESIGN.md section 6. Modules `relay.py` and `sentlog.py` under
  `helpers/pingbus/`. Not yet done, by design, because they land with Task 2.1: the plugin's
  `settings.json` `crossSessionInbound`, the entrypoint, the launcher, the skill's envelope
  text. Integrated with Task 2.0b on branch `feat/agent-bus-presence`, which carries the
  one container bump (2.56, CCY 3.98.0) for both; in relay mode the goodbye is still sent
  and is not entered in the sent log or spool (tests `GoodbyeRelayTest` and
  `SentLogTest.test_the_goodbye_in_relay_mode_is_posted_and_is_not_a_delivery_to_self`).
- [x] ✅ **Task 2.0b**: Goodbye on session end. The owner: "when shutting down a ccy
  session, there should be a goodbye message sent as final message from the agent." Sent by
  pingbus from the plugin's `SessionEnd` hook, as a fixed-template plain room text from the
  seat's member (`<handle> left the team: session ended (<reason>)`, reason from the closed
  set `exit`, `logout`, `other`), not written by the model. Once per session, never on
  `/clear` or `/resume`, capped at 4 s, a failure is one stderr line. Test first. Docs:
  `docs/agent-bus-protocol.md`, `docs/agent-bus.md`. Rationale: JOURNAL of the day.
  Integrated with Task 2.0 on `feat/agent-bus-presence` (plugin 1.1.0, container 2.56). Host
  run for the image: `play-claude-yolo.yml` (meta-deploy note, queued by the coordinator at
  merge); the goodbye reaches ccy sessions only after the image rebuild.
- [x] ✅ **Task 2.0c**: Inject the message itself through today's inbox socket (the owner's
  decision of 2026-10-15, journal 17:10), until Task 2.1 can replace it: a nonce-marked
  envelope with kind and sender from pingbus, the body as escaped data capped after escaping
  (the rest in `pingbus history`), a flood limit per agent sender, delivered once, a held
  delivery detected from the transcript. Spec: [SPEC-inject.md](SPEC-inject.md), amended
  after Fable's review. Branch `feat/bus-inject-message`. Built test first (modules
  `envelope.py` and `inject.py`, the watcher, the hooks, the skill, plugin 1.2.0, container
  2.63, CCY 3.98.8; Plan 00161's M2 checks read deliveries). Reviewed, merged into F44 and
  deployed: every ccy session now receives `agent-bus delivery` envelopes. The host checks are
  built, test first, on branch `feat/00194-test-human-sender`: the scripted test human
  [bus_human.py](bus_human.py) (a team human declared for testing, never the owner's account;
  its password from `agent-bus human password` on stdin; posts as Element does through
  pingbus's own `matrix.Client`; also serves Plan 00211's thread reply and edit), and
  [delivery-acceptance.bash](delivery-acceptance.bash) on the goodbye acceptance's throwaway
  teams, judged by [delivery_check.py](delivery_check.py) from the session's transcript, pane
  (`capture-pane`), `pingbus status` and watch log. Left: its host run (meta-deploy) for
  H1-H6, then H7 by hand (no launch omits `crossSessionInbound: accept`; the run prints the
  step and exits 2). It proves the server-side path and the envelope, not Element's rendering.
  Report: [261026-test-human-sender.md](subagent-reports/261026-test-human-sender.md). Two host
  runs stopped in set-up, on live-path faults `--fake` never ran. Every live leg was then
  audited against agent-bus and pingbus, and five faults are fixed (the peer is now a take of
  its own). `--fake` now rehearses the set-up's readers and each seat take:
  [261026-live-path-audit.md](subagent-reports/261026-live-path-audit.md). Host, 27-10-26 at
  f9073ce05: H1, H6, H5, H4, H3, H2, E16 and C1 PASS; H7 COULD NOT ESTABLISH, and is not
  applicable (decided 2026-10-28, Q2 closed; above).
- [x] ✅ **Task 2.0d**: The watcher survives a homeserver restart and is supervised
  (SPEC-inject E25, E26; Plan 00203's audit F1 and F2). Built test first on branch
  `fix/watcher-survives-homeserver-restart` (container 2.67, CCY 3.98.12); reviewed, merged
  into F44 (4cdd2d3b) and deployed by later `play-claude-yolo.yml` and `play-agent-bus.yml`
  runs. Left, for the host agent: the host run of `delivery-acceptance.bash` (meta-deploy;
  sudo at the run), whose check 2.0d restarts a throwaway team's homeserver under the idle
  session, waits for the watcher's "syncs again" and posts as the test human. Host, 27-10-26
  at f9073ce05: PASS.
- [ ] ❌ **Task 2.0e**: Specified in Plan 00209 Task 3.1 (SPEC-n3 RS1-RS3), built in Task 3.2
  and turned on with Task 4.2; the switch is CMD's exit 75 alone, so hooks-daemon #127 no
  longer gates it. (Was: A scheduled restart posts nothing (Fable's review of
  `fix/goodbye-ctrl-c`, 3b). Today a lifecycle restart (maximum age, or the relaunch after a
  first join) posts `left the team: session ended (exit)` and the session re-joins seconds
  later, which a coordinator may act on. The gap: at SessionEnd nothing says "restart". The
  supervisor (daemon-owned) types `/exit` and writes `restart-request.json` only once Claude
  Code has exited; the hook's `reason` is the same as for `/exit`; a marker written by
  `ccy_lifecycle.py` when it returns `ExitForRestart` is not reliable, because the
  supervisor may refuse the request (no single session id) or abandon it after 30 s, and the
  marker would then silence a real exit. To close it: the supervisor records the request
  (or exports a marker path) before it types `/exit` and clears it when it abandons one, an
  upstream hooks-daemon change, filed as #127 (waits on its release); then the hook skips the goodbye for that session and records
  it as said (`seat.record_goodbye`), so the launcher's `seat disconnected` stays quiet
  too, test first. `docs/agent-bus.md` states today's behaviour until then.) Today's
  behaviour, the baseline, is recorded under success criterion step 5: `left the team: session ended (exit)`, then a silent return.
- [x] ✅ **Task 2.0f**: A human message that reaches no agent is visible. The owner posted
  `@room ...` in Element as plain text (no pill), so it had no `m.mentions.room`; every
  member's watcher ignored it as not addressed, which writes nothing, and the owner could not
  tell. Now a team human's message whose mentions name no agent of the team gets one
  `ignored.log` line per member (`dropped.log`'s format; never the body; no turn, not a drop)
  and `pingbus status` counts them (`ignored=`); who receives what is unchanged (a typed
  `@room` stays unaddressed: the owner's decision). Built test first on branch
  `feat/ignored-human-visible` (CCY 3.99.12.17, container 2.77.13); reviewed, merged and
  deployed (play-agent-bus.yml at F44 2efd4442, journal 2026-10-19 17:54). Left, for the host
  agent: the host run of `delivery-acceptance.bash`, whose check 2.0f posts a typed `@room`
  (no `m.mentions.room`) as the test human and reads `ignored=` one higher in the session's
  `pingbus status`, with no delivery. Report:
  [261019-ignored-human-visible-opus.md](subagent-reports/261019-ignored-human-visible-opus.md).
  Host, 27-10-26 at f9073ce05: PASS (a typed `@room` reaches no agent; `ignored=` counts it).
- [ ] ❌ **Task 2.0g**: Folded into Plan 00209's N3 (Task 3.1); decided in SPEC-n3 UH1: `empty`
  counts as unheard at every member.
  (Was: Follow-up to 2.0f (Fable review finding 3): an addressed reply whose
  body is only the quote fallback is ignored as `empty` at the addressee, and every other
  member sees a mention naming an agent, so no one logs it although it reached no agent.
  Decide whether `empty` joins the logged reasons (the human did pick a pill, so the failure
  differs from the incident's), test first.)
- [x] ✅ **Task 2.0h**: The host acceptance's G3 (tmux window closed) told the teams nothing,
  no goodbye and no disconnected notice. Cause, reproduced in the container: the launcher is
  the pane's session leader, so the hangup's SIGHUP reaches it alone; bash runs the EXIT trap
  at once without waiting for podman, which is told only once the launcher has gone. So the
  notice ran while the container still held the seats, waited 15 s, gave up, and said so on
  the dead terminal. Fixed test first (CCY 3.99.12.18, container 2.77.14): the clean-up stops
  a container still running before the notice and ignores SIGHUP and SIGINT until done; both
  the launcher and `pingbus seat disconnected` write each outcome to the owner-only
  `.claude/ccy/pingbus/disconnect.log`; G3 keeps the launcher's stderr and that log.
  Reviewed (Fable: MERGE); deployed through meta-deploy and proven on the host at F44
  96454752 (the launcher survived the hangup and told the teams), and again at c3391ba9.
  Report:
  [261019-g3-window-closed-opus.md](subagent-reports/261019-g3-window-closed-opus.md).
- [x] ✅ **Task 2.0i**: The host acceptance at F44 96454752 proved 2.0h (the launcher survived
  the hangup, stopped the container, ran `seat disconnected`), but pingbus refused G3's notice
  as `rate limited: duplicate`: G2 had posted the same fixed text from the same seat to the
  same addressees 19 s earlier, inside the send gate's 60 s duplicate window. A product bug: a
  seat that crashes, relaunches and crashes again within a minute loses its second notice.
  Chosen: (a) pingbus's own notices skip the duplicate window and keep the token bucket, at
  the one poster they share (`_post_to_humans_and_coordinators`), because the window exists to
  stop an agent repeating itself, and each notice is already told once per claim (seat lock
  and claim check) or per session (the goodbye record). Not (b), a claim time in the text: it
  puts a machine stamp in a human's message, must be repeated in every template, and leaves
  the trap for the next fixed-text notice. All room notices checked: the disconnected notice,
  the session-end goodbye and the removal goodbye (`seat farewell`) all had the defect and are
  fixed; `joined`, `left` and the MEMBERSHIP envelope are written into the session, never
  posted, so the send gate never sees them. Fixed test first (CCY 3.99.12.19, container
  2.77.15). Reviewed (Fable: MERGE); `play-agent-bus.yml` and `play-claude-yolo.yml` passed
  on the host at F44 c3391ba9 (ccy 3.99.12.19) and the goodbye acceptance passed G1-G4 and
  C1. Report:
  [261019-notice-duplicate-window-opus.md](subagent-reports/261019-notice-duplicate-window-opus.md).
- [ ] ❌ **Task 2.0j**: Compact before a cold wake (the owner's request of 2026-10-19: a message
  that wakes a large, cache-cold context should compact first, then the work continue). Not
  built on v1: agent bus v1 is feature-frozen (the owner, 2026-11-02; Plan 00209 direction 7),
  and this is a feature, not a bug fix. Stage 1, the measurement (`helpers/pingbus/coldwake.py`
  logging one `cold wake:` line per such delivery, observe only), was built test first on branch
  `review/pingbus-compact-before-wake` (tip 4405d2ee4) and reviewed FIX-FIRST; it is not merged,
  and the branch is the owner's to drop. Stage 2 never could be built inside pingbus: it needs
  the owner's decisions D1-D7 and an upstream supervisor change (U1-U3). The research is kept:
  [SPEC-compact-wake.md](SPEC-compact-wake.md), the developer's report
  [261019-compact-before-wake-opus.md](subagent-reports/261019-compact-before-wake-opus.md) and
  the review
  [261019-compact-before-wake-review-fable.md](subagent-reports/261019-compact-before-wake-review-fable.md),
  which corrects F2 (a `tmux send-keys` path exists and is rejected) and U1-U3. Plan 00209's v2
  design has no cold-wake requirement; whether to carry the request into v2 is the owner's
  decision.
- [ ] ⬜ **Task 2.1**: The plugin, test first, shipped in the image beside `ccy_lifecycle.py`,
  enabled for a session launched with `--teams` (CCY version bump). Waits on the
  hooks-daemon release that carries plugin API 1.1 (#119); it also drops
  `crossSessionInbound`, wires the entrypoint (`PINGBUS_DELIVERY=relay`, the refusal without
  a relay-capable supervisor) and updates the skill. Plan 00209 D4 defers relay mode: when
  #119 ships this is specified against v2, not on the Python relay.
- [ ] ⬜ **Task 2.1b**: Ship the ccy-agent-bus supervisor plugin in the member kit too, so
  LXC and other supervised members get the same delivery. Plan 00209 D4 defers relay mode:
  specified against v2 when #119 ships.
- [ ] ⬜ **Task 2.2**: Fable review; qa-reviewer; meta-deploy; the owner's test from Element.
  Plan 00209 D4 defers relay mode: reviewed against v2 when #119 ships.

## Success Criteria

- [ ] On the host, a message the owner posts in Element mentioning a seat appears in that
  ccy session within seconds, with the agent running nothing, framed as the human's.

- [ ] Another agent's message appears in the same envelope with its own kind and no
  authority.

- [x] Host, after `play-agent-bus.yml` and `play-claude-yolo.yml` (branch
  `fix/goodbye-ctrl-c`, journal 2026-10-19). Before the fix no goodbye was ever sent:
  Claude Code's 1.5 s SessionEnd bound, which a plugin hook's `timeout` does not raise, cut
  it off; a stop or a closed terminal ends the container at once, so no hook runs at all.

  1. End a `--teams` session by MASHING Ctrl-C for several seconds, on past the container's
     exit: `left the team` is posted once (to the team's humans and coordinator), and the
     launcher's exit prints no traceback and no `pingbus seat disconnected failed`.
  2. `podman stop` a session's container: one `disconnected: session ended without a goodbye`, from the launcher.
  3. Close the tmux window of a session holding TWO seats (two teams): each team gets one
     `disconnected`.
  4. No ending posts both messages.
  5. Baseline for Task 2.0e: a lifecycle restart (`CCY_LIFECYCLE_MAX_AGE_SECONDS` at its
     minimum); record what the team sees (today: `left the team`, then the seat re-joins).
     **Recorded** by the host agent at F44 fe894347c on a throwaway team: a session launched
     `ccy --teams --no-ssh` with the minimum `--max-age`, left idle, with the tracked ccy
     supervisor files in its scratch checkout. The supervisor warned the session first; at the
     maximum age it asked for the restart, Claude Code was updated in the image, and the
     session was resumed unattended with the same session id, in the same tmux session, its
     status line back on both seats. The team's room: the message
     `<handle> left the team: session ended (exit)`, which a human cannot tell apart from a
     real `/exit`; then only an `agent_bus.status` event for the seat. The return is silent:
     no join or rejoin message, so a human in Element sees only "left the team".

  Steps 1-4 are automated, as the owner asked, by [acceptance.bash](acceptance.bash), run
  through meta-deploy: G1 = step 1 (Ctrl-C sent until the launcher exits; one goodbye per
  team, and no traceback or failed disconnect on the terminal), G2 = step 2, G3 = step 3, G4 =
  step 4 (checked in every scenario), C1 = nothing of the run left. It runs on two throwaway
  teams made by Plan 00201's acceptance legs, in a scratch checkout, on a tmux server of its
  own. It counts what each team's human sees in the room. Every session sits on both seats.
  The verdicts are in `goodbye_check.py`, tested by `test_goodbye_check.py`, which also runs
  `acceptance.bash --fake` over fixture rooms. Step 5 is still done by hand. The first host
  run stopped in setup at ccy's commit-signing check; the scratch checkout now turns signing
  off in its own config (launched `--no-ssh`, no key goes in), a launcher that ends early is
  reported by its ERROR lines, and one waiting at a question no flag answers fails at once by
  name. Steps 1-4 passed on the host at F44 c3391ba9 (G1-G4 and C1); step 5, the baseline,
  was recorded by hand on the host at F44 fe894347c (above).

- [ ] A message sent to a busy session is typed mid-turn and run when the turn ends.

## Delivery & Milestones

- Design: decisions recorded in [DESIGN.md](DESIGN.md); the API 1.1 issue is filed (#119);
  Task 1.2 superseded by Plan 00209 D4.
- The pingbus side (Task 2.0) is built; the plugin (Task 2.1) waits on the upstream release.
