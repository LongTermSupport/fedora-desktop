# Housekeeping Pass

One invocation that runs everything a project's daemon can audit or tidy, in
an order that is safe to repeat (Plan 00330 Phase 3).

## Usage

```claude-code
/hooks-daemon housekeeping                        # report everything; only the formatters act
/hooks-daemon housekeeping --apply prune-venvs    # release one held step to act (repeatable)
/hooks-daemon housekeeping --list                 # the steps, in order, with their disposition
```

The subcommand forwards to `bin/hooks-daemon housekeeping`, which prints the
procedure. **Nothing runs in that process** — the procedure is followed by
Claude, one sub-agent per step, so that the coordinator's context holds
verdicts rather than every step's output.

## The steps, in order

The order is the contract: report-only steps first, so every audit sees the
tree and config the pass started with; mutating steps after; `optimise` last,
because it restarts the daemon.

| #   | Step                    | Command                                  | Disposition                         |
| --- | ----------------------- | ---------------------------------------- | ----------------------------------- |
| 1   | `plan-qa-sweep`         | `plan-qa --sweep`                        | report only                         |
| 2   | `docs-qa-sweep`         | `docs-qa --sweep`                        | report only                         |
| 3   | `check-worktree-seed`   | `check-worktree-seed`                    | report only                         |
| 4   | `audit-handler-keys`    | `audit-handler-keys`                     | report only                         |
| 5   | `check-permissions`     | `check-permissions`                      | report only                         |
| 6   | `disk-usage`            | `disk-usage`                             | report only                         |
| 7   | `remote-docs-check`     | `remote-docs check`                      | report only                         |
| 8   | `verdicts`              | `verdicts`                               | report only                         |
| 9   | `block-report`          | `block-report`                           | report only                         |
| 10  | `harvest-background`    | `harvest-background`                     | report only                         |
| 11  | `worktree-reap`         | `worktree-reap` (no `--reap`)            | report only                         |
| 12  | `branch-sweep`          | `branch-sweep` (no `--clean`)            | report only                         |
| 13  | `scratch-sweep`         | `scratch-sweep`                          | report only                         |
| 14  | `skill-scan`            | `skill-scan`                             | report only                         |
| 15  | `format-markdown`       | `format-markdown .`                      | acts without confirmation           |
| 16  | `regenerate-docs`       | `regenerate-docs`                        | acts without confirmation           |
| 17  | `scratch-sweep-apply`   | `housekeeping --run scratch-sweep-apply` | acts without confirmation (deleted) |
| 18  | `reconcile-settings`    | `reconcile-settings`                     | HELD until `--apply`                |
| 19  | `remote-docs-refresh`   | `remote-docs refresh`                    | HELD until `--apply`                |
| 20  | `prune-venvs`           | `prune-venvs`                            | HELD until `--apply`                |
| 21  | `check-permissions-fix` | `check-permissions --fix`                | HELD until `--apply`                |
| 22  | `worktree-reap-reap`    | `worktree-reap --reap`                   | HELD until `--apply`                |
| 23  | `branch-sweep-clean`    | `branch-sweep --clean --apply`           | HELD until `--apply`                |
| 24  | `optimise`              | the `optimise` subcommand                | HELD until `--apply`; runs LAST     |

Every command is the daemon CLI verb of the same name; the printed procedure
carries the resolved wrapper path for this install. `optimise` has no CLI
verb — it is a confirmation-driven review — so the pass invokes it through
its own skill entry point, exactly as an upgrade does.

## Why only three steps act on their own

`format-markdown` and `regenerate-docs` are idempotent and reversible: running
them twice produces the same tree, and `git diff` shows exactly what they did.
`scratch-sweep-apply` deletes only the due entries the scratch sweep judges
DISPOSABLE, permanently and whatever their size: no archive is made, so there is
nothing to restore. An UNCERTAIN entry (no no-value proof covers it) or a
REFERENCED one (a tracked file names it) is kept and reported with its verdict
and reason. Run from the main checkout it also sweeps each linked worktree's own
`untracked/scratch` by the same rules (the branch-hygiene run does not). A
finished worktree is disposed at once with `scratch retire --worktree <path>`
(`--dry-run` reports): TTL and minimum age are ignored, the DISPOSABLE entries
go, and so does each entry named after the path that is uncertain and holds
only plain content (`scratch retire --worktree <path> <entry>...`; naming never
overrides a referenced, live, protected, stuck, non-plain, pinned, masked or
keep-marked entry, and
`--worktree-manifest <file>` applies this to many worktrees in one run), a
credentials-looking path (one the secret guards' shipped patterns
protect, or a `.aws`, `.ssh` or `.gnupg` folder) is deleted unread while the
rest of its entry must still be proved (a `credentials` folder is ordinary
source and is judged like any other), a path only the project's own
`protected_paths` cover is hidden unread and keeps its whole entry,
and a nested repository goes only when every commit in it is already in the
project's history and `git fsck --connectivity-only --unreachable --no-reflogs`
finds nothing (a failure or timeout keeps it). Then a plain `git worktree remove`
and `delete-branch` work. It never touches a `.scratch-keep` or in-use entry,
this session's directory or a live one, and it refuses a worktree a process
works in, naming its pid and command (running it from inside the worktree
triggers that: run it from outside). "In use"
means a process's working directory or a recorded background command. A checkout
owned by root and swept by a non-root user keeps every entry: some root process
is always unreadable, so the sweep cannot rule out that one works there. That
fails safe. The branch hygiene run applies the same sweep in-process and adds
its count to its one line; a `scratch.untracked_ttl` of `"*"` for `scratch`
turns that off. It prints one progress line per entry, appends one event line per entry (path, size, file count, reason) to
`untracked/scratch-disposal-events.jsonl` and ends with a summary. Archives an
older version made are emptied once with `scratch-sweep purge-archives --apply`.
It runs in-process with no terminal question; `scratch-sweep` no longer has an
`--apply` verb. Everything else in the mutating half changes config, settings, or deletes
files — a single command that silently does all of that is worse than several
explicit ones, so each of those steps reports what it would do and acts only
when you name it on `--apply`. Consent is never inferred from the findings.

## The sub-agent contract

Each step is delegated to a sub-agent whose final message is at most five
lines: the step name, its verdict (clean / findings / error), a count of
findings, the path of its full report under `untracked/reports/`, and what it
CHANGED — for a report-only step always `nothing`. The sub-agent must not
paste the command's output into its reply; the detail lives in the report
file, which has no size limit.

The report-only steps are independent and are dispatched in parallel. The
mutating steps run one at a time, in table order, after every report-only
sub-agent has returned.

## Relationship to the idle advisory

`idle_housekeeping_advisory` (opt-in, beta) is the idle TRIGGER for this same
pass: after repeated no-op failsafe-recovery ticks it points the session at
`bin/hooks-daemon housekeeping` and names the report-only steps. Its
guidance derives from the same step list, so the two cannot disagree. The
advisory never passes `--apply`.
