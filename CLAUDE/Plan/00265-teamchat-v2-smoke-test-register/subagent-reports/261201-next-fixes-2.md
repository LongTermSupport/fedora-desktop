# Next fixes 2, 1 Dec: R8 U5, R43, R93

This batch continues [261201-next-fixes.md](261201-next-fixes.md), which ended "Left: R8 U5, then
R43". It also takes in that report's A 13.3 finding as R93. Each item's decision and its Defence
Before Fix outcome are in its REGISTER entry.

| Item      | Commit    | Versions                          | Outcome                                                                                                                                                                                                                    |
| --------- | --------- | --------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| R8 U5     | 00d9108ab | none                              | Decided not built. The procedure's path and sha256 in `whoami --json` would have no reader, and adding them would change two versioned contracts (`whoami`'s and `status.json`'s). The entry says when to reopen.          |
| R43       | 00d9108ab | none                              | Needs the owner. Back-merge `8a3b4af01` still blocks. Every fix narrows the merge-commit gate, and that is the owner's call. Options (a) keep, (b) allowlist that one merge, (c) CI skips back-merges; (b) is recommended. |
| R93 (1)   | fcdd42ed4 | ccy 3.124.162, container 2.84.138 | The coordinator role line of the membership notice now names `teamchat questions --team <t>` for the human posts made while the coordinator changed. A 13.3 is aligned.                                                    |
| R93 (2,3) | 7e54cfc00 | ccy 3.124.163, container 2.84.139 | QX1's ready line is said once, when the promoted coordinator's questions room is ready. The coordinator skill's Handover section gains the step. SPEC-n3f section 6.1 is now complete.                                     |

U5 and R43 share one commit, because both are plan-only decisions in the same two files.

## The A 13.3 finding (R93)

The finding was confirmed. Plan 00209 decided OW4 (a): a new coordinator is not delivered the
human posts made in the questions room during a handover, and it is told three times to run
`teamchat questions`. Those three texts are SPEC-n3f section 6.1. None was built. Plan 00209
listed them under n3f-e, but R0's step 8 covered only the member skill. `questions_handover`
was set and cleared, and nothing read it. All three are now built. Plan 00209's `BUILT-n3.md`
note is updated.

## Defence Before Fix

- **R93:** the class is "a text a spec fixes word for word that no code renders". It lives in
  plan prose. A `go/analysis` rule cannot read that, and a rule over plan files would break
  when a plan moves to `Completed/`. So there is no rule. SPEC-n3f's word-for-word texts were
  swept by hand: QX3's line was built; the three in 6.1 were not, and are now.
- **U5, R43:** no defect was fixed, so there is no class.

## Verification

- **Red first.** The proto tests were seen red in a detached worktree (`untracked/scratch/wt-n265b`),
  then green. The hooktext, engine, link and kit tests were seen red in this checkout once
  fix271r's work had landed.
- **Full suite.** `go test ./internal/teamchat/...` passed: 81 packages.
- **Static checks.** `go vet` with the project-rules driver and golangci-lint are clean on every
  changed package.
- **Commit hook.** The pre-commit hook passed on each commit's index. `qa-changed.bash` was not
  run; CI's diff QA judges the branch.

## Deploy

`CLAUDE/Plan/meta-deploy.list` notes both R93 commits under the queued `play-claude-yolo.yml`
run. The live check: promote a running seat, read the second sentence of its notice, then read
the ready line once at the first prompt after its index is built.
