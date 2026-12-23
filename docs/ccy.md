# CCY — Claude Code YOLO

`ccy` runs [Claude Code](https://claude.com/claude-code) inside a disposable, rootless
Podman container with `--dangerously-skip-permissions` enabled — so the agent works
without stopping to ask permission for every file write and every command, while the
filesystem it can damage is limited to the project you launched it in.

That is the whole idea in one sentence: **YOLO mode is only reasonable if it is
contained, so contain it.**

- **On the host**, Claude Code asks before each action, because a mistake reaches your
  whole home directory.
- **In CCY**, it does not need to ask, because a filesystem mistake reaches
  `/workspace` — the one project directory you launched it from — and the container is
  thrown away afterwards.

Containment is not total, and the limits matter: the container also holds your SSH key,
your GitHub token, and unrestricted network access. Read
[The Security Model](#the-security-model) before you rely on it.

CCY also carries the surrounding machinery that makes this practical day to day: a named
OAuth token pool separate from desktop Claude Code, per-project container images, SSH
keys mounted read-only for `git push`, container-network attachment for talking to your
app's services, and an optional in-container supervisor that compacts long sessions
before they stall.

This guide covers CCY itself. Adjacent topics have their own homes — custom Dockerfiles,
extra debug mounts, the engine choice, and the rules for agents working inside a
container — all linked from [See Also](#see-also) at the end.

---

## Quick Start

> Assumes CCY is already installed. It ships with `playbook-main.yml`; to install it on
> its own see [Installation](#installation) below.

```bash
cd /path/to/your-project
ccy
```

The first launch in a project will ask you to pick an SSH key and to create a token (see
[Tokens](#tokens)). After that, `ccy` starts in a couple of seconds.

```bash
ccy                                  # start a session in the current directory
ccy "implement the search endpoint"  # start with an opening instruction
ccy --resume                         # resume the previous conversation
ccy --top                            # manage/stop running CCY containers
ccy --help                           # full flag list (plus claude's own --help)
```

`ccy` is a shell alias to `/var/local/claude-yolo/claude-yolo`, defined in a bashrc
include deployed by Ansible. Anything `ccy` does not recognise is validated against
Claude Code's own `--help` and forwarded — so `--resume`, `--model` and friends are
Claude Code's flags, not CCY's, and pass straight through. Use `--` to force-forward a
flag without validation.

---

## Installation

CCY is a **core** part of this repo — `playbooks/playbook-main.yml` installs it. To
install or update it on its own:

```bash
./playbooks/imports/play-claude-yolo.yml
```

**Prerequisites** (the playbook asserts these and fails with instructions if missing):

| Requirement                 | Notes                                                                                   |
| --------------------------- | --------------------------------------------------------------------------------------- |
| A container engine (Podman) | `./playbooks/imports/play-podman.yml`                                                   |
| `podman-compose`            | Same playbook — needed for compose-network integration                                  |
| The engine is reachable     | Rootless Podman needs no daemon; verify with `podman ps` (an empty table, not an error) |

The default engine comes from `container_engine` in `vars/container-defaults.yml`
(`podman`). Override per shell with `export CCY_CONTAINER_ENGINE=docker`, or per launch
with `ccy --engine docker`. Podman is strongly preferred — see
[Container Engines](../CLAUDE/ContainerEngines.md).

**What the playbook deploys**

| Path                                   | Purpose                                            |
| -------------------------------------- | -------------------------------------------------- |
| `/var/local/claude-yolo/claude-yolo`   | The launcher (host-side)                           |
| `/var/local/claude-yolo/lib/*.bash`    | Shared libraries (SSH, tokens, networking, health) |
| `/opt/claude-yolo/Dockerfile`          | Base image build context                           |
| `/opt/claude-yolo/entrypoint.sh`       | In-container entrypoint                            |
| `/opt/claude-yolo/docs/`               | Guides readable *from inside* the container        |
| `/opt/claude-yolo/custom-dockerfiles/` | Project Dockerfile templates                       |
| `~/.claude-tokens/ccy/tokens/`         | The named token pool                               |

The playbook then builds the base image, tagged `claude-yolo:latest`. The build context holds
repository files only; the image's own Go commands are built inside the
build by a builder stage that clones this repository at the last commit that changed their
source, so the checkout must be pushed first. A commit that changes none of that source does
not rebuild the image. The commit is recorded in `/opt/claude-yolo/source-commit`, and `ccy`'s
own rebuilds use it too. The image carries it as the label `ccy-image-source-commit`: the
image-source commit, not the checkout's HEAD, so an image built today can name an older commit
when nothing it is built from changed since. Its teamchat member kit is not built: it is the
teamchat release the pinned ccy release names, and the same release is installed on the host by
`tasks/teamchat-release-install.yml`, which the teamchat play and the ccy play both import (`files/usr/local/share/teamchat/teamchat-release.pin`, held equal to the ccy pin's
`ccy_teamchat_version` by the ccy-release-drift test). See
[ContainerRules.md](../CLAUDE/ContainerRules.md).

---

## What Happens When You Run `ccy`

Understanding this sequence makes almost every question about CCY answer itself. This is
the real order the launcher executes in.

01. **Host checks.** The container engine is verified, the project's `.claude/ccy/`
    directory is checked for accidentally-committed state (see
    [State](#state-and-the-claudeccy-directory)), and
    `.claude/ccy/allowed-hostnames` — if present — is matched against the current
    hostname.
02. **Into tmux.** Unless already inside tmux, headless, or without a terminal, the
    launcher re-executes itself inside a tmux session on CCY's own server, and everything
    below happens there. See [Sessions survive the terminal](#sessions-survive-the-terminal).
03. **SSH selection.** You pick an identity: a `github_` account key, the project remote's
    own key (an ssh-config alias bound to GitHub), or the session's ssh-agent — or pass
    `--ssh-key` / `--ssh-agent` / `--no-ssh`. A key file is mounted **read-only**, and a
    matching `gh` token is resolved. See [SSH and GitHub](#ssh-and-github).
04. **Token selection.** A long-lived OAuth token is chosen from the pool and its expiry
    checked; an expired one forces a renewal prompt. It is passed in as an environment
    variable.
05. **Safety guard.** The launcher refuses to continue if you are running as root.
06. **Version check.** If the base image's version label is older than the launcher's
    `REQUIRED_CONTAINER_VERSION`, a rebuild is forced. Claude Code inside the image is
    also updated if it is behind — see [Keeping CCY Current](#keeping-ccy-current).
07. **Image resolution.** If `.claude/ccy/Dockerfile` exists, the image becomes
    `claude-yolo:<project-name>` and is rebuilt when the Dockerfile's hash or the base
    image changes.
    Otherwise the base `claude-yolo:latest` is used.
08. **Network.** Any project compose network is detected and offered, or attached with
    `--network`.
09. **State permission repair.** Any file or directory under the project's `.claude/`
    tree carrying group or other permissions is restricted to you, and the count is
    reported. See [State](#state-and-the-claudeccy-directory). This is advisory — it never
    blocks a launch — and it runs on **every** launch by design.
10. **Launch.** The container starts with your project bind-mounted at `/workspace`.
11. **Entrypoint.** Inside, the umask is set to `077` so all new session state is
    owner-only, the container's git must be able to read `/workspace` (if it cannot, the
    session stops with git's own message rather than starting without git),
    `/root/.claude` is symlinked to `/workspace/.claude/ccy/`, `.claude/ccy/ccy.env` and
    then `ccy.env.local` are sourced if present, and `claude` is exec'd — optionally
    wrapped by a [supervisor](#the-supervisor).

`<project-name>` is your project directory's name, lowercased with unusual characters
replaced by `_`. If the parent directory is not a generic container (`projects`, `repos`,
`work`, `src`, `code`, `dev`, `home`), it is prefixed too — so `~/Projects/my-app`
becomes `my-app`, but `~/clients/acme/my-app` becomes `acme-my-app`.

The container itself is ephemeral. Everything that must survive lives in
`/workspace/.claude/`, which is your project directory on the host.

---

## Sessions Survive the Terminal

A session's pty used to belong to the terminal tab that ran `ccy`. When the terminal
emulator died — a Wayland protocol error once took a single-process Ptyxis down with four
running sessions in it — every tab's pty went with it, the `podman run` client got SIGHUP
and ran its `--rm` teardown, and the sessions were gone. Since CCY 3.52.0 the launcher
re-executes itself inside a tmux session before its first prompt, so the tmux server owns
the pty and the terminal only holds a disposable tmux client.

What you see: the terminal's window title reads `tmux: ccy-<project>  (F12 then Detach leaves it running)`, one line at the top of the session says the same, and F12 opens the
tmux menu ([tmux sessions](tmux-sessions.md)). Otherwise nothing changes — until a
terminal dies.
Then `ccy` in the project directory finds the detached session and offers it in a picker:
the same bordered list `ccy-sessions` uses, with the session name, its state and its
directory. Enter re-attaches; a `Start a new session here` row starts a new one instead,
and the last row is always Exit (Esc or `q` do the same).
A launch with `--teams` is offered only the detached sessions that hold one of its seats,
each shown with the seats it holds, so Enter never attaches it to a session in other seats.
When there are detached sessions but none holds them, one line says so and a new session
starts.
Every action is a row; no key does anything a row does not offer. A session that is open in
another terminal is named in the header and is not offered: **a session can be attached
from one terminal only** (`ccy-sessions` can take one over, below). The tmux server
enforces it too — a second client attaching to an open session is detached again at once —
so two terminals can never mirror one `claude`, whoever wins a race.

`ccy-sessions` (a Go binary from ccy's pinned release, installed by `play-claude-yolo.yml`)
is the view across every project: a picker, headed `Sessions` with how many run and where a
new one would start (and `Sessions › <name> › End` or `› Take over` on its questions), listing
each session with its state, its container network and its directory. The network is asked of the container
engine, so it reflects a later [`--connect`](#networking) and not only the launch flags:
a name is the network the session's container is on, `none` means no named network
(`--no-network`, or a default that is not one), `no container` means there is nothing to
ask — a `cc` session, or a container that has exited under a session that has not — and
`unknown` means the question could not be answered, with the reason printed above the
list. Two more columns name the Claude token and the SSH key(s) the session's container was
started with, read off its `ccy-token` and `ccy-ssh-keys` labels: `none` when it was given
none, `-` when there is no container to ask. A CPU column says how busy each session is: the
CPU used by everything it runs, container and host side, over a one-second sample, where 100%
is one whole core (so the list takes a second to appear). `ccy-sessions --list` (or `-l`) prints the same
table with a heading on stdout and exits, opening nothing and needing no terminal.
Arrow keys choose, and Enter on a session lists what can be done to it: attach it here,
take it over (Ctrl-T), close it (`/compact`, then `/exit`, as you would type them: it ends
cleanly and its next resume starts from the summary; or without compacting, `/exit` only), or
end it (Ctrl-X, which kills it and everything in it). Each asks first. `ccy --stop SESSION... [--no-compact] [--retire]` is the same close from the command line, and `ccy-teams shutdown` closes a
team's sessions the same way. A compaction not complete within 600 s fails the close and
leaves the session running, named. Before `/compact` and before `/exit` the close waits for
the prompt and never interrupts a turn: a session seen in a turn is given up to 300 s, counted
from the start of that wait, to finish it; one never seen busy whose prompt is not ready within
30 s (claude starting, a dialog, a hung screen) is not waited on longer. A session still not
ready at its bound is stopped (its tmux session killed), and so is one still running 60 s after
`/exit`. **A close keeps the session's record** whichever way it ended (exited cleanly, or
stopped after the bound), and says "record kept", so `ccy-sessions restore <name>` resumes it
by its recorded conversation. Only End (Ctrl-X) removes the record, and `--retire` on `ccy --stop`
or `ccy-teams shutdown`, which says "record removed (retired)". A row of its own starts a new
`ccy` session in the current directory (Ctrl-N), and the last row is always Exit (Esc or
`q` do the same). Each key is a shortcut, printed beside the line it chooses. Every yes/no
question is the same picker, starting on Exit so Enter alone is the safe answer. A session
that is open in another terminal says so and its menu does not offer attaching; **taking
it over does** (Ctrl-T). It asks first,
naming the other terminal and how long it has been idle, then detaches that terminal and
attaches this one — the way back from an SSH connection that dropped while still holding
the session. Only the other terminal is detached; the session and everything in it keep
running. Taking over a detached session attaches it, as Attach does. Starting a new
session only works from a project folder (a git repository), as its row says, and simply
runs `ccy` the normal way, with
every check and prompt it always has. It is how you get back to work after a crash without
remembering which projects were open.

`ccy-teams` (a Go binary from ccy's pinned release, installed by `play-claude-yolo.yml`) is the same picker for agent teams: each team on this machine, its members,
and the `ccy --teams` sessions in its seats, with keys to attach, start a session in a
seat, keep a session out of the reboot restore, and open the team in its Matrix client
(Element, or Lightning where the host_vars say so). See
[agent-bus.md, Getting started](agent-bus.md#getting-started).

The host `cc` wrapper does all of the same: its sessions are `cc-<project>` on the same
server, `cc` in a project directory offers a detached one back, and `ccy-sessions` lists
both kinds. From the keyboard the two feel identical; only the container differs.

A launch with `--teams` names its session for its seats instead:
the launcher, the team, the project and the seat's role, so `ccy --teams team-a` in the
fedora-desktop checkout, taking the team's coordinator seat, starts
`ccy-team-a-fedora-desktop-coordinator`, and the tab, whose title is the session name, shows the
team, the project, the role and the launcher. The role is the one the team's status record names
for the seat; where two seats of the team in the checkout have the same role (two workers), each
is named by its seat's number instead, which is the only thing that tells them apart, and a seat
with no role known (an agent-bus team's) is named by its seat too. The name is only shown: a
session is never chosen by typing it. tmux keeps no `.` or `:` in a session name, so the
parts are joined with `-`, and the launcher stays first because the `ccy-`/`cc-` prefix is how
the re-attach offer and `ccy-sessions` tell the two kinds apart. A `cc --teams <team>` whose seat
is chosen inside the session keeps `cc-<project>`. The form has one home,
`ccy-teams internal session-name`.

A launch that would start a new session takes over a stopped record of its own instead: when
the session registry holds exactly one record of the same folder and launcher, for the same
seats (in any order; none for a launch in none), whose session is not running, the session gets
that record's name. So `ccy --teams team-a` taking that coordinator seat, beside a session declared as `ccy-fixed` with
`ccy-sessions declare` starts `ccy-fixed`, and its record replaces the declared one rather than
standing beside it for the next restore to start too. The declared record's
`fresh-if-no-conversation` mark is kept; its arguments become this launch's. Two such records
are neither taken, and the launcher says so. A running one is offered back as above.

The name is fixed when the session starts. After `ccy-teams session add` or `remove` changes a
running session's seats, its name and tab still show the seats it was launched with, and a
later session launched in one of those seats gets the same name with `-2`.

`cc` always starts its session at the top of a git repository, because Claude Code reads a
project's `.claude/settings.json` (its hooks, its status line) only from the directory it
starts in. Typed in a subdirectory, it starts at the repository's top. Typed outside any
repository, it names the directory and offers this machine's fedora-desktop checkout
(`[Y/n]`, Enter accepts); declining, or having no terminal to ask on (a reboot restore), stops
it with a message saying to `cd` into a project or run `claude`, which starts anywhere. The
check is `cc-project-dir`, a Go binary beside `cc` that `play-claude-yolo.yml` builds with the
checkout baked in (Plan 00167).

`cc` sessions compact at the same size as `ccy` sessions, and ignore mouse clicks as they do:
claude is started through `cc-claude`, a Go binary beside `cc`, on both the plain and the
`--teams`/`--bus` paths. It sets `CLAUDE_CODE_DISABLE_MOUSE_CLICKS` to `1` unless the shell
`cc` runs in already exports a value, and decides
[`CLAUDE_CODE_AUTO_COMPACT_WINDOW`](#claude_code_auto_compact_window--the-auto-compact-ceiling)
exactly as ccy does, saying which window is in force on stderr. A project's `ccy.env` is never
read on the host, so it does not change a `cc` session's defaults, and `claude` run directly
(the way out `cc` names) gets no default at all. A test pins each of `cc-claude`'s defaults to
the launcher's, so the two cannot drift.

| Event                                              | Result                                                                                                                           |
| -------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------- |
| Terminal emulator crashes or is closed             | Session keeps running, detached                                                                                                  |
| `ccy` again from the same project directory        | Offers the detached session (with `--teams`, only one in those seats); Enter re-attaches it (launch arguments are then not used) |
| `ccy` from the project while a session is attached | Starts a second session, `ccy-<project>-2`                                                                                       |
| F12, Detach                                        | Leaves the session running; `ccy` re-attaches                                                                                    |
| `claude` exits                                     | Container removed as before; the tmux session closes with it                                                                     |
| Launcher fails inside the session                  | Window stays open showing the error until you press Enter                                                                        |
| Host reboots                                       | Gone — unless the machine has opted in to [restore](#sessions-survive-a-reboot)                                                  |

Sessions live on CCY's own tmux server (socket `ccy`), so a plain `tmux ls` does not show
them; `ccy-sessions` does. The server is started under a transient `systemd --user` scope
(`ccy-tmux-*.scope`), which is what keeps it out of the terminal's own cgroup. Not applied
in `--headless` mode, or when there is no terminal (it says so on stderr when stdout is
redirected, as under `--debug`). Inside a tmux of your own, `ccy` checks where that server
lives: one started from a terminal tab dies with the tab, so `ccy` refuses and tells you to
detach and run it from the plain shell; a server outside any terminal's scope is left alone.

## Sessions Survive a Reboot

Since CCY 3.60.0 every `ccy` and `cc` session writes a record while it runs, under
`~/.local/state/ccy/sessions/` (one file per session, named for it). The record is removed
the moment the launcher returns — a session that ended, however it ended — and is left
behind when the session is killed: a reboot, a power cut, Ctrl-X in `ccy-sessions` (which
removes it itself). So a record still present at boot means "this was running when the machine
went down", with no shutdown hook and no timing to get wrong, or that it was closed to be
resumed: a close (`ccy --stop`, `ccy-sessions` Close, `ccy-teams restart`, `ccy-teams shutdown`) writes back the record its end removed, so the closed session is restored too unless
it is kept out of the restore. `--retire` on `ccy --stop` or `ccy-teams shutdown` removes it, as
End does.

Beside the records, `~/.local/state/ccy/seat-checkouts` lists the checkouts that hold agent
team seats, one path a line. A record names its checkout only while the session runs, so this
list is how `ccy-teams` still finds a seat once its session has ended: the board shows it as
free and `ccy-teams shutdown` says it has no session running. The launch block adds the
checkout after every seat is taken, and every pass of the `ccy-teams` board adds the checkouts
it sees with seats; an add drops a listed checkout that is no longer on the disk.

**Restore is opt-in per machine, and off by default.** A laptop rebooted daily does not want
four agents resuming at login. Declare it in `host_vars`:

```yaml
ccy_restore_sessions: true
```

A box provisioned headless declares it with `RUN_BASH_CCY_RESTORE_SESSIONS=1`
([headless-provisioning.md](headless-provisioning.md)). Then run `play-claude-yolo.yml`
(part of `playbook-main.yml`). It runs the release's `ccy-sessions boot-units enable`, which
writes the units and enables `ccy-sessions-restore.service` in the user manager, wanted by `default.target`, which with
linger (also part of `playbook-main.yml`) is reached at boot before anyone logs in. It runs
`ccy-sessions restore`: for each record it starts the session again, detached, on CCY's
server, in the recorded directory, with the recorded arguments plus `--resume <id>` of the
conversation it was in (and `--supervise` for `ccy`). `ccy-sessions` then lists them as
detached; `ccy` in the project directory offers them back.

The same verb writes `ccy-sessions-post-boot.service`, enabled with the restore (ccy's own text:
this repository holds no copy of any of the units, and a host not opted in has them removed with
`ccy-sessions boot-units disable`; the verb starts nothing, so an install never restarts a running
session). It runs
`ccy-sessions restart-vm --post-boot` after the restore, and only once the boot's own
`ccy-sessions-set-going` unit has ended (both type into the same prompts). The command finishes a
restart that `ccy-sessions restart-vm` began (restore, set going, verify, and a table of the result). With no
restart in progress it says so and exits 0. It reboots nothing and reads no declaration file:
the reboot route, timer windows and LXC guests are the operator's own files, written by hand
(lts-agentic-ccy `docs/ccy.md`, "Restarting a whole machine unattended").

The id is the one the session's agent team bus hook last recorded, at its start and after
every `/clear`, resume or compaction (`conversation.json` beside its seat report). A
restore never uses `--continue`: several sessions in one project share one transcript
folder, so "the most recent conversation" is often another session's, and a stale
background-session record makes `--continue` refuse outright. **A session that recorded no
conversation is not restored** (Plan 00203 Decision 10), unless provisioning marked its
record to start fresh (below): `ccy --no-bus`, a plain `cc`, or a session that ended before
its first prompt. The restore names it as a failure and keeps its
record; bring it back with `ccy --resume` in its folder, whose picker lists the
conversations. Such a record is called stale: no restore can start it, so once nothing in it
is wanted, `ccy-sessions forget <name>` removes it (refused for a live session).
`ccy-sessions restore NAME...` restores and judges only the named records, so a stale
neighbour cannot fail it; `restore --dry-run` prints `would fail <name>: <why>` on stdout for
each record that would fail, and exits 1 (fedora-desktop#396).

**A restore brings back team seats as well as sessions.** After the records, `ccy-sessions restore` (with no names) looks at every checkout that holds agent team seats. It starts each
teamchat seat that has a conversation recorded there, that no running session holds and that no
record covers, in its checkout, resuming that conversation. Each seat gets a record of its own,
so later boots restore it like any other session. A seat is reported in words:
`would start the coordinator of <team> in <checkout>, resuming "<first prompt>" (last ran 2 hours ago)`.
A seat whose conversation's transcript is gone, or a host (`cc`) seat, is not started; the
restore says so and names the launch that brings it back (`ccy --teams <team>` or
`cc --teams <team>` in that checkout). None of these counts as a failed restore.

**A record resumes by its recorded id.** A restore appends `--resume <id>`, so a session
launched without `--continue` comes back on the conversation it recorded, not fresh
(fedora-desktop#108).

**Provisioning can mark a never-run session to start fresh.** A record written by
provisioning for a session the machine should keep running, before it has ever run, can
carry the line `fresh-if-no-conversation=yes`. If it has no conversation to resume (no
`conversation.json` of its own, one whose conversation never took a turn, and none its seats
name), the restore starts it fresh instead of refusing it: the same
arguments, `--compose` and `--supervise` as a resume, no `--resume` and never `--continue`,
and on a headless server the same SSH key unlock. A marked record whose conversation is
recorded is resumed by its id as usual. The mark does not cover a launch without the bus or a
`conversation.json` that cannot be read; those are refused as before. Every rewrite of the
record keeps the mark. The restore says `started <name> fresh`, its manifest entry has
detail `fresh` and no resume id, `set-going` types nothing into it, and `restore --check`
reports it `RESTORABLE`. Unmarked records are unchanged. Plan 00135 Phase 13 has the
owner's decision.

**Not while the checkout holds a conversation under another name.** A rename, or a move of a
session's teams to teamchat, leaves its conversation in the checkout's `conversation.json`
under the old name. So while the checkout records a conversation with a transcript (or an
unreadable record) under a session name no record owns, the restore refuses the record,
marked or not, and names each one, how to resume it as this session's, and how to start fresh
on purpose with no terminal: `ccy-sessions retire-conversation CHECKOUT OLD-NAME` (it renames
that file `conversation.retired.json`), then `ccy-sessions restore NAME` (an unmarked record
is declared again with the mark first; the message gives the line). `ccy-sessions forget`
retires the forgotten session's own record, so it holds back nothing; a session ended by
`/exit` leaves its record, and the refusal names it (fedora-desktop#431).

**`ccy-sessions declare` writes that record.** Run as the user whose session it is (never
root), it writes the record a `ccy` launch with the same arguments in that folder would write
(same name, same replayed arguments) and adds the mark when given `--fresh-if-no-conversation`:

```
ccy-sessions declare [--name ccy-NAME] [--fresh-if-no-conversation] [--replace] DIR [-- CCY-ARGS...]
```

`DIR` is absolute and must exist. The name defaults to the one `ccy` gives a session in that
folder. Everything after the first `--` is `ccy`'s own command line. Nobody is there to answer
the launch's prompts, so give it what it would ask for: `--ssh-key` or `--no-ssh`, `--token`,
and `--compose start` or `skip` in a project with compose files (recorded as the compose
answer). If `restore --check` would call the record `UNRESTORABLE`, it is refused and nothing
is written. That covers no mark and no conversation, `--no-bus`, `--no-restore` and
`--opencode`. stdout is one line, `<name> DECLARED`, `UNCHANGED` (the same record is already
there, so nothing is written), `REPLACED`, or `DEFERRED`. A different record under the name
needs `--replace`. A live session's record is never written over. If the session is running
under a record that is not the declared one, or under no record, nothing is written,
`--replace` or not, and the answer is `DEFERRED` with exit 0. A line on stderr says to run
`declare` again after the session stops. A play needs no stderr matching for this. A
provisioning task in a downstream repository:

```yaml
- name: Declare the dev box's first ccy session, started at boot
  become: true
  become_user: "{{ user_login }}"
  ansible.builtin.command:
    argv: ["/home/{{ user_login }}/.local/bin/ccy-sessions", declare, --fresh-if-no-conversation, "/home/{{ user_login }}/Projects/app",
           --, --token, work, --ssh-key, "/home/{{ user_login }}/.ssh/id_github", --compose, start]
  register: ccy_declare
  changed_when: "ccy_declare.stdout is not search(' (UNCHANGED|DEFERRED)$')"
```

Once the session has run, its own launch rewrites the record. While it runs, a re-run of the
task changes nothing. It answers `UNCHANGED` when the record is still the declared one, and
`DEFERRED` when it is not. Use
`creates: ~/.local/state/ccy/sessions/<name>` in place of `changed_when` to leave an existing
record alone.

**A record that cannot be restored is said, never dropped.** Each one the restore could not
start (no conversation recorded, its directory gone, an unreadable record, a start that
failed) is written into the boot's manifest as not started, so `verify-restore` reports it
`NOT-STARTED <why>` and exits 1, even when no session came back at all.
`ccy-sessions restore --check` judges every record the next boot would restore, live
sessions included, and starts nothing: `<name> RESTORABLE` or `<name> UNRESTORABLE <why>`,
exit 1 if any cannot be restored. It refuses what a launch would refuse from files or one
read-only question to the container engine: a record whose conversation or directory is gone,
a compose question with no recorded answer, a ccy `--token` that is gone, expired or used up,
an `--ssh-key` that is not a file, a `--network` the engine does not list, a project whose
`allowed-hostnames` rules this host out, a cc token pool that has all expired, and a restore
passphrase file that cannot be used (every record). It does not judge what only a probe at
boot can tell (a `--teams` seat held elsewhere, the boot network preflight, GitHub, claude's
flag check): a launch stopped by one of those keeps its record and `verify-restore` names it.
`ccy-sessions --help` lists each `<why>` word. The unattended self-update cycle runs it after its plays
and before it warns anyone: on exit 1 it reboots nothing, records and announces
`unrestorable-sessions` (Slack, when configured), and asks again at its next run, with the
reboot still owed. A session started before the restore recorded conversations has to be
restarted (or ended) before the machine reboots.

What is replayed is the launch command line **minus the one-shot arguments**: `--rebuild`,
`--prompt "text"` and a bare opening instruction, `--connect`, `--disconnect`, `--debug`, `--ssh-agent`
(the agent socket is a different path after a reboot) and the like. Settings such as
`--token`, `--ssh-key`, `--network` and `--no-supervise`, and everything after `--`, are
kept. The full classification is `ccy_registry_flag_class` in
`lib/session-registry.bash`, and a test fails on any launcher flag it does not classify.
A restored session starts in a real tmux pane, so the launcher behaves as it always
does, with three exceptions (since CCY 3.61.0). A restored
`ccy` accepts its project's saved Quick Launch configuration, leaves containers left over
from before the reboot running rather than asking what to do with them, and starts
alongside sibling sessions in the same project. Each of these is the one answer that
cannot lose work, and each is announced on stderr. A restart and a `--headless` launch
take the same two container answers (headless since CCY 3.88.1). Every other prompt (token choice, SSH
key or passphrase, network) has no safe answer, so it waits in
the pane for a person — except the SSH key passphrase on a headless server, below, and the
compose question, which the record answers (next paragraph).

**How the compose services stood is recorded** (since CCY 3.89.1). When a session meets its
project's compose stack at launch (the question `Start services with podman-compose up -d?`,
or services found already running), its record gets `compose=started`, `declined` or
`running`. That is how they stood when the session started: a stack started or stopped by
hand later is not recorded. A restore replays it as `--compose start` (started or running:
`up -d`, which leaves running services alone) or `--compose skip`, so the question is never
shown. A record written by an older ccy has no answer: its restore asks in the pane, says
why on the line above, and records the answer for next time; `verify-restore` reports it
`WAITING-AT-PROMPT compose-start` until then. You can give `--compose start|skip|ask`
yourself; `ask` is the default.

**A restore never ends on a stack that will not start.** Right after a boot `up -d` fails
for passing reasons, and a launch that ended would take the session's record with it, so
the session would never be restored again. A restore tries `up -d` three times, ten seconds
apart; if it still fails, the compose question is asked in the pane, after the reason: y
tries again, n carries on without the services (the record still says started, so the next
restore tries again), Ctrl+C ends the session. `verify-restore` reports the session
`WAITING-AT-PROMPT compose-start` meanwhile. `--compose start` given to a launch outside a
restore ends that launch with the reason, since a person is watching it.

**No launch question is read with nobody to answer it** (since CCY 3.89.1). Under
`--headless`, or with stdin that is not a terminal, a launch question either takes its one
safe answer (Quick Launch's saved choices, keeping old session directories, continuing
without a vanished or unreachable network, continuing without an SSH key, GitHub over 443,
leaving compose services running at the end) or stops the launch naming the question and
the flag that answers it (`--token`, `--network`/`--no-network`, `--compose`; `--debug`,
whose layer chooser asks, is refused). A restore and a restart take the same safe answers in
their panes, except the compose-stop question at the end of a session, which is asked of
whoever ends it. **This changes one default:** a launch with no terminal used to read
end-of-input at the compose question and so start the services; it now stops, naming
`--compose start|skip`. Give the flag to a scripted or `--headless` launch in a project whose
compose services may be stopped.

**A key chosen at the SSH key menu is recorded** (since CCY 3.82.0). A session started with
`--token`, `--network` or `--no-network` skips Quick Launch, so its key, if picked at the
menu, would be in no argument. Once the key is chosen, the launcher adds `--ssh-key <file>`
to the session's record, and its restore never shows the menu. A session started with
none of those flags is restored through Quick Launch, and its record is left alone. Quick
Launch's saved settings survive a ccy upgrade (since CCY 3.86.3): they are discarded only
when the file's format (`SAVED_CONFIG_VERSION`, raised only when its keys or their meaning
change) is not the one this ccy reads, or a choice key is missing. The first restore after
such a change stops the session at the prompts, and `verify-restore` reports it
`WAITING-AT-PROMPT`. A forwarded agent (`--ssh-agent`) or "no key" cannot be replayed:
that restore still waits at the menu, and `verify-restore` reports
`WAITING-AT-PROMPT ssh-key`.

**On a headless server the SSH key unlocks unattended** (since CCY 3.72.1). Where the
provisioning profile is `server`, `ccy_restore_sessions: true` is declared and a GitHub
identity is configured, `play-claude-yolo.yml` writes the vault's `github_ssh_passphrase` to
`~/.claude-tokens/ccy/restore-ssh-passphrase` (mode 0600), then passes that path to
`ccy-sessions boot-units enable --ssh-passphrase-file`, which adds the restore unit's drop-in
naming the file (the verb never reads its contents).
Each restored `ccy` session then feeds the passphrase to `ssh-add` through `SSH_ASKPASS`,
on the host and in the container. This is how `run.bash --headless` loads the same key.
The passphrase is never in argv, a log or the pane. Each temporary copy is deleted once its
key is added: the container's is deleted before Claude starts.

- Only a restore does this. A launch you start yourself prompts as always. A desktop has
  no drop-in, so a restored session there waits for you at the prompt.
- A `ccy-sessions restore` you run by hand unlocks the same way (since CCY 3.124.679): with
  no `CCY_RESTORE_SSH_PASSPHRASE_FILE` in its environment it takes the file the drop-in
  names, as `restore --check` does, so the check and the restore judge the same file.
- A missing, empty or other-readable passphrase file, or a drop-in that cannot be read,
  starts no session at all (never one left at the prompt), and the unit fails. A passphrase that does not open the key fails that session's launch. A
  missing `github_ssh_passphrase` fails the play.
- The cost: anyone who can read your home directory can use the key, as with the vault
  password file. Turn it off with `ccy_restore_sessions: false`, which removes the file.

A launch that named its token, key and network therefore comes back unattended.

**A restored session is set going** (since CCY 3.87.0, fedora-desktop#88). It comes back at
an empty prompt with its conversation reloaded and a cold prompt cache. Without a nudge it
would wait there for a person. `ccy-sessions-set-going.service` runs after the restore, and
the restore pulls it in, so it needs no switch of its own. It runs `ccy-sessions set-going`,
which waits for each session the restore started to draw Claude's prompt (20 minutes at
most). It then types `continue`. It never types `/compact`: after a reboot a compaction would
read the whole context on a cold cache, so the sessions are compacted before the reboot
instead, by `ccy-sessions wind-down` (fedora-desktop#290). A session restored with
`--resume <id>` is matched to that conversation's transcript, not the newest one.

A session the restore found already running is never typed into. Each session it leaves
alone is named in the journal, with the reason
(`journalctl --user -u ccy-sessions-set-going -b --no-pager | cat`). The others still go on.
A session left alone is one of two things:

- **Expected, and the unit still succeeds.** The session is still at a
  launch prompt when the wait ends, such as a desktop's SSH passphrase. Or someone is
  attached, or there is text in its input box. Or it is busy and its transcript shows it
  took input after this boot began, so it is working. Or it shares its
  conversation with a session already set going: two sessions resuming the same
  conversation, so only the first to draw its prompt is set going. The journal says `left <name> alone, as expected: <reason>; <why>`.
- **A fault, and the unit fails**, naming each one: the launcher exited or the session died, a
  screen or transcript that cannot be read, keys that cannot be sent, or a prompt that never
  comes in the time. A session that shows a spinner but took no input
  since the boot is waited on: it is set going once its prompt goes idle, and is a fault
  (`busy-without-input`) if it is still busy when the wait ends. A dead launcher fails the unit too, for now; see
  Plan 00135.

If the restore wrote no manifest for the boot, set-going says so and fails rather than guess.

Check with `ccy-sessions verify-restore [--wait SECONDS]`. It reads the manifest the boot's
restore wrote (`~/.local/state/ccy/last-restore`) and prints one line per session: `OK`,
`STARTING`, `SETTING-GOING`, `NOT-SET-GOING <reason>`, `WAITING-AT-PROMPT <prompt>`,
`DEAD <reason>` or `NOT-STARTED <reason>` (a record the restore could not start:
`no-conversation`, `directory-gone`, `directory-unreadable` (its directory could not be looked at,
which is not the same as gone), `record-unreadable`, `arguments-unworkable`,
`launcher-unknown`, `arguments-refused`, `checkout-refused` (its directory is a symbolic link,
the home directory or above it, or in no git work tree), `token-not-a-name` (its `--token` is not
a token's name in the pool), `seat-not-declared` (a teamchat seat of its `--teams` this checkout's
pool does not have, or seats that could not be judged now, the error said), `seat-wrong-kind` (a seat of the other launcher's kind: podman for ccy, host
for cc), `start-failed`). A restore starts each session by the
installed launcher of its prefix (ccy or cc), never the path its record holds; any other prefix
is `launcher-unknown`. It replays only the words a launch records: a cc session's own `--bus`
and `--teams`, and claude's `--model` and `--verbose` (any other word would reach claude on
the host), and for ccy every word but a
flag ccy acts on at launch and never records (`--export-token`, `--remove-network`,
`--custom-docker` and the like). A record holding another word is `arguments-refused`, naming
the word; declare a ccy session again, or launch a cc session again without it. A session at Claude Code's conversation picker (a restore of a `--resume`
launch) is `WAITING-AT-PROMPT thread-picker`. `NOT-SET-GOING` is a session left alone, or one whose transcript shows no
input within two minutes of the keys being typed (`continue-not-started`). It exits non-zero unless every session is `OK`. `--wait` polls
until the restore has settled: nothing `STARTING` or `SETTING-GOING`, and the same answer
twice running. It also stops when the time runs out. For a session still `SETTING-GOING`
that set-going has not typed into, it says on stderr whether a `ccy-sessions set-going` is
running to do it, or that none is and `ccy-sessions set-going` is the command to run once the
boot's own `ccy-sessions-set-going` unit has ended.

On a host where play-teamchat enabled `teamchat-lxc-boot.service` (an LXC member is declared
present), the report goes on with the LXC containers that boot unit brings back (Plan 00266
C.3), one line each after the sessions'. The record of the last shutdown and the container
list are root's, so the boot unit's own verb (`lxc boot`, or `lxc reconcile` where the host's
IaC starts the containers) writes what it found, once its starts are done, to
`/var/lib/teamchat-status/lxc-set.json`: root's, readable by the teamchat owner group, with
this boot's id and the time. verify-restore reads that file as you, with no sudo, and says on
stderr when the boot unit looked.

- `lxc:<c> RUNNING`: recorded and running.
- `lxc:<c> NOT-RUNNING <state>`: recorded and not running. `<state>` is lxc-info's word, or
  `ABSENT` when the host has no such container. It fails the check. The boot unit writes the
  file once, so `--wait` does not change this line.
- `lxc:<c> NOT-RECORDED`: running, but the shutdown did not record it, so something else
  started it (`lxc.start.auto`, or the host's own IaC). It is said on stderr and passes.
- `lxc NO-RECORD`: no record of the last shutdown exists, so the set to bring back is unknown.
  It fails.
- `lxc NO-STATUS`: the boot unit is enabled but has written no status, and `lxc STALE`: the
  status is from another boot. The boot unit has not finished this boot, or failed before it
  wrote. Both fail, and `--wait` looks again until a status of this boot appears or the time
  is up. A status file the user cannot read (not in the owner group) also fails.

The LXC lines are printed even when a session failed, and the exit is 0 only when both halves
pass. With the boot unit disabled or not installed, it says so on stderr and asks nothing.
A sudo that wants a password, a check that fails, or a line it cannot read fails the run;
could not look is never a state. Whether each container's seats came back is reported by
`journalctl -u teamchat-lxc-boot -b --no-pager | cat` (the boot unit's `lxc reconcile` lines),
not by verify-restore.

| Situation at boot                         | What restore does                                                                                                                 |
| ----------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------- |
| Record present, directory exists          | Starts the session detached                                                                                                       |
| Session with that name already running    | Skips it and says so                                                                                                              |
| Launched with `--no-restore`              | Skips it: the record says so                                                                                                      |
| Record's directory has since been deleted | Fails loudly, keeps the record for you, carries on with the others; the unit ends `failed`                                        |
| No conversation recorded for the session  | The same; `verify-restore` reports it `NOT-STARTED no-conversation`                                                               |
| Live session list cannot be read          | Starts nothing — restoring blind could double every session                                                                       |
| Registry path is not a readable directory | Fails: an unreadable registry is not "nothing to restore"                                                                         |
| Server's SSH passphrase file is unusable  | Starts nothing: every `ccy` session would stop at its passphrase prompt; the unit ends `failed`                                   |
| Machine not opted in                      | Nothing runs. Records are still written and removed as sessions end; one left by a killed session stays until that name is reused |

`ccy --no-restore` marks a one-off session as not worth bringing back; for a session in an
agent team, `ccy-teams` (the seat's menu) turns that mark off or on while it runs. `ccy-sessions restore --dry-run` prints what a restore would start and starts nothing.

### Warning sessions before a reboot

`ccy-sessions reboot --in N` is the deliberate way to take a machine down with agents
running. It tells every live session's project that the machine reboots in N minutes,
prints the countdown, tells them again at one minute, then runs `systemctl reboot`. The
telling goes through each project's own hooks-daemon CLI
(`.claude/hooks-daemon/bin/hooks-daemon signal reboot-warning --minutes N --all-sessions`),
which needs daemon 3.65.0 or later; the helper names a signal kind and a number and never
composes a message, so a reboot notice cannot become a prompt into a running agent.

The CLI is run where the project's daemon has its venv. For a project with a ccy session,
that is inside the session's container (`podman exec`, against `/workspace`): most projects
run only ccy, and their daemon has no venv on the host. A project with only `cc` sessions
is reached on the host. The signal is a file in the project's own tree, so one delivery
reaches every `ccy` session of that project.

**The helper counts a `cc` session as warned only if it is a team seat.** The ccy
supervisor is what reads the signal and puts the text in front of the agent. `cc` runs the
same supervisor on the host when its checkout ships one (see [The supervisor](#the-supervisor)),
but the helper cannot tell from outside whether a given `cc` session has it (an opt-out, or a
checkout without one), so it does not count on it. A `claude` started outside `cc` is not
on CCY's tmux server at all. A `cc --teams` session is a team seat, so the helper also
writes the signal into the seat's control directory, and its teamchat link delivers it into
the session as an OPERATOR SIGNAL, the withdrawal too (since CCY 3.124.511); stderr names it
"told by teamchat". Its project is still signalled through its hooks daemon, so a seat in a
turn may see the warning twice. Every other `cc` session is named on stderr as one it may
not be shown in, so finish or hand off in those yourself before the countdown ends. A `cc`
session never stops a reboot or shutdown, on either profile, including an unattended server
self-update.

Before it warns anyone, the helper checks everything that would stop the reboot, and
reports all of it at once (since CCY 3.82.0):

- **Whether this account may reboot unattended.** It asks logind (`CanReboot`). Only
  `yes` goes ahead. `challenge` means polkit wants a password, which any login outside the
  machine's own desktop session gets, over SSH included; with no terminal it refuses
  `systemctl reboot` outright. Reboot as root instead with `reboot-with-update --in N`,
  which hands itself to sudo (no password for the desktop user), or run the helper from
  the desktop session.
- **Every live session that cannot be warned**: its project has no daemon CLI, or the CLI
  cannot run (each is asked for `signal --help` first). Each such session is named with its
  project. End it (`ccy-sessions`, then Ctrl-X) or install the daemon there, then try again.
  A `ccy` session with no container (still at ccy's startup prompts) is not checked: there
  is nothing in it to warn, so it is named as left out and never stops anything.

Either is a refusal: nothing is signalled and nothing reboots. `--dry-run` makes the same
checks, prints what would be signalled, and reboots nothing.
Once any project has been warned, a reboot that does not happen is withdrawn: a warning
that fails part-way, a refused reboot, or Ctrl-C in the countdown sends
`reboot-cancelled` to every warned project. A `systemctl reboot` that fails is reported to
you as a failure, not a cancellation; `reboot-cancelled` is the daemon's only withdrawal,
so that is what the sessions are sent. `shutdown-with-update` and
`reboot-with-update` do the same. A TERM that arrives while the reboot itself runs is the
machine going down, so it is ignored rather than read as a cancel.
`ccy-sessions notify going-down --minutes N` and `ccy-sessions notify reboot-cancelled`
are the two halves on their own, for a reboot or shutdown that something else is going to
perform.

**Which warning a session gets follows the restore opt-in, not the power action.** The
daemon has two fixed texts: `reboot-warning` says a session restore will follow, and
`shutdown-warning` says none will and asks the agent for a handoff. So both the helper
and `going-down` send `reboot-warning` when this user's restore unit is enabled and
`shutdown-warning` when it is not. The texts also name the action, so with restore on a
shutdown reads "will reboot", and with it off a reboot reads "will shut down". What the
agent is asked to do is right either way. `notify reboot-warning` and
`notify shutdown-warning` still send exactly the kind named.

A plain `systemctl reboot` warns nobody — only the helper does. The restore still works
after one; the sessions simply were not told.

**`reboot-with-update [--in N]`** and **`shutdown-with-update [--in N]`** are the
patch-cycle versions: the firmware, dnf, Flatpak, pipx and Rust updates, then the clean-up
(`update-only --tidy`, below), then the warning
and countdown above (N defaults to 2), then the reboot or the shutdown — as root, since
either over SSH is refused to a plain user. Run either as yourself, bare: it hands itself
to sudo by its installed path, and `/etc/sudoers.d/fedora-desktop-shutdown-with-update`
(`play-basic-configs.yml`, every profile and audience) lets the desktop user, and only that
user, through without a password for exactly the argument lists the script accepts (none,
`--help`, `-h`, `--strict-sessions`, `--in 1` to `--in 9999`, and `--in N` with
`--strict-sessions` in either order). That is unless `host_vars` sets
`shutdown_with_update_sudoers: false`: then the rule is removed and sudo asks for the
password instead. Anything else is refused by sudo before the script
runs, and the script, its link and the directories above them are root's alone (Plan
00231). On a consumer install there is no ccy, so there are no sessions to warn: it says
so in one line and still updates, counts down and goes down. Which install it is comes from
`/etc/fedora-desktop/install-audience`, which the same play writes. The warning is
`going-down`, so its kind follows the restore opt-in as above. How much the sessions can
hold the machine up
follows the provisioning profile (auto-detected: desktop on a graphical machine), which
`play-basic-configs.yml` records in `/etc/fedora-desktop/provisioning-profile`. With no
such file, or an unknown value in it, both commands refuse before updating.

- **Desktop**: the update and the shutdown or reboot always happen. A session
  that cannot be warned, a warning that fails, or one that has not answered in two
  minutes is reported and gone past; a blocked shutdown or reboot is forced past its
  inhibitors (`-i`). An update step that fails, `dnf` included, does not stop it either:
  each failure, and a summary just before the power action, is recorded in
  `journalctl -t shutdown-with-update` to read after the next boot. So is every refusal
  that leaves the machine up, on either profile (not a usage error, not Ctrl-C). The next
  boot's host-health report shows the previous boot's lines in the fedora-desktop panel.
- **Server**, or `--strict-sessions` on a desktop: session-strict. The warning is
  rehearsed with `--dry-run` **before** updating, so a session that cannot be warned
  stops it before twenty minutes of `dnf`. A failed `dnf` stops it with the machine up.
  A blocked shutdown asks whether to force it.

If the machine then does not go down (the shutdown is blocked and you answer N, there is
no terminal to ask on, or the forced power action fails), the sessions are sent
`reboot-cancelled`. Run them through `sudo` from your desktop user:
from a root shell there is no ccy-sessions to warn with, and they refuse. One script
under two names, deployed by `play-basic-configs.yml`.

`update-only` runs the same update steps and never goes down, so a desktop can be updated
overnight. Stdout is one line, `REBOOT-NEEDED: no`, `REBOOT-NEEDED: yes (reason)` or
`REBOOT-NEEDED: unknown (...)`; progress goes to stderr and a failed step exits 1. It uses the
same sudoers rule but never prompts (`sudo -n`), so where that rule is switched off it stops
with sudo's own message.

`update-only --tidy` is the clean-up the two patch-cycle commands run after their updates
and before the warning. It runs as root only (they call it already root; the sudoers rule
does not admit it). It vacuums the journal to the cap `play-basic-configs.yml` sets
(`journald_system_max_use`, 500M by default), and prints each local writable filesystem's
free space once, with a loud warning, also journalled, for any under 10% free. A part that
fails is listed with the failed update steps; neither stops the shutdown or the reboot.
Container images are pruned by their own daily timer (`play-podman.yml`). It also reports
`/boot` against its floor (below), with a loud journalled warning when it is under it.

**The `/boot` floor.** No kernel is installed unless `/boot` has at least 1.5 times the
newest installed kernel set free. A set is one kernel version's `vmlinuz`, `initramfs`
(with its kdump image), `System.map` and `config` in `/boot`. Newest is by version order,
numeric per part as rpm orders versions (6.9 is older than 6.18). The newest set, not the
largest, because the next kernel is built the way the newest was: once `play-nvidia.yml`
omits nouveau, the newest set shrinks (about 93 MiB with a 60 MiB initramfs) while the older
sets keep their 163 MiB initramfs, and a floor sized by them would hold the kernel update
that would roll them off. The rescue image does not
count, because a kernel update never makes another. A `/boot` with no kernel set at all (no
`vmlinuz-<version>`: a UKI, ostree, a container) has no floor; the check notes that and
passes. Below the floor a kernel update is refused with a message naming the free space,
the floor and the newest set. No kernel is ever removed automatically: everything but the
kernel still updates with `dnf upgrade --exclude='kernel*'`, and for the kernel you free
`/boot` yourself (remove an old `kernel-core` version, never the running one) and update
again. The check is `update-only --boot-floor` (`src-go/internal/bootfloor`);
`update-only --newest-kernel` prints the newest set's version by the same rule. It guards in
two places:

- **Under every dnf5 transaction that brings in a kernel.** `play-basic-configs.yml`
  installs `libdnf5-plugin-actions` and
  `/etc/dnf/libdnf5-plugins/actions.d/fedora-desktop-boot-floor.actions`, a
  `pre_transaction` action on incoming `kernel-core` packages that runs the check. Its
  `stop=` line, or its failure under `raise_error=1`, aborts the transaction. That covers
  `dnf`, the `dnf` that `shutdown-with-update` runs, and any other libdnf5 program that
  loads plugins. **None of this is proven on a real host yet:** that the actions plugin
  honours `stop=` and `raise_error=1`, that the `kernel-core` filter matches, and whether
  PackageKit's DNF5 backend or GNOME Software's offline update load the plugin at all. Until
  a real kernel update has shown the `/boot` floor line, treat only `update-only` (which holds
  the kernel itself, below) as a guard. `boot_floor_hook: false` in `host_vars` makes `play-basic-configs.yml` remove the
  hook instead of writing it. That run is never blocked by the hook itself: the hook fires
  only on a transaction bringing in `kernel-core`, and none of that play's package tasks
  does.
- **In `update-only` itself.** Before its dnf upgrade it runs the same check. Below the
  floor, or when `/boot` cannot be read, it upgrades with `--exclude=kernel*` (every package
  named `kernel*`), so security fixes outside `/boot` still install. That deliberately holds
  back `kernel-headers` and `kernel-tools` too: they follow the kernel's version, and stay
  matched with the kernel that is installed. It warns loudly on
  stderr and in the journal on every such run, and lists the held-back kernel with the
  failed steps, so it exits 1, as for a failed step. `shutdown-with-update` has no check of
  its own: its bash is at its size ratchet, so it relies on the dnf hook.

On an NVIDIA laptop the floor is met by keeping nouveau out of the initramfs
([playbooks.md](playbooks.md#play-nvidiayml)).

### Winding the sessions down before a planned reboot

`ccy-sessions wind-down [--wait SECONDS] [--team TEAM]` compacts every live recorded session while its
prompt cache is still warm, so the restore after the reboot resumes each on a small summary
instead of reading its whole context cold (issue #290). For each session it waits for a
running turn to finish (it never interrupts one), gives an idle box a short settle so a
warning being typed in lands first, types `/compact`, and waits for the compaction to show in
the transcript. All of it is within one deadline (`--wait`, default 600 seconds). Nothing is
`/exit`ed, stopped or killed, and every record is kept: the reboot ends the sessions and the
restore brings them back.

It prints one line per live session: `COMPACTED`, `COMPACTED-AFTER-TURN` (it was in a turn
first), `NOT-FINISHED <why>` (the deadline came first, and it is left as it is),
`SKIPPED <why>` (no record, nothing since its last compaction, or claude not running in it)
or `FAILED <why>`. It exits 1 if any session is `NOT-FINISHED` or `FAILED`. The unattended
self-update cycle runs it after its warnings and reboots when it returns
([configuration.md](configuration.md#unattended-server-self-update)). The per-session step is
`sessclose`'s `Compact`, the same compaction `ccy --stop` and ccy-teams shutdown use, without
the `/exit`.

`--team TEAM` limits it to the live sessions whose record joins a seat of that teamchat team, and
lists only those. It is the machine's half of a team wind-down: the team's coordinator sends
`teamchat ping wind-down`, each seat tidies up and answers, and then this command compacts the
seats on its machine.

---

## The Security Model

CCY disables Claude Code's permission prompts. That is a deliberate trade: instead of
gating each action, the isolation bounds where the damage from any action can land.

**Threat model.** This design contains an agent's own mistakes and over-broad actions
inside a disposable filesystem boundary. It is **not** a sandbox against a deliberately
adversarial process, a container or kernel escape, or a prompt-injection or
supply-chain attack that exfiltrates the credentials it is given over the network. Those
risks are bounded and named below, not eliminated.

### What the container CAN reach

| Exposed                                 | How                                                                                                                                                                                                                     |
| --------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Your project directory                  | Bind-mounted read/write at `/workspace`                                                                                                                                                                                 |
| One or more SSH private keys            | Mounted **read-only** at `/root/.ssh/key_N` (individual keys, not all of `~/.ssh`)                                                                                                                                      |
| A Claude OAuth token                    | Environment variable — no credential files are mounted                                                                                                                                                                  |
| A GitHub token for `gh`                 | Environment variable, from your existing `gh` login                                                                                                                                                                     |
| Your git identity                       | A read-only copy of `~/.gitconfig`, to set `user.name` / `user.email`                                                                                                                                                   |
| Commit signing                          | Through an ssh-agent holding the session's SSH key; no key is copied in for it (Plan 00139)                                                                                                                             |
| Your Wayland or X11 display socket      | Mounted read-only and auto-detected, so the agent can open browser windows on your desktop and Ctrl+V can paste images ([container clipboard](features/container-clipboard.md))                                         |
| The host GPU render device              | `--device /dev/dri` — always attached, for accelerated browser rendering                                                                                                                                                |
| The network                             | The public internet, under the [network policy](#network-policy): the private and LAN ranges and the host itself are refused unless you allow them; optionally a named container network                                |
| The host machine's name                 | `CCY_HOST_HOSTNAME` — the container's own `HOSTNAME` is its container id, not the machine                                                                                                                               |
| The host's time zone                    | `TZ`, the host's IANA zone name (timedatectl, else the `/etc/localtime` link); the launch stops rather than run on UTC if neither gives one. An `export TZ=...` in `ccy.env` or `ccy.env.local` overrides it            |
| Anything you add via `CCY_EXTRA_MOUNTS` | Explicit opt-in — see [debug mounts](ccy-debug-mounts.md)                                                                                                                                                               |
| An agent team bus seat                  | Only when launched with `--teams`: each named seat's `member.json`, access token and pingbus state, in `.claude/ccy/pingbus/seats/<team>/<seat>/` inside the workspace (git-ignored), created on the host by the launch |
| The agent team bus address              | Only with `--teams`: the team's homeserver at its `base_url`, through the container's usual route (pasta), the host's dummy bus address ([protocol](agent-bus-protocol.md))                                             |

### What it CANNOT reach

| Not exposed                 | Why                                                                                                                             |
| --------------------------- | ------------------------------------------------------------------------------------------------------------------------------- |
| Your home directory         | Not mounted. Other projects, `~/Documents`, `~/.ssh` as a whole, browser profiles — invisible                                   |
| Desktop Claude Code's state | `~/.claude/` on the host is never read or modified; CCY's tokens live under `~/.claude-tokens/ccy/`                             |
| Root on the host            | Podman is rootless — the container's `root` is your unprivileged user in a user namespace, so files it creates are owned by you |
| The container/host boundary | No `--privileged`, no added capabilities, and no Docker/Podman socket is mounted                                                |
| The host system             | No host `systemctl`, no host package manager                                                                                    |

### What this means in practice

The realistic worst case is **damage to this project's working tree and git history**,
plus **anything your mounted SSH key and `gh` token can reach on GitHub** — which,
unless you use a project-scoped deploy key or token, is not limited to this one repo.

The residual risks worth naming honestly:

- **Your SSH key is in there** (read-only), and its push access is not limited to this
  repository. Use a dedicated key if that matters, or `--no-ssh` when you do not need
  git remote access. A project's own deploy key is the narrow choice: it reaches one
  repository. A forwarded agent (`--ssh-agent`) is the widest: every key it holds can be
  used to sign, for as long as the session lasts, and that container also runs without
  SELinux confinement. A key file your agent holds is forwarded alone, through CCY's
  one-key agent: only the selected keys can be used, though that container is unconfined too.
- **The session's SSH key also signs commits**, whenever your git config signs. The
  container signs through the agent that holds it: the container's own, for a key you
  chose at launch, or your forwarded one. So anything it signs is Verified as the account
  that key belongs to. Where a self-updating server trusts that key and follows the branch
  channel, a signed commit is a release that server will run as root once it is pushed:
  whoever can push and sign from the container can ship to it. On the default tags channel
  the same key must also sign a release tag, which the release command makes. Every launch prints the key it signs with
  (`✓ Commit signing: …`). A session with no SSH identity cannot sign, so with signing on
  it refuses to start. Whether signing is on is the project's own `commit.gpgsign` and
  `tag.gpgsign` where its `.git/config` sets them, else your `~/.gitconfig`'s.
- **With only a forwarded agent, the key follows the project's remotes.** The session
  signs with the key git on the host picks for the project, if the agent holds it. The
  project is writable from inside, so an agent that adds a `github.com-<alias>` remote gets
  that account's key at the next launch. All of them are your own keys, which is the trust
  this design accepts: a signature proves the commit came from you or your machine, not
  which of your agents made it. A `user.signingkey` set in the project's own config is
  refused outright.
- **Your Claude and GitHub tokens are live inside the container.** The
  [network policy](#network-policy) keeps the session off your LAN and the host, not off the
  public internet, so a misled or compromised agent process could still exfiltrate them,
  not merely misuse them locally.
- **Uncommitted work in the project can be destroyed.** Commit before long unattended
  runs.
- **The display socket is not confined the way the filesystem is.** A process with it
  can open windows and interact with your live desktop session while the container runs.

### SELinux-enforcing hosts

The container runs as `container_t`, which on an **Enforcing** host may not read files
labelled `user_home_t` (your project) or `ssh_home_t` (your keys). CCY decides once per launch,
from `getenforce` and the engine's own report, whether that applies:

- **Enforcing, Permissive (or unreadable):** the workspace is mounted with the shared relabel
  (`:z`, so a second session on the same project still reads it), the per-session config
  import with the private one, and key files are copied into an owner-only tmpfs directory
  under `$XDG_RUNTIME_DIR`, mounted `:Z,ro` and removed when CCY exits. Your own key file is
  never relabelled. The launch prints a `🔒 SELinux enforcing` (or `permissive`) line.
  A Permissive host refuses nothing, but without the relabel it logs an AVC denial for every
  read the container makes, which floods the audit log.
- **Disabled, or an engine that does not label:** nothing changes.

Not relabelled on such a host: the tracked [extra project mounts](#extra-mounts) (their
no-relabel rule stands) and the display sockets (a `connectto` to your compositor that no
file label permits). An Enforcing host makes them unreadable inside. A Permissive host still
lets them be read, but logs a denial for each access. A forwarded agent
(`--ssh-agent`) is the same shape and is why that flag disables labelling for its container.

**Entries podman cannot relabel.** Rootless podman may relabel only what you and your
container uids own. One entry owned by anyone else, typically root after something ran in the
project under `sudo`, fails the container on start (`lsetxattr … operation not permitted`). CCY
checks first. It names those entries and prints two commands: one lists them, and one gives
them to you with `sudo chown`. It then asks whether to run that fix now (`y/N`). Answering no,
or launching with no terminal to answer on, stops the launch without changing anything. A
directory you cannot open but your container uids own, such as a container's data directory, is
passed over, because podman can open it; a foreign entry inside one is the one kind the check
cannot see, and podman then stops with its own error. A session with a forwarded agent (`--ssh-agent`) runs
unlabelled, so its workspace is not relabelled or checked.

For projects where CCY should never run, or should only run on one machine, see
[allowed-hostnames](#3-allowed-hostnames--restricting-where-ccy-can-run).

---

## State and the `.claude/ccy/` Directory

Claude Code's **user-level** state — history, sessions, tasks, its own databases — is
redirected into `/workspace/.claude/ccy/` via the `/root/.claude` symlink. Because
`/workspace` is your project, that state is project-local: each project has its own
history and its own sessions.

**Project-level** Claude Code config — `settings.json`, `agents/`, `hooks/`, `commands/`
at the top of `.claude/` — lives directly in the bind-mounted project and is unaffected
by the symlink.

```
.claude/
├── ccy/
│   ├── Dockerfile           # TRACK — project container definition
│   ├── ccy.env              # TRACK — per-project CCY config (see below)
│   ├── ccy.env.local        # never tracked — this checkout's own overrides
│   ├── ccy.env.local.dist   # TRACK — written by ccy; template for ccy.env.local
│   ├── mounts               # TRACK — extra host binds, if used (see Extra Mounts)
│   ├── claude-supervise.py  # TRACK — vendored supervisor, if deployed
│   ├── allowed-hostnames    # TRACK — host restrictions, if used
│   ├── .gitignore           # generated; whitelists the tracked files above
│   ├── history.jsonl        # runtime state — not tracked
│   ├── sessions/ tasks/ …   # runtime state — not tracked
│   └── …
├── agents/                  # TRACK — custom subagents
├── hooks/ commands/         # TRACK — hooks and slash commands
└── settings.json            # runtime preferences
```

CCY generates `.claude/ccy/.gitignore` so runtime state stays out of git while the
handful of files that *should* be shared with your team are whitelisted.

It also enforces this: if any file under `.claude/ccy/` **other than** the known-safe
whitelist (`.gitignore`, `Dockerfile`, `allowed-hostnames`, `ccy.env`,
`ccy.env.local.dist`, `mounts`, `claude-supervise*`) is tracked in git, CCY prints a security alert and **refuses to
start** until you untrack it. Session history and token metadata committed by accident
are exactly what this catches.

### Permissions — this state is plaintext

Everything above is stored **unencrypted**. Anthropic documents this directly: session
files are not encrypted at rest and OS file permissions are their only protection
([Plaintext storage](https://code.claude.com/docs/en/claude-directory)). The material is
sensitive in practice — full conversation transcripts, verbatim copies of files Claude
read before editing them (`file-history/`), shell snapshots, and every prompt you have
typed (`history.jsonl`, which Claude Code's retention sweep never deletes).

CCY therefore does two things, and both are needed:

- **`umask 077` inside the container**, so every file Claude Code creates is owner-only
  from the start. Without it the default `022` leaves all of the above readable by every
  local user.
- **A repair pass on every launch** over the whole project `.claude/` tree, clearing group
  and other permissions from anything that has them. Owner bits are left alone, so
  executables keep working, and symlinks are skipped.

The repair is **not** a one-off migration, and must not be removed once the umask has
shipped. **A umask governs creates and retro-fixes nothing**, so every file written before
one shipped keeps the mode it was born with. The hooks daemon is the worked example: until
daemon 3.53.0 it called `os.umask(0)` when it daemonized — overwriting its own umask
rather than inheriting the container's — and created essentially everything under
`.claude/hooks-daemon/untracked/` world-writable (`0666`, directories `0777`), including
the verdict log, captured hook payloads, the per-session sidecars and the PID file. Daemon
3.53.0 sets `umask 0o077` instead, so *new* artefacts are owner-only; the ones already on
disk keep `0666` until something tightens them. List them with
`.claude/hooks-daemon/bin/hooks-daemon check-permissions` (`--fix` tightens them) — CCY's
repair pass catches them on the next launch regardless, which is exactly why it stays.

(The daemon's transcript archiver was removed in 3.53.0, so
`.claude/hooks-daemon/untracked/transcripts/` is no longer written to. An existing copy is
left in place by the upgrade and is safe to delete: the archives were copies of Claude
Code's own transcripts, which remain at `~/.claude/projects/<project-slug>/<session-id>.jsonl`
on the same storage — deleting the copies loses nothing that the originals do not still
hold.)

This protects against another local user reading your state, and against a copy of the
project tree leaking it — `.gitignore` stops git, but does nothing for `rsync`, `restic`,
`borg`, Dropbox or Syncthing, and `.claude/ccy/` sits **inside** the working tree. It does
**not** protect against anything running as you. If an attacker has code execution under
your account while a session is live, they read this state exactly as Claude Code does.
For that threat the answer is to keep secrets out of the context in the first place, and
to shorten retention (`cleanupPeriodDays`), not file permissions.

---

## Tokens

CCY authenticates with **long-lived OAuth tokens** (`sk-ant-oat01-…`), the same kind used
in GitHub Actions. `ccy --create-token` drives Claude Code's own `claude setup-token`
flow for you and saves the result — you never need to run `setup-token` by hand.

Tokens are stored in a pool completely separate from desktop Claude Code:

```
~/.claude-tokens/ccy/tokens/NAME.YYYY-MM-DD.token
```

The expiry date is in the filename, so the launcher checks it before every session and
forces a renewal when a token is expired or expiring today.

```bash
ccy --create-token           # create and name a new token
ccy --list-tokens            # list tokens and expiry dates
ccy --token-usage            # each token's usage limits (--json for scripts)
ccy --token work             # use a specific named token for this session
ccy --update-token=work      # replace one (e.g. invalidated before expiry)
ccy --export-token           # interactive: pick token(s) to export
ccy --export-token work      # export a specific token
```

`--create-token` and `--update-token` only make a token and start no session: they skip
Quick Launch and any team, ask at most for the SSH key the GitHub setup needs, and end by
naming the token and how to launch with it (`ccy --token NAME`). Neither
takes `--teams`, and only one of them is given at a time.

Named tokens let you keep separate Claude accounts for separate contexts — a personal
account and a work account, say — and pick per project or per session.

### Seeing usage limits before you pick

When several accounts are in play, the useful question at selection time is *which one
still has headroom*. The token menu answers it on request:

```
  1) work     (expires: 2026-11-02)
  2) personal (expires: 2026-12-14)

  u) Show usage limits (costs 1 small API call per account)
```

Press `u` and the menu redraws with a bar per limit — green, orange or red by how much is
used — and the reset time in plain words:

```
  1) work       expires 2026-11-02
       5-hour limit   ███░░░░░░░░░░░░░░░░░   15%   resets in 2 hours
       weekly limit   ███░░░░░░░░░░░░░░░░░   15%   resets in 4 days
       binding limit: 5-hour limit

  2) personal   expires 2026-12-14
       5-hour limit   ██░░░░░░░░░░░░░░░░░░   12%   resets in 2 hours
       weekly limit   ███████████░░░░░░░░░   57%   resets in 44 hours
       binding limit: 5-hour limit
```

A figure that is non-zero but rounds to zero shows `<1%` rather than `0%`, so the display
never claims an account is untouched when it is merely barely touched.

**What `binding limit` does and does not tell you.** It is the API's own
`-representative-claim` header, reported rather than inferred — ccy does not work it out
by comparing the two percentages. That distinction matters because the two can disagree:
account 2 above is at 57% weekly against 12% for five hours, and the API still names the
5-hour bucket. So this line is **not** "the limit you are closest to". Read it as the
bucket the API considers governing, and read the bars for how much is left.

It is also the answer to a question the bars cannot settle on their own. The weekly
buckets are **per-model**, and the probe deliberately uses Haiku; a claim naming
`weekly limit (Opus)` or `weekly limit (Sonnet)` therefore tells you the weekly figure
shown above it is not the allowance being reported against. Unknown bucket names print
verbatim rather than being dropped, so a bucket the API adds later is visible instead of
silently missing.

**The menu never fetches every account by itself, and the reason is the cost.** These
figures are only available as rate-limit headers on a real API response, so reading them
means making a genuine billed request per account — one that consumes a sliver of the very
allowance it reports. So the whole view is a keypress; a launch reads only the one token it
is about to start on (below). The request uses Haiku with a one-character prompt, and the
weekly buckets are per-model, so it does not touch your Opus or Sonnet allowances.

The result is cached for 15 minutes, so pressing `u` again in the same sitting costs
nothing. An account that cannot be read says so on its own row and the others still
render. Set `CCY_TOKEN_USAGE=0` to remove the option entirely.

**The utilisation scale, and why it is worth knowing about.** The API expresses
utilisation as a fraction (`0`–`1`) and documents that nowhere. ccy shipped briefly with
the other reading, so a real 41% arrived as `0.41`, rendered as 0.41%, and displayed as
`<1%` — on every account, for a week. The `<1%` guard above, which exists so the display
never claims an account is untouched, was quietly doing all the work.

It was settled by measurement rather than argument, and it cost nothing: the cache stores
values exactly as the API sent them, so the raw numbers were already on disk from a fetch
already paid for. Eight samples across four accounts, every one between `0.04` and `0.41`.
Read as fractions those are ordinary mid-week figures; read as percentages the same four
accounts had used a twentieth of one percent of their allowances.

That is strong evidence rather than proof — no sample above `1` has been observed, and one
would settle it outright. So the assumption **announces itself if it is wrong**: a raw
value the assumed scale cannot produce (above `1` under `fraction`, above `100` under
`percent`) prints `SCALE MISMATCH` naming the value and the switch, instead of clamping
the bar to full and showing a confident wrong number. That guard is the point — the
original error was invisible *by construction*, because a bar clamped to 100% looks
exactly like a healthy one.

```bash
CCY_USAGE_DEBUG=1 ccy       # each line also shows the raw value the API sent
CCY_USAGE_SCALE=percent ccy # override, if the API ever changes to 0-100
```

Nothing else in the display depends on it, and the switch applies to values already
cached — flipping it costs no extra request.

### No session on a token with no usage left

Before a session starts, ccy reads the usage of the token it is about to use: the one
`--token` names, the one a Quick Launch replays when you answer `Y`, and the one you pick
in the menu. If its 5-hour or 7-day limit is used up, it is refused before anything
starts, with one line saying which limit and when it clears:

```
✗ No usage left on token work: 7-day limit used up; clears Fri 20:53, in 3d 8h. ccy will not start a session on it.
```

Then the token menu opens so you can pick another. A used-up token stays listed, marked
`✗ no usage left: ...` from the usage cache (so drawing the menu sends nothing); picking it
again is refused the same way, and three refused or invalid picks end the launch (exit 1).
A token created or renewed from the menu is checked too: usage is per account, so a new
token on a used-up account stops the launch. A launch nobody attends (`--headless`, a
session restore, a restart, or no terminal) has no one to pick, so it stops with exit 1 and
the same line; a restart also names the session to resume by hand.

The check costs one small request for that token, unless it was read in the last 15
minutes. **If the usage cannot be read** (offline, `CCY_TOKEN_USAGE=0`, the API sent no
figures, an odd file in the token pool, or a token file that is not the one its name
launches with), ccy says it could not
check and starts anyway: the figures only forecast a refusal the API makes itself on the
first request, and blocking on a missing forecast would stop work the API would allow. A
known used-up limit is different: that refusal is certain until the reset. A fault on this
machine (no curl, a bad `CCY_USAGE_*` setting, an unwritable usage cache) stops the launch
and names it. The check is the `_ccy-token-usable` command (from `play-claude-yolo.yml`); if
it is missing, ccy stops and names the play. The host `cc` launcher shares the menu but does
not run the check. `cc --token NAME` starts on that pool token with no menu, as
`ccy --token NAME` does; a missing or expired token stops it with the fix. The session's record
keeps `--token NAME`, so a restore asks nothing, and `ccy-sessions declare --name cc-NAME` writes
such a record.

### Moving sessions off a used-up token: the failover timer

`play-claude-yolo.yml` installs `_ccy-session-token-failover` (from the pinned release) and
enables the user timer that runs it once a minute with `ccy-sessions failover enable`; ccy owns
the units' text, so the play deploys no copy. Two `host_vars` switches:

| Variable                        | Default | Effect                                                                           |
| ------------------------------- | ------- | -------------------------------------------------------------------------------- |
| `ccy_token_failover`            | off     | `true` enables and starts the timer; off stops and removes it                    |
| `ccy_token_failover_retire_old` | off     | `true` stops and removes the old failover script and units from earlier installs |

Do not declare `ccy_token_failover: true` on any host until a pinned ccy release moves a session
only after compacting it (lts-agentic-ccy#196): the release's failover moves one without. Its
`ccy-sessions restore` also enables the timer itself on a host that has token lists, so the play's
off state holds only until the next restore; that is for ccy to gate, not this play.

`ccy_token_failover_interval` is gone: the play refuses a host that still declares it, whether or
not `ccy_token_failover` is set, since the release's timer would ignore it. Remove it from
`host_vars`.

Never two timers: the play refuses to start the new timer while the old one is enabled or
running, and `ccy_token_failover_retire_old` needs `ccy_token_failover` too (retiring with no
replacement would leave no failover). Retiring stops the old timer first and waits for a run in
progress to finish. Leave the retire switch off while another repository's play still installs
the old names; then retire the old timer there first.

### Telling the coordinator of a stuck screen: the screen watch

`play-claude-yolo.yml` installs `_ccy-session-screen-watch` (from the pinned release) and enables
its user unit with `ccy-sessions screen-watch enable`, so a team's coordinator is told once when a
session has sat on a dialog, a prompt or a limit screen. It is off by default for now:
`ccy_screen_watch: true` in `host_vars` enables it, and the commit that pins a teamchat with the
`notice` verb flips the default to on. A second run of the play changes nothing. The release needs
tmux 3.2 or newer on the host, and the play refuses an older one.

The detector tells a coordinator through `teamchat notice`, so `ccy-sessions screen-watch enable`
refuses a host whose teamchat has no such verb. Where `ccy_screen_watch` is true, the play asks
`teamchat help notice` first and fails with the reason (the missing verb and the teamchat release
needed) when it fails, never skipping the unit. A play run before teamchat is installed fails the
same way; run it again after.

### Reading usage without the menu: `ccy --token-usage`

The same figures, for a script or a quick look, with no menu, terminal, repository or
container:

```
$ ccy --token-usage
personal   expires 2027-10-10
       usage unavailable — this token was not authorised to read it

work       expires 2027-10-10
       5-hour limit   ███████░░░░░░░░░░░░░  34%   resets in 4 hours (2026-10-10 13:13 UTC)
       weekly limit   ██░░░░░░░░░░░░░░░░░░   8%   resets in 6 days (2026-10-16 09:13 UTC)
       binding limit: 5-hour limit
       warning: shadows a later file of this name, which ccy never uses: remove the one you do not want
       shadowed: work.2028-02-22.token is never used; ccy --token work launches with work.2027-10-10.token
```

The bars are the token menu's: on a terminal the filled part is green below 50%, orange below
85% and red from there, and `NO_COLOR` or output that is not a terminal leaves out the colour.

`ccy --token-usage --json` prints one JSON object instead; `ccy --help` lists every key.
`--token-usage` must be the first option, and `--json` is the only one it takes. Given later
on the command line it is refused: with exit 64 inside a repository, and outside one by the
repository check every launch makes first.

- **It costs what `u` costs**: one small billed request per account, and the same
  15-minute cache, so running it twice in a row sends nothing the second time.
- **Percentages are the menu's**, normalised to 0-100 under `CCY_USAGE_SCALE`. A value the
  scale cannot produce is reported as `null` with a `SCALE MISMATCH` warning, never as a
  number.
- **One entry per token name.** When a name has two files (an old token and its renewal),
  the entry is the earliest-dated file, because that is the one `ccy --token NAME` launches
  with. The other is listed as `shadowed` and is never sent. An expired token, or a file with
  no date in its name, is reported as unavailable and is not sent either. When the file a
  launch uses is expired and a later one is not, the entry carries a `SHADOWED RENEWAL`
  warning naming the file to remove, and `ccy --token NAME` warns too whenever a name has
  more than one dated file.
- **Exit status**: 0 when at least one token's usage was read; 1 when none was (no tokens,
  every one unavailable, `CCY_TOKEN_USAGE=0`, no curl), with the reason in the JSON's
  `error`, or on stderr for the bars; 64 on any other option. A token that cannot be read on its own is
  `"status": "unavailable"` with a `reason`, and does not fail the command. Something it
  cannot read safely (a setting it refuses, a token curl's arguments would hold, a pool or
  cache entry that is not a plain file) is exit 1 with one line naming it, and nothing on stdout.

`ccy` is a shell alias, which a script does not see. From a script, cron job or systemd
unit, call the launcher by its path: `/var/local/claude-yolo/claude-yolo --token-usage --json`.

`--export-token` writes a self-contained import script, so you can move a token onto a
second workstation without repeating the `setup-token` browser flow there.

Pasting it writes `NAME.DATE.token`. If the target already holds other dated files of that
name, it lists them and asks whether to remove them (default no), because a launch uses the
earliest-dated file, so an old one shadows the token just imported. It only ever removes
`NAME.YYYY-MM-DD.token` files of that exact name, and says which. With no terminal to ask,
it keeps them. To answer in advance, export `CCY_TOKEN_IMPORT_REMOVE_OTHERS=1` (remove) or
`=0` (keep) before pasting; any other value stops the import before it writes anything.

**`~/.claude/` on the host is never touched.** Desktop Claude Code and CCY do not share
credentials or state.

---

## opencode

`ccy --opencode` (or `-oc`) runs [opencode](https://github.com/anomalyco/opencode), the
open-source terminal coding agent, in the container instead of Claude Code. Everything else is
an ordinary ccy session: tmux, mounts, tokens, the firewall and the session record. It is not
brought back after a reboot (`ccy-sessions restore` skips it): it has no Claude conversation to
resume, and opencode keeps its history inside the container, so it is gone when the session
ends. The image pins opencode (its Dockerfile's
`OPENCODE_VERSION`, checked by sha256 at build) and starts it as `opencode --auto`: as with
Claude Code's `--dangerously-skip-permissions`, the container is the isolation. ccy's other
arguments go to opencode unchecked (`--model provider/model`), and `--prompt` becomes
opencode's `--prompt`. Give a message only with `--prompt`: opencode reads a bare word as its
project directory, so a bare first word (`ccy -oc "fix it"`) is refused, and a later one is
opencode's to read. A Quick Launch's saved team is not taken, and is kept for the next launch.

opencode cannot use the Claude login. It needs a model provider key, which you add once as a file
in `~/.claude-tokens/ccy/provider-keys/` (the play makes the directory, empty), named for the variable opencode reads it from
(`ANTHROPIC_API_KEY`, `OPENROUTER_API_KEY`, ...), holding the key on one line, mode 0600. Which
provider is yours to choose. Each key is handed by name to that session's container only, never
exported. With no key, or a file there that is not one, the launch stops before anything starts.

An opencode session is on no agent team and has no supervisor, so `--teams`, `--supervise`,
`--headless` and the session limits are refused with it. `--debug`'s third layer is Claude
Code's own `--debug` and does nothing for opencode, though the chooser still ticks it; the CCY
and entrypoint layers apply as usual. Claude Code's ctrl+z guard is the
supervisor's; for opencode the image unbinds its suspend key instead (`/etc/opencode/tui.json`).
The image's `/etc/opencode/opencode.json` turns sharing off. opencode is in the `claude-yolo`
image's base stage, but the play builds only `claude-yolo:latest`: a project whose Dockerfile
builds `FROM claude-yolo:base` has no opencode until `ccy --rebuild` is run there. opencode reads the project's `CLAUDE.md`
and `.claude/skills/` when there is no `AGENTS.md`; moving projects to `AGENTS.md` is later work
([Plan 00215](../CLAUDE/Plan/00215-opencode-install-and-agent-bus-member/PLAN.md)).

## Command Reference

Run `ccy --help` for the authoritative list — it also prints Claude Code's own help from
inside the image. Flags not listed here (`--resume`, `--model`, …) are Claude Code's and
are forwarded unchanged.

### Session

| Flag                         | Effect                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| ---------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `ccy`                        | Start a session in the current directory                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| `ccy "task"`                 | Start an interactive session with an opening instruction                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| `--prompt "text"`            | Start with a preseeded prompt                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| `--headless`                 | Run non-interactively — requires `--prompt` (not the positional form). With no launch-choice flag it takes the saved Quick Launch choices (never the saved team) without asking, or is refused when there are none (no saved network is the default `podman` network, never `--no-network`); a key that needs a passphrase is refused unless your ssh-agent holds it (`ssh-add` it; that one key is then forwarded)                                                                       |
| `--teams` or `--teams T[,…]` | Put this session in agent team bus teams, one seat per team: bare, the one team this checkout has seats in, else choose the teams from a list with their descriptions; a team alone (`--teams dev-team`) on teamchat takes this checkout's seat in it and resumes its conversation, adds one when there is none, and asks in words only when two seats have a conversation or a seat is held (see [the agent team bus](#--teams--the-agent-team-bus)); without it a session is in no team |
| `--supervise`                | Wrap `claude` in the in-container supervisor                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `--opencode`, `-oc`          | Run opencode instead of Claude Code (see [opencode](#opencode))                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `--no-restore`               | Do not bring this session back after a reboot (see [restore](#sessions-survive-a-reboot))                                                                                                                                                                                                                                                                                                                                                                                                 |
| `--top`                      | Container manager: list and stop running CCY containers                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `--build-lock`               | Show the image build in progress (a launch waits for another's build of the same image) and stop a hung one after asking                                                                                                                                                                                                                                                                                                                                                                  |
| `ccy-sessions`               | Separate command: every CCY tmux session with its CPU, network, token and SSH key, attach or end one; `--list` prints the table; `reboot --in N` warns them and reboots; `restore` brings them back                                                                                                                                                                                                                                                                                       |
| `--debug`                    | Interactive debug-layer selection (CCY, entrypoint, Claude Code)                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `--`                         | End of CCY options; everything after is forwarded raw to `claude`                                                                                                                                                                                                                                                                                                                                                                                                                         |

### Image and updates

| Flag                      | Effect                                                     |
| ------------------------- | ---------------------------------------------------------- |
| `--rebuild`               | Full clean rebuild (always builds without cache)           |
| `--rebuild=claude`        | Fast: npm-update Claude Code in the base image only        |
| `--rebuild=project`       | npm update **and** rebuild the project image               |
| `--custom`                | Create/edit a project Dockerfile from a template           |
| `--custom-docker`         | AI-guided Dockerfile creation                              |
| `--disable-custom-docker` | Skip the project image — useful to fix a broken Dockerfile |

### Auth, SSH and network

| Flag                 | Effect                                                                       |
| -------------------- | ---------------------------------------------------------------------------- |
| `--token NAME`       | Use a specific named token                                                   |
| `--create-token`     | Create a new named token                                                     |
| `--update-token=N`   | Replace an existing named token                                              |
| `--list-tokens`      | List tokens with expiry                                                      |
| `--token-usage`      | Print each token's usage limits and exit; `--json` for scripts               |
| `--export-token`     | Export token(s) as a portable import script                                  |
| `--ssh-key PATH`     | Mount a specific key (repeatable); one your agent holds is forwarded instead |
| `--ssh-agent`        | Forward the session's ssh-agent (SELinux labelling off)                      |
| `--no-ssh`           | Mount no key (git push will not work; with signing on, the launch refuses)   |
| `--github-443`       | Route GitHub SSH over `ssh.github.com:443` when port 22 is blocked           |
| `--network NET`      | Auto-connect to a container network on launch                                |
| `--no-network`       | Skip network auto-detection                                                  |
| `--connect [NET]`    | Connect an already-running container to a network                            |
| `--disconnect [NET]` | Disconnect a running container from a network, so no later launch rejoins it |

### Engine and policy

| Flag              | Effect                                                             |
| ----------------- | ------------------------------------------------------------------ |
| `--engine ENGINE` | `podman` (default) or `docker`                                     |
| `--prevent`       | Disable CCY for this project (writes `never` to allowed-hostnames) |
| `--version`, `-v` | Show the CCY version                                               |
| `--help`, `-h`    | Full help                                                          |

### Container limits

Every container ccy runs is started with one limit set, never the engine's defaults: the
session, the in-place Claude Code update's `npm install`, `--create-token`'s `setup-token`, the
token check, and the `claude --help` / `--version` and network probes, whether the bash or the
Go front runs them. `ccc` runs its containers with the same set.

| Flag                           | Value                                             | Why                                                     |
| ------------------------------ | ------------------------------------------------- | ------------------------------------------------------- |
| `--cgroup-parent agents.slice` | the user slice the play installs                  | caps every ccy container together                       |
| `--pids-limit`                 | `CCY_PIDS_LIMIT`, default `16384`                 | a fork bomb stops at the container                      |
| `--memory`                     | `CCY_MEMORY_MAX`, default the slice's `MemoryMax` | one runaway session cannot take the desktop's memory    |
| `--memory-reservation`         | 2 GiB below `--memory`, or half where less        | on cgroup v2 it is `memory.low` (below), not a throttle |

| Variable         | CCY default             | Takes                                                                                      |
| ---------------- | ----------------------- | ------------------------------------------------------------------------------------------ |
| `CCY_PIDS_LIMIT` | `16384`                 | a whole number from 256 to 32768                                                           |
| `CCY_MEMORY_MAX` | the slice's `MemoryMax` | bytes, or a number with `k`, `m` or `g`; from `2048m` to the machine's RAM, else warned of |

**The slice.** `play-claude-yolo.yml` installs `~/.config/systemd/user/agents.slice`. Its
`MemoryMax` caps all containers together and is also each container's default cap: the
launcher reads it from the unit, so one setting serves every launch path, the restore unit
included. The play works it out at deploy time (`helpers/agents_slice/core.py`) from the RAM and
what the machine keeps outside the slice:

| Host_vars setting                   | Default  | Effect                                                                                                                        |
| ----------------------------------- | -------- | ----------------------------------------------------------------------------------------------------------------------------- |
| `provisioning_profile`              | detected | `desktop` keeps 16 GiB for GNOME Shell and the owner's apps; `server` keeps 2 GiB for the system                              |
| `ccy_agents_slice_reserve_mb`       | unset    | MiB kept outside the slice on this host, in place of the profile's 16 GiB or 2 GiB                                            |
| `ccy_agents_slice_extra_reserve_mb` | `0`      | MiB more kept, for work outside the slice (a database, LXC containers); it comes off the default, the 4 GiB fallback included |
| `ccy_agents_slice_memory_max_mb`    | unset    | the slice's `MemoryMax` as given, over everything above                                                                       |

`provisioning_profile` is the repository's one desktop-or-server switch: `desktop` where
`systemctl get-default` is `graphical.target`, else `server` ([architecture.md](architecture.md));
set it in host_vars only where that detection is wrong (it decides every play's scope); to
change only the slice's reserve, set `ccy_agents_slice_reserve_mb`. The default is the RAM less
the reserve; where that leaves under 4 GiB (a desktop under 20 GiB, a server under 6 GiB)
it is 4 GiB, or three quarters of the RAM where that is less, so it never shrinks as the RAM
grows; then the extra reserve comes off. On a headless 26 GiB machine that is 23.4 GiB, where a
desktop's reserve would leave 9.4 GiB. `MemoryHigh` is 1 GiB below, or a quarter below on a
slice under 4 GiB. Past `MemoryHigh` the kernel throttles the
slice; at `MemoryMax` it kills inside the slice only, so the desktop keeps its share. The play refuses a max under 2048 MiB or over the RAM as its
first task, before it installs anything. A launch is refused on a host without the unit or with
no `MemoryMax=<n>M` line in it, naming the play: the slice would cap nothing. So is a
`CCY_MEMORY_MAX` that is not a size (`0`, `max`, `8gb`): it cannot turn the cap off. A cap out
of bounds (the slice's `MemoryMax` or `CCY_MEMORY_MAX`) never blocks a launch: one under the
2048 MiB floor is raised to it, and one over the RAM is used as it is (it caps nothing until the
RAM grows, as a ballooning VM's RAM moves under a fixed cap). Each prints a warning on stderr
naming the setting and the play; the slice still caps every container together. Where
`MemTotal` cannot be read from `/proc/meminfo`, the cap is set as usual and only its check
against the RAM is skipped, with a warning. Docker (rootless) gets the same flags; the slice is
the user manager's.

**systemd-oomd.** Fedora's default has systemd-oomd kill on memory pressure anywhere in
`user@UID.service` (50% for 20 s), choosing the leaf cgroup with the highest reclaim rate: a
desktop app as readily as a container, and the slice's throttle is pressure that counts there.
`play-systemd-user-tweaks.yml` turns that off with a system drop-in for `user@.service`
(`50-no-memory-pressure-kill.conf`). That does not reach the slices inside the user manager:
Fedora's user-level `/usr/lib/systemd/user/slice.d/10-oomd-per-slice-defaults.conf` gives each of
them the pressure kill at 80% for 20 s, which killed whole ccy containers. `play-claude-yolo.yml`
installs a `[Slice]` drop-in of the same name, `ManagedOOMMemoryPressure=auto`, in
`~/.config/systemd/user/` under `-.slice.d` (the manager's root slice, which `oomctl` lists as
`user@UID.service`), `agents.slice.d` and `agents-.slice.d` (every `agents-*.slice`), and reads
each value back from the live manager. ccy makes no pods: every container is a scope directly in
`agents.slice`. `app.slice` and `session.slice` keep Fedora's setting for now. The swap-based
kill and the kernel's OOM killer stay.

**`--memory-reservation`.** crun writes it to `memory.low` on cgroup v2: a protection from
reclaim, not a soft cap. Inside `agents.slice`, which sets no `MemoryLow`, it protects nothing;
the throttle is the slice's `MemoryHigh`.

**Pids.** A pid in the pids cgroup is a thread. A test fixture that recursed into itself inside a
session climbed from 40 to 2048 tasks in about ten seconds, and podman's default of 2048 stopped
it there. Busy sessions were seen with `pids.peak` at 1160 and 1503; with memory capped
separately, 16384 leaves room for heavy builds while a runaway still stops. Every session at its
cap together should stay under the user slice's own task limit; how many fit:

```bash
echo $(( $(systemctl show "user-$(id -u).slice" -p TasksMax --value) / ${CCY_PIDS_LIMIT:-16384} ))
```

(`TasksMax` is by default 33% of the kernel's task limit; `infinity` means the slice has none.)

**Overrides.** Neither limit can be turned off: 0, -1, `max`, out-of-range and malformed values
stop the run before anything starts, `ccy --version` and `ccy --help` included. Export a variable
on the host before launching to override it for that launch; the launcher hands both to the
session's tmux pane and starts tmux without them, so they reach that session only. A project's
`ccy.env` cannot set them (it is read inside the container). A session restored after a reboot
or restarted by `ccy-teams` takes them from its own environment, normally unset. Image builds
are not given the limits.

**Running sessions** keep the cgroup and limits they started with until relaunched; `podman update` cannot move a running container into the slice.

The setting lives in `lib/container-limits.bash` (the Go copy, `src-go/internal/ccylimits`, is
tested against it). The rules that hold every ccy run to the whole set:
[ccy-container-default-pids-limit](../CLAUDE/QA.md#ccy-container-default-pids-limit) (bash) and
[project_container_pids_limit](../CLAUDE/GoProjectRules.md#project_container_pids_limit) (Go).

**Team seats resume their conversation.** A plain `ccy --teams <team>` finds this checkout's
seat by itself and resumes the conversation it recorded (`.claude/ccy/seat-conversations/`,
written by the launch and at the session's end; `ccy-teams seats conversation <team>` prints
it). `--fresh` starts a new one on purpose. With none to name the launch exits 64 saying why,
with the repair (`ccy-teams seats conversation <team> --set <id>`) and `--fresh`. A seat taken
by `ccy --teams <team>` or a bare `--teams` that was never used starts fresh by itself, and ccy-teams' Start a ccy session adds
`--fresh` when the seat it starts was never used in that checkout. `--resume <id>` other than the
record needs `--rebind`; claude's `-c`/`--continue` is refused (it would resume the checkout's
newest conversation, maybe another seat's), naming the plain form. A bare
`ccy --resume --teams <team>` is Claude Code's picker, as before. See
[ccy-changelog.md](ccy-changelog.md) 3.124.45. A host `cc --teams` session's end records its
seats too, as host ones whose transcript is in the host's Claude home, so the seat rows, the pick
and `ccy-sessions restore` show when a host seat last ran and its first prompt. A plain
`cc --teams <team>` resumes that conversation, run in the same directory, by itself, and says so;
`cc --teams <team> --fresh` starts a new one, and a record it cannot resume is refused, naming
`cc --teams <team> --resume <id>` and `--fresh` (issue 444). `seats conversation` answers for a
host `cc` seat too, by the launcher its record names; with no seat record (a session killed
before its end wrote one) it asks the session records under both launchers, takes the one that
names a conversation, refuses when both do, and gives the ways on for each launcher it could not
tell apart.

`ccy-teams seats recent`, run in a checkout, lists its seats of both kinds that last ran there,
newest first, in words, and resumes the one you pick with its own launcher (`ccy` or `cc`) and
its recorded conversation. A seat a session holds is not started again: it shows its re-attach,
or its restore when the session is not running. It is the way back to a host `cc` seat after a
reboot, which `ccy-sessions restore` does not start.

To see a session's use against its limits, from the host:

```bash
podman exec <container> cat /sys/fs/cgroup/pids.current /sys/fs/cgroup/pids.max /sys/fs/cgroup/memory.current /sys/fs/cgroup/memory.max | cat
```

Nothing warns yet when a session climbs. The tool for it is `container-watch`, which already
finds every container's cgroup. Proposed: a finding on a fast climb in `pids.current` (for
example 500 tasks within 5 seconds), on `pids.current` past about 80% of `pids.max`, or on a
refused fork counted in `pids.events`, naming the deepest chain of processes running the same
command; and an advisory when `pids.peak` passed 80%. It belongs in the Go port of
`container-watch`.

### Claude Code environment CCY sets

CCY forwards a few Claude Code environment defaults into the container. Each uses the
`${VAR:-default}` idiom, so exporting the variable on the host before launching overrides
it; a project `ccy.env` that sets it explicitly overrides both, because the entrypoint
sources that file after this environment is forwarded.

| Variable                                             | CCY default | Why                                                                                                                         |
| ---------------------------------------------------- | ----------- | --------------------------------------------------------------------------------------------------------------------------- |
| `CLAUDE_CODE_EXPERIMENTAL_AGENT_TEAMS`               | `1`         | Enables the agent-teams features CCY sessions use                                                                           |
| `CLAUDE_CODE_AUTO_COMPACT_WINDOW`                    | `600000`    | Caps session size before auto-compaction; not set when the project names its own `autoCompactWindow` (see below)            |
| `CLAUDE_CODE_DISABLE_MOUSE_CLICKS`                   | `1`         | A click never answers a prompt or picks a menu item; host `cc` sets the same default                                        |
| `CLAUDE_CODE_EVEN_MORE_DANGEROUSLY_SKIP_PERMISSIONS` | `1`         | Always set; drops the critical-path `rm` prompt. ccy only: the container is the isolation boundary, host `cc` never sets it |
| `MAX_THINKING_TOKENS`                                | *(unset)*   | Forwarded only if you export it; CCY does not impose a value                                                                |
| `TERM` / `COLORTERM`                                 | inherited   | Falls back to `xterm` / `truecolor` if unset on the host                                                                    |
| `FORCE_COLOR`                                        | `1`         | Keeps colour output intact inside the container                                                                             |

CCY deliberately sets **no** sub-agent fan-out limits — the section below explains why.

#### `CLAUDE_CODE_AUTO_COMPACT_WINDOW` — the auto-compact ceiling

The value is in tokens, and CCY sets it as **`600000` — full digits, no `k` suffix**.

That is not cosmetic. **The environment variable has no suffix handling at all.** It is read
by a generic numeric helper — the same one behind `BASH_MAX_OUTPUT_LENGTH` — which accepts a
plain integer, scientific notation (`6e5`) or group-separated digits, and otherwise falls
through to `parseInt`. So `600k` parses as `600`. The resolver then floors the result at
100,000 and caps it at 1,000,000.

CCY 3.58.0 shipped `600k` and therefore ran every session at **100,000 tokens**, not
600,000. The floor is what made that survivable and thus easy to miss: a session with a
100k ceiling boots, works, and merely compacts far more often than it should.

The `auto`/`500k`/`200`-means-thousands grammar is real, but it belongs to the
`/autocompact` command and the `--autocompact` flag. This page previously presented that
grammar as the variable's own and called `600k`, `600000` and `600` "the same figure" — one
code path's rule applied to another, and the launcher default was written on top of it. Use
digits, and do not tidy the suffix back in.

Verified against the shipped CLI (2.1.274) rather than a documentation page, because the
binary can be re-extracted and a page cannot: the resolver is `zv`, the parser chain is
`tZ` → `zl`, and the floor constant is `Z1e=1e5`.

Upstream recommends `auto`, which defers to the model's own context window and so caps
nothing; CCY's 600,000 is a deliberate cost ceiling for the 1M-context models this workflow
runs. The effective threshold is `min(this value, the model's context window)`.

The environment variable beats Claude Code's `autoCompactWindow` setting, so it is not always
set. ccy, `cc` and `ccc` decide the same way (`internal/compactwindow`), and each launch
prints the window in force and where it came from:

| Situation                                                                                        | Window                                                          |
| ------------------------------------------------------------------------------------------------ | --------------------------------------------------------------- |
| `CLAUDE_CODE_AUTO_COMPACT_WINDOW` exported where ccy or `cc` is run                              | That value, passed on                                           |
| The project's `.claude/settings.local.json` or `.claude/settings.json` names `autoCompactWindow` | Nothing is exported, so Claude Code applies the project's value |
| Neither                                                                                          | `600000`                                                        |

`settings.local.json` is read over `settings.json`, as Claude Code reads them. A settings file
that is not a JSON object stops the launch, naming it. In ccy, an `export` in the project's
[`ccy.env`](#2-ccyenv--per-project-environment) still wins over all three, because the
entrypoint sources it after this environment is in place; the launch line says so when the file
names the variable.

### Sub-agent limits in long unattended sessions

Long autonomous sessions delegate heavily: QA runners, parallel triage sweeps, read-only
code archaeology. Three separate Claude Code dials govern that fan-out, and only two of
them still exist:

| Dial                                    | Default | Can it be turned off?                    | Status                                       |
| --------------------------------------- | ------- | ---------------------------------------- | -------------------------------------------- |
| `CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS`  | `20`    | No — adjustable only                     | Live (v2.1.217+)                             |
| `CLAUDE_CODE_MAX_SUBAGENT_SPAWN_DEPTH`  | `3`     | No — `1` disables *nesting*, not the cap | Live (v2.1.219+ default; `1` in 2.1.217–218) |
| `CLAUDE_CODE_MAX_SUBAGENTS_PER_SESSION` | —       | n/a                                      | **Removed in v2.1.224 — now a no-op**        |

The third one was the problem dial. Between v2.1.212 and v2.1.223 it capped the
*cumulative lifetime* count of sub-agents a session could ever spawn at 200 — not how many
ran at once. A session that delegated steadily for hours accumulated 200 spawns doing
ordinary work, hit the wall mid-task, and could not delegate again for the rest of its
life; the work fell back into the driver's own expensive context. `/clear` reset the budget,
which is no help to an unattended session whose whole value is its accumulated context.

Anthropic removed it in v2.1.224: *"Removed the 200-subagent-per-session spawn cap;
long-running sessions no longer refuse new agents (concurrency and depth limits still
apply)."* CCY tracks Claude Code `@latest`, so CCY sessions are past that version and the
variable does nothing — do not set it.

The two surviving dials are the ones worth tuning, and both are the right *kind* of guard:
concurrency protects CPU, memory and API rate limits at any instant, and depth bounds
recursive fan-out. Neither penalises a session simply for living a long time. Raise the
concurrency cap per project if your box can take it:

```bash
# .claude/ccy/ccy.env
export CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS=32
```

One sibling cap of the *old* design is still live: `CLAUDE_CODE_MAX_WEB_SEARCHES_PER_SESSION`
(default 200) is a cumulative session-lifetime count of WebSearch calls, raisable to any
value but not disableable. A research-heavy unattended session can exhaust it the same way.

---

## Per-Project Configuration

Three tracked files in `.claude/ccy/` shape how CCY behaves for a project. Commit them so
your whole team gets the same environment.

### 1. `Dockerfile` — project-specific tools

The base image ships a general-purpose toolset and nothing else — see
[what's included](containerization.md#custom-dockerfiles). Ansible and semgrep were
removed from it in image 2.33 after they leaked into every client project; a project
that runs playbooks or pattern QA declares them in its own Dockerfile. When your
project needs more (Ansible, a specific Python version, Go, PHP, a database client),
add `.claude/ccy/Dockerfile`:

```bash
ccy --custom          # pick a template (Ansible / Go / generic)
ccy --custom-docker   # AI-guided: Claude inspects the project and proposes tools
```

The image is cached as `claude-yolo:<project-name>` and rebuilt automatically when the
Dockerfile changes. The full workflow, templates and cache-mount patterns are documented
in [containerization.md](containerization.md#custom-dockerfiles).

### 2. `ccy.env` — per-project environment

Sourced by the entrypoint **inside the container**, immediately before `claude` runs:

```bash
# .claude/ccy/ccy.env
export CCY_CLAUDE_WRAPPER="${CCY_CLAUDE_WRAPPER:-/workspace/.claude/ccy/claude-supervise.py --arm --}"
```

Two properties matter:

- **It is never sourced on the host.** A project's `ccy.env` cannot execute host code —
  cloning an untrusted repo does not hand it your host shell.
- **Host settings win.** The `${VAR:-default}` idiom means a value set on the host, or by
  `ccy --supervise`, overrides the project default; an empty value falls through to the
  project's.

**`ccy.env.local` — this checkout only.** An untracked `.claude/ccy/ccy.env.local` is
sourced the same way, right after `ccy.env`, so its values win over the project's and it can
read them. Put a setting there that belongs to one machine or one person and must not be
committed. The generated `.gitignore` already ignores it. Use `export`, as in `ccy.env`.

An install's `ccy.env.local` is placed by that install's own infrastructure-as-code, not by
hand and not by an agent working in the checkout. Inside the container it is mounted
read-only, so a session cannot change it. Its first line names the template version
it was based on: `# based on ccy.env.local.dist version N`.

`ccy.env.local.dist` beside it is ccy's tracked template. ccy writes it on every launch:
a commented list of what an install might set there, starting with the hooks daemon's host
role (`HOOKS_DAEMON_HOSTNAME`). Commit it and never edit it, because ccy rewrites it. It is
never sourced and never holds secrets. Its first line carries its version. When that
version is newer than the one a checkout's `ccy.env.local` was based on, or the local file
names no version, the launch prints a warning. Compare the two files and update
`ccy.env.local` where its IaC places it. A dist written by a newer ccy on another machine is
left alone, with a warning that this machine's ccy is older.

#### Overriding the auto-compact window

A project that wants a different ceiling than CCY's `600000` default says so here:

```bash
# .claude/ccy/ccy.env
export CLAUDE_CODE_AUTO_COMPACT_WINDOW=1000000
```

**Plain digits, here too.** This example read `1M` until it was noticed that `1M` parses to
`1` and is then floored to 100,000 — the identical bug the section above documents, sitting
in the page that documents it, in the one snippet a reader would copy. `1M` works for the
`/autocompact` command; it does not work here.

The `export` is load-bearing. The entrypoint sources this file and then `exec`s `claude`, so
a bare `CLAUDE_CODE_AUTO_COMPACT_WINDOW=1000000` sets a shell variable that never reaches the
process that reads it. The project's value wins because the file is sourced after the
launcher's forwarded environment is already in place.

#### `--teams` — the agent team bus

A session is in an agent team bus team only when its launch names it, with one seat in
each team; a plain `ccy` is in none. Nothing in `ccy.env` or `ccy.env.local` chooses a team:
the container refuses to start when either sets, changes or unsets any `TEAMCHAT_*`
variable, naming each one. The image carries no v1 kit (Plan 00282): a launch on a v1 team is
refused, naming `--teams` over the team's v2 (teamchat) successor. pingbus checks references at GitHub with the session's own gh
login, which the container sets up at start; it reads no credential variable.

```bash
ccy --teams                                  # choose teams from a list, with descriptions (Tab marks several)
ccy --teams dev-team                         # this checkout's seat in the team
ccy --teams dev-team,other-team              # several teams; quote a list written with spaces
```

Bare `--teams` takes the one team this checkout has seats in, when there is exactly one;
otherwise it opens the shared chooser (`ccy-teams choose-teams`), which `cc --teams` uses
too, on agent-bus and on teamchat teams alike ([A cc session](agent-bus.md#a-cc-session)). It lists every team on the machine with a description of what it is for, covering teams
first, and a row to create a team; Tab marks several, and each marked team gets its own seat
question, so one session can be on several teams. Choosing a team that does not cover this
checkout widens its scope to the repository only when you answer yes. The launch ends with a
block naming each team with its seat, role and description, and the status line shows
`👥 A,B` in any checkout: the member kit makes `pingbus-status-line` (Go, no Python per refresh) the session's status
line, which prints the checkout's own status line first (see
[A session's status line](agent-bus.md#a-sessions-status-line)). The chooser's rules are step 3 of
[Getting started in agent-bus.md](agent-bus.md#getting-started).

On a terminal, a team named alone that this machine does not have is asked about first, in
the chooser: create it now (the create wizard, with the name you typed), choose one of this
machine's teams instead, start the rest of the list without it, or start nothing. The
launcher then checks the resolved list on the host (`agent-bus seat check`, exit 64 for a
malformed list, 78 for a team whose homeserver is not running on this machine) before
anything else runs; with no terminal that check refuses the list at once. For a team named
alone it then takes this checkout's seat in the team, and asks only for a genuine choice
([seats in agent-bus.md](agent-bus.md#a-ccy-session-seats)). ccy says the handle before it
takes the seat, and the chosen seats go into the launch's arguments. With several teams, every question is headed by its team and
its place in the sequence (`New session › Team 2 of 3: <team> · step 1/2 Seat`). For a seat that exists it then asks the seat's role: keep it
(the default), make it the coordinator of a team that has none, or, for the coordinator, stop
it being one. A team has one coordinator, so on a team that has one the choice is a takeover,
"Replace the coordinator, <current> (running): it becomes a worker...", whose question names
the current coordinator, says whether it is running and that it loses the role, and starts on
No. `ccy-teams session add --role=coordinator` and `session role` ask the same two ways, and
with no terminal (or with `--yes`) a takeover needs `--demote-current`. Sudo runs only when
the role changes, and the role is kept in
the team record, so the Quick Launch that reuses the seat brings it back and shows it in its
summary. At a terminal, Quick Launch is one summary of the token, key, network and every team's
seat and role: Enter launches with all of them, and a line picked changes only that one (a team
whose seat is now held, whose scope no longer covers the checkout or whose role changed is
marked and must be answered). Without a terminal it is the Y/n prompt: it reuses the seat only when you answer yes to that summary (end of input
is not a yes): a headless launch, a launch with no terminal and a restore take the saved token,
keys and network but never the saved team, and the summary shows their team as none. A restore
takes `--teams` from the session's own registry record instead, so a restored team session
keeps its team and a session launched without one restores without one. A seat that is new joins as a worker. A launch with nobody to answer (headless, no terminal, a
restore, a restart) must name the seat, and is refused (64) otherwise. On a teamchat (v2) team
a headless or terminal-less launch is refused (78) unless the session was declared with
`ccy-sessions declare` and started with `ccy-sessions restore`: the seat sweep releases the seat
of a session with no record, and only a launch at a terminal writes one. Just before the container starts, `agent-bus seat take` creates any seat that does
not exist yet (one `sudo agent-bus add-member`; a headless launch, a restore or a restart
uses only sudo's cached credential) and refuses a seat another session holds (75). The
seats go into the session's desired membership (below); its entrypoint claims every seat,
puts `pingbus` on `PATH` and starts `claude` with the bus plugin. A restart or a restore
comes back in the same seats.

**The bus kit in every session, and `--no-bus`** (Plan 00203). A session started in ccy's
tmux (one `ccy-sessions` lists) carries the agent team bus kit even with no `--teams`, so it
can be put in a team later without a relaunch. The launch writes the session's desired
membership (its seats, or none) through `ccy-teams internal membership-init` into
`$XDG_RUNTIME_DIR/ccy/membership/<session>/`, a directory only your own tools write, and
mounts it read-only at `/run/ccy/membership` (relabelled per session on SELinux), with
`PINGBUS_MEMBERSHIP=/run/ccy/membership`. On no team the kit is idle: every hook and the status
line stay in the shell, no Python runs, and the session shows its own status line. Claude
Code reads `crossSessionInbound` only at start, so it is decided at launch: a session launched
with a seat accepts it (its inbox socket, `$XDG_RUNTIME_DIR/cc-socks/<pid>.sock` on the
container's own filesystem, lets the watcher wake it; anything running in that container could
use it too); a session launched on no team refuses it. Claude Code binds that socket in every
session, so refusing is what keeps anything in the container from writing a turn into it, and a
`--settings` value outranks the user's settings, which the session could change. Putting such a session in a team relaunches it once,
resumed in the same tmux session (Plan 00203 M3); later changes need no relaunch. A settings
file ccy cannot read the status line from is named at launch, and the session then shows
Claude Code's own status line with no bus segment. `ccy --no-bus` leaves the kit out entirely
(no plugin, no settings, no mount; `PINGBUS_MEMBERSHIP=off`) and cannot be combined with a
team. A plain session and a `--no-bus` one both accept no inbound; they differ by the mount,
the plugin (its hooks end in the shell), the status line wrapper and, later, the seat keeper
process. A `ccy`
run in a plain terminal has no session name: without `--teams` it carries no kit, and with
`--teams` its membership is named after its container and cannot be changed while it runs (on
a teamchat team it is refused, 78, having no session record). `agent-bus` came from the v1 play, now removed (Plan 00282). Seats, their
names and their reuse are in [agent-bus.md](agent-bus.md); the protocol is in
[agent-bus-protocol.md](agent-bus-protocol.md).

#### `CCY_CHILD_CLAUDE` — let a session spawn child `claude` processes

Off unless a project asks for it:

```bash
# .claude/ccy/ccy.env
export CCY_CHILD_CLAUDE=1
export CCY_CHILD_CLAUDE_MAX_DEPTH=1   # optional; a child may not spawn its own child
```

The wrapper counts nesting in `CCY_CHILD_CLAUDE_DEPTH`, which it sets itself and which a
caller should never need to touch. The parent session is depth 0; a child is depth 1; the
wrapper refuses once the count reaches the maximum. It is an accident guard against a
runaway recursive fan-out, not a control — the counter is an ordinary variable.

Claude Code strips `CLAUDE_CODE_OAUTH_TOKEN` from the environment it gives Bash
subprocesses, so a child `claude` launched from an agent's shell answers `Not logged in`.
With this flag set, the entrypoint puts a `ccy-claude` wrapper on `PATH` that reattaches
the session's own credential, plus a `child-claude` skill telling the agent the capability
exists and when the `Agent` tool is the better choice.

Arguments pass through to `claude` verbatim. The wrapper injects nothing — no model, no
settings file, and deliberately no `--dangerously-skip-permissions`.

Removing the line genuinely turns it off: the entrypoint deletes the skill it installed.
That step matters because `/root/.claude` is a symlink to `/workspace/.claude/ccy`, so
session state persists across containers and a stale skill would otherwise linger.

**This adds no security boundary and does not claim one.** Inside CCY the agent already
runs as root and the token is already in PID 1's environment, so the credential scrub is
accident prevention rather than a control. The design goal was to add no new exposure
surface: no copy on disk, none in a command line, none in an inherited variable. Two
easier designs were rejected for failing that test. Putting the token in `settings.json`'s
`env` key writes a live credential into the host-mounted project tree, and aliasing it to
a variable name Claude Code does not scrub exposes it to every command in the session.
The full threat model, the seven invariants and their executable gate were worked out in
Plan 00092; find it by number under `CLAUDE/Plan/`, wherever the plan lifecycle has moved
it.

#### `AGENT_BROWSER_IDLE_TIMEOUT_MS` — how long an abandoned browser lingers

The image sets this to five minutes. Each browser command runs its own daemon that shuts
itself down after that much inactivity; upstream's default is an hour, which meant a
headed Chrome window an agent opened and forgot stayed on your desktop for an hour.

```bash
# .claude/ccy/ccy.env — only if someone will be watching a headed session that long
export AGENT_BROWSER_IDLE_TIMEOUT_MS=900000
```

This is the safety net, not the cleanup. The `browsing` skill requires the agent to close
every session it opens in the same command chain that finishes the task, and to check
`<command> session list` is empty for every mode it used before reporting done. Which
command that is: [Browser mode is always an explicit choice](#browser-mode-is-always-an-explicit-choice).

The timer is per session, so it cannot stop an agent that keeps starting new ones. That
is what the [session cap](#one-open-session-per-browser-command) is for.

#### `CCY_BROWSER_MAX_SESSIONS` — how many browser sessions may be open at once

Default `1`, per browser command. Raise it only for work that genuinely needs two
browsers side by side, such as a two-user flow:

```bash
# .claude/ccy/ccy.env
export CCY_BROWSER_MAX_SESSIONS=2
```

It must be a whole number of at least 1. With any other value, empty included, every
browser command fails until it is fixed, even one reusing an open session. `close`,
`session list` and `skills` still work.

### 3. `allowed-hostnames` — restricting where CCY can run

Optional. If the file does not exist, CCY runs anywhere. If it exists, the current
hostname must match an entry or CCY exits.

```bash
ccy --prevent                                          # disable CCY here entirely (writes 'never')
echo "$(hostname)" >> .claude/ccy/allowed-hostnames    # allow this machine
echo "build-server-*" >> .claude/ccy/allowed-hostnames # globs are supported
rm .claude/ccy/allowed-hostnames                       # remove the restriction
```

`*` alone allows any host (documents intent without blocking); `never` alone disables CCY
unconditionally. Comments (`#`) and blank lines are ignored.

---

## The Supervisor

This is the piece that turns CCY from "a safe sandbox" into something that can run long,
unattended sessions — and it is the least obvious part of the system, because it is
supplied by the [hooks daemon](https://github.com/Edmonds-Commerce-Limited/claude-code-hooks-daemon)
rather than by CCY itself.

### The problem it solves

A long Claude Code session eventually fills its context window. Historically that meant a
session degraded or stalled until a human noticed and ran `/compact`. If you are running
an agent overnight or across a large refactor, "until a human notices" is the weak link.

### What it does

`claude-supervise.py` is a standalone, stdlib-only **PTY supervisor**. CCY exec's it
instead of `claude`, and it spawns `claude` on a pseudo-terminal, forwarding
stdin/stdout and window resizes transparently — you cannot tell it is there.

From that position it does two useful things:

1. **Automatic compaction.** On each idle poll it reads the context sidecar — a small
   status file the hooks daemon writes recording how much of the session's context
   budget is left. When that status goes **red** while the session is idle, it injects
   `/compact` and then `continue`. The session is compacted and resumed instead of
   stalling. This is best-effort and bounded by a cooldown and an injection cap; once
   the cap is exhausted the session still needs a human.
2. **Terminal-key guarding.** `Ctrl+Z` (SUSP) is stripped from forwarded input, and
   `SIGTSTP`/`SIGQUIT` are swallowed if ever delivered. `Ctrl+C` deliberately still
   works. Since CCY 3.42.0 this is the **only** ctrl+z defence — see
   [ctrl+z and the supervisor](#ctrlz-and-the-supervisor).

It is deliberately dependency-free — it imports nothing from the hooks daemon and runs
under the container's system `python3` (or, through the daemon's newer `claude-supervise`
launcher, the first Python 3.11+ it finds) — so a broken hooks-daemon venv cannot break
every `ccy` launch.

### Turning it on

**Per project (recommended).** This requires the hooks daemon to already be installed in
the project (see `.claude/hooks-daemon/CLAUDE/LLM-INSTALL.md`, or the `hooks-daemon`
skill). It is driven by `.claude/hooks-daemon.yaml`:

```yaml
ccy:
  deploy_supervisor: true
```

| Value      | Behaviour                                                                                        |
| ---------- | ------------------------------------------------------------------------------------------------ |
| `true`     | On install/upgrade, deploy `claude-supervise.py` into `.claude/ccy/` and **arm** it              |
| *(absent)* | Same as `true` — deploys and arms. Not a safe no-op; the daemon recommends setting it explicitly |
| `false`    | Never deploy or arm (the only real opt-out)                                                      |

Arming means writing a `CCY_CLAUDE_WRAPPER` export into `ccy.env`. It is idempotent and
respects you — an existing `CCY_CLAUDE_WRAPPER` (set *or* commented out to disable) is
left alone.

**It is already on.** Since CCY 3.43.0 the entrypoint enables the supervisor by default
whenever the project has one at `.claude/ccy/claude-supervise.py` — you do not have to
ask for it. That default is **unarmed**: the ctrl+z guard runs, and the compaction
trigger injects a harmless visible marker rather than a real `/compact`.

Automatic compaction is the part you opt into, because it changes what a session does:

```bash
ccy --supervise      # force it on and ARMED for this launch
```

or per project, which is what `deploy_supervisor: true` writes into `ccy.env`, and which
outranks the in-container default:

```bash
export CCY_CLAUDE_WRAPPER="/workspace/.claude/ccy/claude-supervise.py --arm --"
```

Daemon releases after 3.68.0 write `/workspace/.claude/ccy/claude-supervise --arm --`
instead: a shell launcher that picks a Python 3.11+ and execs the `.py` beside it.

**Opting out.**

```bash
ccy --no-supervise   # or: CCY_NO_SUPERVISOR=1 ccy
```

This runs `claude` unwrapped — no auto-compaction **and no ctrl+z guard**, so ctrl+z can
freeze the session. It also sets aside a wrapper the project's `ccy.env` or `ccy.env.local`
arms (since CCY 3.86.1), and says so at launch. See [ctrl+z and the supervisor](#ctrlz-and-the-supervisor).

**Host `cc` sessions run it too.** `cc` starts an interactive session under the checkout's
supervisor, armed: `.claude/ccy/claude-supervise --arm --` (or `python3 .claude/ccy/claude-supervise.py --arm --` where the daemon's launcher is not there), so a
`cc` session compacts on the hooks daemon's signal and guards ctrl+z as a `ccy` session
does. It is always armed: the host never reads a project's `ccy.env`, so a project's
`--dry-run` choice applies to `ccy` only. The supervisor is the checkout's own code running
on the host before claude's trust prompt, so `cc` runs it only in a folder Claude Code has
already been told to trust; in a new checkout the first `cc` says so and runs unsupervised,
and the next one, after the prompt is accepted, is supervised. A supervisor that does not
parse fails the launch, as it does for `ccy`. The same `CCY_NO_SUPERVISOR=1 cc` opts out,
and a checkout with no supervisor gets the same one-line notice. A `claude` that `cc-claude`
runs without a terminal (a captured `claude -p`) is never wrapped.

**If the supervisor is missing or broken.** A project with no
`.claude/ccy/claude-supervise.py` gets a one-line notice at launch saying ctrl+z is
unguarded — absence is normal, but silence there would read as "protected". A supervisor
that does not parse **fails the launch** rather than quietly running unwrapped; the error
names the file and tells you to use `--no-supervise` if you need a session right now.

### Dry-run vs armed

The supervisor takes a mode flag:

| Mode        | Behaviour                                                                                                                                    |
| ----------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| `--dry-run` | The script's own default. Injects a harmless **visible marker** instead of compacting — lets you confirm the trigger path fires as expected. |
| `--arm`     | Injects the real `/compact` (and `continue`).                                                                                                |

**Note the asymmetry:** although `--dry-run` is the script's default, the per-project
deploy writes an **already-armed** line, so a project set up via `deploy_supervisor`
starts in `--arm`, not dry-run. To watch the harmless marker first, edit
`.claude/ccy/ccy.env` and swap `--arm` for `--dry-run` before your first session, then
switch back once you have seen it fire.

### Keeping it healthy

The daemon's `ccy_supervisor_integrity` check runs at session start and warns — never
blocks — about brick-risky setups: a missing or non-executable `claude-supervise.py`, a
git-ignored supervisor that teammates will not receive, `deploy_supervisor: false` while
the supervisor is armed (which silently freezes it at a stale version), or a running
supervisor older than the one now on disk. Act on those warnings — a supervisor that
fails to start prevents the session from starting at all.

---

## Networking

When your agent needs to reach your app's database or services, attach the container to
the same network:

```bash
ccy --network myproject_default   # attach at launch
ccy --no-network                  # skip auto-detection entirely
ccy --connect                     # interactive: attach an already-running container
ccy --connect myproject_default   # attach a running container to a specific network
ccy --disconnect                  # pick a network to detach a running container from
ccy --disconnect myproject_default   # detach it, and stop later launches reconnecting
```

CCY auto-detects a project compose network and offers it, and can start the compose
services if they are not already up. `--connect` is run from a *second* terminal while a
session is live — useful when you realise mid-session that the agent needs database
access.

`--connect` also saves the network as the project's **default**, and every later plain
`ccy` in that project connects to it again. It says so when it saves one. So a wrong
`--connect` outlives the session: `--no-network` skips the default for one launch only,
and `--network` at launch does not replace it.

A network comes back on a later launch from three places:

- the saved default, which `--connect` writes;
- the Quick Launch configuration's `LAST_NETWORK`, written by every launch onto a network.
  A plain `ccy` offers it, default Yes, and a session restore takes it without asking.
- a session's restore record, which keeps `--network NET` for the restore after a reboot.

`--disconnect` is the undo, run from a second terminal like `--connect`:

- With no name, it lists the project networks the running container(s) are on and asks
  which to detach. The engine's default network is not offered, since detaching it cuts
  the session's own internet access.
- It detaches the network from every running container of the project that is on it.
- It then clears the network from all three places, wherever it is named. A saved default
  naming another network stays, and is named. Afterwards a plain `ccy`, or a restore, only
  offers the network if auto-detection finds it, and asks first.
- **It never detaches a container's last network.** A session launched with `--network NET`, or from a saved default, is on `NET` alone, so detaching it would cut the session
  off entirely, the Claude API included. That detach is refused and no container is
  changed, but `NET` is still cleared from all three places. The session stays on `NET`
  until it ends; to get it off, end it and start it again with a plain `ccy` or
  `ccy --no-network`.
- With no container running, `ccy --disconnect NET` clears `NET` wherever it is saved. A
  bare `ccy --disconnect` names the saved default and asks `[y/N]` on the terminal before
  clearing it. Enter, a no, or no terminal keeps it; with no terminal it says to name the
  network instead.
- If the container engine cannot list its containers or networks, nothing is changed and
  the engine's error is shown. That goes for `--connect` too.

### Network policy

Every session runs under a network policy (Plan 00232), held as an nftables table in the
container's own network namespace by `_ccy-network-policy` (a Go binary from
`src-go/cmd/ccy-network-policy` that only ccy calls, built by `play-claude-yolo.yml`, which also installs
`nftables`). It is applied from the host after the container is created and before its first
instruction runs, read back, and nothing inside the container can change it.

- **By default** the session reaches the public internet and is refused the private and LAN
  ranges (10/8, 172.16/12, 192.168/16, 100.64/10, 169.254/16, fe80::/10, fc00::/7) and every
  address of the host itself. A refused connection fails at once ("No route to host"). IPv6
  neighbour discovery to link-local addresses still passes, so a link-local IPv6 gateway
  (`--no-network`'s pasta) keeps working.
- **Always open**: loopback, the container's own nameservers, the agent team bus address, and
  every project network the session joins (`--network`, the saved default, `--connect`).
  Other ccy sessions on the shared `podman` network stay refused. `--connect` and
  `--disconnect` join or leave the networks of the project they run in only, then refresh
  every live session's policy, in every project: each is recomputed from that session's own
  networks, so a session whose networks did not change keeps the same allow set. A
  `Network policy of <session> refreshed` line for another project's session is that, and
  changes nothing.
- **Widening it** is the owner's, on the host: `ccy --network-policy-file`, run in the
  checkout, prints the checkout's policy file (under `~/.config/claude-yolo/network/`, which
  no container sees). It holds `CCY_NETWORK_ALLOW=<entries>` lines and `#` comments; a
  `CCY_NETWORK_ALLOW` set in the host shell adds to it for one launch. An entry is an address,
  a prefix or a host name (resolved on the host at launch), any of them with `:port`
  (`[addr]:port` for IPv6), `lxc` for the LXC dev sites in the host's `/etc/hosts`, or `off`
  for no policy at all. Anything else, or a name that does not resolve, stops the launch.
- **The session is told.** A `CCY NETWORK POLICY` block is added to Claude Code's system
  prompt, and the same text is mounted read-only at `/run/ccy/network-policy`, so the agent
  knows what is refused and how the owner can open it.
- **Where it cannot be held** (the Docker engine, or no `nft` on the host) the session runs
  unprotected with a warning, and is told so; `off` runs it unprotected on the owner's word.
  If the policy cannot be applied or read back, the container is removed and the launch stops,
  naming the way out: `CCY_NETWORK_ALLOW=off` in the policy file or the host shell.
- `_ccy-network-policy` missing from `~/.local/bin` stops the launch: run `play-claude-yolo.yml`.

---

## Container Labels

From **CCY 3.40.0** every session container is labelled at launch, so host-side tooling
can find and group sessions without parsing container names:

| Label          | Value                                               |
| -------------- | --------------------------------------------------- |
| `ccy`          | always `true`                                       |
| `ccy-project`  | the project directory name                          |
| `ccy-github`   | the GitHub account this session is authenticated as |
| `ccy-token`    | the stored Anthropic token label you picked         |
| `ccy-ssh-keys` | the mounted SSH key basenames, space-separated      |
| `ccy-session`  | the session's name, as `ccy-sessions` lists it      |

`ccy-github`, `ccy-token` and `ccy-ssh-keys` are `none` when the axis does not apply, so "no
GitHub identity" is stated rather than looking like an unlabelled container. `ccy-session` is
only on a session started in ccy's tmux (from CCY 3.99.0): it is the host's map from a session
to its container. A `ccy` run from a shell inside another session (an agent's command there)
is not that session: it gets no `ccy-session` label and writes no session's record (from CCY
3.99.4.2). The `ccy-seats` label of earlier versions is gone; a podman label cannot
change while the container runs, and Plan 00203's hot control changes a session's seats while
it runs.

Do **not** use the image's `claude-yolo-version` label to find sessions. Image labels are
inherited by anything built FROM the CCY image, so it identifies a lineage, not a session
— a throwaway `podman run <ccy-image> …` carries it too. The run-time labels above cannot
be inherited.

```bash
podman ps --filter label=ccy=true                       # every live session
podman ps --filter label=ccy-github=<gh-username>       # …for one GitHub account
podfreeze freeze --github <gh-username>                 # freeze them all at once
```

`podfreeze` (see [playbooks.md](playbooks.md#play-podfreezeyml)) is the intended consumer.
Nothing inside the container reads these labels, so they change no session behaviour.

---

## SSH and GitHub

On launch you pick which SSH identity the container gets. A key file is mounted read-only
at `/root/.ssh/key_N`, and CCY resolves the matching GitHub account and token so `gh` works
inside the container. Three sources are offered:

- **`~/.ssh/github_<alias>` account keys**, written by `play-github-cli-multi.yml`. Each
  has a `gh-token-<alias>` function, which CCY uses to check each key's push access to the
  project's remote. When any key has it, the menu first offers only those keys; `a` lists
  every identity, including the two sources below, and choosing one there that is not
  confirmed to push asks for a `y` first. When no key can push (a new repository, say),
  every identity is offered from the start.
- **The project remote's own key.** When the remote is `git@<alias>:owner/repo.git`, CCY
  asks `ssh -G <alias>` what your `~/.ssh/config` binds the alias to. If that is GitHub,
  the alias's `IdentityFile` is the project's key — typically a per-repository **deploy
  key** on a box provisioned with no GitHub account at all. CCY hands the container a
  matching `Host <alias>` stanza and pins the alias's endpoint, so the remote URL works
  inside unchanged. With no `github_` key and no agent, that key is selected without a
  prompt. A deploy key authenticates as `owner/repo`, not as a user: it can fetch, and
  push only if it was registered read/write, and it never stands in for a `gh` login — the
  container's `gh` still needs a token, which such a box takes from an exported
  `GH_TOKEN`.
- **The session's ssh-agent** (`--ssh-agent`, or the menu row that appears whenever
  `ssh-add -l` lists a key, behind `a` when an account key can push). Logged in over `ssh -A`, that is your own agent from your own
  machine: pushes authenticate as you, and nothing is persisted on the box. See the
  SELinux note below. The container can use **every** key the agent holds, not only the one
  you wanted. When the agent already holds a `github_` account key (matched by fingerprint),
  the menu marks that key and the agent row as unlocked. With no push-verified key and no
  remote key to steer by, that agent is the default.

**A key file with no prompt.** A key file asks for its passphrase on the host and again in
the container. When `SSH_ASKPASS` names an executable (the program `ssh-add` itself would
run) and exactly one encrypted key file is selected, CCY asks that program once, in
`ssh-add`'s own words (`Enter passphrase for <key>:`), and uses the answer for both
unlocks. The container gets that one key file, read-only, and keeps its SELinux
confinement, which the agent route cannot. The answer is held in an owner-only file on the
runtime directory until it has been copied where it is needed, and is never in argv or the
environment. If the program is a gpg-backed one, CCY names the terminal (`GPG_TTY`) for it.
Several keys, a passphrase-less key, a forwarded agent, a launch with no terminal or a
program that gives no answer fall back to the ordinary prompt.

**Key files your ssh-agent already holds: those keys alone, from the agent** (Plan 00163).
When a selected key file needs a passphrase and the session's agent (`ssh-add -l`) holds a
key with the same fingerprint, CCY does not mount the file. It starts its **one-key agent**,
a socket of its own in front of your agent that lists and signs with the selected keys only,
and refuses everything else: adding, removing or locking keys, every other key the agent
holds, and agent extensions. That socket is mounted where `--ssh-agent` mounts the whole
agent, so the launch asks for no passphrase, headless and restarted launches included, and
git in the container pushes and signs commits with those keys. Selected keys with no
passphrase are mounted as files beside it. This happens only when it leaves no selected key
needing a passphrase, and never beside `--ssh-agent`; otherwise every file is unlocked as
before. The launch says so in one line. Quick Launch and session records still name the key
files, and every launch checks the agent afresh: load the key with `ssh-add ~/.ssh/<key>`
before launching. The fingerprint is read from the key file itself (an OpenSSH private key
keeps its public half unencrypted); a `.pub` beside it that names a different key stops the
key being matched at all. The one-key agent lives in an owner-only directory on the runtime
directory and stops with the launcher. Like `--ssh-agent`, it runs the container with
SELinux labelling disabled (below).

```bash
ccy --ssh-key ~/.ssh/<key>   # specific key file (repeatable)
ccy --ssh-agent              # forward the session's ssh-agent
ccy --no-ssh                 # no key: no push, and no signing (refused while signing is on)
ccy --github-443             # tunnel GitHub SSH over port 443
```

**`--ssh-agent` disables SELinux labelling for that container.** On an Enforcing host the
container's `container_t` domain may not connect to a socket served by an unconfined
process, and relabelling the socket file does not change that, so the socket can only be
used with `--security-opt label=disable`. CCY says so in a launch banner. The mount
namespace still limits the container to what is mounted; what is given up is the
type-enforcement layer on those paths. With an agent forwarded, the entrypoint starts no
agent of its own and never runs `ssh-add` — a mounted key file is wired by `IdentityFile`
instead, so nothing is ever loaded into your agent.

**A forwarded agent lasts exactly as long as the SSH session that forwarded it.** sshd
creates the socket inside that session and removes it on disconnect; a reconnect gets a new
socket at a new path. A container launched with `--ssh-agent` and left running under tmux
keeps `gh` (the token is stored inside the container at start) but loses every SSH push the
moment you disconnect, and does not get it back on reconnect. `--ssh-agent` is for attended
work; a session that must push unattended needs a key that lives on the box (a deploy key
registered read/write, or an account key).

`--github-443` is for networks that block outbound port 22 — it routes Git-over-SSH via
`ssh.github.com:443`. You can also enable it host-wide with `export GITHUB_SSH_443=1`
before launching; CCY inherits that and shows it in the launch banner, and falls back to
443 automatically when port 22 fails. Full background:
[github-ssh-over-443.md](github-ssh-over-443.md).

For juggling several GitHub identities, see
[github-multi-account.md](github-multi-account.md).

---

## Extra Mounts

Two ways to bind host paths that are not part of the checkout into a session. Both
are decided on the host before the container exists, which is why neither can live in
`ccy.env`: that file is sourced in-container, after the mounts are fixed.

### Per project: the tracked `.claude/ccy/mounts` file

For a bind the project always needs, such as a Drive folder served by an rclone FUSE
mount, declare it once and commit it. One bind per line, `#` comments allowed:

```
# <host-src>:<container-dst>[:ro|rw]     default rw
~/mnt/<drive-folder>:/ccy/mnt/<drive-folder>
/srv/datasets:/ccy/datasets:ro
```

`~/` or `$HOME/` may start the host path. Nothing else is expanded, so a line cannot
run code or read other variables. Symlinks inside the checkout do not work for this:
the link is carried into the container, its target is not.

Because the file is tracked, a clone declares binds of the cloner's host paths, and a
session writes its own checkout, so a container could widen the binds of its next launch.
So every line is validated on the host (`ccy-teams internal project-mounts`), and **a line
that breaks a rule below refuses the launch** with every finding listed, before a container
exists, at every level. Whether a valid file you have not approved is applied is the pin
level's call.

**Pin levels.** Three files a session can write are pinned: this mounts file, the compose files
and the saved Quick Launch choices (both below). How strictly each is held to the content
approved is `CCY_PIN_LEVEL`:

| Level               | Content not approved                                                                                                                                               | Approving (`ccy-teams approve …`)                           |
| ------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------- |
| `relaxed` (default) | applied, never refused; the team's coordinator is told once per new content                                                                                        | running the verb records it: no question, no terminal       |
| `balanced`          | refused only when it reaches past the approved content; a change within it is as `relaxed`                                                                         | as `relaxed`, so a coordinator seat on the host can approve |
| `max`               | refused; for compose files and saved choices a launch at a terminal shows them and asks `[y/N]`, an unattended one stops; a mounts file is refused attended or not | a person at a terminal answers `[y/N]`; no session, no pipe |

What `balanced` compares is the content's **reach**, recorded with each approval: for the mounts
file, each bind's option and resolved host path (an approved directory covers what is under it,
and `rw` covers `ro`); for the saved choices, each SSH key forwarded, the network and each team
seat and role (the token is not reach: it picks the account, not what the container reaches);
for the compose files, each service, and each item of its settings that reach the host (volumes,
ports, devices, networks and `network_mode`, privileges and capabilities, namespaces, and the
build's context, secrets, SSH and network) and each top-level volume and network. Content with no
approval reaches past nothing approved, so `balanced` refuses it, and a compose file that cannot
be read is never covered. An approval made before 3.124.640 has no reach recorded, so at
`balanced` every change to its content is refused, even one that narrows it, until it is
approved again. The first content `relaxed` or `balanced` sees in a checkout with no approval is
its baseline and is not told.

**Who is told.** Each change applied without an approval, and each refusal (but a compose
refusal at a terminal, which asks the person there instead), is sent over teamchat to the
coordinator of every team that holds a seat in the checkout, as that seat, with the
`ccy-teams approve` line to run. A change is told once per content, with a warning on stderr
that time only: a note that could not be sent is not sent again for the same content. The same
refusal text is posted once per seat, however often it is said. A checkout with no team seat, a
seat that is itself the coordinator, or a homeserver that cannot be reached tells nobody: what
happened is one line on stderr, and it never stops a start.

**Setting the level.** `CCY_PIN_LEVEL` is read only from the host's environment, by the
launcher, `ccy-teams` and the restore, never from `ccy.env` or any checkout file, which a
container could write. The restore after a reboot runs under the systemd user manager, not your
shell, so it must see the same value: a level exported only in a shell leaves the restore at
`relaxed`. No play sets it yet. Any value but the three names stops ccy, naming them, before
anything is judged.

**Approving.** Read the file, then run, on the host:

```bash
ccy-teams approve mounts <checkout>     # <checkout> defaults to this directory
```

It shows each host path resolved and the container path it binds to; at `max` it then asks
`[y/N]` at a terminal. The approval records the SHA-256 of the file and of where each host path
resolves, with its reach, under `~/.local/state/ccy/approved/` (beside the session registry,
outside every checkout and out of reach of any mounts line); that exact content, resolving to
those same paths, then applies at every launch and restore and is never told. A link on the way
retargeted after the approval counts as an edit of the file. An approval made by a ccy older than
3.124.122 covers the text only: approve the file again. Where a level refuses, a restore after a
reboot never asks: it stops, names the file, and `ccy-sessions verify-restore` reports it. The
rules each line meets:

- Both paths must be absolute, with no `..` segments.
- The host path may not be `/`, your home directory itself, the project directory or any
  directory above it (that would expose sibling projects), nor be under, or hold, a
  denied path: credentials (`~/.ssh`, `~/.gnupg`, `~/.aws`, `~/.kube`, `~/.claude`,
  `~/.claude.json`, `~/.claude-tokens`, `~/.config/gh`, keyrings, `~/.password-store`),
  the launcher's state (`~/.local/state`, or `$CCY_STATE_DIR`'s directory, and
  `~/.cache/ccy`), what the host runs as you (`~/.local/bin`, `~/bin`, the shell start-up
  files, `~/.gitconfig`, `~/.config/git`, user systemd units, autostart and
  `environment.d`, the container engine's configuration and storage, desktop entries,
  GNOME Shell extensions, tmux's configuration, editor and language-tool configuration),
  the system directories (`/etc`, `/root`, `/run`, `/var/run`, `/var/local`, `/proc`,
  `/sys`, `/dev`, `/boot`), and the shared and runtime directories where tmux's and podman's
  sockets live (`/tmp`, `/var/tmp`, `$XDG_RUNTIME_DIR`, `$TMUX_TMPDIR`). So `~/.config` and
  `~/.local` are refused whole; bind the folder inside them you need.
- The host path may not lie inside the checkout, nor at or inside another read-write host
  path of the same launch (another line of the file, or `CCY_EXTRA_MOUNTS`): a container
  writes those, so it could turn a part of the path into a link to any host path.
- At launch the host path must exist, and the path it resolves to (a link followed) meets
  the same rules. An approval may name one not there yet. A FUSE mount that is not up yet binds as an empty
  directory, so start the mount first. Restart ccy after the mount restarts: the bind
  captured the old instance.
- The container path may not be `/`, `/workspace` itself, anything under
  `/workspace/.claude`, or a system directory the image needs (`/etc`, `/usr`, `/bin`,
  `/lib*`, `/opt`, `/root`, `/home`, `/var`, `/run`, `/proc`, `/sys`, `/dev`,
  `/tmp/claude-config-import`). Outside the checkout, such as `/ccy/mnt/<name>`, is
  best: repo tools never walk it.
- The only options are `ro` and `rw`. No SELinux relabels (`:z`, `:Z`): relabelling a
  home directory affects every container on the machine, and FUSE cannot be labelled. On
  an [enforcing host](#selinux-enforcing-hosts) that leaves these mounts unreadable inside.
- A container path may be declared once.

Every accepted bind is printed at launch as `✓ Project mount: <src> → <dst> (<opt>)`.

**Opting out.** To launch a project without its declared mounts, for one session:

```bash
CCY_NO_PROJECT_MOUNTS=1 ccy
```

Or comment the line out. To reject a cloned project's mounts permanently, delete or
edit the file; the launcher never re-creates it.

**Compose files.** A restore (and a restart's relaunch, or any launch nobody attends)
replays `--compose start` as `up -d` on the host, so it starts only compose content the
pin level admits ([Pin levels](#per-project-the-tracked-claudeccymounts-file)). The approval
covers the SHA-256 of everything compose reads from the checkout: the compose files, their
overrides, `.env`, every file they `include` or `extend`, each build's Dockerfile, each
`env_file` and `label_file`, and each config's and secret's file. The check is made again before
each `up -d`, which passes only the approved content or the content the level last admitted, so a
change made in between is refused. Where the level refuses, a launch at a terminal says so, shows
every line of every file, and asks `[y/N]`; only a yes starts them and records them. A launch
nobody attends stops, naming `ccy-teams approve compose <checkout>`, which shows every line and
approves as the level says. Refused outright at every level, since no approval could cover what
they read: a file read from outside the
checkout, a link in a compose file's place or anywhere in a bind source, build context,
config or secret path in the checkout, a `.env` setting `COMPOSE_FILE`, a path interpolated
from a variable other than `${PWD}`, and a compose key ccy does not know (`x-` extensions
pass). A build context's other files are not covered: they are the project's source.

**Saved Quick Launch choices.** `.claude/ccy/.last-launch.conf` names the token, the SSH
keys forwarded and the network joined, and a launch nobody attends (a restore, a restart's
relaunch, `--headless`, no terminal) takes them unasked. A session can write that file too,
so ccy records the SHA-256 of each one it saves, beside the approvals above, and judges a file
ccy did not write at the pin level: `relaxed` takes it, `balanced` takes it unless it reaches
past the approved choices (a new SSH key, network, team seat or role), and `max` refuses it; a
file taken warns on stderr the first time its content is seen. A refusal stops a launch nobody
attends, naming the file and `ccy-teams approve last-launch <checkout>`, which shows every saved
choice and approves as the level says; at a terminal it shows the choices and asks `[y/N]`,
default no, and a no leaves the launcher to ask each choice. A launch's own save records its
choices again. A file saved by a ccy older than
3.124.107 has no record: launch the checkout once at a terminal, or approve it, before
the next unattended launch. `ccy --disconnect` blanks a saved network only in a file ccy
wrote; a file it did not write that names the network is removed instead.

Neither the custom Dockerfile (`.claude/ccy/Dockerfile`) nor the files host `cc`'s claude loads
from a checkout (its settings, `.mcp.json` and CLAUDE.md files) are pinned: ccy builds the
Dockerfile as it is, and `cc` starts claude with no check, so neither ever blocks a start.

### Per launch: `CCY_EXTRA_MOUNTS`

For ad-hoc debugging of host state, export raw volume tokens for one launch:

```bash
export CCY_EXTRA_MOUNTS="-v $HOME/.local/bin:/host-bin:ro"
ccy
```

These tokens are passed through unvalidated and split on whitespace. Full details and
the `scripts/desktop-symlinks` wrapper: [ccy-debug-mounts.md](ccy-debug-mounts.md).

### Always: the project's Go caches

Every launch binds `~/.cache/ccy/<project>/go` at `/var/cache/ccy-go` and points `GOCACHE`,
`GOMODCACHE`, `GOLANGCI_LINT_CACHE` and `GOQA_TOOLS_DIR` there. The caches stay warm between
sessions, every seat of the project shares them, and `--rm` no longer deletes tens of
thousands of cache files when a session ends (which held up the exit for up to a minute).
Each launch bounds them at 8 GiB on disk; between launches a running session can grow them
past that, and the next launch clears them. A launch that finds another launch of the project
clearing them says so and waits. Over the bound, the build caches are cleared, and if
the total is still over, the module cache and go-qa's tools are cleared too. If it is still
over after that, the launch stops and names the directory, because what remains is not a
cache ccy keeps. Clearing the module cache can fail a download that another running seat
has in flight, and clearing the tools makes its next go-qa run install them again. The
bound is per project name, so each worktree launched as its own project has its own 8 GiB,
and nothing removes the cache of a project that is gone: delete its `~/.cache/ccy/<project>`.
A file the container gave to another user (a `chown` as root inside) cannot be removed by
you, and every launch then fails on it. Under podman, remove it with
`podman unshare rm -rf <path>`. Under rootless docker, remove it as the container's root:
`docker run --rm --pids-limit 4096 -v ~/.cache/ccy/<project>/go:/c <image> rm -rf /c/<name>`.
Rootless docker gets the same bind and bound. The `-e` values replace any `ENV` of the same
name in a project Dockerfile, and `GOMODCACHE` moves a module cache that a Dockerfile's
`GOPATH` would have put elsewhere. A project's `ccy.env` can point them elsewhere. Details:
`ccy-teams --help`, `internal go-cache`.

---

## Keeping CCY Current

### Two version numbers

| Version                      | Meaning                                       |
| ---------------------------- | --------------------------------------------- |
| `CCY_VERSION`                | The host launcher script's version            |
| `REQUIRED_CONTAINER_VERSION` | The minimum image version that launcher needs |

When the launcher requires a newer image than you have, the next `ccy` triggers a
one-time rebuild automatically. You do not normally manage this by hand.

Only one build of an image runs at a time (Plan 00216). A `ccy` started while another builds
the same image waits, saying on stderr whose build it waits for, and then uses that build
rather than making its own; the play's image build takes the same lock. `ccy --build-lock`
shows the build in progress and stops one that has hung, after asking. The lock cannot go
stale, and nothing about it is ever deleted by hand; the mechanism is described in
`files/var/local/claude-yolo/lib/image-build-lock.bash`.

The launcher also carries a **self-hash guard**: if its content changes without a version
bump, it says so. Contributors must bump `CCY_VERSION` when editing the script — a
pre-commit hook enforces it. See
[ContainerRules.md](../CLAUDE/ContainerRules.md#ccy-version-bump-requirement).

Release notes for both version numbers live in [the CCY changelog](ccy-changelog.md). The
one-line comment on the `CCY_VERSION` line describes only the current release — the rebuild
banner prints it verbatim, so it must stay short.

### The Go front and `CCY_LEGACY`

The launcher is being ported to Go one flag at a time (Plan 00191). `/var/local/claude-yolo/claude-yolo`
is a Go program that answers `--version`, `--help`, `--list-tokens` (on its own),
`--prevent`, `--export-token NAME`, and its own two flags, `--token-usage [--json]` and
`--build-lock` (the bash refuses both, so `CCY_LEGACY` cannot run them) itself. The first
three print the bash launcher's output (for the last two, after the same `.claude/ccy/`
set-up), and `--token-usage` reads the usage cache the token menu reads, the token fed to
curl on its stdin. It also answers the questions the bash launcher and its libraries ask it,
under `CCY_LEGACY` too, which are not for typing at a prompt: `--read-launch-config FILE`
(the saved launch configuration), `--check-token ENGINE IMAGE` (whether the API accepts a
token: refused, or the check could not be made, with its cause), `--check-network ENGINE NETWORK` (the network probe), `--claude-versions ENGINE IMAGE` (the Claude Code versions in
the image and on npm), and `--list-containers`, `--stop-containers` and `--remove-network`
(the container listings, stops and network removals, each saying what failed in the engine's
words). The package doc of the launcher's front in ccy's repository defines each (F16 to F22). It runs the bash launcher,
installed beside it as `claude-yolo.bash`, for everything else, with the same arguments and
environment plus `CCY_LAUNCHER_FRONT`, its own path. The bash launcher reads that once, takes
it only if it is the `claude-yolo` beside it, and unsets it before it starts tmux, the engine
or claude; it is why the tmux pane, the session record (so
a restore or a team restart), a restart and the custom-Dockerfile modes run the Go program
again. Both carry the same `CCY_VERSION`; the Go program refuses `--version` and
`--help` if they differ (re-run `play-claude-yolo.yml`), and hands its other flags to the bash;
`Hash:` is the bash launcher's own hash, the one Quick Launch files keep. Wherever the bash
could read a token file, setting or cache entry with another meaning (an undated or unusual
token file name, a setting outside plain ASCII) or could ask, refuse or warn in the checkout
(old session directories, an `allowed-hostnames` file, a custom Dockerfile, a tracked file that
must not be), the Go program hands that run to the bash as well. `ccy --top` and `ccy --export-token` with no name are always the bash's. In display it is its own: the token list is
in plain byte order, and it and the warnings are coloured only on a terminal (`NO_COLOR` turns
colour off), whatever the locale; the package doc of the launcher's front in ccy's repository lists each such
difference (D1 to D11).

If the Go program misbehaves, run any `ccy` command with **`CCY_LEGACY=1`** (for example
`CCY_LEGACY=1 ccy --version`, or `export CCY_LEGACY=1` in your shell) and every run goes
straight to the bash launcher. If `claude-yolo.bash` is missing, `ccy` stops with an error
naming its path rather than doing nothing. `CCY_LEGACY` is read by the Go program, and the
bash launcher needs the Go program beside it for those questions, so there is no running
`claude-yolo.bash` without it: if the Go program itself will not start, re-run
`play-claude-yolo.yml`, which builds and installs it before the bash launcher and its
libraries, so a build that fails leaves the installed pair as it was.

### Claude Code auto-update

Once per 24 hours, per image, CCY compares the bundled Claude Code against npm and runs a
fast in-place update when behind. It is a no-op when current, soft-fails offline, and the
second session on the same day costs nothing.

```bash
export CCY_AUTO_UPDATE=0   # notify only, never update automatically
ccy --rebuild=claude       # force the fast update now
```

A running session never sees a newer version, because Claude Code lives in the image. When
the session supervisor decides a session should restart (it exits with status 75 and leaves
`.claude/ccy/state/restart-request.json`), CCY updates the image and relaunches the same
command with `--resume <session-id>`. At most 3 restarts per project per hour
(`CCY_RESTART_MAX`, `CCY_RESTART_WINDOW_SECONDS`); then it stops and prints the resume
command.

The relaunch asks nothing. It reuses the token file, SSH keys, GitHub-443 mode and network
the session ran with, even those picked at a prompt. Where no answer is safe it stops with
the resume command instead: an SSH key that needs a passphrase (including one first unlocked
through your `SSH_ASKPASS` helper, which also needs someone present) that your ssh-agent
does not hold, or an expired or invalid token. For sessions that should restart unattended,
load the key into your agent with `ssh-add` (CCY then forwards that one key, as above), or
use a key with no passphrase. An agent that asks before it signs
cannot be answered either: on a restart the GitHub check gives up after 60 seconds and says so.

### Session limits: `--max-age`, `--run-for`, `--until`

Off unless you ask. They need the [supervisor](#the-supervisor) and are carried out by a
plugin the image ships (`/opt/claude-yolo/supervisor-plugins/ccy_lifecycle.py`), which the
entrypoint adds to the supervisor's command line only when one of them is set. A duration
is days, hours, minutes in that order: `90m`, `12h`, `3d`, `1d12h`.

```bash
ccy --max-age 3d           # restart on a fresh container (newest Claude Code) after 3 days
ccy --run-for 2h           # tell the session its time is up after 2 hours
ccy --until 17:30          # ...at the next 17:30 local time
export CCY_MAX_AGE=3d      # the default for --max-age, for every project
export CCY_RESTART_WARN_MINUTES=20   # warning lead for --max-age, default 10
```

- **`--max-age`** (30m to 30d). The session is warned when it is idle inside the last
  `CCY_RESTART_WARN_MINUTES` before it is due; a session busy through that whole window gets
  no warning. At the age the supervisor ends the session at its first idle point (never mid-turn),
  CCY updates the image and relaunches with `--resume`, and the resumed session is told which
  Claude Code version it is on. The clock restarts with each new container. The supervisor
  only acts when the session is idle, so a session that is never idle restarts at its first
  idle point after the age; there is no forced restart. The restart count limit above still
  applies. A worker hot reload does not reset the clock; a new container does.
- **`--run-for` / `--until`** (1m to 30d; use one). The session is told once, at the
  deadline, that its time is up. Nothing is ended. The deadline is absolute, so it survives a
  `--max-age` restart, and once it has been announced the age restart stands down.
- A bad value stops the launch with an example before anything is prompted. So does
  `--no-supervise` with any of them, and a project with no supervisor or with one older than
  the supervisor plugin API (upgrade the hooks daemon there). The host only reads the
  supervisor file, never runs it. A wrapper set by `CCY_CLAUDE_WRAPPER` or the project's
  `ccy.env` is checked the same way by the entrypoint, at container start. Either wrapper
  form is accepted: `claude-supervise.py` itself, or the daemon's `claude-supervise`
  launcher, judged by the `claude-supervise.py` beside it.

### ctrl+z and the supervisor

Claude Code's terminal UI intercepts `Ctrl+Z` and sends itself `SIGSTOP` — unrecoverable
in a container with no shell to run `fg` in.

Until CCY 3.42.0 the image build patched that handler out of the Claude Code binary. That
patch is **gone**. It had to match an anchor inside a minified upstream artifact, so it
broke every few releases, and the daily in-place update re-shipped an unpatched binary.
The job now belongs to [the supervisor](#the-supervisor), which strips the `Ctrl+Z` byte
from forwarded input and swallows `SIGTSTP`/`SIGQUIT` from outside Claude Code — nothing
upstream can break it, and you get a `⛔ Ctrl+Z ignored — use /exit to quit` notice on the
status line instead of a frozen session.

**The supervisor is on by default** (CCY 3.43.0) whenever the project ships one, precisely
because it now carries the only ctrl+z guard. The two ways to end up unguarded are an
absent supervisor and `--no-supervise`; both announce themselves at launch. See
[Turning it on](#turning-it-on).

---

## Troubleshooting

| Symptom                                       | Cause / fix                                                                                                                                                                                                                                                                                                                                                                                                                    |
| --------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `ccy: command not found`                      | Shell has not picked up the bashrc include. Open a new shell, or run the playbook.                                                                                                                                                                                                                                                                                                                                             |
| Refuses to start, mentions hostname           | `.claude/ccy/allowed-hostnames` restricts this project. Add your hostname or remove the file.                                                                                                                                                                                                                                                                                                                                  |
| Refuses to start, "sensitive files tracked"   | Runtime state under `.claude/ccy/` has been committed. Untrack it (`git rm --cached`) and re-launch.                                                                                                                                                                                                                                                                                                                           |
| Container image build fails                   | CCY prints an AI-assisted fix prompt. Recover with `ccy --disable-custom-docker` to get a session in the base image.                                                                                                                                                                                                                                                                                                           |
| Token expired / rejected                      | `ccy --update-token=NAME`, or `ccy --create-token` for a fresh one.                                                                                                                                                                                                                                                                                                                                                            |
| `git push` fails inside the container         | No key mounted, or the wrong one. Relaunch and select the right key, or use `--ssh-key`. A deploy key is read-only unless it was registered read/write: push from an `ssh -A` session with `--ssh-agent` instead.                                                                                                                                                                                                              |
| "No github\_ SSH key" on a box that has none  | Expected: such a box has no account. In a project whose remote is `git@<alias>:…` the alias's deploy key is used; anywhere else, `--ssh-agent` from an `ssh -A` session, and `export GH_TOKEN=…` for `gh`.                                                                                                                                                                                                                     |
| Git-over-SSH hangs on a restricted network    | Port 22 blocked — use `ccy --github-443`.                                                                                                                                                                                                                                                                                                                                                                                      |
| `NETWORK ERROR: '...' has no internet access` | The reachability preflight needs an `alpine` pull and plain-http egress to `google.com`. If the network is known-good by other means (e.g. a fenced CI runner that proves its own egress beforehand), skip it: `CCY_SKIP_NETWORK_PREFLIGHT=1 ccy`.                                                                                                                                                                             |
| Agent cannot reach the database               | Not on the network. `ccy --network <net>`, or `ccy --connect` from another terminal.                                                                                                                                                                                                                                                                                                                                           |
| Connected to the wrong network                | `ccy --disconnect <net>` from another terminal. It also clears `<net>` from the saved default, Quick Launch and restore records, any of which would otherwise rejoin it on a later launch. If `<net>` is the session's only network it is not detached; end the session and start it again. See [Networking](#networking).                                                                                                     |
| `Ctrl+Z` freezes the session                  | No supervisor in this project, or launched with `--no-supervise` — it owns the ctrl+z guard since CCY 3.42.0. See [ctrl+z and the supervisor](#ctrlz-and-the-supervisor).                                                                                                                                                                                                                                                      |
| Session stalls with a full context window     | Enable [the supervisor](#the-supervisor) so it compacts automatically.                                                                                                                                                                                                                                                                                                                                                         |
| Stale/orphaned containers                     | `ccy --top` to list and stop them.                                                                                                                                                                                                                                                                                                                                                                                             |
| Terminal died; where is my session?           | Still running, detached. `cd` to the project and run `ccy` — it offers to re-attach. `ccy-sessions` lists them all. See [Sessions Survive the Terminal](#sessions-survive-the-terminal).                                                                                                                                                                                                                                       |
| `ccy` offers a session I do not want          | Choose `Start a new session here`, or end the old one from `ccy-sessions` (choose it, then End it).                                                                                                                                                                                                                                                                                                                            |
| "open in another terminal" when attaching     | A session can be attached from one terminal only. Detach it there (F12, Detach), or take it over from `ccy-sessions` (choose it, then Take it over here).                                                                                                                                                                                                                                                                      |
| "tmux is not installed"                       | `play-tmux-sessions.yml` has not run on this host. It is part of `playbook-main.yml`.                                                                                                                                                                                                                                                                                                                                          |
| Sessions did not come back after a reboot     | Restore is opt-in: `ccy_restore_sessions: true` in `host_vars`, then the play. If it is on, `ccy-sessions verify-restore` names each session's state, and `journalctl --user -u ccy-sessions-restore -b --no-pager` shows what the restore did.                                                                                                                                                                                |
| `ccy-sessions reboot` refuses                 | logind does not let this account reboot unattended (`CanReboot: challenge`, any login outside the desktop session): use `reboot-with-update --in N`, which elevates itself. Or a live session's project has no hooks-daemon CLI, or its CLI cannot run where it is reached (in the container for ccy, on the host for cc): every such session is named; end it or install the daemon there. Nothing was signalled or rebooted. |
| Need to see what CCY itself is doing          | `ccy --debug` for interactive debug-layer selection.                                                                                                                                                                                                                                                                                                                                                                           |

---

## Working Inside a CCY Container

Two things are worth knowing if you (or an agent) are working *in* a session:

- **This repo's rule: edit and commit only.** Never run Ansible playbooks from inside the
  container — it does not have the target users, groups, or system state. Deployment
  happens on the host. See [ContainerRules.md](../CLAUDE/ContainerRules.md).

- **The container documents itself.** An agent inside a session can read:

  ```bash
  cat /opt/claude-yolo/docs/CCY-GUIDE.txt          # container internals, file locations
  cat /opt/claude-yolo/docs/CUSTOM-DOCKERFILES.txt # Dockerfile authoring guide
  ```

### Browser mode is always an explicit choice

There is no default browser mode in the image. The bare `agent-browser` command is
blocked: it prints a decision matrix and exits 2. The agent must name the mode:

| Command                       | What it is                                  | When                                        |
| ----------------------------- | ------------------------------------------- | ------------------------------------------- |
| `agent-browser-headed`        | Chromium with a real window on your desktop | You asked to watch, e.g. an acceptance test |
| `agent-browser-headless`      | The same Chromium, no window                | Screenshots, PDFs, geometry, unattended     |
| `agent-browser-lite-headless` | Lightpanda, DOM and text only, ~50x cheaper | Reading, scraping, research                 |

Lightpanda has no renderer, so `agent-browser-lite-headed` does not exist; asking for it
hits the same stub. The `browsing` skill tells the agent that when it is unsure whether
you want to watch, the answer is no, and that a site which misbehaves under lite is rerun
on `agent-browser-headless`. A project Dockerfile must not reinstall the `agent-browser`
npm package: that recreates the bare symlink and removes the choice.

### One open session per browser command

Every agent-browser session name is a separate browser, about 14 Chromium processes
each. Without a cap, an agent that starts a new session per task and leaves the old ones
running piles browsers up until the idle timer catches them. So each of the three
commands refuses, with exit 3, a command that would start another session while one is
already open. The message names the open session and says to reuse it
(`--session <name>`) or close it (`--session <name> close`). Reusing a session, and
commands that start no browser (`close`, `session list`, `skills`, `--help`), are never
refused.

The CLI takes the last copy of a repeated flag. So the commands also refuse, with exit 2,
a caller's own copy of a flag they set (`--namespace`, `--headed`, and `--config` for
lite). Otherwise, for example, `agent-browser-headless --headed true` would open a window.

The three commands count separately, so at most one headed Chromium, one headless
Chromium and one Lightpanda run at once. The exception is two agents starting their first
session in the same instant, since the check and the start are not locked. To allow more,
see
[`CCY_BROWSER_MAX_SESSIONS`](#ccy_browser_max_sessions--how-many-browser-sessions-may-be-open-at-once).
The guard is `files/var/local/claude-yolo/agent-browser-session-guard`. The measurements
behind it are in Plan 00140; find it by number under `CLAUDE/Plan/`.

---

## See Also

- [Containerization Technologies](containerization.md#custom-dockerfiles) — the
  custom-Dockerfile workflow and what the base image includes
- [CCY Debug Mounts](ccy-debug-mounts.md) — read-only host access for debugging
- [Container Engines](../CLAUDE/ContainerEngines.md) — why Podman is the default
- [Container Rules](../CLAUDE/ContainerRules.md) — agent rules, version bumps, the retired ctrl+z patch
