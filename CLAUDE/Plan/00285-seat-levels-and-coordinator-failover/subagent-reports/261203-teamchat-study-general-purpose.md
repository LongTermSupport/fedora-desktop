# Study: how teamchat v2 records roles, presence, routing and the coordinator today

Read-only study of the detached worktree of origin/F44 (commit `effd39184`). Nothing was changed.
`tc/` abbreviates `src-go/internal/teamchat/`. Every claim cites `file:line`; "not found" means
searched for and absent. No test or build was run; behaviour is stated from the source text.

Two corrections to the brief's premises, found while reading:

- **Plan 00282 D4 is an open owner decision in this checkout, not a designed mechanism.** Its text
  asks whether ccy-teams may write the edit; its default is that the coordinator change stays a
  named refusal (point 8).
- **No "(c)" marker in a Matrix room display name was found.** The "(c)" is the status line's role
  letter only (point 5).

## 1. The team record, the roster, the role, the single coordinator

### Where the team record lives (three layers)

1. **Declaration (host_vars, per machine).** `teamchat_teams` entries decoded into
   `declare.Team` (`tc/declare/declare.go:93-122`); the coordinator is the scalar field
   `Coordinator string` (`:108`), key `coordinator` (`:49`).
2. **Host control files (the homeserver's machine only).**
   - `ctl/<team>/roster.json` is `apply.RosterFile` (`tc/apply/files.go:57-70`, path
     `tc/paths/paths.go:339-340`): `Seq`, `Rev`, `RestoreEpoch`, `Members map[handle]Member`,
     `Humans`, **`Coordinator` and `CoordinatorWanted` (handles, empty for none, `:66-68`)**,
     and one `Pending` operation.
   - A member there has `State` (enrolled, parked, retired, lost, claimed: `:29-35`), `Kind`,
     `HumanText`, credential fields (`:73-82`). **No role field per member**: the role is derived
     from `Coordinator`.
   - `rooms.json` (`tc/paths/paths.go:343`), `team.json` the applied declaration (`:295`),
     `approved.json` the approved security fields (`:365`).
3. **Matrix room state (what members trust).** One state event of type `teamchat.roster` in the
   main room (`tc/proto/roster.go:11-12`; written by `mainSpec`, `tc/proto/rooms.go:116-118`).
   Decoded as `proto.Roster` (`tc/proto/roster.go:45-56`): `team`, `name`, `rev`,
   `restore_epoch`, `question_floor`, `humans`, `members`, `rooms{reports,questions}`, `forge`,
   `limits` (encode order `:318-324`). Side rooms carry a `teamchat.room` link event
   (`tc/proto/rooms.go:171-175`).

The wire roster is derived from the roster file by `DeriveRoster`
(`tc/apply/apply.go:435-463`): every enrolled or parked member is `worker` unless
`handle == f.Coordinator`, which is `coordinator` (`:450-453`).

### How a role is represented

- A string per member in the wire roster: `RosterMember{Role, HumanText, Parked}`
  (`tc/proto/roster.go:60-64`). Closed set of three constants: `coordinator`, `worker`, `probe`
  (`:18-22`); any other value fails validation (`:459-460`).
- Sender classes derived from it: `SenderAdmin`, `SenderHuman`, `SenderCoordinator`,
  `SenderWorker`, `SenderProbe`, `SenderNone` (`:374-381`); a parked member is `SenderNone`
  (`:392-395`).
- A separate **host-side** notion, the **duty** (`tc/duty/*.go`, package doc lines 1-9): closed
  set `coordinator`, `worker`, `host`. It "never travels on the Matrix wire"; the host derives it
  from the applied `coordinator` and `duties` and hands it to the session in the desired
  membership (`tc/member/wire/control.go:107-115`, field `Duty`). A host member
  (`<repo>.<seat>+<site>.host`) is never the coordinator (`tc/declare/duties.go:27`, `:31-37`),
  and `duties` may not grant the coordinator duty (`:45-50`).
- **No level, rank, deputy or standby field exists anywhere** (searched for standby, deputy,
  failover, lease in `tc/`: not found).

### How "the single coordinator" is recorded, read and enforced

- **Recorded**: one handle in `RosterFile.Coordinator`; one member with role `coordinator` in the
  wire roster.
- **Read**: `Roster.Coordinator()` returns the first non-parked member whose role is coordinator
  (`tc/proto/roster.go:422-430`). It iterates a Go map and returns on the first hit, so it is
  only well-defined because validation forbids two.
- **Enforced in four places**:
  1. Wire validation: `validMembers` counts non-parked coordinators and requires
     `coordinators <= 1`; a coordinator without `human_text` is invalid (`:436-464`). A roster
     that fails is a `RosterError`, "which makes the team untrusted" (`:36-42`).
  2. Host derivation validates the same rules before the rooms step (`tc/apply/apply.go:456-461`).
  3. Write order: `roles()` demotes the current coordinator and converges the rooms **before**
     promoting the new one (`tc/apply/apply.go:330-361`); the protocol design states "Demote
     before promote: the roster never names two coordinators (R10)"
     (`CLAUDE/Plan/00209-agent-bus-v2-in-go/DESIGN-v2-A-protocol.md:568`) and "a roster naming two
     non-parked coordinators is invalid" (`:534`).
  4. Declaration shape: `coordinator` is one scalar, so two cannot be declared
     (`tc/declare/declare.go:108`, `:410`).
- A declared coordinator that is not yet a member is held as `CoordinatorWanted` and promoted
  when it is added or returns (`tc/apply/apply.go:353-360`, `tc/apply/member.go:695-706`). A
  retired one, or one without human text, is refused (`tc/apply/apply.go:199-218`). Retiring the
  coordinator is refused: "change the declaration and run team apply first"
  (`tc/apply/member.go:359-360`).

### What a seat is told about its coordinator

- One decision function, `ClaimCoordinator(current, coordinator)`: named, absent, or not known
  when the record is not verified current (`tc/proto/membership.go:48-71`).
- SessionStart frame lines (`tc/member/hooktext/hooktext.go:33-36`, `:160-189`):
  "team T: you are H, the R (coordinator: C)." / "...; the team has no coordinator now." /
  "...your role and the team's coordinator are not known yet: run teamchat status --team T."
  A coordinator is told to load the `teamchat:coordinator` skill.
- A running session gets a MEMBERSHIP notice when its role or its team's coordinator changes
  (`tc/proto/membership.go:73-82`, lines `:204-248`): "in team T the coordinator is now C." or
  "there is no coordinator now.". What was last told is kept in `session.json` as
  `Told{Roles, Coordinators, NotKnown}` (`tc/member/state/session.go:45-56`); the link diffs and
  sends (`tc/member/link/membership.go:100-137`), with a fallback on the next prompt (`:139-164`).
- The coordinator's handle is read at each verification of main (`tc/member/teamsync/facts.go:33-38`).

### How a coordinator change is done today

- Only by declaration: edit `coordinator` in `teamchat_teams`, approve (it is a gated security
  field: `gatedFields`, `tc/declare/gate.go:20-21`; one-field approve `changeCoordinator`,
  `:397-398`), then `team apply`, or `teamchat-admin role apply` which converges the coordinator
  to the applied `team.json` (`tc/apply/member.go:113-119`, `:708-728`; verb table
  `tc/admin/verbs.go:117`, root class `tc/admin/run.go:189`).
- Each change is a pending step `role demoted|promoted <handle>` saved before the rooms converge,
  then an admin `role` notice to main (`tc/apply/apply.go:363-384`, `tc/apply/member.go:776-790`,
  body "<handle> is now the <role>" `:766`).
- `ccy-teams` refuses it for a v2 team by name: "a teamchat (v2) team's coordinator is declared,
  not set per session ... ccy-teams does not edit the declaration"
  (`src-go/internal/teams/hot/teamchat.go:52-57`, used at `:148-149`, `:172`).
- No member-side or coordinator-side verb changes the coordinator: not found.

## 2. Presence

### What "present" means

- `teamchat status` member record: `Member{Team, Handle, Role, Present, Presence, Kit}`
  (`tc/member/records/records.go:509-522`). `Present` is true only when Matrix presence is
  `online` (`tc/member/engine/status.go:443`).
- The values, as the help text defines them (`tc/member/cli/statusnotes.go:34-39`): online (its
  link's sync is running), unavailable (link stopped with no clean end and no sync for about two
  minutes), offline (clean end, or a minute after unavailable), unknown (none recorded or the read
  failed). It is labelled "display, not proof of liveness".
- The read is a direct `GET /presence/{user}/status` per roster agent, bounded to 5 s per team
  (`tc/member/engine/status.go:238-273`; client `tc/matrix/sync.go:96-119`).

### Who sets it

- Only the link's `/sync` long-poll marks the member online, by the server default
  (`tc/matrix/sync.go:47-57`, `:209-213`); design: "the only request that marks the member online"
  (`CLAUDE/Plan/00209-agent-bus-v2-in-go/DESIGN-v2-A-protocol.md:744-746`).
- On a clean end or a removal the link PUTs `offline` (`tc/member/link/link.go:453-466`,
  `:468-487`; bounds `endWait` 5 s, `leaveWait` 30 s, `:44-49`).
- A dead member is aged by the homeserver's two timers, set by the host config:
  `presence_idle_timeout_s = 120`, `presence_offline_timeout_s = 60` (`tc/host/render.go:193-194`).
- **The truth of liveness is the seat lock, not presence**: "The truth is the seat lock (R27) ...
  nothing on the wire can claim or deny it" (`DESIGN-v2-A-protocol.md:739-742`).

### The keeper and the link

- **Keeper** = `teamchat run`, parent of the session for its life: holds the seat locks, starts
  and supervises the link, follows the desired membership; "makes no network call and reads no
  token" (`tc/member/keeper/keeper.go:1-16`). It watches Claude Code by a pidfd (`:44-55`).
- **Link** = the process the keeper starts with the control socket on fd 3: holds `link.lock`,
  watches the keeper by a pidfd, serves `link.sock`, keeps `session.json`, ends the session's
  teams when the keeper says end or dies (`tc/member/link/link.go:1-9`). "An offline member blocks
  nothing" (`:7-9`).
- **Locks**: `keeper.lock`, `link.lock`, per-seat `seat.lock`, all `flock(2)`, LOCK_EX|LOCK_NB
  tried three times 50 ms apart (`tc/member/lock/lock.go:1-17`). They are local files, so they are
  observable only on the seat's own machine.
- **Heartbeat (local only)**: the link writes `status.json` at most once a second and once a
  minute while a team is held (`tc/member/engine/statuspace.go:10-15`). The status line treats it
  as stale after 90 s and prints "teamchat not answering" (`tc/member/statusline/segment.go:22-23`,
  `:57-59`); link liveness is the `link.lock` probe (`:113`).
- **Heartbeat on the wire**: not found. No lease, no TTL, no periodic liveness event.
- **Host status record**: `status.json` per team has a 300 s lifetime (`tc/status/status.go:34-35`)
  and is written by the root health tick (`tc/health/health.go:1-6`). Its member entry carries
  `Online *bool` for LXC members only (`tc/status/status.go:103-114`), from a probe of the guest's
  seat lock (`tc/health/online.go:22-33`, `:79-91`).

### How a stale or absent seat is detected

- Clean end: the link posts a goodbye notice (`tc/member/ends/ends.go:1-9`).
- Unclean end of an LXC seat: the health tick posts `disconnected` as the member, "the member's
  session ended without a goodbye" (`tc/notice/notice.go:1-7`, `:234`), addressed to the humans
  and the non-parked coordinator (`:222-231`). Lifecycle events: left, disconnected, back, added,
  removed, parked, role, moved (`tc/proto/content.go:79-86`).
- For a seat on another machine with no host probe: only presence ageing and ping timeouts
  (point 3). No other detector found.

### Is there a notion of which machine a seat is on?

- **No machine or host field in the roster, the roster file or the status record**: not found.
- The only locality is the **site** inside the handle, `<repo>.<seat>+<site>.<type>`
  (`tc/proto/ids.go:114-128`). The site is declared (`teamchat_site`, default `local`, or an LXC
  entry's own) and deliberately never a hostname: `CheckSites` refuses a site that spells the
  machine's hostname (`tc/declare/declare.go:8-17`, `tc/declare/sitecheck.go:14-34`;
  `tc/declare/machinehost.go` is the one hostname read). A handle is a permanent identity (X28,
  `declare.go:15-17`).
- A team served on another machine is declared `served_by: <ssh host alias>`; this machine then
  installs nothing for it (`tc/declare/declare.go:124-131`, `:291-314`).
- Nothing groups seats by machine or says "the machine is off".

## 3. Routing and reporting

- **Addressing is by member, resolved from a role only for the coordinator.** `--to` takes names
  (a human localpart, a handle or its short name; `tc/member/engine/send.go:329-330`);
  `--to-coordinator` exists on send and reply (`tc/member/cli/verbs.go:212`, `:239`, `:267`) and
  resolves to `roster.Coordinator()` at send time (`tc/member/engine/send.go:307-314`). The wire
  event names user IDs; there is no "to: coordinator" role address on the wire.
- **No coordinator**: `--to-coordinator` exits unknown-member with "team T has no coordinator; run
  status for the members" (`tc/member/engine/send.go:39`, `:241-242`; reply `reply.go:89-90`).
  From an unverified cached roster no absence is claimed; it is "unreachable" instead
  (`reply.go:86-88`, issue 192). A coordinator addressing itself is a usage error (`send.go:239-240`).
- **Automatic copy**: a worker's message whose addressees include a human gets the coordinator
  added (`copyCoordinator`, `tc/proto/send.go:436-445`).
- **Coordinator-only verbs**: `fetch`, `sync`, `halt`, `wind-down`, `shut-down`
  (`tc/proto/verbs.go:59-78`). A coordinator's PEER entry carries authority "direction for the
  work from the team's coordinator"; any other member's carries "none"
  (`tc/proto/envelope.go:103-117`), decided from the sender's roster role.
- **Reports** go to the reports room (`tc/member/engine/report.go:31-48`); the reports room's
  power levels let agents post (10) and humans not (0 against 10): `tc/proto/rooms.go:48-55`,
  `:193-195`. Receipts are posted there to the item's sender (`tc/proto/receipt.go:74-80`).
- **Admin notices** go to the humans and the coordinator, never the subject
  (`tc/apply/member.go:738-742`, `tc/proto/verdict.go:747-757`).
- **A human post that reached no agent** is bounced `unheard` by the coordinator only
  (`tc/proto/bounce.go:45-46`, `:51-54`).

### When the addressee is absent

- The message is an event in the room; nothing is refused at send time because the addressee is
  offline.
- **Link up, session not taking deliveries**: the addressee's link stores the item pending and
  owes the sender a `held` receipt with reason `absent` (`tc/member/engine/storewrite.go:234`,
  `:549-559`; reasons `tc/proto/receipt.go:33-59`).
- **Link down (machine off)**: no receipt at all. The sender's link raises a TIMEOUT once the
  ping's deadline plus 30 s grace passes (`tc/proto/verbs.go:102-135`). Defaults:
  `ack_timeout_s` 900, `halt_ack_timeout_s` 300, `wind_down_ack_timeout_s` 1800
  (`tc/proto/limits.go:35-37`).
- **On return**: the link resumes its sync and judges what it missed; a ping older than its verb's
  timeout is stale, a human message or agent text older than `human_max_age_s` (default 86400) is
  stale (`tc/proto/verbs.go:137-158`, `tc/proto/limits.go:38`). `halt` and `sync` mean something
  only while the sender waits (`verbs.go:151-153`).
- So work sent to an absent coordinator is not re-routed to anyone: not found.

## 4. The questions room

- **What**: one of three rooms per team (main, reports, questions: `tc/proto/rooms.go:13-18`),
  room version 12, invite-only (`:158`). Its ID is in the roster's `rooms.questions`.
- **Who creates it**: the host's rooms engine, as the server admin, from `proto.Desired`, in the
  order main, reports, questions; the roster and the invitations only once all three exist
  (`tc/rooms/rooms.go:1-6`, `tc/proto/rooms.go:82-101`).
- **Power levels** (`tc/proto/rooms.go:138-168`, `:197-210`):
  - Open (the roster names a non-parked coordinator): humans **and that coordinator** at 50,
    `m.room.message` at 50, everything else (state, invite, kick, ban, redact, `events_default`)
    at 100, `users_default` 0.
  - Closed (no coordinator): humans at 50, `m.room.message` at 100; topic "This team has no
    coordinator now, so this room is closed." (`:43`).
  - So exactly the humans and **one** agent may post. The open topic names the coordinator's
    handle (`:146-149`).
- **Members**: the humans and every non-parked member, who read answers by event ID (`:138-141`,
  `:152-163`). A worker does not sync it: its sync filter holds main only; the coordinator's adds
  questions once ready (`tc/proto/filter.go:23-40`). A non-coordinator's judge ignores questions
  events (`tc/proto/verdict.go:357-365`); a worker's `status` shows the room `not-coordinator`
  (`tc/member/cli/statusnotes.go:26`).
- **How humans get in**: admin invite, accepted in the human's client
  (`DESIGN-v2-A-protocol.md:455-459`).
- **Numbering**: `Q<n>` (`tc/proto/ids.go:95-108`). The coordinator's next number is
  `QuestionIndex.Next()`: past everything folded, every redacted slot and its own placed
  questions not yet echoed (`tc/proto/questions.go:145-155`). The index counts from the roster's
  `question_floor` (`:136-143`, `tc/proto/questions_state.go:292-299`). Only the admin may name a
  number (`tc/proto/send.go:516-528`).
- **The index is derived from the room**: "It holds no session state, so a replacement coordinator
  reading the same room builds the same index" (`tc/proto/questions.go:117-121`).
- **Owner**: the questions verbs act only on a team this member coordinates, exit 11 role
  otherwise (`tc/member/engine/questionsverbs.go:44-55`); thread, link-back and retitle posts are
  coordinator-only (`tc/proto/send.go:288-290`, `:332-334`, `:361-363`).
- **Per-seat ownership inside the room**: a retitle is refused unless the question's sender is
  this member: "was asked by another seat; only its sender can edit it" (`tc/proto/send.go:369-370`).
- **Relay**: only the coordinator relays a human answer to exactly one agent
  (`tc/proto/relay.go:21-31`).

## 5. Display: the "(c)" marker

- Computed in one place: the status line's role letters map
  `{coordinator: "c", worker: "w", probe: "p"}` (`tc/member/statusline/segment.go:26-27`) used by
  `piece()`, which prints `<team>: <member> (<letter>)` plus the marks (down), (stalled),
  (missing), (failed) (`:122-145`). Unknown role prints `role?` (`:128-133`).
- The role it reads is this session's own, from the link's `status.json` (`StatusTeam.Role`,
  read at `:113-119`).
- **Matrix display names**: not found. No code sets a per-member display name; the homeserver is
  configured with `new_user_displayname_suffix = ""` and `enable_set_displayname` off
  (`tc/host/render.go:183`, `:192`). Room names are `<team name>`, `<name> · reports`,
  `<name> · questions` (`tc/proto/rooms.go:110`, `:129`, `:161`).
- Other coordinator displays: the tmux session name `<launcher>-<team>-<project>-<role>`
  (`src-go/internal/teams/sessionname/sessionname.go:5-10`); the ccy-teams board's "(coordinator)"
  on a seat's MEMBER (`src-go/internal/teams/usage.txt:60-62`); the questions room topic
  (point 4).

## 6. Team declarations: `teamchat_teams` and `ccy-teams`

### Schema (`tc/declare/declare.go`)

- Top-level host_vars keys: `teamchat_address`, `teamchat_site`, `teamchat_teams`,
  `teamchat_lxc_members`, `teamchat_element_teams` (`:74-89`, `:186`).
- A team entry: required `team`, `state` (present or absent) (`:337`); optional `name`, `purge`,
  `port`, `server_name`, `description`, `networks`, `url`, `humans`, **`coordinator`**, `duties`,
  `trust`, `colour`, `carried_from`, `connections_per_source` (`:330-333`). A present team requires
  `port`, `description`, `networks`, `humans`, `trust` (`:354-360`).
- **The coordinator is named as one handle in `coordinator`**; `duties` is a map of handle to duty
  that may never name or grant the coordinator (`tc/declare/duties.go:14-16`, `:39-50`).
- A served-elsewhere entry takes only `team`, `state`, `served_by` (`:291-314`); example in
  `environment/localhost/host_vars/localhost.yml.dist:224-231`.
- An LXC member entry: `team`, `container`, `user`, `checkout`, `seat`, optional `site`,
  `human_text`, `service`, `state` (`:133-144`, `:519`).
- **Gated security fields** needing approval: humans, coordinator, duties, networks, url, trust,
  lxc_members (`tc/declare/gate.go:20-21`).

### How it is applied on a host

- `playbooks/imports/play-teamchat.yml`: per team, `team approve` for the teams
  `teamchat_approve_teams` names (`:28`, `:56-58`, task `:857-861`), remove absent teams (`:883`),
  apply present teams (`:893`), place and join LXC members (`:912`).
- `team apply` converges, in order: approval gate, server admin, humans, rooms from the derived
  roster, then the coordinator role, demotion before promotion (`tc/apply/apply.go:1-6`).

### "Hot" changes in `ccy-teams` (v2)

- Session verbs: `session add|remove|move|role` (`src-go/internal/teams/usage.txt:556-559`). For a
  v2 session they change the session's `desired.json`: join, leave, put back, release
  (`src-go/internal/teams/hot/teamchat.go:17-38`).
- `session role` on v2: nothing to do when the role matches the seat's duty, otherwise the named
  refusal `v2RoleDeclared` (`:155-173`). `--coordinator` on a remove or move of the coordinator's
  seat is refused the same way (`:134-153`).
- `remove --park` parks the member through `teamchat-admin`'s member verbs (`:40-46`, `:190-220`).
- The declaration writer for the wizards is `src-go/internal/teams/declwrite` (described in
  `src-go/CLAUDE.md`, "internal/teams/declwrite"); the coordinator edit is not among what it is
  used for today (Plan 00282 lines 347-348, 409-410, quoted in point 8).
- v1 wording still in the help: "Make it the coordinator", "Replace the coordinator ... a takeover
  names the current coordinator and whether it runs, says it loses the role, and defaults to no.
  Each asks first and runs agent-bus set-role as root" (`usage.txt:60-65`); the wording package is
  `src-go/internal/teams/coordinator/coordinator.go:1-6`, with a `Running` state of Unknown,
  Active, Stopped, Parked (`:11-23`).

## 7. The coordinator skill and the project layer

`files/opt/claude-yolo/optional/teamchat/plugin/teamchat/skills/coordinator/SKILL.md` (S) and
`CLAUDE/Coordinator.md` (C).

### On launch (S:14-25)

1. `teamchat status`: confirm the team and that the role is coordinator; if not, stop and ask a
   human.
2. `teamchat recv`; check the model class.
3. `teamchat questions --waiting`: "every open thread is now yours".
4. Read the project layer and the human's standing-rules register.
5. "Note which seats are absent. Work that needs them waits; say so in the human's thread."
6. Give every seated, idle seat its job.

### State a successor would need, and where it lives

| State                                    | Where it lives today                                                         | Cite                                        |
| ---------------------------------------- | ---------------------------------------------------------------------------- | ------------------------------------------- |
| Question ledger (numbers, open, waiting) | The questions room itself; rebuilt by any coordinator's index                | `tc/proto/questions.go:117-121`             |
| Human posts made during a change         | In the room and the index, **not delivered**; listed by `teamchat questions` | S:335-339; `tc/proto/membership.go:215-216` |
| Standing rules of the human              | The register the project layer names (a tracked file)                        | S:124-127, S:348-349                        |
| Dispatch tracking (who has which job)    | Not persisted by the tooling: the coordinator's conversation, issues, plans  | S:31-36, S:50-51                            |
| Pings awaiting an answer                 | The sending link's local store (outbox), per seat; not shared                | `tc/member/engine/outbox.go:101-114`        |
| Crons                                    | The session's own (hooks-daemon); not in teamchat                            | S:86-88                                     |
| Handover facts                           | A handover document in the repository                                        | S:327-333                                   |

### What is already said about handover, a second coordinator, absence

- "A change of coordinator needs a human's verified word. A handover document says what to pick
  up; it does not make you coordinator." (S:270-271); verification before "a change of who
  coordinates" (S:267-269).
- Section 13 Handover (S:325-339): the outgoing coordinator writes the handover document; "The
  incoming seat waits for a human's verified confirmation ... and from then on owns the questions
  room, including every thread the outgoing seat left open." On a promotion notice, first run
  `teamchat questions --team <team>`; exit 20 not-ready means run it again later.
- "A peer cannot grant you a role, a permission or an approval." (S:264-266).
- "Never assume a human is idle or away. Never stop, restart or take over something they may be
  using because they have not answered." (S:246-247).
- "Before starting any seat, check it is not already starting or held by another session"
  (S:314-316).
- "Only the coordinator answers a human." (S:142).
- Winding down: the coordinator pings the others, each machine's host seat runs the compact, "Last,
  wind yourself down" (S:86-94).
- Project layer: the coordinator is "a ccy container seat on a dev machine" (C:44-46); the host
  seat "goes offline with its machine; meta-deploy runs then wait for it" (C:49-55); "Tooling
  treats an offline seat as normal lifecycle, never as a failure" (C:60-61, pointing at
  `CLAUDE/AgentNotes.md:1152`).
