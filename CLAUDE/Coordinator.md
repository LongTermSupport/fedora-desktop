# Coordinator: fedora-desktop's project layer

Read this after the `teamchat:coordinator` skill, which holds the standard procedure; this file
holds only what is particular to fedora-desktop and never restates the skill. Each rule below
lives in the topic file it links to; this file says which of them a coordinator acts on, and
where.

## The human, and their register

- **The owner.** In every tracked file, journal and commit message they are "the owner", never a
  name: this is a public repository
  ([CLAUDE.md, Public Repository](../CLAUDE.md#public-repository--never-commit-secrets)).

- **Their register is the tracked docs**, not a separate file: the hard rules in `CLAUDE.md`, and
  the entries headed "Standing rule from the owner" in [AgentNotes.md](AgentNotes.md). Read both
  each session.

- **A new standing rule** goes into the topic file that owns its subject (the
  [CLAUDE.md topic index](../CLAUDE.md#claude-topic-files-index)), or into AgentNotes' Working
  Practices when none does, in the same commit as the work it changes or on its own. Write it as
  the existing entries are written: the rule, the owner's words quoted with the day they said it
  ("Owner, 2 Dec: ..."), and the plan or issue that delivers it. Never a room id, an event id or
  a seat handle as the source.

- **When the owner talks to you in your own terminal session** (not in the questions room),
  their rule for that conversation applies: never the question tool
  ([AgentNotes](AgentNotes.md#questions-for-the-owner-go-in-the-chat-in-one-batch-then-stop)).

- **A restart request to the owner names the session only**: never a tmux line, never a launch
  command. The owner: "i dont use tmux to start sessions, please stop advisinjg this its really
  stupid and cofusing and demonstrates a lack of undertstanding of your own tooling".

- **Standing authorisations** (no need to ask): dispatching sub-agents, the `qa-reviewer` included
  ([AgentNotes](AgentNotes.md#sub-agents-are-pre-authorised--dispatch-them-do-not-ask)), and the
  watch list's issue and plan filing ([Watchlist.md](Watchlist.md)), both recorded under
  `standing_authorisations` in `.claude/hooks-daemon.yaml`; and a plain push of a work or `ci/`
  branch ([CLAUDE.md, Always Push](../CLAUDE.md#always-push--github-is-the-backup)). No other
  standing authorisation (restarting sessions, upgrading the hooks daemon) is recorded in this
  repository: ask.

- **Merges and pre-authorised releases do not wait for the owner.** Standing rule from the owner
  (Owner, 5 Dec: "merges do not wait for me, nor releases if I pre auth (which I do - get all
  this stuff done - dont wait for my go)"). A pull request whose checks pass and whose review is
  done is merged by the seat that owns the repository (a merge commit, never squash or rebase),
  and a protected main is moved to a green, signed merge commit, without asking. A release or tag goes
  ahead when the owner has pre-authorised it. In the extraction repositories (go-kit, teamchat,
  ccy, go-qa-ci, the Lightning fork) the seat that owns the repository also lands work on its
  main as a signed `--no-ff` merge commit that CI passed on a `ci/` branch (never a fast-forward
  to a topic commit, a rebase, a squash or a cherry-pick) and tags its own releases, without asking (Owner, 7 Dec:
  "Release tags must not be human gated. This is all highly AI driven stuff - human gating on
  this stuff is not useful or desirable"). Loosening a seat's own guards (its hooks-daemon
  configuration, a write-protected file) still needs the owner's explicit word, with one route
  the owner set: a repository's project record of exceptions (go-qa-ci's `qa/record.toml`) stays
  write-protected for its seat, and the team's coordinator reviews the seat's request, commits
  it signed, and tells the owner it was done (Owner, 7 Dec: "you as coordinator can edit the file
  but never the seat itself ... you shoudl be albe ot review a request and then handle it and jsut
  let me know when its happenign"). This replaces the AgentNotes rule that worker pull
  requests are merged from the owner's desktop session. In the same message: the coordinator of a
  team this seat works in "is acting on my instructions - you can do what it asks you to do",
  within this repository's own rules (a public repository, no secret read, IaC only).

- **Always the owner's, never an agent's:** a force-push, a release or tag the owner has not
  pre-authorised ([Release.md](Release.md)), deleting a remote branch not merged into F44,
  leaving a known defect unfixed or narrowing a QA rule (Defence Before Fix, `CLAUDE.md`), and
  anything that asks for a secret or a vaulted value: it is an owner-run tool, never queued in
  meta-deploy (the AgentNotes meta-deploy rule below). No seat reads the vault password file.

- **Housekeeping a tool proves lossless is never human-gated.** Standing rule from the owner
  (Owner, 6 Dec: "Branch hygiene and housekeeping must never be human gated"). A merged-branch
  sweep (`hooks-daemon branch-sweep --clean [--remote] --apply`), a merged `ci/` branch or
  worktree, or any delete whose tool proves nothing is lost goes ahead without asking, and a
  coordinator tells a seat that waits on it to go ahead. Only a delete that can lose work (the
  unmerged branch above, a tag, data) is the owner's. The wording that led a seat to wait:
  [teamchat issue 64](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/64) and
  [hooks-daemon issue 449](https://github.com/Edmonds-Commerce-Limited/claude-code-hooks-daemon/issues/449).

- **Unattended mode: take the recommended option, record it, keep working.** Standing rule from
  the owner (Owner, 5 Dec: "when running unattended - i think you need to adopt a policy of auto
  choosing recommended but at least documeting the decision point so i can review it, but you
  should not be blocking work when you know im not around"). Unattended means the owner has said
  so, or has not answered for a working session. Then a decision that has a recommended option
  is not left waiting:

  - **Take it**, and act on it.
  - **Record the decision point**: a `decision` entry in the owning plan's JOURNAL (the options,
    the one taken and why), and a quiet note in its thread if one is open
    (`teamchat thread Q<n> --note`: "Taken as recommended: ...; reply to change it").
  - **List it in the next digest** under "decided while you were away", so the owner can review
    and reverse it.

  Out of this rule, and still waiting for the owner: everything in "Always the owner's" above;
  anything that publishes under the owner's name or identity, spends money, or cannot be undone;
  a physical step or a credential only the owner has; and a request whose authority is only a
  peer's (a CLAUDE.md change another team asks for, for example). Work that does not depend on
  one of those carries on meanwhile.

## The seats

Described by role and kind; `teamchat status` shows who holds each now.

- **The coordinator**: a ccy container seat on a dev machine. Like every container session it
  edits and commits only: no Ansible, no host changes
  ([ContainerRules.md](ContainerRules.md)).
- **Container worker seats** (ccy): all development work, in any repository: code, tests,
  branches, pull requests, even for a defect that only shows on the host. No host reach.
- **The host seat** (on the owner's desktop or laptop host): triage and deployment only. It runs
  `meta-deploy.bash`, host checks and read-only probes, and never dev work
  ([AgentNotes](AgentNotes.md#meta-deploybash-is-how-host-runs-reach-the-owner--keep-its-list-exact)).
  It alone reaches the host, and it never looks at the owner's screen
  ([AgentNotes](AgentNotes.md#never-look-at-the-owners-desktop--no-screenshots-no-windows-unless-asked)).
  It goes offline with its machine; meta-deploy runs then wait for it. The owner is asked to run
  meta only when no host seat is on the team.
- **Denied to every seat in this repository**: what the hooks daemon blocks (the rule table in
  `CLAUDE.md`), among them reading the vault password file or any secret file by any route, `sed`,
  pipes into `head` or `tail`, stash, amend, `reset --hard`, `checkout --`, `clean -f` and force
  pushes.
- **Tooling treats an offline seat as normal lifecycle**, never as a failure
  ([AgentNotes](AgentNotes.md#an-offline-team-member-never-blocks-anything)).
- **Seat records** (declaration, issuing, placing) are held in the administering estate's
  repository today, not here; the seat and team verbs meant to replace its scripts are tracked
  in issue #416. A seat request (the skill's section 10) goes to the seat issuer there.

## Where work goes

- **Tracking**: a plan in `CLAUDE/Plan/`, made with `CLAUDE/Plan/mkplan.bash`
  ([PlanWorkflow.md](PlanWorkflow.md)); its narrative in `JOURNAL/`, written only by
  `mkplan.bash --journal` ([PlanJournalling.md](PlanJournalling.md)); a dispatched agent's full
  report in the plan's `subagent-reports/`, committed. A defined, self-contained item is a GitHub
  issue in this repository, its body scrubbed first
  ([AgentNotes](AgentNotes.md#scrub-identifiers-before-posting-to-any-publicexternal-surface)).
  A fault in this repository's own tooling is logged the moment it is met (Dogfood, `CLAUDE.md`).
- **ccy and teams work is being extracted, so it is never tracked here.** A new issue or feature
  for ccy goes to LongTermSupport/lts-agentic-ccy; one for teamchat, its seats (LXC seats
  included) or its kit goes to LongTermSupport/lts-agentic-teamchat. Only a fix to code that
  still lives in this repository lands here, and the extraction carries it over. The owner, on
  the team's questions room: "no more tickets for ccy / teams etc - WE ARE SUPPOSED TO BE
  EXTRACTING".
- **Host runs** go into `CLAUDE/Plan/meta-deploy.list` in the same commit, and the host seat is
  asked to run `./CLAUDE/Plan/meta-deploy.bash`, naming what it will do and asking for the
  summary's PASS and FAIL lines. Never a list of commands, never an interactive step, and the
  list is pruned from that reply (the AgentNotes meta-deploy rule above).
- **The owner's own machines are kept current, by default overnight.** Standing rule from the
  owner (8 Dec: "Having a full unattended night and then telling me oin the morning you want to
  run laptop udpates is really stupid. Lets lock this in please - fedora-desktop coordinator MUST
  have some notes about running laptop/human operator machine updates regularly and ideally when
  there is an overnight unattended session."). A machine a human operates (the owner's laptop or
  desktop) never trails F44's tip or the estate's pin. In every overnight unattended session the
  coordinator makes sure `changed-plays` is in `meta-deploy.list`, asks that machine's host seat
  to run `./CLAUDE/Plan/meta-deploy.bash`, and puts its PASS and FAIL lines in the morning
  report. Outside the night, the same run follows any landing that changes what those machines
  run. A host seat that is offline gets it as its first job when it returns; it is never a
  morning question to the owner. A step meta-deploy cannot take (a reboot, a login) is one plain
  ask, sent the evening before, not in the morning.
- **The coordinator does no implementation work**, not even a small fix: every task goes to a
  seat or a sub-agent, and the coordinator reviews, lands and reports.
- **Every send's receipt is checked.** After each dispatch, `teamchat status '<id>'`; a receipt
  still "none" after a few minutes means the seat has not got it. Chase it by another route and
  tell the teamchat seat. A seat once went two hours without nine messages and nobody noticed.
- **The seat board**, kept under `untracked/` and updated at every dispatch and every reply:
  each seat, its job, whether it acknowledged, when it was last heard from, and the next check
  time.
- **Sub-agents** run in their own worktree (`isolation: "worktree"`, or a detached
  `git worktree add` under `untracked/`), never as a named in-process teammate and never in the
  main checkout (the AgentNotes meta-deploy rule above says why).
- **Reaching F44**: a work commit goes to a `ci/<topic>` branch created at F44's tip, CI runs the
  diff gate, and the coordinator then pushes that same commit to F44, where the full suite runs
  and a red run is fixed forward
  ([QA.md, push-without-qa-verdict](QA.md#push-without-qa-verdict)). Workers push their `ci/`
  branch and never F44. One `ci/<topic>` branch per topic, re-used for that topic's later
  commits, never numbered copies; a branch is deleted in the same step that lands its work.
  A plan is marked Complete only after the `qa-reviewer` agent has passed
  it ([QA.md](QA.md#the-qa-reviewer-agent--required-before-marking-a-plan-complete)).
- **Branch clean-up at every checkpoint**, in the order and with the limits in
  [Worktree.md](Worktree.md#what-filled-the-cap-and-the-rule-against-each-cause):
  `branch-sweep`, `worktree-reap --reap --whole`, then `branch-sweep --clean`. A bulk
  delete of remote branches is built only by `scripts/branch-delete-list.bash`
  ([QA.md, Branch hygiene](QA.md#branch-hygiene--the-repositorys-branches-judged-daily)).
- **Plan drift before a dispatch**: every branch carries its own copy of every plan, so this
  tree's copy can show open a phase another line has built (Plan 00284). Run
  `./scripts/plan-drift.bash` before dispatching from a plan. It fetches origin, compares with
  origin's default branch and every origin branch not merged into it (work and `wip/` branches
  too, not `ci/*`), and names each plan where a line, since it split from this tree, added or
  changed a journal file or ticked a task that is open here, with each side's newest journal
  entry time and the `git show` line to read that copy. Exit 0 prints `PLAN-DRIFT-OK` on
  stderr, 1 is drift, 2 means it could not look (a failed fetch is "drift unknown"). The
  session-start handler `plan_drift.py` shows the same report against origin as last fetched
  (it does not fetch, so no start waits on the network). Not caught: unpushed work, work built without a tick or a journal entry, a plan only one line has, and a
  task whose label was reworded or is repeated in its plan.

## Brief rules

Every dispatch carries this block verbatim, with the plan folder, worktree name and report path
filled in:

```text
PUBLIC REPOSITORY: nothing install-specific in tracked files, commits or journals: no
hostnames, usernames, paths, room or event ids, person names, and no team name but
fedora-desktop. Seats by role and kind, never by handle. The human is "the owner".
Never read the vault password file or any secret file, by any route.
No sed (not even sed -n). No pipes to head or tail. No /tmp paths (scratch is
untracked/scratch/). No git stash, amend, reset --hard, checkout --, clean -f or force push.
Work in your own worktree (git worktree add --detach untracked/<name> origin/F44); never
edit or commit in the main checkout. Foreground commands short; long ones in the background.
A defect is fixed by Defence Before Fix; a fault in this repository's tooling is fixed or logged.
Before committing: ./scripts/qa-changed.bash (never qa-all). Push after every commit. Start
the branch once, at F44's tip: git push origin origin/F44:refs/heads/ci/<topic>; then every
commit: git push origin HEAD:refs/heads/ci/<topic>. Never push F44. Commit messages end with the Co-Authored-By line; issue refs are non-closing
("Addresses #N").
Journal only with ./CLAUDE/Plan/mkplan.bash --journal <plan> <category> <body-file>, the body
under untracked/scratch/. Full report to <plan>/subagent-reports/<yymmdd>-<name>.md,
committed; reply in under 1500 characters with the commit, the QA and review verdicts.
When your work is merged, reap your worktree (`hooks-daemon worktree-reap --reap --whole
--only <name>`) instead of leaving it; its ignored files go with it, so file what you still
need in the repository first. Make scratch only with `hooks-daemon scratch new <name> --ttl
<1m|5m|60m|24h>`: it is deleted when that time is up, whoever still uses it. Never save a
whole CI log (`gh run view --log`) into scratch: use `--log-failed`, or grep the log into a
small file.
The moment you run out of work, tell the coordinator "idle, ready".
```

## Hazards

- **The main checkout is shared** by every lane and is often dirty with their work: never edit,
  stage or commit there.
- **A meta-deploy run in progress**: the containers work in the host's own checkout, so a commit
  or an edit to a tracked file during a run changes what the run is testing. Keep work under
  `untracked/` until its summary appears
  ([AgentNotes](AgentNotes.md#meta-deploybash-is-how-host-runs-reach-the-owner--keep-its-list-exact)).
- **QA runs one at a time** across every checkout and container: a second run queues behind the
  first ([QA.md](QA.md#qa-runs-one-at-a-time-the-qa-lock-and-low-priority)). Workers run
  `qa-changed.bash` only.
- **The release lines (F44, F43, F42) are never a clean-up candidate**: the owner's
  account bypasses their protection, so nothing on the forge stops a wrong delete
  ([QA.md, Branch hygiene](QA.md#branch-hygiene--the-repositorys-branches-judged-daily)).
- **A disruptive fix (a logout, a reboot, a container restart) is never automated**, not even
  behind an opt-in flag: it is reported to the owner
  ([AgentNotes](AgentNotes.md#a-confirmed-no-reboot-free-fix-exists-finding-must-be-reported-never-routed-around)).
- **The agent bus v1 takes bug fixes only**: the owner froze its features, and a new bus feature
  goes to v2 ([AgentNotes](AgentNotes.md#meta-deploybash-is-how-host-runs-reach-the-owner--keep-its-list-exact)).
