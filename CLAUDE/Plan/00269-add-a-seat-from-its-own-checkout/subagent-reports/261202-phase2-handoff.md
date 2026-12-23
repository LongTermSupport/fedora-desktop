# Plan 00269 Phase 2 handoff (second seat, after Task 2.3)

This seat built Tasks 2.2 and 2.3 test first in the detached worktree `untracked/wt269`, pushed
to `ci/269-seat-add`, and stops at its context budget before Task 2.4.

## Done

- Task 2.2 (`2c9c3a587`): `served_by` read into `declare.Declaration.Served` (never `Teams`);
  `system.Life.Where` (`Here`, `Route`, or undeclared) with the Declared seam returning
  `system.Entry`; the play's `tc_teams` drops served entries; the private-name pin takes the
  alias; dist and docs examples. CCY_VERSION 3.124.200 (the pre-commit hook counts
  `internal/teams/system` as CCY code; .94-.171 are used on other lines, so .200 leaves room).
- Task 2.3 (the commit after it): `teamchat-admin member serve` in `admin/memberserve.go`; `list`
  is in the schema and fails 1 until Task 3.1.

## Left, in order

- **Task 2.4 `SSHIssuer`**: `seatadd`'s issuer seam (see `SudoIssuer` in
  `internal/teams/seatadd/seatadd.go`). argv exactly `ssh -T <route> sudo -n /usr/local/sbin/teamchat-admin member serve` (the path is `paths.AdminBinaryPath`); the request is
  `execx` stdin (`execx.Feed`); S12's route check `ssh -T <route> /usr/local/sbin/teamchat-admin version`, S14's `sudo -n -l ...` probe (exit 255 is ssh's own failure, any other non-zero is
  the missing rule, 78, quoting D1's sudoers line); S19 failure carries ssh's exit and last
  stderr line, never stdout, and clears stdout. A test holds the docs' sudoers line to the argv
  (S18).
- **Task 2.5**: `Adder.Add` uses `Life.Where`: `Here` -> `SudoIssuer`, `Route` -> `SSHIssuer`,
  undeclared -> S11's refusal (78). The two hand pipes in `seatadd.go`; the plan says R90's
  detector (Plan 00265 Task 4.2) must be red on them first: check whether it exists; if not,
  record the dependency as open in PLAN.md rather than removing them silently.
- **Task 2.6**: `Adder.NewSeat` (S37, S38): asks "Fetch a seat" / "Cancel" through `ui` at a
  terminal; headless refuses 78 naming `ccy-teams seats add <team>`. Read
  LongTermSupport/lts-agentic-ccy#61 first (the previous report says so).
- At the end: `qa-reviewer` over `git diff origin/F44...HEAD` for the plan's changes.

## Faults met (dogfood), for the coordinator to log

- The post-edit Ansible lint hook runs `ansible-playbook --syntax-check` in a worktree that has
  no `vault-pass.secret` and reports the missing file as a lint failure of the play being
  edited, on every edit. Not fixed here; not yet filed.

## Closed by the third seat

Tasks 2.4 (`9e45f1de1`), 2.5 (`0bf25c46f`) and 2.6 (`f1586474f`) are done; the Phase 2 review is
`261202-qa-review-phase2.md` beside this file, with its open items recorded under Delivery &
Milestones in PLAN.md. Phase 3 (Task 3.1) is next. One more dogfood fault, for the coordinator:
the secret-file guard denies a Bash command holding a Go pointer type such as `*sshWorld`,
because it reads the leading `*` as a glob that matches one of its protected patterns.

