# Correctness review: branch 0a56b3e8d...9123b6162 (Plan 00266 Task A.7, pin more)

Read-only review. `go test -p 2 ./internal/checkoutpin/ ./internal/ccclaude/ ./internal/sessions/`
passes. Findings, most severe first.

## 1. MAJOR: the 64-file import cap now counts every folder file, so a checkout with `.claude/` content and one `@import` can never start or be approved

`src-go/internal/checkoutpin/claudeconfig.go:386` (`followImports`): the cap is
`len(w.read) >= maxClaudeFiles` (64). Before this change `w.read` held only A1 files and imports.
Now `later()` (line 120, run before the import queue) adds every present file under ClaudeFolders
(up to 4096), every program file and every sub-folder CLAUDE.md to `w.read` first.

Scenario: a checkout with 64 or more files under `.claude/hooks|rules|agents|commands|skills`
(this repository has 114: hooks 56, rules 17, agents 6, skills 35) and a CLAUDE.md, in any folder,
holding one `@path` token (or any `@word` after a space, which A2 deliberately over-reads).
`ClaudeConfigRead` fails with "the CLAUDE.md files import more than 64 files, which ccy does not
follow; import fewer". Both `cc-claude` and `ccy-teams approve claude-config` call it, so there is
no approval route and the message blames imports that may be one. This repository escapes only
because none of its 10 CLAUDE.md files holds an `@` token today. No test covers the combination.

Fix: count imports on their own (a counter incremented in `followImports`, as `folderFiles` is for
A8), not `len(w.read)`. Add a test: 64+ skill files plus a CLAUDE.md with one import.

## 2. MAJOR: the sub-folder walk skips places a container controls, so an unapproved CLAUDE.md can still be loaded

`claudeconfig.go:310` and `:324-328` (`subfolderClaudeFiles`, `nestedCheckout`): a folder is
skipped when it is named `.git` or when it holds any entry named `.git`. Both are things the
container writes. `fs.WalkDir` also does not follow a symlinked directory.

Scenarios. Claude Code loads a sub-folder's CLAUDE.md when it reads files there, whatever git thinks:

- The container runs `mkdir x; touch x/.git` and writes `x/CLAUDE.md`. The walk skips `x`, and
  the digest does not change. Host claude loads `x/CLAUDE.md` once it reads a file in `x/`.
- The container writes `.git/p/CLAUDE.md` (never walked) and adds a link `docs2 -> .git/p`. The
  link is not followed, so this is not refused either. Claude loads `docs2/CLAUDE.md` through it.
  The docs (`docs/ccy.md`, A8) say a nested checkout "has its own approval". It has one only if
  claude starts there, and not when claude starts in the parent.

Fix: refuse, or hash, a symlinked directory found by the walk, as A3 does for a link in a
covered folder. Treat a nested checkout as one only when it is a real one (for example a registered
worktree or a `.git` directory with a HEAD), not because a `.git` name exists. Or walk into it and
hash its CLAUDE.md files too. Say in the docs which case is left out.

## 3. MAJOR: a program a setting runs is missed when its path has no `/`

`claudeconfig.go:248` (`programPaths`) keeps only words that contain `/`.

Scenarios: `.mcp.json` `{"command":"node","args":["server.js"]}`, or a hook
`"command": "python3 hook.py"`, or `bash stop.sh`. Each runs a file in the checkout (claude runs
it with the checkout as the working directory) that the approval does not hash. The container
changes `server.js`, and host claude runs it as the owner at the next start without a refusal. A7
and docs/ccy.md ("each hook's, the status line's and an MCP server's") claim this is covered. The
test uses only slash paths (`mcp/server`). Also not handled: `.mcp.json` `cwd` (it changes the base
of a relative path) and `python -m pkg`.

