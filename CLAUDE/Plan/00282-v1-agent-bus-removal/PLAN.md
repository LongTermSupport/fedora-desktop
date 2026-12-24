# Plan 00282: v1 agent bus removal

**Status**: In Progress (Task 0.1 and Port 1 built; Task 1.1 built, its host run queued; Task 1.4's image half built; owner
decisions D1-D3 decided 24 Dec, each by its written default, D4 decided 3 Dec; 4 Dec: v1 is to be fully removed, Phase 1 proceeds; 7 Dec: the owner
chose deactivation over removal for now (D5, Task 0.4), and plain `create` is to make a v2 team only)
**Created**: 2026-12-02
**Owner**: dev
**Priority**: High

## Overview

The owner's request, verbatim: "v1 is DEAD and NOT IN USE ANYWHERE AT ALL ANYMORE - we MUST fully
remove it and stop being confused by it. We DO need to do a final sweep (fable) to check for v1
features and capabiloities that have not been replicated into v2 ... some we migth genuinely want
ot dorp, but i suspect many are simply not done yet". On the shape of the plan: "I dont have any
opinion on this really its too low level so I'm happy to go with a well audited and researched
plan here".

v1 is the agent bus (`agent-bus`, `agent-bus-install`, `pingbus`, `play-agent-bus.yml`,
`agent_bus_*` variables, the v1 kit in the ccy image). v2 is `teamchat` (`teamchat`,
`teamchat-admin`, `play-teamchat.yml`, `teamchat_*` variables). This plan takes v1 out of the
repository and off every host, after first moving the few things v2 still borrows from v1's
files, and records which v1 capabilities v2 should gain (ports), which go for good (drops), and
which the owner decides.

It rests on two research files, both read from `origin/F44` at `dfa402d2d`:

- [RESEARCH-sweep.md](RESEARCH-sweep.md): the final gap sweep. Parts A (`ccy-teams`), B (the
  member side), C (host and admin), D (deletion inventory and order), E (what the plans record).
- [RESEARCH-review.md](RESEARCH-review.md): an independent review of the sweep. It confirms every
  blocker, corrects five statements, adds the usage evidence (section 3) and changes priorities
  (sections 4 and 6). Where the two disagree, this plan follows the review.

Plan 00209 owns v1's retirement (its Task 6.5); this plan is that task's execution. Plan 00178
owns the v1 history export whose owner read (its Task 2.2) gates the data purge.

## Goals

- No host runs, holds or can start anything of v1: software, units, sudoers file, user,
  `agentbus0` network, state roots (the purge waits on Plan 00178 Task 2.2).
- The main playbook runs the v2 play; Element and the Lightning client keep working for v2 teams
  under v2 names and variables.
- No v1 code, config, test, gate row or doc remains in the tree, except the v2 separation gate's
  name list that keeps v1 names from coming back.
- `ccy-teams` is one program over one system, with no v1 branch.
- Each v1 capability is ported, dropped with a stated reason, or decided by the owner.

## Non-Goals

- Migrating a v1 team or importing v1 history (decided against: Plan 00209 OD-D4; the history is
  exported by Plan 00178).
- Tying the ports to the deletion. The ports are their own work and the removal does not wait on
  them (review section 6, item 4).
- `teamchat-admin redact`: not a v1 feature (review section 2, item 4). It stays in Plan 00209's
  own backlog.
- Plan 00209 backlog items R12 (b), (c) (conversation lock, `--continue` ban) and R8 (host load
  in the container): v2 backlog, not v1 capabilities (review section 2, item 5).

## Context & Background

- Last dated v1 use: 2026-11-24 (the v1 play left the deploy queue; the v1 history export ran).
  The first `teamchat` command in the reviewed transcripts is 2026-11-25 (review section 1).
- Four findings change the removal itself (sweep top section): the main playbook imports only the
  v1 play (`playbooks/playbook-main.yml:48` at `dfa402d2d`; since Task 1.1 the v2 play, line 51); v2's Element and Lightning CA tasks are imported
  only by the v1-named `play-agent-bus-element.yml:215,229`; no removal play exists
  (`agent-bus-install remove` is per team); the ccy image ships the v1 kit and
  `ccy-start-claude` requires it when the v1 mount is passed (`ccystart.go:179-199`).
- `src-go/internal/teams` has 35 subpackages, 22 of which import a v1 package: it is a rewrite,
  not a deletion (sweep Part A 4, Part D 3).
