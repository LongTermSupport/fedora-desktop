# Agent Notes — Working Practices and Project Gotchas

This file holds working-practice notes and project gotchas accumulated while
working on this repository. It was previously kept in Claude Code's file-based
agent memory; it has been consolidated here so the knowledge is tracked,
reviewable, and shared. Items already covered by other tracked docs are listed
under [Already Documented Elsewhere](#already-documented-elsewhere) with a
pointer rather than restated.

---

## Working Practices

How to work effectively on this repo (the `feedback`-type notes).

### Running this repo's tooling is dogfooding it: find the faults, then fix or log each one

Whenever you run a tool this repository ships, you are also its tester. Watch for its faults
while you use it, and leave each one fixed or logged before you move on.

- **What counts:** everything this repository ships or runs. That means pingbus and the agent
  bus, `run.bash`, `meta-deploy.bash` and the plan scripts, the QA gates and hooks, ccy and
  ccy-teams, and the Go commands.
- **What to look for:** bugs, and also the smaller things: an error that does not say what to
  do, a prompt that is unclear, output that misleads, a doc that is wrong or missing, a step
  that takes two tries.
- **What to do with each one:** fix it if it is in your task's reach, under the usual rules
  (Defence Before Fix for a defect). Otherwise log it the moment you meet it: a GitHub issue,
  or a plan when it needs design. Write what you ran, what happened and what should happen,
  with no install-specific names.
- **Never just work around one.** A retry in a different form that gets past a fault is
  fine, as long as the fault is logged too. A silent workaround is how the same fault costs
  every later session the same time.
- **A seat that cannot fix or file** (a host seat with no write access to the forge, say)
  reports each finding to the team's coordinator, and the coordinator logs it.

### Never wait in the foreground — the owner cannot type while a command blocks

A wait for a long job (QA, a build, a log line) runs in the background: Bash with
`run_in_background` and an `until` loop for one notification, or the Monitor tool for a
stream of them. Never a foreground `timeout … until …` loop.

**Why:** a foreground wait holds the turn, so the owner's only way to send a message is to
kill the command, which they have had to do repeatedly.

**How to apply:** start the job in the background, arm the background wait, then carry on
with other work or end the turn. The notification brings you back.

### Never assume or hallucinate — decide only from grounded, triaged facts

Every data point that drives a decision or a claim must be **confirmed from a
real source**, never inferred, filled in, or narrated. This was learned the hard
way on Plan 00062: a "full disk" cause was invented and then repeated as fact
across a playbook, journal, and commit messages — the user had never had a full
disk. Confident-sounding narrative is not evidence.

**Why:** an unfounded cause sends the whole fix in the wrong direction and
destroys trust. On a live, heavily-loaded host (the incident touched 6 running
CCY sessions + 2 container stacks) acting on a guess is dangerous.

**How to apply:**

- **Establish ground truth with plan-local triage scripting**, not from memory.
  Write a read-only, re-runnable `triage.bash` in the plan folder that gathers
  the exact data points a decision needs. Have it **write its own report into
  that same plan folder** (`CLAUDE/Plan/NNNNN-name/logs/`, resolved from
  `BASH_SOURCE[0]` so it survives archiving). Being inside the repo means the
  CCY bind-mount makes it readable by the agent at the same repo path (no
  copy-paste of terminal output); `CLAUDE/Plan/**/logs/` is gitignored so live
  host state never reaches this public repo. **Not** a shared repo-wide reports
  tree — plan output is plan-local, like every other plan artifact. See
  [PlanTriage.md](PlanTriage.md).
- **Separate fact from hypothesis, always.** Keep confirmed facts and unconfirmed
  hypotheses in different buckets in the plan; never let a hypothesis harden into
  an asserted cause.
- **Under uncertainty, extend triage — don't guess.** If a needed data point is
  missing, add a probe to `triage.bash` and have the user run it again. The user
  can run it as many times as needed; iterate until the picture is complete.
- **Confirm outcomes before claiming them.** "Fixed"/"works" is stated only after
  triage confirms it (e.g. `podman system df` rc=0 in the report), never assumed
  from having applied a change. See also [triage vs verify below](#triage-is-fact-finding-verifyacceptance-is-the-passfail-gate).

### Triage is fact-finding; verify/acceptance is the pass/fail gate

Keep the two plan-local roles distinct (user steer, Plan 00062): **`triage.bash`**
= establish grounded facts (gather + log, no verdict); the **confirm-things-are-OK**
pass/fail gate is separate — the repo's documented trio is
`deploy.bash`/`triage.bash`/`acceptance.bash`, so that gate is `acceptance.bash`
(`verify.bash` is an acceptable synonym). A verdict ("store loads ✅") belongs in
the acceptance/verify gate, **not** in triage.

### Questions for the owner go in the chat, in one batch, then stop

**Standing rule from the owner:** ask questions directly in the chat text, never through the
question tool. Gather every open question into one numbered list, each with the options and
a recommendation where there is one, then stop and wait for the answers. The owner answers
by dictation from that message, so a question asked in a tool dialog, or scattered across
several messages, gets lost in the scrollback.

### On the desktop host, a GNOME notification can reach the owner — sparingly

**Standing rule from the owner:** a session running on the desktop itself (not in a CCY or
LXC container) can send a desktop notification with `notify-send`, for example
`notify-send 'fedora-desktop' 'meta-deploy finished: 5 of 6 passed'`. Send one only when the
owner asked to be told about something, or for an event they need to act on: a run they are
waiting for has finished, or work is blocked on them. **Do not spam:** no progress pings and
no routine updates; the chat remains the report. A container session has no desktop session
bus, so this does not apply there.

### Never look at the owner's desktop — no screenshots, no windows, unless asked

**Standing rule from the owner:** no agent takes a screenshot of the owner's desktop, asks
the screenshot portal or GNOME Shell for one, or opens windows on the owner's desktop for a
check, unless the owner asked for it in that session. A check that needs the screen is the
owner's, and the plan says so. **Why:** the portal puts a permission dialog on the screen
the owner is working at, and a capture shows their screen; both interrupt their work. The
rule is about the owner's real desktop only: a screenshot of a test VM (the VM lab's
`virsh screenshot`, a guest's display) is fine.

### `meta-deploy.bash` is how host runs reach the owner — keep its list exact

**Standing rule from the owner:** "META DEPLOY IS PERMANENTLY AND CONTINUOUSLY UPDATED TO
TRACK PENDING RUNS THAT NEED RUNNING". `CLAUDE/Plan/meta-deploy.bash` is the one command
the owner runs to execute plan scripts on the host, and "META IS YOUR WAY TO GET ME TO RUN
STUFF". Its queue, `CLAUDE/Plan/meta-deploy.list` (one entry per line, `#` comment lines describe the
entry below), is, at every commit, exactly what needs running **now**:

- **Something needs running: add it,** in dependency order. If a triage needs a flag, put
  it on the plan's line.
- **It has run and is done: remove it,** in the commit that records the result.
- **A small urgent entry need not wait behind the queue:** `meta-deploy.bash --only <entry>`
  (repeatable; the entry's path, or its whole line as listed, quoted) runs just the named
  entries, in list order, with the same summary, capture and owner steps, and leaves the rest
  queued. An unknown name is refused with the queued entries listed. The path alone is refused
  when two entries share it, unless one entry's whole line is that bare path, which then runs.
  `--list` prints the quoted `--only` line beside each entry that needs one. When asking a host
  agent for such a run, hand over the exact `--only` line; the full run stays the default (#488).
- **Prune after every run, as the first thing done with its results.** The run's verdict
  is `untracked/plan-runs/_meta-deploy/<newest>/summary.txt`. As soon as the owner says a
  run has finished, read it, take every unit that PASSed out of the list, and commit that
  with the results, before starting other work. Only a unit that failed, or a run that is
  still owed, stays in. That summary lives only on the machine that ran it (it is untracked),
  so a run on the owner's or host agent's machine is invisible here until it is read back:
  every request to run meta asks for the summary's PASS and FAIL lines in the reply, and the
  prune is made from that reply. Owner, 2 Dec: "i am also wondering why this step si still in
  meta - surely its done now?"
- **A done entry leaves the list.** The commit that records a plan's run as passed, or
  marks the plan Complete, removes that plan's entries in the same commit; an entry never
  outlives the plan or play change it was queued for. Each entry left is one whose run is
  still owed, and its description says what it waits for.
- **It cannot usefully run yet: leave it out.** A triage that reads the next boot's journal
  goes in once the reboot has happened, not before. A run that would only repeat one
  already passed is not pending.
- **Then have the host agent run it.** Owner: "you dont need me to run meta, you ask the
  desktop agent". Where the team has a host agent (a seat on the host, on the agent bus), ask
  it to run `./CLAUDE/Plan/meta-deploy.bash`, saying what the run will do and what to report;
  it runs the host side and reports back. Ask the owner only where no host agent is on the
  team, or for what only the owner can give (a browser authorisation, a login, a look at the
  screen), naming it. Ask whenever the list holds something.
- **The host agent does triage and deployment only, never dev work.** Owner: "you are not
  supposed to be doing dev work, only triage+deployment". Send it meta-deploy runs, host
  checks and read-only probes. Code, tests, branches and pull requests, in any repository,
  go to a container worker, even when the defect only shows on the host.
- **The agent bus v1 is feature-frozen: bug fixes only.** Owner, 2026-11-02: "v1 should feature
  freeze apart from bug fix". New bus features, cross-network membership included, go into v2
  (Plan 00209, direction 7). A v1 change that is not a bug fix is refused.
- **Dispatch a worker as a background subagent with `isolation: "worktree"`, never as a
  named in-process teammate.** A teammate runs inside the coordinator's own session, so when
  it moves into its worktree the coordinator moves with it, and the worktree guards then
  refuse the coordinator's git and edits everywhere else, including the main checkout.
- **Meta-deploy runs plan scripts, never a tool's routine job.** Owner: "meta deploy is
  only a convenience for running plan level deploy/triage scripts". Downloading models,
  rebuilding VM bases or cleaning disk is the owner running the deployed tool
  (`wsi-model-manager`, `vmtest`, `reclaim`) whenever they choose. A plan may deploy,
  test or triage such a tool through meta-deploy, but never runs the job itself there,
  and a repeatable job is not a plan task.
- **Never hand over a second command.** A step a plan's run needs belongs in that plan's
  `deploy.bash`, not in a message telling the owner to type it before or after meta. The one
  exception is the next rule: a step that must ask the owner something is never queued.
- **A meta-deploy entry never prompts the owner.** Owner, 2 Dec: "meta should not be
  interactive", and "the meta should be totally deterministic, you shuold know exactly what its
  going to do, not have some random human questions" (#466). Before queuing an entry, read
  what it runs, including what it sources, for anything that asks: `read`, `[[ -t 0 ]]`,
  `/dev/tty`, a `[y/N]`, `select`, `gum`/`fzf`, `vault-list add`, a vault password prompt, a
  play's `pause:` or `vars_prompt`. Being in the list is the consent, so a unit that calls a
  command which asks "run these now?" passes that command's own yes flag (see
  [R8](PlanScriptStandards.md#r8--no-blanket-confirmation-prompt-running-the-script-is-the-consent)).
  A step that needs the owner's input (secret names) or choice (a disruptive container reboot,
  never a per-item y/N) is an owner-run tool, run by hand in one line at a terminal, whose
  header says it is never queued; hand that line over with what it asks. `meta-deploy.bash`
  runs every unit with stdin from `/dev/null`, so nothing waits on stdin, but a prompt does
  not fail either: a bash `read` gets end of input (its script decides what that means), and
  an Ansible `pause:` gets an empty answer and the play carries on with it
  (`play-basic-configs.yml` takes its default that way). One that opens `/dev/tty` itself
  still waits. Hence the reading: the closed stdin stops a hang, not a wrong answer. sudo's
  password is the one accepted question: meta-deploy itself asks for it once, on the terminal,
  before the first unit, hands it to each playbook entry on a pipe and refreshes sudo's
  credential from it before each plan or named script (issue #707; the list's preamble says
  how, and that a changed-plays entry still asks once per changed play until the owner rules).
  A unit never asks for it itself. The owner asked for guidance, not
  a gate: "dont build loads of CI gates etc on this" (#466).
- **Order by dependency:** deploys that others build on come first, and read-only triage
  that judges what the deploys left behind comes last.
- **Stale plays are one `changed-plays` entry, not a hand-copied list.** It runs
  `run.bash --changed --yes` at its place in the list, so put it above the plan entries that
  expect those plays to have run. A `playbooks/` entry is for a play that must run at one
  fixed point between two plan steps. The ordering rule is in `meta-deploy.list`'s header.
- **An entry only some hosts run carries a guard word: `when-hostvar=<key>`.** The list is one
  queue every host runs, so a play that needs a host_vars key only some desktops declare
  (`play-teamchat-element.yml` and `teamchat_element_teams`) would fail the whole batch
  elsewhere. With the guard it runs only where the checkout's host_vars has that top-level key,
  whatever its value (the play's own assert judges the value), and elsewhere its row is
  `SKIP ... (not on this host: ...)`, counted apart from failures, so the batch can still exit 0.
  The word is never passed to the unit, `--list` shows each guard and whether this host runs it,
  and a host_vars file that cannot be read is refused before anything runs, never taken as "not
  on this host" (M10 in `src-go/internal/metadeploy`, #735). A comment saying "run only on ..."
  is not a guard: only the word is.

Only what meta cannot do goes to the owner as a separate request: a reboot, a login, a
look at the screen, a decision, or a different machine.

**Never tell the owner to `git pull` first.** The CCY container works in the host's own
checkout, mounted at `/workspace`, so a commit made here is already on the host. The
command to hand over is just `./CLAUDE/Plan/meta-deploy.bash`.

**Leave tracked files alone while a run is in progress.** For the same reason, a commit
here moves the HEAD of the checkout the run is testing, and an uncommitted edit to a
tracked file changes its `git status`; Plan 00161's M2.10 compares both before and after
and fails on either. Until the run's `summary.txt` appears, keep work in progress under
`untracked/` (a patch, or a scratch copy) and apply it afterwards.

### Sub-agents are pre-authorised — dispatch them, do not ask

**The user has given standing authorisation to dispatch sub-agents.** Do not
pause work to ask permission, and do not leave a mandated agent step open and
merely flag it.

**Why:** this repo *requires* the `qa-reviewer` agent as the final step of every
plan and for any PR/branch diff (`CLAUDE.md`, `CLAUDE/QA.md`,
`CLAUDE/PlanWorkflow.md` step 5). Treating that as needing per-use consent
stalls the one review gate that catches the defects `qa-all.bash` structurally
cannot, and the user has to keep re-granting something they already mandated.

**How to apply:**

- Run `qa-reviewer` as a matter of course before marking a plan Complete, and
  when reviewing a PR or branch diff. It is read-only and cannot damage anything.
- Dispatch research/search sub-agents freely for work that would otherwise mean
  reading across many files.
- If some *other* layer appears to withhold agent use, say so plainly and name
  the layer, rather than silently declining — a per-session operating
  instruction sits above daemon config, so no `.claude/hooks-daemon.yaml`
  setting can clear it.

### A second QA run waits for the first — it is queued, not refused

**QA never runs in parallel**, from any worktree, CCY container or the host: `qa-all`,
`qa-changed` and `qa-go-qa.bash` take one shared lock in the git common directory, and every
QA run is nice 19, ionice idle ([QA.md](QA.md#qa-runs-one-at-a-time-the-qa-lock-and-low-priority)).

**How to apply:**

- A coordinator does not need to sequence workers' QA by hand: a worker's
  `./scripts/qa-changed.bash` started while a full run goes simply waits, printing
  `qa: waiting for the QA run <pid> (<command>, started <time>, in <worktree>)` on stderr and a
  line a minute after. That line is a queued run, not a hang and not a failure; do not kill it.
- Run QA in the background (it can wait a long time) and wait on its exit, never in the
  foreground.
- A script or CI step that would rather fail passes `--no-wait` (exit `2`, the holder named), or
  bounds the wait with `QA_LOCK_TIMEOUT=<duration>`.
- `R-SUBAGENT-FULL-QA` still stands: a sub-agent does not run the full gate at all; the lock only
  stops runs overlapping.

### Tell a read-only reviewer WHERE to write, never that it must not write

**Do not instruct a `qa-reviewer` to return a long report inline.** Name the file
path it should write instead. This was got wrong three times in one day, on
Plans 00079, 00092 and 00081, each time with the same well-meant reasoning: the
role has no `Write`/`Edit` tool, so telling it "return findings in your response,
do not create a file" looks like it is respecting the tool boundary.

**Why it is wrong, in two independent ways:**

1. **A subagent's reply travels over a bounded channel that elides the MIDDLE of
   an oversized message silently.** A 20k-character report arrives looking
   complete, with findings missing and nothing marking the cut. "Do not truncate"
   cannot be honoured inline — the truncation is not the agent's to prevent.
2. **The `subagent_report_size_blocker` hook enforces this**, and it fires at
   SubagentStop, after the work is done. The instruction does not prevent a file;
   it just makes the agent choose a path under pressure, having been told not to.
   On 00092 one wrote a heredoc under exactly that pressure.

**How to apply:**

- Declare the destination in the dispatch prompt:
  `<plan-folder>/subagent-reports/{yymmdd}-{agent-name}-{model}.md`, or
  `untracked/agent-reports/…` for non-plan work. The `dispatch_declaration`
  advisory asks for precisely this and is worth reading as an instruction, not a
  reminder.
- Expect the agent's final message to be a short summary plus the path. Read the
  file; do not ask it to re-send the body.
- If it used the neutral fallback path so the filing decision stays yours,
  transcribe it into the plan folder and delete the fallback — after checking the
  copy is complete. The markdown formatter realigns table pipes on write, so
  compare table CELLS, not lines, or you will chase 26 phantom differences.

### Always fetch PR comments, not just the body

When asked whether a PR is up to date, to review it, or to sync its state, pull
the **full comment thread** in addition to the body — stale comments count as
outdated PR state.

- `gh pr view <N> --json body,comments` returns body **and** comments.
- `gh api repos/<owner>/<repo>/issues/<N>/comments` returns the full comment
  timeline.

**Why:** A PR body can be updated while an earlier comment still lists completed
phases as "Next phases" — leaving the PR self-contradictory and out of date.

**How to apply:** Whenever the task involves PR review, merge-readiness, status
sync, or "is this up to date", fetch comments as part of the check. If one of
your own earlier comments is now stale, edit it in place
(`PATCH repos/<owner>/<repo>/issues/comments/<id>`) rather than posting a
follow-up correction.

### Review PRs holistically against the full IaC system

This repo is a full Infrastructure-as-Code system: `playbooks/playbook-main.yml`
declares the complete machine state, so any "is X installed?" question already
has a known answer from the playbook source. Evaluate every change against that
whole system, not as an isolated surgical edit.

**Why:** A PR that probes runtime state (e.g. `command -v docker` to decide
whether to apply Docker-specific rules) is treating IaC like a guess. The repo
*knows* what is installed because it installs it. Probe-then-conditional patterns
hide that knowledge and create drift between what the repo declares and what its
plays act on.

**How to apply:**

- Before reviewing any PR, read `playbooks/playbook-main.yml` to understand what
  is unconditionally installed and in what order.
- Reject patterns that probe for known-installed software instead of
  asserting/depending on it.
- Check install ordering: if play A depends on play B's state, A must run after B
  in `playbook-main.yml`. Flag any new play that is order-sensitive but
  misplaced.
- Prefer gating new behaviour on a `host_vars` variable (e.g. `container_engine`,
  `use_docker`) over runtime probing.
- When a play has the right behaviour but the wrong placement in the IaC graph,
  fix it by **reordering imports in `playbook-main.yml`** — do not extract the
  behaviour into a new play. Reordering is one line; a new play is bureaucratic
  separation that splits semantically related concerns across files. Only create
  a new play when the work has a genuinely independent lifecycle (different
  `become`, host group, or opt-in story).
- Remember rootless Podman: it uses `slirp4netns`/`pasta` and does **not** touch
  host iptables, so behaviour that breaks under Docker (DOCKER-USER chain,
  FORWARD policy) does not break under Podman. If a PR mentions "container
  engines", check whether the issue is Docker-specific (usually it is) or
  general.

### Scrub identifiers before posting to any public/external surface

Before any `gh issue create/edit`, `gh pr create/edit`, `gh gist create`, web
paste, or third-party renderer, scrub any identifiers sourced from
`environment/localhost/host_vars/localhost.yml` (or related vars files).

**Why — the gap:** The git `pre-commit`/`commit-msg` hooks only fire on
`git commit`. They do **nothing** for `gh` CLI invocations, `curl`, `wget`, or
web pastes, so a real alias pasted into a public issue body sails straight
through. This is a public repository. GitHub issue edit history preserves prior
bodies under the "edited" dropdown, so a post-hoc scrub-edit does **not**
retroactively redact the original — prevention beats cure.

**How to apply:**

- Before any external-post command, check: does this body contain any string
  that also appears in `localhost.yml`? If yes, scrub first.
- Scrub by default: every key and value in `github_accounts` / `project_personas`,
  every Cloudflare/AWS account ID, every email, every path under a real home
  directory. Replace with generic placeholders (`<alias-a>`, `<gh-username-a>`,
  `<account-id>`) per `CLAUDE/ExampleValues.md`.
- Treat `CLAUDE/Plan/` as public — it lives in the same public repo. Plans that
  quote `localhost.yml` content need the same scrubbing; use one or two generic
  illustrative entries, never a real multi-account dump.
- Two repo identifiers are intentionally public and OK to use: the maintainer's
  public handle and the public org/owner that owns the repo. Other aliases
  default to private.

### Land only as a merge commit: never squash, rebase, cherry-pick or fast-forward

Work lands in this repository only as a signed **merge commit** (`git merge --no-ff -S`),
which keeps the branch's shape. Never a squash merge, a rebase merge, a cherry-picked copy, a
fast-forward of the line to a topic commit, or a force push, and never a hand-recreated
"squashed equivalent" commit. Linear history is banned, not wanted (Owner, 10 Dec: "No
squashing rebasing or force pushign. merge commits"; "we need to BAN linear history").

**Why:** Squash-merge rewrites the whole feature branch into one new commit with
a different SHA. Git then cannot recognise the feature branch as "merged":
`git branch -d` refuses to delete it, and any new commits on top become
content-duplicates of what is already on the target. This produced a painful
divergence (every overlapping file seen as a conflict, cleanup requiring
SHA-blind cherry-picks) on a prior plan branch.

**How to apply:**

- A PR into a protected branch is never merged in GitHub at all (next section).

- Merging locally: `git merge --no-ff -S <branch>` so the branch structure stays
  visible, even for a branch only one commit ahead.

- Repo-level enforcement removes the footgun entirely: merge commits only, in the repository
  settings and in the protected line's ruleset (its pull-request rule's merge methods):

  ```bash
  gh api -X PATCH repos/<owner>/<repo> \
    -F allow_merge_commit=true -F allow_squash_merge=false -F allow_rebase_merge=false \
    -F delete_branch_on_merge=true
  ```

- If you catch yourself about to "manually squash" by re-committing everything as
  one commit, stop — that recreates the exact failure mode.

### A protected branch moves only to a commit signed by a trusted key

F44 and F43 move only to a commit signed by a trusted SSH key: a local signed
`git merge --no-ff` made on the branch's tip, tested on a `ci/` branch, then pushed. Never
GitHub's merge button, `gh pr merge` or a merge queue. **Why:** a merge made on GitHub is
signed by GitHub's own key, and the signature gate of the machines that pin this repository
accepts SSH signatures only, so such a commit can never be pinned; the pin has to fall back
to a commit below it. GitHub marks the PR merged when its head reaches the base.

### Worker PRs are merged from the owner's desktop session, never by the worker

A PR opened by the automation account (the unattended worker) is merged only from the
owner's own session, once CI is green and the diff and comments have been read. It is
never merged by the worker itself. Merge it locally, so the merge commit is signed with
the owner's key: `git merge --no-ff origin/<branch>` on an up-to-date F44, then push
F44. GitHub marks the PR merged when its head reaches the base. **Why:** unattended
machines update themselves only to commits signed by a trusted key. A merge made on
GitHub, by the merge button or by `gh pr merge` alike, is signed by GitHub, not by
such a key, so those machines hold it back until an owner-signed commit lands on top.

### A confirmed "no reboot-free fix exists" finding must be reported, never routed around

When research concludes a problem genuinely has no non-disruptive fix (e.g. no
reboot-free/logout-free recovery on Wayland), the correct output is a clear
diagnosis and user notification — **not** an automated mechanism that performs
the disruptive action anyway, even opt-in and default-off.

**Why:** during Plan 00056 (DisplayLink dock hotplug recovery), research
confirmed GNOME/mutter has no reboot-free or logout-free way to clear a
corrupted monitor-manager state on Wayland. The first implementation draft
still added an opt-in `displaylink_recovery_force_logout` flag that, when
enabled, would auto-detect the corruption via a journal grep and run
`loginctl terminate-session` to force a logout. The user rejected this
immediately: *"you have found there's no way to fix without logout so instead
of confirm[ing] that ... you are going to build an automated log out into the
playbook?? hmm fuck no."* Gating a destructive, hard-to-reverse action
(killing every app in a session) behind a default-off flag does not make it
safe to have built at all — it's still IaC quietly offering to automate a
human decision that should never be automated. The fix was to delete the
mechanism entirely (not just default it off): no `Action.FORCE_LOGOUT`, no
CLI flag, no executor function — only a passive desktop notification.

**How to apply:** when a finding is "X can only be fixed by a disruptive,
hard-to-reverse action," stop at reporting/notifying. Do not design an
automated path to perform X, regardless of default state or opt-in gating.
This is a specific instance of the general "Executing actions with care"
principle, but worth calling out because "make it opt-in" can *feel* like it
satisfies that principle when it does not.

### A reference clone is brought up to date before it is read

`untracked/repos/` holds local clones of private repositories that fedora-desktop work
consults. Before reading anything there, run this from the fedora-desktop root:

```bash
.claude/hooks-daemon/bin/hooks-daemon reference-repos
```

It fetches every governed clone and fast-forwards it to its default branch. Read a clone
only once that run reports it up to date. A clone it cannot fast-forward (behind, off its
default branch, or with local changes) is reported with a `fix:` command: run it first.
The daemon also blocks a read of a clone with no in-date reading
(R-REFERENCE-REPO-NOT-VERIFIED).

**Why:** a stale clone gives answers that look right and are wrong, with no error to warn
you.

**How to apply:** the clones are private. The per-checkout `untracked/repos/CLAUDE.md`
(untracked) holds each clone's rules: follow it. Never name a clone, quote it, or carry its
identifiers into anything fedora-desktop tracks or publishes, and put research about one
under `untracked/`, never in a plan's tracked files. `.claude/rules/reference-repos.md`
loads this section whenever a path under `untracked/repos/` is touched.

---

## Project Gotchas

Repo-specific traps and conventions (the `project`-type notes).

### A discarded failure signal becomes data — and then becomes a confident wrong answer

**The class** (Plan 00075): *a command's failure is silently converted into data,
and that data is then used to make a decision or reported to the user as fact.*

The problem is not that something broke. It is that the breakage was laundered
into a confident wrong answer, which is **strictly worse than an error** — an
error sends you to the real cause, a wrong answer sends you somewhere else
entirely. Both incidents below were found by accident, weeks apart.

**Four faces, only two of which any linter sees:**

1. **Capture with the status discarded.** `user=$(gh api user --jq .login 2>/dev/null)`
   — GitHub answered 502, `gh` wrote its JSON error body to **stdout**, the status
   was thrown away, and the blob was compared as if it were an account name. ccy
   refused to launch and told the user their `localhost.yml` mapping was wrong. It
   was not; GitHub was down. (CCY 3.36.0, `ssh-handling.bash` + `entrypoint.sh`.)
2. **`$?` read after a block terminator.** After `if cmd; then …; fi` with no
   `else`, `$?` is the status of the **`if` statement**, which succeeded — never of
   its condition. Same for `done`, `esac`, and a function's closing `}`. Plan
   00074's prototype reported every legitimate `grep` no-match as
   *"grep failed (exit 0)"*. **shellcheck does not catch this even with
   `--enable=all`** (verified) — SC2181 covers `[ $? -eq 0 ]`, not status read from
   the wrong scope.
3. **A fallback that answers the question it was asked.** `tracked=$(git ls-files "$d" || echo "")`
   then `[ -z "$tracked" ]` ⇒ "nothing sensitive is tracked". That is a *security*
   gate in `common.bash`, and "git could not be asked" was reading as the all-clear.
   `scripts/lint` had five of these (`jq … || echo "0"`), so a parse failure made
   the linter announce *"✓ No ansible-lint violations found!"* — a checker
   reporting clean because its own parser broke. **QA gates are the highest-value
   place to look for this**: the green tick is the entire output.
4. **A meaningful status destroyed by the call context.** No static rule finds
   this one — it needs the call graph. `stats=$(get_container_stats "$c")` is a
   plain assignment in a plainly-called function, so `errexit` is live: the
   function's `return 1` did not produce the "unknown" fallback row it was written
   for, it killed `ccy --top` mid-render. Likewise `x=$(cmd 2>&1)` followed by
   `exit_code=$?` — errexit kills the assignment before `$?` is ever read, making
   the whole error-handling branch dead code.

**The gate** (`.semgrep/bash-conventions.yml`, run by `./scripts/qa-all.bash`)
catches faces 1–3 mechanically: `bash-capture-discards-status`,
`bash-status-after-block`, `bash-error-hiding-pipe-echo`,
`bash-error-hiding-or-true`, and for loops `bash-loop-redirect-unchecked` (a file that cannot
be opened) and `bash-loop-procsub-unchecked` (a process substitution whose command failed;
`CLAUDE/QA.md#bash-loop-procsub-unchecked`). Genuine exceptions carry a same-line
`# FAIL-FAST-OK: <reason>`. Face 4 is a review question, not a rule.

**How to apply:**

- Put the call in a **condition** — `if ! out=$(cmd 2>&1); then …; fi`. That both
  preserves the status and suspends `errexit`, fixing faces 1 and 4 at once.
- For an intentional fallback, be explicit and separate: `var=$(cmd) || var=""`, but only
  where every failure of the command truly means "empty". Where the command's own exit 1 means
  "nothing found" (`pgrep`, `findmnt`), tolerate that status alone, `var=$(cmd) || [[ $? -eq 1 ]]`,
  so a real fault (status 2) still stops the script. Never bury the default inside the substitution.
- Capture `$?` where it is **produced** (`else rc=$?`), never after a terminator.
- A function returning a meaningful non-zero status must **say so at its
  definition**, and every call site must be in a condition or read the status.
  Prefer a *total* contract (`return 0` with a sentinel value) where callers only
  want a display string.
- **Before writing a `FAIL-FAST-OK`, check the call sites.** Mine on
  `docker-health.bash:84` claimed "the failure is surfaced, not absorbed" and was
  wrong — the `return 1` propagated into three plain assignments under `errexit`
  and killed the caller. The reasoning read the function in isolation and looked
  entirely sound.
- Beware "fixes" that reintroduce it: `grep -c .` exits 1 on zero matches, so it
  aborts under `set -e` in exactly the **correct** case.

### A partial result read as a complete one — guard the empty case, miss the partial

**The class**: *a check verifies the path it was thinking about, is silent on the
path that carries the load, and reports a result shaped exactly like a total
one.*

It is the sibling of [the discarded failure signal](#a-discarded-failure-signal-becomes-data--and-then-becomes-a-confident-wrong-answer)
above, and strictly harder to see. There, something failed and the failure was
laundered into data. Here **nothing fails at all**: every command exits 0, the
output is well-formed, and it is simply *narrower than the question asked*.

**Why it recurs.** The failure modes are asymmetric:

- an **over-match** names itself — the extra items are printed in the set, so you
  see them and undo it;
- an **under-match** is silent — and silence is indistinguishable from agreement.

So the direction that feels dangerous when writing (including too much) is the
one you find, and the direction that feels safe (including too little) is the one
that ships.

**The tell**, in every instance below: a guard exists for the **zero** case, with
a comment explaining why zero would be misleading — and no guard for the
**partial** case, which is the state the system is actually in most of the time.

| #   | Where                                        | Guarded                   | Blind to                        |
| --- | -------------------------------------------- | ------------------------- | ------------------------------- |
| 0   | `qa-bash` / `qa-patterns` discovery (00076)  | zero files discovered     | *some* files discovered         |
| 0b  | semgrep `.paths.scanned` (00076)             | file absent from the list | file listed but never *parsed*  |
| 1   | a `grep` read through `head -n 30` (00080)   | —                         | output cut at the line limit    |
| 2   | `triage.bash` P4 session filter (00080)      | zero sessions labelled    | *some* sessions labelled        |
| 3   | `acceptance.bash` check 9 (00079)            | the wrong label chosen    | the non-label path entirely     |
| 4   | `podfreeze` `selectIdentity` (00079)         | zero sessions labelled    | *some* sessions labelled        |
| 5   | `pre-commit --diff-filter=ACM` (00081)       | —                         | renames (`git mv` + edit)       |
| 6   | whitelists filtering whole LINES (00081)     | —                         | a real leak sharing that line   |
| 7   | `commit-msg` static patterns only (00081)    | —                         | the whole denylist              |
| 8   | `qa-python` discovery (00081)                | —                         | mode-0644 shebang files         |
| 9   | `CCY_HASH` = `md5sum "$0"` (00081)           | the launcher              | the `lib/` files it sources     |
| 9b  | `CCY_HASH` = launcher + `CCY_LIBS` (00081)   | six named libraries       | the seventh file in `lib/`      |
| 10  | `qa-ansible-syntax` population (00081)       | —                         | playbooks outside `imports/`    |
| 11  | `qa-deployed-drift` basename match (00081)   | file not deployed here    | file deployed under a NEW name  |
| 12  | `podfreeze` `discriminates` offer (00079)    | zero values on the axis   | one value covering *some* of it |
| 13  | `acceptance.bash` check 13/13b (00079)       | the resolvable state      | unexercised branches as passes  |
| 14  | `unit-test-selection.bash` axis test (00079) | the predicate's answer    | whether the TOOL computes it    |
| 15  | I1 token search, `without-match` (00092)     | zero files enumerated     | 38% enumerated but never opened |
| 16  | `probe-host.bash` H3 sentinels (00092)       | one unreadable version    | *both* unreadable, so "equal"   |
| 17  | `PRESENT` staleness `cmp` (00092)            | the installed copy absent | the *reference* absent → pass   |

Rows 2 and 4 are the same guard, written twice by the same author in two files,
each time stopping one case short. Rows 0/0b were already written up in
[QA.md](QA.md) — *"Zero coverage was already treated as a broken gate; partial
coverage was not"* — but only as a local note about one gate, which is why it
kept recurring elsewhere. **Every instance after row 0 was found only because the
previous one taught where to look, so the count is a lower bound, not a total.**

Row 8 is the sharpest evidence for that last sentence: it is row 0 exactly, in
Python instead of bash, six lines away in the same directory, still live a
fortnight after row 0 was fixed and written up. **Writing a fix down next to the
thing you fixed is not the same as generalising it.**

Row 9 says the same about scope: a check written when the launcher *was* the
whole program never learned that libraries had grown around it, larger than the
launcher itself. When a program grows a second file, every check that names the
first one by path is now partial.

**Row 9b is row 9's own fix, and it is the most instructive line in this table.**
Widening the hash to "the launcher plus every library it sources" was done with a
hand-written list — which was *already* a file short of `lib/` on the day it was
written, and stayed so for eight releases, while the `pre-commit` half of the same
fix used a `*.bash` glob and covered more. So the fix for "a check that names one
file by path" was a check that named six files by path. **Replacing a stale
enumeration with a fresher enumeration is not the fix; deriving the set is.** If
you are about to write down which files a program consists of, ask what makes that
list right tomorrow.

Rows 12–17 came from **confirming re-reviews**: two plans whose review findings had
been fixed, where nobody had reviewed the fixes. Three of the six are in the checks
themselves, and row 14 is the sharpest of the whole table — the anti-regression test
written *for row 12* re-implemented the predicate inline instead of calling the tool,
so reverting the fix left every assertion green. **A test that does not execute the
production path is a partial result wearing a passing verdict**, and it was written by
someone who had just read this note. The habit to take from it: after fixing a finding,
break the fix on purpose and watch the new test go red, or you have not tested it.

### A coverage LOSS can hide inside a rising count

The same class wears the opposite sign, and that one is worse, because the number
moves in the reassuring direction. Rewriting `qa-ansible-syntax.bash` to derive
its population from a top-level `- hosts:` **dropped `playbooks/playbook-main.yml`**,
which is all `import_playbook:` and contains no play of its own. The reported
total went **78 → 79** and read as a clean gain; it was two files gained and the
most important one lost.

- **A total cannot show you a substitution.** Only enumerating the population
  can. Print the buckets — `80 playbooks OK (77 under playbooks/imports/, 3 elsewhere)` — so a change of composition is visible in ordinary passing output.
- **When you replace a hardcoded list with a derived one, diff the two sets**,
  do not compare their sizes.

### Over-match versus under-match, demonstrated live

Widening the fail-fast regex to accept both YAML boolean spellings (`failed_when: no`
had been earning a green tick on the repo's #1 rule) initially over-matched: `no`
matches inside `not`, so it flagged 10 legitimate `failed_when: not foo.stat.exists`
probes. That was fixed in a minute, **because it printed all ten offending lines
on the first run.** The under-match it replaced printed nothing and had been
sitting there indefinitely. The direction that feels dangerous while you are
writing it is the one that shows you what it did.

**How to apply:**

- **State coverage as a number, never imply it from a list.** `COVERAGE: probing 6 session(s); 2 carry the label` cannot be misread; six lines of output can. A
  set you never enumerate cannot look short.
- **Ask "what population is this filter missing?" not "is this filter empty?"**
  If a selector has a fallback path (a name pattern, a legacy format, an older
  version), the check must exercise the fallback too — especially when the
  fallback covers the *majority*, as it does during any rollout.
- **A guard on emptiness is half a guard.** Whenever you write "refuse to report
  an empty result, it would read as *nothing found*", immediately ask what a
  *partial* result would read as. Usually: the same thing.
- **Truncating a read makes it evidence of nothing.** `| head -n N` on a
  discovery grep answers "the first N", never "all". If the count matters, count
  first.
- **Disclose rather than block when the gap is unknowable.** An unlabelled
  container's identity genuinely cannot be inferred, so refusing the selection
  would be wrong and guessing worse — being *quiet* was the defect. Print what
  was not considered, on stderr.
- **A verdict line is not a result.** `VERDICT: PASS — 21 checks` reads
  identically whether or not the checks covered the population. Read the body.

### Never pre-create a file that a generator expects to own

`lookup('ansible.builtin.password', <path>, …)` **generates** a secret only when
`<path>` is **absent**. If the file exists it reads the value back — that is what
makes the credential stable across runs. So an **empty** store is read back as an
**empty password**, forever, and is never regenerated.

**Why:** Plan 00094 hit exactly this. `play-rclone.yml` had a `file: state: touch`
task creating `.rc-pass` (to pin mode `0600`) immediately *before* the lookup ran.
Every deploy therefore rendered `RCLONE_RC_PASS=` with no value; rclone started
with `--rc-user` set and `--rc-pass` empty and its RC refused **every** request,
authenticated or not, for a week. Nothing surfaced it: the play ran green, the
unit file was correct, the service was active. Only a plan-local `acceptance.bash`
caught it — and only because it tested non-emptiness rather than presence.

**How to apply:**

- Let the lookup create its own store. Pin `owner`/`mode` in a task that runs
  **after** it, never before.
- Add a recovery step for hosts already broken: `stat` the store and
  `state: absent` it when `size == 0`, so the lookup regenerates. Without this a
  re-run reads the empty file back and stays broken.
- **Assert the generated artifact is non-empty** and fail the play if not. Fail
  fast beats deploying a credential that silently disables the thing it secures.
- The general shape to watch for: *any* guard that treats **existence** as
  "already generated". `creates:` and `when: not <stat>.exists` both do. A
  zero-byte file satisfies them and permanently suppresses regeneration.

**Audit status (2026-08-09):** swept the repo for other instances. The repo has
exactly **one** `ansible.builtin.password` lookup (the rclone one, now fixed) and
exactly one other `state: touch` (`/etc/lxc/dhcp.conf`, which `lineinfile` then
populates — an empty file is a valid starting state there, not a generation
guard). **No second instance of the self-inflicted bug exists.**

Four credential generators guarded on existence rather than non-emptiness. None
is pre-created by another task, so no play can inflict the empty state on itself
— but external truncation would wedge each one permanently, since the guard then
suppresses regeneration forever. All four now carry a `stat` + `assert` that the
artifact is non-empty, with a `fail_msg` naming the file to delete:

| Play                          | Artifact                               | What an empty file did before                                                            |
| ----------------------------- | -------------------------------------- | ---------------------------------------------------------------------------------------- |
| `play-github-cli-multi.yml`   | `~/.ssh/github_<alias>`                | misreported as *"different passphrase"*; then `chmod 0600` on an empty file, carrying on |
| `play-lxc-install-config.yml` | `~/.ssh/id_lxc`                        | every container login broken, never regenerated                                          |
| `play-ddev.yml`               | `~/.local/share/mkcert/rootCA.pem`     | ddev HTTPS certs untrusted, CA never reinstalled                                         |
| `play-nvidia.yml`             | `/etc/pki/akmods/certs/public_key.der` | **silently skipped MOK enrollment** — see below                                          |

The NVIDIA one was the worst and is the reason this was worth doing rather than
filing as hypothetical: the enrollment tasks gate on `.stat.exists` alone, so an
empty key passed the gate, made `mokutil --test-key` fail into its
`failed_when: false` probe, and skipped enrollment **with no error anywhere** —
leaving unsigned modules that Secure Boot refuses to load. That is precisely the
skip-and-continue the repo's #1 rule prohibits.

`play-github-cli-multi.yml` also gained an empty-key check that runs *before* the
passphrase probe (an empty key fails that probe too, so it was being reported as
a passphrase mismatch), and its passphrase failure message now says the key is
non-empty but unopenable — different passphrase **or** corrupt.

### Bash conventions the gates only partly enforce

The mechanical gates (`bash -n`, shellcheck, semgrep) cover some of these; the
rest are review rules. All of them bind every executable script this repo ships.

- **`set -euo pipefail`** in every executable script. Dropping `set -e` needs a
  written reason.
- **Errors are never hidden.** No `2>/dev/null`, no `|| true`. Capture into a
  variable and report the reason — `2>&1` *into a capture* is collecting the
  error, which is the opposite. Pattern and rationale:
  [the discarded failure signal](#a-discarded-failure-signal-becomes-data--and-then-becomes-a-confident-wrong-answer).
- **Quote every expansion.** `local` every function variable; an unlocalised
  assignment is a global.
- **Secrets are never in `argv`** — see
  [SecurityRules.md → Security Principles](SecurityRules.md#security-principles).
- **Never modify a file in place.** `sed -i` is banned repo-wide (the hooks
  daemon blocks `sed`); write via `mktemp` + `mv`, and **verify the rewrite
  took** before installing it — an `awk` that matches nothing exits 0 and emits
  a perfect copy.
- **`bash -n` can print a syntax error and still exit 0.** Assert stderr is
  *empty* as well as the exit code; shellcheck is the syntax authority.
- **`grep` has no `\t`.** POSIX BRE/ERE define no character escapes, so `\t`
  matches a literal `t` and the pattern silently matches nothing. Use
  `awk -F'\t'` and match the field.
- **No literal backtick in a bash file, even inside quotes.** Semgrep's bash
  parser rejects the whole file and `qa-patterns.bash` then runs no rule on it
  (reported as "could not parse", with no line number). A script that writes a
  markdown fence builds it from octal escapes: `FENCE="$(printf '\140\140\140')"`.

### Ansible 2.19 shell-block parser checks quote balance across comments

This repo's host runs `ansible-core 2.19+`. Its argument splitter does a
pre-flight scan of the **entire** `shell` module content for balanced quotes
(`'` and `"`) and balanced Jinja2 blocks. It is **not** bash-aware — it does not
know that `#` starts a comment.

**Why:** Any unbalanced single quote anywhere in the shell content — even inside
a `# comment` line bash would ignore — fails the task at load time with:

```
[ERROR]: Error loading tasks: failed at splitting arguments,
either an unbalanced jinja2 block or quotes
```

**How to apply** when editing `ansible.builtin.shell: |` blocks (or any module
through the argument splitter):

- Avoid apostrophes in `# comments` (contractions, possessives).
- Avoid backticks in `# comments`.
- Avoid unbalanced single quotes anywhere in the content, even where bash would
  treat them as literal.
- Prefer plain Jinja substitution `{{ var | join(' ') }}` over
  `{% for %}…{% endfor %}` control blocks inside shell content — substitution is
  less parser-sensitive.

**Diagnosis:** `ansible-playbook --syntax-check path/to/play.yml` reproduces the
error locally without running anything. Bisect by reducing shell content until
the error disappears, then add chunks back.

### Ansible 2.19 rejects colon-space-dash patterns in unquoted task names

Under `ansible-core 2.19+`, a `: -` pattern (colon, space, then a dash-prefixed
flag) inside an **unquoted** task `name:` is parsed as a nested mapping key:

```
[ERROR]: YAML parsing failed: Colons in unquoted values must be followed
by a non-space character.
```

**The trap:** PyYAML accepts the same file, so `yaml.safe_load(...)` and
`./scripts/qa-all.bash` (which uses Python parsers) do **not** catch this — the
failure only appears at `ansible-playbook` time on the host.

**How to apply:**

- In task `name:` strings, avoid `<word>: <dash><letter>` patterns
  (e.g. `name: Add user to mock group (effective via become_flags: -i)`).
  Watch for documenting CLI flags or directive names with a value:
  `become_flags: -i`, `--root: foo`, `state: -1` all trip it.
- Either quote the whole name (`"…"` / `'…'`) or rephrase to drop the literal
  `key: value` substring.

**Diagnosis:** Always run `ansible-playbook --syntax-check path/to/play.yml`
before committing a playbook, even if `qa-all.bash` passes — it is fast and
catches the 2.19-specific scanner errors PyYAML misses.

### Ansible 2.19 self-default vars recurse at runtime — `--syntax-check` misses it

A var defined as its own default — `foo: "{{ foo | default([]) }}"` — used to
work via lazy evaluation (the value was either an override from `-e`/host_vars or
the default). Under `ansible-core 2.19+` it aborts the moment the template is
finalized with:

```
[ERROR]: ... Error while resolving value for 'argv':
Recursive loop detected in template: maximum recursion depth exceeded
```

**The trap — this one is nastier than the other two 2.19 gotchas:**
`ansible-playbook --syntax-check` parses structure but does **not** evaluate
templates, so it passes the broken playbook clean. The recursion only fires at
**runtime**, during task-arg finalization (e.g. templating a `command`'s `argv`).
So both `qa-all.bash` **and** `--syntax-check` go green and it still explodes on
the host. (This is now caught by a dedicated `qa-ansible.bash` self-default grep,
added precisely because neither existing gate could.)

**How to apply:**

- Never write `x: "{{ x | default(...) }}"`. To make a var optional, **drop the
  play-var redeclaration entirely** and apply `| default(...)` at the point of
  use: `"{{ x | default([]) | join(',') }}"`. host_vars / `-e` still override.
- A bare `x: "{{ x }}"` inside a `block: |` literal (e.g. a `blockinfile` writing
  host_vars from a `set_fact`) is **fine** — that is literal text templated into
  another file, not a self-reference; the QA grep deliberately only flags the
  `| default` idiom to avoid false-positiving on it.

**Diagnosis:** `./scripts/qa-ansible.bash` now flags it statically; to confirm a
fix actually resolves at runtime, template it in a throwaway play
(`vars: {x: "{{ x | default([]) }}"}` → recursion; point-of-use default → clean).

### Pre-commit secret scanner flags any non-example.com email

The `scripts/git-hooks/pre-commit` secret scanner rejects the commit if **any
staged file** contains an email-like string whose domain is not allowlisted.
`example.com` is allowlisted; generic-looking placeholders on any other domain
are **not** — a local-part against `company.com`, `email.com`, or a real consumer
mail domain is flagged as "Email address" and blocks the commit. (Those non-
allowlisted forms are deliberately not written out literally here: the scanner
scans this file too and would block it.)

**The trap:** It scans the **full content of staged files**, not just the diff.
Editing a doc for an unrelated reason can surface a pre-existing placeholder
email elsewhere in that file and block you.

**Why:** The repo is public; the hardened regex deliberately errs toward catching
real personal addresses, at the cost of false positives on
non-`example.com` placeholders.

**How to apply:** Always use `@example.com` for email examples in docs/configs
(`you@example.com`, `work@example.com`). If a commit is blocked on a pre-existing
placeholder in a file you touched, fix it to `example.com` rather than reaching
for `--no-verify` — it is now in your staged set. See also
[Scrub identifiers before posting](#scrub-identifiers-before-posting-to-any-publicexternal-surface)
and `CLAUDE/ExampleValues.md` for the full placeholder schema.

### CI clean-checkout requirements (.github/workflows/qa.yml)

CI runs `./scripts/qa-all.bash` (six stages); the gitleaks job is its own workflow, gitleaks.yml. A clean CI
checkout lacks three things a local CCY container has, so the workflow must
provide them:

1. **`vault-pass.secret` must exist.** `ansible.cfg` sets
   `vault_password_file=./vault-pass.secret` (gitignored). The
   `qa-ansible-syntax` stage's `ansible-playbook --syntax-check` errors with
   "vault password file not found" at startup even though it never decrypts. CI
   writes a throwaway placeholder before QA.
2. **`ansible-galaxy install -r requirements.yml`** must install the **role +
   collections**, not just collections — syntax-check must resolve the
   `lts.vault-scripts` role.
3. **`roles/` is absent on a clean checkout** (`roles/vendor/*` is gitignored, no
   tracked roles). `qa-ansible.bash` builds its grep search-list from dirs that
   exist, so a missing `roles/` is not a hard error — keep it that way.

**gitleaks:** Use the free OSS **binary** (`gitleaks dir .`), **not**
`gitleaks/gitleaks-action@v2` — the action requires a paid `GITLEAKS_LICENSE` for
org-owned repos. Scan the **working tree**, not full history (history retains
accepted PII, which would red-fail a history scan).

**Push-bypass:** The repo owner has push-bypass on the PR-protected `F*` branches
(a direct `git push` works and prints "Bypassed rule violations").

### project_personas YAML uses flat, full-name platform keys

In `project_personas` config and downstream playbooks, each persona has a `name`
field plus N platform keys at the **top level** — no `tools:` wrapper:

```yaml
project_personas:
  <alias-a>:
    name: "Display Name A"
    github:
      username: <gh-username-a>
      use_for_orgs: [<org>]
    cloudflare:
      account_id: "<account-id>"
      account_name: "<account-name>"
    amazon_web_services:
      account_id: "<account-id>"
```

**Three rules:**

1. **No `tools:` wrapper.** Platform names do not collide with metadata fields
   (`name`, `email`, `default`, …), so nesting is YAGNI. The playbook enumerates
   platforms by treating any persona key not in the known-metadata list as a
   platform.
2. **Key by the platform, not the CLI binary.** Multiple CLI binaries can target
   one platform and share the persona's credentials, so key by the platform.
3. **Use the full platform name, no abbreviations.** A few extra tokens buy much
   more clarity for humans and LLMs.

| Use                     | Don't use        | Covers (CLI binaries sharing this identity)         |
| ----------------------- | ---------------- | --------------------------------------------------- |
| `github`                | `gh`, `git`      | `gh`, `git`, SSH key auth, clone helpers, gh tokens |
| `cloudflare`            | `wrangler`, `cf` | `wrangler`, future `cloudflared`, `flarectl`        |
| `amazon_web_services`   | `aws`, `aws-cli` | `aws`, `cdk`, `sam`                                 |
| `google_cloud_platform` | `gcp`, `gcloud`  | `gcloud`, `gsutil`, `bq`                            |
| `microsoft_azure`       | `azure`, `az`    | `az`, `azd`                                         |
| `npm_registry`          | `npm`            | `npm`, `pnpm`, `yarn` (publish auth)                |
| `docker_hub`            | `docker`         | `docker login`, `podman login` against hub          |
| `fly_io`                | `fly`            | `flyctl`                                            |

When in doubt, write the platform's full marketing/legal name in snake_case.
Field names *inside* a platform block may be CLI-specific where genuinely needed
(e.g. `cloudflare.api_token_keyring_key`); the rule applies only to the top-level
key.

---

### A control experiment that surprises you is usually a broken control

Changing a gate means proving the new version can fail. The proof is a **mutation
control**: break the thing deliberately, confirm the gate rejects it, restore, confirm
it passes again. Two ways that proof silently stops being one:

- **No baseline.** Run the *unmutated* variant through the harness first and confirm it
  passes. Without that, a harness that breaks everything looks like a gate that catches
  everything.
- **Quoting layers.** Substituting code through `bash -c "python3 -c \"…\""` lets `\$`
  reach Python as a literal backslash-dollar. The mutated regex then matches nothing,
  so the *exemption* cases fail while the near-miss cases pass — the opposite of the
  expected pattern. Build the variant with a script file and an `assert` that the target
  string was found exactly once, and print what was emitted.

The diagnostic is the surprise itself. If a control fails in a direction the hypothesis
does not predict, suspect the control before the code. Both instances of this in the
repo's history were broken harnesses, not discovered defects.

### `$?` inside `if ! cmd; then` is the negation's status, always 0

```bash
if ! pin_is_live "$file" "$var"; then
    case $? in                      # ← always 0 here; every arm misses
        1) echo "no such file" ;;
        2) echo "var not declared" ;;
    esac
    exit 1                          # exits non-zero, says nothing
fi
```

The gate still fails, so a test that only checks the exit code passes. What is lost is
the message naming *which* row was wrong — and a gate that fails without saying why
sends the reader to bisect the input by hand. Capture it explicitly:

```bash
status=0
pin_is_live "$file" "$var" || status=$?
if [ "$status" -ne 0 ]; then case "$status" in …; esac; fi
```

Assert on the **output**, not only the status, when a control exercises a failure path.

### A guard is only as good as the question its probe answers

Before trusting a probe's exit code, check **which states it collapses**. A guard that
reads a status as the answer to your question, when the tool is answering a different
one, skips the work on exactly the hosts that needed it.

Measured instance: a play gated its enable step on `systemctl --user is-system-running`
returning 0, meaning it to answer *"is there a user manager here"*. systemd's source is
`streq(state, "running") ? EXIT_SUCCESS : EXIT_FAILURE`, so it answers *"is everything
healthy"* — `degraded` exits 1 too. A user manager that was up but had one failed unit
read as no manager at all, and the enable was skipped on precisely the unhealthy host
the play existed to report on.

Two habits that follow:

- **Read the tool's own source or man page for the exit semantics.** "Non-zero when
  absent" is usually true and usually not the whole answer.
- **Ask why the tolerance exists.** That probe was there to tolerate the CCY container,
  where there is no user systemd — a case that is prohibited anyway. Engineering for a
  case that must never happen bought a false negative on the case that does. Deleting
  the guard fixed it: the operation itself is the probe, and it fails loudly.

Also: a `when:` that skips an operation needs a paired claim about what happens instead,
and that claim must be true. The same play told the operator the unit was `WantedBy`
`graphical-session.target` so "the next login picks it up" — `WantedBy` in `[Install]`
is inert until `enable` writes the `.wants` symlink, so the sentence described a report
that would never fire.

### The seam between two tested components is where the tests are not looking

Two helpers, each with full unit coverage, joined by one line of wiring, is the shape
that ships defects. A real instance: `ProbeOutcome.text` is `""` when a probe **failed**,
and empty `dkms status` output is also a legitimate healthy state — a host with no DKMS
modules. Passing `.text` straight through collapsed the two, so a missing `dkms` reported
`pinned 1.15.0, nothing installed`: a confident claim about a host, derived from a probe
that never ran. Both sides were tested; the join was not.

An end-to-end smoke run does **not** catch this on its own, because the output is
plausible — right shape, right count, no crash. What catches it is naming the thing you
are least sure of and measuring that specifically. Give the join a named function so it
can have tests of its own.

### Completed narrative in a PLAN is where superseded reasoning survives

A plan that carries *why* each finished task was built the way it was will trip its size
gate, and the length is the symptom rather than the cost. The cost is that the argument
for a decision outlives the decision, in a file every session reads in full, indexed as
current state.

Measured instance: a task read *"`SuccessExitStatus=0 1`, because exit 1 means there are
findings"* for a day after that exact line was fixed as a blocking review finding — Python
exits 1 for any uncaught exception, so `0 1` declared a crashed service a success. The
code said `3`. The plan was still arguing for the defect.

- **Completed tasks collapse to what they delivered**, one line, with design reasoning
  behind a link. `JOURNAL/` is append-only and unbounded by design and already holds the
  narrative; the design docs hold the reasoning. A plan holding a third copy is the copy
  that goes stale, because nothing re-reads it to check.
- **Fix the cause, not the edit in front of you.** Four size-gate trips got four
  trims of whichever phase was being touched. Measuring first showed the largest phase
  was a *finished* one at 6,003 bytes against the live phase's 3,785 — so the split I had
  proposed would have left the remainder still dominated by dead work.
- **Check before deleting, not after.** Confirm the journal and design docs actually hold
  the detail. Here they held 88.6k and 59.2k.

### Read the whole list before appending to it

Task numbers inside a plan have no allocator. Plan *folder* numbers do —
`mkplan.bash` takes a lock and allocates atomically, because two sessions once created a
plan 00082 on the same day. Nothing equivalent guards `Task N.M`.

So inferring the next number from the tasks nearest your insertion point produces a
duplicate: appending after a list ending `1.9`, `1.10` and reading the first of those
yields a second `1.9`. Every later reference then points at one of two tasks, including
commit messages, which cannot be corrected.

### A test of the happy path cannot test a failure-path guarantee

Atomicity, locking, rollback, cleanup-on-error, timeouts: the whole value of each is what
happens when the operation **does not finish**. A test that runs the operation to
completion and inspects the result exercises none of it, because the naive implementation
produces an identical result. It will pass, it will look like coverage, and the property
will be unguarded.

Measured instance: `write_atomic` (`tempfile.mkstemp` + `os.replace`) had four tests —
contents read back, directory created, second write wins, no temp file left behind.
Replacing the whole body with `open(path, "w")` passed all four, because every one of
those is equally true of a plain truncating write. The test asserting the property was
even *named* for it (`…never_sees_a_half_written_file`) and did not test it.

- **Write the test against the interrupted operation.** Here: write a good document, force
  a write that raises partway, assert the good one is still readable. `json.dump` with an
  `indent` serialises incrementally, so an unserialisable value gives you a genuine
  partial write for free — no mocking.
- **Mutate the implementation, not just the inputs.** Deleting the mechanism and re-running
  is the only thing that distinguishes a test from a test-shaped thing. A test suite is not
  evidence until each test has been shown to fail.
- **Name a test for what it asserts.** A name describing an unchecked property is worse
  than no test: the name is what gets read in review, and it answers the question nobody
  then goes and checks.

### "Measured" is a claim with a scope, and the scope is usually wrong

Writing *measured*, *verified* or *confirmed* into a plan, a commit message or a comment
asserts something a reader will rely on instead of re-checking. Three ways it goes wrong,
all observed:

- **Repeating someone else's measurement as your own.** A review's finding is evidence
  that *they* measured it. Re-derive before restating it in a tracked file.
- **A sweep narrower than its wording.** "Measured across the four shapes X rejects, and
  **only** one fails" reads as exhaustive. Count the shapes from the source
  (`_FORBIDDEN_IN_UUID` is four characters *plus* an empty check — five) before writing
  a universal quantifier.
- **Environment-dependent output quoted as fixed.** `grep: Trailing backslash` is GNU
  grep's wording; an interactive shell here shims `grep` to ugrep, which says `invalid escape`. Anyone re-measuring without `unset -f grep` gets a different string and
  concludes the note is wrong. Say which tool produced the string.

### Generalise a fix past the file you were reading

The recurring defect across a long review cycle is not a wrong fix — it is a **right fix
applied to one of its sites**. The correction lands where you were reading, and the file
that *consumes* it keeps asserting the pre-fix state, one directory out.

Three specific traps:

- **A `SUPERSEDED` marker on a row that still applies** is a false statement carrying
  authority. Check what the superseding decision actually reverses, clause by clause.
- **A figure has more spellings than you grepped for.** `≈6`, `~6`, `about 6`, `about six`, `roughly six`, `6 of the 46` are all the same claim. Grep for the *concept*, and
  check numbered requirement lists — they read as structure, not as claims.
- **The sibling site may be worse than the one you fixed, so go and look rather than
  assuming it is the same.** A play was fixed for using `{{ user_login_uid | default(1000) }}`
  on the grounds that a guessed uid points at the wrong runtime directory without failing.
  The remaining instance turned out not to be a guess at all: `user_login_uid` is assigned
  **nowhere** in the repo, so the default was a hardcoded 1000 on every run. The same file
  also carried three further copies of defects fixed hours earlier — a status guard that
  skipped the work, a `failed_when: false` swallowing the failure, and a prohibited `debug`
  skip-and-warn repeating a claim already disproved that session.

Before committing a fix of this class, sweep for every other file asserting the same
thing, and prefer a citation that survives an edit (a function name, a greppable prompt
string, `CCY_SKIP_NETWORK_PREFLIGHT`) over a line number. Launcher line numbers in this
repo have gone stale within the hour of being verified, and a stale number that lands on
plausible neighbouring code is worse than no citation at all.

### `lxc-attach` chowns any file its stdout or stderr points at

A probe such as `sudo lxc-attach -n NAME -- cmd | cat` with stderr left on the harness's
capture file hands that file to root: the harness then cannot read its own output back
and reports it as missing. A plain `> file` redirect is no exception: a file made by the
desktop user, mode 0600, is root-owned after
`sudo -n lxc-attach -n NAME -- /bin/true > file`, so redirecting and then reading it back
locks its author out. Three triage probes were lost to this in Plan 00122 before the cause
was seen. Every `lxc-attach` in a script or a probe goes through `2>&1 | cat`
or a `{ ...; } 2>&1 | cat` group, so both streams are a pipe, and a wrapper that runs it
(Plan 00211's `in_guest`) does that inside, so a caller's `2>"${err}"` is safe. The rule
[lxc-attach-file-stream](QA.md#lxc-attach-file-stream) holds every shell script to this. In Go (`lxcfreeze`'s DHCP
renewal) the call goes through `sudo.Capture`, which hands the runner no writers, so both
streams are captured pipes; never pass `os.Stderr` to it.

### An offline team member never blocks anything

The owner's rule for agent-bus teams: a declared team member whose container or session is
not running is offline, and offline is normal lifecycle. Members go offline and come back.
Every play, deploy, acceptance, triage script and tool treats such a member as offline, says
so plainly (`<member> is offline (container stopped)`), and carries on with the rest. It is
never a failure, a refusal or an exit code that stops a run, and never a reason to ask the
owner to start something. A check that needs an online member and has none says NOT JUDGED
and does not fail the run. A running member is still checked in full: a running member with
the wrong binary still fails. This applies to designs too: a new team flow, the bus v2
included, is built so that an offline member is shown as offline and blocks nothing.

In plan bash, list the declared containers with `plan_lxc_online`
(`CLAUDE/Plan/_members.inc.bash`). Its tests are in `scripts/test-planlib.bash`. The rule
`offline-member-blocks` ([QA.md](QA.md#offline-member-blocks)) holds this.

---

## Already Documented Elsewhere

These memories duplicate guidance already in the tracked docs — pointers only,
no restatement:

- **Fail fast, never silently skip** → `CLAUDE.md` (#1 rule, "Fail Fast — HARD
  RULE") and `CLAUDE/InfrastructureAsCode.md`. The "skip-and-warn leaves broken
  state" rationale and the `failed_when: false` / `# FAIL-FAST-OK:` policy are
  fully covered there.
- **Per-Fedora-version default-branch model** (`F42`→`F43`→`F44`, one-line
  `vars/fedora-version.yml` bump, `gh repo edit --default-branch`, local
  `origin/HEAD` resync) → `docs/development.md` ("Branching Strategy" /
  "After Changing the Default Branch — Resync Local Clones"). Only the CI
  clean-checkout and gitleaks specifics from that memory were new and are written
  out above.
- **Use reserved example placeholders** (RFC 5737 IPs, `example.com` emails,
  `<user>` paths) → `CLAUDE/ExampleValues.md` and `CLAUDE/SecurityRules.md`. The
  pre-commit-specific behaviour (full-file scan, non-`example.com` rejection) was
  the new part and is written out above under Project Gotchas.
