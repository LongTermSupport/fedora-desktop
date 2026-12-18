# Plan 00270: task detail

The detail of these tasks moved here from [PLAN.md](PLAN.md) to keep it under the plan size limit.
It was reworded and broken into lists on the way, with no fact added or dropped; the text as it
was is in git history (PLAN.md before commit `da344a42b`).
Each task's status, and the work still open, stays in PLAN.md.

## Task 1.2: cut each edge of the ratchet

Edges are cut one commit at a time, each with its tests and each removing its rows.

**What was decided:**

- The clock moves to kit. `systemd` and `sudo` are split.
- `matrixclients`, `compactfloor` and `hostcheckout` take their values from config.
- Tests that read the checkout move to `testdata/`.
- There is no provisioner hook. `main.RootDir`'s v1 use (the v1 seat install through `declare.py`
  and `play-agent-bus.yml`, read in `teams/host` and `teams/board`) goes with v1 (Task 1.5).
- `RootDir` was a build flag (`-X main.RootDir`, set by `play-claude-yolo.yml` for
  `cc-project-dir` and `ccy-teams`). Its v2 users take the checkout path from a ccy config value
  the play sets instead (INVENTORY.md's cross-boundary table). Those users are `cc-project-dir`
  (`internal/ccproject`), `ccy-teams` itself, `teams/config` (the root of its derived paths), and
  `teams/ops`'s check that a play lies under the checkout.
- The v1 rows of the ratchet (35 from `teams` and its subpackages, 2 from `lightning`) are not cut
  here. They stay while v1 is dormant (D5) and go out with the trees in Task 4.3's deletion
  commit, so this task doesn't wait for Plan 00282's removal.

**Cut so far:**

- **The clock** is `internal/clock` (kit), so `stdinread`, `leakcheck` and `ui` no longer import
  teamchat (three rows gone).
- **The re-exec test helper** is `internal/reexec` (kit), so `procend`'s test no longer imports
  teamchat (one row gone).
- **Transcript reading** is `internal/teamchat/transcript`, which imports only `execx`, so
  `teamchat/member/guest` no longer imports ccy for it (one row gone).
- **The seat choice** is `internal/teamchat/seatchoice` (the rows, the order and the kinds).
  `WaysOn`, the one part that names tmux's attach line, is ccy's `internal/teams/seatways`, so the
  guest no longer imports ccy for it (one row gone).
- **The reader of `member add`'s state refusal** is `internal/teamchat/staterefusal`, which
  imports only `proto`. ccy's `seatadd` reads through it and `teamchat/admin`'s contract test pins
  it, so that test no longer imports ccy (one row gone).
- **`hostvars`** is a generic `host_vars` editor. Of this module's packages it imports only `fsx`
  (plus the YAML library), so its group is kit rather than stays. ccy's `teams/declwrite` and the
  desktop's `setuprclone` and `vaultlist` all use it from there. That removed the last non-v1
  import row.
- **`sudo`** is the generic wrapper alone. The two root paths of the v1 bus (`AgentBus`,
  `InstallTool`) are `internal/agentbus`'s `wrapperPath` and `installerPath`, the one package
  that names them. `sudo`'s tests use paths of their own.
- **`systemd`** is the generic view alone: `systemctl` and `busctl`, plus `ListServices` for any
  glob. The agent-bus homeserver units and the Element and Lightning scope launch are ccy's
  `internal/teams/teamsystemd`, built over it.
- **`matrixclients`** already embeds its list (`clients.json`), so ccy owns the data. The tests
  that check this repository's plays, settings and launcher against it are
  `internal/matrixclientguards` (this repository's, test only). `matrixclients` itself reads no
  checkout path.
- **`compactfloor`** owns the default (`DefaultTokens`). The play writes
  `ccy_restore_compact_floor_tokens` into the set-going unit only when host_vars gives it; a unit
  with none means the default.
- **`hostcheckout`** needs no change. Its LXC path is root's `/etc/lxc/lxc.conf`, read through an
  injected reader, else LXC's own default. That is ccy's knowledge of LXC, not a path in this
  repository, so no config value is added.
- **`RootDir`** is gone as a build flag. `play-claude-yolo.yml` writes the checkout's path to
  `/var/local/claude-yolo/checkout` (root-owned, world-readable, in ccy's own install tree), and
  `internal/ccycheckout` reads it for `ccy-teams` and `cc-project-dir`. That file is the only
  install-time link to the checkout, so the ccy repo can drop it later. The parity suites build
  with the `ccyteamstest` tag, which reads a stand-in file named by `CCY_TEST_CHECKOUT_FILE`.

## Task 3.1: the Phase 2 steps for teamchat

**Status:** `extract.bash teamchat` follows Phase 2's shape (UNITS pairs, the import map).

- It extracts every Go package of the four `groupTeamchat` units, the plugin tree, and each
  `docs/teamchat-TOPIC.md` (none until Plan 00282 Task 4.4).
- It lays them out as the teamchat repository's LAYOUT.md says: `teamchatAPI` at the module root,
  the rest under `internal/`. `installplay` stays here.
- It writes the import map, with the kit units, and the freeze-gate rows that land with the
  import.

**v1, decided:** the dormant v1 code moves as it is, the way ccy carries its `stays-v1` group (D5).
`migrate/v1`, `v1names` (with its Tuwunel fixtures) and the v1 fakehs test go to the teamchat
repository and are removed there later. The owner, verbatim: "for now we skip removal and just
"deactivate"". So the script has no v1 refusal, and no v1 code is deleted in this phase.

**gitleaks:** the teamchat repository's required secret scan (go-qa-ci's `secret-scan.sh`) refuses
any `.gitleaks.toml` or `.gitleaksignore`. So:

- the 13 fake test values are written here so that gitleaks' default rules don't fire on them (low
  entropy, or joined from parts);
- fedora-desktop's 5 teamchat allowlists are gone;
- the script scans with no configuration, and refuses a configuration file in the tree.

**Deleted here**, on `ci/604-teamchat-v0110` (CCY 3.124.716, container 2.84.713):

- The five tests that read the module's exports.
- `src-go/internal/teamchat`.
- The `teamchat`, `teamchat-admin` and `teamchat-loadgen` commands, and their freeze-gate rows.
- The teamchat project rules, tagged stages and `teamchatAPI` rows, which went with the tree.

`installplay` stays, as `src-go/internal/installplay`.

**Imported** from `9dd09a206` (on F44) into lts-agentic-teamchat. It is on that repository's main
at `927b22e`: fast-forwarded, signed, CI green on amd64 and arm64, teamchat PR 82 included. The
import carried:

- the import commit;
- the import rewrite, with kit `v0.1.0` at this repository's dependency versions;
- the tests that read this layout, moved to that one;
- HANDOVER.md;
- this repository's golangci configuration;
- the 26 project rules, re-scoped to the new layout behind a detector. They had judged nothing
  before: teamchat issue [79](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/79).

The 45 freeze rows went in with the import. The trees have since been deleted, and
`src-go/extracted-trees.tsv` keeps one teamchat row (`files/opt/claude-yolo/optional/teamchat`).
Detail: [subagent-reports/261207-phase3c-teamchat.md](subagent-reports/261207-phase3c-teamchat.md).

**Switched over** (Task 2.5's step for teamchat):

- lts-agentic-teamchat `v0.1.4` is required, vendored and allowlisted.
- Every package outside the frozen trees imports the 24 API packages from it (go-import-rewrite,
  each frozen tree skipped).
- The project rules match an API owner at its home in the module (`teamchatHome` in
  `qa/rules/table.go`, beside `kitHomes`).
- The ccy image's member kit is the pinned release (Task 3.3).

## Task 3.3: fedora-desktop consumes the teamchat release

**Acceptance:**

- The play's tests pass.
- `teamchat-cross-build` passes for both architectures.
- A `meta-deploy.list` entry is queued (not this weekend).
- After the deploy, the running team's seats answer `teamchat` verbs at the new version.

**The pin, first at v0.1.1.** `files/usr/local/share/teamchat/teamchat-release.pin` pins the
version, the source digest and the sha256 of each of the four binaries.

- The play installs it on the target. It downloads each binary against its pinned sha256 and
  checks both programs' version output before linking anything.
- The reviewed per-asset sha256 pins are the integrity proof, so no signature is checked at
  install time. The release's `sha256sums.txt` signature was verified by hand with the release
  key when the pins were taken (see the report).
- Nothing is built, so the controller needs no Go, and `tasks/teamchat-build-go-commands.yml` is
  gone.
- installplay's tests check the pin's shape and hold the play to it.
- The host run is queued in `meta-deploy.list`. That run's report is the check that the seats
  answer at the new version.

Detail: [subagent-reports/261208-p270t33.md](subagent-reports/261208-p270t33.md).

**The pin is now at `v0.1.4`**, its `sha256sums.txt` signature verified with the release key. The
ccy image's member kit comes from it too:

- The Dockerfile's builder stage downloads the member binary against the pinned sha256.
- It takes the plugin and settings from the tagged commit only when that commit's tree matches
  the pinned digest.
- It checks the binary's version output.

Nothing of teamchat is built from src-go, and `tasks/teamchat-ccy-kit.yml` and
`image-source-digest` are gone (CCY 3.124.712, container 2.84.709). The step was run here with
scratch paths, not in an image build. The acceptance is a real image build on both architectures:
the queued `changed-plays` runs `play-claude-yolo.yml`, which rebuilds it.

## Task 4.3: what stays in fedora-desktop

Moved here word for word from PLAN.md, to keep it under the plan size limit:

- What reads the trees, and where each reader goes (the coordinator's direction: a test that
  ccy's repository already carries goes out with the trees, never repointed). Of the tests
  the first sort found reading a tree at test time (the QA self-tests `test-qa-ccy-*.bash` and
  `test-qa-changed.bash` and the `qa/changed` and `qa/seattext` Go tests were counted as
  fixtures only and are still to be checked), against the ccy `HANDOVER.md`: 13 Go tests are
  imported (delete with the trees); 46 test ccy and are not imported (42 `test-ccy-*.bash`,
  `test-cc-teams.bash`, `test-agent-browser-session-guard.bash`,
  `tests/helpers/ccy_lifecycle/test_plugin.py`, `tests/helpers/agent_bus/test_chooser_texts.py`),
  so ccy's worker adds each to the ccy repository and this repository deletes it after;
  3 belong to the v1 agent bus and retire with Plan 00282 (`test-agent-bus-install.bash`,
  `tests/helpers/pingbus/test_statusline.py`, `matrixclientguards/guards_test.go`, plus
  `files/usr/local/sbin/agent-bus-install`); 3 are this repository's own and need no fetch
  helper: the `test-planlib.bash` image-build section holds a fixture lock instead of running
  the launcher's lib (that the lib writes the record the readers parse is pinned by
  `test-ccy-image-build-lock.bash`, which stays here until the ccy import and must travel
  with it: pending ccy import), `chatclientinfo/hole_test.go` splits (its deny-settings half goes to ccy,
  the deploy-play half stays), and `qa/toolchain/ccyimagego_test.go`, whose Dockerfile checks
  (sums, builder, per-module floor) ccy's `imagego_test.go` already carries but whose floor
  (`ccy_image_go_floor`) and per-module `go` directives are this repository's policy: it is
  reduced, not retired, to check one more line of the pin, the image's Go version, against
  that floor and every `go` directive here, and the pin step reads that line from the signed
  tag's Dockerfile.
- Stays in fedora-desktop: the ssh probe (the ccy repository will not port it), and
  `internal/hostgit`, which moves to "stays" only once its five ccy-group importers are
  retired with the trees.
