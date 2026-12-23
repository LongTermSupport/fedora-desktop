Written by the landing seat from the qa-reviewer's reply (the reviewer is read-only). The
coordinator's addendum is at the end.

## QA review: merge d273873a1 (v2-smoke 6cc445ada merged into F44 370846803; merge base e67e28d72)

**Verdict: FIX-BEFORE-MERGE.** I found no lost change from either line. But the merged tree fails three Go tests and the bash-limits gate. None of these four failures happens on either parent alone; the merge caused them.

### How I checked for losses

- **Conflicted files:** I listed all 99 from `git show --remerge-diff --name-only d273873a1`. For each one, and for each side, I took the lines that side added since the merge base and checked whether they appear in the merge result.
- **F44 commits:** for every F44 commit after eed98ea2a, I took the lines it added that still exist at F44's tip and checked whether they appear in the result.
- **v2 commits:** I ran the same check for every v2 commit.
- **Every missing line I chased fell into one of these explained groups:**
  - F44's Nov 26 "batch" commits are copies of v2 work that v2 later rewrote. For example, v2 commit 57171c034 moved 00266's Phase C detail into supporting docs on purpose.
  - Text that was reflowed or reworded, with the content kept. Examples: coordinator.txt R44 phrases, the widthtable header, the GoProjectRules table (every `project_*` rule name survives), and the multipart rule (count 81, `MultipartSendUnchecked` registered).
  - `questionsNotes` now lives once, in `cli/statusnotes.go:52`.
  - Version lines.
  - Decisions the merge commit message names: ccc, the self-front refusal, and dropping R79 and 00257 from the queue.
- **Spot checks that came out clean:**
  - Lightning: `lightning_diagnostics`, the `watch` verb and `lightning_look_from` are all present. `newSettings` (look.go:264) writes both the composer key and the spaces-rail key.
  - Launcher refusal at lines 188-196: it refuses all 16 flags, including `--token-usage` and the checkout flags.
  - 00279 took F44's blob, which is the later state.
  - 00277 and 00281: v2's active copies were earlier states. All three v2 journal entries are present under `Completed/`, and so is the fact-check report.
  - Plan README rows are consistent.
  - meta-deploy.list keeps F44's queue plus v2's photography (two-pass), devtools and git-configure entries. The duplicate photography line is v2's deliberate idempotence proof (314a33e90).
  - Changelog: no heading and no body line from either side is missing.
  - Versions agree: launcher `3.124.320` (line 17), `REQUIRED_CONTAINER_VERSION="2.84.320"` (line 110), Dockerfile `LABEL claude-yolo-version="2.84.320"` (line 110), changelog top entry `## 3.124.320 — container 2.84.320`.
  - QA.md's info-flags row lists all six flags, and `test-ccy-info-flags.bash` (lines 222 and 230) tests all six.

### Must fix (all four fail on the merged tree)

1. **`go test ./internal/sessions` fails** at `src-go/internal/sessions/restore_test.go:457`, in `TestACheckoutWithoutTheSupervisorIsRestoredWithoutSupervise`.
   - The test comes from F44's be5921fa2 and expects the dry run to print the replayed command line, `...: /launch/ccy --supervise --resume <id>`.
   - v2's R89/R90 work (3f837cf51, 11d769b85) changed the dry run to plain words, `would start ccy-asked in <dir>, resuming its conversation.`.
   - The two changes merged with no conflict, so the stale test got through. F44's intent is lost as a check: nothing now shows that `ccy-asked` keeps `--supervise` and `ccy-bare` gets none. The manifest test, `TestTheManifestSaysSupervisedOnlyWhereTheRestoreSupervises`, still passes.
   - Fix: rewrite the test to assert the arguments of a real restore's launch, not the dry-run text.
2. **`go test ./internal/teamchat/member/kit` fails `TestTheSkillIsShortAndInOrder`.** The merged `skill.txt` is 8706 bytes against an 8192 cap.
   - F44's copy is 8178 bytes and v2's is 8190, so each fits alone; the merge holds both paragraphs (handoff item 4).
   - The deployed copy, `files/opt/claude-yolo/optional/teamchat/plugin/teamchat/skills/teamchat/SKILL.md`, has to be cut the same way.
3. **The same kit package fails `TestTheCoordinatorSkillNamesWhatTheBinaryHas`.** The merged `coordinator.txt` is 27120 bytes against a 24576 cap.
   - F44's copy is 24310 bytes and v2's is 16977, so again each fits alone.
   - Cut the text; do not raise the cap.
   - Both kit cuts change the image, so they need a CCY and container version bump.
