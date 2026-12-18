# Task 2.6 (c) with Task 0.4: create makes only a v2 team, and v1 is deactivated, not removed

The owner, 7 Dec: "it should only be possible to create a v2 team". Later the same day: "for now
we skip removal and just deactivate" (D5). This branch merges `origin/ci/v1-deactivate` (Task
0.4) with the create work.

## What a person sees

- `ccy-teams create` runs the teamchat (v2) wizard. `create --teamchat` is the same wizard, so
  instructions already given keep working. Any other argument is a usage error (64).

- The picker's two create offers run the same wizard: no team on the machine, and no team for
  this checkout.

- In `ccy --teams` (choose-teams), the "+ Create a team" row and an unknown team's "Create team
  X now" offer run the same wizard, with X offered as the id. The wizard writes the declaration
  and names the next step: queue the play, have the host agent run `meta-deploy.bash`, then
  the separate approval. A new team runs only once the play has applied it, so nothing is
  launched into it. The chooser says so and comes back to its list (other marks kept) or to the
  question about the unknown team. Cancelling the wizard also comes back. Any other failure
  becomes the run's exit code.

- Everything else Task 0.4 lists is still refused with exit 78 through
  `internal/teams/deactivated`:

  - the launch verbs, so `ccy --teams` on a v1 team, Quick Launch, restore, restart,
    `cc --teams` and `cc --bus`;
  - `apply` and `lxc-add` of a v1 team, and `restore`;
  - `session add` and `move` on a v1 session;
  - the chooser's scope widening;
  - the picker's start, LXC, update and restart lines on a v1 row.

  The refusal now names `ccy-teams create`, not `ccy-teams create --teamchat`. `ccy-teams remove` and `backup` still take a v1 team down.

## Code

- `teams/app.go`: `create` goes to `V2Wizard.Create`, never to the deactivation refusal. The
  chooser is given `V2Wizard.CreateNamed`. The deactivation branch's `noTeamMadeInALaunch` is
  dropped, because the wizard replaces it.
- `teams/v2wizard`: `CreateNamed(ctx, name)` offers the name as the id. `Create` is
  `CreateNamed(ctx, "")`.
- `teams/chooser`: `CreateFunc` is `func(ctx, name) term.ExitCode`. One `created` helper
  serves the list and the unknown-team question.
- `teams/picker`: `V2Wizards.Create` is used by both offers, through the deactivation branch's
  `createTeam`.
- The v1 create wizard (`src-go/internal/teams/create`) is NOT deleted. I had deleted it before
  the scope changed; a later commit put it back as it was, with its `project_repo_boundary`
  ratchet row and its GoProjectRules note. It is dormant and unreached. `deadcode -test`
  counts its own tests, so it is not flagged.
- Merge fixes:
  - The deactivation branch had committed a 9.6 MB build artefact,
    `src-go/untracked/scratch/tmp.mTm8PSq3kv/driver`. It is removed.
  - That branch also dropped the suite's `PATH_WITHOUT_GUM` block. It is restored, because the
    "gum missing" case uses it.

## Why ci/v1-deactivate failed

CI run 47820702651 failed in "picks the protected line": `ci/v1-deactivate contains the tip of no protected line on origin`. F44 had moved past the commit the branch had merged (a588f2e9e
then, bf5273141 now). "QA ()" failed only because that scope job failed. This merge contains the
F44 tip, which fixes it.

## ccy version

The launcher and `lib/agent-bus-membership.bash` changed, so the launcher is 3.124.704, above
F44's 3.124.703. The deactivation branch had 3.124.675, which is below F44. The container stays
2.84.701. The changelog keeps every entry from both sides. Its new 3.124.704 entry says the
release carries both. The 3.124.675 entry's create wording is corrected. The meta-deploy entry
for Task 0.4 is updated the same way.

## Tests

- `go test ./internal/teams/... ./internal/helpcheck` passes, after two fixes to merged lines:
  - the `apply` usage row in `TestSubcommandsReachTheirRealFlowsWithTheirUsageErrors` is
    dropped, because apply is refused now;
  - the exit code `offers_test` expects is corrected.
- `golangci-lint ./internal/teams/...`: 0 issues.
- `scripts/test-ccy-teams.bash`: 287 passed, 0 failed.
- `scripts/test-ccy-teams-command.bash` passes; its result is in the reply.
- New tests, each written first:
  - `TestCreateIsTheV2WizardWithOrWithoutTeamchat`
  - `TestCreateTakesNoOtherArgument`
  - `TestTheChoosersCreateIsTheV2Wizard`
  - `TestCreateNamedOffersTheNameAsTheId`
  - the chooser's list, unknown-team and multi cases.

## Docs

- `usage.txt`
- `docs/agent-bus.md`
- `docs/ccy.md` (the chooser's create row and unknown-team offer)
- `src-go/CLAUDE.md` (the layout list: `v2wizard`, and `create` as dormant)
- Plan 00282: Task 0.4, Task 2.6 (c) and the Task 3.1 note.

## Not done

- The v2 wizard pre-fills nothing from the checkout, such as its repository. The v1 wizard did.
  This would be a small addition to `CreateNamed` if the owner wants it.
- The v1 Python helpers (`declare.py`, `checkout.py`) still say "ccy-teams create" in their
  messages. They are dormant v1.
