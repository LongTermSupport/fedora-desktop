# Conformance review 5: slice 2 (Ansible), `probe-exit-read-as-answer`

Reviewed against specification sections 3, 4, 7 and 8, at final commit `ad60f06ff`. Slice 1 (Go) is not re-reviewed. This round checks the seven items of review 4 (`-review-4.md`) and the two questions the coordinator put.

## Reproduction (detached worktrees of my own, outside the project directory)

`git checkout --detach` is refused by the hooks daemon here, so each commit has its own worktree made with `git worktree add --detach`.

- **Red at `40d9103b0`:** `./scripts/qa-ansible.bash` exits 1, 18 `probe-exit-read-as-answer` findings. Reproduced.
- **Red after widening, `6b4efc461`:** exit 1, 5 findings. Reproduced.
- **Red for the notify case, `7a1d36995`:** `go test ./ansible/` in `src-go/qa` fails `TestProbeExitReadAsAnswerProvesItselfAgainstTheFlaggedFixture`: 14 finding lines got, 15 wanted; line 158 (the notifying probe) is missing. The red survives as a commit of its own. Reproduced.
- **Green, `e832537e8`:** `go test ./ansible/` passes. Reproduced.
- **Green at `ad60f06ff`:** `./scripts/qa-ansible.bash` exits 0. Its pass line reads "no violation of the 38 checks" and names `probe-exit-read-as-answer` among them, so the rule was loaded. `go test ./ansible/` passes. Reproduced.
- **Not run:** `qa-changed.bash` and `qa-all.bash` (held), `qa-ansible-syntax` (no vault password file in a worktree), `scripts/test-gh-alias-wrappers.bash` (unchanged since review 4, where it passed 51/0). The new task file and the play edits are unchecked by Ansible's own parser. Unverified by me.
- **Quotations:** the clause text quoted in the new passages (clause 3.1 "a second technique that turns up new Instances means a third is owed", the section 4 bullets, clause 3.3 Part B) matches the specification at the path given.

## Verdict

**NOT YET CONFORMANT.** The work reproduces and the record answers six of review 4's seven items. Item 1 (saturation) is not resolved, and the report says so itself. Clause 3.1 does not let the scope be accepted in that state.

## Review 4's items

1. **Saturation: NOT RESOLVED.** Clause 3.1, stopping criterion: "the search is complete when the last technique added found nothing the earlier ones had missed. A second technique that turns up new [Instances] means a third is owed". The third technique (the YAML census of 564 registered results) found 4 new in-class instances. By the same sentence a fourth is owed, and the report concedes "saturation is not shown". The clause has no exception for instances in a part the rule does not check; it speaks of new instances of the class, and the 4 are inside the class sentence. Section 4 does not let the practitioner accept an unsaturated search, and the report refers it to no one. So clause 3.1 requires a further search before the scope is accepted. Finding A.
2. **Ordering of the Scope decision: resolved.** The report states plainly (Scope decision, Ansible part, "When this was decided") that the part followed the sweep and the first fixes, lists the order by commit, and quotes the wrong `gnome-extensions list` sentence as written. It cannot be made true retroactively and is not pretended to be. The departure stands as a recorded departure.
3. **Script form and exact code: resolved on a route, with a condition.** See "The 13 instances".
4. **F7 and F7a behaviour changes: resolved.** `docs/github-multi-account.md` lines 160 to 165 say that `git` is refused when the account check fails (`command git` is the way out), that `git-branch-default` errors outside a repository and when the origin cannot be asked, and what the remaining fallback means. The report's Fixes section carries the same points and the clause 3.4 sentence.
5. **Own-task-read sentence: resolved.** `CLAUDE/QA.md` (probe-exit-read-as-answer) has the sentence, and the rule checks `notify`: red at `7a1d36995`, green at `e832537e8`, both reproduced. The part still a census fact (a later task reading the changed state by another name, `r is changed`) is stated in QA.md as one a later edit can falsify. Accepted.
6. **mokutil streams: resolved by source.** The report read upstream's `src/mokutil.c`; the clone is still under `untracked/` and I checked it: "EFI variables are not supported on this system" and "This system doesn't support Secure Boot" go to stderr; "SecureBoot enabled" and "SecureBoot disabled" go to stdout. The `failed_when` reads the state from stdout on exit 0 and the two phrases from stderr otherwise, which matches. No real mokutil was run (none here, no EFI firmware), so this is source evidence, not a run. Accepted as the best available.
7. **Lesser items: resolved.** The best-effort enable in the remote-desktop play, the silent photography advisory, the `md5sum | cut` fault and the unrun syntax gate are listed under Decisions, item 5. The counts add up (34 Ansible: 21 caught, 13 unseen; 59 across languages, 41 fixed).

