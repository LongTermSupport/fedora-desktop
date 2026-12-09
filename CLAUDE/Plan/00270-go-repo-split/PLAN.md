# Plan 00270: go repo split

**Status**: In Progress (Phase 1 bar the v1 rows; Phase 2: the kit's trees are deleted, on F44 at `d7c487b70`; Phase 3: src-go and the ccy image take teamchat from lts-agentic-teamchat `v0.1.4`, and the deletion of teamchat's trees waits on five test files that need packages the module keeps internal (Task 3.1); Q1, Q2, Q4 and Q7 decided, Q3, Q5 and Q6 settled by agents, Q8 and Q9 took their recommended answers)
**Created**: 2026-11-26
**Owner**: dev
**Priority**: Medium

## Overview

The owner, verbatim: "I think it woudl be a gret time to etract the ccy stuff into a
standalone repo, and maybe some other fedora-desktop stuff as well? I'd suggest we extract
things that are in go, and then the move to go becomes more of an ectract and refactor at the
same time going forards. full go-qa-ci and proper CI etc for each repo."

This plan splits the Go code under `src-go/` into standalone public repositories under the
same GitHub organisation, each with full CI of its own. fedora-desktop keeps the Ansible plays
and the host-specific tools, and consumes the extracted code at pinned versions. It also
carries the design GitHub issue #441 asks for: ccy as a standalone repository, plus an
"already contained" mode in which an LXC container is the sandbox, so LXC seats run real ccy
with every verb ([DESIGN-contained-mode.md](DESIGN-contained-mode.md)).

The owner, on restarting this work: "we can bug fix on fedora-desktop whilst its still hosting
code - but new features must be post extraction or we're never going to do it. Is anything
being done regards the extraction?" So a fix to code still here lands here, and a new feature
for code that moves waits for its repository. New ccy and teamchat issues are already tracked
in the new repositories, not here (`CLAUDE/Coordinator.md`, commit 55a3cf49d).

Phase 1 needs no open question and is under way. Later phases wait on the questions named in
them. The per-package inventory, the dependency graph and every edge to cut are in
[INVENTORY.md](INVENTORY.md). The CI each repository gets is in [CI.md](CI.md). The owner
questions and answers are in [OWNER-QUESTIONS.md](OWNER-QUESTIONS.md).

## Goals

- Three repositories (Q1: `lts-agentic-go-kit`, `lts-agentic-teamchat`, `lts-agentic-ccy`),
  extracted leaves first. Each starts
  from one clean initial commit of the code as it stands (no history carried, Q2), with its
  own module path, tagged releases, the CI in [CI.md](CI.md) and the full hooks-daemon and
  planning setup from its first commits. Its first plan carries a `HANDOVER.md` that says
  where the code came from and how to read its history in fedora-desktop.
- The new repositories carry the v2 bus only, absolutely clean: no v1 bus code, no v1 parity
  tests, no v1 compatibility shims (Q4).
- fedora-desktop builds and installs the same commands from pinned versions, and every
  capability it has today still works. Once a carve-out is proven, fedora-desktop gets a plain
  deletion commit of the moved code. Its history is never rewritten or force-pushed.
- ccy runs in an LXC seat in contained mode, proved and not assumed, with the existing seats
  migrated one at a time with a rollback ([DESIGN-contained-mode.md](DESIGN-contained-mode.md)).

## Non-Goals

