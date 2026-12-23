# Correctness review: f08302e80..54afbc144 (Plan 00269 Task 4.1, Plan 00267 residual 2, Plan 00271 Task 4.1)

Read-only review. Ran: `go test` on `qa/seattext`, `qa/rules`, `internal/teams/seatadd`,
`internal/teams/hot`, `internal/teams -run TestChooseTeams`, and the new teamsync test (all
green); `scripts/qa-seat-text.bash` (clean, 11 allowed lines); the project vet driver with
`-project_seat_number_text` over `internal/teams/hot` and `internal/teams/seatadd` (clean).

## Findings

### 1. (important) `notPlaced` tells a `--host` seat's owner to run the add without `--host`, which issues a new seat instead of recovering the lost one

`src-go/internal/teams/seatadd/seatadd.go:175-177` (now reached from line 302, the new-seat path):

```
"... Run ccy-teams seats add %s again; it offers to recover that seat"
```

The lost-seat lookup is by prefix (`seatadd.go:268` `a.prefix(ctx, r.Checkout, r.Host)`, then
`a.lost(..., pre)`), and the prefix type is `host` only when `r.Host` (`seatadd.go:433-436`).
Scenario: `ccy-teams seats add alpha --host` (or a launch with `--type=host`, `seatadd.go:355`)
issues `proj.1+local.host`; placement fails; the message says "Run ccy-teams seats add alpha
again". Run as told, the add lists `proj+local.podman`, finds no lost seat, and issues a new podman
seat; the host seat stays enrolled and orphaned, and the promise "it offers to recover that seat"
is false. The `failed()` and `lost.go:197` callers had the same wording before this range; this
commit routes the common new-issue failure through it as well, and
`TestAddReportsAFailedPlacement` pins the flagless text. Fix: name `--host` when `r.Host` (pass
the request, or the flag words, into `notPlaced`), and test both kinds.

Lesser part of the same message: headless (no terminal) the next add does not "offer" anything;
it refuses 78 (S33, `lost.go` `LostHeadless`). The sentence is true only at a terminal.

### 2. (nit) The builder test's comment claims "each post is pending once"; the test checks only "pending at all"

`src-go/internal/teamchat/member/teamsync/builder_test.go:329-333` uses `slices.IndexFunc(...) < 0`
(present), not a count. The fake's `Persist` also de-duplicates (`world_test.go` `ContainsFunc`
before append), so a builder that re-sent the five written items would not show a duplicate
pending entry. The flood-count assertion still catches the two single regressions (no
`commitWritten`: 5 not 10, confirmed by the journal's mutant; written part judged again with the
slots kept: 15), but a builder that both forgot the slots and re-judged the whole page from
scratch would produce 10 and pass. Either assert each id appears exactly once in the batches'
items across the run (or that the retried batch excludes the five written ids), or drop "once"
from the comment.

### 3. (nit) `--handle` shape under-matches a quoted handle

`src-go/qa/seattext/shapes.go:64-65`: `--handle[ =]+(?:<[^>]*>|Value)` needs the value right after
the spaces. `"... --handle '" + h + "'"` or `--handle \"%s\"` (template `--handle '\x00'`) is not
flagged. No live instance in the trees; a quote-tolerant `['"]?` before the value closes it.

### 4. (nit) Journal count disagrees with itself and the plan

`CLAUDE/Plan/00269-.../JOURNAL/2026-12-03/045349Z-action-98c6b5.md` says the sweep found "four Go
findings and one doc finding" but lists three items (seatadd, `parkCommand` + `v2ParkNoAdmin`,
the doc); PLAN.md says "found three more". (Journal is append-only; correct in a new entry if it
matters.)

## Areas checked, no finding

- `hot/teamchat.go` `v2ParkNoAdmin` + `parkCommand(r.team, "<handle>")`: produces the same text
  as the old `%s` format; no dangling verb. The allowance `{internal/teams/hot, parkCommand}` is
  matched by `allowedIn` (fn name + `ownedBy` pkg path), scoped to that one 1-line function;
  the call sites are not flagged because a call's result is opaque, which is the intent recorded
  in decision 4.1-a. Allowance is as narrow as the mechanism allows.
- `allowed.tsv` new row: matches the one doc line (`docs/agent-bus-lxc-members.md:555`); the gate
  is clean, so the row is not stale.
- Regex over-match: no live Go string or doc line in scope beyond the four handled; the negative
  row "the --handle flag takes a member's handle" holds the plain mention.
- Fixture `badseattext` `replace`/`park` and shapes_test rows: exercise filled, placeholder and
  `=` forms; rules test green.
- `seatadd.go`: `shellword` import removed with its only use; S28 test asserts both the words and
  the absence of `--handle`/handle.
- `TestChooseTeamsRecoversALostSeatThroughTheRealAdder`: drives the real wired adder through
  `App.Run`; asserts no Issue, one Reissue of `proj.3+local.podman`, placement, stdout `3@lts-v2`,
  row words, heading, and no handle in the header. Matches its comment.
- `GoProjectRules.md` catalogue/prose and analyzer Doc: consistent with code ("two rows").
- Plan 00271 Task 4.1 / Plan 00267 text: no code claims to check beyond the test above.

Observation, outside the decided scope (not a finding): `internal/teamchat/admin/rotate.go:32-34, 177-182` (teamchat-admin `team rotate-ca` help and stderr, read by the owner) give
`--handle <handle>` pipes; the rule's trees exclude teamchat, so the sweep did not see them.
