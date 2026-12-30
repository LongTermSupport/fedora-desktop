# Plan 00270: go repo split

**Status**: In Progress (Phase 1 bar the dormant v1 rows, which move with ccy; Phase 2: the kit's trees are deleted, on F44 at `d7c487b70`; Phase 3: src-go and the ccy image take teamchat from lts-agentic-teamchat `v0.1.14`, and teamchat's in-tree code is deleted from F44 (`9cdb5b413`, #604); Q1, Q2, Q4 and Q7 decided, Q3, Q5 and Q6 settled by agents, Q8 and Q9 took their recommended answers)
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
design for LXC seats running real ccy with every verb, by rootless podman inside the LXC
(double containment), with plain cc mode as the fallback
([DESIGN-double-containment.md](DESIGN-double-containment.md)).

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
- The new repositories carry the v2 bus only, with no v1 bus code, no v1 parity tests and no v1
  compatibility shims (Q4), except the dormant, deactivated v1 units that move with ccy and
  with teamchat's `migrate/v1` and `v1names` (D5; the owner, 7 Dec: skip removal for now and
  just deactivate). Plan 00282 removes them later, in those repositories.
- fedora-desktop builds and installs the same commands from pinned versions, and every
  capability it has today still works. Once a carve-out is proven, fedora-desktop gets a plain
  deletion commit of the moved code. Its history is never rewritten or force-pushed.
- ccy runs in an LXC seat under double containment (rootless podman in the LXC), proved on a
  throwaway LXC and not assumed, with the existing seats migrated one at a time with a rollback
  ([DESIGN-double-containment.md](DESIGN-double-containment.md)).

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
- Work in a new repository is done in its clone at
  `${XDG_CACHE_HOME:-~/.cache}/fedora-desktop/plan-00270/<repo>/` (`plan_git_cache`, outside the
  checkout: a clone under `untracked/` kept a worktree from being removed, issue #697), on that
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
  already exist apart), and ccy extracted first with no behaviour change, LXC seat support (Phase 5) after.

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
  v1 rows stay until Task 4.3's deletion commit. The decisions and the edges cut so far are in
  [TASK-DETAIL.md](TASK-DETAIL.md#task-12-cut-each-edge-of-the-ratchet).
- [x] ✅ **Task 1.3**: Make the teamchat packages ccy imports into teamchat's API: the list in
  INVENTORY.md. Each is documented as a stable surface, and the rest of teamchat stays
  unexported. Done: `project_repo_boundary` fails an import of a teamchat package from another
  group unless the package is in `teamchatAPI` (`qa/rules/table.go`; empty on F44 now that the
  in-tree copy is deleted), and each of the 24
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
    full `qa-all.bash` green on F44, the boundary rule blocking with only the dormant v1 rows
    left in the ratchet, and
    every command in `scripts/go-binary-suites.tsv` passing its suite unchanged.
- [ ] 🔄 **Task 1.6**: Defence Before Fix for the other direction of Task 1.1's class: a package
  that stays imports a package that leaves, which compiles today and breaks the day the group is
  its own repository (Go refuses to import another module's `internal/`). `project_repo_boundary`
  now takes every moving group's published API, not teamchat's alone (`ccyAPI`, empty; a
  non-published import across a group is flagged), proven red on a fixture (a stays package
  importing a ccy package) before the rule changed. The sweep found 17 edges: `matrixclients`
  (chat-client-info, chatclientinfo, matrixclientguards, and the v1 `pingbus/statusline`),
  `hostgit` (checkout-gate, release-plan, promptfetch, promptgit, vmtest, watchlist; Task 4.1
  names it; cut: `hostgit` is regrouped to stays, as Task 4.1 says, and its one ccy importer,
  `ccc`, is the ratchet row that goes with the ccy trees),
  `desktopenv` (open), `ccyenv` (setuprclone, vaultlist; cut: they use the new stays package
  `internal/incontainer`, and the frozen `internal/ccyenv` tree is deleted), and tests that read ccy internals
  (`checkoutguards`: lightning, playlock; `helpcheck`: lightning). They are the
  ratchet rows of `repoBoundaryEdges`, each naming its task; Task 1.2 cuts them one commit per
  edge (move the package to the group it belongs to, or publish it in `ccyAPI` with its reason),
  and the rows only shrink.
  - Held, redoable: the kit bump to v0.6.2 must come before the `matrixclients` cut: requiring
    the ccy module (whose `go.mod` names kit v0.6.2) forces this module's kit from v0.5.0 to
    v0.6.2 by minimum version selection. It is staged
    and uncommitted, because `go.mod`, `go.sum` and `vendor/modules.txt` are image inputs and
    the pre-commit gate wants a container version bump the owner has not decided (Q142). To redo
    it on a fresh branch from the line's tip: `cd src-go && go get github.com/LongTermSupport/lts-agentic-go-kit@v0.6.2`, then `go mod tidy`, then `go mod vendor`; v0.6.2's `gitx` makes `internal/ccc`'s `TestANewFolderIsARepositoryWithItsOwnIdentity`
    expect one more git call, `{"ls-files", "--others", "--exclude-standard", "-z"}` after the
    `ls-files --stage -z` entry of its expected list in `folder_test.go`.
  - Acceptance: the rule's fixture red then green, the sweep's 17 edges as rows (15 once the
    `ccyenv` pair is cut; the ratchet also holds the two v1 `lightning` rows), independent
    review, and no stays package importing an unpublished ccy package outside the ratchet.

### Phase 2: extract kit (the leaf)

Task detail, status notes and the repository-boundary decision are in
[PHASE-2-extract-kit.md](PHASE-2-extract-kit.md).

- [x] ✅ **Task 2.1**: The freeze gate (`scripts/qa-extracted-trees.bash`), rows for the 21 kit trees.
- [x] ✅ **Task 2.2**: The kit repository's initial commit, a clean import with no history (Q2).
- [x] ✅ **Task 2.3**: The kit's module path, CI, hooks-daemon setup and `v0.1.0`.
- [x] ✅ **Task 2.4**: The kit and teamchat `HANDOVER.md` verified by command (journal entry 2026-12-09/113640Z-finding-e9835f). The ccy repository's is verified too: 2265 rows exact against `lts-agentic-ccy` at `1fe7834` (journal entry 2026-12-09/182610Z-finding-07f19a on branch `ci/270-task41-handover-check`, not yet merged here).
- [x] ✅ **Task 2.5**: fedora-desktop requires the pinned kit tag and imports are rewritten.
- [x] ✅ **Task 2.6**: The plain deletion commit of the moved trees. Its old "F44-arm gate" is retired: there is no `F44-arm` line any more (CLAUDE/QA.md), the aarch64 lane is `arm64-install.yml` on every push to F44, and its runs after the deletion passed (`5a2a8e6539d7`, `b0b902060c2a`).

### Phase 3: extract teamchat

- [x] ✅ **Task 3.1**: The Phase 2 steps for teamchat (done: the in-tree copy is deleted from F44, `9cdb5b413`, #604). The paths are `src-go/internal/teamchat/`,
  the two commands, the plugin and skill, the v2 bus docs, and the teamchat project rules and
  tagged stages. The repository requires kit.
  - The status, the v1 decision, gitleaks, and what was deleted, imported and switched over:
    [TASK-DETAIL.md](TASK-DETAIL.md#task-31-the-phase-2-steps-for-teamchat).
- [x] ✅ **Task 3.2**: Release `v0.1.0`: static binaries for amd64 and arm64, `sha256sums.txt`,
  signed ([CI.md](CI.md)). The release workflow is on the teamchat repository's `main`
  (`d40455a`, CI green); it signs with an SSH release key, the route of fedora-desktop's
  `release.yml`.
  - The key exists: the infra repository's Plan 00219 Tasks 2.2-2.5 (done) made teamchat its own key as the
    `release` environment secret `RELEASE_SIGNING_KEY` (tag policy `v*`), and the signers file
    was checked against the vaulted public half (infra repository `f4da5b85c`). Checked here on
    2026-12-09: `ssh-keygen -Y verify` (namespace `file`, principal `release`, the repository's
    `release-signers`) accepts `sha256sums.txt.sig` of teamchat `v0.1.12`.
- [x] ✅ **Task 3.3**: fedora-desktop consumes it (Q5, settled by agents): `play-teamchat.yml`
  and the member kit install the signed release binaries, with the version and sha256 pinned in
  a reviewed fedora-desktop commit. `teamchat/installplay`'s tests stay here and test the play
  against the pinned release.
  - The acceptance, the pin (now `v0.1.4`) and the ccy image's member kit:
    [TASK-DETAIL.md](TASK-DETAIL.md#task-33-fedora-desktop-consumes-the-teamchat-release).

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
  - Done: the ccy `HANDOVER.md` is verified (Task 2.4); the re-import is released as ccy v0.1.19 and then v0.1.20 (commit `8442a25`; the re-import `96ab8a7` is of this repository's
    `3ef0a1afa`; it dropped `internal/hostgit`, which the ccy repository's `internal/ccygit`
    replaces). The 69 Go units that are in that release and exist here (cmd, internal and the `qa/` gates) are
    frozen in `src-go/extracted-trees.tsv`, `git diff 3ef0a1afa..` over them empty. Still open:
    `internal/hostgit` (here only; it stays while anything here imports it: the desktop tools use it
    (it is stays', Task 1.6), and of the five ccy-group importers this passage named only `ccc`
    is left (a ratchet row): it goes to ccy's repository and uses ccy's `internal/ccygit` there,
    which has the surface it needs: `ccygit.New(r execx.Runner) *gitx.Git` at v0.1.66, the same
    signature as `hostgit.New`, and `ccc` calls only `Dirty`, `CommitAll`, `InitRepo` and
    `SetLocalConfig` on the result), and the file trees
    (`files/var/local/claude-yolo/`, `files/var/local/claude-code/`, `files/opt/claude-yolo/`,
    `docs/ccy*.md`), which hooks, tests and plays here still read, so they are frozen when those
    read the pinned release instead.
- [x] ✅ **Task 4.2**: Release payload (Q6, settled: a release tarball pinned by version and
  sha256): the binaries for both architectures plus a
  `ccy-<version>.tar.gz` of the image sources, bash launcher and plugins, signed and
  checksummed. `CCY_VERSION` becomes the release tag.
  - The release workflow is on ccy's `main`; it runs on a tag push only
    ([report](subagent-reports/261207-phase4b-ccy.md)). The key exists: ccy has its own
    dedicated repository secret `RELEASE_SIGNING_KEY` (the infra repository's Plan 00219 Tasks 2.2-2.5,
    signers checked against the vaulted public half, infra repository `f4da5b85c`), so
    `ccy-release-key.bash` is no longer needed. Checked here on 2026-12-09 for `v0.1.16`:
    `ssh-keygen -Y verify` accepts `sha256sums.txt.sig`, and `ccy-0.1.16.tar.gz` matches its
    sha256 line and holds a `VERSION` file reading `0.1.16`.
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
  - The commit that deletes `files/var/local/claude-yolo` also retires
    `scripts/test-ccy-{container-name,host-hostname,gpu-device,allowed-hostnames}.bash` and
    their wiring (`scripts/qa-gates.tsv`, `go-binary-suites.tsv`, the `CLAUDE/QA.md` rows, the
    `src-go/qa/all` goldens). They test that undeployed copy, and ccy's own CI covers the code.
  - The v1 deploy route's play, `play-agent-bus.yml`, was removed with this deletion work; the
    installer, its units and test stay until Plan 00282 Task 4.2 (see Plan 00282 Task 4.3).
  - `v0.1.0` could not be pinned (lts-agentic-ccy issue 156); v0.1.2 closed issue 157 (the
    tarball gaps), but v0.1.2 and v0.1.3 ship the teamchat kit group-writable. `v0.1.20` (no
    group- or other-writable kit file; its build fails on one; its libs call Plan 00286's
    `_ccy-` names; no Go cache mounted since v0.1.12; a team seat with no supervisor refuses to
    start; the image carries gcc and libc6-dev so `go test -race` runs; git in the container verifies the session's own signed commits;
    `restore --check` refuses a `--supervise` record whose checkout ships no supervisor;
    the Dockerfile's builder stage archives `internal/launchpolicy` and `internal/rootfs`, so the
    image builds again (lts-agentic-ccy issue 161, which broke every tag from v0.1.5 to v0.1.16);
    a wrapper set in `CCY_CLAUDE_WRAPPER` with no supervisor is refused by that name;
    the re-import of this repository's `3ef0a1afa`, with Lightning team defaults, the
    stale-image rule for images a 3.x checkout built, and `ccy-sessions wind-down`; the
    release's container version is 2.84.721) is pinned in
    `files/usr/local/share/ccy/ccy-release.pin`: the version, the tagged commit and a sha256 per
    installed asset (10 commands for both architectures, and the tarball). The pins were taken
    after `sha256sum --check` and the `release-signers` signature of `sha256sums.txt` passed and
    the tag verified as a GitHub-verified signed tag on `8442a25`. Because the release mounts no Go cache, this repository's tracked
    `.claude/ccy/ccy.env` exports `GOCACHE`, `GOMODCACHE`, `GOLANGCI_LINT_CACHE` and
    `GOQA_TOOLS_DIR` under `/workspace/untracked/go-cache/` (the recipe in the release's
    `docs/ccy.md`), so the container's `--rm` exit does not delete a cache one file at a time.
  - `tasks/ccy-release-command.yml` downloads and installs one command against its pin (the
    front, `cc-project-dir`, `cc-claude`, `cc-token`, `ccy-sessions`, `ccy-teams`,
    `ccy-token-usable`, `ccy-network-policy`, and `podfreeze` and `lxcfreeze` through
    `tasks/deploy-freeze.yml`). `tasks/ccy-release-tree.yml` unpacks the tarball and refuses one
    whose `VERSION`, `source-commit` or Dockerfile `ARG GO_VERSION` is not the pin's
    (`ccy_version`, `ccy_source_commit`, `ccy_image_go`); the launcher, libs, cc files and the
    image's build context come from it, and the image builds from the release's commit.
    `tasks/ccy-version.yml` is gone. Still built here: `chat-client-info` (not in the release).
    `container-images` (`play-podman.yml` installs it too) and `ccc` come from the release
    (`play-claude-code-consumer.yml`, issue #736, unit P1 below). `ssh_agent_filter.py` comes
    from the release's `lib/` (its `__pycache__` is not installed). The play lays the bash
    launcher (`claude-yolo.bash`) down before the image build, so a failed build cannot leave the
    old launcher under the new front, removes any deployed `lib/` file the pinned release does not
    carry, and asserts that the release launcher's required container version is the label of the
    deployed Dockerfile (ccc's build reads the same launcher).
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
    The acceptance is [acceptance-43.bash](acceptance-43.bash), queued in `meta-deploy.list` to
    run once per architecture; restore across a reboot is a separate owner step. The reboot proof
    waits for a day the owner is at the machine. Its commands, what to decide first and the
    rollback are in the estate's private runbook.
  - The pin is the only ccy version fedora-desktop holds. Moving the pin is the one bump.
    `scripts/qa-ccy-version-bump.bash` and `qa-ccy-version-base.bash` go with that deletion,
    because the trees they judge leave this repository then.
  - What reads the trees, and where each reader goes: [TASK-DETAIL.md](TASK-DETAIL.md#task-43-what-stays-in-fedora-desktop).
    The 46 not-imported tests against ccy v0.1.30: 12 carried there (9 deleted by A1, 3 with
    Unit T), 17 more deleted with Unit T as ccy-covered, and 17 left: 13 kept until ccy carries
    them, 4 this repository's own ([A1 report](subagent-reports/261214-a1-tests.md)).
  - Retired with the trees: the gates and rules that only guard the in-tree ccy (`ccyversionbase`,
    the play rule `src-go/qa/ansible/ccytree.go`, `commandclass` on the Dockerfile, `seattext` on
    the trees), the commit hook `pre-commit`'s ccy checks and the libraries `ccy-image-source-paths.bash`,
    `ccy-image-staged.bash`, `ccy-image-copied-changed.bash` and `ccy-staged.bash` under
    `scripts/git-hooks/lib/`, and the routing rows for the trees. `deployeddrift`'s kit check
    reads the v1 agent-bus kit and retires with Plan 00282, not with the trees.
  - What stays in fedora-desktop: [TASK-DETAIL.md](TASK-DETAIL.md#task-43-what-stays-in-fedora-desktop).
- [ ] 🔄 **Task 4.4**: Delete every frozen copy (owner, 2026-12-14: "this is a bodge on a bodge -
  lets remove these frozen copies, not enshrine them with work arounds"). No gate exemption for a
  frozen tree; each goes in a deletion unit after which both Go modules still build. The units,
  what blocks each and the order: [261214-frozen-closure.md](subagent-reports/261214-frozen-closure.md).
  A deleted tree keeps its row in `src-go/extracted-trees.tsv`, as the kit's did, so it cannot
  come back. The owner then ended the paradigm itself: moved code is deleted, never frozen, and
  tools are tracked by version (a range instead of one pin is open: issue 666); `CLAUDE.md` and
  `src-go/CLAUDE.md` carry the rule. Fourteen trees are deleted (`ccproject`, `ccycheckout`,
  `freeze`, `podfreeze`, `lxcfreeze`, `netpolicy`, `sessprobe`, `agentbus`, `declare`, `marker`
  and their commands). `cmd/ccy-start-claude` and `internal/ccystart` stay until the ccy
  Dockerfile that builds them goes; the trees behind the pinned play commands go as each play
  switches to fetch its command from the signed release.
  - [x] ✅ Units A, B and C (`files/opt/claude-yolo/optional/teamchat`, `internal/ccyguards`,
    `cc-claude` with `ccclaude`, `cc-token` with `cctoken`): nothing deploys or imports them.
  - [x] ✅ Before `internal/lightning` goes: the Lightning team defaults moved out of it to
    `vars/lightning-team-defaults.json`, with every reader, and the teamchat play reads Lightning's
    app id from the Matrix client list's neutral copy `vars/matrix-clients.json`, neither v1's
    `helpers/pingbus` copy nor the frozen `internal/matrixclients` one; `matrixclientguards`
    (`matrix-client-copy-differs`) holds all three the same bytes until Task 4.6 leaves one (issue #677). `qa/extractedtrees`' `TestNoRunTimeReaderReadsDataUnderAFrozenTree` holds
    that no play, helper, script or command reads a data file under a frozen tree.
  - [ ] 🔄 Unit T (`internal/teams` and what imports it), which fix635's systemd unit rule waits
    on. 17 suites test it with no port in lts-agentic-ccy; ccy's owning seat marks each one
    covered by a ccy test (drop it) or port it (ported in lts-agentic-ccy after v0.1.31). A suite
    is dropped only when ccy already tests the same behaviour. The trees and their 20 suites are
    deleted, with every test case, plan check and doc statement that read them:
    [261214-unit-t.md](subagent-reports/261214-unit-t.md).
    - One known loss: the self-update test no longer cross-checks `VERIFY_WAIT_SECONDS` against
      ccy-sessions' wait times (the set-going wait and the start window), which now live in ccy.
    - The `ccy-sessions` contract group in `scripts/test-shutdown-with-update.bash` replays every
      argument list the stand-in recorded against the pinned release's `ccy-sessions`, under two
      pieces of setup: `CCY_LIB` names a directory holding an empty `tmux-session.bash`, the file
      by which `ccy-sessions` knows ccy is installed (`notify` reads nothing else of it), so the
      real binary runs in a container that has no ccy install; and
      tmux gets a private socket directory (`TMUX_TMPDIR` under `mktemp -d`, as a scratch path
      passes the 108-byte socket limit), so no real session is seen or touched. Both shape the
      environment the binary runs in; neither stands in for its parsing of the arguments, which
      is the real binary's own and is what the group judges (red: a `going-dwn` kind, 15 failed).
    - STAYS, moved: the 8 sessions-reboot case groups to `scripts/test-shutdown-with-update.bash`
      (a stand-in for `ccy-sessions`); the restore play's wiring and drop-in to
      `scripts/test-ccy-restore-unlock-wiring.bash`; the sudoers-template case to
      `scripts/test-agent-bus-install.bash`.
    - The CCY version gate's Go-front half (`ccy-staged.bash`'s claude-yolo and ccylaunch cases,
      `go-staged.bash`) is retired with the trees it judged; the launcher, lib, helper and image
      halves are unchanged.
    - Checks: the report's Checks section has the `qa-changed` results, each environment-only
      failure named with its reason; the full gate is judged by CI on the landing merge.
    - Open (owner): the frozen trees `matrixclients` and `playlock` stay (`pingbus/statusline` is
      deleted: Plan 00282 Task 4.1; `checkoutpin` with unit L-free). Both are released public
      packages of ccy v0.1.30, but every importer a move must edit (`lightning`,
      `containerimages`) is itself frozen. Statusline's test files that read `internal/teams`
      are deleted whole.
    - Plans 00194, 00161 (slice M2) and 00203: their host legs that read ccy-teams' session
      label and membership directories are retired with v1 (Plan 00282 Task 4.6 names the
      coverage); the pinned release exposes neither value.
  - [x] ✅ Unit H2, `files/var/local/claude-code/cc-teams-settings.json`: the play installs the
    release's copy, and this tree holds none (checked on F44: `files/var/local/claude-code/` holds
    only `cc` and `cc-teams.bash`). `src-go/internal/matrixclientguards`' deny-rule guard reads the
    file from the pinned release's unpacked tree (`CCY_RELEASE_TREE`) and `CLAUDE/QA.md` says so;
    `play-claude-yolo.yml` installs it from the release tree. The pin is past v0.1.35, the release
    meant to drop `podman build` from every host seat's deny list (owner, Q122: "all host
    seats"; the release's own file is not read here) for the Lightning test image
    (lightning-lts#48). Considered and dropped: a
    per-seat override directory read by cc-run, made unnecessary by that answer.
  - [x] ✅ Unit P1, `cmd/ccc` and `internal/ccc` (issue #736): `play-claude-code-consumer.yml`
    installs the release's `ccc` (`ccc-linux-<arch>` in the pin, from ccy v0.1.69) and asserts
    the release launcher requires the container the image is built as; both trees are deleted.
    `acceptance-43.bash` checks `~/.local/bin/ccc` against the pin.
  - [ ] 🔄 `acceptance-43.bash` failed on every server for want of `ccc`, whose play ends there
    (issue #785). Root problem: which commands a host may lack was a list kept by hand. It is
    now read from the installing play's `scope` and place. Which play installs which command is
    still a small map in the script. What stops it coming back: the test fails unless the play
    the map names has an install import for each command of the real pin.
  - [x] ✅ Unit L-free, the twelve packages nothing imported any more: `allowedhosts`, `boottime`,
    `checkoutpin`, `compactfloor`, `compactwindow`, `hostcheckout`, `keyrelay`, `registry`,
    `restore`, `screen`, `tmuxccy` and `tokens`, with the rows that excused or routed them.
    `scripts/test-ccy-relabel-preflight.bash` goes too: ccy's repository tests that code. The
    project rules that judged only these packages stay, since dropping a rule is the owner's.
    The hook that refuses an edit of a deployed file names the pin for every file ccy's release
    installs. Unit D still owes the `qa-seat-text` scope change (issue #780 holds the diff), a narrowing.
  - [ ] ⏳ After T: units D, E, F, G and V1; L and H (`container-images`, P2, comes from the
    release); P3, P4 and H3 with v1's removal (Plan 00282); M once `src-go/go.mod` requires the
    ccy module.
  - [ ] ⬜ Unit O, the dead `files/opt/claude-yolo/` copy outside `optional/agent-bus/`: its
    docs, `skills/browsing` and `optional/child-claude`. `tasks/claude-yolo-image.yml` copies
    each of them from the release tree (`ccy_release_tree`, `remote_src`), and
    [ContainerRules.md](../../ContainerRules.md) says an edit there reaches no host. Delete
    them, update the one reader (Plan 00092's `selftest-probes.bash`), and record the deploy and
    image checks in the commit, with review by another seat. In the same unit, remove the
    `files/opt/claude-yolo/` entry that issue #719's probe-exit gate puts in its
    `ownedElsewhere` list, since the instance there is referred to lts-agentic-ccy#250.
    `optional/agent-bus/` stays until Plan 00282.
  - [ ] ⏳ Unit Q, this repository's QA plumbing (`qa/internal/{proc,emit,rootargs,rootpath,cmdmain,cmdmaintest}`
    and `qa/discovery`): its single home is `lts-agentic-go-kit`. It is this repository's own
    code, open to change (Task 4.5), until go-kit publishes the packages; then `qa/go.mod`
    requires them, the imports switch and the copies are deleted. `qa/lxcattach` and `qa/nokill` are deleted: each gate runs ccy's pinned release
    command, `qa-lxc-attach-streams` with `--trees` (v0.1.44) and `qa-nokill-containerwatch`
    (v0.1.75). `bashlimits` is exported from go-qa-ci.
    - Order: issue #718 first, then one branch after ccy's own move, which is the worked example:
      the kit's version, `proc`, `cmdmain` with `cmdmaintest`, `discovery`, and the copies go.
      The steps, the tests that do not move and the callers to test:
      [UNIT-Q-KIT-MOVE.md](UNIT-Q-KIT-MOVE.md).
    - `proc`: the kit's `Leftover` also counts a child still in the command's group that holds no
      pipe, so a gate whose tool leaves one behind now fails. Issue #718 judges those readers.
    - Three project rules name the path `qa/internal/proc` (`runnerverdict.go`, `groupkillseam.go`
      and `execOwners` in `table.go`). Each follows the type to the kit with a red fixture for the
      new path, or it goes blind without a word.
    - A named step for the fourth, `project_runner_verdict_dropped` (issue #718): in the same commit
      that points the rule's package constant at the kit's process package, and before any caller
      import is rewritten, three red fixtures first (the answer of `CutShort` thrown away; read off a
      different run's result; its error ignored where success acts), then the rule's notion of
      "judged" follows the kit's `CutShort`. Acceptance: the rule is not silent over the moved tree,
      and that commit is reviewed on its own.
    - `discovery` changes its callers: `--scripts` is gone, `Env.TreesFile` is required, and
      `tracked-playbooks`, `tracked-helper-tests` and `tracked-plan-tests` become `Env.Extra`. It
      waits for the kit release that refuses a root inside another checkout (issue #752). The tests
      that run over this checkout stay here.
- [x] ✅ **Task 4.5**: The seven wrong rows, `qa/internal/{emit,rootargs,rootpath,cmdmain,cmdmaintest,proc}`
  and `qa/discovery` (the owner agreed to take them off the list).
  - Root problem: they were listed as moved to ccy while this repository still ran them, and no
    release holds this repository's code in a form it can import
    ([FROZEN-TREES-AUDIT.md](FROZEN-TREES-AUDIT.md)). The freeze then held fixes back.
  - Done: the five trees still here lose their rows. `emit` and `rootargs` have since moved to
    `lts-agentic-go-kit` and are deleted here, so their rows stay and name the kit.
  - What stops it coming back: `TestNoTreeStillHereIsNewlyFrozen` (`src-go/qa/extractedtrees`)
    fails on a row for a tree this checkout still holds, but for those whose handover is
    under way, and on a name in that list once its tree or row is gone. That no name is added to
    the list is a review rule, not a check: test and list are one file, so a change that adds a
    name can change the check too. A reviewer refuses it without the owner's yes.
  - Unit Q can start: the kit's v0.9.0 holds `qakit/proc`, `cmdmain`,
    `cmdmaintest` and `discovery`. `discovery` is not a drop-in; Unit Q says what changes.
- [ ] ⬜ **Task 4.6**: Move `matrixclients`' live readers onto ccy. ccy v0.1.62's public
  `matrixclients` package holds this repository's code plus `AppIDs`
  ([FROZEN-TREES-AUDIT.md](FROZEN-TREES-AUDIT.md)), so the row is right. `src-go/go.mod`
  requires the ccy module at the pinned version, `internal/chatclientinfo` and
  `cmd/chat-client-info` import ccy's package, `internal/matrixclientguards`' test does the same
  (it reads the frozen `clients.json` at run time through `matrixclients.Load()`, whose
  `//go:embed clients.json` the #677 path detector cannot see: a read, recorded here),
  and the copy under `src-go/internal/matrixclients` and its row are deleted in that commit. The
  frozen importer left (`lightning`) goes with its own tree, so the deletion
  waits on it or takes it along (the 4.4 open item). Size: one go.mod require, three
  importers, one tree deleted. It is the same step as Unit M's "once `src-go/go.mod` requires the
  ccy module".
  - End state, one copy of the client list: today there are three, held to the same bytes by
    `matrix-client-copy-differs` (`vars/matrix-clients.json`, which the v2 Element play reads;
    v1's `helpers/pingbus/matrix_clients.json`; the frozen `src-go/internal/matrixclients/clients.json`;
    issue #677). The task is done only when one remains, either `vars/matrix-clients.json` or the
    list in ccy's released `matrixclients` package, and the other two are deleted with their
    readers moved onto it (the pingbus copy goes with v1, Plan 00282, if not before). The rule
    and its test go with the last extra copy.

### Phase 5: ccy in an LXC seat (#441), double containment

The shape waits on the host proof in
[DESIGN-double-containment.md](DESIGN-double-containment.md) (`lxc-podman-proof.bash`, queued
in `meta-deploy.list`). Option A needs no ccy change; option B (plain cc mode, named so it
plainly relies on the LXC) is the fallback. The name "contained" is dropped everywhere.

- [ ] 🔄 **Task 5.1**: Run the host proof (queued for the host seat) and record the result in
  the design doc's host-proof section. The proof takes the host's own architecture (amd64 or
  arm64), so it can run on the laptop seat as the design names; it is booked there.
- [ ] ⬜ **Task 5.2**: If the proof passes, the LXC seat configuration for rootless podman
  (nesting, subuid range, fuse or native overlay, cgroup delegation) in this repository's LXC
  play. If it fails, option B in the ccy repository.
- [ ] ⬜ **Task 5.3**: The nested network policy check (and the optional host veth table, Q7),
  from one allow-list.
- [ ] ⬜ **Task 5.4**: The in-seat user restore unit and its order after `lxc@<name>.service`
  (Plan 00266 C.2). Resume is by conversation id (#431).

### Phase 6: migrate the LXC seats

- [ ] ⬜ **Task 6.1**: A throwaway seat, then the five declared seats, then the running one,
  each with its rollback (section 3). Each step is queued in `meta-deploy.list`. If the
  machine that holds the seats is not the one the proof of Task 5.1 passed on, the proof runs
  there first.

### Phase 7: v1 removal (handed off to Plan 00282)

- [ ] ⬜ **Task 7.1**: Handed off, not a gate. v1 stays deactivated and dormant (owner, 7 Dec:
  "for now we skip removal and just deactivate", which replaced Q44's "fully removed"); this
  plan does not wait for its removal. Removal is Plan 00282's, later, in the repositories that
  carry the dormant units; the `stays-v1` rows leave fedora-desktop with the trees in Task
  4.3's deletion commit, and the boundary rule drops the group then. Ticked when the ccy import
  carries exactly the dormant units (Task 1.5's acceptance). Amendment reviewed independently
  (2026-12-09) and kept 00270's intent; see the JOURNAL entry.

### Phase 8: close

- [ ] ⬜ **Task 8.1**: The `qa-reviewer` agent over the whole of fedora-desktop's diff, and
  over each new repository's first release.
- [ ] ⬜ **Task 8.2**: Lower the open-branch cap from 20 back to 10. The owner raised
  `branches.wip.cap` in `.claude/hooks-daemon.yaml` to 20 for the extraction; its comment says
  the cap returns to 10 when this plan is done, matching `scripts/branch-policy.toml`. First run
  `hooks-daemon branch-preflight` and bring the open branches to 10 or fewer (finish, park or
  remove), so the change does not block every seat at once. Then set the cap, drop the comment
  and restart the daemon. This is the plan's last task, after Task 8.1.
- [ ] ⬜ **Task 8.3**: Retire the freeze. Once the last frozen tree is deleted, remove the freeze
  gate: `qa-extracted-trees` and its Go source (`src-go/qa/extractedtrees`, the
  `qa-extracted-trees` command), its `qa-changed` routing, and `src-go/extracted-trees.tsv`
  with it, together with every passage of the docs that describes a frozen tree. The strategy
  stays in `CLAUDE.md`: moved code is deleted, tools are tracked by version.

## Dependencies

- Builds on GitHub issue #441 (its design is DESIGN-double-containment.md) and #431.
- Overlaps Plan 00262: this plan owns the split (00262's Phases 2 to 4), with no history (Q2)
  (Q2). 00262 keeps its Phase 1, interim CI wins not covered here.
- Meets Plan 00266 C.2 (`lxc@<name>.service`) in Task 5.4.
- Task 1.5 depends on Plan 00282 Task 0.4 (v1 deactivated, its code on F44). Phase 7 does not
  gate this plan: v1's removal is Plan 00282's, later.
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
  00282\. **Narrowed again** (owner, 7 Dec): "for now we skip removal and just deactivate", so v1
  is dormant and travels with ccy until Plan 00282 removes it (Tasks 1.5, 7.1).
- **Recommended answers taken (7 Dec, the owner's standing rule):** Q8 teamchat apart from
  ccy; Q9 ccy first with no behaviour change, then LXC seat support.

## Success Criteria

- [ ] Each new repository is green on its CI (both architectures) and has a signed release.
- [ ] Each new repository has the full hooks-daemon and planning setup, a first plan with
  `HANDOVER.md`, and no v1 bus code.
- [ ] fedora-desktop holds each moved tree's plain deletion commit, with no history rewritten.
- [ ] fedora-desktop builds every command from pinned versions, and `qa-all.bash` and the
  aarch64 install lane are green on F44.
- [ ] Nothing in INVENTORY.md's "stays" group or any play lost a capability.
- [ ] An LXC seat runs ccy under double containment (or, if the proof fails, plain cc mode
  named for its reliance on the LXC), shown on a throwaway LXC first.
- [ ] Every existing LXC seat is migrated with its conversation kept.

## Risks & Mitigations

The risk table, with impact, probability and mitigation, is in [RISKS.md](RISKS.md). The two
high-impact ones: an install-specific name leaking into a new public repository, and an LXC
seat mode turning yolo on for a plain host.

## Delivery & Milestones

<!-- Curated milestones + delivery commit hashes only (git is the SSoT for
     "when" — do not add dates). The blow-by-blow activity log lives in
     JOURNAL/00270-Journal-YY-MM-DD.md — see CLAUDE/PlanJournalling.md. -->

- Design drafted (this commit)
