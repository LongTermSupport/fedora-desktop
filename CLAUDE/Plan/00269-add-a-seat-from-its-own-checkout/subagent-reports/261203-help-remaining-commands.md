# "Asking for help is not help": the remaining cmd/ commands

Defect class and detector as briefed (`term.AsksHelp`, `internal/helpcheck`). Every fix answers
help before anything else is read, checked or run, with the usage on stdout and exit 0. Nothing
is committed; `src-go/internal/helpcheck/helpcheck_test.go` is not touched.

## Result

Every command and verb below was rebuilt and asked `--help` in a sandbox like the detector's
(empty HOME and PATH, `TERM=dumb`, `LANG=C`, stdin from /dev/null): all exit 0, the usage on
stdout naming the command or verb, stderr empty, nothing written.

`go test -p 2` on every changed package (plus `internal/pingbus/statusline/...` with its golden
oracle, and the `cmd/` packages): all ok. `golangci-lint run --allow-parallel-runners` on the
changed packages: 0 issues.

## Fixes, test first (red line, then green)

| Command / package                                  | Red (before the fix)                                                                                  | Fix                                                                                                                                                                                          |
| -------------------------------------------------- | ----------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| agent-bus-lightning, `internal/lightning`          | `["--help"]: exit 64 stdout "" stderr "agent-bus-lightning: usage: ..."`, same for `-h` and each verb | `Run` answers `term.AsksHelp` first (then `run`, split out for gocognit); verbs held in `plainVerbs`/`verbs`, the usage built from them; **`lightning.HelpVerbs()`**                         |
| ccy-network-policy, `internal/netpolicy`           | `exit 64, want 0; stderr: usage: ccy-network-policy launch ...`                                       | `Run` answers help first, nothing run and no token taken; a `-h` after `--` stays the engine's; **`netpolicy.HelpVerbs()`**                                                                  |
| ccy-token-usable, `internal/ccylaunch/usable.go`   | `exit 64, want 0; stdout "" stderr "usage: ccy-token-usable ..."`                                     | `TokenUsable` answers help first                                                                                                                                                             |
| chat-client-info, `internal/chatclientinfo` + main | `["--help"]: exit 64 ... "takes no arguments"`; main: `asking for help read the account`              | **`chatclientinfo.Help(io.Writer)`**; `Run` and the main (before the client list and the account) answer with it                                                                             |
| checkout-gate, `internal/checkoutgate` + main      | `["--help"]: exit 64, stdout "", stderr "usage: ..."`                                                 | `App.Stdout` added; help asked among the gate's own words (before the checkout) is answered; a `--help` after the checkout stays run.bash's and is gated as ever (tested)                    |
| git-fetch-age, `internal/fetchage`                 | `exit 64 stdout "" stderr "git-fetch-age: takes no arguments ..."`                                    | `Run` answers help (spec A12 updated)                                                                                                                                                        |
| git-prompt-fetch, `internal/promptfetch` + main    | `exit 64 ... ran []`                                                                                  | `App.Stdout` added, `Run` answers help (spec F6 updated); main passes stdout                                                                                                                 |
| tls-trust-check, `internal/tlstrust`               | `exit 64 stdout "" stderr "tls-trust-check: one --url argument is needed ..."`                        | `Run` answers help before the environment is read (spec T9 updated)                                                                                                                          |
| meta-deploy, `internal/metadeploy` + main          | `["--bogus" "--help"]: exit 64`; main had no plan root, so `--help` was 64                            | **`metadeploy.Help(io.Writer)`**; `Run` answers `AsksHelp` first (the parser's own help case removed); the main answers before reading `META_DEPLOY_PLAN_ROOT` and now takes stdout/stderr   |
| wsi, `internal/wsi`                                | `stdout "", stderr "Usage: wsi [OPTIONS] ..."`                                                        | the usage goes to `Env.Stdout`                                                                                                                                                               |
| wsi-lower-media-volume, `internal/wsimedia`        | `--help: stdout "" stderr "usage: ..."`                                                               | `Env.Stdout` added (`NewEnv` sets it); a lone help writes it there; a usage error's usage stays on stderr                                                                                    |
| pingbus-status-line, main                          | build red (`undefined: help`), then green                                                             | `help(args, stdout)` runs first in `main`, before the signal subscription and stdin; `statusline.Run` and the golden oracle are untouched (no scenario passes arguments; golden suite green) |
| reclaim report, `internal/reclaim`                 | `exit 64, want 0` (`reclaim report --help` was "unknown argument")                                    | `dispatch` answers `AsksHelp` first; **`reclaim.HelpVerbs()`**                                                                                                                               |
| vault-list add, `internal/vaultlist`               | `["add" "--help"]: exit 64 ... "--help" is not a variable name`                                       | `Run` answers `AsksHelp`; **`vaultlist.HelpVerbs()`**                                                                                                                                        |

## Tests that pinned the old behaviour, changed

- `cmd/meta-deploy/main_test.go`: pinned `--help` with no plan root as 64; now that case uses
  `--list`, and a new test holds `--help` with no environment read.
- `cmd/chat-client-info/main_test.go` and `chatclientinfo/app_test.go`: pinned `--help` as a
  refused argument; the refusal now uses `--bogus`, help has its own test.
- `wsi/app_test.go` W2 and `wsimedia/app_test.go` V10: pinned the usage on stderr; now stdout.
- `reclaim/args_test.go` E2: pinned `--help x` as a usage error; under the shared predicate it
  is help, so it moved to E1 (E2 now uses `x -- --help`).
- `cmd/checkout-gate`, `cmd/git-prompt-fetch` tests: `run` gained a stdout argument.

Specs changed with them: Plan 00192 `SPEC-wsi-watermark.md` W2 (a departure: stdout), Plan 00212
`PLAN.md` V10, and the in-code expectations A12, F6, T9, V10.

## For the lead: the detector table

Add to `commands` in `helpcheck_test.go`: `"reclaim": {verbs: words("report")}`,
`"vault-list": {verbs: words("add")}` (or derive from `reclaim.HelpVerbs()` and
`vaultlist.HelpVerbs()`), and `lightning.HelpVerbs()` / `netpolicy.HelpVerbs()` for the two
already listed. The other passing commands were read: each prints its own usage on stdout;
lxcfreeze and podfreeze verbs already answer. No other has verbs.

## Not done

- wsi keeps its own rule (W2: an argument error before `--help` wins) and wsimedia keeps "a
  lone -h/--help"; neither was switched to `term.AsksHelp`'s "anywhere before --".
- reclaim's `Version` (2.0.5) was not bumped for the behaviour change; say if it should be.
- `internal/ccylaunch/difftest` was not run (the launcher never passes --help to
  ccy-token-usable).

## Tooling faults met

1. `lint_on_edit` reports `Error: parallel golangci-lint is running` as a lint FAILURE (R-LINT-FAILURE,
   blocking) when another agent's lint holds the lock: a lock, not a finding.
2. `lint_on_edit` is inconsistent mid-change: some half-made test-first edits are "NOT denied",
   others with the same kind of vet error (`unknown field`, `undefined`) are BLOCKED.
3. `error_hiding_blocker` (R-ERROR-HIDING) denied `code, _ := help(...)` in a Go test: the
   discarded value is a bool, not an error.
4. `secret_file_guard` (R-SECRET-SCRIPT-AUTHOR) denied a scratch script under `untracked/scratch/`
   whose only paths were `$box/...` from `mktemp -d`: "where this command's paths lead could not be
   worked out". No protected path was named.
5. `sed -n` (print only) is denied by R-SED-FILE-MODIFICATION by design; noted, not a defect.
