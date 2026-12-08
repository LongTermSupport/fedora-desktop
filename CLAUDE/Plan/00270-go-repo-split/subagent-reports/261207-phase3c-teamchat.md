# Plan 00270 Phase 3 (teamchat), third seat: the real import

Picks up from [261207-phase3b-teamchat.md](261207-phase3b-teamchat.md) and its handoff.

## lts-agentic-teamchat

Branch `ci/import`, on `main` at `d40455a`. Every commit signed.

| Commit    | What                                                                                   |
| --------- | -------------------------------------------------------------------------------------- |
| `aa4f1ce` | Task 2.1: `extract.bash teamchat 9dd09a206` (on F44): 91 units, 1181 files, one commit |
| `d4bc017` | Task 2.2: `go-import-rewrite` with all 111 map rows in one run; `go.mod`               |
| `444f973` | Tasks 2.3, 2.4: tests read this layout; HANDOVER.md; placeholder root package removed  |
| `06d8e8a` | `.golangci.yml` carried from fedora-desktop; review fixes                              |
| `b82cf88` | the 26 project rules re-scoped to the new layout behind a detector (issue 79)          |

- **extract run**: every leg green: 2639 import paths carried or allowed, private names 27 terms
  0 findings, gitleaks no leaks, 45 freeze rows, a 111-row import map.
- **go.mod**: kit `v0.1.0`; goldmark v1.8.6, dbus v5.2.4, x/text v0.39.0, x/sys v0.47.0, yaml
  v3.0.5, as fedora-desktop's `src-go/go.mod`. `go build ./...`, `go vet ./...` pass; no Go file
  names `fedora-desktop/src-go`.
- **Task 2.3**: eight tests in five packages read fedora-desktop's layout by a relative path or
  a string (the handoff named six packages; `member/kit` had two more: the envelope corpus path
  and the binary's import walk). Each now reads this repository's. `go test -race ./...`: 89
  packages ok, none failing (local, arm64).
- **Plugin**: extract.bash put `files/opt/claude-yolo/optional/teamchat/` at `plugin/` with its
  inner layout, so the plugin is `plugin/plugin/teamchat/`. That is the tree the member kit
  assembles (its image test compares the two), so it was kept; LAYOUT.md's plugin rows and the
  hooks daemon's markdown allowance, which said `plugin/teamchat/`, were corrected.
- **Lint**: go-qa-ci's bundled golangci baseline reported 113 gosec findings (file modes,
  variable paths, SHA-1) that fedora-desktop's `.golangci.yml` switches off for all code with a
  reason. That file now sits at the teamchat root (a linter's own switch-off list needs no record
  entry in go-qa-ci). golangci-lint 2.14.0: 0 issues.
- **Project rules** (found here, not in the handoff): the 26 rules were moved before the code
  with fedora-desktop's scopes (`internal/teamchat/...`), matched by suffix, so after the import
  every package-scoped rule judged nothing and every allowance row exempted nothing; CI's
  analyzers stage then reported the exempted owners themselves. Filed as
  [lts-agentic-teamchat issue 79](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/79).
  Fixed by Defence Before Fix (a helper agent did the edit under this seat's brief):
  `TestEveryScopeNamesOneModulePackage` (red on the old rows, 70 findings),
  `TestEveryModulePathInTheRulesIsDeclared`, `TestOwnedByIsAnchoredAtTheModuleRoot`; `ownedBy`
  anchored at the module path or a fixture root; owners, rows and 109 fixture files moved.
  `qa/go-qa.toml` now lists `modules = ["qa"]`, as fedora-desktop's does, so the rules' tests and
  the detector are a blocking gate (qa/rules coverage 94.3 percent). `go vet` with the driver over
  the module: nothing.
- **Review**: an independent agent read the diff: approve, nothing blocking; its five
  non-blocking findings (a printed repro path, the v1names walk reaching gitignored trees, stale
  comments, two status claims to back with CI) were fixed in `06d8e8a` or are answered by the CI
  run below.

## fedora-desktop

Branch `agent-a59410262eb69e944-f961d57d`: `791edf1e6`, `6291f4492` (the earlier reports) and
`60b90ec5f` (the 45 freeze rows in `src-go/extracted-trees.tsv`, PLAN.md Task 3.1, journal), plus
this report, on F44 `9dd09a206`.

## Still blocked

1. `v0.1.0` (teamchat Task 4.3, Plan 00270 Task 3.2): the release environment and
   `RELEASE_SIGNING_KEY` belong to the team that owns the organisation's release keys, routed
   by the coordinator. No key or secret was made here; not
   checked whether it exists, since this seat does not read the repository's settings.
2. Task 3.3 (fedora-desktop installs the pinned release) waits on `v0.1.0`.

## Tooling faults met (dogfooding)

- secret_file_guard denied a Bash command whose Python edited a YAML regex
  (`"^plugin/teamchat/.*\\.md$"`) as a mention of `.vault-pass*`: commented on
  [hooks-daemon issue 474](https://github.com/Edmonds-Commerce-Limited/claude-code-hooks-daemon/issues/474#issuecomment-7496113728).
  It also denied a variable-built script (the known case of that issue); literal paths passed.
- project_containment resolved a relative `../../scratch/...` redirect against the session's
  directory again (the known case, hooks-daemon issue 329); absolute paths passed.
- `mkplan.bash --journal` takes the plan number, not the folder name; its error says so.
