# Plan 00131: the `|| true` rule is blind to the enclosed form

**Status**: In Progress (the rule and every site it finds are fixed, `rclone-cache-warm` included; the host run of `play-clean-paste.yml`, `qa-all` and `qa-reviewer` remain)
**Created**: 2026-09-16
**Owner**: joseph
**Priority**: Medium

## Overview

`.semgrep/bash-conventions.yml` anchors its `|| true` pattern to end-of-line, so it
cannot see the enclosed form — `$( cmd || true )`, `cmd || true; other`,
`{ cmd || true; }`. Its own comment argued the anchoring was acceptable because the
write-time hook catches the rest. The hook does: it blocked an attempt to write a
fixture for exactly this case. What neither can catch is a file that reached disk any
other way, and that is how two instances shipped in Plan 00122's work before its review
found them by reading.

Widening the pattern to `(?m)\|\|[ \t]*(true|:)[ \t]*($|[);&|#])` makes the gate see
the enclosed form. Run against the repo that way, it found **18 live sites in 8 files**
when Plan 00122 measured it. Plan 00192 has since ported `watermark`, `nord`,
`rclone-cache-status` and `rclone-tail` to Go, which took 11 of those sites with them;
re-measured against F44 `42431f78a`, **8 live sites in 5 files** remain (Phase 2's three,
one in `scripts/test-ccy-teams.bash`, and the hooks' four).
`|| true` is banned outright by `CLAUDE.md`'s Fail Fast rule, so each of those is either
a real error-hiding defect or a case needing the explicit `grep_rc`-style treatment —
there is no third category.

Plan 00122 reverted the widening deliberately rather than land an 8-file change in the
same commit as an unrelated review. **Four of the sites are the git hooks that gate
secret scanning for this public repository**, and two of those are the `grep -nE` that
actually finds the secrets. A careless change there fails open, silently, on a public
repo. That is the whole reason this is its own plan: the risk, not the size.

## Goals

- The `|| true` / `|| :` rule sees the enclosed form as well as the line-anchored one.
- All 8 remaining sites are resolved — each either fixed to consume the status explicitly, or
  annotated `# FAIL-FAST-OK: <reason>` where the suppression is genuinely correct.
- The secret-scanning hooks are changed **last**, separately, and proven still to catch
  a planted secret afterwards.
- The widened rule has a fixture that fails against the old pattern.

## Non-Goals

- Rewriting the rule file's other patterns. One rule, one gap.
- Plan 00129's subject — that is the *pass line* claiming a per-rule coverage nobody
  has. Related in spirit, not the same defect.

## Tasks

### Phase 1: The rule, with a fixture that proves the gap

- [x] ✅ **Task 1.1**: Add an annotated fixture for the enclosed form to
  `.semgrep/bash-conventions.bash` and confirm the CURRENT rule misses it. A gap
  asserted from a journal entry is not a gap measured today.
- [x] ✅ **Task 1.2**: Widen the pattern. Confirm the fixture now trips it, and that no
  *correct* line newly trips it — a rule that fires on `|| true` inside a comment or a
  string is worse than the narrow one, because it will be suppressed rather than fixed.

### Phase 2: The 3 non-hook sites

Recorded by Plan 00122 so nobody pays to rediscover them; re-measure rather than trust
the list, since the files have moved since.

- [x] ✅ **Task 2.1**: `files/home/.local/bin/clean-paste` (41). (`watermark` is gone from
  this task: Plan 00192 ported it to Go, `src-go/internal/watermark`, with no shell left to
  fix.)
- ~~**Task 2.2**~~ (removed, not done): `files/home/.local/bin/nord` is gone; Plan 00192
  ported it to Go, `src-go/internal/nord`, with no shell left to fix.
- [x] ✅ **Task 2.3**: `rclone-cache-warm` (lines 71 and 103 when found; 73 and 105 now, after
  the comment this fix added). Line 103 was `pgrep ... || mount_pids=""`,
  which treated every pgrep failure as "no mounts" (pgrep exit 1 is the answer, exit 2 or more
  is a fault). Fixed with no growth, so no owner decision was needed: it is now
  `mount_pids=$(pgrep -f '[r]clone mount') || [[ $? -eq 1 ]]`, which keeps exit 1 as "no
  mounts" and lets a fault stop the script under `set -e`, with pgrep's own error shown. The
  bash-limits record stays at 108 statements (the gate passes). An independent review found
  this form after rejecting my first proposal (raising the allowlist record), which the
  allowlist's own header forbids. `scripts/release.bash` already used the same form. Line 71
  (`findmnt … 2>/dev/null || MOUNT_LINE=""`, which reported a findmnt fault as "not under an
  rclone mount" and threw its message away) is fixed the same way after the final review
  flagged it: `MOUNT_LINE=$(findmnt …) || [[ $? -eq 1 ]]`. findmnt exits 1 for "no match" (run
  here against a real and an absent target: status 1, empty output), so only a real fault
  stops the script. The rule's own advice (three semgrep messages and AgentNotes) now names
  this form, not `|| var=""`, for a command whose exit 1 means "nothing found". The fixed
  script reaches the host through the queued `play-rclone.yml` run.
  (`rclone-cache-status` and `rclone-tail`
  are gone from this task: Plan 00192 ported them to Go, `src-go/internal/rclonecache` and
  `src-go/internal/rclonetail`, with no shell left to fix.) Mostly `grep … || true`, where
  no-match is an ANSWER and needs the `grep_rc` treatment, not suppression.
  It also carries its own copy of the mount cmdline walk that Plan 00099's
  `rclone_rc_addr_for_mount` now owns; converting it is not this plan's job.
- [x] ✅ **Task 2.5**: `scripts/test-ccy-teams.bash` (1306), a `grep -c` count that
  arrived after this plan was written. A test suite is exempt from the bash size limits,
  not from this rule. The status of a substitution in an argument is not read, so the
  count `0` on no-match needs no suppression.
- [x] ✅ **Task 2.4**: Each fixed site gets its behaviour on the failing path checked,
  not just its lint status. `grep` exiting 1 on no-match and exiting 2 on a real error
  are different facts and the fix has to keep them apart. (Checked under
  `set -euo pipefail`: the `|| var=""` form continues on the no-match status; the count
  in argument position prints `0` and continues.)

### Phase 3: The secret-scanning hooks — separately, and last

- [x] ✅ **Task 3.1**: Plant a known-format test secret and confirm
  `scripts/git-hooks/pre-commit` and `commit-msg` CATCH it, before touching either.
  Establish the baseline first, or a green run afterwards proves nothing.
- [x] ✅ **Task 3.2**: Fix `commit-msg` (48, 96) and `pre-commit` (286, 304).
  `commit-msg:96` and `pre-commit:304` are the `grep -nE` that finds the secrets; a
  wrong status treatment there fails OPEN. All three grep sites now go through
  `hook_grep_stdin` in `lib/grep-status.bash` (no match is empty, a grep failure stops the
  hook); the staged `git show` stops the hook on failure.
- [x] ✅ **Task 3.3**: Re-run Task 3.1's planted-secret test. It must still be caught,
  and a clean commit must still pass — both directions, or the test proves nothing.

## Success Criteria

- [x] The widened rule trips on the enclosed-form fixture and the old rule does not
  (the quote and backtick endings, and `{ cmd || true; }`, were red first, then green: the
  old rule needs `true` to end the line; a bare `true}` ending cannot be a fixture because
  semgrep cannot parse it, so the `}` in the character class has no proof and is the owner's
  to keep or drop; a comment naming the text is excluded, with its own fixture case).
  Not detected by this rule at all: the `|| var=""` form (for example `rclone-cache-warm:71`),
  so that class stays ungated
- [ ] `./scripts/qa-all.bash` is green with the widened rule in place
- [ ] Every one of the 8 remaining sites is fixed or explicitly annotated `# FAIL-FAST-OK:`
- [x] A planted secret is still caught by both git hooks after Phase 3, and a clean
  commit still passes (`scripts/test-secret-scan.bash` now covers `commit-msg` in both
  directions; `pre-commit` was already covered)
- [x] `qa-reviewer` returns PASS (2026-12-09, on `8a78d5f2f`; its two findings fixed after)

## Delivery & Milestones

- Carried from Plan 00122 Task 3.7, which found the gap, measured the 18 sites, reverted
  the widening deliberately, and recorded why. The evidence is in that plan's
  `JOURNAL/00122-Journal-26-09-15.md`.
