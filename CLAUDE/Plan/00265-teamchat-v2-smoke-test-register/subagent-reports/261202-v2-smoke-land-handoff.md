# Handoff: landing v2-smoke onto F44 (merge commit)

Worktree: `/workspace/untracked/wtsmoke` (detached HEAD, started at origin/F44 370846803).
The merge of origin/v2-smoke (6cc445ada) is committed there as "Merge v2-smoke onto F44: Plans
00265 and 00266" (see `git -C /workspace/untracked/wtsmoke log -1`). Its message lists every
resolution decision. ccy 3.124.320, container 2.84.320 (launcher, REQUIRED_CONTAINER_VERSION,
Dockerfile label, changelog entry on top).

## Done

- 84 conflicted files resolved. Method: where one side's blob was an earlier state of the other
  side's file, the later one taken; plan docs, QA.md, changelog, meta-deploy.list re-merged from
  the newest blob both lines held; the rest by hand (lightning seed, launcher front refusal,
  ccc, selfcall_test, test-ccy-info-flags, restore.go, send_test, allowlist minima, README).
- Plans 00277 and 00281: v2 held stale active copies of plans F44 completed; dropped, 00277's
  `subagent-reports/261202-fact-check.md` moved into `Completed/00277-.../subagent-reports/`.
- `go vet ./...` passes in `src-go` and `src-go/qa` after compile fixes (a duplicate
  `questionsNotes` in teamchat cli, seatrecord.go's fsx import, registry test calls).

## Left

1. Push: `git -C /workspace/untracked/wtsmoke push origin HEAD:refs/heads/ci/v2-smoke-land` (if
   the gate refuses ci-branch-not-at-line-tip, push origin/F44's sha to the branch first).
2. Run in the background, own logs: `go -C src-go test ./...`, `scripts/test-ccy-teams-command.bash`,
   `scripts/test-ccy-env-local-dist.bash`, plus `scripts/test-ccy-info-flags.bash`,
   `scripts/test-ccy-token-handoff.bash`, `scripts/test-ccy-teams.bash` (their conflicts were
   joined by hand), and `scripts/qa-bash-limits.bash` (the launcher's record took the smaller
   numbers, 2680/12/2621; the merged launcher may measure above it: then shrink it, never raise).
3. Lightning: `newSettings` now writes `[composer] enterInsertsNewline=true` and
   `[shell] spacesRailVisible=false`; lightning/look tests may need their expectations aligned.
4. The kit skill text gained both F44's wind-down paragraph and v2's delivery paragraph; the
   kit text test may hold a size limit.
5. golangci-lint on changed packages; project analyzers via the qa driver (task brief).
6. Watch CI (once a minute at most), fix red, merge origin/F44 again if it moves.
7. Journal entries in 00265 and 00266 via `./CLAUDE/Plan/mkplan.bash --journal <plan> action <file>`.
