## 19:06 · action · —

Task 2.5 built test first. Red: `go vet` on `seatadd_test.go` (unknown field `Where` in `Adder`).
Green: `go test ./internal/teams/seatadd/ ./internal/teams/`, and golangci-lint over both reports
0 issues. `Adder.Status` and `Adder.Life` became `Adder.Where` (`system.Life.Where`, wired as
`teamWhere` in `internal/teams/app.go`), plus `HostVars` and `SSH`. Here is `SudoIssuer`, a route
is `SSHIssuer`, and neither is S11's refusal (78) naming `served_by` and the host_vars file.
`ErrNoSudoRule` maps to 78 in both `Cmd.Run` and `NewSeat`. The not-served-here hand pipe went with
S11's text. R90's detector (Plan 00265 Task 4.2) does not exist yet, so the issued-not-placed pipe
stays as the instance the detector is proven red on. PLAN.md records this as open.