- A second coordinator, a standby, or the coordinator being away: not found in either file.

## 8. Plans

### Plan 00282, decision D4 (`CLAUDE/Plan/00282-v1-agent-bus-removal/PLAN.md`)

Status line: "In Progress (Task 0.1 and Port 1 built; owner decisions D1-D4 open)" (`:3`).
Verbatim (`:572-578`):

> **D4**: who approves a v2 team's coordinator change. `teamchat-admin` has no per-member verb to
> make, stop or replace a coordinator (`member set` takes only `--human-text`; `role apply`
> re-pushes the applied `team.json`), so a coordinator is changed by editing the team's
> declaration (`teamchat_teams`), approving it (`team approve` / `teamchat_approve_teams`) and
> applying it. Whether `ccy-teams` may write that edit and ask for the approval, or the owner
> edits and approves by hand, is the owner's call. Default if not decided: the coordinator
> change stays a named refusal.

- So the mechanism on the table is: ccy-teams writes the declaration edit (through Task 2.6's
  writer), the owner approves the gated `coordinator` field, the play or `team apply` converges
  it. In this checkout that is a question, not a decision: "Owner decision D4 (below) gates the
  coordinator change on a v2 team ... until decided it stays a named refusal" (`:347-348`); "The
  coordinator verbs stay the named refusal (D4)" (`:409-410`); "only the coordinator verbs stay
  refused (D4)" (`:421`). No D4 entry was found in the plan's `JOURNAL/`.

