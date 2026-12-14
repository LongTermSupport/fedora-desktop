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
- **The base image**: `files/var/local/claude-yolo/Dockerfile`. Only tooling useful in
  **every** project that runs ccy. Adding a project-specific package here forces a
  rebuild on every ccy user and needs a container version bump.

`tests/clip_scan/` is the worked example: its pytest, numpy and Pillow live in the
project Dockerfile, not the base image.

---

## CCY Version Bump Requirement

**This checkout's ccy tree is not deployed.** Hosts install ccy from the pinned
[lts-agentic-ccy](https://github.com/LongTermSupport/lts-agentic-ccy) release
(`files/usr/local/share/ccy/ccy-release.pin`, Plan 00270 Task 4.3), so an edit under
`files/var/local/claude-yolo/`, `files/var/local/claude-code/`, `files/opt/claude-yolo/` or
`helpers/ssh_agent_filter/` (the release ships its own copy) reaches no host. Make a ccy change in lts-agentic-ccy and move the pin to its release.
**One exception:** `files/opt/claude-yolo/optional/agent-bus/` is what
`files/usr/local/sbin/agent-bus-install` installs from a checkout it is run in (no play runs it
any more: the v1 play left with Plan 00270's deletion work), so it is not deleted with the rest until [Plan 00282](Plan/00282-v1-agent-bus-removal/PLAN.md) removes
the old agent bus. The
gates below still judge the tree here until it is deleted; a play that reads it fails
`qa-ansible` ([ccy-tree-from-checkout](QA.md#ccy-tree-from-checkout)).

**ALWAYS bump CCY_VERSION when modifying `files/var/local/claude-yolo/claude-yolo`**

The CCY script has hash validation to detect modifications without version bumps. The pre-commit
hook enforces this requirement, and because a checkout may run no hooks, `qa-changed.bash` (and
so CI on every `ci/` branch) runs the same gates over the change from its base
(`scripts/qa-ccy-version-bump.bash`, issue #428), as does CI's full run over a pushed range.

**Rules:**

1. ANY code change requires a version bump (patches are fine for small fixes)
2. Update the version comment to describe what changed
3. Never commit CCY changes without bumping the version

**Version numbering (Semantic Versioning):**

- **Patch (x.y.Z)**: Bug fixes, minor improvements, documentation
- **Minor (x.Y.0)**: New features, backward compatible changes
- **Major (X.0.0)**: Breaking changes, major refactoring

**Example:**

```bash
# Before (version 3.0.0)
CCY_VERSION="3.0.0"  # Removed sessions, simplified state management

# After making a fix (bump to 3.0.1)
CCY_VERSION="3.0.1"  # Fix: persist sessions in .claude/ccy/
```

**A commit on a branch** is judged against the tip of the protected line the branch contains (the
commit it shares with that line: the tip itself on a branch built on it, the fork point once the
line has moved on), not against its own parent (issue #570). One bump above F44 therefore serves
every later commit of the branch until it lands; a change with no bump above that tip is still
refused. A branch that shares no commit with a protected line is judged against HEAD.

**A merge** is judged against its parent on the protected line, not against HEAD: a ccy version
names a release on F44, not a commit (issue #298). Both versions (`CCY_VERSION` and the container
version) must be at least every parent's, and above the F44 parent's when the merge's ccy files
differ from that parent's. A merge of two work branches owes no bump: it is made when the work
lands on F44. `scripts/qa-ccy-version-base.bash` (Go, `src-go/qa/ccyversionbase`) names the base
for the `pre-commit` hook and refuses a version below a parent's. A merge git completes without a
conflict runs `pre-merge-commit`, which runs the same gates (issue #311), and CI judges the merge at
a run's tip the same way (`scripts/qa-ccy-merge-commits.bash`), since a local hook can be skipped.
Only the tip, the merge that lands, is judged (owner, issue #472): a merge buried in a work branch
is history no push can fix, and the range's own bump check judges the end state.

**What happens if you forget:**

- Pre-commit hook will **REJECT** the commit; where no hook ran, `qa-changed.bash` and CI's
  `ccy-version-bump` check refuse the same change
- Users will see "DEVELOPER ERROR: CCY script modified without version bump"

**This applies to:**

- `files/var/local/claude-yolo/claude-yolo` (main CCY wrapper)
- **`files/var/local/claude-yolo/lib/*.bash`** — **every** `.bash` file in that
  directory, not a named subset. They are part of the same program and together
  are the larger half of it. `CCY_VERSION` lives in the launcher, so a `lib/`
  change must stage the launcher too in order to bump it. Both the `pre-commit`
  gate and `CCY_HASH` derive this set from the directory; do not restate a count
  here, because a count is what went wrong (see 3.49.2).
- **The launcher's Go front**, `src-go/cmd/claude-yolo/` and `src-go/internal/ccylaunch/`
  (tests and the `difftest` harness aside): installed as `claude-yolo` with the bash
  launcher beside it, it is built with `CCY_VERSION` (`-X main.Version`), so the same gate
  demands the bump. `CCY_HASH` stays the bash launcher's hash; the front refuses
  `--version` when its version is not the bash's (Plan 00191 Task 4.5). The gate also
  demands the bump for any non-test file in a package the front builds from (`go list -deps`
  of `src-go/cmd/claude-yolo`: `execx`, `engine`, `tokens`, `term`, vendored code, ...) and for
  `src-go/go.mod`/`go.sum`; it asks Go only when such a file is staged, and a Go that cannot
  answer rejects the commit. A version pin still cannot tell apart two branches that share a
  `CCY_VERSION`, and `CCY_HASH` does not show the front.
- **`files/var/local/claude-yolo/Dockerfile`** — image content carries its own
  version: bump `LABEL claude-yolo-version` in the Dockerfile **and**
  `REQUIRED_CONTAINER_VERSION` in the launcher, which must match.
- **`files/var/local/claude-yolo/entrypoint.sh`** — baked into the image by the
  Dockerfile, so a change needs the container version bump above or it never
  reaches a running container.
- **Every other file the image bakes in**, by the same container version bump: whatever a
  Dockerfile `COPY` takes from the build context, which the play fills from both
  `files/var/local/claude-yolo/` and `files/opt/claude-yolo/` (docs, skills, the teamchat
  kit), and every non-test file the Go commands the
  `ccy-builder` stage builds are built from (issue 237): the stage's own `go build` packages
  are read from the staged Dockerfile and resolved with `go list -deps` (their packages,
  vendored code, embedded files) with `src-go/go.mod`, `go.sum` and `vendor/modules.txt`;
  `src-go/qa/` and test files are not in the image. Deleting such a file needs the bump too, and
  a `#` line counts as a change in prose files (a SKILL.md heading), so only code comments
  and blank lines in copied files are exempt; in a file `image-source-paths` matches, any change
  counts, since it moves the image's build key (issue 285). The v1 kit under `optional/agent-bus/`, which the play
  never stages (the image carries no v1 kit, Plan 00282), is excluded. `test-ccy-container-version-hook.bash`
  checks the gate covers exactly the files `play-claude-yolo.yml` puts into the image.
- **The build context is repository files only** (issue 235). Where a `COPY` takes from it, the
  play only copies tracked files, as they are; it builds nothing there. What the image needs
  built from this repository (`ccy-start-claude`, `teamchat`) is built by the Dockerfile's `ccy-builder` stage, which clones the public repository at
  the commit given as `CCY_SOURCE_COMMIT` (a full 40-hex id, or the build fails) and takes from
  it only the paths `image-source-paths` lists: the source the stage builds from, as git
  pathspecs generated by `scripts/git-hooks/lib/ccy-image-source-paths.bash`, which the
  container version gate above counts image inputs by too, so a change that rebuilds the image
  is the change that needs the bump (issue 285, [ccy-image-sources](QA.md#ccy-image-sources)).
  The play passes the last commit up to its
  checkout's HEAD that changed one of those paths, so **HEAD must be pushed** before the play
  builds the image, and records it in `/opt/claude-yolo/source-commit` for the launcher's own
  rebuilds; the image carries it as the label `ccy-image-source-commit` (the image-source commit,
  never the checkout's HEAD). The image's teamchat member kit is not built from this repository:
  the same stage takes it from the pinned teamchat release (`teamchat-release.pin`, copied into
  the context, so a pin bump is a container bump), the one `play-teamchat.yml` installs on the
  host (Plan 00270 Task 3.1). That stage, and the image's id, change only when that source does (issue 277); the
  Dockerfile hash does not include it. A build argument new on every commit is the rule
  [image-build-arg-volatile](QA.md#image-build-arg-volatile). `test-ccy-container-version-hook.bash` fails on a play task that writes anything
  else where a `COPY` takes from the context.
- Any file with version tracking

### Check the layers before adding a mechanism

CCY is four layers: the launcher, `lib/*.bash`, `entrypoint.sh` and the
`Dockerfile`. A behaviour you are about to describe or add is usually already
implemented in one of them — search first, and cite `file:line` rather than
describing from memory.

Both the `pre-commit` gate and the runtime `CCY_HASH` used to key on the
launcher **alone**: 71 commits touched `lib/`, 22 of them without touching the
launcher, so no bump was required and none was made — a behaviour change shipped
with an unchanged version and a hash that still matched. Fixed in 3.41.0; see
`docs/ccy-changelog.md`.

The fix was itself partial for eight releases, which is the more useful half of
the story: it widened the hash to a **hand-written list** of libraries, and the
list was already a file short of the directory. 3.49.2 made both halves derive
the set from `lib/` instead. If you are about to write down which files a program
consists of, derive it.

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

**The supervisor is ON BY DEFAULT (CCY 3.43.0).** `entrypoint.sh` turns it on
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
`stty susp undef` in `claude-yolo` still stops the *kernel* generating SIGTSTP,
but the `0x1a` byte reaches Claude Code, which suspends itself. So if you hit a
freeze: re-arm the supervisor — do not write a new patch.

**Files that changed when this was removed** (`ccy-ctrl-z-patch.js`,
`scripts/qa-ctrl-z-patch.bash` and `scripts/qa-ccy/` are deleted; the Dockerfile
build step, `CCY_DISABLE_SUSPEND`, the `.ctrlz-patch-status` sentinel warning in
`entrypoint.sh`, and the patch re-run in `update_claude_inplace()` are gone).
See `docs/ccy-changelog.md` 3.42.0 and `docs/ccy.md` for the user-facing view.
