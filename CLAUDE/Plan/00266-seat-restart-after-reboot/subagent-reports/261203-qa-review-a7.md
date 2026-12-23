## QA Review: Plan 00266 Task A.7, commits f08302e80..100534904

**Verdict: FIX-BEFORE-MERGE.** One should-fix sits on the edge of blocking. Nothing is ranked blocking outright.

### Blocking
None.

### Should fix
1. **The task is ticked ✅ but the pin can be bypassed in every hooks-daemon checkout, this repository included.** See `CLAUDE/Plan/00266-seat-restart-after-reboot/PLAN.md:71` and `:82`.
   - Every hook in `.claude/settings.json` (lines 5, 14, 25 … 306) runs `bash "$CLAUDE_PROJECT_DIR"/.claude/hooks/<event>`.
   - Those scripts are not in `ClaudeFiles` (`claudeconfig.go:61-64`). A container can rewrite `.claude/hooks/session-start` while `settings.json` stays the same, so the digest matches and host `cc` runs the new script.
   - The plan lists this under "Open, for the owner". But Defence Before Fix makes leaving a known instance open the owner's call, and burying that question inside a ✅ task means nobody is asked.
   - Fix: change A.7 to `[ ]`/partial, or add a separate unticked owner-decision item (or an issue) for the hook programs, `.claude/rules/`, `.claude/agents|commands|skills/`, nested CLAUDE.md files and the statusLine re-read.
   - Also state in `docs/ccy.md` (the new paragraph after line 2178) that the approved files do not include the hook scripts they run. As written, the doc suggests the hooks are covered.

2. **A refusal that cannot be cleared.** See `claudeconfig.go:117-118`.
   - Once `seen` reaches 64 entries, `ClaudeConfigRead` returns a plain error rather than a `RefusalError`. Both `cc` and `ccy-teams approve claude-config` then fail, and no approval can fix it.
   - `importToken` (`:66`) matches any `@word`, such as emails or `@mentions` in prose. The six base files already count toward `seen`, and each token can add two entries (as written and trimmed, `:159`).
   - So a CLAUDE.md with about 30 to 58 distinct `@` tokens stops claude starting in that checkout, with no way out. The code says this "over-read costs nothing", which is wrong once this cap applies.
   - This repo's CLAUDE.md has 0 such tokens, so it is not affected today.
   - Fix: count only files that exist toward the cap, or make the cap a refusal that names the cause. Add a test for it.

3. **The two writes in an approval are not atomic.** See `claudeconfig.go:260` and `:263`.
   - If `recordContent` fails after `Record` succeeds, the digest is approved but no snapshot is saved. The approval exits 1, yet `cc` will start.
   - Fix: write the content first, then the digest.

### Notes
- **Reboot restore will stop.** `docs/ccy-changelog.md` already says it: every `cc --teams` restore after a reboot refuses until the checkout is approved, and claude rewrites `settings.local.json` on each permission grant. That directly conflicts with this plan's goal (seat restart after reboot). The owner should confirm that trade-off explicitly.
- **Version jump.** `CCY_VERSION` goes 3.124.402 → 3.124.420 with nothing in between, while F44 is at .402 (`claude-yolo:17`). The bump is present and the changelog matches. The skipped numbers are not explained anywhere.
- **Rule coverage.** `project_claude_start_unpinned` only matches an `execx.Cmd` literal. `files/home/.local/bin/wsi-claude-process:144` runs `claude -p` on the host from bash, and no semgrep rule covers bash starts like this. Its working directory is inherited from whatever starts it; I did not establish what that is.

### Checked and clean
- `cc` path: `cc:390` execs `cc-claude`, which now calls the check before exec (`app.go:87-94`). A `Getwd` error also refuses (fail-fast).
- Approval: the paths match (both use `RealCheckout`, `command.go:354` and `pin.go:143`). A [y/N] answer is required before recording, and the diff output goes through `Shown`.
- Analyzer is registered (`table.go`), the rule count test is updated to 82, and the fixture covers both a red case and a clean case.
- `meta-deploy.list` entry is present, and `play-claude-yolo.yml:424` and `:698` rebuild `cc-claude` and `ccy-teams`.
- `src-go/CLAUDE.md`, `GoProjectRules.md`, `docs/ccy.md` and the changelog were updated.
- No install-specific names or paths in the diff.

### Mechanical gates
None run: you asked for no full QA suites, and the change has no playbook to syntax-check.