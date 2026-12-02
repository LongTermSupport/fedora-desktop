# Plan 00283 design: a v2 team wind-down and shut-down

Facts are marked with where they were read (paths are in this repository at the commit the plan
was written on). A claim not read is marked UNVERIFIED and is a Phase 1 task.

## 1. What exists

| Thing                                                                                        | What it does                                                                                                                                                                                                           | Reach                                                                               |
| -------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------- |
| `ccy-sessions wind-down [--wait S]` (`src-go/internal/sessions/winddown.go`)                 | Every live recorded ccy session of one machine: a running turn finishes, `/compact` is typed, the end is waited for, all under one deadline; the record is kept.                                                       | One machine; no tidy-up asked; no team notion                                       |
| `sessclose` (`Compact`, `CompactAll`, `Close`)                                               | The typed `/compact`, the wait for its end, `/exit`. The shared step of `ccy --stop`, shutdown and wind-down.                                                                                                          | A tmux pane                                                                         |
| `ccy-teams wind-down <team>` (`src-go/internal/teams/winddown`)                              | Types `/goal clear`, then a tidy-up instruction (save, push what passes QA, stop sub-agents, write down where unfinished work stands), then `/compact` above the compact floor, coordinator first; nothing ends.       | v1 teams only: `snap.IsV2(team)` is refused (`winddown.go`, `forTeam`)              |
| `ccy-teams shutdown <team>` (`src-go/internal/teams/shutdown`, `v2host.go`)                  | `/compact` then `/exit` in every session of the team; v2 host seats found by the seat store's holdings and the seat locks, v2 LXC seats through `lxc-attach`.                                                          | v1 and v2, **this machine only**; another machine's seats are named "not reachable" |
| Self-update cycle (`helpers/self_update/cycle.py`)                                           | Runs `ccy-sessions wind-down --wait` before the planned reboot; reboots anyway past the deadline and logs the sessions not compacted.                                                                                  | One machine; #290's half, built                                                     |
| Closed verb table (`DESIGN-v2-A-protocol.md` 8.1, `src-go/internal/teamchat/proto/verbs.go`) | `fetch`, `sync`, `review`, `run-qa`, `halt`, `check`, `ack`, `nack`, `done`, `blocked`. `halt` is coordinator-only, takes no reference, expects an answer and has its own timeout (`halt_ack_timeout_s`, default 300). | Every member, any machine, through the room                                         |
| Plan 00256 (idle stand-down, Dormant)                                                        | Its kept end state: an explicit stand-down ends the session as `ccy --stop` does, stops its compose services, keeps the record, `ccy-sessions wake NAME` brings it back.                                               | Plan only                                                                           |
| hooks-daemon persistent crons and session modes                                              | A declared cron is re-established on each session start; a session mode (awaiting-human, focus, goal-blocked) suppresses a declared cron's ticks.                                                                      | Inside each session                                                                 |

Plan 00282 (v1 removal) lists "wind-down on v2" as port 1 and "restart on v2" as port 2, and
research's R7 (row "NOT BUILT") and its port row state the intent: "one command: each seat commits, pushes, idles, reports". This
plan is where that port is designed, because the reach problem below is the larger part of it.

## 2. Why laptop sessions were not wound down

Every existing wind-down and shutdown types into a tmux pane found on the machine the command runs
on. The seat store, the seat locks, the tmux server and `lxc-attach` are all local. A seat on
another machine is a member of the team and can be written to through the room, but no command
run elsewhere can type into its pane. `shutdown` says so: "not reachable from here".

So a team-wide action needs two halves: **ask** through the room (reaches every machine), and
**act** on each machine with something that is on that machine.

## 3. The flow

```
human/owner ──> coordinator
coordinator ──ping wind-down──> every member (room)
  each seat:   cancel crons → finish or park the step → commit → push → journal → plan update
               → start nothing → answer done (or blocked: what is left)
  each machine: once its seats have answered, compact them (code, sessclose)
coordinator  <── done/blocked answers + per-machine compact result ── report
(shut-down: the same, then /exit each session, record kept)
```

