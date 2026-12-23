## 21:55 · action · —

Tasks 3.2 and 3.3 review fixes (subagent-reports/261202-qa-review-task32b.md, findings 1-6).

Red: with only the tests added (TestRecoverKeepsTheCredentialOff,
TestFailedListAndReissueSayWhatWasNotDone, the ssh reissue failure's cleared stdout), `go test ./internal/teams/seatadd/` failed: the recovery's refusal named the other handle, an answer that
was no document read `it answered ""`, a failed list said "nothing was issued". The cleared
document and the argv checks passed already.

Green: the reissue keeps its decode error apart and says another seat in words; the placement's
mismatch names no seat; each issuer run says what was not done (`op`: "nothing was issued", "no
new credential was given", "nothing was listed"). Tests pass, golangci-lint 0 issues, coverage
96.9%. qa-changed: every check passed but the go gate, which cannot install its pinned tools on
arm64 (#426).
