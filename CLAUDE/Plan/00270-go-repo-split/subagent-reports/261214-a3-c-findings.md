# Plan 00270, 14 Dec: the Go readers of the ccy trees (unit A3) and the ratchet (unit C)

Read-only findings of two units of the extraction split. Neither has a change to land now;
both name what the deletion commit (Task 4.3) must carry.

## Unit A3: the Go packages that read the ccy trees

| Package                                                                                                                                                              | Fate                                                                                                                            |
| -------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------- |
| ccylaunch, teams, sessions, registry, ccylimits, screen, restore, ccystart, ccproject, ccclaude, sessprobe, tmuxccy, containerimages, ccycheckout, `cmd/claude-yolo` | Frozen ccy units (`src-go/extracted-trees.tsv`): leave with the trees, no change                                                |
| `matrixclientguards/guards_test.go`                                                                                                                                  | The one staying package that reads the trees (`cc-teams-settings.json`, the agent-bus client): a v1 test, retired by Plan 00282 |
| wsitoken, chatclientinfo                                                                                                                                             | Name installed host paths (`/var/local/...`), not the repository's trees: stay as they are                                      |
| helpcheck                                                                                                                                                            | Holds `claude-yolo` only as a command name: stays                                                                               |
| watchlist, vmtest, promptgit, promptfetch, checkout-gate, release-plan                                                                                               | Do not read the trees; they import `internal/hostgit`                                                                           |

**`internal/hostgit`.** Moving it to the stays group now would make its five frozen ccy
importers (ccc, ccproject, ccylaunch, sessions, teams/host) cross the boundary, and they cannot
be edited. That would need five new rows in `repoBoundaryEdges`, whose rows are only ever
removed. Decision (fd.4, the lead): no rows are added; `internal/hostgit` stays in `groupCcy`
until the deletion commit, which moves it to `groupStays` in the same change that deletes its
frozen importers. Its staying importers are then checkout-gate, release-plan, promptfetch,
promptgit, vmtest and watchlist, and agentbus (stays-v1) remains allowed.

## Unit C: the ratchet

No row can be cut now. `repoBoundaryEdges` in `src-go/qa/rules/table.go` holds only the 37
`taskV1` rows (35 from `internal/teams*`, 2 from `internal/lightning`). Both sides of every row
are frozen trees (`git diff 3ef0a1afa..` over teams and lightning is empty), so all 37 leave
with the deletion commit, as Task 1.5 says. `go test ./rules/ -run RepoBoundary` passes.

INVENTORY.md's non-import edges: `playlock`, `matrixclients`, `compactfloor`, the
`play-agent-bus.yml` run, `declare` and `bus` reading `declare.py`, and the ccy tests that read
checkout paths are frozen and leave with the trees. The RootDir users (now `ccycheckout`) and
the teamchat internals (Task 1.3) are already cut. `installplay`, `hostcheckout` and `ccylimits`
have nothing to cut, by decision.

## What the deletion commit must carry, from these two units

- the frozen ccy units and the ccy trees;
- the 37 `taskV1` rows;
- `internal/hostgit` moved from `groupCcy` to `groupStays`.
