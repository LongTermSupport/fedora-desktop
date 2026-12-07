# Fold report, group F4 (module src-go/qa)

Verification: `go build ./...`, `go test ./bash ./js ./python ./internal/proc`, golangci-lint on those packages (0 issues). The foldscan vettool over `./...` of the qa module now reports only the six items under "Left for the owner".

## Fixed (real folds)

New seam helper `proc.IsNotInstalled(err)` (qa/internal/proc/proc.go): `errors.Is(err, exec.ErrNotFound)`. Test: `TestIsNotInstalledTellsAMissingProgramFromOneThatCannotStart` (real OS runner: a program not on PATH is not installed; a non-executable file is not; an unrelated error is not).

The callee for the program sites is `gate.runTool` over `proc.Runner.Run`. It returns an error for: program not on PATH (wraps exec.ErrNotFound), program found but cannot start (permission denied, bad interpreter), timeout ("did not finish within"), leftover child holding the pipe.

| Site (original line)           | Before: absent                                          | Before: other failure                                                           | Now                                                                                   | Test                                                          |
| ------------------------------ | ------------------------------------------------------- | ------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------- | ------------------------------------------------------------- |
| bash/discover.go:22 shellcheck | "shellcheck not installed (cause)"                      | same text, plus the play advice "Do NOT install it by hand", also for a timeout | not installed only for ErrNotFound; any other error is `could not run shellcheck: %w` | TestAShellcheckOrBashThatCannotStartIsNotSaidToBeNotInstalled |
| bash/discover.go:29 bash       | "bash not installed"                                    | same                                                                            | `could not run bash: %w` for the rest                                                 | same test (bash case)                                         |
| js/node.go:20 node             | "node not installed (install via play-nvm-install.yml)" | same, incl. timeout                                                             | ErrNotFound keeps it; other: `could not run node: %w`                                 | TestNodeThatCannotStartIsNotSaidToBeNotInstalled              |
| python/ruff.go:19 ruff         | "ruff not installed ... play-python.yml"                | same                                                                            | ErrNotFound keeps it; other: `could not run ruff: %w`                                 | TestARuffOrPython3ThatCannotStartIsNotSaidToBeNotInstalled    |
| python/ruff.go:27 python3      | "python3 not installed"                                 | same                                                                            | `could not run python3: %w` for the rest                                              | same test (python3 case)                                      |

The fakes in bash/js/python helpers_test.go now return a real `*exec.Error{Err: exec.ErrNotFound}` for "missing" (they returned a plain string error, which only passed because the old code folded everything) and have a new `...Broken` switch for a program that cannot start.

## Fixed (wording claimed absence for a decode failure)

- python/ruff.go:164 and :174 ("a ruff diagnostic ... has no location" / "has no message"): the branch is a json.Unmarshal failure, cause already wrapped. Reworded to "has a location that cannot be read" / "has a message that cannot be read". No test (message-only; the cause was already carried).
- python/ruff.go:181 (reported at :170 after edits, "has no filename"): the cause was dropped. Now `has a filename that cannot be read: %w`. Test `TestReadDiagnosticNamesTheCauseOfAnUnreadableFilename` (seen red: "a ruff diagnostic has no filename"; green after).

Red proof for the program sites: with `IsNotInstalled` temporarily returning `err != nil`, the three new gate tests failed; restored.

## Left for the owner (false alarms of the rule; not edited, no suppression)

All six are `if err != nil` after an argument-parse call (`parseArgs`, `rootargs.Strict`, `splitArgs`), printing the parse error and then the usage text. The err is a usage error, not an absence claim. Two rule gaps cause the report:

1. `claimsAbsence` takes any string constant in the body, including a constant referenced by name. `usageText` is a constant that contains words such as "missing" or "has no" (all/config.go, changed/config.go, deployeddrift/run.go:59, branchdelete/run.go:47). Reported: deployeddrift/run.go:83, branchdelete/run.go:80, all/run.go:51, changed/run.go:26 (the usage text is printed in the body).
2. `namedCallee` returns "" for a generic call, so `errors.AsType[*T](err)` is not seen as examining err. vmtestmanifest/run.go:99 and toolchain/run.go:91 do examine err that way (and print usageText), and all/run.go:51 and changed/run.go:26 do too. Suggested rule fix: unwrap `*ast.IndexExpr`/`*ast.IndexListExpr` in `namedCallee`, and skip a constant that is a package-level const used as a whole text (or only judge literals written in the body).

Callers outside group F4: none found; `proc.IsNotInstalled` is new and only used by bash, js and python.
