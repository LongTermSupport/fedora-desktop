# Issue #478: the bash launcher never asks itself

The commit that adds this report.

## The defect

Run by its source path, `$SCRIPT_DIR/claude-yolo` is the bash launcher itself, not the Go front.

- The bash refused 12 of the flags the front answers, but not `--checkout-files`,
  `--checkout-file` or `--env-local-copy`.
- In a git repository root, `check_ccy_gitignore_safety` (`lib/common.bash`) asks
  `"$SCRIPT_DIR/claude-yolo" --checkout-files "$PWD" gitignore`.
- That child ran the same launch and asked again. The result is a fork chain with no bound,
  the likely mechanism of the 1 Dec container OOM.
- What started the launcher that way on 1 Dec is still unknown. See `untracked/scratch/oom-burst-cause.md`.

## Class and detector (Defence Before Fix)

**Class:** a program asks a sibling, by a path that can be itself, with a flag it does not
refuse.

**Detector:** `src-go/internal/ccylaunch/selfcall_test.go`:

- `TestTheBashRefusesEveryFlagTheFrontAnswers`: the launcher's front refusal covers every key of
  `bashQuestions`, plus `--read-launch-config`, `--build-lock` and `--stop`.
- `TestEveryFrontCallUsesARefusedFlag`: every `"$SCRIPT_DIR/claude-yolo" --<flag>` in the
  launcher and `lib/*.bash` uses a refused flag.
- `TestTheBashRefusesToBeItsOwnFront`: the belt exists, and it comes before the first question
  to the front and before `check_ccy_gitignore_safety`.

## Red (before the fix)

`go test -race -run 'TestTheBash|TestEveryFrontCall' ./internal/ccylaunch/` failed all three tests:

- three flags are not refused;
- 18 calls to the front use them (10 in the launcher, 4 in `common.bash`, 3 in
  `dockerfile-custom.bash`, 1 in `session-lifecycle.bash`);
- there is no belt.

The bash cases were not run red: that would start the fork chain on purpose.

## Fix

The changes are in `files/var/local/claude-yolo/claude-yolo`:

- The front refusal adds `--checkout-file`, `--checkout-files` and `--env-local-copy`.
- After `check_git_repo`, the launcher refuses when `[ "$SCRIPT_DIR/claude-yolo" -ef "${BASH_SOURCE[0]}" ]`.
  - It says to run ccy through the Go front or the installed layout.
  - `-ef` is a bash builtin, so the launcher test harness sees no new program.
  - The guard sits after the git-root check, so the info-flags cases outside a repository keep
    their repository-root error.
- The version is bumped to 3.124.167 (container 2.84.140, unchanged), with an entry in `docs/ccy-changelog.md`.

## Green

All runs used `ulimit -u 4000` and `timeout 900`.

- `go vet` with the project-rules driver on `./internal/ccylaunch/...`: clean. The first try found a
  `project_walk_open` defect in the new test (an entry the glob found, opened without a
  regular-file check); the test now checks that each entry is a regular file before it opens it.
- `go test -race -count=1 ./internal/ccylaunch/...`: `ccylaunch`, `difftest` (471 s) and
  `difftest/pinclock` pass.
- `scripts/test-ccy-info-flags.bash`: 100 passed, 0 failed. Its new cases run the launcher by
  its source path from a scratch repository root, under `timeout -k 5 20` and a process ceiling.
  - Each of the three flags exits 1 at once, saying the front answers it.
  - A bare launch exits 1 at once, with the belt's message.
  - Nothing is written into the repository.

## Found on the way

- `/proc` in this container shows far fewer of the user's processes than the kernel charges
  against `ulimit -u`: 14 against about 564. A ceiling of "`/proc` count + N" can sit below what
  is already running, and every fork then fails (exit 125 from `timeout`). The suite now finds
  the charged count by trying ceilings with `timeout`, which fails at once, where bash's own fork
  retries with back-off.

- This commit was built from HEAD's copies. The shared working copy still holds another seat's
  uncommitted changes to the launcher and changelog, which:

  - predate the 3.124.165 and 3.124.166 commits;
  - replaced HEAD's 3.124.164 changelog entry instead of adding one.

  Whoever commits that work needs to rebase it onto these versions and bump past 3.124.167.
