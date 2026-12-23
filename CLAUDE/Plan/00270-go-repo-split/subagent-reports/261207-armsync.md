# F44-arm: retired, its last own work ported to F44, and F44 tested on aarch64 on every push

> **Superseded in part by [261208-armport.md](261208-armport.md).** The pins listed below as
> "still on F44-arm alone, NOT ported" (yq, shellcheck, golangci-lint) are ported there, after a
> file-by-file comparison of all 153 files. No archive ref is needed: F44-arm is recorded as
> merged (history only) by that branch's last commit, so every F44-arm commit stays reachable
> from F44 once it lands and F44-arm can be deleted.

The brief was to bring the protected line F44-arm (untouched since 589acbba6, 2 Nov; F44 3818
commits ahead, F44-arm 28 commits F44 lacked) up to F44 and get CI green on it. Mid-task the
owner asked whether the line was still relevant, and decided (Q73): unprotect it, remove it if
dead, and make sure arm testing runs where the work lands. The F44-into-F44-arm merge was
abandoned for that decision; this branch (`arm/retire-f44-arm`, from F44) does the rest.

## What the merge attempt found

`git merge --no-ff origin/F44` on `origin/F44-arm` gave 84 conflicted paths, many of them
add/add: the same files created on both lines. F44 already carried the arm work, re-ported by
PR #189 ("arm64 onto F44", merged 9 Nov as cfbcf19db) and reconciled there (39 conflicts, its
own report under Plan 00243). Taking F44's side of every conflict and diffing the result
against F44 left exactly what was on F44-arm alone:

| F44-arm only                                                                                                       | Outcome                                                                                                                                                                                                                                      |
| ------------------------------------------------------------------------------------------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `TestEveryQAScriptIsExecutable` (`src-go/qa/all`) and +x on 18 `test-*.bash`                                       | **Ported** (from a38e49656). Red on F44 on a 19th file the re-port never saw, `scripts/test-ccy-launch-args-capture.bash`, made executable too; green.                                                                                       |
| hifi-rs pinned to 0.3.8 with a sha256 per architecture, and its version-pins row                                   | **Ported** into F44's `play-qobuz.yml` (F44 had `latest`, no checksum). 0.3.8 is still the latest release; both digests re-computed from the downloads and match. The download is verified before it is unpacked; the asserts name the arch. |
| the `archpin` ratchet package, `scripts/arch-pin.allowlist`, `semgrepreport/exclude.go`, the old gate row and docs | **Left behind on purpose**: F44 rebuilt the gate on the `ghscopes` engine with every finding fixed, so no ratchet or allowlist exists to keep.                                                                                               |
| Plan 00243 `SWEEP.md` and three subagent reports                                                                   | **Left behind on purpose**: history of the work F44 already has; the commits stay reachable from F44-arm until it is deleted, and from its archive ref if one is kept.                                                                       |

Nothing aarch64-specific was on F44-arm alone.

**Correction (qa-reviewer).** The diff above only finds what F44-arm added in files that did
not conflict. Taking F44's side of a conflicted file also dropped F44-arm's additions inside
it. Plan 00243 PLAN.md (Task 2.3) lists the pins that "stay on F44-arm": yq 4.54.1, hifi-rs
0.3.8, and pinned shellcheck and golangci-lint digests. Only hifi-rs is ported here. **Still
on F44-arm alone, NOT ported:**

- yq 4.54.1 with a sha256 per architecture in `files/var/local/claude-yolo/Dockerfile`
  (F44-arm lines 150-163, commit 17f1d578d). F44 downloads `releases/latest` with no checksum.
  Porting it needs a CCY version bump.
- the shellcheck and golangci-lint checksum pins in the ccy image Dockerfiles (dc813761a,
  22192555e); whether F44 has an equivalent was not checked.
- the other conflicted files (`.claude/ccy/Dockerfile`, `claude-yolo`, `.qa-versions`, the
  plays, the update-versions skill) were not checked one by one for F44-arm-only additions.

These are a follow-up: compare each of the 84 conflicted paths' F44-arm side
(`git diff 589acbba6^1 589acbba6`-style, per file against the merge base) with F44.
F44-arm must not be deleted until that audit is done, or its commits must first be kept under
`refs/archive/F44-arm`.

## Why F44-arm was left behind

It was superseded and never retired, and nothing could notice:

- **Superseded, not retired.** PR #189 re-ported the arm work onto F44 on 9 Nov. F44-arm was
  left as a protected line with no work going to it and no step that moved it.
