# Review: Plan 00266 Task A.7 (f08302e80..100534904) — correctness, security, tests

Scope: `src-go/internal/checkoutpin/claudeconfig.go` (+ test), `command.go`, `pin.go`,
`src-go/internal/ccclaude/app.go` (+ test), rule `project_claude_start_unpinned`, docs/plan.
`go test -p 2 ./internal/checkoutpin/ ./internal/ccclaude/` passes (cached).
Findings are from reading the code, not from runs; where one depends on Claude Code's own
loader behaviour, that is marked.

Verdict: the check does what its tests say for the six named files and the plain `@path` imports.
It does **not** fully meet the stated goal. Two blocking defects: (1) the approval screen
truncates what it shows while recording the digest of everything, and (2) CLAUDE.md files in
ancestor directories that claude loads are never checked, which matters for this project's
nested worktrees.

---

## Blocking

### B1. The approval shows at most 2000 diff lines but approves everything — claudeconfig.go:341-344, 245-250, 260

`claudeDiff` cuts its output at `maxDiffLines` and appends "… and N more lines (the approval
shows them all)". `approveClaude` uses the same `claudeDiff`, so the approval does **not** show
them all: the person sees the first 2000 lines, answers y, and `store.Record` records the digest
of the full content.
Failure scenario: a container rewrites `.claude/settings.json` as 2000+ lines of harmless
padding (a long `permissions.allow` array, or blank lines, which JSON allows) and puts a
`SessionStart` hook after the padding. The payload can instead go in any file that comes after
the padding in the diff order (the files of the approved snapshot in its order, then new files,
so a newly imported file comes last). The approval screen stops inside the padding, on a line
that says the approval shows the rest. The person approves, and the hook runs on the host at
the next `cc`.
Fix: the approval must print the whole diff, or page it, or refuse to approve a diff it truncated.
Keep the cap only for cc-claude's refusal output, and fix its wording.
Test missing: approve with a diff over 2000 lines, and assert that every changed line, or a
refusal, reaches the screen.

### B2. CLAUDE.md files in ancestor directories are not covered — claudeconfig.go:60-63, 78-86; ccclaude/app.go:87-90

Claude Code documents that it reads `CLAUDE.md`/`CLAUDE.local.md` in the working directory
**and every parent directory** up to `/`. `ClaudeConfigRead` reads only the names relative to the
working directory. This project keeps git worktrees under a checkout's `untracked/`, and
`cc-project-dir` gives such a worktree's top as the working directory. Claude started there
also loads `<checkout>/CLAUDE.md` and `<checkout>/CLAUDE.local.md`, which the container that
mounts `<checkout>` can write. They are not hashed, so a change to them never refuses.
The same gap opens when `cc-claude` runs in a subdirectory of a checkout: the checkout's own
top-level `CLAUDE.md` is not covered. Whether project `.claude/settings.json` is also resolved
above the working directory depends on Claude Code's loader (not checked).
Fix: walk the ancestors as claude does and hash every `CLAUDE.md`/`CLAUDE.local.md` found, with
its imports. Root each read at the directory that holds the file, since those files are outside
the os.Root of the working directory. Alternatively, refuse when the working directory is not
the top of the outermost checkout that contains it.
Test missing: a worktree or subdirectory under a directory whose `CLAUDE.md` changes must be
refused.

## Should-fix

### S1. Import parsing under-reads compared with Claude's loader — claudeconfig.go:66, 158 (behaviour of Claude's loader: plausible, from recollection of its source)

