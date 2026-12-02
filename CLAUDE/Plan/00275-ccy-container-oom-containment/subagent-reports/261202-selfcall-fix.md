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

  Whoever commits that work needs to rebase it onto these versions and bump past 3.124.168.

## Review fixes (ccy 3.124.168)

An independent review of fb468fb31 found six points; all are fixed in the commit after it.

1. **The detector read one spelling only.** `scanFront` now reads every mention of the front's
   path, `$SCRIPT_DIR` or `${SCRIPT_DIR}`, across line continuations, in one of five forms:

   - a call with a literal flag;
   - a comment;
   - a `print_error` message;
   - the self-guard;
   - the `realpath` comparison in `lib/launcher-path.bash`.

   Any other mention fails the test as an unread form: a call through a variable, a flag that
   is not a literal, an unquoted call. The test logs how many calls and forms it read.

2. **The front's flags were partly typed by hand.** They are now read from `front.go`'s
   `ownFlag`: its flag constants, parsed with `go/parser`, plus the keys of `bashQuestions`.
   The refusal is read from every block that says "is answered by the Go front", so the
   `--token-usage` block counts. `TestAFlagTheFrontAddsGoesRed` and
   `TestDeletingTheTokenUsageRefusalGoesRed` prove each change is caught.

3. **`scripts/test-ccy-token-handoff.bash`'s "no fixed name" check** had been red since
   c11a12007 (ccy 3.124.130). It counted 11 at b8d772e93 and 12 at fb468fb31. Its hand list
   named three of the front's questions and missed `--checkout-file`. It now counts every use
   of the fixed name that is neither a flag call nor the self-guard (0), and holds the
   self-guard twice. The same check also counted the Dockerfile calls with the
   `".claude/ccy"` argument c11a12007 dropped (0 since then, want 2). It now counts them as
   they are, `"$CCY_LAUNCHER_PATH" "ccy"`. The whole suite: 140 passed.

4. **Plan 00275** has Task 0.1 for #478.

5. **`test-ccy-info-flags.bash`:** a failed `cd` or `ulimit` in a bounded run exits 97 and is
   reported as a setup failure. Each run starts with an empty stderr file.

6. **The refusal's advice:** run by its source path, the refusal of a front flag now says how to
   run ccy, not "without CCY_LEGACY". The suite checks that.

Red: the five new and changed tests failed against the old detector's behaviour (one spelling,
a hand list). The full output is in the commit message.

## Review 2 fixes (test only, no ccy bump)

The second review is `261202-review-2.md`.

- **The belt test checked the wrong line.** It found the guard's test text, which since
  3.124.168 also appears inside the flag refusal. `beltProblem` now anchors on the guard as
  its own top-level line, `if [ "$SCRIPT_DIR/claude-yolo" -ef "${BASH_SOURCE[0]}" ]; then`.
  `TestABeltMovedPastTheFirstQuestionGoesRed` moves that block after
  `check_ccy_gitignore_safety` in a copy of the launcher and must see it refused.

- **The scanner judged a whole line, not the mention.** `shellQuoting` reads the text before a
  mention as the shell would:

  - a comment begins only at a `#` outside quotes, at the start of the line or after a blank;
  - a message is a mention inside a still-open double-quoted string that `print_error` opened.

  Two fixtures prove each case is now unread: a mention after a quoted `" # "`, and one after
  a closed `print_error` message.

Red: the three new checks failed against the old code (the guard moved past the first question
passed; both fixtures were read as a comment and a message). Green: the selfcall tests and the
belt test pass (44 calls, 5 forms, 27 files); `go vet` with the project rules is clean.