- **The arm lane stopped seeing F44.** `arm64-install.yml` ran on pull requests into F44 and on
  pushes to F44-arm (3a1cba55e, "the aarch64 lane on F44 pull requests"). F44 is landed by
  direct push: 659 first-parent commits since 9 Nov, 4 of them PR merges. The lane's run list
  since then: 10 runs, every one a pull request, none for a push to F44. So F44 itself went
  untested on aarch64 for a month, while the primary use case is an aarch64 home server.
- **No owner, no detector.** F44-arm was in the `exempt` list of `scripts/branch-policy.toml`,
  so branch hygiene never judged it, and no check compared a protected line with F44.
- The local branch `arm/sync-f44` the coordinator saw at 589acbba6 was this task's own, created
  at 23:22Z today, not a sync started in November.

## Changes (branch `arm/retire-f44-arm`)

- `.github/workflows/arm64-install.yml`: push trigger is F44, not F44-arm; its paths filter is
  qa.yml's own (adds `CHANGELOG.md` and `src-go/vendor/**`); a newer push no longer cancels a
  run on the default branch (as qa.yml); header rewritten.
- **Defence Before Fix**, class "a code change reaches F44 untested on aarch64":
  `src-go/qa/toolchain/arm64trigger_test.go`, `TestTheArm64LaneRunsOnEveryPushToTheDefaultBranch`.
  It fails when the lane has no push trigger on F44, a paths filter other than qa.yml's, a
  cancel-in-progress that does not spare the default branch, or no arm runner. Red on F44's
  workflow (three findings: trigger, paths, cancel), green after;
  `TestTheArm64LaneCheckFailsOnTheOldTrigger` keeps the red case as a fixture. It runs in the
  Go gate, so every QA run holds it.
- F44-arm unprotected: removed from `scripts/branch-policy.toml` `exempt`, the
  `.claude/hooks-daemon.yaml` branch exemption (`F[0-9][0-9]-arm`) and comment, qa.yml's
  comments, the docs (CLAUDE.md, QA.md, AgentNotes, Coordinator, Worktree, git-hooks README)
  and the Go code and tests (ciscope, pushgate, branchdelete, plandrift, qa-ci-scope,
  toolchain; fixture lines renamed to F45 or F43; pushgate's real-policy test now asserts
  F44-arm is not protected). The plan drift handler's Python test fixture names F43.
- QA.md, Branch hygiene: one paragraph saying F44 is the aarch64 line too, the aarch64 home
  server is the primary use case, the lane runs on every F44 push, and why F44-arm was retired.

## How a landing on F44 reaches aarch64 every time

There is no second line to sync: F44 is the arm line. Every push to F44 runs the aarch64
unattended install, and the toolchain test fails QA if that trigger is ever dropped, filtered
narrower than QA, or made cancellable on F44. A red arm run on F44 is fixed forward like a red
QA run.

## Review verdict and what is left

The qa-reviewer's verdict on the first commit was BLOCK, for two reasons. The first is the
pins still on F44-arm, above. The second is the ordering, below. Fixed since: the claim that
"every F44 push" runs the lane is reworded. GitHub keeps only the newest waiting run per
concurrency group, so a burst of pushes is tested at its newest commit. Not fixed: Plans 00243
and 00270 and the README row for 00243 still describe F44-arm as a live line; a nit in
`arm64trigger_test.go` (the red case counts findings, it does not name them).

## Order for the coordinator

Delete `F44-arm` (and drop its GitHub branch protection) when this lands on F44, not long
after: once the daemon config without the `-arm` exemption is live, an F44-arm still on origin
counts as a dormant work branch, and the branch guards (`R-BRANCH-DORMANT`) can then refuse new
branches for every agent. The reviewer ran `qa-branch-hygiene.bash` on this tree:
`DORMANT-FAIL: F44-arm: no commit for 35 days`. `branch-delete-list` refuses an F-plus-digit
name and agents cannot delete an unmerged remote branch, so only the owner can delete it:
archive it first (`refs/archive/F44-arm`), and finish the pin audit above. `arm/sync-f44` holds nothing; it is yours to delete.

## Tooling faults met

- The private-names pre-commit scan refused the F44-into-F44-arm merge on a term in a file
  already on F44 (a Plan 00265 journal entry); with the owner (Q74).
- Edit-time Ansible lint fails every play edit in a worktree (no vault password file): already
  filed, https://github.com/LongTermSupport/fedora-desktop/issues/332 and
  https://github.com/LongTermSupport/fedora-desktop/issues/215.
- The docs-QA drift advisory judges a worktree's `CLAUDE.md` as a second module doc of the main
  checkout: filed, https://github.com/LongTermSupport/fedora-desktop/issues/578.