Fix: also hash every bare word that names a regular file present in the checkout root (or in the
server's `cwd`). Absent bare words such as `node` or `true` can be skipped, or hashed as absent at
little cost. Add test rows for `node` + `args: ["server.js"]` and `bash stop.sh`.

## 4. MAJOR: the semgrep rule's scope misses known host `claude` starts (the Defence Before Fix sweep is incomplete)

`.semgrep/bash-conventions.yml` (rule `host-claude-unpinned`, `paths.include`) covers only
`files/home/**`, `files/usr/**`, `files/var/local/claude-code/**`, the launcher and `scripts/**`.

Instances it does not see:

- `run.bash:1832`: `claude_sanitized=$(claude "Please remove ...")`. This is host claude run from
  the checkout, which a container can write, to clean a log before a public post. It is the exact
  class of the rule, and it is in neither the rule's scope nor the fix. CLAUDE/QA.md says the
  rule was "red on exactly" wsi-claude-process.
- `files/opt/claude-yolo/optional/agent-bus/agent-bus-claude:99`: `exec claude --plugin-dir ...`.
  Its header says it is for "a dedicated agent user on a desktop". `files/opt/**` is not included.

The regex also misses common command positions: `timeout -k 5 10 claude`, `env FOO=1 claude`,
`nohup`/`xargs`/`nice`/`stdbuf claude`, `if claude`, `! claude`, `( claude`, backticks, and a line
starting `echo ...;` that runs claude later. Only some of these are listed under "Not caught".

Fix: add `run.bash` and `files/opt/**` to the scope, fix or allowlist the two instances (the owner
decides any allowlisting), and extend the prefix set (or say plainly that the list is not
complete).

## 5. MAJOR (test): the wsi test's stub is shadowed on any host where cc-claude is deployed

`files/home/.local/bin/wsi-claude-process:92,146` put `/var/local/claude-code` before `$PATH`.
`tests/speech_to_text/test_claude_process.py:88` gives `PATH={bin}:/usr/bin:/bin` and puts the
stub `cc-claude` in `{bin}`.

Scenario: the test runs on the developer host, where qa-changed runs helper tests and where
`/var/local/claude-code/cc-claude` is installed. The script then runs the real cc-claude, which runs
the real claude, instead of the stub:

- `test_claude_starts_through_the_approval_check_in_the_prompt_folder` and the other stub-mode
  tests fail, or call the real API.
- `test_no_claude_says_post_processing_needs_the_developer_install` fails, because removing the
  stub does not make `command -v cc-claude` fail.
  In CI the directory is absent, so these tests pass there and test nothing about the host case.

Fix: make the directory overridable (for example `WSI_CC_CLAUDE_DIR`, default
`/var/local/claude-code`) and set it to the stub's directory in the test. Or append the directory
to `$PATH` instead of prepending it.

Related minor point: the dependency check now probes only `cc-claude`. A host with cc-claude but no
`claude` gets cc-claude's "claude is not installed" after the token chooser has run, not the
earlier "only the developer install has" message.

## 6. MINOR: `$CLAUDE_PROJECT_DIR` is replaced with the checkout path before the command is split into words

`claudeconfig.go:241`. If the checkout path contains a space, `"$CLAUDE_PROJECT_DIR"/bin/line`
becomes two words, and the program is hashed under a wrong, absent name (for example
`Projects/repo/bin/line`). A program outside `.claude/hooks` is then not covered.
`${CLAUDE_PROJECT_DIR:-.}` is not matched either. Fix: replace the variable with `.` (relative to
the checkout), not with the absolute path.

## 7. MINOR: a refusal can list no file

`claudeChanges` compares only the files present in `w.read`. A change the digest sees but the list
does not produces a refusal that lists nothing under "What changed". Examples: `x\0dir`,
`\0nofolder`, `\0unreadable`, an ancestor turning unreadable, or a file becoming a directory with
the same name. In `approveClaude` (`:619-622`), an unreadable snapshot sets `approved = nil`, and
the screen then says "None of them is approved yet", which is not true. Fix: when the digest
differs but `changes` is empty, say so ("only the shape changed: folder/unreadable markers"). Name
the stale-snapshot case as such.

## 8. NIT: a CLAUDE.md inside a ClaudeFolder is hashed twice

`later()` (`:158`) calls `claudeAdd` on each sub-folder CLAUDE.md without checking `w.seen`, so
`.claude/skills/x/CLAUDE.md` is entered twice in `w.read` and in the digest. It is harmless
(deterministic), but the entry is duplicated in the stored snapshot. Skip names already seen.

## Areas with nothing found

- `pin.go` (RefusalError text for KindClaude, the `Program` field with `omitempty`, the budget
  message): correct.
- `ccclaude/app.go`: comment-only change; it matches the behaviour, and the test checks the new
  wording.
- `sessions/restore.go`: the refusal now carries cc's change list. Errors other than refusals
  still give the "could not be told" sentence. Correct, and the test checks both strings.
- The link refusal inside folders (A3/A8), the folder-file cap, the walk-entry cap and the
  approval flow (list, optional diff, then yes; one question when nothing changed): correct as
  written and tested.
- The documented limits (programs' own children such as `.claude/hooks-daemon/`, and files
  changed while claude runs, issues #508/#507) are stated plainly in docs/ccy.md. They are not
  counted as findings here. Note that the A8 claim "what claude loads later" holds only at the
  moment of the check.