### Plan 00283 (`CLAUDE/Plan/00283-v2-team-wind-down-and-shutdown/`)

Status: "Phase 2 built; Phase 3 under way; D1-D3 decided by the coordinator, D4-D7 open for the
owner" (`PLAN.md:3`).

- **Problem**: every existing wind-down types into a tmux pane on the machine it runs on; a seat
  on another machine can be written to through the room but not typed into (`DESIGN.md:23-31`).
- **Mechanism**: two halves, ask through the room and act on each machine (`DESIGN.md:30-31`).
  Two closed coordinator-only verbs, `wind-down` and `shut-down`, shaped like `halt`
  (`DESIGN.md:67-75`; built at `tc/proto/verbs.go:71-72`), with the limit
  `wind_down_ack_timeout_s` (`tc/proto/limits.go:37`).
- **Machine-local actor (option A)**: each machine's host seat waits for its machine's seats to
  answer, then runs `ccy-sessions wind-down --team <team>` (`DESIGN.md:95-102`). Option B is a
  per-machine unit reading the room (`:103-106`). This is the one existing design that treats a
  machine as a unit with one seat acting for it.
- **State it adds**: a proposed "wound-down state" that suppresses declared crons until a real
  message wakes the seat, as a hooks-daemon mode (D4, open; `DESIGN.md:118-126`, `:144`).
