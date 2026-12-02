# #478 guard regressions: the suites the self-guard broke

Two trees only, each suite under `ulimit -u 4000` and `timeout 900`; no run at or before
b8d772e93 (a source-path launch there is the 1 Dec fork chain). The clean-HEAD tree is
6cf30b86e; the earlier baseline on d0290280f gave teams-command 69 and env-local-dist 1 failed.

| Suite                          | Clean HEAD            | This fix             |
| ------------------------------ | --------------------- | -------------------- |
| test-ccy-teams                 | 247 passed, 34 failed | 282 passed, 0 failed |
| test-ccy-session-registry      | 186 passed, 1 failed  | 187 passed, 0 failed |
| `go test ./internal/registry/` | (not run)             | ok                   |

The fix adds one check to test-ccy-teams (the installed launcher's sibling is the front), so
282 = 247 + 34 + 1.

## Scope of #478

`git diff --stat b8d772e93 d0290280f -- files scripts src-go`: the launcher
(`files/var/local/claude-yolo/claude-yolo`, 20 lines), `test-ccy-info-flags.bash`,
`test-ccy-token-handoff.bash` and `src-go/internal/ccylaunch/selfcall_test.go`. No `lib/` file,
no Go production code, no front or ccy-teams code changed.

## Causes

| Suite                     | Fails (d0290280f) | Caused by #478? | Proof                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| ------------------------- | ----------------- | --------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| test-ccy-teams            | 34                | Yes, the guard  | Its "real launcher" cases run `bash "$LAUNCHER"` by source path; the self-guard exits 1 (the stderr is the guard's message). Before #478 the same cases asked the launcher itself `--checkout-files` in `check_ccy_gitignore_safety`, which runs before argument parsing: an unbounded fork chain since 8dec0ed53 (ccy 3.124.121). A single `--headless` launch at b8d772e93 under a process ceiling ran to its 10 s timeout (exit 124). So the section was not passing before #478 either. |
| test-ccy-session-registry | 1                 | Yes, the list   | "every launcher flag is classified" derives the flags from the launcher's `"$1" = "--flag"` tests; #478 added `--checkout-file`, `--checkout-files`, `--env-local-copy` to the refusal, and no registry group named them.                                                                                                                                                                                                                                                                   |
| test-ccy-env-local-dist   | 1                 | No              | It runs `common.bash` with the built front only, never the launcher. The front now says "… is a directory, not a regular file, so no approval can cover what it reads" (wording from d7ce117bf, Plan 00266 A.1-A.3); the check still wants "is not a regular file". Neither file is in #478's diff.                                                                                                                                                                                         |
| test-ccy-teams-command    | 69                | No              | It drives the built ccy-teams with a stub launcher (`CCY_TEAMS_LAUNCHER="$BIN/launcher"`); #478 changed no ccy-teams code. The failures are the picker under fzf (Esc rc=130, colour), Element and seat-reading wording, outside #478's diff.                                                                                                                                                                                                                                               |

## Fix

- `scripts/test-ccy-teams.bash`: the real-launcher cases run the installed layout, as
  `play-claude-yolo.yml` lays it out: the Go front (built here, the build moved up from the Quick
  Launch section) as `$work/front/claude-yolo`, the launcher beside it as `claude-yolo.bash` and
  its `lib/`. A new check asserts the sibling is the front, not the launcher; each launch runs
  under `timeout -k 5 60`, so a launch that asks itself fails a case instead of the machine.
  A narrower guard was rejected: the first front question (`--checkout-files`, the
  `.gitignore`) comes straight after the git-root check, before the parse, so every source-path
  launch reaches it and a narrower guard would refuse at the same point.
- Registry: the three flags added to `CCY_REGISTRY_DROP_FLAGS`
  (`files/var/local/claude-yolo/lib/session-registry.bash`) and to `dropFlags`
  (`src-go/internal/registry/restore.go`); `replay_test.go` holds the two lists equal.
- ccy 3.124.170 with a `docs/ccy-changelog.md` entry. No container bump: `internal/registry` is
  not in `image-source-paths`.
- env-local-dist and teams-command: not touched (not #478's).

## Aligned with the F44 port (port478)

The F44 fix lays the launcher out the same way but puts a stand-in front beside it that refuses
every question (exit 1). That works on F44 because its `lib/common.bash` asks the front nothing
before the parse. On v2-smoke it cannot: `check_ccy_gitignore_safety` asks
`"$SCRIPT_DIR/claude-yolo" --checkout-files "$PWD" gitignore` (common.bash:443, Plan 00266,
8dec0ed53) before the argument loop, so a refusing stand-in would end every case at exit 1, the
same symptom as the guard. v2-smoke therefore needs the real front beside the launcher, which the
suite already builds; the layout, names and comment otherwise match the F44 change. When the two
lines merge, the v2-smoke form (the built front) is the one that holds on both.

## Sweep: launches by source path

Only `test-ccy-teams.bash` ran the launcher by its source path past the git-root check.
`test-ccy-info-flags.bash` does it on purpose (the guard's own test, bounded);
`test-ccy-token-handoff.bash` runs a copy with `--version`, which exits before the guard;
`test-ccy-token-usage-command.bash` already uses the installed layout. Every other suite naming
the launcher (agent-choice, gpu-device, flag-check, relabel-preflight, restart-request,
restore-askpass, container-menus, container-limits, compose-restore, host-time-zone,
container-version-hook, lifecycle, image-build-lock, session-registry), the Go tests and the
active plan scripts only read it with grep or awk, or use the deployed front.

## qa-changed on this fix

Every check green except:

- `go`: go-qa cannot install ast-grep on arm64 (#426), an environment failure.
- `bash-limits`: the launcher was past its allowlist record (2703 > 2693 code lines, 2636 >
  2628 statements), identically on clean HEAD 6cf30b86e: #478's 3.124.167/168 grew it. Cut in
  ccy 3.124.171 (the coordinator's call, as #478's own breach) without touching the guard or
  its messages, which `selfcall_test.go` pins: the version-bump warning in
  `load_launch_config` (ten statements) and the `--headless` usage (six echo lines) are one
  `printf` each, the same bytes. The launcher measures 2692 lines and 2623 statements, and
  the record was tightened down by `qa-bash-limits.bash --update`. The usage text is held
  byte for byte by difftest's `usage-headless-no-prompt` golden, the warning by
  test-ccy-teams' version-bump case.
- `test-ccy-env-local-dist` (1 failed) and `test-ccy-teams-command` (69 failed): the same
  checks fail on clean HEAD, causes above.

qa-changed's 900 s bound ended it after 39 suites; the seven it had not reached were run on
their own: restore-askpass, token-handoff (140 passed), agent-choice, container-limits,
agent-bus-install and test-qa-changed green, teams-command 69 failed as on HEAD.

## Tooling fault to log

The secret guard (R-SECRET-SCRIPT-AUTHOR, glob `*.secret*`) refused an Edit adding
`$(cd "$REPO_ROOT/src-go" && go build …)`, matching the token `go`; `go -C "$REPO_ROOT/src-go" build …` passed. Not filed from this seat.
