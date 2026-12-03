# Asking for help is not help: six commands answer `<verb> --help`

Scope: ccy-sessions, vmtest, nord, watchlist, container-images, release-plan. Nothing committed.

## Exported lists (for helpcheck_test.go)

Each is `HelpVerbs() [][]string`, built from the dispatcher's own table:

| Command          | Function                    | Verb paths                                                                                      |
| ---------------- | --------------------------- | ----------------------------------------------------------------------------------------------- |
| ccy-sessions     | `sessions.HelpVerbs`        | notify reboot restore set-going verify-restore declare wind-down forget **retire-conversation** |
| vmtest           | `vmtest.HelpVerbs`          | the 17 keys of `commands`, sorted                                                               |
| nord             | `nord.HelpVerbs`            | the keys of `commands`, sorted (this adds **cleanup**)                                          |
| watchlist        | `watchlist.HelpVerbs`       | sync add set run, then run new, run rows, run mark, run status                                  |
| container-images | `containerimages.HelpVerbs` | prune before replaced stale old-range, then old-range plan, remove, reown, scan, triage         |
| release-plan     | `release.HelpVerbs`         | decide prepare notes                                                                            |

**The lead must fix the verb lists in helpcheck_test.go.** They are wrong in places, and
`HelpVerbs` gives the right ones:

- ccy-sessions has no `retire` verb. The verb is `retire-conversation`.
- nord leaves out `cleanup`.
- container-images: `scan triage plan reown` are subcommands of `old-range`, not top-level
  verbs. The list also leaves out `prune`, `replaced`, `stale` and `old-range remove`.

## Changes per command

Every verb now prints the command's existing usage text on stdout and exits 0 when
`term.AsksHelp(rest)` is true. This happens before the verb's parser, any precondition, or any
engine, git or GitHub call. None of these six commands has usage text for a single verb, so
each prints its whole usage, which names every verb.

- **ccy-sessions**: `internal/sessions/app.go` now has a `verbs` table (name and flow) that
  both `run` and `dispatch` use. Help is answered before the CCY-install guard. The help
  checks inside `forget.go` and `retire.go` could no longer be reached, so they are deleted.
  New test: `help_test.go`.
- **vmtest**: `internal/vmtest/app.go` answers help in `dispatch` after the `commands` lookup.
  New test: `help_test.go`.
- **nord**: `internal/nord/app.go` answers help after the `commands` lookup, before
  `commandOptions`. In `args_test.go`, the case `"--help is only before the command": {"list", "--help"}`
  is removed. It pinned the defect itself (the refusal); the new behaviour is pinned in
  `help_test.go`.
- **watchlist**: `internal/watchlist/app.go` replaces the switch with a `commands` table, and
  `runs.go` replaces the `run` switch with a `runVerbs` table. Help is answered once, at the top
  level, for the verb and any sub-verb. The arity refusal for `add` became a `usageMistake`;
  the output is identical. New test: `help_test.go` (it also checks that the root tree is
  unchanged).
- **container-images**: `internal/containerimages/prune.go` gets a `verbs` table
  (`route{name, engine}`), with `routedVerb` stepping past a leading `--engine X` for verbs that
  take it. A verb the table does not route is a usage error, as before. The `old-range`
  sub-verbs come from `oldRangeFlags`, the table `parseOldRange` uses. New test: `help_test.go`
  (it covers `--engine podman before --help` and keeps the refusals for unrouted verbs).
- **release-plan**: `internal/release/app.go` replaces the `command()` switch with a `commands`
  table. `release-plan --help` / `-h` now exits 0 with the usage on stdout (it exited 64
  before). New test: `help_test.go`, including the top-level case.

## Red, then green

The red lines are from `go test -p 2 -run <help tests>`, run before each fix:

- sessions: `help_test.go:21: exit 1, want 0 ... CCY is not installed here (/nonexistent/tmux-session.bash missing)`
- vmtest: `help_test.go:18: exit 1, want 0` (`fetch --help` acted)
- nord: `[cleanup] --help: ... nord: unknown option: --help (options come before the command)` (exit 64)
- watchlist: `[sync] --help: exit 1 ... ERROR: --help is not on the watch list`; `[run rows] --help: exit 1 ... run id "--help" is not ...`; `[run] --help: exit 64 unknown run command --help`
- container-images: `[before] --help: exit 1 ... podman images ... --help` (the engine was asked); `[old-range plan] --help: exit 64 does not take "--help"`
- release-plan: `[] --help: exit 64 ... unknown command "--help"`; `[decide] --help: exit 64 unexpected argument "--help"`

Green: `go test -p 2` passes on `./internal/{sessions,vmtest,nord,watchlist,containerimages,release}`
and `./cmd/release-plan`, and `golangci-lint run` on all of them reports 0 issues.

End to end: I built the six binaries and ran every verb path with `--help` the way helpcheck
does (empty HOME, empty PATH, stdin from /dev/null, `env -i`). Every one exited 0 with the
verb on stdout, and nothing was written to the sandbox.

## Not done

- helpcheck_test.go is not edited (left to the lead, as briefed).
- Other agents' uncommitted changes in this worktree (lightning, teamchat, term) are not mine
  and were not touched.

## Tooling faults met (not logged; this seat cannot file)

1. **lint_on_edit gives a false deny.** The PostToolUse Go lint blocked edits with
   `R-LINT-FAILURE` when golangci-lint could not run at all: `Error: parallel golangci-lint is running`.
   That is a lock collision with another agent's lint, not a finding in the file, and it should
   not be reported as a lint failure. It happened 4 times.

2. **The secret guard matches a bare `*`.** `R-SECRET-BASH-MENTION` / `R-SECRET-SCRIPT-AUTHOR`
   matched the glob `*.secret*` on:

   - the token `*` (from `${*: -1}`, and from a `[[ $out != *"$name"* ]]` pattern);
   - the token `ccy-sessions` in a script written with Write.

   None of these names a protected path. The first deny also gave the unrelated reason "moves
   into more than 16 existing directories".

3. **`sed -n` is denied.** It is denied by design (the handler says so); I note it only because
   the brief's own environment notes suggest `sed -n`.
