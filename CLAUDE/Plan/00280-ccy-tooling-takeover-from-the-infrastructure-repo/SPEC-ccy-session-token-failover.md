# SPEC: `_ccy-session-token-failover` (Plan 00280 Task 1.1)

The Go port of the infrastructure repository's bash `ccy-session-token-failover` (its Plan 00213
Task 1.1). The bash was read as a prototype for its requirements (`src-go/CLAUDE.md`, "How a port
is built"); each expectation below has a Go test in `src-go/internal/tokenfailover`, named in the
test's comment. Departures from the bash are marked **Departure**.

The command keeps every declared ccy session, and every session's restore record, on a token its
declaration permits that has usage left. It never reads a token's value. Its `--help` is the
operator reference; this spec is the contract its tests hold.

## Shared contract with the old tool (both run during the hand-over)

- C1. State under `~/.local/state/ccy/token-failover/`: `lock` (flock, so the two cannot run
  at once), `exhausted/<token>` (one epoch line), `cooldown/<session>` (`<created> <first seen> <jitter>`), `moved/<session>` (a copy of a session record). Same paths and formats, so a
  retire-then-install hands state over.
- C2. Inputs: `~/.local/state/ccy/session-token-lists` (`<session> <token>...` lines, `#`
  comments) and `~/.local/state/ccy/session-declarations.json` (schema 1), both written by the
  infrastructure repository's sessions play, or, on a host it does not manage, by
  `play-claude-yolo.yml` (Task 1.4); one writer per host; the registry `~/.local/state/ccy/sessions/`; the
  token pool `~/.claude-tokens/ccy/tokens/`; each project's hooks-daemon `usage-snapshot.json` and
  `stop-failures.json`.
- C3. `--usage-verdicts` output (the sessions play parses it): `table <line>`, then `token <name> <ok|over|unread|rejected> <0|1> <reset epoch|-> <highest %|-> <detail>`, or `unusable <why>` and exit 4. `rejected` (ccy 0.1.26, its issue 164; the ccy changelog's 0.1.26 entry has the wording) is a token the usage report answers with HTTP 401: its detail says to replace the token, a session on it is moved like one at its limit, a stopped session's record is retargeted, and it is never a move target, not even as the last resort an `unread` token can be. A 403 or no answer stays `unread`. E4 prints the same lines.
- C4. Run output: `token-usage READ ...` or `token-usage UNREADABLE <why>`, then one
  `<session> <STATE> <detail>` line per declared session, in the lists file's order.

## Expectations

### Command line (cli.go)

- E1. `-h`/`--help` prints the help (SYNOPSIS, DESCRIPTION, OPTIONS, EXIT STATUS) and exits 0.
- E2. `--max-usage PCT` / `--move-at PCT` (also `=PCT`): a percentage 0-100, decimals allowed;
  else `CCY_TOKEN_FAILOVER_MAX_USAGE` / `_MOVE_AT` when set (empty is an error), else 70 / 100.
  Anything else is exit 64 naming where the value came from. An unknown argument is exit 64.
- E3. `--screen-state` alone reads one capture on stdin and prints `screen.ClaudeState`'s
  verdict, exit 0; with any other argument it is exit 64. **Departure**: the verdict is
  `internal/screen`'s, the reader `ccy-sessions set-going` uses, not a copy of it.
- E4. `--usage-verdicts` reads one report on stdin and prints C3; it takes no lock.
- E5. `CCY_TOKEN_FAILOVER_{STOP_WAIT,START_WAIT,COOLDOWN,JITTER}`: whole seconds, at most five
  digits, leading zeros read as decimal; anything else (empty included) is exit 5. Defaults 60,
  300, 480, 300.
- E6. Exit 5 when the lists file is missing or malformed (a bad line, a session listed twice),
  or another run holds the lock.

### The usage report (report.go)

- E7. `ccy --token-usage --json` is run once per run with declared sessions, from `/`, stdin
  empty, bounded at 60 s. Exit 1, a timeout, another exit, no executable ccy, non-JSON, schema
  other than 1, no tokens list, an empty list, an `error` field, a bad or repeated name: the
  report is UNREADABLE (exit 4) and no record is judged against it.
- E8. A token's verdict: `over` when a known window is above the ceiling (whatever the other
  says); `unread` when a figure is not a percentage, the status is not ok, or one window is null
  unless ccy says the API omitted it (status ok, binding limit the other window, the warning
  `<5-hour|7-day>: the API did not report it`); else `ok`.
- E9. Used up: a window at 100% or more whose reset has not passed; its reset is the latest
  such reset. The highest figure counts only windows whose reset has not passed. A used-up token
  is noted in `exhausted/` until its reset, or for 5 h when none is given; a default hold never
  shortens a later noted time.

### A running session (run.go)

- E10. Evidence: the project's snapshot windows observed at or after the tmux session's
  creation with a reset still ahead (the highest percentage, ties by later reset), and an
  unresolved `rate_limit` stop-failure recorded since creation and within 5 h. Limited at 100%
  or such a failure; busy at 95% or such a failure. Neither file: UNKNOWN. An unparsable file:
  UNKNOWN. The daemon's own checkout keeps them in `<dir>/untracked`, any other project in
  `<dir>/.claude/hooks-daemon/untracked`.
- E11. The running token is the `ccy-token` label of the one running container labelled
  `ccy-session=<name>`; none, two, an empty or unusable label, or a podman failure is UNKNOWN.
- E12. UNKNOWN also for: no record while running (unless the pane exited, E22), two `--token`s,
  a `--token` with no name, no absolute `dir=`, no creation time, no daemon runtime directory,
  and a project directory another session (running or recorded) uses.
- E13. The usage report reading the running token used up makes the session limited (and its
  reset the later one); `--move-at` below 100 makes it limited at that reading without noting
  the token out of usage.
- E14. The next token: the first listed name other than the current one that has an earliest
  token file dated after today, is not noted out of usage, is not shown busy by another judged
  session on it, and reads `ok`. Failing that, the first not `over` is a LAST RESORT (exit 4).
  None: NO-HEADROOM (exit 1), except a list with no other name (exit 0, said on the line).
- E15. A limited session is REFUSED (exit 3) when its record says `restore=no`, has no
  `--token` (Quick Launch), when the restore would also start another recorded session, or when
  its screen is not `ready`. **Departure**: "would the restore start it" is
  `conversation.StartPlan`'s answer (the decision the restore itself takes, teamchat seats
  included), and a record it cannot judge counts as one that would start.