- The review re-read the code claims and the usage. Its corrections: "no file matches
  `absent`" is true of file names only; the dropped "dry run" is the verb `pingbus validate`;
  `wait`'s default is at `tc/member/client/client.go:118`; `redact` is not a v1 gap; the host
  `cc` route never refused in v1 (the refusal was `agent-bus-claude`'s). 24 of the 48 port and
  drop rows were not re-read by the review and stand on the sweep's word.

## Tasks

### Phase 0: Prove no host runs v1

- [x] ✅ **Task 0.1** (built and lint-clean; its acceptance is Task 0.2's host runs): Write `triage.bash` in this folder (on `_planlib.inc.bash`, read-only; `probe-state.bash` and `probe-usage.bash` are its two legs)
  carrying the review's host probes (review section 3.2, commands 4 and 5): `agent-bus*` units
  and their last journal lines since 2026-11-20, `ccy-teams --list`, the applied-team stamps
  under `/var/lib/agent-bus-applied/`. It also counts the v1 export's event types, pings by verb
  and question types (command 1), sudo's log of `agent-bus` verbs (command 2) and the humans'
  shell history for `ccy-teams`, `agent-bus`, `pingbus` (command 3). Verdict line: v1 live or
  not, with a coverage line.

  - Acceptance: the script runs on a host with no v1 and on the host that held v1 data, and
    names any v1 unit active, any team applied, any v1 declaration.

- [ ] 🔄 **Task 0.2** (queued in `meta-deploy.list`; the laptop reported v1 live on 3 Dec and again on 14 Dec, JOURNAL 2026-12-14 11:05 finding): Queue the triage in `CLAUDE/Plan/meta-deploy.list` and have it run on every
  host that ran v1. Record each host's verdict, anonymised, in `JOURNAL/`.

  - Acceptance: every host reports no v1 unit running and no v1 team declared or applied. A host
    that reports v1 live stops Phase 1's host run until the owner says otherwise.
  - Laptop (3 Dec): v1 installed and running, 4 v1 teams (services, backup and health timers
    active) and one v2 team; no v1 commands in shell history. Acceptance NOT met there. The run
    failed on three triage defects (JOURNAL 2026-12-03 11:41 action, items 1-3; the 11:41
    finding names two of their symptoms, and that action sweeps a fourth fix of the same class), fixed with `test-probe-state.bash`; the entry stays queued
    for a clean run.
  - Noted, not fixed: that run's `changed-plays` entry ran 16 plays where its description named
    about 4.
  - Owner, 7 Dec 17:14Z, verbatim: "ok v1 stuff should be removed now, the --teamchat flag should
    not be required and it should only be possible to create a v2 team". Then 17:49Z, verbatim:
    "i said for now we skip removal and just "deactivate"". So D5 stands: v1 is deactivated
    (Task 0.4), not removed, for now; the removal phases wait. Plain `create` makes a v2 team.

- [x] ✅ **Task 0.3**: Plan 00178 Task 2.2 (the owner reads one `history.md`) is answered, or the
  owner waives it in writing. This gates the purge of v1 state (Task 1.3's purge leg) only, not
  the code deletion.

  - Waived: the owner cancelled Plan 00178 Task 2.2 on 2 Dec ("drop it lets just wrap this up -
    time to move on"); the exports stay on the host, verified.

- [ ] 🔄 **Task 0.4** (built; owner decision D5): Deactivate v1 before the ccy extraction, its code
  left dormant. Every route that would create, start, join or apply a v1 team refuses through
  `internal/teams/deactivated`, naming `ccy-teams create` (a command exits 78; a picker line
  prints the refusal and returns to the list): the launch verbs
  (`launch-args`, `seat-check`, `seat-take`, `cc-run`, so `ccy --teams`, Quick Launch, restore,
  restart and `cc --teams`/`--bus`), `apply` and `lxc-add` of a v1 team, `restore`, `session add`/`move` on a v1 session, the chooser's scope widening,
  and the picker's start, LXC, update, restart and settings lines on a v1 row (saving settings
  applies the team); `ccy-teams apply` with no argument is a usage error (exit 64); its v1
  start-up offers are
  not asked. `ccy-teams create` (with or without `--teamchat`), the picker's create offers and
  the chooser's create row and unknown-team offer all run the v2 wizard (Task 2.6 (c)); the v1
  create wizard stays in the tree, unreached. A ccy launch on no team carries no v1 kit
  (CCY 3.124.693). `ccy-teams remove` and `backup` still take a v1 team down. Both v1 plays are
  unedited, so `changed-plays` does not rerun them.

  The ccy trees here are frozen (Plan 00270), so the code half was ported into
  `lts-agentic-ccy` and released as ccy 0.1.22 (`*_deactivated_test.go` files and the help
  goldens are its tests); this repository carries only the plan, the docs and the pin.
  The docs that still called v1 live (`docs/ccy.md`'s `--teams` section, the protocol page, the
  docs index, the comments of host `cc` and `cc-teams.bash`, and the header of the launcher's
  `lib/agent-bus-membership.bash`) now say it is refused.

  - Acceptance: once the F44 release pin names ccy 0.1.22 (its own commit, with its host run in
    `meta-deploy.list`), the laptop's triage (Task 0.2) runs clean of new v1 use, and the
    laptop's four v1 teams come down through `ccy-teams remove`.

### Phase 1: Removal blockers

These are the only steps whose absence takes something away from a v2 human today, so they land
and run before anything is deleted (review section 6, item 3).

- [ ] 🔄 **Task 1.1** (built; host run queued): The main playbook imports `play-teamchat.yml` where it
  imported `play-agent-bus.yml` (now `playbook-main.yml:51`, its `when` at 52), and stops importing
  the v1 play. `RUN_BASH_AGENT_BUS_READ_ONLY_SUDOERS` is dropped from `run.bash` (done by
  `ecd13e292`, run.bash 1.41.0).
  - Acceptance: `ansible-playbook --syntax-check` of the main playbook passes; a host run of the
    main playbook applies the declared v2 teams and touches no v1 object.
  - Owner, 4 Dec (questions room, JOURNAL 2026-12-04 decision): "I ahve already said v1 shoudl be
    fully removed, V1 should be FULLY REMOVED"; and "we can bug fix on fedora-desktop whilst its
    still hosting code - but new features must be post extraction" (Plan 00270 waits on v1 being
    gone). That is the owner saying otherwise to Task 0.2's stop for the code and the removal
    play; it does not authorise the purge, which Task 0.3 still gates.
  - Built: the import carries `when: teamchat_teams is defined or teamchat_owner_group is defined`. A host that declares neither skips the play whole (its input checks too); one that
    declares teams without the group is refused by the play's own input check, naming the group.
    `scripts/test-teamchat-play-jinja.bash` (gate `teamchat-play-jinja`) reads the main playbook:
    one guarded import of the v2 play, none of the v1 play, the `when` rendered over four
    declarations, and the real play run under it (become off) for the skip and the refusal; red
    on the old main playbook and on an unguarded import. Syntax check passes (with a scratch
    vault password file: a worktree has none, issues #215 and #332). `run.bash` 1.41.0 drops the
    input (its headless test checks the old name declares nothing); the docs follow.
  - Queued: `playbooks/playbook-main.yml` in `meta-deploy.list`. The v1 services are not stopped
    and nothing of v1 is deleted: the v1 play simply no longer runs from the main playbook. It is
    still in the tree, so `changed-plays` can still run it by path on a host whose ledger records
    it, until Task 4.3 deletes it.
- [ ] ⬜ **Task 1.2**: Element and Lightning move to v2 names and variables (sweep Port 8 and 14,
  Part C H8-H14). A teamchat Element/Lightning play on `teamchat_*` variables imports
  `tasks/element-team-ca.yml`, `tasks/lightning-team-ca.yml` and `tasks/https-team-ca.yml`
  (renaming their `agent_bus_element_*` inputs), keeps the watchdog, memory cap and notification
  units under v2 unit names, and renames `cmd/agent-bus-lightning` and `internal/lightning`'s v1
  inputs. The `meta-deploy.list` entry for `play-agent-bus-element.yml --tags agent-bus-lightning` is replaced by the new play. `internal/matrixclients/clients.json` becomes
  its own source of truth (no byte-equal test against `helpers/pingbus/matrix_clients.json`).
  - Acceptance: on a host, a v2 team's human still trusts the team CA in Element and Lightning,
    the Lightning units run under their new names, and the old v1-named units are gone.
  - Built: `internal/matrixclients/clients.json` is its own source of truth (the byte-equal test
    is gone; the guards read the embedded list; the named-by-hand guard still allows the old
    pingbus copy until v1 goes). CCY 3.124.400 (the package doc is image source).
  - Survey: the CA task files are already neutral (`element_team_ca_*`, `lightning_team_ca_*`;
    only comments name v1) and already read v2's roots, so the v2 play can import them as they
    are. The v1 play (`optional/common/play-agent-bus-element.yml`) feeds them from
    `agent_bus_element_teams`.
  - Design call (the coordinator's; the owner may overrule, and each part is reversible): a v2
    team's client and Lightning settings are optional keys of its `teamchat_element_teams` entry,
    under the v1 names (`client`, `lightning_diagnostics`, `lightning_look_from`; absent is
    today's default). `url` and `server_name` are never declared (the approved record's), and
    the CA is the play's, from v2's CA root.
  - Built: the declaration's reader validates those keys (`teamchat/declare`; `teams/v2decl`
    reads through it) and `teams/declwrite` keeps them when it edits the block (tested). CCY
    3.124.410 / container 2.84.410. `internal/lightning` has a v2 path (`v2.go`): the list on
    stdin is an entry's own keys, a Lightning team's url comes from its approved record (held to
    the v1 `base_url` rules), the user check is v2's recorded consent (`element.Consented`) and
    the v1 pingbus-bundle refusal stays on the v1 path only. New command `cmd/teamchat-lightning`
    beside the v1 one (which, with `play-agent-bus-element.yml` and its queue entry, is not
    touched); launcher `teamchat-<team>-lightning.desktop`, units `teamchat-lightning-watch` and
    `teamchat-lightning-capped@`, drop-in `teamchat-memory-cap.conf`. A test reads the removal
    play's family (`agent_bus_removal_family`) and holds that none of those names starts with it.
    New play `optional/common/play-teamchat-element.yml` (syntax-checked) imports the two CA
    task files (`element-team-ca.yml`, `lightning-team-ca.yml`, which pull in `https-team-ca.yml`)
    with `teamchat_*` inputs, plus `element-desktop.yml` and the Go command build, and runs the
    command, units and cap.
  - Review fixes: v1 and v2 share a team's instance folder, so the v2 path refuses, before any
    write, a team whose existing instance records a homeserver other than its approved record's
    (naming both, leaving the session untouched); `ccy-teams` refuses to take down a team another
    team's `lightning_look_from` names (naming that team) and the play fails with a clear message
    on such a pair; `tasks/element-team-ca.yml` names the caller's store variable
    (`element_team_ca_store_var`, v1 default unchanged). `copy-look` skips the consent check on
    purpose: it writes only appearance keys into an existing instance, never a homeserver or a
    session. The 3.124.410 changelog no longer claims an image rebuild effect.
  - CI fix (3.124.520 / container 2.84.520): the two Lightning user units are no longer static
    files (`TestNoTeamchatUnitIsAStaticFile`): their text is Go, in `unitfiles.UserUnits`,
    judged in `madeUnits` (so each carries the six v1 paths as inaccessible; not yet run on a
    host), the command prints each (`teamchat-lightning unit <name>`) and the play places that
    text. The two `files/home/.config/systemd/user/teamchat-lightning-*` files are deleted.
    `qa/teamchatseparate` is named on the routing row of the files it reads
    (`scripts/qa-routing.tsv`).
  - The memory tripwire (Plan 00268 Task 1.8) is carried across (issue 541): the v2 list and
    the declaration take `lightning_tripwire` (`false`, or `{trip, max}` held to v1's rules),
    the play arms every Lightning team by default (diagnostics on, 3G trip, 4G max, the team's
    own keys win) and refuses a max above `teamchat_lightning_memory_max`, the v2 watch has the
    cgroup, pidfd and pause v1's has, and each path's watch acts only on its own list's teams
    (watch W22), so v1 and v2 never watch one instance twice. Built, not run on a host.
  - Remains, not done: the new play is NOT in `meta-deploy.list`; it is queued, and the v1
    `--tags agent-bus-lightning` entry dropped, when Phase 1 allows a host run. Until v1 goes both
    memory-cap drop-ins apply (a kill at the cap raises both notifications). `ccy-teams` opens a v1
    team by `lightning.Launcher` (the v1 name, `ops.Launcher`, unchanged); a v2 team's open
    (`login.OpenV2Team`, the board's Open in Element row) reads the v2 declaration
    (`v2decl.Load`, `teamchat_element_teams` client) and for a Lightning team opens
    `lightning.LauncherV2` (`teamchat-<team>-lightning.desktop`), tested in
    `login/v2open_test.go`. Not switched: a v2 Lightning team with no launcher is refused naming
    the teamchat Element play, not set up, because ccy-teams cannot run a play (a host run, and
    `element apply` writes Element's launcher only); "Open every team" stays v1-only. Acceptance on a host (CA trusted in both
    clients, new units running, old units gone) is unrun, so the task stays open.
- [ ] ⬜ **Task 1.3**: Write the v1 removal play (Plan 00209 Task 6.5; design
  `DESIGN-v2-D-migration.md` 7.2 steps 4-7). It refuses to run while any v1 team is declared or
  applied; removes v1's unit templates and instances, `/usr/local/{bin,sbin,lib,share}/agent-bus*`,
  the sudoers file, the `agent-bus` user, the `agentbus0` connection, v1's firewall rules and the
  v1-named Lightning units; and, behind an explicit purge switch gated on Task 0.3, the state
  roots `/etc/agent-bus` and `/var/lib/agent-bus*`. It is written while `agent-bus-install` and
  the v1 file list still exist in the tree. Plan-local `remove-v1.bash` and
  `remove-v1-acceptance.bash` (with a coverage line) drive it.
  - Built, not run: `playbooks/imports/play-agent-bus-v1-removal.yml` (syntax-checked), with
    `remove-v1.bash` (`--purge-state` sets the purge switch, off by default and gated on Task 0.3)
    and `remove-v1-acceptance.bash` (eleven checks and a coverage line: eight on the host, then
    three refusal probes that inject a declared team, a team.json record and a failed unit as
    extra vars). They are not named `deploy.bash` and `acceptance.bash` on purpose:
    this plan folder is in the `meta-deploy.list` queue for its triage, and the queue runs a
    folder's `deploy.bash` and `acceptance.bash` on every host, which would run the removal.
    Whoever queues the removal adds a separate entry or renames the two once Task 1.2 and each
    host's triage allow it. The play refuses while a team is declared in `agent_bus_teams`, any
    `/var/lib/agent-bus/*/team.json` exists (an installed team whose stamp is gone), a stamp exists
    under the applied-stamps directory, or a homeserver unit is active, activating, reloading or
    failed. The switch is passed as JSON (`-e '{"agent_bus_removal_purge_state":true}'`) so the
    strict boolean assert holds. The v1 system user is deleted only with the purge, so its UID
    cannot be reused over the secrets in the state roots. **Task 1.1 must land first**:
    `playbook-main.yml` imported `play-agent-bus.yml` until Task 1.1 (`ecd13e292`), so a main run after the removal
    reinstalls v1. It finds every object by
    v1's family name (the firewall rules are judged from the state-root records). Not queued: a
    queued run reaches every host at once. The owner or coordinator queues it after Task 1.2 and
    each host's triage (Task 0.2) shows no v1 team. Remains: the host runs (twice, then
    acceptance) on a host that held v1.
  - Acceptance: run twice on a host that held v1, it removes every listed object and then changes
    nothing; `remove-v1-acceptance.bash` finds none of them; it refuses on a host with a v1 team.
  - A team can be left half removed: `ccy-teams remove` declares the team absent and runs the
    play, but does not declare the team's LXC members absent, so the play fails at its LXC join
    step (a present member of a team not declared present) after it has already removed the team.
    The host then holds the team's LXC member entries still present, their bundles, their sessions
    and seat records. The removal play must find and clear these too, or refuse with what to do.
    Logged as lts-agentic-ccy issue 190 (remove also has no non-interactive mode).
- [ ] 🔄 **Task 1.4** (image half built; host libs wait on Phase 3): The ccy image drops the v1 kit: `Dockerfile` (`:27-28,86-91,566-576,586-588`),
  `tasks/claude-yolo-image.yml` (`:11,284-336,435-436,460`), `image-source-paths`, the git-hook
  image libs, `entrypoint.sh`'s `PINGBUS_*` guard, `internal/ccystart`'s v1 branch and its parity
  test, `claude-yolo`'s two v1 libs and v1 lines, `cc` and `cc-teams.bash` (rewritten to the v2
  path, not deleted). CCY version bump and changelog entry.
  - Acceptance: the image builds; a ccy seat and a host `cc` seat join a v2 team; a launch
    passing the old v1 variables is refused with a clear message.
  - Built, the image half (ccy 3.124.649, container 2.84.649): the builder stage builds no
    zipapp and no `pingbus-status-line` (and installs no Python); the play stages no v1 plugin
    or settings and removes `/opt/claude-yolo/optional/agent-bus` from the context, and the
    build fails if it is still there; `image-source-paths` regenerated, and the two git-hook
    image libs lose the zipapp (`bundle.py`) branch and skip the whole v1 kit tree;
    `ccy-start-claude` refuses a launch on the v1 membership mount, saying v1 is removed and
    naming `ccy --teams` over the v2 successor (`TestAV1LaunchIsRefusedNamingTheWayOn`); its
    parity oracle keeps only the no-team launches (`PINGBUS_MEMBERSHIP=off`, which the host
    still passes), the one proof of the supervisor wrap against the bash it replaced; the
    entrypoint's project-env guard covers `TEAMCHAT_*` only; `test-ccy-agent-bus.bash` holds
    the image and play to carrying no v1 kit.
  - Not done here, and why: `claude-yolo`'s two libs (`agent-bus-membership.bash`,
    `agent-bus-seats.bash`) are the shared `--teams` plumbing over `ccy-teams internal`
    (seat-check, launch-args, seat-take, bus-disconnected), which serves v2 teams too, so
    they go with Phase 3's `ccy-teams` rewrite; host `cc` and `cc-teams.bash` likewise. Until
    then the host still passes `PINGBUS_MEMBERSHIP` and a v1 `--teams` launch reaches the
    image's refusal.
  - Host effect (in the queued main run, which runs `play-claude-yolo.yml`): the rebuilt
    image refuses a ccy session launched or restored onto a v1 team; running sessions are
    untouched.

### Phase 2: Ports (not tied to the deletion)

In the review's priority order (review section 4). Each is its own commit and acceptance; none
blocks Phase 4. Numbers in brackets are the sweep's Port numbers.

- [x] ✅ **Task 2.1** \[Port 1\]: `ccy-teams wind-down <team>` and its menu line work on a v2 team,
  using shutdown's v2 resolvers to find the panes. Asked for on a v2 team on 2026-12-02. Built
  by Plan 00283's owner (shutdown's `ResolveV2`, shared with the shutdown flow; the same change
  is that plan's Tasks 1.4 and 3.2).
  - Acceptance: on a v2 team, wind-down types the instruction and compacts every seat's session,
    coordinator first, and ends none.
- [ ] ⬜ **Task 2.2** \[Port 4\]: from the picker and `session add`, add a running session to a v2
  team, move it, change its role, repair it (the picker's add gets the v2 pool chooser; move is
  add then remove). Asked for on 2026-12-02; regression R41 of 2026-11-25.
  - Acceptance: each line acts on a v2 session; none answers "not built".
  - Built (add, move, repair): a v2 team's menu has Add a running session (the seat comes from
    the team's pool; no seat or role is asked); a v2 session's menu has Add to a team, Move and
    Repair, over the v2 teams only; `session move` on a v2 session is the v2 add, then the v2
    remove (a failed add changes nothing, a failed remove says to run the same move again);
    `session repair` on a v2 session is a check that its keeper holds every seat, not a restart.
  - Role line, answered by Task 2.4 (see there): a v2 team's coordinator is declared, so
    `session role` answers "nothing to do" for the role the seat has and refuses the other by
    name; the picker offers no Change role line for a v2 session. `member set` sets only
    `--human-text` (checked in `admin/verbs.go`), so the sweep's "role apply and member set"
    route is a declaration edit plus the play, not a verb ccy-teams can run.
  - Skipped, needs a real machine: whether a v2 keeper can stop while its session lives is
    unverified (RESEARCH-sweep.md row 13), so repair reports and names the way on (relaunch the
    session) and starts nothing. If a real run shows a keeper can die alone, repair gets a restart.
  - Review fixes: a move (v1 and v2, one class) asks ONE question for the whole move, and
    neither half asks again, so a "no" cannot be taken for a finished half; a v2 move whose old
    seat is left but not released says the seat sweep releases it (a rerun would refuse); `move --coordinator` on v2 has its own refusal naming `teamchat-admin`; `session repair` on a v2
    session with no seats says there are none to check.
  - Known gap: the picker's `cannotBeJoined` returns "" for a v2 team, so a v2 team whose
    homeserver is down is refused only by `session add` itself, not before the session list.
  - Not ticked: `session role` no longer answers "not built", but it cannot change a coordinator
    (the declaration does, see Task 2.4), so the role line is answered and not built; the task
    stays open until the owner decides whether that answer closes it.
- [x] ✅ **Task 2.3** \[Port 2\]: `ccy-teams restart <team>` on a v2 team; the in-place restart
  stops reading the v1 membership generation (`restart/jobs.go:229-239`).
  - Acceptance: every v2 seat restarts and resumes its conversation.
  - Built: a v2 team's host ccy sessions (found by `shutdown.ResolveV2`) are closed through
    sessclose as `ccy-teams shutdown` closes them, their record put back (the close's end removes
    it), and started again by `conversation.StartPlan` (the seats' record carries the conversation
    a clean `/exit` removed), done once the session's seat lock is held (`seat.KeeperOf`). A
    record is read before anything is closed, and a session that does not close is never started.
    The picker's v2 team menu has a Restart line; `board.V2Refusal` is deleted with its test.
  - Skipped, needs a real machine: an in-place restart of a v2 session through a supervisor
    request (RESEARCH-sweep.md's restart row says an in-place restart needs a new supervisor
    request; whether a v2 keeper survives one has not been tried), so a v2
    restart is close-then-start, not in place. Not built: LXC seats (named, left out: restart them
    inside their container) and a stopped v2 session with no live holder (named by the finding as
    having no session; not checked here whether a `ccy-sessions` restore starts it). Proven by
    fakes only, not on a host.
  - Review fixes: each session's seat lock is asked again just before the close (tmux reuses
    names, as `shutdown`'s recheck); how a session resumes is settled before it is closed (no
    conversation, or one that would start fresh, leaves it running and named, and a fresh start
    after the close fails instead of starting); a session holding several seats of the team is
    checked and reported by all of them; Restart is a destructive menu line on both team menus
    (just above Close); `usage.txt` and `docs/agent-bus.md` say what a v2 restart does.
  - Not excluded, unconfirmed: the caller's own session is not left out of a v2 or a v1 restart;
    whether the caller can be a host ccy session of the team has not been checked.
- [ ] ⬜ **Task 2.4** \[Port 3, 5\]: seat rows and roles on the board: SESSION and RESTORE columns,
  Attach, restore on or off, Remove and Park over `teamchat-admin member retire` and `park`;
  make, stop or replace the coordinator over `role apply` and `member set`; `--role`,
  `--demote-current`, `--coordinator=` on hot add and remove.
  - Acceptance: the two v2 refusals in `hot/teamchat.go:32-33` are gone and the route they named
    exists.
  - Built (hot flags, `member park`): `hot/teamchat.go` no longer has the "not built" refusals.
    The seat's duty is read from the session's desired membership (the duty the host derived from
    the team's declaration). `session role` on a v2 session says nothing to do for the role the
    seat has (a host seat counts as a worker) and refuses the other by name; `add --role=worker`
    adds, `--role=coordinator` and `--demote-current` are refused; `--coordinator=` on `remove`
    and `move` is ignored for a worker's seat and refused for the coordinator's (and for a seat
    with no recorded duty); `remove --park` reads the seat's handle from the seat store
    (`HotSeats.Handle`), removes the seat, then runs `sudo teamchat-admin member park` through
    the new `teams/memberadmin` (sudo adapter, one argv, handle and team parsed first). A park
    that fails names the command that finishes it. The picker's v2 session menu has Remove and
    park its member.
  - Finding, corrects the sweep (rows 3, 5): `teamchat-admin member set` takes only
    `--human-text` (`admin/verbs.go`), and `role apply` re-pushes the roles of the applied
    `team.json`. A team's coordinator is the `coordinator` of its declaration, so make, stop or
    replace the coordinator is a declaration edit (`teamchat_teams`), `team approve`, `team apply`,
    `role apply`, which the team's play runs. No per-handle verb exists to call.
  - Skipped, needs Task 2.6's declaration writer (`tc/declare/hostvars` writing
    `teamchat_teams`) and the approval route, an owner decision on who approves: make, stop and
    replace the coordinator from the board and `session role`/`--role=coordinator`; they refuse
    naming the declaration and the play.
  - Built (seat rows): a v2 host member's row has SESSION and RESTORE, joined to the seat store's
    holding (`teams/holdings`, shared with shutdown) and to what the holder's seat lock says
    (`seat.KeeperOf`, a lock probe): the session is shown as the holder only while its lock is
    held and ccy's tmux lists it; a leftover holding with a live same-named session is
    `(ended)`, a stopped one `(stopped)`, a lock held off ccy's tmux `(not on ccy's tmux)`, a
    broken holding `(holding unreadable)`, one seat held in two checkouts `(held in more than one checkout)` with both sessions in WHERE; "-" for no holder or an LXC seat; the seat store
    is read once a pass and an unreadable one is said once. RESTORE is the holder's record word.
    Its menu has Attach, restore on or off (`ToggleRestore` on the holder's record) and Remove /
    Remove and park (`session remove <session> <team> [--park]`, as the session menu); a
    holder that does not run keeps them, each saying why, and Attach, Remove and Park on it are
    refused by name and run nothing.
  - Remaining, not built: Remove or Park of a seat whose session is not running or whose seat
    nobody holds (`session remove` changes a running session only; `memberadmin` wires only
    `member park`, so parking such a seat by handle, and any `member retire`, needs the
    owner's decision on parking a seat nobody holds); make, stop or replace the coordinator
    (Task 2.6's declaration writer, D4). Seat rows are proven by fakes, not on a host. The task
    stays open.
  - `session remove --park`: the question says it parks (revokes the token); sudo is made ready
    before the question and any write; a seat left but not released is not parked and the
    command that finishes it is printed; `HotSeats.Handle` stays because `DesiredSeat.Seat` is
    the seat part (`1`), not the handle.
- [ ] ⬜ **Task 2.5** \[Port 6, 7\]: humans on the board (rows from the record's humans, new
  password, sessions signed in) and opening a team in Element or Lightning from the board.
  - Acceptance: a v2 team's humans are rows; their menu sets a password and opens the client.
  - Built: (1) a v2 team's humans are `KIND human` rows from the status record's `humans` (roster
    state; SESSION is the record's device count, as of the last health check). (2) Their menu has
    New password (Sign in for one with no session; asked first, default No when they have
    sessions, and a removed person has no lines) and List signed-in sessions, through
    `internal/teams/humanadmin`: `sudo teamchat-admin human password|devices --team --name`, the
    answer captured. (3) Open in Element on a v2 team row and a person's menu: the launcher
    `element apply` writes (`paths.ElementLauncher`), set up first after the owner answers the
    consent text (default No) with `element apply --consent` run as the user, the team alone on
    stdin; then the existing `systemd-run` launch. Proven by fakes only, not on a host.
  - Review fixes: the new-password question reads the person's sessions live (`human devices`)
    and takes its warning and its default (No when any) from that answer, never the record's
    count; a live read that fails refuses the line naming why. A command that fails after the
    password was set shows the password, closes the secret screen, then says the failure again on
    the normal screen and is a refusal, not a success. After an apply that wrote no launcher the
    person is shown apply's own stderr (or that it printed nothing), not a command to run by hand.
    The apply's stdin is built from the parsed team id, and the consent question says the answer
    is one consent for the user covering every team, saved before the profile is written.
  - Departure from the brief: `human password` makes the password itself (32 letters and digits,
    `humanPasswordForm`); there is no password to type, so no `Lines.Secret` prompt. The verb's
    JSON answer is captured through sudo (never printed), shown once on the secret screen, and a
    password set before a later failure is still shown beside the error.
  - Remains, not built: Lightning for a v2 team (no v2 play or client setting until Task 1.2; a
    v2 team opens in Element only, and says so); Open every team for v2 teams; the clipboard
    offer for a new password; the homeserver address in the sign-in screen (the record holds
    none); whether `element apply` runs as the user from the picker on a real host (it needs the
    approved url root wrote) is unverified. The task stays open for these.
- [ ] ⬜ **Task 2.6** \[Port 9-13\]: the `ccy-teams` wizards over a v2 team: `create` (and rename),
  `apply` with an applied-against-declared verdict, `remove` (guided take-down), edit settings,
  `lxc-add`, writing `teamchat_teams` and `teamchat_lxc_members` through `tc/declare/hostvars`.
  Each was used for real in v1 (review section 4). One sub-task each.
  - Owner decision D4 (below, decided 3 Dec: `ccy-teams` writes the coordinator change and asks
    the owner to approve it) gates the coordinator change on a v2 team, which is a declaration
    edit this task's writer makes: to build; until built it stays a named refusal.
  - Acceptance: each wizard writes a valid declaration and the play applies it.
  - Finding: `tc/declare/hostvars` (`teamchat/declare/hostvars`) only reads; no writer of
    `teamchat_teams` or `teamchat_lxc_members` exists yet, so sub-tasks (b) to (e) each need one.
  - Built (a), `ccy-teams apply <team>` over a v2 team (`teams/v2decl`): read only, runs nothing.
    A team is v2 when `teamchat_teams` names it (a v1 team never touches the v2 status record,
    which only the owner's group may read); a team on both systems is refused by name, and an
    unreadable record of a declared team refuses naming the team. `--all` stays the v1 apply and
    says on stderr which declared-present v2 teams it leaves out. The verdict compares name,
    people, the coordinator, the count of LXC members and each declared duty with the record;
    a member the record holds parked or lost is a Note with its state, never a change; it
    never says "as declared": it says "no difference the record can show" and lists what the
    record cannot say (port, server name, description, url, networks, trust, colour,
    connections per source, carried from, LXC members' container, user and checkout, and the
    coordinator when none is declared). It names the play and the approval
    (`teamchat_approve_teams`) as a separate step it never writes. Proven by fakes; what a real
    status record holds is unchecked.
  - Built, the writer: `teams/declwrite` edits `teamchat_teams`, `teamchat_lxc_members` and (so a
    take-down can drop it) `teamchat_element_teams` as entries through `internal/hostvars`' block
    replace; it refuses unless the file already reads as a valid declaration, the edited text
    passes the declaration's reader and site check, reads back as meant with every other key
    unchanged, and the file is what the edit began from; the mode is kept. Fixture files only.
  - Built, the wizards (`teams/v2wizard`, one prompts seam, proven by a scripted fake): (b)
    `ccy-teams settings <team>` and the v2 team row's Edit settings (display name, description,
    people, networks, owner, repositories keeping their branches, exclusions, path limit; port,
    listen, server name, forge API and removed people are not offered: v2 has no field or fixes
    them; the coordinator is a named refusal); (c) `create` and `rename`: plain `create` is the
    v2 wizard (the owner, 7 Dec: "it should only be possible to create a v2 team"),
    `create --teamchat` is the same, any other argument a usage error; the picker's two create
    offers and `ccy --teams`' create row and unknown-team offer (choose-teams, X offered as the
    id) run it too, start nothing for the new team and come back to the list or question; the v1
    wizard (`teams/create`) stays dormant under D5 (Task 0.4), unreached, and the bash suite
    drives the v2 wizard instead; (d) `lxc-add <team>` for a declared v2 team and the row's
    Add an LXC agent; (e) `remove <team>` and the row's Take down, in two writes because the
    declaration refuses LXC entries of a team not present: members declared absent, the play,
    then the team absent (purge asked apart) with its LXC and Element entries dropped. Each ends
    naming `./CLAUDE/Plan/meta-deploy.bash` and, when a gated field changed, the separate
    approval; none writes `teamchat_approve_teams`, a coordinator, runs Ansible or queues.
  - Review fixes: the take-down and a purge each need the team's name typed (keys typed ahead
    discarded); step 2 reads the status record and is refused by name while an LXC member is
    still there, the record is past its expiry or cannot be read; the closing text names the
    entries a take-down drops and says they are not brought back; a failed question fails the
    wizard; a host_vars that cannot be read (or is missing beside a status record) refuses a
    v2-capable team by name; the next step says to queue the play entry and ask the host agent to
    run the whole `meta-deploy.bash` queue; comments the rewrite drops are told; writes are made
    in a hold of the play lock.
  - Skipped, and why: coordinator change (D4, decided 3 Dec, not built yet); `lxc-add`'s checkout is typed, with no Tab
    completion and no host-side root read of the container (needs a real LXC host); a stage-2
    take-down trusts the person's yes that the play ran (no status read); a comment inside a
    rewritten block may move; the real `KitPrompts` adapter (gum, fzf) and every wizard on a
    real host are unproven. The task stays open until a host run of each.
- [ ] ⬜ **Task 2.7** \[Port 15, 17, 18\]: lift the production restore refusal after host checks
  H-C5 and H-C15; build `teamchat-admin status` and `check` (Plan 00246 Task 8.10 keeps
  `declare check`).
  - Acceptance: a backup restores on a host; `status` prints the record; `check` reports drift.
  - Not built unattended: the restore refusal is lifted only after H-C5 and H-C15 pass on a real
    host, so nothing was changed. `status` and `check` are already verbs of the admin table
    (`admin/run.go`); whether they print the record and report drift is a host check.
- [x] ✅ **Task 2.8** \[Port 21, 22, 23\]: hot changes to a running host `cc` session; the launch
  summary's team rows for v2; the board's offline state read live (Plan 00209 Task 7.4).
  - Acceptance: none of the three answers "not built" or shows the last record for a live state.
  - Finding: of `ccy-teams session` add, move, remove, role and repair, a ccy session on v2 was
    already covered (Task 2.2); the only "not built" left was `v2CCNotBuilt`, for a cc session.
  - Built (a) (`teams/hot`, `teamchatlaunch`): a running cc session with a v2 desired.json is
    found by its tmux pane and no longer refused; the lookup's `Teamchat` opener takes the
    session's kind, and `HotSeats` opens host seats for cc (podman for ccy); `session list` shows
    it controllable with its state from the keeper's report. The coordinator verbs stay the named
    refusal (D4). Proven by fakes.
  - Built (b) (`teams/chooser`): the launch summary reads a remembered seat of a teamchat team
    from this checkout's pool of the launch's kind (held, or no longer a seat here, or pool
    unreadable: each marks the row), never from agent-bus; changing the row asks the teamchat seat
    question. A teamchat row's role stays "role unknown" (the duty is the roster's, not read
    here), so no role-changed mark for v2.
  - Built (c) (`teams/board`): an LXC member's container is read now (`sudo -n lxc-ls`, once a
    pass, through `lxcfreeze.Lister`): stopped or absent reads `offline` over the record's
    "on the bus"; running keeps the record's words; sudo wanting a password leaves the record
    and says the container was not read. A ccy seat's stopped session already read live from
    the seat lock (`showHolder`). `lxcfreeze` keeps `sudo.ErrNeedsPassword` through a failed list.
  - Nothing in the three answers "not built" now; only the coordinator verbs stay refused (D4).
  - Proven by fakes only: a real host cc session's hot add (host seat take, keeper following a
    new generation) and a real `lxc-ls`; the old "refused by name" test is replaced.
- [x] ✅ **Task 2.9** \[Port 26, 27, 28, 29\]: the seat take-over pointer to `history`; the member
  skill's line protocol, "pings first", report duty and house style; one docs page on joining a
  docker or VM member; `gh` check in `lxc apply` if v2 LXC seats push with `gh`.
  - Acceptance: each item is in the v2 kit or docs, or recorded here as dropped with its reason.
  - Done: 26 is one skill sentence in the `history` bullet; the SessionStart hook line is
    dropped (the hook cannot tell a seat has earlier traffic without store reads the hook text
    deliberately lacks, and the sentence covers it). 27 is in the member skill (pings first, the
    plain-text line protocol, a report at each checkpoint, a four-clause house style; the full
    nine-kind headline form is dropped as coordinator-only) with ccy 3.124.390 / container
    2.84.390 (set by the skill's re-fit onto the v2-smoke text); the `history` pointer says it is a record of past work, never a new request; other
    skill wording was tightened to fit the 8192-byte cap. 28 is
    `docs/agent-bus-docker-vm-members.md`, marked unproven end to end. 29 is dropped as already
    covered: `lxc apply` step 05 runs `guest check`, which runs `gh auth status` as the guest user
    and takes a seat offline naming `gh` (`host/lxc/apply.go` `check`, `member/guest/check.go`).
  - Remains: a host run of the image rebuild (queued in `meta-deploy.list`) and a real docker or
    VM guest following the page.
- [x] ✅ **Task 2.10**: confirm `teamchat status` reports a bad bundle and a missing forge login
  as clearly as v1's `config check` did (review section 4). If it does not, port the missing half;
  until confirmed, `config check` is not a settled drop.
  - Acceptance: both conditions, made on a test seat, are named by `teamchat status`. Evidence so
    far is unit tests over fakes; a run on a real test seat remains.
  - Found by reading: the member `status` team record only said `down`; a stopped-for-bundle
    team showed no cause (the code reached `status.json` and the keeper report only) and a
    missing gh login for the forge checks reached only the link log. Ported: `Health.ForgeLogin`
    (set by `teamsync.noteForge`) and a `problems` list (`what`, `fix`) on the team record
    (`engine/status.go` `teamProblems`), tested in `engine/status_test.go`
    (`TestStatusNamesABadBundleWithANextStep`, `TestStatusNamesAMissingForgeLoginWithANextStep`).
  - Fix texts: a bad bundle names `teamchat-admin member reissue --team <team> --handle <handle> --credential <kind>` (`reissue.Command`, pinned to the admin verb table by a test), the
    same text the health view uses. `ForgeLogin` stays true after gh is fixed until the next forge
    check is answered; the problem's text says so. The member kit skill lists `problems`.
  - Remains: a run on a real test seat with a damaged bundle and a logged-out gh (not run here).
- [ ] ⬜ **Task 2.11** (demoted, build only on request): [Port 24] `say --all`; [Port 25] ping's
  branch default; [Port 16] `ccy-teams backup` and `restore` pass-through; [Port 20] `human lock`
  and `unlock` (also waits on n2h-D12). No recorded use of any (review section 4).

### Phase 3: Shared code rewritten

- [ ] ⬜ **Task 3.1**: Rewrite the v1-only branches in shared code (sweep Part A 4a, Part D 3):
  `picker`, `board`, `hot`, `chooser`, `choose`, `shutdown`, `lxcsession`, `teamchatlaunch`,
  `restart`, `winddown`, `system`, `forgetteam`, `app.go`'s `newSystem` and `newLaunch`,
  `usage.txt`, `picker/help.txt`. Each v2 row keeps what it has today; ports are Phase 2.
  The chooser's create (its create row and an unknown team's offer) is already v2 only (Task
  2.6 (c)); its v1 reads of the list remain.
- [ ] ⬜ **Task 3.2**: Cut every `src-go/internal/teams` import of `internal/agentbus`,
  `internal/declare`, `internal/lightning`, `internal/pingbus/pyjson` and `internal/bus/*`.
  `membership`, `lxcrecord`, `seatcheckouts` keep only what v2 uses. `internal/conversation`
  loses its v1 record path.
  - Acceptance: `go list -deps` of the Go packages outside the v1 packages names no v1 package.
- [ ] ⬜ **Task 3.3**: The v1 constants in `internal/sudo`, `internal/systemd`, `internal/netpolicy`
  (`agentbus0`), `internal/marker`, `internal/lxcfreeze`, `internal/hostcheckout`,
  `internal/ccclaude`; the v1 row of `src-go/qa/privatenames`' `busStatus`, which runs
  `pingbus status` (`main.go:303-319`, missed by the sweep).
- [ ] ⬜ **Task 3.4**: Retire the v1-shaped project rules in `src-go/qa/rules` (`seatmembertype`,
  the agentbus parts of `livenessword`, `secretscrollback`, `childexit`, `conversationrecord`,
  `table.go`) with their fixtures, and update `CLAUDE/GoProjectRules.md`. Narrowing a rule is the
  owner's decision under Defence Before Fix: each is retired only where its target code is gone,
  and the owner is told which.
- Phase 3 is not built unattended (Tasks 3.1 to 3.4). Every one removes a v1 branch or constant
  that a host still on v1 runs today: the tools would refuse on any v1 team before Phase 1 has
  moved it. That needs the host runs of Phase 1 (Task 1.1 to 1.4, each needing a host or a design
  call) and a clean triage (Task 0.2) first, so there is nothing to build in a checkout alone.

### Phase 4: Deletion

In the sweep's order (Part D 5), each step one commit with QA green:

- [ ] 🔄 **Task 4.1** (`cmd/pingbus-status-line` and `internal/pingbus` are deleted, ahead of the
  earlier phases: no play built them and nothing outside the two trees imported them): Delete the
  now-unreferenced Go: `cmd/agent-bus-lightning` (after Task 1.2 renamed what v2 keeps),
  `internal/agentbus`, `internal/bus`, the v1 parts of `internal/lightning`, `internal/declare`,
  `internal/teamchat/migrate/v1` and the twelve unbuilt `migrate` verb rows.
- [ ] ⬜ **Task 4.2**: Delete `helpers/pingbus`, `helpers/agent_bus`, `helpers/agent_bus_lxc` and
  their tests; move the `fixtures/tuwunel` tree `internal/teamchat/matrix/fakehs` reads; fix the
  staying tests and helpers that read v1 (`plan_acceptance`, `self_update`, `qa_environment`).
- [ ] ⬜ **Task 4.3**: Delete the deployed files, plays and test scripts (`agent-bus`,
  `agent-bus-install`, v1 units, sudoers template, the v1 kit, `play-agent-bus.yml`,
  `play-agent-bus-element.yml`, `test-agent-bus-install.bash`; rename `test-ccy-agent-bus.bash`
  for its v2 half). In the same commit remove their rows from `qa-gates.tsv`, `qa-routing.tsv`,
  `go-binary-suites.tsv`, `bash-limits.allowlist`, `qa/deployeddrift/run.go`,
  `vars/version-pins.yml`, and regenerate the `qa/all` and `qa/changed` testdata.
  - `play-agent-bus.yml` left with Plan 00270's deletion work (the commit that records this
    line), with its `qa/deployeddrift` pairs, the tests that named it and the comments that
    pointed at it. Nothing in the repository ran it standalone (no `meta-deploy.list` entry;
    `playbook-main.yml` stopped importing it at Task 1.1). `ccy-teams`' frozen tree still names
    it (`internal/teams/ops`, `config`); it goes with that tree.
  - Still to do here: `agent-bus-install`, the `agent-bus-*` units, the sudoers template and
    `test-agent-bus-install.bash` stay until Task 4.2, because `helpers/agent_bus/declare.py`
    hashes the installer from the checkout for the status `ccy-teams` shows; then `agent-bus`,
    the v1 kit, `play-agent-bus-element.yml`, the `test-ccy-agent-bus.bash` rename and the
    remaining rows above.
  - Issue #639: until a play's file is deleted, `run.bash --changed` (meta-deploy's
    `changed-plays`) still runs it by path on a host whose ledger records it, though
    `playbook-main.yml` no longer imports it. On F44 this hits both v1 plays: on a host where the
    checkout was well behind, a changed-plays run at F44 named both plays, so that host's v1 plays
    were skipped by running the needed plays one by one. Deleting the plays here ends this
    instance; the class (a play main dropped is still run from the ledger) stays with #639.
- [ ] ⬜ **Task 4.4**: Docs and examples last: move the v2 text of `docs/agent-bus.md`,
  `docs/agent-bus-lxc-members.md` and `docs/agent-bus-cross-network.md` into `docs/teamchat*.md`
  and delete the rest with `docs/agent-bus-protocol.md`; `docs/ccy.md`, `docs/playbooks.md`,
  `docs/architecture.md`, `docs/README.md`; `CLAUDE/*.md`, `CLAUDE.md` (pingbus as a shipped
  tool), `src-go/CLAUDE.md`, `.claude/` pointers; the `agent_bus_*` keys in `localhost.yml.dist`
  and `group_vars/desktop.yml`, and `play-git-hooks-security.yml:150-152`.
- [ ] ⬜ **Task 4.5**: The v2 declaration check refuses `agent_bus_*` keys (D 7.2 step 7); the
  `teamchat-keeps-off-v1` gate keeps its name list, loses the `migrate/v1` exemption and the
  `allowed.tsv` rows of deleted files; `internal/teamchat/v1names` stays as the same kind of
  tripwire.
- [ ] ⬜ **Task 4.6**: Re-scope or close the plans the sweep lists (Part E 2, "Other active plans")
  and close Plan 00209's moot tasks (Part E 3) with a pointer here.
  - Host acceptance legs retired with Plan 00270 Unit T, which deleted the ccy-teams trees they
    read (`internal/teams/hot/hot.go`'s `sessionTag`, `internal/teams/membership`'s directories).
    The pinned ccy release (v0.1.30) exposes neither value: no info or help output, no command
    names them, and its tarball holds them only as literals inside bash library code. Every
    retired leg drove v1 (`agent-bus-install`, `agent-bus`, `pingbus`). Coverage dropped:
    - Plan 00194 `acceptance.bash` host run (G1-G4, C1: the goodbye and disconnected posts of
      a ccy session ended by Ctrl-C, `podman stop` or a closed tmux window) and
      `delivery-acceptance.bash` host run (H1-H6, 2.0d, 2.0f, E16, C1: live delivery into an
      idle ccy session), plus the fake mode's set-up rehearsal leg. Both refuse without
      `--fake` (64); the fake verdict legs still run. The `gb_`/`dl_` host-leg functions their
      includes still hold go with Plan 00194's v1 files under this task.
    - Plan 00161 `acceptance.bash` slice M2 (U20, M2.0-M2.11: ccy sessions seated with
      `--teams` on a v1 team). M1 and U23 still run; `_acceptance-u20.inc.bash` is unsourced.
    - Plan 00203 `acceptance.bash` whole host run (M1, M2, M3, M4, M6, R1-R9: the v1 bus kit
      in ccy sessions, the seat keeper, hot add and remove, role and move, cc sessions,
      server-side robustness). It refuses (64); the milestone includes are unsourced.

### Phase 5: Verification

- [ ] ⬜ **Task 5.1**: `git grep -i -E 'agent-bus|agent_bus|agentbus|pingbus'` outside
  `CLAUDE/Plan`, changelogs and the separation gate's name list finds nothing. The search is a
  standing gate over tracked paths and contents, not one run: it lands no later than Task 4.3,
  with a list of allowed places that may only shrink, and is proved red on a v1 file put back.
- [ ] ⬜ **Task 5.2**: CI green on the full `qa-all.bash`; `qa-reviewer` run over the plan's diff
  with every BLOCK and FIX-BEFORE-MERGE finding resolved.
- [ ] ⬜ **Task 5.3**: Host acceptance through `meta-deploy.bash`: the main playbook runs clean,
  Task 1.3's acceptance finds no v1 object, a v2 team's members and humans work (a ccy seat, a
  host `cc` seat, an LXC seat, Element and Lightning).

## Drop list

Each goes with v1, for the reason given. The review found recorded use for none of them except
`config check` (Task 2.10).

| Item                                                         | Reason                                                                               |
| ------------------------------------------------------------ | ------------------------------------------------------------------------------------ |
| Chooser standing and "add this repository to the team scope" | v2 seats are issued per checkout; the pool is the scope                              |
| Describe-a-team offer and its "ask me again" lines           | cosmetic; a v2 team's description is on its roster                                   |
| `pingbus validate` (the send dry run)                        | sends refuse with a code and a next step; `ask-human --check` covers the costly case |
| `config check`                                               | folded into `status` by design; settled only once Task 2.10 confirms it              |
| Relay delivery, its sent log and PostToolUse echo            | never finished in v1; v2 decided against it (D4) and delivers through the keeper     |
| Sibling seats listed at SessionStart                         | `teamchat status` lists members                                                      |
| A full user ID in `--to`                                     | handles and localparts are enough                                                    |
| Team inference from names                                    | dropped on purpose as a wrong guess                                                  |
| `questions --retitle-closed`                                 | a one-off repair for old v1 questions                                                |
| The `wait_timeout_s` limit                                   | `wait --timeout` covers it (default at `tc/member/client/client.go:118`)             |
| `human devices` without a password                           | v2 board rows read owner-group files; no sudo rule needed                            |
| The bus address variable                                     | the v2 play refuses it on purpose; LXC uses the bridge                               |
| A readable export of a v2 team                               | no request recorded; v1 gained it only for its retirement                            |
| History import (OD-D4)                                       | decided; v1 histories are exported and verified (Plan 00178)                         |
| Per-handle `set-role`                                        | the declaration is the one source of roles in v2                                     |
| The single-file installer                                    | the play takes any inventory                                                         |
| The seat broker (Plan 00197)                                 | never built; a Plan 00209 non-goal                                                   |
| Docker and VM deployment tooling                             | "when a team needs one" (Plan 00209 Task 5.2); a docs page is Task 2.9               |
| Compact before a cold wake                                   | never built anywhere; needs upstream changes                                         |
| `ccy-teams for-checkout`                                     | no caller in the tree (review section 5); revisit if Task 0.1's history shows use    |
| v1 plumbing (sweep "Plumbing only")                          | no user value once v1 is gone; the dual-bus session and v1 coexistence are moot      |
| The question `--type` and its title icon                     | D3 (owner, 24 Dec); v2's required `Why a human:` field replaces part of it           |

## Owner decisions

None blocks the removal (review section 5).

**D1-D3 decided (owner, 24 Dec):** the owner agreed this plan's written defaults for the three, to
be passed through the rule that a change solves the problem and not its symptom. It covers those
three defaults and nothing else. Deleting the installer is Task 4.3, which rests on the decision
of 4 December that v1 is to be fully removed and keeps its place in this plan's order. Nor does it
take a team down, run the removal play or purge v1 state on a host: Tasks 0.2, 1.3 and 0.3 keep
their own gates.

- **Root problem it fixes:** two bus systems are kept in one tree, and the dead one still has root
  code with hidden-failure sites (issue #757) that would otherwise be repaired only to be deleted.
- **What stops it coming back:** Task 5.1's search becomes a standing gate over every tracked file,
  with a list of allowed places that may only shrink. `teamchat-keeps-off-v1` alone does not do it:
  it judges only the files v2 owns.
- Issue #757's condition is now live: its ten sites are fixed if `agent-bus-install` is still in the
  tree once D1-D3 are answered, and not carried again.

- **D1**: whether v2 software-enforces "no agent text to a human in the main room", or keeps it
  as a written rule only. v1 refused it (Plan 00211 Task 2.14, the owner's own defect report). v2
  sends to a human by design so Element notifies them, and closes the original harm another way:
  a human's reply under a member's event is delivered to that member
  (`tc/proto/verdict.go:405-409`). The rule survives as coordinator-skill text only. Default if
  not decided: written rule only.
  **Decided (owner, 24 Dec): the default.** A written rule only; v2 gets no software refusal.
- **D2**: whether `teamchat run --kind lxc` or `--kind other` refuses to run beside a human's
  Matrix client profile. v1's `agent-bus-claude` refused there; the host `cc` route keeps v1's
  behaviour (consent in the chooser, deny rules). An LXC seat runs as its own user, so the
  exposed case is a `--kind other` member on a desktop. Default if not decided: no refusal,
  recorded as a decision.
  **Decided (owner, 24 Dec): the default.** No refusal for `--kind lxc` or `--kind other`.
- **D3**: the question `--type` and its title icon: port or drop. An owner request of 2026-11-17
  that reached a host for at most a week; v2's required `Why a human:` field replaces part of it.
  Task 0.1's export count shows whether any question ever carried a type. Default if not
  decided: drop.
  **Decided (owner, 24 Dec): the default.** Dropped; it is on the drop list above. The count is
  not read yet: Task 0.2's host runs give it. A count above none goes to the owner before v1 goes.
- **D4**: who approves a v2 team's coordinator change. `teamchat-admin` has no per-member verb to
  make, stop or replace a coordinator (`member set` takes only `--human-text`; `role apply`
  re-pushes the applied `team.json`), so a coordinator is changed by editing the team's
  declaration (`teamchat_teams`), approving it (`team approve` / `teamchat_approve_teams`) and
  applying it. Whether `ccy-teams` may write that edit and ask for the approval, or the owner
  edits and approves by hand, is the owner's call. Default if not decided: the coordinator
  change stays a named refusal.
  **Decided (owner, 3 Dec): option 1.** Asked "Who writes a coordinator change: ccy-teams (you
  approve it), or you by hand?", the owner answered, verbatim: "1 is fine". `ccy-teams` writes
  the declaration edit (through `teams/declwrite`) and then asks the owner for the approval; the
  approval (`teamchat_approve_teams`) stays the owner's, and `ccy-teams` never writes it. Not
  built yet: the coordinator verbs stay the named refusal until Task 2.6 builds the writer's
  coordinator change.
- **D5**: **Decided (owner, 7 Dec):** v1 is not removed before the ccy extraction; it is
  deactivated (off the user-facing surface, code dormant) and its code cleaned up later. Under
  the owner's rule the coordinator took the recommended option: `ccy-teams remove` (and backup)
  keep working for v1 teams so the running ones can be taken down; everything that starts,
  joins or creates a v1 team is refused (Task 0.4).

## Dependencies

- Executes Plan 00209 Task 6.5 ([00209-agent-bus-v2-in-go](../00209-agent-bus-v2-in-go/PLAN.md));
  Plan 00209 remains the owner of v1's retirement and of the v2 backlog.
- Purge gated by Plan 00178 Task 2.2
  ([00178-agent-team-history-export](../Completed/00178-agent-team-history-export/PLAN.md)).
- Plan 00209 Task 6.5 names issue #299 as a prerequisite; Task 1.3 checks it.
- Plan 00246 Task 8.10 owns `declare check`.

## Success Criteria

- [ ] Every host's triage reports no v1 (Phase 0)
- [ ] No v1 object on any host after the removal play (Task 1.3 acceptance)
- [ ] The main playbook runs v2; Element and Lightning work for v2 teams under v2 names
- [ ] Task 5.1's grep is empty; CI's full `qa-all.bash` is green on F44
- [ ] Each port is done, demoted with its reason, or dropped; D1-D4 answered or defaulted
- [ ] `qa-reviewer` run over the plan's diff, findings resolved

## Risks & Mitigations

| Risk                                                            | Impact | Probability | Mitigation                                                     |
| --------------------------------------------------------------- | ------ | ----------- | -------------------------------------------------------------- |
| A host still runs v1 when the code goes                         | H      | L           | Phase 0 on every host; the removal play refuses with a v1 team |
| Deleting the v1 Element play takes CA trust and Lightning away  | H      | M           | Task 1.2 lands and runs on a host before any deletion          |
| The purge deletes v1 state before the owner has read the export | H      | L           | purge switch gated on Task 0.3                                 |
| The ports stall the removal                                     | M      | H           | ports are Phase 2 and not tied to deletion                     |
| The 24 rows the review did not re-read hold a wrong claim       | M      | M           | each port task re-reads its evidence before building           |

## Delivery & Milestones

<!-- Curated milestones + delivery commit hashes only (git is the SSoT for
     "when" — do not add dates). The blow-by-blow activity log lives in
     JOURNAL/ — see CLAUDE/PlanJournalling.md. -->

- Plan written from the sweep and its review