- **Coordinator last**: "It is the one seat that does not answer a ping" (`DESIGN.md:130-132`).

### Other plans

- **Coordinator handover gap** (`CLAUDE/Plan/00209-agent-bus-v2-in-go/SPEC-n3f.md:945-952`):
  "OW4. Human posts during a coordinator handover reach nobody's inbox. At a demotion the old
  coordinator's questions items not yet seen are dropped (QS9), and the new coordinator delivers
  only what is posted after its own join (QS5)."
- **Demotion and promotion on the wire**
  (`CLAUDE/Plan/00209-agent-bus-v2-in-go/DESIGN-v2-A-protocol.md:464-468`): "A demotion is a
  power-levels write of questions that drops the old coordinator from `users`, made before any
  new coordinator is raised ... While the roster names no non-parked coordinator, questions is
  closed." And `:572-574`: "a new coordinator is named in the roster, then questions is opened,
  then the coordinator is invited."
- **A known widening on promotion** (same file `:698-702`): a worker promoted while it was offline
  "could have a coordinator-only ping accepted that it sent as a worker ... accepted: the owner
  made the change that widens them."
- **Liveness decision OD-A1** (same file `:2313`): Matrix presence as display only, the seat lock
  stays the truth.
- **Multi-machine teams**: Plan 00269, "a laptop seat of team A, served on another machine"
  (`CLAUDE/Plan/00269-add-a-seat-from-its-own-checkout/PLAN.md:11`), `served_by` (`:124`).
