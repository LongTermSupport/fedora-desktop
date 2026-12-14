# What blocks deleting the frozen trees (Plan 00270, read-only research)

Tree read: F44 at `af03696dc`. Import graph from
`go list -test -f '{{.ImportPath}}|{{.Imports}}|{{.TestImports}}|{{.XTestImports}}' ./...` run in
`src-go` and in `src-go/qa` (both modules), collapsed per frozen tree (the throwaway scripts that
collapsed it were not kept). Paths below are from the repository root unless they start with
`src-go/`. Units A, B and C (section 3) were deleted in the commit that filed this report.

## 0. Corrections to the brief

- **The 21 kit trees are already gone**, not merely unused. None of `src-go/internal/{clock,…,unitsandbox}`
  exists or has a tracked file (`git ls-files` returns 0 for each). PLAN.md:3 records "the kit's trees
  are deleted, on F44 at `d7c487b70`", and the kit is vendored (`src-go/vendor/modules.txt:11-33`).
  Their 21 rows in `src-go/extracted-trees.tsv` now only stop a tree from coming back.

- **"Plays install ccy commands from the release" holds for 10 commands only.** Those are the ones
  pinned in `files/usr/local/share/ccy/ccy-release.pin:43-65`: cc-claude, cc-project-dir, cc-token,
  ccy-network-policy, ccy-sessions, ccy-teams, ccy-token-usable, claude-yolo, lxcfreeze and
  podfreeze. **Five frozen commands are still built from this checkout by `tasks/build-go-command.yml`:**

  - `ccc` (`playbooks/imports/play-claude-code-consumer.yml:81-83`)
  - `pingbus-status-line` (`playbooks/imports/play-agent-bus.yml:210-212`)
  - `container-images` (`playbooks/imports/play-podman.yml:136-138`, `tasks/claude-yolo-image.yml:353-355`)
  - `teamchat-lightning` (`playbooks/imports/optional/common/play-teamchat-element.yml:270-272`)
  - `agent-bus-lightning` (`playbooks/imports/optional/common/play-agent-bus-element.yml:321-323`)

  `src-go/CLAUDE.md` ("Build and deploy") says the same. For the file trees the plays do read the
  release (`play-claude-yolo.yml:303,509,524`, `tasks/claude-yolo-image.yml:40-450`, all
  `{{ ccy_release_tree }}`). The one exception is `play-agent-bus.yml:198`, which runs
  `agent-bus-install software --source {{ root_dir }}`. That reads the checkout's
  `files/opt/claude-yolo/optional/agent-bus` (`files/usr/local/sbin/agent-bus-install:470-471`).

- **Seven frozen qa-module rows are this repository's live QA plumbing:**
  `src-go/qa/internal/{proc,emit,rootargs,rootpath,cmdmain,cmdmaintest}` and `src-go/qa/discovery`.
  Between 18 and 91 non-frozen qa packages import each one; `qa/internal/proc` alone has 91
  importers, among them `qa/all`, `qa/changed`, `qa/gates` and every `qa/cmd/qa-*`.
  `src-go/qa/go.mod` requires no ccy module, and neither go-qa-ci v0.8.0 nor kit v0.4.0 ships these
  packages. They cannot be deleted. They can be un-frozen (the owner decides), or replaced by a
  published module that `qa/go.mod` requires.

- The main module does not require `lts-agentic-ccy` either (`src-go/go.mod:7-12`: kit and teamchat
  only). Live code imports three frozen packages:

  - `ccyenv`: `src-go/internal/setuprclone/app.go:26`, `src-go/internal/vaultlist/vaultlist.go:41`
  - `desktopenv`: `src-go/internal/open/launch.go:14`
  - `matrixclients`: `src-go/cmd/chat-client-info/main.go:15`, `src-go/internal/chatclientinfo/app.go:21`

  PLAN.md:193-195 plans these as a ccy library "at the module root". That dependency does not exist
  yet, so these three trees are blocked until it does.

## 1. `src-go/internal/teams` alone

**Frozen trees that import teams.** Each would fail to build if teams were deleted on its own:

- `src-go/cmd/ccy-teams` (prod)
- `src-go/internal/conversation` (prod+test, cycle with teams: `teams/{restart,seats,…}` → conversation → teams)
- `src-go/internal/sessclose` (prod; teams/{restart,shutdown,winddown} → sessclose → teams)
- `src-go/internal/sessions` (prod+test)
- `src-go/internal/pingbus`, test only: `src-go/internal/pingbus/statusline/writers_test.go:13` imports `teams/membership`