- Extracting the desktop tools (`wsi`, `stt`, `rclone`, `nord`, `ssh-with-key` and the rest of
  INVENTORY.md's "stays" group). They are this host's build. They remain here and import kit.
- Porting the remaining bash to Go as part of a move. A port happens in the new repository
  later, under its own plan ("extract, then refactor").
- Any deploy to the laptop this weekend.

## The repositories

All under `LongTermSupport`, public, created empty (Q1). The groups `kit`, `teamchat` and `ccy`
in INVENTORY.md and the boundary rule (Task 1.1) are the code bound for each.

| Repository (group)                  | What it is                                                                                                                                                                                                                                           | Kind                                                                                                                                                                                          |
| ----------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **lts-agentic-go-kit** (kit)        | the shared leaves: `execx`, `term`, `ui`, `stdinread`, `fsx`, `gitx`, `shellword`, `ttyecho`, `duration`, `ghlogin`, the generic halves of `sudo` and `systemd`, the clock seam, test helpers                                                        | library module only                                                                                                                                                                           |
| **lts-agentic-teamchat** (teamchat) | the v2 agent-team bus: `internal/teamchat/**` (proto, member, admin, host), `cmd/teamchat`, `cmd/teamchat-admin`, the plugin and skill under `files/opt/claude-yolo/optional/teamchat/`, the v2 bus docs                                             | both: binaries (static, amd64 and arm64) and a library for ccy-teams (the public packages in INVENTORY.md)                                                                                    |
| **lts-agentic-ccy** (ccy)           | the launcher (`claude-yolo` bash and Go front, `files/var/local/claude-yolo/`, the image, supervisor plugins, `files/opt/claude-yolo/`), sessions, registry, restore, conversation, transcript, ccy-teams, ccc, cc, the freeze tools, `docs/ccy*.md` | both: binaries and a release payload (the image sources and bash), plus a library for the few desktop tools that read `ccyenv` and `matrixclients`                                            |
| go-qa-ci (exists)                   | already a standalone repository, required by `src-go/qa/go.mod`; the QA and CI library every new repository installs and uses (Q1). The owner: "it is NOT somewhere to put random helpers"                                                           | a QA and CI library only. The generic project rules and repository gates go into it after each repository has copied them, without their plumbing (Q3, settled by agents; OWNER-QUESTIONS.md) |
| fedora-desktop (stays)              | every play, `tasks/`, `vars/`, `environment/`, `helpers/`, the host-specific tools, `src-go/qa`'s gates for this repository's own trees, the tests of the plays against the pinned releases                                                          | the host build                                                                                                                                                                                |

## How work proceeds

- **No new branch in this repository** while the parked pool is at its cap. Work here is
  committed and pushed to `ci/<topic>` (CLAUDE.md "QA Mandatory Before Commits"), then moved
  to F44 once CI is green.
- Work in a new repository is done in its clone under `untracked/split/<repo>/`, on that
  repository's own `ci/<topic>` flow.
- The three GitHub repositories exist, public and scaffolded with no extracted code (Q1). Until an extraction fills one, it
  is used only to track that code's issues. Phase 1 needs none of them.
- **Fixes here, features after extraction.** The owner: "we can bug fix on fedora-desktop
  whilst its still hosting code - but new features must be post extraction or we're never
  going to do it." A new ccy or teamchat issue is filed in its new repository, not here
  (`CLAUDE/Coordinator.md`).
- Every host run is queued in `CLAUDE/Plan/meta-deploy.list`. None is queued for this
  weekend.

## Tasks

### Phase 0: owner decisions

- [x] ✅ **Task 0.1**: The owner answers Q1 to Q9 and creates the repositories (the
  team's open question 31). The answers are recorded in OWNER-QUESTIONS.md. Q1, Q2, Q4 and Q7
  are answered and the three repositories are created; Q3, Q5 and Q6 are settled by agents;
  Q8 and Q9 took their recommended answers on 7 Dec under the owner's standing rule (take the
  recommended option unless it is controversial): teamchat apart from ccy (the repositories
  already exist apart), and ccy extracted first with no behaviour change, contained mode after.

### Phase 1: cut the boundaries inside fedora-desktop (no repository needed, no behaviour change)

- [x] ✅ **Task 1.1**: Defence Before Fix for the class "an import across a planned repository
  boundary". A project rule (`project_repo_boundary`, `src-go/qa/rules`) reads the group of
  each package from one table (INVENTORY.md's groups: kit, teamchat, ccy, stays, stays-v1) and
  fails an import that runs against the order kit ← teamchat ← ccy ← stays, or from a moving
  package into stays-v1. Prove it red on today's edges (`stdinread` → `teamchat/clock`), then
  record the known edges as the ratchet. Done: red on 45 edges (105 imports), the ratchet
  `repoBoundaryEdges` in `qa/rules/table.go` names each edge's task, and the rule blocks every
  other one from now on (CLAUDE/GoProjectRules.md). The sweep found edges INVENTORY.md did not
  list: `ui` → `teamchat/clock`, `procend`'s test → `teamchat/reexec`, `teamchat/admin`'s test
  → `teams/seatadd`, `teamchat/member/guest` → `teams/seatchoice` and `transcript`, and
  `teams/declwrite` → `hostvars`.
- [ ] 🔄 **Task 1.2**: Cut each edge of the ratchet (and INVENTORY.md's "Cross-boundary
  edges" that are not imports), one commit per edge with its tests, each removing its rows. The
  clock moves to kit. `systemd` and `sudo` are split. `matrixclients`, `compactfloor` and
  `hostcheckout` take their values from config. Checkout-reading tests move to `testdata/`.
  There is no provisioner hook: `main.RootDir`'s v1 use (the v1 seat install through
  `declare.py` and `play-agent-bus.yml`, read in `teams/host` and `teams/board`) goes with v1
  (Task 1.5). `RootDir` is a build flag today (`-X main.RootDir`, set by
  `play-claude-yolo.yml` for `cc-project-dir` and `ccy-teams`); its v2 users,
  `cc-project-dir` (`internal/ccproject`), `ccy-teams` itself, `teams/config` (the root of its
  derived paths) and `teams/ops`'s check that a play lies under the checkout, take the checkout
  path from a ccy config value set by the play instead (INVENTORY.md's cross-boundary table).
  The v1 rows of the ratchet (35 from `teams` and its subpackages, 2 from `lightning`) are not
  cut here; they go when v1 is deleted. Done when the ratchet is empty, which is after Plan 00282 has removed v1. Cut: the clock is `internal/clock` (kit), so `stdinread`,
  `leakcheck` and `ui` no longer import teamchat (three rows gone). The re-exec test helper is
  `internal/reexec` (kit), so `procend`'s test no longer imports teamchat (one row gone). Transcript
  reading is `internal/teamchat/transcript` (it imports only `execx`), so `teamchat/member/guest`
  no longer imports ccy for it (one row gone). The seat choice is `internal/teamchat/seatchoice`
  (the rows, the order and the kinds), and `WaysOn`, the one part that names tmux's attach line,
  is ccy's `internal/teams/seatways`, so the guest no longer imports ccy for it (one row gone).
  The reader of `member add`'s state refusal is `internal/teamchat/staterefusal` (it imports only
  `proto`), which ccy's `seatadd` reads through and `teamchat/admin`'s contract test pins, so that
  test no longer imports ccy (one row gone). `hostvars` is a generic `host_vars` editor that
  imports only `fsx` of this module's packages (and the YAML library), so its group is kit rather than stays: ccy's `teams/declwrite` and the
  desktop's `setuprclone` and `vaultlist` all use it from there (the last non-v1 import row gone).
  `sudo` is the generic wrapper alone: the two root paths of the v1 bus (`AgentBus`,
  `InstallTool`) are `internal/agentbus`'s `wrapperPath` and `installerPath`, the one package that
  names them, and `sudo`'s tests use paths of their own.
  `systemd` is the generic view alone (`systemctl` and `busctl`, plus `ListServices` for any
  glob); the agent-bus homeserver units and the Element and Lightning scope launch are ccy's
  `internal/teams/teamsystemd`, built over it.
  `matrixclients` already embeds its list (`clients.json`), so ccy owns the data; the tests that
  scan this repository's plays, settings and launcher against it are `internal/matrixclientguards`
  (this repository's, test only), and `matrixclients` itself reads no checkout path.
  `compactfloor` owns the default (`DefaultTokens`); the play writes
  `ccy_restore_compact_floor_tokens` into the set-going unit only when host_vars gives it, and a
  unit with none means the default.
  `hostcheckout` needs no change: its LXC path is root's `/etc/lxc/lxc.conf` read through an
  injected reader, else LXC's own default, which is ccy's knowledge of LXC and no path of this
  repository, so no config value is added.
  `RootDir` is gone as a build flag: `play-claude-yolo.yml` writes the checkout to
  `/var/local/claude-yolo/checkout` (root-owned, world-readable, in ccy's own install tree) and
  `internal/ccycheckout` reads it for `ccy-teams` and `cc-project-dir`. That file is the one
  install-time link to the checkout, so the ccy repo can drop it later. The parity suites build
  with the `ccyteamstest` tag, which reads a stand-in named by `CCY_TEST_CHECKOUT_FILE`.
- [x] ✅ **Task 1.3**: Make the teamchat packages ccy imports into teamchat's API: the list in
  INVENTORY.md. Each is documented as a stable surface, and the rest of teamchat stays
  unexported. Done: `project_repo_boundary` fails an import of a teamchat package from another
  group unless the package is in `teamchatAPI` (`qa/rules/table.go`), and each of the 24
  listed packages says in its package doc that it is teamchat's published API (a test holds
  both). Seven ccy imports INVENTORY.md had not listed joined the API, and `teamchat/tripwire`
  (new on F44, imported by `internal/lightning`) joined at the F44 merge; fedora-desktop's own
  tests that read teamchat's internals (`helpcheck`, `checkoutguards`, `installplay`) are
  ratchet rows, each naming its task.
- [x] ✅ **Task 1.4**: Sort the project rules (`qa/rules/rules_test.go` asserts the count) by
  scope (INVENTORY.md's qa table): generic, teamchat, ccy or this repository. Where the generic
  rules and gates go is Q3, settled by agents: each new repository gets a copy of the gates
  first, and the generic ones go upstream into go-qa-ci after (Q1's ruling, go-qa-ci a QA and
  CI library and "NOT somewhere to put random helpers", holds for the plumbing). Done:
  `ruleScopes` in `qa/rules/scope.go` gives each of the 88 rules its scope (39 generic, 26
  teamchat, 22 ccy, 1 stays), a test fails a rule without one, and each row's reason is in
  [rule-scopes.tsv](rule-scopes.tsv). Six generic rules carry allowance rows of several groups;
  each repository takes only its own rows.
- [ ] 🔄 **Task 1.5** (re-scoped by D5, below): v1 is deactivated, not removed, before the ccy
  extraction. The owner, 7 Dec: "i said for now we skip removal and just "deactivate"" (Plan
  00282 D5 and Task 0.4: every route that starts, joins or creates a v1 team refuses, the code
  dormant). So nothing is cut here: ccy-teams' 37 v1 ratchet rows (35 `teams*`, 2 `lightning`)
  stay until the dormant v1 code is deleted in the ccy repository, and the `stays-v1` group
  moves with ccy (D5 route). The boundary rule (Task 1.1) still fails any new import into
  `stays-v1`.
  - Acceptance: Plan 00282 Task 0.4 on F44 (the deactivation), and `extract.bash ccy` carrying
    exactly table.go's `groupStaysV1` rows, refusing any other.
  - Acceptance for Phase 1: `go build ./...`, `./scripts/qa-changed.bash` on each commit,
    full `qa-all.bash` green on F44, the boundary rule blocking with an empty ratchet, and
    every command in `scripts/go-binary-suites.tsv` passing its suite unchanged.

### Phase 2: extract kit (the leaf)

- [x] ✅ **Task 2.1**: A freeze gate here: a commit touching a tree listed in
  `src-go/extracted-trees.tsv` fails, naming the repository it now lives in. It is proved red,
  and the row is added before the extraction. Done: `scripts/qa-extracted-trees.bash` (Go:
  `src-go/qa/extractedtrees`), in `qa-changed` and `qa-all`; the 21 kit trees have their rows,
  and `--files src-go/internal/execx/exec.go` is refused naming `lts-agentic-go-kit`. The rows
  came after the import (Task 2.2), not before it: the import was made while this gate was
  unlanded, and one kit file changed here after it (`ttyecho_test.go`, `1c7a3d7d6`), carried to
  the kit by Task 2.4's commit there.
- [x] ✅ **Task 2.2**: Done in the kit repository: its initial commit `7e8e2e0` is the kit tree
  of fedora-desktop `a588f2e9e3df5291ad8ced8582810d22b4c08515` (on F44), gitleaks and the
  denylist scan green in its CI. Clean import, no history (Q2). A plan-folder script `extract.bash kit`
  copies the repository's paths, as they stand at one named fedora-desktop commit, into a
  clone of `lts-agentic-go-kit` under `untracked/split/lts-agentic-go-kit/` (made, or an
  existing clean one reused), on a new local `ci/extract`, never this checkout. It runs the
  private-names scan and gitleaks over that tree, and fails before any commit if either
  finds something or checked nothing. The tree is then committed as one signed initial commit
  whose message names the source sha. No `git filter-repo`, no `git subtree`, and no step for
  a human to run.
  - Status: [extract.bash](extract.bash) is written and its `--check` dry run passes end to
    end against a stand-in freeze list. It refuses a source commit not on `origin/F44`, a kit
    list that differs from the `groupKit` rows of `src-go/qa/rules/table.go` at that commit,
    a commit without the freeze-gate row (so Task 2.1 comes first), a clone folder that is
    not its own repository or clones another URL, and a clone that already has a local
    `ci/extract` (an earlier import is never reset). The report names what each check
    covered.
  - Open, for the plan to decide: `internal/gitx/trusted.go` names the fedora-desktop
    repository as a trusted one in a string, which no import check can see; it goes into the
    kit as it stands.
- [x] ✅ **Task 2.3**: In the new repository, from its first commits: the module path
  (`github.com/LongTermSupport/lts-agentic-go-kit`), imports rewritten by a Go tool over `go/ast` (never
  `sed`), and the CI in [CI.md](CI.md). The full hooks-daemon setup: the daemon installed, its
  config and handlers, and the planning workflow (`CLAUDE/Plan/`, `mkplan.bash`, plan QA), with
  a `CLAUDE.md` pointing at the shared rules. Then tag `v0.1.0`. Done there: the rewrite
  `8a1918f`, go-qa on amd64 and arm64 with the 39 generic rules, the cross build and public
  safety required on `main`, the daemon and planning workflow, and `v0.1.0` signed on the
  CI-green `ee63ff3`, resolving through the module proxy. Its GitHub release with checksums
  waits on the kit's release workflow (its Plan 00001 Task 3.1); a library pin needs only the
  tag and `go.sum`.
- [ ] ⬜ **Task 2.4**: The new repository's first plan carries `HANDOVER.md`: the fedora-desktop
  commit sha the code was taken from, the source paths and where each landed, and the exact
  commands to read its history in fedora-desktop (for example
  `git log --follow <sha> -- <path>` and `git blame <sha> -- <path>`, run in a fedora-desktop
  clone).
- [x] ✅ **Task 2.5**: Switch fedora-desktop over: `require` the pinned tag, `go mod vendor`,
  add a `go-deps.allowlist` row, and rewrite the imports with the same tool, while the old tree
  still sits beside it unused. Built: kit `v0.1.0` required and vendored with its allowlist
  row; go-import-rewrite (given `--skip DIR`, so the frozen kit trees keep their imports)
  moved 1047 files to the kit module; the project rules find a kit owner in the kit module
  (`kitHomes` in `qa/rules/table.go`, held to this plan's freeze rows by a test), since they
  matched owners by the `/internal/<pkg>` suffix only; the ccy image's `image-source-paths`
  regenerated, with the CCY and container versions bumped. Done: CI green on it (run
  47905372444, `0eed1f185`), on F44 since `9dd09a206`.
- [ ] 🔄 **Task 2.6**: Once the carve-out is proven (fedora-desktop builds from the new
  repository, no capability is lost, CI is green on F44, the aarch64 lane included), one plain
  deletion commit
  removes the moved tree from fedora-desktop, and the freeze gate's row (Task 2.1) goes in with
  it. Never a force-push or a history rewrite.
  - Acceptance: the Phase 1 checks again, `go list -deps ./...` naming the kit module at the
    pinned tag, and a commit to the deleted path refused by the freeze gate.
  - Status: the deletion commit is built on a work branch: the 21 kit trees removed (their 21
    freeze rows kept, so the gate refuses any file recreated under them: `--files src-go/internal/clock/x.go` is refused naming `lts-agentic-go-kit`), `go build` and
    `go vet` clean in both modules, `go list -deps ./...` naming the kit module at `v0.1.0`,
    `image-source-paths` unchanged when regenerated. Docs, comments and tests that named a
    deleted tree as a live package now name the kit's (history, red/green records and fixture
    worlds keep the old names). Defence Before Fix: two tests had gone hollow (an import guard
    in `teamchat/member/kit` and one in `teamchat/seat` matched the old paths, so a kit import
    passed them); `checkoutguards`' `TestNoLiteralNamesAnExtractedTree` now refuses any Go
    literal of this module naming an extracted tree by its old path, red on those two and a
    dead sweep exclusion, then fixed. Phase 1 checks: `go build` (both modules), the boundary
    rule's tests, and `qa-changed.bash` all pass, except its Go stage, which cannot run on arm64
    ([#426](https://github.com/LongTermSupport/fedora-desktop/issues/426)) and is judged by CI;
    the full `qa-all` and the `go-binary-suites.tsv` suites are CI's on the `ci/` branch. Follow-up:
    the QA module's twins of kit packages
    ([#577](https://github.com/LongTermSupport/fedora-desktop/issues/577)). `go.mod` tidied
    (the Charm modules now indirect), so CCY 3.124.708 and container 2.84.706. Under the
    teamchat freeze the deletion leaves the frozen teamchat trees byte-identical to F44 (landed
    on F44: `d33ef4a11`, in F44's history at `d7c487b70`; what is left of this task is only its
    F44-arm gate, below), so the
    two hollow guards there stay; by the owner's Q76 answer the sweep judges only deleted trees
    and skips files under a frozen tree still present (taken from `extracted-trees.tsv`, so the
    skip ends with the tree), and the fix lands upstream
    ([lts-agentic-teamchat#86](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/86);
    [report](subagent-reports/261208-kitfreeze.md)). CI: green on
    the branch (run 47924818281) and the full run on F44 `9dd09a206` (47916707771). F44-arm's
    last QA run (`589acbba6`, 2 November, diverged from F44) failed, so that half of the gate
    is not met; it lands when the coordinator settles it
    ([report](subagent-reports/261207-phase2c-kit.md)).
  - Decision, the repo-boundary rule after kit leaves: the 21 `groupKit` rows of `repoGroups`
    go (`TestRepoGroupRowsExist` needs each row to be a directory), and no rule replaces them.
    An import of the kit module is outside src-go, so the rule never judges it, and it needs no
    judging: kit is the bottom of the order, so every group may import it, and a kit package
    cannot import a fedora-desktop one, because every package of src-go another module could
    import is `internal/`, which Go refuses. Mapping the kit module path onto `groupKit` was
    considered and dropped: it could only ever answer "allowed". `groupKit` itself stays (the
    rule's fixtures use it, and teamchat's rows may still need it until Phase 3). The
    reasoning is in the rule's doc and its GoProjectRules.md entry. `extract.bash kit` reads
    the rows at its source commit, so it still works for a commit before this one, and is
    unchanged.

### Phase 3: extract teamchat

- [ ] 🔄 **Task 3.1**: The Phase 2 steps for teamchat. The paths are `src-go/internal/teamchat/`,
  the two commands, the plugin and skill, the v2 bus docs, and the teamchat project rules and
  tagged stages. The repository requires kit.
  - Status: `extract.bash teamchat` is written on Phase 2's shape (UNITS pairs, the import map):
    every Go package of the four `groupTeamchat` units, the plugin tree, and each
    `docs/teamchat-TOPIC.md` (none until Plan 00282 Task 4.4), laid out as the teamchat
    repository's LAYOUT.md says (`teamchatAPI` at the module root, the rest under `internal/`,
    `installplay` left here); it writes the import map, with the kit units, and the freeze-gate
    rows to land with the import.
  - v1, decided: the dormant v1 code moves as it is, the way ccy carries its `stays-v1` group
    (D5): `migrate/v1`, `v1names` (with its Tuwunel fixtures) and the v1 fakehs test arrive in
    the teamchat repository and are removed there later. The owner, verbatim: "for now we skip
    removal and just "deactivate"". So the script has no v1 refusal, and no v1 code is deleted in
    this phase.
  - gitleaks: the teamchat repository's required secret scan (go-qa-ci's `secret-scan.sh`)
    refuses any `.gitleaks.toml` or `.gitleaksignore`, so the 13 fake test values are written
    here so gitleaks' default rules do not fire on them (low entropy, or joined from parts),
    fedora-desktop's 5 teamchat allowlists are gone, and the script scans with no configuration
    and refuses one in the tree.
  - Deleted here, on `ci/604-teamchat-v0110` (CCY 3.124.716, container 2.84.713): the five tests
    read the module's exports, then `src-go/internal/teamchat`, the `teamchat`, `teamchat-admin`
    and `teamchat-loadgen` commands and their freeze-gate rows are gone. `installplay` stays,
    as `src-go/internal/installplay`. The teamchat project rules, tagged stages and
    `teamchatAPI` rows went with the tree.
  - Imported from `9dd09a206` (on F44) into lts-agentic-teamchat; on its main at `927b22e`
    (fast-forwarded, signed, CI green on amd64 and arm64, teamchat PR 82 included): the import
    commit, the import rewrite with kit `v0.1.0` at this repository's dependency versions, the
    tests that read this layout moved to that one, HANDOVER.md, this repository's golangci
    configuration carried, and the 26 project rules re-scoped to the new layout behind a
    detector (they had judged nothing: teamchat issue
    [79](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/79)). The 45 freeze rows
    are in `src-go/extracted-trees.tsv`, so the teamchat trees here take deletions only. Detail:
    [subagent-reports/261207-phase3c-teamchat.md](subagent-reports/261207-phase3c-teamchat.md).
  - Switched over (Task 2.5's step for teamchat): lts-agentic-teamchat `v0.1.4` is required,
    vendored and allowlisted, and every package outside the frozen trees imports the 24 API
    packages from it (go-import-rewrite, each frozen tree skipped). The project rules match an API
    owner at its home in the module (`teamchatHome` in `qa/rules/table.go`, beside `kitHomes`).
    The ccy image's member kit is the pinned release (below, Task 3.3).
  - Blocked, the deletion: five test files still import the in-tree copy, because what they read
    is internal in the module. `installplay`'s `kit_test.go` (`member/kit`: `Dirs`, `Parts`),
    `lxc_test.go` (`host/lxc`: `Line`, `LineKind`, `Deferred`, `Skipped`, `Changed`,
    `WhyReach`) and `units_test.go` (`host`: `DropIns`, `Pin`), and `checkoutguards`'
    `lxcseatdoc_test.go` (`host/lxc/unit`: `Session`, `Render`; `v1names.LXCSeatDoc`) and
    `lightning_test.go` (`v1names.InaccessiblePaths`). `helpcheck` also imports `admin`,
    `loadgen` and `member/cli` in-tree, but only for the in-tree commands it builds, so those rows
    go with the deletion. Each needs the module to export the API, or the test to move to the
    teamchat repository; no code is copied back here. Then the plain deletion commit of the 45
    trees, as Task 2.6's. [Report](subagent-reports/261208-teamchat-deletion.md).
- [ ] 🔄 **Task 3.2**: Release `v0.1.0`: static binaries for amd64 and arm64, `sha256sums.txt`,
  signed ([CI.md](CI.md)). The release workflow is on the teamchat repository's `main`
  (`d40455a`, CI green); it signs with an SSH release key, the route of fedora-desktop's
  `release.yml`.
  - External dependency: the environment `release` and its secret `RELEASE_SIGNING_KEY` on the
    teamchat repository are made by the team that owns the organisation's release keys, through
    the coordinator; this plan makes no key and no secret.
- [x] ✅ **Task 3.3**: fedora-desktop consumes it (Q5, settled by agents): `play-teamchat.yml`
  and the member kit install the signed release binaries, with the version and sha256 pinned in
  a reviewed fedora-desktop commit. `teamchat/installplay`'s tests stay here and test the play
  against the pinned release.
  - Acceptance: the play's tests pass, `teamchat-cross-build` passes for both architectures,
    and a `meta-deploy.list` entry is queued (not this weekend). After deploy, the running
    team's seats answer `teamchat` verbs at the new version.
  - Status: `files/usr/local/share/teamchat/teamchat-release.pin` pins v0.1.1 (version, source
    digest and the sha256 of each of the four binaries). The play installs it on the target: each
    binary downloaded against its pinned sha256, and both programs' version output checked,
    before anything is linked. The reviewed per-asset sha256 pins are the integrity proof, so no
    signature is checked at install time; the release's `sha256sums.txt` signature was verified
    by hand with the release key when the pins were taken (the report). Nothing is built, so the
    controller needs no Go and `tasks/teamchat-build-go-commands.yml` is gone. installplay's
    tests hold the pin's shape and the play to it. The host run is queued in `meta-deploy.list`; the seats' check at the new version is
    that run's report. Detail:
    [subagent-reports/261208-p270t33.md](subagent-reports/261208-p270t33.md).
  - The pin is at `v0.1.4` (its `sha256sums.txt` signature verified with the release key). The
    ccy image's member kit comes from it too: the Dockerfile's builder stage downloads the member
    binary against the pinned sha256, takes the plugin and settings from the tagged commit only
    when its tree is the pinned digest, and checks the binary's version output; nothing of
    teamchat is built from src-go, and `tasks/teamchat-ccy-kit.yml` and `image-source-digest`
    are gone. CCY 3.124.712, container 2.84.709. The step was run here with scratch paths, not
    in an image build: the acceptance is a real image build on both architectures (the queued
    `changed-plays` runs `play-claude-yolo.yml`, which rebuilds it).

### Phase 4: extract ccy

- [ ] 🔄 **Task 4.1**: The Phase 2 steps for ccy (D5 route): `extract.bash ccy` copies
  table.go's `groupCcy` units and the dormant `groupStaysV1` units, `files/var/local/claude-yolo/`,
  `files/var/local/claude-code/` (`cc`, read by ccy-teams' tests), `files/opt/claude-yolo/` (bar
  teamchat's optional tree), `docs/ccy*.md`, and the ccy gates (`ccyversionbase`, `lxcattach`,
  `nokill`, their commands and the `src-go/qa` plumbing they import; not the per-commit
  version-bump gate, Task 4.2). Layout: `ccyenv`,
  `matrixclients` and `playlock` (imported by desktop tools) at the module root, every other
  package at its path under `src-go/`, the file trees at their own paths, the gates under `qa/`.
  It refuses a v1 list that differs from `groupStaysV1`, a row of another group nested under a
  ccy unit, and an import of anything but its own units, kit units, the ccy qa module's
  plumbing and teamchat's published API (`teamchatAPI`), and writes the import map
  `go-import-rewrite` takes. The repository requires kit and teamchat. Its freeze rows follow
  the import (the rule in `src-go/extracted-trees.tsv`), with `git diff <source>..` over the
  trees empty in that commit.
- [ ] 🔄 **Task 4.2**: Release payload (Q6, settled: a release tarball pinned by version and
  sha256): the binaries for both architectures plus a
  `ccy-<version>.tar.gz` of the image sources, bash launcher and plugins, signed and
  checksummed. `CCY_VERSION` becomes the release tag.
  - The release workflow is on ccy's `main` (`6a4d45c`), with CI green. It runs on a tag push
    only. The owner has to set its repository secret `RELEASE_SIGNING_KEY` (one owner run of
    `ccy-release-key.bash`, in this folder). The tagged stages and the dry run wait for the
    import ([report](subagent-reports/261207-phase4b-ccy.md)).
  - **The version is the release tag; nothing is bumped per commit** (owner, through the
    coordinator: lts-agentic-ccy issue 98). The per-commit bump gate does not cross
    (`extract.bash` leaves out `ccyversionbase`, `qa-ccy-version-base` and `branchhygiene`).
    After the import:
    - Go: the release build links the tag into `version.release`, and every Go reader of the
      ccy version (`ccylaunch`, `containerimages`, `checkoutpin`, `cmd/claude-yolo`) takes it from
      `version.String()`. A build with no release linked in reports `development`.
    - Bash launcher, image label and container version: the release workflow writes the tag into
      a generated `VERSION` file in the tarball. The launcher and the image build read that
      file, and a tree without it is a `development` build. A `development` image always counts
      as stale against a release. Whether a launcher-only release rebuilds the image is
      decided there, from a hash of the image sources, so it never needs a hand bump.
    - `docs/ccy-changelog.md`'s per-version entries become the release notes of each tag.
- [ ] 🔄 **Task 4.3**: `play-claude-yolo.yml` and the freeze plays install the pinned release
  (the version and the checksum both pinned) in place of the checkout copy.
  - `v0.1.0` could not be pinned (lts-agentic-ccy issue 156); v0.1.2 closed issue 157 (the
    tarball gaps), but v0.1.2 and v0.1.3 ship the teamchat kit group-writable. `v0.1.16` (no
    group- or other-writable kit file; its build fails on one; its libs call Plan 00286's
    `_ccy-` names; no Go cache mounted since v0.1.12; a team seat with no supervisor refuses to
    start; the image carries gcc and libc6-dev so `go test -race` runs; git in the container verifies the session's own signed commits;
    `restore --check` refuses a `--supervise` record whose checkout ships no supervisor;
    container 2.84.712) is pinned in
    `files/usr/local/share/ccy/ccy-release.pin`: the version, the tagged commit and a sha256 per
    installed asset (10 commands for both architectures, and the tarball). The pins were taken
    after `sha256sum --check` and the `release-signers` signature of `sha256sums.txt` passed and
    the tag verified as a GitHub-verified signed tag on `8ca22be`. Because the release mounts no Go cache, this repository's tracked
    `.claude/ccy/ccy.env` exports `GOCACHE`, `GOMODCACHE`, `GOLANGCI_LINT_CACHE` and
    `GOQA_TOOLS_DIR` under `/workspace/untracked/go-cache/` (the recipe in the release's
    `docs/ccy.md`), so the container's `--rm` exit does not delete a cache one file at a time.
  - `tasks/ccy-release-command.yml` downloads and installs one command against its pin (the
    front, `cc-project-dir`, `cc-claude`, `cc-token`, `ccy-sessions`, `ccy-teams`,
    `ccy-token-usable`, `ccy-network-policy`, and `podfreeze` and `lxcfreeze` through
    `tasks/deploy-freeze.yml`). `tasks/ccy-release-tree.yml` unpacks the tarball and refuses one
    whose `VERSION` or `source-commit` is not the pin's; the launcher, libs, cc files and the
    image's build context come from it, and the image builds from the release's commit.
    `tasks/ccy-version.yml` is gone. Still built here: `chat-client-info` (not in the release),
    `container-images` (`play-podman.yml` builds it too) and `ccc`. `ssh_agent_filter.py` comes
    from the release's `lib/` (its `__pycache__` is not installed).
  - `scripts/test-ccy-info-flags.bash` runs every case against the pinned front with the
    tarball's launcher too, and holds the pin to the plays' commands. The host run is queued
    (the `changed-plays` entry in `meta-deploy.list`).
  - No degrade from the checkout build. The release image's teamchat member kit is the whole
    kit (teamchat v0.1.9's binary, plugin and `settings.json`, built by the release's Dockerfile
    with modes 755/644). `CCY_VERSION` falls from the checkout's 3.x to the release's 0.1.x, so
    `container-images stale` counts an image a 3.x ccy built as older than any release below 3.
    ccc's required container version is read from the release's launcher, not the checkout's
    (a higher 2.84.x than the release image's label), which made ccc refuse the image. The
    launcher's libs are the pin's `ccy_libs`, the one list the play installs and
    `test-ccy-info-flags.bash` lays out (it fails on a tarball lib the list leaves out). The
    commands the libs run by name are the pin's `ccy_lib_commands`: from v0.1.6 the libs call
    `_ccy-network-policy` and `_ccy-token-usable`, whose release assets keep the plain names (Go
    skips a `cmd/` directory starting with `_`), so the play installs each asset under its mapped
    name, removes the old unprefixed copy in the same run, and the same test fails on a `_ccy-` name the libs call that no entry installs; the qa-ansible rule `ccy-tree-from-checkout` refuses any play that
    reads the checkout's ccy tree or `helpers/ssh_agent_filter`.
  - The image's teamchat comes from a pinned teamchat release, sha256-checked per architecture;
    the ccy release payload pins its own (v0.1.9) in its Dockerfile, not `play-teamchat.yml`'s.
  - Acceptance: every ccy verb, ccy-teams verb, the supervisor, restore across a reboot and
    the network policy pass the same checks as before the move, on both architectures (x86_64
    and aarch64, both on F44). The old checkout path is removed only after that, by a plain
    deletion commit of its own, as Task 2.6's was for the kit.
  - The pin is the only ccy version fedora-desktop holds. Moving the pin is the one bump.
    `scripts/qa-ccy-version-bump.bash` and `qa-ccy-version-base.bash` go with that deletion,
    because the trees they judge leave this repository then.

### Phase 5: contained mode (#441), built in the ccy repository

- [ ] ⬜ **Task 5.1**: The launch seam `podman | contained`. Above the seam everything is
  shared code ([DESIGN-contained-mode.md](DESIGN-contained-mode.md) section 1).
- [ ] ⬜ **Task 5.2**: The three-part proof and its refusal (section 2), test-first, with a
  fixture per failing check. A plain host must be shown to refuse.
- [ ] ⬜ **Task 5.3**: Host-side network policy on the container's veth (Q7, approved:
  host nftables on the veth, written by this repository's LXC play), the inside
  probe, and the shared tool inventory manifest checked by `ccy doctor --contained`.
- [ ] ⬜ **Task 5.4**: The in-container `ccy-restore.service` and its order after
  `lxc@<name>.service` (Plan 00266 C.2). Resume is by conversation id (#431).

### Phase 6: migrate the LXC seats

- [ ] ⬜ **Task 6.1**: A throwaway seat, then the five declared seats, then the running one,
  each with its rollback (section 3). Each step is queued in `meta-deploy.list`.

### Phase 7: v1 removal (Plan 00282)

- [ ] ⬜ **Task 7.1**: v1 is removed from fedora-desktop by Plan 00282 (v1 agent bus removal),
  on the owner's ruling (Task 1.5: "V1 should be FULLY REMOVED"). This plan only tracks it: when
  00282 lands, the `stays-v1` group and its 37 ratchet rows are gone, and the boundary rule
  drops the group.

### Phase 8: close

- [ ] ⬜ **Task 8.1**: The `qa-reviewer` agent over the whole of fedora-desktop's diff, and
  over each new repository's first release.

## Dependencies

- Builds on GitHub issue #441 (its design is DESIGN-contained-mode.md) and #431.
- Overlaps Plan 00262: this plan owns the split (00262's Phases 2 to 4), with no history (Q2)
  (Q2). 00262 keeps its Phase 1, interim CI wins not covered here.
- Meets Plan 00266 C.2 (`lxc@<name>.service`) in Task 5.4.
- Task 1.5 and Phase 7 depend on Plan 00282 (v1 agent bus removal): v1 is deleted there, and
  ccy-teams' v1 edges go with it.
- In-flight teamchat plans (00266, 00267, 00269) keep landing in `src-go/internal/teamchat/`
  until Task 3.1's freeze. The freeze waits until they are quiet or finished.

## Open questions for the owner

Each question, its recommendation and the owner's verbatim answer are in
[OWNER-QUESTIONS.md](OWNER-QUESTIONS.md). State:

- **Decided** (owner, 2026-12-02): **Q1** names: the `lts-agentic-` prefix, so
  `lts-agentic-go-kit`, `lts-agentic-teamchat` and `lts-agentic-ccy`, created public and empty;
  every new repository installs and uses go-qa-ci for its QA and CI, and go-qa-ci is "NOT
  somewhere to put random helpers".
- **Decided** (owner, 2026-11-26): **Q2** history: no history split; one clean initial commit
  per repository, a `HANDOVER.md`, and a plain deletion commit here (Tasks 2.2 to 2.6). **Q4**
  v1 bus: the new repositories carry v2 only; v1 stays here (superseded by Q44, below) (Tasks
  1.5, 4.1, Phase 7). **Q7** network policy: approved as proposed (Task 5.3).
- **Settled by agents** (engineering trade-offs, 2026-12-04; the owner may reverse any):
  **Q3** shared gates: each new repository copies the gates first, the generic ones go upstream
  into go-qa-ci after (Task 1.4). **Q5** a host installs the signed release binaries, version
  and sha256 pinned in a reviewed fedora-desktop commit (Task 3.3). **Q6** ccy's non-Go payload
  is a release tarball pinned by version and sha256 (Task 4.2).
- **Superseded** (owner, Q44, 2026-12-04): Q4's "v1 stays here": v1 is fully removed by Plan
  00282 (Task 1.5, Phase 7).
- **Recommended answers taken (7 Dec, the owner's standing rule):** Q8 teamchat apart from
  ccy; Q9 ccy first with no behaviour change, then contained mode.

## Success Criteria

- [ ] Each new repository is green on its CI (both architectures) and has a signed release.
- [ ] Each new repository has the full hooks-daemon and planning setup, a first plan with
  `HANDOVER.md`, and no v1 bus code.
- [ ] fedora-desktop holds each moved tree's plain deletion commit, with no history rewritten.
- [ ] fedora-desktop builds every command from pinned versions, and `qa-all.bash` and the
  aarch64 install lane are green on F44.
- [ ] Nothing in INVENTORY.md's "stays" group or any play lost a capability.
- [ ] An LXC seat runs ccy in contained mode, and a plain host refuses contained mode with the
  reason.
- [ ] Every existing LXC seat is migrated with its conversation kept.

## Risks & Mitigations

The risk table, with impact, probability and mitigation, is in [RISKS.md](RISKS.md). The two
high-impact ones: an install-specific name leaking into a new public repository, and contained
mode turning yolo on for a plain host.

## Delivery & Milestones

<!-- Curated milestones + delivery commit hashes only (git is the SSoT for
     "when" — do not add dates). The blow-by-blow activity log lives in
     JOURNAL/00270-Journal-YY-MM-DD.md — see CLAUDE/PlanJournalling.md. -->

- Design drafted (this commit)