- E16. Cooldown: first sight records `<created> <now> <jitter>` (jitter 0..JITTER drawn once);
  the move waits until `first + COOLDOWN + jitter`; a record for another tmux session or an
  unreadable one starts again (named on the line); a dry run records nothing; a session not
  limited, not running, or moved clears it. COOLDOWN line: `<N>s left: ...`.
- E17. The move: the project has exactly one container, on the current token; the record's
  `--token` is rewritten (and kept in `moved/`); a hard limit notes the old token; the tmux
  session is killed; a record the trampoline deleted is put back; up to STOP_WAIT for the old
  container to go; `ccy-sessions-restore.service` started; up to START_WAIT for the session and a
  project container on the new token. MOVED (0), FAILED (2) or UNCONFIRMED (6).
- E18. A session not running with a `moved/` copy is FAILED (2) and its record is put back; with
  neither a tmux session nor a record nor a copy it is NOT-RUNNING, stood down.
- E19. An interrupt (TERM, INT) mid-move prints the phase reached; once the session was ended
  the record is put back and the restore is asked to start without waiting. Exit 2.

### A record (run.go)

- E20. Every run (report readable) judges the token each declared session's record (else its
  `moved/` copy) names: over the ceiling, used up or noted out of usage is retargeted to the
  next token (E14; LAST RESORT only when used up). Not for Quick Launch, `restore=no`, two
  tokens, or a record the run already moved.
- E21. A line that would be OK or NOT-RUNNING becomes RETARGETED / WOULD-RETARGET; any other
  gains `its record was retargeted <old> -> <new>`. A used-up record with nowhere to go is exit 1.

### A lost record (run.go)

- E22. A declared session with no record and no copy, whose pane shows its launcher exited
  (`exited with status ... Press Enter to close this session.`) and has no container, is
  re-declared: the pane (read again first) is ended, `ccy-sessions declare --name <n> [--fresh-if-no-conversation] <dir> -- --token <t> <args>` is run, the record checked, a copy
  kept, and the restore started (E17's end). RECREATED / WOULD-RECREATE.
- E23. UNKNOWN when the declarations cannot be read, do not declare it, declare it not to run
  (while its pane is held), or it has no conversation and no fresh mark. **Departure**: the
  conversation is found by `conversation.Locate` (teamchat seats too). A declaration choosing a
  conversation (`registry.Selectors`) or a `--token` makes the whole file unusable.

### Exit status

- E24. The worst of 2, 6, 3, 1, 4, then 0.
