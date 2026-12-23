# "Asking for help is not help": teamchat, teamchat-admin, teamchat-loadgen

Scope: the three teamchat commands answer `--help` / `-h` (term.AsksHelp) on stdout with exit 0
before anything is parsed, read or run. Nothing committed; the lead commits.

## Exported verb lists (for internal/helpcheck)

- `cli.HelpVerbs() [][]string` (src-go/internal/teamchat/member/cli/verbs.go) - every row of `table`, split into words.
- `admin.HelpVerbs() [][]string` (src-go/internal/teamchat/admin/run.go) - every row of `verbTable`.
- `loadgen.HelpVerbs() [][]string` (src-go/internal/teamchat/loadgen/cli.go) - every row of the new `verbRuns`, which `dispatch` now loops over in place of its switch.

Each package's test asserts `len(HelpVerbs()) == len(<table>)`.

## Files changed

- member/cli/run.go: `Run` checks `term.AsksHelp(e.Args)` first; `askedHelp` answers with `helpVerb(v)`
  (the same text as `teamchat help <verb>`) for the verb the line starts with, else `helpAll()` (the
  same as `teamchat help`; also for a flag-first line, an unknown verb or a bare group like `seat`).
  A `--help` after `--` stays the launched command's (AsksHelp stops at `--`).
- member/cli/verbs.go: `HelpVerbs`.
- member/cli/askshelp_test.go (new): every verb x {--help,-h} through an Env whose stdin read, Getenv
  and every outside verb fail the test; top-level `--help`, `-h`, `--team alpha --help`; a refused line
  (`recv --team A --colour --help`) still answers; `run ... -- bash --help` is not help.
- admin/run.go: `Run` answers help after `lookup` but before `classOf`/carryGate/system:
  a whole verb gets `verb.usage()` (its own text if it has one, else `usage: teamchat-admin <verb> [flags]`
  plus its caller class); no whole verb (`--help`, `team --help`, unknown) gets `usageText()`, the
  same verb list the usage refusal prints, on stdout. `usage()` now wraps `usageText()`. New `help`
  field on `verb`, filled from `helps` (team rotate-ca -> rotateHelp, restore-drill -> drillHelp).
- admin/drillverb.go, admin/rotate.go: their own `--help` flag parsing removed (now unreachable:
  Run answers first); `errHelp` deleted.
- admin/askshelp_test.go (new): every verb x {--help,-h} as an owner whose account lookup errors and
  whose stdin fails on read: wants exit 0, empty stderr, no account looked up, stdout starting
  `usage: teamchat-admin <verb> `; rotate-ca and restore-drill keep their own text; top-level forms.
- admin/drillverb_test.go: `TestRestoreDrillHelp` pinned `restore-drill --help --clean` -> 64
  ("--help takes no other flag"). Changed to want exit 0 with drillHelp and no seam opened, because the
  class says asking for help is never refused.
- loadgen/cli.go: `verbRuns` + `HelpVerbs`; `dispatch` answers `help` or any AsksHelp line with
  `Usage` (which names both verbs) before a verb's flag.FlagSet runs. `setupCode` adapts setupVerb.
- loadgen/askshelp_test.go (new): each verb x {--help,-h}, bare and after other flags (a missing
  --dir/key file), wants stdout == Usage, exit 0, empty stderr; top-level `--help`, `-h`, `help`.

## Red, then green

Red (each new test, HelpVerbs added first so it compiled):

- cli: `["recv" "--help"]: exit 64, stderr {... "message":"teamchat recv has no flag --help; teamchat help recv lists its flags"}` (every verb alike).
- admin: `["team" "apply" "--help"]: {code:78 ... stderr: teamchat-admin: cannot look up the teamchat-ctl account: the class was checked` - the class check ran before help.
- loadgen: `["setup" "--help"]: {code:64 stdout: stderr:teamchat-loadgen: flag: help requested`.

Green: `go test -p 2` on internal/teamchat/{loadgen,member/cli,admin}: ok; `go vet -tags teamchatrelease`
on member/cli: clean; `golangci-lint run` on the three packages: 0 issues. cmd/teamchat,
cmd/teamchat-admin, cmd/teamchat-loadgen tests: see the summary reply.

## Not done

- helpcheck_test.go not edited (the lead wires the three HelpVerbs in) and not run (it builds every binary).
- teamchat-admin's generic per-verb help names only the verb and its class: the verb table carries no
  flag list or description, so it cannot say more without a per-verb text nobody has written.
- `teamchat seat --help` / `teamchat-admin team --help` (a group without its sub-verb) answer with the
  whole help, not a group list.

## Tooling faults met (not logged; for the coordinator)

1. lint_on_edit reported "Error: parallel golangci-lint is running" as a BLOCKING R-LINT-FAILURE on
   admin/rotate.go: a lock held by another agent's lint is reported as a lint failure of my file.
2. R-ERROR-HIDING blocked `got, _ := askHelp(...)` in a test where the discarded value is a
   `*fakeProc`, not an error: the "blank identifier discards error" pattern fires on any `, _ :=`.
3. R-WRITE-OUTSIDE-PROJECT-ROOT resolved a relative `../untracked/scratch/x.log` (cwd src-go of the
   worktree) against /workspace instead of the command's cd target, reporting `/workspace/../untracked/...`.
4. src-go/CLAUDE.md's rules section does not mention that the AsksHelp contract exists; the doc of
   term.AsksHelp is the only statement of it.
