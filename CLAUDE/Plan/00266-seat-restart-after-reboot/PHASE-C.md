# Plan 00266, Phase C detail

Moved out of [PLAN.md](PLAN.md) to keep it lean; the text is unchanged. The task lines, checkboxes and status stay in PLAN.md.

## LXC seat route, sign-in and claude lookup

Owner (26 Nov, verbatim in substance): starting claude in an LXC container means getting in
(ssh or lxc-attach), going to the right folder, then the right claude command, and the
commands inside the container may differ from the host's. For now, log what command starts
each LXC seat and replay it. Do not agonise over the threat model for LXC yet; harden later.

So, for LXC only, each seat's record is the way in (lxc-attach or ssh, the container, the
user), the directory, and the launcher or claude command as it is inside that container. The
launch that starts the seat writes it, into a host-owned file (root or the host user, never
inside the container or a checkout it mounts), and restore replays it. The validation of
Phase A and B is owed for LXC too, and is recorded as owed, not blocking.

**The supported route for a teamchat (v2) seat inside a container** is its session unit, which
`teamchat-admin lxc start --member <container>/<key>` starts from the host (checked,
`src-go/internal/teamchat/host/lxc/unit/unit.go:1-95`).

- It runs as the container user, in the seat's checkout:
  `tmux … new-session -d … teamchat run --claude --kind lxc --key <key> --resume-recorded -- claude`.
  So it already resumes the seat's recorded conversation.
- It has no `[Install]` section and `Restart=no`, so nothing starts it at boot.
- A seat that must come back after the container boots is restarted through that unit (Task
  C.2), never through a unit of its own inside the container.
- (DESIGN.md's `agent-bus-claude-<user>.service` is the v1 bus's unit, not this one.)

**Sign-in (checked, `unit.go:84-95`):** the unit sets only HOME and XDG_RUNTIME_DIR itself,
takes its PATH from the runtime env file each start writes (below), and passes no token, so claude uses the container user's own stored Claude login. A seat inside a
container therefore needs that user logged in to Claude once, interactively, inside the
container. The host's per-session token pool does not reach it.

