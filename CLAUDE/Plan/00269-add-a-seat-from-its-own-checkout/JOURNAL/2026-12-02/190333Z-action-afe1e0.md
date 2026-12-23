## 19:03 · action · —

Task 2.4 built test first. Red: `sshissuer_test.go` failed to compile (undefined `SSHIssuer`). Green:
`go test ./internal/teams/seatadd/` passes. `SSHIssuer{Runner, Route}` runs S12's route check,
S14's `sudo -n -l` probe (exit 255 is ssh's own failure and S12's refusal; any other non-zero is
`ErrNoSudoRule` quoting `SudoersRule`), then S13's argv with the S15 request on stdin. A failure
carries ssh's exit and the last stderr line only, and stdout is cleared (S19); a state refusal is
still the typed `Refused`. The request is `Cmd.Stdin`, not `execx.Feed`, because it holds no
secret. Task 4.2 owns the test holding the docs' sudoers line to `SudoersRule`.
