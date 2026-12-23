# Handoff: decision 4.1-a part (d)

Worktree `untracked/wt269`, detached, pushed to `ci/269-renew-fixes`. Base: F44 at 4bc89fc78.

## Done (this branch)

- Follow-up 1: `member reissue` (and return, park, retire) refuses an empty or malformed
  `--handle` as usage before any team is read (`admin/verbs.go` `handleArg`); the LXC pipe
  (`reissue.LXCPipe`, `docs/agent-bus-lxc-members.md`) takes the handle first and runs in a
  subshell with `pipefail`; `TestLXCPipeFailsFast` runs it in bash with ssh faked.
- Follow-up 3: `teamchat seat handle --role coordinator|worker|probe` (`member/guest/handle.go`)
  chooses by the role the seat's roster cache gives it; every refusal says the seats' roles in
  words. Two seats of one role still cannot be told apart.
- ccy 3.124.530, container 2.84.530, changelog entry. Journal entry 075450Z. PLAN Task 4.1 note.

## Left: follow-up 2, a verb's `--help` is not help (Defence Before Fix)

Class: `<cmd> <verb> --help` exits non-zero, or worse takes `--help` as an operand and acts.
Hazard: asking for help is refused as a usage error, or changes state. A read-only survey (code
only, nothing run; local copy at
`untracked/agent-reports/auto/261203-074723-Explore-abd1b39acdbe84112.md`) found:

- Verb tables a test can loop over: `teamchat/member/cli/verbs.go` (`var table`),
  `teamchat/admin/run.go` (`verbTable`), `vmtest/app.go` (`commands`), `nord/app.go`
  (`commands`). ccy-teams (`teams/app.go` `run`, internal verbs), ccy-sessions, watchlist,
  release-plan, agent-bus-lightning, container-images, teamchat-loadgen dispatch by switch.
- Top-level `--help` exits 64: teamchat (`member/cli/parse.go`), teamchat-admin (`admin/run.go`),
  release-plan, agent-bus-lightning.
- Verbs that act on `--help` (fix first): ccy-teams `rename <team> --help` sets the display name
  to "--help"; `choose-seat --help` opens a picker for a team "--help"; `describe-seats`,
  `system --help` exit 0 with nonsense; `seats conversation --help` takes it as the seat list;
  `apply --help` reads team status before refusing; `internal restart-args --help` reads stdin;
  `internal seat-check|seat-take --help` may pass it on to `agent-bus`; vmtest `fetch`,
  `build-base`, `ensure-base`, `refresh-base`, `verify` take it as a key or run id; watchlist
  `run status|rows` take it as a run id; container-images `before --help` asks the engine.
- Most other verbs refuse with 64 (`ccy-teams seats renew|add` among them). No shared helper; no
  test loops verbs with `--help`; `nord/args_test.go` pins `list --help` as a usage error, which
  the fix must change.

Suggested shape: one predicate in a shared package (`internal/term`, say `term.AsksHelp(args)`),
each dispatcher answering `--help`/`-h` after a verb with that verb's usage and exit 0 before the
verb's parser runs; per command a table test that runs every verb of its table (switch-based
dispatchers first gain a verb list) with `--help` through the fakes and wants exit 0, help on
stdout, nothing run. Red first on the current tree, then the fix, command by command. A project
analyzer was judged not to express the class (it is behaviour, not a code shape); the table tests
are the detector, and the journal should say so.
