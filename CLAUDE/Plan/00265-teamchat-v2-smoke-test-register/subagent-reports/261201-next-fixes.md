# Next fixes, 1 Dec: R28, R14, R27, R24, R8 (U6)

Items 05-09 of PLAN.md's "Open work, by size", after the small-fixes batch
([261201-small-fixes.md](261201-small-fixes.md)). Each is its own commit on `v2-smoke`, red test
first. The decided behaviour and the Defence Before Fix outcome are in each REGISTER entry.

| Item  | Commit    | Versions                          | What changed                                                                                                                                                                       |
| ----- | --------- | --------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| R28   | 0f9962b65 | ccy 3.124.156, container 2.84.132 | An edit of an unattached human post whose original the index folded adds no unattached entry of its own; the reply to the edit (which answers the original) empties the list.      |
| R14   | ddf907941 | ccy 3.124.157, container 2.84.133 | The register's premise was wrong: an idle member is `online`; `unavailable` is a link stopped with no clean end. `present` stays `online` alone; `help status` now defines it.     |
| R27   | d65ba2166 | ccy 3.124.158, container 2.84.134 | A 400 or 413 send refusal names its errcode (else status) and says to change the text, size or the event it replies to; a 404 or odd status still says tell a human.               |
| R24   | ac45c71df | ccy 3.124.159, container 2.84.135 | Both forge refusals (`provenance`, `forge`) say what the forge did not show and that a push seconds old may not show yet: wait and send again once. No retry in the send.          |
| R8 U6 | 2ccae0960 | ccy 3.124.160, container 2.84.136 | A promotion's MEMBERSHIP line says to load the `teamchat:coordinator` skill; the name is `proto.CoordinatorSkill`, held equal to the kit's `paths.CoordinatorSkillName` by a test. |

## Defence Before Fix

- **R14 (swept, fixed more):** "a closed-set word a status record shows and the help does not
  define". The sweep of `status`'s records found the team `trust` and the room `state` words
  undefined too; both are now defined and held by a second help test (red on all 15 words).
- **R27 (swept):** all 35 "tell a human" templates in `internal/teamchat` were read; `sender.go`
  is the only non-transient send refusal path.
- **R8 U6 (swept):** the skill name, outside tests, is only in the two constants (now held
  equal) and a comment.
- **R28, R24: no detector possible.** One post counted twice as itself and its edit, and which
  causes a check confuses, are facts about meaning, not code patterns. Hand sweeps are in the
  REGISTER.
- No new project rule was written: none of the five classes is a code pattern a `go/analysis`
  pass could see. The existing driver did catch a defect in R27's own test (leakcheck registered
  twice in one test), fixed with subtests.

## Verification

- Each new test was seen red first. U6's red and green ran in a detached worktree
  (`untracked/scratch/wt-n265`, no branch), because this checkout's `proto` tests did not compile
  under another job's unfinished `proto/limits_test.go`.
- `go test ./internal/teamchat/...` passed after R28. After R24 the only failures were that
  other job's uncommitted digest tests (`member/engine/digest_test.go`) and its `proto` build
  failure. At U6's commit the whole teamchat suite (81 packages) passed in the worktree.
- `go vet` with the project-rules driver and golangci-lint are clean on every changed package.
- The pre-commit hook passed on each commit's index. `qa-changed.bash` was not run (Go slot per
  job; CI's diff QA judges the branch).

## Found, not fixed

- A 13.3 (`DESIGN-v2-A-protocol.md`) says the coordinator's MEMBERSHIP line carries a second
  sentence on human posts made in questions while the coordinator changed; no code renders it.
  Left for Plan 00209 (REGISTER R8).
- Another job edits Go in this checkout (digest work in `engine`, `cli`, `kit`, `proto`); the
  coordinator was told.
- The R27 journal entry says 36 templates; the count is 35 (REGISTER is right; the journal is
  append-only).

## Deploy

`CLAUDE/Plan/meta-deploy.list` notes each under the queued `play-claude-yolo.yml` run, which
rebuilds the image. All five need a live check, named in each REGISTER entry.

## Not reached

R8's U5 (the procedure in `whoami --json`), then R43 onward.
