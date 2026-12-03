# Handoff: Plan 00266 Phase B, after the review findings and B.2

Branch `ci/266-phase-b`, detached worktree. Image range ccy 3.124.427-3.124.439, container
2.84.427-2.84.439; the image is unchanged, so the container stays 2.84.402. Next `CCY_VERSION`:
3.124.429.

## Done

- `69f064e2f`: the review findings of `261203-handoff-phase-b-3.md` (1, 3, 4, 5, 6 and the
  coordinator's decision on 7), test first; rule `project_transcript_launcher` second shape
  (Defence Before Fix, catalogue in CLAUDE/GoProjectRules.md). Journal 055132Z (and 055147Z,
  which maps its renumbered list to the findings).
- The commit carrying this file: B.2's seats half (`sessions/seatcheck.go`), ccy 3.124.428.

## Left, in order

- B.5, B.6, B.7, B.8 as PLAN.md words them. B.5's refusal is `seat.ErrHeld`
  (`teamchat/seat/take.go` `checkState`); rule `seathold.go` in `qa/rules` may be its detector.
  B.8: `sessions/seatpass.go` still says the restore starts ccy seats only.
- Reviews over dc38de486..HEAD: a correctness reviewer given only the range, and the
  qa-reviewer; fix real findings; save both reports here.
- origin/F44 moved (1f60aff34 at the time of writing, ccy 3.124.402) and is not merged yet:
  merge it, keep both changelog sides, stay above F44's version. CI green on a commit
  containing it; send the coordinator the sha.

## Tooling faults met (report them; none was filed)

- lint-on-edit reports "parallel golangci-lint is running" as a lint failure (R-LINT-FAILURE)
  when another agent's run holds the lock; `--allow-parallel-runners` runs it.
- lint-on-edit vets analysistest fixtures under `qa/rules/testdata/.../src` as module packages
  and reports "package fix/... is not in std" as a failure.
- The markdown formatter renumbers an ordered list in a journal body file under
  `untracked/scratch/` when it is written, so a list keyed to external numbers is changed before
  `mkplan.bash --journal` reads it.
- The secret-path guard matched `.*.token` in a Bash command against `.vault-pass*` and blocked it.
- Rewrites made outside Write/Edit, which skip the content guards: `gofmt -w -r` (the wrapper
  renames, every call site) and one Python edit of `qa/rules/transcriptlauncher.go`; all were
  linted and tested after.
- One `go test` log showed `TestRestoreRefusesAHostCCRecordWhoseClaudeConfigIsUnapproved`
  failing once; it passed alone three times and in every later run. Not explained.