**Finding the claude command (history: the install fact is from a team seat's own check in a
project's containers):** before Plan 00265 R77 the unit's PATH was fixed:
`~/.local/bin:/usr/local/bin:/usr/bin:/bin`. It now comes from the runtime env file (Sign-in,
above); whether that PATH reaches an nvm install is not checked here. In some containers, claude is an npm package
under nvm (`~/.nvm/versions/node/<version>/bin/claude`), and `~/.bashrc` loads nvm only in an
interactive shell. That container's own launchers source `nvm.sh` themselves. So a seat unit
there finds neither `claude` nor the `node` it runs on. This already breaks
`teamchat-admin lxc start` in such a container, not only a restart after a reboot.
Decision for C.2 (and the fix for today's start):

- **At every start, the boot replay included,** the host asks the container user's login
  shell for `command -v claude` and `command -v node`. Both directories go first in the PATH of
  that start.

- **Nothing resolved is frozen.** Neither the unit file nor the recorded start command keeps
  the PATH. The reason (from the coordinator, 26 Nov): such a container's play installs the
  node version its inventory names and removes every other version, so the nvm directory
  changes after any node bump, and a frozen PATH would refuse at the next boot.

- It refuses loudly, naming what is missing, only when the lookup itself finds nothing.

- Nothing is guessed from a version number or a directory pattern.

- **How it is built** (settled 26 Nov by this plan's builder, from the R77 sub-agent's
  questions, report `subagent-reports/261126-r77-c2.md`):

  - **The lookup is a new fixed operation of the in-container `teamchat` binary**, run as the
    seat's user, so the host still runs only its own binary there (TB3 holds; no raw
    `lxc-attach` shell).
  - **It asks the account's own shell** (the login shell named for that user in the
    container's passwd database), as `<shell> -l -i -c`, because nvm is loaded only by an
    interactive rc file. That runs the user's own rc files, as that user, in that user's
    container: what an interactive login there does anyway. It is bounded in time, and the
    two answers are read between markers, so anything an rc file prints is ignored.
  - **Each answer must be one clean absolute path** to an executable file, with no newline or
    control character. Anything else is a refusal naming what was found.
  - **The answer reaches the start through a runtime file, not the unit.** `lxc apply` writes,
    once, a fixed `EnvironmentFile=` line in the unit naming a file under the container's
    `/run`. Each start rewrites that file with the PATH it just found, then starts the unit.
    `/run` is emptied at every boot, so nothing survives to be stale. systemd's manager-wide
    environment is not used: it would reach every unit in the container.
  - **Who writes it, and where** (the fact-check, `subagent-reports/261126-plan-fact-checker-r89.md`
    claim 10, found the unit's own `RuntimeDirectory` cannot hold it: it is made at unit start,
    after the lookup, and removed at stop): the in-container operation (`guest find-claude`)
    runs as the seat's user, like every guest op (`checkGuest` refuses uid 0), and only prints
    the paths it found. Host root then writes the file itself, through the pinned guest root,
    straight into `/run/teamchat-session-<key>.env` (`restart.go` `sessionPath`,
    `paths.GuestSessionEnvFile`; 0644: it holds only a PATH). systemd reads `EnvironmentFile=`
    as the manager, so the seat's user needs no write access. The line has no `-` prefix: a start without a lookup
    fails loudly instead of running with the fixed PATH.

## Task C.2 detail

The interface was agreed 26 Nov with a seat whose host's own IaC already starts the right
containers at boot and after its maintenance runs.

- **The record:** every seat started through `lxc start --member` and not since stopped on
  purpose with `lxc stop --member`, root-owned under `/var/lib`, outside every container and
  checkout. A seat whose container was stopped (by a shutdown or by maintenance) stays recorded.
- **The verb, idempotent:** for each recorded seat, if its container runs and its session unit
  does not, it starts the seat (`lxc start --member`, by the declared container and key only).
  It leaves a live session alone. It skips a stopped container and reports it, never starting
  it. One line per seat (started, already live, container stopped, refused with its cause).
  The exit is non-zero only when a start was refused. `--container <name>` limits it to one
  container.
- **The unit:** at shutdown it records the running containers. At boot it starts exactly those
  containers, then runs the verb, before the user's session restore. A host variable,
  `teamchat_lxc_seat_restore_starts_containers` (default true), turns the container start off on a
  host whose own IaC owns that. The verb still runs there, called by that IaC at the end of
  its "started" step. This repo never names another project's systemd target.
- **No watcher:** a container restarted outside any boot or maintenance run is not noticed
  until the next call.
- **Tests:** the four seat cases, a refused start's exit, the record kept across a container
  stop, `--container`, and the variable off.
- **Tell the asking seat** the release that carries the verb, so it wires the call in then,
  with a check that the verb exists.
- Logic in Go. Before it: the claude and node lookup above, test first, in the unit and in
  `lxc start` (register R77). The lookup is built (R77 is fixed on v2-smoke). node is
  optional: a native claude has none beside it, so only a missing claude refuses. `guest check` finds claude the same way, or apply would refuse an nvm seat before its unit exists.
- **Built (26 Nov):** the record is `/var/lib/teamchat-admin/_lxc-started.json` (root 0600,
  `lxcstate.Started`); `lxc start` adds a seat after a start that succeeded. `lxc stop --member` did not exist and is added: it takes the seat out of the record first (so a stop
  of a seat whose container is offline still counts), then stops its unit, with no lookup of
  claude. `lxc reconcile` judges a session live by its seat lock, as the L3 probe does, and
  prints `STARTED|LIVE|STOPPED|REFUSED\t<container>/<key>\t<why>`.
- [x] ✅ The boot unit, its running-containers record and `teamchat_lxc_seat_restore_starts_containers`.
  **Decided (26 Nov, this plan's builder; the question is in `subagent-reports/261126-c2.md`):**
  the unit belongs to the play that installs `teamchat-admin`, not to
  `play-lxc-install-config.yml`. An LXC seat exists only where teamchat is installed, so a host
  without teamchat needs no unit, and the unit can rely on the command it calls. It is ordered
  after LXC's own service. The container snapshot (at stop) and the container start (at boot)
  are two more `teamchat-admin lxc` operations, which keeps one command and one record
  directory. The play passes the start step only when `teamchat_lxc_seat_restore_starts_containers` is
  true. With it false, the unit runs only `reconcile`, and the host's own IaC still calls
  `reconcile` itself at the end of its "started" step.
- [x] ✅ **Decided:** a seat that leaves its team (`lxc apply --phase absent`) is a stop on
  purpose. The record rule already says "not since stopped on purpose", and an IaC removal is
  one. So `apply --phase absent` takes the seat out of the started record, as `lxc stop --member` does. Reconcile then never reports a seat that can no longer exist. **Built** (`absent.go`
  `run.leave`, first step, whether the container runs or not).
- **Built (26 Nov), the boot unit:** `teamchat-lxc-record.service` (`ExecStop=` `lxc record-running`, after `lxc.service`) records the running containers at shutdown in
  `/var/lib/teamchat-admin/_lxc-running.json`. `teamchat-lxc-boot.service` (after
  `multi-user.target`) runs `lxc boot`: the recorded containers' start, then `lxc reconcile`'s,
  in one command, so a refused container start does not keep systemd from the reconcile (a
  second `ExecStart=` never runs after a failed first one); every line of both is printed and
  any refusal still fails the unit. Both units carry the six v1
  `InaccessiblePaths=`, so each runs in a private mount namespace. That is why
  `lxc boot` never runs `lxc-start` itself: it asks the host systemd to start
  `lxc@<container>.service`, through `units.Manager.Containers`, which starts only an `lxc@`
  instance whose name fits the container grammar. It then waits up to 60 s on the clock for
  lxc-info's `RUNNING`; a container still not running is `REFUSED`, named. The drop-in
  `lxc@.service.d/teamchat.conf` (`Before=teamchat-lxc-record.service`) makes the record
  unit stop first at shutdown, while every instance still runs. The play makes the drop-in's
  directory and writes it with the units, starts the record unit and enables the boot unit
  while an LXC member is present, and with `teamchat_lxc_seat_restore_starts_containers` false prints
  the boot unit with `lxc reconcile` alone.
- **Built (26 Nov, review fixes):** seats already running before the record existed are
  seeded into it: the play runs `lxc record-started` after the present phase, which adds
  each placed seat whose container runs and whose session holds its seat lock (`ADDED`, or
  `KEPT` when recorded already), starts nothing and takes nothing out. A live seat with no
  session unit (`service: false`, run by hand) is never recorded, since no boot could start
  it: it is a `SKIPPED` line with its reason on stderr. A seat recorded earlier that has lost
  its unit stays recorded and reconcile reports it `REFUSED`, naming the cause: a missing unit
  can be an apply not yet run, so it is not dropped silently; `lxc stop --member` forgets it.
  The separate `lxc start-recorded` verb is removed: `lxc boot` is its only caller.
- [x] ✅ Whether the host's `lxc` package ships `lxc@.service` is checked, not assumed: the play
  stats `/usr/lib/systemd/system/lxc@.service` and fails before writing any unit when it is
  missing, while an LXC member is present and the container start is on.
- [ ] ⬜ Open, for C.3: after a boot start, the guest's systemd may not be ready when reconcile
  reaches it, so a seat may be `REFUSED`; the live reboot will show it.
- [x] ✅ **Decided (26 Nov, the lead):** the variable agreed as
  `lxc_seat_restore_starts_containers` is renamed `teamchat_lxc_seat_restore_starts_containers`,
  because the paths rule D 3.1 (`TestEveryNameIsDerivedFromTheProduct`) requires every v2 name
  to be formed from `teamchat`, and that rule is not narrowed. The asking seat had not wired
  it yet. It is told the final name together with the release that carries the verb.
- **Departure from the first design:** the container start is not wired from `host.Systemd`.
  That adapter refuses every unit but the teamchat server, terminator and restore units (SD8,
  SD10), so it would have refused every container on a host. `units.Manager.Containers` is a
  separate, start-only adapter for `lxc@` instances, and `host.Systemd` still refuses `lxc@`.
