# Agent team bus: LXC containers made by another repository

> **Agent-bus (v1) is deactivated.** `ccy-teams lxc-add` and `ccy-teams apply` are refused (exit
> 78\) for a v1 team, and nothing here starts or joins one. The v1 play that applied the steps
> below has been removed from this repository (Plan 00270's deletion work, [Plan
> 00282](../CLAUDE/Plan/00282-v1-agent-bus-removal/PLAN.md)). This page describes the dormant v1
> behaviour; a teamchat (v2) team is made with `ccy-teams create`.

This page is for a repository that creates and fills LXC containers (its own Ansible, its
own launcher) and wants the Claude Code agent inside a container to be a member of an
[agent team](agent-bus.md) hosted on a fedora-desktop host. It says what the provisioner
must provide, what the desktop does, and how a session in the container starts as a member.
Names below are placeholders: `<team>`, `<container>`, `<agent-user>`, `<role>`, `<repo>`,
`<bridge>`.

## Who does what

The route this page recommends splits the work so the member's token never leaves the
desktop's tooling:

| The fedora-desktop host does                                                                                                                                 | The provisioner repository does                                                                                               |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------- |
| Hosts the team and mints the member: an account and a token, together the **bundle**.                                                                        | Creates the container and starts it.                                                                                          |
| Pushes the member kit, the bundle and the env file into the container (`lxc-attach`, as root and as the agent user) and puts the bundle in the agent's home. | Creates the agent user and its checkout; installs Python, Claude Code and a few base tools (gh too, or the play installs it). |
| Checks the container before it changes anything, and runs `pingbus config check` in it on every run.                                                         | Logs gh in to github.com as the agent user.                                                                                   |
| Keeps the member's handle fixed, and parks it when the member leaves.                                                                                        | Starts the agent's sessions with the bus switched on ([Starting sessions](#starting-sessions)).                               |

The desktop's side is `agent_bus_lxc_members` in the desktop's `localhost.yml`, applied by
the v1 play, now removed (`helpers/agent_bus_lxc/members.py`). It never creates a container or a
user and never supplies a token for gh; it installs gh where it is missing, and the login is the
owner's (below). A running container that is missing
something stops the play with a message naming it; nothing is changed in any container until
every declared running container has passed the checks. A container that is not running never
stops the play: its member is held back until a run with the container up
([Containers that are not running](#containers-that-are-not-running)).

For a container on another machine the desktop cannot reach with `lxc-attach`, join it by
hand: `README.lxc` in the member kit (`/usr/local/share/agent-bus/kit/` on the desktop, or
`files/opt/claude-yolo/optional/agent-bus/README.lxc` in the fedora-desktop repository) lists
the steps, and the bundle is made with `sudo agent-bus add-member` on the homeserver host
and carried across. That route moves a token between machines, so prefer the play wherever
the container is on the desktop.

## What the provisioner must provide

The play checks these in this order, for every declared container that is running, before it
changes anything. The "stops with" column is the message to look for; the play exits 78 and
prints it to stderr. A container that exists but is not running is not checked and is not a
failure ([Containers that are not running](#containers-that-are-not-running)).

| Prerequisite                                                                                                                                      | Checked by                                                              | A failure says                                                                                                            |
| ------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------- |
| The container exists, in the desktop's LXC (`lxc-ls`)                                                                                             | `lxc-ls`, `lxc-info`                                                    | `LXC container <container> does not exist: this play joins existing containers, it never makes one`                       |
| The agent user exists (`getent passwd` gives a home)                                                                                              | `lxc-attach`                                                            | `LXC container <container> has no user <agent-user>: make the agent user in the container first`                          |
| The container reaches the homeserver host's bus address through an LXC bridge of the desktop                                                      | The container's source address towards the bus address                  | `... is on no network of this host` or `... reaches <bus> through <dev>, which is not a bridge of this host`              |
| The team admits that source address (the LXC bridge `lxcbr0` always is; another bridge needs `allow_from`)                                        | The team file                                                           | `team <team>'s allow_from (...) does not cover LXC container ... add "<cidr>" ...`                                        |
| `python3` 3.11 or later, on `/usr/local/bin:/usr/bin:/bin:/usr/local/sbin:/usr/sbin:/sbin` for root (the play runs `python3 -I` in the container) | The kit sync, as root                                                   | `pingbus needs Python 3.11 or later; this container has <version>`                                                        |
| `runuser` (util-linux) and GNU `env` with `-C` (coreutils 8.28 or later)                                                                          | Every command run as the agent user is `runuser -u <user> -- env -i -C` | The failing command's own error, as `container <container>: ... failed (exit N)`; there is no separate version probe      |
| `git`, and a checkout of a GitHub repository (an `origin` remote on github.com) at the declared `checkout` path                                   | `pingbus suggest-handle`, run as the agent user in the checkout         | `suggest-handle` refuses with its own message; a checkout that is not the declared `repo` is refused naming both          |
| `systemd-detect-virt`, reporting an `lxc` container                                                                                               | `pingbus suggest-handle`                                                | `suggest-handle says --type=<type>, not lxc: the agent does not run in an LXC container` (or "needs systemd-detect-virt") |
| Claude Code (`claude`) on the agent user's `PATH`                                                                                                 | `agent-bus-claude`, at session start; the play does not check           | `agent-bus-claude: claude is not on PATH`                                                                                 |
| No Matrix client profile (Element, Nheko or Lightning) in the agent user's home                                                                   | `agent-bus-claude` and `pingbus config check`                           | `this user has a Matrix client profile (...); an agent must never run as a user that holds a human's Matrix session`      |
| The kit directory `/usr/local/share/agent-bus` is root-owned and not group- or world-writable, if it already exists                               | The kit sync                                                            | `<path> is not owned by uid 0 or is writable by others` (a kit copied by hand must go before the play installs it)        |
| `/usr/local/bin/pingbus` and `/usr/local/bin/agent-bus-claude` are absent, or already links to the kit                                            | The kit sync                                                            | `<link> exists and is not a link to <kit>/<name>; README.lxc step 1 links it`                                             |

Notes on the table:

- The play reaches into the container with `lxc-attach -n <container> --clear-env`, as root
  on the desktop, so the container must be one the desktop's `lxc-*` tools can see. It does
  not use SSH, and it needs no network route from the desktop into the container.
- The agent user needs no password and no sudo, and is never `root` (an entry or an answer
  naming `root` is refused). It must be a real login-style account with a home directory; the bundle goes to `~/.config/pingbus/<team>/`.
- gh is not a prerequisite: once every container has passed the checks above that need no
  change, the play installs gh where it is missing (GitHub's apt or dnf repository, as the
  desktop gets it, or Alpine's `github-cli`; a container with none of `apt-get`, `dnf` or
  `apk` is refused). Then, before any team changes, it checks every agent user's login
  (`gh auth token --hostname github.com`; the token goes to `/dev/null` inside the container).
  Each missing login is named in one message, with the command the owner runs on the desktop:
  `sudo lxc-attach -n <container> -- su - <agent-user> -c 'gh auth login --hostname github.com --web'`.
  gh shows a one-time device code to enter at GitHub; no token is written down or passed on a
  command line. After it, `ccy-teams lxc-add <team>` again (or `ccy-teams apply <team>`)
  finishes the join with no other step.
- gh's login may be a stored login or `GH_TOKEN`/`GITHUB_TOKEN` in
  `~/.config/pingbus/env`. The play reads that file (when it exists) before it checks gh.
- Python is the only language runtime the member kit needs. The play installs the kit as
  files and two links in `/usr/local/bin`; gh is the only package it installs.

## The desktop side

1. **Declare the team** in `agent_bus_teams` in the desktop's `localhost.yml` (or with
   `ccy-teams create`). Nothing in it is needed for LXC: the team play reads the subnet of
   the LXC bridge this repository sets up (`lxcbr0`) from the live host and admits it for every team, so `allow_from` stays for other
   machines reached over WireGuard. Then apply the team:

   ```bash
   ccy-teams apply <team>
   ```

   The full team file is described in [agent-bus.md](agent-bus.md); `localhost.yml.dist`
   shows an example entry.

2. **Add the member from ccy-teams.** This is the way to do it: no file is edited by hand.
   In `ccy-teams`, Enter on any row of the team and choose *Add an LXC container's agent to
   `<team>`* (it has no shortcut key), or run:

   ```bash
   ccy-teams lxc-add <team>
   ```

   It asks for sudo (LXC is rootful), lists the host's running containers and asks for the
   container, the agent user (the container's ordinary users are suggested; a user already
   in another team is fine), the checkout inside it and the role (`worker`; `coordinator`
   only while the team has none). Every question shows the team, the step, and the container
   and user once chosen. The checkout is typed on an editable line, with Tab completing a
   directory name from the container's tree as a shell does (the one directory a name starts,
   or what several share, with those listed), and a hint line under it saying so. The git
   checkouts with a GitHub remote that a bounded search found are suggested under the line,
   and it starts with the first: the search looks in the user's home and in `/var/www`, `/srv`
   and `/opt` (for example a site under `/var/www/vhosts/<site>/`), up to four directories
   deep, ccy projects (those with a `.claude/ccy` directory) first; dependency trees such as
   `node_modules` and `vendor` are skipped, a root that is missing is passed over, one with a
   symbolic link on its way is named and not followed, and a search stopped by its time or
   count limit says it may have missed some. Every line wraps to the terminal, never cut off.
   The arrows put a suggestion in the line; Enter takes the line, Esc cancels the run. Every listing
   is read from the host's side. A container on LXC's `dir` or `btrfs` store is read
   as the directory its rootfs is; one on `overlay`, `zfs`, `lvm`, `loop`, `rbd` or `nbd`
   through the running container's own root (`/proc/<init pid>/root`); any other store is
   refused, naming it. It never asks for the handle's repo, host or seat: they are derived from the
   checkout, as for a ccy seat (below). Each answer is checked as it is
   given by the rules the play applies, and asked again when refused (a duplicate, a second
   coordinator, a relative checkout, a path that is not a git checkout). It then shows a
   summary with the derived handle, asks once (a No adds nothing and exits 0, as does Stop
   at "Update entry / Stop" for a member declared otherwise), writes the
   `agent_bus_lxc_members` entry (the file as it was is kept beside it as
   `localhost.yml.backup.<time>`) and applies the team, which is step 3. It ends by saying
   what is left inside the container: gh's login, when the play stopped for it (it gives the
   command; after the login, `ccy-teams lxc-add <team>` again or `ccy-teams apply <team>`), and
   `agent-bus-claude` (the kit's launcher) as that user in the checkout. It looks, read only,
   for a Claude session of that user already running in the container: one started before
   the add has not joined, and is named with when it started, to be ended and started again.
   It also prints the check to run there, which reads the team's room live as the member:
   `set -a; . ~/.config/pingbus/env; set +a; pingbus config check && pingbus history --limit 1`
   (a login shell has not read the env file, which only `agent-bus-claude` reads, so
   `pingbus` alone refuses, saying this). The container and user must already exist; this
   never makes either.

   **Or declare the member by hand** in `agent_bus_lxc_members` in the same file, which is
   what the command writes:

   ```yaml
   agent_bus_lxc_members:
     - team: <team>
       container: <container>
       user: <agent-user>
       checkout: /home/<agent-user>/<repo>
   ```

   Those four keys are all an entry needs. The handle is derived (see **The handle** below).
   The optional keys are `host` and `seat` (overrides), `role`, `human_text`, `repo`,
   `state` and `service`; the comments in `localhost.yml.dist` describe each.

   **`service: true` gives the session a unit, started only on demand.** The play installs
   `agent-bus-claude-<agent-user>.service` inside the container: it runs `agent-bus-claude`
   as the agent user in `checkout`, under tmux. It never starts with the container and the
   play never starts it: the unit has no `[Install]` section (nothing enables it) and
   `Restart=no`. Start it from ccy-teams: Enter on the member's row, then **Start its session
   in its LXC container** (offered only for this host's `service: true` members). It then runs until it ends or is stopped. A unit an earlier play
   enabled is disabled and stopped by the next run. The play refuses the entry, before
   changing anything, unless the container runs systemd as its init and has tmux. Whether the
   container starts with the host is up to its owner: membership neither needs nor changes
   `lxc.start.auto`. To watch or type into the session:
   `sudo lxc-attach -n <container> -- runuser -u <agent-user> -- tmux -L agent-bus-claude attach`.
   Leave it out for a member someone starts by hand; turning it off, or the user leaving its
   last team, stops and removes the unit.

3. **Run the play** (the v1 play, now removed from this repository; `ccy-teams apply <team>`
   is refused for a v1 team). The play installed the kit in the container,
   joined the member, wrote `~/.config/pingbus/env` with `PINGBUS_TEAMS=<team>` and
   `HOOKS_DAEMON_HOSTNAME=<role>`, and ran `pingbus config check` as the agent user. A run
   with nothing new reported no change.

**The handle** is `<repo>.<seat>+<host>.lxc`, derived from the repository as ccy derives a
podman seat's ([agent-bus.md](agent-bus.md)), reading the checkout in the container:

- `<repo>` is the last component of the checkout's `origin` (`.git` removed), else the
  directory's name;
- `<host>` is the `HOOKS_DAEMON_HOSTNAME` that the checkout's `.claude/ccy/ccy.env.local`
  assigns, else the literal `local`; never the machine's hostname, because handles appear in
  public forge text;
- the seat, between `.` and `+`, is the lowest number that no active member of the same `<repo>+<host>.lxc` holds in
  the team; a parked member's number is offered again, so it returns. An active numbered
  member that no entry holds is not skipped: see **A lost bundle**, below.

The host reads `<repo>` and `<host>` and the play mints the handle from them. The container's
own `pingbus suggest-handle` is only held to the same answer: if it names another repo or
host, the play refuses and mints nothing.

The checkout is read from the host's side, as root, through the container's LXC config (its
rootfs and the bind mounts the config declares). A `dir` or `btrfs` rootfs is a directory on
the host, so a stopped container is read too; the other stores (`overlay`, `overlayfs`, `zfs`,
`lvm`, `loop`, `rbd`, `nbd`) are mounted only inside the running container, so they are read
through its init process's root (`/proc/<pid>/root`, the pid from `lxc-info`), which needs it
running; any other store is refused, naming it. Nothing is run there: `.git/config` and `ccy.env.local` are read as plain files, no
git is started (a repository config can name programs to run), every path component is opened
without following a link and a link anywhere is refused, and each file is capped at 64 KiB. A
container with an `lxc.idmap` (unprivileged) is refused.
Git section names are read without regard to case (`[Remote "origin"]`), and a url may be
quoted as a whole. `git` would apply a `url.<base>.insteadOf` rewrite to the origin, which
can change the repository's name; this does not apply it, so a checkout whose `.git/config`
has one is refused (remove the rewrite, or give the entry `repo`, `host` and `seat`). A rewrite
in the agent's own `~/.gitconfig` cannot be seen from the host; it shows as a disagreement with
the container's `pingbus suggest-handle`, which is refused too. An `optional` bind mount whose
source is absent is skipped, as LXC skips it; any other missing source is refused by name.

**The handle stays fixed.** A member that has joined is left alone on later runs, so its token
does not change; a lost bundle is replaced with a new token for the same handle. An entry that
leaves `seat` out keeps the seat its bundle in the container names, so a run again never
renames it.

**Entries written before host and seat were derived** keep their handles, and nothing is renamed
silently. An entry that gives `host` and `seat` is used as it is, and the checkout is not read.
An entry that gives `host` but not `seat` keeps the seat its bundle names; with no bundle, the
seat the container's name gave before (lower case, letters and digits, at most 12, a letter
first) when a member of that handle is already in the team; otherwise it is derived like a new
one. `host` and `seat` stay valid as overrides. They are part of the handle: to change either,
set the entry `state: absent`, run the play, then declare it again.

**A lost bundle.** If a member's bundle is gone while it is still active, the play does not
give the container a new handle: that would leave the old one active with a token nobody
holds. It refuses, naming the handle, whenever an active numbered member of the same
`<repo>+<host>.lxc` is held by no entry (by an explicit `seat`, or by a bundle in another
declared container). To take that handle back, set the entry `state: absent`, run the play
(which parks it), then declare it present again: it returns with a new token. To leave it
alone, give the entry another `seat`. An explicit `seat` equal to that handle is refused the
same way. A member joined by hand looks the same as a lost bundle, so it is refused the same way.

**Leaving.** `state: absent` parks the member's handle in the team, deletes the bundle from
the container and takes the team out of `PINGBUS_TEAMS`. A container that is already gone
needs `repo: <repo>` on its entry so the play knows which handle to park. With no bundle in
the container, the handle is the one the desktop's member record holds; with no record either
(a member that never joined, as when gh was missing), the play looks in the team for an active
member of the entry's `<repo>+<host>.lxc` that no other entry holds: with none there is nothing
to park and the member just leaves; with one, it may be this container's, so the play refuses,
naming it and the `seat` to set on the entry to park it. A container that
exists but is not running has its handle parked from the desktop's side, so the member loses
the team at once; the bundle, the env file and a supervised session's unit stay in the
container until the first run with it up, which removes them (the play's line for it is
`DEFERRED`). The play never removes the kit or the container.

## Containers that are not running

Most containers are stopped after a reboot, so a stopped (or frozen, or any state but
RUNNING) container is ordinary and never fails the play. The play never starts one and never
enters one that is not running; it holds its member back and goes on with every other member
and team in the same run:

- **SKIPPED**: the member has already joined (its handle is an active member of the team), so
  it is left as it is. Its seat stays its own. The first run with the container up refreshes
  its kit, env file, config check and unit.
- **DEFERRED**: the member has not joined yet, or its handle is parked, or the desktop has no
  record that it joined. It is offline, and joins on the first run of the play
  (`ccy-teams apply <team>`) with its container online.

The desktop knows a member's handle without entering the container from the entry, when it
gives `host`, `seat` and `repo`, or else from the member record below. A member that has joined
but has no record yet (the first run of this play since the record was introduced, with its
container stopped) shows as deferred until the first run with its container up.

The play prints one `SKIPPED` or `DEFERRED` line per member held back, each with why, then one
`LXC-SUMMARY` line, in a task of its own, so they show without `-v`. A container that does not
exist is still a failure: the play joins existing containers and never makes one.

**The member record.** After each successful run the play writes what it found for each entry
of a team to `/var/lib/agent-bus-applied/lxc/<team>.json` (root and the stamps' group, 0640; it
holds no secret): the container, the user, the declared state, the status (`joined`, `stopped`,
`deferred` or `left`), the handle, the checkout, why, and since when. It is rewritten only when
it changes. A team that is not declared present, or has no entry left in
`agent_bus_lxc_members`, has no record: the play removes it, so a member nobody declares is
never shown as waiting for its container. A run scoped to some teams (`ccy-teams apply <team>`)
removes only those teams' records.

ccy-teams reads the record:

- `ccy-teams apply` names each member held back with why after the play, and ends with
  `Applied: <team>, with N LXC members held back (above).` The apply still succeeds.
- The board gives a deferred member that has no handle yet a row of its own (kind `lxc`, state
  `deferred`, WHERE `deferred: <why>`), shows a deferred member that is leaving as `deferred`,
  and adds `container stopped at the last apply` to a skipped member's WHERE. A record it
  cannot read is said on the team's row.
- `ccy-teams lxc-add` offers only running containers. Before its summary it names the team's
  declared members whose containers are not running and says the play skips or defers them and
  that they do not block this add. If the new member's container stops before the play reaches
  it, it says the member is declared but deferred, not joined.

## Starting sessions

The play does not start a session. Today the way to start one as a member is
`agent-bus-claude`, which the play links into `/usr/local/bin`. As the agent user:

```bash
agent-bus-claude            # the arguments are passed on to claude
```

What it does, in order (the script is `files/opt/claude-yolo/optional/agent-bus/agent-bus-claude`):

1. Refuses (exit 78) when the user has a Matrix client profile (Element, Nheko or Lightning) in
   its home.

2. Sources the env file (`~/.config/pingbus/env`, or the file `PINGBUS_ENV` names) with every
   assignment exported. It must set `PINGBUS_TEAMS`; `PINGBUS_HOME` defaults to
   `~/.config/pingbus`.

3. Puts the kit directory first on `PATH` (the plugin's hooks run `pingbus`), then runs
   `pingbus config check`, whose refusal ends the launch with its exit code. That check also
   needs gh logged in.

4. Replaces itself with:

   ```bash
   claude --plugin-dir <kit>/plugin/pingbus --settings <kit>/settings.json "$@"
   ```

   where `<kit>` is `/usr/local/share/agent-bus/kit`. The plugin supplies the
   `SessionStart`, `UserPromptSubmit`, `Stop` and `SessionEnd` hooks (`pingbus hook session-start`, `prompt`, `stop`, `session-end`) and the pingbus skill. `SessionEnd`
   posts the goodbye ([agent-bus.md](agent-bus.md)). The settings file holds one setting,
   `"crossSessionInbound": "accept"`, without which a bypass-permissions session holds the
   bus's deliveries instead of starting a turn (the watcher then reports them missing).

**If the provisioner has its own launcher** that starts Claude Code under the hooks-daemon
supervisor, there are two ways to combine it with the bus.

- **Make `agent-bus-claude` the `claude` the launcher runs.** It takes the launcher's
  arguments, adds the two flags above and `exec`s the real `claude`, so the supervised
  process is the same process. This works if the launcher can be told which command is
  `claude`. The environment the launcher gives it is what the env file is read on top of.
- **Do what it does yourself**, in the launcher before `claude` starts: export the env
  file's assignments (`PINGBUS_TEAMS`, `HOOKS_DAEMON_HOSTNAME`, and `PINGBUS_HOME` if it is
  not the default), put `/usr/local/share/agent-bus/kit` first on `PATH`, run
  `pingbus config check` and stop if it fails, and pass `--plugin-dir /usr/local/share/agent-bus/kit/plugin/pingbus` and the setting
  `"crossSessionInbound": "accept"` (the kit's `settings.json`, or merged into the
  launcher's own settings) to `claude`. These are the only things `agent-bus-claude`
  adds. Whether `claude` accepts the launcher's own `--settings` beside a second one is
  Claude Code's rule, not this repository's; merge the setting into one file if it does not.

Either way the supervisor is not involved in the bus: the pingbus plugin's hooks and the
watcher they start deliver messages to the session. An agent driven by a script
(`claude -p` in a loop) needs neither flag: its driver runs `pingbus wait` between turns.

**Delivery by the supervisor is designed, not built.** [Plan
00194](../CLAUDE/Plan/Cancelled/00194-agent-bus-live-delivery-supervisor-plugin/PLAN.md) describes a
hooks-daemon supervisor plugin, `ccy-agent-bus`, that would put a team human's message into a
running session at once, framed as the human's, and an agent's message framed as a
colleague's note. Nothing of it is built, and it does not ship in the member kit today: when
it is, it ships in the kit too (a task of that plan), so a supervised member outside ccy
gets the same delivery. Until then, the plugin's hooks are the whole delivery in a
container.

## Verifying

As the agent user in the container (for example `lxc-attach -n <container> -- runuser -u <agent-user> -- ...` on the desktop, with the env file's variables set):

```bash
set -a; . ~/.config/pingbus/env; set +a
pingbus config check
pingbus status
```

- `pingbus config check` prints one `OK<TAB><team><TAB><handle><TAB>human_text=<true|false>`
  line per active team and `FORGE<TAB>gh`. A refusal exits 78 with the reason on stderr.
- `pingbus status` prints, per team, a `TEAM` line (handle, `trust=trusted`, `wake=...`,
  counts of pending items) and a `MEMBER` line for each member of the team. `trust=untrusted`
  with an `UNTRUSTED` line gives the reason.
- Start a session with `agent-bus-claude` (or your launcher), then post a message in the
  team's Element room that mentions the member's handle. The session should receive it as the
  human's request when it next takes a turn (or wakes, for an idle session).

If the play, not the member, is the problem, run it again: it is safe to repeat, and it
reports what it changed with `CHANGED` lines.

## A v2 team's LXC members

Everything above is v1's. A v2 team (`teamchat_teams`, applied by
`playbooks/imports/play-teamchat.yml`) takes its LXC members from `teamchat_lxc_members` in
the same host vars, and the same play places them. Nothing in the container runs as root and
none of the homeserver host's own containers needs Python: the desktop writes the kit (`/usr/local/lib/teamchat/kit/<digest>/`,
the `teamchat` link) and each service seat's session unit into the guest from the host side,
and runs `teamchat guest <op>` as the agent user for the bundle and the desired membership.

```yaml
teamchat_lxc_members:
  - team: <team>                      # a team declared present in teamchat_teams
    container: <container>
    user: <agent-user>                # who runs the seat; uid not 0 and not a desktop user's
    checkout: /home/<agent-user>/<repo>
    seat: 1                           # required, 1-9999; (team, container, checkout, seat) is the member
    human_text: true                  # optional, default true
    service: false                    # optional: a session unit in the guest, run only on demand
    state: present                    # optional: present (default) or absent
```

- **A `service: true` seat's session runs only on demand.** Its unit has no `[Install]` section
  and `Restart=no`, and `lxc apply` only places and reloads it: nothing starts it at boot or at
  an apply. Start it with `teamchat-admin lxc start --member <container>/<seat key>` (a
  session that already runs is left as it is), or from the seat's row in ccy-teams (**Start its
  session in its LXC container**, which runs the same); the seat key is the last part of the
  seat's name in the play's `lxc apply` lines. `teamchat-admin lxc restart --member` restarts
  it, ending the session that runs.
- **A started seat comes back after a reboot.** `lxc start` records the seat in a root-only
  file on the host; `teamchat-admin lxc stop --member` stops its session and forgets it, and so
  does a seat leaving its team (`lxc apply --phase absent`). Each play run adds every seat whose
  session is live to that record (`teamchat-admin lxc record-started`), so seats that ran before
  the record existed come back too. A live seat with no session unit (`service: false`) is not
  added, since no boot could start it; the verb names it on stderr as `SKIPPED`.
  `teamchat-admin lxc reconcile [--container <name>]` starts each recorded seat whose container
  runs and whose session is not live, prints one line a seat (`STARTED`, `LIVE`, `STOPPED`,
  `REFUSED` with its cause), never starts a container, and exits non-zero only when a start was
  refused (Plan 00266 Task C.2).
- **The play runs it at every boot** while an LXC member is declared present.
  `teamchat-lxc-record.service` runs `teamchat-admin lxc record-running` at shutdown, before LXC
  stops the containers, and records the running ones. `teamchat-lxc-boot.service` runs after
  `multi-user.target` (so it never holds boot) and runs `teamchat-admin lxc boot`: it starts
  exactly the recorded containers, each as LXC's own `lxc@<container>.service` (the play checks
  the host's `lxc` package ships that template unit), waits up to a minute for each to run
  (`STARTED`, `RUNNING`, `MISSING`, `REFUSED` a line), then reconciles the seats even when a
  container was refused, and fails the unit if anything was. A drop-in, `lxc@.service.d/teamchat.conf`, makes the
  record unit stop before any `lxc@` container does. On a
  host whose own IaC starts its containers, set `teamchat_lxc_seat_restore_starts_containers: false` in
  its host_vars: the boot unit then runs only `lxc reconcile`, and that IaC calls
  `teamchat-admin lxc reconcile` itself once its containers run.
- **`ccy-sessions verify-restore` reports the containers.** The boot unit's verb, `lxc boot`
  or `lxc reconcile`, ends by writing `/var/lib/teamchat-status/lxc-set.json` (root, mode 0640,
  group the teamchat owner group) with this boot's id: `UP` or `DOWN <state>` for each container
  recorded at the last shutdown, `UNRECORDED` for one running that was not recorded, and
  `NO-RECORD` when there is no record. A verb that cannot look, or has no boot id, fails and
  leaves the last file. verify-restore reads the file with no sudo, and a file from another
  boot, or none, is a finding ([ccy.md](https://github.com/LongTermSupport/lts-agentic-ccy/blob/main/docs/ccy.md), Plan 00266 Task C.3). No sudoers rule is
  involved; the play removes the `/etc/sudoers.d/teamchat-lxc-check-running` an earlier version
  installed.
- **One entry is one seat.** A container may hold any number of entries, for any users and
  checkouts; a coordinator and a worker on one checkout are two entries with two seats. There is
  no `role`: the team's `coordinator` names the coordinator's handle.
- **The entries are approved with their team.** They are security fields: a new or changed entry
  is refused (exit 70) until the team is approved: name the team in `teamchat_approve_teams`
  for the run that adds or changes the entry.
- **LXC seats reach the team on the bridge.** A team with a present LXC member is served on the
  bridge as well as its declared networks, and the homeserver's certificate names the bridge's
  address. Each LXC seat the play places is given `https://<bridge address>:<port>`; every other
  seat (an LXC container on another host included) is given the team's `url`, which may therefore be a name or any address the other machines reach. The
  `url` must be https. `team apply` and `lxc apply` refuse a team whose listen set has no address
  inside the bridge's subnet, or whose `url` is plain http, since no guest could reach it.
  `teamchat_address` (the `teamchat0` bus address) is not built in the play, which refuses it.
- **The container**: privileged (an `lxc.idmap` is refused), on the host bridge, its address
  inside the bridge's subnet. The checkout's `.git/config` gives the handle (an `insteadOf`
  rewrite is refused); `.claude/ccy/ccy.env.local`, if present, must be the agent user's. A
  `service: true` seat also needs systemd as the guest's init and `tmux` on the guest's `PATH`;
  `lxc.start.auto` is the container owner's choice, never read or changed. The container's own configuration stays with the play that makes it.
- **A stopped or missing container fails nothing.** Its seats print `SKIPPED` or `DEFERRED` lines
  and are placed by the next run that finds the container running; so is a seat whose guest check
  finds `gh` not logged in. The play shows these held-back lines in a task of their own. A running
  guest that cannot reach its team fails the play, as does a running container's wrong fact,
  naming the entry.
- **Removing a seat**: delete its entry or set `state: absent`, and run the play. The seat is
  parked (its token revoked) before its files are removed, while the team still runs.
- **Removing a team that has LXC members** is one run: set the team `state: absent` and delete
  its entries (the play refuses an entry of a team not declared present). The LXC absent phase
  parks and removes every seat the team's LXC record holds before `team remove` stops the team.
  A seat in a stopped container is parked and kept `left`; its guest files are removed by a later
  run while the team stays declared absent. `team remove` itself refuses a team whose record
  still holds a seat that has not left, naming it.
- `teamchat_only_teams` scopes both LXC phases to the teams it names, as it scopes the teams.
- **The agent user's uid must not be a desktop account's.** A guest user whose uid is also a
  user's on the host is refused (a privileged container shares the host's uids, so that user's
  files would be the agent's); the play says `the user's uid is a host account's (K15)`. A
  container that gives its agent user the host user's uid cannot
  join: give it a dedicated agent user with a uid no host account has.

### Starting a v2 LXC session by hand or from the container's own launcher

The session unit's line is the one to run by hand as the agent user in the checkout (a
`service: false` seat), with the seat key from the play's `lxc apply` lines:

```bash
teamchat run --claude --kind lxc --key <seat key> --resume-recorded -- claude
```

**Resume happens only with `--resume-recorded`.** `teamchat run` never resumes on its own:
without the flag every start is a fresh conversation. With it, `run` appends
`--resume <id>` for the conversation the seat recorded last, when that record names a
transcript Claude Code still holds. The session unit passes it, so a restarted seat carries on
where it stopped; a launcher of your own that should behave the same must pass it too. When the
flag finds nothing to resume (no record yet, or its transcript gone), the session still
starts, fresh, and one line on stderr says so and why
(`teamchat run: --resume-recorded found no conversation to resume, so this session starts fresh: <reason>`);
keeper.log has the same reason.

`--key` gives the seat's files (`~/.config/teamchat/lxc/<seat key>/`), placed by the play or by
`seat place-lxc` (below). `HOME` and `XDG_RUNTIME_DIR` must be set, or `run` refuses: a shell
opened with `lxc-attach` or `su` often has no `XDG_RUNTIME_DIR`, so give it one the agent user
owns (the session unit uses `/run/teamchat-session-<seat key>`). A container repository's own launcher may put its wrapper between
`teamchat run` and `claude`, so its own sign-in choice and supervisor keep working:

```bash
teamchat run --claude --kind lxc --key <seat key> --resume-recorded -- <its wrapper> [its flags] claude [claude's flags]
```

Leave `--resume-recorded` out only when every start should be a fresh conversation; with it,
the arguments after `claude` may not hold Claude Code's own `--resume` or `--continue`.

The command after `--` must hold an argument named `claude` (the wrapper may take one bare `--`,
directly before it), and must not hold `--settings` or `--plugin-dir`: `teamchat run` appends
those, and its resume, after the last argument, so the wrapper passes every argument after
`claude` to Claude Code unchanged and runs it as its child or by `exec`.

**Signing in to Claude Code.** teamchat sets no credential. The session's `claude` (or the
wrapper) is given the environment `teamchat run` was started with, so it signs in as Claude Code
always does as that user: the agent user's own stored login (`claude` run once as that user, its
`/login`), or a token in the environment the launcher sets (for example
`CLAUDE_CODE_OAUTH_TOKEN`, exported by the wrapper; never put a token on a command line). The
play's session unit sets only `HOME`, `XDG_RUNTIME_DIR` and `PATH`, so a unit-started session
uses the stored login; a container that chooses a token per session starts its sessions with
its own launcher, as above, and leaves `service` off.

### Running a hooks-daemon command for a seat by hand

A unit-started session's hooks daemon finds its socket and event sockets under the session's
`XDG_RUNTIME_DIR` (`/run/teamchat-session-<seat key>`, which the unit makes and removes), and
its file names end in the container's hostname. A shell opened with `lxc-attach` or `su` has
another `XDG_RUNTIME_DIR` or none, so a daemon command run there looks for another daemon: its
`status` says NOT RUNNING, and its `start` or `restart` starts a second daemon that stops the
session's (issue #531). Run every daemon command for a seat (`status`, `restart`, `logs`) with
the session unit's environment and nothing else, from the host, while the session runs:

```bash
k=<seat key>
sudo lxc-attach -n <container> --clear-env -- runuser -u <agent user> -- \
  env -i -C <checkout> HOME=<agent home> XDG_RUNTIME_DIR="/run/teamchat-session-$k" \
  sh -c 'set -a && . "$0" && exec .claude/hooks-daemon/bin/hooks-daemon "$@"' \
  "/run/teamchat-session-$k.env" status 2>&1 | cat
```

`--clear-env` and `env -i` drop the host's variables (its `HOSTNAME` among them); the unit's
`HOME` and `XDG_RUNTIME_DIR` are set; the seat's environment file gives the session's `PATH`.
`TestMaintenanceCommandHasTheSessionsEnvironment` (in
`src-go/internal/teamchat/host/lxc/unit`) holds this command to the unit's environment, and
the host test in `src-go/internal/teamchat/host/lxc/seatsoak` (build tag `lxchost`, run by hand
on the host as its `host_lxchost_test.go` says) runs it against a throwaway seat whose daemon must
keep one PID for three minutes. The daemon's own `.claude/hooks-daemon.env` in the checkout
(read by every hook, and tracked by some projects) can carry the same fault: `teamchat-admin lxc start` and
`lxc restart` refuse a seat whose file sets `CLAUDE_HOOKS_SOCKET_PATH`, `CLAUDE_HOOKS_PID_PATH`,
`CLAUDE_HOOKS_LOG_PATH` or `XDG_RUNTIME_DIR` outside the session's runtime directory and the
checkout (an install under another uid leaves one), naming the file and line; remove that line in the project's repository
or the file. A
`service: false` seat's daemon uses the login's own runtime directory, so its commands run in
the same login shell as its session.

**The relay stays off on LXC seats** until the hooks daemon survives a relay that fails to
start. teamchat writes no daemon configuration, so a seat's checkout keeps
`relay_enabled: false` under `daemon:` → `transport:` in its project's `.claude/hooks-daemon.yaml`, and nobody
runs `hooks-daemon transport on` in it: a failed switch-on leaves the config and the hook
scripts rewritten and the daemon down.

### A container on another host than the homeserver's

An LXC container on a machine other than the team's homeserver host joins as an ordinary
off-host client: nothing on the homeserver host reaches into it. It is not declared in
`teamchat_lxc_members` (those are the homeserver host's own containers). It needs:

- the member kit in the container: the kit directory (`/usr/local/lib/teamchat/kit/<digest>/`
  and its `current` link), with `/usr/local/bin/teamchat` linked to the kit's program. No kit
  archive is released yet, so the container's own setup brings it from a fedora-desktop host of
  the same architecture (the program is static, so any Linux distribution of that architecture
  runs it): copy that host's `/usr/local/lib/teamchat/kit/current/bin/teamchat` in, then as root
  let it assemble its own kit and make the two links, as the play does:

  ```bash
  d="$(./teamchat --version)"
  install -d -m 0755 /usr/local/lib/teamchat/kit
  ./teamchat kit assemble --into "/usr/local/lib/teamchat/kit/$d"
  ln -sfn "$d" /usr/local/lib/teamchat/kit/current
  ln -sfn /usr/local/lib/teamchat/kit/current/bin/teamchat /usr/local/bin/teamchat
  ```

  A bare program with no kit is not enough: `run` follows `current` and checks the kit's
  digest. Copying the whole kit directory to the same path works too;

- a route to the team's `url` (a name or address that machine reaches), inside one of the
  team's `networks`; the bundle carries the team CA, so nothing else is trusted;

- an agent user that is not root, whose home only it can write: the container's existing login
  will do, whatever its uid and other groups (its primary group must be its passwd entry's, as
  any normal login's is). The uid rule above (K15) is the homeserver host's own
  containers' alone, where the play compares the guest with that host's accounts; nothing here
  reads any host's accounts.

The seat is issued on the homeserver host and piped into the container as the agent user, the
token credential for an LXC seat; the homeserver host chooses the seat (`--seat next`), so no
number is typed:

```bash
ssh <bus> "sudo -S -p '' teamchat-admin member add --team <team> --prefix <repo>+<site>.lxc --seat next --kind lxc --human-text true --credential token" | ssh <agent-user>@<container> teamchat seat place-lxc --user <agent-user> --checkout <checkout>
```

(the sudo password goes on the first ssh's stdin, as in
[agent-bus-cross-network.md](agent-bus-cross-network.md#a-member-on-another-machine); the bus's
command is quoted whole because ssh joins its words with spaces, which would lose sudo's empty
prompt). Every seat a
person issues carries the team's `url`, never the bridge address the homeserver host's own LXC
seats are given. `seat place-lxc` places the seat as the play would place it and prints its
seat key on stdout; start the session with the line above and that key. A lost or exposed
token, or a team CA rotation, is fixed with the same pipe with `member reissue` in place of
`member add`, its handle supplied by the container itself (`teamchat seat handle` prints the
handle of the seat placed there for the checkout), so none is typed; the key stays the same.
The pipe fails fast: if `seat handle` fails, nothing is reissued, and a failed reissue fails the
whole pipe (`pipefail`, in a subshell so your shell keeps its options):

```bash
(set -o pipefail && handle=$(ssh <agent-user>@<container> teamchat seat handle --user <agent-user> --team <team> --checkout <checkout>) && ssh <bus> "sudo -S -p '' teamchat-admin member reissue --team <team> --handle $handle --credential token" | ssh <agent-user>@<container> teamchat seat place-lxc --user <agent-user> --checkout <checkout>)
```

With several seats of the team placed for one checkout, `seat handle` needs telling which, in
words, never by seat number:

- `--role coordinator` or `--role worker` narrows them to one role (a seat's role is known once
  its session has run);
- `--newest` or `--oldest` takes the seat placed last or first: this is how the renewal pipe
  above chooses, since it has no terminal (a renewal counts as a placing, so the seat just
  renewed is then the newest);
- run on its own at a terminal (`ssh -t <agent-user>@<container> teamchat seat handle ...`) with
  neither, it shows a menu of the seats as the launch chooser shows them: role, when it last
  ran, its conversation's first prompt (read from the agent user's `~/.claude`, or
  `CLAUDE_CONFIG_DIR`) and when it was placed, the first and last marked the oldest and the
  newest. That tells you which of `--oldest` or `--newest` to give the pipe; the menu itself
  cannot feed the pipe, because over `ssh -t` the menu and the handle share one terminal;
- with neither and no terminal it refuses, listing the seats in those words and naming both
  ways.

To take a seat out of the container, `teamchat guest remove --user <agent-user> --team <team> --checkout <checkout>` chooses the seat the same way (at a terminal, its menu is the whole
choice) and removes its files; the seat must not be running. It removes only the container's
files: the member stays on the team, holding its credential, until it is retired on the
homeserver host (`teamchat-admin member retire`, its handle from `seat handle`, chosen the same
way, before the files go).

`team rotate-ca` lists such a seat's handle among those placed again by hand, and names this
pipe for it.