**The upward closure (everything that transitively imports teams):** teams, conversation, sessclose,
sessions, **ccylaunch** (`ccylaunch` → `sessclose`, prod+test), cmd/ccy-teams, cmd/ccy-sessions,
cmd/claude-yolo, cmd/ccy-token-usable, pingbus (test only) and cmd/pingbus-status-line (through
pingbus). It also reaches two **non-frozen** packages, both through tests only:

- `src-go/internal/checkoutguards/seatadd_test.go:9` (`teams/seatadd`), `seatsweep_test.go:8` (`teams/seatsweep`)
- `src-go/internal/helpcheck/helpcheck_test.go:22` (`teams`) and `:21` (`sessions`), with the table rows
  `:46` ccy-sessions and `:48` ccy-teams. Its claude-yolo / ccy-token-usable rows also go if those cmds go.

**Minimal set to delete with teams** (call it Unit T). Both modules still build after it:
`internal/{teams,conversation,sessclose,sessions,ccylaunch}` + `cmd/{ccy-teams,ccy-sessions,claude-yolo,ccy-token-usable}`,
**plus** deleting the one file `src-go/internal/pingbus/statusline/writers_test.go`. The freeze gate
allows deleting a file under a frozen tree. Deleting pingbus itself is not an option, because
play-agent-bus.yml:210 still builds pingbus-status-line from it. Nothing else needs to go:
`registry`, `screen`, `tmuxccy`, `restore`, `tokens` and the other libraries teams imports keep
other importers, or are simply left unimported.

**Non-frozen files that must change for Unit T:**

- Go tests: delete `checkoutguards/seatadd_test.go` and `seatsweep_test.go`. In `helpcheck_test.go`,
  drop the imports at `:21-22` and the rows for ccy-teams, ccy-sessions, claude-yolo and
  ccy-token-usable. (`checkoutguards/extractedpaths_test.go:115` names "internal/teams" only as a
  fixture string, so it can stay.)
- `src-go/qa/rules/table.go`:
  - remove the `repoGroups` rows `:556,558,559,562` (cmds) and `:611,621,661,662,669` (packages).
    `TestRepoGroupRowsExist` (`src-go/qa/rules/repoboundary_test.go:96-108`) fails on a unit with no directory.
  - remove every `repoBoundaryEdges` row `from: internal/teams/...` (`table.go:699-733`, 35 rows).
    `TestRepoBoundaryRatchetIsLive` (`repoboundary_test.go:160-176`) fails on a cut edge.
  - remove the allowance rows naming the deleted packages: `:45-51` (hostPkg/opsPkg/lxcaddPkg
    constants and their users), `:176,186,201,206,256,326,464,467,476-480,493,495`. Only the
    `:377` row (`pingbus/statusline`) stays.
  - also `src-go/qa/rules/recordremoval.go:24-27` and `seatnumbertext.go:20-21,28`: dead scope, no
    liveness test found, cleanup.
- `src-go/qa/go-qa.toml:76-77`: the tagged stages over `./internal/teams/...` and `./cmd/claude-yolo/...`.
- `scripts/go-binary-suites.tsv:16-19`: the ccy-teams, ccy-token-usable, claude-yolo and ccy-sessions
  rows. `qa/changed/suites.go:102-111` runs `go list -deps ./cmd/<row>` and fails on a missing cmd.
  Each removed suite must also leave this table, because `loadGoRows` (`suites.go:91-92`) refuses a
  suite that `qa-gates.tsv` does not list.
- `scripts/qa-gates.tsv`: the rows of every suite retired with the cmds (section 2). Retiring one
  also needs `src-go/qa/all/addedgates_test.go`'s `addedAfterPort`/`retiredAfterPort` lists, the
  pattern A1 used.
- `scripts/qa-routing.tsv:55` (ccylaunch, sessions), `:62` (`teams/lxcadd`, `teams/membership`),
  `:68` (`teams/teamchatlaunch`), `:405` (`sessions/app.go`), `:409` (`teams/…`): remove these
  package and file names.
- `scripts/test-qa-changed.bash:294-312` plans against the real files under internal/teams,
  cmd/ccy-teams and internal/sessions, so it needs those cases deleted or retargeted.
- `src-go/command-classes.tsv:53,55,56` (`_ccy-token-usable`, ccy-sessions, ccy-teams) stay. They
  describe installed commands, which still come from the release, not trees.
- Pre-commit: `scripts/git-hooks/lib/ccy-staged.bash:19-25` keys on `src-go/cmd/claude-yolo` and
  `internal/ccylaunch`. It goes inert once these are gone, so retire it with the version gates.
