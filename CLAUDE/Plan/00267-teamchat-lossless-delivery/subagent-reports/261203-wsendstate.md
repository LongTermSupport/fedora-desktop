# Port check: e3de45d63's review fixes against F44

Source: `e3de45d63` on `origin/ci/267-phase2` (tip `3a8186056`), "Plan 00267 Phase 5: review
fixes (status <id> over several teams, judged kits in send states, the dropped count defined)".
Target: `origin/F44` at `251d1d64e`.

**Verdict: F44 already has all three fixes. No code was changed or ported.** The branch carries
only this report and its journal entry.

F44 did not take the old Phase 5 files. It rebuilt Phase 5: `engine/sendstate.go` became
`engine/sentstatus.go` (the `sent-status` op), and `teamsync/sendstate.go` gave way to
`teamsync/heard.go` (receipts read from the reports room into the store's sent list). So each fix
was judged against how F44 does it, not by looking for the old lines.

## 1. status <event-id> with several teams and no --team

- Old defect: an own send was in no store, so two held teams made the id ambiguous; the fix
  asked each team in turn.
- F44: an own send is kept in the store (`Store.Sent`), and `single` resolves the team from the
  store that knows the id: `src-go/internal/teamchat/member/engine/serve.go:219` and `knows`,
  `serve.go:243` (`s.Sent`). `sentOne` (`engine/sentstatus.go:38`) goes through `single`. The
  fallback is not needed.

## 2. Judged kits in send states

- Old defect: an addressee's kit came only from a receipt in the page read, so one heard on a
  receipt-sending kit but with no receipt yet showed as unconfirmable.
- F44: `take` notes the kit of every delivered or recorded coordinator or worker event:
  `teamsync/session.go:1014` calls `noteVerdictKit` (`teamsync/heard.go:112`, the same
  coordinator-or-worker class filter as the old `receipting`). Receipts note theirs too
  (`heard.go:89`). The receipt records take each addressee's kit from `Team.Kits`
  (`engine/sentstatus.go:153`, `receiptRecords`).
- Mutation check: I removed the `session.go:1014` call and ran
  `go test ./internal/teamchat/member/...`. `wiring`'s `TestE2EAnOldKitIsShownUnconfirmable`
  failed (`e2e_oldkit_test.go:44`: the receipt record showed kit null and confirmable true).
  Every other package passed. A unit test written for this was red under the mutation and green
  on F44. Because the e2e test already holds the path, I dropped it and restored the call. The
  worktree was clean afterwards.

## 3. The dropped count defined

- Old fix: `help status` said dropped counts judged drops only, and that the ledger keeps the
  newest 256.
- F44: `cli/statusnotes.go:9-12` defines dropped as "events refused by a check (sender, schema,
  provenance, stale, ...)", and points at `teamchat dropped` for the ledger. F44's ledger keeps
  a week, capped at 512 (`state/store.go:48` `capDropped`, `state/store.go:302`
  `DroppedKeepMS`), and `teamchat dropped`'s help says "kept a week" (`cli/verbs.go:342`). The
  old "newest 256" wording would be false on F44. Nothing ported.
- The two extra tests in that commit (redeliver of a drop whose bounce is owed; the delivered
  receipt a redelivered item owes) were written against the old `state.Drop` and `Outgoing`
  model, which F44 does not have (it has `state.Dropped` and batch bounces). They are not
  portable as written. Their behaviour belongs to Task 5.2's own tests on F44
  (`engine/dropped_test.go`), which this check did not re-audit.

## Tooling fault met (dogfooding)

- The hooks-daemon `R-WRITE-CLOBBER` guard refused a `Write` to
  `untracked/scratch/267-sendstate-journal.md`. This agent had created that file with `Write`
  and then read it with `Read`, and the guard still refused twice, saying the file was "not
  read this session". It seems a sub-agent's reads and writes in a worktree are not recorded.
  The workaround was a new file name. Reported to the coordinator for logging.

## QA

- No code changed, so there is no Go diff to gate. The worktree was restored to F44 before the
  plan-only commit.
