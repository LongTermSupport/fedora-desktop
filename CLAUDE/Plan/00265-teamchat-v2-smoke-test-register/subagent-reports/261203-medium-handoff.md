# Handoff: Plan 00265 medium register items (ci/265-medium)

Branch `ci/265-medium`, built on F44 f08302e80 (a detached worktree). Image range given:
ccy 3.124.450 to 3.124.469, container 2.84.450 to 2.84.469.

## Done (shas on ci/265-medium)

- 38ff113cb: PLAN.md's stale duplicate Phase 4 removed; the landing criterion ticked.
- 0a0a7c0ee (ccy 3.124.450): #444, a host seat's conversation is recorded at its end and found
  by the rows, the pick and the restore. Left: plain `cc --teams` resuming it by itself.
- 5caa320f7 (ccy 3.124.451): R89 residue investigated; the disconnect log names the status.
  Owed: a host read of a laptop seat checkout's `.claude/ccy/pingbus/disconnect.log` around the
  26 Nov shutdown.
- 5189f6fa5 (ccy 3.124.452, container 2.84.452): R75 (b), `ccy-teams seats forget`, generic.
  Open: R75 (a) and the owner's Q17.
- The review-fix commit after it (ccy 3.124.453): both reviews' real findings fixed; reports
  `261203-medium-correctness-review.md` (with its disposition) and `261203-medium-qa-review.md`.

## Left

- R81 (item 16): `teamchat history --since/--until`, paged, `--shape` without bodies, the
  window for the coordinator. Read so far: `member/cli/verbs.go` (the history verb spec,
  `--room`, `--limit` 1-100), `member/engine/serve.go` `history` (`maxHistory` 100),
  `member/teamsync/verbs.go` `Team.history` (one backward `/messages` page, types
  `proto.MessageType`; `historyOf` builds `records.History`). Correction for the register:
  history already reads the whole room, not only the member's own traffic. A window needs the
  `/messages` `from` token loop until an event older than `--since`, a page bound, and a body-free
  record kind for `--shape`; teamchat is in the image, so it takes a container bump.
- R87 (item 21): an operator signal reaching a host cc seat. Not started.

## How to continue

Work in the same worktree or a fresh detached one at the branch tip; push to `ci/265-medium`.
CI on the branch: `gh api 'repos/LongTermSupport/fedora-desktop/actions/workflows/qa.yml/runs?per_page=8'`,
no more than once a minute.
