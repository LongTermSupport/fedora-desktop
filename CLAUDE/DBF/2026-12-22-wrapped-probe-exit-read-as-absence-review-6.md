# Conformance review 6: slice 2 (Ansible), `probe-exit-read-as-answer`

Reviewed against specification sections 3, 4, 7 and 8, at `c978f1632` (red) and `39322b991` (final). Slice 1 (Go) is not re-reviewed. I used detached worktrees of my own and removed them afterwards. I made no commits, branches or edits.

## Verdict

**CONFORMANT**, with three recorded limits. Finding 1 is a limit of the record. Finding 2 is a limit of the census. Finding 3 is carried forward. None of them blocks. The one thing that came close to blocking is that the census test is not a clause 3.1 technique, and I explain why that does not decide the matter.

## Reproduction

- **Red at `c978f1632`:** `go test ./ansible/` in `src-go/qa` fails.
  - Only `TestProbeCensusClassifiesEveryRegisterAndReadOfTheFixture` fails.
  - It reports `unclassified: tasks/probe.yml:fresh_probe	command	off	tasks/probe.yml	rc	1`.
  - The tree test passes at that commit. Reproduced.
- **Green at `39322b991`:** all three census tests pass.
  - They are the tree test, the failure-kinds test and the fixture test.
  - `./scripts/qa-ansible.bash` exits 0.
  - Its pass line names `probe-exit-read-as-answer` among the 38 checks, so the rule was loaded. Reproduced.
- **Not run:** `qa-changed.bash`, `qa-all.bash` and the syntax gate. The coordinator held the first two. The syntax gate has no vault password file in a worktree. Anything resting on them is unverified by me.
- **Quotations:** the section 4 bullet quoted in Decisions item 2 is verbatim, matching specification lines 788 to 791.

## Does the committed census meet clause 3.1 in place of a fourth technique?

It does not, as a technique, but the record as a whole reaches saturation.

**What the specification says against it:**

- Clause 3.1 says "A clean run of the [Rule] is therefore not evidence of saturation", and "the [Rule] itself is never one of the techniques". It also says a technique must "exist unchanged had the [Rule] never been written".
- The census test is a permanent check built after the rule and the sweep. At the commit that adds it, its listing equals the tree because the listing was generated from the tree. A green tree test therefore carries no evidence about saturation.
- Its value is forward-looking. That belongs to clause 3.5 (permanence), not clause 3.1 (search).
- It is also a net on enumeration only. The four instances in review 5 were found by reading each probe's `failed_when` and the program's exit table, which is classification.

**What supports it:**

- The stopping criterion is "the last technique added found nothing the earlier ones had missed". The record has a fourth pass: a text-level semgrep read-match over the same trees and the `.j2` templates. It matched 1085 reads and found nothing new.
- The earlier census was re-read against the test and agreed on every register. Six read counts differed, each by one, from a duplicate `register:` line.
- That pass does not invoke the rule and would exist had the rule never been written.
- It fails on independence in part. It shares the census's register-name universe, and it tests enumeration, not verdicts.
- I covered that residue myself:
  - There is no `ignore_errors` or `ignore_unreachable` in `playbooks/`, `tasks/`, `vars/` or `environment/`.
  - The 8 `rescue:` sections are as the report states. Seven end in `ansible.builtin.fail` within a few lines. In `tasks/nvidia-boot-image.yml` the `fail` comes 13 lines in; I did not read the tasks before it.
  - There is no `roles/` directory.
  - No register sits in the tracked YAML outside the four trees, other than plan scaffolding, fixtures and `host_vars/`.
- So the population the census enumerates is effectively complete for this class.

**Judgement.** I accept saturation on the cross-check plus the finite, fully enumerated population. I do not accept "saturation by construction" as the report's wording. The report should say the saturation rests on the one-time cross-check, and the census holds it afterwards. See finding 1.

## Listing sample

I read about 30 rows against the plays.

- **All 40 `fixed` rows:** each in-class row matches a recorded finding or fix. Examples are A1 to A8, A10 to A12, F1 to F3, the host-health read-back, and the three exact-code probes (`ps`, two `firewall-cmd --query-*`).
- **`out` rows read against source (about 25):**
  - exact code: `self_update_safe_dirs`, `playwright_container_probe`, `lxc_firewalld_active`;
  - custom `failed_when`: `_nm_set`, `evdi_src_owner`, `darktable_final`, `chrome_key_state`, `tc_lxc_present`, `vm_test_manifest_check`, `vm_test_session_uri`;
  - version and boot probes: `nvidia_boot_floor`, `gitleaks_installed`;
  - probe-then-fail: `imgpaste_webp_probe`, `unifi_running_before`, `podman_running_containers`, `flatpak_installed_probe`;
  - no read outside its own task: `_warp_dereg`, `_warp_disconnect`, `enable_result`.
