# QA — Quality Assurance Scripts

## Primary Rule

**Two commands, two moments:**

```bash
./scripts/qa-changed.bash   # while iterating: before each commit — only the checks the diff needs
./scripts/qa-all.bash       # all gates, all suites — GitHub CI runs it on a release, a tag or a manual run
```

**GitHub CI's verdict is the gate for a protected branch** (F44, F43: the `exempt`
list of `scripts/branch-policy.toml`). **QA proves that the changes are safe** (the owner's
rule, issues #245 and #552): what a push did not change is not tested again, and the full suite
runs only where it matters. Work lands only as a signed merge commit (`git merge --no-ff -S`)
whose first parent is the line's tip, never a fast-forward to a topic commit, a rebase merge, a
squash, a cherry-pick landing or a force push (the owner: "No squashing rebasing or force
pushign. merge commits"). The merge commit is pushed to a `ci/<topic>` branch, CI runs
`qa-changed.bash` in diff mode there against the tip of the protected line it is built on (the
full `qa-all.bash` when the change is to what judges everything), and when it is green that
exact merge commit is pushed to the protected branch; the pre-push hook refuses any other
move ([push-without-qa-verdict](#push-without-qa-verdict)). The push to the protected branch
then runs `qa-changed.bash` in CI again, in diff mode against the head before the push (again
the full `qa-all.bash` for a change to what judges everything); a red
run there is fixed forward, by the same route. No local `qa-all.bash` is required before a push:

```bash
git fetch origin                             # 1a. so origin/F44 is the line's tip now
git push origin origin/F44:refs/heads/ci/<topic>   # 1b. start the branch at the line's tip
git switch --detach origin/F44 && git merge --no-ff -S <topic>   # 1c. the signed merge commit
git push origin HEAD:refs/heads/ci/<topic>   # 1d. CI runs qa-changed.bash (diff mode) on the merge commit
gh run list --workflow qa.yml --limit 300 --json databaseId,headSha,event,status,conclusion --jq '.[] | select(.headSha == "<merge-sha>" and .event == "push")'   # 2a. the merge commit's own run
# 2a. no run listed for the merge sha yet: wait a minute and list again; never fall back to a branch-wide watch
gh run watch <run-id> --interval 60          # 2b. then re-read its conclusion: land only on "success"
git push origin <merge-sha>:F44              # 3. that merge commit, once CI is green; diff mode on F44
git push origin --delete ci/<topic>          # 4. the branch is merged now, so it may go
```

What CI runs is decided per run by the workflow's first job, the scope gate of actions-qa-ci
(rule `actionsqaci.scopedRun`). It takes the diff base from `scripts/qa-ci-scope.bash` (Go:
`src-go/qa/ciscope`, C1-C13): the head before the push for a push to a protected branch; for a
push to any other branch, the tip of the protected line it contains (the default branch when it
contains it, otherwise the one other line, so F43 work is judged against its own line); for a
pull request, its base branch's tip; and no base for a tag, a `release-<version>` branch, the
release pull request, a manual run, or a protected push whose head before cannot be had (a new
branch, a force-push). A work branch that contains no line's tip is refused. Then
`actions-qa scope` reads the files changed since that base and decides the scope:

- **`full`, the whole `qa-all.bash`**, only on a full-run trigger `.github/actions-qa-ci.yml`
  declares (`fullRun`): a change to **what judges everything** (`judge-change`: `.github/**`,
  any `qa/` directory such as `src-go/qa/`, `.golangci.*`, `go.mod`, `go.sum` and the lock files,
  and the record's `judgePaths`: the QA scripts and their data, the linter configurations and the
  toolchain and dependency pins), the release flow (`release-branch`, `release-pr`), a manual
  run (`manual`, `workflow_dispatch`), and no base to compare with (`unknown-change`: a tag, a
  new branch, a force-push). A change to what judges everything can alter the verdict on files
  the diff never touches, so only the whole suite proves it. The record is the one place this
  is decided, and the scope step prints the trigger that fired;
- **`changed`, `qa-changed.bash --base <base>`**, for any other change;
- **`docs`**, a documentation-only change (as `actionsqaci.docsOnlyPush` defines it, less the
  record's `docsOnly.inputs`): the QA parts are skipped. A push of one starts the workflow like
  any other (qa.yml's push trigger has no path filter, issue #362), the `QA` job passes on the
  skip, and that run is the commit's verdict for the pre-push gate; a pull request is the same.

Every branch other than a protected one is judged the same way, not only `ci/`: one rule is
simpler than a list. A run on a protected line is never cancelled by a newer push (qa.yml's
`concurrency`), because the next push is judged from the head this one moved the line to. A
full run on demand is `gh workflow run qa.yml --ref F44`.

**CI runs the QA in three parallel parts**, so a run takes as long as its slowest part (the Go
gate) instead of the sum. qa.yml's `qa-part` job is a matrix: the `go` part runs
`--only go`, the `helpers` part `--only helper-tests` (in diff mode `--only unit-tests`), and the
`rest` part `--except` both, passed to `qa-all.bash` in full mode and to `qa-changed.bash` in
diff mode. One list given to `--only` and `--except` runs each gate (or check and suite) exactly
once; both tools refuse a name they do not know (exit 2), a subset `qa-all` writes no verdict
record, and `TestTheQAPartsRunEveryGateOnce` (`src-go/qa/toolchain`) holds the lists to a
partition of the table. The job `qa`, named `QA` in every scope, is the one verdict and the one
QA check a protected line's ruleset requires: it needs every part and fails unless each ran and
passed, or the scope was `docs` and the parts were skipped (anything else skipped, cancelled or
failed fails it; `TestTheQAVerdictPassesOnlyAJudgedScope` in `src-go/qa/toolchain` runs its
script). A check named for one scope would never report in another, and the protected line
would wait for it for ever. The push gate and the release read the workflow run's
conclusion, which is failure when any job fails, so no part can pass a commit alone. The Go part
alone restores and saves the Go build and module cache (`actions/setup-go`, keyed on
`src-go/go.sum` and `src-go/qa/go.sum`): go-qa's main test pass runs with `-count=1`, so the cache
saves compiling and vetting, not that test run. Locally both tools run whole; the flags are CI's.

**The go and helpers parts run on arm64 too** (issue #426: an aarch64 home server is a primary
host, and a QA run only on amd64 ships an arm64-only break unseen). Each has a second leg on
`ubuntu-24.04-arm` with the same lists, named `QA (<scope>, <part>, arm64)`; its "Install QA
tooling" step proves every per-architecture tool pin there. The amd64 parts keep their names and
alone make the partition. The rest part has no arm64 leg: its gates judge text or run bash suites
over bash, which the architecture does not change. `TestTheQAHasAnArm64Leg`
(`src-go/qa/toolchain`) fails when an arm64 leg is dropped or runs other lists than its amd64 part.

The two checks that need the local machine: the hooks-daemon handler tests run in CI under the
exemption `QA_HOOK_HANDLERS_EXEMPT` (CI has no daemon), in both modes, and `qa-deployed-drift`
finds no deployed copies on a runner and reports itself skipped. Both run for real in a local
`qa-changed.bash` before each commit. A third, `qa-hooks-path.bash` (Plan 00265 R84; Go in
`src-go/qa/hookspath`), runs in every local `qa-changed.bash` and never in CI, which makes no
commit: it fails when `core.hooksPath` does not name this checkout's `scripts/git-hooks` or a
hook there is not executable, because then every commit skips the pre-commit, commit-msg and
pre-push gates silently. Its fix is `play-git-hooks-security.yml` through `meta-deploy.bash`,
never a hand `git config`. The project's session-start handler
(`.claude/hooks/handlers/session_start/hooks_path.py`) gives the same warning when a session opens. `qa-changed.bash` is a diff-scoped check, not a substitute
for the full suite: it cannot see a gate that no changed file names, and a file it does not cover
is checked only by a full run (a release, a tag, a manual run, or a push that changes what judges
everything). See
[qa-changed.bash](#qa-changedbash--diff-scoped-qa-while-iterating).

**NEVER use the individual gate scripts directly** (`qa-bash.bash`, `qa-python.bash`, `qa-patterns.bash`) — use `qa-changed.bash` or `qa-all.bash`.

**A host seat cannot run the heavy QA.** A host `cc --teams` session (on agent-bus or teamchat)
starts with the deny rules of the pinned ccy release's `cc-teams-settings.json` (installed at
`/var/local/claude-code/cc-teams-settings.json`; this checkout holds no copy): `go test`,
`go build`, `go vet`, `golangci-lint`, `make`, `pytest`, `npm test`, `semgrep`,
`ansible-playbook`, and the QA scripts that run tests or builds: `qa-all.bash`,
`qa-changed.bash`, `qa-go-qa.bash`, `qa-go-deps.bash`, `qa-go-vuln.bash`,
`qa-helper-tests.bash`, `qa-plan-tests.bash` and `qa-hook-handlers.bash`. Why: that work loads
the host the owner is using, and it belongs in a container (Plan 00263, owner decision D3). A host
seat deploys through `meta-deploy.bash` and triages; the QA before a commit is run by a container
seat of the team (or CI on the `ci/<topic>` push), which the host seat asks for. The light,
host-only `qa-deployed-drift.bash` stays allowed, and it is the one check a host seat runs itself.
The deny file applies to every host `cc --teams` session **whatever the seat's duty**: a host
member given `worker` duty is still denied. A deny rule matches the command text only; the
duty-aware check is the hooks daemon's handler. Plain `cc` without `--teams` gets no deny file.

**QA never runs in parallel, and always runs low.** A second run, from any worktree, CCY
container or the host, **waits** for the first rather than failing, and every run is nice 19,
ionice idle. See [QA runs one at a time](#qa-runs-one-at-a-time-the-qa-lock-and-low-priority).

---

## What qa-all.bash Runs

`qa-all.bash` is a wrapper (a header comment, `set -euo pipefail`, and one call into
`lib/go-tool.bash`, no logic of its own) over a Go tool (`src-go/qa/all`, command
`src-go/qa/cmd/qa-all`, in the nested QA module; `lib/go-tool.bash` builds it into a private
directory under the cache and runs it). **What it runs is data: `scripts/qa-gates.tsv`**, one
row per gate in run order, with the gate's kind, command, the reason on its `✗` line and how
its summary is read. It runs every row in the two tables below, never stopping at a failure.
Seven are *stages*: they write a JSON report that is merged **by stage name** into
`/tmp/qa-results.json` (`QA_RESULTS_JSON` overrides the path; the run removes the previous
report first, so a run that ends early leaves none to be mistaken for its own); the rest are
run, captured and read separately (see below). Those seven emit **eight** named verdict lines
— `qa-bash.bash` prints `bash` and `shellcheck` — so a run shows one more stage name than it
has gates. After each gate the run prints `⏱ <gate>: <time>` on stderr, and `⏱ qa-all: <time> over <n> gates` before the verdict, so a run's log (a CI job's included) shows where its time
went. A run that stops early (a stage that cannot run its tools, an interrupt) prints the lines of the gates it reached and no total: the total belongs to a complete run. The times are on stderr only, not in the JSON report. Each gate has a time limit (`QA_ALL_TIMEOUT`, 30 minutes, `0` disables) and
`qa-all.bash --help` prints the usage; an unknown argument is exit 2 (the bash ignored every
argument and ran the suite).

This page states no gate count, because a number in a document is the first thing to go
stale. For the count, run `./scripts/qa-all.bash` and count the distinct `name:` prefixes
on the `✓`/`✗`/`⚠` lines. A missing **required** tool makes a stage (and the whole
run) exit `2`; a real analyser crash (e.g. ruff/shellcheck exit ≥ 2) is a hard failure,
never silently treated as "0 issues".

**This inventory is derived, not maintained.** `qa-docs.bash` (the Go tool `src-go/qa/docs`) reads the
gates out of `scripts/qa-gates.tsv` and fails the docs gate for any that has no row
below, so a gate added without a row is caught on the same commit. It is derived because
it kept going stale: the counts above were wrong by eleven and the table was missing ten
rows, having been "corrected" more than once by swapping one hand-written list for a
fresher hand-written list. `qa-changed.bash` reads its suite population from the same file,
so no tool scans another script's text for what it runs.

The tool's proofs are its Go tests (a fake process seam over the real table: the order, every
gate failing in turn with the rest still running, each detail pattern against the gate's own
output captured from a real run, the report merge byte for byte against what `jq -s` produced), a golden replay of
the bash it replaced (`src-go/qa/all/golden_test.go`, recorded from a git revision by
`CLAUDE/Plan/00192-.../qa-all-golden/capture.py`; any difference must be a numbered bug of that
plan's `SPEC-qa-all.md` section 10 pinned in `testdata/deviations.json`), and the real tree:
`test-qa-changed.bash` reads the same table, and the docs gate checks it against this page.

| Script                       | Checks                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        | Files                                                                                                                                                                                                                              |
| ---------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `qa-bash.bash`               | The Go tool `src-go/qa/bash` (spec `SPEC-qa-bash.md`): `bash -n` (always) + shellcheck (**required** — exits 2 if absent, Plan 00075), run with `--norc --external-sources` and an empty `SHELLCHECK_OPTS`, so no `.shellcheckrc` or environment option can change the rules. Exits 2 if discovery finds **0 files**, and (Plan 00076) if it misses **any tracked shell script**. **shellcheck `error` AND `warning` findings GATE** (raised in Plan 00075 — SC2155 is this repo's own defect class); `info`/`style` advisory. **Suppression is gated too** (SPEC S16-S20): a `# shellcheck disable=` directive in any gated file fails unless `scripts/shellcheck-disable.allowlist` records it (a per-file count and codes that only move down, compared with the merge-base so an entry cannot be added or raised); `disable=all` never passes; a `shell=` that contradicts the file's shebang fails. `qa-changed` runs the same check on the changed files (`shell-directives`). **Mode is gated** (SPEC X1, issue #690) for the bash files this gate discovers, not for every script in the repository: a gated file under `scripts/` or `.github/` with a shebang that git records `100644` fails, because it is run by path and dies in CI with `Permission denied`; the fix is `git update-index --chmod=+x <file>`. A shebang means executable even for a file that is also sourced; a symlink, a file with no shebang (a sourced library) or one not yet tracked is not judged. `qa-changed`'s `shell-directives` check judges the mode of the changed files too.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   | Repo-owned bash (excludes `roles/vendor`, `.claude/hooks-daemon`, `.claude/ccy`, `.claude/skills`)                                                                                                                                 |
| `qa-python.bash`             | Go (`src-go/qa/python`, spec `SPEC-qa-python.md`): one `python3 -I` compile of every file (nothing written into the tree) + ruff (`--no-cache`; exit ≥ 2 = hard fail; no `--fix` mutation). Scope is what git would publish. Exits 2 if discovery finds **0 files**, if ruff does not list **every** file it was given (`ruff check --show-files`), or if `.qa-versions` has no single `RUFF=` pin. A ruff of another version than the pin **fails** the gate (exit 1) without linting. A `.j2` with a Python shebang is **rendered then compiled** — `{{ … }}` → `None`; a `{% … %}` statement is a hard failure, never a skip                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               | Repo-owned Python files — discovered by extension **or shebang, regardless of file mode**; plus Python `.j2` templates, syntax-checked but not linted                                                                              |
| `qa-patterns.bash`           | Semgrep rules from `.semgrep/bash-conventions.yml` (`\|\| echo` and other error-hiding patterns), applied by the Go tool `src-go/qa/patterns` (script is a build-and-run wrapper; spec `SPEC-qa-patterns.md`). Scans only what git would publish, in a temp mirror so coverage does not depend on file mode, and exits 2 if any discovered file is absent from `.paths.scanned`, could not be parsed, or the rules fail their fixture self-test (Plan 00076); also [ccy-container-default-pids-limit](#ccy-container-default-pids-limit)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      | Repo-owned bash                                                                                                                                                                                                                    |
| `qa-gh-scopes.bash`          | Semgrep rules `gh-scope-outside-ssot` and `owner-question-number` (`.semgrep/gh-scopes.yml`, proven against `.semgrep/gh-scopes.fixture` every run): a GitHub OAuth scope named anywhere but its single source, or a decision cited by the number of a question in a private room. The Go tool `src-go/qa/ghscopes` (script is a build-and-run wrapper; spec `SPEC-qa-gh-scopes.md`) hands semgrep every file git would publish by name and exits 2 if one it should have read is absent from `.paths.scanned` and `.paths.skipped`, if semgrep reports any error, or if nothing was scanned. See [gh-scope-outside-ssot](#gh-scope-outside-ssot)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             | Every tracked regular file, any language, minus `scripts/qa-trees.tsv` (but `.semgrep` and the `.claude/ccy` project files) and the rule's excludes                                                                                |
| `qa-find-race.bash`          | Semgrep rule `find-race-negated-stat-test` (`.semgrep/find-race.yml`, proven against `.semgrep/find-race.fixture` every run): a find that ignores readdir races and matches on a negated stat test, which a file deleted during the walk satisfies (issue #152); and `find-owner-uid-only`, a find that judges a file's owner by its uid and never its gid (issue #563). The engine of `src-go/qa/ghscopes` run with its `FindRace` spec (command `src-go/qa/cmd/qa-find-race`), with the same scope and coverage refusals as `qa-gh-scopes.bash`. See [find-race-negated-stat-test](#find-race-negated-stat-test) and [find-owner-uid-only](#find-owner-uid-only)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            | Every tracked regular file, any language, minus `scripts/qa-trees.tsv` (but `.semgrep` and the `.claude/ccy` project files) and the rule's excludes                                                                                |
| `qa-arch-pin.bash`           | Semgrep rule `arch-pinned-artefact` (`.semgrep/arch-pin.yml`, proven against `.semgrep/arch-pin.fixture` every run): a download, package or image fixed to one CPU architecture with no selection by the architecture the build or host runs on (Plan 00243). Blocking, with no allowlist. The engine of `src-go/qa/ghscopes` run with its `ArchPin` spec (command `src-go/qa/cmd/qa-arch-pin`), with the same scope and coverage refusals as `qa-gh-scopes.bash`; `qa-changed` runs it whole for a change to any file kind it guards (a Dockerfile, a play, task or vars file, a `files/` tool, a workflow, an installer, a helper or Go command) and when its rule, fixture, wrapper or tool change, and `qa-all` and CI judge every change. See [arch-pinned-artefact](#arch-pinned-artefact)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              | Every tracked regular file, any language, minus `scripts/qa-trees.tsv` (but `.semgrep`, the `.claude/ccy` project files and `.claude/ccy/Dockerfile`) and the rule's excludes                                                      |
| `qa-argv-leak.bash`          | Semgrep rules `secret-in-argv` (`.semgrep/argv-leak.yml`, proven against `.semgrep/argv-leak.fixture.yml` every run): a passphrase, password or other secret on a process's command line, or rendered by Ansible into one (a task's command text, `environment:`) (issue #220). Blocking, with no allowlist. The engine of `src-go/qa/ghscopes` run with its `ArgvLeak` spec (command `src-go/qa/cmd/qa-argv-leak`), with the same scope and coverage refusals as `qa-gh-scopes.bash`; `qa-changed` runs it whole as check `argv-leak` for a change to a shell script, a play, task or vars file, a `files/` tool, a workflow, an installer, a helper or Go command, and when its rules, fixture, wrapper or tool change. See [secret-in-argv](#secret-in-argv)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               | Every tracked regular file, any language, minus `scripts/qa-trees.tsv` (but the `.claude/ccy` project files) and the rule's excludes                                                                                               |
| `qa-place-issued-token.bash` | Semgrep rule `token-bundle-into-place-issued` (`.semgrep/place-issued-token.yml`, proven against `.semgrep/place-issued-token.fixture` every run): a token-credential bundle piped into `teamchat seat place-issued`, which places only a pool seat's password (issue #248). Blocking, with no allowlist. The engine of `src-go/qa/ghscopes` run with its `PlaceIssuedToken` spec (command `src-go/qa/cmd/qa-place-issued-token`), with the same scope and coverage refusals as `qa-gh-scopes.bash`; `qa-changed` runs it whole as check `place-issued-token` for a change to the user docs, the `CLAUDE/` tree or teamchat's Go, and when its rule, fixture, wrapper or tool change. See [token-bundle-into-place-issued](#token-bundle-into-place-issued)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   | Every tracked regular file, any language, minus `scripts/qa-trees.tsv` (but the `.claude/ccy` project files) and the rule's excludes                                                                                               |
| `qa-boot-hold.bash`          | Semgrep rules `unit-holds-boot-target` and `unit-local-bin-off-path` (`.semgrep/boot-hold.yml`, proven against `.semgrep/boot-hold.fixture` every run): a systemd unit a boot target wants, whose declared start is longer than 90 s and that is not ordered after that target, so boot waits for it (issue #263); a unit that runs a command from `~/.local/bin` without that directory on its PATH (fedora-desktop#635). Blocking, with no allowlist. The engine of `src-go/qa/ghscopes` run with its `BootHold` spec (command `src-go/qa/cmd/qa-boot-hold`), with the same scope and coverage refusals as `qa-gh-scopes.bash`; `qa-changed` runs it whole as check `boot-hold` for a change to a `files/` unit or template, a play or task, a helper or Go outside the QA module, and when its rule, fixture, wrapper or tool change. See [unit-holds-boot-target](#unit-holds-boot-target)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                | Every tracked regular file, any language, minus `scripts/qa-trees.tsv` (but the `.claude/ccy` project files) and the rule's excludes                                                                                               |
| `qa-gh-poll.bash`            | Semgrep rules `github-poll-too-often`, `github-runs-filtered-lookup` and `ci-fetch-unbounded` (`.semgrep/gh-poll.yml`, proven against `.semgrep/gh-poll.fixture` every run): a script, recipe or hint that polls GitHub more often than once a minute (gh's run or checks watcher without an interval of 60 s or more), or that looks a commit's runs up through a filter GitHub applies (a lagging index), or a CI download with no retry or no bound on the whole transfer. Each rule's findings are printed and counted under its own name (issue #492). Blocking, with no allowlist. The engine of `src-go/qa/ghscopes` run with its `GHPoll` spec (command `src-go/qa/cmd/qa-gh-poll`), with the same scope and coverage refusals as `qa-gh-scopes.bash`; `qa-changed` runs it whole as check `gh-poll` for a change to a shell or Python script, a document, a workflow, a play, task or vars file, a `files/` tool, a helper or Go, and when its rule, fixture, wrapper or tool change. See [github-poll-too-often](#github-poll-too-often)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            | Every tracked regular file, any language, minus `scripts/qa-trees.tsv` (but the `.claude/ccy` project files) and the rule's excludes                                                                                               |
| `qa-secret-screen.bash`      | Semgrep rules `secret-on-normal-screen`, `secret-read-echoed`, `secret-on-normal-screen-python` and `secret-on-normal-screen-ansible` (`.semgrep/secret-screen.yml`, each proven against its fixture `.semgrep/secret-screen.bash`, `.py` and `.fixture.yml` every run): a password, token or key written to a terminal's normal screen, where the scrollback and tmux history keep it (issues #255 and #261). Blocking, with no allowlist. The engine of `src-go/qa/ghscopes` run with its `SecretScreen` spec (command `src-go/qa/cmd/qa-secret-screen`); `qa-changed` runs it whole as check `secret-screen` for a shell or Python file anywhere, a play, task or vars file, a `files/` tool or template, a helper or the vault helper, and when its rules, fixtures, wrapper or tool change. Go is the project rule `project_secret_scrollback`'s. See [secret-on-normal-screen](#secret-on-normal-screen)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                | Every tracked regular file but Go, documents and test suites, minus `scripts/qa-trees.tsv` (but the `.claude/ccy` project files) and the rules' excludes                                                                           |
| `qa-prompt-git.bash`         | Semgrep rule `host-prompt-git-unhardened` (`.semgrep/prompt-git.yml`, proven against `.semgrep/prompt-git.fixture` every run): a shell prompt given a git that is not hardened (Plan 00266 review 4, #445). The engine of `src-go/qa/ghscopes` run with its `PromptGit` spec (command `src-go/qa/cmd/qa-prompt-git`), with the same scope and coverage refusals as `qa-gh-scopes.bash`. See [host-prompt-git-unhardened](#host-prompt-git-unhardened)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         | Every tracked regular file but plan documents and changelogs, minus `scripts/qa-trees.tsv` (but the `.claude/ccy` project files)                                                                                                   |
| `qa-notice-stack.bash`       | Semgrep rule `repeated-notice-stacks` (`.semgrep/notice-stack.yml`, proven against `.semgrep/notice-stack.fixture` every run): a systemd unit started again and again (a start limit, or `Restart=` other than `no`) that runs `notify-send` without `--replace-id`, so each run stacks a new desktop notice (#565). The engine of `src-go/qa/ghscopes` run with its `NoticeStack` spec (command `src-go/qa/cmd/qa-notice-stack`), with the same scope and coverage refusals as `qa-gh-scopes.bash`. See [repeated-notice-stacks](#repeated-notice-stacks)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    | Every tracked regular file but plan documents and changelogs, minus `scripts/qa-trees.tsv` (but the `.claude/ccy` project files)                                                                                                   |
| `qa-exit-count.bash`         | Semgrep rule `exit-count-read-as-code` (`.semgrep/exit-count.yml`, proven against `.semgrep/exit-count.py` every run): Python that hands rpm (or rpmkeys, rpmquery, rpmverify) a list of arguments and compares its exit status, the number of arguments that failed, with a fixed code such as `1` or `in (0, 1)` (Plan 00286). The engine of `src-go/qa/sttrules` run with its `ExitCount` spec (command `src-go/qa/cmd/qa-exit-count`), with the same scope and coverage refusals as `qa-stdin-wait.bash`. See [exit-count-read-as-code](#exit-count-read-as-code).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        | Every tracked regular file but this rule's own, minus `scripts/qa-trees.tsv` (but the `.claude/ccy` project files); the rule reads Python only                                                                                     |
| `qa-statvfs-size.bash`       | Semgrep rule `statvfs-block-size` (`.semgrep/statvfs-size.yml`, proven against `.semgrep/statvfs-size.py` every run): Python that sizes a statvfs block count (`f_blocks`, `f_bfree`, `f_bavail`) by anything but the fragment size `f_frsize`, such as the I/O size `f_bsize` (Plan 00290, issue #657). The engine of `src-go/qa/sttrules` run with its `StatvfsSize` spec (command `src-go/qa/cmd/qa-statvfs-size`), with the same scope and coverage refusals as `qa-stdin-wait.bash`. See [statvfs-block-size](#statvfs-block-size).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      | Every tracked regular file but this rule's own, minus `scripts/qa-trees.tsv` (but the `.claude/ccy` project files); the rule reads Python only                                                                                     |
| `qa-path-run-import.bash`    | Semgrep rule `path-run-import-unbootstrapped` (`.semgrep/path-run-import.yml`, proven against `.semgrep/path-run-import.py` every run, its two all-silent fixtures `.semgrep/path-run-import-nomain.py` and `.semgrep/path-run-import-bootstrapped.py` held silent by the command's tests): a Python file with a `__main__` block that imports this repository's `helpers` or `tests` package before putting the checkout root on `sys.path`, so a run by path fails with ModuleNotFoundError (issue #708). The engine of `src-go/qa/sttrules` run with its `PathRunImport` spec (command `src-go/qa/cmd/qa-path-run-import`), with the same scope and coverage refusals as `qa-stdin-wait.bash`. See [path-run-import-unbootstrapped](#path-run-import-unbootstrapped).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      | Every tracked regular file but this rule's own, minus `scripts/qa-trees.tsv` (but the `.claude/ccy` project files); the rule reads Python only                                                                                     |
| `qa-temp-exclusive.bash`     | Semgrep rules `temp-not-exclusive` (shell) and `temp-not-exclusive-python` (`.semgrep/temp-exclusive.yml`, proven against `.semgrep/temp-exclusive.fixture` and `.semgrep/temp-exclusive.py` every run): a temporary created without an exclusive create under a guessable name and renamed into place, so a link planted at the name is followed (Plan 00265 R36). The engine of `src-go/qa/ghscopes` run with its `TempExclusive` spec (command `src-go/qa/cmd/qa-temp-exclusive`), with the same scope and coverage refusals as `qa-gh-scopes.bash`. See [temp-not-exclusive](#temp-not-exclusive). Also `suite-dir-in-scratch`, shell and Python: a test's directory made straight in `untracked/scratch` (issue #787, [suite-dir-in-scratch](#suite-dir-in-scratch))                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     | Every tracked regular file but documents and Go, minus `scripts/qa-trees.tsv` (but the `.claude/ccy` project files)                                                                                                                |
| `qa-walk-open.bash`          | Semgrep rule `walk-opens-non-regular-file` (`.semgrep/walk-open.yml`, proven against `.semgrep/walk-open.py` every run): Python that opens an entry a directory walk found without checking it is a regular file, so a named pipe blocks it for ever (issue #191). The engine of `src-go/qa/sttrules` run with its `WalkOpen` spec (command `src-go/qa/cmd/qa-walk-open`), with the same scope and coverage refusals as `qa-hook-handler-rules.bash`; `qa-changed` runs it over each changed Python file as `walk-open-files`, and whole as `walk-open` when the rule, fixture, wrapper or tool change. See [walk-opens-non-regular-file](#walk-opens-non-regular-file). The same command runs the judge of `proc-read-ends-with-process` (Python's syntax tree, `src-go/qa/sttrules/procread.py`, proven against `.semgrep/proc-read.py` every run): a process's `/proc` file read without taking its end as an answer (issue #797); see [proc-read-ends-with-process](#proc-read-ends-with-process)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         | Every tracked Python file (extensionless scripts found by shebang)                                                                                                                                                                 |
| `qa-stdin-wait.bash`         | Semgrep rule `stdin-read-unbounded` (`.semgrep/stdin-wait.yml`, proven against `.semgrep/stdin-wait.py` every run): Python that reads stdin directly instead of through `helpers/stdin_text`, so an open pipe that nothing writes to or closes holds it silently for ever (issue #260). The engine of `src-go/qa/sttrules` run with its `StdinWait` spec (command `src-go/qa/cmd/qa-stdin-wait`), with the same scope and coverage refusals as `qa-walk-open.bash`; a file the rule's own `paths.exclude` drops is not handed to semgrep (SPEC-qa-speech-to-text-rules S10a). `qa-changed` runs it over each changed Python file as `stdin-wait-files`, and whole as `stdin-wait` when the rule, fixture, wrapper or tool change. See [stdin-read-unbounded](#stdin-read-unbounded)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           | Every tracked Python file (extensionless scripts found by shebang) but `helpers/stdin_text/`, `CLAUDE/Plan/Completed/` and `CLAUDE/Plan/Archive/`                                                                                  |
| `qa-ansible.bash`            | Each check by the ID it reports under: **fail-fast** (`failed_when: false`/`ignore_errors`, bare or quoted in either style, without same-line `# FAIL-FAST-OK:`, case-insensitive; the tool is Go, `src-go/qa/ansible`), **self-ref var** (a self-default var, `x: "{{ x \| default(…) }}"` — the 2.19 recursive-loop footgun `--syntax-check` can't see), **deprecated fact var** (both `ansible_<fact>` and the un-prefixed injected names like `getent_passwd`, which no `ansible_`-anchored pattern can reach), **guessed uid in a runtime path** (a `/run/user/{{ … }}` path), **[regex-backref-escape](#regex-backref-escape)** (a `regex_search`/`regex_replace`/`regex_findall` backreference with the wrong backslash count for its YAML scalar style and Jinja context; each file is parsed as YAML, and the rule is proven against `tests/fixtures/ansible-regex-backref/`), **[regex-class-escape](#regex-class-escape)** (a letter escape such as `\d` or `\s` in a regex pattern of those filters or of the tests `match`/`search`/`regex` that reaches the regex as a literal backslash, or `\b` as a backspace; proven against `tests/fixtures/ansible-regex-class-escape/`), **[root-umask](#root-umask)** (a file users read, created as root under the inherited umask: a system cache such as `fc-cache` rebuilt, or a download, redirect, clone or extraction into `/usr`, `/opt` or `/etc`, with no `umask 022` or readable mode; proven against `tests/fixtures/ansible-root-umask/`), the play-UX rules **[setting-checked-late](#setting-checked-late)**, **[vault-secret-by-hand](#vault-secret-by-hand)**, **[ansible-cli-without-chdir](#ansible-cli-without-chdir)**, **[no-log-hides-failure](#no-log-hides-failure)**, **[probe-before-install](#probe-before-install)** and **[module-built-for-running-kernel](#module-built-for-running-kernel)** (proven against `tests/fixtures/ansible-play-ux/`), **[command-always-changed](#command-always-changed)** (a command task that reports changed on every run; proven against `tests/fixtures/ansible-command-always-changed/`), **[read-skipped-in-check-mode](#read-skipped-in-check-mode)** (a read-only command a later task reads, with no `check_mode: false`, so `--check` skips it; proven against `tests/fixtures/ansible-read-skipped-in-check-mode/`), **[write-into-uncreated-dir-in-check-mode](#write-into-uncreated-dir-in-check-mode)** (a `get_url`, `copy`, `template`, `unarchive` or `assemble` into a directory an earlier task makes, with no `when: not ansible_check_mode`, so `--check` fails for the missing directory; proven against `tests/fixtures/ansible-write-into-uncreated-dir-in-check-mode/`), **[read-of-skipped-write-in-check-mode](#read-of-skipped-write-in-check-mode)** (a `copy` or `unarchive` with `remote_src` reading a file an earlier task writes that `--check` skips, with no `when: not ansible_check_mode` of its own, so the dry run finds the file missing; or a package install after a task that adds a package repository, which `--check` only simulates, with no guard on that task's register; proven against `tests/fixtures/ansible-read-of-skipped-write-in-check-mode/`), **[dracut-into-boot](#dracut-into-boot)** (a dracut run with no output image outside `/boot`, which rewrites the image in `/boot` in place; proven against `tests/fixtures/ansible-dracut-into-boot/`), **[changed-when-on-success](#changed-when-on-success)** (a task of any module whose `changed_when` is true on every run it succeeds, such as its own `rc == 0` or an `or` with it; proven against `tests/fixtures/ansible-changed-when-on-success/`), **[scratch-always-changed](#scratch-always-changed)** (a task that only makes, fills or removes a scratch directory and reports changed on every run; proven against `tests/fixtures/ansible-scratch-always-changed/`), **[pipx-name-not-canonical](#pipx-name-not-canonical)** (a pipx task whose name is not the canonical name pipx keys its venv by, so the module never finds the app and reinstalls it, changed, on every run; proven against `tests/fixtures/ansible-pipx-name-not-canonical/`), **[container-removed-by-name](#container-removed-by-name)** (a container, image or volume removed by a name the file writes, with no label or `stat` in its `when:` showing this repository made it; proven against `tests/fixtures/ansible-container-removed-by-name/`), **[remote-dir-copy](#remote-dir-copy)** (a `remote_src` copy of a directory, whose `mode` sets the copied files on no ansible-core release: before 2.21 it reaches the directories too, from 2.21 each file keeps its source's mode; proven against `tests/fixtures/ansible-remote-dir-copy/`), **[checkout-by-home-path](#checkout-by-home-path)** (the repository's own checkout named by its usual clone path `~/Projects/fedora-desktop` instead of `{{ root_dir }}`; proven against `tests/fixtures/ansible-checkout-by-home-path/`), **[ccy-tree-from-checkout](#ccy-tree-from-checkout)** (the checkout's ccy tree read by a play, though hosts install ccy from the pinned release; proven against `tests/fixtures/ansible-ccy-tree-from-checkout/`), **[system-write-without-become](#system-write-without-become)** (a play's task that writes a root-only path, or gives a file to root, without running as root; proven against `tests/fixtures/ansible-system-write-without-become/`), **[hardening-in-optional-play](#hardening-in-optional-play)** (a kernel hardening setting such as `kernel.yama.ptrace_scope` set in a play `playbook-main.yml` does not always import; proven against `tests/fixtures/ansible-hardening-in-optional-play/`), **[image-build-arg-volatile](#image-build-arg-volatile)** (an image build given a `--build-arg` or `--label` that is new on every commit or run; proven against `tests/fixtures/ansible-image-build-arg-volatile/`), **[shell-snapshot-dropped-name](#shell-snapshot-dropped-name)** (a function of an interactive shell include that calls a single-underscore function or reads an unexported global, both of which Claude Code's shell snapshot leaves out; proven against `tests/fixtures/ansible-shell-snapshot-dropped-name/`), **[deployed-command-verb-unchecked](#deployed-command-verb-unchecked)** (a call, with a verb or flag, of a command another play installs, with no check before it that the installed copy has that verb, so a host whose copy is older fails with the command's usage error; proven against `tests/fixtures/ansible-deployed-command-verb-unchecked/`), **[play-git-directory-unchecked](#play-git-directory-unchecked)** (git run by a play, in shell written in a play or in the installer's shell, but not in the scripts under `files/`, in a directory nothing showed to be the top of its own checkout), **[install-guard-trusts-record](#install-guard-trusts-record)** (an install skipped on a record it writes itself, with no stat of the artefact it installs; proven against `tests/fixtures/ansible-install-guard-record/`), **[filter-list-unchecked](#filter-list-unchecked)** (an input list that picks from another by membership with no check that each of its names is there; proven against `tests/fixtures/ansible-filter-list-unchecked/`), **[duplicate-managed-block](#duplicate-managed-block)** (two tasks in any plays or task files that write the same `blockinfile` block or `lineinfile` line of a file with different content; proven against `tests/fixtures/ansible-duplicate-managed-block/`), **[sudoers-rule](#sudoers-rule)** (a sudoers rule whose target its user can modify or steer, or a NOPASSWD rule no host variable can turn off), **[probe-failure-permits](#probe-failure-permits)** (a task that stops, removes or resets live state, run when a probe failed as one side of an `or`; proven against `tests/fixtures/ansible-probe-failure-permits/`), **[probe-exit-read-as-answer](#probe-exit-read-as-answer)** (a probe run with `failed_when: false` or `ignore_errors` whose exit another task reads two ways, success one answer and any failure the other, or whose output another task reads with its exit read nowhere, so a probe that could not run gives the negative answer; proven against `tests/fixtures/ansible-probe-exit-read-as-answer/`), **[policy-unit-by-side-effect](#policy-unit-by-side-effect)** (a policy unit Fedora's preset enables, such as firewalld, sshd or avahi-daemon, installed (a comps group too), started, reloaded or enabled, or pulled in by a unit's `Wants=` or `Requires=`, in a file not recorded as owning it in `policyowners.tsv`; proven against `tests/fixtures/ansible-policy-unit-by-side-effect/`), **scope** and **audience** (one valid `vars.scope` and `vars.audience` per playbook, each with its canonical guard where one is due), and **hygiene** (playbook shebang + exec bit). The complete list is `./scripts/qa-ansible.bash --help`, built from the tool's one catalogue of its checks, as are its pass line and the report's failure messages (issue #659) | `playbooks/ tasks/ vars/ environment/ roles/` (excludes `roles/vendor`), `*.yml`/`*.yaml`, only files git would publish (gitignored files are never read); a symlink to a directory or a dangling one is exit 2                    |
| `qa-ansible-syntax.bash`     | `ansible-playbook --syntax-check` on every playbook — a file with a top-level `- hosts:` **or `- import_playbook:`** (Plan 00081 F9/F14: deriving from `hosts:` alone dropped `playbook-main.yml`). Parse-only — safe in the CCY container. The tool is Go (`src-go/qa/ansiblesyntax`, spec `SPEC-qa-ansible-syntax.md`); it checks four playbooks at a time and reports in path order, and exits 2 up front when `ansible-playbook`, `ansible.cfg` or the vault password file the config names is missing. The pass line states the breakdown, so a coverage change is visible. Given playbooks (`qa-ansible-syntax.bash PLAYBOOK...`, relative to the root) it checks those only, with the same prerequisites and no discovery; a named file that is not a playbook is exit 2 (a task file is checked through a playbook that imports it). `qa-changed` runs it that way over the playbooks a change selects (issue #222)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   | **Repo-wide**, not a fixed path list; excludes vendor/upstream trees. Includes playbooks under `CLAUDE/Plan/**`                                                                                                                    |
| `qa-js.bash`                 | Go (`src-go/qa/js`, spec `SPEC-qa-js.md`): `node --check` on every JavaScript file git would publish (`.js`, `.mjs`) + the project's ESLint 8 over those under `extensions/`, run as `--no-eslintrc --config extensions/.eslintrc.json --no-inline-config` so a nested config or an `eslint-disable` comment cannot weaken the rules, with the proof that ESLint read every file it was given (`qa-changed`'s per-file eslint runs the same way and is judged by the same code). `--no-inline-config` also makes `/* global X */` and `/* eslint-env */` comments inert: a global or environment a GJS file needs goes in `extensions/.eslintrc.json`. No `eslint-disable` exists in the tree, so there is no suppression allowlist                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           | Repo-owned `.js` (excludes vendor/node_modules) + `extensions/`                                                                                                                                                                    |
| `qa-docs.bash`               | Link targets exist; every `#anchor` matches a real heading; every play imported by `playbook-main.yml` is named in both `docs/playbooks.md` and `docs/architecture.md`; every `playbooks/…yml` path written in those documents, `run.bash`, `scripts/` and `files/` is a tracked playbook (issue #109: a command naming a moved play; test suites and `testdata/` are not read, a tracked symlink is skipped, and a pattern, expansion, `...` or `<name>` placeholder is no path, so write an example as `play-<name>.yml`); every `CLAUDE/*.md` has an index row; a heading that is only the name of a rule or a gate stands once in its document (issue #794); every gate in `scripts/qa-gates.tsv` has a row in these tables and every row is a gate that runs (Plan 00070; the Go port, Plan 00192, reads Markdown with a CommonMark parser, `playbook-main.yml` as YAML and the gate table with the loader `qa-all` uses)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                | Core docs only — `docs/`, everything under `CLAUDE/` (daemon-owned `CLAUDE/core/` included), `README.md`, `*/CLAUDE.md`, `.claude/rules/`; the playbook-path check also `run.bash`, `scripts/`, `files/`. **Not** `CLAUDE/Plan/**` |
| `qa-go-qa.bash`              | The Go gate: go-qa-ci's `go-qa`, pinned by the `tool` directive of `src-go/qa/go.mod` (one require, which also gives the project rules driver its `driver.Main`; nothing installed system-wide: go-qa installs its own pinned tools, `tools.lock` in go-qa-ci, into its cache on the first run) and configured by `src-go/qa/go-qa.toml`, over both modules (`src-go` and the nested `src-go/qa`, kept apart so the QA tooling's dependencies stay out of the shipped binaries; `src-go`'s own are vendored and judged by `qa-go-deps`). It runs `go-qa run --no-fix` (formatting is checked, not rewritten; with `CI` set go-qa rewrites its checkout and then fails on the change): formatting (gofumpt, goimports), golangci-lint over `src-go/.golangci.yml` (the qa module links to it), `go vet` with go-qa-ci's bundled analyzers and the project rules ([GoProjectRules.md](GoProjectRules.md), `project_package_tests` among them: every package has tests), dead code, govulncheck, `go mod tidy -diff` and `go mod verify`, `go build`, `go test -race` (with Go's test cache in a local run, in source order; a CI run, where `CI=true` reaches go-qa through `qa-all` and `qa-changed`, is forced: `-shuffle=on -count=1`, uncached; in diff mode `-race` covers the changed packages only, their importers' tests run without it) (that includes `internal/freeze/golden`, the replay of what the deleted bash `podfreeze` and `lxcfreeze` printed, scenario by scenario: any difference from the recorded bytes must be a numbered bug pinned in `deviations.json`; the freeze tools have no bash suite, their rows in `scripts/go-binary-suites.tsv` say `qa-go`) and a 90% statement coverage floor per module; the busfailpoints `[[stage]]`s of `go-qa.toml` (`teamchat-failpoints-lint`, `-vet` and `-test`) add golangci-lint, `go vet` and `go test -race -shuffle=on -count=2` over `internal/teamchat` (every test twice, so one that leaves package state behind fails) built with `-tags busfailpoints`, the only build its armed failpoints and crash scenarios exist in (the build tags: [src-go/CLAUDE.md](../src-go/CLAUDE.md#build-tags))); the `project-rules-tagged` stage builds the driver once and runs the project rules over the packages built with `-tags busfailpoints`, `tuwunel`, `ccyteamstest` and `difftest`, the builds the analyzers stage does not see (every pair is run, and any failing pair fails the stage). The three failpoints stages, `project-rules-tagged` and `teamchat-cross-build` are `when = "full"`: they run in `qa-all` (the full run on every protected-branch push) and never in a `--changed` run, local or CI's diff run. The project record and the suppression check are off until the owner signs a record (Plan 00191). A missing `go` is exit 2 (`play-golang.yml` installs it); a pinned tool go-qa cannot install is a failure, never a skip                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   | `src-go/`, both modules; `qa-changed.bash` runs it in go-qa's diff mode (`--changed --base`) for a change inside `src-go/`, whole otherwise                                                                                        |
| `qa-bash-limits.bash`        | Tooling is Go (CLAUDE.md, [src-go/CLAUDE.md](../src-go/CLAUDE.md)): every bash file (`*.bash`, `*.sh`, `*.bash.j2`, or any file, whatever its name, whose first line is a bash/sh shebang, or a `.j2` with one after only Jinja lines; tracked and untracked-not-ignored) is parsed with `mvdan.cc/sh` and stays within 60 code lines, 90 statements, 4 functions, no associative arrays, no interactive UI (gum, fzf, whiptail, dialog, select ...), no data parsing (a second `jq`, `python -c`, `yq`), or is on the ratchet allowlist `scripts/bash-limits.allowlist` at its measured size. The measure is defined in the package doc of `src-go/qa/bashlimits`. A listed file may shrink and never grow or gain a flag; one under its record, within limits or gone fails until `scripts/qa-bash-limits.bash --update` lowers or removes the entry (`--update` never raises a record, adds an entry, or drops one whose file still exists, so a rename or a move into an exempt path cannot launder a file). A file renamed in the same change keeps its record under the new path: against the base, an added entry passes when an entry whose file is gone records at least as much, and each gone entry covers one added entry. The allowlist carries the measurer version (`# measurer: N`); a change to the measure raises `MeasurerVersion` and the allowlist is rewritten once with `--remeasure`, the only time a record may go up. The base: `QA_BASH_LIMITS_BASE`, else the merge-base of HEAD and origin's default branch (so committed-but-unpushed raises fail locally); CI uses the merge-base with the default branch, or the previous head for a push to the default branch, whose runs are never cancelled. A base without an allowlist, or no derivable base, is an error. Exempt, in `src-go/qa/bashlimits/exempt.go` each with its reason: test suites (`scripts/test-*.bash`, `tests/`), plan-folder scripts, vendored and daemon-owned trees; single daemon-owned files (`CLAUDE/Plan/mkplan.bash`) are named one by one in `DaemonOwnedFiles` (`daemonowned.go`), each exempt only while a hooks-daemon upgrade commit names it in its `UPGRADE_METADATA` `modified_files`, the one way an allowlisted file that still exists may leave the allowlist. The same run holds every bash file it finds but vendored, daemon-owned and `.semgrep/` ones, exempt or not, to the rule [assignment-masks-substitution-failure](#assignment-masks-substitution-failure), with no allowlist. The nested QA module `src-go/qa` holds the code (its parser dependency stays out of the shipped binaries); the script builds the command into a private directory under the cache                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               | whole tree; `qa-all.bash` hard gate; `qa-changed.bash` runs it for any changed bash file, the allowlist, a path on the allowlist or its Go source                                                                                  |
| `qa-private-names.bash`      | As the gate, `tree HEAD`: install-specific names stay out of this public repository (Plan 00245 Phase 3; Go in `src-go/qa/privatenames`): no tracked file, path or line names an agent team, seat, container, host or client project, learned from the agent bus and the machine's names into `<git dir>/private-terms` (never tracked, never printed; findings give the place and the source only). A member or team name equal to a public repository of the organisation owning the checkout is public, not a term (#490): the names are listed with `gh` and kept in `<git dir>/public-repos`, fetched when absent and by `refresh` and `pin`. The list may start with a `# private-terms format N` line, which this scanner reads and does not yet write (a scan or refresh over a headed list writes it back without one), and every scan prints the list file with its counts; a header naming a newer format, or no whole number, is refused (exit 2) and the list left as it is, never salvaged. Once a later change writes the header, a checkout whose scanner predates this reader refuses the list with "damaged at line 1", and the remedy is to merge the F44 tip into that branch, never `refresh` with the old code (it re-adds public terms). The same tool is the `pre-commit` check on added lines and the `pre-push` check on every commit pushed ([SecurityRules.md](SecurityRules.md), [scripts/git-hooks/README.md](../scripts/git-hooks/README.md)). In a CCY container (the checkout under `/workspace`) a list that cannot be built is exit 2, never a skip; on a machine with no agent bus and no list (CI) it prints `SKIPPED` and passes, because there is nothing to judge against.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |                                                                                                                                                                                                                                    |
| `qa-nested-scratch.bash`     | Defence Before Fix, the class "tool scratch committed under a nested `untracked/` directory" (a 9.6 MB build output under `src-go/untracked/scratch/` was committed because `.gitignore` ignored only the top-level `untracked/*`, then deleted by a later commit of the same push): no commit may ADD a path with an `untracked/` segment other than the top-level `untracked/.gitignore`, nor a file over 5 MiB anywhere (Go: `src-go/qa/nestedscratch`). Modes: `staged` (the `pre-commit` hook), `push REMOTE URL` (the `pre-push` hook, every commit the remote lacks), `range ARG...` (CI's diff-mode step "Refuse nested untracked/ scratch", from the base to HEAD: each commit's own additions, so an added-then-deleted file is found) and, as the gate, `tree HEAD` (every tracked file); `qa-changed` runs the same `tree HEAD` as its `nested-scratch` check whenever any changed file still exists (a post row of `scripts/qa-routing.tsv`). Proven red on the incident by `TestRealRepositoryAddedThenDeletedFileIsRedInTheRangeAndGreenOtherwise`. Exit 0 clean, 1 findings, 2 cannot judge.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |                                                                                                                                                                                                                                    |
| `qa-gitleaks.bash`           | CI's gitleaks secret scan, run before the push (issue #329): `gitleaks dir . --redact --no-banner --verbose`, CI's own command, over a scratch copy of what a commit of the work tree would carry (the tracked files as they are on disk and the untracked files git would add; never an ignored file, which no checkout has), so it reads the tree's own `.gitleaks.toml`. With `push REMOTE URL` it scans each pushed commit's own tree, from git's ref lines on stdin; the `pre-push` hook runs it so. A secret is exit 1, findings redacted; no gitleaks (the host gets it from `play-python.yml`, pinned by `GITLEAKS` in `.qa-versions`), bad usage or a failed scan is exit 2. `qa-changed` runs it whole once any changed file still exists. Proven by `test-qa-gitleaks.bash`, which plants a fake token built at run time.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |                                                                                                                                                                                                                                    |
| `qa-toolchain.bash`          | Runs FIRST, as a hard gate: every tool a gate runs (ruff, semgrep, shellcheck, golangci-lint, gitleaks) is installed at the version `/.qa-versions` pins, and go is not older than the higher `go` directive of `src-go/go.mod` and `src-go/qa/go.mod`. A mismatch, an absent tool or a version that cannot be read fails this gate and lets the rest run — exit 1 (the machine is wrong; exit 2 is the gate being unable to judge); exit 2 is only for pins or a go.mod it cannot parse (`.qa-versions` is parsed as plain `KEY=VALUE` lines, never sourced). The tool is Go (`src-go/qa/toolchain`, command `src-go/qa/cmd/qa-toolchain`, specification `SPEC-qa-toolchain.md` T1-T16); `qa-changed` runs it whole when the pins, either `go.mod`, its wrapper, package or command change (see "The QA Toolchain Is Pinned")                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                | The machine, not any file                                                                                                                                                                                                          |

The further gates below run inside `qa-all.bash` as **hard, non-structural** checks —
they are rows of kind `gate` (or `drift`, `helpers`), not report stages, so they have no
JSON to merge. Any one of them fails the run, and the gates after it still run:

| Gate                                        | Checks                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| ------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `qa-teamchat-separate.bash`                 | the gate `teamchat-keeps-off-v1` (Plan 00209 D 4.1): no file v2 of the agent-team bus owns holds a v1 name of `src-go/qa/teamchatseparate/v1-names.txt`. The scope is what `git` would publish under `src-go/internal/teamchat/` (bar the two named homes of deliberate v1 references, `v1names` and `migrate/v1`), `src-go/cmd/teamchat*`, `files/`, `tasks/` and `vars/` below a `teamchat*` component, and any `play-teamchat*.yml` or `.yaml` under `playbooks/imports/`; a v2 play or task file may name only those files and the shared ones the gate lists (`tasks/build-go-command.yml`), each path judged where it leads; the remaining references are rows of `allowed.tsv` with a reason, one row per line, and a row that allows nothing, or names on more than one line, fails. The tool is Go (`src-go/qa/teamchatseparate`; `qa-changed` runs it whole when a v2 file or the gate's own files change); exits 2 when no v2 file is in scope or the list or allowlist is missing or malformed. `src-go/internal/teamchat/paths`' unit test reads the same list                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `qa-seat-text.bash`                         | the gate `seat-number-text` (Plan 00265 R90, Defence Before Fix): no doc, embedded help or launcher message tells a person to type or pick a seat number. The shapes are `src-go/qa/seattext`'s `Finding`, which the Go rule `project_seat_number_text` uses for Go strings. The scope is what `git` would publish of `docs/**/*.md` but `docs/ccy-changelog.md` (history), `src-go/**/usage.txt` and `help.txt`, judged line by line (a handle's format and a path's directory are not findings), and the `print_error`, `echo`, `printf` and here-document lines of `files/var/local/claude-yolo/` and `claude-code/` (comments skipped). Agent-facing and machine-facing lines that keep a seat are rows of `src-go/qa/seattext/allowed.tsv` with a reason, one row per line; a row that allows nothing, or more than one line, fails. The tool is Go (`qa-changed` runs it whole when a file in scope or the gate's own files change); exits 2 when no file is in scope or the allowlist is missing or malformed                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| `qa-command-class.bash`                     | the gate `command-class` ([command-class](#command-class), Plan 00286, Defence Before Fix): every command a play or the ccy image's Dockerfile installs into a PATH directory has a row in `src-go/command-classes.tsv` declaring HUMAN, MACHINE or BOTH, every row names an install found (or the program that links it at run time), and a MACHINE command on PATH is named `_<family>-<name>` unless its row records an exemption. Prints `COVERAGE: n of m`. The tool is Go (`src-go/qa/commandclass`); exits 2 when the table is missing or malformed or a play does not parse                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| `qa-nokill-containerwatch.bash`             | the container-watch watchdog (every file `git` would publish ending `.py` under `helpers/containerwatch/`, nested ones included; the tool is ccy's pinned release command `qa-nokill-containerwatch`; and the panel's `containerReport.js` and `sections/containers.js`, which are **named** so a missing one fails the gate rather than being globbed away) has gained no process-termination or container-lifecycle call site, **except** `containment.py`, which is named as the one audited exception and held to a stricter list: a graceful `stop` only, never `kill`/`rm`/`pause`/a force flag                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `qa-deployed-drift.bash`                    | every repo-owned `files/home/.local/bin/` script matches its deployed `~/.local/bin/` copy                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `qa-helper-tests.bash`                      | the `helpers/` unit suite (Plan 00081 F11), in Go (`qa/helpertests`, `SPEC-qa-helper-tests.md`); `--counts-file` reports its size and skip count as data; exit 0 pass, 1 a test failed, 2 no test found, a tracked test lost, counts that disagree with the request or an unreadable verdict                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| `qa-hook-handlers.bash`                     | the project-owned hooks-daemon handlers under `.claude/hooks/handlers/` pass their tests (`**/tests`), run with the daemon's own interpreter (`<daemon>/scripts/lib/resolve_venv.sh python`, never a hardcoded venv name; a linked worktree reads the main checkout's daemon, which is gitignored), isolated (`-I -B`, no pytest plugin autoload), with the project's `pytest` appended to its path: the one the interpreter the venv was built from imports (`sys._base_executable`, never a `python<X.Y>` on `PATH`, so a pyenv global does not change it; `python3-pytest`: the CCY image, and `play-python.yml` on the host), so the venv's modules win and no two Python versions mix. The tool is Go (`src-go/qa/hookhandlers`, K1-K8 in its package doc). Exit 0 pass, 1 a test failed, 2 the daemon, its venv or that `pytest` is missing, naming the fix (Plan 00191 Task 4.6). CI's checkout has no daemon: `.github/workflows/qa.yml` sets `QA_HOOK_HANDLERS_EXEMPT` to its reason, which the gate honours on GitHub Actions only (exit 2 anywhere else), printing `HOOK-HANDLERS-EXEMPT`. "GitHub Actions" is read from the environment (`QA_HOOK_HANDLERS_EXEMPT` set together with `GITHUB_ACTIONS=true`), so a local run can set both on purpose and skip the gate, visibly                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `qa-plan-tests.bash`                        | every active plan folder's own Python tests (`CLAUDE/Plan/NNNNN-*/**/test_*.py`: the tests of its acceptance and triage checkers, which `qa-helper-tests.bash` never read) pass. `Completed/` is not run: a completed plan is frozen history whose checkers ran against code that has since moved on. Each directory holding tests runs in a process of its own, from that directory, as `cd DIR && python3 -m unittest <modules>` would (the runner `helpers/qa_environment/unittest_counts.py --chdir`, so a test imports the checker beside it by name), with no bytecode written and the machine's git configuration kept out; its counts come back as data and must agree with the request. The walk is checked against git's index (`tracked-plan-tests` of `qa/internal/repofiles`). Every folder runs whatever the others did, and each failing one is named. The tool is Go (`src-go/qa/plantests`, P1-P9 in its package doc). Exit 0 pass (also when no active plan has a test), 1 a test failed, 2 a tracked test lost, a name that cannot be imported, or a run that reached no verdict                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| `test-raw-prune.bash`                       | `raw-prune` over scratch trees with synthetic files: stems match case-insensitively and across folders, `--dry-run` lists only the orphans, `--yes` deletes only them, and a folder `find` cannot read stops the run before any delete (#295); skipped as root                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| `test-check-pinned-versions.bash`           | the real `check-pinned-versions.bash` against the real `vars/version-pins.yml`, with a stand-in `gh` on `PATH`: a verdict reached through GitHub's tag list (no release) says `(latest by GitHub's tag order)` beside it, whether up to date or behind, with the tag alone in the LATEST column, and no verdict from `releases/latest` says it (issue #711)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `test-qa-gitleaks.bash`                     | the local gitleaks gate over scratch repositories with a fake GitHub token built at run time (#329): a committed token, one in an uncommitted edit and one in an untracked file git would add are each exit 1, redacted; one in an ignored file is not scanned; push mode scans each pushed commit's tree, and a deleted ref nothing; no gitleaks or bad usage is exit 2                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `test-secret-scan.bash`                     | the pre-commit secret scanner's own unit suite (Plan 00092)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `test-planlib.bash`                         | the `_planlib.inc.bash` regression suite behind every plan script (Plan 00092)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| `test-meta-deploy.bash`                     | `meta-deploy.bash` (the wrapper that builds the Go `meta-deploy` command) and its `meta-deploy.list` queue: a malformed entry, a missing plan script or playbook and a failing unit all stop the batch, a `changed-plays` entry runs `run.bash --changed --yes` at its place in the list, `--only <entry>` runs just the named entries and refuses an unknown one, and the real list validates                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| `test-ccy-token-usage-output.bash`          | the token menu's usage view (`u`) prints only its own display lines: driven through the real fetch-and-redraw path with curl stubbed, every line is classified against the intended display, stray assignment or trace lines fail, stderr must stay empty, and the classifier is checked against known noise first                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `test-ccy-token-import-cleanup.bash`        | the import script `ccy --export-token NAME` prints, run as pasted against a scratch pool: the other `NAME.DATE.token` files are removed only on `CCY_TOKEN_IMPORT_REMOVE_OTHERS=1` or `y` at the prompt (answered on a real terminal via `script`), kept on `0`, `n`, Enter and with no terminal; an undated file, another name or a longer name is never touched; an unknown value refuses before writing; the token value is never printed                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| `test-ccy-ssh-handling.bash`                | ccy's SSH key and agent handling into the container                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| `test-git-signing-declared.bash`            | host commit signing only where the machine declares an identity: `git_signing_declared` under each declared state, every signing task of `play-git-configure-and-tools.yml` inside its gate, and that block run by ansible against a temp HOME — a `github_accounts: {}` box gets no signing and no error, a desktop gets signing, a desktop missing its key fails (Plan 00139 T5.5). Needs `community.general`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `test-git-prompt-hardened.bash`             | the shell prompt's git in a real interactive bash: a checkout's own `core.fsmonitor` runs from bash-git-prompt alone (the control) and not once `files/var/local/git-prompt-hardened.bash` puts `git-prompt-git` first on PATH for the prompt; the branch still shows, the shell's own git is the real one afterwards, and a `.git` linking to another repository is refused with the prompt marked. A stand-in for gitprompt.sh, or the real one with `BASH_GIT_PROMPT_DIR` (Plan 00266 review 4, #445)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `test-teamchat-play-jinja.bash`             | `play-teamchat.yml`'s LXC Jinja rendered by the real ansible against localhost, read from the play, never copied: the input check's LXC conditions over good and bad inputs (each bad one refused by its own condition), the teams each LXC phase acts on with and without `teamchat_only_teams`, the declaration and the per-team stdin, the present phase's `failed_when` (a `reach` line fails the run, a stopped container does not) and the held-back lines shown (Plan 00209 Task 3.3). `TEAMCHAT_PLAY` judges another copy of the play                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `test-kickstart-sudo.bash`                  | the kickstart's first-boot sudo and the passwordless sudo grant. The first-boot wrapper, cut from `fedora-install/ks.cfg` and run with fake ptyxis, git, sudo and run.bash, removes `/etc/sudoers.d/99-fedora-desktop-setup` with `sudo -n` (never a prompt) after run.bash passed or failed and after a failed clone, does nothing once setup is complete, and says why a refused removal is harmless. Only `play-ZZZ-passwordless-sudo.yml` touches the grant or that rule, and it is the last play `playbook-main.yml` imports, so a play run on its own never half-revokes it. Its conditions, rendered by the real ansible over profile × audience × the switch (true, false, undeclared, a typo) × which grants exist when it starts, are walked task by task as a run without the sudo password meets them: no privileged task follows the removal of the last grant, the grant stays exactly on a developer desktop that declares true, the kickstart's rule goes everywhere, and a typo stops the play before any change. Its probes must read `/etc/sudoers` and that rule into what the removals read. `KS_CFG` judges another copy of ks.cfg, `FINAL_PLAY` another copy of the play                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `test-kickstart-preclone.bash`              | the kickstart's pre-clone step, cut from `fedora-install/ks.cfg` and run with a fake `su`, a temp home and a local repository: an empty home gets the checkout, and where the directory is already there the step is refused and changes no file and no commit (issue #791). `KS_CFG` judges another copy of the kickstart                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `test-colour-emoji-fallback.bash`           | the colour emoji fallback `play-fonts.yml` deploys, run through fontconfig with fixture fonts made as BDF text: without it an English-capable symbol font wins every emoji (the defect, reproduced); with it Noto Color Emoji wins them under each generic family, its text font and a terminal font with no generic family, in the single best match and the ordered list, while digits, `#`, `*`, the space and text symbols stay on text fonts. Removing any one rule of the file turns it red (Plan 00185). Runs with `FC_LANG=en`. Needs `fc-cache`, `fc-match`, `fc-list`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `test-qa-tool-pin-converges.bash`           | `play-python.yml` converges an off-pin QA tool: probe, remove (`state: absent`), install, pin, in that order; removal and install select the same probe results; no pipx task sets `force: true`; the removal's `when:` evaluated by ansible keeps a tool at its pin and removes one at another version or missing (Plan 00142)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `test-agent-browser-session-guard.bash`     | the session cap behind ccy's three browser commands: a new session is refused while one is open, reuse and non-launching commands pass, and all three wrappers route through it (Plan 00140)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| `test-agent-mailbox-watch.bash`             | the agent mailbox watcher ([AgentMailbox.md](AgentMailbox.md)) wakes each side once per finished reply, waiting request or message, and makes a missing mailbox mode 0700                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `test-ccy-container-version-hook.bash`      | `scripts/git-hooks/pre-commit` — a change to the Dockerfile, to any file its `COPY` lines take from either build-context root (`files/var/local/claude-yolo/`, `files/opt/claude-yolo/`), or to the pingbus zipapp's sources, or to a non-test file the Go commands of the Dockerfile's builder stage build from (matched by the git pathspecs of the staged `image-source-paths`, the list the play keys the stage on, which must be `lib/ccy-image-source-paths.bash`'s output, read from the stage's `go build` lines and resolved by `go list -deps`, vendored and embedded files included; a synthetic module and the real tree, one probe per package; a builder stage running Go in a form the hook cannot read is rejected; issue 237, rejections tagged `CCY-IMAGE-INPUT`; a new import with the list not regenerated, or a list edited by hand, is rejected `CCY-IMAGE-SOURCES`, issue 285) needs a container version bump, with the LABEL and `REQUIRED_CONTAINER_VERSION` moving together; a deletion counts, and every file `play-claude-yolo.yml` puts into the image must be rejected without a bump while the host-only files under `files/opt/claude-yolo/` must not be judged; the build context holds only copies of tracked files where a `COPY` takes from it, so no play task builds or generates image content there (issue 235: the Dockerfile's builder stage does); and the secret scan's scope: a vendored Go module under `src-go/vendor/` is not scanned when a stand-in `qa-go-deps` passes over the staged tree, a staged vendor change it rejects fails the commit, and it is judged on the index, not the working tree; the same address elsewhere is rejected; and a merge (issue #298, the real `qa-ccy-version-base`): F44 merged into a branch above it passes, the same merge at F44's version with ccy changes on both sides is refused from either side, a branch with no ccy change merging F44 passes, two work branches merge without a bump but never below a parent's version, and the same merges completed cleanly by git run `pre-merge-commit`, which refuses the unbumped one without the per-file secret scan (issue #311) (real hook, throwaway repository) |
| `test-qa-ccy-version-bump.bash`             | `scripts/qa-ccy-version-bump.bash`, the pre-commit ccy version gates over a range or the work tree (issue #428), which `qa-changed`'s `ccy-version-bump` check and CI's full run use: an image source changed with no container bump is refused and named, a bump later in the range passes, a bump reverted later in the range is refused, a LABEL that differs from `REQUIRED_CONTAINER_VERSION` and a library changed without `CCY_VERSION` are refused, an uncommitted or untracked change is judged with the real index untouched, a bad ref cannot judge; and every input the hook counts in this checkout lies under the check's routing roots (real hook, throwaway repositories)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `test-qa-ccy-merge-commits.bash`            | `scripts/qa-ccy-merge-commits.bash`, CI's judgement of the merge at a run's tip by the ccy version gates (issues #311, #472): a merge committed with `--no-verify` whose version equals F44's with ccy changes on both sides is refused and named, a merge buried under the tip is not judged (the landing merge above F44's version passes), a range whose tip is not a merge passes, a merge above F44's version passes, a tip that is not a commit cannot judge (real hook and Go tool, throwaway repositories)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `test-ccy-git-preflight.bash`               | `entrypoint.sh` stops before Claude starts when the container's git cannot read `/workspace`, printing git's own message (the real block, cut out between its `GIT-PREFLIGHT` markers; Plan 00169)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `test-ccy-agent-bus.bash`                   | `entrypoint.sh`'s agent team bus step (Plan 00161 U31), from its `AGENT-BUS` marker to the final exec (printed, not run), after the real `PROJECT-ENV` block: seats only from the launcher's `PINGBUS_SEATS` (a bus variable set, changed or unset by `ccy.env` or `ccy.env.local` refused, a `PINGBUS_TEAMS` or `PINGBUS_HOME` from the launcher refused), `pingbus seat exec --` in front of both final exec lines, the plugin and settings right after `claude` inside the wrapper's `--`, inert when unset; the Dockerfile and play ship the kit                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| `test-wsi-stop-grace.bash`                  | speech-to-text's delayed stop: the real `wsi` (the Go binary, built from `src-go/cmd/wsi` beside links to its sibling helpers) under stub audio tools keeps the microphone open for the grace after the first TERM, stops at once on a second TERM or a grace of 0, and refuses to record without a grace; then `tests/speech_to_text/`: `wsi-stream`'s stop state, handlers and drain as units, pre-buffer mode end to end (stub RealtimeSTT, fake `pw-record`, TERM during and after the model load), and `_wsi-stream-server`'s stop order. Standard streaming and the server-mode client loop are not run end to end (Plan 00148)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `qa-stt-limits.bash`                        | each speech-to-text recording limit has one home: `wsi`'s 30 s (`src-go/internal/wsi/limit.go`), `wsi-stream`'s 120 s, continuous dictation's GSettings keys; a literal copy in the panel, the server or a second place in a recorder fails (Plan 00148)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `qa-speech-to-text-rules.bash`              | the Semgrep rules in `.semgrep/speech-to-text.yml`, proven against `.semgrep/speech-to-text.js` and `.py` every run, over every JavaScript and Python file git would publish (extensionless scripts found by shebang); each language is scanned with its own rules, and the gate exits 2 if a rule has no `ruleid:` line in its fixture or a file it handed semgrep was not scanned. The tool is Go (`src-go/qa/sttrules`, spec `SPEC-qa-speech-to-text-rules.md`, S1-S17; `qa-changed` runs it over each changed JavaScript and Python file as `stt-rules-files`, and whole as `stt-rules` when the rules, fixtures or tool change). See [model-present-without-weights](#model-present-without-weights), [dropdown-label-carries-explanation](#dropdown-label-carries-explanation) (Plan 00156), [test-wall-clock-ceiling-under-a-second](#test-wall-clock-ceiling-under-a-second), [test-deadline-under-ten-steps](#test-deadline-under-ten-steps), [stream-stand-in-not-a-text-stream](#stream-stand-in-not-a-text-stream), [completion-published-before-cleanup](#completion-published-before-cleanup), [recorder-killed-leaving-its-files](#recorder-killed-leaving-its-files) [pw-record-stdout-not-raw](#pw-record-stdout-not-raw) (Plan 00229), [proc-zombie-taken-as-exit](#proc-zombie-taken-as-exit) (fedora-desktop#182) and [test-short-token-absent-from-text](#test-short-token-absent-from-text) (fedora-desktop#560)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `qa-hook-handler-rules.bash`                | the Semgrep rules for code the hooks daemon loads (the project's handlers in `.claude/hooks/handlers/`), in `.semgrep/hook-handlers.yml`, proven against `.semgrep/hook-handlers.py` every run, over every Python file git would publish (extensionless scripts found by shebang); the gate exits 2 if a rule has no `ruleid:` line in the fixture or a file it handed semgrep was not scanned. The tool is Go: the engine of `src-go/qa/sttrules` run with its `HookHandlers` spec (command `src-go/qa/cmd/qa-hook-handler-rules`; `qa-changed` runs it over each changed Python file as `hook-handler-rules-files`, and whole as `hook-handler-rules` when the rules, fixture or tool change). See [hook-path-resolved-against-cwd](#hook-path-resolved-against-cwd), [hook-regex-over-raw-command](#hook-regex-over-raw-command) (its one sanctioned judge, `judge_raw_command_line` of the module `_raw_command_judge`, is trusted by its name), [hook-regex-over-command-parameter](#hook-regex-over-command-parameter) and [hook-sanctioned-name-impostor](#hook-sanctioned-name-impostor); the run names each rule it proved on a `proved:` line before the verdict                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `qa-ready-wait-rules.bash`                  | [ready-wait-ignores-child-exit](#ready-wait-ignores-child-exit) and, Python only, [restart-loop-hides-its-exits](#restart-loop-hides-its-exits) over every tracked Python file (`.semgrep/ready-wait.yml`, proven against `.semgrep/ready-wait.py`) and every tracked shell script (the Go rule in `src-go/qa/readywait`, proven against `.semgrep/ready-wait.bash`), each run; the tool is Go (spec `SPEC-qa-ready-wait-rules.md`, R1-R26; `qa-changed` runs it over each changed Python and shell file as `ready-wait-files`, and whole as `ready-wait` when the rule, fixtures or tool change); exits 2 if a Python file it handed semgrep was not scanned (Plan 00156)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `qa-hidden-bindings.bash`                   | [project_hidden_bindings](GoProjectRules.md#project_hidden_bindings) outside Go: every tracked shell file that runs fzf (no `--expect`; no `--bind` of a key to anything but navigation, read by `src-go/qa/internal/fzfbind`; and, for [project_esc_joined](GoProjectRules.md#project_esc_joined), every fzf that draws a screen binds each Esc-joined key to abort in its literal `--bind` words) and every tracked Python file that imports textual (each binding's action is navigation or the action of a `Button` in the file, judged by `helpers/qa_environment/textual_bindings.py`), each half proven against its fixture in `tests/fixtures/hidden-bindings` every run; the tool is Go (`src-go/qa/hiddenbindings`; `qa-changed` runs it whole as `hidden-bindings` after any shell or Python change); exits 2 if a file cannot be read or parsed or python3 cannot run                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `qa-lxc-attach-streams.bash`                | [lxc-attach-file-stream](#lxc-attach-file-stream) over every tracked shell script but `CLAUDE/Plan/Completed/`, judged together so a wrapper defined in one script counts in the one that sources it, proven against `.semgrep/lxc-attach-streams.bash` every run; the tool is ccy's pinned release command `qa-lxc-attach-streams` (`qa-changed` runs it whole as `lxc-attach-streams` after any shell change); exits 2 if a script cannot be read or parsed                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `qa-extracted-trees.bash`                   | the freeze gate for trees moved to a repository of their own (Plan 00270 Task 2.1): a file added or modified under a tree `src-go/extracted-trees.tsv` lists (tree, then the repository it now lives in) fails, naming that repository; a deletion there passes, since removing the moved tree ends the extraction, and so does a change that only removes lines (numstat: none added, some removed; the owner's decision), so code a deletion leaves unused can go, while an added line, an added file or a binary change still fails. The change is taken from `QA_BASH_LIMITS_BASE` (CI sets it), else from the merge-base with origin's default branch; with no row listed it judges nothing and passes. The tool is Go (`src-go/qa/extractedtrees`, command `qa-extracted-trees`); `qa-changed` plans it as `extracted-trees` for a changed file under a listed tree, or when the table, wrapper or Go change, against its own base (or the `--files` list)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `qa-ansible-pause.bash`                     | [pause-without-register](#pause-without-register) over every published YAML file under `playbooks/` and `tasks/` (the shared discovery list): an `ansible.builtin.pause` task with no `register:` and no `# PAUSE-OK: <reason>`. The tool is Go (`src-go/qa/ansiblepause`, spec `SPEC-qa-ansible-pause.md`); the Go tests prove the rule against `tests/fixtures/ansible-pause/flagged.yml` (each `EXPECT-FINDING` line reported, nothing else) and `clean.yml` (nothing reported)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `qa-download-fail.bash`                     | [download-without-fail](#download-without-fail) over every published shell file, shell template, play, Dockerfile and Markdown file: a `curl` whose output is run, unpacked or installed without `--fail`. The tool is Go (`src-go/qa/downloadfail`, judge `src-go/qa/internal/fetchfail`); every run first proves the rule against `tests/fixtures/download-without-fail/` (`flagged.bash`: each `# finding` line reported, nothing else; `clean.bash`: nothing reported)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `qa-proc-read-shell.bash`                   | [proc-read-ends-with-process](#proc-read-ends-with-process) in shell: a read of a process's file under `/proc` whose status nothing takes, in every published shell script, shell template and script inside a play, proven against `tests/fixtures/proc-read-shell` every run. The tool is Go (`src-go/qa/procreadshell`, judge `src-go/qa/internal/procread`); `qa-changed` runs it whole as `proc-read-shell`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `test-ccy-info-flags.bash`                  | the real launcher from a non-repository directory: `--version`/`-v`, `--help`/`-h` and a bare `--list-tokens` print and exit 0, and every other invocation still refuses with the repository-root error; then, by its source path from a scratch repository root under a timeout and a process ceiling, `--read-launch-config`, `--claude-versions`, `--check-network`, `--checkout-files`, `--checkout-file`, `--env-local-copy` and a bare launch exit 1 at once instead of asking themselves (issue #478)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| `test-ssh-suspend-guard.bash`               | `ssh-suspend-guard` session detection — driven against captured `ss` output, including a host whose sshd is not on port 22                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `test-ccy-session-registry.bash`            | the ccy session registry — record written, removed on return, kept on a kill (the real trampoline under `kill -KILL`), the one-shot replay filter, and restore as a translation over a stubbed live list (Plan 00135)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `test-ccy-launch-args-capture.bash`         | `cc` and `ccy_tmux_insulate` keep every argument their builders print (issue #322): `cc`'s own capture lines against a stub builder, and the library's real `ccy_tmux_insulate` in a pseudo-terminal with the tmux steps stubbed. An empty last argument is kept in the launch and the replay, no arguments stay none, and a failing builder still stops `cc`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `test-ccy-token-handoff.bash`               | the caller's exported `GH_TOKEN` reaching the launcher ccy re-runs inside tmux, driven through the launcher's own entry point under `script` with a fake tmux that runs the pane: a 0600 file in a 0700 directory, only its path on the pane's command, never in any argv or tmux's environment, taken and deleted by the inner launcher, removed when the outer one exits first (Esc), carried by an attach refused and by the custom-Dockerfile re-runs; a missing runtime directory fails; only an absolute `ccy-gh-token.XXXXXX/token` of the user's under a runtime or temporary directory, 0600 with one link in a 0700 directory, is taken (also when the outer launcher's environment named a different one of those), any other path, a relative one included, ending the launch and left in place, an empty one removed; the real launcher takes the file before anything else; `--debug`'s log is 0600 and holds no token (Plan 00191)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `test-ccy-container-limits.bash`            | `lib/container-limits.bash`, the limit set `CCY_LIMIT_ARGS`: `CCY_PIDS_LIMIT` (default, the range, refusals naming the variable), `CCY_MEMORY_MAX` (RAM less 16 GiB from a fake meminfo, the 4096 MiB floor refused on a small machine, the override's forms, refusals; it cannot be turned off), the agents slice's unit refused when missing, the whole set in order; the launcher sources and calls the library as soon as it is loaded and the session's run passes `"${CCY_LIMIT_ARGS[@]}"` (every other run is held to it by `ccy-container-default-pids-limit`); the slice unit as `play-claude-yolo.yml` renders it for 64 GiB (MemoryMax, MemoryHigh 1 GiB below, no oomd setting) and the play's caps, from `helpers/agents_slice` given the provisioning profile and the library's override setting, against the library's; the `user@.service` drop-in that turns off systemd-oomd's pressure kill and its place in `play-systemd-user-tweaks.yml`, and the `[Slice]` drop-in `play-claude-yolo.yml` installs for the user manager's root slice, `agents.slice` and every `agents-*.slice` with its live read-back; the pane hand-off is in `test-ccy-token-handoff.bash`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `test-ccy-token-failover-play.bash`         | the play installs ccy's session-token failover from the pinned release under its machine-only name, deploys its oneshot service and an opt-in timer, retires the old tool's units only behind `ccy_token_failover_retire_old`, and declares the command MACHINE (static: reads the play, the pin, the units and `src-go/command-classes.tsv`, Plan 00280 Task 1.2)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `test-ccy-build-failure-prompt.bash`        | `lib/build-failure-prompt.bash`, the first prompt of a session started on the base image after the project's Dockerfile failed: the log's host path and last 50 lines, and for a launch with teams the paragraph telling the seat to tell its coordinator before it takes work (Plan 00265 R25); a log it cannot read is refused                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `test-shutdown-with-update.bash`            | `shutdown-with-update` / `reboot-with-update` run for real under recording fakes: a desktop always updates and powers off (a failed or hung warning, inhibitors, a failed dnf), a server or `--strict-sessions` refuses and withdraws a warning already sent, the refusals before anything runs, the bare run's hand-off to sudo, and the sudoers rule admitting exactly the argument lists the script accepts (Plans 00135, 00173, 00231). The reaction cases use a recording stand-in for `ccy-sessions`, which fails or hangs on demand; a contract group then runs every argument list the script sent against the real `ccy-sessions` of the pinned ccy release (sha256-checked against the pin), with no sessions: each exits 0 and warns nobody. Needs tmux and network access to the release                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| `test-docker-in-lxc.bash`                   | `docker-in-lxc` run for real under recording fakes (sudo runs only the fake `lxc-*` and `tee`, each case in a session of its own so none reads the terminal): help, a bad option and no argument, and each probe's documented "no" told from its failure (git, systemctl, sysctl, ip, `lxc-info`, gh), any other failure stopping with the probe and its exit named (issue #719)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `test-rdt.bash`                             | `rdt` run for real under recording fakes (sudo runs only the fake `firewall-cmd`; a copy of the script reads the suite's configuration file): help, a bad argument and no argument, on, off, toggle and status from each state, and each probe's documented "no" told from its failure (`firewall-cmd --query-rich-rule`, `systemctl --user is-active`), any other failure stopping with the probe and its exit named, never "OFF" while a rule may be open (issues #719, #754)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `test-collect-diagnostics.bash`             | `collect-diagnostics.bash`'s capture functions, loaded from the script unchanged and called under fakes (the probe, `id`, `getent`, `hostname`, `date`): each file's text, the manifest row and the progress line, for a probe that succeeds or fails and for the "clean" failures (systemctl's "0 unit files listed", ausearch's "<no matches>"), which only the probe's own output may make clean, never the header that quotes the pattern (issue #719)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `test-ssh-key-helpers.bash`                 | `ssh-agent-start`, `ssh-keys-rekey` and `ssh-with-agent.bash` under stand-ins for `ssh-add`, `ssh-agent` and `grep` (`ssh-keygen` is real, on a throwaway key): a loaded key is marked by its fingerprint, and an agent that cannot be reached or a key that cannot be read is said, never taken as empty or as no key (issue #719)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| `test-run-bash-probes.bash`                 | the places where `run.bash` asks gh, lspci, lsmod and lsusb a yes/no question, cut out of the script and run under errexit with stand-ins: a no is acted on, and a program that failed to answer is never read as one (issue #719)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `test-setup-netinstall-boot.bash`           | `setup-netinstall-boot.bash`'s mount and free-space questions, its functions cut out and run under errexit with a recording stand-in for every program that touches a disk: a `mountpoint` or `btrfs` that failed stops the script before a partition is touched (issue #719)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `test-ccy-restore-unlock-wiring.bash`       | `play-claude-yolo.yml`'s call to the release's \`ccy-sessions boot-units enable                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `test-panel-sections.bash`                  | four suites: the panel's decisions on boot-stale/malformed/`state`-disagreeing documents, the indicator's icon per state (Plan 00109), the containers section (Plan 00144), and dock recovery on unlock                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `test-vmtest-prepare-record.bash`           | the fixture→checker record seam — one metacharacter unset every key after it (Plan 00109)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `test-vmtest-kernel-selection.bash`         | `select_second_kernel` — the one step of that route no machine here can execute (Plan 00109)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| `test-run-bash-headless-localhost-yml.bash` | the headless `localhost.yml` writer (Plan 00119)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `test-run-bash-ssh-agent-teardown.bash`     | `hl_ssh_agent_stop`, including an agent that SURVIVES the kill (Plan 00063 Task 3.4)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| `test-run-bash-changed.bash`                | the real `run.bash --changed` in a throwaway checkout, against a stubbed changed-plays helper: the plays it names run in order under one play lock after one confirmation, a failure stops the run with its status, "cannot tell", "gone", UNSEEN and UNJUDGED plays are named and not run, and a helper that cannot answer runs nothing (Plan 00141, #323, #711)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `test-run-bash-rerun.bash`                  | the real `run.bash --rerun` in a throwaway checkout, against a stubbed changed-plays helper: the menu marks plays that changed, failed or have no record but files that show a run, and shows the other no-record ones unmarked, the pick (numbers, `a`, `q`) runs in menu order under one play lock, a mistyped answer is named and asked again up to three times, end of input cancels, and a failure stops the run with its status (Plan 00141)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `test-run-bash-single-play.bash`            | the real `run.bash` single-play mode in a throwaway checkout: `--headless <play>` unattended (sudo-only preflight, password via `/dev/fd/N`, stdin closed, the play's exit status, a pinned `RUN_BASH_ANSIBLE_PLAYBOOK`) and the shared play lock (waited for up to its bound, then exit 75 when still held; delegation proven) (Plan 00137 T1.4/T2.1)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `test-run-bash-gh-scopes.bash`              | GitHub scopes asked for in one pass, from `vars/github-required-scopes.yml`: `run.bash`'s login carries every scope, a short token gets one refresh naming all it lacks, and headless `run.bash` and `gh-account-setup.bash` fail once naming every account and scope (Plan 00139 T1.3); with several accounts logged in, `run.bash` asks which is the primary. `gh-account-setup.bash` is driven as built (the Go command `src-go/cmd/gh-account-setup`, Plan 00192): a login run makes the key with the real `ssh-keygen` through the command's askpass, uploads it as the account, verifies it and puts gh's active account back, also when the wrapper is sent a TERM during the login (it execs the command); the wrapper passes the command's exit code back and exits 2 with no `go` or a build that fails                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `test-run-bash-optional.bash`               | run.bash's optional-play functions, extracted and run under stub `ansible-playbook` and `sudo`: the headless `RUN_BASH_OPTIONAL_PLAYBOOKS` list and the menu's A, W and B go on past a failed play, print a summary of every play and exit 1; a play ended by a signal or Ctrl-C (exit 99) stops at once; an unknown name runs nothing (Plan 00228 Task 6.6)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| `test-run-bash-consumer.bash`               | the real `run.bash` under a throwaway home with stub `sudo`, `git` and `whoami`: `--consumer`, or a consumer `localhost.yml`, hands over to `scripts/consumer-install.bash`; a developer box and `--changed` stay on the developer path; `--headless --consumer` is refused; the real wrapper builds the Go command (Plan 00228)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `test-run-bash-ssh-agent-start.bash`        | headless `run.bash` loads the login key through askpass with the real ssh-agent and ssh-add, the helper's text holds no passphrase, and a wrong passphrase stops the run instead of hanging it (found in Plan 00135 T6.2)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `test-run-bash-pipx-inject.bash`            | `run.bash`'s pipx inject step, cut out and run with a stub `pipx` and the real `jq`: only missing Ansible dependencies are injected, a complete install prints one line, and a failed inject or an unreadable `pipx list --json` stops the run (Plan 00188)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `test-run-bash-upgrade-first.bash`          | `run.bash`'s dependency step, cut out and run with a stub `_sudo`: `dnf -y upgrade --refresh` runs before the install, and a failed upgrade stops the run; on the real file the upgrade comes before pipx, `ansible-galaxy` and the main playbook, so no Ansible process runs on an interpreter replaced under it (Plan 00229 Task 2.2)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `test-run-bash-git-ref.bash`                | [checkout-ref-bypass](#checkout-ref-bypass): every clone, pull, fetch or checkout in `run.bash` is in `fd_checkout`, checkout code before the repository step follows a pin, and `fd_checkout` puts an absent or existing checkout on a 40-hex or branch `RUN_BASH_GIT_REF` instead of pulling (issue #225)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `test-run-bash-config-repo.bash`            | `run.bash` reaches the private `<primary>/fedora-desktop-config` with the primary's own token whichever account gh has active, only a 404 reads as "not there", any other failure stops the run with gh's words, and the save sends the config as a body file, not an argument (found running Plan 00139 T1.4)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| `test-gh-alias-wrappers.bash`               | `play-github-cli-multi.yml`'s `gh-<alias>` and `clone-<alias>` run as their account and then put gh back on the account that was active, not the saved default; a failed switch either way, or no active account to return to, fails the wrapper; `gh-token-<alias>` reads by name without switching; only `gh-switch`, `gh-set-default` and `__gh_as_account` switch accounts (found running Plan 00139 T1.4); the whole include, replayed through Claude Code's shell-snapshot filter into a clean shell, still runs `git` as the account in a repository with its remote, and `git-<alias>`, `git-branch-default`, `gh-<alias>`, `clone-<alias>` and `remote-<alias>` (Plan 00265 R72)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `test-self-update-cycle.bash`               | the real `fedora-desktop-self-update` root wrapper against a signed git fixture, with `runuser` and `systemctl` stubbed: refusals and exit codes, play then warn then `systemctl reboot` last, both passwords on descriptors, the play lock held, the pinned system ansible, `verify` (Plan 00137 T3.3/T3.4/T4.1)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `test-agent-bus-install.bash`               | the real `agent-bus-install` against a temporary root (`AGENT_BUS_INSTALL_TEST_PREFIX`), with `systemctl`, `firewall-cmd`, `nmcli`, `curl`, `ip`, `ss`, `dnf` and the admin tool's team commands stubbed (its `render` is the real one): argument and bus-address refusals; malformed and wildcard listen addresses and malformed CIDRs refused; the file layout; no download when the pinned hash matches, a refused hash installs nothing; no restart and no `CHANGED` when nothing changed; a unit that fails to start fails the readiness step; firewalld rules follow `allow_from`; `check`, `backup-now`, `restore`, `remove` (Plan 00161 U16)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| `test-release.bash`                         | the real `scripts/release.bash` against a signed git fixture with only `gh` stubbed: each refusal (dirty tree, branch not `F<major>`, behind remote, CI red, pending or absent), the version following from the last tag numerically, the changelog entry, and the signed annotated tag landing on the release commit and being pushed (Plan 00153 T2.1)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `test-run-log-scrub.bash`                   | the run-log secret scrubber, driven by a deliberately incomplete redaction (Plan 00121)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `test-host-health-login-snippet.bash`       | the login snippet's interactive guard — an unconditional print breaks `scp` — and its once-a-day gate (Plans 00109, 00136)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `test-bash-history-search.bash`             | the Ctrl+R ranker's tier order, and the per-prompt recorder in a real interactive bash: right directory and status, leading-space and `HISTIGNORE` commands kept out, nothing recorded twice (Plan 00138)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `test-bash-history-session.bash`            | with the Ctrl+R search bound, up-arrow offers only the current terminal's commands while each is still appended once to the shared file, including a session whose prompt hook was replaced and which ends by `exit`; without it (no fzf), the whole file is loaded for stock Ctrl+R. Real interactive shells, rc-file started, run as a normal user (Plan 00138)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `test-terminal-modes.bash`                  | the prompt hook that switches stray terminal modes off, on a real pseudo-terminal: the exact sequence at the prompt, nothing on a pipe or for `TERM=dumb`, nothing that clears or swaps the screen, `$?` unchanged for later prompt hooks, added once when sourced twice, bracketed paste re-enabled by readline afterwards                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `test-fedora-desktop-health.bash`           | the on-demand report command: a sentence on a clean host, `--hold` released by Enter or EOF, a missing checkout named without a traceback (Plan 00136)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `test-randfile.bash`                        | `randfile`: one random regular, non-hidden top-level file of a directory (the current one by default) on stdout; an empty or missing directory and a usage error fail with nothing on stdout, so `open "$(randfile)"` never opens a wrong path                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| `test-gshell-nested.bash`                   | `gshell-nested` with stand-in `ps`, `pgrep`, `bc` and `dbus-run-session` first on `PATH`: a listing or window-size command that fails stops the run with nothing launched, rather than its failure being read as an answer (issue #719)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `test-lan-scan.bash`                        | `lan-scan` run as root with stand-in `id`, `ip`, `arp-scan`, `nmap` and `host` first on `PATH`: a failed route, address or scan command stops the run, rather than being read as no interface, an empty subnet or no output (issue #719)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `test-qnap-finder.bash`                     | `qnap-finder` run as a user with stand-in `id`, `ip`, `nmap` and `curl` first on `PATH`: a failed route or address command stops the run, rather than being read as no interface or an empty subnet, and a large web page is read whole (issue #719)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| `test-probe-status-lib.bash`                | `scripts/lib/probe-status.bash`'s `probe_yes`: a probe's 0 is yes, its own no code is no, and any other status or a signal death stops the calling shell, loaded by the source line a caller uses, with no signal sent to `$$` (so it loads where `$$` is another shell's); an older, broken or cut-short library is refused (issue #719)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `test-count-in-lib.bash`                    | `scripts/lib/count-in.bash`'s `count_in`, which the test suites count matching lines with: no match is 0, and a grep that failed (a missing file, a bad pattern) prints `UNREADABLE`, which no check expects; from a file or stdin, loaded by the source line a suite uses (issue #719)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `test-probe-lib.bash`                       | `scripts/lib/probe.bash`'s `probe_ok` and `probe_capture`: a probe's 0 is yes, its own no code is no, and any other status or a signal death stops the calling script with a message, also where `set -e` does not apply and from a subshell or command substitution, loaded by the source line a checkout-run script uses (issue #719)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `test-suite-work.bash`                      | `scripts/lib/_suite-work.inc.bash`'s `suite_work_make` against throwaway roots: a new directory of the suite's own under `untracked/suite-work`, entries older than a day removed and younger ones kept, an old symlink removed and its target left, and bad arguments, a root it cannot write and a `suite-work` that is a symlink refused with no path printed (issue #787)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `test-secret-screen.bash`                   | `scripts/secret-screen.bash`: piped or redirected, what it reads is written out byte for byte; on a terminal (a pseudo-terminal from `script`) it is shown on the alternate screen until Enter, nothing of it reaches the normal screen, and the screen is left when the input closes before it                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `test-podman-store-probe-race.bash`         | the rootless store ownership probe (`tasks/podman-store-ownership-probe.yml`), its argv read from the task, against a directory whose files are created and deleted while find walks it: without its `-links +0` guard it prints a deleted file (run until it does, bounded), with it it prints nothing in 400 runs, and it still finds a file really owned outside the range (issue #152)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `test-qa-ansible-failfast.bash`             | the fail-fast directive pattern, through the built Go `qa-ansible` tool over one-line fixture trees (quoted values included)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| `test-qa-changed.bash`                      | `qa-changed.bash`'s file-to-check mapping through its `--plan` mode, its git collection (modified, untracked, ignored, deleted, `--base`) in a scratch repository, and its command line and exit codes; `QA_CHANGED_BIN=<binary>` runs the same cases against a built binary                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| `test-qa-docs-exit-codes.bash`              | `qa-docs.bash`'s three exit codes, driven against fixture trees — a crash must never read as clean                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `helpers.gnome.check_extension_compat`      | every extension declares the GNOME Shell major this branch's Fedora ships                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `helpers.gnome.check_panel_contract`        | the panel's constants, document keys and section ids agree with the producer (Plan 00109)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `qa-vmtest-manifest.bash`                   | `vars/vm-test-scenarios.yml` parses (strictly: one document, no duplicate key) and the host's own validator (`helpers/vmtest/validate_manifest.py`, so python3 is required) accepts it (Plan 00110); every runnable scenario's `planned` equals the `PLANNED` of the guest checker `vmtest` would use (read from its syntax tree), every `guest-prepare-<scenario>.bash` fixture belongs to a scenario that declares `reboot_before_checks: true`, and no guest script is left for a scenario or profile that no longer exists; a guest script counts only if git would publish it. Exit 1 the manifest or a guest script is wrong, exit 2 an input unread or unparsed or python3 missing. The tool is Go (`src-go/qa/vmtestmanifest`, spec `SPEC-qa-vmtest-manifest.md` V1-V16; the old run-time controls are its Go tests); `qa-changed` runs it whole as `vmtest-manifest` when the manifest, the Fedora version, the validator, a guest script or the tool changes                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `qa-version-pins.bash`                      | `vars/version-pins.yml` is well formed (a YAML parse; shape, installed blocks, at least one tracked pin) and every row still names a file that exists and declares that var with a value (Plan 00109). The tool is Go (`src-go/qa/versionpins`, spec `SPEC-qa-version-pins.md`, V1-V25); it exits 2 for a manifest or playbook it cannot read or parse, or for no pins, and `qa-changed` runs it whole as `version-pins` when the manifest or a playbook changes                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `qa-go-deps.bash`                           | `src-go`'s dependencies are vendored, pinned and allowlisted (Plan 00204 D2): every module `src-go/go.mod` requires, direct or indirect, has a row with its reason in `src-go/go-deps.allowlist`; a pseudo-version or a `replace` directive needs a row of its own; a row `go.mod` does not need fails; `go mod verify` passes (the module cache unchanged since download), `go mod tidy -diff` is empty, and `src-go/vendor/` is byte for byte what `go mod vendor` writes (these two check `go.sum`). A cold module cache with no network is exit 2, could not judge. The tool is Go (`src-go/qa/godeps`, spec `SPEC-qa-go-deps.md` in Plan 00204); exit 2 for an allowlist or `go.mod` it cannot read or parse, or a go command that cannot start; `qa-changed` runs it whole as `go-deps` when `go.mod`, `go.sum`, the allowlist, `vendor/` or the tool changes                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| `qa-go-vuln.bash`                           | `govulncheck`, pinned by the `tool` directive of `src-go/qa/go.mod` (nothing installed system-wide; `go tool govulncheck`), finds no known vulnerability that `src-go`'s code reaches; the package load reads `src-go/vendor/`, so the scan is of what the binaries are built from. It runs on the toolchain `src-go/go.mod`'s toolchain line pins (`GOTOOLCHAIN` set to it), never the machine's own Go, because govulncheck judges the standard library of the Go it runs on (issue #626); its verdict line names that toolchain, and a `go.mod` with no toolchain line is exit 2. Status 3 (a reachable vulnerability) is exit 1; any other failure, a vulnerability database it could not fetch included, is exit 2, never a pass. **It needs `vuln.go.dev` on every run**: govulncheck keeps no database cache, so an offline `qa-all` reds this gate with exit 2 and the fetch error. Same package as `qa-go-deps`; `qa-changed` runs it whole as `go-vuln` when `go.mod`, `go.sum`, `vendor/`, the qa module's `go.mod` or the tool changes                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `qa-plan-script-logging.bash`               | no active plan script (`CLAUDE/Plan/NNNNN-*/`, by `.bash`/`.sh` name or shell shebang) redirects a bare `exec` into an output process substitution (`exec > >(tee …)`, judged on the `mvdan.cc/sh` syntax tree), and no plan folder keeps a local `logs/` dir (Plan 00130). The tool is Go (`src-go/qa/planscriptlogging`, spec `SPEC-qa-plan-script-logging.md`); it exits 2 for a script that does not parse, an unreadable file or no script found, and `qa-changed` runs it whole as the `plan-script-logging` check when a plan script changes                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| `qa-plan-coherence.bash`                    | every `CLAUDE/Plan/**/PLAN.md` (Cancelled plans excepted) task list says one thing (Plan 00069): no ticked task (box `[x]` or ✅) with an open child (an indented checkbox, or a task whose number extends the parent's, such as Task 3.1.2 under Task 3.1), and no open task whose body says `DEFERRED`; a child marked 🔄, 🚫 or ⏸️ is a stated state, not open. Findings name file:line and the fix; no size check. The tool is Go (`src-go/qa/plancoherence`); the hooks daemon's plan QA has no such check. It exits 2 when no PLAN.md is found, and `qa-changed` runs it whole as the `plan-coherence` check when a PLAN.md changes                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |

### Gates waiting on a sweep (red until swept)

A gate for a defect class whose instances already exist is built detector-first, proven red,
and left **out of `scripts/qa-gates.tsv`** until its sweep has emptied the pile; wiring it in
while red would fail every `qa-all.bash`. Adding its row to `scripts/qa-gates.tsv` is the step
after the sweep, and this section is where the wait is recorded.

- The untracked-work audit (`scripts/qa-untracked-audit.bash`; Plan 00245; Go in
  `src-go/qa/untrackedaudit`, data in `scripts/untracked-policy.yml`) guards work kept only
  where git does not carry it: a file in `untracked/` older than 24 hours that is not a scratch
  shape or is a `.md`, `.patch` or `.diff` (the registered stores are skipped, the daemon's own
  stores are a warning count), a local branch with commits no remote holds, a linked work tree
  with old uncommitted changes, any stash. It waits on Plan 00245 Task 2.2, the sweep of
  `untracked/` and of the local branches and work trees.

  **Local only:** a clean checkout has no `untracked/` and no work in progress, so CI cannot run
  this gate; it would also be a no-op there. `--policy FILE` reads the policy from another file,
  for a checkout that does not carry it yet.

- The probe-exit rule (`scripts/qa-probe-exit-rules.bash`; issue #719;
  [probe-exit-read-as-answer-shell](#probe-exit-read-as-answer-shell)) reports 754 findings in
  175 files. Issue #719 holds the groups, their counts and their order; whether plan folders are
  in scope is the owner's open question. Its Go tests and its fixture run in the Go gate now.

`qa-helper-tests.bash` and `check_extension_compat` were **documented here as gates and
not run by `qa-all.bash`** until Plan 00081. Following this document's own "ALWAYS and
ONLY use `qa-all.bash`" rule, a `helpers/` change earned `✓ QA passed` with its unit
suite never executed. The fix was to run them rather than to soften the rule.

The `test-*` suites are the same shape of hole, closed later: each guards a defect
class whose regression is **silent by construction**. A leak the secret scanner stopped
catching produces no signal on any commit, and a `_planlib.inc.bash` regression surfaces
only when someone next runs a plan's host script — which may be months, and on a plan
nobody is working on. Being exercised incidentally is not the same as being tested.

`test-ccy-rootless-guard.bash` (now carried by the ccy repository) was the sharpest case, because it was worse than
unrun: it ran in `.github/workflows/qa.yml` and nowhere locally, so this page's
"ALWAYS and ONLY use `qa-all.bash`" was false for anyone touching ccy's engine
guard — green here, red in CI. **When adding a suite, add a row to
`scripts/qa-gates.tsv` first; CI runs `qa-all.bash`, so a separate CI step is a divergence, not a
belt-and-braces.** `scripts/test-ccy-ssh-probe.bash` is deliberately not a gate:
it needs a real host and a `gh` token, so it is a host diagnostic.

**Merge F44 into a branch before pushing it** (or the line it targets, such as F43). CI's
first job, "picks the protected line", fails a pushed work branch in seconds when it contains
the tip of no protected line on origin, or the tips of two lines and not the default branch's,
and the QA job waits on it: a diff against a stale base would judge changes the line already has.
Pull requests, tags, release branches and the protected branches themselves are not judged for
their base.

### The same command does not reach the same verdict everywhere

`qa-all.bash` is the authority, but some stages read what the *machine* supplies rather
than what the repository ships. A local run and a CI run disagreeing is a fact about the
stage, not a flaky gate — find which input differs before touching anything.

| Gate                     | What it needs from the machine                                                                                                                                             | Where that is missing                                                                                |
| ------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------- |
| `qa-ansible-syntax.bash` | the vault password file `ansible-config` reports to **exist and be non-empty** (never read by the gate); exit **2** when it is missing, never N failures                   | a clean checkout, and a worktree made by bare `git worktree add`                                     |
| `qa-js.bash`             | `extensions/node_modules` — its own message says no playbook installs it. Exits **2**, which still aborts the run                                                          | a bare `git worktree add`, and any checkout where `npm install` has not been run                     |
| `qa-deployed-drift.bash` | deployed copies under `~/.local/bin` to compare the repo against                                                                                                           | the CCY container and a clean checkout — it self-skips **and names why**                             |
| `qa-helper-tests.bash`   | one pair asserts against real `/sys/class/drm` and skips where no connector with a physical display link is present                                                        | a VM whose only connector is virtual                                                                 |
| `qa-hook-handlers.bash`  | the hooks daemon (gitignored) with its venv, and `python3-pytest` for the interpreter the venv was built from; exit **2** naming the fix when any is missing, never a skip | GitHub Actions, whose checkout has no daemon: the workflow's named exemption, `HOOK-HANDLERS-EXEMPT` |
| `qa-plan-tests.bash`     | Plan 00161's `test_u23_kit_unpack` needs a `tarfile` with extraction filters (Python 3.11.4 or later) and skips without one; the pass line carries the skip count          | an older `python3`                                                                                   |

A worktree Claude Code creates gets the first two as symlinks to the main checkout's copies:
the `worktree_create` seed in `.claude/hooks-daemon.yaml` lists them, with `localhost.yml`
for the commit hooks' private-identifier check. A bare `git worktree add` gets none of them.

`qa-deployed-drift.bash` is the shape to copy: it states the dependency, skips only for a
reason it prints, and the reason is checkable.

`qa-js.bash` is the shape NOT to copy, and it is in this table because a reviewer hit it,
not because anyone predicted it: exiting 2 makes it a gate whose absence removes every gate
behind it, which is the mechanism this page's own subject was hiding inside for three weeks.
A *failing* gate no longer does that; a gate that cannot RUN still does, which is why this
row matters more than it did. On a fresh clone `qa-all.bash` reaches `qa-js.bash` and stops
there — including before `qa-docs.bash`, the gate Plan 00125 repaired.

**`qa-docs.bash` used to head this table and no longer belongs in it.** It needed
`.claude/hooks-daemon/` on disk, because eight tracked `.claude/rules/*.md` files are
GENERATED by that repository's installer and link into it — so the same commit was green
here and red in CI for three weeks. It now classifies a link target three ways instead of
two, and the verdict no longer depends on what is installed:

| The target is…                    | Verdict                                                 |
| --------------------------------- | ------------------------------------------------------- |
| tracked by this repo              | checked as before; missing is a **failure**             |
| inside a declared vendored repo   | **warned on, never failed** — three outcomes below      |
| untracked, and vendored by nobody | **failure** — a link to something no clean checkout has |

The third row is what makes the second safe. "Ignored, so skip it" would have quietly
exempted a link into `untracked/` as well, trading a false failure for a silent skip — this
repository's recurring defect, in the fix for an instance of it.

**The third row says *untracked*, not *ignored*, and the two are different populations.** A
tracked file that happens to match an ignore rule moved **out** of that row; a file that is
present, unignored and simply never committed moved **in**, and that one is the finding —
green here, red in a clean checkout. `git check-ignore` answers "does `.gitignore` name this
path"; `git ls-files` answers "does this repository carry it". Only the second is a question
every checkout answers the same way.

**A vendored target is still looked at**, in the one case where looking means something:

| The vendored repo is… | The target is… | Outcome                                        |
| --------------------- | -------------- | ---------------------------------------------- |
| present               | there          | `verified` — silent                            |
| **absent** (CI)       | unknowable     | `unverifiable` — soft; nothing here could say  |
| present               | **missing**    | `broken` — its own `⚠` line, listing the links |

`broken` means the link is demonstrably wrong, which usually means that repository moved the
file and our generated pointers are stale — worth saying loudly, and still not ours to fix.
So it warns and does not fail: **the gate's exit code must never depend on what is
installed**, which is the whole point. What the gate SAYS may, and should — a machine that
can see the repo can say more about it, and saying more never flips a verdict. Anchors into
a vendored repo are not followed even when it is present: their headings are theirs to
rename, and going red on another repo's churn would be a dependency on it for a defect we
could not fix.

That `⚠` line is composed by `vendoredWarning()` in `src-go/qa/docs`, and it returns a
list the tool prints with **no condition of its own**. The state that fills that list needs a vendored repo present *and* a stale pointer
into it, so a `if broken > 0` around the formatting would be a branch whose first execution
is the one nobody is watching. Empty list, empty output, formatting code exercised on every
run — the same reason a gate that only prints on failure gets a pass line.

**The question asked is trackedness** — `git ls-files`, plus the directories it implies,
since a link to `docs/` is a link to something this repo plainly owns. The index ships in
every clean checkout, so CI asks the same question.

Existence is checked **first** and trackedness second, deliberately. A typo'd link is both
absent and untracked, and `target does not exist` is the message that helps. Both are
findings either way, so a present-but-untracked target fails here and fails in CI for the
other reason: same exit code, different sentence.

That ordering is also the fix for the first version, which asked `git check-ignore`. That
question is machine-independent but narrower than the finding it raised: a file sitting on
one disk, never `git add`ed and matching no ignore rule, is not ignored — so it passed there
and failed in CI. Cause A's own shape, inside the classification built to remove it.

**The TARGETS ask trackedness; the DOCUMENTS are what git would publish** (tracked, or
untracked and not ignored: the shared `markdown` list of `qa/internal/repofiles`), so the scan
population is still what is on this disk, less the ignored. An in-scope markdown file nobody committed is
scanned here and simply absent in CI. Excluding it would be the wrong fix — a broken link in
a file you have not committed yet is a true finding, and catching it before the commit is
what a local gate is for — so the stage line carries the denominator instead:
`71 files (71 tracked)`, the same shape as `helper-tests`' `65 modules (65 tracked)`. Equal
numbers mean the two machines are reading the same set; unequal numbers name the gap.

The vendored roots are DECLARED in `vendoredRoots` (`src-go/qa/docs/links.go`) rather
than detected, because in CI there is nothing on disk to detect — probing for a `.git` would
answer one way here and another there. They are declared as parents (`roles/vendor/`, not
each role), so vendoring under an existing root needs no code change; a new root is a
one-line edit, and the finding that prompts it names the nested repository when the machine
can see it. **Nothing checks that a declared root really is a vendored repository** — adding
one exempts every link under it, and only review stops that. The stage line carries all
three counts for the same reason `version-pins` prints `COVERAGE: 9 of 9` — an exemption
nobody counts reads exactly like a check that ran and found nothing.

A tree git cannot answer for — no checkout at all — makes the gate exit 2 rather than assume
nothing is tracked. Assuming would be a confident verdict derived from a check that did not
run, and it would condemn every link in the repository.

**A skip is not a pass, so the `helper-tests` line carries the skip count.** `unittest`
counts a skipped test inside `testsRun`, so `Ran N tests` is byte-identical whether a test
asserted or skipped itself — two machines then report the same verdict over different
executed populations, which is this page's own subject appearing in the line used to detect
it. The count differing is the signal; the skip *reason* names what was ignored and is
printed by `python3 -m unittest -v <module>`, not by the suite at its default verbosity.

**That count is read from a file, never scraped from the run's output.**
`qa-helper-tests.bash --counts-file PATH` has
`helpers/qa_environment/unittest_counts.py` take the numbers from unittest's
`TestResult` object and write them there; `HelperCounts` in
`src-go/qa/gates/readers.go` reads the file and **fails** rather than reporting
zero if it cannot. Four readers that parsed the text instead were each defeated by a test
printing unittest-shaped output — a decoy crosses the summary in either direction
depending only on Python's 8KB stdout buffering, and an `atexit` handler writes to stderr
after it. A test can put anything on either stream in any order, so the streams are not a
source of truth for this; the result object is. Both halves are covered by the Go tests of
that package, whose last case runs the real runner end to end so a format change on one
side alone turns it red.

The file is **harder to reach than a stream, not unreachable**: its path travels in `argv`, so
a test that reads `sys.argv` could overwrite it — and this module's own tests are collected by
the runner they test. What protects it there is **write ordering**: the runner writes after
every test has finished, so a mid-run forgery is overwritten. A write landing *after* the
runner's — `atexit`, or a surviving thread — beats that, and nothing detects it.
`--counts-token` covers a different case only: a file written by something that never read
this run's `argv`, such as a stale file or a concurrent run. It is not a lock, because the
token rides in the same `argv` as the path. An **empty** file is refused with its own message,
which matters because a test calling `os._exit(0)` skips the write while the process still
exits 0 — leaving exactly the zero-byte file `mktemp` created. Existence is not generation.

`qa-all.bash` also **captures** the run's stdout and requires it to be empty. That stream is
the one `verdicts.py` parses for stage lines, so a single `print()` anywhere in the suite
could forge or split this suite's own verdict; a precondition that broad is a gate rather
than a comment. (This sentence carried the test count until it had rotted twice and the two
copies of it disagreed. A number that must be re-measured to stay true does not belong in
prose — the stage line prints the live one on every run.)

### The stage-line readers are Go, and a reader that finds nothing fails its gate

`src-go/qa/gates` holds the three readers, and between them they produce the summary in
**every** stage line `qa-all.bash` composes; the runner prints a `✓` line only for a gate that
has not already failed, so a gate cannot report both outcomes. Only `deployed-drift` builds its
own line, because there the line IS the gate's output rather than a summary of it (a pass that
printed none is a failure).

| Reader           | Used by                                 | When it finds nothing                            |
| ---------------- | --------------------------------------- | ------------------------------------------------ |
| `HelperCounts()` | `helper-tests`                          | **the gate fails** (the reader refuses the file) |
| `CaseCount()`    | the gates whose row says `count`        | **the gate fails**: it proved nothing            |
| `Detail()`       | the gates whose row says `detail:<ERE>` | **the gate fails**: its pattern is blind         |

(The `()` is load-bearing, not decoration: `check_qa_gate_inventory` reads any row whose
first cell is a backticked bare name as a **gate this document claims**, so writing them
plain made the table assert three gates that do not exist — caught by that check's own test.)

The bash readers degraded instead: `qa_gate_case_count` to the bare word `passed` and
`qa_gate_detail` to the literal `summary unreadable`, each a green `✓` line over a reader that
had gone blind. That was the defect `nokill-containerwatch` lived with for its whole life
(`[0-9]+ call site[s]? checked` against a gate that only ever printed `N container-watch file(s) clean`, behind a `||` fallback that asserted a sentence on every run), and a suite that
re-ran eleven gates to compare their patterns was the only thing watching for it. The pattern
now sits in the gate's own row and **every full run applies it to the real output**: a pattern
that stops matching, or a suite that prints no `passed: <n>` line, turns that gate red on the
spot. `test-ccy-info-flags.bash` was the live case (it printed `Summary: N passed`, so its tick
had never carried a count) and now prints the line.

Each gate used to inline its own reader. `grep -oE 'passed: [0-9]+'` prints EVERY match, so
an earlier `passed: <digits>` in the capture made the stage line two lines, and `verdicts.py`
reads the first as the stage and loses the rest — one defect, found once, then found again in
21 untested copies, and again in 2 more that had a different regex. `CaseCount()` takes the
last matching line and the last match on it, and a gate with several measurements
(`vmtest-manifest`) lists several `detail:` readers, joined `; ` on one stage line.

**Adding a gate: add a row to `scripts/qa-gates.tsv`** (and a row in the tables above, which the
docs gate checks both ways). Pick the reader that matches what the gate actually prints. The
Go tests load the real table, run every detail pattern against the gate's own output as
captured from a real run (`src-go/qa/all/testdata/wording/<gate>.txt`), and fail each gate in
turn to prove the ones after it still run; no tool scans `qa-all.bash` for what it runs,
because it is a wrapper. The captured wording is a snapshot: a gate that is reworded fails its
next full run (a pattern that matches nothing is a failed gate), and
`go test ./qa/all -run TestCaptureTheRealWordingOfTheDetailGates -capture-wording -timeout 30m`
(from `src-go/`, wording in `qa/all/testdata/wording`) recaptures it by running every detail gate for real and refusing a
gate that fails or that its pattern does not read.

A **count** reader gives a pass only for a count line with `passed: <n>`, n above zero, and
no `failed: <m>` above zero on the same line; no line, zero cases and reported failures are each
a failed gate even when the suite exited 0 (SPEC-qa-all B2, B21, B22). The same reader serves
`qa-changed.bash`'s suites, and so does every other reader of a row (`gates.Summarise`): a suite
picked by `qa-changed` is judged by all of its row's readers, as `qa-all` judges that gate. A gate's own output cannot forge the run's verdict: a gate line
that opens `✓ QA passed:` / `✗ QA FAILED:` is indented, so the verdict at the end of stdout is
the only such line (B23); a push gate may therefore read the verdict from stdout.

A count is a **proxy, not a proof**: two machines could skip the same NUMBER of different
tests. With the three conditional skips the suite has today the four machine shapes give
four distinct counts (0, 1, 2, 3), so it is currently exact — but that is a property of
those three sites, not of the mechanism. Adding a fourth conditional skip means checking
that property still holds, or surfacing the skipped tests by name instead.

That argument also assumes the skip count is bounded by the test count, and **it is not**.
`testsRun` counts test *methods*; `skipped` counts skip *events*, and one method registering
several `subTest` skips reports more skips than tests — `Ran 1 test … 3 skipped` is a
faithful line, not a broken one. No skip is raised *inside* a `subTest` block in
`tests/helpers` today — the three conditional skip sites are all outside one — so the
enumeration above holds; putting a skip inside a `subTest` means re-deriving it. Note that
`subTest` itself appears in ~70 places, so grepping for it will not answer this question.

The line also carries **`N modules (M tracked)`**, because a machine that COLLECTED a
different set of test modules is the same defect one level up and the test count alone
cannot show it. The two numbers cover the two directions, and both are needed:

- **tracked but not discovered** — `qa-helper-tests.bash` cross-checks its walk of
  `tests/helpers` against the tracked list of `qa/internal/repofiles` (git's index) and **exits 2** if
  any tracked helper test was not found; a walk that finds no test at all is exit 2 too, and
  the counts file the runner writes must agree with the request (zero tests, another module
  count or another tracked count is exit 2), so a run that did not happen cannot pass. Same
  guard as `qa-bash.bash` and `qa-python.bash`, which each grew it after the same defect.
- **discovered but not tracked** — the walk sees uncommitted files too, so a test nobody
  committed runs here and nowhere else and the counts stop being comparable. That is *not*
  a failure (it is the normal state mid-TDD), so it is reported rather than fatal: `modules`
  above `tracked` in the stage line, and the file names on stderr.

The second number goes in the **stage line** specifically. `qa-all.bash` discards the
child's stderr on a successful run, so a coverage figure reported only there is produced and
never delivered — which is one step short of the class this page is about.

**A stage that cannot pass in an environment is not a strict gate there — it is an absent
one.** Two consequences follow, and the second is the one that bites:

- a permanently-red stage carries no information, because a red run looks exactly like the
  previous red run;
- a failing gate used to **abort the suite**, so a stage that could not pass stopped every
  gate declared after it from running at all. The suite did not merely stay red — the
  number of checks actually executed *fell*, silently, and newly added gates could go their
  whole life without running once in CI. Measured while `helper-tests` was red: the masked
  set grew **5 → 11 → 25**, and 20 of those had never executed in CI.

**Every gate runs now, and the run reports all of them** (Plan 00125). A failing hard gate
records itself and the suite carries on; the final lines name every gate (and every report
stage) that failed rather than the first one that did. Only a report stage's `exit 2`
missing-tool abort still stops the run, because a suite that cannot run its tools has
nothing to accumulate.

Two things this buys, and the second is easy to miss:

- **the count of executed checks cannot fall silently** — a gate that fails still prints a
  stage line, so a run's census is complete whatever its verdict;
- **the failing gate appears in that census at all.** `verdicts.py` matches
  `^[✓✗⚠] QA (?:passed\|FAILED):` as a RUN SUMMARY *before* it tries the stage pattern, so
  the old `✗ QA FAILED: <prose>` gave the failing gate no stage line — it erased itself as
  well as everything behind it. Measured under one mutated gate: **11 of 38** stages parsed
  before, **38 of 38** after, and the failing gate present only in the second.

The Go tests hold the guard, and it is the behaviour itself rather than the shape of a source
file: with the real `scripts/qa-gates.tsv` and a fake process seam, every gate fails in turn
and every other gate must still run, in order, with the failure named in the verdict
(`src-go/qa/all/real_table_test.go`). It used to be a grep for `exit 1` in the bash, because
running the whole suite against a mutated gate was too slow for every commit.

So when a gate needs something an environment lacks, add the dependency (`CLAUDE.md` →
"Missing Dependencies — Fail Fast, Fix in IaC") rather than teaching the gate to tolerate
its absence. A gate taught to skip passes in precisely the environment that could not check
it — and it is the "skip and warn" pattern, one level of indirection away.

Two rules for anything a gate executes: resolve paths relative to the file (`REPO_ROOT`,
`import.meta.url`, `__file__`), never to a fixed absolute root — the repo is checked out at
a different path in the container, on a host and on a runner. And exclude the whole
`.ansible/` tree from discovery, not just `.ansible/roles/`: `ansible-galaxy` populates
`.ansible/collections/` with third-party files, so a stage that misses it counts a
different number of files depending on whether galaxy content has landed.

### All three source gates assert their own coverage (Plans 00076, 00081)

`qa-bash.bash` and `qa-python.bash` (and the coverage yardsticks of
`qa-ansible-syntax.bash`, `qa-helper-tests.bash` and `qa-ready-wait-rules.bash`)
share one discovery, the kit's `qakit/discovery` given this repository's own lists and table by
`src-go/qa/internal/repofiles` (spec `SPEC-qa-discovery.md`); each Go gate asks `repofiles.List`. It
lists what git would publish, never gitignored files, and stops (exit 2) at an
untracked nested repository, whose files git will not list. `qa-patterns` calls the
same exported shell predicate (`discovery.ShellShebang`; a `-c` or a combined flag group
such as `-ec` makes a shebang an inline one-liner, not a script) over the same trees
table. Change discovery there, not in a gate.

The two languages carry **separate exclusion lists** over that one mechanism
(`scripts/qa-trees.tsv`, `shell` and `python` rows). They differ where a tree
holds code of ours in one language only: the Python project handlers under
`.claude/hooks/handlers/` are gated, while the generated hook scripts beside them
are not.

**Daemon-deployed files are never gated here** (owner's decision). The hooks
daemon ships and rewrites them on every install and upgrade, so a local edit is
discarded, and its own QA is their gate. They are `.claude/ccy` (with
`claude-supervise.py`), `.claude/hooks/*` (but not `handlers/`), `.claude/skills`,
`.claude/init.sh`, `.claude/provision.sh`, `CLAUDE/Plan/mkplan.bash` and
`CLAUDE/core`, each a row of `scripts/qa-trees.tsv`, which the discovery gates and
the ghscopes engine (gh-scopes, find-race, arch-pin) read; bash-limits holds its own
exemptions for the same files (`Exemptions`, `DaemonOwnedFiles`), and
[qa-trees-drift](#qa-trees-drift) proves both agree with the table. A finding in one
of them is reported upstream (`/hooks-daemon issue-report`) and never blocks this
repository: no gate opens them, and none is narrowed or patched to make one pass.
The secret and private-name scans do not read the trees table and still cover
them. When an upgrade ships a new daemon-deployed file a gate would open, it gets
a row in the table in the upgrade commit.

`qa-python.bash` joined them in Plan 00081. It had the identical defect and had
not learned from 00076: it discovered by extension **or the execute bit**, so six
tracked Python programs — mode 0644 with a `#!/usr/bin/env python3` shebang,
deployed 0755 by their plays — were never compiled or linted. Widening discovery
took it from 35 files to 41 and surfaced **31 real ruff findings** in ~4,000
previously-unread lines, while the old gate printed `✓ python: 35 files OK`. This
document's own "For Python files that use external libraries" note named
`wsi-stream` as *the* example of Python needing care; it was one of the six.

This exists because the two gates identified bash by **filename extension or file
mode**, and 27 of this repo's scripts have neither a `.sh`/`.bash` extension nor
an execute bit — including the 140 KB ccy launcher. They were never opened by
`bash -n`, shellcheck, or semgrep, while the gates printed `125 files OK`. Zero
coverage was already treated as a broken gate; *partial* coverage was not.

Two things changed, and neither is a file-mode change:

- Discovery keys on a **shell shebang, regardless of mode**. A `read` builtin, not
  `head`, because this runs against every file in the repo.
- Each gate **asserts its own coverage** and exits `2` on a shortfall, naming the
  files. `qa-bash.bash` compares its discovered set against every tracked shell
  script; `qa-patterns.bash` requires every file it handed semgrep to come back in
  `.paths.scanned`.

Semgrep needs the owner execute bit before it will read a shebang, so
`qa-patterns.bash` **copies** each discovered script into a temp mirror at its own
repo-relative path (appending `.bash` where it has no shell extension) and scans
that, mapping findings back to real repo paths. `chmod +x` was rejected as the
fix: `/var/local/colours` and `/var/local/ps1-prompt` are deployed `0644` because
they are sourced libraries, so an execute bit would be a lie told to a linter and
would still miss every future sourced library.

**If a gate reports a shortfall, widen the discovery — never exclude the file.**

> **This is one instance of a general defect class**, and treating it as a
> local quirk of these two gates is why it kept recurring elsewhere — four more
> instances surfaced in Plans 00079/00080. See
> [AgentNotes.md → *A partial result read as a complete one*](AgentNotes.md#a-partial-result-read-as-a-complete-one--guard-the-empty-case-miss-the-partial).

#### `.paths.scanned` is not proof a file was analysed

Semgrep lists a file it could not **parse** as scanned, returns zero findings for
it, and exits `0` — the reason appears only in `.errors[]`. Three of this repo's
scripts were in that state, the bash `ftp-camera` (2,475 lines; since ported to Go) among them, and two of
them were being scanned by the *old* gate too. All three pass `bash -n`.

`qa-patterns.bash` therefore checks the error list, and treats its two classes
differently because they mean different things:

- **`Syntax error`** — the file did not parse, and **every rule with a match in
  it lost that match** → **gating**. `SEMGREP_CANNOT_PARSE` is the exception
  list; it is **empty today** and self-expiring in both directions: an unlisted
  unparseable file fails the gate, *and* a listed file that starts parsing fails
  it until the entry is removed. Both former entries were the same construct —
  see below.

- **`PartialParsing`** — parsed apart from named ranges. Reported, not gating,
  and measured to cost **nothing** for this ruleset.

Both counts print on **every** run, pass or fail, above the `✓ patterns:` line.
A summary consisting only of a tick and a file count is the format that let this
sit unnoticed.

#### Semgrep parses a file only when a rule's regex has already matched

This is the fact that explains everything else in this section, and it was
established with a probe rule whose regex matches on every line, so the parse is
always attempted. Across ten measured (file, rule) cells the correlation is
exact:

| rule's raw regex matches in the file | parse attempted | error reported |
| ------------------------------------ | --------------- | -------------- |
| 0                                    | no              | none           |
| ≥ 1                                  | yes             | surfaces       |

So a rule that appears to "parse a file fine" may simply never have been asked.
An earlier revision of this document concluded from that appearance that
**parseability is a property of (file × rule)**; it is not, and the reasoning was
this section's own defect class one level up — an *absence of an error* read as
evidence of coverage.

#### `Syntax error` costs everything; `PartialParsing` costs nothing (today)

Both measured, not argued:

- `rclone-tail` carried a whole-file `Syntax error` and reported **0** findings
  while containing **3 real `|| echo` violations**. `rclone-cache-status` hid a
  fourth. All four were invisible for as long as the files were on the exception
  list.
- The bash `ftp-camera` (since ported to Go) reported a `PartialParsing` range of
  lines 585–2486, and a probe for `echo` returned **293 findings against 293 raw
  occurrences** — 262 of them on distinct lines *inside* that range.

The asymmetry is because every rule in `.semgrep/bash-conventions.yml` is
`pattern-regex`, and the regex engine reads raw text — the parse tree is never
consulted for a match. A `PartialParsing` range is therefore a note about a
**future** cost: the day an AST `pattern:` rule is added, those lines stop being
covered. The report keeps the magnitude visible so that day is noticeable (as
it read while the bash `ftp-camera` existed):

```
files/home/.local/bin/ftp-camera — 1902 of 2486 lines outside the parse tree (first gap from 585, last to 2486)
files/var/local/claude-yolo/claude-yolo — 1 of 3021 lines outside the parse tree (first gap from 1252, last to 1252)
```

Those two lines describe situations three orders of magnitude apart, and a bare
list of filenames rendered them identically. The number is the union of the
skipped ranges, so overlaps are not double-counted. The wording is
"outside the parse tree", not "not analysed" — the earlier phrasing was false in
the *alarming* direction, which is no better than false in the reassuring one.

#### The construct that defeats the bash grammar

Both former `SEMGREP_CANNOT_PARSE` entries reduced to one shape — a heredoc fed
directly to an `if` condition, with `then` on the line after the terminator:

```bash
if ! python3 - "$json" <<'PY' 2>/dev/null
...
PY
then
    echo "ERR|parse failed"
fi
```

That is valid bash (`bash -n` passes) and tree-sitter-bash cannot parse it. Feed
the heredoc to a **command substitution** instead and it parses cleanly:

```bash
if ! parsed=$(python3 - "$json" <<'PY' 2>/dev/null
...
PY
); then
    echo "ERR|parse failed"
else
    printf '%s\n' "$parsed"
fi
```

The rewrite is also better bash — the command's status and its output are
handled separately instead of the output flowing straight through the condition.

#### Two files may not claim one mirror path

The mirror appends `.bash` to a file with no shell extension, so `dir/foo` and
`dir/foo.bash` would both land on `dir/foo.bash`: the second `cp` overwrites the
first, and the mirror→repo map — merged from one object per file — keeps a single
value for that key. The overwritten script is then neither scanned **nor** named
by the coverage assertion, which reads the map's *values*. It would simply cease
to exist, and the gate would report a pass over it.

That is this section's own defect committed inside the fix for it, so a collision
is a hard failure (exit 2) naming both files rather than a silent rename. No
collision exists in the repo today; the check is there so one cannot appear
quietly.

### `qa-deployed-drift.bash` — the repo and the host must agree

This is the one QA check whose subject is the **host** rather than the source
tree. It exists because Plan 00094 fixed `files/home/.local/bin/ftp-camera` in the
repo and never ran the play that deploys it — the repo said "fixed", the machine
ran the old build, and it surfaced weeks later as a camera session that would not
copy. No source-reading check can see that: the source was correct.

It compares each repo-owned script against its deployed copy and, on a mismatch,
names the play to run — derived by searching the playbooks for the file's `src:`
path, not from a hand-maintained table. A file is checked **only when a deployed
copy already exists**, so a machine that never installed a feature is never
nagged.

**Scope is wider than `files/home/.local/bin/`.** Beyond the user scripts it also
compares the pairs in the `pairs` table of `src-go/qa/deployeddrift/run.go` — currently the VM
acceptance lab's files (Plan 00110). The tool is Go
(`SPEC-qa-deployed-drift.md`, E1-E18); the table is the authority on the current set. A pair
whose deploying play is missing, or whose glob matches no repo file, is **exit 2**, not a
silent pass; so is an unreadable file, a git that cannot say whether the checkout is a linked
worktree, and an unset `HOME`.

**It self-skips in three situations, and says so with `⚠`, not `✓`:**

| Skipped when                                  | Why it is not drift                                                                                                                                                               |
| --------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| The repo root is `/workspace` (CCY container) | There is no deployed state in the container to compare against                                                                                                                    |
| The checkout is a **linked git worktree**     | A review branch in a worktree would be compared against whatever the MAIN checkout deployed, an unclearable hard failure — you cannot deploy a review branch just to run QA on it |
| The deployed directory does not exist         | The machine has never installed these scripts                                                                                                                                     |

A skip exits `0`, so `qa-all.bash` still passes. It is marked `⚠` — this repo's
"ran but incomplete" stage symbol, also used by `qa-bash.bash` and
`qa-patterns.bash` — because a `✓` among thirty others is indistinguishable from
a gate that actually compared something, which is the very confusion this gate
exists to remove. **This list is the only way to know when the gate is inert, so
a new skip condition must be added here in the same commit that adds it.**

**The deployed name is not always the repo name** (Plan 00081 F4).
`_git-account-helper.j2` deploys as `_git-account-helper`, so a basename comparison
looked for a `.j2` in `~/.local/bin`, never found one, skipped the file, and
still printed its pass line — Plan 00094's failure mode reproduced inside the
gate written to catch it. A `.j2` is now verified to have a real playbook `dest:`
under its stripped name (**exit 2** if not), and — since a rendered template
genuinely cannot be byte-compared — is **disclosed in the summary** rather than
silently omitted. The pass line also states how many scripts are not installed on
this host, because "2 match" and "2 match, 35 not installed" are different
sentences and only the first was ever printed.

**This changes when you run QA.** The table below says "before every commit", and
that is still right — but on the HOST this gate makes the repo's documented
`edit → playbook → deploy → test` order (see
[InfrastructureAsCode.md](InfrastructureAsCode.md)) **enforced** rather than
merely recommended: a changed script must be deployed before `qa-all.bash` will
pass. That is the intended sequence, not an obstruction — QA is a pre-*commit*
gate, and the workflow already puts deploy and test ahead of commit. If you are
mid-edit and want the other stages, run the deploy first; do not work around the
gate.

Run it alone with:

```bash
./scripts/qa-deployed-drift.bash
```

### gh-scope-outside-ssot

**What it is.** The single-source rule for GitHub OAuth scopes. There are two facts about
scopes, and each has exactly one home:

- **Which scopes a gh token must carry** lives in `vars/github-required-scopes.yml`.
- **How GitHub scopes imply one another** lives in `helpers/github_scopes/`. For example,
  an `admin:` scope covers the `read:` scope of the same name.

The rule (`.semgrep/gh-scopes.yml`) reports any other published file that names a scope, in
any language, docs and messages included. It reports two shapes:

- a name that can only be a GitHub scope: `prefix:name` with a GitHub prefix, or one of
  the underscore names;
- a literal list passed to `gh auth login` or `gh auth refresh` with `--scopes` or `-s`.
  That is where the bare names (`repo`, `gist`, `workflow`) turn up, and those are ordinary
  words anywhere else.

**Why it exists.** Copies drift. `run.bash` once logged in with no scopes, then made a
separate refresh for one named scope, while the play's audit checked the full list. The
owner therefore went through GitHub's authorisation more than once. The scope hierarchy was
also written out three times, once each in `run.bash`, `gh-account-setup.bash` and the
play. Found and defended under Defence Before Fix (Plan 00139).

**How to fix a finding.**

- **Code that needs the list:** read it from the file.
- **Code that needs to know what a token is missing:** ask the helper.
- **Messages and docs:** name the file, for example "every scope in
  `vars/github-required-scopes.yml`", and leave the scopes themselves out. The file is the
  place to read what each one is for.
- **Never** add an exclude to the rule to clear a finding. Excludes are only for files that
  cannot carry the hazard, such as a plan's prose or a changelog. Adding one is the
  owner's decision.

### owner-question-number

**What it is.** A public file says in words what the owner decided. It does not cite the number of
the question, because the questions are asked in a private room and a reader here cannot open it.
The rule (`.semgrep/gh-scopes.yml`, run by `qa-gh-scopes.bash` and summed under its own name)
reports a Q followed by two or three digits, in every published file it reads.

**Why it exists.** Comments and documents gave a number as the reason for a rule or a behaviour.
The number explained nothing to anyone outside the room, and the reason itself was often left out.

**How to fix a finding.** Put the decision in words: "refused, by the owner's ruling" and what the
ruling is, where that is not already said. An issue number or a plan's task may stay.

**A heuristic.** It judges by length. The owner's questions here have two or three digits; a plan's
own numbered questions and the chat tool's examples have one. An owner's question with one digit
passes.

**Not covered.** `CLAUDE/Plan/`, where plans and their journals still hold such numbers: a clean run
says nothing about them. `.claude/branch-removals.jsonl`, that one file, because the hooks daemon
writes it and nobody edits it by hand; a file beside it, or of its name elsewhere, is read. The trees
`scripts/qa-trees.tsv` keeps out of every gate. The rest of `.claude/` is read.

### checkout-ref-bypass

**What it is.** `scripts/test-run-bash-git-ref.bash` (issue #225) holds three facts about how
`run.bash` gets the fedora-desktop checkout:

1. **One acquirer.** Every `git clone`, `pull`, `fetch`, `checkout`, `reset` or `switch` in
   `run.bash` sits in `fd_checkout`, whatever global options come before the subcommand (`-C`,
   `-c`, `--git-dir`). The same holds for `gh repo clone`. `fd_checkout` clones when the
   checkout is absent. With `RUN_BASH_GIT_REF` set it pins the checkout to that ref and never
   pulls.

2. **Pin before use.** This applies before the repository step converges, in the main flow,
   to two kinds of line:

   - a line that runs checkout code: `python3 [flags] -m helpers.…`, `python3 …helpers/…`, or a
     checkout's `scripts/`;
   - a call of a function that runs checkout code, directly or through other functions.

   Such a line must follow a call to `fd_checkout`, or to a function that calls it, in its own
   `title` section. It may instead run from a variable that an earlier line set from such a
   call (`gh_scopes_dir="$(gh_scopes_repo)"`). Both repository steps (no-GitHub and account
   mode) must call `fd_checkout`.

3. **Behaviour.** `fd_checkout` is run against a local origin with a 40-hex ref and with a
   branch ref, on an absent checkout and on an existing one whose origin is migrated.

**Why it exists.** A caller that verifies a signed commit passes it as `RUN_BASH_GIT_REF`.
Only the no-GitHub path honoured the ref. The account path cloned or pulled the branch tip,
and `helpers.github443` and `helpers.github_scopes` ran from an unpinned checkout. A push
that landed after the caller's check was therefore provisioned unverified, while the log
claimed the declared ref was used.

**How to fix a finding.**

- **A new way to obtain or update the checkout:** call `fd_checkout <dir> <url> [git update args]`. Never call `git` directly.
- **New code run from a checkout before the repository step:** put an `fd_checkout` call
  ahead of it in the same section.
- **Never** narrow the patterns to clear a finding. Narrowing is the owner's decision.

### arch-pinned-artefact

**What it is.** A download, package or image reference that spells one CPU architecture
(`x86_64`, `x86-64`, `amd64`, `x64`, `linux64`) with no selection by the architecture the build
or host runs on: a release asset URL, a target triple, an RPM arch, a repo baseurl, a platform
key such as Chrome for Testing's `linux64`, an `lxc-create -a amd64`. The literal is allowed only
where it is the selection: a case arm label (`amd64)`), a map key (`x86_64:`), a line that
tests the architecture (`ansible_facts['architecture']`, `uname -m`, `dpkg --print-architecture`,
`TARGETARCH`, `GOARCH`, `platform.machine()`), or a line whose code names the ARM build beside
it (`aarch64`, `arm64`). Comment lines and trailing comments (a `#` or `//` after a space) are
prose, and an ARM name in a trailing comment hides nothing: `curl .../tool-x86_64.tgz # arm64 later` is reported. The rule is `.semgrep/arch-pin.yml`, proven against
`.semgrep/arch-pin.fixture`; run by `qa-arch-pin.bash` over every file git would publish but
documents, plans, tests and test data (the rule's excludes, each with its reason beside it) and
the trees `scripts/qa-trees.tsv` keeps out of every gate but `.semgrep`, the `.claude/ccy` project files and `.claude/ccy/Dockerfile`, this project's own image ([qa-trees-drift](#qa-trees-drift)). It is blocking with no allowlist: a finding fails the gate.

**Why it exists.** fedora-desktop runs on aarch64 as well as x86_64 (Plan 00243). Such a
reference installs nothing on the other architecture, or installs a binary that cannot run: the
ccy image did not build on an arm64 host because its Dockerfiles named x86_64 assets outright,
and Chrome for Testing has no linux-arm64 build at all. Found and defended under Defence Before
Fix (Plan 00243).

**How to fix a finding.** Select the artefact and its checksum by the architecture, one pinned
checksum per architecture, never skipped. In a Dockerfile (Debian based):

```bash
case "$(dpkg --print-architecture)" in
  amd64) asset=yq_linux_amd64; sha="${YQ_SHA256_AMD64}" ;;
  arm64) asset=yq_linux_arm64; sha="${YQ_SHA256_ARM64}" ;;
  *) echo "yq: no build for $(dpkg --print-architecture)" >&2; exit 1 ;;
esac
```

In a play, a map keyed by `ansible_facts['architecture']` (never the deprecated
`ansible_architecture`, which the ansible-patterns gate rejects; an unknown key fails the task,
and an `assert` naming the missing build says why) or a `when:` on it. Each upstream spells the
architecture its own way (`amd64`/`arm64`, `x86_64`/`aarch64`, `x64`), so map the name, never
substitute one into the other. Where no build exists for an architecture, use the alternative
(a distribution package) or fail on that architecture with a message naming the missing
component; never drop it silently. A sample string that installs nothing is still a finding:
write it with the running architecture, or move it into test data. **Never** add an exclude to
clear a finding; that is the owner's decision.

### secret-in-argv

**What it is.** A passphrase, password or other secret on a process's command line. Two rules
in `.semgrep/argv-leak.yml`, proven against `.semgrep/argv-leak.fixture.yml` (YAML, so
the Ansible rule reads it too), report under this one name:

- `secret-in-argv`, in any file: an option that takes a passphrase or password given an
  expanded value (`$var`, `$(...)`, a backtick, a Jinja `{{ }}`, a code identifier): ssh-keygen's
  `-P` and `-N`; `--password`, `--passphrase`, `--passwd` and `--pass`; openssl's `-pass` with
  `pass:`; a password-named variable (`$RC_PASS`, `${PASSPHRASE}`) given to grep, awk, sed or
  perl as an argument, outside a process substitution. A literal
  empty value (`-N ""`) is not a secret. The command is followed across line continuations and
  YAML or code list items. Prose that names the hazard is not judged (issue #221): a comment
  line, a comment after code (a blank, then `#` or `//` outside quotes, to the end of the
  line), and a Python docstring (the triple-quoted string that opens a file or follows a
  `def` or `class` line). Any other triple-quoted string is code, as it may hold a script.
  Comments of other forms (`/* */`, `<!-- -->`) are judged: the rule cannot tell where they
  start without misreading a glob such as `dir/*`.
- `secret-in-argv-ansible`, in YAML: a Jinja expression naming a secret (password, passphrase,
  passwd, secret, token, psk, credential, api key, private key, shadow, hash, salt, `_pp`) inside
  a task's `shell`, `command`, `raw`, `script` or `expect` text or argv, or inside
  `environment:`; and in `environment:`, any Jinja value given to a key so named
  (`UNIFI_ADMIN_HASH: "{{ unifi_admin_hash.stdout }}"`), whatever the value is called; and
  any Jinja `password:` of the user module, which runs `useradd`/`usermod -p HASH`. Not
  under `stdin:` or expect's `responses:`, and not the passwd database (`getent_passwd`), a
  secret's name, label, file or path, or a file checksum (`dockerfile_hash`, `sha256_hash`).

Run by `qa-argv-leak.bash` over every file git would publish but plan prose and changelogs
(the rule's excludes) and the trees `scripts/qa-trees.tsv` keeps out of every gate
([qa-trees-drift](#qa-trees-drift)). Blocking with no allowlist.

**Why it exists.** Every local user can read a running process's argv
(`/proc/<pid>/cmdline`, `ps`). `play-github-cli-multi.yml` wrote the GitHub SSH passphrase to a
file, then gave ssh-keygen `-P` the value `"$(cat /tmp/.github_ssh_pp)"`, which puts it straight back on
ssh-keygen's command line (issue #220). In Ansible the command line is wider than the command:
the shell module runs `/bin/sh -c '<the whole rendered script>'`, and `environment:` is rendered
into the line that starts the module, `/bin/sh -c 'NAME=value python3 .../AnsiballZ_command.py'`.
`no_log` hides the task's output, not either command line. A task's `stdin:` and a module
parameter (copy's `content:`) travel in the module's payload and never reach one. Found and
defended under Defence Before Fix (issue #220).

**How to fix a finding.** Give the secret to the process that needs it on stdin, or in that
process's own environment set by a program (bash `NAME="$value" cmd`, Python `env=`), never by
Ansible's `environment:`. ssh-keygen has no stdin option for `-P`/`-N`: let it ask, with
`SSH_ASKPASS=<helper> SSH_ASKPASS_REQUIRE=force` and a helper that prints the passphrase from
its environment; `helpers/ssh_passphrase` does this for the plays, taking the passphrase on the
task's `stdin:`. A tool that reads a secret from the environment is changed to read it from
stdin when a play runs it. A filter takes the pattern from a process substitution
(`grep -F -f <(printf '%s\n' "$pw")`) or from its environment (`s="$pw" awk '... ENVIRON["s"]'`).
A local user's password is hashed by `openssl passwd -6 -stdin` and set by `chpasswd --encrypted`
from `stdin:`, never through the user module's `password:`. A name-based rule cannot see a secret under an innocent name: name a
variable that holds one for what it holds. **Never** add an exclude to clear a finding; that is
the owner's decision.

### token-bundle-into-place-issued

**What it is.** A bundle issued with `--credential token` and sent into the placement,
`teamchat seat place-issued`. The rule in `.semgrep/place-issued-token.yml`, proven against
`.semgrep/place-issued-token.fixture`, finds the token credential flag (or the choice
of password or token) on the same line as a pipe into the placement, and a command built on one
line (a shell variable, a Go string literal) that a pipe into `place-issued` at most fifteen
lines later receives. Run by `qa-place-issued-token.bash` over every file git would publish but
plan prose and changelogs (the rule's excludes) and the trees `scripts/qa-trees.tsv` keeps out of
every gate. Blocking with no allowlist.

**Why it exists.** `seat place-issued` places a seat in a ccy pool, and a pool seat keeps a
password (gate B, the owner's ruling): it refuses a token bundle with exit 78. `--credential token` is for an LXC guest seat, which the lxc apply places itself. The cross-network guide, the
`team rotate-ca` help and stderr, and the X30 lab script all piped a token bundle into
`place-issued`, so whoever followed them got a refused placement and no seat (issue #248). Found
and defended under Defence Before Fix.

**How to fix a finding.** Issue the seat with `--credential password`; for a lost bundle,
`member reissue --handle H --credential password` piped into the same `place-issued`. **Never**
add an exclude to clear a finding; that is the owner's decision.

### unit-holds-boot-target

**What it is.** A systemd unit that a boot target wants (`WantedBy=` or `RequiredBy=`
`multi-user.target`, `graphical.target`, `default.target`, `basic.target` or `sysinit.target`),
whose start job stays open while it works (`Type=oneshot`, `notify`, `notify-reload`, `dbus` or
`forking`), that declares a start longer than systemd's default 90 s (`TimeoutStartSec=` above
it, `infinity` or `0`), and that is not ordered `After=` the target that wants it. The rule in
`.semgrep/boot-hold.yml`, proven against `.semgrep/boot-hold.fixture`, reads each unit from one
`[Unit]` to the next, with its keys at a line start, after a quote or after a `\n` escape, so a
unit file, a Jinja template, an Ansible `content:` block and a Go string are all read. The finding
is the unit's `[Unit]` line. Run by `qa-boot-hold.bash` over every file git would publish but plan
prose and changelogs and the trees `scripts/qa-trees.tsv` keeps out of every gate. Blocking with
no allowlist. Plan prose is left out because no unit is installed from it: run over it, the rule
finds only design text (Plan 018's first-boot unit, which is meant to run before the desktop, and
a design listing), and a unit taken from a plan into code is judged there.

**Why it exists.** A target that wants a unit is ordered after it by default, so it is reached
only once the unit's start job ends: for a oneshot, when the program exits; for notify, dbus and
forking, when the program says it is ready. A long declared start says the unit waits on
something slow. `fedora-desktop-self-update-verify.service` waited up to 25 minutes on the
restored sessions as a oneshot wanted by `multi-user.target`, held the target for 11 minutes, and
an external post-boot health check that waits for `multi-user.target` timed out on a healthy
guest (issue #263). In the user manager the same shape holds `default.target`, and with it
`user@UID.service` and a login. Found and defended under Defence Before Fix.

**How to fix a finding.** Order the unit `After=` the target that wants it: the target is then
reached first and the unit runs after it (systemd adds no default ordering that would make a
cycle). Where the unit is a long check that need not count as started only once it ends, make
it `Type=exec` and bound it with `RuntimeMaxSec=` instead of `TimeoutStartSec=`, so the boot's job
queue empties as soon as it runs; a failure still fails the unit. Where something must really
wait for it, keep the start and say why in the unit. **Never** add an exclude to clear a finding;
that is the owner's decision.

**What it does not see.** A unit whose `WantedBy=` is held in a separate constant from its
`Type=` lines (teamchat's `installLines` in Go), and a quick-looking unit with no declared bound
whose program is slow (a oneshot has no start timeout by default). The independent search of
issue #263 read every unit the repository writes for both; it found one of the second kind,
`kernel-version-manager.service`, which is ordered after `multi-user.target`. Widening the rule to
every oneshot with no start bound is the owner's decision (issue #263): it would flag
`lxc-docker-user-iptables-reconcile.service` and `ccy-sessions-restore.service`, both quick, and
neither has a free fix.

### unit-local-bin-off-path

**What it is.** A systemd unit with an `Exec*=` key (`ExecStart=`, `ExecStartPre=`,
`ExecStartPost=`, `ExecStop=`, ...) whose value names a command in the user's `.local/bin`
(under `%h`, `$HOME`, `~`, `/home/<user>` or a Jinja home such as `/home/{{ user_login }}`), and no
`Environment=` line that sets `PATH` with that directory as one of its entries. The second rule
of `.semgrep/boot-hold.yml`, proven against the same fixture and run by the same gate,
`qa-boot-hold.bash`, which names its findings `unit-local-bin-off-path` and sums them apart. It
reads each unit as [unit-holds-boot-target](#unit-holds-boot-target) does (from one `[Unit]` to
the next: a unit file, a Jinja template, an Ansible `content:` block, a Go string); the finding
is the unit's `[Unit]` line. Blocking with no allowlist.

**Why it exists.** A user manager started at boot through linger has systemd's default PATH
(`/usr/local/sbin:/usr/local/bin:/usr/bin`), with no `~/.local/bin`. The unit's own command is
named by its full path and starts, but whatever it runs by bare name, and every process it
leaves behind, inherits that PATH. `ccy-sessions-restore.service` restored sessions whose
launcher ran `ccy-teams` (in `~/.local/bin`) by name: exit 127, and the session never came back
(fedora-desktop#635). Found and defended under Defence Before Fix; the sweep fixed ten units.

**How to fix a finding.** Add `Environment=PATH=%h/.local/bin:/usr/local/bin:/usr/bin` to the
unit's `[Service]` section. **Never** add an exclude to clear a finding; that is the owner's
decision.

**What it does not see.** A unit whose command lives elsewhere but runs a `~/.local/bin` command
by bare name (no text in the unit says so), and a `PATH` set in a drop-in for a base unit
judged on its own.

### github-poll-too-often

**What it is.** A script, recipe or hint that runs gh's run watcher, or its pull-request checks
watcher (`pr checks` given `--watch`), without an interval of 60 seconds or more on the same line
(`--interval`, `-i`, or `--interval=`). The rule in `.semgrep/gh-poll.yml`, proven against
`.semgrep/gh-poll.fixture`, reads every line of every file git would publish (any language: a
shell script, a Markdown recipe, a Go string that prints the command), and an interval named only
in a trailing `#` comment does not count. Run by `qa-gh-poll.bash` over every file git would
publish except plan prose, changelogs and the trees `scripts/qa-trees.tsv` keeps out of every
gate. Blocking, with no allowlist.

**Why it exists.** Both watchers ask GitHub every 3 seconds by default, about 1,200 calls an hour
each, and every session on the account shares one limit of 5,000 calls an hour. Two such watchers
and a peer's polling loop ran it out, and every agent's `gh` call failed until the hour reset.
Found and defended under Defence Before Fix.

**How to fix a finding.** Give the interval on the same line, at least a minute:

```bash
gh run watch <run-id> --exit-status --interval 60
gh pr checks <pr> --watch --interval 60
```

Or ask once (`gh run list --workflow qa.yml`, `gh run view <run-id>`) and wait at least a minute
before asking again.

Always name the run, selected by the commit it judges from the unfiltered listing
([github-runs-filtered-lookup](#github-runs-filtered-lookup)):
`gh run list --workflow qa.yml --limit 300 --json databaseId,headSha,event,status,conclusion --jq '.[] | select(.headSha == "<sha>" and .event == "push")'`.
A watch that names no run can pick a branch's earlier run, which GitHub cancels when a newer
push arrives. `--exit-status` is not a verdict on a cancelled run (it exits 0), so read the run's
`conclusion` after the watch and take only `success`. **Never** add an exclude to clear a finding; that is the owner's decision.

**What it does not see.** A loop that calls a one-shot command (`gh run view`, `gh api`) with a
short `sleep` between calls: the sleep and the call are separate lines, often in separate files.
The sweep that found this rule's instances read every such loop in the repository and found none.

### github-runs-filtered-lookup

**What it is.** A lookup of a commit's workflow runs that asks GitHub to filter the runs
listing: an `actions/runs` or `actions/workflows/<file>/runs` path with any query parameter
but `per_page` and `page` (`head_sha`, `event`, `branch`, `status`, ...), or `gh run list` with
`--commit`, `--event`, `--branch`, `--status`, `--user` or `--created` (or their short forms),
which send those filters. A second rule in `.semgrep/gh-poll.yml`, proven against
`.semgrep/gh-poll.fixture` and run by `qa-gh-poll.bash` over the same files as
[github-poll-too-often](#github-poll-too-often). Blocking, with no allowlist.

**Why it exists.** GitHub answers a filtered runs listing from an index that can lag by an hour
or more, while the unfiltered listing of a workflow's runs is current. For hours the push gate's
`head_sha` and `event` query answered no run for commits whose QA run had passed, so every move
of F44 was refused; the release check used the same lookup (`gh run list --commit`). Found and
defended under Defence Before Fix (issue #491).

**How to fix a finding.** Read the workflow's unfiltered listing, newest first, a bounded number
of runs, and select the commit's runs yourself:

```bash
gh run list --workflow qa.yml --limit 300 --json headSha,event,status,conclusion
gh api "repos/<owner>/<repo>/actions/workflows/qa.yml/runs?per_page=100&page=1"
```

### ci-fetch-unbounded

**What it is.** A `curl` in a file CI runs (`.github/workflows/*.yml`, `scripts/ci-*.bash`)
whose command has no `--retry` or no `--max-time`, or whose count or bound is `0` (`--retry 0`
retries nothing, `--max-time 0` bounds nothing); a `wget` there with no `--tries`/`-t` of 2 or
more or no `--timeout`/`-T` of 1 or more (`--tries=0` retries without end). A huge bound is not
judged: no pattern can say how long is too long. A command is its line and the lines a
trailing backslash continues. A third rule in `.semgrep/gh-poll.yml`, proven against
`.semgrep/gh-poll.fixture` and run by `qa-gh-poll.bash`; its findings are counted under its own
name. Blocking, with no allowlist.

**Why it exists.** The QA job downloads its pinned tools with curl. A bare `curl -fsSL` waits as
long as the network does: one `SSL connection timeout` on one download failed the whole required
`QA` job with no finding about the code, and the landing waited on a re-run. `--connect-timeout`
alone does not bound a transfer that stalls after the connection; `--max-time` does. Found and
defended under Defence Before Fix (issue #687).

**How to fix a finding.** Download through `scripts/ci-fetch.bash URL FILE`, the one place that
sets `--retry 5 --retry-all-errors --retry-delay 3 --connect-timeout 20 --max-time 300`. Check
the pinned sha256 of `FILE` afterwards, as every caller does: curl rewrites the whole file on each
try, so a partial download cannot pass the check. A fetch that needs other bounds names them
itself, with both flags in the same command.

A commit-addressed question (`commits/<sha>/check-runs`) is not a filter and is not reported.
**Never** add an exclude to clear a finding; that is the owner's decision.

### secret-on-normal-screen

**What it is.** A secret written to a terminal's normal screen: a password, passphrase, token,
secret, credential, API or product key, named so (a name that ends in what it is, optionally
`_content` or `_value`; not the name, file, path, count or owner of one), or the output of a
command that prints one (`gh auth token`, the vault helper's decryption, `ansible-vault view`,
`secret-tool lookup`, `lpass show --password`, `claude setup-token`). Four rules in
`.semgrep/secret-screen.yml`: `secret-on-normal-screen` (shell, in any file that holds it: a
script, a template, a play's shell block or a bashrc a play writes) finds an `echo` or `printf`
of a secret alone, an unquoted heredoc holding one read by `cat`, a secret-printing command run as
a statement, a variable assigned from one and printed, and `setup-token` piped into `tee`;
`secret-read-echoed` finds `read` of a secret without `-s`; `secret-on-normal-screen-python`
finds a secret printed or written to a stream and `input()` asking for one;
`secret-on-normal-screen-ansible` finds a `debug` task that shows one. Output that is redirected
to a file, captured, piped into a consumer (not one that passes it on: `cat`, `tee`, `tr`,
`sed`, `awk`, `grep`, `cut`, `head`, `tail`, `sort`, `column`), or a function's last line (its
return value, judged at the call site) does not reach the screen and is not a finding. Run by
`qa-secret-screen.bash` over every file git would publish but documents, Go, test suites and
their data, and the trees `scripts/qa-trees.tsv` keeps out of every gate. Blocking with no
allowlist.

**Why it exists.** A terminal keeps what its normal screen showed in its scrollback, and tmux in
a pane's history, long after the program that printed it has moved on: a secret shown there
"once" stays readable to anyone who scrolls up, shares the screen or reads the terminal's or
tmux's log, and a play's output is also its run log. The alternate screen (the one an editor or
pager uses) keeps no scrollback. Issue #255 found the class in Go (rule
`project_secret_scrollback`); issue #261 found it in the vault helper, ccy's token flows, the
agent team bus's human password, the bashrc token functions and two plays. Found and defended
under Defence Before Fix.

**How to fix a finding.** Show the secret through the secret screen, which is plain when its
output is not a terminal (so a capture still gets the value) and on a terminal shows it on the
alternate screen, cleared when Enter is pressed: in shell pipe it through
`scripts/secret-screen.bash`, or in ccy's launcher and libraries (deployed without the checkout)
through `"$SCRIPT_DIR/claude-yolo" --secret-screen`; in Python call `show_secret` of
`helpers/agent_bus/screen.py`; in Go use `term.SecretScreen`. Read a secret with `read -s` (then
a newline on stderr) or `getpass`. In a play print no secret at all: name the command that shows
it on the secret screen (as the MOK enrolment steps name `./vault.bash get mok_password`).
**Never** add an exclude to clear a finding; that is the owner's decision.

**What it does not see.** A secret echoed inside a sentence (`echo "Token: $x"`): names such as
`SELECTED_TOKEN` hold a file's name there, so judging every such line is the owner's decision. A
function whose output is a secret called bare at a prompt, and a secret whose name does not say
what it is. The rules are line-based: a print inside a block whose whole output is piped to the
secret screen on a later line is still a finding, so such a block builds its text and prints it on
the line that pipes it (the vault helper's `dump`), or opens the pipe on the line of the heredocs
(ccy's token export).

### host-prompt-git-unhardened

**What it is.** A shell prompt runs git in whatever directory the shell is in, every time it
draws, with nobody asking. `.semgrep/prompt-git.yml` reports a source of bash-git-prompt's
`gitprompt.sh` that is not followed, on the next line, by `source /var/local/git-prompt-hardened.bash`; git's own prompt helper (`__git_` + `ps1`) in code; and a `PS1`
that runs git in a command substitution. Run by `qa-prompt-git.bash` over every file git would
publish but plan documents and changelogs, and the trees `scripts/qa-trees.tsv` keeps out of
every gate. Blocking with no allowlist.

**Why it exists.** In a checkout a container mounts and writes, the container chooses
`.git/config`: a plain git the prompt runs there starts its `core.fsmonitor`, pager or filter on
the host when the person `cd`s in. The fourth Plan 00266 security review found bash-git-prompt
doing exactly that (#445). Found and defended under Defence Before Fix.

**How to fix a finding.** Source `/var/local/git-prompt-hardened.bash` on the line after
`gitprompt.sh` (`play-git-configure-and-tools.yml` installs it and `git-prompt-git`, the prompt's
hardened git, which `scripts/test-git-prompt-hardened.bash` proves); a prompt of your own runs
no git, or runs `/usr/local/libexec/git-prompt/git`. **Never** add an exclude to clear a
finding; that is the owner's decision.

**What it does not see.** A prompt that reaches git through a function or a script of its own
(only the three shapes above are matched), and git a person types: that is theirs.

### repeated-notice-stacks

**What it is.** A systemd unit that says it is started again and again (`StartLimitIntervalSec=`
or `StartLimitBurst=`, which a unit has only because it repeats, or `Restart=` other than `no`)
and runs `notify-send` without `--replace-id`, so every run adds a new desktop notice.
`.semgrep/notice-stack.yml`, proven against `.semgrep/notice-stack.fixture`, reads each unit from
one `[Unit]` to the next, as `unit-holds-boot-target` does, so a unit file, a Jinja template, an
Ansible `content:` block and a Go string are all read; the finding is the unit's `[Unit]` line.
Run by `qa-notice-stack.bash` over every file git would publish but plan documents and
changelogs, and the trees `scripts/qa-trees.tsv` keeps out of every gate. Blocking with no
allowlist. `qa-changed` runs it for a changed unit file, template or file under a `systemd`
directory; a unit written inline in a play or in Go is judged by the full run.

**Why it exists.** A notice for a failure that lasts is sent again on every run, and GNOME never
expires a critical notice, so the notices stack on screen for as long as the cause does.
`stt-watch-failed.service`, the OnFailure of the 5-minute `stt-watch.service`, held to one start
an hour, still stacked a new critical notice every hour for a day while the GPU was out of
CUDA's reach after a driver upgrade (#565). Found and defended under Defence Before Fix.

**How to fix a finding.** Keep the id `notify-send --print-id` prints (in the runtime directory,
`%t` in a user unit) and pass it back as `--replace-id`, so one notice stays current; key the
kept id to the graphical session, since notice ids start again with each GNOME Shell.
`stt-watch-failed.service` is the model. A notice for a one-off event belongs in a unit with no
start limit and no restart. **Never** add an exclude to clear a finding; that is the owner's
decision.

**What it does not see.** A notice sent by a program the unit runs (the rule reads the unit
text), and a unit made recurring only from outside (a timer or another unit's `OnFailure=`) with
no start limit or restart of its own. The one-off notices are left alone by design: the Lightning
memory-cap unit (`agent-bus-lightning-capped@.service`, once per scope a kill fails, no start
limit, nothing restarts it) and the Lightning tripwire's notice (Go code, no unit).

### exit-count-read-as-code

**What it is.** Python that runs rpm (or `rpmkeys`, `rpmquery`, `rpmverify`) with a list spliced
into its arguments (`["rpm", "-qf", *paths]`), so the number of subjects is not fixed, and then
compares the run's `returncode` with a code other than 0: `== 1`, `in (0, 1)`, `<= 1` and the like.
`.semgrep/exit-count.yml`, proven against `.semgrep/exit-count.py`. Run by `qa-exit-count.bash`
over every file git would publish (the rule reads Python), and by `qa-changed` for any changed
Python file. Blocking with no allowlist.

**Why it exists.** rpm's query, verify, install and erase modes exit with the NUMBER of arguments
that failed, capped at 254 (`tools/rpm.cc` returns `RETVAL(ec)`; `lib/query.cc` adds one for each
argument that matched nothing). With one subject that is 0 or 1; with a list it is any number.
Plan 00286's PATH triage asked `rpm -qf` about 400 files at a time and accepted only 0 and 1, so
on a real host every run "failed" with `rpm -qf exited 147` and the host side was never judged.
Found and defended under Defence Before Fix. `dpkg -S` is not in the class: `dpkg-query` exits 1
for any number of misses (`return !!misses`).

**How to fix a finding.** Read each argument's answer from rpm's own output (in the C locale:
`file X is not owned by any package` and `package X is not installed` are on stdout), treat
anything on stderr or a signal as a run that did not answer, and accept the exit status only as
the count of misses that output shows, `min(misses, 254)`. Or ask about one subject per run, where
0 and 1 are the only answers. `CLAUDE/Plan/00286-machine-only-command-prefix/path_probe.py`
(`rpm_owned`) is the model. **Never** add an exclude to clear a finding.

**What it sees.** The argv's first item names rpm in any text it holds, an f-string that ends in
`/rpm` included. The argv may start with it or splice in a variable bound earlier
in the same function to a list that does (`argv = ["rpm", "-qf"] if ... else [...]; run([*argv, *chunk])`), and the status may be read where the call is or in a function of the same file the
result is handed to (`rpm_owned(chunk, done)`, the probe's own shape). A status read in a header of
a function that stands before its caller (a default, an annotation, a type parameter, a decorator, a
class's bases, a lambda's default, an `except` clause, a `type` statement, the `else` of a loop) is
reported as `exit-count-read-as-code-in-a-header`: the same defect with the same fix, in a rule of
its own only so that the search stays quick.

**What it does not see.** The rule covers rpm in **Python only**. Shell and Ansible (an `rc`
test after `rpm -q`) have no detector: they were swept by hand when the rule was written, and
every rpm call in shell and Ansible names one subject, where the count is 0 or 1. In Python it
misses an argv passed whole (`cmd = [...]; run(cmd)`), a call behind a wrapper function, a
result handed across files or through more than one function, and a status read in the guard of a
`case`, which semgrep does not search.

### path-run-import-unbootstrapped

**What it is.** A Python file with an `if __name__ == "__main__":` block that imports
this repository's own `helpers` or `tests` package (bare, dotted, from-import or aliased, at module
level or in a function) before putting the checkout root on `sys.path`.
`.semgrep/path-run-import.yml`, proven against `.semgrep/path-run-import.py` on every run; the
command's real-semgrep tests also hold `.semgrep/path-run-import-nomain.py` (a library module with
no `__main__` block) and `.semgrep/path-run-import-bootstrapped.py` (the fixed form) silent. Run by
`qa-path-run-import.bash` over every file git would publish (the rule reads Python), and by
`qa-changed` for any changed Python file. Blocking with no allowlist.

**Why it exists.** Run by path (`python3 helpers/pkg/mod.py`), Python puts the script's own
directory on `sys.path`, not the checkout root, so `import helpers...` fails with
`ModuleNotFoundError` before the `__main__` block is reached. Only `python3 -m helpers.pkg.mod`
from the root works, while the `__main__` block says the file is a command, so a reader runs it by
path (issue #708).

**How to fix a finding.** Before the first such import, put the checkout root on `sys.path`,
derived from the file itself:

```python
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[N]))

from helpers.play_ledger import plays
```

with `N` chosen so that it names the checkout root (`parents[2]` for `helpers/pkg/mod.py`). Ruff
accepts a `sys.path` call before imports, so no `E402` ignore is needed. **Never** add an exclude
to clear a finding.

**What it does not see.** A `sys.path` change made by another module the file imports, or by an
environment variable (`PYTHONPATH`), is not credited: the insert has to be in the file, before
the import, in the same block or an enclosing one. A call after the import, in the same function
or anywhere else, does not count.

- **Which directory the call adds.** The rule credits a `sys.path.insert` or `sys.path.append`
  that comes first (another method, such as `remove`, adds nothing and is not credited), and it
  does not check that the call names the checkout root. `tests/helpers/test_path_run_bootstrap.py`
  checks the `Path(__file__).resolve().parents[N]` form: every such insert under `helpers/`,
  `tests/` and `CLAUDE/Plan/` must name the root. An insert of another form (a `REPO_ROOT`
  variable, or a `dirname(__file__)/..` chain) is checked by neither, so a new file should use
  the `parents[N]` form.
- **How the `__main__` block is found.** By its text, wherever it stands in the file: an `if` or
  `elif` that starts with `__name__ ==`, brackets and comments between allowed. What it is compared
  with is not judged, so a constant, joined or added strings, any quote or prefix, and a second
  condition after it all count. The one comparison passed over is with a single plain string that is another name. A block
  written inside a string counts too, so a library that shows one in a docstring is judged as a
  command. Not seen: the comparison the other way round (`"__main__" == __name__`), after another
  condition, or made with `in` or `!=`.
- **Files left out on purpose.** A file with no `__main__` block is a library. It is imported by
  name, so `sys.path` belongs to whatever imported it. A file that imports neither `helpers` nor
  `tests` needs nothing on `sys.path`.
- **Not covered: an executable file with no `__main__` block.** Such a file, with a Python
  shebang, runs its module body by path too. Semgrep cannot read a file's mode, so the rule does
  not cover it. None exists today. The remediation record refers it to the owner
  (`CLAUDE/DBF/2026-12-23-helper-path-run.md`).

### statvfs-block-size

**What it is.** Python that sizes a statvfs block count (`f_blocks`, `f_bfree`, `f_bavail`) by
anything but the fragment size `f_frsize`: the I/O size `f_bsize`, a block-size literal, a size
passed in, or nothing (a count divided as if it were bytes). `.semgrep/statvfs-size.yml`, proven
against `.semgrep/statvfs-size.py`. Run by `qa-statvfs-size.bash` over every file git would
publish (the rule reads Python), and by `qa-changed` for any changed Python file. Blocking with no
allowlist. The Go half of the class is the project rule `project_statfs_block_size`
([GoProjectRules.md](GoProjectRules.md#project_statfs_block_size)).

**Why it exists.** statvfs counts blocks in units of `f_frsize`; `f_bsize` is only the preferred
I/O size. Where the two differ a byte count sized by `f_bsize` is wrong by their ratio, so a
free-space check passes on a full disk or refuses work on an empty one. Issue #657 found the
speech-to-text recorder's free-space check doing this in Go; the class was defended in both
languages it can occur in (Plan 00290). No Python instance existed when the rule was written.

**How to fix a finding.** Multiply the count by `f_frsize` after refusing `f_frsize <= 0`, or use
`shutil.disk_usage(path)`, which reports bytes. Read `f_bsize` only to size an I/O buffer.
**Never** add an exclude to clear a finding.

**What it sees.** A product (either side), a true or floor quotient (the count on the left), a
left shift, their augmented assignments (`*=`, `/=`, `//=`, `<<=`) and their `operator` and
dunder calls (`operator.mul` and `operator.imul` and their division and shift siblings,
`count.__mul__(n)`, `int.__mul__(count, n)`) of a count read by name (`st.f_bavail`,
`os.statvfs(p).f_bfree`), by `getattr(st, "f_bavail")` or by index of a statvfs result (`st[4]`,
`os.statvfs(p)[2]`), directly, through a name the same scope assigned it to (a walrus included),
or through a name unpacked from the result (`_, frsize, blocks, *_ = os.statvfs(p)`).
Not matched: a side that carries `f_frsize` (by name, `getattr`, index 1, or a name assigned one),
a ratio of two counts, and a product or quotient by an integer literal below 512 (a percentage, a
halving), which cannot stand for a fragment size.

**What it does not see.** A count or a size carried across functions, into an attribute or a
container, or through more than one name. That limit cuts both ways: a fragment size copied
through a second name (`size = frsize; other = size`) or built by an expression (`frsize * 1`)
is not recognised, so a correct product by it is reported, and a count copied through a second
name is missed. The fixture keeps each as a `todook`/`todoruleid` line. The Go rule `project_statfs_block_size` has the same limit across functions and fields. Following
values that far is the one wider rule Plan 00290 referred to the owner.

### suite-dir-in-scratch

**What it is.** A test suite, or a plan folder's test, that makes its working directory straight in
`untracked/scratch`: by `mktemp` or `mkdir` with the path in the call, through a variable that holds
the path or the folder, or in Python by `mkdtemp`, `TemporaryDirectory` or `(folder / name).mkdir()`.
One rule for shell and Python in `.semgrep/temp-exclusive.yml`, run by `qa-temp-exclusive.bash`
beside [temp-not-exclusive](#temp-not-exclusive), because that gate already reads both languages
over every published file. Blocking with no allowlist.

**Root problem.** The hooks daemon owns `untracked/scratch` and clears it by age. A suite's directory
there can be renamed or removed while the suite runs, and each one a killed suite leaves counts
against the folder's cap until every session is stopped from making a directory (issue #787: 13
suites and two plan tests).

**What stops it coming back.** This rule, and one helper that makes the directory in one place:
`suite_work_make` clears what is older than a day in `untracked/suite-work`, which no other tool
touches, so leftovers cannot pile up there either.

**How to fix a finding.** In shell, source `scripts/lib/_suite-work.inc.bash`, then
`work="$(suite_work_make "$REPO_ROOT" test-example)" || exit 1`, the git ceiling on the next line
(`bash-test-scratch-inside-checkout` asks for it) and the suite's own `trap`. In Python, `mkdtemp`
with `dir` set to `untracked/suite-work`. A suite that needs nothing inside the checkout uses a plain
`mktemp -d`. **Never** add an exclude to clear a finding; that is the owner's decision.

**What it does not see.** A variable used more than 40 lines after it is set, or set in another file.

### temp-not-exclusive

**What it is.** A file written whole goes to a temporary beside it that is then renamed into
place, so no reader sees half of it. The defect is a temporary created without an exclusive
create: a shell redirect, `install`, `cp`, `open(path, "w")`, `write_text` or `os.open` without
`O_EXCL` opens whatever is already at the name and follows a link planted there. Two rules in
`.semgrep/temp-exclusive.yml`: `temp-not-exclusive` (shell, in any file that holds it) finds a
path named by the process id (`$$`, `${$}`, `$BASHPID`) that a redirect writes, that `mv` moves, or
that a variable holds which a later line moves with `mv`, and a path under a fixed suffix
(`.tmp`, `.new`, `.part`, `.temp`) that a redirect writes and an `mv` on that line or within 40
lines after it moves, or that a variable holds which a later line moves with `mv`;
`temp-not-exclusive-python` finds a
non-exclusive create at a path the same function renames, replaces or links into place, whatever
its name. Run by `qa-temp-exclusive.bash` over every file git would publish but documents and Go
(Go is judged by the analyzer `project_temp_not_exclusive`, [GoProjectRules.md](GoProjectRules.md))
and the trees `scripts/qa-trees.tsv` keeps out of every gate. Blocking with no allowlist.

**Why it exists.** A pid-named temporary (`<file>.tmp.<pid>`) is a name anyone who can write the
directory can guess, and a container that shares the directory can plant a link there first;
two writers in different pid namespaces can also share one pid and so one temporary. The
fedora-desktop#417 review found the class in Go's `fsx.WriteAtomic`; the Plan 00265 R36 review
found it in the ccy launcher's libraries, its lifecycle plugin and the helpers. Found and
defended under Defence Before Fix.

**How to fix a finding.** In shell, `tmp=$(mktemp -- "$file.tmp.XXXXXXXXXX")` in the target's
directory (keep a `.tmp.` infix where readers skip in-flight writes), and fail when it fails; for
a symlink, `ln -s` without `-f` to a fresh name (`symlink(2)` is exclusive). In Python,
`fd, name = tempfile.mkstemp(dir=<target's directory>)` and `os.fdopen(fd, ...)`, or open the
temporary with mode `"x"` or `os.O_CREAT | os.O_EXCL`. **Never** add an exclude to clear a
finding; that is the owner's decision.

**What it does not see.** In shell, a fixed-suffix temporary under another suffix, one written
by `install` or `cp` straight to a literal path rather than by a redirect, and an `mv` more than
40 lines after the write. A
`$$` followed by a name character, `(` or `{` is not read as the process id: in a systemd unit it
is the escape for a literal `$` (issue #567), so `tmp=$$(mktemp ...)` there is an exclusive
create, and a bash `$$` fused to a name (`file.$$x`) is therefore not seen. A
temporary created in one function and moved in another (Python), and the daemon-deployed `.claude/ccy/claude-supervise.py` and
`.claude/provision.sh`, which every gate leaves to the daemon's own QA.

### find-race-negated-stat-test

**What it is.** A find over a tree that changes while it is walked must judge only entries that
still exist. GNU find's `-ignore_readdir_race` makes an entry that vanished between readdir and
stat no error, but the entry is still tested. Every test that needs the stat (`-uid`, `-user`,
`-group`, `-perm`, `-newer`, `-size`, `-links` and the rest) is false for it, so a negated stat
test is true and the vanished entry matches.

The rule (`.semgrep/find-race.yml`) reports, in any published file, the option followed by a
negation (`!`, `-not`, alone or opening a group) of a stat test with no `-links` between them,
and a negated stat test followed by the option. It follows the command across shell line
continuations and across YAML or code list items, so an Ansible `argv:` list and a subprocess
list are read like a shell line.

**Why it exists.** The rootless store ownership probe (`tasks/podman-store-ownership-probe.yml`)
looked for a file owned outside the user's uid and subuid range with negated `-uid` tests. A
running container deleted a `/tmp` file during the walk, the probe printed it, and
`play-podman.yml` failed for a store that was clean (issue #152). Found and defended under
Defence Before Fix.

**How to fix a finding.** Put `-links +0` after the option and before the first negation. It is
true for every entry that exists and false for one that cannot be stat'ed, and find keeps the
stat it made, so every later test judges the same, existing entry. In a YAML `argv:` list quote
it (`"+0"`): unquoted it is the integer 0, Ansible passes `-links 0`, and the find matches
nothing at all, so the rule accepts only the quoted item. A test answered from the
directory entry alone (`-type`, with d_type) is no guard. `scripts/test-podman-store-probe-race.bash`
is the proof against a real churning tree. A find without the option over a live tree is not
reported: it prints the vanished name too, but exits non-zero, which a fail-fast caller stops on.
**Never** add an exclude to clear a finding; that is the owner's decision.

### find-owner-uid-only

**What it is.** A find that asks whose a file is by number must ask the gid as well as the uid.
The rule (`.semgrep/find-race.yml`, run by `qa-find-race.bash` and summed under its own name)
reports a find with `-uid` or `-nouser` and no `-gid` or `-nogroup`, followed across lines as
[find-race-negated-stat-test](#find-race-negated-stat-test) is.

**Why it exists.** A rootless user namespace maps uids and gids separately, so a file whose uid is
mapped and whose gid is not is still foreign to it: podman cannot relabel it, and
`podman system check` fails on it. The store ownership probe and the scan for the old id range
tested the uid alone and passed such a file by (issue #563).

**How to fix a finding.** Test the gid side in the same find:
`find "$dir" \( ! -uid 0 -o ! -gid 0 \) -print`.

**Not caught.** `-user` and `-group` (by name they ask who owns a file, not what a namespace maps;
`-user 1000` is a uid test and goes by too), the uid read without a find test (`stat -c %u`,
`-printf %U`, `ls -n`), a find whose tests come from a variable, and the Markdown under
`CLAUDE/Plan/`, whose journals and reports are records that may not be reworded; every other
document is read. One line is one find: a `-gid` after a `&&`, `;` or `|` on the find's own line
counts as the find's, and so does a `-uid`, so write the next command on its own line. The rule
cannot tell that a uid test alone is enough for some question; test the gid too, or ask the owner.

### qa-trees-drift

**What it is.** A gate that chooses its own files must leave out every published file
`scripts/qa-trees.tsv` keeps out of all gates: the daemon-deployed files above all (see
"Daemon-deployed files are never gated here"), vendored trees and the semgrep fixtures. Two Go
tests check this on the real tree, each failing with `qa-trees-drift` and the files the gate
would open: `TestEveryGateLeavesOutWhatTheTreesTableExcludes` (`src-go/qa/ghscopes`) for
each of the eight semgrep rule gates of that engine, and
`TestEveryBashFileTheTreesTableExcludesIsUnjudged` (`src-go/qa/bashlimits`) for
`qa-bash-limits`. They run in the Go gate (`qa-go-qa.bash`). The ghscopes test drives the
gate's own `handOver` over the real git, so removing the table filter turns it red. The defence
is a test rather than a static rule because the class is two configuration lists drifting
apart, which no analyzer over code can express; there is no single-rule harness or defence
listing for it beyond `go test -run` and this section.

**The one exception: `.semgrep`.** `qa-gh-scopes`, `qa-find-race` and `qa-arch-pin` still scan
`.semgrep/`, the other rules and their fixtures, minus each gate's own rule and fixture (its
`paths.exclude`), as they did before the table governed them: narrowing a gate is the owner's
decision, and whether to accept that narrowing is open (issue #217). Each spec names the
rows it still scans (`stillScans` in `src-go/qa/ghscopes/run.go`); the drift test lets a gate
open only those rows' files, and fails if it then opens none of them.
`TestOnlySemgrepIsStillScanned` fails for any row but `.semgrep`, so a daemon-deployed or
vendored row can never be declared an exception. `qa-argv-leak` was added after the table and
leaves `.semgrep/` out with the rest.

**File exceptions: this project's own files in `.claude/ccy`.** The row keeps out the CCY
runtime state and the daemon-deployed supervisor, but some files in it are this project's own,
and the gates still read those while the rest of `.claude/ccy` stays out of every gate:

- **Its config, for every gate of the ghscopes engine** (issue #412): `.claude/ccy/.gitignore`,
  `ccy.env`, `ccy.env.local.dist` and `mounts`. Each of the eight gates reads every file kind,
  so each reads these. They are one shared list, `ccyProjectFiles` in
  `src-go/qa/ghscopes/run.go`, which every spec names.
- **Its image Dockerfile, for `qa-arch-pin` only** (issue #408). Plan 00243 fixed
  arch-pinned-artefact findings in `.claude/ccy/Dockerfile`, so ArchPin names it beside the
  shared list.

A spec names such files one by one (`stillScansFiles`). A file the table does not keep out, or
that git does not publish, is exit 2. The drift test fails if a gate does not open each one.
`TestTheStillScannedFilesAreTheCCYProjectFiles` fails for any other file or gate.
`TestEveryPublishedCCYFileIsStillScannedOrTheSupervisor` fails for a new published file in
`.claude/ccy` that is neither named nor the supervisor, so adding one forces a decision about
whether the gates read it. Each gate's real-engine test (`TestTheRealEngineReadsTheCCYProjectFiles`
in its command package) finds its rule's hit in every named file and none in the supervisor.
The gate's `Reader` shares the same scope, so `qa-changed` never drops a gate it planned for a
change to one of these files. Which gates it plans is `scripts/qa-routing.tsv`: `check arch-pin`
for the Dockerfile, and every semgrep rule gate for a change to one of the config files
(`TestTheSemgrepGatesRunForTheCCYConfigTheyStillRead`).

**Why it exists.** A second list of trees that are not ours drifts from the first. The semgrep
rules of the ghscopes engine carried their own `paths.exclude`, and bash-limits its own
exemptions; after the owner's ruling only the table was changed, so arch-pin, gh-scopes and
find-race still opened the daemon's hook scripts, `.claude/ccy`, `init.sh`, `provision.sh` and
`mkplan.bash`, and bash-limits judged a daemon skill's script (issue #217). An upgrade shipping
a matching line would then block this repository, which the ruling forbids. Found and defended
under Defence Before Fix.

**How to fix a finding.** Make the gate read the table: the ghscopes engine drops every file
the table excludes before semgrep sees it (`src-go/qa/internal/qatrees`, which judges a file by
its language's list as the discovery gates do), so a rule's `paths.exclude` names only what is
particular to that rule. For bash-limits, whose single daemon-owned files must also be proven
shipped by an upgrade (`DaemonOwnedFiles`), add the tree to `Exemptions` as `Unjudged`, or the
file to `DaemonOwnedFiles` in its upgrade commit. A daemon skill is exempt by its own name, so a
project skill's script is still measured. **Never** delete a row from the table, or
narrow the test, to clear a finding; that is the owner's decision.

### walk-opens-non-regular-file

**What it is.** Python that opens an entry a directory walk found without first checking that
the entry is a regular file. The rule (`.semgrep/walk-open.yml`, taint mode) follows what
`os.walk`, `os.fwalk`, `os.scandir`, `os.listdir`, `glob.glob`/`iglob` and
`Path.rglob`/`glob`/`iterdir`/`walk` return, through any value built from it and into a set or
list it is added to (`update`, `add`, `append`, `extend`), to `open`, `io.open`, `os.open`,
`.open()`, `.read_text()`, `.read_bytes()`, `.imread()`, or a bare-named function whose name
says it opens (`_read`, `read_text`, `load_json`, `open_spool`), or `zipfile.ZipFile`.
`os.path.isfile(x)`, `x.is_file()` and `stat.S_ISREG(os.stat(x).st_mode)` (or `lstat`,
`x.stat()`) clear `x` only where they guard the open: in the branch the check holds (also with
`and`), in a comprehension's filter, after the check by short circuit (`isfile(x) and read(x)`),
after an `if` whose failed check leaves the block (`continue`, `break`, `return`, `raise`; also
with `or`), or after an `assert` of it. A check that only warns and falls through to the open, a
bare check statement or a check joined by `or` to the branch guards nothing. A function named
for regular files (`_read_regular`, `read_regular_text`) is the check itself, not a sink, so
its callers are not flagged; the companion rule `regular-read-helper-unchecked` holds such a
function to its name: its body opens with `os.open(..., O_NONBLOCK)` (a FIFO cannot hang the
open) and then refuses what `stat.S_ISREG(os.fstat(...).st_mode)` says is not a regular file. A
blocking open checked afterwards is too late, and a non-blocking open never checked reads a
socket or device as a file; both are findings. Run by `qa-walk-open.bash` over every tracked Python file, and by
`qa-changed` over each changed one. A daemon-owned file
that trips it is fixed upstream in hooks-daemon, never skipped.

**Why it exists.** A walk lists named pipes, sockets and devices as well as files, and opening
a named pipe for reading blocks until something writes to it. `play_text()` in
`helpers/play_ledger/group_vars.py` read every name `os.walk()` listed under a play's input
directories, reached the named pipes old plan runs left under `untracked/`, and
`changed_plays` (so `run.bash --changed`) never returned (issue #191). Found and defended under
Defence Before Fix.

**What it does not see.** Semgrep's open-source taint is intraprocedural: a walk in one
function whose entries are opened in another (a helper not named for opening, a function that
returns walked names to a caller that opens them), Python embedded in a shell string, and Go
(no analyzer yet). The sweep that defended the rule found those by reading and fixed them by
hand. A suffix filter (`name.endswith(".yml")`), `exists()` or `not is_symlink()` is not a
check: a named pipe can be called anything, and it exists.

**How to fix a finding.** Check `os.path.isfile(path)` or `path.is_file()` on the variable that
is then opened, before opening it, and decide what a non-regular entry means there. **Skip** it
where the walk lists whatever happens to be in the directory and a stray entry is not this code's
business (a scratch tree, `/proc`, a cache). **Refuse** it, naming the path, where every entry
should have been a file and its absence from the result would mislead: a play that silently
stops being a candidate, a response that makes an answered run look unanswered, a stamp
(`candidate_plays`, `helpers/vmtest/verify_response.py`, `helpers/agent_bus/declare.py`). Under `/proc` or `/sys` too: the
check costs nothing there and the rule cannot tell those trees from any other. Never satisfy
the rule by renaming a helper or moving the open out of sight.

### proc-read-ends-with-process

**What it is.** Python that reads a file under `/proc/<pid>` without taking the process's end as
an answer. The judge (`src-go/qa/sttrules/procread.py`, over Python's own syntax tree, run by
`qa-walk-open.bash` with the rule above and proven on every run against `.semgrep/proc-read.py`)
follows a path built under `/proc` with a part that is not a literal to `open`,
`io.open`, `os.open`, `.open()`, `.read_text()`, `.read_bytes()`, a link or a listing under the
process, or a bare-named function whose name says it opens. The path may be built by an f-string,
`%`, `.format()`, `+`, `/`, `.joinpath()`, `Path(...)` or `os.path.join`, or come from `.iterdir()`,
`.glob()`, `glob.glob` or `os.scandir`. A root the file itself shows, as text or as a `Path`, is
followed by its value under any name. A root that comes in as a parameter or an attribute has no
value there to follow, so it is known by its name: `proc`, or `proc` with `root`, `dir`, `path` or
`fs`, in either case, with or without an underscore between or before.

The read is clear in the body of a `try` whose handlers take both `FileNotFoundError` and
`ProcessLookupError`, together or one after the other, or `OSError` under any of its names, or
`Exception`; and under `contextlib.suppress` of the same. Further handlers beside them change
nothing. A handler that ends by raising the same error again gives no answer and does not count,
unless an `if` in it answers on one side and raises on the other. Another error raised in its place
counts as an answer. Outside are `/proc/self` and the reader's own number, because the reader itself
is that process, though not its threads; and files such as `/proc/stat`, because they belong to no
process.

A look at what the path names reads nothing, so it has to take `FileNotFoundError` alone: `os.stat`,
`os.lstat`, `.stat()`, `.lstat()`, `.owner()`, `samefile`, and `getmtime` with its three siblings in
`os.path`. `exists()`, `is_file()` and their like answer "no" for a missing path, so they pass.

**Why it exists.** A process can end at any moment. Before the open, its directory is gone
(`FileNotFoundError`); between the open and the read, the file has no process behind it
(`ProcessLookupError`). Issue #797, found and defended under Defence Before Fix.

**What it does not see.**

- A root that comes in under a name other than those.
- A path built in one function and opened in another whose name does not say so, or handed back by a
  function. A value is followed inside one function, and a parameter of a private function (a name
  that starts with an underscore) through the calls of it in the same file.
- Another error raised in the handler where the program should have gone on without the process.
- A thread of the reader, unless an f-string names it (`f"/proc/self/task/{tid}/stat"`).
- That a handler is too wide. The fixture has no case for a bare `except` or for a `suppress` of
  `Exception`: ruff refuses the first (E722, which CI runs), and only the hook that sees a file being
  written refuses the second, so a file that was not written through it can hold one.
- A walk by `glob.glob` whose pattern is held in a name.
- A look by `Path.group()`, whose name is also that of a text match's method.
- A raise inside `with suppress(...)` in a handler, which the `with` swallows.
- The condition of an `if` that raises on one side.
- A path taken from `os.walk`, put together by a `"/".join` of anything but a list written out, or
  opened relative to a directory held open (`dir_fd=`).
- A reader handed over as a value (`to_thread(Path.read_text, path)`), and a file read by another
  program or by `shutil`.
- Python held in a string, in a shell script or in a Python one (`helpers/agent_bus_lxc/derive.py`
  has such a reader, held by its own test).
- JavaScript. Go has its own rule,
  [project_process_end](GoProjectRules.md#project_process_end).

**What it reports though it is sound.**

- A read of anything, under `/proc` or not, whose path is a value too long to follow (more than forty steps),
  until it is read with both errors taken. A name that holds a process's path in one place and another path
  elsewhere is reported at every read of it.
- A name that stands for a kernel file and is handed in as a value (`f"/proc/{name}"`), unless the
  function is private and every call of it in the file gives a name whose first part is not a
  number or a glob that matches numbers.

**What the judge reads that the semgrep rule it replaced could not.** The reader's own number held in
an attribute (`self.pid = os.getpid()`); a tuple of errors held in a constant (`except GONE:`); a
handler that raises the error again into an outer `try` that answers; an inner `try` that answers
inside an outer one that raises again for another file; a handle opened before the read it is read
in; a read in a generator, a `lambda` or a function made inside a `try`, which runs after the `try`
ended; a path joined by `"/".join` of a list written out, and a thread of the reader joined to the root part by
part. A raise inside a `with` or a `try` of a handler is followed, as one under an `if` is. A private function's
parameter is known only when every use of the function in the file is a call, and a value too long to follow
(more than forty steps) is reported, never passed over. A name that holds several values is judged by any of
them that is a process's path, and a `while True` with no `break` does not end a handler.

**How to fix a finding.** Read the file once, inside `try`, and let `except (FileNotFoundError, ProcessLookupError)` give the answer "gone". Drop an `exists()` that stood in for it. Where any
failure to read means the same, `except OSError` covers both.

**The same in shell.** `qa-proc-read-shell.bash` judges every shell script, shell template and script
inside a play on its syntax tree: a command that reads `/proc/<pid>/…`, as an argument, by a redirect
or by `$(<file)`, where nothing takes the command's status. Its status is taken in the condition of an
`if`, `while` or `until`, on the left of `&&` or `||`, under `!`, or by an assignment of that one
substitution whose own status is taken. A test such as `[[ -d /proc/$pid ]]` is itself an answer, and
`/proc/self` and `/proc/$$` are the reader. It is proven against `tests/fixtures/proc-read-shell` on
every run. To fix a finding, take the status and give the answer "gone":
`if ! state="$(cat "/proc/$pid/stat")"; then …`.

- It does not see a path that another function makes, a caller that drops the status a function's last
  command gave, or a program named by a variable.
- It reports, though it is sound, a read through a variable that holds a process's path only elsewhere
  in the script. Give the two values two names.
- Known places: five reads in the scripts of two finished plans, named in the record.

### stdin-read-unbounded

**What it is.** Python that reads stdin directly: `sys.stdin` or `sys.stdin.buffer` read with
`read`, `readline` or `readlines`, iterated (a `for` loop, a list or generator comprehension),
or given to `json.load`, and the same reads of a stream a CLI was handed as `stdin` (a
parameter or an attribute named so: `stdin.read()`, `args.stdin.read()`, `for line in self.stdin`). Every such read goes through `helpers/stdin_text` instead (`read`, `read_line`,
`read_text`). Run by `qa-stdin-wait.bash` over every tracked Python file, and by `qa-changed`
over each changed one. The rule leaves out, in its own `paths.exclude` with the reason beside
it, the reader itself (`helpers/stdin_text/`, the one place a raw read is made) and the scripts
of finished plans (`CLAUDE/Plan/Completed/`, `CLAUDE/Plan/Archive/`), which nothing runs any
more.

**Why it exists.** A read of stdin returns at end of input. When stdin is an open pipe that
nothing writes to and nothing closes, which is what an agent's shell gives a command run with no
input, the read never returns and the command says nothing. `pingbus thread Q<n> --close`, run
that way, waited silently for over two minutes (issue #260). `helpers/stdin_text` says on
stderr, after about a second with nothing readable, that it is waiting and how to end the
input, and takes an optional bound after which it gives up (`give_up_s`) and a refusal of a
terminal (`refuse_terminal`); pingbus's text verbs use both (a terminal at once, no input after
60 s). Found and defended under Defence Before Fix.

**What it does not see.** A stream read under another name (`source = sys.stdin`, then
`source.read()`), Python held in a string and run elsewhere (a program written out by a play or
handed to `python3 -c`), and Go (its stdin reads are a Go project rule's business). The sweep
that defended the rule found the two programs held in strings by reading
(`helpers/agent_bus_lxc/members.py`'s `WRITE_ENV_PY` and the fake `claude` of Plan 00161's
`test_u01_probe.py`); both are fed a stream that ends.

**How to fix a finding.** Read through the reader: `stdin_text.read(sys.stdin.buffer, prog="tool")` for the whole input as bytes (decode it yourself), `stdin_text.read_text(...)` for
text, `stdin_text.read_line(...)` for one line; pass `limit` where the input is capped. A
command an agent or a person may run with no input gives it `give_up_s`, and one that must never
read a terminal gives it `refuse_terminal=True`. A command that does not need stdin at all (a
verb whose text is optional) reads none unless asked, as `pingbus thread --close` reads a note
only with `--note -`. A plan script outside the checkout's `helpers` package puts the checkout
on `sys.path` and imports `helpers.stdin_text.stdin_text`. Never satisfy the rule by renaming
the stream.

### model-present-without-weights

**What it is.** A function that names a Hugging Face cache `snapshots` path (the word
right after a quote or a slash) and never names `model.bin`. Run by
`qa-speech-to-text-rules.bash` over every tracked JavaScript and Python file.

**Why it exists.** A snapshot directory appears as soon as a download starts. The small
config files land first and the weights last, so an interrupted download leaves a
snapshot with no `model.bin`, which faster-whisper cannot load. Settings counted such a
snapshot as installed and offered the `auto` model. The warm server then failed to load
it and the panel reported a timeout. `wsi-model-manager` used the same test, so it
called the broken download "already installed" and refused to fetch it again. Found and
defended under Defence Before Fix (Plan 00156).

**How to fix a finding.** Judge a model present only when a snapshot holds `model.bin`,
the file `WhisperModel` loads:

```python
any((rev / "model.bin").is_file() for rev in snapshots.iterdir())
```

In GJS, check `snapshot.get_child('model.bin').query_exists(null)` for each snapshot.
Never satisfy the rule by mentioning `model.bin` in a comment while the check still
looks at the directory.

### dropdown-label-carries-explanation

**What it is.** A dropdown option label that explains itself instead of naming the
option. It is reported when it holds an em dash, a parenthesis, a comma, a semicolon or
a tilde, or runs to 25 characters or more. The rule reads every place the panel builds
labels: an `_addComboRow` call, the `WHISPER_MODELS` catalogue, and a `labels` array
built or pushed to at runtime. Run by `qa-speech-to-text-rules.bash`.

**Why it exists.** An `Adw.ComboRow` shows the selected option beside the row's title,
in whatever width is left, and ellipsizes the rest. Options such as
`Standard — load then start (~3-6s)` were cut off, so neither the chosen value nor the
choices could be read. The 25-character limit sits above the longest short name in the
panel (19) and below the shortest label that was truncated (34). Found and defended
under Defence Before Fix (Plan 00156).

**How to fix a finding.** Give the option a short name (`Standard`, `Sonnet`,
`Ctrl+Shift+V`). Move what it meant into the row's subtitle, or into the group's
description when several rows share it. A state such as "not installed" belongs in the
subtitle, not glued onto the option. Never escape the rule by spelling the explanation
with other punctuation: the rule's characters are a proxy for explanation, not the
thing banned.

### test-wall-clock-ceiling-under-a-second

**What it is.** An assertion, in any Python file, that bounds an elapsed time from above
by less than a second: `assertLess`, `assertLessEqual` or `assert ... <` / `<=` on a
difference (`now - started`, or a variable assigned one), against a number literal below
one second. Run by `qa-speech-to-text-rules.bash` over every tracked Python file.

**Why it exists.** `qa-all` runs while other agents build and test on the same host, and
a ceiling under a second is used up by scheduling alone. The speech-to-text tests failed
there and passed when run on their own: one checked that the microphone closed within
0.4 s of a second TERM, and another that a failed copy returned within 0.5 s. The class is
a test whose pass depends on a wall-clock margin too tight for a loaded host. The rule
catches the shape that can be judged from one line. Found and defended under Defence
Before Fix (the 261022 speech-to-text flaky-tests report).

**How to fix a finding.** Wait on the event when the test can see it: a stub's ready
file, a reply, `wait_until`. Where the time itself is the claim, give the bound about ten
times what it measures, and at least a second. When that would cross a second limit the
same test asserts, lengthen what is being timed against (for example, a stub model that
loads until the microphone has closed). Never drop the bound: a test that cannot fail on
slowness proves nothing about slowness.

### test-deadline-under-ten-steps

**What it is.** In a test function (one whose name starts with `test`), a `time.sleep`
inside a loop whose step is more than a tenth of a deadline-like keyword argument
(`heartbeat`, `timeout`, `deadline`, `grace`, `limit`, `attempt`, `confirm`, `budget`,
`wait`, `silence`, `max`) given earlier in the same function. Run by
`qa-speech-to-text-rules.bash`.

**Why it exists.** `SafetyStopTest.test_keepalives_keep_it_recording` sent a keepalive
every 0.1 s against a 0.3 s heartbeat. On a loaded host one late wake-up was enough, the
heartbeat ended the session mid-test, and the full gate failed. The same class as
[test-wall-clock-ceiling-under-a-second](#test-wall-clock-ceiling-under-a-second).

**How to fix a finding.** Give the deadline at least ten steps (heartbeat 1.0 s against
0.1 s keepalives), and keep the run longer than the deadline, so the test still shows
that only the repeated action keeps it alive.

**What neither rule sees.** A margin split across places: a stub script's `sleep 0.3`
inside a string against a constant patched in `setUp`, a timer that sends a signal before
the code under test reaches the state the test means, or a production constant such as
bash's whole-second `SECONDS`. Those were found by reading and are fixed in the tests. Look
for them when a test passes alone and fails in the full gate.

### stream-stand-in-not-a-text-stream

**What it is.** A class with a `write(self, text)` method and no `io` or `Protocol` base,
defined in a Python file that hands an instance of it over as a text stream: as a
stream-named keyword argument (`stdout`, `stderr`, `out`, `err`, `output`, `stream`,
`file`, `sink`, `unchecked`, `log`, `diagnostics`, `errors`, or ending `_stream` or `_sink`,
or starting `out_` or `err_`), directly or through a variable; as `sys.stdout` or
`sys.stderr`; to `redirect_stdout` or `redirect_stderr`; or assigned over a parameter
whose annotation names `TextIO` or `IO[str]` anywhere in it (`TextIO | None`,
`Optional[TextIO]`, `typing.TextIO`, a quoted `"TextIO"`). Run by
`qa-speech-to-text-rules.bash` over every tracked Python file.

**Why it exists.** Python accepts any object where a `TextIO` is declared and no type
checker runs here, so a stand-in with only `write()` passes every test that only writes.
The consumer may call the rest of the interface. `check_freshness` began writing a stale
play's detail with `writelines`, and the login report, which handed it a `_Sink` with only
`write()`, crashed with `'_Sink' object has no attribute 'writelines'` on every stale
play (Plan 00214). The class is a hand-rolled text-stream stand-in passed where a real
text stream is expected. Found and defended under Defence Before Fix.

**How to fix a finding.** Use `io.StringIO` to collect output. For a wrapper (a lock, a
filter), derive from `io.TextIOBase`, which supplies `writelines` and `print(file=)`
support through `write`, and delegate `flush` to the wrapped stream. Where several
threads share the stream, write each line with one `write` call: `print(file=)` makes two
writes, so another thread's line can land between them. Never add the one missing method:
the next consumer calls another.

**What it does not see.** A stand-in defined in one module and handed over in another, or
passed positionally. Those are found by reading; the sweep that defended this rule found
none.

### completion-published-before-cleanup

**What it is.** Python cleanup that runs, in the same function, after the statement that
tells another thread a job has ended. The published end is an assignment to an attribute
named `state`, `_state`, `status` or `_status` (alone or in a tuple, in a `with` block or
not), or `.set()` on an Event named for an ending (`finished`, `done`, `complete`,
`ended`, `exited`). The cleanup is a path removed (`unlink`, `rmdir`, `os.remove`,
`os.unlink`, `os.rmdir`, `shutil.rmtree`), a process signalled (`terminate`, `kill`), or
an `update_*()` call. A stop request (an Event named `stop`) is not an end. Run by
`qa-speech-to-text-rules.bash` over every tracked Python file.

**Why it exists.** A reader of the state (a client polling `FILE_PROGRESS`, `busy()`,
an Event wait) acts as soon as it sees the end, while the cleanup is still pending.
`_wsi-stream-server`'s file job set `done` and only then deleted the marker that tells the
panel a job runs, so a poller told `done` could still see the marker. That made
`scripts/test-wsi-stop-grace.bash` fail one run in seven. The late `unlink` could also
delete the marker of a job a client started in the gap. The marker was moved first on its
own; the rule then found the same order left in the job's `update_activity()` (the idle
clock moved after a reader had judged it) and in the dictation's `abort` and `fail` (the
microphone signalled after the session said it had ended). Found and defended under
Defence Before Fix.

**What it does not see.** A process signalled with `os.kill` or `send_signal`, a
`self.update_*()` method, cleanup in a `finally` after a publish in the `try`, and a
cleanup made through a helper of another name. The sweep that defended the rule found
none of these by reading.

**How to fix a finding.** Do the cleanup first and publish the end last, so that "ended"
means "cleaned up". Where the cleanup must not race the threads the end stops, do both
under the lock those threads take, cleanup first. Never satisfy the rule by renaming the
state attribute or the Event while the order stays wrong.

### recorder-killed-leaving-its-files

**What it is.** JavaScript that kills a recorder, in a function (a method, a function
declaration or expression, or an arrow function) that never calls `discardLeftovers()`
(`extensions/speech-to-text@fedora-desktop/recorderLaunch.js`). A kill is a `discardSignal()`
call, a call given the signal name `'KILL'` or `'SIGKILL'`, an argv array naming `-KILL`, `-9`,
`-SIGKILL`, `KILL` or `SIGKILL`, a `send_signal(9)` or a `force_exit()`. Calls inside a
`node:test` `test(...)` are assertions, not kills. Run by `qa-speech-to-text-rules.bash` over
every tracked JavaScript file.

**Why it exists.** Escape kills a batch recorder's whole process group with SIGKILL, so
that nothing is transcribed. A killed process runs no cleanup, so `wsi` never removed
`/dev/shm/wfile-<user>.wav`. The room audio Escape was meant to throw away stayed until the
next recording or a reboot, and a next run whose recorder wrote nothing transcribed it. The
sweep found the same gap in non-server `wsi-stream`, whose live transcript
`~/.cache/speech-to-text/streaming-buffer.txt` stayed. Found and defended under Defence Before
Fix (Plan 00171 Task 5.12).

**What it does not see.** A signal name built at run time (`` `-${name}` ``, a variable), a
numeric signal other than `send_signal(9)`, a
kill whose function calls `discardLeftovers()` but never runs the removal it returns, and an
uncatchable kill in Python, bash or Go. The sweep that defended the rule read those by hand;
the panel's tests pin that the removal runs. `wsi-server-manager`'s SIGKILL of the server is not a
discard: the server keeps its journal and audio in the runtime directory on purpose, so that
the next server can hand back an undelivered dictation.

**How to fix a finding.** Kill through `discardRecorder()`. It sends the kill and returns the
removal of every file `discardLeftovers()` names for that recorder; `panelSession.js` runs it
once the recorder has exited, before anything new can start and write the same files. A recorder that
writes a new temporary file adds it to `discardLeftovers()` in the same change. The recorder
also removes a stale copy when it starts, but that is a second line of defence, not the fix.

### pw-record-stdout-not-raw

**What it is.** Python or JavaScript that runs `pw-record` or `pw-cat` with its output to
stdout (`-`, `/dev/stdout` or `/dev/fd/1`) and has neither `--raw` nor `-a`: an argv list, or
a command string whose stdout output ends the string or is followed by a pipe, a redirect or a
command separator. Run by `qa-speech-to-text-rules.bash` over every tracked Python and
JavaScript file.

**Why it exists.** What `pw-record` writes to stdout is the tool's choice unless `--raw` says
otherwise. pipewire-utils 1.6.10 began writing a Sun AU container there (`.snd`, big-endian
16-bit samples). `_wsi-stream-server` and `wsi-stream`'s pre-buffer mode read the stream as raw
little-endian int16, so every sample was byte-swapped into loud noise that still followed the
speech; Whisper wrote each dictation down as "so so so", and it was pasted as a success. Found
and defended under Defence Before Fix (Plan 00229).

**What it does not see.** A command assembled at run time (a binary or output name held in a
variable the pattern cannot follow), and bash or Go callers. Both readers also check the first
bytes of the stream and fail the dictation on a container header (`.snd`, `RIFF`, `FORM`,
`fLaC`, `OggS`), naming it, so a format change the rule cannot see still fails loudly.

**How to fix a finding.** Add `--raw`. A recording to a named file (`wsi`'s `.wav`) is left
alone: its container follows the file's extension and is read by a tool that understands it.

### proc-zombie-taken-as-exit

**What it is.** Python that compares a process state with `Z` (`==`, `!=`, membership in a
tuple, list or set, `startswith`) in a function that names a `/proc` stat file (a string ending
in `/stat`, or `stat`, or the f-string `f"/proc/{pid}/stat"`) and names no thread count (a
string starting `Threads`, which makes the reading sound). Run by
`qa-speech-to-text-rules.bash` over every tracked Python file. The Go side of the same class is
the project rule `project_zombie_exit` ([GoProjectRules.md](GoProjectRules.md#project_zombie_exit)).

**Why it exists.** `/proc/<pid>/stat` is the thread-group leader's own entry, and its state turns
`Z` as soon as the leader thread exits. A killed multi-threaded program's other threads may still
be exiting then, and the files the process holds (a flock, a socket, a pipe end) are let go only
when the last of them drops the file table. teamchat's `TestClaudeStatusLine` read the status line
once the killed link showed `Z` and found `link.lock` still held (fedora-desktop#182); with a child
holding a flock and running 8 or 32 busy threads, the lock was still held at the first `Z` reading
in 65 and 155 of 300 rounds. Found and defended under Defence Before Fix.

**What it does not see.** A stat path built entirely at run time, and a state compared through a
variable holding `"Z"`.

**How to fix a finding.** Read `/proc/<pid>/status` and require both `State:` `Z` (or `X`) and
`Threads:` `1`: a thread is counted until it is released, which is after it dropped the file
table, so the pair holds only once the whole group has ended (0 of 600 rounds of the same
experiment found the lock held then). Better still, wait for the effect the code relies on (the
lock free, the line drawn) with a bounded wait.

### test-short-token-absent-from-text

**What it is.** Python that asserts a string literal of three characters or fewer starting
with `-` (a flag such as `-y`, or `-1`) absent from something (`assertNotIn`, or `assert ... not in`) that is not a parsed argument list: neither a `.split(...)` or `shlex.split(...)`
result, a list literal, nor a variable named for one (`argv`, `args`, `tokens`, `words`, or
ending in `_argv` or `_args`). Run by `qa-speech-to-text-rules.bash` over every tracked Python
file (issue #560).

**Why it exists.** A short token is found inside longer words by chance. Plan 00279's test
asserted `-y` absent from everything its stub recorded, and the record named the stub's
scratch directory, `test-lhs-` followed by random characters. F44's full QA failed the run
whose random part began with `y`; the arguments the script got were right. Text that holds a
temporary path, a PID or a host name holds any short token some of the time. Found and
defended under Defence Before Fix.

**What it does not see.** A token held in a variable, a token longer than three characters, a
positive `assertIn` that matches too much, and a string kept in a variable named like an
argument list.

**How to fix a finding.** Look for the token where it means what the test says: split the
line that carries the arguments and assert the token absent from that list, or assert the
whole list equal. For a rendered message, assert the specific phrase that would be wrong
(`-1 day`), not a fragment of it.

### hook-path-resolved-against-cwd

**What it is.** Python in a module that imports `claude_code_hooks_daemon` in any form (the
project's handlers in `.claude/hooks/handlers/`) that resolves a path against the process's
working directory. `os.getcwd()` and `Path.cwd()` are always reported, as is `.resolve()` or
`.absolute()` at the end of a chain that starts with `Path(...)` not built from `__file__`
(`Path(p).expanduser().resolve()`, `Path(p).parent.absolute()`). `os.path.realpath`, `abspath` or `relpath` of a value, and
`Path(value).resolve()` or `.absolute()`, are reported unless the value is `__file__` or the
same block first has `if not os.path.isabs(value):` whose body joins the value to a root with
`os.path.join` or raises; a guard that does anything else excuses nothing. Run by
`qa-hook-handler-rules.bash` over every tracked Python file (the rule is in
`.semgrep/hook-handlers.yml`, its fixture `.semgrep/hook-handlers.py`).

**Why it exists.** A handler runs in the hooks daemon's process, and the daemon's working
directory is not the agent's project. `system_paths.py` judged a relative tool path with
`os.path.realpath`, so the verdict depended on where the daemon or its test ran. In the
container the working directory was `/workspace`, so the path was allowed. On the host it was
under `/home/`, so the path was blocked as a system file, and `qa-hook-handlers.bash` failed
there and nowhere else. Found and defended under Defence Before Fix.

**What it does not see.** A file-system probe (`exists`, `open`, `stat`) on a relative path,
a resolution through an alias (`from os.path import realpath`), `.resolve()` on a variable
holding a path (`p.resolve()`), a guard that joins the value to a relative root, and a guarded
value reassigned before the call. The sweep that defended the rule found none of these by reading.

A relative tool path is taken from the project root, not from the session's `cwd` in the hook
input; the two are the same directory for a session started in the checkout, and the daemon's
own `absolute_path` handler refuses a relative `Write`/`Edit` path as well.

**How to fix a finding.** Make the path absolute before resolving it. Join a relative tool
path to the project root (`system_paths._absolute`). Refuse a relative value where nothing can
anchor it, as `_resolve_project_root` refuses a relative `CLAUDE_PROJECT_DIR`. Never satisfy
the rule with an `isabs` check that leaves the relative path in place.

### hook-regex-over-raw-command

**What it is.** Python that gets the command line (`get_bash_command(...)`, or a read of
`tool_input["command"]`) and, in the same function, applies a regex method (`search`, `match`,
`fullmatch`, `findall`, `finditer`, `sub`, `subn`, `re.split`) or an `in` test to the value, or to
anything assigned from it, or hands it as an argument, positional or keyword, to a helper of the
module's own (a plain name, `self.name`, or `module.func(...)` / `pkg.mod.func(...)` of a module
the file imports; builtins such as `len`
and calls on other objects such as `GatingResult.deny(f"...")` are not helpers), or applies `find`, `count`, `index`,
`partition` or `fnmatch` to it, or reads it in two steps (`ti = h["tool_input"]; command = ti["command"]`). A value that went through `command_position_segments`, `command_position_code_segments`,
`command_position_code_segments_with_separators`, `command_position_argument_segments` or
`command_position_view` is a command-position segment and is clean. The rule is a Semgrep
taint rule in `.semgrep/hook-handlers.yml`, run by `qa-hook-handler-rules.bash` and proven
against `.semgrep/hook-handlers.py`.

**Why it exists.** A Bash command line holds text that is not run: a commit message, an echo, a
grep pattern, a heredoc body. A regex over the whole line asks "does the text contain these
words?", not "does a command run them?". `ansible_enforcement` searched the whole line for
`dnf install` and `systemctl restart`, and `hidden_git_mutation` searched it for
`bash -c "$(cat f)"`, so a commit message or a grep pattern that quoted either was denied
(issue #294). Found and defended under Defence Before Fix; the rule is red on the form of both
handlers before that fix.

**The one sanctioned raw judge.** `judge_raw_command_line` lives in its own module,
`.claude/hooks/handlers/pre_tool_use/_raw_command_judge.py`. A bare call of it is exempt, and so is
`is_plain_data_command`, the daemon's own whole-line predicate. The line is judged as written,
exactly as the original handler judged it (issue #294, frozen form: a command that only mentions a
blocked tool in text is blocked too, a known limit): the raw text first, then each command-position
segment, also with its words resolved (`d''nf`), so it only ever adds denials.

**What protects the judge.** Not a path: the judge takes its line as a parameter named `line`,
which is not a taint source, so this rule reports nothing inside the module, and the rule has no
exclusion for it. The trust is the NAME at the call site, and
[hook-sanctioned-name-impostor](#hook-sanctioned-name-impostor) keeps that name from being defined
or imported from anywhere but its home. A copy of the judge under another name is a finding at the
call that hands it the line, positionally or by keyword, wherever it is called from: a plain name,
`self.name`, `module.func(...)` where the file imports the module (a lower-case `import mod` or
`from pkg import mod`; `re`, `fnmatch`, `json`, `logging`, `os`, `sys`, `shlex`, `textwrap` and
`time` are left out), or `pkg.mod.func(...)` after `import pkg.mod`. Renaming a parameter in a helper does not hide a search, because the call
that hands the line over is the finding.

**What it does not see.** A command read some other way than `get_bash_command` or
`tool_input["command"]` (or the two-step read) is not a source, a `str.startswith` or `==` test is not a sink, a
value stored on `self` and read in another method is not followed, and a function reached through
a name the file did not import (a callback parameter, `importlib`) is not a helper to the rule.

**How to fix a finding.** Judge the command-position segments instead:
`for segment in command_position_code_segments(command): ... pattern.search(segment)`. Where the
line must be read as written, call `judge_raw_command_line`, or take the segments before handing
anything to a helper.

### hook-regex-over-command-parameter

**What it is.** Python in a function with a parameter named `command` (typed or not) that
applies a regex method (`search`, `match`, `fullmatch`, `findall`, `finditer`, `sub`, `subn`,
`re.split`) or an `in` test to it. A Semgrep rule in `.semgrep/hook-handlers.yml`, run by
`qa-hook-handler-rules.bash` and proven against `.semgrep/hook-handlers.py`. It is the
second half of [hook-regex-over-raw-command](#hook-regex-over-raw-command), which follows the
value inside one function.

**Why it exists.** `hidden_git_mutation` passed `get_bash_command()`'s text to a helper whose
parameter was `command`, and the helper searched it for `bash -c "$(cat f)"`. The taint rule
stops at the function boundary, so this rule reads the name the project gives that text.
Found and defended under Defence Before Fix; red on the form of that handler before issue
#294's fix.

**What it does not see.** A parameter named something else (`cmd`, `line`) and text reached
through an attribute. A function that scans text on purpose (a heredoc scanner) names its
parameter `text`, which this rule does not read.

**How to fix a finding.** Judge `command_position_code_segments(command)` and match each
segment. Where the whole line must be read as written, rename the parameter for what the
function does with it (`text`) and test the shape both ways.

### hook-sanctioned-name-impostor

**What it is.** Python that defines (`def`, a lambda or any assignment) a name `judge_raw_command_line`,
`is_plain_data_command` or `command_position_*`, or imports one of those names from anywhere but its
real home (`_raw_command_judge` for the judge, `claude_code_hooks_daemon.utils.command_position`
for the daemon's functions), or imports something under one of those names with `as`. The module
`_raw_command_judge.py` is excluded by path. A Semgrep rule in `.semgrep/hook-handlers.yml`, run by
`qa-hook-handler-rules.bash` and proven against `.semgrep/hook-handlers.py`.

**Why it exists.** [hook-regex-over-raw-command](#hook-regex-over-raw-command) trusts those names:
a call of one is judged or clean. A trust that works by name can be faked: a local function with
the same name, handed the line, is trusted without doing the work. The review of round 3 of
issue #294 escaped the rule that way. Found and defended under Defence Before Fix; red on a local
`command_position_*` function, a lambda, a method and an aliased import in the fixture.

**What it does not see.** A name that is not on the list; a function in the judge's own module (that
module is reviewed as the judge).

**How to fix a finding.** Import the real function, or give your own function another name.

### ccy-container-default-pids-limit

**What it is.** A bash engine `run` or `create` (`podman`, `docker`, a variable with
`ENGINE` in its name, `container_cmd` or `ccy_agent_container`) anywhere under
`files/var/local/claude-yolo/` that does not pass ccy's whole limit set as the quoted
`"${CCY_LIMIT_ARGS[@]}"` (`--cgroup-parent agents.slice`, `--pids-limit`, `--memory`,
`--memory-reservation`); a limit written out by hand does not count. The engine word must be at command position: the start of a
line, or after `;`, `&`, `|`, `(` (so `$(`), `!` or a shell keyword, past any `VAR=value`
prefixes and an `exec`. The flag is looked for in that command and its backslash continuation
lines, up to `;`, `&&`, `||` or `#`. A comment line, and an `echo`/`printf` of a command (its
engine word is not at command position), do not count. The class it defends is "a ccy
container relies on the engine's default limits", whatever the container is for: the
session, the npm update, `setup-token`, or a probe. A Semgrep rule in
`.semgrep/bash-conventions.yml`, run by `qa-patterns.bash` and proven against
`.semgrep/bash-conventions.bash`. ccy's Go commands live in ccy's own repository, whose tests
hold their runs to the same set. The Semgrep rule does not read Go: its Go counterpart is the project rule
[project_container_pids_limit](GoProjectRules.md#project_container_pids_limit), which found
`ccc`'s two runs (its entry lists what it cannot see).

**Why it exists.** Without the flag the engine decides, and the limit is a session's
fork-bomb guard, so it must be a decision. A pid in the pids cgroup is a thread. A test
fixture inside a session recursed into itself and climbed to podman's default of 2048 in
about ten seconds; the kernel refused its forks ("fork rejected by pids controller"), Claude
Code's hooks failed with EAGAIN on `posix_spawn` and claude aborted (ccy exit 134), and the
limit kept the host whole. ccy had set nothing, so that bound was the engine's accident: under
docker, whose default is no limit, the same bomb reaches the user's own task limit and the
desktop. Found and defended under Defence Before Fix.

**What it does not see.** A run whose arguments are built in an array elsewhere, an engine
named by a variable without `ENGINE` in its name, a limit given by any variable (the value is
not read), a command split over lines without backslashes, and engine runs outside the ccy
tree. A `;`, `&` or `(` inside a quoted string before an engine word (`echo "a; podman run"`)
is read as a command start, a false positive to reword. Image builds are out of scope:
`docker build` has no `--pids-limit`.

**The wider class, referred to the owner.** "A container relies on the engine's default
limit" also holds for long-running containers that are not sessions, which the sweep found
and did not change, because their hazard is a different one or none:

- no pids limit at all (the docker and LXC default): the `dnode`/`dnpm`/`dnpx`/`dyarn`
  functions' `docker run` in `files/etc/profile.d/zz_lts-fedora-desktop.bash`, the LXC Docker
  host `files/var/local/docker-in-lxc` makes, and the unifi compose services
  (`play-unifi-controller.yml`). A fork bomb there reaches the user's or host's task limit;
  the fixes would be `--pids-limit`, `lxc.cgroup2.pids.max` and `pids_limit:`, with a rule of
  their own.

**How to fix a finding.** Pass `"${CCY_LIMIT_ARGS[@]}"`, settled by
`ccy_container_limits` (`lib/container-limits.bash`; docs/ccy.md, "Container limits"). Never
satisfy the rule with a literal that restates the engine's default.

### probe-error-reads-as-no

**What it is.** A bash `if` on one line whose condition is `grep` or a command passed in as
`"$@"` (`"${@}"`), answering with two echoes (`if grep -q x f; then echo yes; else echo no; fi`),
in `scripts/` and the active plan folders. A comment line does not count. A Semgrep rule in
`.semgrep/bash-conventions.yml`, run by `qa-patterns.bash` and proven against
`.semgrep/bash-conventions.bash`.

**Why it exists.** grep answers in three ways: 0 found, 1 not found, 2 could not look (a
missing or unreadable file, a bad pattern). An `if` folds the third into the second, so a check
that expects "no" passes when the file it reads is gone, and proves nothing. Issue #677: test
suites grepped files in a tree due to be deleted, and their "no" checks would have gone on
passing once it was. Found and defended under Defence Before Fix.

**What it does not see.** The same class in other forms, which the unit after #677 extends the
rule to, each with its own fixture: `$(grep ... && echo yes || echo no)`, an `if grep` split over
lines, and `if ! grep`. A probe other than grep or `"$@"` (`pgrep`, `test`), and a two-way answer
that is not two echoes, are not matched.

**How to fix a finding.** Map the exit three ways: 0 yes, 1 no, anything else an error that the
check reports as a failure.

```bash
yes_no() {
    local rc=0
    "$@" || rc=$?
    case "$rc" in
        0) echo yes ;;
        1) echo no ;;
        *) echo "error: exit $rc from $1" ;;
    esac
}
```

### bash-loop-redirect-unchecked

**What it is.** A loop fed from a file, `done < "$file"`, in `files/`, `scripts/` (not the test
suites), `helpers/`, `fedora-install/` and `run.bash`. A file that cannot be opened runs the loop
zero times, and where errexit is off (a function called under `||`, `&&` or an `if`) the caller
reads that as an empty file. A Semgrep rule in `.semgrep/bash-conventions.yml`, run by
`qa-patterns.bash` and proven against `.semgrep/bash-conventions.bash`.

**Why it exists.** The ccy launcher read its allowed-hostnames file this way, so a file that was
there but unreadable lifted the host restriction instead of stopping the launch
(fedora-desktop#293). Found and defended under Defence Before Fix.

**How to fix a finding.** Open the file on its own descriptor and check the open:
`exec {fd}<"$f" || { echo "cannot read $f" >&2; return 1; }`, read with `read -u "$fd"`, close
with `exec {fd}<&-`. `|| fail` after `done` is no fix: the loop's status is its last body
command's. A same-line `# FAIL-FAST-OK: <reason>` marks a genuine exception.

### bash-loop-procsub-unchecked

**What it is.** A reader fed by a process substitution, `done < <(cmd)`, `mapfile -t a < <(cmd)`,
`readarray ... < <(cmd)` or `read -r x < <(cmd)`, in the same trees as
[bash-loop-redirect-unchecked](#bash-loop-redirect-unchecked). bash does not wait for `cmd`, and
neither errexit nor pipefail sees its status, so a `cmd` that fails gives no lines and the reader
takes that for "nothing there". It also flags a line-based reader whose status is then read with
`wait "$!"`: bash can reap the substitution before that `wait`, which then fails falsely under
load ("pid N is not a child of this shell", or status -1). It accepts `wait "$!"` (or
`if ! wait "$!"`) as the next command, after any `\` continuation lines and whole-line comments,
only for a NUL-separated reader: `-d ''` on the reader, or `-print0`, ` -z` or `--null` in the
producer, since a variable cannot hold a NUL. A Semgrep rule
in `.semgrep/bash-conventions.yml`, run by `qa-patterns.bash` and proven against
`.semgrep/bash-conventions.bash`.

**Why it exists.** The secret scan in `pre-commit` and `commit-msg` read the private-identifier
scanner this way, so a scan that could not open its denylist found nothing and the commit went
ahead as clean (fedora-desktop#295). The sweep fixed about 60 sites, most with `wait "$!"`. That
`wait` then lost its child in the ccy launcher, twice in its differential harness and once in
CI (fedora-desktop#321); a plain loop of it failed 3-8 times in 24,000-36,000 runs under
parallel load, capture-first 0 in 24,000. So the rule now flags it too (fedora-desktop#322),
and the second sweep moved every line-based reader to capture-first. Found and defended under
Defence Before Fix.

**How to fix a finding.** Capture the text first, since bash always waits for a command
substitution: `out=$(cmd) || { echo "cmd failed" >&2; return 1; }`. Then read it: for an array,
`! IFS=$'\n' read -r -d '' -a arr <<<"$out"` (the `!` because `read` meets no NUL and returns
1); for a loop, `done <<<"$out"`. Mind an empty `"$out"`: a here-string adds a newline, so
`mapfile -t arr <<<"$out"` gives one element, `""`, and a loop runs once on an empty line. The
`read -d ''` idiom gives an empty array (it also drops empty lines); a `mapfile` needs
`[ -z "$out" ] ||` before it, and a loop body must skip an empty line. Only NUL-separated
output, which a variable cannot hold, keeps `< <(cmd)`, with
`wait "$!" || { echo "cmd failed" >&2; return 1; }` as its next command, as long as the body
starts no background job or process substitution of its own, which would move `$!`. Where
an empty answer is the real verdict and the producer's status is not (`gh auth status` exits 1
when any one login needs renewal), keep the reader under a same-line `# FAIL-FAST-OK: <reason>`
and check the result.

**What it does not see.** A plain `wait "$!"` inside a function, which checks nothing when the
function's caller has errexit off (the rule cannot tell that from a top-level wait). A reader on
another descriptor (`done 3< <(cmd)`, `exec 3< <(cmd)`), a brace group (`} < <(cmd)`), a
command that reads its stdin (`jq . < <(cmd)`), and a `#` earlier on the reader's line. It also
flags a correct `wait` after a substitution that spans lines inside quotes (a multi-line awk
program), a false positive: capture those first instead.

**Its semgrep catch.** semgrep parses a file only when a regex rule matches in it, and this rule
matches in many scripts that no other rule did. That exposed scripts semgrep's bash grammar cannot
read (fedora-desktop#317: an underscore in a heredoc delimiter, an arithmetic command opening
with `(`, `8#`/`10#` arithmetic, a `;` inside a `${X%...}` pattern, a one-line `case`). The
patterns gate fails on them, so rewrite the construct in equivalent bash the grammar reads.

### plan-ansible-adhoc-stdout-parsed

**What it is.** A plan script that reads what `plan_ansible_adhoc` prints: a pipe into `jq`,
`python`, `awk`, `grep`, `read` or `mapfile`, or a command substitution of it. The helper runs
`ansible -v`, and `-v` prints "Using <file> as config file" on stdout before anything the
callback prints, so the reader meets that line first. A regex rule in
`.semgrep/bash-conventions.yml` over `CLAUDE/Plan/`, proven against
`.semgrep/bash-conventions.bash`.

**Why it exists.** A plan acceptance script read the LXC members out of the inventory with
the json callback through `jq`, which failed on every run with "Invalid numeric literal at line
1, column 6", followed by ansible's BrokenPipe once `jq` stopped reading.

**How to fix a finding.** For output that is read, run `ansible` without `-v` (from the
repository root, stdin closed), so the callback owns stdout; or let the module write a file
and read the file, as the plans that use the `copy` module do.

### ccy-unattended-refusal-status

**What it is.** Under `files/var/local/claude-yolo/` and `files/var/local/claude-code/`, a launch
that stops on its unattended path any way but `ccy_unattended_stop` (`lib/unattended-stop.bash`):
an `exit`, or a `return` with a non-zero literal, at command position

- inside an `if` (or `elif`) guarded by `ccy_launch_unattended` or `ccy_nobody_to_ask`, or by a
  `[ -n "$CCY_RESTART_RELAUNCH_SESSION" ]` test (backslash continuations followed), up to its
  `else`, `elif` or `fi`, past one level of nested `if ... fi`;
- after a `ccy_prompt_refuse` or `ccy_restart_refuse` call at command position, up to the next
  `fi`, `else`, `elif`, `esac`, `;;` or closing brace;
- on the same line after `ccy_launch_unattended &&`; and, for the short-circuit forms
  `ccy_launch_unattended || ...` and `if ! ccy_launch_unattended`, anywhere later in the same
  function, because the rule cannot see where their unattended path ends.

The one exit allowed is `exit "$CCY_EXIT_UNATTENDED_STOP"`, inside `ccy_unattended_stop` itself. A
Semgrep rule in `.semgrep/bash-conventions.yml`, run by `qa-patterns.bash` and proven against
`.semgrep/bash-conventions.bash`.

**Why it exists.** A session's tmux pane runs its launcher through the registry's trampoline
(`registry.Trampoline`, `ccy_registry_trampoline`), which deletes the session's record when the
launcher returns: a returned launcher is an ended session. A boot restore and a restart's
relaunch run with nobody at the keyboard, and the launch stopped there with exit 1 where only a
person could go on: a token with no usage left, a launch question, a key that needs a
passphrase, a spent restart budget. The trampoline read each as an ended session and deleted the
record, so `verify-restore` said `DEAD launcher-exited` and nothing was left for the next restore
to start (fedora-desktop#283). `ccy_unattended_stop <reason> <sentence>` writes the reason word
and sentence to the file the trampoline names (`CCY_UNATTENDED_STOP_FILE`, beside the registry in
`stopped/<session>`, cleared on the next start) and exits `CCY_EXIT_UNATTENDED_STOP` (88), for
which the trampoline keeps the record; `verify-restore` reports `NOT-STARTED <reason>`. Found and
defended under Defence Before Fix.

**What it does not see.** An unattended test spelled any other way (`CCY_UNATTENDED_LAUNCH` read
directly); an `if` nested two deep before the exit; a function that returns non-zero to a caller
which then exits; a stop for want of a person that names no guard and no refusal call (the
GitHub probe's unattended timeout is one: it is decided inside a command substitution from a
local variable, so it returns `CCY_EXIT_UNATTENDED_STOP` and its caller in
`build_ssh_mounts_and_validate` ends the launch with `ccy_unattended_stop github-probe-unanswered`, held by `test-ccy-ssh-handling.bash`, not by this rule); and `exit`
spelled inside a string after `;`, `&` or `|`, which it reads as a command (a false positive to
reword). A launch fault (a failed image update, an unreadable file) keeps `exit 1`, and the
trampoline deletes the record as for any ended session.

**How to fix a finding.** End the path with `ccy_unattended_stop <reason> <sentence>`, after any
message the site already prints; the reason is one lower-case word with hyphens (the
`ccy_known_prompts` name for a launch question), the sentence says what a person must do. For a
restart, pass the session id as a third argument and it names the manual `ccy --resume`.

### ccy-host-applies-checkout-config

**What it is.** In `.semgrep/bash-conventions.yml` (the `qa-patterns` gate), under
`files/var/local/claude-yolo/` and `files/var/local/claude-code/`: a non-comment line naming
`.claude/ccy/mounts`, and a compose `up`, `run` or `create` (the command `"$@"`,
`podman-compose`, `docker-compose`, `docker compose`, `podman compose`, or a variable whose name
holds `compose`, at a command position, with any options such as `-f FILE` before the verb) in a
function with no `checkout-pin` line above it. The Go halves are `project_checkout_config_pin`
([GoProjectRules.md](GoProjectRules.md#project_checkout_config_pin)), whose compose names include
podman-compose's `container-compose` files and overrides, and `project_checkout_path_seam`
([GoProjectRules.md](GoProjectRules.md#project_checkout_path_seam)), any host open of a
`.claude/ccy` path by name. Plan 00266 review finding 10 found `podman compose` and options
before the verb missed; the broadened rule was red on its fixture only, nothing in the tree.

**Why.** Class "host launcher applies container-writable checkout config" (Plan 00266 Task A.1). A
ccy session writes its checkout, and the launcher bound what `.claude/ccy/mounts` named and ran
`up -d` on the checkout's compose file as the host user, unasked, so a container could widen its
own next launch, unattended at a restore. Red on the tree before the fix: `lib/common.bash:425`
(the mounts reader) and `lib/network-management.bash:941` (`ccy_compose_up`), nothing else. The
saved launch choices joined the class later: a non-comment line naming `.last-launch.conf`,
except a message line (`echo`, `printf`, `print_*`) and cc's own file in the host's `~/.claude`.
Red on the tree before that fix: `claude-yolo:542`, `:3370`, `:3386` and
`lib/network-management.bash:124`, nothing else; the launcher now reads and writes the file only
through the Go front (`--read-launch-config`, `--write-launch-config`, `--launch-network`).

**How to fix.** Take the mounts from `ccy-teams internal project-mounts`, and ask
`ccy-teams internal checkout-pin compose <unattended>` before a compose up: both refuse content no
person approved with `ccy-teams approve`.

**Not caught.** A compose command outside a function, one run through a variable named
otherwise, and the mounts path built from pieces.

### ccy-compose-files-unpinned

**What it is.** In `.semgrep/bash-conventions.yml` (the `qa-patterns` gate), under
`files/var/local/claude-yolo/` and `files/var/local/claude-code/`: the compose command (as
[ccy-host-applies-checkout-config](#ccy-host-applies-checkout-config) names it) at a command
position with `up`, `run` or `create`, on a line that is not a comment or a message and does not
run `ccy-teams internal checkout-pin compose-files`, read the words it writes into `pinned`
(`mapfile -d '' -t pinned <"$private/args"`) and give `"${pinned[@]}"`, in that order; and such a
command given `-f`, `--file`, `--project-directory` or `--env-file` on any line, which would hand
the engine a file of the checkout beside the copy (review 3, item 3).

**Why.** Class "host launcher runs compose on files it did not check at that try" (Plan 00266
security review 2, S1 and S2). `ccy_compose_up` checked the compose files once, then let the
engine find its files: it read them again by path, over up to three tries ten seconds apart with
no check between, and a `.env` setting `COMPOSE_FILE` in a spelling the check missed (a quoted
key, `COMPOSE_FILE:`, a line after a bare `\r`) made it read files no approval covered. Red on
the tree before the fix: `lib/network-management.bash:915`, nothing else.

**How to fix.** Before each try run `ccy-teams internal checkout-pin compose-files <command> <private-dir>` (V4 in `internal/checkoutpin/composeargs.go` of ccy's repository), which checks the files
again, writes a private copy of the files as checked (their checkout paths made absolute,
`composecopy.go`) and writes `-f` for the copy of each file the engine would read and
`--env-file` for a private copy of the `.env`, then `mapfile -d '' -t pinned <"$private/args"`
and `"$@" "${pinned[@]}" up -d`. Red on the tree before review 3: nothing (the launcher's one
compose up already had the whole chain); the fixture holds the new forms.

**Not caught.** The words given through another name, or on another line, and the chain split
over several lines.

### ccy-host-git-unhardened

**What it is.** In `.semgrep/bash-conventions.yml` (the `qa-patterns` gate), under
`files/var/local/claude-yolo/` and `files/var/local/claude-code/` (not `entrypoint.sh`, which runs
inside the container): `git` at a command position, other than `rev-parse`, `config`, `remote` or
`--version`, on a line that does not carry both `-c core.fsmonitor=false` and
`-c core.hooksPath=/dev/null`, and all three repository pins (`--git-dir` and `--work-tree`, or
`GIT_DIR=` and `GIT_WORK_TREE=`, and `GIT_COMMON_DIR=`), any `NAME=value` prefixes before `git`
included. The Go half is `project_git_unhardened`
([GoProjectRules.md](GoProjectRules.md#project_git_unhardened)).

**Why.** Class "host git runs a mounted checkout's own config" (Plan 00266 Phase A, "Git in a
mounted checkout"). A ccy session can write its checkout's `.git/config` and `.git/hooks`, and
`git ls-files` and `git check-ignore` start the `core.fsmonitor` that config names, so the
launcher's tracked-files and Dockerfile checks ran a program the container chose, on the host, at
every launch. Red on the tree before the fix: `lib/common.bash:459`, `:675`, `:681` and
`image-source-digest:24`, `:28`, `:33`, `:38` (which `play-teamchat.yml` runs on the host at the
checkout's HEAD), nothing else.

**Review 3 (B1): the checkout also chooses where git works.** Its `core.worktree` (relative to
`.git`, so `../../.ssh` reaches the home folder), `core.bare`, or a `.git` gitfile or link sent
`status`, `ls-files` and `check-ignore` to another directory; `--git-dir` and `--work-tree`
outrank all of them. Red on the tree before the fix: the same seven lines, which carried the two
settings and no pin. The launcher's lines pin `"$PWD/.git/."` (the trailing `/.` makes a gitfile
no repository; `check_git_repo` already requires a `.git` directory), `image-source-digest` pins
`"$repo/.git"` (it only reads objects, and the host's checkout may be a linked worktree) and
refuses a relative `REPO`.

**Review 4 (B1′): the `.git` directory redirects from inside.** A `commondir` file in it
(absolute or relative) sends refs, objects and `info/exclude` to another repository past both
pins; `GIT_COMMON_DIR=` outranks it. The rule saw no git after a `NAME=value` prefix (so
`GIT_DIR=... git ...` was never judged); it now does, and judges the pins on the whole line. Red
on the tree: the same seven lines, now carrying `GIT_COMMON_DIR="<dir>/.git/."`.

**How to fix.** `GIT_COMMON_DIR="$dir/.git/." git --git-dir="$dir/.git/." --work-tree="$dir" -c core.fsmonitor=false -c core.hooksPath=/dev/null <verb> ...`.

**Not caught.** git run through a variable or a wrapper function, the settings or pins given on
another line (an `export`), a pinned `.git` that is itself a link, and a link, FIFO or alternates
inside `.git` (gitx's walk refuses those for the Go side; the launcher's bash git only reads).

### tmux-command-word-unescaped

**What it is.** In `.semgrep/bash-conventions.yml` (the `qa-patterns` gate), under `files/` and
`scripts/`: `tmux` at a command position (a line's start, after `;` `&` `|` `!` `(`, a keyword,
or `env` and its `-u` options) whose words, on that line or the lines it continues onto,
include a double-quoted word ending in an expansion other than `${name/%;/\\;}`. The value of
`-L` or `-S` is tmux's own option and is not judged. The Go half is `project_tmux_command_word`
([GoProjectRules.md](GoProjectRules.md#project_tmux_command_word)).

**Why.** Class "words handed to tmux's command parser unescaped" (Plan 00266 security review,
finding 2). tmux reads a word ending in `;` as the end of a command, so a replayed launcher word
`x;` ended `new-session` and the words after it ran as tmux commands, `run-shell` among them.
Red on the tree before the fix: `lib/tmux-session.bash:45` (`ccy_tmux`), `:440` (the attach),
`:476` (`ccy_tmux_start_detached`), `:491` (`ccy_tmux_current_session`) and
`scripts/test-bash-history-search.bash:341` and `:347`, nothing else.
`scripts/test-ccy-tmux-targets.bash` starts a session with such words on a real tmux and checks
that none ran.

**How to fix.** `"${name/%;/\\;}"` for a word and `"${@/%;/\\;}"` for a list: the final `;`
gains the one backslash tmux turns back into a `;`. Or run tmux through `ccy_tmux`, which
escapes every word.

**Not caught.** tmux run through a variable, an unquoted expansion, and a word escaped into a
variable before the call (the rule cannot see that it was).

### ccy-host-checkout-path-by-name

**What it is.** In `.semgrep/bash-conventions.yml` (the `qa-patterns` gate), under `files/` and
`scripts/` but not test suites or `entrypoint.sh` (which runs in the container): `.claude/ccy` or
`$PWD/` at the start of a word, quoted or not, on a line that is not a comment. Not judged: a
message (`echo`, `printf`, `print_*` up to a redirection, pipe or the end of the logical line; a
string appended with `+=`), a heredoc of up to 300 lines (a longer one is judged as code), an existence test (`[ -f X ]`), a comparison (`== X`), a
`git ls-files` or `check-ignore` pathspec, a line asking the front (`--checkout-file`,
`--checkout-files`, `--env-local-copy`, `checkout-pin`), and the container's own
`/workspace/.claude/ccy`. A second shape is judged on its own: a line whose whole output is one
quoted path ending in `/.claude/ccy[/...]` (`echo "${dir}/.claude/ccy"`), which hands the path
to a caller that then acts on it by name through a variable; a message naming such a path is
not. The rule is `languages: [generic]`, so a file semgrep's bash grammar
cannot parse is still read. The Go half is `project_checkout_path_seam`
([GoProjectRules.md](GoProjectRules.md)).

**Why.** Class "host code names a checkout file by path, so a planted link redirects it" (Plan
00266 security review, finding 10). A container can put a link at any name in its checkout, at
any time, so a host `rm -rf`, append, copy, editor, chmod sweep or read by path can act on a host
file the container chose. Red at `ea9e78073` on exactly: `claude-yolo:484, 506, 509, 516` (the
sessions migration), `:1129, 1130` (`--prevent`), `:1170, 1176` (`--custom`/`--custom-docker`
handing `.claude/ccy` to `dockerfile-custom.bash`, which copied and edited the Dockerfile there),
`:2258` (the `.claude` chmod sweep), `:3652, 3760` (the restart request),
`lib/common.bash:603` (`allowed-hostnames`), `lib/restart-request.bash:34`,
`lib/session-lifecycle.bash:205` (the supervisor read) and
`scripts/git-hooks/lib/ccy-image-source-paths.bash:58` (an awk prefix, no file; rewritten).

**How to fix.** Ask the front: `"$SCRIPT_DIR/claude-yolo" --checkout-file "$PWD" VERB REL`
(F26 in `internal/ccylaunch/checkoutop.go`: `read`, `copy-out`, `put`, `edit`, `ensure-line`,
`remove`, `remove-dir`, `remove-tree`, `count-dirs`, `private-modes`), which acts through an
`os.Root` of the checkout (`internal/checkoutpin` C1-C8, both in ccy's repository): a link at the name is refused or
removed as a link, and a directory linked out of the checkout is never followed.

**Not caught.** A path inside a quoted string after a space (prose, such as a prompt handed to
claude), a path built from pieces or held in a variable assigned elsewhere, and a message
redirected into the checkout. The second shape was red on exactly `files/home/.local/bin/ccdt:75`
and `:98` (a viewer that bound the `.claude/ccy` its functions printed into a third-party
container); ccdt was removed, not fixed (Plan 00266 `subagent-reports/261201-sec-bash10.md`).

### ccy-compact-window-fixed

**What it is.** In `.semgrep/bash-conventions.yml` (the `qa-patterns` gate), under `files/` and
`scripts/` but not test suites: on a line that is not a comment, `CLAUDE_CODE_AUTO_COMPACT_WINDOW=`
followed by a digit, a quote, or `${CLAUDE_CODE_AUTO_COMPACT_WINDOW:-...}` (or `:=`, `-`, `=`).
The Go half is `project_compact_window_fixed` ([GoProjectRules.md](GoProjectRules.md)).

**Why.** Class "a launcher sets the auto-compact window over the project's own setting"
([lts-agentic-ccy issue 119](https://github.com/LongTermSupport/lts-agentic-ccy/issues/119)).
The variable beats Claude Code's `autoCompactWindow`, so a launcher that always sets it silently
overrides every project's window. Red on exactly `claude-yolo:3813` (the container's `-e`); the
Go rule was red on `cc-claude` and `ccc`.

**How to fix.** Ask the front, which decides (export, then the project's settings, then
`600000`): `ccy_window=$("$SCRIPT_DIR/claude-yolo" --compact-window "$PWD") || exit 1`, and pass
`${ccy_window:+-e "$ccy_window"}`.

**Not caught.** A value held in another variable (`CLAUDE_CODE_AUTO_COMPACT_WINDOW=$w`) or a name
built from pieces.

### bounded-launch-not-awaited

**What it is.** In `.semgrep/bash-conventions.yml` (the `qa-patterns` gate), under `files/`,
`scripts/`, `helpers/` and `CLAUDE/Plan/` but not test suites: a `timeout` command (its
backslash continuations included) that runs `flatpak`. Waiting after it does not clear it.

**Why.** Class "a stop signal sent to a wrapper that does not forward it into the sandbox" (issue
#593). `timeout` signals the flatpak client, and `flatpak run` / `flatpak-builder --run` does not
pass the signal into the sandbox; `--kill-after` kills only the client. The program inside keeps
running and never has anything to quit on, so waiting for it to quit by itself (the first fix,
`*_wait_gone`) did nothing: on a desktop the start check's Lightning was ended by the reaper on
every run. Red on exactly Plan 00276's start check.

**How to fix.** Run the client in the background, wait the time out yourself, stop the program in
the sandbox directly through its pid on the host (Plan 00276's `llb_smoke_reap ... expected`),
then wait for the client.

**Not caught.** A launcher other than `flatpak` under `timeout`, and a wrapper that bounds the
launch some other way (`systemd-run`, a script that sleeps and signals the client).

### deploy-defers-and-passes

**What it is.** In `.semgrep/bash-conventions.yml` (the `qa-patterns` gate, proven against
`.semgrep/bash-conventions.bash`), under `CLAUDE/Plan/` (not test suites, journals, subagent
reports or `Completed/`): a line that says work is left for the next run, in either of two
wordings: "installs / applies / runs / happens / finishes / completes" followed by "on / at / in /
with / until the next run, deploy or meta-deploy", or "next run with ... closed / quit / stopped".
A line carrying `[FAIL]`, `[WARN]`, `[FATAL]` or `[ABORT]`, and a comment, are not read.

**Why.** Class "a control that reports success without doing its job: a deferred step counted as
passed" (issue #543). Plan 00276's deploy built the fork, found a window open, printed "installs on
the next run with Lightning closed" and passed, so meta-deploy counted the install as done. Red on
exactly that wording; no other instance in the repository (swept 2026-12-09).

**How to fix.** A step the run could not do ends the run as a failure that names the step, in a
`[FAIL]` line on stderr and a non-zero exit (Plan 00276 now closes each Lightning instance, installs
and opens them again, and fails naming the step when it cannot).

**Not caught.** A deferral worded some other way, a deferral with no message at all (a branch that
returns success and says nothing), and a play in `playbooks/`. No regex can see the second; the
tests of the plan's legs (`test_install_deferred.py`) are what pin "not installed is a failure".

### qa-gate-bare-git

**What it is.** A script in `scripts/`, the test suites aside, that runs git with no `-C`, so git judges
whatever work tree it finds from the current directory.

**Why it is banned.** In a copy of a commit that lies inside another checkout, git finds the other
checkout. The gate then lists files that are not the copy's, or names a commit the copy does not
have, and passes or fails for the wrong reason (issue #752). `release.bash` would commit and tag there.

**How to fix a finding.** Take the root from `checked_top` (`scripts/lib/checked-top.bash`) and give
it to every git command:

```bash
root=$(checked_top qa-x) || exit 2
files=$(git -C "$root" ls-files)
```

`checked_top` prints the current directory when git says it is a work tree's top level. Otherwise it
names both directories and returns 2, cannot judge. With `GIT_DIR` or `GIT_WORK_TREE` set git calls any
directory the top, so it then asks again without them and refuses when git finds another repository.

**What it reads.** Every bash file under `scripts/` but the suites, the git hooks and the check
itself, and `run.bash`.

**What it does not see.** A `git -C` with a directory nobody checked, git run through a variable or
by its path, and git handed to another program than `xargs`. `run.bash` names its checkout as `$dir`,
whose check no pattern can see: `scripts/test-run-bash-git-ref.bash` holds its clone, fetch, pull and
checkout to the one function that checks. A line that starts by printing is skipped,
since its text may name git, unless git stands in a `$(…)` or after a `;`, `&` or `|` outside the
quotes. A line that starts with `> ` is a quotation in a text the script writes, and is skipped too.
`--git-dir`, `GIT_DIR=` and `config --file` are clean, since they name what git reads.

**Outside the rule.** The git hooks: git starts a hook at the top level of the repository it judges, and
the libraries only a hook sources run there too. Workflow steps run at the top of the runner's
checkout.

**The same class elsewhere.** The Go code has `project_qa_git_tree`
([GoProjectRules.md](GoProjectRules.md)), the bash suites and hook libraries have
[qa-suite-own-checkout-git](#qa-suite-own-checkout-git) and
[qa-suite-cd-then-git](#qa-suite-cd-then-git), the plan scripts have
[plan-root-from-git](#plan-root-from-git), and Python has
[suite-git-root-unchecked](#suite-git-root-unchecked). A repository a script keeps or makes has
[plan-kept-repo-by-directory](#plan-kept-repo-by-directory) and
[script-repo-in-caller-git](#script-repo-in-caller-git).

### qa-suite-own-checkout-git

**What it is.** A test suite, a gate, a hook script, a library in `scripts/lib/` or a plan script that
asks git about the checkout it lies in, under the names these scripts give it (`REPO_ROOT`,
`PLAN_REPO_ROOT`, `repoRoot`, `repo_root`): `git -C "$REPO_ROOT"` or `cd "$REPO_ROOT" && git`. In
Python inside such a script it is the list `["git", "-C", X, …]`, whatever `X` is called.

**Why it is banned.** The class and the reason are those of
[qa-gate-bare-git](#qa-gate-bare-git). `REPO_ROOT` comes from the script's own path, which does not say
what git finds there. In a copy inside another checkout the suite would list that checkout's files and
pass or fail on them (issue #752).

**How to fix a finding.**

```bash
source "$SCRIPT_DIR/lib/checked-top.bash"
top=$(cd "$REPO_ROOT" && checked_top test-x) || exit 2
git -C "$top" ls-files
```

In Python keep the checked root in a variable called `top`, or have the list ask `--show-toplevel`.

**What it does not see.** In a shell command, the checkout under another variable name. Git in a
scratch repository the suite made is not this class and is not flagged. One file is
left out, by its exact path: `CLAUDE/Plan/mkplan.bash`, which the hooks daemon writes and whose fix it
owns (hooks-daemon #1148). The exclusion goes when that fix lands.

### qa-suite-cd-then-git

**What it is.** A suite that changes to `$REPO_ROOT` on one line and runs a plain git on a later one,
with no other `cd` between them: the question of
[qa-suite-own-checkout-git](#qa-suite-own-checkout-git) on two lines. The finding is at the `cd`.

**How to fix a finding.** As there: take the directory from `checked_top` and give it to git with `-C`.

### plan-root-from-git

**What it is.** A plan script that takes its checkout from `git rev-parse --show-toplevel`.

**Why it is banned.** The class and the reason are those of [qa-gate-bare-git](#qa-gate-bare-git). A
plan script knows where it lies, so it needs no git to find its checkout.

**How to fix a finding.** Walk up from the script's own path to `ansible.cfg`: the block of rule R1 in
[PlanScriptStandards.md](PlanScriptStandards.md).

**What it does not see.** A root taken from git in another way than `--show-toplevel` in a
substitution. One file is left out, by its exact path: `CLAUDE/Plan/mkplan.bash`, for the reason
[qa-suite-own-checkout-git](#qa-suite-own-checkout-git) gives.

### plan-kept-repo-by-directory

**What it is.** A plan script that takes a kept repository from `plan_git_cache` and then runs
`git -C`, `cd` or `pushd` on that directory.

**Why it is banned.** The folder is kept between runs, so it can be there without being a whole
repository, and git given a directory may answer from a repository around it (issue #791).

**How to fix a finding.** Name the repository, so that git reads that one or fails:

```bash
git --git-dir="$mirror" rev-parse --git-dir >/dev/null || fail "$mirror is not a git repository"
git --git-dir="$mirror" fetch origin
```

**What it does not see.** A kept repository whose path does not come from `plan_git_cache`, one used
under another name, and one used in another file than the one that names it. It leaves a printed
message alone as [script-repo-in-caller-git](#script-repo-in-caller-git) does, with the same limits.

### script-repo-in-caller-git

**What it is.** A script in `scripts/`, suites included, or a plan script that makes a repository
(`git init`, `git clone`, `git worktree add`) with no `unset GIT_DIR GIT_WORK_TREE` on an earlier line.
The line starts at the first column, so one inside a function does not count. In a plan script
`plan_init` counts, because it drops both. A file has
one finding, at the first repository it makes.

**Why it is banned.** Those two variables decide which repository git uses, before `-C` and before the
current directory. A script that makes its own repository must act on that one only (issue #791).

**How to fix a finding.** Put this line after `set -…`. A gate that calls `checked_top` puts it after
that call, because `checked_top` reads the variables:

```bash
unset GIT_DIR GIT_WORK_TREE
```

`qa-all.bash` and `qa-changed.bash` drop both variables for every check they start
([suite-env-isolated](#suite-env-isolated)). The line in the script covers a run by hand. A plan library
that makes a repository carries the line itself.

**What it does not see.** A repository made through a wrapper with another name than `in_git` or
`git_in`, options that come from a variable or an array, a command continued on the next line, and a
fixture repository made by a Python or Go test. It takes the line that drops the variables for one even
inside a here-document or a function whose body starts at the first column. A line that is one
`echo` or `printf`, with nothing after it but `>&2`, is left alone, and a substitution in Bash 5.3's
brace form inside it is not seen. A message over several lines, in a here-document, through another
helper or into a file is read as the command it quotes; the line that drops the variables does no harm there.

### suite-git-root-unchecked

**What it is.** A Python file that asks git about a directory nobody checked is the top of its own
checkout. The rule is a unit test, `tests/helpers/test_git_top.py`, and reads every Python file of the
project. It judges tests, rule fixtures and the tools under `CLAUDE/` as suites, and all others as helpers. A git command is a list, a list bound to a name, or a shell string that starts
with `git `; its directory is given by `-C`, `--git-dir`, `--work-tree` or `cwd=`, or follows the list in a call
of the file's own runner.

In a suite the finding is a directory worked out from the suite's `__file__`, handed on as `repo_root`, or imported
from another suite, and a command with no directory or with `.`. In a helper the finding is a module that asks git about a
directory and never checks one, or a git command that does not get the repository's own environment.

**Why it is banned.** The class and the reason are those of [qa-gate-bare-git](#qa-gate-bare-git).

**How to fix a finding.** In a suite:

```python
from tests.helpers.git_top import checked_top

subprocess.run(["git", "-C", checked_top(REPO_ROOT), "ls-files"], check=True)
```

In a helper:

```python
from helpers.play_ledger.repo import own_repository_env, require_top

require_top(repo_root)
subprocess.run(["git", "-C", repo_root, "ls-files"], check=True, env=own_repository_env())
```

**Outside the rule.** A helper that asks `--show-toplevel` wants whichever checkout the directory is in. One that
makes its own repository needs only the environment.

**What it does not see.** A command built by a call or by joining lists, a shell string that starts with another
command, and a call that passes its directory in `**` arguments. In a helper it asks whether the module checks a
directory, not whether each function does: a test of the function holds that.

### go-build-reads-caller-git

**What it is.** In `.semgrep/bash-conventions.yml` (the `qa-patterns` gate, proven against
`.semgrep/bash-conventions.bash`), under `files/`, `scripts/`, `helpers/`, `fedora-install/`,
`extensions/`, `tests/`, `src-go/`, `CLAUDE/Plan/`, `run.bash` and `vault.bash`: a `go build`
in command position (line start, after `;`, `&`, `|`, `(`, `!`, `{`, `$(`, `if`, `then`, `do`,
`else`, `elif`, `while`, `until`, `time`, `exec`, `env` or `VAR=x` words) with no
`-buildvcs=false` on the same line. A comment line and a `go build` inside a quoted string on its
line are not judged. A regex rule, as the rest of the file is: a parsed rule makes semgrep parse
every file in its scope, and the gate refuses the 7 bash files semgrep cannot parse (issue #389).

**Why.** Class "a build that asks git about its checkout through the caller's git environment"
(issue #643). `go build` stamps the binary with the VCS state of the module's checkout by running
git there, and that git reads the environment it inherits. A git hook runs with `GIT_DIR` set for
the repository being committed, so when that repository is not the checkout the hook builds its
QA tool from (`scripts/lib/go-tool.bash`), git is asked about the wrong one. That is the layout of
`scripts/test-ccy-container-version-hook.bash`, which copies the hooks into a scratch repository:
run from a linked worktree, git exited 128 ("error obtaining VCS status"), the build failed, and
`pre-merge-commit` refused the suite's clean merges (2 false failures); from the main checkout the
same question happened to resolve. A hook run from its own checkout asks about the right
repository and was not shown to fail. Red on exactly `go-tool.bash`'s build line.

**How to fix.** Pass `-buildvcs=false` on the `go build` line itself (a flag on a continued line
is not read, so the finding stands until it moves up). No tool of this repository reads the
stamp, and the release builds (`tasks/build-go-command.yml`, `run_go_command`) already pass it.

**Not caught.** A `go build` inside a quoted span on its line, such as `"$(go build ...)"` or
`sh -c "go build ..."`, read as a string; the flag given another way (`GOFLAGS=-buildvcs=false`,
read as a finding: add the flag to the command); a command name built at run time; `go run` and
`go test` (they do not stamp); Go code that runs `go build` itself (`exec.Command`), which is not
bash; shell under `.claude/` (daemon-owned or hook code, not scanned); and a build in a
workflow's `run:` block, which runs in CI's own checkout with no hook's environment. CI runs in a
main checkout, so this rule, not the suite, is what stops the class there.

### plan-git-repo-in-checkout

**What it is.** In `.semgrep/bash-conventions.yml` (the `qa-patterns` gate, proven against
`.semgrep/bash-conventions.bash`), under `CLAUDE/Plan/` with `Completed/` (not documents,
journals or subagent reports): a `git init`, `git clone`, `git worktree add` or
`git submodule add` in command position (as for `go-build-reads-caller-git`, plus `command`,
`sudo`, `nice`, `timeout N` and a leg runner's `fn "label"`, such as `plan_gather_leg`), with
any git options before the subcommand, on a line that names neither `PLAN_GIT_TMP` nor
`plan_git_cache`. A comment and a single-quoted string are not read. A repository made only when
absent is read like any other: an existence guard says nothing about where it is.

**Why.** Class "a plan script makes a throwaway git repository where a run can leave it inside
the checkout" (issue #697). `plan_start_log` puts `PLAN_RUN_DIR` under the checkout
(`untracked/plan-runs/...`); Plan 00194's fake acceptance, run by `qa-changed` in a linked
worktree, git-initialised fixture projects there, and the nested `.git` kept the worktree from
being removed and its merged branch from being deleted. Positive form because a path reaches git
through variables, functions that print it (00194's `gb_ev`) and arguments to another script
(00111's `insulation-steps.bash`), which no pattern follows. Red on 18 lines in 14 plan scripts,
active and completed; the sweep moved every one to `PLAN_GIT_TMP`, including those already under
`mktemp -d`, so the line itself shows where the repository is. Widened to repositories kept
between runs (once exempted by their existence guard), red on two more: Plan 00270's extraction
clone and Plan 00276's build mirror, both under `untracked/`, now in the user's cache.

**How to fix.** Source `CLAUDE/Plan/_git-tmp.inc.bash` after the plan library, call
`plan_git_tmp` as a plain statement after `plan_init`, and name `"${PLAN_GIT_TMP}"` on the git line:
`git init -q "${PLAN_GIT_TMP}/fixture"`. The directory is under the system temp, removed on the
way out (with or without a run log), refused if `TMPDIR` is inside the checkout, and inherited by
a script the plan script runs, whose parent removes it. Read the repository through a variable
on other lines as before. A repository kept between runs (a mirror, a clone worked in): source
`CLAUDE/Plan/_git-cache.inc.bash` and call `plan_git_cache <name>` on the git line, assigning
the path before git runs:
`if ! repo="$(plan_git_cache mirror.git)" || ! git init --quiet --bare "${repo}"; then return 1; fi`
(inside git's own arguments a failing call would hand git an empty path, and `set -e` does not
stop there). The path is `${XDG_CACHE_HOME:-~/.cache}/fedora-desktop/plan-<NNNNN>/<name>`,
outside the checkout; only the directory it sits in is made, so an existence guard still works.
See
[PlanScriptStandards.md](PlanScriptStandards.md).

**Not caught.** A git run through a command that is not listed (a container entry such as
`lxc-attach`, `runuser ... --`, `podman exec`, which makes its repository inside the container,
or a function wrapper of the script's own); a git line continued with `\` whose path is on the
next line (reported, the safe side); Python plan scripts (`subprocess` or GitPython: the ones
there use `tempfile`); a repository a tool makes for itself (flatpak-builder's source
mirrors in its state dir); and a git command inside a single-quoted string, such as
`bash -c 'git init x'`, set aside with every single-quoted string so that a printed or matched
text is not reported. The rule is therefore a lower bound: a clean run does not prove that no
plan script makes a repository in the checkout.

### console-reopened-by-path

**What it is.** In `.semgrep/bash-conventions.yml` (the `qa-patterns` gate, proven against
`.semgrep/bash-conventions.bash`): a `tee` in command position with `/dev/stdout`,
`/dev/stderr` or `/dev/fd/N` among its arguments, or an unquoted `>` or `>>` redirect onto one
of those paths. A comment is not read.

**Why.** Class "a shell command reopens its console by path, so output captured to a file is
cut and overwritten" (issue #704). Those paths link to the descriptor's file, so opening one is
a new open: on a regular file it truncates and keeps an offset of its own. `plan_start_log` sent
the console branch of the run log through tee onto `/dev/fd/3`, so a plan script run with its
output captured to a file lost the line printed before the log opened (the host check), and the
closing banner, written through the original descriptor, could overwrite the run's output;
Plan 00276's `rollback.bash` came back with its first line cut and its build list gone while
its run log was whole. A terminal or a pipe has no offset, which is why it was only seen in a
file. Red on the one line in `_planlib.inc.bash`; the sweep found no other.

**How to fix.** Write through the descriptor, never its path: `>&2` for stderr, and for a tee
let its own standard output be the console (`tee "${logFifo}" <"${fifo}"`, the log branch read
from a second fifo).

**Not caught.** awk's quoted `> "/dev/stderr"` (gawk writes those names to its descriptors
without opening them, so it is safe and set aside); a path built at run time
(`tee "${out}"` with `out=/dev/stdout`); a quoted redirect target (`>"/dev/stderr"`); Python
or Go opening the same paths; and `/dev/tty`, which is a terminal and has no offset.

### read-failure-judged-after-the-read

**What it is.** In `.semgrep/bash-conventions.yml` (the `qa-patterns` gate, proven against
`.semgrep/bash-conventions.bash`): a `grep`, `cat`, `jq`, `awk`, `stat`, `wc`, `cut`, `head` or
`tail` of a file named by a variable, with its error sent to `/dev/null`, and within the next
twelve lines of the same function or loop a `[ -e ]`, `-f`, `-r` or `-s` test of the same operand.

**Why.** Class "a failed read of a file is explained by an existence test made after the read"
(issue #781). The readiness wait of `scripts/test-wsi-stop-grace.bash` read a log its child was
about to create. The log appeared between the failed grep and the test, so "not there yet" was
reported as "could not read" and the wait gave up at once: a protected push went red on a commit
that had just passed. The sweep found that one instance.

**How to fix.** Ask first, then read: `if [ -e "$log" ]; then grep -q x "$log" || rc=$?; fi`. A
file that is absent is not there yet; one that exists and cannot be read is a real failure, with
grep's own message.

**Not caught.** A test more than twelve lines after the read or in another function, a file named
by two different expressions, a read whose error is not hidden, and Python or Go doing the same.

### loop-stdin-swallowed-by-ssh

**What it is.** In `.semgrep/bash-conventions.yml` (the `qa-patterns` gate, proven against
`.semgrep/bash-conventions.bash`), under `files/`, `scripts/`, `helpers/`, `fedora-install/`,
`tests/`, `CLAUDE/Plan/` and `run.bash`: a `while`/`until` loop that reads its stdin (`read`
with no `-u N` and no `<&N`) whose body runs ssh, which reads the same stdin. Three shapes: ssh
or `member-ssh` (vmtest) on a body line; the same in a one-line loop; and a call, in command
position (line start, after `;`, `|`, `&`, `(`, `!`, `{`, `if`, `elif`, `while`, `until`,
`then`, `do`, `else`, or `VAR=x` words), to a function defined earlier in the same file whose
own body runs ssh. A call line with `</dev/null` is cleared, and so is an `-n` among ssh's own
options, before its host (`ssh -n h`, `ssh -o X=y -n h`, `ssh -nT h`); a remote `sudo -n` or a
`grep -n` later on the line does not clear it. ssh named only in a string assigned to a variable
(`GIT_SSH_COMMAND="ssh ..."`, which git runs on its own pipes) is not judged.

**Why.** Class "a loop reading stdin runs ssh, which swallows the rest of the loop's input"
(Plan 00268). Its repro's `fetch` read the guest's evidence names with `done <<<"$names"` and
copied each with `guest`, a function around `vmtest member-ssh`: ssh took every name after the
first, so one file was copied and the rest went with the guest. shellcheck's SC2095 flags ssh
named directly but never through a function, which is the form that bit. The sweep of every
shell script found that one instance and no other.

**How to fix.** Give the call `</dev/null` (or ssh `-n`), or read the loop on its own
descriptor: `while IFS= read -r -u 3 x; do ...; done 3<"$file"`.

**Not caught** (each pinned as a `todoruleid` line in the fixture where it can be): a wrapper of
a wrapper; a wrapper from another (sourced) file, or defined after the loop; ssh reached
through a variable (`"$SSH"`); other stdin readers (`lxc-attach`, `podman exec -i`,
`docker exec -i`); a body cut short by an inner loop's `done`; and a second loop calling the
same wrapper in one file, until the first is fixed (the match starts at the definition, and
semgrep's matches do not overlap).

**False positive** (pinned as a `todook` line): the word ssh inside an `echo`, `printf` or log
message in the loop's body (`printf 'cannot ssh to %s\n'`). Reword the message or add a same-line
`# FAIL-FAST-OK: <reason>`.

### ready-wait-ignores-child-exit

**What it is.** A loop that waits for a process this code started to become ready,
sleeping between tries, and never asks on a try whether that process has already
exited. Run by `qa-ready-wait-rules.bash` in two halves:

- **Python** (`.semgrep/ready-wait.yml`): a loop that calls `time.sleep` or
  `asyncio.sleep`, in a function that starts a process with `subprocess.Popen` or
  `asyncio.create_subprocess_*`, and never calls `.poll()` or `.wait()`, reads
  `.returncode`, or probes with `os.kill(pid, 0)` or `os.waitpid`.
- **Bash** (the Go rule in `src-go/qa/readywait`): a loop that runs `sleep` and
  waits for something (it breaks, returns or exits, or is a `while`/`until` on a test),
  after a background start (`cmd &`, or a call to a function that starts one and keeps
  its `$!`) in the same function or top level, or in a function called from there. A
  start that hands a guest to a manager and returns (`lxc-start`, `virsh start`,
  `virt-install`, run as a command, or a function that runs one) arms it the same
  way: the guest is the child. It is cleared by `kill -0`, `ps -p` or `wait -n`, or by
  asking the manager for the guest's state (`lxc-info -s`, `lxc-ls --running`,
  `virsh domstate`, `virsh list`), in its header or body, or in a function the loop
  calls by name (one level deep: a check made through a further function is not
  seen). `wait` on the child, or the end of a `case` arm, ends the scope's armed
  state. Semgrep is not used for bash because its parser rejects about a quarter of
  this repo's scripts.

**Why it exists.** A failure known within seconds is hidden behind the whole timeout
and reported as "timed out", without the process's own error. The speech server ran out
of GPU memory and exited after 6 s; `wsi-stream` kept polling its socket for 45 s and
told the panel "timeout", so the CUDA error never reached the owner. Found and defended
under Defence Before Fix (Plan 00156).

**How to fix a finding.** Keep the handle or the pid, and on every try ask whether the
process is still there before deciding to sleep again. When it has gone, stop at once
and report its own error: its exit status, the first error in its log, or its stderr.

```python
server = subprocess.Popen(cmd)
for _ in range(90):
    time.sleep(0.5)
    alive = server.poll() is None
    if is_server_running():
        return True
    if not alive:
        raise RuntimeError(f"the server exited: {server_failure()}")
```

```bash
tmate -F &
tmate_pid=$!
for _ in $(seq 1 30); do
    if kill -0 "$tmate_pid" 2>/dev/null; then alive=1; else alive=0; fi
    if tmate show-messages | grep -q "read only"; then break; fi
    if [ "$alive" -eq 0 ]; then
        status=0; wait "$tmate_pid" || status=$?
        echo "ERROR: tmate exited (status $status) before it was ready" >&2
        exit 1
    fi
    sleep 0.5
done
```

### restart-loop-hides-its-exits

**What it is.** A `while` loop that runs a child process, sleeps and runs it again, and
does not both record each exit where a status command reads it and have a way out. The
sibling of [ready-wait-ignores-child-exit](#ready-wait-ignores-child-exit), in the same
rule file and gate (`.semgrep/ready-wait.yml`, proven against `.semgrep/ready-wait.py`,
Python only): the loop body calls `subprocess.run`/`call`, a `.wait()` or a `run_child`,
and a `sleep`, and is cleared only when it also calls a function named `record_*` or
`_record_*` and contains a `return` or `break`. The body is judged by one regex over its
text, because semgrep drops a metavariable bound inside a body once the body itself is
bound.

**Why it exists.** A failure no restart can fix is retried for ever and is visible only
in a log. pingbus's supervised watcher exited 7 on a gap it could not read and was started
again every 60 s for days; only `watch.log` said so, `pingbus status` showed a merely silent
member, and the session-start notice nothing (issue #116). The supervisor now records each
exit in the team's `state/watcher.json` and stops once every team is stopped for a failure
the watcher judged permanent. Found and defended under Defence Before Fix. Whether an exit is
permanent is the program's own knowledge, which no pattern can judge: the rule holds the
shape that lets it be seen and stopped, not the judgement.

**How to fix a finding.** Hand each exit to a recorder that writes it where the status
command prints it (the cause and the restart count), and return when the record says a
restart cannot change the outcome; say so loudly when it does.

Ask liveness before readiness, as above: a child that became ready and then exited in
the same moment is then still reported ready. Never clear a finding by naming
`kill -0` somewhere it does not decide anything; the words are what the rule reads, a
check that changes the outcome is what it stands for.

**Where no rule reaches, and why.** These forms of the class are fixed by hand and
reviewed, not detected:

- **A handing-off start the rule does not name.** Only `lxc-start`, `virsh start` and
  `virt-install` are known to hand a guest to a manager; another daemonizing start
  (`podman run -d`, `systemctl start`, a tool's own `--daemon`) is knowledge about the
  tool, not the text. Check the manager's state on each try.
- **Ansible.** `wait_for:` and `until:` after a `systemd` start wait for a socket or a
  daemon's own answer; which unit serves that socket is in the unit's configuration,
  not the task. Read the unit's `ActiveState` in the same retried command, stop on
  `failed` or `inactive`, and fail on that.
- **GNOME Shell extensions.** A timer cleared by a D-Bus signal stands in for the wait,
  and a spawn with `GLib.spawn_command_line_async` has no handle at all. Spawn with
  `Gio.Subprocess` and `wait_async`, and end the wait when the child exits first.
- **A wait in a later run of the script.** A step script that starts a process in one
  invocation and waits for it in the next keeps the pid in a file; the rule reads one
  file's text, in order, and cannot follow that.

### pause-without-register

**What it is.** An `ansible.builtin.pause` (or bare `pause:`) task under `playbooks/` or
`tasks/` that has no `register:` and no `# PAUSE-OK: <reason>` comment. Run by
`qa-ansible-pause.bash`. The comment may sit on any line of the task or on the comment
lines directly above its `- `. A `PAUSE-OK:` with no reason after it does not count.

**Why it exists.** The owner runs plays unattended in a batch (`run.bash --changed --yes`,
from `CLAUDE/Plan/meta-deploy.bash`), and the batch must not carry confirmations of its
own. A play that ended on "Press ENTER to continue" just to show its closing
instructions hung such a batch on a question nobody knew was owed.

**How to fix a finding.**

- **Status, instructions, a reboot reminder:** use `ansible.builtin.debug` with `msg:`
  carrying the same text, minus "Press ENTER". It prints and moves on.
- **A value or decision the play uses afterwards:** `register:` it, and put a `when:` on
  the task so it asks only when the value is missing, never on a rerun that already has
  it.
- **A pause that must stay without a register** (a fixed few-second wait for a service,
  a wait while the owner logs in somewhere that the next task then checks, an
  Enter-or-Ctrl+C risk decision): annotate it `# PAUSE-OK: <why it has to wait>`. Prefer
  a check that fails with an actionable message over a wait, where one is possible.

### download-without-fail

**What it is.** A `curl` whose output is run, sourced, unpacked or installed, and which is not
told to fail on an HTTP error with `--fail` (`-f`). The output counts whether it goes down a pipe
(through a filter, into a subshell or group, to another host or a container), into the text or the
input given to a shell or an interpreter (`-c`, `-e`, a here-string, a substitution), to a tool that does
what a file tells it to (`crontab`, `patch`, `git apply`, `dconf load`, `sysctl -p`, `awk -f`, `make -f`,
`ansible-playbook`), into a file a
later line runs, unpacks, prints to a shell or puts in a command directory, into a keyring, or into a
file a login, a shell or the session reads by itself (`.bashrc`, `authorized_keys`, a user unit). A curl
in a text that a shell here is given to run is judged in that text: a `-c` text, also behind `sudo`,
`su`, `ssh` and a container's `exec`, the words of `eval`, a here-document or a here-string. A command is
also followed when `flock`, `systemd-run`, `parallel`, `watch` or `script -c` starts it.
`--fail-with-body` does not do by itself: it writes the error page and tells of the error only by curl's
exit status. Run by `qa-download-fail.bash`, blocking, with no allowlist. Judged: shell files, shell templates (`.j2`),
the scripts plays run and write, Dockerfiles, and the `bash`, `sh`, `shell` and `dockerfile` blocks
of Markdown files, because people copy those. The command's own test runs a real curl against a
server that answers 404 and holds that the page runs exactly where the rule reports.

**Why it exists.** Without the option curl exits 0 when the server answers with an error, so the
error page is the download, and the next command is given a page instead of a program.

**How to fix a finding.** Add `-f` to the curl (`curl -fsSL`). A `|| exit` after the curl does not
do it: curl has to fail first. An answer that is read and not run (`curl -s "$url" | jq …`) is not
a finding.

**Options in an array or a variable.** They count when the script surely gives `-f` there before the
curl runs and nothing may take it away again: assignments are followed in the order they are made,
through the functions the script calls. One made in a subshell, for a single command, in a function
nothing calls, or only when some test holds (in an `if`, a `case`, a loop, or after `&&`) gives
nothing, and neither do options from the caller or from `"$@"`. The curl is then a finding: write
`-f` on the curl itself. An element written over in an array counts as the loss of `-f` unless it is
plainly another element. Each address after `--next` needs its own `-f`.

**A script that stops first is no finding.** Two checks count when the file is saved and run later: the
exit status of a curl given `--fail-with-body` and one address, and `sha256sum -c` (or another
`sha…sum`, `b2sum`, `shasum`) of sums that name the file in the script itself, where the script makes no
sum of the file. A failure has to keep the file from being run: the run stands after `&&` or in the
branch taken on success, the other branch or `||` leaves by `exit`, `return`, `break` or `continue`, the
download is tried again until it works, `set -e` is surely on there, or a `trap … ERR` whose text surely
exits is. Bash does not keep `set -e` in a `$(…)`, keeps that trap in a function or a subshell only with
`set -E`, and a `return` leaves only a function. A curl before the end of a pipe that writes the file
counts only with `pipefail`. A file saved straight into a command directory is a finding
whatever is checked.

**Reported though a person may judge it sound.** A script that compares the HTTP status itself, or keeps
curl's exit status in a variable and tests that; a script strict only by its first line (`#!/bin/bash -e`), which `bash file` does not
read; one that checks a signature, or sums from a file it downloaded too; a saved file moved or copied to a
place the script does not write out; one that only `bash -e` on the call's own line stops; a download given to a program that fails on a page of text (`tar`, `unzip`, `gpg`, `rpm`); a
text whose curl takes its options from a variable of the script around it; a file written on another host
and one of the same name run here. A file moved to a place that is written out is followed there. In
each, `-f` on the curl is right too.

**What it does not see.** A function that prints a download its caller runs, that wraps curl for
its callers, or that is given the file's name and runs it; a tool that runs, unpacks or installs and is
not in the judge's lists (`forms.go` and `orders.go` in `src-go/qa/internal/fetchfail`), or a command
started by a program that is not; a file a tool reads by its usual name (`Makefile`); a pipe through a program it does not
know as a filter of text (it knows the archive
tools and the common line filters, `grep`, `awk`, `sed`, `cut` and their like); a shell started in a
new container (`podman run -i`); a file one task downloads and another uses; a file run by a name
the script does not write out (after `cd`, through a pattern or `find`, by its directory as `run-parts`
takes one, by a loop's name, by the
plain name where the curl has a variable, saved by `-O` from an
address in a variable, or by a `#1` in the output's name); a file a `trap` runs; a curl
named by a variable, or in a quoted string that no shell here is seen to run (a variable's text that a
shell is given, a `$'…'`, a text bash cannot parse), or in another language
(Go, Python); an array emptied by `unset`, filled by `read`, or changed at the end of a loop for its next
turn; a play task's `argv` list, a cron job, a systemd unit or a desktop file; a
Dockerfile's list form of `RUN` and its `HEALTHCHECK`; plain text documents, and the blocks of a
Markdown file marked `yaml`, marked as another language or not marked at all; a second here-document
on one Dockerfile line. In a document's block a name in angle brackets (`<url>`) is read as one word, and so are two redirections written as one (`<in>out`). A block that names curl and
still cannot be parsed as bash fails the run, by its place: write it as bash, or mark it as the language it is.
`wget` and Ansible's `get_url` fail on an HTTP error by default, and `uri` has `status_code`, so
they are outside the class.

### homeserver-list-narrow-grammar

**What it is.** In first-party Python under `helpers/` and `CLAUDE/Plan/`, a list drawn
from a homeserver answer (a call to a method the rule's `HOMESERVER_CALLS` names, such as
`.call(`, `.sync(` or `.state(`, or a name bound from one, followed through assignments, loop
targets and into the parameters of a same-module function it is passed to) that is checked with
`protocol.is_room_id` or `protocol.is_event_id` so that one item refuses it all: inside
`all(...)` or `any(...)`, or in a loop whose `if` on the check raises. Run by
`tests/helpers/pingbus/test_identifier_grammar.py` (in `qa-helper-tests.bash`), which
proves the rule against its fixture first.

**Why it exists.** Those two checks are the bus's own grammar: the room-version-12 shape
only. A list the homeserver answers with holds whatever the server holds, of any room
version, so one legitimate foreign item refuses the whole answer. Tuwunel joins the first
registered account to its own server admin room, which it creates as version 11
(`!opaque:server`), and that one room stopped every team's side-room discovery.

**How to fix a finding.** Check the list with the Matrix spec's grammar
(`protocol.is_any_room_id`), so garbage is still refused, then select the entries the bus
can use with `is_room_id` and name the rest where the caller can see them. Do not widen
`is_room_id`: every room the bus creates or adopts is version 12.

### regex-backref-escape

**What it is.** A backreference (`\1`, `\g<name>`) in a string argument of `regex_search`,
`regex_replace` or `regex_findall` that reaches the filter with the wrong number of
backslashes. This covers the filter form and the by-name form (`map('regex_replace', ...)`).
Run by `qa-ansible.bash` over the YAML under `playbooks/ tasks/ vars/ environment/ roles/`. A
file the YAML library cannot parse is reported too, so its backreferences are never skipped
silently. Not read: the free-form `debug: var=...` and `args:` forms, the tests `match`,
`search` and `regex`, YAML aliases and mapping keys.

**Why it exists.** A group argument of `regex_search` must arrive as exactly one backslash
and the digit. Two backslashes fail the task with `'NoneType' object has no attribute 'group'`.
A replacement or pattern that arrives with two backslashes gives a literal `\1`, and nothing
fails. Two layers may strip backslashes before the filter sees them:

- **YAML** unescapes only a double-quoted scalar (`"\\1"` becomes `\1`). Plain, single-quoted
  and block scalars (`|`, `>-`) keep every backslash.
- **Jinja** unescapes everywhere except between `{{` and `}}` in task data, where Ansible's
  lexer cancels it. A bare expression has no `{{ }}`, so it is unescaped. That covers the
  conditionals (`when`, `changed_when`, `failed_when`, `until`, `loop_control.break_when`,
  assert `that`) and the debug action's `var`. `{% %}` statements are unescaped too. In all
  of these, `'\1'` (any of `\0` to `\7`) becomes an octal control character. An unknown
  escape keeps its backslash, so `'\g<name>'`, `'\8'` and `'\9'` arrive intact with either one
  or two backslashes.

So the same text is right in one place and wrong in another. `'\\1'` is correct in a
`>-` `changed_when:` and fails in a `>-` `set_fact:` value.

**How to fix a finding.** Write the spelling the message gives:

| Where the expression sits              | Plain, single-quoted or block scalar | Double-quoted scalar |
| -------------------------------------- | ------------------------------------ | -------------------- |
| `{{ }}` in task data, vars, set_fact   | `'\1'`                               | `'\\1'`              |
| bare conditional, debug `var`, `{% %}` | `'\\1'`                              | `'\\\\1'`            |

A replacement that puts a literal backslash before the group (three backslashes in
`{{ }}`) is allowed. To match a literal backslash before a digit in a pattern, write the
backslash as `[\\]` or `\x5c`, so it does not read as a backreference. The rule does not read
`.j2` template files. There Jinja unescapes, so `'\\1'` is the correct spelling. No tracked
`.j2` uses a regex filter today. The change that adds the first one also extends this rule to
read `.j2` files, so that the template's backreferences are judged.

### regex-class-escape

**What it is.** A letter escape (`\d`, `\s`, `\w`, `\S`, `\b` and the rest) in a regex pattern
that reaches the regex as a literal backslash and the letter, or, for `\b`, as a backspace
character. Read: the pattern argument of `regex_search`, `regex_replace` and `regex_findall`,
and of the tests `match`, `search` and `regex` (`is regex(...)`, `is not match(...)`), in any
namespace, and either given by name to `map`, `select`, `reject`, `selectattr` or
`rejectattr`. A pattern built with `~` has each of its string constants judged. Run by
`qa-ansible.bash` over the same YAML as [regex-backref-escape](#regex-backref-escape), which
owns the digits (`\1`); a file the YAML library cannot parse is reported. Not read:
replacements, module parameters such as `lineinfile`'s `regexp:` (no Jinja string literal
holds them), `.j2` templates.

**Why it exists.** Ansible's lexer keeps every backslash of a string constant between `{{` and
`}}`, and YAML keeps every backslash outside a double-quoted scalar, so `'\\d'` in a `>-`
`set_fact:` or `vars:` value reaches the regex as `\\d`: a literal backslash, then `d`. The
regex never matches and nothing fails. The `/etc/subuid` regex of
`tasks/podman-store-ownership-probe.yml` found no range this way, and the held-lock regex of
`tasks/podman-store-repair.yml` silently found no lock (Plan 00235). The backslashes are
counted as for backreferences: Jinja unescapes a bare conditional (assert `that`, `when` and
the rest), the debug action's `var` and `{% %}`, so `'\\s'` is right there, and so is `'\s'`
(Jinja keeps the backslash of an escape it does not know). The exception is `'\b'`, which
Jinja turns into a backspace there.

**How to fix a finding.** Write the spelling the message gives:

| Where the expression sits              | Plain, single-quoted or block scalar | Double-quoted scalar |
| -------------------------------------- | ------------------------------------ | -------------------- |
| `{{ }}` in task data, vars, set_fact   | `'\d'`                               | `'\\d'`              |
| bare conditional, debug `var`, `{% %}` | `'\\d'`                              | `'\\\\d'`            |

To match a literal backslash before a letter, write it as `[\\]` or `\x5c`.

### root-umask

**What it is.** A task that runs as root and creates files that users read, in a way that
takes the run's inherited umask, without making the files readable. Four shapes are reported:

- A `command`, `shell` or `raw` task that rebuilds a system cache or index without
  `umask 022` (or `0022`) earlier in the same command. The tools are `fc-cache`,
  `update-mime-database`, `gtk-update-icon-cache` (and the gtk4 one), `glib-compile-schemas`,
  `update-desktop-database`, `gdk-pixbuf-query-loaders`, `gio-querymodules`, `mkfontdir`,
  `mkfontscale`, `mandb`, `update-ca-trust`, `systemd-hwdb`, `udevadm hwdb` and
  `dconf update`. `ldconfig` is not in the list: it sets `/etc/ld.so.cache` to 0644 itself.
- A `command`, `shell` or `raw` task that writes a file under `/usr`, `/opt` or `/etc`
  (`wget -O`, `curl -o`, a `>` or `>>` redirect, `tee`) with no `umask 022` before it and no
  `chmod` to a mode others can read after it. `chmod +x` is not enough.
- The `git` module cloning under `/usr` or `/opt` without `umask: '0022'`.
- The `unarchive` module extracting under `/usr` or `/opt` without `mode:`.

Every module form is read: free-form, `cmd`, `argv` or `args:`, in any namespace. A `dest`
that is just one play variable is resolved from the play's `vars:`. A task counts as root
when `become` is in effect for it (from the play, a block or the task) and no `become_user`
other than `root` is set. A task list outside a play (`tasks/`, a role) is taken as root
unless it says otherwise, because those files are included by become plays. Whole-line `#`
comments in a shell block are not read. Run by `qa-ansible.bash` over the YAML under
`playbooks/ tasks/ vars/ environment/ roles/`. The rule is proven against
`tests/fixtures/ansible-root-umask/`.

**Why it exists.** Ansible has no umask setting for a command, so these files take the umask
the run inherited. On a host whose umask is 0077, the play's `fc-cache -f` left every file in
`/usr/lib/fontconfig/cache` at mode 0600, owned by root. No user could read them. fontconfig
quietly used each user's stale cache instead, and the config the play had deployed had no
effect (Plan 00185). Nothing failed. The handler that had already fired did not run again, so
re-running the play did not repair it. A binary downloaded the same way is 0700, and users
cannot run it.

**How to fix a finding.**

- **A rebuild.** Run it from a shell that sets the umask first. Also add a task that repairs
  the existing files on every run, so a host where the rebuild already ran under a restrictive
  umask is fixed even when the rebuild does not fire again. The repair is an
  `ansible.builtin.find` of the cache files, then `ansible.builtin.file` with `mode: '0644'`
  on each one; `play-fonts.yml` is the example.

  ```yaml
  - name: rebuild-font-caches
    ansible.builtin.shell: |
      set -euo pipefail
      umask 022
      fc-cache -f
    args:
      executable: /bin/bash
    changed_when: true
  ```

- **A written file.** Start the command with `umask 022`, or `chmod` the file to an explicit
  mode (`0755`, `0644`, `a+r`). Better still, use `get_url` or `copy` with `mode:`.

- **A clone.** Add `umask: '0022'` to the clone task.

- **An extraction.** Add `mode: u=rwX,go=rX` to the unarchive task. `unarchive` applies it to
  every file it extracts.

A rebuild run as a user, for that user's own cache, is not reported; give the task
`become_user` or `become: false`.

### sudoers-rule

**What it is.** A sudoers rule this repository installs that lets the user it is granted to
steer what it runs as root. `qa-ansible.bash` reads every task that writes sudoers text (a
`copy` or `template` under `/etc/sudoers.d`, a `blockinfile` or `lineinfile` on a sudoers
file, a `command`/`shell`/`raw` that names `/etc/sudoers`), the text it installs (the `src`
file under `files/`, or the inline `content`, `block` or `line`), and every task that deploys
a command the text names, plus the `put_file` lines of the root installers in
`files/usr/local/sbin/`. It reports:

- on the task: no `validate: visudo -cf %s`; a whole drop-in that is not `root:root 0440`; a
  rule written by a command; a source it cannot read;
- in the text: a `Defaults` that loosens the environment (`env_keep`, `setenv`, `!env_reset`,
  `secure_path`, `env_file`, `restricted_env_file`, `exempt_group`, `env_delete -=`,
  `env_check -=`); `#include`/`@include`; a `User_Alias` (or any alias but `Cmnd_Alias`,
  which is expanded); a rule for no fixed user (`ALL`, a `%group`, a template other than
  `{{ user_login }}`); a runas list with `ALL`; `SETENV`; a negated command; `sudoedit`; a
  command path that is relative or has a wildcard; a command with no argument list (sudo then
  admits any arguments), a wildcard argument, or a `^...$` expression not anchored at both
  ends or with a bare `.`;
- for each command: no task or installer deploys it; it is deployed with an owner other than
  root, with no mode, or with a mode the group or others can write; it is a link to a path
  that is not itself such a target; a task makes a directory above it owned by another user
  or writable by group or others;
- for a task whose text grants anything `NOPASSWD`: no `when:` on a host variable (none, or a
  constant), or no task in the same file that removes what it writes (`state: absent` on the
  same path, by name or in a `loop:`) under the negated condition (`when: not (<x>)` for
  `when: <x>`; a block's `when` counts as the task's). A `blockinfile`/`lineinfile` whose
  `state` is itself a template installs and removes in one task and is switched. This holds
  for full grants too: a managed host whose policy forbids any permanent `NOPASSWD` rule must
  be able to turn each one off from `host_vars` (`shutdown_with_update_sudoers`,
  `agent_bus_read_only_sudoers`).

A rule whose commands are `ALL` is not judged by the steering checks: it grants full root on purpose (the developer
desktop's passwordless sudo), so there is no narrow grant to subvert. Comment lines are not
read. The rule is proven against `tests/fixtures/ansible-sudoers/` (a flagged and a clean
tree) and the cases in `src-go/qa/ansible/sudoers_test.go`.

**Why it exists.** Plan 00231 gave the desktop user a NOPASSWD rule for `shutdown-with-update`.
A narrow rule is root if its target, a directory above it, its environment or its arguments
are the user's to choose: a user-writable script, `PATH` or `BASH_ENV` kept through sudo, a
`*` argument or a bare command (any arguments). None of that shows in the rule itself.

**What it cannot see.** What the target does with what it is given: a root script that runs a
program by a `PATH` the user sets, or reads a user-owned file, is judged by its own tests and
review (Plan 00231 records the audit of `shutdown-with-update`). The host's `/etc/sudoers`
defaults (`env_reset`, `secure_path`), which are Fedora's, not this repository's; the plan's
host acceptance check probes them. A test-only branch of an installer that sets another owner.

**How to fix a finding.** Pin each argument list the target accepts (`""` for none, a literal,
or an anchored `^...$` expression with brackets, no bare dot), grant it to `{{ user_login }}`
with `(root)`, no tags but `NOPASSWD`, no `Defaults`; deploy the target with a task that sets
`owner: root` and a mode such as `"0755"`, and install the drop-in with `owner: root`,
`group: root`, `mode: "0440"` and `validate: visudo -cf %s`. Switch a `NOPASSWD` drop-in as
`play-basic-configs.yml` does `shutdown_with_update_sudoers`: the variable defaults to `true`
in `group_vars/desktop.yml`, the install task has `when: <name> | bool`, and a `file` task
with `state: absent` for the same path has `when: not (<name> | bool)`.

### setting-checked-late

**What it is.** In a play, an `assert` (its `that`) or a `fail` (its `when`), or a block that
ends the play (its `when`: a skip), that tests whether a setting is there (`X is defined`,
`is not defined`, `is undefined`, `X | default(...) | length`) after a task that has already
changed the machine. A setting is a variable the install supplies in `host_vars`
(`localhost.yml`): not one of the repository's own (`vars/`, the inventory's `group_vars/`),
the play's `vars:` or `vars_prompt`, a task's or block's `vars:`, a loop variable, or a name an
earlier task produced (`register`, `set_fact`, the shared asker's `secret_name`). A change is
any task except the read-only modules (`assert`, `fail`, `debug`, `set_fact`, `stat`, `getent`,
`find`, `slurp`, `pause`, `meta`, the fact modules, `wait_for`), a `command`/`shell`/`raw` with
`changed_when: false`, a `uri` GET, a `check_mode: true` task and the shared asker; any other
include counts as a change, because the rule does not read what it runs. A flag read through
`| default(false) | bool` is its value, not a presence check, and is not reported. Run by
`qa-ansible.bash`; proven against `tests/fixtures/ansible-play-ux/`.

**Why it exists.** play-nvidia asserted the Secure Boot MOK password near its end, after it
had installed RPM Fusion, the driver and its build tools. A laptop without the password got a
half-done driver install and an assert telling the owner to edit the vault by hand.

**How to fix a finding.** Move the check before the first change. If the play can ask for the
value (a password, a key), ask for it there with `tasks/ask-and-save-secret.yml` instead
([vault-secret-by-hand](#vault-secret-by-hand)). A probe the check depends on may come first:
probes are not changes.

### vault-secret-by-hand

**What it is.** An `assert`, `fail` or skip (as in [setting-checked-late](#setting-checked-late))
that tests a secret, a setting whose name says password, passphrase, secret, token, psk,
`api_key`, `_key` or webhook, and whose message sends the person to make it by hand:
`ansible-vault`, `vault.bash`, `encrypt_string` or "vault-encrypt". Also a `blockinfile` or
`lineinfile` into `host_vars/` whose `block` or `line` puts in a secret as plain text, to be
vault-encrypted by hand afterwards. Run by `qa-ansible.bash`; proven against
`tests/fixtures/ansible-play-ux/`.

**Why it exists.** A consumer install's owner cannot be expected to run `ansible-vault edit`
because a play stopped. The play can ask instead, in plain words, and save the answer
vault-encrypted, so the next run never asks (the owner: "check for config/vault, create on
demand").

**How to fix a finding.** Ask for it, before the play changes anything, with the shared task
file, and drop the hand-edit message:

```yaml
- name: Ask for the MOK password when it is missing
  ansible.builtin.include_tasks: "{{ root_dir }}/tasks/ask-and-save-secret.yml"
  vars:
    secret_name: mok_password
    secret_label: MOK password
    secret_explain: What it is for, and where to get it, in plain words.
  when: mok_password is not defined
```

Its header lists the options: asking once for a pasted key (`secret_confirm: false`), an
optional value that an empty answer skips for this run (`secret_optional: true`), and length
bounds. A typing mistake is asked again, up to three times. A run with no keyboard fails with
the IaC route (`./vault.bash set <name>`). A secret another play creates is not asked for:
say which play to run first, without a hand edit (`play-unifi-firmware.yml` is the example).

### ansible-cli-without-chdir

**What it is.** A `command`, `shell` or `raw` task that runs an Ansible command-line tool
(`ansible`, `ansible-vault`, `ansible-playbook`, `ansible-galaxy`, ...) as a command, at the
start of the command or after a shell operator, `sudo`, `env` or assignments, by name or path,
without `chdir:` naming `{{ root_dir }}` and without a `cd "{{ root_dir }}"` before it. Every
module form is read (free-form, `cmd`, `argv`, `args:`). Run by `qa-ansible.bash`; proven
against `tests/fixtures/ansible-play-ux/`.

**Why it exists.** These tools find `ansible.cfg` in their working directory, and the
vault password file, inventory and roles path it names are relative to it. play-nvidia's
`ansible-vault encrypt_string` ran from the module's own directory, found no password file,
and failed, with `no_log` hiding why (2b074fb8a).

**How to fix a finding.** Add `chdir: "{{ root_dir }}"` to the task (in the module's mapping
or under `args:`).

### no-log-hides-failure

**What it is.** A task under `no_log` (its own, or a block's or the play's; a templated
`no_log` counts as on) that can fail on the machine, which is any module except `set_fact`,
`pause`, `debug` and `meta`, and is not a probe: `failed_when: false`, a `register:`, and a later
`fail` or `assert`, not itself under `no_log`, that reads the registered result; nor in a block
whose `rescue` has a `fail` or `assert` not under `no_log`. An `assert`
under `no_log` hides its own `fail_msg`. Handlers are read too. Run by `qa-ansible.bash`;
proven against `tests/fixtures/ansible-play-ux/`.

**Why it exists.** Ansible replaces the whole result of a `no_log` task, its error included,
with "the output has been hidden due to the fact that 'no_log: true' was specified". When
play-nvidia's vault-encrypt failed, that sentence was all the owner saw.

**How to fix a finding.** Keep `no_log` on a task that handles a secret, and make it a probe
whose failure a following task explains, printing only what holds no secret (the exit code,
the stderr of a command that read the secret on stdin, a module's `msg`):

```yaml
- name: Vault-encrypt the MOK password
  ansible.builtin.command:
    argv: [ansible-vault, encrypt_string, --stdin-name, mok_password]
    chdir: "{{ root_dir }}"
    stdin: "{{ mok_password_answer }}"
  register: mok_encrypted
  changed_when: false
  failed_when: false  # FAIL-FAST-OK: probe under no_log; the fail below gives the reason
  no_log: true

- name: Stop if the MOK password could not be vault-encrypted
  ansible.builtin.fail:
    msg: "ansible-vault could not encrypt it (exit {{ mok_encrypted.rc }}): {{ mok_encrypted.stderr }}"
  when: mok_encrypted.rc != 0
```

That probe works for a command, whose `rc` survives. Any other module (`copy`, `user`, ...)
reports failure only through its `failed` flag, which `failed_when: false` overwrites, so put
it in a block whose `rescue` fails readably, from `ansible_failed_result.msg`; a rescue that is
itself under `no_log` does not count:

```yaml
- name: Write the credentials file
  block:
    - name: Write it
      ansible.builtin.copy:
        content: "{{ vpn_password }}"
        dest: /home/{{ user_login }}/.config/vpn/.credentials
        mode: "0600"
      no_log: true
  rescue:
    - name: Stop because the credentials file could not be written
      ansible.builtin.fail:
        msg: "It could not be written: {{ ansible_failed_result.msg | default('no reason given') }}"
```

Where the task handles no secret (an `assert`, whose output names its expression and message
but never a value; a `blockinfile` of vault-encrypted text), drop `no_log` instead.

### probe-before-install

**What it is.** In a play, a `command` or `shell` probe (`failed_when: false`) whose program,
the first word of its command, a later `dnf`, `dnf5`, `package` or `yum` task installs by that
name, with no earlier task installing it. Run by `qa-ansible.bash`; proven against
`tests/fixtures/ansible-play-ux/`.

**Why it exists.** On a machine without the program the probe cannot run, and its
`failed_when: false` turns "not installed" into the probe's answer. play-displaylink probed
`mokutil --sb-state` before installing mokutil, so on a fresh install it read Secure Boot as
off and skipped the key enrolment the signed driver needs.

**How to fix a finding.** Install the program before the probe. For Secure Boot, include
`tasks/secure-boot-mok-password.yml`, which installs mokutil, probes, and asks for the MOK
password when it is needed and missing.

### module-built-for-running-kernel

**What it is.** A `command` or `shell` task that builds a kernel module or an initramfs for
the running kernel: `akmods` without `--kernels`, `dkms autoinstall`, `install` or `build`
without `-k`/`--kernelver`, or `dracut --force` without `--kver` (or `--regenerate-all`), or any
of them given the running kernel by `$(uname -r)` or `ansible_facts.kernel`. Each line of a shell
block is read, split at `&&`, `||` and `;`. Run by `qa-ansible.bash`; proven against
`tests/fixtures/ansible-play-ux/`.

**Why it exists.** The main playbook upgrades the system first, so the next boot runs a newer
kernel than the one running, and `kernel-devel` is installed for that newest kernel only. On a
fresh laptop install play-nvidia's `akmods --force` built for the running kernel, which has no
headers, and its module check found nothing (08ea913a5).

**How to fix a finding.** Name the kernel the next boot runs. `tasks/boot-kernel-version.yml`
reads it (`grubby --default-kernel`) and sets `boot_kernel_version`; pass it in the
environment, not templated into the shell line:

```yaml
- name: Rebuild the module for the boot kernel
  ansible.builtin.shell: |
    set -euo pipefail
    akmods --force --kernels "$KVER"
    dracut --force --kver "$KVER"
  environment:
    KVER: "{{ boot_kernel_version }}"
  changed_when: true
```

### command-always-changed

**What it is.** A `command`, `shell`, `raw`, `script` or `expect` task whose `changed_when`
is absent or the constant `true` (`yes`, `on`, quoted or not, a template of nothing else such
as `"{{ true }}"`, or a list of nothing else), in a play's tasks or a task
list, blocks opened. A `when` does not excuse it: a guard says when the command runs, not
whether that run changed anything. Not reported: any other `changed_when` (`false`, an
expression, a list, a template), a task with `creates` or `removes` (Ansible skips it, with no
change, once that path says the work is done), and a handler (it runs only after a change).
Run by `qa-ansible.bash`; proven against `tests/fixtures/ansible-command-always-changed/`.

**Why it exists.** Ansible cannot see what a command did, so such a task reports changed on
every run. A second run with nothing to do is never clean, and the recap hides the run that
did change something. Two host runs of play-ftp-camera in a row reported its
`systemd-tmpfiles --create`, `restorecon -R` and `nmcli connection modify` tasks changed with
nothing to change (issue #224). ansible-lint's `no-changed-when` is no defence here: no gate
runs ansible-lint, `.ansible-lint` only warns on it, and it passes `changed_when: true` and
any task with a `when`.

**How to fix a finding.** Decide changed from what was observed, never from a constant:

- A command that changes nothing (a query, a probe): `changed_when: false`.
- A command that says what it did: register it and key on its output; `restorecon -v`
  prints one `Relabeled` line per file it relabels.
- A command that says nothing: read the state first (a `stat`, a query command with
  `changed_when: false`), run the command only when the state is wrong, and key
  `changed_when` on that same check. The check must be of the state the command changes:
  a guard that only says the command can run (the profile exists) is no probe of what it
  sets (the profile's channel), and restating it is the constant again.
- A probe under `failed_when: false`: `changed_when: result.rc == 0`, since only there can
  a run that failed reach `changed_when`.
- A command that only makes or removes a path: `creates:` or `removes:` that path.

A finding whose right probe cannot be shown without running the command on a host is
referred to the owner, never suppressed or given a constant.

### read-skipped-in-check-mode

**What it is.** A `command`, `shell`, `raw`, `script` or `expect` task with a scalar
`register` and a literal-false `changed_when` (`false`, `no`, `off`, quoted or not), no
`check_mode: false` (its own, or the nearest enclosing block's), and a later task in the same
list that names the registered variable and does not test `ansible_check_mode`. Not reported:
a task whose `check_mode` is `false` or an expression, a register nothing later reads, and a
reader that tests `ansible_check_mode` itself. Run by `qa-ansible.bash`; proven against
`tests/fixtures/ansible-read-skipped-in-check-mode/`.

**Why it exists.** `ansible-playbook --check` skips a command task, and a skipped task's
registered result has no `stdout`. The reader then fails on empty text: `from_json` on empty
input, an `assert` on a missing field. A play with such a pair has no working `--check`
(issue #693: the ccy install failed at its agents-slice memory read, which blocked the laptop
install). Marking a read-only command `changed_when: false` says it changes nothing, yet
Ansible still will not run it under `--check`.

**How to fix a finding.** Read the command first. If it only reads (a query, a probe, a
version, a `find` that prints), add `check_mode: false`: it then runs under `--check` and the
reader sees a real result. If it can write anything (a file, a service, a container, a
tool's configuration such as the account `gh auth switch` makes active, a cache, a copy of a
key), it is not a read: leave it skipped under `--check` and guard every task that reads its
result with `when: not ansible_check_mode`, so the dry run changes nothing. Never add
`check_mode: false` to a command that can change anything, however its `changed_when` reads.

**What a `check_mode: false` read does under `--check`.** It runs for real, as the person
running the play: it reads what a normal run reads, secrets included (a shadow entry, a vault
password file, a token), and it takes as long as a normal run does (a poll for a module, a
wait for a controller). So `--check` of a play means a run as the owner with those present,
on a host where a read may report a not yet converged state and a later assert may then fail,
correctly. The package manager's own metadata cache is refreshed by a query such as
`dnf info`, as Ansible's own dnf module does under `--check`; no other cache or state file is.
The principle: a dry run writes nothing and must not fail or prompt for want of a secret.
Reading a secret the run already holds (the vault variables `ansible-playbook` decrypts at
its start, a token already on the host) is acceptable when nothing is written and no remote
state is changed; a task that needs a file the host may lack (`ansible-vault encrypt_string`
needs the vault password file) is skipped under `--check` and its readers guarded.

### write-into-uncreated-dir-in-check-mode

**What it is.** A `get_url`, `copy`, `template`, `unarchive` or `assemble` task whose `dest` is a
directory that an earlier task of the same list makes (`file` with `state: directory`), or a path
below it, with no guard (a `when` of its own, or of a block or play around it) that is either
the plain `not ansible_check_mode` or names `ansible_check_mode` together with the `register` of
that directory task, and no `check_mode: false`. A directory task with `check_mode: false` makes the directory for
real and is not counted. Paths are compared as written, ignoring the spaces inside `{{ }}` and a
trailing slash; a directory and a `dest` spelled differently (a variable against the path it
holds) are not matched, so the rule is a lower bound. Run by `qa-ansible.bash`; proven against
`tests/fixtures/ansible-write-into-uncreated-dir-in-check-mode/`.

**Why it exists.** `ansible-playbook --check` only simulates the task that makes the directory,
so on a host that lacks it the directory is still missing when the next task writes into it, and
the module fails for its missing destination (issue #694: the ccy release download into its
cache directory). The failure shows only on a first run, so a dry run on a converged host never
meets it.

**How to fix a finding.** Give the directory task a `register:` and skip the write only where
`--check` would leave the directory unmade: `when: not (ansible_check_mode and <register> is changed)`. Under `--check` a directory task reports changed exactly when it would make the
directory, which is exactly when the write would fail; on a converged host it reports ok, so the
write runs and previews its diff, which is most of what a dry run is for. In a normal run
`ansible_check_mode` is false and the register is never read. The item must read exactly as shown:
the rule matches by name (`ansible_check_mode` and the register in one item), so
`ansible_check_mode and <register> is not changed` would also pass it and is wrong. A write is paired
with the innermost directory task whose path it is, or is below: with `/a` and `/a/b` made, a write
below `/a/b` is guarded by the register of `/a/b` (making it also makes a missing `/a`), or by both.
Register names are `<file stem>_dir_l<line>`, unique across the tree. Guard each task that reads the
write's result or file the same way. Where the write's own source comes from a task `--check`
skips (a download, a build), the plain `when: not ansible_check_mode` is the right guard, and a
comment says that a clean `--check` then says nothing about it. Never give the directory task
`check_mode: false`: that makes a real directory in a dry run, and a dry run writes nothing.

### read-of-skipped-write-in-check-mode

**What it is.** A `copy` or `unarchive` with `remote_src: true` whose `src` is the `dest` of an
earlier task of the same list (`get_url`, `copy`, `template`, `unarchive` or `assemble`) that
has a `when` naming `ansible_check_mode`, or a path below it, when the reader has no such `when`
(its own, or a block's or play's around it) and no `check_mode: false`. Paths are compared as
written, as for [write-into-uncreated-dir-in-check-mode](#write-into-uncreated-dir-in-check-mode),
so the rule is a lower bound. Run by `qa-ansible.bash`; proven against
`tests/fixtures/ansible-read-of-skipped-write-in-check-mode/`.

**Why it exists.** A write skipped under `--check` leaves its file unmade, so a later task that
reads that file on the host finds it missing and the dry run fails (the same first-run failure
as the rule above, seen at the install that follows a skipped download or build).

**How to fix a finding.** Skip the reader too, with `when: not ansible_check_mode`. Never give the
write `check_mode: false`: a dry run writes nothing.

**The repository shape.** The rule also reports a `dnf`, `dnf5`, `yum` or `package` install (not a
removal, not the upgrade of `"*"`, not an install of `.rpm` files or URLs alone) that comes after a
task of the same list that adds a package repository: a `yum_repository` or `copr` task not
removing one, a release package (`*-release*.rpm`) installed by its file or URL, a file written
into `/etc/yum.repos.d/`, or a command running `dnf config-manager addrepo` or `dnf copr enable`,
or creating a file in `/etc/yum.repos.d/`. `--check` only simulates that task, so the dry run's
dnf cannot find a package from the repository (issue #694's class; play-nvidia's `cuda-toolkit`
failed this way). Which repository a package comes from cannot be read from the play, so every
later install is paired with the repository task; the guard costs nothing where the repository
is already there, because the repository task then reports ok. A command that adds a repository
some other way (`config-manager setopt`) is not recognised, so this shape is a lower bound too.
Fix: give the repository task a `register:` and add
`when: not (ansible_check_mode and <register> is changed)` to the install, naming every
repository task before it in that one item (`(a is changed or b is changed)`). Where the
repository task is a command with no `creates`, `--check` skips it and its register is never
changed, so use the plain `when: not ansible_check_mode`. An install of a distribution package
can instead be moved before the repository task, which keeps its dry-run preview.

### dracut-into-boot

**What it is.** A `command`, `shell` or `raw` task that runs dracut (the first word of a
command, after `sudo`, `exec`, `env` or `VAR=value`) whose first positional argument, the output
image, is missing or under `/boot` (`--regenerate-all` included). Options that take a value are
skipped with it; an option the rule does not know is read as a flag, so the rule is a lower
bound. Run by `qa-ansible.bash`; proven against `tests/fixtures/ansible-dracut-into-boot/`.

**Why it exists.** dracut with no output image rewrites `/boot/initramfs-<kver>.img` in place:
nothing checks that `/boot` holds the new image beside the old one, and a write that fails part
way leaves the next boot's image damaged (Plan 00297, L2: play-nvidia's akmods fallback did
this on a laptop whose `/boot` had 143M free).

**How to fix a finding.** Build into a temporary file outside `/boot`, check `/boot`'s free
space against that image's size, copy it into `/boot` under a temporary name, check the copy and
rename it over the image within `/boot`, removing both temporaries on every path:
`tasks/nvidia-boot-image.yml` does this, and a play that needs the next boot's image rebuilt
includes it.

### deployed-command-verb-unchecked

**What it is.** Any verb or flag of a command another run installed, with nothing checking the
installed copy has it. A `command`, `shell` or `raw` task that runs a command some task of the
scanned files installs (a `build-go-command.yml` or `ccy-release-command.yml` import, by its
`*command_dest` variable, a `copy`, `template`, `get_url` or `file` link into a `bin` or
`libexec` directory, or a `copy`, `template`, `synchronize` or `get_url` of one file into one,
whose dest is the directory itself or ends in `/` inside one (the file takes its src's base
name, or the base name of the `get_url`'s url path), one per item of its loop when the dest or
src names the item (`loop`, `with_items` or `with_list` over a literal list or a YAML list
variable, or `with_fileglob` or a `lookup('fileglob', …)`/`query('fileglob', …)` of one quoted pattern
over the repository's regular files it matches, its directory searched for as a relative src
is below, its last part matched as Python's glob matches it for Ansible (`*`, `?` and `[…]`
never match a name starting with a dot unless the part starts with one, and `[!…]` is the
negation); the item as `{{ item }}`, `{{ item.<key> }}` or `{{ item | basename }}`, or by the
name its `loop_control.loop_var` gives it), each file or symlink of a repository directory that a `copy` or `synchronize` puts
into one (src `{{ root_dir }}/<dir>/`, or a relative src searched for as Ansible searches:
beside the file, its parent or each play that imports or includes it, directly or under
`files/`; the src read through the variables each run sets, and once per item of a loop when
it names `{{ item }}`; a directory it cannot place or read is itself a finding, since the
commands it installs are then not known; one whose src is still a template after that is left
out, below), or each member an `unarchive` into one
includes, by its base name), with an argument other than `--help`, `-h` or `--version`, where the copy
it meets may come from another run: no install of that command earlier in the same file or in
a task file it imports or includes before the call (directly, or through that file's own
imports and includes, up to eight deep: play, `tasks/a.yml`, `tasks/b.yml` installs), and, for a
task file, the file that imports or includes it in some run does not install the command before
that import in the same way, nor does that file's own importer in that run, up to the play. An earlier install counts only when it runs under every `--tags` selection that runs
the call, judged on the tags each task carries and inherits from its blocks and play: an
install tagged `never` covers only a call tagged `never` too; otherwise an install tagged
`always` covers every call; a call tagged `never` (which `--tags never` runs) needs an install
tagged `never`; an untagged call (which `--tags untagged` runs) needs an install that is
untagged too, or tagged `always`; and any other install covers a call whose every tag but
`never` it carries. A task an `import_tasks` brings in carries the import's tags; an
`include_tasks` is a gate of its own, and its tasks carry only the tags of its `apply`; an
install several imports away carries the tags of every import on the chain. So a
call tagged `[never, T]` after an install tagged only `X` is reported: `--tags T` runs the
call and skips the install. The `never` selection is judged, but none of the fixes this rule
led to in the tree was made for it: the nine calls the `untagged` selection added were all
untagged calls. The command is matched by file name, after `sudo`, `exec`, `env`, `VAR=value` or an
interpreter, and through a variable. A file's variables are those it sets (`vars`,
`set_fact`), then those of the files its plays' `vars_files` load, then the lists and scalars
the files that import or include it set for it, through every importer up to the play (in the import's
own `vars`, or the importing file's variables), then those of the repository's files of
variables (`vars/`, `group_vars`). An install's `dest`, a directory copy's `src` and its
`remote_src` are read through them, and so are a call's command, the list variables of its
`argv`, and the `--help` read and asserts that check it. Each run that reaches a file has its
own variables: a loop over a list, or a `dest`, only some importers set installs in their runs
alone, so it covers a call only where every run that reaches the call makes it; and a call is
judged once per run that reaches its file, through that run's variables, and reported when any
run leaves it unchecked. An `argv` may be a YAML list or a
template of Jinja list literals, joined with `+` or picked by a conditional
(`"{{ [tc_admin_link, 'units', 'print'] + ([] if x else ['--no-container-start']) }}"`): each
argv a conditional can pick is judged as a call of its own (`[t, 'status'] if c else [t, 'list']`
is two calls, `t status` and `t list`), whose first element names the command
(`'/home/' ~ user_login ~ '/.local/bin/ccy-sessions'` is `ccy-sessions`) and whose every
element is a word. A name that is a whole term of the sum
is a list variable, read through the run's variables (a YAML list, or a template that is a
list, `"{{ ['--yes'] if apply else [] }}"`): each list it can be is a call of its own.
A word that is or holds a template is judged as each text the template can be: a variable is
read through the task's own `vars`, its blocks' and play's, and the run's variables, a string
literal is its text, a conditional is each of its branches, and parts joined with `~` are
joined. So `argv: [tool, "{{ verb }}"]` with `vars: {verb: scan}` is `tool scan`, and
`"{{ 'apply' if go | bool else 'check' }}"` is two calls, `tool apply` and `tool check`. Every
choice is judged with every choice of the call's other words; a call, or an install's dest and
src, that can be more than 1024 different texts is a finding that says so, never read in part.
An `argv` whose command nothing installs is not reported for its arguments; a command line, or a
command's own name, past 1024 is reported whatever it runs, since the command is then not read.
A word that names a
loop's item (`{{ item }}`, `{{ item.<key> }}`, `{{ item | basename }}`, or the name its
`loop_control.loop_var` gives it) is read once per item of the loop that gives that name: the
task's own, then that of each `include_tasks` that brings its file in, the nearest first, so
inside a loop with a `loop_var` of its own `{{ item }}` is the include's item. An install's
dest and src are read the same way. A call's loop is read when it is `loop`, `with_items` or `with_list` over a literal list, a YAML
list variable of the run's, a Jinja list literal (`"{{ ['scan', 'reap'] }}"`, each list a
conditional can pick) or a variable of the run's holding one, or `dict2items` over a literal
dict (`"{{ {'a': 'scan'} | dict2items }}"`, as `{{ item.key }}` and `{{ item.value }}`), or a
`with_fileglob` or fileglob lookup loop, each file it finds as on the install side (a
directory it cannot read is a finding).
`argv: [tool, "{{ item }}"]` over `[scan, reap]` is two calls, `tool scan` and `tool reap`,
each judged and checked on its own. An item's own text is read as a word's is, so
`loop: ["{{ verb }}"]` and `loop: "{{ [verb] }}"` are judged through the variable. A word still
a template after that is a value, not a verb (below). Not reported when the call is checked:
the command's `--help` is read earlier into a register (naming the command as the call does or
through one of the run's variables), and `assert` or `fail` tasks that test
that register and name a `play-<name>.yml` cover the call's first argument and every later flag
(a word that is no flag, after the first, is a value and is not judged); an `assert` or `fail`
over a loop the gate reads (as a call's, above) checks each item it tests, the item put in for
its loop variable: `that: item in help.stdout`, or `"'{{ item }}' in help.stdout"`, over
`[scan, reap]` checks `scan` and `reap`. Or the call tolerates its own failure (`failed_when`) and a later `assert` or
`fail` tests its register and names the play. An `assert` or `fail` tests a register when its
test reads it directly or through a variable defined from it (in the task's own `vars`, its
blocks' or play's, or the run's variables), as the copy-look asserts of
`play-agent-bus-element.yml` and `play-teamchat-element.yml` do. Run by `qa-ansible.bash`; proven against
`tests/fixtures/ansible-deployed-command-verb-unchecked/`.

**Why it exists.** A play's call can be newer than the command on the host: the command was
installed by another play, last run at an older commit, before the verb existed. The call then
fails with the command's own usage error (issue #709: `update-only: takes no arguments but --tidy or --boot-floor, got "--newest-kernel"`, rc 64), which does not say what to do.
Every verb is judged, not only one a later commit added: the play cannot know which copy it
meets, so each verb couples it to an installed copy of unknown age, and a verb as old as the
command fails the same way on a copy from a release that renamed or dropped it.

**What it leaves out, and why.**

- A call after an install of the same command earlier in the same run (in the same file, in a
  task file imported before the call, directly or through its own imports, or, in each run that
  reaches the call's task file, before that run's import of it, or of each file that imports
  it, up the run's importer chain to the play), under
  every `--tags` selection that runs the call: the copy the call meets is the one the same run
  installed from the same commit, so it cannot predate the verb.

- A command's `--help`, `-h` or `--version`: they ask the command about itself, and are no verb
  a release adds or renames.

Each form below is kept as a record in the fixture tree, marked `# LEFT-OUT:`.

- An install behind a `when:` the call does not share counts as done, though a host the `when:`
  skips meets an older copy: the hazard can arise there, and the rule cannot judge a condition.

- An install `--skip-tags` skips counts as done: the rule judges `--tags` selections only, so a
  call tagged `X` after an install tagged `[S, X]` is covered, though `--tags X --skip-tags S`
  runs the call alone.

- The tags an `import_playbook` gives are not read, nor those an importer gives an install and
  a call of one file. They reach both alike, so they cannot split a pair the rule pairs.

- A sub-verb (`seats list`): a word after the first that is no flag is a value, so only `seats`
  is judged, though `list` may be the newer part.

- A loop over a variable no run's variables hold (the installing file's, its importers' up to
  the play, the repository's): a `host_vars` list,
  which the gate does not read (`play-rclone.yml`'s per-mount helpers). The commands it
  installs are not known.

- A directory copy into a commands directory whose src is still a template other than
  `{{ root_dir }}` once the variables each run sets (the file's, its importers' up to the
  play, the repository's) and the items of a loop the gate reads (above) are read (a variable no scanned file or importer sets, a registered fact): its value exists only
  when the play runs, so the commands it installs are not known, and it is no finding either.
  The same holds for a copy whose `remote_src` is true once the run's variables are read,
  literal path or not: its src is on the managed host, which no file of the repository holds.
  A `remote_src` that is false, or still a template after the run's variables are read, is a
  repository copy, whose src is looked for as any other, never left out on doubt. A
  literal relative src, or one under `{{ root_dir }}`, that names no directory stays a finding,
  as Ansible fails on it too.

- `root_dir` is never substituted: it is read as the root of the scanned tree, so a play that
  set it to another folder would be read as if it named the root.

- An `unarchive` with no `include`: the archive's members are not known.

- A `get_url` into a commands directory whose url is still a template once the run's variables
  are read: the file's name is the server's (`Content-Disposition`) or the url's, and neither
  exists before the play runs. With a static url, the url path's base name is taken.

- A `with_fileglob` or fileglob lookup loop whose pattern is still a template other than
  `{{ root_dir }}` once the run's variables are read: the files it finds are known only when
  the play runs. A static pattern whose directory is in no searched place finds nothing, as it
  does for Ansible; one whose directory cannot be read is a finding.

- A flag counts as checked when an assert or fail naming the play contains it anywhere, so a
  bare `'--yes' in help.stdout` passes a copy where another verb's usage prints `--yes` but
  this verb predates it. Requiring the verb in the same asserted string would wrongly report
  correct asserts where a command prints its flags on lines below the verb (`ccy-sessions`
  does), so the choice is left to the owner. Meanwhile, assert a flag with its verb where its
  usage prints them on one line (below).

- An argv template with no static command name gives no call: one that is not Jinja list
  literals (`"{{ cmd_line | split(' ') }}"`), an unbalanced or unterminated one, or one whose
  first element's file name is still a template once it is read as a word is (above). Its
  argv is made only when the play runs. A command written with the very template an install's
  dest names it by is that install's command, and is judged; the two are one command to the
  rule even where the variable differs between their plays when they run.

- An argument still a template once it is read as a word is (above) is a value, not a verb, so
  it is not judged: a variable no scanned file or importer sets, a registered fact, or the
  result of a filter, a lookup or a test (`{{ verb | default('scan') }}`). Its text exists only
  when the play runs.

- An argument that names an item of a loop over such a value (a variable no scanned file or
  importer sets, a registered fact, a filter's result) is a value too: the items, and so the
  verbs, exist only when the play runs.

- Four call forms are not read, left to the owner in issue #716 (the DBF report, referral 4): a command behind `sudo` or `env` with options (`sudo -u root tool verb`), behind
  a wrapper command (`timeout 30 tool verb`, `nice`, `setsid`, `flock`, `runuser`, `xargs`),
  after a shell keyword (`if tool verb; then`, `!`, `while`), and in a play's `handlers:`. Each
  is read with the option, wrapper or keyword as its command, or not at all, so it gives no
  call. None occurs before a command this repository deploys today; write such a call so the
  command comes first, or check it as a plain call would be.
  Six more call forms, found by the eighth review, are referred to the owner in issue #716 as
  well: a backquoted command (`` x=`tool verb` ``), a command line given to `bash -c` (read as a
  call of `bash`), `command: "{{ item }}"` over a loop whose items are the command lines (the
  command word is the item, which only an argument is read through), a command given under
  `args: {cmd: …}`, an `ansible.builtin.expect` task's `command`, and a `pipe` lookup. Each
  runs the command with a verb but gives no call; none occurs in the tree today. Write such a
  call as a plain `command` or `shell` task with the command first, or check it as a plain call
  would be.

- An install made by a command task is no install the rule knows (`go build -o /usr/local/bin/x …`, `install -m 0755 files/x /usr/local/bin/x`), so a call of that command
  in another run is never judged: each tool's own argument grammar would have to be read to
  find the dest, and a wrong reading reports calls of commands nothing installs. Referred to
  the owner in issue #716; none occurs in the tree today (the repository's Go builds go through
  `tasks/build-go-command.yml`, which is read). Install a command with `copy`, `template` or
  that import instead.

A task file imported or included through a variable the rule cannot resolve errs the other
way: its install is not paired with the import, so a call after it is reported, though the
copy it meets may be the one the same run installed.

**How to fix a finding.** Before the first call that needs the verb, read `<command> --help`
(`changed_when: false`, `check_mode: false`, registered), then assert the verb and every flag
the call uses are in that register's output, failing
with "the installed `<command>` predates `<verb>`: run `play-<name>.yml` first" and that nothing
was written, as `tasks/nvidia-boot-image.yml` does for `update-only --newest-kernel`. Assert a
flag with its verb, as its usage line prints them (`old-range reown --plan FILE [--yes]`), never
the bare flag: another verb's usage may offer the same flag, and a copy that has that verb but
predates this one would pass (a left-out form, above). Where
the exit status is the answer, the `--boot-floor` pattern in `play-nvidia.yml` serves: tolerate the
failure, then assert the exit is one of the expected ones, naming the play that installs the
command. A call that can install the command first in the same run (an import of the install
before it) needs neither; where a tag skips the install, give the install, and every task it
depends on (a download, its checksum), the call's tags, so a tagged run installs a whole,
checked copy first.

### changed-when-on-success

**What it is.** A task of any module whose `changed_when` is true on every run in which the
task succeeded, so it reads as a decision but is the constant `true`: the plain constant; the
task's own result (its `register`) tested for success while failure is left to the default
(no `failed_when`, or one restating `rc != 0` or `failed`): `rc == 0` (a command module's),
`not r.failed`, `r is not failed`, `r is succeeded` (`success`, `successful`), `r.failed == false`; at any time, a command module's `r.rc is defined` and any module's `r is not skipped`
(`changed_when` is read only on a run); a template of one; an `or` with one as a side; an
`and`, or a list, of nothing else. `ignore_errors` does not excuse it: a run that succeeded is
still changed. Run by `qa-ansible.bash`; proven against
`tests/fixtures/ansible-changed-when-on-success/`.

**What it leaves out, and why each cannot carry the hazard.**

- A command task whose `changed_when` is the plain constant: not left undefended,
  [command-always-changed](#command-always-changed) reports it, so it is not reported twice.
- A command task with `creates` or `removes`: Ansible skips it, unchanged, once that path says
  the work is done, so it runs, and reports changed, only on a run that has work to do.
- A handler: it runs only on a run in which a task reported a change, so it never reports
  changed on a run that changed nothing.
- A task whose `failed_when` lets a failed command through (`failed_when: false`, or
  `rc not in [0, 2]`): a run whose command failed reaches `changed_when` as a success, so
  `rc == 0` or `not failed` is false on such a run and tells runs apart.
- A condition on another task's result: that result is read from the host on each run (a probe)
  or says whether an earlier task changed something, so it can be false on a converged run.
  Where it restates the task's own `when`, the task is skipped on a run whose probe says there
  is nothing to do and reports changed only on a run it acts; every such task in the repository
  was examined (issue #282). Such a restatement would carry the hazard only behind a guard that
  does not read the state the task changes (a fixed setting), which this rule cannot tell from
  a probe.

**Why it exists.** Such a task reports changed on every successful run, so a second run with
nothing to do is never clean and the recap hides the run that did change something.
play-claude-devtools' image build said `git_clone.changed or image_build.rc == 0`, changed on
every run whether the build made a new image or was a full cache hit (issue #282).
[command-always-changed](#command-always-changed) caught only the literal constant.

**How to fix a finding.** Decide changed from what the task observed, as for
[command-always-changed](#command-always-changed): its output, or a state read before it
(an image build compares the image id before and after, as `tasks/claude-yolo-image.yml`
does); for a task that runs only when a probe says there is work, key `changed_when` on that
same probe; `changed_when: false` for a task that changes nothing.

### scratch-always-changed

**What it is.** A task whose only effect is on a scratch directory and whose `changed_when` is
absent or the constant `true`: an `ansible.builtin.tempfile` task, and a task of a module that
writes a path (`file`, `copy`, `template`, `get_url`, `unarchive`, `lineinfile`, `blockinfile`,
`replace`, `uri`, `git`, `archive`, `synchronize`) whose `path` or `dest` names a scratch
name. The scratch names are each tempfile task's `register`, then every `vars` entry (of a
play, a block, a task, an import or include) and `set_fact` key whose value names one, to a
fixed point over every file judged together, so a path handed to a task file through `vars`
is followed into it. A `when` does not excuse it. Command modules are
[command-always-changed](#command-always-changed)'s. Run by `qa-ansible.bash`; proven against
`tests/fixtures/ansible-scratch-always-changed/`.

**Why it exists.** A tempfile is new on every run, so making it, making a directory in it,
downloading into it and removing it each report changed every time. The play then reports
changes on a converged machine, and the recap that is never clean hides the run that did
change something. play-teamchat's controller build directory gave three changed tasks on
every pass (issue #247).

**How to fix a finding.** `changed_when: false`: the scratch is gone when the play ends, and the
task that installs from it (a `copy` to its real destination) reports the host's change. A
task whose `dest` is the real destination is not scratch and is not reported.

### pipx-name-not-canonical

**What it is.** A `community.general.pipx` or `pipx_info` task whose `name`, with any extras,
version specifier, marker or URL removed and its `suffix` joined on, is not the package's
canonical name: lower case, each run of `-`, `_` and `.` one `-`. A literal name is judged,
and a name that reads the loop item (`{{ item }}`, `{{ item.pkg }}`) once per item of a
literal `loop`, `with_items` or `with_list`; any other template is not resolved. Run by
`qa-ansible.bash`; proven against `tests/fixtures/ansible-pipx-name-not-canonical/`.

**Why it exists.** pipx keys each venv by the canonical name, and the module filters
`pipx list --json` by the name exactly as written, so a name in any other form never matches.
The module sees no app: `install`, `present` and `latest` reinstall it and report changed on
every run, `absent` removes nothing, and `pipx_info` returns nothing. play-python's Hugging Face
CLI task (`name: huggingface_hub`, `state: latest`) changed on every pass with the version
unchanged (issue #338). `state: latest` itself is not the cause: with a name the module finds,
it reports changed only when the upgrade changed the app's version, pin or injected packages.

**How to fix a finding.** Write the name in its canonical form, the one the message prints
(`huggingface-hub`); pipx resolves it to the same package, and the task keeps its state.

### container-removed-by-name

**What it is.** A task that removes a container, image or volume by a name the file writes, with
no evidence in its `when:` (or an enclosing block's) that this repository made it. Read are
`podman`, `docker`, `nerdctl` and `toolbox` `rm` and `rmi`, with their `container`, `image` and
`volume` forms, `podman pod rm`, `distrobox rm`, and the podman and docker container, image,
volume and pod modules with `state: absent`; in a command, an argv list or a script, of a task or a
handler. A name is one the file writes when it is a literal, an item of a literal loop, or a
variable the play, a block or the task sets to a literal. Evidence is a condition that reads a
label's value (`info.containers[0].Config.Labels[...]`), what an earlier `stat` of the file found
(`old.stat.exists`), or what an earlier question for a label printed (`ours.stdout`). That the
earlier task succeeded is no evidence: a `stat` of a missing file succeeds too. A removal of every
one there is (`--all`) with no label filter is always a finding. Run by `qa-ansible.bash`; proven
against `tests/fixtures/ansible-container-removed-by-name/`.

**Why it exists.** Root problem: a name was taken as proof of who made a thing. play-claude-yolo
removed any distrobox container called `playwright-tests`, with `--force`, on every host it ran
on, to clean up after a retired tool; a person's own container of that name went with it (issue
#786). What stops it coming back: this rule refuses the next one in every play and task file.

**How to fix a finding.** Give what a play makes a label, and remove by it (`podman ps -aq --filter label=...`). For something an old install made without one, gate the removal on a `stat`
of a file only that install wrote, before the play removes the file. With neither, do not remove
it: say in the play's documentation what may be left over.

**What it cannot see.** Whether the file a `stat` names is really the install's own, whether the
condition is the right way round, a name a run works out, and a removal in a script the play
installs or in a script bash cannot parse. Nor the `prune` verbs and modules, which pick what to
remove by whether it is in use, not by a name, nor `compose down`, which removes what its own
compose file made and labelled. Nor these three (follow-up in issue #786): a condition true for an
empty answer too, such as `ours.stdout is defined`, which counts as a read; a name taken from every
container at run time (`podman rm -f $(podman ps -aq)`, `podman ps -aq | xargs podman rm`), which
removes what `--all` removes; and a label or an answer read of a task other than the one that asked
about this container, since the condition's text is not tied to the task. Review reads those.

### remote-dir-copy

**What it is.** An `ansible.builtin.copy` task with `remote_src: true` that copies a directory:
a `src` ending in `/`, or any `directory_mode`, which only a tree copy applies. Whatever its
`mode` says, unless a later task of the same file is the fix below, as that section limits it. A `src` naming a directory
with neither cannot be told from a file by reading the task, so the rule cannot see it. Run by
`qa-ansible.bash`; proven against `tests/fixtures/ansible-remote-dir-copy/`.

**Why it exists.** No ansible-core release lets such a task's `mode` set the copied files.
Before 2.21 the `mode` is applied to the tree's directories as well as its files, and
`directory_mode` reaches only the directories the copy creates. A mode without the owner execute
bit left the claude-yolo build context's `supervisor-plugins/` and `plugins/` at `0644`, the
image build failed at their `COPY`, and ccy could not launch (issue #619). Upstream changed this
in ansible-core 2.21 (ansible/ansible#86184): from 2.21 each file keeps its source's mode, and
the `mode` reaches only the destination directory. The release tree those directories come from
was unpacked under the login user's umask `0077`, so its files were `0600`. The copied
`supervisor-plugins/ccy_lifecycle.py` was root `0600`, rootless podman could not read it, and the
image build failed again, with the symbolic mode issue #619 recommended. Fedora 44 ships 2.20 and
the self-update cycle runs the distro's ansible-core, so hosts run both kinds of release.

**How to fix a finding.** Follow the copy with an `ansible.builtin.file` task on its
destination (`path`, `dest` or `name`) with `recurse: true` and the mode, such as
`mode: "u=rwX,go=rX"`: every file and directory under it gets that mode on every release, and a
directory a run before the fix left `0700` is repaired. A copy of each file on its own is not
the fix: without a `dest` ending in `/` the copy module creates no parent directory and applies
no `directory_mode`. `tasks/claude-yolo-image.yml` is the example.

The file task counts as the fix only when it leaves the hazard nowhere (issue #653):

- **Its mode opens the tree to others.** Worked out on a file at `0600` and a directory at
  `0700`, the mode lets others read the file and enter the directory. `0700`, `u=rwX,go=` and
  `0644` (directories others cannot enter) do not. A templated mode (`"{{ var }}"`) does not
  either: it may resolve to anything, `preserve` included.
- **It runs on every run that runs the copy.** Each `when`, `loop`, `delegate_to`, `check_mode`,
  `run_once` (the first host only) or play `hosts` it has, its own or inherited from a block or play, must be one the copy has
  too. Its tags, own and inherited, must be exactly the copy's: `--tags` skips a task without
  the named tag, and `--skip-tags` skips one with it. It must not be in a `rescue`, which runs
  only when its block fails; an `always` section is fine.
- **Its failure stops the run.** No `ignore_errors` or `ignore_unreachable` (its own or a
  block's) and no
  `failed_when`, which decides failure in place of the module: a repair that failed would leave
  the tree at its source's modes with the run green.

Put the file task right after the copy, with the copy's tags and conditions, or in the same
block as the copy.

### probe-failure-permits

**What it is.** A task that stops, removes or resets live state, whose `when:` (its own or an
enclosing block's, inline or one item of a list) lets a failed probe through: a top-level `or`
with a failure test on the probe, or a fact a `set_fact` derived from such an `or`, needed
true. A failure test: `r.rc` above zero (`!= 0`, `> 0`, `>= 1`), equal to a non-zero code
(`== 1`), not in `[0]`, any of these with the zero on the left (`0 != r.rc`), `not r.rc == 0`,
each with `r.rc` piped through `int`, `bool` or `default(n)`; `r is failed`/`failure`;
`r.failed` (piped to `bool` or compared with `true` as well); `r is not`, or `not r is`,
`succeeded`/`success`/`successful`. `r` is a probe: registered by a task with
`failed_when: false` or `ignore_errors: true`, in the same file or, for a register the file
never sets, in any file the scan reads. Live state: a command or shell that stops, kills,
restarts, removes, prunes or resets anything of a container engine (podman, docker, nerdctl,
their compose; containers, pods, volumes, images, networks, machines, secrets; `system migrate`/`reset`/`prune`); signals a process (`pkill`, `killall`, `kill`, not `kill -0` or `-s 0`, which only ask, nor
`kill -l`/`-L`, which list); stops,
kills, restarts, disables, masks or isolates a unit with `systemctl`, or reboots or powers off
through it; destroys, undefines, shuts down or resets a libvirt domain (`virsh`); stops,
deletes or restarts an LXC container (`lxc`, `incus`, `lxc-stop`, `lxc-destroy`); removes or
stops a distrobox or toolbox container (`distrobox-stop`, `distrobox-rm` too); or has, as the command word of any simple command of its
script, `reboot`, `shutdown`, `poweroff` or `halt`, or an `rm`, a `find -delete`/`-exec rm` or
an `xargs rm` of a path that is not the play's own temporary file (under `/tmp/` or `/var/tmp/`,
or a variable or Jinja expression named `tmp…`, with no `..` segment, no brace list or range, and no
parameter modifier but a default that is itself temporary, as in `${TMPDIR:-/tmp}`). The script
is parsed as bash (`mvdan.cc/sh`), each Jinja expression made a word and each statement or comment
tag a space first; an `argv` list is judged as given, with no shell. Every simple command counts,
wherever it sits (a list, pipeline, block, loop, condition or substitution), and the tool verbs
above are matched on each simple command from its command word on, so a verb in a comment or a
quoted argument is not one; a tool's own options before its verb are dropped first (#668: the
options of podman, docker, nerdctl and their compose, `podman-compose`, `docker-compose`,
`systemctl`, `virsh`, `lxc`, `incus` and `toolbox`, each value-taking option with its value, so
`podman --remote stop`, `docker -H host stop`, `docker compose -f file down` and
`virsh -c uri destroy` are live; an option the rule does not know to take a value is read as a
flag; a short option's value may be attached, `-Hhost`, read as getopt reads a group), and
`kill`'s end-of-options marker is allowed before its operand (`kill -- pid`), as is a process
group's negative pid after it or after a signal (`kill -- -pgid`, `kill -TERM -pgid`); the
command word is taken by its base name, after assignments, shell
keywords and runners (`sudo`, `doas`, `env`, `nice`, `ionice`, `timeout`, `flock`, `stdbuf`,
`setsid`, `nohup`, `exec`, `command`, `builtin`, `time`, `taskset`, `chrt`, `nsenter`,
`systemd-run`, `pkexec`, `runuser`, `flatpak-spawn`) with their options, grouped short flags
included and read as getopt reads them (`sudo -uroot`; an `nsenter` namespace option's file is
attached, `-n/proc/1/ns/net`) (`runuser` without `-u` takes `su`'s arguments and is judged as `su`); the command
`xargs` or `find -exec` runs is judged as a simple command; a script handed
to a shell's `-c`, `su -c`, `flock -c`, `trap`, `eval`, `ssh` or `watch` is judged as a script, and so is the heredoc or here-string a shell or `ssh` reads on stdin. A shell reading its
script from a pipe or anything else the rule cannot see (`curl … | bash`) is live, and so is a
shell whose script is a substitution's output (#667): a script file or `.`/`source` operand
given by a process substitution (`bash <(curl …)`, `. <(curl …)`) or a whole `-c` script given
by a command substitution (`sh -c "$(curl …)"`). A command substitution as a script file
(`bash "$(command -v x)"`) names a path, so it is not live. A script bash
cannot parse is judged live (none of the 202 scripts given as text in `playbooks/` and `tasks/`,
handlers included, at the rule's introduction). Another interpreter reading stdin
(`curl … | python3 -`), a script file the rule does not read (`bash script.sh`), a substitution
handed to `eval`, `su -c`, `ssh`, `trap` or `watch` or embedded in a longer `-c` script (judging
these would also flag `eval "$(ssh-agent -s)"`), a command word given as a Jinja expression
(`{{ engine }} stop web`), and an `argv:` given as one Jinja expression (#669) are not yet judged. Handlers are judged as tasks are. A module task: a unit stopped, restarted or masked
(`systemd`, `systemd_service`, `service`); a container, pod, volume, image, network, kube play,
compose project or LXC container made absent, stopped, restarted (or killed, or frozen); a
libvirt domain destroyed, shut down or paused (`virt`); a `file` path made absent; any
`reboot`. Run by `qa-ansible.bash`; proven against `tests/fixtures/ansible-probe-failure-permits/`.

**Why it exists.** A probe that failed did not answer: the play does not know the state. An
`or` that puts its failure beside "found nothing" reads that non-answer as the safe one, so the
gated step runs exactly when the play knows least. `play-podman.yml` ran `podman system migrate`,
which stops every running rootless container, when `podman ps` had failed or listed nothing; a
`podman ps` broken after the dnf upgrade that runs before it would have taken down every agent
session on the host (issue #640).

**What it leaves out, and why each cannot carry the hazard.**

- A failure test standing alone, or in an `and`: the play acts on a failure it chose to act on,
  not on a failure read as "nothing found" (a repair, a `fail`, a diagnosis).
- A gated task that installs, starts or reports: on a failed probe it changes nothing that was
  running (`podman compose up -d` on a running service is a no-op).
- A package removal (`pipx`/`dnf` `state: absent`): a reinstallable install, no live state
  (`play-python.yml` removes a QA tool off its pin and installs it again in the next task).
- A register that is not a probe: its failure already stopped the play.
- `kill -0`, `systemctl unmask`, `daemon-reload` or `status`, and listings (`podman image ls`,
  `virsh list`): they ask, or undo a stop, and change nothing that runs. So does
  `command -v`/`-V`, which only asks where a command is.
- A heredoc written to a file (`cat > f <<EOF`): it is data until something runs the file.
- `rmdir`: it removes only an empty directory, which holds no state.
- An `rm` of the play's own temporary files (`/tmp/…`, `"$tmp/…"`, `{{ tmp_dir.path }}/…`): the
  play made them for its own run, and nothing that runs depends on them. `git rm`, `dnf rm`, and
  `rm` as a word inside a quoted string that no shell runs (`printf`, `echo`), are not an `rm`
  command. The temporary test is a naming convention: a variable named `tmp…` is trusted, and a
  scratch directory named otherwise (`work="$(mktemp -d)"`) is judged live.

**How to fix a finding.** Fail the play when the probe fails, naming its rc and stderr, and gate
the task on the probe having succeeded (`r.rc == 0 and ...`). If running the step on an unknown
state is ever wanted, make it an explicit opt-in variable that defaults to off, never the
default path.

### probe-exit-read-as-answer-shell

**What it is.** In a shell file, a shell template, or the bash a play runs or writes, an answer
read from an exit status that also means "I could not look". A finding names its form:

- `probe`: a probe's exit tested (`if systemctl is-active x`, `git show REV:PATH || ...`). The
  probes and which of their calls count are the table in `src-go/qa/internal/probeexit/table.go`.
- `pipe`: a producer piped into a filter whose exit is tested (`find ... | grep -q x`).
- `value`: any command's failure turned into a negative value or answer (`x=$(cmd) || x=""`,
  `cmd || continue`, `cmd || say "not installed"`).
- `capture`: a captured probe or pipeline whose failure is lost.
- `function`: a probe's exit returned as a function's own answer.

A site where every non-zero status ends the run is not a finding. Python has the same rule in
`.semgrep/probe-exit.yml` (`probe-exit-read-as-answer-python`), and Ansible tasks have
[probe-exit-read-as-answer](#probe-exit-read-as-answer). Run by `scripts/qa-probe-exit-rules.bash [PATH...]`, proven against `tests/fixtures/probe-exit-shell/`. No gate runs it yet: see
[Gates waiting on a sweep](#gates-waiting-on-a-sweep-red-until-swept).

**Why it exists.** The reason is the one under
[probe-exit-read-as-answer](#probe-exit-read-as-answer): when the probe could not run, the script
skips, removes or changes something on a reading nobody made (issue #719).

**How to fix a finding.** The first of these that fits:

- Ask in a way whose failure is separate from "no": `git ls-tree REV -- PATH`, `git ls-files`,
  `git tag --list` and `git config --default ''` print nothing and exit 0 for "not there".
- Let the failure stop the script: `x=$(cmd)` alone under `set -e`, then test `$x`.
- Name the probe's own "no" code with `probe_ok` or `probe_capture` from `scripts/lib/probe.bash`,
  as the condition of an `if` whose body is the "yes" side: any other status stops the script.
  With "no" on the failing side (`probe_ok ... || continue`) the helper's call is reported, as
  the rule does not know the helper's name.

**Never** add an exemption or drop a program from the table to clear a finding; that is the
owner's decision.

### probe-exit-read-as-answer

**What it is.** A probe (a `command`, `shell`, `raw` or `script` task with a `register` and
`failed_when: false` or `ignore_errors: true`) whose exit another task reads two ways: in its
`when`, `changed_when`, `failed_when` or `until`, an enclosing block's `when`, or a value a
`set_fact` sets, inline or one item of a list, anywhere in the expression; a loop's register
is read by index (`r.results[0].rc`). A two-way read: `r.rc` compared with
`0` (`== 0`, `!= 0`, `> 0`, `>= 1`, `< 1`, `<= 0`, either side, piped through `int`, `bool` or
`default`), `not r.rc == 0`, `r.failed`, `r is` or `is not` `failed`/`failure`/`succeeded`/
`success`/`successful`. Also reported: a probe whose `stdout` such a condition reads
(`'SecureBoot enabled' in r.stdout`) while no condition outside its own task reads its exit at
all, since a probe that could not run prints nothing and takes the empty output's answer. And
a probe whose own `changed_when` reads its exit two ways while the task has a `notify`, since
the handler then runs on that reading. The finding is on the probe's module line and names the line that reads it. Run by `qa-ansible.bash`; proven against
`tests/fixtures/ansible-probe-exit-read-as-answer/`.

**Why it exists.** A probe's exit is its answer only where nothing else exits the same way.
`rpm -q` exits 1 for "not installed" and for its own errors, `grep` 2 for an unreadable file,
`systemctl is-active` non-zero for a bus it cannot reach, `gh auth status` 1 for a network
failure, and `sudo` or a missing program fail with codes of their own. A condition that takes
success for one answer and any failure for the other gives the negative answer whenever the
probe could not run, and the play skips, removes or changes something on a reading nobody made
(issue #719, the Ansible part; the Go twin is `project_exit_folded_to_absence`).

**What it leaves out, and why each cannot carry the hazard.**

- A probe whose exit a condition splits by an exact non-zero code (`r.rc == 1`) or a list
  (`r.rc in [0, 1]`, `not in`): the condition names the program's own answer code. Whether that
  code is one the carrier also produces (sudo's 1) needs the program's exit table, which the
  rule does not hold; this part of the class is left undefended (the Go rule's referral).
- A probe whose `stderr` a condition reads: the condition tests what the program said.
- A probe whose failure side a `fail` task's `when` (`r.rc != 0`, `r is failed`, `r.failed`)
  or whose success side an `assert`'s `that` (`r.rc == 0`) stops the play: no failure is read
  as an answer.
- A condition whose top-level `or` puts the failure beside a wanted text missing from stdout
  (`r.rc != 0 or '1.2.3' not in r.stdout`), or stdout compared unequal to it
  (`(r.stdout | trim) != 'tool version 1.2.3'`): every answer but the wanted one takes the same
  action, the one for "not the wanted version", which a failed probe also needs.
- A read in the probe's own task (`changed_when: r.rc == 0` of a best-effort step) that has no
  `notify`: only the task's own changed state is read, and no other task acts on it. The rule
  checks the `notify` itself. It does not check that no later task reads the task's changed
  state by another name (`r is changed`); none does in the tree. The register census below
  makes any new such read fail until a person classifies it.

**The register census holds what the rule leaves out.** `TestProbeCensusClassifiesEveryRegisterAndReadOfTheTree`
(`src-go/qa/ansible/probecensus_test.go`) lists every register in `playbooks/`, `tasks/`,
`vars/` and `environment/` (never `host_vars/`), its module and failure policy, and every read
of it outside its own task, in any YAML scalar or `files/**/*.j2` line. Each row must be
classified in `src-go/qa/ansible/testdata/probe-census.tsv`: `fixed` (in the class, with its
finding) or `out` (with a one-line reason). A new register, reader file or kind, or a changed
count, module or policy fails `go test ./ansible/` (in `src-go/qa`). The Go gate runs it in
every full run, and in a diff run when `src-go/qa` or any file the census reads changes (a
`walked` row of `scripts/qa-routing.tsv`, issue #737). Read the new rows, then classify them. `go test ./ansible/ -run TestProbeCensus -update-census` writes them with the
verdict `?`, which still fails. The census judges nothing itself. It keeps the parts this rule
does not judge (exact codes, custom `failed_when`, other modules, reads in another file) from
changing unread. A green census is not evidence that the search was saturated: its listing was
generated from the tree. For this class, a one-time cross-check that found nothing new, over a
population that was fully enumerated, is accepted as saturation, and the census then keeps it.

**Not yet judged** (in the class, kept in `beyond.yml`): a loop's result read as `item.rc`
through a loop over `r.results`, an rc read in a message template, the answer folded inside the
script itself
(`modinfo … || echo NONE`, `if ! ssh-add -l`), and a register only another file probes.

**The script form is slice 3's rule (issue #719).** The answer folded inside a script, where
no Ansible condition reads an exit, is the shell form of the class. Slice 3 builds a new shell
rule for it, and that rule's scope reaches shell embedded in plays: `shell:` and `command:`
blocks, and the scripts plays write through `template` or `copy` `content`, as well as shell
files. Its first cases are the ten instances found in plays, all fixed by hand in slice 2:
`play-github-cli-multi.yml`'s per-account `gh auth status` shell, its key audit
(`gh api | while` with no `pipefail`), its generated `git()` wrapper and
`__git_branch_default_impl`; `play-docker-overlay2-migration.yml`'s container counts and
`docker stop`; `play-nvidia.yml`'s `modinfo … || echo NONE`; `play-lastpass.yml`'s
`lpass-status`; `play-git-configure-and-tools.yml`'s `ssh-add -l` prompt; and
`play-virtualbox-windows-vm-setup.yml`'s `VBoxManage list vms | grep -q`.

**How to fix a finding.** Split the exit by the program's own documented codes and fail on the
rest (`failed_when: r.rc not in [0, 1]`, then `when: r.rc == 1` for grep's no match), or read
what the program printed and fail on an answer it did not give (`systemctl is-active` prints its
state; `failed_when` on a state it does not name). Never answer from "it failed".

### policy-unit-by-side-effect

**What it is.** A policy unit is one Fedora's vendor preset (`90-default.preset` of
`fedora-release`) enables at install, and whose start filters, opens or exposes the host's
network, lets another machine act on the host, or sets a host-wide access, audit, memory, power
or update policy. They, and the packages that bring them, are the table
`src-go/qa/ansible/policyunits.tsv`: firewalld, sshd, avahi-daemon, pluto, sssd, auditd, tuned,
tuned-ppd, power-profiles-daemon, thermald, intel_lpmd, bluetooth, pmcd, docker,
dnssec-triggerd, virtnetworkd (libvirt's autostarting `default` NAT network), waydroid-container,
ksm and ksmtuned, snapd, the Xen host daemons, cloud-init's units, and the guest agents
(qemu-guest-agent, vmtoolsd and vgauthd, vboxservice, waagent, google-guest-agent and its script
runners), with audit-rules, which loads the audit rules, plasma-setup, which creates an account
at first boot, and uresourced, which sets the session's resource allocation. A package row is
each unit's own package and every Fedora 44 package that requires it. The comps groups and
environments whose mandatory or default members include such a package are a second table,
`src-go/qa/ansible/policygroups.tsv`: a task's `@group` or `@^environment` stands for those
members, less the ones its `exclude` names.

A file owns a policy unit only where `src-go/qa/ansible/policyowners.tsv` records it: one row
per file and unit, citing where the owner's decision that this file turns that policy on is
recorded. **A row cites a recorded owner decision, never an agent's judgement or agent-written
text**: a row stops the rule reporting that unit in that file, so it must show that the hazard,
a policy turned on without its owner having chosen it, cannot arise there. An agent that needs a
row and finds no such record refers it, with its reason, to the owner. The table is also the
listing of every exception the rule makes; its one row, play-docker's, cites the owner's approval
of rootful Docker installed and enabled by that play (Plan 033's Approach C, approved on
2026-04-21, with Decision 2 enabling `docker.service` and `docker.socket`).
The rule reports, in a file not recorded as owning the unit:

- a package task (`dnf`, `dnf5`, `package`, `yum`, in any state but `absent` or `removed`) that
  names, by `name` or its alias `pkg`, a package or group of the tables;
- a `systemd`, `systemd_service`, `service` or `sysvinit` task, a handler included, that starts, restarts,
  reloads or enables a policy unit, named by `name` or its aliases `unit` and `service`, with or
  without `.service` or `.socket` (`reloaded` starts a stopped unit; a `state` or `enabled` that
  is a template counts as starting);
- a `copy` or `template` task writing a unit, or a drop-in (a `.conf` under a unit's `.d/`
  directory), with a setting that names a policy unit and starts or enables it: `Wants=`,
  `Requires=`, `BindsTo=` or `Upholds=` (with the unit), `OnFailure=` or `OnSuccess=` (when it
  ends), a timer's or path unit's `Unit=` (when it fires), or `[Install]`'s `Also=` (when it is
  enabled), with or without spaces around the `=`. It is read from the task's `content`, or from
  the repository file its `src` names under `{{ root_dir }}/` (any unit type, a `.j2` template
  of one, or a drop-in at any depth; a unit file that cannot be read is reported). Such a unit
  turns the policy unit on whatever that unit's own boot state. `After=`, `PartOf=` and
  `Requisite=` start nothing;
- a `file` task with `state: link` whose `dest` is in a `.wants/`, `.requires/` or `.upholds/`
  directory and named for a policy unit: the link `systemctl enable` writes.

It also reports a file recorded as owning a unit whose `enabled` or `masked` no unit task of it
sets: the owning file decides the boot state. A literal name is judged, and one that reads the
loop item (`{{ item }}`, `{{ item.key }}` or `{{ item['key'] }}`), once per item of a literal
loop list: a package name, a unit task's name, an enable link's `dest` and a unit file's `src`
or `content` alike; every item's `enabled` or `masked` counts as the file deciding that unit.
Run by `qa-ansible.bash`; proven against `tests/fixtures/ansible-policy-unit-by-side-effect/`.

**Why it exists.** Installing or starting such a unit turns a host-wide policy on, and the
preset keeps it on at every boot. `play-vpn.yml` installed firewalld for one openvpn rule, and
`play-lxc-install-config.yml` started it for one zone bind, so a host that had no firewall came
up behind firewalld's default zone, its inbound ports filtered, without anyone choosing that
(issue #641). Neither a task that sets the unit's state nor a play's own claim shows that the
play's purpose is the policy; only the owner's record does.

**What it leaves out, because the hazard cannot arise there.**

- A unit the preset does not enable (`nftables.service`, from the `nftables` package that
  supplies the `nft` tool; `virtproxyd-tcp.socket`; `cups-browsed`): installing it starts
  nothing.
- A preset-enabled unit that listens on no network, lets no other machine act on the host and
  sets no host-wide policy: the base system's own (systemd-resolved, systemd-oomd, dbus,
  NetworkManager and its dispatcher, ModemManager, which brings up only a connection someone
  configured, chronyd, which serves no clients unless an `allow` line is added, polkit,
  accounts-daemon, udisks2, upower, rtkit, switcheroo-control, authselect and fips overlays,
  restorecond, the ostree and rpmdb units); local services (crond, atd, `cups.socket` and
  `cups.path` on the local socket, rsyslog and syslog-ng with no network input configured,
  uuidd, gpm, pcscd, lircd, `gpsd.socket` on the local socket, `sssd-kcm.socket`, irqbalance,
  lm_sensors, mcelog, smartd, rngd, sysstat, abrt, whose reports stay on the host unless
  reporting is turned on, pmlogger and pmie, which log locally, spice-vdagentd, which acts only
  on its session's clipboard and display); storage and hardware units (lvm2, dm-event,
  multipathd, mdmonitor, raid-check, stratisd, the iscsi initiator, which connects out to
  configured targets only, libstoragemgmt, ipmi, opal-prd, dkms, akmods); libvirt's unix-socket
  daemons (virtqemud and the other driver sockets, reachable only through local sockets, with
  no TCP listener in the preset); timers and one-shot units over the host's own files
  (dnf-makecache, fstrim, logrotate, plocate, unbound-anchor, which refreshes only the DNSSEC
  trust anchor file, certbot-renew, which renews only certificates someone issued, sa-update,
  x509watch, rpm-ostree-countme, rootfs-resize, readonly-root, import-state, livesys on live
  media); nmstate, which applies only the state files someone placed in `/etc/nmstate`, none
  by default; and Intel SGX's aesmd, qgs and mpa_registration, which serve local sockets.
- The preset's other enabled units: drbdlinksclean (drbdlinks) and x2gocleansessions
  (x2goserver), one-shot clean-ups of their own leftovers at boot (X2Go's access path is sshd,
  which is in the table); gpio-manager (libgpiod-manager), a local D-Bus service, and
  kata-osbuilder-generate (kata-containers), a local image build; selinux-autorelabel-mark
  (policycoreutils), which marks a relabel to the SELinux policy already chosen;
  kernel-bootcfg-boot-successful, which only confirms the boot entry already in use;
  clevis-luks-askpass.path (clevis-systemd), which answers an unlock prompt only from a binding
  someone made; nfs-client.target, which serves nothing and mounts only what someone
  configured; flatpak-add-fedora-repos (flatpak), which adds only Fedora's own Flatpak remote,
  signed by the key the host already trusts; cpi and device_cio_free, s390x only; and dbxtool
  and timedatex, which Fedora 44 does not package, so no task can install them. The packages
  named were checked in Fedora 44's metadata; kernel-bootcfg-boot-successful's and
  nfs-client.target's are judged by the unit's purpose alone.
- A comps group's optional members (dnf installs them only when asked for by name), its
  conditional ones (only beside the package they name), and an environment's optionlist.
- Installers that are not Ansible, judged by hand (issue #641): `agent-bus-install` installs no
  firewalld and refuses a host where it is not running; `files/var/local/docker-in-lxc`
  installs Docker inside the container it builds for that purpose, leaving the host's policy
  alone; the kickstart, `run.bash` and the consumer installer install no package of the tables;
  the CI image build's `@core` is a throwaway container that never boots a host. The kickstart's
  `firewall --enabled --service=ssh` (`fedora-install/ks.cfg`) enables firewalld with ssh open
  on every host it installs: the installer of a host is where that host's firewall policy is
  chosen, so this is the owner's installer deciding it, not a play turning it on by side effect
  (hosts made by it have firewalld whatever any play does). The other `systemctl enable` and
  `start` outside Ansible are the VM lab's guests (`fedora-install/ks-vm-desktop.cfg`, the lab
  plan's guest scripts), the inside of the Docker container `docker-in-lxc` builds, and
  `agent-bus-install`'s own homeserver units, none a policy unit of the host.
- A removal, a stop, a mask, or `enabled: false`: each keeps a policy off.

**What it cannot see, though the hazard can arise there.** These are limits of the rule, not
places without the hazard; leaving them undetected is the owner's decision (issue #641):

- a package or unit name held in a variable, or a loop over one, which the rule does not resolve;
- a package that pulls a policy package in through a chain of more than one dependency, or a
  weak dependency (`guestfs-tools` requires `libguestfs`, which recommends
  `libvirt-daemon-config-network`), or one added to Fedora after the table was taken;
- a play that turns a policy on through a `command` or `shell` task (`systemctl enable`, or
  `dnf install` of a policy package);
- a package task's `exclude` that leaves out a dependency rather than a group member;
- a new installer outside Ansible (a script under `files/`, `run.bash`, a plan script), which
  the rule does not read;
- a unit file written other than by `copy` or `template` with a literal `content` or a
  `{{ root_dir }}/` `src` (a `lineinfile` or `ini_file` edit, a drop-in assembled from parts, a
  `src` held in a variable, a `src` of a whole directory), a unit pulled in by another unit's
  `[Install]` (`WantedBy=` naming a policy unit's own target), or a socket or D-Bus activation
  that names a policy unit's service;
- known unread spellings, none used in the tree today, tracked to be built in issue #672:
  free-form module arguments (`systemd: name=sshd state=started`), a unit copied from a `src`
  whose name is not unit-shaped to a unit or drop-in `dest`, and a templated `state` on an
  enable link.

**How to fix a finding.** In a play whose purpose is something else, do not install or start
the policy unit: act only where it is already there, by branching on a probe of it (a `stat` of
its binary, or `systemctl is-active` read into a register) with no message, or by failing where
the feature cannot work without it. Leave a group's policy member out with the task's `exclude`. A
unit that needs a policy unit only for ordering says `After=` alone; one that must run whenever
the policy unit runs says `PartOf=` and is `WantedBy=` the policy unit, so it never starts it.
A play whose purpose is the policy is recorded in `policyowners.tsv` as above, and sets
the unit's `enabled` (and its state) itself, with whatever guard the policy needs, such as
keeping SSH reachable before a firewall's first start. A handler that only reloads a running
unit uses `systemctl try-restart`, which leaves a stopped unit stopped.

### checkout-by-home-path

**What it is.** A line of a play, task file or vars file (not a comment line) that names
`Projects/fedora-desktop` as a whole path segment: the repository's own checkout found by the
path `run.bash` clones it to, instead of as the checkout running the play. Run by
`qa-ansible.bash`; proven against `tests/fixtures/ansible-checkout-by-home-path/`.

**Why it exists.** A checkout anywhere else is never touched, and the play's own checks pass,
because they look at the other checkout. `play-git-hooks-security.yml` set `core.hooksPath` on
`~/Projects/fedora-desktop`, so a checkout elsewhere ran no git hooks and its "Verify git hooks
configuration" still passed (Plan 00265 R84). `run.bash` is bash, the bootstrap that makes that
clone, and is outside the trees this rule reads.

**How to fix a finding.** Use `{{ root_dir }}`, the directory of the `ansible.cfg` in use, which
is the checkout running the play.

### ccy-tree-from-checkout

**What it is.** A line of a play, task file or vars file (not a comment line) that names one of
this checkout's ccy trees, `files/var/local/claude-yolo`, `files/var/local/claude-code`,
`files/opt/claude-yolo` or `helpers/ssh_agent_filter` (the release ships its own copy in `lib/`),
and does not name `{{ ccy_release_tree }}`. Run by `qa-ansible.bash`;
proven against `tests/fixtures/ansible-ccy-tree-from-checkout/`.

**Why it exists.** Hosts install ccy from the pinned lts-agentic-ccy release (Plan 00270 Task
4.3), unpacked as `{{ ccy_release_tree }}`; the checkout's ccy trees are not deployed, except
`files/opt/claude-yolo/optional/agent-bus/`, which the bash installer
`files/usr/local/sbin/agent-bus-install` installs from a checkout it is run in, until Plan 00282
removes the old agent bus. No play runs it any more (the v1 play that did left with Plan 00270's
deletion work), and this rule reads only YAML, so it neither sees nor flags it. A play that
reads one mixes two ccys: `play-claude-code-consumer.yml` read `REQUIRED_CONTAINER_VERSION` from
the checkout's launcher (2.84.709) while the image was built from the release's Dockerfile
(2.84.708), so ccc refused the image the same run built.

**How to fix a finding.** Read the file from `{{ ccy_release_tree }}` (copy with `remote_src: true`, or `slurp`); a change to ccy itself goes to lts-agentic-ccy.

### system-write-without-become

**What it is.** A task of a play (its tasks, blocks or handlers) that does not run as root, after
the play's, its blocks' and its own `become` (a play has none unless it says so) or with a
`become_user` other than root, whose module writes a file (`copy`, `template`, `file`,
`lineinfile`, `blockinfile`, `get_url`, `unarchive`, `ini_file`, `replace`, `git`, `assemble`)
under a tree only root may change (`/usr`, `/etc`, `/opt`, `/boot`, `/srv`, `/root`, `/bin`,
`/sbin`, `/lib`, `/lib64`, `/var/local`, `/var/lib` and the like; a whole play variable is
resolved), or with `owner` or `group` root. A task list outside a play (`tasks/`) is left to the
play that imports it. Run by `qa-ansible.bash`; proven against
`tests/fixtures/ansible-system-write-without-become/`.

**Why it exists.** Such a task fails on every real run ("Destination /usr/local/bin not
writable"), and nothing before a run on a host shows it: `--syntax-check` passes. Plan 00286's
forwarding shim for the old `git-prompt-fetch` name, a root-owned `copy` into `/usr/local/bin`
in the `become: false` play `play-git-configure-and-tools.yml`, broke every install, the arm64
install workflow included.

**How to fix a finding.** Add `become: true` to the task (or to a block around the tasks that
need root). Never turn a whole user play to `become: true` for one task.

### hardening-in-optional-play

**What it is.** A line (not a comment line) of a playbook under `playbooks/` that
`playbook-main.yml` does not always import, that sets a kernel hardening setting: one of the
keys `hardeningKeys` lists in `src-go/qa/ansible/optionalhardening.go`
(`kernel.yama.ptrace_scope`, `kernel.kptr_restrict`, `fs.protected_*` and the like). The
setting may be a sysctl `name:` or `name=` (a task's, or a loop item's), `key=value` text, or
a redirect or `tee` into its `/proc/sys` file. A play is always imported when
`playbook-main.yml` imports it with no `when:`, directly or through a play it imports that way;
so an optional play, a play under `imports/` that nothing imports, and one imported on a
condition (`play-teamchat.yml`) are all judged. A line that only names the key, such as a
read-back or a message, is not reported. Run by `qa-ansible.bash`; proven against
`tests/fixtures/ansible-hardening-in-optional-play/`.

**Why it exists.** An optional play reaches only the machines that run it. `play-self-update.yml`,
an opt-in server play, set `kernel.yama.ptrace_scope=1`, so a desktop that never ran it kept
Fedora's 0, and any process running as the user could read a password out of a running sudo,
Ansible or ssh.

**How to fix a finding.** Set it in a play `playbook-main.yml` imports (the ptrace setting is in
`play-basic-configs.yml`), and if the optional play depends on it, read it back there and fail
without it. A setting that is not about restricting processes, such as an inotify limit, is not on
the list; a new hardening setting is added to it.

**What it cannot see.** Hardening that is not a sysctl (a sudoers default, a mount option, a
service's sandboxing) has no list of its own, so it is not judged; review holds it. Nor are:
task files under `tasks/`, because which plays include them is not read; a key held in a
variable; and a task with a `when:` inside an always-run play, because most such conditions
(scope and profile guards) are deliberate.

### ccy-image-sources

**What it is.** `CCY-IMAGE-SOURCES`: `files/var/local/claude-yolo/image-source-paths` is not
exactly the output of `scripts/git-hooks/lib/ccy-image-source-paths.bash`. That script reads the
Dockerfile's `ccy-builder` stage and prints, as git pathspecs, the source the stage builds from:
the packages its `go build` lines build, by `go list -deps` for linux on amd64 and arm64 (each
package's own files and what it embeds, vendored ones included, test files excluded), the module
files, and the pingbus zipapp's packages (`PACKAGES` in `helpers/pingbus/bundle.py`). Checked by
the pre-commit hook on a commit staging a `src-go/` file, the Dockerfile, `bundle.py` or the list,
and by `test-ccy-image-build-lock.bash` (the `ccy-image-build-lock` gate).

**Why it exists.** That one list is the image's own source three times over: the play keys the
builder stage on the last commit to change it, the stage takes only those paths from that commit,
and the container version gate counts a staged file as an image input by it. When the key was all
of `src-go` and the gate only the builder's Go closure, a Go change the image does not build from
rebuilt the image with no container version bump (issue 285), so the container version no longer
said whether two images differ. A hand-kept list drifts from the build the same way.

**How to fix a finding.** Regenerate and stage the list:
`scripts/git-hooks/lib/ccy-image-source-paths.bash files/var/local/claude-yolo >files/var/local/claude-yolo/image-source-paths`.
Never edit it by hand. A builder stage that needs a path the script does not name is taught to the
script, so the list, the key and the gate move together.

**Width.** The hook judges the list on the staged tree (exported from the index), not the working
tree. Any staged change to a file the list matches needs the container bump, a comment or a blank
line included, because any change moves the key; the comment and blank-line exemption applies only
to files the Dockerfile copies. A package's directory is taken whole, so prose beside its code (a README) moves the key and
asks for the bump though nothing is built from it: over-inclusion, never a missed input. The
launcher's own rebuild check (`lib/common.bash`) reads the Dockerfile hash and the version label,
not this list; it follows the source because every change the list matches needs the version bump
it reads. Not built: a generic detector for any hand-kept path list feeding any build, since no
other build here keeps one (the independent search for issue 285 found none untied).

### image-build-arg-volatile

**What it is.** A `command` or `shell` task that runs an image build (a `build` word in its
command) with a `--build-arg` or `--label` whose value is new on every commit or every run:
the output of a command that reads the checkout's current commit (`git rev-parse HEAD` or `@`,
`git log` or `git show` with no `--` path limit, `git describe`), the clock (`date`) or a
fresh id (`uuidgen`), or the facts `ansible_date_time` and `now()`. Such a value is followed
from the task that registered it through every `vars` entry and `set_fact` key, to a fixed
point over every file judged together. Also reported: a `copy` task whose `content` is such a
value and whose `dest` is inside the build context of a build in those files (the build's last
word, an absolute path), where a `COPY` or a launcher that reads it back as a build argument
carries it into the image (`/opt/claude-yolo/source-commit`, which `lib/common.bash` passes to
its own builds). Run by `qa-ansible.bash`; proven against
`tests/fixtures/ansible-image-build-arg-volatile/`.

**Why it exists.** Every stage that reads the argument is built again whenever its value
changes, and the image gets a new id, so a value new on every commit rebuilds the image on
every commit whatever the commit touched. The build pays for work it did not need, running
sessions look out of date when nothing they use changed, and the play's changed status, read
from the image id, reports a change on every run. The ccy image's builder stage was keyed on
the checkout's HEAD and was rebuilt by every play run at a new commit (issue #277).

**How to fix a finding.** Key the build on what the image is built from: the last commit that
touched its source paths (`git log -1 --format=%H HEAD -- <paths>`), a tree id
(`git rev-parse HEAD:<path>`) or a content hash, and write that same key into the context. A
script that builds with a volatile value of its own is not judged here: the rule reads the
plays and task files only.

### shell-snapshot-dropped-name

**What it is.** A function of an interactive shell include that calls a function named with a
single leading underscore, or reads a variable an include sets outside every function without
exporting it. An include is what a task writes under `~/.bashrc-includes/` or
`/etc/profile.d/`, or into `.bashrc`, `.bash_profile` or `.profile`: a `blockinfile` block, a
`copy` content, or the file a `copy` or `template` names under `{{ root_dir }}` (literal loop
items put in place). The text is parsed as bash with each Jinja tag made neutral. The globals
of every include count, since all are sourced into one shell; the variables bash keeps for
itself (`HISTFILE`, `PROMPT_COMMAND`, `PS1` and the like) do not. A function that assigns or
declares a name itself is not reading the global. A `_<family>-` program that
`src-go/command-classes.tsv` installs on the host's PATH (Plan 00286) is found on PATH, not
among the functions, so a call of it is not a finding. An include the rule cannot read or
parse, and a class table that does not parse, are reported. Run by `qa-ansible.bash`; proven against
`tests/fixtures/ansible-shell-snapshot-dropped-name/`.

**Why it exists.** Claude Code's Bash tool does not read `~/.bashrc`. It replays a snapshot
of the login shell, which keeps every function except those whose name starts with a single
underscore (its filter is `[[ "$func" == _[!_]* ]]`, meant for completion functions; a double
underscore is kept), and of the variables only the exported ones. A function that leans on a
dropped name is defined in the session but fails when called. The GitHub accounts include's
`git()` wrapper called `_gh_account_git`, which read the global array `_GH_ACCOUNT_USERS`, so
plain `git` failed in every repository with an account's remote (Plan 00265 R72).

**How to fix a finding.** Rename the helper with no leading single underscore (a double
underscore keeps it private and in the snapshot), or inline it. Replace a global with
something resolved when the function runs: a `case` the play renders, or a double-underscore
function that sets a named variable (`printf -v "$1" ...`). Exporting a scalar also passes,
but puts it in every child's environment. `scripts/test-gh-alias-wrappers.bash` replays the
GitHub accounts include through the same filter.

### play-git-directory-unchecked

**What it is.** Git run by a play, in shell written in a play or in the installer's shell, but not in
the scripts under `files/` (see "Not covered"), in a directory that nothing showed to be the top of
its own checkout. The rule reads every play and task file, and `fedora-install/`:

- an `ansible.builtin.git` task with no `GIT_CEILING_DIRECTORIES` in its environment, its own or
  a block's;
- a `community.general.git_config` task with a `repo`, and a `command`, `shell` or `raw` task or
  a `cron` job that runs git, when no earlier task of the same play (or file of tasks) asked
  `git rev-parse --show-prefix` of the same directory and failed on an answer (`failed_when`
  holding `<register>.stdout != ''`); a check with a `when` counts only for a task that has the
  same `when`;
- the shell a task writes: the interactive includes that
  [shell-snapshot-dropped-name](#shell-snapshot-dropped-name) reads, and any `copy` whose
  `content` starts with a sh or bash shebang;
- the `*.bash` and `*.sh` files of `fedora-install/` and its folders, and each script section of
  its kickstart files that a shell runs.

The shell is parsed (`src-go/qa/internal/gitdirectory`). Git is found where it runs: as the
command (a variable named `git`, `git_bin` or `git_cmd` counts), behind a program that runs another
(`sudo`, `env`, `timeout`, `xargs`, `find -exec` and their like), in the text of `bash -c`,
`su -c` or `eval`, and through an array or a function that holds it. It is clean when it:

- names its repository (`--git-dir`, `GIT_DIR`) or bounds the search (`GIT_CEILING_DIRECTORIES`),
  itself or by an `export` before it in the same list of commands or one around it, unless `sudo`, a
  login shell or `env` (`-i`, `-u`) between them drops the variable. A variable with no value names
  nothing, in shell and in a task's `environment` alike, where the innermost value counts;
- asks no repository (`clone`, `init`, `--version`, `config --global`), or is the check itself;
- works in a directory made by the same script, or given by `checked_top`, earlier in the same
  function or anywhere outside every function;
- names no directory and runs in or through a function named `git_here`, `git_here_routed` or
  `git_here_as`. Those names excuse only the directory the person stands in: with a `-C`, or a `cd`
  in the function that holds the command, it is judged as anywhere else.

A function that only hands its own words to git (`git "$@"`) is itself read as a git command
wherever the script calls it. Shell the rule cannot read or parse is reported, with the reason.

**Not covered: the scripts under `files/`** that a play copies or templates to a machine, other than
the shell includes above. They are a class of their own, issue #793; the owner decided (30 December 2026,
15:19 UTC) that `files/` stays outside this rule, which judges the rest. Do not take this rule as covering
the whole repository.

**Two closed lists.** The programs that run another command, and the git verbs, are lists in the
package (`runners` and `verbs`). Git behind a program that is on neither list is not found, unless a
`-C` and a listed verb follow it. A new wrapper or verb is added to its list with a red test.

Not read either: a command handed to a function as a word (`f git`), which looks the same as a
package's name, unless a `-C` and a git verb follow it; git behind a variable of any other name; a
`cd` in the function's caller; shell inside a here-document; an alias, which its person types in the
checkout they stand in; text added with `blockinfile` or `lineinfile` to a script other than those
includes; and the command line of a systemd unit.

**Why it exists.** Git looks for a repository from the directory it is given upwards. A directory
that is not the top of a checkout can therefore answer for a repository around it (issue #792;
the same class as [qa-gate-bare-git](#qa-gate-bare-git)).

**How to fix a finding.** In a play, set `GIT_CEILING_DIRECTORIES` to the parent of the git
module's `dest`, or ask the directory first and fail on any answer:

```yaml
- name: Check that the checkout is its own repository
  ansible.builtin.command:
    argv: [git, -C, "{{ root_dir }}", rev-parse, --show-prefix]
  register: own_top
  changed_when: false
  check_mode: false
  failed_when: own_top.rc != 0 or own_top.stdout != ''
```

In shell, name the repository with `--git-dir`, or set `GIT_CEILING_DIRECTORIES` for the command.
Where the repository meant is the one the person stands in, say so: run git through `git_here`.

### install-guard-trusts-record

**What it is.** Work skipped on a record of itself, with nothing checking what the record
vouches for. Two shapes, in a play's tasks or a task list (a block's `when` carried down):

- A record guard. A `stat` (`path`) or `slurp` (`src`) task, with a `register` and no loop,
  reads a file. The work it guards is every later task whose condition reads that register,
  and every task whose condition reads the register of a task already in the work (a record
  written `when: install is changed`). The rule fires when the work makes that file from
  nothing (a `copy` with `content`, a `file` with `state: touch`), so the file is a record
  rather than an artefact, and the work also changes something its condition does not check:
  a path written by `copy`, `template`, `get_url`, `unarchive`, `file`, `lineinfile` or
  `blockinfile` (or a command's `creates`) that no `stat` read by the condition covers, or a
  change with no path the rule can know (a command, a package, a service) when the condition
  reads no read-only probe (`stat`, `slurp`, `find`, `getent`, `package_facts`, or a command
  with `changed_when: false`) of its own. A probe the record's content is made from (the
  source's checksum) checks the source, not the install, and does not count. Scratch is no
  change: a path under `/tmp`, `/var/tmp` or a `tempfile` task's path.
- A self-made marker. A `command` or `shell` whose `creates` names a file its own text
  `touch`es or redirects into, beside other steps.

Run by `qa-ansible.bash`; proven against `tests/fixtures/ansible-install-guard-record/`.

Not judged, and not this rule: a guard that reads one product of the work, or the directory
it installs into, rather than a record (`creates: ~/.ssh/id_lab` for an `ssh-keygen` that
also writes the `.pub`, a `stat` of an install root). Whether such a product guard should
read every product is a wider class with no static answer, because a command's products are
not in the play.

**Why it exists.** The record outlives what it vouches for. If the installed binary is deleted
or damaged and the record stays, the guard still says done, the play skips the install and
reports success, and the service fails at its first start. play-teamchat.yml's Tuwunel install
stat'ed only `tuwunel-<ver>-asset.sha256` (issue #227); the same search found
play-self-update.yml's collections stamp and play-rpm-fusion.yml's codec marker.

**How to fix a finding.** Check what was installed as well, and run the work when any of it
is missing or wrong: stat each artefact the work writes and read it in the condition
(`when: not binary.stat.exists or not record.stat.exists or ...`), or probe what a command
installs (a `stat` of each installed file it is known to make, a query with
`changed_when: false`). Where a module can say whether the state is in place (a package
group, a repository option), use it and drop the marker.

### filter-list-unchecked

**What it is.** A list a person writes (a variable that neither the play, its tasks, the
repository's `vars/` and `group_vars`, nor Ansible supplies) used to pick items from another
list by membership, when no `assert` (`that`) or `fail` (`when`) in the same play checks it
against what it picks from. A membership filter is `selectattr`/`rejectattr` with the `in` or
`not in` test, `select`/`reject` with `in`, `intersect`, or a loop whose `when` tests `item`
(or an attribute of it) `in` the list; one inside an `assert`, a `fail`'s `when` or a
`failed_when` is a check, not a pick. A check is the list followed by `| difference(...)` or
`is subset(...)` whose argument names what one of its filters picks from (the head of the
filtered pipe chain, or the loop), or a variable that is cut down to it by no other input
list: `teamchat_only_teams` checked against `tc_teams` covers the `tc_present` and
`tc_absent` cut from it by state, but `teamchat_approve_teams` checked against `tc_present`
does not cover `tc_scoped_present`, which `teamchat_only_teams` cut down. One finding per
list, at its first filter. Run by `qa-ansible.bash`; proven against
`tests/fixtures/ansible-filter-list-unchecked/`.

**Why it exists.** A name in the list that matches nothing is dropped without a word: a typo,
or a name the other list was narrowed to leave out, is never acted on, and the play reports
success. play-teamchat.yml never approved a team named in `teamchat_approve_teams` but outside
`teamchat_only_teams`, and took a misspelt `teamchat_only_teams` as a scope with nothing in it
(issue #227).

**How to fix a finding.** Refuse the input before anything changes: in the play's input
check, assert `<list> | difference(<what it picks from> | map(attribute='<key>') | list) | length == 0`
(or `<list> is subset(...)`), against the list the filter really picks from, and say in
`fail_msg` which names are unknown.

### duplicate-managed-block

**What it is.** Two tasks, in any plays or task files the gate reads (handlers included),
that own the same region of the same file with different content. A `blockinfile` owns its
`path` (or `dest`) and `marker` (with `marker_begin` and `marker_end`; the default marker
when none is named); a `lineinfile` owns its `path` and `regexp` (else `search_string`, else
`line`). The content is the `state` and the `block` or `line`; a trailing newline of a block
does not count. A loop or `with_items` given as a literal list is expanded into its items; a
task whose path or region reads a loop the gate cannot read (a variable) is not judged.
Template whitespace does not count (`{{user_login}}` is `{{ user_login }}`). Run by
`qa-ansible.bash`; proven against `tests/fixtures/ansible-duplicate-managed-block/`.

**Why it exists.** Each run of one task rewrites what the other wrote. Both report changed on
every run, and what the file holds depends on which play ran last. play-basic-configs and
play-github-cli-multi both wrote the `~/.bashrc` block that sources `~/.bashrc-includes`, one
with `*` and one with `*.bash`; after github-cli-multi ran, an include not named `*.bash`
(play-qobuz's `qobuz-players`) was not sourced by new shells (issue #228).

**How to fix a finding.** Give the region one owner. The other play depends on the owner
(import or document the order, or assert the owner's marker as play-host-health-login-report
does) and drops its copy. Where one play chooses between contents, it does so in one task
whose content is a template, not in two tasks with opposite `when` conditions.

### offline-member-blocks

**What it is.** Code that treats a declared team member whose container or session is not
running as a failure or a precondition. Three detectors, run by
`tests/helpers/agent_bus_lxc/test_offline_member_rule.py` (in `qa-helper-tests.bash`), which
proves each against its fixture first:

- **A.** Bash that reads the declared LXC members (it names `agent_bus_lxc_members` or
  `MEMBERS_JSON`), in an active plan folder, `files/` or `scripts/`, that reads a container's
  state itself (`lxc-info -s`, a `${LXC_INFO[@]}` call), or enters a container (`lxc-attach -n`,
  a `${LXC_ATTACH[@]}` call) when neither the file nor another bash file of its plan folder
  calls `plan_lxc_online` or `plan_lxc_online_named` (which calls it) on a code line. That
  exemption exists because a plan's scripts are sourced together, so an entry in one file is
  of a container another file listed; a comment or a document naming the helper does not count.
- **B.** In team-member code (`helpers/agent_bus*`, `helpers/pingbus`, ccy-teams' packages,
  `declare`, `agentbus`, the `agent-bus-*` sbin tools, and the bash of A), a message that makes
  starting a member the way on: "start it, then ...", "restart that session, then ...",
  "Start container ...", "... with the container running", "then run <tool> again to start it".
- **C.** A Go flow under `src-go/internal/teams` that collects its LXC member rows into a list
  and returns `term.ExitFailure` when that list is not empty.

**Why it exists.** An offline member is normal lifecycle: members go offline and come back
([AgentNotes.md](AgentNotes.md#an-offline-team-member-never-blocks-anything)). A deploy's
pre-flight that refused a stopped LXC member stopped the whole deploy, and the same refusal
was copied into the next plan's acceptance.

**How to fix a finding.** In bash, list the containers with `plan_lxc_online_named <report>`
(in `CLAUDE/Plan/_members.inc.bash`). It prints the running ones and names each other one,
with its lxc-info state, as `<container> (container stopped): offline, not judged` on stderr
and in the report, never failing on it; it fails on a container lxc-info cannot read or one
that is ABORTING. Its base, `plan_lxc_online`, writes the offline names with the fixed prefix
`offline: ` so a caller tells them from other stderr. In Go or Python, ask the
container list or the member record. Then judge only the online members. A check that needs an
online member and has none says NOT JUDGED and does not fail the run. Do not weaken a check of
a running member: a running member with the wrong binary still fails.

**The one known instance it does not flag.** ccy-teams' role change
(`src-go/internal/teams/roles/roles.go`, `isMember`) still stops when a declared LXC entry's
checkout cannot be read and the team has no LXC member record at all, because nothing else says
whether the handle is that entry's. It advises `ccy-teams apply <team>`, never a start. It is
exactly one path, held under the method's allowance for a single recorded known instance, and
Plan 00211 Task 2.9 narrows it (an entry giving `host`, `seat` and `repo` is decided by them).

### lxc-attach-file-stream

**What it is.** A shell command that reaches `lxc-attach` while one of the descriptors it hands
lxc-attach as stdin, stdout or stderr is a file. A command reaches it when the tool, a variable
holding it (`LXC_ATTACH=(sudo -n lxc-attach)`) or a function that runs it is the command, or
follows a program that runs its arguments (`sudo`, `timeout`, `env`, `exec` and the like). The
descriptors are followed on the bash syntax tree: the command's own redirections and those of
every group, loop, subshell or function body around it; a pipe, `$(...)` or a process
substitution makes its end a pipe; dups (`2>&1`, `3>&1` then `1>&3`) carry what they copy. A
function is summarised by the caller's descriptors it passes on to lxc-attach, so a wrapper that
pipes every stream itself is no finding however it is called, and one that leaves stderr
inherited makes `wrapper ... 2>file` one. `/dev/null` (which lxc-attach skips),
here-documents and here-strings are clear; any other path is taken, a device node such as
`/dev/tty` as much as a file under `/dev/shm`. Run by `qa-lxc-attach-streams.bash` over every
tracked shell script but `CLAUDE/Plan/Completed/`, judged together, after proving the rule
against its fixture.

**Why it exists.** lxc-attach makes each of its standard streams that is not `/dev/null` the
container root's own ([AgentNotes.md](AgentNotes.md#lxc-attach-chowns-any-file-its-stdout-or-stderr-points-at)).
Plan 00211's stage-2 acceptance ran `session_run "${COORD}" pingbus ask-human ... 2>"${err}"`;
for an LXC coordinator `session_run` goes through `in_guest` to `sudo -n lxc-attach`, the file
became root's, and the `cat` and the duplicate-question check that read it back failed with
Permission denied although the right path had been taken. Found and defended under Defence
Before Fix (Plan 00211).

**How to fix a finding.** Hand lxc-attach pipes, best in the wrapper, so no caller can get it
wrong: the wrapper runs lxc-attach with stdout piped through `cat` and stderr swapped through a
second `cat` back onto its own stderr, and returns lxc-attach's status from `PIPESTATUS`
(Plan 00211's `in_guest`; Plan 00161's `u23_lxc_attach` pipes stdin too, but does not check
its stdout copy):

```bash
local -a piped
{
    (
        "${LXC_ATTACH[@]}" -n "${container}" -- "$@" 3>&- | cat 3>&-
        inner=("${PIPESTATUS[@]}")
        if [[ "${inner[1]}" -ne 0 ]]; then
            printf 'copying the stdout of a command in %s failed\n' "${container}" >&2
            exit 1
        fi
        exit "${inner[0]}"
    ) 2>&1 1>&3 3>&- | cat >&2 3>&-
    piped=("${PIPESTATUS[@]}")
} 3>&1
if [[ "${piped[1]}" -ne 0 ]]; then
    printf 'copying the stderr of a command in %s failed\n' "${container}" >&2
    return 1
fi
return "${piped[0]}"
```

The caller's `2>"${err}"` then reaches the file through the wrapper's own `cat`, which the
pipeline waits for, so the file is the caller's and complete when the wrapper returns. A
process substitution (`2> >(cat >"${err}")`) also hands lxc-attach a pipe, but the shell does
not wait for it, so a file read straight after can be short. Do not loosen the check.

**What it does not see.** A redirection made earlier by a bare `exec` (`exec 2>file`, or
`exec 3>file` and later `2>&3`), the tool inside a string another shell runs (`bash -c`,
`sh -c`, `ssh`), the tool or a runner held in a variable the rule does not tie to it
(`"${SUDO[@]}" lxc-attach`, `L=$(command -v lxc-attach)`), a command run through a function
that runs its own arguments
(`best_effort_rm what lxc-attach ...` without a runner word before the tool), and a script
whose own caller redirected it to a file. Function and variable names are pooled across every
script judged, so a wrapper one plan defines also makes a finding of a same-named function's
call elsewhere: a false positive, read and renamed if it ever happens.

### command-class

**What it is.** The machine-only command name gate (Plan 00286; `scripts/qa-command-class.bash`,
Go in `src-go/qa/commandclass`, data in `src-go/command-classes.tsv`). The convention: a command
installed into a PATH directory that only programs call (a launcher, hook, unit, keybinding,
the prompt, an extension) is named `_<family>-<name>`, the family being the human command it
serves (`_ccy-`, `_wsi-`, `_git-`) or `fd` for none, so tab completion offers only what a
person types; a command a person or an agent types from instructions or `--help` keeps its
human name. Every install the plays (`go_command_dest`, `copy`, `template`, `get_url`,
`unarchive`, file links) or the ccy image's Dockerfile put on PATH must have a row declaring
HUMAN, MACHINE or BOTH; a MACHINE row on PATH without its `_<family>-` name fails unless the
row records its exemption, and a row with no install found fails unless it names the program
that links it at run time; that runtime column is checked too: the file it names must hold the
row's path (the `image:` mark dropped, a `~/` row from `/.local/...` on). A runtime column of
`ccy-release` says a program of the pinned ccy release links the command; its source is ccy's, so
the gate reads none and holds only that `files/usr/local/share/ccy/ccy-release.pin` is in the
tree (the pin file is then the linker a routing row must cover). A Dockerfile `for` loop
over literal words is expanded, one install per word. A global npm install in the Dockerfile
(`npm install -g`, `i`, `--global`) is read for its packages, and
`src-go/command-classes-npm.tsv` declares the commands each package puts on PATH (package, command):
a package installed with no line there fails, as does a line whose package nothing installs, and
each declared command is then an install like any other; a word of such an install it cannot
read (a shell variable, or a flag not known to take no value unless written `--name=value`) is
refused, never counted as a package. A command name the table declares in two PATH directories
of one machine (the host, or the image) fails: the one earlier on a login user's PATH shadows
the other (issue #632, `/usr/local/bin` before `/usr/local/sbin`); keep one. It prints `COVERAGE: n of m`. A new
command on PATH takes its row in the same commit. `qa-changed` runs it whole (the
`command-class` check) for a change to a play or task file, the ccy image's Dockerfile, a
runtime column's linker, the table or npm list, or the gate's own files. That check also fails,
before it runs the gate, when a runtime linker of the table is one no `command-class` row of
`scripts/qa-routing.tsv` covers (issue #616): the table could change with the linker unjudged,
so the new row is refused until the routing names the linker.

**Why it exists.** Machine-only commands crowded a person's tab completion, and nothing
recorded who calls what, so a rename or removal could break a caller nobody knew about.

**How to fix a finding.** An install with no row: add its row, the class decided by who calls
it. A MACHINE command without its prefix: rename the source and the install together, with
every caller, by Plan 00286's convention (a one-release forwarding shim only where a caller
lives in a process the play run does not refresh). Do not loosen the check.

**What it does not see.** `shell:` and `command:` tasks, a dest whose directory is itself a
template (counted on the `COVERAGE` line), and a loop over anything but literal words (its
variable stays template text). Also `community.general.pipx` and `ansible.builtin.pip` in the
plays, which the `COVERAGE` line says it does not read. Which commands an npm package puts on
PATH is npm's answer at build time, which CI cannot ask, so the npm list is declared, not
derived. Plan 00286's `triage.bash` diffs the real PATH directories against the table for all
of these, so it is what proves the npm list complete. The image half (the `image:` rows and the
npm list) reads this tree's `files/var/local/claude-yolo/Dockerfile`, which no longer builds the
shipped image (F44 installs ccy from the pinned lts-agentic-ccy release, built from that
repository's Dockerfile), so it can stay green while the shipped image drifts; the check moves
to, or is mirrored in, the ccy repository after the freeze
([#615](https://github.com/LongTermSupport/fedora-desktop/issues/615)).

### fixture-plain-member-bundle

**What it is.** Bash in an active plan folder, `scripts/`, `files/` or `tests/` that runs
`agent-bus add-member --out=<home>/<entry>`, where `<home>` is a value the same program (a plan
folder, whose scripts are sourced together, or one file elsewhere) gives `PINGBUS_HOME` on the
host. Names are followed through the program's assignments. `--out=-`, `--setenv=PINGBUS_HOME=`
(systemd-run, a dedicated agent user's own home) and `-e PINGBUS_HOME=` (podman exec) are not
findings. Run by `tests/helpers/plan_acceptance/test_plain_member_bundle_rule.py` (in
`qa-helper-tests.bash`), which proves the rule against its fixtures first.

**Why it exists.** A bundle the invoking user's pingbus loads is, in production, a seat: its own
0700 directory (`agent-bus seat take`), linked into the session home (the keeper). pingbus judges
the two shapes differently: `config.load_bundle` runs a `host` member beside the owner's Element
profile only through the link. Plan 00211's A3 wrote its worker straight into the home, so the
host refused it for a reason that is not the product's, and nothing after A3 ran.

**How to fix a finding.** Give the bundle a directory of its own (add-member makes `--out` 0700,
owned by the user who ran sudo) and link `<home>/<team>` to it with an absolute `ln -s`, as the
keeper does. Do not loosen the check in `config.py`.

### checker-copies-cited-constant

**What it is.** In an active plan folder, `tests/` or `scripts/` (the test suites), a checker
constant holding a literal (Python: a
module-level `NAME = <literal>`, or a literal wrapped in one call such as `pathlib.Path("...")`;
bash: a top-level `[readonly] NAME=` with no expansion) whose
own comment, the lines directly above it or a trailing one, names a product source file
(`.py` or `.go` under `helpers/`, `src-go/internal/`, `files/` or `extensions/`) together with
a constant that file defines: a word of the comment, or the checker constant's own name. Run by
`tests/helpers/plan_acceptance/test_cited_constant_copy_rule.py` (in `qa-helper-tests.bash`,
and in `qa-changed.bash` for a changed checker), which proves the rule against its fixtures first. Its second clause needs no comment: the
module's `OWNED` names product constants (the ccy session home, the membership mount, variable,
file and directory names, the status line's inner-only variable, the checkout's seat directory,
the team-name grammar, the agent-bus state roots, the Tuwunel pin, ccy-teams' step marks and
STATE words, the label ccy-teams finds a session's container by, the message texts the product
names for its checkers, and the team units agent-bus's functions name, such as `checkout.py`
`hs_unit`, whose one `return f"..."` is read as a text with a placeholder), reads each value from
the product source, and reports a line of an active plan checker whose code holds one:
anywhere, as a file name after a `/`, as a directory between two, as a step mark anchored to a
line start (`^✓`), or as a whole path (`/var/lib/agent-bus` and below it, but not
`/var/lib/agent-bus-applied`). Comments, docstrings and the
checkers' own unit tests (`test_*.py`, whose fixtures are fake input) are not judged by it.

**Why it exists.** The comment says the value is the product's, and a copy of it drifts. Plan
00201's `m7_check.py` held `GUARD_TAIL = "exec pingbus status-line"`, a copy of `seat.py`
`STATUS_LINE_GUARD`'s tail; Plan 00213 changed the guard and check M3 failed a correct
session. The rule catches only the copies a comment admits to. A wider rule (any checker
literal inside a product constant) would report the Matrix spec, GitHub's address and install
paths, which the product does not own either; the copies it cannot see soundly are listed in
Plan 00201 Task 2.21, and the ones judged to stay copies, each with its reason, in that plan's
`subagent-reports/261027-task-2-27.md`.

**How to fix a finding.** Read the value from the product: import its module from this checkout,
lazily, through the repo root above the checker (`m7_check.py` `_checkout_module`). A checker
that runs where no checkout is mounted is handed the value by the script that starts it. Do not
delete the comment to quiet the rule: the copy is still a copy. For the second clause, ask
Plan 00201's `m7_check.py` for the value (`product-value FILE NAME` reads any named text of a
`helpers/` module or a `src-go/` file, or calls a `helpers/` function that names one with the
arguments given, as `product-value helpers/agent_bus/health.py hs_unit TEAM`; and
`product-pattern FILE NAME [PATTERN...]` the same
text as a `grep -P` pattern, each placeholder the pattern given, as Plan 00203's M3, M4 and M6
read ccy-teams' step lines from `src-go/internal/teams/hot/texts.go`; `session-paths`, `session-names`, `hot-marks`,
`status-line-names` and the other readers its usage lists group the common ones). When a checker needs a text the
product prints inline, name it as a constant in the product, use it there, and add it to
`OWNED`.

### chooser-skip-condition-text

**What it is.** A sentence in `docs/`, an active plan's markdown (not `JOURNAL/` or
`subagent-reports/`), the launchers, a Go usage text or a Go comment that says a team is taken or chosen
without a list (or alone), names covering or matching the checkout, and does not say the
machine has one team. Run by `tests/helpers/agent_bus/test_chooser_texts.py` (in
`qa-helper-tests.bash`), which proves the rule against its fixtures first.

**Why it exists.** `ccy-teams choose-teams` skips its team list only when the machine has
exactly one team, it covers the checkout and it is up (Plan 00201 `SPEC-many-teams.md` Q5,
S-B2). With two or more teams the list is always shown. Three texts said "the one covering
team" instead, and the host run of Plan 00177 read the correct list as a failure (Task 11.1).

**How to fix a finding.** Say the real condition in the sentence: the machine's only team,
when it covers the checkout, is taken without a list.

### assignment-masks-substitution-failure

**What it is.** A bash assignment whose exit status does not carry the failure of every command
substitution in the values it assigns. Bash gives a statement made only of assignments the
status of the last substitution it performed, a declaration builtin its own status, and a
command its own status over its prefix assignments. So the rule reports, on the `mvdan.cc/sh`
syntax tree:

- a statement of assignments only that holds two or more substitutions not nested in one
  another, across all its assignments: `x="$(a)$(b)"`, `x=$(a) y=$(b)`, an array literal
  `a=("$(a)" "$(b)")` or `a+=(...)`, and substitutions in an index, a `${v:-...}` default or
  arithmetic (`$(( $(a) + $(b) ))`);
- `local`, `declare`, `typeset`, `export` or `readonly` assigning any substitution, also spelled
  `builtin local`, `command export` or `\local`. shellcheck's SC2155 (gated by `qa-bash`) reports
  the plain scalar form, but not an array literal (`local -a a=("$(a)")`) nor a substitution in a
  default (`local x="${1:-$(a)}"`);
- a substitution in an assignment that prefixes a command (`X="$(a)" cmd`), whose status is
  never reported.

It runs in `qa-bash-limits.bash` over every bash file that gate finds, the ones exempt from the
limits too (test suites, plan folders, completed plans), but code this repository never edits
(`src-go/vendor/`, the daemon-owned files) and the semgrep fixtures in `.semgrep/`, which never
run. Each finding is `path:line: <shape>` with this identifier. It does not see bash held in an
Ansible `shell:` block or a template written by `blockinfile` in a playbook, a substitution in
a command's argument (`cmd "$(a)"`, where the command's status is reported), or one nested in
another (`$(a "$(b)")`, whose failure is lost inside the outer subshell unless
`inherit_errexit` is set).

**Why it exists.** Plan 00211's stage-2 acceptance read three product values in one array
literal; only the last read's status reached errexit, so `--fake` passed with the first value's
name gone from the product (Plan 00201 Task 2.22). Every shape above was run under bash 5.2 with
`set -e` and carried on past a failed substitution (Plan 00201 Task 2.26). Found and defended
under Defence Before Fix.

**How to fix a finding.** Give each substitution a plain assignment of its own, which errexit,
`if` and `||` see, then build the value from the variables: `a=$(x)` and `b=$(y)` on their own
lines, then `v="${a}${b}"`; `local v` then `v=$(x)`; for an array, `arr+=("$(x)")` once per
read; for a prefix, `pid=$(<file)` then `PID="${pid}" cmd`. Never quiet a finding with `|| true`
or by moving the substitution into an argument: that keeps the failure hidden.

### play-input-dropped

**What it is.** A checkout reference in a host play that the play's inputs drop. The rule reads
every YAML file a play under `playbooks/imports/` walks (the play and the task, vars and play
files it reaches), finds each checkout reference on a non-comment line, `{{ root_dir }}/<path>`
(or root_dir's own config lookup) or a Jinja join `root_dir ~ '/<path>'` / `root_dir + '/<path>'`,
and reports one whose path is not an input `helpers/self_update/affected_plays.play_inputs`
gives that play and is not named by an UNRESOLVED entry for its line. A reference to a Go module
root (a directory holding `go.mod`) counts as accounted for when the mapper took it as that
module's Go builds. The bare checkout root (`chdir: "{{ root_dir }}"`) is not judged. A lookup
plugin of this checkout (`lookup('<name>', …)` with `lookup_plugins/<name>.py`) is code a play runs
without naming its path: the mapper follows it as a helper module, held by
`tests/helpers/self_update/test_affected_plays.py`. Run by
`tests/helpers/self_update/test_dropped_input_rule.py` (in `qa-helper-tests.bash`), which proves
the rule against its fixtures first.

**Why it exists.** `run.bash --changed` and the health report run a play again only when one of
its inputs changed. `tasks/build-go-command.yml` reached src-go as `root_dir ~ '/src-go'`, which
the mapper did not read, so no play building a Go binary ever counted its Go source and a change
to `src-go/internal/ui` left `play-podfreeze.yml` and `play-lxcfreeze.yml` unrun (Plan 00192
Task 3.6). Found and defended under Defence Before Fix.

**How to fix a finding.** Teach the mapper the form, so it follows the path or reports it
UNRESOLVED; a play's Go builds are its `go_command_name` commands and every package they import.
Never reword the play to hide the reference: the play still reads the path.

### play-program-read-dropped

**What it is.** A checkout file read by a program a host play runs that the play's inputs drop.
`play-input-dropped` reads the play text; this rule reads the programs. In every helper module
that is an input of a play, a path built from `__file__` and literal segments, or a quoted literal
naming an existing checkout path (a path with a `/`, or a dot-file of the root), in the module's
own package or not, must be an input. In every bash file that is an exact input, a `source` of a file beside
the script must be an input, and a `run_go_tool` / `run_go_command` (`scripts/lib/go-tool.bash`)
must be one of the play's Go builds, whose packages' literals naming checkout paths must be
inputs too. In a bash file the play runs (named on a line of its YAML that is not a `src:`), a
helper module it runs with `python3 -m` must be an input. Not judged: a bare climb from `__file__` to a directory (`--repo-root`'s default),
a source of a host path or a runtime variable, the literals of a Go command a play installs
(it reads the checkout, if at all, live when it runs), and a literal listed for its module in
`helpers/self_update/affected_plays.NOT_PLAY_INPUTS`. Run by `tests/helpers/self_update/test_program_read_rule.py` (in
`qa-helper-tests.bash`), which proves the rule against its fixtures first.

**Why it exists.** `helpers/github_scopes/cli.py` reads `vars/github-required-scopes.yml`
through `__file__`, so `play-github-cli-multi.yml` never ran again when the required scopes
changed; `scripts/qa-toolchain.bash`, run by `play-python.yml`, builds and runs a Go tool that
reads `src-go/go.mod`, and neither the library it sources nor the tool was an input (Plan 00192
Task 3.7). The v1 agent-bus play (since removed) ran `agent-bus-install`, which builds the
agent-bus zipapp from `helpers/agent_bus` with `python3 -m helpers.pingbus.bundle`, so a change
to the bus's code never made the play changed and the host kept the old zipapp (Plan 00177). Found and defended under
Defence Before Fix.

**How to fix a finding.** Teach the mapper the form, so it counts the read or reports it
UNRESOLVED. A literal that is not a read of the checkout (named in a message, relative to another
directory, or read again by the program on every run, so no rerun is owed) goes in
`NOT_PLAY_INPUTS` under its module, with the reason. The table is in the mapper rather than the
modules because some modules are baked into the ccy image, where an edit costs a version bump.

### play-input-tree-untracked

**What it is.** A host play whose input prefixes (the directories every file of which counts as
an input) include the checkout root, a path outside it, or a directory git tracks no file in
other than a `.gitignore`. The rule asks git itself (`git ls-files`), not the mapper. Run by
`tests/helpers/self_update/test_input_tree_rule.py` (in `qa-helper-tests.bash`), which proves the
rule against a fixture repository first. The same file judges the hazard itself, apart from the
mapper's predicate: for every host play it records what `play_text` would read and fails on any
path under `untracked/` or outside the checkout, and it proves that check red on a fixture with
the mapper's fix reverted inside the test.

**Why it exists.** `play_ledger.group_vars.play_text` walks every prefix and reads every file in
it. `tasks/podman-store-old-range.yml` names `root_dir ~ '/untracked/'`, so play-podman and
play-claude-code-consumer counted the whole scratch tree as an input; `changed_plays` walked
it, opened a named pipe a plan run had left there, and never returned (issue #191). A runtime
directory a helper names (`.claude/ccy/pingbus/seats/`) and a spool under `untracked/` were the
same shape. Git never reports a change in such a tree, so it made no play stale either. Found
and defended under Defence Before Fix.

**How to fix a finding.** Teach the mapper (`helpers/self_update/affected_plays`): a directory
reference that holds no tracked content goes in `Inputs.local`, which no change matches and
nothing walks. Never reword the play to hide the reference.

### play-input-listed-past-git

**What it is.** A reader of play inputs that lists a directory from the filesystem instead of
through git. The inputs of a play are the files git would publish: tracked, and untracked but not
ignored (a new task file not yet committed still counts), never an ignored one. Run by
`tests/helpers/self_update/test_listed_past_git_rule.py` (in `qa-helper-tests.bash`), in two
halves. The code half reads every module of `helpers/play_ledger/` and `helpers/self_update/` with
`ast` and fails on any directory listing in them: a call named `walk`, `fwalk`, `scandir`,
`listdir`, `glob`, `iglob`, `rglob` or `iterdir` (`ast.walk` aside) or a `find` argv. The hazard
half plants ignored files in a fixture repository (a `.pyc` under a directory a play copies, an
ignored module in a helper package a play runs, an ignored play) and fails if `play_text`,
`play_inputs` or `candidate_plays` sees one.

**Why it exists.** `play_ledger.group_vars.play_text` walked each input directory and read every
file in it, so the `__pycache__/*.pyc` under four plays' helper trees counted as text the plays
read (issue #198). Bytecode changes with whichever interpreter last ran the code, and git never
reports a change to an ignored file, so a play's change and dirty judgement depended on the
machine. The mapper's helper-tree walk, its Go package listings and `candidate_plays` had the
same shape. Found and defended under Defence Before Fix.

**How to fix a finding.** List through `affected_plays.checkout_files` (`git ls-files --cached --others --exclude-standard`), which raises when git cannot answer rather than falling back to a
walk. Never filter out only the artefact names seen so far (`__pycache__`): every other ignored
file would stay an input. A path a play names exactly is not listed, so it stays an input even
when ignored (`environment/localhost/host_vars/localhost.yml` is local configuration the play
deploys on purpose).

### play-helper-input-unreachable

**What it is.** A host play whose helper Python inputs are not exactly the helper modules it
runs. The rule computes, with its own code (`ast`), the modules a play can execute: the modules
its YAML files name as `helpers.<pkg>.<module>` or as a rooted `{{ root_dir }}/helpers/...` path
(a directory is every module in it), what a lookup plugin of the checkout that they call imports,
and the modules a bash script the play runs (a rooted path
off a `src:` line) runs with `python3 -m`, then, transitively, every `import` and `from ... import`
anywhere in each module (relative ones too), every `helpers.x.y` and every `helpers/...` checkout
path a non-docstring string in it names (a child's `-m` argv, a directory a module packages). A
helper file `helpers/self_update/affected_plays.play_inputs` counts that this does not reach is a
finding, and so is one it reaches that is not counted. Not judged: a helper a deployed file runs
later, live from the checkout (a systemd unit, a bash tool): it reads the checkout each time it
runs, so no rerun is owed. Run by `tests/helpers/self_update/test_helper_reach_rule.py` (in
`qa-helper-tests.bash`), which proves the rule against its fixtures first.

**Why it exists.** The mapper counted the whole package of any module a play ran, and then every
package any module of that package imported. `helpers/gnome/check_panel_contract.py`, a QA gate no
play runs, imports the play ledger, so a change to the ledger's own code made
play-gnome-shell-extensions, play-fedora-desktop-panel and play-displaylink stale, though they run
only `helpers.gnome` modules that import none of it (Plan 00141). Ten plays carried the widening.
Found and defended under Defence Before Fix.

**How to fix a finding.** Teach the mapper the form: follow what the module runs, never its
package whole, and count a way of running a module the rule reaches that the mapper missed.

### coupled-pin-skipped-silently

**What it is.** A release pin (`files/usr/local/share/<tool>/<name>.pin`, the mapper's
`PIN_FILE`) that a play on the unattended allowlist (`helpers/self_update/unattended-plays.json`)
reads, and a play off it reads too, whose skipped reader the mapper's marker line does not name
with that pin (`SKIP-NOT-ALLOWED <play> coupled-pin <pin> ...`). What reads a pin is the mapper's
own `play_inputs`: the play text, a task file it includes, a vars file it loads. No pin is listed
by hand. Two pins are also coupled by value, with no play reading both: a pin's keys are named
for its tool, and a key named for its own tool and then for another pin's key (itself named for
that pin's tool) is its record of that value, so a bump changes both pins. `ccy-release.pin`'s
`ccy_teamchat_version` records `teamchat-release.pin`'s `teamchat_version`, the pair the Go test
ccy-release-drift holds equal (`affected_plays.value_coupled_pins`, read from the pin files'
top-level keys; a test holds that the drift test's constants name a pair it finds). An
allowlisted reader of either pin makes a reader off the list of the other a coupled skip. A pin
is also read through a Go module (`affected_plays.go_module_couplings`): a go.mod of the
checkout (not under `vendor/` or `testdata/`) that requires a module at the version a pin's
top-level key holds, where one `_` word of the key before its last is the module's name (the
last word of its path, a `/vN` dropped), couples the two. A require at a Go pseudo-version
(`vX.Y.Z-<time>-<12 hex>`, in its `v0.0.0-`, `-0.` and pre-release forms) couples the same way
with such a key holding a full 40-hex commit that the 12 hex digits start (as
`ccy_source_commit` would). `src-go/go.mod` requires
`lts-agentic-teamchat` at the version `teamchat_version` and `ccy_teamchat_version` name (the Go
test TestTheVendoredTeamchatIsThePinnedRelease holds the vendored one to the pin). Its readers
are the plays whose commands compile a package of that module's vendor tree, by the mapper's own
Go walk: today `play-agent-bus-element.yml` (agent-bus-lightning) and
`play-teamchat-element.yml` (teamchat-lightning), not every importer of
`tasks/build-go-command.yml`, since a command that imports nothing of the module cannot fall out
of step with it. For a module with no vendor tree, every play that builds from that go.mod
reads it. Both `require` forms are read; a `replace` of the module (of every version, or the
required one) decides what is compiled: a replacement's version couples, and a replacement by a
directory couples nothing (that Go test refuses a replace anyway). Such a read counts in the
mapper too, so a change to the pin alone puts the play on a `SKIP-NOT-ALLOWED ... coupled-pin`
line. The detector is `helpers/self_update/coupled_pins.py` (`python3 -m helpers.self_update.coupled_pins`, exit 1 on a finding; `--sweep` prints each value
coupling, each Go module coupling (`GOMOD <pin> <key> <go.mod> <module> <version>`), every pin and its
readers). Run by `tests/helpers/self_update/test_coupled_pins.py` (in `qa-helper-tests.bash`),
which proves the rule against its fixtures first. Value couplings chain: A coupled with B and B
with C make A and C partners. A test holds this checkout's couplings to exactly the teamchat
pair and the two Go module couplings of the teamchat module, and another its coupled skips to
an exact list, so a new one or a renamed key fails and a person looks.

**Limits.** A play off the allowlist that reads a pin through a reference the mapper cannot
follow is invisible to the reads, and the mapper collects such a reference only for a play it
runs or would run. The rule cannot say such a play reads a pin, so it is no finding: while any
pin has an allowlisted reader, the detector names each one on an `UNFOLLOWED <play> <where>`
line, and a real-tree test holds the list (today `play-self-update.yml`, whose one is the
password file path read from `ansible.cfg`), so a new one fails and a person reads it. The
cycle's first run (no `deployed` record) has no base commit, so the rule's changed-path check
does not apply to it; it runs every allowlisted play at HEAD's pins and announces the whole
coupled set instead, the mapper's answer for a change to every pin file (the set `--sweep`
reports), held by `test_cycle.py::TestFirstCycleCoupledPinSkip`. A Go module coupling is read only from a go.mod `require` and a
pin's key name: a pin that holds a module's version under a key that does not name the module,
or a version a command takes some other way (an ldflag set from a pin, a value read from a
release's files at play time), is not seen.
Such an ldflag is caught only when the play also reads the pin file, as
`play-claude-code-consumer.yml` does for ccc.

**Why it exists.** The unattended cycle runs only allowlisted plays, so a change to a pin two
plays read runs one and skips the other: `ccy-release.pin` moved ccy through
`play-claude-yolo.yml` and left the freeze tools of `play-podfreeze.yml` and
`play-lxcfreeze.yml` at the old release, and nothing reported the skip (issue #763). The teamchat
pin is caught even if `play-claude-yolo.yml` stopped reading it, through its value coupling
with the ccy pin. The element plays compile the teamchat module src-go vendors at the pinned
version, so a teamchat bump the claude play installs left their Lightning commands built on the
old one, unannounced, until the Go module coupling was read. Found and
defended under Defence Before Fix.

**How to fix a finding.** The mapper names the pin on the skipped play's line and the cycle
announces it (an alert naming the play and the pin, outcome `coupled-pin-skipped`), leaving that
play to the main run. Never answer a finding by adding the play to the allowlist: what runs
unattended is the owner's decision.

### suite-env-isolated

**What it is.** Every command `qa-all` and `qa-changed` start (each row of
`scripts/qa-gates.tsv`, each check and suite) runs in `gates.Isolation`
(`src-go/qa/gates/isolation.go`). It sets the locale to `C.UTF-8` (`LC_ALL`), and drops the
machine's `LANG`, `LANGUAGE` and `LC_*`. It drops every exported bash function
(`BASH_FUNC_*`), `BASH_ENV` and `ENV`, and `GIT_DIR` and `GIT_WORK_TREE`. It also replaces each PATH directory that holds a command
this repository ships with a stand-in that holds everything else in that directory. The
shipped commands are the rows of `scripts/go-binary-suites.tsv` and the files of
`files/home/.local/bin`. A suite therefore finds the checkout's copy it put on PATH itself, or
nothing, and never a copy a play installed. The distribution's own directories (`/usr/bin`,
`/bin`, `/usr/sbin`, `/sbin`) are kept, because no play installs a shipped command there.
Every command runs under the umask `077` (`gates.SuiteUmask`), the CCY container's and a host
`cc` session's, under which the suites were written and recorded, whatever umask started the
run: a umask is the process's, so each runner sets its own before its first
command (`Env.Umask`, `syscall.Umask` in its `main`; a run without one is refused) and every
command inherits it. `HOME` is kept, because the suites give the program under test a scratch `HOME`, and go and
semgrep keep their caches in the real one. The guard is a test of each runner over the real
table or a run world, on a machine with an installed `ccy-token-usable` on PATH:
`TestSuiteEnvIsolated*` in `src-go/qa/all` and `src-go/qa/changed`. Its findings start with
`suite-env-isolated:`, and it is part of the `go` gate.

**Why it exists.** Three suites passed in the container and failed on the owner's desktop,
from that machine's environment alone:

- `ccy-session-registry` used `sort` under `en_GB.UTF-8`, which puts `-oc` before `--opencode`.
- `ccy-token-mode`'s "not installed" case found the `ccy-token-usable` installed in
  `~/.local/bin`.
- In `ccy-token-usage-command`, Fedora's exported `which` function made the ccy front hand
  `--help` to the bash launcher (F-spec: an exported function is a run it cannot model).

The verdict was a property of the machine, not of the code. A static rule over the suites could
see an unpinned `sort`, but it could not see which PATH directory a lookup reaches or what
exported function a child inherits. The runner is the one place all three dimensions can be
fixed and checked. Found and defended under Defence Before Fix.

The umask was the fourth dimension. The ccy launcher's differential goldens record the mode of
every file the launcher creates, which its umask decides. They were recorded in a CCY container
(umask `077`), so the GitHub runner (`022`) failed `TestFrontParity` in every scenario. The
goldens stay as recorded: the runner pins the umask they were recorded under, and the suite
pins it itself as well (`TestMain` in `src-go/internal/ccylaunch/difftest`), so a direct
`go test` agrees with QA.

**How to fix a finding.** Run the command through the session's seam: `exec` in `qa/all`,
`runCmd` in `qa/changed`. Both apply the isolation, so never build a `proc.Cmd` that bypasses
them. A suite that needs a program finds it on a PATH it builds itself: its own stub directory
first, or a scratch directory for a program it needs to be absent. It never relies on the
caller's PATH lacking that program. A suite that compares sorted output to a fixed string pins
`LC_ALL=C` at the `sort`, because the suite is also run by hand.

### gitleaks-config-not-as-written

**What it is.** A place in `.gitleaks.toml` that gitleaks, at the version the CI workflow
installs, does not apply as written: a key it does not read (it drops one without a word, keys
matched without regard to case), or a global allowlist (no `targetRules`) that pairs `paths`
with `regexes` or `stopwords` under `condition = "AND"`, whose files `gitleaks dir` skips whole
before any rule runs. Run by `tests/helpers/gitleaks_config/test_config_as_written_rule.py` (in
`qa-helper-tests.bash`), which proves the rule against its fixture first and fails when the
workflow's gitleaks version moves off the one its schema was read from.

**Why it exists.** The containerwatch allowlist said `matchCondition = "AND"` and promised
that another secret in the same file would still be reported. gitleaks reads `condition`, so the
entry was an OR; and as a global allowlist, its path made `gitleaks dir` skip the whole file
anyway. A planted token in that file went unreported. Found and defended under Defence Before
Fix when the agent-bus v2 merge added its own fixture allowlists.

**How to fix a finding.** Spell the key as gitleaks reads it (`condition`, `regexTarget`,
`stopwords`, `targetRules`), and name the rule an allowlist answers in `targetRules`, so its
condition is applied to each finding. Prove the entry with a planted value in a scratch copy of
the tree: a different value in an allowlisted file must still be reported.

### push-without-qa-verdict

**What it is.** A push that moves a protected branch to a commit GitHub CI has not passed. The
protected branches are the release lines, the `exempt` list of
`scripts/branch-policy.toml` (F44, F43 and F42), read as branch hygiene and
`branch-delete-list` read it. Run by the `pre-push` hook (`scripts/git-hooks/pre-push`, after
the private-names scan) through `scripts/qa-push-gate.bash` (Go: `src-go/qa/pushgate`, command
`qa/cmd/qa-push-gate`). For each ref that moves a protected branch, the gate reads the runs of
`.github/workflows/qa.yml` through `gh api repos/<owner>/<repo>/actions/workflows/qa.yml/runs`
(owner and repo from the remote URL), unfiltered, newest first, 100 a page and at most 3 pages,
and keeps the push runs of the new tip; it stops at the first page holding a passing one. GitHub
is never asked to filter: it answers a filtered listing from an index that can lag by hours
(rule [github-runs-filtered-lookup](#github-runs-filtered-lookup)). That run is the diff
gate when the commit was pushed to a work branch (`qa-changed.bash` against the line's tip) and
the protected branch's own push run (against the head before it, the full suite when it changed
what judges everything); either counts. The gate reads each run's conclusion, never a check by
name. The commit passes when
any of those runs completed with success; otherwise the push is refused (exit 1) with the newest
run's state (queued, in progress, failed, cancelled) and its URL, or "no QA run" when there is
none. Only push runs count: a pull request's run judges a merge of the commit, not the commit.
**A docs-only commit** is judged like any other: qa.yml's push trigger has no `paths` filter
(issue #362; `TestAPushToAVerdictBranchIsNeverFilteredByPath` holds it), so a push of one to a
`ci/<topic>` branch runs the workflow, its scope job decides `docs`, the QA parts are skipped,
and the run concludes success. The gate has no local route and reads no file list.
gh failing or not logged in, a remote that names no GitHub repository, or an unreadable policy
is exit 2. A push to any other ref, a deletion, and a push that leaves a branch's tip where it
was are not judged. `qa-all.bash` still writes `qa-all-verdict.json` in the git common
directory (`src-go/qa/internal/qaverdict`) as a record of the last local run; it gates nothing.

**Why it exists.** Twice a coordinator pushed F44 after a FAILED qa-all run (Plan 00203's
journal; issue #187). The gate was `grep -E 'QA (passed|FAILED)' log && git push`: a grep of the
printed text matches the FAILED line as readily as the pass. The first defence read a verdict
file the local qa-all wrote; the owner then made GitHub CI's verdict the gate for a protected
branch: a local verdict and a CI verdict do not both count. The full suite took about an hour
on every push, so the owner then chose "diff gate, full after" (issue #245): CI's verdict on a
`ci/<topic>` branch is `qa-changed.bash` in diff mode on a clean checkout, and the full `qa-all.bash`
runs on the protected branch after the move, where a red run is fixed forward. Running the
whole suite again on a commit CI had just judged was busywork, so the owner then ruled that QA
proves the changes safe and nothing more (issue #552): the protected branch's push runs diff
mode against the head before it, and the full suite runs on a release, a tag, a manual run, or a
push that changes what judges everything (the full-run triggers of `.github/actions-qa-ci.yml`,
decided by actions-qa-ci's scope gate since the owner adopted its standard). The hooks-daemon
handler tests (which CI exempts with `QA_HOOK_HANDLERS_EXEMPT`) and `qa-deployed-drift` (which
reads the host) are covered by `qa-changed.bash` before each commit.

**How to fix a refusal.** Make the signed merge commit that lands the work on the line's tip,
push it to a `ci/<topic>` branch (CI runs on a push only to `ci/**`, the protected lines and
release branches; any other work branch push is a backup, issue #306), wait for CI, then push
that same merge commit:

```bash
git push origin origin/F44:refs/heads/ci/<topic>   # the line's tip first (ci-branch-not-at-line-tip)
git switch --detach origin/F44 && git merge --no-ff -S <topic>
git push origin HEAD:refs/heads/ci/<topic>
gh run list --workflow qa.yml --limit 300 --json databaseId,headSha,event,status,conclusion --jq '.[] | select(.headSha == "<merge-sha>" and .event == "push")'
# no run listed for the merge sha yet: wait a minute and list again; never fall back to a branch-wide watch
gh run watch <run-id> --interval 60   # then re-read that run's conclusion: land only on "success"
git push origin <merge-sha>:F44
git push origin --delete ci/<topic>
```

A docs-only commit added on top of a `ci/` branch that already ran CI starts no run (the push
filter leaves documentation out), so F44 refuses it with "no QA run": push the commit to a fresh
`ci/<topic>` started at the line's tip with the same two pushes.

A failed run is fixed on the branch and pushed again; the protected branch takes only a commit
CI passed. A red run on the protected branch after the move is fixed forward the same way. `QA_PUSH_GATE_EXEMPT=<reason>` passes the gate with the reason printed. It is set only
by the owner's tools (`scripts/release.bash`, whose release pull request CI judges, and
`scripts/mark-branches-superseded.bash`, which stamps retired branches), and it is an exception
awaiting the owner's decision (issue #187). An agent never sets it, and never pushes with
`--no-verify`.

### ci-branch-not-at-line-tip

**What it is.** A push that creates a `ci/` branch at a commit other than a protected line's
tip. Run by the same `pre-push` gate (`src-go/qa/pushgate/cibranch.go`). The tips are the
remote-tracking refs the checkout has of the remote, one per protected line
(`refs/remotes/<remote>/<line>`). When none is known (never fetched, or a push to a URL), every
start is refused until `git fetch`. Moving an existing `ci/` branch is not judged. A `git` that
cannot list the tips is exit 2.

**Why it exists.** The first reason is gone: qa.yml's push trigger once had a `paths` filter, so
a `ci/` branch created at a commit that carried no change started no run. It has none now, and
every push to `ci/**` starts one. What still holds is the diff base: `qa-ci-scope` bases a `ci/`
branch on the tip of the protected line it contains and refuses (C6, exit 1) a branch that
contains no line's tip, so a branch started at a stale base fails its whole CI run. This rule
refuses the same start at push time, before the run is spent. Checked by use, not by removal:
a new `ci/` branch started at a F44 tip that had since moved was refused here, and the branch
then built on the new tip passed `qa-ci-scope`. It is not dead; the rule stays, and only its
reason changed. Removing it would move the failure from the push to CI.

**How to fix a refusal.** Start the branch at the tip of the line the commit is built on, then
push the commit to it. The refusal prints both commands with the known tips:

```bash
git push origin origin/F44:refs/heads/ci/<topic>
git push origin HEAD:refs/heads/ci/<topic>
```

The commit's own push is the second step: it works only once the first has made the branch, and
the refusal labels it so. When the commit was at or under a line's tip that has since moved, the
refusal says that line has moved, names `git fetch` and a merge of the line into the commit, and
does not offer the commit's push.

### unsigned-commit-at-push

**What it is.** A push to a `ci/` branch or a protected line that adds a commit with no signature
(no `gpgsig` header). Run by the same `pre-push` gate (`src-go/qa/pushgate/unsignedpush.go`,
over `src-go/qa/unsigned`) and by CI's base job for a push of a `ci/` branch
(`scripts/qa-unsigned-commits.bash --head <commit> --base <base>`, Go: `src-go/qa/cmd/qa-unsigned-commits`), for a
push made from a clone with no hook; a failed base job fails the `QA` verdict. The commits judged are those the pushed commit has beyond the
protected lines' tips, the range F44's repository rule judges (with no tip known, beyond the
branch's own old tip). A merge commit counts like any other. A work branch is a backup and is not
judged. The refusal names each commit and says how to redo the range signed
(`git rebase --rebase-merges -S <tip>`); every commit rebuilt takes a new id, so a branch built
on them is rebuilt on the new ones. Whether GitHub can verify a signature is GitHub's to say: a
commit with no signature header can never be verified, so it is the certain fault and the only
one judged. `QA_PUSH_GATE_EXEMPT` passes the pre-push gate as for the other rules; CI has no
exemption.

**Why it exists.** F44's repository rule requires every new commit to carry a verified
signature, and nothing checked that before the push to F44 itself. A `ci/` branch with one
unsigned commit passed a full CI run (an hour or more) and was refused only at the last push; on
8 December a branch was refused for one unsigned merge commit deep in its history, every branch
built on it carried the same commit, and the whole line was rebuilt with new commit ids and run
through CI again (issue #601). The class is a protected-branch rule that the local gates do not
mirror.

**How to fix a refusal.** Rebuild the range signed, from the tip it names, then push again:

```bash
git rebase --rebase-merges -S <the line's tip>
git push origin HEAD:refs/heads/ci/<topic>
```

Set `commit.gpgsign` (and the signing key) in the clone's git configuration so a commit is signed
as it is made.

### protected-move-not-merge-commit

**What it is.** A push that moves a protected line to a commit that is not a merge commit whose
first parent is the line's old tip: a fast-forward to a topic commit, a rebase landing, a squash
or a cherry-pick. Run by the same `pre-push` gate (`src-go/qa/pushgate/mergeonly.go`), before
GitHub is asked: it reads the pushed commit's parents with `git rev-list --parents -n 1`. A line
created new has no old tip and a `ci/` branch is not a protected line, so neither is held to it.
`QA_PUSH_GATE_EXEMPT` passes the pre-push gate as for the other rules.

**Why it exists.** The owner's rule (10 December 2026): work lands on a protected line only as a
signed merge commit (`git merge --no-ff -S`), and linear history is banned. The repository
settings and the F-version ruleset allow merge commits only, but nothing refused a direct push of
a topic commit that CI had passed (issue #622).

**How to fix a refusal.** Make the signed merge on a `ci/<topic>` branch started at the line's tip,
wait for CI, then push that merge commit, as under
[push-without-qa-verdict](#push-without-qa-verdict).

### summary-count-omits-failure-source

**What it is.** A summary count that leaves out some of the failure sources it summarises, so a
failure reads as a failure of nothing. Run by `src-go/qa/all/headline_test.go` (in the Go gate),
which fails every gate of `scripts/qa-gates.tsv` alone in turn and requires qa-all's headline
to count that failure by its kind. A test is the detector because whether a count covers every
source is a property of the run, which no reading of the format string shows.

**Why it exists.** qa-all's headline printed the merged lint reports' error count, `✗ QA FAILED: 0 errors in 1814 files`, when the only failure was a helper-tests case (issue #183): a hard gate,
the helper suite or the drift check adds no lint error, and a failed stage was not counted at
all. Whoever read only the headline saw a failure with zero errors. Found and defended under
Defence Before Fix; `qa-changed`'s summary (it names every failing check) has no count to omit.

**How to fix a finding.** Count every kind of failure the summary covers, first, and label a
partial count as what it is: qa-all's headline is now `✗ QA FAILED: <K> gate(s) and <S> stage(s) failed; <E> lint errors in <N> files`, each kind named only when it failed.

### summary-counts-nongating-failure-as-pass

**What it is.** A run's closing line computed from the count of failures that gate the exit code
alone, so a unit that failed but deliberately does not gate (a read-only triage, an advisory
check, an upload that finished with errors) is reported as passed. Run by
`scripts/test-meta-deploy.bash` (gate `meta-deploy-queue`, and `qa-changed` when
`CLAUDE/Plan/meta-deploy.bash` changes): a plan whose triage exits 1 around a passing deploy
must keep exit 0, name the triage `FAIL ... non-gating`, count both triage runs in the closing
line and never close with "all N units passed". Its failing cases carry this identifier.

**Why it exists.** meta-deploy recorded a failed triage as a `note` row and closed `all 3 unit(s) passed.` over it (issue #203); a reader who stopped at the last line missed the failure. The
sweep found the same shape in `ftp-camera --copy` (a green "all uploads complete" over errored
files; `TestCopy` pins the fix) and `scripts/setup.bash` ("All preflight checks passed." after
an accepted version mismatch; host-only, fixed by reading). Sibling of
[summary-count-omits-failure-source](#summary-count-omits-failure-source).

**Toolchain gap, for the owner.** The defence is a test, which the method does not accept as a
detector, and it covers meta-deploy only. Two static forms were tried and neither holds the
class: a bash syntax-tree rule for a failure row appended to a results list with no counter
increment in the same branch matches meta-deploy's shape only (the ftp-camera and setup.bash
instances have no results list), and a text rule on closing lines (`all ... passed|complete`)
fires on every correctly guarded closing line, because whether the guard covers every failure
branch is data flow no detector here models (bash has no data-flow analyser; the Go analyzers
would need one per tool's own counters). Leaving the class undefended outside meta-deploy, and
not building that per-language data-flow rule, are the owner's decisions (issue #203).

**How to fix a finding.** Count every outcome the run records, gating or not, and derive the
closing line from all the counts: "all N passed" only when nothing failed, otherwise the passes
and each kind of failure by its own number, naming only those that occurred (meta-deploy:
`0 of 4 units passed; 1 failed, 1 skipped, 1 could not establish, 1 non-gating triage run failed.`,
issue #532). Keep the exit code as it is; a
non-gating failure is still a failure in the words.

### unit-name-with-suffix-read-as-email

**What it is.** The commit hooks' email pattern refusing a name that is not an address because
its exemption is anchored at the last suffix of the allowed shape: a systemd unit was exempt only
when the token ended at the unit type, so a file named after a template unit (the unit name, then
`.golden`) was refused by `pre-commit` and by `commit-msg`, which share
`scripts/git-hooks/lib/secret-scan.bash`. Run by `scripts/test-secret-scan.bash` (gate
`secret-scan-tests`), whose cases carry this identifier: template unit files with further
suffixes pass, and an instance unit with a suffix, a real address under a `service` label, an
`@.` shape that is not a unit type and a real address beside a template file are all still
flagged.

**Why it exists.** Plan 00246 keeps each template unit's golden text beside its test, and a test
naming that file was refused as "Email address" (issue #204); its author built the name in code
rather than bypass the hook, and the next author might not. A template's `@` is followed
directly by `.`, which no address can be, so that shape with any further suffixes is exempt.
`ExampleValues.md` lists the exempt shapes.

**Toolchain gap, for the owner.** The defence is a test, which the method does not accept as a
detector. Two static forms were tried: a rule over the scanner's allowance regexes for one
anchored at its last suffix fires on the reserved-domain allowances, which must stay anchored
(`example.com` then another label is a real domain); and the scanner itself run over every
tracked line its pattern matches (703 lines) finds no instance, because the hook refuses each
one at commit, so the tree never holds them. Whether to record this as an undefended class is
the owner's decision (issue #204).

**How to fix a finding.** Exempt a non-address name only in a shape no real address can take,
anchored, and add a case beside it that a real address in the nearest shape is still refused.
A name whose tail is domain-shaped (an instance unit followed by a suffix) cannot be told from
an address: build it in code from its parts.

### exempt-token-shields-glued-address

**What it is.** The email pattern stops at the next `@`, so a real address glued straight onto
an exempt name (a template unit file, a `git@host` remote) split into an exempt prefix and an
orphan `@domain` the pattern does not match, and the address passed both commit hooks. Run by
`scripts/test-secret-scan.bash` (gate `secret-scan-tests`), whose cases carry this identifier.

**Why it exists.** Found by the conformance review of
[unit-name-with-suffix-read-as-email](#unit-name-with-suffix-read-as-email): its new allowance
took any further suffixes, so a glued local part read as one, and the older `^git@host`
allowance had no end anchor at all. The filter now extracts each token with whatever is glued
on after a further `@`, and the git allowance is anchored, so every exemption judges the whole
token. Run over every tracked line the email pattern matches, the filter keeps the same lines as
before. The detector is a test, for the reason the parent entry gives.

**How to fix a finding.** Anchor every exemption at both ends of the token, and never shorten
the token the exemptions see.

### ssh-remote-after-escape-read-as-email

**What it is.** An ssh remote written in a string literal right after an escape
(`"...\ngit@host:repo.git"`) gave the email pattern the token `ngit@host`, since the escape's
letter is a valid local-part character, so the anchored `git@host` exemption never saw it and the
remote was refused as an address. Run by `scripts/test-secret-scan.bash` (gate
`secret-scan-tests`), whose cases carry this identifier: a remote after `\n` or `\t` passes, and
an address after an escape, an escaped `git@` with no `:` path, a letter-glued `git@` remote and
an address beside an escaped remote are all still flagged.

**Why it exists.** A Go test feeding a fake `git config` output holds such a string, and a
conflicted merge that re-scanned it was refused (issue #613). The filter now splits a backslash
and one letter from a following `git@<host>:`, so the token is `git@host` and the same anchored
exemption judges it; nothing else about the token changes. The detector is a test, for the
reason [unit-name-with-suffix-read-as-email](#unit-name-with-suffix-read-as-email) gives.

**How to fix a finding.** Recognise a non-address only in a shape no address takes (here the
remote's `:` path after the host), and add a case that the nearest real address is still refused.

### merge-scan-rescans-parent-content

**What it is.** A merge commit's secret scan judging content a parent already holds. A merge
with conflicts is committed through `pre-commit`, whose list holds every path the other parent
changed, so a string that passed (or was exempted) when it landed was judged again, while the
same merge without a conflict goes through `pre-merge-commit` and is not scanned. Run by
`scripts/test-secret-scan.bash` (gate `secret-scan-tests`), whose cases carry this identifier,
in a scratch repository with a real conflicted merge.

**Why it exists.** Concluding a merge of F44 into a work branch was refused for a test string
F44 already held (issue #613). In a merge (`MERGE_HEAD` present) the static patterns and the
private-identifier denylist now read each staged file through
`scripts/git-hooks/lib/staged-scan-content.bash`: a line that is also a line of the same path in
HEAD or in a `MERGE_HEAD` parent is blanked, so only the lines in neither parent (the
resolutions) are judged, at their own line numbers. A path neither parent has is judged whole.

**How to fix a finding.** Judge a merge by what it adds over its parents, never by the paths it
touches; a resolution that adds a flagged string must still be refused.

### tmpfs-file-bind

**What it is.** A systemd sandbox that binds a file (`BindPaths=` or `BindReadOnlyPaths=`,
`source[:dest]`) onto a destination inside a `TemporaryFileSystem=` path, or binds a source
nobody can say is a directory there. The rule is the kit's `testkit/unitsandbox`, vendored (`unitsandbox.Check`,
over unit text: a unit file, a drop-in, a YAML block, and a transient unit's properties written
as string literals in code or as `systemd-run --property=` arguments), run by the Go gate's
tests: `TestNoShippedUnitBindsAFileInsideATmpfs` (in `internal/checkoutguards`) sweeps every file but Markdown outside
`src-go/` and the trees git does not publish (`untracked/`, `.claude/`, `node_modules/`) that
sets `TemporaryFileSystem=`, plan folders included, since a plan's probe starts transient units
(a source is a file or a directory as `files/` ships it, or a directory listed with its maker
in `knownDirectories`; anything else, a code placeholder included, fails closed); teamchat's
units and a team's transient sandbox are judged on their rendered text by `unitfiles`'
`TestNoUnitBindsAFileInsideATmpfs`; and `TestEveryGoRendererIsJudged` refuses a Go file that
writes `TemporaryFileSystem=` with no such test (its scan is `unitsandbox.UnjudgedRenderers`, which
takes a module's tree, so each repository the module splits into runs it over its own). A change to a shipped unit runs the Go gate
(`scripts/qa-routing.tsv`). Run it alone with
`go -C src-go test ./internal/checkoutguards ./internal/teamchat/unitfiles -run 'Tmpfs|GoRenderer'`.

**Why it exists.** systemd must create the bind's mount point inside the tmpfs it has made, and
on systemd 259 it cannot create a file there when the tmpfs is read only: the first real run of
`teamchat-server@` exited 226/NAMESPACE (EACCES, no AVC). v1's `agent-bus-hs@.service` had the
same two binds, and so, through `sandbox_properties`, did its restore's transient unit, and Plan
00161's H3 probe bound five files so. Found and defended under Defence Before Fix.

**What it does not see.** A tmpfs in one file and a bind in a drop-in of another are not joined.
A property built from pieces (not one `Key=value` string per line), or passed as `-p` with the
value as the next argument, is not read. No runner check reproduces the 226/NAMESPACE itself:
that needs systemd starting a unit on a host, which no gate does.

**How to fix a finding.** Put the files in one directory and bind that directory over the whole
path, dropping the `TemporaryFileSystem=` line (`BindReadOnlyPaths=<dir>:/run/systemd/resolve`).
A directory bound inside a tmpfs is allowed; a file never is.

### pidns-idmapped-state

**What it is.** A systemd unit that sets `DynamicUser=yes`, a `StateDirectory=` and
`PrivatePIDs=yes` together, each read by its last assignment. The rule is
`unitsandbox.CheckPIDNamespace`, over the same unit text forms as tmpfs-file-bind and run by the
same gate: `TestNoShippedUnitSetsPrivatePIDsWithAnIdmappedState` sweeps every shipped file that
sets `PrivatePIDs=`, `unitfiles`' `TestNoUnitSetsPrivatePIDsWithAnIdmappedState` judges
teamchat's rendered units and a team's transient sandbox, and `TestEveryGoRendererIsJudged`
refuses a Go file that writes `PrivatePIDs=` with no such test. Run it alone with
`go -C src-go test ./internal/checkoutguards ./internal/teamchat/unitfiles -run 'PrivatePIDs|GoRenderer'`.

**Why it exists.** Since systemd 257 a dynamic user's state directory is an idmapped mount. With
`PrivatePIDs=`, systemd forks into the new PID namespace first and then writes the idmap's
`uid_map` by pid through the host's `/proc`, which the kernel refuses, so the unit exits
226/NAMESPACE (systemd issue 41014, open, reported on 257 to 262 on x86_64 and aarch64). Any two
of the three start. `teamchat-server@` failed so on its first deploy, with the restore's staging
unit, which copies the same sandbox, bound to fail the same way. Found and defended under
Defence Before Fix.

**What it does not see.** Directives split between a unit and its drop-ins are not joined. No
runner check starts a unit: the proof of the fault itself is the deploy and the upstream issue.

**How to fix a finding.** Drop `PrivatePIDs=`. Where the per-process isolation it gave matters,
give the unit its own user (a dynamic user per instance) and `ProtectProc=invisible`.

### go-minimum-above-provisioned-go

**What it is.** A Go minimum a host build demands that is newer than the Go the IaC guarantees
the host, `golang_min_version` in `vars/golang.yml` (Fedora's golang, which `play-golang.yml`
fails below): the `go` directive of any `go.mod` outside `vendor/`, `testdata/` and the trees
git does not publish, or a playbook's `*_go_min` variable recording the `go` directive of a
module the play builds. A `toolchain` line is not judged. The rule is
`TestNoGoMinimumAboveTheProvisionedGo` in `src-go/qa/toolchain`, run by the Go gate; its
fixtures are the `ProvisionedGoRule` tests beside it. `qa-changed` runs it for a change to
either module, `vars/golang.yml` or `play-md-viewer.yml` (`scripts/qa-routing.tsv`). Run it
alone with `go -C src-go/qa test ./toolchain -run ProvisionedGo`. Its partner,
`TestEveryWorkflowSetsUpTheGoFloor`, holds every workflow to `actions/setup-go` v6 or later on
`src-go/go.mod`, so CI's Go is that file's `toolchain` line, never a `go` directive.

**Why it exists.** Every host build runs with `GOTOOLCHAIN=local` (Fedora's own `go.env` sets
it too), so a `go` directive above the installed Go is a hard refusal, never a download.
`src-go/qa/go.mod` was raised to `go 1.26.11` to get CI onto a Go security release before
Fedora packaged it, and every stock Fedora 44 host then failed `play-python.yml`'s QA toolchain
verify (issue #249). Found and defended under Defence Before Fix.

**What it does not see.** A module built from a pinned upstream commit whose `go.mod` is not in
this repository is judged only through its `*_go_min` variable, which is a copy the play's
comment says to move with the pin.

**How to fix a finding.** Keep the `go` directive at or below `golang_min_version`. To run CI
or the images ahead of Fedora for a security release, raise `src-go/go.mod`'s `toolchain` line
(which CI's `setup-go` installs and the ccy image's builder stage matches, with the image's
`GO_VERSION` at or above it, [ccy-image-go-behind](#ccy-image-go-behind)); never a `go` line. Raise `golang_min_version` only
once Fedora ships that Go.

### ccy-release-drift

**What it is.** A version this repository records beside the pinned ccy release that is not the
one that release ships. The pin (`files/usr/local/share/ccy/ccy-release.pin`) carries
`ccy_container_version` and `ccy_teamchat_version`, copied at a bump from the release tarball's
Dockerfile `LABEL claude-yolo-version` and `ARG TEAMCHAT_VERSION`; the play
(`tasks/ccy-release-tree.yml`) refuses a tarball whose Dockerfile says otherwise. The rule finds:
this tree's `files/var/local/claude-yolo/Dockerfile` `LABEL claude-yolo-version` or launcher
`REQUIRED_CONTAINER_VERSION` not equal to `ccy_container_version`; a
`files/usr/local/share/teamchat/teamchat-release.pin` `teamchat_version` not equal to
`ccy_teamchat_version`; and a pin missing either line or holding one of the wrong form (the gate
cannot judge, so it fails). The rule is `TestTheTreeRecordsWhatThePinnedCCYReleaseShips` in
`src-go/qa/toolchain`, run by the Go gate; its fixtures are the `CCYReleaseDriftRule` tests beside
it. `qa-changed` runs it for a change to any of the four files (`scripts/qa-routing.tsv`). Run it
alone with `go -C src-go/qa test ./toolchain -run 'CCYRelease|PinnedCCYRelease'`.

**Why it exists.** Readers outside this repository take the tree's recorded container version as
the container the pinned ccy runs, and it fell behind at each pin (2.84.731 against the 2.84.734
that ccy v0.1.62 required; 2.84.732 against v0.1.63's 2.84.735). The host teamchat pin stayed at
v0.1.24 while the v0.1.63 image carried v0.1.25, so host seats and container seats would have run
two teamchat releases side by side. Found and defended under Defence Before Fix.

**How to fix a finding.** A ccy pin bump sets both pin lines from the new tarball, then brings the
tree's LABEL and `REQUIRED_CONTAINER_VERSION` to the new container version (with the
[ccy version bump](ContainerRules.md#ccy-version-bump-requirement) those two lines need) and bumps
`teamchat-release.pin` to the teamchat the image carries, verified as that pin's header says,
with src-go's vendored teamchat module to the same tag (`go get`, `go mod tidy`, `go mod vendor`;
`internal/installplay`'s `TestTheVendoredTeamchatIsThePinnedRelease` holds the two equal).
Never edit a pin line to match the tree.

**What it does not see.** Whether the two pin lines are the tarball's: QA never downloads the
release, so a pin bump that leaves them stale passes here and is refused only when a host runs the
play (`tasks/ccy-release-tree.yml`). The bump itself reads them from the tarball.

### teamchat-pin-floor

**What it is.** A teamchat pin below the oldest release the team may still run: `teamchat_version`
in `files/usr/local/share/teamchat/teamchat-release.pin` (the hosts) or `ccy_teamchat_version` in
`files/usr/local/share/ccy/ccy-release.pin` (the image) that is below `teamchatFloor`, missing, or
not a plain `vX.Y.Z`. The rule is `TestTheTeamchatPinsAreAtOrAboveTheFloor` in
`src-go/qa/toolchain`, run by the Go gate, with its fixtures beside it. Run it alone with
`go -C src-go/qa test ./toolchain -run 'Teamchat.*Floor|UnreadableTeamchatPin'`.

**Why it exists.** A teamchat release that writes a new key into its store is safe only when every
seat already runs a release that reads the key. teamchat tags such a release only after this
repository and ccy's each report their pins at or above the floor (teamchat's Plan 00002).
`ccy-release-drift` cannot stand in for it: two equal pins can both be too old.

**How to fix a finding.** Bump the pins to the floor or later, both together, as
[ccy-release-drift](#ccy-release-drift) says. The floor only rises, when teamchat's repository
names a new one.

**What it does not see.** A teamchat no pin names: a hand-placed binary, or an older image that is
still running.

### galaxy-requirement-unpinned

**What it is.** An Ansible role or collection installed from the Galaxy index, or at a name that
can move: a requirements file entry without its own source repository and a full commit, or an
`ansible-galaxy ... install` in a Dockerfile, workflow or shell script that names anything but
`git+https://<repository>,<full commit>`, or a `-r` file the rule does not read (one not named
`requirements*.yml`, outside the tree or held in a variable). The rule is `TestEveryGalaxyRequirementIsPinned` in
`src-go/qa/toolchain`, with its fixtures beside it, run by the Go gate. It also holds the project
image's commits equal to `requirements.yml`'s, and the self-update play's map of repository to
collection name complete. Run it alone with `go -C src-go/qa test ./toolchain -run Galaxy`.

**Why it exists.** An index outage stopped every install, CI and the project image included
(issue 342), and a range takes whatever the index serves that day.

**How to fix a finding.** Name the repository and the full commit of the release, as the comment
in `requirements.yml` says. A collection's own dependencies are named too.

**What it does not see.** A command built as a list in a playbook or in Go; a command handed to a
shell as one quoted text; an argument held in a variable is reported, not read; the value of a flag
the rule does not list, which it reports as a name; the collections the `ansible` Python package
carries, which follow its unpinned version.

### ccy-image-go-behind

**What it is.** A ccy image whose Go is older than a Go module the team works on from ccy
demands. The image's Go is the `ccy_image_go` line of `files/usr/local/share/ccy/ccy-release.pin`
(the `ARG GO_VERSION` of the pinned release's Dockerfile, which a bump copies; no release asset
states it), set up in the image with `GOTOOLCHAIN=local`. This tree's own Dockerfile is frozen and
is not read. The rule finds: a `ccy_image_go` older than `ccy_image_go_floor` in
`vars/golang.yml` (the newest `go` directive among the repositories the team works in, including
those Plan 00270 split out) or than the `go` directive of any `go.mod` here outside `vendor/`,
`testdata/` and the unpublished trees, or than `src-go/go.mod`'s `toolchain` line; a
`src-go/go.mod` with no `toolchain` line; and a pin with no `ccy_image_go` or one that is no Go
version (the gate cannot judge, so it fails). The Go download's checksum and the builder stage are
the ccy repository's to check. The pin's value is itself held to the release: the play
(`tasks/ccy-release-tree.yml`) refuses a tarball whose Dockerfile `ARG GO_VERSION` is not
`ccy_image_go`, so the gate never judges a Go the image does not have. The
image's Go may run ahead of the toolchain line: the toolchain line is fedora-desktop's own Go,
and a newer local Go builds a module whose `go` directive it meets. The rule is
`TestTheCCYImageGoIsNotBehind` in `src-go/qa/toolchain`, run by the Go gate; its fixtures are
the `CCYImageGoRule` tests beside it. `qa-changed` runs it for a change to the Dockerfile,
`vars/golang.yml`, the ccy release pin or either module (`scripts/qa-routing.tsv`). Run it alone with
`go -C src-go/qa test ./toolchain -run CCYImageGo`.

**Why it exists.** The image's Go was 1.26 under `GOTOOLCHAIN=local` while `actions-qa-ci`
needed `go 1.27`, so in the container its modules could not be built, tested or linted, and the
edit-time Go lint refused or skipped every write to them (issue #579). Found and defended under
Defence Before Fix.

**What it does not see.** The other repositories' `go.mod` files: their newest `go` directive
reaches the rule only through `ccy_image_go_floor`, which is raised by hand when one of them
raises its directive.

**How to fix a finding.** A pin behind the floor or a directive means the image needs a newer Go:
that is a ccy release (its Dockerfile's `GO_VERSION`), then a pin bump that sets `ccy_image_go`
from the new tarball. A `src-go/go.mod` toolchain line above the pin waits for that release too.
Never lower the floor to pass.

**Why fedora-desktop's own Go stays on 1.26 while the image's is 1.27.** Go 1.27 carries
Unicode 17. Two frozen trees (`src-go/extracted-trees.tsv`: removals only here, they live on in
the repositories Plan 00270 split out) fail under it: teamchat's escaper is reviewed for
Unicode 15 (`internal/teamchat/proto`, `TestUnicodeVersionIsPinned`), and the bus's Python
comparison differs where one Unicode edition leaves code points unassigned
(`internal/bus/pycompat`, `TestPythonUnicodeTables`). The toolchain line and the builder move to
1.27 once those frozen trees are deleted.

**The Go gate runs on the toolchain line, not the machine's Go.** A `toolchain` line is a
minimum, so under the image's `GOTOOLCHAIN=local` the container's Go 1.27 would run src-go's
tests itself, and the two frozen tests would fail locally while CI on 1.26 passed.
`scripts/qa-go-qa.bash` therefore runs go-qa through `qa-lock --toolchain-of src-go/go.mod`.
That sets `GOTOOLCHAIN` to `src-go/go.mod`'s toolchain line for that run only. go fetches that
release from the module proxy and checks it against the checksum database: a pinned, verified
fetch, with one pin. A `src-go/go.mod` with no toolchain line is exit 2. On CI and on a host
already at that Go, nothing is fetched. `TestTheGoGateRunsOnSrcGosToolchainLine`
(`src-go/qa/cmd/qa-lock`) holds the wrapper to it.

A direct `go test` of `internal/teamchat/proto` or `internal/bus/pycompat`, typed in the
container outside QA, runs on the image's Go 1.27 and fails on Unicode 17. That is accepted:
QA is the gate, and those trees are deleted soon. The selection goes away, with the 1.26 pin,
when they are.

### ccy-image-writable-kit

**What it is.** A ccy image whose files under a tree a check reads by mode are group- or
other-writable. teamchat refuses a group- or other-writable `settings.json` at seat start
(exit 78) and the supervisor refuses such a plugin. The rule finds, in
`files/var/local/claude-yolo/Dockerfile`: an archive unpacked into the builder's `/out/` (which
the image copies) not followed in its `RUN` by `chmod -R u=rwX,go=rX <dest>;`, and no
`find <tree> -perm /022` that fails the build for `/opt/claude-yolo/optional` and
`/opt/claude-yolo/supervisor-plugins`. The build-time `find` is the check of the built tree
itself. The rule is `TestTheCCYImageShipsNoWritableKit` in `src-go/qa/toolchain`, run by the Go
gate; its fixtures are the `CCYKitModeRule` tests beside it.

**Why it exists.** `git archive` writes its entries 0664/0775 and tar run as root keeps them, so
the pinned teamchat kit reached the image group-writable and every new or restarted teamchat
seat failed. Found and defended under Defence Before Fix.

**How to fix a finding.** Set the modes after the unpack with the chmod above, and keep the
`find` gate after every `COPY` into a mode-checked tree. A new such tree is added to
`ccyModeCheckedTrees` and gated the same way. Never loosen the reader.

### matrix-client-unlisted

**What it is.** A Matrix desktop client that a play installs and that
`src-go/internal/matrixclients/clients.json` does not list. That file is the one list of the Matrix
clients this repository installs: each client's Flatpak app id (its data under
`~/.var/app/<app id>`), any native install's folders, and whether it keeps its session in the
keyring. Every guard that keeps an agent away from a human's Matrix session reads it or is
tested against it. The rule is `TestEveryMatrixClientInstalledIsListed` in
`src-go/internal/matrixclientguards`, run by the Go gate. It reads every YAML file under `playbooks/`
and `tasks/`. A Flatpak installed by `play-matrix-clients.yml`, or by any task file it imports at
any depth, is a Matrix client whatever its name. Anything else installed in any play (a
`flatpak_app_id`, a flatpak or package module's `name`, an app id in a `loop`) is a Matrix client
when its name carries a known Matrix client's word (riot, element, nheko, matrix, fractal and the
others in `matrixWords`). `TestTheUnlistedRuleFindsItsFixture` proves it against
`src-go/internal/matrixclientguards/testdata/unlisted/`. A change to the Matrix clients play, the list
or a guard runs the Go gate (`scripts/qa-routing.tsv`). A Matrix client added to another play
is caught by the full gate (`qa-all.bash`), not by `qa-changed.bash` for that play alone. Run it
alone with `go -C src-go test ./internal/matrixclientguards -run Listed`.

**Why it exists.** The guards named only Element Desktop. `play-matrix-clients.yml` also
installed Nheko and Lightning, and a sign-in to either keeps a Matrix session that no refusal
detected and no deny rule named, so a cc host seat could run beside a session the owner's
consent never covered (issue #251). Found and defended under Defence Before Fix.

**How to fix a finding.** Add the client to `src-go/internal/matrixclients/clients.json` with its
data paths and keyring use (the v1 copy `helpers/pingbus/matrix_clients.json` is not held equal
and goes with v1). Then fix what `matrix-client-guard-uncovered` reports. A Matrix client installed as a package (an
RPM) has no Flatpak app id, and the list cannot express it yet: extend the list's format and
every reader together. A newly listed client is not covered by an owner's earlier consent, so
`cc --teams` asks the owner again (see `docs/agent-bus.md`).

### matrix-client-guard-uncovered

**What it is.** A guard that cannot read the Matrix client list at run time, and does not cover
exactly what the list says. These are cc's deny rules (`files/var/local/claude-code/cc-teams-settings.json`
of the pinned ccy release, read from its unpacked tree through `CCY_RELEASE_TREE`),
the member kit's launcher `agent-bus-claude` (which runs before pingbus and cannot read JSON),
which are checked against `src-go/internal/matrixclients/clients.json`. The tests are
`TestTheDenyRulesCoverEveryClient` and `TestTheKitLauncherCoversEveryClient` in the same package.
For each client the deny rules must hold a `Read` and an `Edit` rule on its Flatpak data and on
every native folder (and each `-<profile>` folder), plus `Bash(*<app id>*)` and
`Bash(*<parent>/<name>*)`. While any client keeps its session in the keyring they must also
hold the Secret Service denies. The launcher's `MATRIX_PROFILE_PATHS` and
`MATRIX_PROFILE_PREFIXES` arrays, each on one line, must be the list's paths and prefixes in
order. `TestTheDenyRulesCoverEveryClient` skips where `CCY_RELEASE_TREE` is not set, so a plain
`go test` does not judge the deny rules: `scripts/test-ccy-info-flags.bash` runs it with the pinned
release's tree and fails unless it passed (and fails on a tree with a rule removed). Run the
launcher half alone with `go -C src-go test ./internal/matrixclientguards -run KitLauncher`.
The one hole in those deny rules (`chat-client-info`, Plan 00265 R82) is held by the ccy
repository's tests from release v0.1.25: the app-id and data-path denies are still there, a
`flatpak run --command`, `flatpak enter`, `flatpak info` or data-path read naming a client is
still refused, and the command's own path passes every Bash deny. `src-go/internal/chatclientinfo`'s
`hole_test.go` keeps the half that is this repository's: the play installs the command where the
docs say.

**Why it exists.** These guards spell out the clients by hand, so a client added to the list
would reach every guard that reads the list but none of these (issue #251).

**How to fix a finding.** Add the rules or array words the message names, or copy the list over
its Go copy. Never drop a client from the list to clear a finding.

### matrix-client-named-by-hand

**What it is.** Code that spells out a listed client's app id or a native folder
(`.config/Element`) when it is not the list, its Go copy, a guard covered by
`matrix-client-guard-uncovered`, or a file declared in
`src-go/internal/matrixclientguards/testdata/client-specific.tsv`. Those declared files configure a
client itself (Element's profiles, launchers and team CA, the installs), so they are not guards.
The test is `TestNoGuardNamesAClientByHand`. It reads `helpers/`, `src-go/`, `files/`,
`scripts/`, `tasks/`, `playbooks/` and `run.bash`, leaving out tests, fixtures, `testdata/` and
`vendor/`. Run it alone with `go -C src-go test ./internal/matrixclientguards -run ByHand`.

**Why it exists.** A guard that names one client by hand covers that client alone. That is how
pingbus's refusal, the status line's twin of it and the kit launcher came to cover Element and
nothing else (issue #251).

**What it does not see.** A client named in words ("Element") in text a person reads, such as a
consent screen or a refusal. Those texts are built from the list's names (`matrixclients.Names`,
`matrix_clients.names`); review keeps them so.

**How to fix a finding.** In a guard, read the list: `helpers.pingbus.matrix_clients` in Python,
`internal/matrixclients` in Go. A file that configures one client itself gets a row in
`client-specific.tsv` with what it does. A guard never gets a row.

### matrix-client-copy-differs

**What it is.** The list has three copies: `vars/matrix-clients.json` (the neutral one, which the
v2 Element play reads), `helpers/pingbus/matrix_clients.json` (v1's, packaged with pingbus) and
`src-go/internal/matrixclients/clients.json` (embedded in the Go tree bound for ccy). The test
`TestEveryCopyOfTheListIsTheSame` fails when any copy's bytes differ from the neutral one's, and
`TestTheCopyRuleFindsAChangedCopy` proves it names a changed copy.

**Why it exists.** Each guard covers what its own copy says, so a client added to one copy alone
leaves the guards reading another uncovered. Plan 00270 Task 4.6 leaves one copy (issue #677).

**How to fix a finding.** Make the change in all three copies together; never drop a client to
make them agree.

---

## Changing a Gate

A gate is what `CLAUDE.md` makes mandatory before every Bash/Python/Ansible
commit. A bug in one is worse than a bug in the code it checks, because it is
silent: the gate returns a confident exit code either way. Two failure modes
have already shipped here, and every change to a gate is measured against them.

**A gate that scans nothing and reports a pass.** `find -path` matches the
**whole** printed path, so an unanchored `*/untracked/*` exclusion once excluded
an entire checkout — this repo is vendored at `untracked/repos/fedora-desktop`
inside another project, and every bash file went unscanned with exit 0
throughout. Anchor repo-root-relative exclusions to `$REPO_ROOT` (the shared
exclusion test of the Go discovery (the kit's `qakit/discovery`) tests the repo-relative path
for this reason; it never sees an ancestor of the root) and leave only genuinely any-depth names (`.git`, `node_modules`, `__pycache__`, `.venv`,
`venv`) unanchored. **Never remove a zero-file guard** to make a gate "work"
somewhere — zero is the signal.

**A gate that scans the wrong things.** `qa-python.bash` once had two discovery
passes and only one carried the venv exclusions, so it linted third-party `pip`
scripts; `qa-ansible.bash` once matched a *comment* documenting the removal of
`ignore_errors: true`. Keep multi-pass discovery on one shared exclusion list,
and strip comments before matching a source pattern — after checking whether
the annotation you rely on (`# FAIL-FAST-OK:`) itself lives in a comment.

**Prove a change with a control that could have failed.** A gate turning green
proves nothing on its own. Build a fixture and check that the gate
**discriminates**: the bad case flags, the good case does not, and the
near-miss cases (annotated, or with an unrelated trailing comment) each behave
correctly. A uniform failure across unrelated assertions means you broke the
fixture, not that the checks work.

**Most gates have no tests of their own**; their fixes were proven with
hand-built fixtures that were then discarded. If you are changing one, consider
whether the fixture should become permanent. `qa-docs.bash` is the exception
and the model: its logic lives in the Go package `src-go/qa/docs` (specification
`SPEC-qa-docs.md` in Plan 00192, expectations D1-D25) with unit tests beside it and real-git
tests in `src-go/qa/cmd/qa-docs`, which the Go gate runs. Its slug cases are pinned
against anchors observed working in rendered documents, because that checker's
first implementation was wrong in the same way as the defects it hunts and
under-reported them.

---

## The QA Toolchain Is Pinned, Because a Verdict Belongs to Its Binary

`/.qa-versions` is the single source of truth for the version of every tool a gate
runs — ruff (`qa-python`), semgrep (`qa-patterns`), shellcheck (`qa-bash`), golangci-lint (the hooks
daemon lints every Go edit with it; a Go test in `src-go/qa/toolchain` holds the pin equal to the one
go-qa-ci installs for the Go gate, so neither moves alone). Four
consumers read it, so none can drift from the others:

| Consumer                            | Role                                                                            |
| ----------------------------------- | ------------------------------------------------------------------------------- |
| `scripts/qa-toolchain.bash`         | asserts the machine, every `qa-all` run                                         |
| `playbooks/imports/play-python.yml` | installs it on the host (the Go toolchain via the `play-golang.yml` it imports) |
| `.claude/ccy/Dockerfile`            | bakes it into the CCY image                                                     |
| `.github/workflows/qa.yml`          | installs it in CI                                                               |

Unpinned, the divergence is silent: each environment is confident and they
disagree. shellcheck 0.9.0 and 0.11.0 reported 173 and 141 issues on the same
tree. Tools no gate runs (ansible-lint, yamllint) are deliberately **not** in the
file: asserting them would gate on nothing, and a standalone pinned ansible-lint
would carry its own ansible-core beside the one `run.bash` injects into `ansible`.

`ruff.toml` additionally enumerates `select` explicitly (`E4`, `E7`, `E9`, `F`)
so the ruleset does **not** drift with ruff's own default set — an unenumerated
default once turned `main` red with no commit behind it. The version is pinned
on top of that, because a bump can change how the same selected rules behave.

If an assertion fails, match the pin — do not "fix" findings a different binary
invented. **Bumping a pin is a deliberate act**: change the value, triage
whatever the new version reports, and rebuild the CCY image (`ccy --rebuild`),
or every container keeps asserting the old value and fails.

Host and container are brought into line by `./playbooks/imports/play-python.yml`
and `ccy --rebuild` respectively; the gate's failure output names both.

On the host, `play-python.yml` also `pipx pin`s the ruff and semgrep venvs,
because `shutdown-with-update` runs `pipx upgrade-all` and would otherwise move
them off the pin. pipx refuses to `reinstall` a pinned venv, so a rebuild after a
Fedora upgrade unpins first and re-runs the play to re-pin — the steps are in
[docs/post-upgrade.md](../docs/post-upgrade.md).

A tool the play finds at another version is **removed, then installed**, never
`install --force`d: under pipx's uv backend `--force` re-runs `uv venv` on the
existing venv, which uv refuses ("A virtual environment already exists"), and pipx
then will not remove a venv it did not create, so the play would fail instead of
converging. `test-qa-tool-pin-converges.bash` holds the play to that shape. If that
error comes back, start from Plan 00142
([Completed/00142-qa-tool-pin-does-not-converge-under-pipx-uv](Plan/Completed/00142-qa-tool-pin-does-not-converge-under-pipx-uv/)):
its `reproduce-pipx-uv.bash` replays the play's tasks against a real pipx and uv
offline.

Suppression comments (`# noqa`, `# type: ignore`, `# shellcheck disable`) are
blocked by the hooks daemon at `Write`/`Edit` time. Fix the code, or exempt the file in
`ruff.toml` with a stated reason. The shell gate also enforces the ban itself, past the
daemon: `qa-bash.bash` fails any `# shellcheck disable=` directive that
`scripts/shellcheck-disable.allowlist` does not record. The list is a ratchet like
`scripts/bash-limits.allowlist`: each record is a path, a count of directives and their codes;
it may be lowered by hand when a directive is removed (the gate fails on a record above what
the file holds) and never raised or added to (the gate compares it with `QA_BASH_LIMITS_BASE`, the same base CI sets for the
bash-limits list, else the merge-base).
`disable=all` is never allowable, even listed, and a `# shellcheck shell=` that contradicts a
shebang (`shell=bash` on `#!/bin/sh`) fails; `shell=` on a file with no shebang is correct use.
To get a new directive in, fix the code instead. A `.shellcheckrc` is never a place for
suppressions: the gate runs `--norc`, so any such file is ignored (the one that sat beside
`claude-yolo`, comments only, was deleted).

---

## GNOME Shell Extension JavaScript

Run ESLint via the binary directly (NOT `npm run lint` — blocked by hooks):

```bash
cd extensions && node_modules/.bin/eslint speech-to-text@fedora-desktop/extension.js
```

---

## Helper Unit Tests + Extension Version Compatibility

**Both of these now run inside `qa-all.bash`** (Plan 00081 F11) — you do not need
to invoke them separately. The commands below are for running one on its own
while iterating.

Helper packages under `helpers/` are stdlib-only (`helpers/CLAUDE.md`). Their unit
tests are namespace-package modules, so `unittest discover` cannot collect them —
run them with the dedicated runner, which enumerates `tests/helpers/**/test_*.py`
and runs them by explicit module name:

```bash
./scripts/qa-helper-tests.bash
```

A separate **static** gate confirms every `extensions/<uuid>/metadata.json`
declares support for the GNOME Shell major that this branch's Fedora release ships
(`vars/fedora-version.yml`). It is session-free (unlike the runtime
`helpers.gnome.verify_extension`), so it runs in CI on the repo source:

```bash
python3 -m helpers.gnome.check_extension_compat
```

The Fedora→GNOME-Shell map lives in `helpers/gnome/fedora_compat.py`
(`FEDORA_TO_GNOME_MAJOR`). When cutting a new `F<N>` branch, add that release's
GNOME major there — an unmapped Fedora version fails the gate by design, forcing a
human to confirm the GNOME version. Both run automatically in the `helpers` CI job
(`.github/workflows/qa.yml`).

---

## Retired: the CCY ctrl+z patch gate

`./scripts/qa-ctrl-z-patch.bash` and its `scripts/qa-ccy/` npm harness were
deleted in CCY 3.42.0 along with the patch they tested. The gate existed only
because the patch rewrote an anchor inside a minified upstream artifact and had
to be re-proven against each Claude Code release. Suppressing ctrl+z is now the
hooks-daemon PTY supervisor's job, outside Claude Code entirely, so there is
nothing version-coupled left to gate — see
[ContainerRules.md](ContainerRules.md#ctrlz-sigstop-suppression-is-the-supervisors-job--do-not-re-add-a-patch).

---

## `qa-changed.bash` — diff-scoped QA while iterating

`./scripts/qa-changed.bash` runs only the checks the changed files need, before each commit, and
GitHub CI runs it in diff mode (`--base <the protected line's tip>`) as the gate on a work
branch; the slow `qa-all.bash` runs in CI after a protected branch moves. It is Go
(`src-go/qa/changed`, command `src-go/qa/cmd/qa-changed`, in the nested QA module): the script
is a small wrapper that builds the command into a private directory under the cache and runs it,
through the shared `scripts/lib/go-tool.bash` (which `qa-bash-limits.bash` uses too), so callers, flags, streams and exit codes are the ones agents,
hooks and humans always used. Changed files are `git diff --name-status --no-renames HEAD` (a
rename is its old name deleted and its new name added) plus untracked, not-ignored files; `--base <ref>` (e.g. `origin/F44`) diffs from where HEAD split from that ref
so a burst of local commits is covered (issue #675: a ref that moved on since the split is not
diffed against itself, which would judge its own new changes, reversed, as the branch's; the plan
line then names the split commit; a ref sharing no commit with HEAD is exit `2`), `--plan` prints the chosen checks without running them, `--files F...` names
the files explicitly (flags may follow them; `--` ends the flags), `--only IDS` plans only the
named checks (comma-separated check ids) and no suite, and `--except IDS` every check but those,
and the suites (`--only A` and `--except A` together plan each check and suite once: CI's parallel
diff parts). A name that is no check id is a usage error. A git failure or a bad ref is
exit `2`, never "nothing to check". So is an empty default diff (no `--base`) while HEAD holds
commits a protected line on origin lacks (a commit leaves the tree equal to HEAD, so the work
just committed diffs to nothing; the error names `--base origin/<line>`), or while no protected
line of `scripts/branch-policy.toml` exists on origin; a `--base` given on purpose keeps the
quiet "nothing to check" (issues #561, #583). Exit `0` pass or nothing changed, `1` a check failed, `2` bad
usage, a needed tool missing, or a gate that could not run (it exited 2 itself; reported as
`could not run (exit 2)`, and a failed check outranks it). Every selected check runs, in a fixed
order and one at a time (as in `qa-all.bash`), so one run names everything broken; each has a
time limit (`QA_CHANGED_TIMEOUT`, `30m` by default, `0` disables) and is killed with its
children when the limit passes. A check cut off at its limit gave no verdict, so it counts as one
that could not run (exit `2`, outranked by a failure), and its line names `QA_CHANGED_TIMEOUT=0`
to judge it with no limit (issue #625). The tools every planned check needs are checked once, before the first
check runs.

| Changed file                                                                                                                                                                                      | Checks                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Shell (`.sh`/`.bash`/shebang)                                                                                                                                                                     | the toolchain pin, `bash -n`, shellcheck (`error`/`warning` gate, as in `qa-bash.bash`), the semgrep bash rules via the same temp-mirror idea                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| Python                                                                                                                                                                                            | the toolchain pin, ruff, and the mirrored `tests/helpers/x/test_y.py` for `helpers/x/y.py` (a changed test runs itself)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| Playbook yml                                                                                                                                                                                      | `qa-ansible-syntax.bash` on it (named; the gate's prerequisites apply), `qa-ansible.bash` and `qa-docs.bash` whole                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| Task / vars yml                                                                                                                                                                                   | `qa-ansible-syntax.bash` on every playbook naming the file by basename (one level), `qa-ansible.bash` whole; a deleted play, task or vars file, the playbooks still naming it (an import of a missing file fails the syntax check)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| Markdown                                                                                                                                                                                          | `qa-docs.bash` whole                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `.js`/`.mjs`                                                                                                                                                                                      | `node --check`; under `extensions/`, the project's eslint on those files with the js gate's pins; a change to the js tool, its wrapper or `extensions/.eslintrc.json` runs `qa-js.bash` whole                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `src-go/`, any file                                                                                                                                                                               | `qa-go-qa.bash`, in go-qa's diff mode against the same base (the changed packages and their importers, `-race` on the changed packages only; the five `when = "full"` stages of `go-qa.toml` are left to `qa-all`; everything when a `go.mod`, the go-qa configuration or any file of the qa module `src-go/qa` changed, since the qa module is the rule source; a narrowed run, possible only for a root-module change, measures the 90% coverage floor over the changed packages' `-coverpkg` subset, not the whole module, so it can fail where the full gate passes), plus the packages a routed file outside `src-go/` names (below), whole for `--files` or a file whose row says `@full`; and the suites of every command whose build closure holds the file (`go list -deps`, `scripts/go-binary-suites.tsv`)                                               |
| The ccy launcher, its `lib/*.bash`, its Dockerfile                                                                                                                                                | `qa-go-qa.bash` in diff mode with the packages that run them, as their routing row names (`internal/ccylaunch/...`, whose differential harness `difftest` runs the launcher over its scenario matrix, and the packages that source two libraries as parity references)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `src-go/go.mod`, `go.sum`, `vendor/`, the allowlist                                                                                                                                               | `qa-go-deps.bash` and `qa-go-vuln.bash` whole (the allowlist: `qa-go-deps.bash`; `src-go/qa/go.mod`, govulncheck's pin: `qa-go-vuln.bash`)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `CLAUDE/Plan/` `*.py`, `*.bash`, `*.sh`; `helpers/pingbus/`, `helpers/agent_bus*`                                                                                                                 | `qa-plan-tests.bash` whole (the plan tests load the `.py` and bash checkers beside them, and those checkers import the agent-bus helpers; the glob also matches `Completed/` and the plan tooling, which the gate does not read). Other repository files a checker reads (Go sources and goldens, the launcher, pins), and an extensionless Python checker, do not select it: `qa-all.bash` runs it whole                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `*.py`, `*.bash`, `*.sh` under `CLAUDE/Plan/`, `tests/` or `scripts/`                                                                                                                             | the two checker sweeps alone, `tests.helpers.plan_acceptance.test_cited_constant_copy_rule` and `test_plain_member_bundle_rule` (`unit-tests:<module>` on the row), so a checker copying a product value fails on its own branch. An extensionless shell checker does not select them: `qa-all.bash` runs them whole                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `.claude/hooks/handlers/`, any file                                                                                                                                                               | `qa-hook-handlers.bash` whole (the handlers' Python also gets its per-file ruff and unit-test routing)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `src-go/`, `helpers/`, `files/var/local/claude-yolo/`, `files/opt/claude-yolo/`, `vars/fzf-pin.yml`, `scripts/git-hooks/`, `scripts/qa-ccy-version-base.bash`, `scripts/qa-ccy-version-bump.bash` | `qa-ccy-version-bump.bash <base>` (issue #428): the pre-commit hook's ccy version gates over the change from the same base, judged as one commit (the work tree as a commit would take it), so a ccy program or image change made where no hook ran still fails without `CCY_VERSION`, or without the Dockerfile LABEL and `REQUIRED_CONTAINER_VERSION` moved together. The roots only start it; which file owes which bump is the hook libraries' (`scripts/git-hooks/lib/ccy-image-staged.bash`, `image-source-paths`). A local `./scripts/qa-changed.bash` with no `--base` judges only the work tree against `HEAD`, so commits already made in a checkout that runs no git hooks (R52, #427) are judged only by `./scripts/qa-changed.bash --base origin/F44` or by CI. `qa-all` has no base, so CI's full run judges the pushed range in the workflow instead |
| Any bash file, the allowlist                                                                                                                                                                      | `qa-bash-limits.bash` whole                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| Any non-markdown file                                                                                                                                                                             | each `test-*.bash` suite and hard gate script that `scripts/qa-gates.tsv` lists and whose text names the file by path or basename, or reaches it through a glob or a directory under a repository-rooted variable (`cp "$REPO_ROOT"/helpers/self_update/*.py`, `cp -r "$LIB_DIR"`; not under `src-go/`, which goes by build closure), and any suite that itself changed                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| Any file, markdown included                                                                                                                                                                       | every helper test module whose code names the file whole in a string or builds its path, and `qa-plan-tests.bash` whole for such a plan folder test (below)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |

The classification is data, not code: `scripts/qa-routing.tsv` (the rules, in order: which
files get which checks, which are covered, which honour an excluded tree) and
`scripts/qa-trees.tsv` (the excluded trees, one list, read by the Go readers in
`qa/changed`, `qa/patterns` and `qa/internal/repofiles`; a table with no `shell` row or no `python`
row is exit 2 in all of them). All load
strictly, a malformed row is exit 2 naming the line. A shell script under `src-go/` (a testdata
stand-in) is ended by the `first src-go/*` row, so an `also @sh:src-go/*` row (the scoped
predicate `@sh:<glob>`) gives it the shell checks and the shell-kind post rules as well as `go`
(issue 585).

**A Python test that reads a changed file** (issue #334). Any changed file, markdown included,
selects every helper test module (`tests/helpers/**/test_*.py`, by name in `unit-tests`) and runs
`qa-plan-tests.bash` whole for every active plan folder's test (`CLAUDE/Plan/<NNNNN>-*/**/test_*.py`)
whose code reads it: names the path whole in a string literal holding a slash (`"docs/agent-bus.md"`,
`"./run.bash"`; not inside a longer path, and not in a comment or a docstring, which are prose;
a bare `"CLAUDE.md"` is any directory's file, most often a scratch tree's), or builds it from the test's own location through constants
(`REPO_ROOT = pathlib.Path(__file__).resolve().parents[3]`, then `REPO_ROOT / "docs" / "agent-bus.md"`,
`os.path.join(os.path.dirname(__file__), "..", "x")`, `.with_name`, `.joinpath`, a constant holding
the string). A built path whose next segment is not known (`ROOT / "docs" / name`) reaches its
directory. The repository root alone, and the test's own directory alone, reach nothing. The
plan says `note: <module> reads <file>`. The reader is `pyReaches` in `src-go/qa/changed/pyreach.go`.
A test that builds its path at run time from data (a walk, a listing, `git ls-files`) is not seen.
It takes an explicit `unit-tests:<module>` row (or a `plan-tests` row for a plan checker's
product files): the rows under the issue 334 comment of `scripts/qa-routing.tsv` were found by
running every helper and plan test under a Python audit hook and keeping each file a test's own
code opened that the scan does not route. The whole-tree rule sweeps keep their kind rows only:
what else they read is left to `qa-all.bash`. A plain basename (`README.md`) is no mention, so a
docs change selects only the few tests that read that doc.

**A named test module.** A checks entry `unit-tests:<module>` (a dotted `tests.<pkg>.test_<name>`)
runs that module for any file the row matches, whatever the file is: the form for a sweep test
that judges a whole kind of file, which no mirror rule would find. A plain `unit-tests` still
adds only the mirrored module of a Python file. A post row names no module, a module row takes
no `rel:`, and `TestEveryRealNamedTestModuleExists` fails on a module that is not a file.

**A Go test that reads a file outside src-go/** (issue #670). go-qa's diff mode sees only
`src-go/`, so such a file reaches its readers only by a `go` row whose fifth column names their
packages. Two tests over the real tree hold the rows, both reading each package's Go source for a
path it names, whole in a string literal or built by a `filepath.Join`/`path.Join` of literals
(`"..", "..", "tests", "fixtures", "x"`). `TestEveryRealGoReaderOfARoutedFileIsNamedOnItsRow`:
a row that routes a file to go names every package that names it. `TestEveryFixtureAGoTestReadsIsRoutedToItsPackage`:
every fixture under `tests/fixtures/` a package names is routed to go with that package, and every
fixture directory has a reader the scan sees (one with none means the scan missed its reader). One
`tests/fixtures/*` row names every fixture reader, and runs `qa/changed` too, so a fixture change
runs both tests. A sample path in an in-memory tree is no reader (`goMentionsOnly`). The second
test stops at `tests/fixtures/`, because elsewhere a named path is as often a sample, a prefix or
a fake tree's entry as a read. A third test judges reads, not names (issue #674):
`TestEveryFileAGoTestReadsRunsThatTestWhenItChanges` (`goreads_test.go`) parses every package's
`_test.go` files for a call of `os.ReadFile`, `os.Open`, `os.OpenFile`, `fs.ReadFile`, or a package
function whose read builds its path from one of its parameters (`readRepo(t, rel)`), with a path
argument that folds to a constant (literals, constants, sums, and a `filepath.Join`/`path.Join`
whose arguments after a leading root are constants) and names a regular file. Each such file must
reach its reader when it alone changes: through go-qa's diff mode (the Go source of the reading
package or of one it imports, a file one of those embeds, the reader's own testdata, or a module
or lint configuration, which widens diff mode to every package), or through a `go` row naming
the package. A range over a literal list of such paths is read for each, and a `filepath.Glob`
pattern reads every file it matches. A read built from a parameter of the function making it is
its callers' read, judged where they call it. A read whose path is built at run time is not seen;
the test's log line counts them. A `Join` whose leading root is a variable is resolved from the
repository root, so a scratch file named like a repository file looks like a read: such a pair is
listed, with why, in `goNotReads`, and a glob whose matches are only listed (their mode, not their
content) in `goNotReadGlobs`. A package named on a row that matches only `src-go/` files must have
a read there that diff mode does not reach, so a needless name fails too.

A test that walks a tree names no file, so neither scan sees it (issue #737). Its files are on a row
with the flag `walked`, and `treeWalkers` in `src-go/qa/changed/walkers_test.go` says what each walk
opens: a file a walk opens whose change does not run the walking package fails. A Go test that lists
files and is neither there nor in `ownTreeWalkers`, with the tree it lists, fails too. A package that
names one file of a walked row needs a row of its own for that file. A test that judges the names of
files and reads none has a row with `walked,names-only`, which matches only a file the change adds or
deletes. A walk in a helper that is no
`_test.go` file is not found by itself: give it a `treeWalkers` entry by hand.

All these tests live in `qa/changed`,
which a change to a Go test elsewhere does not run in diff mode: a new reader of an existing
fixture, added with no fixture change, is caught by a full run, not by diff-mode QA.

**A change to the trees table's comments alone** (issue #413). `scripts/qa-trees.tsv` decides
what every gate reads, so a change to its rows plans every gate its rows name whole, the whole Go
gate among them. A change to its comments or blank lines alone changes nothing a gate reads: the
command reads the table at the base (`git show <base>:scripts/qa-trees.tsv`), parses both texts
with `qatrees.Parse`, and when the rows are equal routes the file by its `comments` row instead
of its `also` and `first` rows. That row runs only the table's own checks: the go check in diff
mode with `qa/ghscopes` and `qa/bashlimits`, the [qa-trees-drift](#qa-trees-drift) tests, which
load the real table strictly and so are its syntax check too. The plan says
`note: scripts/qa-trees.tsv: only its comments or blank lines changed`, and the semgrep rule gates
no longer count the table as a change to themselves. The post rows (gitleaks) and the suites that
name the table still apply. Any doubt plans the whole set, with a note: an explicit `--files`
list (no base), a base git cannot show (a new table, a bad ref), or a text either side that
`qatrees.Parse` refuses. Only a file the command can compare by its rows (`rowComparers` in
`src-go/qa/changed`) may have a `comments` row; loading refuses any other.

**The go packages column.** go-qa's diff mode sees only `src-go/`, so a routing row that sends a
file outside it to the `go` check carries a fifth column: the src-go packages whose tests read the
file, comma-separated and relative to `src-go` (`internal/toolrange`, or `internal/bus/...`
for every package below a directory). `qa-changed` passes their union, sorted, to go-qa as
`--also-packages` (go-qa-ci's flag; it runs them and their importers, not under `-race`, and does
not count them for coverage, since none of their statements changed). The value `@full` instead
runs the whole Go gate; it is kept to the files that can change every Go result: the three routing
tables (`qa-routing.tsv`, `qa-trees.tsv`, `qa-gates.tsv`), `scripts/qa-go-qa.bash` and
`.qa-versions`. The column is required on such a row (a predicate or `@listed` row counts as
outside), so a new outside row cannot fall back to a silent default, and refused on a row that does
not route to go. A row matching only `src-go/` files may carry it too (issue #674): diff mode
reaches a package through a src-go file only when it is Go source of the package or of one it
imports, a file one of them embeds, or its own testdata, so a test reading a table, another
package's testdata or another package's source is named on a row. An
explicit `--files` list keeps the whole gate: go-qa's diff mode reads git, not the list. A reader
left off a row is a test a change would never run, so `TestEveryRealGoReaderOfARoutedFileIsNamedOnItsRow`
(`src-go/qa/changed/realtree_test.go`) fails when a src-go package's Go source names, in a string
literal, a path a row matches without that package on the row; a path a test builds from pieces
is not seen there and is named in the row's comment, and a package that only names a path as a
sample is listed with its reason in the test. A stale package name fails
`TestEveryRealGoPackageColumnNamesPackagesThatExist`, and go-qa refuses one at run time. A deleted file has nothing left to check
but still owes the whole gates it implies (the bash-limits gate for a deleted bash file or
allowlisted path, the Go gate and the command suites for a deleted `src-go/` file) and selects
the suites that name or reach it. The gate scripts take no file list, so the same tools are invoked on
the changed files; the gates that are cheap (`qa-ansible.bash`, `qa-docs.bash`) run whole. A
changed file that maps to no check — a `.j2` no suite names — is listed as `no check validates the content of: <path>`, never skipped silently. Left to `qa-all.bash`: the Python-template
compile, semgrep parse-coverage assertions, helper-test counts, extension-compat,
panel-contract, deployed-drift, and every suite that neither names nor reaches a changed file (a suite that reads files
it finds at run time, such as a `git ls-files` walk, reaches nothing its text shows).

The proofs: the Go tests beside the code, the golden replay
(`src-go/qa/changed/golden_test.go`: the bash's own output over a fixed world, recorded from
git revision `f0284848` by `CLAUDE/Plan/00192-.../qa-changed-golden/capture.py`; each
difference is a numbered bug of that plan's `SPEC-qa-changed.md` section 10 pinned in
`testdata/deviations.json`), and `test-qa-changed.bash`, the black-box suite, which runs
unmodified against the wrapper or, with `QA_CHANGED_BIN=<built binary>`, against the binary.

**A local run is lean; CI runs everything.** When the `CI` environment variable is unset, `false`
or `0` (a developer's machine), three things run less than the table above says. CI (GitHub sets
`CI=true`) runs all three in full, so CI's diff run and the full `qa-all.bash` on a protected
branch judge exactly what they did before; `CI=1 ./scripts/qa-changed.bash` reproduces CI locally.

- **The semgrep rule gates scan the changed files only.** The eleven gates of the `ghscopes`
  engine (`arch-pin`, `argv-leak`, `boot-hold`, `gh-poll`, `place-issued-token`, `secret-screen`,
  `gh-scopes`, `find-race`, `temp-exclusive`, `prompt-git`, `notice-stack`) are given the changed files after `--` instead of scanning every
  published file; the gate still proves its rule against its fixture first, still drops files the
  trees table keeps out, and passes when none of the named files is one it reads. A change to the
  gate itself (a file under `.semgrep/` or `src-go/qa/`, the gate's wrapper,
  `scripts/lib/go-tool.bash`, `scripts/qa-trees.tsv`) runs it whole, because the rule must be
  re-applied to every file.
- **A semgrep rule gate is planned only for a change it reads** (issue #403). A routing row can
  send a file to one of these gates when the gate's own rule excludes that file: `CLAUDE/*` and
  `*.md` route plan prose to `place-issued-token` and `gh-poll`, whose rules leave out
  `CLAUDE/Plan/**/*.md`. A narrowed run over only such files would give semgrep nothing it reads,
  and the gate's fail-closed guard ("semgrep scanned no file") would refuse it, so no plan-only
  commit could pass. So a local run asks each planned gate (`ghscopes.Spec.Reader`) whether it
  reads any changed file that still exists: the trees table, then each rule's own `paths.exclude`
  (a file one rule excludes is still read when a sibling rule is not; a rule with any
  `paths.include` counts as reading every file, the safe direction, since no test proves include
  matching). When it reads none, the check is dropped and the plan says
  `note: <check>: not needed: nothing for this rule to scan`. A change to the gate itself still
  runs it, a change of deletions alone is planned as before, and a narrowed gate run also leaves
  out a named file no rule reads. A zero-file scan for any other reason still fails closed. CI
  plans these gates as before and runs them whole. The drop is only as safe as the reader's
  agreement with semgrep: `TestTheRuleGateReaderAgreesWithRealSemgrep`
  (`src-go/qa/changed/rulegate_test.go`) hands real semgrep each gate's rule file and real tree
  files standing for every one of its globs, and fails if semgrep scans a file the reader says is
  not read. The sweep `TestNoRealFilePlansARuleGateWhoseRuleReadsNoneOfIt` uses the planner's own
  matcher, so it holds the per-file `semgrep` check and a gate missing from the drop, not the
  matcher. Narrowing a rule's own `paths.exclude` to make a file reach a gate is still the
  owner's decision.
- **A command suite whose inputs passed before is skipped.** A suite picked only because its Go
  command's build closure changed (`builds from …`; the `ccy-*` suites of
  `scripts/go-binary-suites.tsv`) is not run again when a pass was recorded over the same inputs:
  every file under the closure's package directories, `src-go/go.mod` and `go.sum`, the suite
  script, its command lines from `qa-gates.tsv` and the Go toolchain, hashed by
  `src-go/qa/suitepass`. The report says `skipped, unchanged since a recorded pass`. A suite
  picked for any other reason (it names or reaches a changed file, or changed itself) always runs,
  and a failed run records nothing. Passes are empty files named by the key under
  `QA_SUITE_PASSES`, else `$XDG_CACHE_HOME` or `$HOME/.cache`, in `fedora-desktop-qa/suite-passes`;
  delete that directory to forget them. CI never reads it.

The Go gate's own leanness is go-qa-ci's (pinned in `src-go/qa/go.mod`; its `docs/runners.md`,
"Test cache"): a local run uses Go's test cache and runs `-race` on the changed packages only, and
the five project stages of `src-go/qa/go-qa.toml` are `when = "full"`. A cached run refuses a
`GOFLAGS` holding `-count` or `-shuffle`. A Go test that reads files outside its module root (the
`go` rows of `scripts/qa-routing.tsv` route those files) is not rechecked by Go's cache; a change
to such a file runs the packages its row names, but locally a cached pass of one can survive the
change. CI is never cached. A cached local pass of a test that checks the tree's shape (one that
lists other packages' directories, as `qa/rules` and `internal/helpcheck` do) is not evidence:
CI's uncached run is (go-qa-ci issue 109). The `help-detector` stage sets `cache = false`, so it
always runs; `qa/rules` runs in go-qa's own test step, which has no per-package switch.

---

## QA runs one at a time: the QA lock and low priority

The owner's rule (Plan 00237): **QA MUST NOT run in parallel.** A full `qa-all.bash` beside a
`qa-changed.bash` whose Go gate ran the whole race-and-coverage test suite once pushed a 22-core
host to a load of 63 while the owner was working. The rule is enforced by the tools, not left to
habit.

**The lock.** `qa-all` and `qa-changed` (the Go commands the two scripts run) and
`scripts/qa-go-qa.bash` run on its own (through `src-go/qa/cmd/qa-lock`) each take one lock
before their first check and hold it to their verdict: `<git common dir>/fedora-desktop-qa.lock`
(`git rev-parse --path-format=absolute --git-common-dir`), held with flock(2) by
`src-go/qa/internal/qalock`. The git common directory is the one every view of the repository
shares: the main checkout, every linked worktree, every CCY container that bind-mounts the
checkout, and the host. A flock belongs to the open file description of one inode, and a bind
mount shows the same inode, so a lock taken through one path is seen through every other on the
same kernel. The tests prove the two halves: `TestTwoProcessesShareTheLock` (two real processes
exclude each other) and `TestTheLockBelongsToTheInodeNotThePath` (a hard link, a second path to
the inode, sees the holder). A real bind mount needs a mount namespace no unit test sets up;
it rests on flock's per-inode semantics and is confirmed by a container run waiting for a host
run. The kernel
releases it when the holder ends, however it ends, so a dead holder never blocks a run. A
second clone of the repository has its own common directory and its own lock. `--plan`, `--help`
and a `qa-changed` with nothing changed take no lock; the build of the tool by
`scripts/lib/go-tool.bash` (a cached `go build`) happens before it.

**A second run waits; it does not fail.** The holder writes its record (pid, pid namespace,
command, start, worktree) into the lock file, and a run that finds the lock held prints, on stderr, once:

```text
qa: waiting for the QA run <pid> (<command>, started <time>, in <worktree>)
```

then `qa: still waiting for the QA run <pid> (<command>), <N>m so far` every minute, and starts
the moment the lock is free, saying `qa: took the QA lock after waiting <duration>`. A caller
that captures a QA run's output must keep its stderr, or the wait reads as silence. The pid and the worktree are as the holder sees them: a run in a
container names its container's pid and path. A coordinator that starts a second QA run while
one is going gets a queued run, not an error.

- `--no-wait` (`qa-all`, `qa-changed`, and as the first argument of `qa-go-qa.bash`) exits `2`
  at once, naming the holder, for CI or a script that would rather fail.
- `QA_LOCK_TIMEOUT` (a Go duration, e.g. `30m`) bounds the wait: exit `2` naming the holder when
  it passes. Unset or `0` waits for as long as the lock is held.
- **Nested runs inherit the lock.** `qa-all` and `qa-changed` both run `qa-go-qa.bash`, which
  takes the lock when run on its own. A run that finds the lock held by a record whose pid
  namespace is its own and whose pid is among its own ancestors (a walk up `/proc/<pid>/stat`)
  does not wait. It is decided from the process tree alone, never the environment, so a gate
  that scrubs its children's environment (`env -i`) cannot make a run wait for its own parent;
  the namespace keeps the same pid number in another container from counting. The lock is taken
  once per top-level run and never deadlocks on its own children
  (`TestANestedRunInheritsTheRealLock` runs the real chain, through an `env -i` shell).
- **A SIGKILLed holder frees the lock with its children still running.** The lock's descriptor
  is not inherited (each gate runs in its own process group), so if `qa-all` itself is killed
  with SIGKILL the next run can start beside its orphaned gates. Ctrl-C and SIGTERM end the
  gates first; kill a QA run with those, never `kill -9` on the parent alone.

**Low priority.** Every `qa-all`, `qa-changed` and `qa-lock` run is a background job: the whole
process tree runs at nice 19 and in the idle I/O class (ionice class 3). Both are per thread on
Linux, inherited from the thread that creates a thread or process, so the command sets them on
its calling thread (`setpriority`, `ioprio_set`, in the kit's `qakit/proc`) and
re-executes itself from it once at the top: everything it then runs starts low. A run already
low (started under `nice -n 19 ionice -c3`, or a nested run) does nothing. **`QA_FULL_PRIORITY=1`**
keeps the priority the run was started with (a machine with nothing else to do; CI does not
set it, and runs low).

---

## The release workflow — a release judged, signed and tagged by CI

`.github/workflows/release.yml` makes every release after a major's first (Plan 00153 Phase 5;
[docs/releases.md](../docs/releases.md) is the owner's page). Like branch hygiene it is its own
workflow and **not** a row of `scripts/qa-gates.tsv` nor a `qa-changed` check: it acts on a push to
`F<major>` and never judges a change. What decides a release is Go, `src-go/cmd/release-plan` over
`src-go/internal/release` (R1-R7 in its package doc) and `internal/releasever` (V1-V6), proven by
their unit tests; the workflow only runs it and acts on its answer. What the workflow promises is
held by `TestTheReleaseWorkflowKeepsItsPromises` in `src-go/qa/toolchain` over `release.yml`,
`pr-title.yml` and the local actions (every action pinned by commit SHA, each job's permissions
pinned exactly in the test so a widening is a reviewed change, no `pull_request_target`, no
workflow expression in a shell script, the key's secret only in a job of the `release`
environment and in no workflow-level or other job's `env`), which the Go gate runs, with a broken
fixture for each rule. `TestQAExemptsTheBranchesTheReleaseWorkflowPushes` holds that `qa.yml`'s
base check lets the `release-<version>` branch through, since the `tag` job needs a passing CI run
on that branch's commit. `.github/workflows/pr-title.yml` refuses a pull request title bound
for `F<major>` that is no conventional header, since the title is what the release reads. Both
run on arm64 too (actionsqaci.arm64Runner): the release's `plan-arm64` job builds `release-plan`
and decides on `ubuntu-24.04-arm`, and `prepare` and `tag` need it; the title is checked on both
runners by `title-leg`, and the literal-named `title` job, the required check, passes only when
every leg did (a required check cannot be a matrix job). The owner's one-time setup is a
failure, never a skip, until it exists: the environment, its secret,
the deploy key, the tag ruleset and the setting that lets Actions open pull requests.

---

## Branch hygiene — the repository's branches, judged daily

`.github/workflows/branch-hygiene.yml` runs `scripts/qa-branch-hygiene.bash` on a daily
schedule, on every push to F44 and on demand, once on amd64 and once on arm64. It is its own workflow and deliberately **not** a
row of `scripts/qa-gates.tsv` nor a `qa-changed` check: it judges the repository's global state,
so a branch's CI must not go red because of other branches. The command is
`src-go/qa/cmd/qa-branch-hygiene` over the rule in `src-go/qa/branchhygiene`; it reads
`origin`'s branches (so run `git fetch --prune origin` first when running it by hand).

**A landing gets time to clean up.** A merged branch can be deleted only after the push that merges
it. So a run started by a push to F44 looks at origin once a minute while a merged branch is left,
for 30 minutes at most, and then judges everything with the same rule as any other run: a branch
still there fails that landing's own run. The daily run, a run by hand and a run for any other event
or branch judge at once, and a fetch that fails during the wait is exit 2. A merged branch kept on
purpose therefore costs every landing the full wait and still ends red; that is the rule working,
and the answer is to delete the branch, not to shorten the wait. Each landing keeps its own run (no
concurrency group), and `TestTheJobOutlastsTheWait` (`src-go/qa/toolchain`) holds the job's time
limit above the wait.

**Why the limit exists.** It is there so that work FINISHES, never so that it disappears. Work
that is not on a branch being finished is lost. These "workarounds" are forbidden, because each
one hides work from every check:

- Saving changes as a patch or a copy under `untracked/`: no branch lists it, no CI sees it, it
  never reaches GitHub, and the next cleanup deletes it.
- `git worktree remove --force` or `git branch -D` on work not contained elsewhere.
- Stashes.
- Opening a side branch for a diagnostic or an experiment that serves another lane: it goes on
  that lane's branch as commits, reverted later if it is temporary.

When the rule seems to force a choice between losing work and exceeding the limit, stop and ask a
human. Losing work is never the answer.

The policy is data, `scripts/branch-policy.toml`:

- `cap`: at most this many open work branches (not exempt, not merged into F44). Over the cap
  fails, listing every open branch with its age.
- A branch merged into F44 and still on origin fails (MERGED-NOT-DELETED): delete it.
- `warn_days` / `fail_days`: a work branch with no commit for more than `warn_days` is warned
  about (DORMANT-WARN); for more than `fail_days` it fails the job (DORMANT-FAIL).
- `exempt`: the release lines (F44, F42, F43), never judged.

**An exempt branch is never a cleanup candidate,** whatever a triage or a verdict says. The
release lines (`F<nn>`) are the per-version default-branch model: a machine on that
Fedora release pulls from its line, whatever its architecture.

**F44 is the aarch64 line as well as the x86_64 one; there is no separate architecture line.**
The primary use case is a home server on aarch64. `.github/workflows/arm64-install.yml` runs the
unattended install on an aarch64 runner on pushes to F44 (a run in progress is never cancelled;
of several pushes waiting, the newest is run) and on every pull request into it, held by `TestTheArm64LaneRunsOnEveryPushToTheDefaultBranch` (`src-go/qa/toolchain`). A separate
`F44-arm` line was retired after it sat a month behind F44: the arm work had been re-ported onto
F44 (PR #189), and nothing ever moved the old line again.

**A bulk delete list is built only by `scripts/branch-delete-list.bash`,** never by hand or from a
triage's verdicts:

1. Push each candidate's tip to `refs/archive/<name>` first, so the delete loses no commit.
2. Put the candidate names, one per line, in a file (or on stdin) and run
   `./scripts/branch-delete-list.bash FILE`. It asks origin with `git ls-remote --symref origin`.
3. If it refuses (exit 1), it names each offender on stderr and prints no list. It never drops a
   name by itself: take the offender out of the list, or archive its current tip, and run it
   again. It refuses any name that is exempt or parked in `scripts/branch-policy.toml` (read by
   the same code as `qa-branch-hygiene`), matches `F[0-9]*`, is origin's default branch, is not
   a branch on origin, or has no `refs/archive/<name>` on origin at exactly the branch's tip.
4. When every name passes (exit 0) it prints one `git push origin --delete <name>` line per
   branch on stdout. Read every name, then the owner runs them; the command deletes nothing.

Exit 2 is "could not judge": bad usage, an empty list, an unreadable policy or list, or origin
unreachable. The command is `src-go/qa/cmd/branch-delete-list` over `src-go/qa/branchdelete`.

The owner's account bypasses the "Protect F-version branches" ruleset, so nothing on the forge
stops a delete the owner runs. And the signed-commits ruleset has no bypass, so an old release
tip that is not signed can be put back only by switching that ruleset off. Both happened on
2026-11-05: F42 and F43 were deleted from a triage verdict and restored from their archive refs.

**Parking a branch** waiting on a human decision: add an entry to `scripts/branch-policy.toml`,
in the same commit that records the decision being waited for.

```toml
[[parked]]
branch = "feat/example"
reason = "waiting for the owner to choose between two designs"
until = "2030-01-31"
```

A parked branch is shown under PARKED and is not judged for dormancy until `until` has passed
(it still counts against the cap). A park past its date fails, and so does an entry naming no
open branch: remove it when the branch is merged or deleted.

Exit 0 clean (warnings allowed), 1 findings, 2 when it cannot judge (no `origin/F44`, git
fails, unreadable policy). With `GITHUB_ACTIONS` set it also prints `::error::` and
`::warning::` annotations.

**Plan drift across lines (Plan 00284) is advice, never a gate.** `scripts/plan-drift.bash`
(command `src-go/qa/cmd/plan-drift` over `src-go/qa/plandrift`, rules D1-D5 in its package doc)
compares each plan folder in the work tree with the same plan on origin's default branch and
every origin branch not merged into it (except `ci/*`; `--line REF` names others), and reports a
plan where a line, since it and this tree's HEAD split, added or changed a `JOURNAL/` file or
ticked a task that is open here. Exit 0 says on stderr how many plans it compared with how many
lines, 1 is a report on stdout (with each side's newest journal entry time), 2 is git failing or
nothing to compare. The report is bounded, since every session start reads it: one line per plan
naming the line to read and counting the other lines ahead on it, at most 10 plans, then the
`--all` command that lists every plan and names the other lines. It fetches origin first; a failed fetch is exit 2, "drift unknown", never a
pass (`--no-fetch` compares the refs as they are). The session-start handler
`.claude/hooks/handlers/session_start/plan_drift.py` runs it with `--no-fetch`, so no session
start waits on the network; `qa-hook-handlers` fails a
handler module with no `plugins.plugins` entry in `.claude/hooks-daemon.yaml` (its K9), because
the daemon would never load it. How a coordinator uses it: [Coordinator.md](Coordinator.md).

---

## When to Run What

| Changed files        | While iterating (before each commit)                           | Before a protected branch moves            |
| -------------------- | -------------------------------------------------------------- | ------------------------------------------ |
| Bash or Python files | `./scripts/qa-changed.bash`                                    | CI's `qa-all.bash` green on a `ci/` branch |
| Extension JavaScript | `./scripts/qa-changed.bash` (runs eslint on the changed files) | CI's `qa-all.bash` green on a `ci/` branch |
| Ansible playbooks    | `./scripts/qa-changed.bash` (syntax of the affected playbooks) | CI's `qa-all.bash` green on a `ci/` branch |

---

## What QA Catches

- ✅ Bash syntax errors (`bash -n` validation)
- ✅ shellcheck `error` **and `warning`** findings (`info`/`style` advisory). **shellcheck is required** — absent, the stage exits 2 rather than reporting a pass it did not earn (Plan 00075). The bar was raised to `warning` because **SC2155** (`local x=$(cmd)` — `local` becomes the command whose status is reported, discarding the substitution's) **is the discarded-failure-signal class**, and it was sitting in the advisory bucket nobody reads. `info`/`style` stay advisory on purpose: they are dominated by SC2016 and SC2012, where gating would trade signal for noise
- ✅ **Discarded failure signals** (Plan 00075, `.semgrep/bash-conventions.yml`) — the class where a command's failure is silently turned into data that is then trusted:
  - `bash-status-after-block` — `$?` read after `fi`/`done`/`esac`/`}`, which is the *block's* status and so is always 0 after a successful `if`. **shellcheck does not catch this even with `--enable=all`** (verified)
  - `bash-capture-discards-status` — `var=$(cmd 2>/dev/null)` with the status thrown away, so an error written to stdout becomes the value. Scoped to `files/var/local/claude-yolo/**` for now; widening is tracked in Plan 00075. Genuine cases carry a same-line `# FAIL-FAST-OK: <reason>`
  - [`bash-loop-redirect-unchecked`](#bash-loop-redirect-unchecked) — `done < "$file"`, which runs a loop zero times on a file that cannot be opened (#293)
  - [`bash-loop-procsub-unchecked`](#bash-loop-procsub-unchecked) — `done < <(cmd)` and `mapfile`/`read` from `< <(cmd)`, which never see `cmd` fail (#295)
  - [`plan-ansible-adhoc-stdout-parsed`](#plan-ansible-adhoc-stdout-parsed) — a plan script that reads `plan_ansible_adhoc`'s stdout, which `-v` begins with its config line
  - [`loop-stdin-swallowed-by-ssh`](#loop-stdin-swallowed-by-ssh) — a `while read` loop whose body runs ssh (directly or through a function), which swallows the rest of the loop's input
- ✅ Python syntax errors (`python3 -m py_compile`)
- ✅ Common Python issues (via `ruff` — **required**; `qa-python.bash` exits 2 with an error if ruff is absent; a ruff crash, exit ≥ 2, is also a hard failure)
- ✅ Error-hiding bash patterns (`|| echo` — Semgrep, `.semgrep/bash-conventions.yml`)
- ✅ Ansible fail-fast violations (`failed_when: false` without `# FAIL-FAST-OK:` annotation)
- ✅ Ansible playbook **syntax** errors (`ansible-playbook --syntax-check`, catches the 2.19 parse hazards)
- ✅ Playbook hygiene (every `- hosts:` playbook has the `ansible-playbook` shebang + exec bit)
- ✅ JavaScript syntax (`node --check`) + ESLint across `extensions/`

## What QA Does NOT Catch (Known Limitations)

- ❌ **Runtime API incompatibilities** — e.g., calling a library method with parameters it no longer accepts
- ❌ **Import errors** — missing dependencies only fail at runtime
- ❌ **Logic errors** — code that runs but produces wrong results
- ❌ **Everything judgement-shaped** — work put in the wrong place in the IaC graph, a
  new playbook that should have been an edit to an existing one, names that describe a
  mood rather than a behaviour, a missing version bump, plan/docs drift, a self-test
  that does not exercise the code path it vouches for, or a real identifier about to be
  posted to a public surface. **Use the `qa-reviewer` agent for these** — see below.

---

## The `qa-reviewer` Agent — Required Before Marking a Plan Complete

`qa-all.bash` is mechanical: syntax, lint, greps, playbook parsing. It passes green on
changes that are structurally wrong. `.claude/agents/qa-reviewer.md` is the holistic
gate for that class of defect.

**Run it as the final step of every plan, and to review any PR or branch diff:**

> Use the qa-reviewer agent to review this plan's changes before I mark it Complete.

It is **read-only** — it reports findings with `file:line` evidence and a verdict
(BLOCK / FIX-BEFORE-MERGE / PASS WITH NITS / PASS); it never edits. Its checklist is
built from this repo's own rules and the mistakes already made here (recorded in
`CLAUDE/AgentNotes.md`), so it grows as new ones are found — when a defect gets past
it, add that case to the agent rather than only fixing the instance.

**For Python files that use external libraries** (like `wsi-stream` using RealtimeSTT):

- After editing, **manually test the script** to verify it works
- Library APIs can change between versions
- Syntax checking alone is not sufficient for integration code

---

## Example Workflow

For a file under `files/home/.local/bin/`, deploy BEFORE running QA — the
deployed-drift gate compares the repo against the host, so it fails by design
while a changed script is still undeployed:

```bash
# 1. Make changes
vim files/home/.local/bin/wsi-stream

# 2. Deploy and TEST the actual script (on HOST, not in CCY container)
./playbooks/imports/optional/common/play-speech-to-text.yml
~/.local/bin/wsi-stream --help  # Verify it imports/runs

# 3. Run the diff-scoped QA — now the repo and the host agree
./scripts/qa-changed.bash

# 4. Commit on the topic branch, land it as a signed merge commit tested on a ci/ branch,
#    and move F44 to that merge commit once CI passes it
git add files/home/.local/bin/wsi-stream
git commit -m "fix: update wsi-stream"
git push origin origin/F44:refs/heads/ci/wsi-stream
git switch --detach origin/F44 && git merge --no-ff -S wsi-stream
git push origin HEAD:refs/heads/ci/wsi-stream
sha="$(git rev-parse HEAD)"
run_id="$(gh run list --workflow qa.yml --limit 300 --json databaseId,headSha,event \
  --jq "[.[] | select(.headSha == \"$sha\" and .event == \"push\")][0].databaseId")"
gh run watch "$run_id" --interval 60
test "$(gh run view "$run_id" --json conclusion --jq .conclusion)" = success &&
  git push origin "$sha":F44 &&
  git push origin --delete ci/wsi-stream
```

For changes that deploy nothing to `~/.local/bin/` (playbooks, `scripts/`,
`helpers/`, extension JS), the order does not matter — run QA whenever, as long
as `qa-changed.bash` passes before the commit and CI passes the commit before F44 moves.

## Rules Summary

1. **Run `./scripts/qa-changed.bash` before EVERY commit** that touches Bash, Python, Ansible or extension JavaScript
2. **A protected branch takes only a commit CI passed**: push to a `ci/<topic>` branch, wait for CI's diff-mode `qa-changed.bash`, then push that same commit (CI judges the protected branch's push again, in diff mode against the head before it) ([push-without-qa-verdict](#push-without-qa-verdict))
3. **Fix all errors** before committing — QA failures indicate broken code
4. **Do not skip QA** — even for "small" changes
5. **Never add a suppression directive** (`# shellcheck disable`, `# noqa`, `# type: ignore`) — fix the code, or exempt in config with a stated reason