## The 13 instances the rule cannot see

- **The 10 script-form instances: recorded on a route section 4 allows, conditionally.** The route is staged delivery, not an owner decision: section 4 permits a remediation "delivered across several changes where the volume warrants it, provided the [Rule] does not become [Blocking] until every [Instance] is fixed", and all 10 are fixed. Where the class's bounds sit and which detector expresses it are the practitioner's decisions, so no owner referral was owed for choosing a shell rule that reaches play-embedded scripts. The scope is written in `CLAUDE/QA.md` ("The script form is slice 3's rule") with the 10 listed, matching the report (review 4's nine plus the VBoxManage case). Two limits: the direction is the coordinator's, not the owner's, and the rule does not exist yet. Until slice 3's rule lands and its review confirms it reaches shell in `shell:` and `command:` blocks and in `template`/`copy` `content`, these 10 have no detector. If slice 3 does not reach them, section 4's bullet on a rule narrower than the search showed applies and the matter goes to the owner. That is the condition (finding C).
- **The 3 exact-code instances (`ps`, two `firewall-cmd --query-*`): recorded on a route section 4 allows.** Decisions, item 2 quotes the bullet ("Leaving a [Rule] narrower than an independent search under clause 3.1 showed it should be, where the reason is that the wider check is harder to build without [False positives]..."), gives the count (3 found, 3 fixed, 0 remaining), says what stopped the wider rule (it needs each program's exit table and the carrier) and that it is not a toolchain gap. The same item covers the custom-`failed_when` part, with the reason (a wider check would report the five probes whose `failed_when` is the fix itself). The referral is pending: no owner answer is recorded (finding B).

## Findings

**A. The independent search is not saturated (clause 3.1, stopping criterion; clause 3.4 refers back to it).** Work and report. Blocks conformance.
- The third technique turned up 4 new in-class instances, so a fourth is owed. The report writes "a fourth would be owed, and saturation is not shown", then leaves it there. That is an honest record of a non-conforming state, not a discharge.
- Its reason for stopping is that the 4 sit in parts the Ansible rule does not check. That is a reason the rule need not widen for them, not a reason the search is complete: the search is what tests whether those parts hold more.
- The third technique ran after the rule, the sweep and the fixes, and by the practitioner, not the independent searcher. Clause 3.1 asks for techniques "chosen before the [Rule] is run against the codebase". The first two Ansible techniques carry the same departure, which the report names.
- The census script is "kept under `untracked/`, not committed", so its 564-result listing cannot be re-run from the commits. Commit its output (the register listing and the flagged rows) or the script.
- Resolve: run a fourth technique that would miss different things from the three so far, and record what each of the four found that the others could not have checked. Candidates: reading each external program's exit table for every command task with an exact-code or custom `failed_when` (where the 4 came from), and reading `rescue:` and `block` shapes and `until`/`retries` loops that treat failure as the answer. If it finds nothing new, the search is done; if it finds more, a fifth is owed. My own spot search of other spellings (stdout compared with `''`, `stdout_lines` length, `|| echo` or `|| true` after a probe) found nothing new in the tree. It is not a substitute for the technique.

**B. The exact-code and custom-`failed_when` referral has no owner answer, yet the narrower rule is blocking (section 4, "What to do whilst waiting"; clause 3.1 table: "whether the Rule stays narrower than the search showed").** Report and work. Medium.
- The Go rule is held out of `rules.All()` pending the owner. The Ansible rule is blocking and narrower than the class with the question open. All instances are fixed, so no known instance is left, but "the Class left partly undefended" is the owner's decision and the report does not say it has been taken.
- Resolve: the coordinator puts Decisions item 2 to the owner and lands the Ansible rule with the answer, or the report records that it lands with the referral open and that this is the coordinator's call.

**C. The script-form route rests on a rule not yet built (clause 3.1 step 3; section 4).** Report. Low, conditional on slice 3.
- Keep the dependency visible: slice 3's review must check, case by case, that its rule fires on the 10 shapes in the plays, including the generated bash in `copy`/`template` content. Without that, slice 2's record would claim a defence that does not exist.

**D. Unverified by this review (section 7, reproduction).** `qa-ansible-syntax`, `qa-changed.bash` and the new task file `tasks/gnome-shell-extension-live-enabled.yml` have not been through Ansible's own parser. The report says so. GitHub CI on the merge commit is the check.

## What would resolve it

Finding A: a fourth technique and its record, with the census output committed. Finding B: the owner's answer, or an explicit statement of how the referral stays open at merge. Findings C and D carry forward to slice 3's review and to CI.