- `.claude/hooks/handlers/pre_tool_use/system_paths.py:207-208`: the source path it names for
  `/var/local/claude-yolo/claude-yolo`. Its test is `tests/test_system_paths.py`.
- Docs: `src-go/CLAUDE.md` (Layout "teams", `:67` declwrite, `:171` ccylaunch, `:396-406` difftest,
  `:475` ccyteamstest, "Parity oracles" naming test-ccy-teams-command / sessions suites),
  `CLAUDE/GoProjectRules.md` (7 mentions), `CLAUDE/QA.md` suite rows, and `docs/ccy.md` / `docs/agent-bus.md`.

## 2. Suites that build or read Unit T

**They build a Unit T binary:**

- `cmd/ccy-teams`: `scripts/test-ccy-teams-command.bash:79`, `test-ccy-container-name.bash:58`,
  `test-ccy-compose-restore.bash:69`, `CLAUDE/Plan/00209-agent-bus-v2-in-go/_acceptance-s1.inc.bash:74`
- `cmd/claude-yolo`: `test-ccy-allowed-hostnames.bash:28`, `-env-local-dist:29`, `-gitignore-safety:29`,
  `-lifecycle:49`, `-network-disconnect:53`, `-container-menus:58`, `-network-version-probes:61`,
  `-token-usage-command:62`, `-image-build-lock:73`, `-info-flags:88`, `-token-mode:368`,
  `-restart-request:379`, `-teams:681`
- `cmd/ccy-sessions`: `test-ccy-sessions-reboot.bash:45`, `-sessions-take-over:66`,
  `-restore-askpass:82`, `-tmux-targets:334`

**They read Unit T source as data:**

- `scripts/test-cc-teams.bash:338` (`teams/chooser/consent.go`)
- `test-ccy-image-build-lock.bash:719` (`internal/sessions/sessions.go`)
- `test-qa-changed.bash:294-312`
- `tests/helpers/agent_bus_lxc/test_offline_member_rule.py:48-52,372`
- `tests/helpers/plan_acceptance/test_cited_constant_copy_rule.py:258-294`
- `tests/helpers/self_update/test_cycle.py:1025` (`sessions/app.go`)
- `tests/helpers/agent_bus/test_chooser_texts.py:40-41` (globs `src-go/**/*.go`: it keeps passing,
  but loses cases)
- `CLAUDE/Plan/00201-…/test_m7_check.py:611-653`
- `test-ccy-container-version-hook.bash:236-237` names ccylaunch paths, which it writes into a scratch repo.

**Checked against A1's list:**

- Three are carried by ccy, so they are free to delete: allowed-hostnames, container-name and env-local-dist.
- 16 are in A1's "MISSING, kept waiting" list: teams-command, compose-restore, container-menus,
  gitignore-safety, image-build-lock, lifecycle, network-disconnect, network-version-probes,
  restart-request, teams, token-mode, token-usage-command, restore-askpass, sessions-reboot,
  sessions-take-over and tmux-targets. Add `test-cc-teams.bash` (MISSING, reads source) to make 17.
- info-flags and container-version-hook are "stays" in A1. Each loses its checkout half.
- **Not in A1 at all:** `test-qa-changed.bash`, the four `tests/helpers` Python suites above, and
  the plan 00201/00209 tests. They are this repository's own tests, so they get edited or have cases
  dropped. Nothing needs porting to ccy.

**Blocked for Unit T: the 17 MISSING suites.** Either ccy ports them, or the owner decides to drop them.

## 3. Deletion units for every frozen tree

Units are upward-closed, so after each one both modules build. Edges come from `graph.py tree_edges`
and `importers_by_tree`. They are listed in a workable order. "free" means nothing outside the unit
blocks it, apart from wiring rows that leave in the same commit.

