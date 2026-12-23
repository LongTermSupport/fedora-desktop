# Handoff: Plan 00270 Phase 3, landing the teamchat import (from the phase3c seat)

Read [261207-phase3c-teamchat.md](261207-phase3c-teamchat.md) first. This seat stopped at its
context budget, with CI running.

## State

- **Teamchat clone**: `<worktree>/untracked/split/lts-agentic-teamchat`, branch `ci/import` at
  `fae2636`, pushed. Push by the ssh URL (`git@github.com:LongTermSupport/lts-agentic-teamchat.git`);
  the clone's https origin has no credentials. It already merges main at `2e51a74` (release
  signers). On top of the commits the report lists: `d981f4e` (the rules refuse the nested qa
  module; CI's analyzers had flagged qa/rules itself once qa was a go-qa module) and `fae2636`
  (the scope detector refuses a qa/ row, the blocking item of the second review). Locally: qa
  tests, golangci over qa, the driver over the root, all clean; the root's race suite was green
  at `444f973`.
- **CI**: the run on `fae2636` was in progress. Wait for it with
  `bash <worktree>/untracked/scratch/261207-p3c-waitci.bash fae263678fd3292a6f5657aaab8dcc20fd24c00d`
  (it polls once a minute, in the background).
- **Reviews**: two independent reviews. The first approved; the second's one blocking item is
  fixed in `fae2636`. Its other findings were not blocking.
- **fedora-desktop**: branch `agent-a59410262eb69e944-f961d57d` (remote `plan270-phase3`),
  pushed, clean. It holds `60b90ec5f` (the 45 freeze rows, PLAN.md, journal) and the report, on
  F44 `9dd09a206`.

## Steps left

1. When CI on `ci/import` is green on both architectures: `git fetch origin` in the clone. If
   main moved past `2e51a74`, merge it in (signed, `--no-ff`), push, and wait for CI again. Then
   fast-forward main: `git push git@github.com:LongTermSupport/lts-agentic-teamchat.git ci/import:refs/heads/main`.
   If CI is red, read `gh run view <id> --log-failed` and fix it by Defence Before Fix.
2. In fedora-desktop: merge `origin/F44` into the branch, update the report's tables (the final
   commits and the main sha), commit, and push. Push to a fresh `ci/<topic>` branch: the F44 tip
   first, then the branch commit. Send the coordinator the sha once CI is green. Never push to F44.
3. Do not tag `v0.1.0`. The coordinator hands the tag to the teamchat repository's seat. It waits
   on lts-agentic-teamchat pull request 82 and on `--version` printing the tag.
