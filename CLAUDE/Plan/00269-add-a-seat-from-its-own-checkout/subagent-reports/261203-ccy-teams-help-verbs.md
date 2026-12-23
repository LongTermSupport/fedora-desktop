# ccy-teams: every verb answers --help (defect class "asking for help is not help")

Scope: `src-go/internal/teams` and its `hot` and `seatsweep` packages. Nothing is committed: the
lead commits.

## Exported function

`teams.HelpVerbs() [][]string` in `src-go/internal/teams/helpverbs.go`: 56 verb paths.

- Top verbs come from `topVerbs`. `run` now refuses any subcommand that list does not hold.
- `seats` verbs come from `App.seatRoutes()`, which the seats dispatch looks up, plus
  `seatsweep.Verbs()`.
- `internal` verbs come from `App.internalRoutes()`. The old `internal` switch is replaced by a
  lookup in this table.
- `internal checkout-pin` verbs come from `App.checkoutPinRoutes()`, which the dispatch also
  looks up.
- `session` verbs come from `hot.Verbs()`, which `hot.Run` uses to refuse an unknown verb.

`HelpVerbs` reads the route tables from an empty `App`. The closures run nothing until they are
called. `system` has no sub-verbs.

## Fix

In `App.run`, once the subcommand is accepted and before `CcyInstalled` runs:
`if sub != "" && term.AsksHelp(args[1:]) { return a.help(ctx, args) }`.

`help` looks up the longest verb path that `args` start with. Four verbs already print their own
fuller help: `shutdown`, `restart`, `wind-down` and bare `session`. For those, `help` calls the
command with only `--help`. Every other verb prints `Usage:`, then its entries from `usage.txt`,
then `Every command: ccy-teams --help.`, all on the payload stream, and exits 0.

An entry of the usage list is a run of command lines with the same first word, plus the
description lines indented under them. So `session add` shows the whole session block, and
`seat-check` shows the block it shares with `seat-take`. Plain `ccy-teams --help` works as before.

`usage.txt` had no entries for `internal checkout-pin compose-files` or `dockerfile`. I added
both.

## Files changed

- `src-go/internal/teams/app.go`
- `src-go/internal/teams/helpverbs.go` (new)
- `src-go/internal/teams/helpverbs_test.go` (new)
- `src-go/internal/teams/usage.txt`
- `src-go/internal/teams/hot/hot.go` and `hot_test.go`
- `src-go/internal/teams/seatsweep/seatsweep.go` and `seatsweep_test.go`

No existing test or bash suite expected these refusals, so none needed changing.
`scripts/test-ccy-teams-command.bash` only checks top-level `--help`, which still passes.

## Red (route tables in place, dispatcher not yet answering help), one line each

The test is `TestEveryVerbAnswersHelpWithItsUsageAndDoesNothing`. It ran every verb with
`--help` and `-h`, both with CCY installed and with it missing.

- With CCY missing, every verb failed with exit 1: "CCY is not installed here".
- create: exit 64, "unknown create option '--help'".
- rename: exit 64, "'rename' takes one team...".
- apply: exit 1. It ran `systemctl list-units`, so it acted.
- choose-seat: exit 78. It ran `agent-bus seat choose --help`, so it acted.
- describe-seats: exit 0, but printed "--help" as if it were a seat list.
- system: exit 1, after reading the declared v1 teams.
- seats conversation: exit 1, "no seat of team --help has a conversation".
- seats add, renew, model, sweep, abandon and units (list, print): exit 64.
- internal restart-args: exit 1, after reading stdin ("not a NUL-terminated list").
- internal seat-check and seat-take: exit 78, "agent-bus is not installed".
- Every other `internal` verb, `checkout-pin` and its three sub-verbs: exit 64.
- session list, add, remove, move, role and repair: exit 64, "takes no option '--help'".

## Green

`go test -p 2 -count=1` passes on `internal/teams`, `teams/hot` and `teams/seatsweep`, including
`TestAHelpAfterOperandsIsHelp` (`rename alpha --help` and similar). `golangci-lint run` reports
0 issues. `go vet -vettool=<src-go/qa/driver>` (the project analyzers) reports nothing on the
three packages.

I also checked the real binary, built with the RootDir ldflag and run with `CCY_LIB` unset.
`rename`, `session add`, `internal seat-check`, `internal checkout-pin`, `seats units print`,
`choose-teams` and `shutdown`, each with `--help`, exit 0 and print their usage.

## Not done, and notes for the lead

- `cmd/ccy-teams` built without `-X main.RootDir` refuses everything, `--help` included (exit 1,
  "built without -ldflags"). `helpcheck` must build it with that flag, or this is another
  instance of the class.
- A `--help` or `-h` before `--` anywhere in the arguments counts as help. So
  `seats abandon --reason -h` is taken as help, not as a reason. That follows `term.AsksHelp`
  exactly.

## Tooling faults met (not logged; I cannot file)

1. The lint_on_edit hook **denied** an edit (R-LINT-FAILURE) because "parallel golangci-lint is
   running". That is lock contention with another agent, not a finding, yet it is reported as
   a lint failure.
2. The error_hiding_blocker (R-ERROR-HIDING) blocked `x, _, _ = strings.Cut(...)` as "blank
   identifier discards error", but the discarded values are a string and a bool. It is a false
   positive, and it took a second try.
3. The project_containment hook (R-WRITE-OUTSIDE-PROJECT-ROOT) resolves `../x` against
   /workspace, not against the command's own `cd`. It blocked a redirect into this worktree's
   `untracked/scratch` that an earlier, identical command had been allowed to make.
   It is inconsistent, and it took a second try.
4. lint_on_edit denies an edit for an error that only exists between two edits of the same
   change (for example, `a.help undefined` before the second file was saved). It says "denied"
   for a state that was always going to be transient.
