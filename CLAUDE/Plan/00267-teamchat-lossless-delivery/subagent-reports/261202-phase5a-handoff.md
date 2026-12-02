# Plan 00267 Phase 5: handoff after Task 5.2 (and parts of 5.1, 5.3)

Branch `ci/267-phase2`, worktree `untracked/wt267`. The commit carrying this file is the tip.

## Done

- Task 5.2 `teamchat dropped [--since MS] [--redeliver ID]`: `engine/dropped.go` (listing,
  `redeliver`, `dropOf`, `redelivered`), `records.Dropped`, `wire.OpDropped`/`DroppedArgs`,
  the client args, the CLI row, `Pending.Redelivered` (rejudge skips the floor for it,
  `engine/recv.go` `rejudge`), `knows()` in `engine/serve.go` finds a drop's team.
  `teamsync.itemKind` moved to `records.ItemOf` (shared by the redelivery).
- Task 5.3 part: `statusNotes` in `cli/verbs.go` (help status defines every count and send
  state), test `cli/statushelp_test.go`.
- Task 5.1 part: the CLI forms (`status [<event-id>] [--all-open]`), `client.receiptArgs` maps
  them to `wire.OpSendState` ("status.sent", 60 s, `SendStateArgs`), `records.SendState` and
  `records.SendStates`.
- Red journalled (`JOURNAL/2026-12-02/234403Z-action-*.md`). go test -race over the touched
  packages: see the commit message; golangci-lint clean on them.

## Left

- origin/F44 has moved past the branch: merge it in first (last time only the CCY_VERSION
  line, the Dockerfile label and the changelog conflicted; keep the higher versions and both
  changelog entries). CI on 99cb692f3 (Task 5.2) is still to be read.

- Task 5.1, the link's half: `Serve` has no `wire.OpSendState` case yet (a `status <id>` is
  answered internal "not served yet"). Planned shape: `team.Team` gains
  `SendStates(ctx, id *string) ([]records.SendState, error)`, built in teamsync beside
  `History` (`teamsync/verbs.go`): the own send(s) from main (`GetEvent` for an id, one
  backward `/messages` page of 100 for `--all-open`, own sender only), the receipts from one
  backward page of the reports room (decode with `proto.DecodeContent(content, proto.ReportKeys)`, roster class coordinator/worker, `Receipt.To` holds self, `Of` wanted),
  latest per (of, sender) by `At`; per addressee (`Content.Addressees()`): its receipt's
  state, else `awaiting` when the addressee was seen with `Content.Kit > 0` (receipts carry
  the kit too), else `unconfirmable`. `--all-open` keeps sends with any addressee not
  delivered/bounced/recorded. Engine `sendState` resolves the team with `e.single` (id) or
  each held team (`--all-open`) and writes the records. Fake `fakeTeam` in
  `engine/engine_test.go` and `link/link_test.go` need the method.
- Task 5.3: the member record's `kit` (needs the team goroutine to remember each sender's last
  `Content.Kit` as it judges; memory only is the smallest, an open decision whether to
  persist); the skill text `files/opt/claude-yolo/optional/teamchat/plugin/teamchat/skills/teamchat/SKILL.md`
  (dropped, status <id>, the states).
- Phase 5 qa-reviewer pass; version bump if the hook demands (ccy 3.124.330+, container
  2.84.330+, changelog).

## Do not land past

The coordinator should land Phases 2-4 from the last green commit before this one: this tip
ships a `status <id>` the link does not serve yet.

## Tooling faults met

- project_containment denied a redirect to `../untracked/scratch/...` from the worktree's
  `src-go`, judging it against the main checkout's root (already reported in the phase 4b
  handoff; met again).
- error_hiding_blocker denied `key, _, _ := strings.Cut(...)` and `d, _ := bounced(...)`:
  blank identifiers that discard no error.
- `mkplan.bash --journal` still prints "wrote a action entry".