The steps in order:

1. **Ask.** The coordinator sends one `wind-down` ping to every non-parked member (coordinator
   included last, see 6). It is a closed verb: no free text, no reference. The seat's envelope
   carries the verb's fixed authority sentence, which says what the verb asks.
2. **Tidy.** The seat does the checklist the verb names (section 4) and answers `done` as the
   reply to the ping, or `blocked` with the one thing left. The answer's time is the server's, as
   for every ping (8.2). A seat that cannot answer by the deadline gets a TIMEOUT notice at the
   coordinator (8.3), as any ping.
3. **Compact.** When a machine's seats of the team have answered, a machine-local step compacts
   them (section 5). The compact is typed by code (`sessclose.Compact`), after the seat's turn
   ends, so it does not depend on the model typing `/compact`.
4. **Report.** The coordinator's command prints one line per seat: wound down and compacted;
   clean, not compacted (why); not clean (what is left, from its `blocked`); no answer; offline.
   Exit status 0 only when every seat is clean and compacted or offline.
5. **Idle.** The seats sit idle. Their crons do not come back (section 6). A human message or a
   coordinator ping wakes a seat, as any delivery does.

**Shut down** is step 1 with the second verb, step 3 followed by `sessclose.Close`'s `/exit`, and
the session's record kept so a restore brings the seat back (D5). It implies the wind-down: a
seat that answers `blocked` to a shut-down is not exited unless the coordinator says so (D7).

## 4. The verbs

Two new closed verbs, both coordinator-only, both "answer expected", with `ref` forbidden and
reply relation forbidden, exactly the shape of `halt`:

| Verb        | Asks the seat to                                                                                                                                                                                                                                     |
| ----------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `wind-down` | Delete its crons (the session's and any declared one), finish or park the current step, commit and push what passes its QA gate, write its journal and update its plans, stop sub-agents, start nothing new, then answer. It stays running and idle. |
| `shut-down` | Everything `wind-down` asks, and expect to be ended after it answers.                                                                                                                                                                                |

The seat's checklist is the one the owner gave, and the one `ccy-teams wind-down` already types
(`/goal clear`; save and push in-progress work; write down where unfinished work stands). Its
words live in the verb's authority sentence and the member skill, once.

Timeouts: a new limit `wind_down_ack_timeout_s` in the limits table (default long enough for a
turn in flight to finish and a push to pass its gate; the ccy-sessions default is 600 s for the
compact alone), bounded like `halt_ack_timeout_s`. A protocol-version bump and the closed table's
documentation change in the same commit as the verbs.

Why a verb and not free text: a free-text instruction from an agent is PEER and has no
authority; the closed verbs are the only way one agent asks another to act (`DESIGN-v2-A-protocol.md`
8.1 closing paragraph, AR19). That the owner may also type the instruction into a session is the
existing `ccy-teams wind-down` path, kept for the local case.

## 5. The machine-local step

What acts on a machine must be on that machine. The candidates, in the order the plan proposes:

- **A (proposed first, needs no new component).** The machine's **host seat** (the team has one
  per machine that runs seats: the laptop's, the dev VM's) is itself a member and receives the
  same ping. Its fixed instruction for the verb adds one step: after its own tidy-up, wait until
  the team's other seats on its machine have answered (read the room), then run the machine's
  command `ccy-sessions wind-down --team <team>` (or `ccy-sessions shutdown --team <team>`), whose
  Go code does the compact and exit. The model starts the command; it never types into a pane.
  Weakness: a machine with seats and no host seat gets the tidy-up and no compact; the report
  says "compact not done on that machine".
- **B (deterministic, new component).** A per-machine unit that reads the team's room and runs
  the same command when a team's `wind-down` has been answered by all of that machine's seats.
  No model in the loop, but a new service on every machine and a new trust edge (a unit acting
  on a room event). UNVERIFIED whether the keeper or the link already offer the hook (Task 1.1).

