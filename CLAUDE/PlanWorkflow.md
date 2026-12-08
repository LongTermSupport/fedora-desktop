# Planning Workflow

**Read first:** [CLAUDE/core/PlanWorkflow.core.md](core/PlanWorkflow.core.md) — the
hooks-daemon's core guidance for this subject, and the baseline everything below
extends. That file is daemon-owned and overwritten on every daemon upgrade, so never
edit it and never copy its content here.

This document defines the planning workflow for the **fedora-desktop** repository — a
public Ansible Infrastructure-as-Code project that provisions a Fedora desktop. All
contributors and AI agents follow it so work stays trackable and the plan state never
drifts from the code state.

> **This repo is Ansible + Bash + GNOME-extension JavaScript — not a Python project.**
> The QA gate is `./scripts/qa-all.bash`. There is no `scripts/qa/`, no pytest, no
> coverage gate, and no TDD-handler workflow here. (Those belong to the hooks-daemon
> dependency, not to this repo.)

---

## Core Principles

1. **Plan before execute** — non-trivial work gets a documented plan before code changes.
2. **Break down complexity** — decompose multi-phase work into concrete, testable tasks.
3. **Track everything** — every task has a status; update it in real time.
4. **Document decisions** — capture the rationale for architectural choices.
5. **Plans are living documents** — update them as you learn.
6. **Never let plan state lag code state** — see the [Plan Commit Rule](../CLAUDE.md#plan-commit-rule).
7. **Fail fast** — the project's #1 rule applies to plan work too: surface problems, don't paper over them.

---

## Plan Structure

### Directory Layout

```
CLAUDE/
└── Plan/
    ├── 00035-gh-multi-account-hardening/
    │   ├── PLAN.md                 # Main plan document
    │   ├── {supporting-docs}.md    # Optional analysis / research docs
    │   ├── deploy.bash             # Optional: run the plan's Ansible deploy (HOST)
    │   ├── triage.bash             # Optional: confirm health pre-deploy / post-deploy
    │   ├── acceptance.bash         # Optional: plan-specific test/acceptance script
    │   └── assets/                 # Optional diagrams, logs, etc.
    ├── 00049-full-repo-audit/
    │   ├── PLAN.md
    │   ├── triage.bash
    │   └── research/
    ├── Completed/                  # Finished plans are moved here
    ├── Archive/                    # Superseded / historical plans
    └── README.md                   # Index of all plans
```

### Plan-Local Scripts & Artifacts — IN STONE

> **Every transient, plan-specific script or artifact lives INSIDE its plan
> folder — never at the project root.** A plan's own `deploy.bash`, `triage.bash`,
> test/`acceptance.bash`, fixtures, logs, and scratch files belong in
> `CLAUDE/Plan/NNNNN-name/`, so they travel with the plan into `Completed/` and
> never clutter the repo root.

**Canonical plan-local scripts** (all fail-fast, all HOST-run where they deploy or
touch the live system — never run Ansible inside the CCY container). They are
optional only for a plan that changes nothing outside the repo; see
[the rule below](#a-plan-blocked-on-needs-running-is-missing-a-script-not-waiting-for-a-human)
for when they are mandatory:

- **`deploy.bash`** — runs the plan's Ansible command(s) (e.g.
  `./playbooks/imports/.../play-foo.yml`). A thin, idempotent wrapper.
- **`triage.bash`** — gathers grounded facts. **Every diagnostic probe belongs
  in this script — never hand the user a one-off command to run in chat.**
  Full reference, patterns and checklist: [PlanTriage.md](PlanTriage.md).
  Run it **at planning stage** (to
  capture the current/broken state) **and/or after `deploy.bash`** (to verify the
  change landed). Read-only / non-destructive; safe to re-run.
- **Testing / `acceptance.bash`** (and any other test script) — plan-specific
  verification that is not a permanent repo gate.

**Build these on the sourced library, do not hand-roll them.** Source
[`CLAUDE/Plan/_planlib.inc.bash`](Plan/_planlib.inc.bash) and use its primitives
(`plan_init`, `plan_mode`, `plan_require_host`, `plan_prime_sudo`,
`plan_start_log`, `plan_ansible_playbook`,
`plan_deploy_leg`/`plan_gather_leg`, `plan_finish`). The rules, the canonical
bootstrap, and reference skeletons are in
[**PlanScriptStandards.md**](PlanScriptStandards.md).

> ### ⚠️ CORRECTION — `git rev-parse --show-toplevel` is WRONG here
>
> **This document previously told you to resolve the repo root with
> `git rev-parse --show-toplevel`. Do not do that.** `git rev-parse` answers about
> the **current working directory**, not about the script — so a plan script run
> *by path* from somewhere else resolves to whatever repo the shell happens to be
> sitting in.
>
> That is not hypothetical. Plan 00068's `triage.bash` followed this guidance, was
> run by path from another repository's root, wrote its report into **that** repo,
> and its deployed-vs-checkout drift probe compared against a path which does not
> exist there — so the one check that mattered reported
> `Could not checksum both files` instead of failing. The advice was followed
> faithfully, which is exactly why fixing the single script would have fixed
> nothing.
>
> **This repo is also routinely checked out INSIDE another one** (example-team keeps
> it at `untracked/repos/fedora-desktop`), and both repos have an `ansible.cfg` at
> their root — so root resolution must additionally stop at the repository
> boundary, or it silently resolves to the parent repo and *appears to work*.
>
> **Use the bootstrap in [PlanScriptStandards.md](PlanScriptStandards.md) R1**: a
> script-relative marker walk, filesystem-only (no `git` at all), bounded by
> `.git`. The original reasoning below was right — the path must survive the move
> into `Completed/` and must not be a fixed `../` hop; only the mechanism was
> wrong.

### A plan blocked on "needs running" is missing a script, not waiting for a human

**"This needs a HOST run" is not a status a plan may rest in. It is a script that has
not been written yet.**

An agent working here cannot run Ansible — the container rule is absolute — so every
plan that changes the machine reaches a point where a human must run something. That
point is fine. What is not fine is arriving there with the instructions in prose, in a
chat message, or spread across a task list, because then the plan's remaining cost is
*working out what to type*, and that cost is paid again by whoever picks it up next.
Plans sit unfinished for weeks on work that is ten minutes of typing nobody can
reconstruct.

So, for any plan whose remaining work touches the host:

- **`deploy.bash` is mandatory.** Everything the host needs, in the order it needs it,
  with its **header comment** naming what the run changes. Never a list of
  `ansible-playbook` lines in a message — the same rule [PlanTriage.md](PlanTriage.md)
  already sets for probes, for the same reason: a command in chat is a command nobody
  can re-run, review, or correct. It does **not** stop to ask permission to proceed:
  running it is the consent (R8).
- **`acceptance.bash` is mandatory**, and it renders the verdict `deploy.bash` must not
  (R9). It carries a **coverage line** — `COVERAGE: n of m checks executed` — and
  **rejects an incomplete run even with zero failures**. A gate that skipped half its
  checks and printed only passes is indistinguishable from one that passed.
- **Anything a script genuinely cannot establish** — a Wayland session, a monitor
  replugged by hand, a reboot — is named by the script as NOT ESTABLISHABLE and listed
  for the human. It is never quietly omitted, and it never counts as a passed check.

**Every host run reaches the owner through
[`CLAUDE/Plan/meta-deploy.bash`](Plan/meta-deploy.bash), and nothing else.** Its queue,
`CLAUDE/Plan/meta-deploy.list` (one entry per line; `#` comment lines say what the entry
will do), holds, at every commit, exactly what needs running now: a plan folder (its triage,
`deploy.bash` and `acceptance.bash` run in order), a playbook path for a change no plan
owns, or `changed-plays` for every play changed since it ran here. When work needs a host run, the same commit adds it to that file, and the team's host agent
is asked to run `./CLAUDE/Plan/meta-deploy.bash` (the owner only where there is no host
agent), with what it will do. Never hand over individual plays or scripts, and never say `git pull` first (the
container works in the host's own checkout). Remove an entry once it has run and passed, in
the commit that records the pass (ask for the run's summary lines back: they live only on the
machine that ran it), and at the latest when the plan is marked Complete. No entry asks the
owner anything: a step that must is run by hand, never queued.
A run that needs a logout before its acceptance can judge it goes in two rounds: the deploy
now, the plan (deploy again, then acceptance) after the logout. The full standing rule:
[AgentNotes.md](AgentNotes.md#meta-deploybash-is-how-host-runs-reach-the-owner--keep-its-list-exact).

A failing plan **does not abort the batch**, but its own `acceptance.bash` **never** runs
when its `deploy.bash` failed, because those two are not independent.

### All three write their own log — not just `triage.bash`

**Every plan-local script records its full output, via `plan_start_log`.** A
failed deploy that exists only in the operator's terminal scrollback can reach an
agent only by being copy-pasted back by hand, which is the precise workflow
[PlanTriage.md](PlanTriage.md) exists to eliminate. A deploy that fails, and an
acceptance gate that returns a verdict, are exactly the output worth keeping.

```bash
# After argument parsing (so `--help` never creates directories), before the work:
plan_start_log auto
```

That is the whole of it. `plan_start_log auto` creates
`untracked/plan-runs/<plan>/<script>/<timestamp>/`, exports it as `PLAN_RUN_DIR`,
and announces the path itself; `plan_finish` prints it again at the end.
[PlanScriptStandards.md](PlanScriptStandards.md) R4 is the reference.

> **CORRECTION**: this section previously told you to `mkdir -p "$PLAN_DIR/logs"`
> and `exec > >(tee "$LOG") 2>&1`. **Both halves are wrong and both caused real
> damage.** A `>(…)` process substitution cannot be waited on, so the final
> buffered chunk — the lines written as a run is dying, which is the only part a
> failed deploy is read for — can be missing from the file. And a plan-local
> `logs/` tree is gitignored, so it travels into `Completed/` as an untracked
> orphan that `git mv` leaves behind at the old path. R4 forbids the hand-rolled
> form for exactly these reasons.

What the run log must still satisfy, all of which `plan_start_log` handles:

- The path is derived from the **script**, not the caller's cwd, so it keeps
  working when the plan is archived and when the script is run by path from
  another repo.
- The log sits **inside the repo** under `untracked/`, so it is readable from a
  CCY container at the same repo-relative path with no copy-paste — while never
  reaching this public repo, which matters because deploy and triage output names
  hosts, units, private addresses and home directories.
- It goes **under `untracked/`, never beside the plan's tracked files**, so there
  is nothing to clean up when the plan closes.
- Arm it **after** option parsing and any `--list`/`--help` branch, so `--help`
  creates no directories.
- The case to check is the **failing** one: a script that writes to both streams
  and then exits non-zero must keep its exit code, and its final `VERDICT:` line
  must still reach the file. `plan_start_log` uses a named pipe whose writer it
  can wait on, which is what makes that guarantee available at all.

**The dividing line — transient vs. persistent:**

- **Transient (→ plan folder):** anything whose usefulness ends with the plan —
  one-off deploy/triage wrappers, plan acceptance tests, migration scripts,
  captured output, scratch fixtures.
- **Persistent (→ `scripts/`, `tests/`, `helpers/`, etc.):** anything that stays
  useful after the plan ships — a permanent QA gate wired into `qa-all.bash`, the
  regression unit suite under `tests/`, a reusable helper under `helpers/`, a
  user-facing tool under `files/`. These are deliverables, not plan scaffolding.

> **Rule: NO project-root-level scripts or artifacts that are not persistently
> relevant and useful.** If it only matters while this plan is in flight, it goes
> in the plan folder. When in doubt, ask: *"after this plan is Complete and moved
> to `Completed/`, would anyone still run this from the repo root?"* — if no, it is
> plan-local.

(Plan-folder `*.bash` is still discovered and linted by `qa-bash.bash` /
`qa-all.bash` — being plan-local does not exempt a script from QA.)

### Plan Numbering — the git counter is authoritative

Plan numbers are **5 digits, zero-padded** (`00049-`, `00050-`). The next number is held
in git config, **not** derived from a folder scan (folder scans miss `Completed/` and
disagree across branches — the `plan_number_helper` handler will block such scans).

**To scaffold a new plan folder**, use the bundled script — it reads the counter
atomically, allocates the next number, and creates the `NNNNN-name/PLAN.md` skeleton:

```bash
CLAUDE/Plan/mkplan.bash "descriptive-kebab-name"
```

The `PLAN.md` skeleton is rendered from the tracked, project-owned template
`CLAUDE/Plan/_TEMPLATE_.md` (placeholders `{{PLAN_NUMBER}}`, `{{PLAN_TITLE}}`,
`{{CREATED_DATE}}`, `{{OWNER}}`) — customise that file freely; it is seeded from the
daemon default when missing and never overwritten on upgrade. The script's built-in
skeleton is only a fallback for when no `_TEMPLATE_.md` exists.

**To read the next number only** (without creating a folder):

```bash
git config --local hooksdaemon.latestPlanNumber   # authoritative latest, e.g. 50
```

Add 1 and zero-pad → `00051-description/`. The hooks daemon advances this counter
automatically whenever a plan is created.

---

## Plan Document Structure

Every `PLAN.md` follows this shape. **Do not include effort estimates, durations, target
dates, or a timeline** — the `plan_time_estimates` handler blocks that content in plan
documents. Plans describe *what* and *why*, not *when*.

**Journal day-files are exempt** from that rule. A journal records what *did* happen, so
an elapsed duration there is a historical fact, not a forward estimate — write it freely.
The exemption is by location as well as name: anything under a `JOURNAL/` directory is
journal territory, whatever its filename.

### PLAN.md is edited in place; append-only is a JOURNAL rule

`PLAN.md` is a living, git-tracked document: **edit it in place**, and git is the history.
Do not append corrections to it. Append-only belongs to `JOURNAL/` alone
([PlanJournalling.md](PlanJournalling.md#append-only-discipline)) and does not extend to
`PLAN.md`. A correction worth explaining is a journal entry; the task text just gets fixed.
A reviewer's finding names a commit, not a position in the file, so editing never orphans
it. One plan appended instead: 27 correction blocks grew its `PLAN.md` from 42 KB to 137 KB
(1,894 lines), half of it commentary and 2% checkboxes.

### PLAN.md has enforced size limits

A `PLAN.md` is re-read in full at the start of every session that touches the plan, so its
size is a **recurring context cost**. The daemon enforces tiers on the plan document only:
advisory past ~18 KB or 350 lines, a louder warning past ~25 KB or 500 lines, and edits are
**blocked** past ~35 KB or 900 lines. Only an edit that *grows* an oversized file is
blocked — shrinking is silent, and ticking a checkbox merely advises, so an over-long plan
can always be refactored down.

`JOURNAL/` day-files, named supporting documents in the plan folder, and this
directory's `README.md` index are exempt at any size.

**Deleting content is not the remedy.** There are exactly three:

1. **Extract** durable detail — research output, findings, decisions and their reasoning,
   drafts, evidence tables — into a **named supporting document** in the plan folder
   (`RESEARCH-*.md`, `DECISIONS.md`, a brief) and link to it from the task that needs it.
   This is the right move most often: `PLAN.md` is a task list plus instructions, so almost
   anything making it big is detail that wants a name of its own. A supporting doc is
   unbounded for the same reason a journal is — it is only opened when its link is
   followed, so it costs nothing to the sessions that do not need it.
2. **Relocate** *historical* narrative into the plan's `JOURNAL/` day-file — append-only
   and unbounded by design.
3. **Split the plan** if the task tree itself is the bulk. An over-scoped plan is not fixed
   by better journalling.

A commit that shrinks a `PLAN.md` by 2,000+ bytes is flagged **unless it also stages
evidence of relocation** — either a `JOURNAL/` entry or a newly added `.md` supporting
document in the same plan folder. Without either, that shape usually means content was
destroyed rather than moved.

```markdown
# Plan XXXXX: [Plan Title]

**Status**: Not Started | In Progress | Complete | Blocked | Cancelled
**Created**: YYYY-MM-DD
**Owner**: [Name/Agent]
**Priority**: High | Medium | Low

## Overview

[2–3 paragraphs: what this plan achieves and why.]

## Goals

- Clear, measurable goal 1
- Clear, measurable goal 2

## Non-Goals

- Explicitly what this plan will NOT do (scope control)

## Context & Background

[Relevant background, prior decisions, links to supporting docs.]

## Tasks

### Phase 1: [Phase Name]

- [ ] ⬜ **Task 1.1**: Description
  - [ ] ⬜ Subtask 1.1.1
- [ ] ⬜ **Task 1.2**: Description

### Phase 2: [Phase Name]

- [ ] ⬜ **Task 2.1**: Description

## Dependencies

- Depends on: Plan 00048 (Complete)
- Blocks: Plan 00050 (Not Started)

## Technical Decisions

### Decision 1: [Title]
**Context**: why a decision is needed
**Options considered**: A (pros/cons), B (pros/cons)
**Decision**: chose A because […]
**Date**: YYYY-MM-DD

## Success Criteria

- [ ] Criterion 1
- [ ] QA passes (`./scripts/qa-all.bash`)

## Risks & Mitigations

| Risk | Impact | Probability | Mitigation |
|------|--------|-------------|------------|
| …    | H/M/L  | H/M/L       | …          |

## Delivery & Milestones

<!-- Curated milestones + delivery commit hashes only (git is the SSoT for
     "when" — do not add dates). The blow-by-blow activity log lives in
     JOURNAL/NNNNN-Journal-YY-MM-DD.md — see CLAUDE/PlanJournalling.md. -->

- Milestone or delivery commit hash
```

**The blow-by-blow activity stream lives in `JOURNAL/`, not in `PLAN.md`.** Each
plan folder carries a `JOURNAL/` of append-only, per-day
`NNNNN-Journal-YY-MM-DD.md` files (findings, dead-ends, in-flight decisions,
hand-off state). `PLAN.md` keeps only the thin, curated `## Delivery & Milestones`
stub above. `mkplan.bash` scaffolds `JOURNAL/` with a seeded day-1 file. See
[CLAUDE/PlanJournalling.md](PlanJournalling.md) for the entry grammar and the
append-only discipline. Legacy plans that still carry `## Notes & Updates` are
never rewritten — the new structure applies to new material.

---

## Task Status System

| Status       | Icon | Meaning                                |
| ------------ | ---- | -------------------------------------- |
| Not Started  | ⬜   | Not yet begun                          |
| In Progress  | 🔄   | Currently being worked on              |
| Completed    | ✅   | Finished **and verified** (QA passing) |
| Blocked      | 🚫   | Cannot proceed (note why)              |
| Cancelled    | ❌   | No longer needed                       |
| On Hold      | ⏸️   | Paused                                 |
| Needs Review | 👁️   | Done, awaiting review                  |

Rules:

1. **Limit work in progress** — 1–2 tasks marked 🔄 at a time.
2. **Update immediately** — change status the moment state changes.
3. **Document blocks** — when marking 🚫, add a note explaining why.
4. **Only mark ✅ after verification** — relevant QA must pass first.

---

## QA Before Completion

**Before marking any task ✅ or committing**, run the project QA gate. The required
command depends on what you changed (see `CLAUDE/QA.md` for the authoritative reference):

| Changed files              | QA command                                         |
| -------------------------- | -------------------------------------------------- |
| Bash / Python / Ansible    | `./scripts/qa-all.bash`                            |
| GNOME-extension JavaScript | `cd extensions && node_modules/.bin/eslint <file>` |

`qa-all.bash` runs six stages (bash syntax + shellcheck, Python compile + ruff, semgrep
patterns, Ansible fail-fast grep, `ansible-playbook --syntax-check`, JS `node --check` +
ESLint). A missing **required** tool is a hard failure, in line with the fail-fast rule —
do not engineer around it; fix the dependency in IaC.

Include the QA step explicitly as a task subitem:

```markdown
- [ ] ⬜ **Implement feature X**
  - [ ] ⬜ Edit the playbook / script / extension
  - [ ] ⬜ Run QA: `./scripts/qa-all.bash`
  - [ ] ⬜ Fix any findings
  - [ ] ⬜ (On HOST, not in CCY container) deploy + test the playbook result
```

> **CCY container reminder**: if the project path is `/workspace/`, you are in a CCY
> container — **edit and commit only, never run Ansible playbooks**. Deployment and
> live testing happen on the HOST. See `CLAUDE/ContainerRules.md`.

---

## TodoWrite vs Plans

**Use TodoWrite** for very small, low-risk, single-session work with no architectural
decisions.

**Create a Plan** for medium+ work, anything with risk, multi-phase work, architectural
or design decisions, or work that may be resumed later or needs to be understood by
others.

If a TodoWrite list grows past ~5 items or spans multiple sessions, promote it to a
proper plan, migrate the tasks, and reference the plan in your work.

---

## Workflow Steps

1. **Identify work** — does it fit an existing plan? If not, and it is non-trivial,
   create a new plan.
2. **Create the plan** — run `CLAUDE/Plan/mkplan.bash "descriptive-kebab-name"` to
   scaffold `NNNNN-name/PLAN.md`; add an entry to `CLAUDE/Plan/README.md`.
3. **Break down tasks** — phases → concrete, testable tasks. A good task names a single
   verifiable outcome ("Make `play-docker.yml` rootful and import it from
   `playbook-main.yml`"), not "work on Docker".
4. **Execute** — mark the plan 🔄, work tasks in order, update status in real time, run
   QA before each commit, and reference the plan in commit messages.
5. **Review** — **run the `qa-reviewer` agent over the plan's full diff. This is a
   required final step, not an optional extra.** `qa-all.bash` is mechanical and passes
   green on work that is structurally wrong — misplaced in the IaC graph, a new playbook
   that should have been an edit, a missing version bump, plan/docs drift, a self-test
   that does not exercise what it vouches for. Resolve every BLOCK and
   FIX-BEFORE-MERGE finding before step 6. See `CLAUDE/QA.md`.
6. **Complete** — verify all success criteria, confirm QA passes, mark tasks ✅, set the
   plan to Complete with a completion date, and move the folder to `Completed/` when
   appropriate.

---

## Git Integration

### When to commit plans

Per the [Plan Commit Rule](../CLAUDE.md#plan-commit-rule), never let plan state lag the
code it tracks.

- **Plan + code in one commit** (preferred when both change together):
  ```bash
  git add CLAUDE/Plan/00049-full-repo-audit/PLAN.md playbooks/imports/optional/common/play-docker.yml
  git commit -m "Plan 00049: make Docker rootful and core"
  ```
- **Plan-only commit** (encouraged for new plans, research, decision notes, status
  updates):
  ```bash
  git add CLAUDE/Plan/00049-full-repo-audit/
  git commit -m "Plan 00049: add documentation-drift research"
  ```

**Prohibited**: committing code that completes plan tasks while leaving the plan file
unchanged on disk.

### Commit message reference

```
Plan 00049: realign documentation with the deployed playbooks

- Fix Docker rootless→rootful drift across the user docs
- Rewrite PlanWorkflow.md for this repo

Refs: CLAUDE/Plan/00049-full-repo-audit
```

### Quick pre-commit check

```bash
git status                              # look for untracked CLAUDE/Plan/ dirs + unstaged plan edits
./scripts/qa-all.bash                   # for Bash / Python / Ansible changes
git add CLAUDE/Plan/NNNNN-description/  # stage the plan alongside related code
```

---

## Plan Index

Keep `CLAUDE/Plan/README.md` current as the index of active, completed, blocked, and
cancelled plans.

---

## AI Agent Guidelines

1. **Check for an existing plan** before starting work.
2. **Create a plan** for any work that is non-trivial or multi-session.
3. **Use `CLAUDE/Plan/mkplan.bash "name"` to create plans** — it reads the git counter
   atomically and scaffolds the folder. Never derive the number from a folder scan.
4. **Update task status in real time** as you work.
5. **Run `./scripts/qa-all.bash` before commits** that touch Bash/Python/Ansible
   (ESLint for extension JS).
6. **Run the `qa-reviewer` agent before marking a plan Complete** — required, and the
   only gate that catches structural/convention defects. When something gets past it,
   add that case to `.claude/agents/qa-reviewer.md` rather than only fixing the instance.
7. **Reference the plan** in every related commit for traceability.
8. **Respect the CCY container boundary** — edit and commit only; deploy on the HOST.
9. **Document blockers immediately**; do not silently stop or work around a failure.
