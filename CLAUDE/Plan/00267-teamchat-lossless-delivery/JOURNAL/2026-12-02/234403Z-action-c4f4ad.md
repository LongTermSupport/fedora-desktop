## 23:44 · action · —

Phase 5 red, Tasks 5.2 and 5.3 (part): tests written first and run before any code.

- `records_test.go`: the `dropped` and `send-state` kinds' byte forms, and `ItemOf` (moved from teamsync's `itemKind`).
- `cli/verbs_test.go`: `dropped` in the verb table, the outside list and the multi-team verbs; the usages of `status [<event-id>] [--all-open]` and `dropped [--since MS] [--redeliver ID]`.
- `cli/statushelp_test.go`: help status defines every team-record count by its key (register R71) and every send state.
- `wire/request_test.go`, `client/client_test.go`: the ops `dropped` (30 s) and `status.sent` (60 s), and their args.
- `engine/dropped_test.go`: the ledger listed with `--since`; `--redeliver` puts a drop back pending (marked redelivered, out of the ledger), refuses one not in the ledger (not-found), one that still drops (untrusted) and one the server no longer serves; a redelivered item is not covered by its room's floor at its rejudge.

Red: every package failed to build (`undefined: Dropped`, `OpDropped`, `OpSendState`, `records.Dropped`); log `untracked/scratch/p5/red-52.log` in the worktree.