The command, `ccy-sessions wind-down --team <team>`, is new in one respect only: it limits the
existing machine compact to the team's seats. Which seats belong to the team on this machine is
what `shutdown` already works out: the seat store's holdings and the seat locks for host seats
(`resolveV2Host`), `lxc-attach` for LXC seats (`resolveV2Lxc`). lts-agentic-ccy#65 (a v2 team shown on a machine
that has only seats of it) is the same board fact; this plan depends on that fix.

A seat in a **bare terminal** (a host `cc` started outside any tmux) cannot be compacted by code.
It is told to tidy up and answer, and the report names it "clean, not compacted: no tmux pane"
(D3). Task 1.2 finds out how common that is on a laptop.

## 6. Crons, idle, and the coordinator last

- **Crons.** The owner asks that every seat "cancel its crons". Deleting them is not enough: the
  hooks-daemon re-establishes declared crons each session start and the failsafe cron on a
  schedule. The wind-down therefore sets a **wound-down state** the assertor honours until
  something wakes the seat (D4). The daemon already has the mechanism for modes that suppress
  declared crons (awaiting-human, focus, goal-blocked: `CLAUDE/core/SessionModes.core.md`); this would be
  one more mode, or a project handler. A change inside the vendored daemon is an upstream issue,
  not an edit here.
- **Waking.** A real message (human text, a coordinator ping other than the wind-down verbs)
  ends the state. The seat's first act on waking is to read its journal and plan, since its
  context is now a summary.
- **Coordinator last.** The coordinator collects the answers and prints the report, so it winds
  itself down after the others have answered, and its own `done` goes to the human by the
  reports room. It is the one seat that does not answer a ping.

## 7. Decisions, with a recommendation each

D1, D2 and D3 are decided by the coordinator on the recommended answer (reversible by the owner);
D4 to D7 are open for the owner.

|     | Question                           | Recommendation                                                                                                                               | Cost of the other                                            |
| --- | ---------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------ |
| D1  | Two verbs or one with a flag       | Two: the owner said "maybe as separate verb", a flag on a closed verb is a second axis in a table that has none                              | One verb needs a `ref`-like mode field in the envelope       |
| D2  | Machine-local actor                | A first, B when a machine without a host seat matters                                                                                        | B: a service per machine and a new trust edge                |
| D3  | Seat in a bare terminal            | Report it, do not require tmux                                                                                                               | Requiring tmux changes how host `cc` is launched             |
| D4  | Where "wound down" lives           | A hooks-daemon mode, filed upstream; the project handler as the stopgap                                                                      | A project handler duplicates the mode logic                  |
| D5  | Shut-down keeps the record         | Yes: a restore brings the seat back, as after a reboot                                                                                       | Retiring is `teamchat-admin member retire`, a different verb |
| D6  | Stop compose services on shut-down | Not here; Plan 00256 resumes it with the stood-down state                                                                                    | A second place that decides the stand-down                   |
| D7  | A seat that never answers          | Proceed with the others and report it; shut-down does not exit a seat that answered `blocked` or not at all unless the coordinator forces it | Holding all until a human decides stalls an unattended team  |

## 8. What this plan does not change

- `ccy-sessions wind-down` without `--team` keeps its meaning (the planned-reboot path, #290).
- The teamchat transport, the rooms and the delivery rules.
- v1: nothing is added to agent-bus. Plan 00282's removal list gains no v1 dependency from this
  plan, and its port 1 and 2 rows point here for design.

## 9. Order of work

Facts (Phase 1), then the protocol with its tests (Phase 2), then the machine step (Phase 3),
then the cron state (Phase 4), then docs and acceptance (Phase 5). Phase 2 can be built and
merged before D2 and D3 are settled only for the verbs and the report; the compact needs D2.