- Escaped spaces: Claude accepts `@docs/my\ file.md`, matching `(?:[^\s\\]|\\ )+`. `\S+` here
  takes `docs/my\`, so `docs/my file.md` is never hashed. Once a person approves the import line,
  the container can rewrite that file freely.
- Whitespace class: Go RE2's `\s` is ASCII only (no `\v`, no NBSP or other Unicode spaces).
  JavaScript's `\s` includes them. So `text @evil.md` can be an import to claude that is not
  followed here. `Shown` does escape the NBSP, but nothing tells the person that the import it
  shows will not be tracked.
  Fix: match Claude's grammar, both the `\ ` escape and the JS `\s` set. Better still, refuse a
  CLAUDE.md that holds an `@` token this parser cannot classify. Add tests for both.

### S2. An `@` in prose can lock a checkout out of claude with no recourse — claudeconfig.go:117-118, 158

Every `@word` adds one entry to `seen`, and two when trailing punctuation is trimmed, so the
budget of 64, which includes the 6 base files, runs out at about 29 mentions. JSDoc tags,
`@handles` and decorator names in a CLAUDE.md are enough. Then `ClaudeConfigRead` errors.
`cc` refuses with a message that is not an approval refusal, and
`ccy-teams approve claude-config` fails too, because it calls the same read. The checkout cannot
start host claude until its CLAUDE.md is edited. The same lockout follows when a `@token` names a
symlink, a FIFO or a path that escapes through a link (A3 errors). Failing closed is right, but
the error should say how to get out, and absent prose tokens should not use up the budget the
way real files do (or the budget should be larger for absent entries).
Test missing: the maxClaudeFiles error path.

### S3. Approval recorded before its content snapshot — claudeconfig.go:260-265

If `recordContent` fails after `Record` succeeded, the command prints ✗ and exits 1, but the
approval is in force. Later refusals then diff against the previous snapshot. Write the
snapshot first, then the digest, so a failure leaves no approval behind.

### S4. User docs overstate the protection — docs/ccy.md:2181-2191, docs/ccy-changelog.md:22-29

The docs say "claude starts only when they are the content a person approved". What is not
covered appears only in PLAN.md: the hook programs a setting names, which in this repository are
`.claude/hooks-daemon/` code the container can rewrite; `.claude/rules/`, agents, commands and
skills; nested and ancestor CLAUDE.md files; and claude's live re-read of settings. This
repository's own hooks run code in the checkout, so the pin does not protect this repository's
host `cc` from a container. The person-facing docs should say what is not covered, so that an
approval is not read as a safety guarantee.

### S5. Check-then-exec race — ccclaude/app.go:87-95

Claude reads the files again after the check. A container that watches the checkout can write
between `CheckClaudeConfig` and claude's read, or after claude has started (live reload, already
listed as open). With this design the race cannot be closed: claude reads from the shared
checkout. Write it down beside the other open items so that nobody counts on it.

## Notes

- N1. `importPath` (claudeconfig.go:178-183) compares an absolute import with the real checkout
  path. An import spelt through a link to the checkout is treated as outside and not read. This
  is listed as open in PLAN.md.
- N2. A digest change with no visible content change gives a refusal with an empty diff, and an
  approval that shows "(no change in content)". Examples: an absent import that becomes a
  directory (claudeconfig.go:141-143), and absent entries in general. This is correct but
  confusing; say what changed (for example "import X is now a directory").
- N3. Depth: files at depth 5 are read but not followed (`q.depth >= maxImportDepth`). Check this
  against Claude's own five-hop rule for an off-by-one. No test exercises the depth bound:
  `TestClaudeConfigImportCycleEnds` ends through `seen`, not through depth.
- N4. `CheckClaudeConfig` locates the store through the caller's environment (`CCY_STATE_DIR` and
  the like). A checkout-scoped environment loader (direnv) could point it at a store inside the
  checkout. direnv has its own approval step, so this is a note only.
- N5. The rule `project_claude_start_unpinned` checks only that the call comes first in the
  function, not that its result gates the exec (documented under "Not caught"). It is fine for
  the one site.
- N6. Headers in the approval go through `say` and therefore `Shown`, and refusal lines through
  `Shown`. An import name with escape sequences is escaped on both paths. Good.

## Tests: what they prove and what is missing

- They prove: each base file changes the digest; imports are followed, absent ones included;
  `@/etc/...` is skipped; a link at a base name is refused; refusal → approve → pass → refusal,
  with a diff whose control bytes are escaped; a declined approval records nothing; cc-claude
  execs nothing on a refusal.
- Missing: a truncated approval diff (B1); ancestor and subdirectory CLAUDE.md files (B2);
  escaped-space and NBSP imports (S1); the maxClaudeFiles error (S2); the snapshot-write failure
  (S3); a `..` import escaping the checkout; a directory at a covered name; a corrupt or
  mismatched `.content` file; an approval given an explicit CHECKOUT argument; cc-claude
  **starting** claude after an approval (only the empty checkout and the refusal are tested);
  cc-claude with a Getwd error.
