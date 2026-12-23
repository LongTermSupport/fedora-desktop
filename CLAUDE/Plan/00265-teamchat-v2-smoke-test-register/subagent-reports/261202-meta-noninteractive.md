# R79 follow-up: a meta-deploy entry never prompts the owner (#466)

The owner, 2 Dec, after the queued R79 entry stopped at its names question: "meta should not
be interactive". In #466: "the meta should be totally deterministic, you shuold know exactly
what its going to do, not have some random human questions". The commit addresses #466 and
does not close it.

## Why no check was built

The owner's words on #466, at 10:06Z, verbatim:

> 1 yes but dont go into over engineering mode here. Some guiidance should be fine, dont
> build loads of CI gates etc on this. Meta deploy is a shortcut system to allow easily
> managing a queue of tasks. It shoudl be fast and efficeint to work with, never some over
> engineered CI gated monstrosity

A static preflight that refused a list holding a prompting entry was built, proven red and
green, and then cut before the commit on the lead's instruction. No gate, check or lint was
added for prompts or for done entries.

## What the commit does

1. **Every unit runs with stdin from `/dev/null`.** `meta-deploy.bash` adds `</dev/null` to
   each unit: playbook, script, triage, deploy and acceptance. A prompt that reads stdin then
   fails at once instead of hanging the batch. It also exports `RUN_BASH_HEADLESS=0`, sharing
   one statement with the existing export, so the ratchet count does not grow. Without it,
   run.bash switches to headless provisioning, which reads a different configuration. It does
   that whenever stdin is not a terminal and a `RUN_BASH_*` variable such as
   `RUN_BASH_OFFER_ISSUE` is set. One limit: a script that opens `/dev/tty` itself, as Plan
   00257's did, still waits. That is why the guidance tells authors to read what an entry runs.

2. **The prompting entries are out of F44's list.**

   - R79's names step. It is the owner's own one-line command. Its header and REGISTER R79 say
     it is run by hand and never queued. Its play, `play-git-hooks-security.yml`, is not queued
     on its own: the script runs it after writing the names, and run alone the play would pin a
     list without them.
   - Plan 00257's `lxc-no-autostart-acceptance.bash`. It asks `[y/N]` per container, from
     `/dev/tty`, whether to reboot it. The disruptive reboot is now an owner-run step: its
     header and the plan say it is run by hand at a terminal and never queued.

3. **Guidance for entry authors.** AgentNotes' meta-deploy section has two new rules:

   - "A meta-deploy entry never prompts the owner", with both owner quotes. It says to read
     what an entry runs, and what that sources, for anything that asks, and it lists the forms.
     A step that needs the owner's input or choice is an owner-run command, never queued.
   - "A done entry leaves the list": the commit that records a pass, or marks a plan Complete,
     takes the entry out.

   The prune bullet now says that every request to run meta asks for the summary's PASS and
   FAIL lines back, because the summary is untracked and lives only on the machine that ran
   it. CLAUDE.md's meta-deploy paragraph, PlanWorkflow and the list's header each have one line
   on this.

## Red, then green

The suite `scripts/test-meta-deploy.bash` has one new case: a script entry and a plan
`deploy.bash` that each try to `read` while meta-deploy's own stdin is fed `typed`.

- **Red:** run with F44's `meta-deploy.bash`, the case fails: `FAIL a unit's stdin is /dev/null ... (exit 0 a unit read meta-deploy's stdin ...)`.
- **Green:** run with this change, the whole suite passes, this case included.

This is #466's acceptance that a run with stdin closed never waits on input.

## The sweep

- **Queued on both F44 and v2-smoke:** the same two prompters, and no other. I read every
  other entry and what it sources, and none asks the owner anything: 00276, 00277, and the
  consumer, claude-yolo, teamchat, agent-bus-element, photography, claude-devtools and
  git-configure plays.
- **v2-smoke's list still holds both entries.** They need the same removal when F44 is merged
  into it.
- **Not queued, but they would ask if queued:**
  - Plan 00054's `update.bash` (`read -rp`);
  - Plan 00139's `deploy.bash` (`read </dev/tty`);
  - Plan 00209's `acceptance-host-cc-v2.bash` (`read -p </dev/tty`, already behind
    `PLAN_ASSUME_YES`).

## The owner's one-line commands

Both run from the checkout's root, at a terminal on the host:

```
./CLAUDE/Plan/00265-teamchat-v2-smoke-test-register/r79-private-names.bash
./CLAUDE/Plan/00257-cross-host-lxc-team-members/lxc-no-autostart-acceptance.bash
```

## Done entries

The owner asked at 14:15Z: "why this step si still in meta - surely its done now?"

meta-deploy records a passed unit only as a `PASS` line in
`untracked/plan-runs/_meta-deploy/<stamp>/summary.txt`, on the machine that ran it. That file
is untracked, and no record of the 14:14Z run reached this repository. So I cannot tell from
the repository whether any entry ran green on the owner's machine, and I pruned nothing
besides the two prompters. Each entry left is shown below with what the repository holds:

- `00277-owner-lightning-team-account`: In Progress. Queued at 12:30Z on 2 Dec (journal
  123050Z), first in the list, so the 14:14Z run reached it. The 00277 seat's uncommitted
  journal draft says that run failed this plan's deploy and triage (a missing team CA), and
  that a fix is in progress. It stays.
- `00276-lightning-local-build`: In Progress. The re-run after the OOM fix (a86a72b9a) is
  queued, and the plan says so. No result recorded.
- `play-claude-code-consumer.yml` (#452, ccc off): queued 1 Dec (9b4f02247). No result
  recorded.
- `play-claude-yolo.yml`: Plan 00274 is "awaits the host run of play-claude-yolo.yml", and Plan
  00273 is In Progress. No result recorded.
- `play-teamchat.yml`: carries Plan 00273's and 00266 C.2's changes. No result recorded.
- `play-agent-bus-element.yml --tags agent-bus-lightning`: Plan 00268 is In Progress. No result
  recorded.
- `changed-plays`: what it picks up is decided when it runs.

To prune them, I need the 14:14Z run's summary.txt PASS lines from the owner's machine. Every
entry those lines show as PASS then comes out in one commit. One stray: the list ends with a
Plan 00274 description that has no entry under it. It describes the `play-claude-yolo.yml`
run above.

## Dogfood faults met

These are for the coordinator to log.

- The hooks-daemon secret-file guard matched the glob `*.secret*` on the token `fzf`, a regex
  alternation in a script, and later on the token `../red.out`. Both are false positives.
  Plan 00277's journal records the same fault with the token `shellcheck`.
- The destructive-git guard refused one command that wrote `git show` output into a scratch
  copy and later deleted the copy. It read that as evacuating a worktree. This is a false
  positive.
- `mkplan.bash --journal` takes the plan number only and refuses the folder name. The hook's
  hint says `<plan>`, which reads as the folder.