- Each one holds. The rc sets match the programs' own exit tables, or the `failed_when` validates the printed answer, or a `fail` or `assert` follows.
- `nvidia_boot_floor` is the one judgement call. Exit 1 means "under the floor, or `/boot` cannot be judged", and both hold the kernel back. That is cautious, and it was already on the record from earlier rounds.
- I found no row marked `out` that is in the class.

## Review 5 findings

- **A (saturation): resolved**, with finding 1 below. The fourth pass is recorded, found nothing new, and the census output is committed, which review 5 asked for.
- **B (exact-code referral with no owner answer): resolved as a record.**
  - Decisions item 2 quotes the section 4 bullet verbatim and gives the count: 3 found, 3 fixed, 0 remaining.
  - It says what stopped the wider rule and how the referral stays open at merge. It is on the owner's readiness list, and landing with it open is "the coordinator's call, not the owner's answer".
  - No Part B sentence can be written for this part, since 3 real instances were found there. A referral is therefore the right route, not a relabel. The owner's answer is still pending, and that is honest.
- **C (script form rests on slice 3):** unchanged and still conditional. Slice 3's review must show its rule fires on the 10 shapes, including generated bash in `copy` and `template` content.
- **D (syntax gate, Ansible's own parser): resolved as a record.**
  - The CI job is named: matrix job `QA (<scope>, rest)`, via `qa-changed --except go,unit-tests`, with a placeholder vault password.
  - The limit is recorded: `include_tasks` bodies are not loaded by `--syntax-check`. I could not run the gate here, so this stays unverified by me. The first host run is the first time Ansible parses those three files.

## The routing gap

**This is not a conformance defect.** Section 8's opening is explicit: "Continuous integration, git hooks, branch policy, review process and release management are out of scope." Clause 3.5 asks for the rule to be "in the checks the project runs to accept changes" and to fail.

- The rule meets that. `qa-ansible.bash` runs in every diff run, and I saw it green here.
- The census is an added net, not the rule. It runs in every full run and whenever `src-go/qa` changes.
- The report discloses the gap openly, with the attempt and why it was withdrawn.

**What the gap does cost** is the strength of the report's claim "no registered result … can be in the tree unjudged". That holds only at a full run, such as a release. See finding 2.

## Findings

1. **The saturation wording overstates what the census proves (clause 3.1, the clean-run sentence; report only). Low.**
   - "Saturation by construction" and "from now on the test holds the tree to its listing" read as if the green test is evidence of saturation.
   - It is not. The listing was generated from the tree, so it matches by construction.
   - The saturation evidence is the one-time semgrep and re-read cross-check. That check shares the register-name universe with the census and tests enumeration, not verdicts.
   - The semgrep rule is not committed, so the cross-check cannot be re-run from the commits.
   - Resolve: reword so the saturation rests on the cross-check, and the census is the permanence net under clause 3.5. Optionally commit the semgrep rule or its match list.
2. **The play-only diff gap weakens the census's forward guarantee (clause 3.5, in practice; work and report). Low.**
   - A new probe added by a play-only change meets its listing only at the next full run.
   - Resolve: carry the routing gap as a logged issue or plan, not only as a note to the coordinator. The report says it is "reported to the coordinator to log"; I could not see an issue number.
3. **The census does not model `rescue:`, `until` or an unregistered failure path (clause 3.1, population; work). Low.**
   - Today there are none that swallow a failure: the 8 `rescue:` sections end in `fail`, and the trees have no `ignore_errors`.
   - A future `rescue:` that does not re-fail, or an `ignore_errors` task, would not appear in the listing, and the rule does not see it either.
   - The report states this for `rescue:`. It does not say it for `ignore_errors`, and a rule or census row for it would close it.
   - Resolve: record it as a known limit, or add a census check for `rescue:` and `ignore_errors` in a later change.

## Carried forward

- The owner's answer on the exact-code and custom-`failed_when` parts.
- Slice 3's review of the 10 script-form instances.
- GitHub CI on the merge commit, as the check for Ansible's own parser.
