# Plan 00271: fixes for the QA review of 261201

The review (`261201-qa-review.md`, fix forward, nothing blocking) had five should-fix items and
four nits. Each is resolved below, test first where it is code. The fixes are on v2-smoke as
ccy 3.124.161 / container 2.84.137, and are not yet on F44.

## Should fix

1. **The whole check covered only the report window.** This is now a class with a rule:
   `project_multipart_send_unchecked` (`src-go/qa/rules/multipartsend.go`, catalogued in
   `CLAUDE/GoProjectRules.md`). It flags any engine send made in a loop with no whole check
   before the loop.
   - Red on its fixture (5 findings). Red on the real tree: one finding, `engine/digest.go:56`.
     The sweep found no other instance.
   - The fix: `engine.admitsAll` (`send.go`) runs each part's `Admit` in order, over a copy of the
     store that is never written. That is the same admission each send makes (split out of
     `spend` as `admitInto`), so the report window, the duplicate window and the send bucket are
     all checked whole, along with any limit `Admit` gains later.
   - `digestFits` refuses with 10 body when there are more parts than `report_per_hour` or
     `send_burst` can ever take. Otherwise it composes every part and calls `admitsAll`, and
     `digestRefusal` answers for the whole digest:
     - 14 report-rate, naming how many reports are left and when enough are back;
     - 14 rate, naming how many sends the bucket allows now and the wait in seconds;
     - any other refusal (a duplicate) as the send's own refusal.
   - New in proto: `Bucket.Held` and `Bucket.Until`.
   - Red before the fix: `TestDigestPastTheSendBurstIsRefusedBeforeAnyPart` (`send_burst: 1`)
     got 14 rate after part 1 had posted. `TestDigestTheSendRateCannotTakeIsRefusedBeforeAnyPart`
     posted 1 part and spent the bucket. Both are green after.
   - `TestDigestPostedTwiceInAMinuteIsRefusedWhole` holds the duplicate case.
2. **The HTML link is now tested.** `TestDigestLinksEachLineInTheHTML` checks that
   `formatted_body` has `<a href="<permalink>">open thread</a>` for each line, that `matrix.to`
   appears only inside the hrefs, and that no id is shown as text. It was red before the fix: the
   anchor text was the raw URL.
3. **The link sits behind words.** Each line now ends `[open thread](<permalink>)`; the angle
   brackets keep any character an id may hold inside the destination. The places that describe
   the line are updated:
   - help questions (`statusnotes.go`, and its test);
   - Task 2.1 in PLAN.md;
   - the coordinator skill's Links bullet, in both copies. It now also gives the encoding rule
     for hand-built links, which the review found missing.
4. **Plan 00209 `DESIGN-questions-v2.md` 2.6** now describes the numbered parts, the "open
   thread" link and the whole check. The 1500-byte cut is named only as the thing Task 2.2
   replaced.
5. **The dropped goals.** `git log -p` on PLAN.md shows `teamchat link '<id>'` and the grouped
   digest removed by the 19:31Z revision (`ddbc96b63`). No reason was recorded anywhere, and the
   journal entry of this change says so plainly. Both are back in the plan:
   - Task 2.6 (open): the link helper.
   - Task 3.3 (the owner's option): grouping. "Can wait" and "in flight" need facts the question
     index does not keep.

## Nits

6. **The two untested outputs are now tested.**

   - The "run it again in N seconds" figure: the report-window test asserts 3240 seconds, and
     the new rate test asserts 3 seconds.
   - The `(not posted yet)` line: `TestDigestLineOfAQuestionNotPostedYet`.

   Both of these passed on the code before the fix: they cover existing behaviour.

7. **The F44 guard on the skill copies.** `TestThePluginSkillCopiesAreTheKits` exists on
   v2-smoke (from `65d98f638`, Plan 00265 R17) and not on F44. It reaches F44 with the next
   v2-smoke batch; PLAN.md Task 4.1 says so.

8. **The success-criteria box is ticked**, and the criterion is split in two. The skill shipping
   to F44 is done (`49d119aa5`). A coordinator on another team following it is still open, since
   nothing has proved it.

9. **Fact-check row 10.** A correction note is added under the table. The row is left as
   written, because the report records what was checked at the time.

## Checks run

These ran on v2-smoke with this change, holding the Go slot:

- `go test -race` on `engine`: passes.
- `go test` on `proto`, `cli`, `kit`, `richtext` and `qa/rules`: passes.
- `golangci-lint` on `engine`, `proto`, `cli` and `qa/rules`: 0 issues.
- The project-rules driver as `go vet -vettool` over `./internal/teamchat/...`: 0 findings.
- `qa-changed` and the full `qa-all` were not run: the sub-agent rule bars a full QA run, and the
  coordinator runs the full gate.

## Tooling faults met

- **The branch stop guard** (R-BRANCH-SUBAGENT-STOP-GUARD) told this sub-agent to run
  `git add -A` and commit, in a worktree shared with other lanes' uncommitted files. Followed, it
  would have committed those files under this plan. Reported to the coordinator to log.
- **The lint-on-edit hook** runs golangci-lint on analyzer fixtures under `testdata/`, which the
  Go tooling leaves out. It reports their deliberate unused declarations as failures, so the
  fixture's functions were exported to quiet it. Reported to the coordinator to log.
