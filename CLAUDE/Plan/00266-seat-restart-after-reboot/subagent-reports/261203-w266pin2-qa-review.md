## QA Review: ci/266-pin-more (0a56b3e8d...9123b6162), Plan 00266 Task A.7 extended

**Verdict: FIX-BEFORE-MERGE.** Nothing blocks. One fix is needed in the tests and three are doc drift.

### Should fix
1. **The speech-to-text test can call the real cc-claude.** `files/home/.local/bin/wsi-claude-process:92,145` puts `/var/local/claude-code` at the front of PATH. The new test `tests/speech_to_text/test_claude_process.py:120` places its stub `cc-claude` in `self.bin`, which comes later on PATH. On any host where play-claude-yolo has run, the real cc-claude wins, so the test runs real claude as a real account. It passed here only because `/var/local/claude-code` does not exist in this container (`ls`: No such file). Fix: let an environment variable override the directory (as `STT_TEST_BIN` already does) and set it to `self.bin` in the test, or put the directory after `$PATH`.
2. **The new semgrep rule's comment cut another rule's comment off from its rule.** `.semgrep/bash-conventions.yml:787-796`: the `host-claude-unpinned` block was inserted between `ccy-host-checkout-path-by-name`'s comment (ending at :786) and that rule (:820). That comment now sits above the wrong rule. Fix: move the new rule and its comment after :820's rule, or before :762.
3. **`src-go/CLAUDE.md:174` still says "`checkoutpin` A1-A5".** The new text on :172-173 describes A7 and A8. Fix: say A1-A8.
4. **The new comment in `wsi-claude-process:34-35` is in the wrong place.** It runs straight on from the timeout comment, which has no full stop, so it reads as one sentence. It also sits on the timeout variable instead of at the call (:145). Fix: end the previous sentence and move the new note to the call.

### Nits
- Three docs files carry unrelated reformatting. `CLAUDE/QA.md` rewrites two table rows (`qa-gh-poll`, `test-ccy-info-flags`) with whitespace changes only. `CLAUDE/GoProjectRules.md` changes a table separator width (`git diff -w` shows 3 real hunks out of 174 lines). It adds noise to review.
- The handoff report names the worktree path `untracked/wt266pin` (diff line 376). It is repo-relative and not install-specific, so it is acceptable.

### Checked and clean
- **Version and changelog:** `CCY_VERSION` 3.124.572 → 3.124.600 with an updated comment. The container stays 2.84.572 and the changelog entry says "image unchanged". No image files are in the diff.
- **meta-deploy.list:** one new `changed-plays` entry (:83), with a description that does not prompt. `play-speech-to-text.yml:838` deploys `wsi-claude-process`, so changed-plays can pick it up.
- **Semgrep rule and fixture:** `semgrep --test` gives 20/20 passed. The fixture has the red case for the old `timeout … claude -p` and green cases for `cc-claude`, `update`, `--help` and messages. A sweep of the whole repo with the rule finds nothing, so wsi was the only instance.
- **Other host claude starts:** none found outside the Dockerfile's `CMD ["claude","--help"]`.
- **Plan and docs:** PLAN.md A.7 ✅ matches the code (A6-A8, the restore listing what changed for Q11). The known limits point to issues #507 and #508. `docs/ccy.md`, `GoProjectRules.md` and `QA.md#host-claude-unpinned` agree with the code.
- **Tests exercise the real code:** `restore.go` now passes cc's own `CheckClaudeConfig` output into the refusal, and `restore_test.go` asserts it. The ccclaude C8 test asserts the new listing.
- **Public-repo safety:** no home paths, hostnames, emails or private IPs in the added lines.
- **Bash limits:** `wsi-claude-process` was changed by 2 lines and stays within its allowlist row.

### Mechanical gates
- qa-all and qa-changed: not run, as you asked.
- plan-qa --sweep: does not run from the worktree (rc 127: the hooks-daemon binary is not there). From `/workspace` (the main checkout, not this branch) it reports nothing for 00266.
- go test for checkoutpin, ccclaude and sessions: ok (cached).
- python unittest for test_claude_process: 14 tests, OK. This is the run that cannot reach the real cc-claude here (see finding 1).
- syntax-check: no playbook changed.