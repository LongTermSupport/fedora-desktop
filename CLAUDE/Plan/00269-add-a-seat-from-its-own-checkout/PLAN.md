# Plan 00269: add a seat from its own checkout

**Status**: In Progress (Phases 2 and 3 done and on F44; Tasks 4.1 to 4.3 done; decision 3.1-a decided by the owner and built (last activity from presence); open: Task 4.4 acceptance on real hosts (owner), the Tuwunel check of last_active_ago)
**Created**: 2026-11-26
**Owner**: dev
**Priority**: High

## Overview

The owner, 26 Nov 11:01Z: adding a seat to a team should not need another repository's scripts.
Today a laptop seat of team A, served on another machine, takes two shell scripts from another
repository: one issues the seat on the serving host (an agent seat with sudo there runs it), one
places it on the laptop (the owner runs it from that repository's checkout). Both scripts say their
home is this repository's seat verbs (#415, #416).

This plan makes adding a seat **one owner step, run in the team's own checkout on the machine where
the seat will run**, whichever machine serves the team. `ccy-teams seats add <team>` (and the
launch's own add, when `cc` or `ccy --teams <team>` finds no seat) issues the seat on the serving
host over the owner's own ssh, through a narrow no-password sudo rule there that allows one fixed
command, and places the answer straight into this checkout's pool from memory. No password is
asked; no seat number is shown or typed (register R90). A seat that is enrolled on the bus but whose
credential this machine lost is recovered by a reissue, offered in words and done only on the
owner's word.

Findings, code references and the route options: [RESEARCH.md](RESEARCH.md).

## Goals

- One command, in team A's checkout on the laptop, adds a seat of team A when team A is served on
  another machine: issue there, place here, nothing else to run.
- The owner types no seat number, handle, pipe or password; refusals say what to do in words.
- Secrets stay where they are today: never in argv, never on a screen or in a file outside the pool;
  the issued answer is held in memory and placed straight into the pool.
- An enrolled seat with no credential on this machine is recovered (reissue) on the owner's word,
  never by guessing; a seat another checkout holds is never reissued from under it.
- Which machine serves a team is declared, not asked: a fresh laptop with its host_vars needs
  nothing else.
- The other repository's two scripts can be deleted, with this verb named as their replacement.

## Non-Goals

- A seat request over the bus, a broker daemon or a request spool (Plans 00197 and 00264). The
  issuer is an interface, so one can replace the ssh issuer later; for now ssh is kept (D1).
- Moving a seat's conversation between places (#415).
- LXC guest seats (`seat place-lxc`, Plan 00257, the lxc apply).
- R90's detector and the checkout-picks-its-seat launch (Plan 00265 Task 4.2), R89's restore
  command, R75's `seats forget`. This plan supplies the add path they call, and links to them.
- A sudoers rule written by this repository's plays. The rule D1 needs is the serving host's own
  configuration, declared in that host's own IaC (the other repository); this repository supplies
  only the fixed command it allows and documents the rule's exact shape. This matches
  `docs/agent-bus-cross-network.md` ("A sudoers rule for the verb is the homeserver host's own
  configuration to make or not; the play installs none").

## Decisions

The team coordinator, 26 Nov 11:07Z, answering Q1 and Q2. Each is reversible on the owner's word.

- **Q1, the sudo on the serving host:** a narrow sudoers rule on the serving host, declared in that
  host's own IaC, allowing only the seat issue, reissue and read for the owner's existing login, with
  NOPASSWD. No interactive password sudo: least privilege (one fixed command, not the owner's whole
  sudo), and it works with no tty. Shape: D1.
- **Q2, where the route lives:** declared, not asked. Which host serves a team is tracked config on
  the team's own record in the laptop's host_vars (undeclared state in a seat store would be drift
  under Everything-is-IaC). Field: D2.
- **ssh, not a bus-carried request:** kept. The reasons are D1's last bullet.

## Design

### D1. The serving host is reached by ssh pull, then `sudo -n` of one fixed command

- The verb runs on the laptop and ssh-es **into** the serving host (which has no ssh egress), as
  `docs/agent-bus-cross-network.md` prescribes: the owner's own login, ssh key and agent, no
  `ssh -t`: `ssh -T <route> sudo -n /usr/local/sbin/teamchat-admin member serve`.

- `sudo -n` never prompts: with the rule absent it fails at once ("a password is required"), and the
  verb refuses, naming the rule below and that it belongs to the serving host's IaC. No password is
  asked, fed or held anywhere; no agent seat holds or uses root on the serving host.

- **`teamchat-admin member serve`** is a new `ClassRoot` verb that takes **no arguments**: it reads
  one strict JSON request on stdin (capped, unknown keys refused) and runs exactly one of:

  | `op`      | Runs, with the request's fields                                                                                                                          |
  | --------- | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
  | `add`     | `member add --team <team> --prefix <repo>+<site>.<type> --seat next --avoid <parts> --kind <type> --human-text <true\|false> --credential password` (D3) |
  | `reissue` | `member reissue --team <team> --handle <repo>.<seat>+<site>.<type> --credential password`                                                                |
  | `list`    | `member list --team <team> --prefix <repo>+<site>.<type>` (D4, read-only)                                                                                |

  `<type>` is `podman` or `host` only and the credential is always `password`: no token, no LXC
  kind, no other member or team verb is reachable. The request holds no secret; the answer (the
  issued document, or the list) comes back on stdout, is held in memory, given to
  `placeissued.Place` in process and cleared (`seatadd`'s existing shape).

- **The sudoers rule, for the serving host's IaC to add** (`/etc/sudoers.d/`, `visudo -c` checked):

  ```
  <owner-login> ALL=(root) NOPASSWD: /usr/local/sbin/teamchat-admin member serve
  ```

  `<owner-login>` is the owner's existing login there. The path is `paths.AdminBinaryPath`, the
  link `play-teamchat.yml` installs (`tc_admin_link`). With no wildcard sudo matches the arguments
  whole, so the rule allows this one command line and nothing else. Correction (Phase 4 review):
  the rule first ended in `""`, which means "no arguments" only as a Cmnd's whole argument list,
  so after `member serve` it would have matched nothing. Unverified on a real host until Task 4.4.

- **Why a fixed verb, not a rule over `member add` and `member reissue`:** their values are free
  text, so such a rule needs `*`, and sudoers' `*` matches spaces, so no such rule is narrow.
  RESEARCH.md section 6.

- **Why ssh, not the bus:** the first seat has no voice on the bus to ask with; an agent issuing on
  request is the coupling the owner objects to and needs an agent with root; the credential would
  cross the homeserver. RESEARCH.md section 5.

### D2. The route to the serving host is declared on the team's own record

A team served elsewhere gets an entry in the laptop's `teamchat_teams` (untracked host_vars, the
owner's estate) with one new field:

```yaml
teamchat_teams:
  - team: <team>
    served_by: <ssh-host-alias>   # an entry in the owner's ssh configuration, never a hostname
```

- An entry with `served_by` declares the team served on another machine: the play installs nothing
  for it, and it takes no install field (`port`, `networks`, `humans`, `coordinator`, ...); the
  strict reader refuses one beside `served_by`. `state: absent` keeps its meaning (removed: its
  seats refused).
- `system.Life` gains a fifth answer (it has four today, `lifecycle.go:25-36`), declared served elsewhere: its seats can be taken, and
  `seats add` takes the route from the entry. The verb checks the route with
  `ssh -T <route> /usr/local/sbin/teamchat-admin version` (`ClassAny`, no sudo) before issuing.
- An undeclared team with no status record here is refused by `seats add`, in words naming the
  entry to add to host_vars. Seats already placed for an undeclared remote team keep today's
  behaviour (R59's "no record and no entry").
- The alias is private: it joins the private-names pin (`src-go/qa/privatenames`) so it cannot
  leak into a tracked file.

### D3. The serving host chooses the number

Reading the remote roster to pick a number races with other adders. Instead `member add` gains
`--seat next` with `--avoid <seat parts>` (the parts this checkout's pool already uses): the serving
host picks the lowest free number under its own roster lock and answers the handle in the issued
document. The local-team path uses the same, so the choice has one home on the serving side (`apply.nextFree`).

### D4. Recovery of an enrolled seat with no credential here (the reissue case)

- A read verb on the serving host, `teamchat-admin member list --team <team> --prefix <prefix>`,
  answers each handle under the prefix with its state, enrolment time and last login. Read-only,
  reached through `member serve`'s `list`.
- The laptop classifies each **enrolled** handle under this checkout's prefix: in this checkout's
  pool (held here, nothing to do); in another checkout's pool on this machine (`seatcheckouts`,
  never touched); in no pool on this machine (**lost here**).
- A lost seat is offered in words, never by number: "A seat of team A for this repository on this
  machine was enrolled on <date> and last signed in <when>, but its credential is not on this
  machine. Give it a new credential? It keeps its history; anything still signed in with the old
  credential is signed out." The other choice is a new seat. Yes runs `member serve`'s `reissue`
  for that handle and places it; the owner never sees the handle as a thing to type.
- Without a terminal (headless, a restore), nothing is chosen: the run refuses, naming the choice
  waiting for the owner and the command that asks it.
- `member add`'s enrolled refusal becomes a typed outcome (Task 1.2), so the verb tells "taken just
  now by another adder" (retry with `next`) from "this handle" without reading words.

### D5. How it fits

- `ccy-teams seats add <team> [--host]`: the verb. A team with a status record here issues locally
  (`SudoIssuer`, unchanged); one declared `served_by` issues over the route (`SSHIssuer`); a removed,
  undeclared-remote or declared-not-installed team is refused (R59's `system.Life`).
- The launch: `Adder.NewSeat` (R5) takes the same path, so `cc` in a checkout with no seat of a
  remote team asks to fetch one, in words (closes the add half of R91).
- R90's picker (Plan 00265 Task 4.2) calls this when the checkout holds no seat; it lists a lost
  seat as a choice ("recover the seat this checkout used before") beside "a new seat".
- R75's `seats forget` deletes a retired team's pool seats here; this verb never deletes, and never
  offers a seat of a team `system.Life` calls gone.
- Retiring the other repository's scripts: once accepted on the laptop, their owner team is told the
  verb that replaces each and the sudoers rule to declare, and their headers' pointer (#416) is
  answered by a row on #416.

## Tasks

### Phase 1: buildable now

- [x] ✅ **Task 1.1**: [SPEC-seat-add.md](SPEC-seat-add.md) in this folder: the verb's expectations, numbered (S1...),
  each testable through fakes: inputs, the words each screen and refusal says (no seat number, no
  handle to type), exit codes (0, 1, 64, 78, cancelled), the secret rules (argv, stdin, memory,
  clear), the headless refusals, the `member serve` request schema and its refusals, and D1-D5's
  decision table (local, remote, undeclared, removed, lost, held elsewhere, race, no sudo rule).
- [x] ✅ **Task 1.2**: `member add`'s enrolled refusal as a named outcome, test first: `apply` answers
  a typed refusal (carrying the handle and its state) that `teamchat-admin` maps to its exit and a
  machine-readable reason in its error object, and `seatadd` recognises it instead of reading text.
  Red: a `seatadd` test that, given that refusal, expects a named recovery; it fails today.
  Defence Before Fix: the class is "a recovery a caller branches on that exists only as message
  text"; sweep `apply`'s other refusals a caller recovers from (the return and reissue states) and
  give each the same, or record that no caller branches on it.

### Phase 2: issue over the route

- [x] ✅ **Task 2.1**: `member add --seat next --avoid <parts>` on the serving side (D3), test first
  in `apply` and `admin`; `seatadd`'s local path uses it.
- [x] ✅ **Task 2.2**: `served_by` on a `teamchat_teams` entry (D2), test first: the strict reader
  (`teamchat/declare`) accepts it alone with `team` and `state`, refuses it beside an install field;
  the play installs nothing for it; `system.Life`'s fifth answer; the alias in the private-names
  pin; `localhost.yml.dist` and the docs' example.
- [x] ✅ **Task 2.3**: `teamchat-admin member serve` (D1), test first: no arguments accepted, one
  strict capped JSON request on stdin, `add`/`reissue`/`list` only, `<type>` podman or host only,
  credential always password; every other field or value refused before any work.
- [x] ✅ **Task 2.4**: `SSHIssuer`, test first over a fake `execx`: the argv is exactly
  `ssh -T <route> sudo -n /usr/local/sbin/teamchat-admin member serve`, holds no secret, never
  `ssh -t`; the request is the stdin; a failure carries stderr only; `sudo -n`'s "a password is
  required" is a named refusal citing D1's rule; the answer is cleared after placement.
  Choices: the request goes as `Cmd.Stdin`, not `execx.Feed` (a Feed carries a `Secret`, and the
  request holds none, S15); the route check and the rule probe run inside `Issue`, so S8's order
  has one home. S18's line is `seatadd.SudoersRule`, held to the argv by a test; Task 4.2's docs
  quote it, and that task adds the test holding the docs to the constant.
- [x] ✅ **Task 2.5**: `Adder.Add` for a team declared `served_by` takes the route instead of
  refusing 78; removed, undeclared and declared-not-installed teams are still refused (R59). The two
  hand-typed pipes in `seatadd.go` (the not-served-here and issued-not-placed errors) go: an
  issued-not-placed seat is recovered by D4, in words. They are instances of R90's class; R90's
  detector (Plan 00265 Task 4.2) must be red on them before they are removed.
  Done: `Adder.Where` (`system.Life.Where`) chooses `SudoIssuer` (here) or `SSHIssuer` (route);
  `ErrNoSudoRule` is 78. The not-served-here pipe went with S11's refusal, because its message
  claimed a route the verb now takes itself. **Open:** R90's detector does not exist yet (Plan
  00265 Task 4.2 unticked), so the issued-not-placed pipe stays as the instance it must be proven
  red on; Task 3.2's recovery replaces it after that.
- [x] ✅ **Task 2.6**: `Adder.NewSeat` (the launch) offers the same, in words, at a terminal; refuses
  headless, naming the command that asks.
  Done: for a team served over a route, `NewSeat` asks S38's question (`flow.Kit.Choose`, rows
  "Fetch a seat" and "Cancel", 130 on cancel or leave) and headless refuses 78 naming
  `ccy-teams seats add <team>`; a team served here is added unasked, as before. So that a launch
  reaches that question at all (lts-agentic-ccy#61: the named team fell to v1's "no team called"
  and its create wizard), `system.Resolve` takes a team the host_vars declare `served_by` as
  teamchat (`Sources.Served`, wired as `teamServed`). #61's wider ask (never the wizard for any
  unknown name) is not this plan's; it stays on that issue.

### Phase 3: recovery

- [x] ✅ **Task 3.1**: `teamchat-admin member list --team --prefix` (D4), read-only, test first, and
  `member serve`'s `list`.
  Done: root reads the team's roster file itself, owner-checked, as `restore` and `team seal`
  do (no team lock, no child, nothing written), and answers each handle under the prefix with
  its `state`. Decision: an enrolled handle's `enrolled_ms` is the roster's `since_ms`: the add's
  time, or for a member parked and returned the park's (a return and a reissue leave it); any
  other state's is null. `member serve` judges the carry gate on the verb it runs, as typed by name.
  **Decision 3.1-a (the owner's, 3 Dec 11:58Z):** "im not sure on this one actually - seems
  loike the helper design is wrong? maybe last sign in is somethi9ng that should be actively
  recorded somewhere so the helper just reads a non sensitive data source". Read by the
  coordinator: reading the devices' `last_seen_ts` through the admin API is rejected. What the
  member records by itself and a non-secret record carries is in scope, as one field and no
  device data. Design: the field is `last_active_ms` (it was `last_login_ms`). Every sync a link
  makes already marks its member online (HC-A1), and the homeserver keeps that presence's
  `last_active_ago` up to date while the member syncs, so the link changes nothing. `team.view`
  reads each enrolled member's presence through the client API (`matrix.Client.LastActiveAgo`,
  M54a, one GET as M54). That works because the admin shares main with every member. The view
  dates the read by its clock and carries it as `last_active_ms` in `status.json`'s member row.
  `member list` reads that row from the status record, with no token and no child. A null reads
  "no record yet", never "never". Rejected: a member-written `teamchat.active` state event,
  because it would open a type in main's power levels, loosen I3 and need a lock-step rollout.
  Rejected: a custom profile field, which anyone can read and whose Tuwunel support is not
  verified. **Open:** whether the pinned Tuwunel answers `last_active_ago`, and keeps it once the
  timers set a member offline, is checked only by `presenceCycle` in `matrix/tuwunel_test.go`
  (tag `tuwunel`), which no gate runs. Run it once with `FAKEHS_TUWUNEL_BIN` before Task 4.4.
  Rollout: a status record that carries `last_active_ms` cannot be read by a host binary built
  before this change, because the record is decoded strictly. The host's binaries (the health
  tick, `teamchat-admin` and `ccy-teams`) therefore move together, in one deploy. A seat's
  ccy-teams reads an older host's `last_login_ms` as no record.
- [x] ✅ **Task 3.2**: the lost-seat classification and the owner's question (D4), test first over a
  fake roster and the fake pools of two checkouts; a seat another checkout holds is never offered.
  Done: the classification (`seatadd/lost.go`): `enrolledListed` reads `member list`'s document
  (refusing another version, team, prefix or a handle outside it) and `lostHere` keeps the
  enrolled handles no checkout's pool on this machine holds. A seat a session holds keeps its pool
  record (`PoolSeat.Held`), so the pools alone say what this machine holds; an unreadable pool is
  an error, never "none held". Decision: a seat being placed (its claim directory) is held, never
  offered for reissue. `Issuer` gains `List` and `Reissue` (`SudoIssuer` through the same sudo,
  `SSHIssuer` as member serve's `list` and `reissue`, the route checked once per run). `Add`, and
  so `NewSeat`, lists first; with a lost seat it asks S31's question at a terminal (`flow.Here`
  crumbs, or the launch's) or refuses 78 headless in S33's words. Decision: a list that fails or
  is not this checkout's stops the add before any issue. Review item (2) done: a failure holding
  a bundle says S28's words. Item (3) stays open with Task 2.5's (R90's detector).
- [x] ✅ **Task 3.3**: the reissue run: `member serve`'s `reissue` over the route, placed; the old
  pool record, if any, quarantined by `Place` as today.
  Done with Task 3.2: "Recover" reissues the chosen handle and places it; an answer for another
  handle, a refusal or a failed placement is 1, the last in S28's words.

### Phase 4: fit, docs, retirement

- [x] ✅ **Task 4.1**: the R90 picker's "add a seat" and "recover" rows call this path (with Plan
  00265 Task 4.2). Done, decision 4.1-a taken by the coordinator under R90 (below).
  Built: the picker's new-seat row and its no-seat outcome go to `Teamchat.NewSeat`, wired as
  `Adder.NewSeat`, so "recover" is S31's question inside that add (one remote list per add, never
  one per picker draw). `TestChooseTeamsRecoversALostSeatThroughTheRealAdder` drives it through
  the App: the launch's heading, rows in words, the lost seat reissued and placed, nothing issued.
  Review item (3) done by Defence Before Fix: `project_seat_number_text` and the gate
  `seat-number-text` gained the shape "a member verb given a handle to type" (`--handle`), red on
  the issued-not-placed pipe, which is now S28's words (`notPlaced`, naming `--host` for a host
  seat and "at a terminal", review 261203). Besides it the sweep found `hot`'s park text (three
  Go findings: `v2ParkNoAdmin`, `parkCommand`, the refusal built from them) and one doc line.
  **Decision 4.1-a** (the coordinator, under the owner's standing rule R90): words or verbs
  replace each handle a person types.
  (1) `hot`'s park text: `parkCommand` is gone. `session remove <session> <team> --park` on a
  session already out of the team parks the member of the seat it last left there
  (`HotSeats.Left`: its released farewell, found in the checkout's pool), releasing it first if
  the session still holds it and refusing one another session holds; every unfinished park says
  "run ccy-teams session remove <session> <team> --park again", and a finished one marks the
  farewell parked (`HotSeats.Parked`), so the same command again has nothing to park. A seat the
  pool no longer has is an error; a farewell older than the session's launch is not kept (a
  launch writes none), which the "Nothing to park" line says. Its allowance row is removed.
  Reviews: [261203-41a-correctness-review.md](subagent-reports/261203-41a-correctness-review.md),
  [261203-41a-qa-review.md](subagent-reports/261203-41a-qa-review.md), dispositions in each.
  (2) and (3), kept with the reason, not "pending the owner": the rule and its gate now judge
  teamchat-admin's trees (`internal/teamchat/admin`, `internal/teamchat/reissue`,
  `cmd/teamchat-admin`; red 3 on fixtures, 4 on the tree). The four became one allowance,
  `reissue.command`, member reissue's one text, and the LXC doc's pipe keeps its gate row:
  `member reissue` keys a seat by its handle alone, and these seats are placed by a person's pipe,
  often on another machine, which no `ccy-teams` verb reaches to give a placed seat a new
  credential. Part (c), built to the design in
  [261203-41a-handoff.md](subagent-reports/261203-41a-handoff.md), retires both:
  `ccy-teams seats renew <team> [--host]` (`seatadd/renew.go`, RN1-RN6) renews this checkout's
  pool seats through the add's issuer, asking in words at a terminal and never renewing a held
  seat (headless 78); `teamchat seat handle --user U --team T --checkout DIR` prints an off-host
  LXC seat's handle, so the LXC pipe's `--handle "$(...)"` is the machine's. The fix texts
  (`reissue.Fix`, `reissue.LXCPipe`) name these; the allowance and the gate row are removed, and
  a quoted handle is now a finding (red 2 on the shape test). Open for the owner: several LXC
  seats of one team placed for one checkout make `seat handle` refuse (ambiguous), so that case
  still has no typed-handle-free renewal. The coordinator's further rulings: the rule's trees also cover
  `teamchat/carry` and `teamchat/restore` (red 1 fixture, 2 tree), whose pending-operation
  refusals now name `team apply --team <team>`, which finishes any pending operation; and a new
  shape, `--seat` given a number to type (red on the LXC add pipe), whose pipe now says
  `--seat next`.
  Part (d), follow-ups of (c)'s reviews: `member reissue` (and return, park, retire) refuses an
  empty or malformed `--handle` as usage before any team is read; the LXC pipe fails fast (the
  handle taken first, `pipefail` in a subshell, the bus's command quoted whole so ssh keeps
  sudo's empty prompt; run in bash with ssh faked as it joins words); `seat handle --role coordinator|worker` chooses among several seats by the newest roster their caches hold, and
  every refusal says the seats' roles in words, which closes the open case above but for two
  seats of the same role (open, for the coordinator: nothing yet names one without a number).
  Reviews: [261203-41a-d-correctness-review.md](subagent-reports/261203-41a-d-correctness-review.md),
  [261203-41a-d-qa-review.md](subagent-reports/261203-41a-d-qa-review.md). Open: a verb's
  `--help` exits 64 (or acts) across the Go commands, a defect class larger than one verb; its
  sweep is handed off ([261203-41a-d-handoff.md](subagent-reports/261203-41a-d-handoff.md)).
  Part (e), that sweep, by Defence Before Fix: the class "asking for help is not help" (a
  command or verb given `--help` exits non-zero, prints its usage only to stderr or not at all,
  or takes `--help` as an operand and acts: `ccy-teams rename <team> --help` set the name
  "--help"). No go/analysis rule can see it (it is behaviour, not a code shape), so the detector
  is a test: `internal/helpcheck` builds every command under `cmd/` and runs it, and every verb
  its dispatcher routes (each package's `HelpVerbs()`, built from the dispatch table itself), with
  `--help` in a sandbox (empty HOME, PATH with no program, no stdin), wanting exit 0, the usage
  on stdout naming the command or verb, and nothing written; a new command fails it until it is
  listed. Red on 104 runs across 21 commands (before the check that the usage names its command); the fix is `term.AsksHelp` answered by each
  dispatcher before any parser or precondition. Five commands are not held, each with its
  reason in the test (cc-claude and ccy-start-claude: the arguments are claude's; git-prompt-git:
  git's; claude-yolo: held by its own F8 test; ccc: turned off, issue #452); the owner approved
  leaving these five out on 3 Dec (journal of that day), and moving the commands not meant for
  a person to a `_ccy`-style prefix, the second half of that answer, is to be planned (the
  convention is issue #484's). The go-qa stage
  `help-detector` runs it on every src-go change, diff runs included (the built-in runner's diff
  mode reaches it only through its imports); the test reads the sources itself, so Go's test
  cache cannot replay a pass for a changed command. A verb's pass-through words keep their own
  `-h` (vmtest `member-ssh <member> df -h` runs `df -h`). Reviews:
  [261203-41a-e-correctness-review.md](subagent-reports/261203-41a-e-correctness-review.md),
  [261203-41a-e-qa-review.md](subagent-reports/261203-41a-e-qa-review.md), all findings fixed
  but the sandbox walk (it sees only the sandbox, not `/tmp`) and `-h` as an operand needing `--`
  (by design).
  **Two LXC seats of one team and role in one checkout (R90): the coordinator chose both (A)
  and (B), built test first.** `guest.Pick` (`member/guest/handle.go`) chooses for `seat handle`
  and for `guest remove --checkout` (which takes `--checkout`, `--role`, `--newest`, `--oldest`
  in place of `--key`; `--key` stays only as the host play's own way, which names one seat
  exactly): `--newest`/`--oldest` take the seat placed last or first (its seat.json's issue time,
  which a renewal moves on); at a terminal a numbered menu on stderr offers each seat as
  `seatchoice.Row` words it (role, last ran from its `conversation.json`, first prompt from its
  transcript under `~/.claude` or `CLAUDE_CONFIG_DIR`) with when it was placed; with neither and
  no terminal the refusal lists those rows (`exits.Said`) and names both ways. The LXC doc says
  all three; the menu marks the oldest and the newest, since over `ssh -t` it cannot feed the
  renewal pipe, which chooses by word. Reviews:
  [261203-41a-f-correctness-review.md](subagent-reports/261203-41a-f-correctness-review.md),
  [261203-41a-f-qa-review.md](subagent-reports/261203-41a-f-qa-review.md), dispositions in each;
  found with them, `ui.Lines` with no width wrapped its heading two cells wide (fixed by Defence
  Before Fix). Open, for the coordinator: a seat between the oldest and the newest of three or
  more of one role has no word a pipe can give. The write-up the choice was made from:
  `seat handle --role` refuses them, and `teamchat guest-remove` keys a seat by `--key`, which no
  screen shows. What a person sees of a seat is the launch chooser's row (`seatchoice.Row`): its
  role, when it last ran here, and its conversation's first prompt. Design, either choice keyed
  the same way for `seat handle` and `guest-remove` (which would take `--checkout` and `--role`
  in place of `--key`, through the same lookup as `seat handle`):
  (A) at a terminal, a chooser whose rows are the seats in those words, read from the seat's own
  state in the container (its seat record and transcript there); headless, the refusal lists the
  same rows and says to run it at a terminal. Needs the LXC side to keep "last ran" and the first
  prompt, which it does not read today.
  (B) words of order: `--role worker --newest` or `--oldest` (by placement time, which the
  seat's directory holds), with the refusal naming each seat by role and when it was placed.
  Smaller, but the words are not the ones the chooser shows.
  Built: both (journal entry of the decision).
- [x] ✅ **Task 4.2**: docs: `docs/agent-bus-cross-network.md` "A member on another machine" names the
  verb first, replaces the password-sudo pipe with `member serve` and gives D1's sudoers rule as the
  serving host's to declare; `served_by` beside the `teamchat_teams` example; `docs/agent-bus.md`'s
  seats section; the `ccy-teams` usage text.
  Done: the docs' pipes are gone (a seat issued but not placed is recovered by the next add, as
  the code's own message now says, review item 3 in Task 4.1); the rule's
  `""` dropped (D1's correction); the docs
  name that an older serving host without `member serve`'s `list` refuses every add over the route.
  `TestDocsGiveTheSudoersRuleAndTheServeArgv` holds the docs to `SudoersRule` and the ssh argv
  (red on the old docs, green on the new).
- [x] ✅ **Task 4.3**: a row on #416 for this verb; R91's add half pointed at this plan in the Plan
  00265 register.
  Done: R91's add half in the register; the #416 row "seat add from its own checkout" written once
  Phases 2-3 reached F44 (built; acceptance on real machines is Task 4.4).
- [ ] ⬜ **Task 4.4**: acceptance on the laptop against a real serving host whose IaC has declared
  D1's rule: a new seat of a remote team, and the live lost seat recovered; `acceptance.bash` in this
  folder, run through `meta-deploy.bash` on the machine it judges. Then the other repository's team
  is told to delete the two scripts.
  **Open (owner and host):** needs the serving host's IaC to declare the rule (checked there with
  `sudo -n -l`), a laptop with the team declared `served_by`, and this branch deployed on both.
- [ ] ⬜ **Task 4.6**: decision 3.1-a's Tuwunel check, done before Task 4.4: `go test -race -tags tuwunel -run TestTuwunel ./internal/teamchat/matrix/` with `FAKEHS_TUWUNEL_BIN` naming the pinned
  binary. `presenceCycle` must find `last_active_ago` after a sync and after the timers set the
  member offline. Until this passes, a null `last_active_ms` might be a homeserver that never
  answers the field, not a quiet member.
- [ ] 🔄 **Task 4.5**: `qa-reviewer` over the plan's full diff.
  A pass over the diff to Task 4.2: [261202-qa-review-phase4.md](subagent-reports/261202-qa-review-phase4.md),
  every finding fixed (its disposition at the end). A pass after Task 4.1:
  [261203-qa-review-task41.md](subagent-reports/261203-qa-review-task41.md), with the correctness
  review [261203-task41-correctness-review.md](subagent-reports/261203-task41-correctness-review.md);
  every finding fixed, decision 4.1-a since taken (Task 4.1). A last pass is due once Task 4.4 is done.

## Owner questions

Both answered by the team coordinator, 26 Nov 11:07Z; reversible on the owner's word (Decisions).

- **Q1** (answered): How does the laptop get root for the seat verbs on the serving host? A narrow
  NOPASSWD sudoers rule for the owner's existing login, declared in the serving host's own IaC,
  allowing only the fixed `member serve`; no password sudo. D1.
- **Q2** (answered): Where does "team A is served by <ssh host>" live? Declared on the team's own
  `teamchat_teams` entry in the laptop's host_vars (`served_by`), not asked or kept in a seat store.
  D2.

## Success Criteria

- [ ] In team A's checkout on the laptop, one `ccy-teams seats add <team>` (or a `cc` launch) adds a
  seat of a team declared `served_by`, asking no password and only real choices in words.
- [ ] The live lost seat is recovered by the verb on the owner's word, keeping its history.
- [ ] No seat number or handle is shown as a thing to type on these paths (R90's detector green).
- [ ] The secret tests pass: no secret in argv, nothing printed, the answer cleared.
- [ ] The serving host's sudoers rule allows exactly one command line with no wildcard.
- [ ] The other repository's two scripts are deleted by their team, this verb named in their place.
- [ ] QA passes and `qa-reviewer` finds nothing blocking.

## Risks & Mitigations

| Risk                                                        | Impact | Probability | Mitigation                                                                                            |
| ----------------------------------------------------------- | ------ | ----------- | ----------------------------------------------------------------------------------------------------- |
| A reissue signs out a seat another machine still uses       | H      | L           | Only handles in no pool here are offered; the words say what is signed out; the owner decides         |
| Two adders race for one number                              | M      | M           | The serving host picks under its roster lock (D3); a lost race is a named outcome (Task 1.2)          |
| The issued answer leaks into argv, a log or a pty           | H      | L           | Request on stdin, answer on stdout, no `ssh -t`, the tests of Task 2.4                                |
| The NOPASSWD rule lets the owner's login do more than issue | H      | L           | Q1 decided: one fixed command, no arguments, no `*`; `member serve` refuses all but add/reissue/list  |
| The serving host's IaC has not declared the rule            | M      | M           | `sudo -n` fails at once; the verb names the rule and whose IaC adds it (Task 2.4)                     |
| A remote team's route is not declared on a laptop           | L      | M           | Q2 decided: `served_by` in host_vars; `seats add` refuses naming the entry to add (D2)                |
| A running container's network policy lacks the team's bus   | M      | H           | Reported, unchecked: the add widens the policy (`ccy --connect`'s, to confirm) or refuses first (S40) |

## Delivery & Milestones

<!-- Curated milestones + delivery commit hashes only (git is the SSoT for
     "when" — do not add dates). The blow-by-blow activity log lives in
     JOURNAL/ — see CLAUDE/PlanJournalling.md. -->

- Plan written.
- Q1 and Q2 decided by the team coordinator; D1 and D2 revised to match.
- Phase 1: [SPEC-seat-add.md](SPEC-seat-add.md) (`fe1f9161f`); `member add`'s state refusal typed
  end to end (`apply.StateRefusal`, error class `state`, `seatadd.Refused` and its bounded retry).
- Task 2.1: `member add --seat next [--avoid]` chosen under the team lock (`apply.nextFree`,
  n2d-D15 kept by `pendingNext`); `seatadd` asks it and checks the answer's handle (S22), the
  S25 retry retired; SPEC-n2d MO4, MO5, D15 and D21 amended.
- Task 2.2: `served_by` read into `declare.Declaration.Served` (never `Teams`, so no install path
  sees it); `system.Life.Where` answers `{Here}` or `{Route}` (`DeclaredServed`, the Declared seam
  now returns `system.Entry`); the play's `tc_teams` drops served entries; the route is pinned by
  the private-name guard. Decision: a served entry may be `state: absent` (removed, refused as
  R59's absent case).
- Task 2.3: `teamchat-admin member serve` (`admin/memberserve.go`): no arguments, one strict
  request of at most 4 KiB on stdin, `add` and `reissue` run `memberVerb` in process with a
  password and the prefix's type as the kind; `list` is in the schema and fails 1 until Task 3.1
  builds `member list`. Decision: an empty `avoid` list sends no `--avoid`.
- Task 2.4 (`9e45f1de1`): `SSHIssuer` (route check, rule probe, `member serve` with the request on
  stdin; stderr's last line only on a failure) and `SudoersRule`, held to the argv.
- Task 2.5 (`0bf25c46f`): `Adder.Where` routes the issue (here, route, or S11's refusal).
- Task 2.6 (`f1586474f`): `NewSeat` asks "Fetch a seat" or "Cancel" at a terminal, refuses 78
  headless; `system.Resolve` takes a `served_by` team as teamchat (CCY 3.124.201).
- Phase 2 review ([subagent-reports/261202-qa-review-phase2.md](subagent-reports/261202-qa-review-phase2.md)):
  nothing blocking. Open for later tasks: (1) whether sudo matches D1's `""` form after literal
  arguments, checked with `sudo -l` on a real serving host before Task 4.2 copies the line and in
  Task 4.4's acceptance; (2) a status refresh failing after an issue reports "nothing was issued"
  over a bundle (both issuers), which belongs with S28 in Task 3.2; (3) the issued-not-placed text
  names a local reissue for a route team, replaced in Task 3.2; (4) the play skips a malformed
  served entry instead of refusing it, for Task 4.1 or a fix of Task 2.2.
- Task 3.1: `teamchat-admin member list` (`admin/memberlist.go`), read from the roster file;
  `member serve`'s `list` runs it, carry-gated.
- Decision 3.1-a (the owner's): `last_active_ms`, the members' presence `last_active_ago` read
  by `team.view` into `status.json`, then by `member list`. S31 says "no record yet" for a null.
- Task 3.2, first part: S30's classification (`seatadd.enrolledListed`, `seatadd.lostHere`) over
  every checkout's pool on this machine.
- Tasks 3.2 and 3.3: the list, S31's question, S33's headless refusal and the reissue run in
  `Adder.Add` (`seatadd/lost.go`); review item (2) done, (3) open with Task 2.5's.
- Task 4.1: the picker's rows proven to reach `Adder.NewSeat` and S31's recovery through the App;
  R90's rule extended to a handle to type (`--handle`), red on review item (3), which is now S28's
  words; decision 4.1-a raised for the two other instances.
