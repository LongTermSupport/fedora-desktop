## 23:58 · action · —

# Task 5.1 link half: red

Tests first: `teamsync/sendstate_test.go` (SendStates of one send, --all-open, refusals over fakehs with receipts posted in the reports room) and `engine/sendstate_test.go` (Serve answers `status.sent`, one team by id, every held team or `--team` for `--all-open`, both or neither refused).

Red: teamsync does not build (`tm.SendStates undefined`); engine answers `--all-open` with exit 1 "the link does not serve status.sent yet".
