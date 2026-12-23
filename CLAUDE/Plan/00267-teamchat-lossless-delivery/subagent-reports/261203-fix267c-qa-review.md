## QA Review: Plan 00267 residual fixes (38862299c) and merge b6f151e76

**Verdict**: FIX-BEFORE-MERGE (no blockers)

### Should fix

**Q1 (should-fix): `Window.Taken` grows without limit on a window that lives for the whole process.** Where: `src-go/internal/teamchat/proto/limits.go:288,300,313` (`Admit`, `Reserve` and `ReserveBy` now append to `Taken`) and `member/teamsync/forge.go:60-67`.
- `spentChecks.w` is a `proto.Window` held for the team's lifetime (`Team.spent`, `teamsync.go:131`).
- `spend` calls `s.w.Admit` on every uncached forge check, so `Taken` gains one entry each time.
- `Prune` (`limits.go:385-393`) only trims `Times`, and nothing ever clears this window's `Taken`. Only `commitJudged` clears `Taken` (`session.go:660`), and only on the judging windows.
- The result is a slow, permanent memory leak in a long-running member.

Fix: make `Taken` opt-in, set only on the judging copies (for example by `copyWindow` in `session.go:1147`, with `Admit`/`Reserve` appending only when it is non-nil). Or have `Prune` drop it. Add a test that a forge-check window's `Taken` stays empty or bounded.

**Q2 (should-fix): Residual 2's test covers only the budget branch and the answer path.** Where: `member/teamsync/session.go:688-693` and `builder.go:564`.
- `TestAPartWrittenKeepsItsBudgetSlots` checks the `tk.budget` branch through `handleHeld`.
- Nothing covers the `default:` branch (`t.flood.Record`, the receive-rate flood window) or the builder's `commitWritten` call. A grep of the tests for `commitWritten`/`PartWritten` finds only `budget_test.go`, `serve_test.go`, `deliver_test.go` and the fake.
- Yet the commit message, PLAN.md Residual 2 and the changelog all say both the flood window and the budget are fixed, "on the answer path and the builder's".

Fix: add a flood-window case (a sender over `RecvPerSenderMinute`, partly written) and a builder-page case, or narrow the claims.

**Q3 (should-fix): the store-cap comment is stale and leaves out the new list.** Where: `member/state/store.go:16-20` and `store_test.go:378,405-406`.
- The comment says the caps sum to "4 765 188 bytes" and lists the lists without `recorded`.
- `go test -run TestStoreFullFitsTheFileCap -v` now logs "the caps sum to 4979908 bytes as written; the file cap is 4980736", which is 828 bytes of slack.
- The number was already wrong before this commit (the sum then was 4,922,052), but this change brought it to within 828 bytes of the cap without saying so.

Fix: update the figure, name the `recorded` list, and say that the next list added raises the cap to 20 x 256 KiB.

### Nits

**Q4 (nit): an upgrade can post one duplicate receipt per earlier answer, and the user-facing changelog does not say so.** Where: `owe.go:73`.
- After an upgrade, a restart that re-reads from the floor re-owes a recorded receipt for each on-time ack recorded before the upgrade. The old check by ping and addressee is gone, and older stores have no `recorded` entries.
- Journal entry `decision-b50f57` accepts this as "a duplicate". The changelog at `docs/ccy-changelog.md:22-29` does not mention it.

Fix: add one line to the changelog.

**Q5 (nit): a store written by this version can be refused by an older link.** An older link reading a store whose `recorded` list holds entries refuses it (`DisallowUnknownFields`), so rolling ccy back below 3.124.401 can make a seat's store unreadable. The journal ties this to the owner's open question #24. That is fine to leave open, but it should also be in the changelog entry.

### Checked and clean

- **Plan and journal match the code:**
  - PLAN.md's Residual 1-3 entries match the code.
  - The Fix 08 wording was updated.
  - "`Fit` at :220" is right (`proto/delivery.go:220`).
  - Task 4.1's text is still accurate.
  - The status "In Progress" fits, since Item 10 is still open.
  - The three JOURNAL entries record red and green with the failure messages, and each says why no `qa/rules` analyzer can express the defect (Defence Before Fix).
- **Versions:**
  - 38862299c: 3.124.400 / 2.84.400, with the LABEL and `REQUIRED_CONTAINER_VERSION` agreeing.
  - Merge: 3.124.401 / 2.84.401, LABEL and `REQUIRED_CONTAINER_VERSION` agreeing, both changelog entries kept in order, and the `CCY_VERSION` comment names both sides.
- **Store format:**
  - The new list follows the `dropped`/`owed`/`sent` pattern: `omitempty`, a `listCaps` row, `checkRecorded` called from `checkBookkeeping`, a `fullStore` fill, and a `freeText` row.
  - It drops its oldest entry rather than refusing a write, and is pruned in `pruneOutbox`.
  - The state and proto packages pass in full. The targeted engine and teamsync tests pass, including both red-proven `owe_test` tests.
- **Error wrapping:** `team.PartWritten` unwraps, so `errors.Is(err, state.ErrFull)` still holds (`serve_test.go:353`).
- **Residual 1:** the recv change is minimal, and `known` is still used for `fetch`.
- **Naming:** `PartWritten`, `commitWritten`, `reserving`, `Taken`, `Slot`, `Record` and `Recorded` each say what they hold or do.
- **Docs drift:** no user doc describes the store's lists. `src-go/CLAUDE.md` does not cover teamchat store internals.
- **Public-repo safety:** no hostnames, paths or names in the diff, the plan text or the journals.

### Mechanical gates

- qa-all, qa-changed and go-qa were not run, as you instructed.
- Ran with `go test -count=1`:
  - `./internal/teamchat/member/state/`: ok.
  - `./internal/teamchat/proto/`: ok.
  - `./internal/teamchat/member/engine/`: ok, with the targeted set.
  - `./internal/teamchat/member/teamsync/`: ok, with the budget subset.
- plan-qa `--sweep` and `--syntax-check` do not apply: no playbooks changed, and I made no state changes.

Relevant files:
- /workspace/untracked/wtsmoke/src-go/internal/teamchat/proto/limits.go
- /workspace/untracked/wtsmoke/src-go/internal/teamchat/member/teamsync/forge.go
- /workspace/untracked/wtsmoke/src-go/internal/teamchat/member/teamsync/session.go
- /workspace/untracked/wtsmoke/src-go/internal/teamchat/member/state/store.go
- /workspace/untracked/wtsmoke/docs/ccy-changelog.md