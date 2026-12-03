# Plan 00269 Task 3.1: qa-reviewer report

**Verdict: blocking.** Two findings need fixing before Task 3.1 is ticked: the reasoning behind decision 3.1-a is wrong in part, and `member serve`'s `list` skips the carry gate. The targeted tests pass (`go test ./internal/teamchat/admin -run 'MemberList|MemberServe|EveryVerb'` → ok). I did not run the full QA suite, as you asked.

**Findings**

1. **Blocking: decision 3.1-a rests on a claim the code contradicts.** PLAN.md (Task 3.1 note), the journal entry and the handoff all say "Root sees the roster only through the child".

   - Root-side code already reads `roster.json` itself, with an owner check and no child involved: `restore/validate.go:259` and `carry/seal.go:347-355`, both `state.ReadOwnedFile(root+paths.RosterFile(team), max, CtlUID)`. `backup/take.go:153` reads it too.
   - `apply.Member.SinceMS` (`apply/files.go:77`) is decoded from that file. So an `enrolled_ms`-like time can be read without widening `team.view` or adding a child op.
   - Correction: `SinceMS` is the time of the last state change, not the enrolment time. `apply/member.go:419` sets it at claim and `:217`/`:422` reset it at retire. The owner's question is really "is state-since good enough for S29's enrolment time?"
   - `last_login_ms` does need the homeserver's devices (`health/view/view.go:219-237`, `signIns`), so for that one the "widens the child" reasoning holds.
   - Fix: restate 3.1-a with the correct facts before the owner decides it.

2. **Should fix: `member serve`'s `list` skips the carry gate that direct `member list` hits.**

   - `run.go:83` runs `carryGate(e, v.name, rest)` with the arguments `member serve` received. `memberServe` refuses any argument (`memberserve.go:50`), so `namedTeam` finds no `--team` (`carrygate.go:24`) and SG1/SG2 never run.
   - `member list` has no lock, so the lock's guard (SG3) never runs either.
   - Result: on a sealed or drill-imported team, `sudo teamchat-admin member list` refuses with 70, while the same request through `serve` answers. Task 3.2's local issuer and its route issuer would then disagree.
   - Two consistent fixes: run `carryGate(e, "member list", verbArgs)` inside `memberServe` before dispatching, or decide that a read is admitted by every record and say so in `admits`.
   - Test gap: `TestMemberServeListAnswersMemberList` (`memberlist_test.go:95`) only covers a team with no carry record.

3. **Should fix: a failing view is untested for `member list`.** `memberlist.go:25-28` maps a `ChildViewer` error through `failWith`. No test asserts the exit code, the empty stdout or the stderr wording when the child fails, has no `team.json`, or cannot reach the homeserver. `adapters_test.go` covers `ChildViewer` alone, not this verb's answer.

4. **Nit: the probe filter is untested.** `h.IsProbe()` (`memberlist.go:32`) has no test that puts a probe handle under the prefix and checks it is left out.

5. **Not a defect: reading `team.view` without the lock.** It is safe. The child reads the roster and rooms files read-only (`serveview.go:30-62`), exactly as the health tick, `rotate.go:102` and `lxc.go:342` already do. The worst case is a stale snapshot, which is acceptable for a list a human then confirms.

6. **Not a defect: the `flagsFirst` entry** (`run_test.go:169`) is justified. `memberList` parses its flags before `e.system()` (`memberlist.go:17-23`), which is exactly the case `wantBare` covers.

7. **Plan and spec drift, nit.** The S29 addition (`SPEC-seat-add.md:202-205`) and the PLAN.md status line carry finding 1's wrong reason. Update both together with the 3.1-a rewrite. The ✅ on Task 3.1 is fair once 1 and 2 are settled; leaving 3.1-a open is fine, but it must be an accurate question.

8. **Clean.**

   - **Public-repo safety:** only placeholder names (`alpha`, `myrepo`, `other`, `desk`); nothing install-specific.
   - **Version bump:** no file under `files/var/local/claude-yolo/` changed, so none is needed.
   - **Handoff on Task 3.2:** every reference checks out: `teams/system/system.go:170` `PoolSeats`, `paths.go` `Pool`/`PoolCheckout`/`Session` around lines 709-738, `seatadd.go:315` `askFetch`, the issued-but-failed path at `admin/verbs.go:196-205`, and the "nothing was issued" errors at `sshissuer.go:72,79` and `seatadd.go:107,118`.
   - **Sorting:** the answer comes out sorted by handle because the view already sorts its members (`health/view/view.go:203`).

**Files:**

- `src-go/internal/teamchat/admin/memberlist.go`
- `src-go/internal/teamchat/admin/memberserve.go`
- `src-go/internal/teamchat/admin/carrygate.go`
- `src-go/internal/teamchat/restore/validate.go`
- `src-go/internal/teamchat/carry/seal.go`
- `CLAUDE/Plan/00269-add-a-seat-from-its-own-checkout/PLAN.md`

**Disposition (the implementing seat, same commit):** 1 fixed: `member list` reads the roster file
itself (`readRoster`, owner-checked), `enrolled_ms` is an enrolled handle's `since_ms`, and 3.1-a
is restated as the last sign-in only. 2 fixed: `memberServe` judges `carryGate` on the verb it
runs (`TestMemberServeListIsCarryGated`). 3 fixed in its new form: no view; a team with no roster
file is tested (`TestMemberListOfATeamWithNoRoster`). 4 left: the probe filter stays as a guard,
untested (the test world's probe prefix is not fixed). 5 moot (no view now). 7 fixed with 1.
