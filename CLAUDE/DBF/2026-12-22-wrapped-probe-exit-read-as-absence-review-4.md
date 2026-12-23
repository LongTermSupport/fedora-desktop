# Conformance review 4: slice 2 (Ansible), `probe-exit-read-as-answer`

Reviewed against specification sections 3, 4, 7 and 8, at final commit `c70ff5e40`. Slice 1 (Go) is not re-reviewed.

## Reproduction (my own detached worktree, removed afterwards)

- **Red at `40d9103b0`:** `./scripts/qa-ansible.bash` exits 1 with 18 `probe-exit-read-as-answer` findings, the sites the report lists. Reproduced.
- **Red after widening, `6b4efc461`:** exit 1 with 5 findings: `play-remote-desktop-toggle.yml:129`, `play-speech-to-text.yml:970`, `play-displaylink.yml:171`, `play-nvidia.yml:299` and the secure-boot MOK task file at line 21 (F1). The withdrawn exclusion and the output-only form fire before any of their sites was fixed. Reproduced.
- **Green at `c70ff5e40`:** `./scripts/qa-ansible.bash` exits 0; its pass line names `probe-exit-read-as-answer` among the 38 checks, so the rule was loaded. `go test ./ansible/` in `src-go/qa` passes. Reproduced.
- **Blocking:** a finding is an ERROR and exits 1. `scripts/qa-gates.tsv` has `stage ansible scripts/qa-ansible.bash` (so `qa-all` runs it) and `qa-routing.tsv` routes `src-go/qa/ansible/*` to `ansible-patterns`. `qa-changed` and the syntax gate were not run (held; the syntax gate cannot run in a worktree), so the claim that `qa-changed` runs it for a YAML change is unverified.
- **Behaviour tests:** `scripts/test-gh-alias-wrappers.bash` at the final commit: 51 passed, 0 failed. The final test file against the `6b4efc461` play: 46 passed, 5 failed (the git() wrapper and git-branch-default checks). F7 and F7a red-to-green reproduced.
- **Quotations:** the clause text quoted (3.1 step 3, 3.3 Part B, section 4 bullets) matches the specification verbatim, checked by script. No finding against 3.1 on that ground.

## Verdict

The work (rule, proof, fixes) reproduces and is sound. The remediation is **not yet fully conformant**: findings 1 to 3 are departures from the method. The report records the first honestly, but they stand.

## Findings, by severity

1. **The independent search was not saturated, and ran after the rule and the first fixes (clause 3.1 step 2 and the stopping criterion; clause 3.4).** Work and report.
   - The first Ansible search (A1-A14) was the practitioner's own, after the Go rule. The independent searcher ran after the rule was written, narrowed, widened and its sites fixed. The report names this departure.
   - That search then found instances the first technique and the rule missed (F1, F2, F3, F6, F7, F7a). Clause 3.1: "a second technique that turns up new Instances means a third is owed". No third technique is recorded after the widening, and the report does not claim saturation.
   - Resolve: run a third independent technique over the tree as it now stands (for example the idiom in other spellings: a pipe into grep -q, an or-true tail, stdout compared with the empty string, stdout_lines length, each searched), record what it finds, or state plainly that saturation was not shown.

2. **The Ansible Scope decision followed the sweep and the first fixes (clause 3.1 step 5; clause 3.3 Part B).** Report.
   - The Go Scope decision says it was written before the sweep. The Ansible part says only "as of `470d58988`"; the report commit `5b933e9fa` is after the fixes `aa1dcca64`, and the narrowing commit `272cbfa40` applied the narrowings before any sentence was recorded. One of those sentences (the `gnome-extensions list` exclusion) was wrong, which is the harm the ordering exists to prevent.
   - Resolve: state in the report that the Ansible Scope decision followed the sweep and first fixes, and which sentences were reasoned only afterwards. It cannot be made true retroactively.

