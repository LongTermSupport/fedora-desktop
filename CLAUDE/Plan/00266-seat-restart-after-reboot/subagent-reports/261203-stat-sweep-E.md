# Stat-error sweep, group E (nested qa module)

All seven findings fixed the same way: absence (`fs.ErrNotExist`) keeps its old message and
result; any other stat error (the tests make it with a symlink loop, ELOOP, which works for
root) is now a failure that says it "cannot be looked at" and wraps the cause. Before, every
one of these took an unreadable path for a missing one and printed "missing / not set up / not a
directory". The rule reruns clean on js, gates, changed, ansiblesyntax and all.

| Finding                                   | Before (absent / failure)      | Now                                                                                                                    | Test                                                                      |
| ----------------------------------------- | ------------------------------ | ---------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------- |
| gates/gates.go:197 `CheckScripts`         | "not a file" for both          | failure: "cannot be looked at" with `%w`                                                                               | `TestCheckScriptsKeepsTheCauseOfAScriptThatCannotBeLookedAt` (gates)      |
| js/eslint.go:44 `requireEslint`           | "not set up" for both          | failure: "cannot be looked at" with `%w`                                                                               | `TestEslintThatCannotBeLookedAtIsExitTwoWithItsCause` (js)                |
| changed/run.go:94 `newSession` root       | "not a directory" for both     | failure: "cannot be looked at" with `%w`                                                                               | `TestARootThatCannotBeLookedAtIsExitTwoWithItsCause` (changed)            |
| changed/run.go:284 `preflightEslint`      | "not set up" for both          | failure: "cannot be looked at", cause in stderr and the returned error                                                 | `TestPreflightEslintThatCannotBeLookedAtIsReportedWithItsCause` (changed) |
| ansiblesyntax/machine.go:29 config        | "is missing" for both          | failure: "cannot be looked at"                                                                                         | `TestAFileThatCannotBeLookedAtIsReportedWithItsCause/config`              |
| ansiblesyntax/machine.go:62 password file | "does not exist, ..." for both | failure: names the setting and the bare errno (no path, as the existing message rule requires; new helper `bareCause`) | same test, `/password file`                                               |
| all/run.go:154 root                       | "not a directory" for both     | failure: "cannot be looked at" with `%w`                                                                               | `TestARootThatCannotBeLookedAtIsExitTwoWithItsCause` (all)                |

Each test was seen red for the right reason (the old "missing"/"not a directory" message) before
the fix. No false alarms, no foreign callers, nothing left for the owner. `go build ./...`,
`go vet` on the five packages and their tests pass.
