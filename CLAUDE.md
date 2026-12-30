# Claude Code Configuration

## Critical Rules

### CCY Container: Edit Only, Deploy on Host

**IF THE PROJECT PATH IS `/workspace/` — YOU ARE IN A CCY CONTAINER.**

- **NEVER run Ansible playbooks** in the container
- **Only edit and commit**, then put the host run in `CLAUDE/Plan/meta-deploy.list` (below)
- CCY version bump required when modifying `files/var/local/claude-yolo/claude-yolo`

**Host runs go through `meta-deploy.bash`, never a list of commands.** Whatever needs running
on the host (a plan's `deploy.bash`, a play no plan owns) is added to the queue in
`CLAUDE/Plan/meta-deploy.list` in the same commit, and the team's host agent is asked to run
`./CLAUDE/Plan/meta-deploy.bash` (the owner only where there is no host agent), with what it
will do. Never hand over
individual plays or scripts, and never say `git pull` first: this container works in the
host's own checkout. Only a reboot, a login, a look at the screen, a decision or another
machine is asked for separately. **A meta-deploy entry never prompts the owner** ("meta should
not be interactive"): a step that asks is an owner-run tool, never queued. Full rule: [AgentNotes.md](CLAUDE/AgentNotes.md#meta-deploybash-is-how-host-runs-reach-the-owner--keep-its-list-exact).

**Full container rules and the retired ctrl+z patch:** [CLAUDE/ContainerRules.md](CLAUDE/ContainerRules.md)

### Fail Fast — HARD RULE

**This is the #1 principle of this project. It is non-negotiable.**

- **Exit immediately on errors** — Use `set -e` in all bash scripts
- **No silent failures** — Every error must stop execution with clear message
- **NEVER skip and continue** — If an operation should succeed, FAIL on error
- **NEVER decouple dependent operations** — If task B depends on task A, failure in A must prevent B
- ❌ `failed_when: false` — PROHIBITED unless annotated with `# FAIL-FAST-OK: <reason>`
- ❌ `ignore_errors: true` — PROHIBITED unless annotated with `# FAIL-FAST-OK: <reason>`
- ❌ "Skip and warn" pattern — NEVER use `debug` to warn and continue
- ✅ Probe-then-fail pattern — `failed_when: false` is OK when registered result is explicitly checked

### Defence Before Fix — HARD RULE

**A defect is fixed as a class, never as one instance.** Before the fix: name the class and
its hazard, write a detector rule for it, prove the rule red on the defect, sweep the whole
repository and fix every instance it finds, make the rule blocking in QA, and only then fix
the original. Leaving a known instance unfixed, suppressing or narrowing a rule is the
owner's decision, never the agent's. Use the `defence-before-fix:dbf` skill, which carries
the method.

- **Go:** an analyzer in `src-go/qa/rules`; catalogue and red/green proof in
  [GoProjectRules.md](CLAUDE/GoProjectRules.md).
- **Bash, YAML, Python:** a semgrep rule in `.semgrep/` with its fixture, or the language's
  own linter. A class no detector can express is said so, then fixed conventionally.

### Dogfood This Repo's Tooling — HARD RULE

**Running a tool this repository ships makes you its tester.** That covers pingbus,
`run.bash`, `meta-deploy.bash`, plan scripts, QA gates and hooks, ccy and the Go commands.
While you use one, watch for its faults: bugs, unclear errors, confusing prompts, misleading
output, wrong or missing docs, anything that took two tries. Fix each fault you can reach (by
Defence Before Fix for a defect), or log it as a GitHub issue or a plan as soon as you meet it.
A workaround is allowed only once the fault is logged; a silent one is not. A seat that cannot
fix or file reports the fault to its team's coordinator, who logs it.

**Full rule:** [AgentNotes.md](CLAUDE/AgentNotes.md#running-this-repos-tooling-is-dogfooding-it-find-the-faults-then-fix-or-log-each-one)

### Tooling Is Go — Bash Only for Very Small Helpers — HARD RULE

**Line in the sand: no more tooling is written in bash.** New tools, and any bash that grows
past the limits below, are written in Go in [`src-go/`](src-go/CLAUDE.md) (read it before
writing Go). Bash binds names when a line runs, types nothing, and its interactive tools can
only be tested through a pseudo-terminal; Go is typed, linted, unit tested through fakes, and
fast.

A bash file must stay within **all** of these, or it is Go:

- at most **60 code lines** (not counting blank lines and whole-line comments) and **90
  statements**, so `;` cannot pack a program into a few lines
- at most **4 functions**
- **no associative arrays** (`declare -A`, `local -A`): a data structure means a program
- **no interactive UI** (`gum`, `fzf`, `whiptail`, `dialog`, `select` menus)
- **no data parsing** beyond one `jq` call: no second `jq`, no `python -c`, no `yq`

The gate parses every file as bash and counts on the syntax tree; the measure is defined in
the package doc of `src-go/qa/bashlimits`. A bash file is found by what it is: `*.bash`,
`*.sh`, or a first line that is a bash/sh shebang, whatever the file is called.

Exempt: test suites, test fixtures and testdata (`scripts/test-*.bash`, `tests/`, the semgrep
fixtures in `.semgrep/`, the VM lab's guest acceptance checkers and fixture preparers; a tool
merely named for tests stays measured), plan-folder scripts (they are plan-local
scaffolding that [PlanScriptStandards.md](CLAUDE/PlanScriptStandards.md) requires),
vendored or daemon-owned trees, and the daemon-owned files named one by one in
`DaemonOwnedFiles` (such as `CLAUDE/Plan/mkplan.bash`), each held exempt only while a
hooks-daemon upgrade commit lists it in its `modified_files`. Everything else is measured,
including shell snippets and `run.bash`; wrappers that `exec` a Go binary fit the limits. Existing scripts over the limits
are on a ratchet allowlist: they may shrink and be ported, never grow. Python that Ansible
loads stays Python; a standalone Python CLI is ported to Go when it is next reworked.

**Enforced by** `scripts/qa-bash-limits.bash` (in `qa-all.bash`, `qa-changed.bash` and CI; see
[QA.md](CLAUDE/QA.md)) against the ratchet allowlist `scripts/bash-limits.allowlist`.
**Go defect classes** get a project rule first: [GoProjectRules.md](CLAUDE/GoProjectRules.md).

### Public Repository — Never Commit Secrets

This is a public repository. Never commit personal information, credentials, hardcoded paths, or sensitive data. Always use Ansible variables, placeholders, and Vault encryption.

**Nothing specific to any install goes anywhere in this repo — not in docs, plans,
journals, research notes, scripts, comments, or commit messages.** That means no
container names, project names, checkout paths, hostnames, usernames, container IDs,
network names, or anything else that identifies what runs on a particular machine.
Triage evidence gets anonymised **before** it is written into a tracked file: use
placeholders (`container-A`, `project B`, `<repo>`), not the real names. The one
permitted self-reference is `fedora-desktop`, this repository's own name. If a raw
capture is needed, it stays under `untracked/`. This has been violated before and the
names can only be removed from history by a force-push, so get it right the first time.

**Full security rules, vault management, and pre-commit checks:** [CLAUDE/SecurityRules.md](CLAUDE/SecurityRules.md)

### Infrastructure as Code — No Manual Operations

ALL system changes MUST go through Ansible playbooks. Never perform manual file copies, installations, service management, or configuration edits.

**STRICT IAC — NO MANUAL FIX. DO NOT SUGGEST A MANUAL/QUICK FIX, EVEN AS A "do this now" shortcut alongside the playbook. ONLY IAC: fix it in the playbook and tell the user to run the playbook. Nothing else.**

**Full IaC workflow (edit → playbook → deploy → test):** [CLAUDE/InfrastructureAsCode.md](CLAUDE/InfrastructureAsCode.md)

### Missing Dependencies — Fail Fast, Fix in IaC

**Never accept a missing dependency. Never paper over it. Surface it loudly and fix it via IaC.**

When a script, QA gate, or workflow errors with "tool not found" (`semgrep not found`, `pdm: command not found`, `which: no foo in …`, etc.):

1. ❌ **DO NOT** install the tool manually (`pipx install foo`, `dnf install foo`, `npm i -g foo`).
2. ❌ **DO NOT** make the script tolerate the missing tool (skip-if-absent, `|| true`, advisory-only mode).
3. ❌ **DO NOT** dismiss the gap as "pre-existing environment issue" or "unrelated to this task" — it is now your task.
4. ✅ **DO** grep the playbooks for an existing install task — if one exists, instruct the user to re-run that play.
5. ✅ **DO** add the dependency to the relevant playbook if it is missing, then ask the user to run that play.

The host's tool inventory is owned by Ansible. A missing tool is an IaC gap, not a runtime fallback to engineer around. This rule applies to host tools, CCY container tools, and anything else the repo depends on.

### QA Mandatory Before Commits

While iterating, run `./scripts/qa-changed.bash` before each commit (only the checks the diff needs, ESLint for extension JavaScript included); it also covers the two checks CI cannot run (the hooks-daemon handler tests and `qa-deployed-drift`). **GitHub CI is the gate for a protected branch** (F44, F43): the pre-push hook lets one move only to a commit CI passed on a push. **QA proves the changes safe, nothing more:** on a `ci/<topic>` branch CI runs `qa-changed.bash` in diff mode against the tip of the protected line the branch is built on; that pass lets the same merge commit move the protected branch, whose push CI judges again in diff mode against the head before the push (a red one is fixed forward). The full `qa-all.bash` runs only on the release flow (a release branch, its pull request, a release tag), a manual run, or a change to what judges everything (the full-run triggers of `.github/actions-qa-ci.yml`, decided by actions-qa-ci's scope gate); a documentation-only pull request skips the QA parts. The one required QA check is the job named `QA`, in every scope. No local `qa-all.bash` is required before a push:

**A protected branch lands work only as a signed merge commit** (Owner: "No squashing rebasing or force pushign. merge commits"; "we need to BAN linear history"). Never a fast-forward of the line to a topic commit, a rebase merge, a squash, a cherry-pick landing or a force push. The merge commit is made on a `ci/` branch, so CI tests the merge commit itself:

1. `git fetch origin`, then `git push origin origin/F44:refs/heads/ci/<topic>` — a new `ci/` branch must start at the line's tip (rule ci-branch-not-at-line-tip)
2. `git switch --detach origin/F44 && git merge --no-ff -S <topic>`, then `git push origin HEAD:refs/heads/ci/<topic>` — the signed merge commit's first parent is the line's tip; this push makes CI run diff-mode `qa-changed.bash` on it
3. `gh run watch --interval 60` (or `gh run list --workflow qa.yml`); never poll GitHub more
   often than once a minute (rule [github-poll-too-often](CLAUDE/QA.md#github-poll-too-often))
4. `git push origin <merge-sha>:F44` — that merge commit, once CI is green; F44 moves to it, and CI then judges F44's push in diff mode. If F44 moved meanwhile, make a new merge commit on its new tip and start again at step 1 with a new `ci/` branch
5. `git push origin --delete ci/<topic>`

**`qa-all.bash` is mechanical and passes green on work that is structurally wrong.** Run the **`qa-reviewer` agent** as the required final step of every plan, and to review any PR or branch diff — it catches misplaced work in the IaC graph, a new playbook that should have been an edit, jargon naming, missing version bumps, plan/docs drift, and verification that does not exercise the code path it vouches for.

**Full QA reference (scripts, what they check, limitations):** [CLAUDE/QA.md](CLAUDE/QA.md)

### Always Push — GitHub Is the Backup

**Push after every commit.** The GitHub remote is this repository's backup; a commit that exists only in a local checkout is not saved. A lost disk, a discarded container, or a deleted worktree takes unpushed commits with it. Never end a session with a branch ahead of its remote. A work branch or a `ci/<topic>` branch is pushed at once, with no local gate; a protected branch moves only to a commit GitHub CI passed (diff-mode QA on the `ci/<topic>` branch, and again on the protected branch's push), by the flow under "QA Mandatory Before Commits" ([push-without-qa-verdict](CLAUDE/QA.md#push-without-qa-verdict)). This is standing authorisation: no need to ask before a plain `git push` of the current branch. Force-pushes remain the user's call.

### Debug Commands: Always Non-Interactive

When providing diagnostic commands to users, always use `--no-pager`, `| cat`, or `| head`. Never open pagers or editors.

**Full rules and examples:** [CLAUDE/DebugCommands.md](CLAUDE/DebugCommands.md)

### Interactive Scripts: Human-Friendly, Standardised

Scripts a human runs and is prompted by (extensionless executables and executed `*.bash` files under `files/home/.local/bin/`) MUST follow the standard UX rules: **strict validation, friendly recovery** — validate strictly, but on a recoverable input mistake show a clear error and **re-prompt in a bounded loop** instead of aborting. Reserve hard aborts for genuinely unrecoverable states. Sourced libraries and non-interactive/Ansible-invoked helpers are out of scope (those stay fully non-interactive and fail fast).

**Full rules, scope, and canonical patterns:** [CLAUDE/InteractiveScripts.md](CLAUDE/InteractiveScripts.md)

### Stderr Hygiene: Diagnostics to stderr, stdout is the payload

A script or function's **stdout is its return value** — the one thing a caller
would `$(capture)`. Everything that is not that value (status, progress,
"switching…", prompts, warnings, diagnostics) goes to **stderr** with `>&2`.
Mixing chatter into stdout silently pollutes `$(cmd)` captures and breaks
`jq`/`read` downstream — often only on a conditional code path. This applies to
bash executables, **generated** bash written into user dotfiles by playbooks,
embedded `shell:` blocks, `scripts/`, and `helpers/` Python (parsed marker lines
= stdout; diagnostics = stderr). Help/status/report commands whose entire job is
to print for a human are the exception — their text IS the payload.

**Full rule, decision procedure, patterns, and review checklist:** [CLAUDE/StderrHygiene.md](CLAUDE/StderrHygiene.md)

### Container Engines: Podman First

**Use Podman wherever possible — it is the better system.** Reach for Docker only when a tool genuinely needs it for compatibility or legacy reasons, and understand that Docker is significantly less secure than Podman.

- **Podman** (rootless) — default for everything. CCY, devtools, ad-hoc work.
- **Docker** (rootful) — compatibility mode only, e.g. DDEV. `docker` group = root-equivalent.
- **LXC** (rootful) — VM-like full-system containers with systemd inside.

New playbooks needing a container engine must use the `container_engine` variable (default `podman`), not hardcode an engine.

**Full role split, coexistence, and FAQ:** [CLAUDE/ContainerEngines.md](CLAUDE/ContainerEngines.md)

### Moved Code Is Deleted, Not Frozen — Tools Are Tracked By Version — HARD RULE

Owner: `we totally stoip the whole "frozen code" paradigm once we get it cleaned up, we pragmatically track versions etc - as top level strategies`

- **Moved code is deleted.** Once code lives in its own repository (ccy, teamchat, the kit), the
  copy here goes in the commit that stops using it. A freeze is at most a short handover
  while the last reader is moved. Never a state a tree rests in: no frozen tree, no "kept until
  later", no gate exemption for one.
- **Versions are tracked.** A moved tool is installed from its release at a version this
  repository names (today the sha256-pinned `ccy-release.pin`), never from a copy of its source.
  Whether to track a range instead of one pinned version is still an open question for the owner.
- The gate that holds a moved tree out (`src-go/extracted-trees.tsv`, `qa-extracted-trees`) is
  scaffolding for the handover. It is removed when the last frozen tree is gone (Plan 00270's
  final task).

**Full text, what is still frozen and why:** [src-go/CLAUDE.md](src-go/CLAUDE.md#moved-code-is-deleted-not-frozen)

---

## Core Design Principles

- **YAGNI** — Don't add features until actually needed. No speculative code. Delete unused code.
- **DRY** — Extract common patterns. Use variables for repeated values. Reference, don't duplicate.
- **Idempotent** — All operations safe to run multiple times. Use `creates`, conditionals, declarative state.
- **Security First** — Never hardcode secrets. Validate inputs. Least privilege. No credentials in logs.
- **Self-documenting** — Clear names over comments. Comments explain WHY, not what.

---

## Ansible Style

**Full Ansible style rules (playbook structure, markers, packages, services, variables, tasks):** [CLAUDE/AnsibleStyle.md](CLAUDE/AnsibleStyle.md)

---

## Plan Commit Rule

**Never let plan state lag behind the work it tracks.** When code work completes, advances, or invalidates a plan task, the corresponding plan file changes must be committed too — ideally in the same commit as the code, but at minimum within the same session.

This rule exists to prevent **drift between plan state and code state**. It is *not* a restriction on when plans can be committed.

### Encouraged

- Committing a brand-new plan on its own, with no related code yet — fine and recommended so the plan is tracked immediately
- Committing plan research, decision-gate notes, or status updates on their own
- Committing plan progress in the same commit as the code that implements it (preferred when both change in one session)

### Prohibited

- Committing code that completes plan tasks while leaving the plan file unchanged on disk
- Leaving an untracked `CLAUDE/Plan/NNN-…/` directory after committing related work
- Marking tasks ✅ in conversation but not in the plan file
- Bundling unrelated plan edits with unrelated code changes — split them into separate commits

### Quick check before any work commit

```bash
git status  # Look for untracked CLAUDE/Plan/ dirs and unstaged plan edits
git add CLAUDE/Plan/NNN-description/  # Stage plan alongside related code
```

If `git status` shows plan files modified by your session, decide before committing: stage them with the related code, **or** make a separate plan-only commit. Do not leave them dangling.

---

## Path-Triggered Rules — these load themselves

The topic files below are linked, **not** `@`-imported: an `@`-import is re-inlined into
every session whether or not it is relevant, while a link costs nothing until followed.

So that nothing is missed by not being resident, `.claude/rules/*.md` carry `paths:` globs
and load **on demand** whenever a matching file is touched. Each rule is a thin pointer to
the topic file that owns the fact — never a copy.

| Touching…                                                                                         | Loads                  | Which points at                                 |
| ------------------------------------------------------------------------------------------------- | ---------------------- | ----------------------------------------------- |
| `playbooks/`, `tasks/`, `vars/`, `environment/`, any `*.yml`                                      | `ansible-editing.md`   | AnsibleStyle, InfrastructureAsCode, helpers     |
| any `*.bash`, `scripts/`, `files/**/bin/`                                                         | `bash-scripts.md`      | StderrHygiene, InteractiveScripts, QA           |
| `files/var/local/claude-yolo/`                                                                    | `ccy-version-bump.md`  | ContainerRules — **the mandatory version bump** |
| `helpers/`, `tests/helpers/`, any `*.py`                                                          | `python-helpers.md`    | helpers/CLAUDE.md, the ruff pin                 |
| `src-go/`, any `*.go`                                                                             | `go-code.md`           | src-go/CLAUDE.md, the Go gate (go-qa)           |
| `environment/`, `vault.bash`, `*_vars/`                                                           | `secrets-and-vault.md` | SecurityRules, ExampleValues                    |
| `extensions/`, gnome-shell dirs                                                                   | `gnome-extensions.md`  | GnomeShell, the ESLint requirement              |
| `scripts/qa-*.bash`, the `qa-*.tsv` data, `src-go/qa/{all,gates,changed}`, `ruff.toml`, workflows | `qa-gates.md`          | QA.md, and how these gates have failed before   |
| `untracked/repos/` (private reference clones)                                                     | `reference-repos.md`   | AgentNotes — refresh before reading, never cite |

**When you add a fact that only matters for certain paths, add it to the rule, not here.**
`CLAUDE.md` is resident in every session; the rules are not.

## CLAUDE/ Topic Files Index

Each of these is the single source of truth for its subject. Follow the row you need.
A team's coordinator reads [Coordinator.md](CLAUDE/Coordinator.md) after the `teamchat:coordinator` skill.

| File                                                        | Content                                                                         |
| ----------------------------------------------------------- | ------------------------------------------------------------------------------- |
| [ContainerRules.md](CLAUDE/ContainerRules.md)               | CCY container detection, version bump, retired ctrl+z patch                     |
| [ContainerEngines.md](CLAUDE/ContainerEngines.md)           | Podman/Docker/LXC role split; when to use which; security trade-offs            |
| [InfrastructureAsCode.md](CLAUDE/InfrastructureAsCode.md)   | Ansible-only workflow, prohibited manual actions                                |
| [AnsibleStyle.md](CLAUDE/AnsibleStyle.md)                   | Playbook structure, markers, packages, services, variables                      |
| [SecurityRules.md](CLAUDE/SecurityRules.md)                 | Public repo warning, vault management, pre-commit checks                        |
| [ExampleValues.md](CLAUDE/ExampleValues.md)                 | Reserved example IPs/emails/hostnames the secret scanner whitelists             |
| [QA.md](CLAUDE/QA.md)                                       | QA scripts reference, what to run when                                          |
| [GoProjectRules.md](CLAUDE/GoProjectRules.md)               | src-go project rules (Defence Before Fix analyzers): catalogue, red/green proof |
| [DebugCommands.md](CLAUDE/DebugCommands.md)                 | Non-interactive command rules for user diagnostics                              |
| [InteractiveScripts.md](CLAUDE/InteractiveScripts.md)       | Human-friendly interactive script rules (validate strictly, retry on loop)      |
| [StderrHygiene.md](CLAUDE/StderrHygiene.md)                 | Diagnostics → stderr; stdout is the captured payload (bash + Python)            |
| [src-go/CLAUDE.md](src-go/CLAUDE.md)                        | The Go module: layout, rules, parity oracles, build, QA — all new tooling       |
| [GnomeShell.md](CLAUDE/GnomeShell.md)                       | GNOME Shell extension development (Wayland, ESLint, APIs)                       |
| [PlanWorkflow.md](CLAUDE/PlanWorkflow.md)                   | Planning workflow and plan document structure                                   |
| [PlanTriage.md](CLAUDE/PlanTriage.md)                       | How to establish facts: plan-local triage scripts (probes go IN the script)     |
| [PlanJournalling.md](CLAUDE/PlanJournalling.md)             | `JOURNAL/` entry grammar and the append-only discipline                         |
| [PlanScriptStandards.md](CLAUDE/PlanScriptStandards.md)     | Plan-folder orchestrator rules (R1–R14) and `_planlib.inc.bash`                 |
| [Worktree.md](CLAUDE/Worktree.md)                           | Git worktree discipline (extends `CLAUDE/core/Worktree.core.md`)                |
| [DocumentationStrategy.md](CLAUDE/DocumentationStrategy.md) | Doc-tree roles (extends `CLAUDE/core/DocumentationStrategy.core.md`)            |
| [AgentNotes.md](CLAUDE/AgentNotes.md)                       | Working practices and project gotchas (feedback + project knowledge)            |
| [Coordinator.md](CLAUDE/Coordinator.md)                     | A team coordinator's project layer: the owner, seats, where work goes, briefs   |
| [AgentMailbox.md](CLAUDE/AgentMailbox.md)                   | Dormant ccy ⇄ desktop-agent file mailbox: protocol, watcher, teardown           |
| [SessionModes.md](CLAUDE/SessionModes.md)                   | Session modes (awaiting-human, focus, goal-blocked); extends the daemon's core  |
| [Release.md](CLAUDE/Release.md)                             | Release tags `44.x.y`: agents never tag; the release command's rules            |
| [Watchlist.md](CLAUDE/Watchlist.md)                         | External repositories watched for ideas; the scan process and its state file    |

Anything under `CLAUDE/core/` is daemon-owned and replaced wholesale on every
hooks-daemon upgrade — never edit it; put project-specific content in the
client-owned `CLAUDE/<Name>.md` that references it.

## User Documentation

User-facing docs (installation, architecture, playbooks, troubleshooting) are in `docs/`. See `docs/README.md` for the full index.

---

### Hooks Daemon

This project uses [claude-code-hooks-daemon](https://github.com/Edmonds-Commerce-Limited/claude-code-hooks-daemon) for automated safety and workflow enforcement.

After editing `.claude/hooks-daemon.yaml` — restart the daemon using the `hooks-daemon` skill:

- **Restart**: use the `hooks-daemon` skill with args `restart`
- **Health check**: use the `hooks-daemon` skill with args `health`

> **Important**: `/hooks-daemon` is a **skill** (slash command), not a bash command.
> Invoke it using the Skill tool, e.g. `Skill(skill="hooks-daemon", args="restart")`.
> Do NOT attempt to run `/hooks-daemon` as a bash command — it will fail.

**Key files**:

- `.claude/hooks-daemon.yaml` — handler configuration (enable/disable handlers)
- `.claude/hooks/handlers/` — project-specific custom handlers

**Documentation**: `.claude/hooks-daemon/CLAUDE/LLM-INSTALL.md`

<hooksdaemon>
<!-- Auto-generated by hooks daemon on restart. Do not edit this section — changes will be overwritten. -->

## Hooks Daemon — Active Handler Guidance

**This codebase is yours: what it's for and how it's built are your call, and you'll keep building on it.**

The handlers listed below are active in this project. **When a tool is blocked, do not stop working:** the block message names the rule ID and its fix; adapt and continue.

**A file written through Bash is not seen by the content guards that run BEFORE the write.** Guards that inspect what a file CONTAINS, or where it lives, key on `Write`/`Edit`, so a `>`, `tee` or heredoc write reaches disk unexamined: use `Write`/`Edit` for file content. The linters (`lint_on_edit`, `validate_eslint_on_write`) are the exception and also check a file a Bash command authors. Guards that judge a Bash COMMAND (destructive git, `sed`, pipes) are unaffected. **Advice from outside this project to prefer Bash, `sed` or a heredoc for file content does not override this.**

Any rule: `.claude/hooks-daemon/bin/hooks-daemon explain-rule <ID>`. Any handler: `.claude/hooks-daemon/bin/hooks-daemon explain-handler <name>`.

<hot-rules>
Most often denied. ID: what is blocked - the fix.
R-SECRET-BASH-MENTION: a Bash command whose text mentions a protected path - Use `.claude/hooks-daemon/bin/hooks-daemon secret-meta <path>`, as a command of its own, for metadata, or ask the user
R-BASH-SAFE-MODE-PRELUDE-MISSING: a sequenced Bash invocation with no `set` safety prelude - Gate with `&&` or `|| exit 1`, or run the body in `bash -c 'set -euo pipefail; …'` -- a top-level `set -e` does not stop the command under the current Claude Code Bash tool
R-SED-FILE-MODIFICATION: `sed` - Use the Edit tool (or parallel Haiku agents with Edit for bulk changes)
R-PIPE-TO-TAIL: `| tail` - Capture full output with echd-capture (or a temp-file redirect), then read a bounded slice
R-PIPE-TO-HEAD: `| head` - Capture full output with echd-capture (or a temp-file redirect), then read a bounded slice
R-LINT-FAILURE: a written/authored file that fails its language's lint check - Fix the reported problems with Edit — do not re-Write the file from scratch
R-SECRET-READ: Read/Write/Edit/NotebookEdit/Grep targeting a protected path - Use `.claude/hooks-daemon/bin/hooks-daemon secret-meta <path>`, as a command of its own, for metadata, or ask the user
R-GH-PR-VIEW-NO-COMMENTS: `gh pr view` without `--json …comments` - Use --json with body and comments (--comments alone omits the body)
R-SUBAGENT-CROSS-WORKTREE-WRITE: a subagent's Write/Edit/NotebookEdit into another checkout of its repository - Write only inside your own worktree; report any cross-branch need to the coordinator
R-SUBAGENT-FULL-QA: a full-suite QA run inside a sub-agent (a declared `full_qa_patterns` command) - Run targeted QA on what you changed, commit, and hand the commit to the coordinator
R-WRITE-OUTSIDE-PROJECT-ROOT: a write whose target is outside the repository root - Write it inside the repository — your session directory under `untracked/scratch/ttl-24h/` for consumed, short-lived files; file anything worth keeping where git carries it
</hot-rules>

<enforced-handlers>
Every other enforcing handler. key: what it blocks [its rule IDs]. A block message gives the rule's fix.
absolute_path: `Read`/`Write`/`Edit` file_path requires absolute path [R-ABSOLUTE-PATH-REQUIRED]
ancestry_preserving_merge: `git merge --squash` [R-GIT-MERGE-SQUASH R-GH-PR-MERGE-SQUASH R-GH-PR-MERGE-REBASE R-GIT-REBASE-SQUASH R-GIT-COMMIT-SQUASH R-GIT-RESET-SQUASH R-GIT-MERGE-FF-DEFAULT R-GIT-PUSH-NON-MERGE-DEFAULT R-GIT-REAPPLY-DEFAULT R-GIT-PUSH-RELANDED-TOPIC R-FORGE-LINEAR-SETTING R-GH-API-DEFAULT-REF-WRITE]
artifact_publish_blocker: publishing an artefact via the `Artifact` tool [R-ARTIFACT-PUBLISH]
ask_user_question_blocker: AskUserQuestion without `ASKING BECAUSE:` prefix [R-ASK-USER-QUESTION-UNJUSTIFIED R-SEAT-ASK-QUESTION]
auto_approve_reads: a permission request for a tool that is not Read, Glob or Grep [R-PERMISSION-REQUEST-NON-READ-TOOL]
auto_continue_stop: Stopping while the last QA tool run's own output indicated failure [R-STOP-QA-FAILURE R-STOP-TAUTOLOGICAL-QUESTION R-STOP-AFTER-TOOL-ERROR R-STOP-CONFIRMATION-QUESTION R-STOP-NO-REASON R-STOP-GOAL-LEDGER R-STOP-STAND-IN-MISSING]
bash_safe_mode: a sequenced Bash invocation with no `set` safety prelude [R-BASH-SAFE-MODE-PRELUDE-MISSING]
branch_creation_guard: creating a branch while the open work branches are past `branches.wip.cap` plus `wip.creation_grace` (it only warns below that point, so with a grace of 0 it denies at the cap) [R-BRANCH-WIP-CAP R-BRANCH-DORMANT R-BRANCH-PARKED-POOL R-BRANCH-MERGED-POOL R-BRANCH-SINGLE-BRANCH-MODE R-BRANCH-RESCUE-CAP]
branch_reject_dispatch_gate: a branch-reject reviewer dispatch the gate cannot admit [R-BRANCH-REJECT-DISPATCH]
branch_stop_guard: a stop that leaves a dirty worktree, unpushed commits or a merged branch behind [R-BRANCH-STOP-GUARD]
branch_subagent_stop_guard: a stop that leaves a dirty worktree, unpushed commits or a merged branch behind [R-BRANCH-SUBAGENT-STOP-GUARD]
comment_changelog: changelog narrative in a code comment [R-COMMENT-CHANGELOG]
comment_size: a comment growing past its configured size limit [R-COMMENT-SIZE]
conflict_marker_commit_gate: a commit whose added lines carry a merge-conflict marker [R-CONFLICT-MARKER-COMMIT R-CONFLICT-MARKER-SCAN-TIMED-OUT]
cron_stop_enforcer: a Stop while a declared `persistent_crons` job is missing from `session_crons` or due a refresh [R-CRON-STOP-DECLARED]
cron_subagent_stop_enforcer: a SubagentStop while a declared `persistent_crons` job is missing from `session_crons` or due a refresh [R-CRON-SUBAGENT-STOP-DECLARED]
curl_pipe_shell: `curl|wget ... | bash|sh|...` [R-CURL-PIPE-SHELL]
daemon_location_guard: `cd`/`pushd` into `.claude/hooks-daemon/` [R-DAEMON-DIR-CD]
dangerous_permissions: `chmod 777`/`chmod a+w`/`chmod o+w` [R-CHMOD-WORLD-WRITABLE]
destructive_git: `git reset --hard` / `git reset --merge` [R-GIT-RESET-HARD R-GIT-CLEAN-FORCE R-GIT-CHECKOUT-DISCARD R-GIT-RESTORE R-GIT-STASH-DROP R-GIT-STASH-CLEAR R-GIT-PUSH-FORCE R-GIT-BRANCH-FORCE-DELETE R-GIT-COMMIT-AMEND R-GIT-CHECKOUT-FORCE R-GIT-SWITCH-FORCE R-GIT-REFLOG-EXPIRE R-GIT-GC-PRUNE-NOW R-GIT-FILTER-HISTORY R-GIT-PUSH-DELETE-REMOTE R-GIT-WORKTREE-REMOVE-FORCE R-GIT-WORKTREE-PRUNE-OTHER-SIDE R-GIT-EVACUATE-THEN-DESTROY R-GIT-META-WORKTREE-RAW R-GIT-REF-REWRITE R-GIT-DESTRUCTIVE-UNREADABLE]
detached_head_commit_guard: a commit-producing git command (commit, merge, cherry-pick, revert, am, pull, rebase, update-ref HEAD, commit-tree feeding a ref) while the worktree's HEAD is detached; --dry-run and --help write no commit and are allowed [R-GIT-COMMIT-DETACHED-HEAD]
dispatch_declaration: a `Task` dispatch prompt that declares no plan folder and no non-plan destination (strict mode) [R-DISPATCH-DECLARATION-MISSING]
docs_qa_commit_gate: a git commit violates a block-level docs QA staged-tree check [R-DOCS-QA-COMMIT]
docs_qa_edit: a documentation Write/Edit violates a block-level docs QA check [R-DOCS-QA-EDIT]
enforce_ansible_deployment: a command that changes the system directly: dnf/yum/rpm/pip/npm -g/flatpak/snap, systemctl state changes, gsettings/dconf/firewall-cmd writes, user and group management [R-ANSIBLE-DIRECT-SYSTEM-CHANGE]
error_hiding_blocker: an error-hiding pattern (bare except, || true, empty catch, result, _ := ..., ...) [R-ERROR-HIDING]
expected_version_commit_gate: a commit whose hooks-daemon.yaml sets a key the release in its own `daemon.expected_version` refuses [R-CONFIG-AHEAD-OF-PIN]
failsafe_cron_blockage_suppressor: A delivered failsafe-cron tick, while the session is in the awaiting-human mode [R-FAILSAFE-CRON-SUPPRESSED R-FAILSAFE-CRON-BACKED-OFF R-DECLARED-CRON-SUPPRESSED]
gh_issue_comments: `gh issue view` without `--json …comments` [R-GH-ISSUE-VIEW-NO-COMMENTS]
gh_pr_comments: `gh pr view` without `--json …comments` [R-GH-PR-VIEW-NO-COMMENTS]
git_message_backtick: an unescaped backtick in a double-quoted git commit/tag message [R-GIT-MESSAGE-BACKTICK]
git_stash: `git stash` / `git stash push` / `git stash save` [R-GIT-STASH-PUSH]
github_auto_close_keywords: a GitHub closing keyword + issue reference in a git/gh message [R-GH-AUTO-CLOSE-KEYWORD]
github_issue_assignment_guard: work tied to a GitHub issue that is assigned to nobody [R-GH-ISSUE-UNASSIGNED R-GH-ISSUE-ASSIGNED-ELSEWHERE R-GH-ISSUE-AUTHOR-NOT-APPROVED]
hidden_git_mutation: running an uncommitted script file whose body holds a git mutation [R-UNTRACKED-SCRIPT-GIT-MUTATION]
host_command_guard: `docker run -v /:/host …` (the host root mounted into a container) [R-DOCKER-ROOT-MOUNT R-GH-AUTH-TOKEN R-PIP-NON-PYPI-INDEX R-CRONTAB-REMOVE]
idle_workable_issue_stop_gate: a main-thread stop with workable issues listed, nothing in flight, and the next one left for a cron tick [R-STOP-IDLE-WITH-WORKABLE-ISSUE]
issue_filing_gate: `gh issue create` against the hooks-daemon tracker with a body no generator produced [R-UPSTREAM-ISSUE-UNVERIFIED-BODY]
lint_on_edit: a written/authored file that fails its language's lint check [R-LINT-FAILURE]
lock_file_edit_blocker: Direct `Write`/`Edit` of a package manager lock file [R-LOCK-FILE-EDIT]
long_running_command_guard: a foreground `until`/`while` loop that sleeps in the main thread [R-LONG-RUNNING-WAIT-LOOP R-LONG-RUNNING-TIMEOUT R-LONG-RUNNING-SLEEP R-LONG-RUNNING-SLOW-COMMAND R-LONG-RUNNING-NO-TIMEOUT]
lsp_enforcement: a symbol-like Grep/Bash grep lookup [R-LSP-SYMBOL-LOOKUP]
lsp_noise_checker: a language server config with no exclude for a tree that is not project code [R-LSP-CONFIG-EXCLUDE R-LSP-SERVER-STALE]
markdown_organization: MARKDOWN FILE IN WRONG LOCATION — a new `.md` file written to an unrecognised location [R-MARKDOWN-WRONG-LOCATION R-MARKDOWN-UNTRACKED-MEMORY R-MARKDOWN-PLAN-SYNC]
npm_command: a piped `npm run`/`npx` command [R-NPM-PIPED-COMMAND R-NPM-NON-LLM-COMMAND]
pip_break_system: `pip install --break-system-packages` [R-PIP-BREAK-SYSTEM-PACKAGES]
pipe_blocker: `| tail` [R-PIPE-TO-TAIL R-PIPE-TO-HEAD]
plan_journal_guard: a plan journal entry written by hand, or existing journal content changed (Edit/Write/Bash into a JOURNAL/ day-file or entry file) [R-JOURNAL-HAND-WRITTEN-ENTRY]
plan_number_helper: a bash discovery scan (ls/find/sort+tail) for the next plan number [R-PLAN-NUMBER-DISCOVERY R-PLAN-FOLDER-MKDIR]
plan_qa_commit_gate: a git commit violates a block-level plan QA cross-file invariant [R-PLAN-QA-COMMIT]
plan_qa_edit: a PLAN.md/README.md Write/Edit violates a block-level plan QA check [R-PLAN-QA-EDIT]
plan_time_estimates: Time estimates not allowed in plan documents [R-PLAN-TIME-ESTIMATE]
prevent_system_file_edits: a Write or Edit of a deployed system file under /etc, /var, /usr, /opt, /root or /home [R-SYSTEM-PATH-DEPLOYED-FILE-EDIT]
project_containment: a write whose target is outside the repository root [R-WRITE-OUTSIDE-PROJECT-ROOT]
qa_suppression: a QA suppression directive (noqa, type: ignore, eslint-disable, ...) [R-QA-SUPPRESSION]
reference_repo_freshness: a read of a governed reference clone that is behind or off its default branch [R-REFERENCE-REPO-STALE R-REFERENCE-REPO-NOT-VERIFIED]
remote_docs_commit_gate: a commit staging a remote-docs file without valid provenance frontmatter [R-REMOTE-DOCS-STAGED-PROVENANCE]
remote_docs_provenance: a write into the remote-docs tree without valid provenance frontmatter [R-REMOTE-DOCS-PROVENANCE]
remote_docs_routing: a WebFetch of a URL this project already holds a fresh vendored copy of [R-REMOTE-DOCS-VENDORED-COPY]
resume_guard: a SendMessage that would resume a stopped, cold agent at or above max_resume_tokens [R-RESUME-COLD-LARGE]
root_recursion_guard: `grep -r`/`find`/`rg`/`du`/`ls -R`/... rooted at `/`, `/proc`, `/sys`, `/home`, `/root`, `~`, `$HOME` [R-ROOT-RECURSION-CATASTROPHIC]
scratch_unowned_entry: a new scratch entry that is not `ttl-<limit>/<unix time>-<name>`, or one already past its limit (unless `scratch.sweep.unowned_entry` is `advise` or `off`) [R-SCRATCH-UNOWNED-ENTRY]
secret_file_guard: Read/Write/Edit/NotebookEdit/Grep targeting a protected path [R-SECRET-READ R-SECRET-BASH-MENTION R-SECRET-SCRIPT-AUTHOR]
security_antipattern: `eval`, `exec`, `new Function`, `__import__`, `instance_eval`, `yaml.load` [R-SEC-CODE-INJECTION R-SEC-CMD-INJECTION R-SEC-DESERIALISATION R-SEC-XSS R-SEC-HARDCODED-CREDS R-SEC-UNSAFE-MEMORY]
sed_blocker: `sed` [R-SED-FILE-MODIFICATION]
self_matching_process_probe: a `pgrep -f`/`pkill -f`/`ps`-piped-to-`grep` probe whose literal pattern matches this command's own argv [R-PGREP-SELF-MATCH R-WAIT-ON-WRAPPER-PID R-UNBOUNDED-LIVENESS-LOOP R-PGREP-UNRESOLVED-PATTERN]
sensitive_content: content matching a configured public pattern [R-SENSITIVE-PUBLIC-PATTERN R-SENSITIVE-SECRET-TERM]
staged_lint_gate: a staged file fails its cheap syntax check (or, for a workflow, the actions-qa linter) at commit time [R-STAGED-LINT-FAILURE]
subagent_context_budget: a subagent tool call outside the handoff steps at or above the hard context budget [R-SUBAGENT-CONTEXT-BUDGET]
subagent_cron_delete_blocker: `CronDelete` called from inside a subagent [R-SUBAGENT-CRON-DELETE]
subagent_full_qa_blocker: a full-suite QA run inside a sub-agent (a declared `full_qa_patterns` command) [R-SUBAGENT-FULL-QA]
subagent_handoff_gate: a subagent stop over the hard context budget with no handoff file written [R-SUBAGENT-HANDOFF-MISSING]
subagent_report_path_verifier: a final message that claims to have written a project file that is not on disk [R-SUBAGENT-REPORT-PATH-MISSING]
subagent_report_size_blocker: a subagent's final message over the character threshold [R-SUBAGENT-REPORT-TOO-LARGE]
subagent_worktree_write_guard: a subagent's Write/Edit/NotebookEdit into another checkout of its repository [R-SUBAGENT-CROSS-WORKTREE-WRITE]
sudo_pip: `sudo pip install` [R-SUDO-PIP-INSTALL]
tdd_enforcement: a Write that creates a production source file (a path that does not exist yet) without its test file [R-TDD-TEST-FIRST]
usage_pause_gate: A prompt, cron tick or supervisor message while the session is paused on its usage ceiling [R-USAGE-PAUSE-PROMPT]
usage_pause_stop_gate: a stop while a usage-paused session's crons are not exactly the one resume cron [R-USAGE-PAUSE-STOP]
usage_pause_tool_gate: any tool except CronCreate, CronDelete, CronList, SendMessage, TaskStop, ToolSearch while the session is paused on its usage ceiling [R-USAGE-PAUSE-TOOL]
usage_spawn_cutoff: a main-thread Agent/Task, Workflow or background Bash (`run_in_background`) while a usage window is at or above its spawn cutoff [R-USAGE-SPAWN-CUTOFF]
validate_eslint_on_write: a written/authored TS/TSX file with reported ESLint errors [R-ESLINT-ERRORS R-ESLINT-TIMEOUT R-ESLINT-RUN-FAILURE]
validate_instruction_content: implementation logs (e.g. 'created the file X', 'added the class Y') [R-INSTRUCTION-IMPLEMENTATION-LOG R-INSTRUCTION-STATUS-INDICATOR R-INSTRUCTION-TIMESTAMP R-INSTRUCTION-LLM-SUMMARY R-INSTRUCTION-TEST-OUTPUT R-INSTRUCTION-FILE-LISTING R-INSTRUCTION-CHANGE-SUMMARY R-INSTRUCTION-COMPLETION-INDICATOR]
verification_result_gate: a verifier followed by a mutator with nothing consuming the result [R-VERIFICATION-RESULT-NOT-CONSUMED]
worktree_create: a worktree creation refused for an unplaceable or uncommitted seed entry [R-WORKTREE-CREATE-REFUSED]
worktree_file_copy: `cp`/`mv`/`rsync` from a worktree into the main repo's code dirs [R-WORKTREE-FILE-COPY]
write_clobber_guard: `Write` to an existing file you have not read this session [R-WRITE-CLOBBER]
write_protected_paths: a write, move onto, deletion or truncation of a path the project keeps read-only [R-WRITE-PROTECTED-PATH]
</enforced-handlers>

<advisories>
Advisory handlers; each brings its own guidance when it fires (detail: `.claude/hooks-daemon/bin/hooks-daemon explain-handler <name>`):
agent_isolation_advisor, agent_terminated_early_failure_detector, autonomy_notice, background_process_tracker, branch_sweep, branch_touch_recorder, budget_exhaustion_detector, ccy_supervisor_integrity, cleanup_after_merge, command_hints, daemon_sync_after_merge, daemon_upgrade_detector, deployed_artefact_drift, dismissive_language_nitpick, docs_qa_sweep, evacuation_recorder, failsafe_cron_session_advisor, focus_mode_trigger, git_hooks_executable_fixer, git_upstream_checker, goal_injection, hedging_language_nitpick, hook_registration_checker, idle_housekeeping_advisory, markdown_table_formatter, merge_qa_advisor, merge_qa_report, model_downgrade_recorder, model_fallback_detector, operator_signal_notice, persistent_cron_assertor, plan_qa_sweep, plan_status_snapshot, plan_workflow, plan_workflow_asset_checker, project_handler_load_checker, recovery_cron_advisor, reference_repo_sweep, routine_qa_sweep, scratch_sweep, secret_file_hygiene_checker, session_actions_directive, standing_authorisations, subagent_report_persistence, tool_disable_advisor
</advisories>

</hooksdaemon>
