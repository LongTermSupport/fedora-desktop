## 08:12 · action · —

Task B.8 built test first: `ccy-teams seats recent` (`src-go/internal/teams/seatrecent.go`).

Red: `seatrecent_test.go` against a stub whose Run returned exit 1; all eight tests failed on
their exit codes. Green after the command and its wiring (`newSeatRecent` in `app.go`): the
package's tests and golangci-lint over `./internal/teams/` pass.

Choices: the seats are this checkout's pool seats of podman and host kind (an LXC member's has
no launcher here), each read with `conversation.SeatRan` as the chooser reads it, kept only when
it last ran here, newest first. A free seat picked is exec'd (`Echo.Execer`, so the terminal's
mode is put back) as `<launcher> --teams <seat>@<team>` with the checkout as its directory. A held
seat picked prints `seatchoice.WaysOn` for that seat alone and exits 75, starting nothing.
With no terminal the rows go to stdout and stderr says to run it at a terminal; nothing starts.

The restore's way on for a host seat (`sessions/seatpass.go`) now names `ccy-teams seats recent`
(test first: `TestRestoreStartsEverySeatNoRecordCovers` red on the old wording, then green).

No defect class here: this is new behaviour, not a fix.