4. **`scripts/qa-bash-limits.bash` is red:** `files/var/local/claude-yolo/claude-yolo: under its allowlist record (code lines 2670 < 2680, statements 2610 < 2621): tighten the record`.
   - The record at `scripts/bash-limits.allowlist` ("smaller of the two") must be lowered to 2670/12/2610.
   - Run `qa-bash-limits.bash` again after that: lowering the launcher's record may not be the only change it reports.

### Lesser notes

- **`scripts/test-ccy-token-handoff.bash`:** a leftover from joining the two sides.
  - `SELF_GUARD` is read twice, at lines 617-619 and again at 622-624.
  - F44's `FRONT_QUESTIONS` (line 621) still holds only three flags, for the "three questions, once each" count check (lines 630-631). v2's comment above it says `selfcall_test.go` owns that list.
  - The suite passes (140 passed, 0 failed), but the duplicate should go and the three-flag count should be checked against that comment.
- **`src-go/internal/ccylaunch/selfcall_test.go`:** the fixtures in `TestScanFrontReadsEveryForm` took v2's flag set. F44's `--read-launch-config`, `--check-network` and `--list-containers` forms are no longer exercised there. The scanner is the same code, so the coverage is equivalent, but say so in the plan.
- **`docs/ccy-changelog.md` ordering:** the F44 entries (3.124.86 to 3.124.260) sit above the v2 entries (3.124.255 and down to 3.124.166), so the section is not in version order. Nothing is lost.

### Checked and clean

- **Losses:** none found on either side, apart from the stale test intent in item 1.
- **Version bumps:** launcher, `REQUIRED_CONTAINER_VERSION`, Dockerfile label and changelog all agree.
- **Plan handling:** 00277 and 00281 are in `Completed/` with v2's journal entries; the README index is consistent.
- **Not done:** I did not run a full sweep for install-specific names. The private-names Go tests pass.

### Mechanical gates

- **Go tests:** `go test ./...` in `src-go` has the three failures above; everything else passes. In `src-go/qa`, `rules` and `privatenames` pass.
- **ccy suites, all green:** `test-ccy-token-handoff` (140/0), `test-ccy-info-flags` (115/0), `test-ccy-teams` and `test-ccy-network-disconnect`.
- **`qa-bash-limits.bash`:** red (item 4).
- **Not run:** `qa-all.bash` (a sub-agent may not run the full suite) and `plan-qa --sweep`. The worktree was not checked by either. The coordinator should run them, or CI on the `ci/` branch will.

## Addendum (landing seat, after the review)

- **One loss of form the review missed:** `coordinator.txt` held the section "Status digests to
  the human" twice. Both lines added it independently since the merge base (F44 with the
  three-part shape and "split only at line ends", v2 with `teamchat permalink`); the merge kept
  both copies, which is what put the skill 2.5 KB over its cap. Now one section: F44's shape and
  size rules, v2's permalink line. `TestNoSkillHeadingAppearsTwice` (kit) is red on the merge
  commit's text and green now.
- **Fixed on top:** items 1-4 above; the token-handoff duplicate `SELF_GUARD`; the
  `project_goroutine_end` finding in v2's `trusted_real_test.go` (F44's rule, v2's code); the
  hook-handler rule `hook-path-resolved-against-cwd` in v2's `hooks_path.py` (CI found it).
- **test-ccy-teams-command.bash (red on v2, green on F44):** v2's Plan 00266 review moved finding
  a directory's repository from git into gitx (`within`, a walk upward for `.git`), which did not
  honour `GIT_CEILING_DIRECTORIES`. The suite fences its scratch tree, which sits inside the
  checkout's `untracked/`, with that variable; so its "not a project" directory was found to be the
  real checkout, the picker offered to create a team for it, and the unscripted question cancelled
  every picker case. gitx now stops at a ceiling as git does (`TestTheSearchUpwardStopsAtACeiling`).
- **test-ccy-env-local-dist.bash (red on v2):** v2's Plan 00266 A.1-A.3 changed the front's words
  for a dist that is a directory ("is a directory, not a regular file, so no approval can cover what
  it reads"); the check still wanted "is not a regular file". F44's copy of the check looks for
  other words. The check now wants the current ones.
- **A race the local runs met:** gitx's walk of the git directory failed when a git beside it
  removed a temporary entry mid-walk (`git show --remerge-diff`'s object directory); an entry that
  vanished is now passed over, any other error still fails (`TestTheGitDirWalkPassesOverAnEntryThatVanished`).
  No detector can express "a walk over a tree another process writes" in general; the other
  `filepath.WalkDir` callers walk trees no git writes and were not changed.
