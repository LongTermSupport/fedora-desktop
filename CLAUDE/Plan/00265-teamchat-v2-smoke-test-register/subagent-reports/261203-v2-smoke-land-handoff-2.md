# Handoff 2: landing v2-smoke onto F44

Worktree `/workspace/untracked/wtsmoke`, detached, pushed to `ci/v2-smoke-land` at 59b845a62.
Chain: d273873a1 (merge) -> b50dcd38c (review fixes, ccy 3.124.321 / container 2.84.321) ->
376769c06 (merge of origin/F44 c49d624c0, clean) -> 59b845a62 (suite diagnostic).

## Done

- qa-reviewer on the merge: no change from either line lost; report with an addendum at
  `subagent-reports/261202-v2-smoke-land-qa-review.md`. Journal entries in 00265 and 00266.
- Fixed and verified locally: sessions supervise test, both kit skills under their caps (the
  coordinator skill's duplicated digest section; new `TestNoSkillHeadingAppearsTwice`), bash-limits
  record, goroutine rule in v2's `trusted_real_test.go`, `hooks_path.py` hook-path rule,
  token-handoff doubled `SELF_GUARD`, env-local-dist stale wording, gitx honouring
  `GIT_CEILING_DIRECTORIES` (the teams-command cause), gitx walk passing over vanished entries.
- Local: `go test ./...` green; test-ccy-teams-command 397/0; env-local-dist 42/0;
  token-handoff 140/0; info-flags 115/0; test-ccy-teams green; qa-bash-limits OK; analyzers driver
  clean after the goroutine fix; golangci-lint on changed packages 0 issues; hook handler tests green.

## Left

1. CI on 376769c06 (run 46999938927): the rest job failed only on
   `scripts/test-run-bash-single-play.bash`, the checkout-gate section ("level with its upstream:
   the play runs" got 0; the refusals name no cause). It also failed on the first merge run, so the
   merge brought it; it passes locally (git 2.47). 59b845a62 makes the suite print the run's words
   when that case fails: read the CI log of 59b845a62's rest job, find the gate's message, fix the
   cause (suspect: v2's hardened gitx/checkout-gate against the runner's git), and push.
2. The go job of run 46999938927 was still in progress at handoff; check it on 59b845a62's run.
3. If origin/F44 moves again, merge it in (`git merge --no-ff origin/F44`).