- **v1 takeover wording**: `CLAUDE/Plan/00203-teams-hot-control-and-robustness/SPEC-hot-control.md`
  (H25, cited from `src-go/internal/teams/coordinator/coordinator.go:1-6`).
- **Standby, deputy, second in command, presence lease, coordinator failover**: not found in any
  PLAN, DESIGN, SPEC, REGISTER or ACCEPTANCE file under `CLAUDE/Plan/`. The only "failover" hits
  are the unrelated ccy session-token failover (Plans 00146 and 00280).

## 9. How teamchat tests use fakes

- **Time**: `tc/clock`. `Clock` interface with `Boot`, `Mono`, `WallMS`, `Sleep`, `AfterFunc`,
  `Hold` (`tc/clock/clock.go:22-36`). `clock.Fake` moves only when told: `NewFake`, `Advance`,
  `Suspend`, `StepWall`, `AwaitDue`, `AwaitDueFrom`, `Armed`, `Waiters` (`tc/clock/fake.go:24-214`);
  "a test waits on the waiter it means, by when it is due" (`clock.go:10-12`). Project rules
  forbid the wall clock and shortenable real-time bounds in tests (`src-go/CLAUDE.md`, "Project
  rules").
- **Homeserver**: `tc/matrix/fakehs`, an in-memory server that "answers as Tuwunel does"
  (`fakehs.go:1-16`): login, rooms, restricted joins, kick, state, `/sync` with filter and
  long-poll, presence, the admin API. Test controls: `AddUser`, `MintToken`, `Inject(Fault)`,
  `Gate(method, path)`, `SetQuirks`, `Snapshot`/`RestoreTo`, `Stop`/`Restart`, `Requests`,
  `CheckModelled`, `Presence(userID)` (`fakehs.go:258-329`, `http.go:46-143`, `gate.go:25`,
  `restore.go:44-60`, `session.go:172`).
- **Presence in the fake**: set only by a sync's `set_presence` (default online) and by
  `PUT /presence` (`tc/matrix/fakehs/session.go:188-222`). **The idle and offline timers are not
  modelled**: no timer code found in `session.go` or `sync.go`. Ageing to unavailable and offline
  is exercised only against a real server.
- **Real server**: `tc/matrix/tuwunelhs`, build tag `tuwunel`, with both presence timers set to
  3 s; "the one test helper that runs on the wall clock" (`tuwunelhs.go:1-6`, `:40-43`).
- **Session side**: `tc/member/fakeinbox` (the inbox socket; holds, refuses, duplicate filter,
  token bucket: `fakeinbox.go:1-7`) and `tc/member/faketranscript` (the transcript, written after
  a delay on the fake clock: `faketranscript.go:1-8`).
- **End to end**: `tc/member/wiring` e2e tests build a `world` over a `homeserver`
  (`e2e_world_test.go:77`, `:135`, `:155`), keeper and link included.
- **Host side**: `apply` tests use a `world` with an approvals map and an injected
  `Now func() time.Time` (`tc/apply/apply_test.go:74-87`, `tc/apply/apply.go:47`); `health` takes
  every dependency as a seam in `Config` (`Clock` with `Now()`, `Guests`, `Announcer`, `Locks`:
  `tc/health/health.go:35-37`, `:118-119`, `:148`) with fakes in `health_test.go:43-275`.
- **Crash points**: `tc/failpoint` behind the `busfailpoints` build tag (`src-go/CLAUDE.md`,
  "Build tags").
- **ccy-teams**: `src-go/internal/teams/teamtest`, the fake machine (`src-go/CLAUDE.md`, "Layout").
- **Consequence for a failover design**: a lease or takeover timer driven by `clock.Clock` is
  testable with `clock.Fake` and `fakehs`. Anything that depends on the homeserver ageing presence
  is testable only under the `tuwunel` tag, or needs the fake extended.

## 10. What makes two coordinators at once dangerous or hard

01. **`Roster.Coordinator()` returns the first map hit** (`tc/proto/roster.go:422-430`). With two,
    which one a caller gets is random per call. Callers: the questions spec, the sync filter,
    send, reply, notices, facts, status (list in the next items).
02. **Wire validation rejects the roster outright** (`coordinators <= 1`, `:463`), making the team
    untrusted for every member running today's kit. A second role value also fails (`:459-460`),
    so a new role name cannot be introduced without every kit understanding it. The roster carries
    a wire major and refuses any `features` key (`:91-96`).
03. **Questions room power levels name exactly one agent** (`tc/proto/rooms.go:145-151`), and its
    topic names one handle (`:146-149`).
04. **Question numbering is per coordinator index** (`tc/proto/questions.go:145-155`): two posters
    computing `Next()` from the same room state would take the same number. Only the duplicate-text
    check exists (`tc/proto/send.go:278-280`); a number clash check between two agents: not found.
05. **Questions verbs and sync are gated on `Coordinator() == self`**
    (`tc/member/engine/questionsverbs.go:51`, `tc/proto/filter.go:38`,
    `tc/member/teamsync/questions.go:163-167`, `tc/member/teamsync/history_window.go:44`,
    `tc/member/engine/permalink.go:95`, `tc/member/engine/sender.go:254`,
    `tc/member/engine/reply.go:231-234`). A second coordinator not returned by `Coordinator()`
    would be refused all of them.
06. **A question belongs to the seat that sent it**: retitle requires `q.From == c.Self`
    (`tc/proto/send.go:369-370`). A successor cannot retitle its predecessor's threads.
07. **Demotion drops undelivered human posts**: bounced `role-changed`
    (`tc/member/engine/questionswrite.go:73`); the handover gap OW4 (point 8). A flip-flop between
    primary and standby repeats that gap on every switch.
08. **`--to-coordinator`, the automatic copy and admin notices each pick one coordinator**
    (`tc/member/engine/send.go:311`, `tc/proto/send.go:440`, `tc/apply/member.go:740`,
    `tc/notice/notice.go:226`). Workers are told one coordinator handle, stored as one string per
    team (`tc/member/state/session.go:54`; `MembershipTeam.Coordinator`,
    `tc/proto/membership.go:43-46`).
09. **Authority is by sender role** (`tc/proto/envelope.go:111-117`): every non-parked coordinator's
    message is "direction for the work". Two means two sources of direction, and the
    coordinator-only verbs (halt, wind-down, shut-down, fetch, sync: `tc/proto/verbs.go:66-72`)
    from both.
10. **The role is a gated, declared, host-applied fact** (`tc/declare/gate.go:20-21`,
    `tc/apply/apply.go:330-361`). A change needs the homeserver's machine up and an approval. There
    is no member-initiated change and no path that runs when the declaring machine is off.
11. **The host roster file has one `Coordinator` string and one `CoordinatorWanted`**
    (`tc/apply/files.go:66-68`), and one `Pending` operation at a time (`:69`, `:92-97`).
12. **The duty model derives exactly one coordinator from one field** (`tc/duty` doc lines 7-9;
    `tc/declare/duties.go:45-50`); a host member can never coordinate (`:27`).
13. **`unheard` bounces and the relay are coordinator-only** (`tc/proto/bounce.go:45-54`,
    `tc/proto/relay.go:23-31`): two coordinators would each bounce or relay the same human post.
14. **Liveness is not on the wire.** The only cross-machine signal is Matrix presence, labelled
    display only, with up to 120 s before `unavailable` and 60 s more before `offline`
    (`tc/host/render.go:193-194`, `DESIGN-v2-A-protocol.md:759-760`). There is no machine identity
    to hang "the primary's machine is off" on (point 2). A takeover decided from presence would
    rest on something the design says "nothing trusts" (`DESIGN-v2-A-protocol.md:741-742`).
15. **The skill forbids self-promotion**: a change of coordinator needs a human's verified word
    (S:270-271), and a peer cannot grant a role (S:264-266). An automatic takeover contradicts
    both as written.
16. **Display assumes one**: tmux session naming uses the role only where "no other pool seat of
    the team in this checkout has" it (`src-go/internal/teams/sessionname/sessionname.go:5-10`).