3. **In-class parts of the class are undetected by any rule: nine instances fixed by hand with no detector (clause 3.1 step 3; section 4, last bullet).** Work and report.
   - The script form (A9, A11's counts and `docker stop`, A12's `modinfo`, A13, A14, F6, F7, F7a) is outside the Ansible rule. The report refers it under Decisions item 2 and leaves the defence to slice 3, whose reach over play-embedded scripts is "the open item that slice carries", not a commitment. Referral is the right route. But the owner has not decided, and until slice 3's rule reaches play scripts nothing stops these shapes returning. The exact-code part is in the same state.
   - Resolve: put the script-form decision to the owner as a decision (widen the Ansible rule to run its bash reading over embedded scripts, or confirm slice 3 reaches them), and have slice 3's review check it.

4. **F7 and F7a: the fixes are fail-fast and correct; two behaviour changes and one sentence are unrecorded (clause 3.4, defaults).** Work and report.
   - Helper and wrapper read: `detect` exits 3 only for "no account alias", 1 for `GitConfigError` or a crash (`git config` exit 1 is the one "none", any other exit raises); the wrapper runs plain git only on 3 and refuses on any other status, naming `command git` as the way out. Tested red-to-green. Correct.
   - Unrecorded consequence: a `git` call where the helper cannot run is now refused rather than run plain. Record it.
   - git-branch-default no longer falls back to `init.defaultBranch` when an origin exists but cannot be asked (an error; the cached `origin/HEAD` is still read first). Correct: a guessed "main" is the hazard in another form. Remaining fallbacks (no origin, `get-url` exit 2; a listing naming no HEAD, an empty remote) are legitimate absences, but clause 3.4 asks for the sentence saying what the absence means, and only a code comment holds it. Also outside a repository (`get-url` exit 128) the function now errors where it used to fall back; record that too.

5. **The own-task-read narrowing has no sentence in the shipped docs (clause 3.3 Part B; clause 3.6).** Work and docs. In `CLAUDE/QA.md` the "leaves out" bullet "A read in the probe's own task" has no sentence. The report's sentence ("none of these tasks notifies a handler") rests on a census; the rule does not check `notify`. Resolve: put the sentence in QA.md, and either have the rule check `notify` or record that the sentence is a census fact a later edit can falsify.

6. **The mokutil `failed_when` accepts the no-Secure-Boot wording only from stderr (unverified).** Work. mokutil is not installed here. The repository's own Go test places "EFI variables are not supported" on stderr with code 1, which matches. "support Secure Boot" is likewise checked only on stderr; if mokutil prints it on stdout, the play now fails on firmware without Secure Boot, where it used to carry on. Resolve: check against a real mokutil on non-EFI firmware, or read both streams.

7. **Lesser items.**
   - F2/F3 fix (`tasks/gnome-shell-extension-live-enabled.yml`) is sound (socket stat, then `NameHasOwner` as text with a hard `failed_when`, then the enabled list). One step in the remote-desktop play stays best-effort under a `FAIL-FAST-OK` with a stated reason; nothing reads it but its own `changed_when`. It is not under Decisions; the owner should see it listed.
   - The withdrawal of the `gnome-extensions list` narrowing is handled correctly: kept inside the class, widened, fixed, not relabelled.
   - F4, F5, F8 (every reading but the pin takes the install, which fails the play itself) and F7b (only printed) have clause 3.3 Part B sentences confirmed by reading the consumers. Accepted.
   - Counts add up (30 Ansible: 21 caught, 9 unseen). The Go "31 remaining" sentences are explicitly superseded.
   - The syntax gate and `qa-changed` were not run; the new task file and the play edits are unchecked by Ansible's own parser.

## To resolve

Findings 1 and 2: a third search and an honest ordering statement. Finding 3: the owner's answer. Findings 4 and 5: add the sentences to the report and QA.md. Finding 6: check against a real mokutil.