| #   | Unit (trees)                                                                                                                                                     | Needs first                       | Blockers                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| --- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| K   | 21 kit rows                                                                                                                                                      | -                                 | **done**: the trees are already gone. Only the rows remain.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| A   | `files/opt/claude-yolo/optional/teamchat`                                                                                                                        | -                                 | **free**. Readers are test fixtures that name paths only (`src-go/qa/teamchatseparate/scope_test.go:16-17`, `run_test.go:154`) and a hook glob (`scripts/git-hooks/lib/ccy-image-staged.bash:73`). `tasks/claude-yolo-image.yml:290` removes the *host* copy.                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| B   | `internal/ccyguards`                                                                                                                                             | -                                 | **free**: `doc.go` plus `transcript_test.go`, with no importers.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| C   | `cmd/cc-claude`+`internal/ccclaude`; `cmd/cc-token`+`internal/cctoken`                                                                                           | -                                 | Nearly free: these are released, and only their cmd imports each package. Wiring: go-binary-suites `qa-go` rows, `table.go` repoGroups rows, helpcheck rows.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| D   | `cmd/ccy-start-claude`+`internal/ccystart`                                                                                                                       | -                                 | No Go importers. The image builds it from the release Dockerfile. Suites: `test-ccy-image-build-lock.bash` (go-binary-suites row), `test-ccy-agent-bus.bash`, `test-ccy-lifecycle.bash` (A1 MISSING), and `CLAUDE/Plan/00286-…/test_path_probe.py`. `files/var/local/claude-yolo/Dockerfile:120` builds it, but that tree is frozen as well (unit H).                                                                                                                                                                                                                                                                                                                                                                                    |
| T   | Unit T (section 1)                                                                                                                                               | -                                 | The 17 MISSING suites, the wiring listed in section 1, and the `pingbus/statusline/writers_test.go` file deletion.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| E   | `cmd/cc-project-dir`+`internal/ccproject`+`internal/ccycheckout`                                                                                                 | T (ccy-teams imports ccycheckout) | Released. Otherwise free.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| F   | `cmd/{podfreeze,lxcfreeze}`+`internal/{freeze,podfreeze,lxcfreeze}`                                                                                              | T (teams imports lxcfreeze)       | Released. `helpcheck_test.go:15,63,69`. `tests/helpers/play_ledger/test_changed_plays.py` names cmd/podfreeze. The freeze golden is self-contained.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| G   | `cmd/ccy-network-policy`+`internal/netpolicy`+`internal/sessprobe`                                                                                               | T                                 | Released. `helpcheck_test.go:17,45`. sessprobe's only remaining importer is netpolicy's test edge.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| V1  | `internal/{agentbus,declare,marker}`                                                                                                                             | T                                 | Go importers are teams only. `tests/helpers/agent_bus_lxc/test_offline_member_rule.py:48-49`, and `qa-routing.tsv:57-62` (bus/declare parity). These are the dormant v1 group, so the v1 decision applies (PLAN.md:116,141).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| L   | `internal/{registry,screen,tmuxccy,restore,tokens,checkoutpin,engine,ccylimits,compactwindow,compactfloor,boottime,allowedhosts,hostcheckout,keyrelay,playlock}` | T, C, **P1, P2**                  | Inside the unit, imports point downward only (engine→ccylimits, registry→screen,tokens, …). Outside it, `engine`, `ccylimits`, `checkoutpin`, `compactwindow`, `tokens`, `keyrelay` are held by **ccc** and `engine` and `playlock` by **containerimages** (live-built, P1/P2). `playlock` is also held by `checkoutguards/playlock_test.go:13`. Suites: `test-ccy-session-registry.bash` (registry), `test-ccy-tmux-targets.bash` (tmuxccy). `qa/rules/tmuxtargets.go` names its real-tmux half.                                                                                                                                                                                                                                        |
| P1  | `cmd/ccc`+`internal/ccc` (+ keyrelay)                                                                                                                            | -                                 | **Blocked: deployed from this checkout** (`play-claude-code-consumer.yml:81-83`). It is not in the ccy release pin. ccy must ship it and the play install it from the release first.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| P2  | `cmd/container-images`+`internal/containerimages`                                                                                                                | -                                 | **Blocked: deployed from this checkout** (`play-podman.yml:136-138`, `tasks/claude-yolo-image.yml:353-355`). Not in the pin. Also `helpcheck_test.go:14,54` and `test-ccy-image-build-lock.bash:82`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| P3  | `cmd/{agent-bus-lightning,teamchat-lightning}`+`internal/lightning`, then `internal/bus`                                                                         | T                                 | **Blocked: deployed from this checkout** (`play-agent-bus-element.yml:321-323`, `play-teamchat-element.yml:270-272`). Not in the pin. Also `checkoutguards/lightning_test.go:10`, `helpcheck_test.go:16,40,79`, `tests/helpers/agent_bus/test_play_lightning_defaults.py`, plan 00254/00276 tests, `qa-routing.tsv:409`. `bus` goes only with lightning.                                                                                                                                                                                                                                                                                                                                                                                 |
| P4  | `cmd/pingbus-status-line`+`internal/pingbus`                                                                                                                     | T                                 | **Blocked: deployed from this checkout** (`play-agent-bus.yml:210-212`, v1 member kit, `groupStaysV1` at `table.go:578,647`). The owner's choice is to retire v1 agent-bus first.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| M   | `internal/{ccyenv,desktopenv,matrixclients}`                                                                                                                     | T, P3, P4                         | **Blocked: live non-frozen importers** (section 0). They need `lts-agentic-ccy` (or kit) required as a module, then `go-import-rewrite`, or un-freezing (the owner decides). `matrixclients` is also read by `tests/helpers/pingbus/test_matrix_clients.py` and `matrixclientguards/guards_test.go:32`.                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| Q1  | `qa/lxcattach`+`qa/cmd/qa-lxc-attach-streams`; `qa/nokill`+`qa/cmd/qa-nokill-containerwatch`                                                                     | -                                 | Go-free (only their own cmds import them). They are **live gates over this repository** (`scripts/qa-gates.tsv:58` nokill, `:106` lxc-attach-file-stream), so deleting them drops a defence. The owner decides, or they run from ccy. Wiring: `qa-gates.tsv`, `addedgates_test.go`, `CLAUDE/QA.md`, `src-go/CLAUDE.md`, the scripts `scripts/qa-{lxc-attach-streams,nokill-containerwatch}.bash`.                                                                                                                                                                                                                                                                                                                                        |
| Q2  | `qa/discovery`, `qa/internal/{proc,emit,rootargs,rootpath,cmdmain,cmdmaintest}`                                                                                  | Q1                                | **Blocked: this repository's whole QA plumbing** (section 0). Un-freeze or replace with a module. Never delete.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| H   | `files/var/local/claude-yolo` (39 files)                                                                                                                         | T, D (Dockerfile builds them)     | Readers: pre-commit version gates (`scripts/git-hooks/pre-commit:137-262`, `src-go/qa/ccyversionbase/versions.go:16-17`); `src-go/qa/commandclass/discover.go:35,414` (reads the Dockerfile); `src-go/qa/toolchain/ccykitmodes_test.go:20,55` (reads the real Dockerfile); `src-go/qa/seattext/text.go:21,27` (scope); `scripts/git-hooks/lib/ccy-image-source-paths.bash`; `scripts/bash-limits.allowlist`, `scripts/shellcheck-disable.allowlist`, `.semgrep/bash-conventions.yml`; `qa-routing.tsv:55,238,239,245`; `src-go/command-classes.tsv:32`. Suites: ~40 `scripts/test-ccy-*.bash` and `tests/helpers/ccy_lifecycle/test_plugin.py`, `self_update/test_affected_plays.py`. PLAN.md:238-241 already plans the retirement list. |
| H2  | `files/var/local/claude-code` (3 files)                                                                                                                          | -                                 | `src-go/qa/seattext/text.go:21,27`, `src-go/internal/matrixclientguards/guards_test.go:40` (it reads `cc-teams-settings.json`), `scripts/bash-limits.allowlist`, `qa-routing.tsv:68,239`. Suites: `test-cc-teams.bash`, `test-ccy-launch-args-capture.bash` (both A1 MISSING), `test_chooser_texts.py`.                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| H3  | `files/opt/claude-yolo` minus `optional/teamchat` (16 files)                                                                                                     | P4 / v1 retirement                | **Blocked by deploy:** `optional/agent-bus` (10 files) is installed from the checkout (`play-agent-bus.yml:198` → `agent-bus-install:470-471`). Also read by `src-go/qa/deployeddrift/run.go:176`, `matrixclientguards/guards_test.go:41`, `helpers/agent_bus_lxc/members.py`, `tests/helpers/pingbus/test_{plugin_contract,statusline}.py`, `test-agent-bus-install.bash`. The other subtrees (docs, skills, child-claude, ccy-startup-info.txt) come from the release; `.claude/hooks-daemon.yaml:148,153` hold globs only.                                                                                                                                                                                                            |

**Units blocked by nothing but their own wiring:** A, B, C, and K (already done). D and E–G, V1 are
next, once Unit T is gone (D's suites aside). **Unit T is held up by the 17 suites ccy has not
ported.** **Hard blocks:** P1–P4 still deploy from this checkout, M is imported by live desktop tools
with no module to import from, and Q2 is this repository's QA plumbing. Those need a release or
module change, or an owner decision to un-freeze. Fixing them with workarounds is not an option.

In every unit, also delete the unit's rows in `src-go/extracted-trees.tsv`. Read-only check: no
test was found that requires a row's tree to exist, so leaving a row only keeps the tree from
coming back.
