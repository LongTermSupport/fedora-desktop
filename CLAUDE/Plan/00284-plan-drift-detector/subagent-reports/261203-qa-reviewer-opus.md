## QA Review: Plan 00284 plan drift detector (`2172bc9e0..ea35b2951`, worktree `/workspace/untracked/wtdrift`)

**Verdict**: FIX-BEFORE-MERGE

The session-start handler never runs. Task 1.3 and the Coordinator.md paragraph both say it does.

### Blocking / fix before merge

1. **The handler is not registered in the daemon config, so it never runs.** `.claude/hooks-daemon.yaml:396-418`
   - Project handlers load only through the `plugins.plugins` list. `hooks_path.py` is listed there (`:415-418`). `plan_drift.py` is not, and the diff does not touch `hooks-daemon.yaml` (`git diff --stat` on it is empty).
   - I checked every handler file against the config. Only `.claude/hooks/handlers/session_start/plan_drift.py` is missing.
   - **Fix:** add a `- path: ".claude/hooks/handlers/session_start/plan_drift.py"` entry, with `event_type: "session_start"`, `handlers: ["PlanDriftHandler"]` and `enabled: true`. Then restart the daemon and show the advice appearing on a real session start.
   - **Defence Before Fix:** "a handler file with no plugin entry is dead code" is a class. No gate catches it: `qa-hook-handlers` runs the handler's tests, and they pass on the dead handler. Add the check to `src-go/qa/hookhandlers` or a sibling rule. Prove it red on this commit, then fix.

2. **The verification never runs the real path.** `.claude/hooks/handlers/session_start/tests/test_plan_drift.py`
   - Every test calls `advice()` or `PlanDriftHandler.handle()` directly against a stand-in script. Nothing shows the daemon loading the handler, and that is why finding 1 passed green.
   - The Go tests are sound: they build real git fixtures (`plandrift_test.go:46-120`), and `go test ./plandrift/ ./cmd/plan-drift/` passes.
   - **Fix:** after registering, record evidence in the journal that the daemon has the handler loaded, such as daemon status or a session start that shows the advice. The current acceptance test (`plan_drift.py:85-95`) expects no message, so a handler that never loads would pass it too.

3. **The plan and the docs claim behaviour that does not exist.**
   - `CLAUDE/Plan/00284-plan-drift-detector/PLAN.md` marks Task 1.3 ✅ "running the wrapper".
   - `CLAUDE/Coordinator.md:98` says "The session-start handler `plan_drift.py` shows the same report."
   - Both are false until finding 1 is fixed. Fix it, or untick Task 1.3 until the registration is proven.

### Should fix

4. **A clean run prints nothing, so a clean result looks the same as a detector that compared nothing.** `src-go/qa/plandrift/plandrift.go:155-157`
   - Exit 0 with empty output looks the same whether it compared 280 plans against 12 lines or 0 plans against 1 line. For example, a `planFolder` regex regression would make every plan invisible and still give exit 0.
   - The handler ignores stdout and stderr when the exit code is 0 (`plan_drift.py:45-46`), so the tool can add a coverage line without making session starts noisy.
   - **Fix:** print a line to stderr like `PLAN-DRIFT-OK: <n> plans compared against <m> lines (<list>)`. Test the counts, and fail when there are no local plans or no lines.

5. **The docs say "long-lived line", but the default compares every unmerged origin branch.**
   - The code (`plandrift.go:244-254`, D2) takes every unmerged origin branch except `ci/*`. On the current remote that is 11 lines, including `wip/*` and feature branches.
   - The package doc header (`:1-4`), the `plan-drift.bash` header, PLAN.md and Coordinator.md all describe this as "long-lived lines". The usage text (`:88-89`) states the real rule.
   - **Fix:** say "every unmerged origin branch except ci/*" in Coordinator.md and the wrapper comment, or limit the default to the protected lines in `scripts/branch-policy.toml`.

6. **The command is missing from `src-go/CLAUDE.md` and `CLAUDE/QA.md`.**
   - The comparable non-gate tool `branch-delete-list` is described in both places (`src-go/CLAUDE.md:732`, `CLAUDE/QA.md:4225-4240`). `plan-drift` is in neither.
   - Six other `qa/cmd` commands are also missing from `src-go/CLAUDE.md`, so that inventory is loose. QA.md's description of the `hooks_path.py` session-start handler (`:55-61`) is the closer precedent.
   - **Fix:** add a short paragraph to `src-go/CLAUDE.md` next to `branchdelete`: package, command, wrapper, and the fact that it is not a gate.

### Nits

7. **Shebang differs from the sibling wrappers.** `scripts/plan-drift.bash:1` uses `#!/usr/bin/env bash`, while `qa-hook-handlers.bash` and `lib/go-tool.bash` use `#!/usr/bin/bash`.
8. **The handler and git share the same 20 s limit.** The handler timeout `_TIMEOUT_SECONDS = 20.0` equals `gitTimeout` (`plandrift.go:62`), which applies to each git call. The script builds the Go tool and then makes several git calls, so the handler can time out while every single git call is still within its limit. The warning still fires, so this is not silent. Consider making the handler's bound larger than the Go one.

### Checked and clean

- **Placement:** the Go code is a pure package plus a thin command in `src-go/qa`, and the 19-line wrapper sources `lib/go-tool.bash`, matching `branch-delete-list` and `qa-hook-handlers`. The handler sits next to `hooks_path.py`, which is the right place. No playbook is involved.
- **Tooling is Go:** the wrapper has 0 functions and is well under the bash limits.
- **Fail fast:** missing origin/HEAD, an unresolvable `--line`, a malformed ls-tree record, a short cat-file read, a missing blob and a git timeout all exit 2, and the tests cover them (`TestGitErrorsAreLoud`, `TestUnreadableGitAnswersAreLoud`). The handler turns exit 2, exit 1 with no report, a missing script and a hang into warnings rather than silence.
- **Stderr hygiene:** the report goes to stdout, errors go to stderr, and `--help` goes to stdout with exit 0. Unknown options fail with exit 2.
- **Naming:** `plandrift` and `plan-drift` say what the tool does.
- **Version bumps:** none needed. Nothing under `files/var/local/claude-yolo/` changed.
- **Public-repo safety:** no hostnames, paths or container names in the diff. "Owner: dev" and "hooks-daemon issue #342" are fine.
- **Plan/README:** the plan folder is committed, the README index row was added in the same range, the status is In Progress with Phase 2 open, and the journal entries were stamped by `mkplan`.
- **Real run:** `timeout 25 ./scripts/plan-drift.bash` in the worktree gave exit 0 with no output in 2.2 s. Running it with `--root /workspace` also gave exit 0. The default compared 11 non-ci unmerged lines.

### Mechanical gates

- `qa-all.bash` / `qa-changed.bash`: not run, as you instructed.
- `go test ./plandrift/ ./cmd/plan-drift/`: both ok.
- `plan-qa --sweep --project-root <worktree>`: rc=1, with no findings for 00284. The failures are earlier staleness findings on other plans, such as 00230.
- `ansible-playbook --syntax-check`: not applicable, no playbooks changed.
- `qa-helper-tests`, extension compat and ESLint: not triggered, no `helpers/` or `extensions/` changes.
- `qa-hook-handlers`: triggered by the `.claude/hooks/handlers/*` routing but not run here. It would pass anyway and miss finding 1.