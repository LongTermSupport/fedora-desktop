# CCY Container Environment Rules

## Container Detection

**IF THE PROJECT PATH IS `/workspace/` — YOU ARE IN A CCY CONTAINER**

### What CCY Container IS:

- Development environment for editing files
- Git operations (commit, push, pull)
- File manipulation (read, write, edit)
- Code review and analysis
- Testing bash syntax with `bash -n`

### What CCY Container IS NOT:

- Target system for Ansible playbooks
- Fedora host with real users
- System with systemd services
- Environment with real users/groups

### Absolute Rules

1. **NEVER run Ansible playbooks** — the container does NOT have the target users, groups, or system state
2. **Only edit and commit** — then tell the USER to run the playbook on their HOST system
3. **Correct workflow**:
   ```bash
   # In CCY container (/workspace/):
   vim playbooks/imports/play-<name>.yml    # Edit
   git add playbooks/imports/play-<name>.yml
   git commit -m "Update playbook"
   git push

   # Then instruct USER to run on HOST (plays run by path from any directory;
   # the bare `ansible-playbook <path>` form only works from the repo root):
   # "On your host system, run:"
   # ~/Projects/fedora-desktop/playbooks/imports/play-<name>.yml
   ```

**REMEMBER: In CCY container = EDIT ONLY, DEPLOY ON HOST**

### Where a Missing Tool Goes

You are root in the container, so a tool you need right now can be installed
directly (`apt-get update && apt-get install ...`) and used immediately. That
install dies with the container, so make it permanent in the same commit:

- **This project's image**: `.claude/ccy/Dockerfile` at the repo root. Anything only
  fedora-desktop needs (a test dependency, a language runtime, a linter) goes here.
- **The base image**: its Dockerfile is in ccy's repository. Only tooling useful in
  **every** project that runs ccy belongs there.

`tests/clip_scan/` is the worked example: its pytest, numpy and Pillow live in the
project Dockerfile, not the base image.

---

## Where ccy's Source Lives

**This checkout holds no copy of ccy's source.** Hosts install ccy from the pinned
[lts-agentic-ccy](https://github.com/LongTermSupport/lts-agentic-ccy) release
(`files/usr/local/share/ccy/ccy-release.pin`, Plan 00270). Make a ccy change in
lts-agentic-ccy and move the pin to its release; its version rules live there. A play that
reads ccy's source from the checkout fails `qa-ansible`
([ccy-tree-from-checkout](QA.md#ccy-tree-from-checkout)).

`files/opt/claude-yolo/optional/agent-bus/` stays here: it is what
`files/usr/local/sbin/agent-bus-install` installs from a checkout it is run in, until
[Plan 00282](Plan/00282-v1-agent-bus-removal/PLAN.md) removes the old agent bus.

---

## ctrl+z SIGSTOP Suppression Is the Supervisor's Job — Do Not Re-Add a Patch

**CCY 3.42.0 deleted the image-level ctrl+z patch.** Do not reintroduce it, and
do not "fix" a ctrl+z freeze by patching Claude Code again — that is the problem
this removal solves, not the solution.

**The hazard is real and unchanged.** Ink (Claude Code's terminal UI framework)
intercepts ctrl+z *before* the keybinding system and calls
`process.kill(pid, 'SIGSTOP')` — an unblockable signal, and unrecoverable in a
container with no shell to run `fg` in. `"ctrl+z": null` in `keybindings.json`
does **not** help; the key never reaches the keybinding layer.

**What handles it now:** the hooks-daemon PTY supervisor,
`.claude/ccy/claude-supervise.py` (hooks-daemon **Plan 00173**, daemon ≥ 3.44).
CCY exec's the supervisor instead of `claude`, so it sits between the terminal
and Claude Code's PTY and guards the key from *outside* the application, in two
layers:

- **`strip_suspend()`** removes the `0x1a` SUSP byte from forwarded stdin, so
  the byte Ink's handler keys on never arrives. Ink's `handleSuspend()` is
  therefore never invoked — no patch needed to disable it.
- **`install_input_signal_guards()`** swallows `SIGTSTP` and `SIGQUIT` (and
  `SIG_IGN`s `SIGTTIN`/`SIGTTOU`) belt-and-braces, in case a stop signal is ever
  actually delivered. `SIGINT` (ctrl+C) is deliberately left working.

A rate-limited `⛔ Ctrl+Z ignored — use /exit to quit` notice is posted to the
status line so the keypress is visibly inert rather than silently swallowed.

**Why this is strictly better than the patch it replaces.** The patch had to
find and rewrite an anchor inside a minified upstream artifact — first a
platform boolean in `cli.js`, later a same-length byte edit inside the native
`bin/claude.exe` SEA blob. That anchor churned every few Claude Code releases,
the patch soft-failed when it stopped matching, and the daily in-place
`npm i -g …@latest` re-shipped an unpatched binary that had to be re-patched.
The supervisor needs no knowledge of Claude Code's internals whatsoever, so no
upstream release can break it and an updated binary is protected the moment it
starts.

**The supervisor is ON BY DEFAULT (CCY 3.43.0).** ccy turns it on
whenever the project ships one at `/workspace/.claude/ccy/claude-supervise.py`
— which the hooks daemon deploys when `ccy.deploy_supervisor: true`. It was
opt-in for one release, and that was wrong the moment 3.42.0 made it the only
ctrl+z guard: every project without a `ccy.env` was freezable by a keypress.

Precedence, highest first: a host `CCY_CLAUDE_WRAPPER` export or
`ccy --supervise` → the project's `ccy.env` → this default. An untracked
`ccy.env.local` is sourced after `ccy.env`, so it overrides `ccy.env`, and also
the host unless it uses the same `${VAR:-default}` idiom.

**The default is UNARMED**, and the split matters. The terminal-key guard is
pure protection and belongs everywhere. Automatic compaction changes what a
session *does* — it injects a real `/compact` — so it stays an explicit opt-in
(`--arm` in `ccy.env`, or `ccy --supervise`). Unarmed, the supervisor injects
one harmless visible marker per session instead.

**Two failure modes are surfaced, not swallowed:**

- A supervisor that does not parse **fails the launch** (`ast.parse` preflight,
  before `exec`) naming the file and the bypass. Running unwrapped instead would
  silently downgrade the only ctrl+z guard — the "skip and continue" this repo
  bans — and it is now the default path, so a corrupt file would otherwise take
  every session in every project down with it.
- An **absent** supervisor prints that ctrl+z is unguarded in this session.
  Absence is a normal state, but silence there reads as "protected" to anyone
  who does not know the patch was removed.

**Opting out**: `ccy --no-supervise` (or `CCY_NO_SUPERVISOR=1`) runs claude
unwrapped — no auto-compaction *and* no ctrl+z guard. The host-side
`stty susp undef` in ccy's launcher still stops the *kernel* generating SIGTSTP,
but the `0x1a` byte reaches Claude Code, which suspends itself. So if you hit a
freeze: re-arm the supervisor — do not write a new patch.

For the user-facing view see
[ccy's docs](https://github.com/LongTermSupport/lts-agentic-ccy/blob/main/docs/ccy.md), and
3.42.0 in its
[changelog](https://github.com/LongTermSupport/lts-agentic-ccy/blob/main/docs/ccy-changelog.md).
