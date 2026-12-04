# QA review of Task 8.1 (qa-reviewer, ci/267-page-caps at d38b2b22d)

Verdict: BLOCK. The reviewer's reply, kept as given, with what was done about each finding.

1. **Blocking**: the no-times `gap:` line named `history ... --since TIME`, which
   `member/kit`'s `TestEveryAgentTextCommandParses` refuses (`--since` takes a time).
   Fixed: the line now reads "the coordinator reads them by a time window (--since) of
   teamchat history --team <team>", whose command parses; goldens and the A 13 row updated.
2. **Blocking**: `engine` `TestAFailedProofWriteIsProvenByTheNextRound` failed 3 of 3 at the
   branch tip; `proof_test.go` is not in the diff. Not reproduced: after the review fixes it
   passed 3 of 3 (`-count=3`) in this worktree; CI's run of the engine package is the record.
3. **Should fix**: a gap with no floor could advise `--since 0`. Fixed in the correctness
   review round (`gapSpan` gives no times then; `TestTheGapSpan`).
4. **Should fix**: REGISTER.md (R94 entry) and BUILT-n3.md still described the removed
   behaviour. Fixed: each now says what Task 8.1 superseded.
5. **Should fix**: Tuwunel's honouring of `senders` is unverified. Not fixable here (no Tuwunel
   binary); it stays an owner question in PLAN.md, with the check in `matrix/tuwunel_test.go`.

Checked clean by the reviewer: version bumps, the rule's catalogue entry and doc line, PLAN.md
and the journal, Defence Before Fix (fixture and tree red, then green), tests on the real path,
public-repo safety.
