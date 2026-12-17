# CCY Changelog

Release notes for the CCY launcher (`files/var/local/claude-yolo/claude-yolo`) and its
container image.

Two version numbers move independently — see
[Keeping CCY Current](ccy.md#keeping-ccy-current):

- **`CCY_VERSION`** — the host-side launcher script. Bumped on every change to it.
- **`REQUIRED_CONTAINER_VERSION`** / the Dockerfile's `claude-yolo-version` label — the
  image. Bumped only when image content changes, which forces a one-time rebuild.

> **Why this file exists.** These notes used to accumulate in the trailing comment on the
> `CCY_VERSION` line, which reached 5,645 characters across six releases and was printed
> verbatim by the rebuild banner. Comments carry current state; git tracks changes; this file
> documents them.

---

## 3.125.20 — container 2.84.731

- **ccy v0.1.45**, from v0.1.44, the release the hosts install and the image builds
  `ccy-start-claude` from (`ccy-release.pin`). The image does not change (container version
  2.84.731, so no rebuild); only the launcher number moves. **Inside a ccc session `git add` and
  `git commit` now fail**: the session sees the folder's `.git` read-only, and ccc commits the
  folder itself at the session's end. A folder holding a non-ignored nested repository fails at
  its first snapshot, before anything is staged.
- **`ccc` is installed from the release** (`play-claude-code-consumer.yml` through
  `tasks/ccy-release-command.yml`), and this repository's `ccc` source (`cmd/ccc`, `internal/ccc`,
  and the `checkoutpin` and `compactwindow` packages only it used) is deleted. `ccc` stays turned
  off: the release prints the same refusal (issue #452) and starts nothing; turning it back on is
  the owner's decision, after the read-only bind is proven on a real host.
- The pin gains the release's `ccc`, `container-images`, `agent-bus-lightning` and
  `teamchat-lightning` commands (both architectures); those three are still built here and move
  in their own changes.
- The tag is GitHub-verified, `sha256sums.txt` has a valid signature against the
  `release-signers` file of the tagged commit (unchanged), and the tarball matches its sums. The
  tarball's `lib/` holds the same twenty-nine files calling the same two commands, so `ccy_libs`
  and `ccy_lib_commands` are unchanged, as is the image's Go (1.27.5).

## 3.125.19 — container 2.84.731

- **ccy v0.1.44**, from v0.1.43, the release the hosts install and the image builds
  `ccy-start-claude` from (`ccy-release.pin`). A teamchat liaison seat's launch now mounts the
  checkout read-only and removes every write credential; the image gains a read-only-seat mode
  (`CCY_READONLY_SEAT=1`) in its entrypoint, so the release's container version is 2.84.731, this
  checkout's launcher and Dockerfile label follow it, and the first launch after the update
  rebuilds the image once. The release notes say the liaison wall is not yet proven on a real
  host, so no liaison seat is to be launched. `qa-lxc-attach-streams` takes `--trees FILE`
  (this repository's table of excluded trees is `scripts/qa-trees.tsv`). The tag is
  GitHub-verified, `sha256sums.txt` has a valid signature against the `release-signers` file of
  the tagged commit (unchanged), and the tarball and the twelve commands the plays install match
  its sums. The tarball's `lib/` holds the same twenty-nine files and its libs call the same two
  commands, so `ccy_libs` and `ccy_lib_commands` are unchanged, as is the image's Go (1.27.5).

## 3.125.18 — container 2.84.730

- **ccy v0.1.43**, from v0.1.41 (v0.1.42 is skipped: v0.1.43 holds it), the release the hosts
  install and the image builds `ccy-start-claude` from (`ccy-release.pin`). It brings the
  package caches' size cap: a new command, `ccy-cache-cap`, built into the image by the
  release's own image build and run once at a session's start by its entrypoint, so no play
  installs or pins it and `ccy-release.pin` lists no new command. The release's container
  version is 2.84.730; this checkout's launcher and Dockerfile label follow it, so the first
  launch after the update rebuilds the image once. The tag is GitHub-verified, `sha256sums.txt`
  has a valid signature against the `release-signers` file of the tagged commit (unchanged
  from v0.1.41), and the tarball and the twelve commands the plays install match its sums. The
  tarball's `lib/` holds the same twenty-nine files and its libs call the same two commands, so
  `ccy_libs` and `ccy_lib_commands` are unchanged, as is the image's Go (1.27.5).

## 3.125.17 — container 2.84.728

- **ccy v0.1.41**, from v0.1.38 (v0.1.39 and v0.1.40 are skipped: v0.1.41 holds both), the
  release the hosts install and the image builds `ccy-start-claude` from (`ccy-release.pin`).
  It brings `restart-vm`, the v0.1.39 notify warning and the move of the no-5h-window
  declaration out of the token directory. The tag is GitHub-verified, `sha256sums.txt` has a valid signature against the
  `release-signers` file of the tagged commit, and the tarball and the twelve commands the plays
  install match its sums. The tarball's `lib/` holds the same twenty-nine files and its libs call
  the same two commands, so `ccy_libs` and `ccy_lib_commands` are unchanged, as is the image's Go
  (1.27.5).

## 3.125.16 — container 2.84.727

- **ccy v0.1.38**, from v0.1.35 (v0.1.36 and v0.1.37 are skipped: v0.1.38 holds both), the
  release the hosts install and the image builds `ccy-start-claude` from (`ccy-release.pin`). The tag is GitHub-verified, `sha256sums.txt` has a
  valid signature against the `release-signers` file of the tagged commit, and the tarball and
  the eleven commands the plays install match its sums. The tarball's `lib/` holds the same
  twenty-nine files and its libs call the same two commands, so `ccy_libs` and `ccy_lib_commands`
  are unchanged, as is the image's Go (1.27.5).

## 3.125.15 — container 2.84.726

- **teamchat v0.1.24**, from v0.1.23 for the binaries, the member kit and the library src-go
  builds on. It adds image download from the questions room. The tag is GitHub-verified,
  `sha256sums.txt` has a valid signature against the `release-signers` file of the tagged commit
  (the same key as v0.1.23's), and the binaries match its sums; the digest the binary prints is
  the tagged commit's tree, which is `teamchat_source_digest`. The ccy image builds
  `ccy-start-claude` from src-go and takes the member kit from this pin, so this is an image
  change.

## 3.125.14 — container 2.84.725

- **teamchat v0.1.23**, from v0.1.22 for the binaries, the member kit and the library src-go
  builds on. It carries the thread rule of teamchat issue 150. The tag is GitHub-verified,
  `sha256sums.txt` has a valid signature against the `release-signers` file of the tagged commit
  (the same key as v0.1.22's), and the binaries match its sums; the digest the binary prints is
  the tagged commit's tree, which is `teamchat_source_digest`. The ccy image builds
  `ccy-start-claude` from src-go and takes the member kit from this pin, so this is an image
  change.

## 3.125.13 — container 2.84.724

- **teamchat v0.1.22** (Plan 00011 of the teamchat repository, issue 70), from v0.1.21 for the
  binaries, the member kit and the library src-go builds on. It adds the adoption of an LXC
  member seat of a team served on another machine, which the play already accepts. The tag is
  GitHub-verified, `sha256sums.txt` has a valid signature against the `release-signers` file of the
  tagged commit (the same key as v0.1.21's), and the binaries match its sums; the digest the
  binary prints is the tagged commit's tree, which is `teamchat_source_digest`. The ccy image
  builds `ccy-start-claude` from src-go and takes the member kit from this pin, so this is an
  image change.

## 3.125.12 — container 2.84.723

- **ccy v0.1.35** (Plan 00270), from v0.1.32: the release the hosts install (`ccy-release.pin`),
  checked as the earlier pins were: a GitHub-verified signed tag, a valid signature on
  `sha256sums.txt` against the tagged commit's `release-signers`, every asset matching its sums.
  `ccy_libs` (29 files), `ccy_lib_commands`, `ccy_image_go` (1.27.5) and the 25 pinned assets are
  unchanged. The release adds: a failover move compacts the session first and never kills one it
  could not compact (v0.1.33); list order is the priority between token tiers, a comma in a
  session's list joins the tokens of one tier, and only inside a tier does the soonest weekly reset
  win (v0.1.34, which fixes v0.1.33's ranking across groups); `ccy-sessions token-report` judges
  a later weekly reset within the session's own tier only (v0.1.35); and a host seat may
  `podman build`: the release's `cc-teams-settings.json` no longer denies it (the owner's answer
  that it applies to every host seat). This checkout's frozen copy of that file is removed, and
  the guard test that holds cc's deny rules to the Matrix client list now reads the release's file
  (`CCY_RELEASE_TREE`), which `scripts/test-ccy-info-flags.bash` supplies from the pinned tarball.

## 3.125.11 — container 2.84.722

- **ccy v0.1.32** (Plan 00270), from v0.1.31: the release the hosts install
  (`ccy-release.pin`), checked as the earlier pins were: a GitHub-verified signed tag, a valid
  signature on `sha256sums.txt` against the tagged commit's `release-signers`, and every pinned
  asset matching its sums. `ccy_libs` (29 files), `ccy_lib_commands`, `ccy_image_go` (1.27.5) and
  the 25 pinned assets are unchanged. The release adds: `ccy-sessions verify-restore` exits 75
  for a restored session still starting when its wait runs out (`helpers/self_update/cycle.py`
  words it as such: still a failed check, 23, owed); `ccy-sessions token-report [--json]`, a
  read-only daily check of token use; and a restore enables the failover timer only on a host
  whose play wrote the opt-in marker file `failover-autostart` under ccy's state directory
  (`$XDG_STATE_HOME/ccy`, else `~/.local/state/ccy`). The play writes that marker only where
  `ccy_token_failover` is true, before `failover enable`, and removes it before `failover disable`.

## 3.125.10 — container 2.84.721

- **ccy v0.1.31** (Plan 00270), from v0.1.30: the release the hosts install
  (`ccy-release.pin`). The tag is a GitHub-verified signed tag on the commit the tarball's
  `source-commit` names, `sha256sums.txt` has a valid signature against the `release-signers`
  file of that commit, and the tarball and every pinned binary match its sums. `ccy_image_go`
  stays 1.27.5, and `ccy_libs` (29 files) and `ccy_lib_commands` are unchanged. The release adds
  a command the play installs, `ccy-session-screen-watch`, as `_ccy-session-screen-watch` (a
  machine-only command, so a row in `src-go/command-classes.tsv`), which makes the pin list 25
  assets. `ccy-session-token-name` is built into the image, so no play installs it. The release
  carries: a coordinator is told once when a team session sits on a dialog, a prompt or a limit
  screen (`ccy-sessions screen-watch enable|disable|status`), a restored session starts with
  `~/.local/bin` on its PATH (tmux 3.2 or newer on the host), the user units ccy writes put
  `~/.local/bin` on their PATH, a session can read the name of its token, and ccy writes and
  enables the token failover timer itself.

## 3.125.9 — container 2.84.720

- **The frozen ccy trees leave this checkout** (Plan 00270 Task 4.4, Unit T): `ccy-teams`,
  `ccy-sessions`, the launcher's Go front and `ccy-token-usable`, with the packages only they
  built from. Hosts already install all four from the pinned lts-agentic-ccy release. The
  `go mod tidy` that follows drops the Charm TUI modules nothing imports now, and `src-go`'s
  module files are inputs of the image's builder stage, so this is an image bump; the
  `ccy-start-claude` it builds imports none of what was removed.
- **The CCY version gate no longer judges Go.** Its Go-front cases matched only the trees
  deleted here; it judges the launcher, its libraries and the one-key agent.

## 3.125.8 — container 2.84.719

- **teamchat v0.1.21** (Plan 00270), from v0.1.20 for the binaries and the member kit, and from
  v0.1.14 for the library src-go builds on. The tag is GitHub-verified, `sha256sums.txt` has a
  valid signature against the `release-signers` file of the tagged commit, and the four binaries
  match its sums; `teamchat_source_digest` is the tagged commit's tree. The ccy image builds
  `ccy-start-claude` from src-go and takes the member kit from this pin, so this is an image
  change. go-kit stays at v0.4.3, which this library version already accepts.

## 3.125.7 — container 2.84.718

- **src-go builds on lts-agentic-go-kit v0.4.3** (Plan 00270), from v0.4.0. The release's
  `sha256sums.txt` signature (against the `release-signers` file of the tagged commit), its
  signed tag and its tarball's sum were checked. The ccy image builds `ccy-start-claude` from
  src-go, so this is an image change. v0.4.2's `unitsandbox.Check` compares paths in one cleaned
  form and may report findings it missed before; this repository's `checkoutguards` test, its
  one caller, passes. v0.4.1 and v0.4.3 change no exported identifier.

## 3.125.6 — container 2.84.717

- **ccy v0.1.30** (Plan 00270), from v0.1.26: the release the hosts install
  (`ccy-release.pin`). The tag is a GitHub-verified signed tag on the commit `ccy_source_commit`
  names, `sha256sums.txt` has a valid signature against the `release-signers` file of that
  commit, and the tarball matches its sum; the 22 binaries are checked against their pinned
  sums by the play at install. `ccy_image_go` moves to 1.27.5 (the tarball's `ARG GO_VERSION`).
  `ccy_libs` (29 files) and `ccy_lib_commands` are unchanged. The one new release asset,
  `ccy-pin-host-keys`, is built into the image, so no play installs it. The host image is
  staged from the release tarball, whose container version is 2.84.726; the 3.125.6 and
  2.84.717 here are the counters of the frozen in-tree copy, which the play no longer reads.
  The release carries: a rejected token is no longer held out of use for hours, the container
  start pins GitHub's host keys from a Go helper, a restore counts a session started only once
  its launch is seen alive, and a bare `--resume` on a host seat is refused.

## 3.125.5 — container 2.84.716

- **teamchat v0.1.20** (Plan 00270). The image's member kit (`teamchat-release.pin`) moves from
  v0.1.14 to v0.1.20; src-go's `lts-agentic-teamchat` module stays at v0.1.14. The release's
  `sha256sums.txt` signature, its signed tag and its binaries' sums were checked; the pin's
  source digest is the tagged commit's tree.

## 3.125.4 — container 2.84.715

- **Go 1.26.12.** src-go's `toolchain` line and the image's `ccy-builder` stage (which the rule
  `ccy-image-go-behind` holds equal) move from Go 1.26.11 to 1.26.12. 1.26.12 fixes three
  net/http standard-library vulnerabilities (GO-2026-7049, GO-2026-7051, GO-2026-7052) that
  govulncheck found reachable from src-go. This tree is not deployed: hosts install ccy from the
  pinned release.

## 3.125.3 — container 2.84.714

- **teamchat v0.1.14** (Plan 00270). The image's member kit (`teamchat-release.pin`) and the
  `lts-agentic-teamchat` module src-go builds on both move from the older release to v0.1.14.
  The release's `sha256sums.txt` signature, its signed tag and its binaries' sums were checked;
  the pin's source digest is the tagged commit's tree. src-go's `golang.org/x/sys` moves to
  v0.50.0 with it, as the module requires.

## 3.125.2 — container 2.84.713

- **A Lightning team's diagnostics default on again** (#604). src-go moves to
  `lts-agentic-teamchat` v0.1.11, whose declaration reader reads a Lightning team with no
  `lightning_diagnostics` key as on; a test through the vendored reader holds that. The image's
  member-kit pin (`teamchat-release.pin`) is unchanged.
- **src-go no longer holds the teamchat tree** (Plan 00270 Task 3.1). `internal/teamchat` and
  the `teamchat`, `teamchat-admin` and `teamchat-loadgen` commands are deleted; the ccy image
  builds `teamchat` from the pinned teamchat release, and src-go builds on the teamchat module's
  published packages. The install play's tests live in `internal/installplay`.

## 3.125.1 — container 2.84.712

- **src-go builds on lts-agentic-go-kit v0.4.0** (Plan 00270 Phase 5): the kit's `systemd.StateUp`
  replaces `HomeserverUp`; every `gitx.New` is `hostgit.New`, which hands gitx the host's
  trusted-remotes list and this repository as its own (the kit no longer carries either); the
  sessions picker names the play that installs a missing fzf, which the kit's error no longer does.

## 3.125.0 — container 2.84.711

- **`ccy --network-policy-file` prints this checkout's network policy file** on the host
  (Plan 00286 Task 2.5). It replaces `ccy-network-policy where`, the one thing a person ran
  that command for. The command itself, which only the launcher runs, is installed as
  `~/.local/bin/_ccy-network-policy` with its `launch` and `refresh` verbs, and the play
  removes the old name in the same run. A session already running under the old name keeps
  running, and `ccy-sessions` still finds it.
- **Machine-only ccy commands take the `_ccy-` prefix** (Plan 00286). `ccy-token-usable`,
  which only the launcher runs, is installed as `~/.local/bin/_ccy-token-usable`, and the play
  removes the old name in the same run; the image's `ccy-start-claude`, which only
  `entrypoint.sh` runs, is `/usr/local/bin/_ccy-start-claude`. Tab completion of `ccy-` now
  offers only the commands a person types. The Go source directories keep their names.

## 3.124.713 — container 2.84.710

- **New and restarted teamchat seats start again.** The image's teamchat kit came out of
  `git archive` group-writable (0664), and teamchat refuses a group-writable `settings.json` at
  seat start (exit 78). The builder stage now sets the kit to 0644 files and 0755 directories,
  and the build fails if anything under `/opt/claude-yolo/optional/` or
  `/opt/claude-yolo/supervisor-plugins/` is group- or other-writable.

## 3.124.712 — container 2.84.709

- **src-go builds on the lts-agentic-teamchat module** (Plan 00270 Task 3.1): ccy-teams,
  ccy-sessions, conversation, lightning and the other packages outside teamchat's own trees
  import teamchat's published API from `github.com/LongTermSupport/lts-agentic-teamchat` at
  `v0.1.4`, required and vendored, instead of from `src-go/internal/teamchat`.
- **The image's teamchat member kit is the pinned teamchat release**, no longer built from this
  repository: the builder stage downloads `teamchat` v0.1.4 for its architecture and refuses it
  unless its sha256 is the one `teamchat-release.pin` names, takes the kit's plugin and settings
  from the release's tagged commit only when that commit's tree is the pinned digest, and checks
  the binary prints the pinned version and digest. The image's teamchat and coordinator skill
  text is therefore v0.1.4's (newer wording, and `teamchat media` listed). The pin moves to
  v0.1.4 for the host too. The
  play copies the pin into the build context and drops the kit files and the
  `image-source-digest` script it used to stage there.

## 3.124.711 — container 2.84.708

- **ccy-teams reads the desktop session's environment with `printenv -0`** run in a user
  scope (issue #587), so the project's command-seam rule can see which program the probe runs.
  The check that judges that environment is split into smaller steps; its behaviour is unchanged.

## 3.124.710 — container 2.84.708

- **ccy-teams opens a team's Element or Lightning in the desktop session's environment**
  (issue #587). The client's user scope is forked by `systemd-run`, so it inherited the
  environment of whatever ran ccy-teams, an agent's included (its `CLAUDE_CODE_*` token in,
  the session's input method and `XDG_SESSION_*` variables out). It now gets the user
  manager's environment alone, and is not started when that holds no graphical session.

## 3.124.709 — container 2.84.708

- **The base image carries Go 1.27.4** (issue #579, Plan 00270), with `GOTOOLCHAIN=local` and a
  sha256 per architecture (`amd64`, `arm64`), so every project's container can build, test and
  lint a `go 1.27` module. Before, Go came only from fedora-desktop's project image, at 1.26.11,
  and the edit-time Go lint refused or skipped every write to a module that needs 1.27. The
  project image no longer installs its own Go.
- **fedora-desktop's own build stays on Go 1.26.11**: the `ccy-builder` stage (which builds
  the image's `teamchat`, `ccy-start-claude` and `pingbus-status-line`) and `src-go/go.mod`'s
  `toolchain` line, which CI's `setup-go` installs. Go 1.27 carries Unicode 17, and two trees
  frozen here until their deletion fail under it: teamchat's escaper is reviewed for Unicode 15,
  and the bus's comparison with Python's Unicode tables differs. They move to 1.27 when the frozen
  trees are deleted. In the container, src-go still builds with Go 1.27 under
  `GOTOOLCHAIN=local`, because its `go` directive is 1.26.0. fedora-desktop's Go gate
  (`scripts/qa-go-qa.bash`) runs on the toolchain line instead: `qa-lock --toolchain-of` sets
  `GOTOOLCHAIN=go1.26.11` for that run, and go fetches that release and checks it. Local QA
  therefore runs on CI's Go.
- **For other projects' custom Dockerfiles:** `/usr/local/bin/go` comes before `/usr/bin` on
  PATH, so a Debian `golang` package is shadowed, and `GOTOOLCHAIN=local` means a `go.mod`
  needing a Go newer than 1.27.4 fails instead of downloading one. Do not unpack another Go
  over `/usr/local/go`; the Go examples in `CUSTOM-DOCKERFILES.txt` now use the shipped Go.
- New QA rule `ccy-image-go-behind` fails when the image's Go is older than
  `ccy_image_go_floor` (`vars/golang.yml`), a `go` directive here or `src-go/go.mod`'s
  `toolchain` line, when the builder's tag is not that toolchain line, or when a checksum is
  missing or unused.

## 3.124.708 — container 2.84.706

- fedora-desktop's old copy of the kit packages is deleted (Plan 00270 Task 2.6), and
  `src-go/go.mod`, one of the image's inputs, is tidied: the Charm modules are now required
  only indirectly, through the kit. The image builds the same code.

## 3.124.707 — container 2.84.705

- **yq is pinned to 4.54.3 with a sha256 per architecture** (Plan 00243, ported from the retired
  F44-arm line). The base image fetched `releases/latest` with no checksum; it now downloads
  4.54.3, the release `latest` gave, for the image's architecture (`amd64` or `arm64`), checks
  it against the digest GitHub publishes for that asset, and fails the build on any other
  architecture. The project image (`.claude/ccy/Dockerfile`) moves from 4.53.3 to the same pin,
  and the host play (`play-basic-configs.yml`) installs the same build the same way.

## 3.124.706 — container 2.84.704

- One launcher carries 3.124.705 and 3.124.681 (a prompt ends the launch at the end of input;
  `--update-token` names its token once), both below. The image is unchanged from 2.84.704.

## 3.124.704 — container 2.84.701

- One launcher carries 3.124.703 and 3.124.681 (a prompt ends the launch at the end of input;
  `--update-token` names its token once), both below. The image is unchanged from 2.84.701.

## 3.124.681 — container 2.84.674

- Fix: `ccy --create-token` with no terminal never ended. It printed "Token name cannot be
  empty" without end, because the name prompt asked again after `read` hit the end of input,
  and `set -e` does not stop a function called on the left of `&&`. Every re-prompt loop in
  the launcher now reads through `ccy_read` (`lib/prompt-read.bash`), which ends the launch
  with 1 and says the input closed. An empty token name and an invalid one now get one
  message.
- Fix: `ccy --update-token=NAME`'s first line named the token twice ("Renewing token
  workwork").
- New semgrep rules (`.semgrep/bash-conventions.yml`): `bash-either-or-expansion` flags
  `${x:+A}${x:-B}`, which prints A and then x when x is set. `prompt-loop-read-unchecked`
  flags a `while true` loop whose `read` is unchecked. The same loop shape was fixed in
  `run.bash` and the `fedora-install/` scripts.

## 3.124.705 — container 2.84.704

- The image's Go commands (`ccy-start-claude`, `teamchat`, `pingbus-status-line`) build on the
  shared leaves from their own module, `github.com/LongTermSupport/lts-agentic-go-kit` at
  `v0.1.0`, vendored, in place of fedora-desktop's copy (Plan 00270 Task 2.5). The code is the
  same; the image's source list (`image-source-paths`) now names the vendored kit packages.

## 3.124.703 — container 2.84.701

- One launcher carries 3.124.702 (below) and 3.124.697 (host `cc --token NAME` starts on that
  token with no chooser, below). The image is unchanged from 2.84.701.

## 3.124.702 — container 2.84.701

- One launcher carries 3.124.701 (below) and 3.124.696 (a project's own `autoCompactWindow`
  kept, below). The image is unchanged from 2.84.701.

## 3.124.701 — container 2.84.701

- One image carries 3.124.700 (teamchat's keeper EINTR fix and work ledger, with F44 3.124.699)
  and 3.124.695 (teamchat's hook session facts on the link's run context), both below.

## 3.124.700 — container 2.84.700

- One image carries 3.124.694 (teamchat's keeper EINTR fix) and 3.124.698 (teamchat's work
  ledger), both below.
- Merged with F44 3.124.699 (`--teams` lists the v2 teams, below), so one launcher carries all
  three.

## 3.124.699 — container 2.84.680

- `cc --teams` and `ccy --teams` with no team named list every teamchat (v2) team the owner's seat store holds a seat of, in any checkout, wherever its homeserver runs; a team whose homeserver is on another machine is marked so, with the URL its seat names (lts-agentic-ccy#114). `ccy-teams` shows such a team as a row too. The image is unchanged.
- Merged with F44 3.124.693 (container 2.84.680, below).

## 3.124.694 — container 2.84.694

- teamchat's link no longer takes an interrupted poll of its keeper's pidfd for the keeper's
  end. Under load the runtime's preemption signal ended the poll with `EINTR`. The link then
  quit with "the keeper went before the launch", and the launch failed with "the link did not
  come up" (lts-agentic-teamchat#55). The keeper's wait on its link had the same defect. Both
  now poll again on `EINTR`.
- New Go QA rule `project_interrupted_wait`: a call of `poll`, `ppoll`, `select`, `pselect` or
  `epoll_wait` whose function never tests `EINTR`.

## 3.124.698 — container 2.84.689

- `teamchat work add|update|done|list` keeps a seat's work ledger: one row per open item (what,
  owner, what it waits on, next check, links, status) in the seat's own `work.json`, never in the
  conversation (lts-agentic-teamchat issue 74, slice 1). The link puts the open rows into the
  session's context at every SessionStart, the one after a compaction included, so the summary is
  never the only memory of what is open. The coordinator skill keeps every open item there.
- Merged with F44 3.124.693 (container 2.84.680, below), so one image carries both.

## 3.124.695 — container 2.84.695

- teamchat (lts-agentic-teamchat issue 73): a seat whose engine was busy past SessionStart's
  300 ms no longer stays undelivered for good. The link owes the session's facts (socket, token,
  transcript) to a retry on its own run context, which gives them to the engine as soon as it is
  free; the hook's answer never waits for it.
- SessionStart still gives the teamchat frame when the engine's view misses the deadline, without
  the pending counts, which the next prompt gives.
- A request's deadline ends its context with a cause that names it (`the hook.session-start request's deadline of 300ms passed`), not a bare `context canceled`.
- `status.json` and the `teamchat status` team record carry `live`: whether the socket delivers
  now, so a seat online with pending items but no session facts no longer shows healthy.
- The Go QA rule `project_request_setter_logged` holds the class: an engine setter given a
  request's context whose failure is only logged.
- Merged with F44 3.124.693 (container 2.84.680, below), so one image carries both.

## 3.124.696 — container 2.84.680

- A project's own `autoCompactWindow` is no longer overridden
  ([lts-agentic-ccy issue 119](https://github.com/LongTermSupport/lts-agentic-ccy/issues/119)).
  `CLAUDE_CODE_AUTO_COMPACT_WINDOW` beats that setting, and ccy, `cc` and `ccc` all exported
  `600000` whatever the project said. Each launcher now asks one decision
  (`internal/compactwindow`): a host export wins; else a project whose
  `.claude/settings.local.json` or `.claude/settings.json` names `autoCompactWindow` gets no
  variable, so Claude Code applies the project's value; else `600000` stays. ccy asks it through
  the front (`claude-yolo --compact-window CHECKOUT`). Each launch prints the window in force
  and where it came from on stderr (not a `cc -p` print run). A settings file that is not JSON
  stops the launch, naming it. A `ccy.env` export still wins inside the container, and the line
  says so.
- New QA rules for the class: `project_compact_window_fixed` (Go) and
  `ccy-compact-window-fixed` (semgrep).
- A restore never replays `--compact-window`: Go's registry drops it, as the launcher's own list
  does.

## 3.124.697 — container 2.84.680

- Host `cc --token NAME` starts on that token of the pool ccy and cc share, with no chooser, as `ccy --token NAME` does; a name with no file, or whose file has expired, stops it with the fix and asks nothing. The new `cc-token` command (from `play-claude-yolo.yml`) takes the flag out of cc's words, names the file and checks it holds a token. A cc record keeps `--token NAME`, so a restore of it needs no chooser, and `restore --check` judges its token as it judges ccy's. `ccy-sessions declare --name cc-NAME` now writes cc records (lts-agentic-ccy#118). The image is unchanged.
- Merged with F44 3.124.693 (below), so one launcher carries both.

## 3.124.693 — container 2.84.680

- A ccy launched from one of ccy's tmux windows with no teams starts again. It was given an empty
  agent team bus v1 membership (`PINGBUS_MEMBERSHIP=/run/ccy/membership`), and the image, which
  has no v1 kit, refused it at start ("this session was launched on an agent team bus v1 team").
  A launch on no team now passes `PINGBUS_MEMBERSHIP=off`, as one from a plain terminal already
  did. The image is unchanged.

## 3.124.688 — container 2.84.680

- A session record that its own restore would refuse is never written
  ([lts-agentic-ccy issue 117](https://github.com/LongTermSupport/lts-agentic-ccy/issues/117)).
  The Go record writer judges the arguments as `ccy-sessions restore` will and refuses them by
  name, so a running session is never lost at the next boot without a word.
- A host `cc` seat started with a bare `--teams` on a teamchat team now has the seats the chooser
  picked written into its record (`--teams <seats>`), so `restore --check` calls it restorable.
  Before, the record kept the bare `--teams` and the restore said `--teams needs a value`.
- Setting a record's seats no longer takes the word after a bare `--teams` as its value: both
  launchers read an option there as the list left out (`cc --teams --resume <id>` lost its
  `--resume`).
- `ccy --token`, `--ssh-key`, `--network` and `--engine` with no value at the end of the command
  line are refused, as `--max-age` already was. Before, the session started and its record held the
  bare flag, which no restore replays. The container is rebuilt once, since the image builds from
  the record code.

## 3.124.679 — container 2.84.674

- `ccy-sessions restore` run by hand takes the SSH key passphrase file the restore unit's `ssh-unlock.conf` drop-in names when `CCY_RESTORE_SSH_PASSPHRASE_FILE` is not in its environment, as `restore --check` already did, so a restored ccy session on a server no longer stops at ssh-add's prompt. The check and the restore read the file through one function; a named file that cannot be used, or a drop-in that cannot be read, starts nothing (lts-agentic-ccy#116). The image is unchanged.

## 3.124.677 — container 2.84.674

- Fix: `ccy --update-token=NAME` and `ccy --create-token` with no launch flag went through
  Quick Launch: they showed the saved launch choices, described the saved team's seats
  (probing its bus) and, on yes, took them. A token mode now skips Quick Launch, says on its
  first line that it is renewing token NAME or creating a token, asks at most for the SSH
  key, and makes the token. It ends by naming the token and how to launch with it
  (`ccy --token NAME`). `--teams`, or both token modes together, are refused (64) before
  anything runs, since a token mode starts no session.

## 3.124.676 — container 2.84.674

- Fix: choosing a renew (`rN`) or a new token (`0`) in Quick Launch's token menu stopped the
  launch with "create_token() called without GH_TOKEN ... internal script error". That menu
  comes before the SSH/GitHub step that sets the GitHub token. The choice is now recorded,
  the token is made right after that step, and the launch goes on with it. The normal token
  menus, after that step, make it at once as before.
- New semgrep rule `ccy-token-made-before-github-step` (`.semgrep/bash-conventions.yml`):
  a `create_token` call is allowed only after the launcher's marked GitHub step, or in a
  function after a `CCY_GITHUB_STEP_DONE` check that records the request instead.

## 3.124.674 — container 2.84.674

- The landing of F44's 3.124.666 (Plan 00266's stat sweep) on the Plan 00270 line, which was at 3.124.673; no change of its own. The image carries both sides' changes, so it is rebuilt.

## 3.124.673 — container 2.84.673

- The landing of F44's 3.124.665 on the Plan 00270 line, which was at 3.124.672; no change of its own. The image carries both sides' changes, so it is rebuilt.

## 3.124.672 — container 2.84.672

- The image's Go source moves, with no behaviour change: the 23 teamchat packages ccy may import say in their package doc that they are teamchat's published API, and `seatchoice.Starting` writes its not-after-now cut as `nowMS >= s.HeldSinceMS`, the same comparison (Plan 00270 Task 1.3). The image is rebuilt.

## 3.124.671 — container 2.84.671

- The image's Go source moves, with no behaviour change: `internal/teams/seatadd` exports its serve argv builder as `ServeArgv` (Plan 00270 Task 1.2). The image is rebuilt.

## 3.124.670 — container 2.84.670

- The image's Go source moves, with no behaviour change: two comments in `internal/teamchat/seatchoice` no longer name the earlier bus (Plan 00270 Task 1.2). The image is rebuilt.

## 3.124.669 — container 2.84.669

- The image's Go source moves: `ccy-teams` and `cc-project-dir` read the checkout from `/var/local/claude-yolo/checkout`, which `play-claude-yolo.yml` now writes (root-owned, 0644), through the new `internal/ccycheckout`, instead of a `-X main.RootDir` build flag (Plan 00270 Task 1.2). Without the record they refuse as before, naming the play. The image is rebuilt.

## 3.124.668 — container 2.84.668

- The image's Go source moves, with no behaviour change: `internal/systemd` keeps the generic `systemctl` and `busctl` view, and the agent-bus homeserver units and the chat client scope launch move to ccy's `internal/teams/teamsystemd` (Plan 00270 Task 1.2). The image is rebuilt.

## 3.124.667 — container 2.84.667

- The image's Go source moves, with no behaviour change: the re-exec test helper to `internal/reexec`, transcript reading to `internal/teamchat/transcript`, the seat choice to `internal/teamchat/seatchoice` and the v1 bus's two root paths from `internal/sudo` to `internal/agentbus` (Plan 00270 Task 1.2). The image is rebuilt.

## 3.124.666 (F44) — container 2.84.666

- F44 3.124.665 (container 2.84.665, below) merged with the stat sweep of Plan 00266 (3.124.659
  below), so one image carries both. A test of an error's type no longer drops the typed value
  it finds (teamchat's passwd lookup, two QA commands), and meta-deploy's list says a path that
  is not there with a found flag, never a nil file and a nil error.

## 3.124.659 (F44) — container 2.84.659

- The F44 landing of 3.124.651 and 3.124.649 together; no change of its own. The image carries both sides' changes, so it is rebuilt.

## 3.124.651 — container 2.84.651

- F44 3.124.632 (container 2.84.613, below) merged with the stat sweep of Plan 00266 (3.124.581
  below and its second round), so one image carries both.
- The second round of the sweep: a program a helper could not look for is said so, never "not
  installed" (the LookPath helpers of ccy's token usage, wsi, open, reclaim, nvidia-status,
  ccy-teams and setup-rclone); the VM lab no longer takes a file it could not look at for an
  unreadable one; the camera tool's prune no longer takes a directory it could not look at for
  one with no pictures; ccy-teams' play lock, the session registry and gh-account-setup's vault
  file say a failed look as a failure.

## 3.124.665 (F44) — container 2.84.665

- teamchat's declaration reader accepts a Lightning team's `lightning_tripwire` in
  `teamchat_element_teams` (Plan 00268 Task 1.8, issue 541): `false`, or an object of exactly
  `trip` and `max` held to `agent-bus-lightning`'s rules (through `internal/lightning/watch`,
  now an image build input). The key, `false` included, is refused on a team whose client is
  not Lightning, as `teamchat-lightning` refuses it there. The image is rebuilt because the package is one of its build
  inputs; nothing the container runs arms a tripwire.

## 3.124.664 (F44) — container 2.84.664

- The F44 landing of 3.124.663 and 3.124.657 together; no change of its own. The image carries both sides' changes, so it is rebuilt.

## 3.124.663 (F44) — container 2.84.663

- The F44 landing of 3.124.662 and 3.124.656 together; no change of its own. The image carries both sides' changes, so it is rebuilt.

## 3.124.662 (F44) — container 2.84.655

- The F44 landing of 3.124.661 and 3.124.660 together; no change of its own.

## 3.124.661 (F44) — container 2.84.655

- The F44 landing of 3.124.655 and 3.124.654 together; no change of its own.

## 3.124.655 (F44) — container 2.84.655

- The F44 landing of 3.124.646 and 3.124.649 together; no change of its own. The image carries both sides' changes, so it is rebuilt.

## 3.124.646 — container 2.84.646

- `internal/sudo` gains `CaptureIn`, a root command run through `sudo -n` with a stdin of the
  caller's (issue #531). The image is rebuilt because the package is one of its build inputs;
  nothing the container runs calls the new function. Its first caller is the host test that an
  LXC seat's hooks daemon stays up (`src-go/internal/teamchat/host/lxc/seatsoak`), which hands
  every `lxc-attach` a pipe of its own.

## 3.124.654 (F44) — container 2.84.649

- The F44 landing of 3.124.650 and 3.124.649 together; no change of its own.

## 3.124.650 — container 2.84.613

- The MemTotal read in `lib/container-limits.bash` checks awk's status (issue #524): it was fed
  by a process substitution, so an awk that failed read as no MemTotal. A failure now stops the
  launch with an error naming the file.

## 3.124.643 — container 2.84.613

- A `/proc/meminfo` whose `MemTotal` cannot be read no longer refuses a start (issue #524): the
  memory cap is set as usual and only its check against the RAM is skipped, with a warning on
  stderr. The Go launcher front, `ccc` and `lib/container-limits.bash` agree.
- [Container limits](ccy.md#container-limits) and the pin levels'
  [approval sections](ccy.md#per-project-the-tracked-claudeccymounts-file) are rewritten for
  issue #524: what each level does, the reach `balanced` compares, who is told, and that
  `CCY_PIN_LEVEL` is the host's setting, which the restore must see too.

## 3.124.642 — container 2.84.613

- A checkout pin's note reaches the team's coordinator (issue #524): `ccy-teams` sends each
  refusal, and each change a level applies without an approval, over teamchat to the
  coordinator of every team holding a seat in the checkout, as that seat with its host-held
  token, naming the `ccy-teams approve` line. The same text is posted once per seat; a note
  that cannot be sent is one stderr line and never blocks a start. `ccy-teams --help` describes
  the levels.
- The saved Quick Launch choices are read at the pin level too (issue #524): at `relaxed` a
  launch takes changed choices, warning on stderr and telling the team's coordinator once per
  content; at `balanced` only choices reaching past the approved ones (a new SSH key, network,
  team seat or role) are refused; `max` refuses as before. Each refusal is told to the
  coordinator too; a refused launch at a terminal still shows the choices and asks `[y/N]`. A
  failed tell is one stderr line and never blocks the launch.
- A compose file changed since its approval now starts at `relaxed` and `balanced` when the
  level admits it: the check before each `up -d` passed only the approved content, so it
  refused what the first check had admitted.

## 3.124.641 — container 2.84.613

- A memory cap out of bounds never blocks a launch (issue #524): the agents slice's `MemoryMax`
  or `CCY_MEMORY_MAX` over the machine's RAM is used as it is, and one under the 2048 MiB floor
  is raised to it, each with a warning on stderr naming the setting and the play. A VM whose
  RAM moves (ballooning) no longer refuses its restores. A slice with no `MemoryMax` line, and
  an override not in the form, are still refused: those would leave a container uncapped. The
  Go and `lib/container-limits.bash` agree.

## 3.124.640 — container 2.84.613

- The checkout pins (`.claude/ccy/mounts`, the compose files, the saved Quick Launch choices)
  have a strictness level, `CCY_PIN_LEVEL`: `relaxed` (the default) never refuses a start and
  tells the team's coordinator once per changed content; `balanced` refuses only a change that
  reaches past the approved content, and running `ccy-teams approve <kind>` is the approval,
  with no question and no terminal; `max` is the behaviour as Plan 00266 built it. Any other
  value stops with a message naming the three (issue #524).
- An approval now records the content's reach beside its digest, and the content last admitted
  is recorded so a change is told once. `ccy-teams internal checkout-pin tell` is new.
- The teamchat route behind the coordinator note, and the front's saved-choices read by level,
  are in 3.124.642.

## 3.124.660 — container 2.84.649

- `ccy --help` shows `--no-restore` on one line, so the launcher stays within its bash-limits
  allowlist record with the second line of `--stop` (fedora-desktop#525).

## 3.124.658 (F44) — container 2.84.649

- The F44 landing of 3.124.653 and 3.124.649 together; no change of its own.

## 3.124.653 — container 2.84.647

- `ccy --help` from the Go front shows the second line of `--stop` (its record is kept for
  `ccy-sessions restore`; `--retire` removes it), as the bash launcher does (fedora-desktop#525).

## 3.124.656 (F44) — container 2.84.656

- The F44 landing of 3.124.645 and 3.124.649 together; no change of its own. The image carries both sides' changes, so it is rebuilt.

## 3.124.645 — container 2.84.645

- teamchat (issue 528): a team has a fourth room, `meta`, named `<team> · agents · meta`, which
  only the team's agents are in (joined through main, like reports; no human is invited, and a
  human who joins is removed by the team's next apply). Every delivery receipt (delivered, held, bounced, recorded) is
  posted there, and `teamchat status '<id>'` and the background receipt reader read them there.
  The reports room is the humans' to read and takes reports only.
- Room purposes are two closed sets by audience: human rooms (main, reports, questions) and
  agent rooms (meta, named `<team> · agents · <purpose>`). The judge decodes a receipt only in
  meta; in reports it is a fault no member acts on.
- An existing team gets its meta room when its apply is run again; the roster then names it.
  Until then a member keeps its receipts owed rather than posting them to reports, and
  `teamchat status` shows the meta room `absent`. Receipts an older kit posted to reports stay
  there and are no longer read back.

## 3.124.657 (F44) — container 2.84.657

- The F44 landing of 3.124.648 and 3.124.649 together; no change of its own. The image carries both sides' changes, so it is rebuilt.

## 3.124.648 — container 2.84.648

- Plan 00270 (the repository split): teamchat's clock package moves to `src-go/internal/clock`,
  a shared leaf, so the shared leaves no longer import teamchat. The image's builder stage
  builds from the new path (`image-source-paths`). No behaviour change; the rebuild only takes
  the moved source.

## 3.124.649 — container 2.84.649

- The image carries no agent team bus v1 kit (Plan 00282 Task 1.4; the owner, 4 Dec: "V1 should
  be FULLY REMOVED"). The builder stage no longer builds the pingbus zipapp or
  `pingbus-status-line` (nor installs Python for it); the play stages no v1 plugin or settings
  and removes `/opt/claude-yolo/optional/agent-bus` from the build context, and the build fails
  if that directory is still there.
- `ccy-start-claude` refuses a launch on a v1 team (`PINGBUS_MEMBERSHIP` naming the v1
  membership mount), saying v1 is removed and naming `ccy --teams` over the team's v2
  (teamchat) successor. A launch on no team (`PINGBUS_MEMBERSHIP=off`, which ccy still passes)
  and a v2 launch are unchanged.
- The entrypoint's project-env guard covers `TEAMCHAT_*` only: a `PINGBUS_*` line in
  `ccy.env` no longer stops the entrypoint, and `ccy-start-claude` refuses any v1 launch it
  would make.
- Not changed in this release: the host launcher's `--teams` plumbing
  (`lib/agent-bus-membership.bash`, `lib/agent-bus-seats.bash`), host `cc` and `cc-teams.bash`,
  which still serve v1 teams on the host until Plan 00282's Phase 3.

## 3.124.647 — container 2.84.647

- `teamchat run` resumes the seat's recorded conversation only with `--resume-recorded`, as
  before; `teamchat help run` and the LXC members guide now say so, and that a launcher wanting
  the session unit's behaviour must pass it (issue 533).
- With `--resume-recorded` and nothing usable to resume, the session still starts fresh, and
  stderr now gets one line saying so and why, besides the keeper.log line.

## 3.124.644 — container 2.84.613

- A close keeps the session's record on every route (fedora-desktop#525). `ccy --stop`,
  `ccy-sessions`' Close, `ccy-teams restart` and `ccy-teams shutdown` used End's own stop when a session was not ready
  at its bound, or still ran 60 s after `/exit`: it killed the tmux session and removed the
  record, so `ccy-sessions restore <name>` found nothing. A clean `/exit` lost it too, to the
  pane's trampoline. Now the record is read before anything is typed and written back once the
  session has ended, and the close's line says "record kept". `ccy-sessions restore` resumes it
  by its recorded conversation. A kept record is also started by the next boot restore, unless
  it is kept out of the restore.
- Only End (Ctrl-X) removes a record, or a close asked to: `--retire` on `ccy --stop` and on
  `ccy-teams shutdown` removes each session's record once it has ended, as End does, and says
  "record removed (retired)". A shutdown still waits for each seat to be free either way: a seat
  is released by its session's end, not by its record.
- A close that cannot read the session records types nothing and fails, since it could not keep
  the record.
- New Go rule `project_record_removed_off_end`: a session record is removed only by End,
  `ccy-sessions forget`, the bus's end of a returned launcher, or a close asked to retire.

## 3.124.632 — container 2.84.613

- The owner's directive: no approval may block a session start. The custom Dockerfile pin and
  the host `cc` claude-config pin are removed, not relaxed. ccy builds `.claude/ccy/Dockerfile`
  as it did before 3.124.126: no `ccy-teams internal checkout-pin dockerfile`, no private copy,
  and no `dockerfile-unapproved` stop. `cc-claude` starts claude with no check, and
  `ccy-sessions restore` no longer refuses a cc record as `claude-config-unapproved`.
- `ccy-teams approve dockerfile` and `ccy-teams approve claude-config` are gone. Approvals
  already recorded for those two kinds are ignored. The mounts, compose and last-launch
  approvals are unchanged in this release.
- The QA rules `project_claude_start_unpinned` (Go) and `host-claude-unpinned` (semgrep) are
  removed with the pin they guarded.

## 3.124.631 — container 2.84.613

- Merged with F44 3.124.630 (container 2.84.592, below), so one image carries both.
- Review fixes to 3.124.612 below. `teamchat questions --digest` checks its thread openers and
  its parts against the team's limits together before it posts anything: a refused digest posts
  no opener, and an opener the send budget has no room for beside the digest is left for the
  next run (its line says the thread opens shortly) instead of failing the digest. A question
  whose opener `ask-human` queued is not given a second one; one whose opener was dropped is.
- The coordinator skill says `teamchat thread Q<n>` marks a question waiting only once no human
  post in its thread is unanswered, and that an answer posted outside the thread is answered with
  `teamchat reply '<id>'`; the member skill no longer promises `ask-human` always prints two
  `sent` records.

## 3.124.630 — container 2.84.592

- F44's 3.124.613 and 3.124.603 (launcher only, image 2.84.580) with Plan 00267 Task 8.1's
  3.124.592 below: everything both carried; the image stays 2.84.592, nothing else changed.

## 3.124.592 — container 2.84.592

- Plan 00267 Task 8.1 (3.124.590 and 3.124.591 below) and F44's 3.124.580 (image 2.84.580) in
  one image: everything both carried, nothing else changed.

## 3.124.591 — container 2.84.591

- Review fixes to 3.124.590: the receipts read keeps its place only once the receipts were
  taken, so a failed hand-over reads them again; `sent` reads once and refuses past its cap; the
  `gap:` line's command parses, and names no window when the gap's start is unknown.

## 3.124.590 — container 2.84.590

- teamchat reads every `/messages` page through one loop, whose page cap is a typed error that
  each reader maps to its own refusal, outcome or gap (Plan 00267 Task 8.1).
- A send left tried at a restart is looked for among this member's own events (a `senders`
  filter), back to its charge: one older than 500 events is no longer posted twice, and a read
  that reaches its cap fails the recovery instead.
- `back` is posted after a disconnect however busy main has been since the member's last notice.
- The receipts of an open send are read on from where the last read stopped, never refused for
  the reports room's size.
- The `gap:` line names the coordinator's window read over the gap's times; a worker is told to
  ask the coordinator.

## 3.124.613 — container 2.84.580

- The host's trusted git remotes (gitx, which the launcher's front is built with) read the
  owner's three forms, org/\*, org/name\* and org/name (#471): org/name with or without .git and
  never org/name-other, org/name\* within one path segment and only for ssh remotes. An https
  trusted remote is org/\* or org/name, scoped by git's own URL match; an https org/name\* line
  is refused (list each https repository, or use org/\*). An older entry ending in / is read as
  org/\*.
- gitx applies the host's own credential-helper resets itself, so one entry never empties the
  logins of another entry of its organisation.
- Built on F44's 3.124.603 (image 2.84.580); the image is unchanged.

## 3.124.612 — container 2.84.612

- Merged with F44 3.124.603 (container 2.84.580, below), so one image carries both.
- A human's answer to a question is never hidden from `teamchat questions`' unanswered posts by
  an agent post that could not have read it. An agent post in a question's thread now answers
  only the post it replies to and those before it: a thread opener queued while the human
  answered, or any post sent late, leaves the answer unanswered and does not mark the question
  waiting. The coordinator's own posts not yet echoed follow the same rule.
- `teamchat questions --digest` never links a question's root: a waiting question whose thread
  holds no post yet (asked before 3.124.610, or whose opener was refused) gets its quiet opener
  first, with its own `sent` record, and its line links to that opener.

## 3.124.611 — container 2.84.611

- Review fixes to 3.124.610 below: a refused thread opener no longer fails `ask-human`, whose
  question is already posted (a retry would ask it twice); it exits 0 with one `sent`. The
  opener's text no longer assumes the question has options.

## 3.124.610 — container 2.84.610

- teamchat's `ask-human` posts a first, quiet post in each question's thread as soon as the
  question is posted, so the thread exists from the start, and `teamchat questions --digest`
  links each question to the newest post in its thread (its root only while the thread is
  empty). Lightning opens the thread view only for a link to a post inside a thread; a link to
  the question itself scrolls to the message (issue 506). The coordinator and member skills say
  so: `ask-human` now prints a second `sent` record, its thread's opener.

## 3.124.603 — container 2.84.580

- F44 3.124.580 (container 2.84.580, below) merged with Plan 00266 Task A.7's 3.124.600-602, so
  one image carries both; nothing else changed.

## 3.124.602 — container 2.84.572

- Host `cc`'s approval digest no longer changes between reads of unchanged files when the
  settings name programs under two or more keys, which would have refused an approved checkout.
- The image is unchanged.

## 3.124.601 — container 2.84.572

- `run.bash`'s issue reporter starts claude through `cc-claude` when it cleans a log.
- A program a setting names by a bare word (`bash stop.sh`, an MCP server's `server.js`) is
  covered too; a checkout whose path holds a space is read right; one import beside many skills
  no longer makes a checkout unapprovable; a refusal that lists no file says why.
- Not covered, by measurement and design: the hooks daemon the hooks run (issue #508), and a
  file changed while claude runs (issue #507).
- The image is unchanged.

## 3.124.600 — container 2.84.572

- Host `cc`'s approval of a checkout (`ccy-teams approve claude-config`, Plan 00266 Task A.7)
  now also covers the programs its settings run from inside the checkout (hooks, the status
  line, MCP servers), everything under `.claude/hooks/`, `rules/`, `agents/`, `commands/` and
  `skills/`, and every CLAUDE.md in a sub-folder (the owner's decision of 3 Dec). Every checkout
  is asked about once more after the deploy.
- A refusal lists the changed files in words (each with what it is) and the one command;
  the approval lists them, shows the changed lines when asked, then asks `[y/N]`.
- Speech-to-text post-processing starts claude through `cc-claude`, in its own folder.
- The image is unchanged.

## 3.124.581 — container 2.84.581

- A stat's error is read before a path is taken for absent, in 49 places of the Go tools (Plan 00266
  decision (b); the rule `project_stat_error_dropped` is now blocking). A path that could not be
  looked at is no longer "not there": `transcript.For` no longer lets `RepairLauncher` take an
  unreadable transcript for an absent one, a restore of a session whose directory could not be
  looked at is refused as `directory-unreadable` (not `directory-gone`), and a failure to look
  at a file is said where it used to be read as a missing one or skipped.
- Its review fixes: a transcript that could not be read is not taken for an absent one by the
  callers of `transcript.For` either (a record marked fresh-if-no-conversation is not started
  fresh, its seat is not freed, and `RepairLauncher` does not take the other launcher's); a kit
  whose `bin` became a file is rebuilt as before; a usage cache entry that could not be looked at
  is said so.

## 3.124.580 — container 2.84.580

- teamchat's Matrix client reads how long ago an account was last active (`last_active_ago`).
  The status record's member rows gain an optional `last_active_ms`, so the lost-seat question
  of `ccy-teams seats add` can say when a seat was last active (Plan 00269 decision 3.1-a).

## 3.124.572 — container 2.84.572

- The coordinator skill's generic rules (3.124.570 and 3.124.571 below, issue 505) and F44's
  3.124.551 (image 2.84.551) in one image: everything both carried, nothing else changed.

## 3.124.571 — container 2.84.571

- Review fixes to 3.124.570 below: the guard sentence of the branch clean-up rule kept, the
  digest's parts not repeating its last line.

## 3.124.570 — container 2.84.570

- The teamchat coordinator skill (and the kit's copy) carries generic coordination rules a
  project layer used to hold: the status digest's timing and parts (decisions waiting, what was
  done, and a last line saying what the human must do), issues and pull requests linked by full
  URL behind a label, and an answer to named options that is one of them or says why none fits.
  To stay within the skill's size cap, wording that restated another rule was shortened: the
  reply rule in section 2 now points at section 3, section 12 points at section 8, and the
  closing "close threads when they are done" in section 6 is left to its Close bullet.

## 3.124.551 — container 2.84.551

- Two or more LXC seats of one team and role placed for one checkout are told apart in words,
  never by seat number (Plan 00269 Task 4.1): at a terminal `teamchat seat handle` and
  `teamchat guest remove --checkout` offer a menu of the seats as the launch chooser shows them
  (role, when it last ran, its conversation's first prompt, and when it was placed); in a pipe
  `--newest` or `--oldest` takes the one placed last or first; with neither and no terminal the
  refusal lists the seats and names both ways. `guest remove` takes `--checkout` (with `--role`,
  `--newest`, `--oldest`) in place of `--key`, which only the host's play gives. The menu marks
  the oldest and newest seat, so it says which word the renewal pipe needs.
- A numbered-line question with no width set draws its heading on one line, as documented; it
  was wrapped two cells wide (`ccy-teams`, the ccy build lock's question, `histclean`).

## 3.124.541 — container 2.84.540

- Plan 00266 Phase B with F44's 3.124.532 (image 2.84.532, Plan 00269 below) in one image.
- A plain host `cc --teams` whose seats have no record starts a new conversation, as before
  3.124.518, even when a session that held the seats recorded one with no cc transcript; only
  the seats' own records answer it. A restore still asks the session records.

## 3.124.540 — container 2.84.540

- Plan 00266 Phase B (3.124.518 and 3.124.519 below) and F44's 3.124.520 (image 2.84.520) in one
  image: everything both carried, nothing else changed.

## 3.124.519 — container 2.84.518

- A restore of a host `cc` session that ran in a directory below its checkout's top, its own
  record gone, is resumed by its seats' records, which are read in the checkout.
- A checkout reached through a link finds a host session's transcript where Claude Code keeps
  it, under the path with its links resolved.

## 3.124.518 — container 2.84.518

Plan 00266 Phase B (3.124.502 and 3.124.503 below, image 2.84.503) together with F44's 3.124.517
(image 2.84.517), which built a host seat's recorded conversation twice (issue 444 there, Task
B.4 here). The two are one now; the image is rebuilt with both.

- A host `cc` seat's record names its launcher (`"launcher":"cc"`) and the directory cc ran in,
  so `SeatRan`, the seat rows, `seats recent`, `seats conversation`, the restore and a plain
  `cc --teams` all read the one record, where host Claude Code keeps that directory's
  transcript. A record the first host records wrote (`"kind":"cc"`) is still read.
- A start of one launcher over seats whose record is the other's is refused as
  `other-launcher`, naming the launch that resumes it; seats whose records name both launchers
  are refused as ambiguous.
- cc-run's end says the conversation the host seats last ran and the launch that resumes it. When
  the record cannot be written the failure is said, and a clean claude exit becomes a failure;
  a failing one keeps claude's own status.

## 3.124.532 — container 2.84.532

- Asking for help is help: `teamchat --help`, `teamchat <verb> --help`, `pingbus-status-line --help`, `ccy-token-usable --help` and every other Go command and verb print their usage on
  stdout and exit 0 before anything is read, run or changed (before, most exited 64, and some
  verbs took `--help` as an operand and acted). `internal/helpcheck` holds every command to it
  (Plan 00269 part (e)).

## 3.124.531 — container 2.84.531

- The LXC renewal pipe quotes the bus's command whole, so ssh keeps sudo's empty prompt word
  (it used to take `teamchat-admin` for the prompt). `seat handle --role` takes coordinator or
  worker, reads every seat's role from the newest roster the seats cache, and treats a cache that
  does not decode as none (Plan 00269 decision 4.1-a part (d) reviews).

## 3.124.530 — container 2.84.530

- The LXC renewal pipe teamchat prints fails fast: a `teamchat seat handle` that fails stops it
  before the bus is asked, and a failed reissue fails the whole pipe (Plan 00269 decision 4.1-a,
  part (d)).
- `teamchat seat handle --role coordinator|worker` chooses among several LXC seats of a team
  placed for one checkout by role, in words; its refusals say the seats' roles, never a seat.

## 3.124.520 — container 2.84.520

- A v2 team's `teamchat_element_teams` entry may name `client`, `lightning_diagnostics` and
  `lightning_look_from` (Plan 00282 Task 1.2), and the two Lightning user units of the teamchat
  Element play are Go text in `internal/teamchat/unitfiles`, judged by the unit gates, instead of
  static files. The declaration reader and the unit package are Go source the pre-commit hook
  counts among the image's sources, so it asks for a bump; no binary in the image imports the
  declaration, element, lightning or unitfiles packages for these, so none changes behaviour.

## 3.124.517 — container 2.84.517

- The Plan 00265 line (3.124.514 to 3.124.516 below) and F44's 3.124.500 and 3.124.501 in one
  image: everything both carried, nothing else changed.

## 3.124.516 — container 2.84.516

- Review fixes to 3.124.515: `ccy-sessions restore` of a `cc --teams ... --fresh` session drops
  `--fresh` instead of refusing the record; cc says it resumes a conversation only once its seats
  are taken; a host seat's link that finds a newer signal past its time no longer tells an older
  one still owed.

## 3.124.515 — container 2.84.515

- teamchat: a host seat's keeper holds an operator signal until its link says the session has
  taken it (the new control message `taken`), and tells it to each link that starts until then,
  so a link that ends with the signal still owed loses nothing.
- cc: a plain `cc --teams <team>` resumes the conversation its seats recorded as a host one run in
  the same directory, and says so; `--fresh` starts a new one; a record it cannot resume is
  refused before any seat is taken, naming `--resume <id>` and `--fresh` (issue 444).

## 3.124.514 — container 2.84.514

- teamchat: an operator signal's time (its warning's minutes, or a withdrawal's ten) is worked
  out in one place, `state.OperatorSignal.UntilMS`, which refuses a signal whose minutes break
  the file's bound (a week) instead of letting minutes times a minute wrap; the keeper and the
  link both use it (rule `project_duration_overflow`).

## 3.124.513 — container 2.84.513

- The Plan 00265 line (3.124.510 to 3.124.512 below) and F44's 3.124.492 in one image:
  everything both carried, nothing else changed.

## 3.124.512 — container 2.84.512

- The review of 3.124.511: a host seat's link tells operator signals in the order given, so a
  withdrawal never arrives before its warning; it states the minutes left, and tells none past
  its time; a withdrawal reaches the host seats even when a project refuses it; the countdown's
  count includes them (Plan 00265 R87).

## 3.124.511 — container 2.84.511

- `ccy-sessions notify` (and the reboot countdown) tells a host `cc --teams` session that is a
  team seat by teamchat: it writes the signal into the seat's control directory, and the seat's
  link delivers it into the session as an OPERATOR SIGNAL, once per signal, a withdrawal too.
  Such a session is named "told by teamchat", no longer "not shown"; a cc session that is no
  seat still is (Plan 00265 R87). The member skill names the new kind.

## 3.124.510 — container 2.84.510

- The Plan 00265 line (3.124.450 to 3.124.459 below) and F44's 3.124.490 and 3.124.491 in one
  image: everything both carried, nothing else changed.

## 3.124.503 — container 2.84.503

- A take whose seat is held by another session, where the session records cannot tell whether
  that session is the taker's earlier name, is refused as held (with the cause) rather than as a
  bare error, so the launchers give its ways on again (Plan 00266 Task B.5 review, finding 4).
  The image's teamchat seat store carries the change.

## 3.124.502 — container 2.84.502

Plan 00266 Phase B (3.124.493 to 3.124.496 below, image 2.84.493) together with F44's 3.124.500
and 3.124.501 (image 2.84.501), which follow this entry. The image is rebuilt with both.

- `ccy-teams seats recent` lists the working directory's checkout's teamchat seats, ccy and cc,
  that last ran there, newest first, in words, and resumes the one picked with its own installed
  launcher, which goes on with its recorded conversation. A seat a session holds is not started
  again: picking it names its re-attach, or its restore when the session is not running (75). It
  is the way back to a host cc seat after a reboot; `ccy-sessions restore`'s refusal of one now
  names it (Plan 00266 Task B.8).
- The project rule `project_seam_commands` flags a program run by the bare name `ccy` or `cc`:
  both are shell aliases, so PATH finds no `ccy` and finds the C compiler for `cc`.

## 3.124.501 — container 2.84.501

F44's.

- The LXC renewal pipe teamchat prints passes `teamchat seat handle` its required `--user`, so
  the pipe runs as printed (Plan 00269 decision 4.1-a review).

## 3.124.500 — container 2.84.500

F44's.

- teamchat's fix texts that give a seat a new credential (a member's status, the health view,
  `teamchat-admin team rotate-ca`) name no handle to type: a podman or host seat is renewed on
  its machine with `ccy-teams seats renew <team>`, an LXC seat on another host by a pipe whose
  handle the new `teamchat seat handle` supplies from the container (Plan 00269 decision 4.1-a).

## 3.124.496 — container 2.84.493

The image is rebuilt: `internal/term`, which its commands build from, gains the shell word of a
home path.

- A take releases a hold by another session of the same checkout and seat only when that
  session's name predates the seat naming of 3.124.55 (a rename). A second launch of a seat no
  longer takes it from a session that is restorable or still starting (Plan 00266 Task B.5,
  review).
- A held seat whose session is neither running nor starting (its hold from before this boot,
  older than 10 minutes, or of no known time) reads "Not running, held by session X: restore
  it", and its way on is the restore alone, with no tmux attach (Tasks B.6 and B.7, review).

## 3.124.495 — container 2.84.492

- A seat taken in the last 10 minutes whose session's keeper is not running yet is shown as
  "Starting up in session X" in the seat chooser and every seat refusal, whose way on says to
  wait rather than start another copy (Plan 00266 Task B.7). The image is unchanged.

## 3.124.494 — container 2.84.492

- A seat refusal's ways on name, for each held seat, the session holding it, the tmux session it
  runs in with the attach a person types (`tmux -L ccy attach-session -t =<session>`), and
  `cd <checkout>` before `ccy-sessions` and its restore (Plan 00266 Task B.6). The image is
  unchanged.

## 3.124.493 — container 2.84.492

- A seat held by a session's own earlier name (a rename, as 3.124.55's session-name change made)
  no longer refuses the renamed launch: once the earlier name's keeper is gone, the take
  releases its holding and goes on (issue #448 defect 2, Plan 00266 Task B.5). The earlier
  name is a record of the same launcher, in the same checkout, naming the same seat; a live
  one keeps the seat. The image's teamchat seat store carries the change.
- `ccy-teams seats sweep` asks the restore's own seat check (`seat-not-declared`,
  `seat-wrong-kind`), so it frees the seat of a record a restore refuses for its seats, and keeps
  it when the seats cannot be judged; a pool seat name that is no seat handle is now an error.

## 3.124.492 — container 2.84.491

- Plan 00266 Phase B's launcher changes (3.124.420 to 3.124.429 below, built on container
  2.84.402) together with F44's 3.124.490 and 3.124.491. The image is F44's 2.84.491.

## 3.124.492 — container 2.84.492

F44's own 3.124.492, made beside Plan 00266 Phase B's entry of the same number above; 3.124.496
(container 2.84.493) carries both.

- teamchat in the image builds every text of `member reissue` from one home, which a verb's help
  now names too (Plan 00269 decision 4.1-a); the words a person reads are unchanged.

## 3.124.491 — container 2.84.491

- `helpers/agent_bus/element.py`, baked into the image, checks a team's `lightning_tripwire`
  after its `lightning_look_from`, as agent-bus-lightning does (Plan 00268 Task 1.8). The image
  never runs that check: no change in what the image does.

## 3.124.490 — container 2.84.490

- `internal/systemd`, which the image's Go commands are built with, gains
  `SetUserScopeMemory` (`systemctl --user set-property --runtime`) for the Lightning memory
  tripwire on the desktop (Plan 00268 Task 1.8). Nothing in the image calls it: no change in
  what the image does.

## 3.124.459 — container 2.84.459

- When main holds more since a member's previous run than the read's page cap, its take
  re-sends an attempted goodbye by its recorded transaction and says so, rather than retrying
  the take for ever; no `back` is posted then, said too; `sent` names the receipts read's page
  cap with what to do, rather than an internal error (Plan 00265 R94 review).

## 3.124.458 — container 2.84.458

- teamchat's read of the receipts to a member's sends, and its read of a member's latest
  lifecycle notice, refuse when they reach their page cap with every event still inside the
  bound, naming the cap and what they read, instead of answering a part as the whole; a
  `disconnected` notice is then not posted (Plan 00265 R94).

## 3.124.457 — container 2.84.457

- The questions room's backward build, which has no page bound, refuses a page whose end token
  is the one it was read from, so a server that does not move cannot hold it in a loop (Plan
  00265 R94 review).

## 3.124.456 — container 2.84.456

- teamchat's reads of a room's history end only on a page with no end token: an empty page
  with one is read past, so the receipts a member reads, a sync gap's fill, the questions
  build, a send's recovery and the lifecycle notice scan no longer stop short on it (Plan 00265
  R94; rule `project_empty_page_end`).

## 3.124.455 — container 2.84.455

- `teamchat history --since`: a page never ends inside a millisecond, so paging by
  `next_since_ms` repeats and skips nothing; the `window` record counts in `left_out` the events
  in the window that do not read as their sender's; an event with no `origin_server_ts` is an
  error, and an empty page with an end token is read past (Plan 00265 R81 review).

## 3.124.454 — container 2.84.454

- `teamchat history --since <time> [--until <time>]` is the coordinator's read of its team's
  room by time window (Plan 00265 R81): RFC 3339 or Unix milliseconds, every message in the
  window read back page by page (to 20,000 events back; a window past that is refused, naming
  the bound), the oldest `--limit` (100, at most 1000) given, then a `window` record whose
  `next_since_ms` starts the next page. A worker is refused by role and keeps the latest read.
- `teamchat history --shape` gives each event of any type, state events included, as a `shape`
  record without its body: type, time, sender and role, relation and target, and content size.

## 3.124.453 — container 2.84.452

- A host seat's record names the directory claude ran in with its links resolved, and only one in
  the checkout is read or written; a ccy launch over a host seat's record refuses it, naming
  `cc --teams`.

## 3.124.452 — container 2.84.452

- `ccy-teams seats forget <team> [--allow-known-team <team>]` takes the free teamchat pool
  seats of a retired team out of the working directory's checkout (Plan 00265 R75): each goes to
  the pool quarantine with its credential unlinked, no server is contacted, and the choosers stop
  offering the team. A held seat is kept and named (75); a team this machine still knows is
  refused as for `seats abandon` (78) unless the override repeats it. Which teams to forget is
  the owner's call. `seats abandon`'s known-team refusal now ends "If the team is gone for
  good, repeat with --allow-known-team <team>" (it said "If its server will never answer again").

## 3.124.451 — container 2.84.402

- A teamchat seat's end writes the status ccy-teams was given to the checkout's
  `.claude/ccy/pingbus/disconnect.log` (`ccy-teams is told the session ended with status N`), so
  a session whose container was stopped from outside (143 or 137, as at a shutdown) can be told
  from one that ended (Plan 00265 R89).

## 3.124.450 — container 2.84.402

- A host `cc --teams` session's end records the conversation it ended in for its seats
  (issue 444), as a host record naming the directory claude ran in, in the checkout's
  `.claude/ccy/seat-conversations/`. The seat rows, `ccy --teams`' pick and
  `ccy-sessions restore`'s seat pass read that transcript from the host's Claude home, so a host
  seat shows when it last ran and its first prompt instead of never having run. A ccy seat's
  record is unchanged. Going back below 3.124.450 makes a checkout holding a host record refuse
  that seat's record until it is rewritten.
  `cc` does not yet resume the recorded conversation by itself.

## 3.124.429 — container 2.84.402

- `ccy-teams seats conversation <team>` with no seat record (a session killed before its end
  wrote one) asks the session records under both launchers instead of assuming ccy: it takes the
  one that names a conversation, refuses when both do, and gives the ways on for each launcher it
  could not tell apart (Plan 00266 Phase B review).
- `docs/ccy.md` says `seat-not-declared` also covers seats that could not be judged, and
  `docs/agent-bus.md` gives cc-run's exit status.

## 3.124.428 — container 2.84.402

- `ccy-sessions restore`, `--check` and `declare` start a teamchat record only on seats its
  checkout's pool declares, of the record's kind (podman for ccy, host for cc): `seat-not-declared`
  and `seat-wrong-kind`, each naming the seat and the add of a seat of the right kind (Plan 00266
  Task B.2).

## 3.124.427 — container 2.84.402

- Plan 00266 Phase B review findings:
  - `ccy-teams seats sweep` frees a stranded seat whose record a restore refuses as
    `checkout-refused` or `token-not-a-name`, judged by the same code as `ccy-sessions restore`
    (`registry.CheckoutRefusal`, `registry.TokenNameRefusal`); a checkout that cannot be judged
    now keeps the seat.
  - A record marked fresh-if-no-conversation whose seats ran the other launcher (ccy or cc) is
    refused, never started fresh over their conversation.
  - `ccy-teams seats conversation <team>` answers for a host cc seat by its cc record and names
    `cc --teams` in its ways on; `--set` on seats with no record yet takes the launcher whose
    transcript holds the conversation (refused when both do). Rule
    `project_transcript_launcher` now also flags a constant launcher inside
    `internal/conversation`.
  - `cc-run` exits with claude's own status; a seat-record sync or end that fails is said on
    stderr, and fails a run whose claude exited 0.
  - A restore's `--token` lookup no longer treats a value with a slash as a file.

## 3.124.426 — container 2.84.402

- `ccy-sessions restore` judges a record's checkout where its path resolves (Plan 00266 Task
  B.2, review fix): a link higher up the path no longer carries a record to the home directory,
  a directory under a HOME that is itself a git repository is not a checkout, and a restore with
  HOME unset refuses rather than passing the record unjudged.

## 3.124.425 — container 2.84.402

- The seat sweep frees a seat only on a refusal that stays until a person acts (Plan 00266
  Task B.4, review fixes): the record's directory is not there, its prefix names no launcher, it
  holds words a restore never replays, or the start decision refuses it for good. A record or
  directory that could not be read now keeps the seat and is said, instead of freeing it.
- `docs/ccy.md` lists the restore's `checkout-refused`, `token-not-a-name` and
  `claude-config-unapproved` reasons.

## 3.124.424 — container 2.84.402

- `ccy-sessions restore`, `restore --check` and `declare` start a record only in a checkout
  (Plan 00266 Task B.2): its directory must be in a git work tree, not a symbolic link, and not
  the home directory or above it (`checkout-refused`), and its `--token` must be a token's name
  in the pool, never a path (`token-not-a-name`). Each refusal says how to put it right.

## 3.124.423 — container 2.84.402

- The per-minute seat sweep (`ccy-teams seats sweep`) frees a seat whose session can never come
  back to it (issue #448, Plan 00266 Task B.4): its hold predates this boot, its keeper is not
  running, and a restore's start decision refuses its record. The sweep's line says why. A
  session still starting this boot, one running now, and one a restore would start keep their
  seats.
- The boot time (`btime` of `/proc/stat`) has one reader (`internal/boottime`), which
  `ccy-sessions set-going`, `ccy --build-lock` and the sweep share.

## 3.124.422 — container 2.84.402

- A host `cc --teams` seat's record restores (issue #448, Plan 00266 Tasks B.1 and B.4): a seat
  record now names the launcher that ran the seat (`"launcher":"cc"`; a ccy record is written as
  before), host cc's end writes its seats' records as cc's (a reboot's end included), and a cc
  restore with no record of its own resumes by them, its transcript looked for under Claude's
  home. A start of one launcher never resumes the other's conversation and says which to run.
  `ccy-teams seats conversation --set` keeps the seats' launcher.
- A host cc record whose checkout's CLAUDE.md files, hook settings or MCP list are not approved
  is refused by `ccy-sessions restore` and `--check` as `claude-config-unapproved`, naming
  `ccy-teams approve claude-config <checkout>`, instead of starting a pane that stops there.
- Rule `project_transcript_launcher`. The image is unchanged.

## 3.124.421 — container 2.84.402

- The review of 3.124.420: `ccy-teams approve claude-config` shows every changed line (only a
  refusal's diff is cut short), the CLAUDE.md and CLAUDE.local.md files above the checkout are
  covered too, an import after a Unicode space or with an escaped space is followed, and prose
  `@words` naming no file no longer make a checkout unapprovable. The image is unchanged.

## 3.124.420 — container 2.84.402

- Host `cc` starts claude only when the checkout's hook settings (`.claude/settings.json`,
  `.claude/settings.local.json`), `.mcp.json` and CLAUDE.md files (with their `@` imports) are
  the content a person approved (Plan 00266 Task A.7, issue #445). Otherwise it refuses before
  claude starts, prints what changed since the approval, and names
  `ccy-teams approve claude-config <checkout>`. A checkout with none of these files starts as
  before. The image is unchanged.
- Upgrading: the first `cc` in each checkout that has these files refuses until it is approved,
  a `cc --teams` seat's restore after a reboot included.

## 3.124.402 — container 2.84.402

- teamchat in the image fixes the review of 3.124.401: the part of a refused batch that was
  written keeps the slots of only the items it left pending, not of the drops it wrote (those
  are judged again, and would take their slot twice), and a limit window kept for the member's
  life no longer grows a list of its slots.
- Upgrading: an `ack` recorded before 3.124.401 and read again after a restart is told
  `recorded` once more (a duplicate receipt, never a lost one). Going back below 3.124.401 can
  leave a seat's store unreadable once it holds a recorded answer, as an older teamchat refuses
  the new `recorded` list (the open question of issue #24).

## 3.124.401 — container 2.84.401

- F44 (3.124.400 below) merged with the Plan 00267 residual fixes, whose own branch number
  (3.124.400) was taken by F44 meanwhile.
- teamchat in the image fixes three residuals of the Plan 00267 duplicate-line fixes: `recv`
  hands no item before the slot it is held to, as no delivery does; the part of a refused batch
  that was written keeps the receive-rate and delivery-budget slots it took, so the rest is not
  booked into the same slots; and a `recorded` receipt is deduped by the answer's own event (a
  new `recorded` list in the seat store, omitted when empty), so a second answer from the same
  addressee gets its receipt and a late answer read again is not told twice.

## 3.124.400 — container 2.84.400

- The Matrix client list `src-go/internal/matrixclients/clients.json` is its own source of
  truth (Plan 00282 Task 1.2): no test holds it byte-equal to the v1 pingbus copy. A comment
  change in the image's Go source; the image is rebuilt.

## 3.124.391 — container 2.84.391

- F44 (3.124.390 below) merged with the Plan 00267 duplicate-line fixes, whose own branch
  numbers (3.124.370 to 3.124.377) never reached F44; the entry below is theirs.
- teamchat in the image fixes the findings of the Plan 00267 duplicate-line check: a delivery
  never carries an item held to a later slot, and a redaction leaves an item the session was
  handed or that was declared missing. A `recorded` receipt already posted is not owed again
  after a restart, and an unproven ping whose bounce is refused waits for its next forge check
  instead of spending one per look. A full agent share of pending no longer stalls the sync on
  an item that is not held (it is dropped `rate`, and bounced when its sender is owed one), and
  an answer so dropped no longer settles its ping. An answer found stale when it is checked
  again (held for its forge check, or restored) is recorded against its ping, and its sender
  told `recorded`, instead of vanishing. The receive flood limit and the delivery budget hold
  an agent's event at most an hour, and a ping awaiting an answer no later than its deadline;
  past that it is dropped and bounced (`rate`, or `expired`). A batch owing more receipts
  than the receipt queue holds (a flood read back after a gap) is no longer refused whole on
  every fetch: the part that fits is written, and the rest follows as the queue drains. An
  event already dropped and bounced is never delivered when read again, and an item kept for
  a retry is not fetched again on every `recv`.

## 3.124.390 — container 2.84.390

- `teamchat status` (Plan 00282 Task 2.10): a team record carries a `problems` list, each with
  what is wrong and the fix, for a team stopped on a bad bundle and for a missing `gh` login
  on a forge check. Before, the first reached only `status.json` and the keeper report, and the
  second only the link log.
- The teamchat member skill (Plan 00282 Task 2.9) carries three things the v1 skill had and v2
  lacked: pings first with the plain-text line protocol between agents, a report at every
  checkpoint in a short house style, and a pointer to `teamchat history` (a record of past work,
  never a new request) for a session taking over a seat. Other wording is tightened to stay under the 8192-byte cap. The image is rebuilt.

## 3.124.350 — container 2.84.350

- F44 merged into the v2-smoke landing, with Plan 00269's seat add (3.124.275 to 3.124.310 below). The copy of Plan 00267 Phases 2-4 that F44 carried
  (3.124.290 to 3.124.296 below) is superseded by the v2-smoke implementation of Plan 00267,
  which is the teamchat in this launcher and image; the entries below are kept as history.

## 3.124.321 — container 2.84.321

- The teamchat member and coordinator skills fit their size limits again: the coordinator's
  "Status digests to the human" section, which the merge held twice, is one section, with the
  `teamchat permalink` line. Finding the repository a directory is in stops at
  `GIT_CEILING_DIRECTORIES`, as git does, and the check of a checkout's git directory no longer
  fails when a git running beside it removes a temporary entry.

## 3.124.320 — container 2.84.320

- The v2-smoke line (Plans 00265 and 00266) merged onto F44: every change listed below under
  either line's versions is in one launcher and one image. Run by its source path, the launcher
  refuses each flag the Go front answers, the checkout-file flags as well as the launch-config,
  network, Claude Code version and token-usage ones. A new team's Lightning settings start with
  Enter inserting a newline and the spaces rail hidden; a team that takes another team's look
  takes that team's values for both.

## 3.124.310 — container 2.84.310

- The landing of 3.124.280 (Plan 00269) with 3.124.266 and 3.124.296 (F44); no change of its own. The
  image carries both sides' changes, so it is rebuilt.

## 3.124.280 — container 2.84.280

- The landing of 3.124.275 (Plan 00269) and 3.124.263 (F44) together; no change of its own. The
  image carries both sides' changes, so it is rebuilt.

## 3.124.275 — container 2.84.275

- The landing of 3.124.201 (Plan 00269) and 3.124.260 (F44) together; no change of its own. The
  image carries both sides' changes, so it is rebuilt.

## 3.124.296 — container 2.84.296

- teamchat in the image leaves an item the session may already have read (handed to `recv`, or
  in a delivery watched as missed) to its ack or late find when the admin redacts it, instead
  of bouncing it `redacted`; a restored item its second judgement ignores as already seen or
  not addressed bounces nothing, instead of `stale` (Plan 00267 Phase 4 review).

## 3.124.295 — container 2.84.295

- teamchat in the image tells an agent sender, with a `held` receipt in the reports room, why
  its item waits once it has gone five minutes unproven: its limit, its forge recheck, missing
  from the transcript, or a session not taking deliveries (`absent`); once per reason, sent
  again only when the reason changes (Plan 00267 Task 4.1b).
- teamchat in the image owes the sender of an ack, or of a stale answer, that it records and
  does not show a `recorded` receipt (Plan 00267 Task 4.1d).

## 3.124.294 — container 2.84.294

- teamchat in the image owes an agent sender a `delivered` receipt when its item is proven in
  the session's transcript (also at a late find) or acknowledged after `recv`, queued in the
  same store write and posted in the reports room. A delivery or `recv` hand-out waits while
  the receipt queue lacks room for the receipts its items will owe, and a bounce never takes
  that room, so no receipt is lost (Plan 00267 Task 4.1).
- teamchat in the image keeps an item lost after it was judged deliverable (the admin redacted
  it, it would not render, or it failed its second judgement when read again) in the drop
  ledger, its sender bounced `redacted`, `render`, `gone` or the verdict's reason, instead of
  removing it with only a log line (Plan 00267 Task 4.1).

## 3.124.293 — container 2.84.293

- teamchat in the image drops a ping held for a forge recheck that went stale while held (an
  answer the recheck would only record) into the drop ledger, `stale`, and bounces its sender,
  instead of removing it with no trace (Plan 00267 Task 3.2 review).

## 3.124.292 — container 2.84.292

- teamchat in the image holds a referenced ping whose forge check answers transiently
  (`unresolved`, `forge-rate`, a forge that is down or has no login) instead of dropping it,
  and asks the forge again after the ping's age (at least 30 s, at most 10 min), until an hour
  from its send or, for a verb that waits for an answer, its answer deadline. Proven, it is
  delivered (marked late when held past its age); disproved, or still unsure at the deadline,
  it is dropped into the ledger and its sender bounced with the reason (Plan 00267 Task 3.2).
  A held item is never shown, by a delivery or `recv`, before the forge proves it.
- teamchat in the image no longer delivers an item that the flood limit or the delivery budget
  holds to a later time early, beside another item of its team that falls due first.
- A restored item fetched again after a restart is judged as replayed history: one held past
  its age is delivered marked late instead of dropped `stale`.

## 3.124.291 — container 2.84.291

- teamchat in the image no longer stalls for ever on one batch that owes more bounces than its
  receipt queue can hold (a gap fill reads up to 2000 events at once): once the queue is empty
  the batch is written, the bounces that fit are queued first for the judged drops (an expired
  ping before a rate overflow), and each bounce past the queue's room is withheld and named in
  the link log; its drop owes none, and the ledger keeps the newest 256 of those (Plan 00267
  Phase 3 review). A batch meeting a queue that still holds receipts waits for it to drain, as
  before.

## 3.124.290 — container 2.84.290

- The landing of F44's 3.124.263 into Plan 00267's Phase 3 work; no change of its own. The
  image carries both sides' changes, so it is rebuilt.

## 3.124.270 — container 2.84.270

- teamchat in the image bounds the Phase 3 holds (Plan 00267 Phase 3 review): a limit holds an
  item at most one hour, and a ping whose verb waits for an answer no later than its deadline;
  past that the item is dropped (`rate`, or `expired` for the ping) and its sender bounced. A
  full pending share drops an item that owes no bounce (an admin's notice, one carrying a
  receipt) with bounce `none` instead of stalling the sync; an answer so dropped leaves its ping
  to time out, and the `held back:` count leaves it out.

## 3.124.265 — container 2.84.265

- teamchat in the image carries Plan 00267 Phase 3, first part: the flood limit and the
  delivery budget hold an agent's item and deliver it later instead of dropping it, and a full
  pending list bounces a held item `rate` instead of losing it. An item read again from history
  after its age limit is delivered marked `late:`. A ping whose answer is no longer awaited
  bounces `expired`.

## 3.124.250 — container 2.84.250

- teamchat in the image carries Plan 00267 Phase 2: a drop addressed to this member is kept in
  the store's drop ledger with its bounce, which is posted as a `teamchat.receipt` in the
  reports room and never dropped; a delivery waits while the read receipt queue lacks room, so
  no read receipt is lost.

## 3.124.266 — container 2.84.263

- `ccy-sessions wind-down --team TEAM` leaves out the session it runs in (found from its tmux
  pane), since that session's turn is waiting for the command; and the `wind-down` and
  `shut-down` verbs' authority sentence tells a machine's host seat to run it once the team's
  other seats there have answered. Its `--help` lists `--team`. `shut-down` still only winds down:
  ending the sessions waits on the owner's decision about the restore record (Plan 00283). The
  image is rebuilt with the skills and sentence; `ccy-sessions` is rebuilt too.

## 3.124.265 — container 2.84.262

- The teamchat member skill tells a seat what a `wind-down` or `shut-down` ping asks and how to
  answer it, and the coordinator skill carries the procedure for sending one (Plan 00283). The
  verbs' authority sentence now says an answer takes the commit the seat's work is pushed at as its
  reference, which `done` and `blocked` require. The image is rebuilt with the skills.

## 3.124.264 — container 2.84.261

- teamchat knows two more closed verbs, `wind-down` and `shut-down` (coordinator-only, no
  reference, an answer expected, like `halt`), a new limit `wind_down_ack_timeout_s` (default 1800,
  60 to 7200) that is their deadline, and a fixed authority sentence for each that names the
  tidy-up checklist (Plan 00283). The image is rebuilt once so every seat's teamchat accepts them.
  The coordinator sends them with `teamchat ping wind-down --to ...`; the team-wide command that
  also compacts each machine's seats comes with later changes.

## 3.124.201 — container 2.84.102

- A `ccy --teams <team>` or `cc --teams <team>` launch naming a team declared `served_by` takes it
  as a teamchat team (Plan 00269). With no seat of it in the checkout, the launch asks "Fetch a
  seat" or "Cancel" before fetching one from the serving host; with no terminal it refuses (78)
  naming `ccy-teams seats add <team>`. It no longer opens the New agent team wizard for such a
  team. `ccy-teams seats add` issues over the route itself.

## 3.124.200 — container 2.84.102

- A `teamchat_teams` entry may declare a team served on another machine: `served_by`, an ssh
  host alias, beside `team` and `state` only (Plan 00269). ccy-teams' team lifecycle reads it as
  a team whose seats can be taken there; the teamchat play installs nothing for it; the
  private-name guard pins the alias. The number leaves room for the lines in flight.

## 3.124.263 — container 2.84.260

- A restore runs a ccy session supervised where its record says `--supervise`, else where its
  checkout ships the supervisor (3.124.99), and `registry.Supervised` alone holds that rule: the
  restore manifest's `supervised=` and `ccy-teams restart`'s in-place check follow it, so a session
  in a checkout with no supervisor is no longer taken for a supervised one and its restart is
  refused in words that name the cause. A checkout where `.claude` or `.claude/ccy` is a file ships
  no supervisor; a checkout that is itself no directory stays an error. A restore keeps a session
  that already runs even when its checkout cannot be looked in (its `supervised=` is no, and a note
  says why). The bash `ccy_registry_supervised`, which only its parity checks called, is removed
  (lts-agentic-ccy#64). The image is unchanged.

## 3.124.261 — container 2.84.260

- `ccy-teams` shows a teamchat (v2) team on a machine that runs only some of its seats: the team
  and its seats are read from the ccy session records (lts-agentic-ccy#65). A v1-only verb
  (`restart`, `wind-down`) given such a team gives the v2 refusal, which names what reaches it
  (`ccy-teams shutdown <team>` and `ccy-sessions wind-down`). `ccy-teams --list` and `--graph` now
  read the sessions on a machine with no team at all. The image is unchanged.

## 3.124.260 (F44) — container 2.84.260

- The coordinator skill says a status request asked inside a thread is answered with that
  thread's topic only, never a roll-up of the whole team (Plan 00281).

## 3.124.212 (F44) — container 2.84.210

- The F44 landing of 3.124.211 and 3.124.97 together; no change of its own. The image
  carries both sides' changes, so it is rebuilt.

## 3.124.211 (F44) — container 2.84.104

- The F44 landing of 3.124.210 and 3.124.99 together; no change of its own.

## 3.124.210 (F44) — container 2.84.102

- The F44 landing of 3.124.98 and 3.124.96 together; no change of its own.

## 3.124.98 (F44) — container 2.84.102

- Run by its source path (not through the Go front), the bash launcher's sibling
  `claude-yolo` is the launcher itself, so each question it asks the front starts the same
  launch again; a front flag it did not refuse would chain without end, a fork chain that fills
  a container's memory. The launcher now refuses to run at all when its sibling `claude-yolo` is
  itself, and its refusal of a front flag, run that way, says how to run ccy instead of
  "without CCY_LEGACY". `--token-usage` joins that refusal, so it no longer names the
  installed path whichever launcher was run (issue #478).

## 3.124.96 — container 2.84.102

- ccy-sessions: the picker shows each session as a card of one fact a line (its name; attach
  state, CPU and directory; each team it is in and its role there, `team-x: coordinator`;
  network, token and SSH key), wrapped to the window, so nothing is cut with fzf's `··` however
  long the name or narrow the terminal. The help lines, a session's menu and the End, Close and
  Take over questions wrap the same way (#485). The teams come from the shared running-session
  lookup `ccy-teams session list` reads (an agent-bus session's membership, a teamchat session's
  desired.json, the newer where both are left, none for a launch without the bus), so both show
  the same teams and roles. They are not read from the file `teamchat status` reads: that lives
  in the container's private `/tmp`, which the host cannot read. No image change.

## 3.124.99 — container 2.84.104

- A restore (`ccy-sessions restore`, `ccy-teams restart`) adds `--supervise` to a ccy session
  only when its checkout ships the supervisor (`.claude/ccy/claude-supervise.py`, deployed by
  the hooks daemon). A checkout without one is started unsupervised, as a plain launch there
  runs, instead of failing at start with "No such file" (lts-agentic-ccy#63). A recorded
  `--supervise` or `--no-supervise` is replayed as recorded.
- `--supervise` (or a wrapper running the supervisor) in a checkout without the supervisor is
  refused before the session starts, naming the missing file, that it comes with the hooks
  daemon, and that launching without `--supervise` is the other fix.

## 3.124.97 — container 2.84.103

- The image carries `helpers/agent_bus/element.py` with the new `lightning_look_from` key of an
  `agent_bus_element_teams` entry (Plan 00276: a new team's Lightning seeded with another team's
  look). A ccy session does not use it; the rebuild only keeps the image's copy current.

## 3.124.93 — container 2.84.102

- The coordinator skill takes the review of the team whose practice it distils (Plan 00281):
  agents clean up branches themselves (a no-value branch deleted, logged and listed); work is run
  by a seat, not the human; every issue tracked; handover contents; several messages in one
  reply; a seat that cannot read a repository briefed in plain text; a state-changing script
  reviewed before a human runs it; no second start of a seat; digests in three parts; the
  coordinator's model checked at launch.

## 3.124.92 — container 2.84.101

- The coordinator skill gains the procedures another team's coordinator proved in the field
  (Plan 00281): never send the human an unchecked cause; where the answer to an un-numbered
  top-level post lands and how it is tracked; what `ping fetch` accepts (a commit reached from
  the default branch, or the branch named with `--branch`); a seat's limits known before
  dispatch; every command handed to a human names its checkout; acting on a peer's relay is not
  forwarding it; a timed-out wait is re-armed, never polled; right-sizing and stopping doom
  loops; one short thread per piece of work, and threads closed when done; standing rules
  recorded in the same turn; branch hygiene.

## 3.124.91 — container 2.84.100

- teamchat: `questions --digest` checks every part's limits (the hour's reports, the duplicate
  window and the send rate) before it posts the first, so a digest a limit would refuse in part
  is refused whole (10 body past `send_burst`, 14 rate with the wait in seconds); each line's
  link sits behind the words "open thread", so no ids show. The coordinator skill says how to
  encode a hand-built link and to put it behind words (Plan 00271 review fixes).

## 3.124.90 — container 2.84.99

- teamchat: `questions --digest` links each question waiting on a human to its thread
  (`https://matrix.to/#/<questions room>/<question>?via=<server>`), in the coordinator skill's
  shape: a bold headline, one ❓ line per question, and what the human does last. A digest too
  long for one report goes as numbered parts ("1/3") split between lines, never cut; nothing beyond
  each question's headline is posted. A digest the hour's report allowance cannot take whole is
  refused before any part is posted (Plan 00271 Phase 2, issue #450). `help questions`, the
  teamchat skill and the coordinator skill say so.

## 3.124.89 — container 2.84.98

- `teamchat status` prints each room's id (`room_id`, null for a room the team does not have)
  and the team's server name (`server`) in its `room` records (issue #450), so a coordinator
  builds a link to any message without a human copying the room's link.

## 3.124.88 — container 2.84.97

- The coordinator skill gains "Status digests to the human" (issue #450): a coordinator posts a
  short report to the reports room on demand and at least once a day while anything waits on a
  human, one line per item with a link that opens its thread or message, split into numbered
  parts when it is over the size limit, and every line checked or labelled unchecked.

## 3.124.87 — container 2.84.96

- The image's teamchat rebuilds a coordinator's question register whole (Plan 00273). A
  container recreated empties the seat's store, and the register is built again from the
  questions room. On Tuwunel that rebuild skipped an event where its backward and forward
  reads met, and one lost question lost every question numbered after it, with the human
  posts of their threads listed as unattached. The rebuild now fetches that event and starts
  at the room's live end, and the test fake reads pagination tokens as Tuwunel does. A
  coordinator whose register lost questions gets them back, with their numbers, states and
  threads, when its container is next recreated.

## 3.124.86 — container 2.84.95

- The image's pingbus status line is built from `widthtable.go` without its generated-code
  header, so the linters check it like any other file (the go-qa record's one exception, past
  its review date, is removed), and its tables are formatted one span per line. Its behaviour is
  unchanged; the image is rebuilt once.

## 3.124.255 — container 2.84.141

- A session started on ccy's base image because the project's Dockerfile failed to build, and
  launched with teams, is told in its diagnostic first prompt that it runs without the
  project's tools and must tell its coordinator so (`teamchat say --to-coordinator`) before it
  takes any work. A team launch with `--disable-custom-docker` in a checkout that has a project
  Dockerfile gets the same paragraph as its first prompt. The prompt is built by
  `lib/build-failure-prompt.bash`, tested by `scripts/test-ccy-build-failure-prompt.bash`
  (Plan 00265 R25).

## 3.124.230 — container 2.84.141

- gitx (Plan 00266 review 5, owner question 3, third review): https fetches keep no cookie jar a
  checkout names (`http.cookieFile` empty and `http.saveCookies` false unless the host's own
  config sets them; a checkout's URL-scoped one refuses the fetch), an inherited
  `GIT_CONFIG_PARAMETERS` (which git ranks above the hardening's own command-scope values) is
  removed from every git's environment, and with no `/etc/git-trusted-remotes` a failed fetch
  names the file and `play-git-configure-and-tools.yml`.

## 3.124.213 — container 2.84.141

- gitx (Plan 00266 review 5, owner question 3, re-review): a checkout's `remote.<name>.proxy`,
  which git ranks above `http.proxy`, no longer routes https: `remote.origin.proxy` is pinned
  to the host's own `http.proxy` (or none), and any other remote's proxy refuses the fetch.

## 3.124.202 — container 2.84.141

- gitx (Plan 00266 review 5, the trusted-remotes review): the ssh gate judges where ssh really
  connects, after the ssh command's own `-p`, `-l` and `-o HostName`/`Port`/`User` (a
  checkout's per-account `core.sshCommand` could send a trusted path to another host);
  `ssh.github.com` on 443 counts as `github.com`. https runs with TLS verified, no proxy and no
  address override unless the host's own config sets them; a checkout's own URL-scoped
  `http.*` verification, proxy or resolve setting, or its own CA, refuses the fetch, and
  `GIT_SSL_NO_VERIFY`, `GIT_SSL_CAINFO`, `GIT_SSL_CAPATH`, `GIT_CURL_VERBOSE` and
  `GIT_TRACE_CURL` are removed. A bad `/etc/git-trusted-remotes` no longer fails every verb:
  it trusts only this repository's own remote and every failed fetch names it, and verbs that
  reach no remote (the prompt's status) never read it. The play derives the default list from
  `github_accounts`.

## 3.124.172 — container 2.84.141

- gitx (Plan 00266 review 5, owner question 3, #471): every git the host's tooling runs reaches
  a remote with the host's logins only when that remote is in `/etc/git-trusted-remotes`
  (`play-git-configure-and-tools.yml`, `git_trusted_remotes`) or is this repository's own ssh
  remote. ssh runs behind a gate on the host, port and path git asks for; the host's credential
  helpers are named only for trusted https URLs. A checkout's own config, which a container can
  write, cannot add to the list. The shell prompt's fetch is bounded.

## 3.124.171 — container 2.84.141

- The launcher is back under its bash-limits record, which 3.124.167-168 (issue #478) had
  passed: the version-bump warning and the `--headless` without `--prompt` usage are each one
  `printf`, with the same output byte for byte.

## 3.124.170 — container 2.84.141

- `--checkout-file`, `--checkout-files` and `--env-local-copy`, which the launcher refuses as
  the Go front's own flags since 3.124.167, are in the session registry's drop list (bash and
  Go), so every flag the launcher parses has a replay decision (issue #478).
- `scripts/test-ccy-teams.bash` runs the launcher as `play-claude-yolo.yml` installs it, the Go
  front as `claude-yolo` and the launcher beside it as `claude-yolo.bash`, under a timeout. By
  its source path the launcher asks itself, which since 3.124.121 started a fork chain and
  since 3.124.167 is refused.

## 3.124.169 — container 2.84.141

- `teamchat permalink '<id>'` prints the `matrix.to` link of a message the member holds a
  record of (delivered to it, pending or dropped; a say or ping it sent to an agent; a
  question or folded human post in the coordinator's index), in that record's room, with the
  team's server as `via` and encoded as the digest's links. Anything else is refused with the
  way to build the link by hand. The teamchat and coordinator skills teach it (Plan 00271
  Task 2.6).

## 3.124.168 — container 2.84.140

- Run by its source path, the refusal of a flag the Go front answers says how to run ccy
  (through the front, or laid out as `play-claude-yolo.yml` installs it) instead of "without
  `CCY_LEGACY`", which was the wrong advice there (issue #478 review).

## 3.124.167 — container 2.84.140

- Run by its source path (not through the Go front), the bash launcher asked itself the
  questions meant for the front, and `--checkout-files`, `--checkout-file` and
  `--env-local-copy` started the same launch again, without end: a fork chain that filled a
  container's memory. The launcher now refuses those flags, as it refuses the front's others, and
  refuses to run at all when its sibling `claude-yolo` is itself, saying how to run ccy instead
  (issue #478).

## 3.124.166 — container 2.84.140

- The container version moves with 3.124.165's `internal/term` change, which the image's Go
  commands are built from; 3.124.165 was committed without it.

## 3.124.165 — container 2.84.139

- `term.PassThrough` keeps a child's own exit code as the tool's, for the commands whose spec
  says so: the shell prompt's git (`git-prompt-git`) and vmtest's `member-ssh` and `verify`. The
  rule `project_child_exit` allows it only there (issue #471 question 2). A value no process can
  exit with is now exit 1 there.

## 3.124.164 — container 2.84.139

- The shell prompt's git (`git-prompt-git`) answers `rev-parse --git-dir` and `--git-common-dir`
  from the repository it found and pinned, without the pin's trailing `/.`; the rule
  `project_git_unhardened` tells that query from git's own `--git-dir` option (Plan 00266 review
  5, issue #471 1a).

## 3.124.163 — container 2.84.139

- teamchat: once a promoted coordinator's questions index is ready, the next prompt (or
  SessionStart) says so once and names `teamchat questions --team <t>` for the human posts the
  handover did not deliver; the coordinator skill's Handover section says to run it first after a
  promotion (Plan 00265 R93, Plan 00209 OW4).

## 3.124.162 — container 2.84.138

- teamchat: a membership notice that makes a session its team's coordinator also says that
  human posts made in the questions room while the coordinator changed are not delivered to it,
  and to run `teamchat questions --team <t>` to see them (Plan 00265 R93, Plan 00209 OW4).

## 3.124.161 — container 2.84.137

- teamchat: `questions --digest` checks every part's limits (the hour's reports, the duplicate
  window and the send rate) before it posts the first, so a digest a limit would refuse in part
  is refused whole (10 body past `send_burst`, 14 rate with the wait in seconds); each line's
  link sits behind the words "open thread", so no ids show. The coordinator skill says how to
  encode a hand-built link and to put it behind words (Plan 00271 review fixes).

## 3.124.160 — container 2.84.136

- teamchat: a membership notice that makes a running session its team's coordinator says to
  load the `teamchat:coordinator` skill, its procedure, as the SessionStart frame does at
  launch (Plan 00265 R8, R44's U6).

## 3.124.159 — container 2.84.135

- teamchat: a send's forge refusal (exit 13, `provenance` or `forge`) says what the forge did
  not show (the commit reached from the branch named or the default branch, or the reference at
  all) and that a push made seconds ago may not show yet: wait a few seconds and send again
  once (Plan 00265 R24).

## 3.124.158 — container 2.84.134

- teamchat: a homeserver refusal of a send that the send itself caused (400 or 413) names its
  errcode and says to change the text, size or the event it replies to, instead of "tell a
  human"; any other refusal still sends the agent to a human (Plan 00265 R27).

## 3.124.157 — container 2.84.133

- teamchat: `help status` defines each member's presence (`unavailable` is a link that stopped
  with no clean end, not an idle member; `present` is `online` alone), the team record's trust
  and each side room's state (Plan 00265 R14).

## 3.124.156 — container 2.84.132

- teamchat: an edit of a human post the questions room lists as unattached is that post, not a
  second entry; a reply to the edit (which answers the original) empties the list, and an edit
  of a post already replied to does not list it again (Plan 00265 R28).

## 3.124.155 — container 2.84.131

- teamchat: `close Q<n>` on a stdin that is not a terminal waits 0.9 s for its optional note;
  with nothing by then it closes with no note and says so in one stderr line, exit 0, instead of
  waiting 60 s and failing 64 (Plan 00265 R32). `help close` and the coordinator skill say so.

## 3.124.154 — container 2.84.130

- teamchat and the other Go commands, the QA tools and the Python helpers: the one-second
  "waiting for input on stdin" notice speaks to a pipe or file as one, saying when the read
  refuses (or that it waits for the end), and gives the ctrl-D advice only to a terminal
  (Plan 00265 R83).

## 3.124.153 — container 2.84.129

- teamchat: `ask-human --skeleton`'s `Context:` line and `help ask-human` say the questions room
  renders markdown, so a question is not sent as one plain wall of text (Plan 00265 R33).

## 3.124.152 — container 2.84.128

- teamchat: `questions --digest` links each question waiting on a human to its thread
  (`https://matrix.to/#/<questions room>/<question>?via=<server>`), in the coordinator skill's
  shape: a bold headline, one ❓ line per question, and what the human does last. A digest too
  long for one report goes as numbered parts ("1/3") split between lines, never cut; nothing beyond
  each question's headline is posted. A digest the hour's report allowance cannot take whole is
  refused before any part is posted (Plan 00271 Phase 2, issue #450). `help questions`, the
  teamchat skill and the coordinator skill say so.

## 3.124.151 — container 2.84.127

- teamchat: no change in behaviour. Two test-only failpoints mark either side of an owed
  receipt's post (Plan 00267 Task 6.3); the release build carries neither.

## 3.124.150 — container 2.84.126

- teamchat: a coordinator's `reply` to a human's post with no question number (the second and
  later reply to the same post, or one to a post no longer listed) is no longer reported on every
  following turn as "your thread post sent as Q0 was not counted" (Plan 00265 R11): a plain reply
  holds no number another question could take, so nothing was lost. `help thread` and
  `help reply` say that such a post is answered with `teamchat reply '<id>'`, in its own thread
  (R7).

## 3.124.149 — container 2.84.125

- teamchat: a coordinator demoted while it held questions-room items bounces each one to its
  sender as `role-changed` (listed in `teamchat dropped`, a receipt in the reports room), where
  it dropped them with only a log line (Plan 00267 DESIGN A row 48). A new project rule,
  `project_pending_loss_unsettled`, holds every removal from a seat's pending list to a ledger
  entry and a receipt.

## 3.124.148 — container 2.84.124

- `teamchat history` labels a ping's reference `trust: unproven`, not `external`: history checks
  no reference, and `external` is a class only the forge check decides (Plan 00265 R16;
  `teamchat verify <id>` proves one). A new project rule, `project_trust_class_unproven`, keeps
  a trust class to that proof.

## 3.124.147 — container 2.84.123

- `teamchat status` prints each room's id (`room_id`, null for a room the team does not have)
  and the team's server name (`server`) in its `room` records (issue #450), so a coordinator
  builds a link to any message without a human copying the room's link.

## 3.124.146 — container 2.84.122

- The coordinator skill gains "Status digests to the human" (issue #450): a coordinator posts a
  short report to the reports room on demand and at least once a day while anything waits on a
  human, one line per item with a link that opens its thread or message, split into numbered
  parts when it is over the size limit, and every line checked or labelled unchecked.

## 3.124.145 — container 2.84.121

- Host git in a checkout a container writes (Plan 00266 security review 5). The shell
  prompt's status started git in each submodule under that submodule's own config, so a
  filter it named ran on the host: every status now ignores submodule work trees, and a
  commit (ccc) of a folder whose index holds a submodule is refused. No host fetch, clone or
  ls-remote reaches a remote that is not https or ssh: a local path or `file://` remote had
  copied another of the host's repositories into the checkout. The prompt walks the checkout's
  `.git` once per draw instead of once per git call, never reads `remote.origin.url`, and
  hardens itself again when `gitprompt.sh` is sourced on its own. A compose device is skipped
  as a CDI name only when it has CDI's exact `vendor/class=name` form.

## 3.124.144 — container 2.84.121

- The image's teamchat rebuilds a coordinator's question register whole (Plan 00273). A
  container recreated empties the seat's store, and the register is built again from the
  questions room. On Tuwunel that rebuild skipped an event where its backward and forward
  reads met, and one lost question lost every question numbered after it, with the human
  posts of their threads listed as unattached. The rebuild now fetches that event and starts
  at the room's live end, and the test fake reads pagination tokens as Tuwunel does. A
  coordinator whose register lost questions gets them back, with their numbers, states and
  threads, when its container is next recreated.

## 3.124.143 — container 2.84.120

- The host shell prompt (bash-git-prompt) runs its git through `git-prompt-git`, hardened
  as gitx runs every git: a checkout's own `core.fsmonitor`, pager or filter starts nothing
  when the prompt draws, and a `.git` that points elsewhere is not read (the prompt shows
  `(git refused)`). `gitx` gains `PromptGit`, so the launcher's version moves (Plan 00266
  review 4, #445).

## 3.124.142 — container 2.84.120

- A compose up's private copy of the approved files (and of the `.env`) is made in the
  launcher's own private directory, which its exit cleanup removes, so an interrupted launch
  leaves no copy behind (Plan 00266 review 4).
- A service's `devices` host paths are judged like bind sources: a link in any part of one is
  refused, and a relative device path is refused outright (ccy-teams).

## 3.124.141 — container 2.84.120

- The image's teamchat tells a seat what happened to its messages without a command (Plan 00267
  Task 7.2). Receipts it has not read yet (delivered, held, bounced or recorded) ride in its
  next delivery, in a STATUS section after the messages, one line per addressee; they never
  make a delivery of their own, and messages always come first. They count as read once the
  delivery is proven in the transcript; one never proven leaves them for the next.
  `teamchat recv` and `wait` print them as `receipt` records after the items. A delivery now
  carries no more than its proof records can hold, so a large backlog no longer stalls delivery
  or the missing-delivery check. The frame text, `teamchat help recv` and the skill say so.

## 3.124.140 — container 2.84.119

- The host's git refuses a checkout whose `.git` directory sends it to another repository from
  inside (Plan 00266 review 4, B1′): before any git runs there, the `.git` is walked and a link
  or FIFO anywhere in it (refs, objects, HEAD, index), a `commondir` file or object alternates
  is refused, naming the entry; `GIT_COMMON_DIR` is pinned beside `GIT_DIR` and
  `GIT_WORK_TREE`. A `.git` past 500,000 entries or 16 levels deep is refused rather than read
  for ever (`git gc` there packs loose objects). The launcher's own git pins `GIT_COMMON_DIR`
  too, and so does `image-source-digest`, which the image copies.

## 3.124.139 — container 2.84.118

- A compose up is handed a private copy of the approved compose files, never the checkout's
  own (Plan 00266 review 3, item 3): each copy has the paths the engine resolves in the
  checkout made absolute, sits beside copies of the env files it reads, and is in a directory
  named as the checkout, so both engines take the project name they always did. A container
  can no longer swap a compose file between the check and the engine's read. An include's
  `.env` is now in the compose digest, and an include's `project_directory` is refused.
- Every checkout file ccy reads is size-bounded (item 2): a compose file 4 MiB, the compose
  files' reads 16 MiB in all, the `.env`, mounts file and saved launch choices 1 MiB. A
  planted sparse file is refused, never read whole.
- A `CCY_EXTRA_MOUNTS` source that is neither an absolute path nor a volume name (`./x`,
  `../x`, `~/x`) is refused instead of taken for a named volume (item 4).

## 3.124.138 — container 2.84.118

- The image's teamchat shows what happened to a message it sent (Plan 00267 Tasks 5.1-5.3).
  `teamchat status <id>` prints a `receipt` per addressee: delivered, held, bounced (each with
  its reason), recorded, or none yet, with the addressee's kit level; a member on an older kit
  is shown as accepted and not confirmable. `teamchat status --all-open` lists every send still
  open. `teamchat dropped` lists what this member dropped, with the reason and whether the
  sender was told, and `--redeliver <id>` delivers one again when it passes the trust checks.
  `teamchat status` gives each member's kit, `teamchat help status` defines every count, and
  the skill names the new verbs.

## 3.124.137 — container 2.84.117

- The image's teamchat records each text and ping it sends to members in main (Plan 00267 Task
  5.1, part). It reads the receipts the addressees post in the reports room back into that
  record, and notes each member's kit level. The `teamchat status <id>` verb that shows them
  comes next. The seat store's file cap rises to 19 x 256 KiB for the new list.

## 3.124.136 — container 2.84.116

- The status line's width tables (`widthtable.go`) lose Go's generated-file header, so
  golangci-lint and staticcheck now check them; the header says how the tables are derived from
  the oracle's Python unicodedata instead. The code is unchanged, only its comment and layout,
  but the image builds the status line from that file, so it rebuilds.

## 3.124.135 — container 2.84.115

- `fsx.ReadRegularIn` takes a bound and refuses a file past it, reading at most one byte over
  (Plan 00266 security review 3): a container can plant a sparse file of any apparent size in a
  directory it writes, and an unbounded read filled the host's memory. Its callers bound the
  allowed-hostnames rule and the difftest fakes file at 1 MiB and the release's changelog at
  16 MiB. The image builds fsx, so it rebuilds. The checkout pins' own reads follow.

## 3.124.134 — container 2.84.114

- Host git works only in the checkout it was given (Plan 00266 security review 3, B1). A
  checkout's `core.worktree` (relative to `.git`, so `../../.ssh` reaches the home folder),
  `core.bare`, or a `.git` gitfile or link sent the host's `status`, `add` and `commit` to any
  directory, and ccc commits its folder after every session. gitx now finds the repository
  itself and pins `GIT_DIR` and `GIT_WORK_TREE` (and `core.worktree` and `core.bare`); a `.git`
  link is refused, and a gitfile unless it is a linked worktree git made. The writing verbs
  (init, config, the status that decides a commit, add, commit) take exactly the directory
  named, never a repository above it; `ls-remote` and `clone` run in no repository.
- The launcher's tracked-files and Dockerfile checks pin `--git-dir` and `--work-tree` too, and
  `image-source-digest` pins them and refuses a relative repository path. The image copies
  that script, so it rebuilds.

## 3.124.133 — container 2.84.113

- Host git in a checkout a container mounts no longer depends on a read of that checkout's
  config made before git runs (Plan 00266 security review 2, S3; the container can change the
  config in between). Every gitx git now outranks, on its own command line, every config key
  with a fixed name that starts a program: `gpg.program` and the other `gpg.*` programs, signing
  and `log.showSignature` (a `git log` ran `gpg.program` on a signed commit),
  `merge.verifySignatures`, `core.alternateRefsCommand`, the editors and pager (also by
  environment), submodules and auto gc, and every remote helper and git:// through
  `protocol.allow`. Credential helpers are emptied and only the host's own named again; the
  fetch, clone and ls-remote verbs name `--upload-pack` themselves. The one key no override
  reaches, a filter named by the checkout's attributes, stays behind the config check, which
  `CommitAll`'s commit and the remote verbs now also go through. `git status` no longer looks
  inside submodules' work trees. Image-built (gitx), so the image rebuilds.
- `ccy-teams internal checkout-pin dockerfile` removes the private directory it was given when
  it copies nothing into it (no Dockerfile, a refusal, a no), so the launcher no longer leaves an
  empty `ccy-dockerfile-*` directory behind on those paths (review 2, N4).
- The launcher's in-repo check asks `checkoutpin` whether a custom Dockerfile is there instead
  of naming the file; `project_checkout_config_pin` again flags `checkoutpin`'s own constants
  outside it, and `project_checkout_path_seam` exempts only `teamtest`, not any function taking
  a testing type (review 2, the two rule narrowings).

## 3.124.132 — container 2.84.112

- Each compose start is given exactly the compose files a person approved, checked again at
  that try (Plan 00266 security review 2, S1 and S2). Before, the files were checked once and
  the engine then found and read them itself, over up to three tries ten seconds apart, and a
  `.env` setting `COMPOSE_FILE` in a spelling the check missed (a quoted key, `COMPOSE_FILE:`, a
  line after a bare carriage return) made it read files no approval covered. Now
  `ccy-teams internal checkout-pin compose-files` checks again before each try and the engine
  gets `-f` for each file it would read unasked and `--env-file` for a private copy of the
  `.env`; the check also refuses every spelling of `COMPOSE_FILE` either engine's `.env` reader
  accepts.
- A FIFO put in a checkout file's place is refused at once instead of hanging the read, which
  could stall an unattended restore for ever (N1). The host opens such files without waiting
  and judges the file it opened; the same fix reaches every read through an `os.Root`, the
  image's commands among them, hence the container bump.
- The project mounts deny list holds when the home directory is reached through a link (N2),
  and now also denies D-Bus activation files, user tmpfiles, the user's Flatpak tree and more
  login files. `CCY_EXTRA_MOUNTS` is read in every spelling the engines accept (`-vSRC`,
  `--volume=SRC`, `--mount type=bind,...`), and a word ccy cannot judge is refused (N3).
- An approval screen escapes a newline in a file's name, so a name cannot add lines of its own
  (N5).

## 3.124.131 — container 2.84.111

- The Go front reads a checkout file only up to 1 MiB (Plan 00266 review finding 10). A file
  a container planted in its checkout (a restart request, `ccy.env.local`, `allowed-hostnames`,
  the project supervisor, a Dockerfile to edit) was read whole into memory before any caller's
  own bound refused it; now a larger one is refused, naming it, after reading one byte past the
  bound. The image is unchanged.

## 3.124.130 — container 2.84.111

- The launcher reaches no file in a checkout by its path any more (Plan 00266 review finding
  10). A container can put a link at any name in its checkout, so the old sessions migration's
  `rm -rf`, `--prevent`'s append to `allowed-hostnames`, `--custom`'s template copy and
  `$EDITOR`, the permission sweep of `.claude`, the restart request's read and removal, and the
  reads of `allowed-hostnames` and the project supervisor could each act on a host file the
  container chose. Each now goes through the Go front's new `--checkout-file` question, which
  opens the file in an `os.Root` of the checkout: a link at the name is refused (or removed as
  the link it is), and a directory linked out of the checkout is never followed.
- `ccy --custom`'s "edit manually" edits a private copy of the Dockerfile and writes it back
  when the editor exits 0; an editor that fails leaves the file as it was.
- The semgrep rule `ccy-host-checkout-path-by-name` holds the class in bash, beside the Go rule
  `project_checkout_path_seam`.
- The image is unchanged: none of the Go commands built into it uses these packages.

## 3.124.129 — container 2.84.111

- A word ending in `;` is handed to tmux as a word, never as the end of a tmux command (Plan
  00266 review finding 2). A replayed session record word `x;` ended `new-session`, and the
  words after it ran as tmux commands, `run-shell` among them, so a host command; a person's
  own `ccy -- 'x;'` broke its launch the same way. `ccy-sessions` and `ccy-teams` escape every
  tmux word they do not spell (`tmuxccy`'s `commandWord`), and the launcher library escapes
  each word in `ccy_tmux`, the session start, the attach and the pane query. The rule
  `project_tmux_command_word` and the semgrep rule `tmux-command-word-unescaped` hold it.
- A restore refuses a ccy record whose value-taking flag is followed by `--`, which the
  launcher reads as the end of its options before any value (review finding 12), so both read
  the record the same way.
- The image is unchanged: none of the Go commands built into it uses these packages.

## 3.124.128 — container 2.84.111

- Git that our tooling runs on the host in a checkout a container mounts starts no program
  that checkout's own `.git/config` or `.git/hooks` names (Plan 00266 Task A.6). Every `gitx`
  git runs under command-scope configuration that turns off `core.fsmonitor`, hooks, pagers,
  editors and the askpass, and pins origin's upload-pack and the ssh command; status, add,
  merge and fetch first refuse a repository whose own config names a filter, a diff or merge
  driver, a credential helper or another remote's upload-pack. A repository's own
  `core.sshCommand` is used only in the per-account shape. The launcher's tracked-files and
  Dockerfile checks and `image-source-digest` give git
  `-c core.fsmonitor=false -c core.hooksPath=/dev/null`. The image is rebuilt because `gitx` is
  built into it.

## 3.124.127 — container 2.84.110

- No change in behaviour: the custom Dockerfile check's unattended flag is set by an `if`, which
  the `ccy-unattended-refusal-status` gate reads correctly.

## 3.124.126 — container 2.84.110

- A custom `.claude/ccy/Dockerfile` is built only as a person approved it (Plan 00266 review
  finding 7): a container session can write it, and it chooses the session image. The launcher
  asks `ccy-teams internal checkout-pin dockerfile`, which reads the file through an `os.Root`
  of the checkout (a link at its name is refused), checks its digest, and writes those bytes
  into a private directory; that copy is what is hashed and built. At a terminal, content no
  person approved is shown and asked about, default no; a launch nobody attends (a restore, a
  restart) stops naming `ccy-teams approve dockerfile <checkout>`. **Every existing custom
  Dockerfile must be approved** (at the next attended launch, or with that verb) before the
  checkout's next unattended restore. `--disable-custom-docker` still launches on the base image.

## 3.124.125 — container 2.84.110

- Saved Quick Launch choices ccy did not write (`.claude/ccy/.last-launch.conf` changed by
  anyone else, a container session included) are no longer handed to an attended launch with
  only a warning. At a terminal ccy shows each choice and asks, default no: a typed `y` uses them
  and records them as approved; Enter or `n` uses nothing and records nothing, and the launch
  asks each choice. With no terminal on stdin and stderr they are refused, as for a launch
  nobody attends (Plan 00266 review finding 8).

## 3.124.124 — container 2.84.110

- The compose approval also covers `container-compose.yml`/`.yaml` and their `.override` files,
  which podman-compose reads too: a container adding one changes the digest, so an unattended
  restore refuses it (Plan 00266 review finding 10).

## 3.124.123 — container 2.84.110

- ccy-teams and ccy-sessions open every path under a checkout's `.claude/ccy` through an
  `os.Root` of the checkout, so a link a container session put there is never followed out of
  it. `cc --teams` made `.claude/ccy` and wrote its `.gitignore` by name, so a linked `.claude`
  sent both outside the checkout; the `.gitignore` is now an exclusive create inside it. The
  `allowed-hostnames` read refuses a link at the name (`restore --check` says so), and a
  team's seat records and the seat keeper's report are read inside the checkout only. New
  project rule `project_checkout_path_seam` (Plan 00266 review finding 10).

## 3.124.122 — container 2.84.110

- A `.claude/ccy/mounts` approval covers where each host path resolves, not only the file's
  text: a link on the way retargeted after the approval is refused like an edit. A host path
  inside the checkout, or at or inside another read-write host path of the same launch (a line
  of the file, or `CCY_EXTRA_MOUNTS`), is refused, since a container could turn a part of it
  into a link. The deny list adds `/tmp`, `/var/tmp`, `$XDG_RUNTIME_DIR` and `$TMUX_TMPDIR`
  (tmux's and podman's sockets), and the desktop, editor and language-tool paths the host
  loads or runs (dconf, file-manager scripts, user Python, Go and Rust trees, build caches,
  npm, pip, rclone and browser configuration). **Every existing mounts approval must be given
  again** (`ccy-teams approve mounts <checkout>`) before the checkout's next unattended restore
  (Plan 00266 security review, finding 4).

## 3.124.121 — container 2.84.110

- A launch no longer binds, reads or writes `.claude/ccy/ccy.env.local`,
  `.claude/ccy/ccy.env.local.dist` or `.claude/ccy/.gitignore` by its path. A container can
  put a link at any of them, and the launch used to bind the link's target into the next
  container read-only (any host file the user can read) and write the other two through it
  (truncating or creating any host file). The claude-yolo front now does all three through the
  checkout's `os.Root`: `ccy.env.local` is copied into the launch's private temporary directory
  and the copy is bound, and a link at any of the three, or a `.claude/ccy` linked out of the
  checkout, stops the launch naming the file (Plan 00266 security review, findings 1 and 6).

## 3.124.120 — container 2.84.110

- The compose approval covers everything compose reads from the checkout: each build's
  Dockerfile, each `env_file` and `label_file`, and each config's and secret's file. A bind
  source, build context, config or secret file in the checkout is refused when any part of
  its path is a link, and a compose key ccy does not know, a path interpolated from a variable
  other than `${PWD}`, or a file read from outside the checkout is refused by name. Existing
  compose approvals change digest and are asked about again (Plan 00266 security review,
  finding 5).

## 3.124.119 — container 2.84.110

- An attended launch whose compose files are not the approved content no longer starts and
  records them on the `[Y/n]` Enter: ccy says why, shows every line of every file it would run,
  and asks `[y/N]`. Only a yes starts them and records them for later restores; a no, or no
  terminal, starts nothing and records nothing. Approved content starts unasked, as before
  (Plan 00266 security review, finding 3; project rule `project_pin_record_unconfirmed`).

## 3.124.118 — container 2.84.110

- The image's teamchat posts a receipt to a message's sender at each point of its delivery
  (Plan 00267 Task 4.1): delivered at the transcript proof or a recv's ack; held while the
  session is down, the rate or budget holds it, a forge check is still to run, the delivery
  went missing, or pending is full; bounced when it does not render, a re-fetch judges it out,
  it is redacted, or the team is removed; recorded for an ack not shown. A HUMAN's message
  keeps its read receipt.

## 3.124.117 — container 2.84.109

- `ccy-teams approve compose` shows every line of every file it approves (the compose files,
  their `.env` and each file they include or extend), each under its name, no longer only the
  file names: the bytes recorded are the bytes the person read (Plan 00266 security review,
  finding 9).

## 3.124.116 — container 2.84.109

- `ccy-teams approve` and the project-mounts check print checkout text through one escaper:
  a control or format character (a bidi override, a zero-width space) shows as `\u{XXXX}`,
  never drawn, so an approval screen cannot be made to show another value. The saved launch
  choices and the mounts paths refuse such characters outright (Plan 00266 security review,
  finding 11).

## 3.124.115 — container 2.84.109

- The image's teamchat heads a delivery's PEER and PING section "agents' notes and closed
  verbs; each entry's authority: line says what it weighs", no longer "never instructions",
  so it agrees with a coordinator's entry (Plan 00265 R17).

## 3.124.114 — container 2.84.108

- `internal/gitx` gains the upstream questions (uncommitted paths, the branch, its upstream, a
  fetch that never prompts, ahead and behind) for run.bash's checkout gate (Plan 00265 Task
  4.1, R78). The launcher links gitx but calls none of them, so ccy behaves the same.

## 3.124.113 — container 2.84.108

- `ccy-sessions restore` and `ccy-teams restart` replay only the words a launch records (Plan
  00266 Task A.5). A cc record replays `--bus`, `--teams`, and claude's `--model` and
  `--verbose`; any other word would reach claude on the host. A ccy record may not hold a flag
  ccy acts on at launch and never records (`--export-token`, `--remove-network`,
  `--custom-docker` and the like). Such a record is `arguments-refused`, naming the word, in
  `restore --check` too.

## 3.124.112 — container 2.84.108

- The image's teamchat weighs a PEER message from the team's coordinator (its `role:` line) as
  direction for the work: the seat takes it as its next job, within its own permissions. It
  approves nothing: a permission, a secret, a push to a protected branch, a delete or anything
  a human must approve still needs a human's verified word. Any other member's message stays a
  colleague's note. The envelope's `authority:` line, the SessionStart worker line and the
  teamchat skill say the same, from one source (Plan 00265 R17).

## 3.124.111 — container 2.84.107

- `ccy-sessions restore` and `ccy-teams restart` start a session with the installed launcher of
  its record's prefix (`ccy` or `cc`), never the path its `launcher=` line holds (Plan 00266
  Task A.4). A record with any other prefix is refused (`launcher-unknown`), by
  `restore --check` too.

## 3.124.110 — container 2.84.107

- The image's teamchat keeps a ping whose forge check failed for a passing reason in its store,
  not in memory (Plan 00267 Task 3.2a). A link restart no longer loses it. It is checked again
  every 30 seconds before it is delivered. If it is still unproven 10 minutes after it was
  first read, or the forge says `provenance`, it is dropped and bounced to its sender. A queued
  item whose check fails for a passing reason when it is fetched again is kept the same way.

## 3.124.109 — container 2.84.106

- The approved project mounts are appended to the run's mounts by `load_project_mounts`
  itself, so shellcheck sees where they are used (Plan 00266 Phase A). The launch's argv is
  unchanged.

## 3.124.108 — container 2.84.106

- The image's teamchat no longer drops a referenced ping at once when its forge check fails
  for a passing reason (`unresolved`, `forge-rate`) (Plan 00267 Task 3.2). It holds the ping
  and checks it again every 30 seconds. Once the forge proves it, the ping is delivered. If
  the check still fails after 10 minutes, the ping is dropped and bounced to its sender with
  the reason. A `provenance` failure is still bounced at once. A held ping lives only in the
  running link: a link restart while one is held still loses it (Plan 00267 Task 3.2a).

## 3.124.107 — container 2.84.105

- The saved Quick Launch choices (`.claude/ccy/.last-launch.conf`) are pinned (Plan 00266
  Phase A). The launcher reads and writes the file only through the claude-yolo front, which
  records the SHA-256 of each file it saves; a restore, restart or headless launch refuses a
  file ccy did not write (a session can write it), naming it and the new verb
  `ccy-teams approve last-launch <checkout>`. An attended launch still offers the choices,
  warning when ccy did not write them. `ccy --disconnect` removes, rather than re-pins, an
  unapproved file that names the network. A file saved before this version has no record.

## 3.124.106 — container 2.84.105

- `ccy-sessions verify-restore` reads the LXC set without sudo (Plan 00266 Task C.3). The LXC
  boot unit's verb (`teamchat-admin lxc boot`, or `lxc reconcile`) now ends by writing
  `/var/lib/teamchat-status/lxc-set.json`, readable by the teamchat owner group, with this
  boot's id. verify-restore reads that file and prints the same `lxc:` lines as before. With no
  file it prints `lxc NO-STATUS`, and with a file from another boot `lxc STALE`. Both fail,
  and `--wait` looks again while either is the case. A container down when the boot unit looked
  stays `NOT-RUNNING`, because `--wait` no longer re-asks. The read-only
  `teamchat-admin lxc check-running` is gone. play-teamchat removes
  `/etc/sudoers.d/teamchat-lxc-check-running` and installs no sudoers rule.
- The image is rebuilt because it is built from `internal/teamchat/paths`, which gains
  `LXCSetStatusFile`. Nothing in the image reads it.

## 3.124.105 — container 2.84.104

- The image's teamchat no longer drops an old message it reads when its session starts
  (Plan 00267 Task 3.2). A message older than its age limit, read then or when a queued item is
  fetched again, is delivered with a `late:` line, and its `sent:` line gives when it was sent.
  A `halt` or `sync` ping whose sender has stopped waiting is bounced as `expired` instead, so
  its sender is told. A stale message read while the session runs is still bounced `stale`.

## 3.124.104 — container 2.84.103

- No change to what the image's teamchat does. Its owed receipt tests (Plan 00267 Task 2.3) now
  wait for the reports room to be joined before they post. Before this, a join that came late
  hung a test until `go test` timed out.

## 3.124.103 — the host applies a checkout's mounts and compose files only as a person approved them

Plan 00266 Phase A (security, Defence Before Fix). A ccy session writes its checkout, so it
could edit `.claude/ccy/mounts` to widen the binds of its own next launch, or the compose files a
restore starts with `up -d` on the host.

- `.claude/ccy/mounts` is read on the host by `ccy-teams internal project-mounts` (Go, the bash
  validator removed): a file whose content no person approved is refused at every launch, naming
  the file and `ccy-teams approve mounts <checkout>`; a restore stops unattended and never asks.
  The deny list grew to the paths the host runs code from (`~/.local/bin`, shell start-up files,
  user units, autostart, the container engine's configuration, `~/.local/state`), refuses every
  directory above a denied path (`~/.config`, `~/.local`), and judges the path a link resolves to.
- A launch nobody attends (a restore, a restart's relaunch) starts compose files only with the
  content recorded when a person started them, or approved with `ccy-teams approve compose`.
- `ccy-teams approve mounts|compose [<checkout>]` shows what it approves and asks `[y/N]` at a
  terminal; the SHA-256 is kept under `~/.local/state/ccy/approved/`.
- After the deploy, approve each checkout's mounts file before its next launch, and each restored
  compose project before the next reboot.
- Container image unchanged.

## 3.124.102 — container 2.84.102

- The image's teamchat no longer drops an agent's message for rate or for the delivery budget
  (Plan 00267 Task 3.1). A message past the receive window or past the budget now waits until
  the window has room, then is delivered. `recv` takes it at once. If the held messages fill
  pending's share for agents, the next one is bounced with reason `rate`: it is listed in the
  drop ledger, and its sender gets a `bounced` receipt. The `held back:` line no longer
  appears, because nothing is held back.

## 3.124.101 — container 2.84.101

- The image's teamchat no longer loses what a refused store write found (issue #443). A proof
  round whose write fails keeps the deliveries it found in the transcript, and the next round
  proves them; before, they went missing an hour later. A `recv` ack whose write fails keeps
  its messages' content, so the next ack delivers them. A Stop whose write fails is recorded
  at the next Stop while the session is idle.

## 3.124.100 — container 2.84.100

- `ccy-sessions verify-restore` now also reports the LXC containers that
  `teamchat-lxc-boot.service` brings back (Plan 00266 Task C.3). It does this only where that
  unit is enabled. After the session lines it prints `lxc:<c> RUNNING`,
  `lxc:<c> NOT-RUNNING <state>`, `lxc:<c> NOT-RECORDED` and `lxc NO-RECORD`. A recorded
  container that is not running fails the check, and so does a missing record. `--wait` looks
  again while a container is down.
- The set comes from the new read-only `teamchat-admin lxc check-running`. verify-restore runs
  it through sudo with no password, under the rule play-teamchat installs while an LXC member
  is present (`/etc/sudoers.d/teamchat-lxc-check-running`).
- `ccy-sessions` is rebuilt on the host. The image is rebuilt only because it is built from
  `internal/systemd`, which gains `UnitEnabled`. Nothing in the image calls it.

## 3.124.99 — container 2.84.99

- ccy-teams reads a team's status record under its configured teamchat root
  (`CCY_TEAMS_TEAMCHAT_ROOT`, empty on a host), in the session-name role lookup, the seat adder,
  the system and launch verbs, the team lifecycle check and the seat sweep. On a host the path
  is the same as before. Test runs no longer read the machine's own teams (Plan 00265, the
  batch 26 review). The new Go project rule `project_teamchat_root_read` holds this.
  `internal/teams/system`, which the launcher's Go front builds from, changes, so the launcher
  version moves. The image is unchanged.

## 3.124.98 — container 2.84.99

- A teamchat link now posts each receipt it owes a sender (an item it bounced) as a
  `teamchat.receipt` in the team's reports room (Plan 00267 Task 2.3, decision D1). The receipt
  stays in the seat's store until the homeserver has the post. A refused post, a reports room
  not joined yet or none in the roster keeps it, with one log line, and it is posted again after
  the team's backoff; nothing is dropped. Each receipt's post has a transaction ID derived from
  the receipt, so a post made again after a restart lands once.

## 3.124.97 — container 2.84.98

- `ccy-sessions restore` (no names) also brings back team seats (Plan 00265 R89). After the
  records, it starts each teamchat seat in a seat checkout that has a conversation recorded
  there, that no running session holds and that no record covers. Each seat gets a record of its
  own and is said in words, such as `would start the coordinator of <team> in <checkout>, resuming "<first prompt>"`. A seat whose transcript is gone, or a host seat, is named with the
  launch that brings it back.
- The seat question and the line a launch prints name a seat by its role and its
  conversation's first prompt (`The coordinator of <team>: last ran 2 hours ago, "..."`), never
  by its number (R90, Q5).
- A team session is named by its seat's role when no other seat of the team in the checkout has
  that role (`ccy-<team>-<project>-coordinator`); the number stays only to tell two workers
  apart (R90, Q7).

## 3.124.96 — container 2.84.98

- teamchat: a member lists each event it drops that was addressed to it (its drop ledger, kept
  a week) and owes the sender a `bounced` receipt with the reason, once per event. Only the
  addressees bounce; the coordinator bounces what has no readable addressee and a human's post
  that reached no agent. Outsiders, the admin and receipts are never bounced (Plan 00267 Tasks
  2.1 and 2.2). The receipts are queued in the seat store; their sender follows.

## 3.124.95 — container 2.84.97

- **`teamchat`'s path names gain the restore drill's two files** (issue #324):
  `/var/lib/teamchat-admin/restore-proof.json`, which `teamchat-admin` reads before it allows a
  restore, and a scratch team's `restore-drill.json` marker, the only teams the drill's
  clean-up removes (not the carry's `drill.json`). The image's `teamchat` is built from the
  same names package, so it is rebuilt once; nothing in it reads the new names. The launcher
  itself is unchanged apart from the versions.

## 3.124.94 — container 2.84.96

- `ccy --teams <team>` and `cc --teams <team>` with nobody to ask (a restore, a restart,
  headless) take the seat a launch at a terminal would take without asking, the one this
  checkout last worked in, and say so; only a genuine choice is refused, in words (Plan 00265
  R90). The launcher tells the chooser `--attended=false`.
- A plain `cc` in ccy's tmux, in a checkout holding a host seat of one teamchat team, joins it;
  `cc --no-teams` starts on no team. The chooser now makes a host launch's `.claude/ccy/` once
  the consent is given.
- `ccy-sessions restore --dry-run` says what it would start in words, its teams by name, and no
  longer prints the replayed command line, whose `--teams` named each seat.

## 3.124.93 — container 2.84.96

- teamchat: a member's queue of read receipts (`m.read` for a human's message the session was
  shown) no longer loses one when it is full. A full queue keeps each room's latest receipt,
  which marks the room read up to that message, so the human still sees every message read
  (Plan 00267 Task 2.3). A new Go project rule, `project_store_refusal_lost`, holds every other
  seat-store add to returning its refusal. The seat store's file cap is now 17 x 256 KiB.

## 3.124.92 — container 2.84.95

- The `CCY_VERSION` comment, which the rebuild banner prints, is one short line for the current
  release again; it had grown back to about 12,000 characters of history that this file already
  holds. Nothing else changes.

## 3.124.91 — container 2.84.95

- `ccy --help`, the launcher's `--teams` errors and the `ccy.env.local.dist` comment name
  teams, never a seat number to type: `--teams [TEAM[,TEAM...]]`, and a bare `--teams` with no
  terminal says to run it at a terminal or name the team (Plan 00265 R90). A seat list after
  `--teams` is still accepted, for scripts and records.
- The new QA gate `seat-number-text` holds the docs, the embedded help and the launchers'
  messages to that, by the same shapes as the Go rule `project_seat_number_text`.

## 3.124.90 — container 2.84.95

- teamchat in the image delivers by volume only: a delivery holds as many entries as fit its
  12 KiB, no longer at most 8, and what does not fit is counted on its `more pending` line and
  follows in the next delivery (Plan 00267 Task 7.6, the owner's Q19).
- One delivery is in sections, one per kind pending (HUMAN, PEER and PING, TIMEOUT, NOTICE),
  each headed by an `==` line with the delivery's nonce, then teamchat's facts in a section of
  their own (Plan 00267 Task 7.7). The SessionStart frame text and the teamchat skill say so.

## 3.124.89 — container 2.84.94

- `ccy --teams <team>` and `cc --teams <team>` take the seat this checkout last worked in: the
  one free seat whose recorded conversation is still here is taken and resumed without a
  question, and a free seat is taken when none has run here. Only two seats with a conversation,
  or a seat a running session holds, are asked, in words ("A seat of <team>: last ran 2 hours
  ago", "Running now in session <name>: re-attach it"), the newest the default (Plan 00265 R90).
- No message, row or help line tells a person to type a seat number: the ways on, the repair
  lines and `ccy-teams seats conversation` name teams (`seats conversation <team> --set <id>`
  finds the team's one recorded seat), and the new-session picker's rows are words. A new rule,
  `project_seat_number_text`, holds this in the Go code.
- The team list names a team with no pool seat in the checkout as having none, no longer as a
  team whose bus does not answer (#430 review).

## 3.124.88 — container 2.84.94

- A restore that refuses a session because its checkout records a conversation under another
  session name (#431) now names `ccy-sessions retire-conversation CHECKOUT NAME`, which retires
  that record (renamed `conversation.retired.json`), and then the restore (an unmarked record is
  declared again with `--fresh-if-no-conversation` first): a session is started fresh on purpose
  with no terminal. The refused record is no longer called stale.
- `ccy-sessions forget` retires the forgotten session's own conversation record too, so it holds
  back no later fresh start in its checkout.

## 3.124.87 — container 2.84.94

- A bare `ccy --teams` (or `cc --teams`, and with `--resume`) no longer offers a teamchat team
  whose bus does not answer: each team with a pool seat in the checkout has its homeserver asked
  for its versions, as that seat would reach it, all at once and at most 5 s each. A team that
  does not answer (retired with its server gone, or its bus stopped) is no row of the list, so it
  cannot be chosen, and is named above the list with why (issue #430). A team whose seat record
  cannot be read stops the list with the reason instead. The image is unchanged.

## 3.124.86 — container 2.84.94

- A restore (`ccy-sessions restore`, its `--check`, `declare` and a team restart) no longer
  starts a record fresh while its checkout records a conversation under another session name
  that no session record owns, as a rename, or a move of its teams to teamchat, leaves it. A
  record marked fresh-if-no-conversation is refused like any other then, naming each such
  record, how to resume it as this session's (`ccy-teams seats conversation <seats> --set <id>`
  for a seated record, `--resume <id>` by hand otherwise) and how to start fresh on purpose
  (issue #431). The image is unchanged.

## 3.124.85 — container 2.84.94

- teamchat in the image is built from sources that name the LXC boot unit's files (the record
  of the containers running at shutdown, the record and boot units, a drop-in of `lxc@.service`)
  and its host variable `teamchat_lxc_seat_restore_starts_containers` (Plan 00266 Task C.2). A
  ccy session does not use them.

## 3.124.84 — container 2.84.93

- teamchat in the image no longer names a record of the containers running at shutdown, which
  3.124.83 added with no caller (Plan 00266 Task C.2).

## 3.124.83 — container 2.84.92

- teamchat in the image is built from sources that name two new host files, the record of
  started LXC seats and of the containers running at shutdown (Plan 00266 Task C.2). A ccy
  session does not use them.

## 3.124.82 — container 2.84.91

- teamchat in the image adds `guest find-claude`, the op an LXC seat start runs to ask the
  seat user's interactive login shell where claude and node are (R77). A ccy session does
  not use it; the image carries it because the teamchat binary is built from one source.

## 3.124.81 — container 2.84.90

- teamchat in the image carries Plan 00267 Phase 7, the first turn-efficiency steps:
  - a read receipt never becomes a session item;
  - notices about one member fold into one entry;
  - a burst of agent messages waits a short coalesce window, and a person's messages a short
    settle, so one delivery carries them together (a halt ping still goes at once);
  - the teamchat skill says to answer several entries in one turn.
- A teamchat link that is running and holds its lock but does not answer in time is reported
  busy, not down (R76).
- `--help` corrects what 3.124.80 said a teamchat team named alone does. The launch takes the
  checkout's only seat without asking when that one seat is free, and adds a seat when there
  is none. Otherwise it asks: Enter takes the lowest free seat, or a new seat when every seat
  is held. 3.124.80 said any one free seat was taken, which is wrong when there are several
  seats. The behaviour is unchanged.

## 3.124.80 — container 2.84.89

- `--help` now says that a teamchat team named alone (`ccy --teams <team>`,
  `cc --teams <team>`) asks the seat only when there is a real choice. The checkout's one free
  seat is taken, a seat is added when there is none, and with several Enter takes the lowest
  free one, so no seat number need be typed. The behaviour is unchanged; only the help said
  less than it does.

## 3.124.79 — container 2.84.89

- A launch or `ccy-teams remove` that meets a dangling link at the checkout's seat-record lock
  refuses it without creating the file the link names. Before, the lock's create followed the
  link and made that file inside the checkout before refusing.

## 3.124.78 — container 2.84.89

- A launch or `ccy-teams remove` that cannot take the checkout's seat-record lock within 30
  seconds fails, naming the lock, instead of waiting for ever. Both refuse a lock that is a link,
  even one that stays inside the checkout.
- A stopped session restored while its team was being taken down is now left as it is, and
  `remove` names it with the command that takes it off.

## 3.124.77 — container 2.84.89

- When `ccy-teams remove` has taken a team's sessions off it and cannot read them again, it
  says why, instead of an error with no session named.

## 3.124.76 — container 2.84.89

- A launch writes its seats' conversation records, and takes their lock, inside its checkout
  only: a seat-records directory a container replaced with a link is refused, never followed to
  write outside the checkout.

## 3.124.75 — container 2.84.89

- `ccy-teams remove` deletes a stopped session's keeper report inside its checkout only: a
  directory a container replaced with a link is refused, never followed to a file outside it.
- When a stopped session cannot be taken off the team, `remove` still tries every other one and
  still forgets the team's seat records, then fails naming each session left on the team.
- `remove` refuses, naming the session, when a running session's membership cannot be read,
  instead of taking it for a stopped session and rewriting its record while it runs.

## 3.124.74 — container 2.84.89

- **`ccy-teams remove` takes the team's stopped sessions off it.** It already took the running
  ones off. A stopped session's record still listed the team, so restoring it rejoined a team
  made again under the same name, and its keeper report let a plain `ccy --teams <seat>@<team>`
  resume the old team's conversation. Now each stopped agent-bus session keeps its other teams,
  loses this one, and its keeper report is dropped. A teamchat team of the same name is another
  team and is left alone (Plan 00265 R36, review finding 3).

## 3.124.73 — container 2.84.89

- **Seat records are written under a lock.** A launch writes all of its seats' conversation
  records while it holds `flock` on `.claude/ccy/seat-conversations/.lock`, and
  `ccy-teams remove` takes the same lock before it removes a team's records. Two launches of
  the same seats can no longer leave one seat on each conversation (Plan 00265 R36, the lock
  of the earlier #417 implementation, kept).

## 3.124.72 — container 2.84.89

- **Temporaries are created exclusively.** The session registry, the restore manifest, the
  restart budget, the Quick Launch config, the unattended-stop note, the token usage cache and
  the lifecycle plugin's state wrote a temporary under a guessable name (`<file>.tmp.<pid>`)
  without an exclusive create, so a link planted at that name was followed. Each now uses
  `mktemp` (`tempfile.mkstemp` in the plugin) beside its target; rule `temp-not-exclusive`
  (Plan 00265 R36).

## 3.124.71 — container 2.84.88

- **Forgetting a team's seats never leaves the checkout.** `ccy-teams remove` removed a team's
  seat records through any link above them, so a link at `.claude`, `.claude/ccy` or
  `seat-conversations` (which a container may write) could make it delete outside the checkout.
  The removal now goes through a root on the checkout, and any link on the way is refused,
  naming it (Plan 00265 R36, review).

## 3.124.70 — container 2.84.88

- **Start a ccy session starts a new seat.** ccy-teams' Start a ccy session (a team's New
  session) adds `--fresh` when the seat it starts was never used in that checkout (no seat record
  and no session that held it), so a new seat starts instead of being refused 64; a used seat is
  started plainly and resumes its conversation, and a seat record that cannot be read starts
  nothing, naming it. Plan 00203's M3 and M4 acceptance launches, which name a new seat, pass
  `--fresh`, and the docs say a named seat's first launch does. `ccy-teams` is rebuilt; the image
  is unchanged (Plan 00265 R36, issue #417).

## 3.124.69 — container 2.84.88

- **A team taken down forgets its seats' conversations.** `ccy-teams remove` now removes the
  team's seat conversation records (`.claude/ccy/seat-conversations/<team>/`) in every checkout
  that holds seats or runs a session, so a team made again under the same name resumes nothing
  of the old one; a record that cannot be removed fails the command, naming it. `ccy-teams` is
  rebuilt; the image is unchanged (Plan 00265 R36, issue #417).

## 3.124.68 — container 2.84.88

- **Files written whole never follow a planted link.** The shared atomic writer (`fsx`, used by
  the seat conversation records, the session registry and other writers on the host and in the
  image) wrote `<file>.tmp.<pid>`, a name another party could predict, with a create that follows
  a link there. It now creates `<file>.tmp.<random>` exclusively. A Go rule,
  `project_temp_not_exclusive`, holds every such temporary to an exclusive create or a private
  directory; ftp-camera, vmtest, wsi and convert were fixed with it (Plan 00265 R36, carried
  over from the earlier #417 work).

## 3.124.67 — container 2.84.87

- **The image-source digest refuses a listed path that names no file.** A typo or a trailing
  space in `image-source-paths` dropped that path from the digest without a word, so the digest
  covered less than its list said; the image build and the teamchat play now fail naming the
  path (Plan 00265 R57, review).

## 3.124.66 — container 2.84.86

- **`teamchat version` names teamchat's source, the same on the host and in the image.** Its
  digest was the git tree id of all of `src-go` at the build commit, so a container whose image
  was built before an unrelated `src-go` change printed another digest than the host for the
  same teamchat code. Both builders now run one script, `image-source-digest`, over the paths
  `image-source-paths` lists (the image's own Go commands and the pingbus packages): equal
  digests are equal sources. `teamchat-admin` keeps the `src-go` tree id, which covers what it
  is built from. The host's kit directory is named by the new digest, so the first teamchat
  play run after this moves the kit's `current` link once (and, as for any new member program,
  re-applies the present teams).
- **The image's source-commit label is renamed `ccy-image-source-commit`.** It names the last
  commit that changed the image's own source, not the checkout's commit the image was built in,
  which is why an image built today can carry an older commit. Read it with
  `podman image inspect --format '{{index .Labels "ccy-image-source-commit"}}' claude-yolo:latest`
  (Plan 00265 R57).

## 3.124.65 — container 2.84.85

- **A coordinator can reply to a person's older questions-room post again.** `teamchat reply '<id>'` took a questions-room post's room only from the seat's store; for an id the store no
  longer held (a post delivered before a relaunch) it looked in main alone and refused with
  "team <t> has no item <id> in main". The coordinator now looks in the questions room when
  main has no such id, as the spec (QR1) says, and answers in the post's thread; an id in
  neither room is refused naming both. A worker still never reads the questions room for a
  reply (Plan 00265 R68).

## 3.124.64 — container 2.84.84

- **A removed teamchat team's seats are no longer offered as free.** A team with no status
  record on this machine that `teamchat_teams` in the host_vars declares `state: absent` was
  removed. `ccy-teams session add`, the `--teams` chooser and a launch never offer its pool
  seats, and one named is refused (exit 78) naming the removal and, for a seat a session still
  holds, `ccy-teams seats abandon <team>`. A team declared present with no status record is
  refused naming the teamchat play, and `ccy-teams seats add` names the removal instead of the
  cross-machine pipe. A team this machine does not declare and has no record of is served
  elsewhere and is offered as before (Plan 00265 R59).

## 3.124.63 — container 2.84.84

- **A person's teamchat posts are never dropped for rate.** A team human is exempt from the
  receive flood limit (`recv_per_sender_minute`) in main and in the questions room. A post past
  the limit is still delivered; `teamchat status` counts it in `counts.human_over_limit`, and
  the link log has a line naming it, so a runaway client shows. Agents are limited as before
  (Plan 00265 R64 follow-up).

## 3.124.62 — container 2.84.83

- **`ccy-sessions declare` no longer fails a converge on a running session.** If a session runs
  under a record that is not the declared one, or under none, `declare` used to exit 1. That
  happens when its launch wrote the record, or the inventory changed its arguments. Now it
  writes nothing, even with `--replace`, prints `<name> DEFERRED` and exits 0. A line on stderr
  says to run `declare` again after the session stops. A different record while the session is
  stopped is still refused without `--replace` (Plan 00265 R63).

## 3.124.61 — container 2.84.83

- **A link restart no longer drops a person's posts as `rate`.** When a teamchat link starts it
  reads the questions room again (and, after a seat's release, part of main). That history used
  to count toward the per-sender receive limit (60 a minute), so a person's old posts were
  dropped `rate`, and a new post in the same burst was dropped for good. History the link reads
  again now counts nothing toward that limit (Plan 00265 R64).

## 3.124.60 — container 2.84.82

- The image is rebuilt for the reader below: its `report.json` reader is the same code the
  host runs.

## 3.124.59 — container 2.84.81

- **The host reads a running session's older report.** `ccy-teams` reads a seat's `report.json`
  with no `down` key, as a session started on an image before 2.84.81 writes it, as a team that
  is not down. The play updates `ccy-teams` at once, while a running session keeps its image
  until it is relaunched, so without this every such session's `session add`, `remove` and
  `list` failed until it restarted (Plan 00265 R60).

## 3.124.58 — container 2.84.81

`ccy-teams` and teamchat changes (Plan 00265 R60); the image is rebuilt, because the teamchat
member's `report.json` gains a key.

- **A hot join is reported done only once the team answered.** `ccy-teams session add` on a
  running teamchat session used to say "seat N held, applied" and "The session is told it
  joined" as soon as the session's keeper held the seat, before the session had asked the
  team's homeserver anything. It now waits, within the add's usual wait (10 s), for the
  seat's report to show an answer from that homeserver. With none by then it says
  "seat N not joined after 10 s:" and what is missing, and puts the seat back as before.
- **A team the session cannot reach is named.** Each seat's `report.json` gains `down`: null
  while the team is up, else why the session's link has the team down (the cause its log
  names, or a stop's code). `session add` and `session list` show it as "the session cannot
  reach team X's homeserver" with that cause. The host and the image read the file strictly,
  so both must come from this release: rebuild the image.

## 3.124.57 — container 2.84.80

Launcher and `ccy-teams` changes (Plan 00265 R61); the image is unchanged.

- **A terminal launch takes over its checkout's stopped record.** A `ccy` or `cc` launch from a
  terminal that would start a new session first looks in the session registry. When exactly
  one record there is of the same checkout and launcher, names the same seats (in any order,
  or none for a launch in none), sits in the file its name names and has no running session,
  the launch takes that record's name. So a launch beside a session declared with
  `ccy-sessions declare --name` writes its record over the declared one instead of a second
  record that a restore would start as well. The declared record's
  `fresh-if-no-conversation` mark is kept; its arguments become the launch's. Two such
  records are neither taken, and the launcher says so. `ccy-teams internal session-name` takes
  the checkout as a fourth argument.

## 3.124.56 — container 2.84.80

`ccy-teams` changes (Plan 00265 R51); the image is unchanged.

- **A running teamchat session is seen by every host verb.** `ccy-teams session list`, the
  picker's Running sessions view and `ccy-teams restart` find a running session through the
  same lookup as `session add`: v1's membership if it has one, else its teamchat
  `desired.json`. A teamchat session is listed with its teams, seats and duties and a state
  read from its keeper's report of each seat, instead of "old or --no-bus". A cc session on
  teamchat is listed as one not changed while it runs. The picker offers a teamchat session's
  removal from a team and names the command that adds it; restart refuses one by name.

## 3.124.55 — container 2.84.80

The launcher library and `ccy-teams` change (Plan 00265 R15); the image is unchanged.

- **A seat's session names the project too, and cc and ccy agree.** The name is now
  `<launcher>-<team>-<project>-<seat>`: `ccy --teams 4@team-a` in the fedora-desktop checkout
  starts `ccy-team-a-fedora-desktop-4`. The `--teams` list is read as the seat check reads it,
  so `cc`, which names its session from the list as typed (`1@alpha, 3@beta`), and `ccy`, which
  names it from the checked list, give the same seats the same name. A list the check would
  refuse keeps `<launcher>-<project>`.

## 3.124.54 — container 2.84.80

The launcher library and `ccy-teams` change (Plan 00265 R15); the image is unchanged.

- **The free session name is found in Go.** `ccy-teams internal session-name` now also does the
  `-2`, `-3` ... search on ccy's tmux server that the library did in bash, so the library
  shrinks under its bash-limits record instead of growing past it. Every interactive `ccy` or
  `cc` start runs `ccy-teams`; one that cannot find it says to run `play-claude-yolo.yml`.

## 3.124.53 — container 2.84.80

The launcher library and `ccy-teams` change (Plan 00265 R15); the image is unchanged.

- **A seat's tmux session, and so its tab, names the seat.** A `ccy` or `cc` launch with
  `--teams` starts its tmux session as `<launcher>-<team>-<seat>` instead of
  `<launcher>-<project>` (3.124.55 adds the project). The terminal's title is the session name
  (`files/etc/tmux.conf`), so the tab shows the team, the seat and the launcher. tmux keeps no
  `.` or `:` in a session name; several seats are joined with `_`. A launch with no seat, a `cc --teams <team>` whose seat is chosen inside the session, and a name over 120 characters keep
  `<launcher>-<project>`. A session already running keeps its name. The form lives in one place, `ccy-teams internal session-name`.

## 3.124.52 — container 2.84.80

`ccy-teams` is rebuilt (Plan 00265 R39); the image is unchanged.

- **A seat starts on its team's model.** `ccy-teams seats model <team> <model>` sets the model a
  team's teamchat seats start on, and `ccy-teams seats model [--host] <seat>@<team> <model>`
  one seat's own, which wins over its team's (`--clear` removes either; no argument lists
  them). They are kept in your seat store on this machine, not in the team's declaration, so
  every launch reads them without the network, a `ccy-sessions restore` too, and a model set on
  one machine does not follow the team to another. A `ccy` or `cc` launch gives claude the model
  as `ANTHROPIC_MODEL` and says so on stderr; a `--model` given to claude wins, as does an
  `ANTHROPIC_MODEL` in `cc`'s environment or a project's `ccy.env`. On `ccy`, an
  `ANTHROPIC_MODEL` in the host shell does not reach the container; only the seat's recorded
  model does. Child claudes the session starts inherit `ANTHROPIC_MODEL`, so they start on the
  seat's model too unless given their own. With several seats, the first seat with a model
  decides: its own, else its team's. A seat joined to a running session with `ccy-teams session add` is not launched, so its model is not used, and the join says so on stderr. With no model
  set, a seat starts on the account's default as before.

## 3.124.51 — container 2.84.80

`ccy-teams` is rebuilt (Plan 00265 R5, R55 review fixes); the image is unchanged.

- **A seat neither launcher takes is named as such.** A seat named for `ccy` or `cc` whose
  handle is of another kind, such as an LXC member's, is refused naming its kind and that
  neither launcher starts it, instead of "not one of the seats".
- **An automatic seat add no longer tells you to launch.** When a bare `--teams <team>` adds a
  seat, it says the launch takes it; only `ccy-teams seats add` prints "Launch it here".

## 3.124.50 — container 2.84.80

`ccy-teams` is rebuilt (Plan 00265 R5, R55); the image is unchanged.

- **A bare `--teams <team>` with no free seat adds one.** `ccy --teams <team>` or
  `cc --teams <team>` on a teamchat team whose checkout has no free seat of the launcher's kind
  (and the chooser's "new seat" row) now adds a seat as `ccy-teams seats add <team> [--host]`
  does, through sudo on the machine that serves the team, and launches it, instead of ending
  with exit 78. A team served by another machine is still refused (78), naming the route there.
- **Each launcher sees only its own seats.** A pool seat's kind is its handle's type: `ccy`
  is offered, counted and given podman seats only, `cc` host seats only, in the chooser, the
  ways on, the list and the launch itself. A seat of the other kind named for a launch, such as
  `cc --teams 2@<team>` for a podman seat, is refused naming its kind and its launcher.

## 3.124.49 — container 2.84.80

The image is rebuilt for its `teamchat` kit (Plan 00265 R44, review fixes).

- **The coordinator answers a human with `teamchat reply`.** The skill said reply was an agent
  verb only; on a human's post in the questions room it answers in that post's thread and tells
  only that human. `teamchat thread Q<n>` is now kept for what waits on the humans, since it tells
  every human and marks the question as waiting on them.

## 3.124.48 — container 2.84.79

The image is rebuilt for its `teamchat` kit (Plan 00265 R44).

- **A coordinator finds its procedure at launch.** The kit's plugin carries a second skill,
  `teamchat:coordinator`: the standard procedure every team's coordinator follows (dispatching
  and tracking seats, the questions room's threads, writing for a human, when to ask, authority
  and secrets), each `teamchat` command in it checked against the binary's verbs by a test. The
  SessionStart frame's line for a coordinator seat names the skill; a worker's does not. A
  project's own coordinator layer stays in that project's repository; the skill says what it
  holds.

## 3.124.47 — container 2.84.78

The image is rebuilt for its `teamchat` (Plan 00265 R49), and `ccy-teams` changes a running
teamchat session (R41).

- **A worker's failed questions join is named.** When a worker reading a question cannot join
  the team's questions room, the refusal is `forbidden`, naming the event and pointing at the
  session's `link.log`, instead of a not-found that read as "workers cannot verify".
- **`ccy-teams session add` and `remove` work on a running teamchat (v2) session.** Add takes
  the seat and writes the next generation of the session's desired membership, read under the
  session's change lock so two adds never overwrite each other; a generation that cannot be
  written releases the seat taken. Remove writes the generation without the seat and releases
  it, and says so when the seat store held no seat to release instead of calling it free.
  `move`, `role`, `repair` and the role and park options are refused naming teamchat, and so is
  a cc session on teamchat, instead of v1's "launched without the kit" or "not running".

## 3.124.46 — container 2.84.77

A seat picked in the `ccy --teams` chooser that no session ever used starts a new conversation,
said, instead of the 64 refusal 3.124.45 gave it; a picked seat with a recorded conversation
resumes it, and a seat named in `--teams` keeps the refusal naming `--fresh` (issue #423 with
#417). The image is unchanged.

## 3.124.45 — container 2.84.77

**Default changed: a plain `ccy --teams <seats>` now resumes the seats' conversation.** Before,
it started a fresh one. A script or habit that relied on a fresh start must add **`--fresh`**
(issue #417, register R4 of Plan 00265).

- The conversation is recorded **per seat**, in the checkout's
  `.claude/ccy/seat-conversations/<team>/<seat>.json`. The launch writes it, and the session's
  end carries the conversation it ended in into it, so a clean `/exit` (which removes a teamchat
  session's own state) no longer loses it. A launch naming a subset or a superset of a session's
  seats resumes when every named seat with a record agrees; a named seat with none is then
  recorded too.
- With no conversation to name, the launch exits **64** naming the case (no session held the
  seats, none recorded a conversation, the records disagree, or the transcript is missing, with
  its expected path) and the two ways on: the repair,
  `ccy-teams seats conversation <seats> --set <id>`, and `ccy --teams <seats> --fresh`.
- `--resume <id>` other than the recorded one is refused unless **`--rebind`** is given. A
  restore, `ccy-teams restart` and the supervisor's relaunch resume the session's own
  conversation and move the record to it without `--rebind`.
- `ccy-sessions restore` resumes a seated session by its seats' record when its own is gone,
  instead of starting it fresh; a fresh restore of a seated record passes `--fresh`.
- The `--continue` refusal names the plain `ccy --teams <seats>` (and `--fresh`), not an id. The
  bare `ccy --resume --teams <seats>` picker is unchanged.
- `ccy-teams create`'s first session of a new team starts with `--fresh`.

## 3.124.44 — container 2.84.77

`ccy --teams <team>` and `cc --teams <team>` (or a bare `--teams`) on a teamchat team no longer
take a seat a running session holds, which made the launch exit 75 (issue #423). The checkout's
seats of the team are listed with whether a session holds each, the lowest free seat is the
default (a new seat when none is free), and choosing a held seat re-attaches the session holding
it (or switches the terminal to it inside ccy's tmux) instead of starting one. A new seat is not
yet added by the launch: it names `ccy-teams seats add <team>`. When a re-attach cannot be made,
when nobody is at a terminal to choose (a headless launch), and when a named seat is held, the
refusal lists the seats, which are held, and the command for each way on: a free seat's launch,
the held session's re-attach (`ccy-sessions`, or `ccy-sessions restore` for one not running),
and a new seat. The launcher's Go front builds from
`ccy-teams`' seat-state package, hence the bump; the image is unchanged.

## 3.124.43 — container 2.84.77

3.124.42 and 3.124.43 are one change (issue #411): 3.124.43 brings the launcher library back
under its bash size record.

## 3.124.42 — container 2.84.77

A session launched with a bare `ccy --resume` (Claude Code's picker), such as
`ccy --resume --teams <seats>`, is no longer recorded by a restore as resuming the flag after
it (issue #411). The image is unchanged.

- **A bare `--resume` names no conversation.** `ccy-sessions restore` (and the launcher
  library's `ccy_registry_resume_id`) took the word after `--resume` or `-r` as its id whatever
  it was, so the restore manifest named `--teams` as the conversation such a session resumes.
  The word is now its id only when it is not a flag, as the restart's relaunch already read it;
  `--session-id`'s value is no longer read as anything else. The session itself is still
  started from its recorded conversation (`conversation.json`), or refused with the reason when
  none is recorded; this only changed what the manifest and `verify-restore` name.
- **One reader of the selectors.** The Go side reads claude's conversation selectors only
  through the registry's one parser, held by the new project rule `project_selector_parse`.

## 3.124.41 — container 2.84.77

A teamchat v2 member's SessionStart is usable again, and `/exit` no longer ends with exit 78
(issue #394). The image is rebuilt for its `teamchat`.

- **The hook reads only what it uses.** `teamchat hook` parsed Claude Code's whole payload with
  the Matrix wire's strict parser, so one member it never reads (a float, an integer past 2^53,
  a repeated key) made the payload unusable (`json`). Every SessionStart was refused: the link
  never said `started`, the keeper exited 78 at every `/exit` and the seat was marked
  launch-failed, and `session.json`'s `source` read `startup` where it should have read
  `resume`, `clear` or `compact`. Now only `session_id`, `transcript_path` and the event's own
  field (`source`, `stop_hook_active`, `reason`) are judged; any other member is ignored. A
  field the hook reads, given twice, is still refused as `json`.
- **A new Go rule, `project_foreign_strict_parse`**, refuses any other input from outside
  teamchat's protocol (stdin, an environment variable) parsed by that strict parser.

## 3.124.40 — container 2.84.76

`ccy --teams <seats> --continue` (or `-c`) is still refused (exit 64, owner's ruling Q67), but
the refusal now names the right conversation (issue #409). `ccy-teams` is rebuilt on the host;
the image is unchanged.

- **The id the seat's session recorded.** The refusal prints the exact
  `ccy --resume <id> --teams <seats>`, with the id recorded by the session of this checkout
  that held every seat named: on agent-bus, the session whose keeper's `applied.json` shows
  the seats held, and its `conversation.json`; on teamchat, the session whose `desired.json`
  in the seat store names them, and its link's record. Both are read as `ccy-sessions restore`
  reads them, transcript included. The old hint ("the seat's last transcript") is gone: the
  newest transcript may be another seat's, the hazard Q67 refuses.
- **New verb `ccy-teams seats conversation <seat>@<team>[,...]`**, run from the checkout,
  prints that id alone on stdout. It refuses (exit 1) when no session held the seats, none
  recorded a conversation, more than one did, or the id is recorded by another session too (a
  stale record): each refusal names the sessions, their seats and when each record was
  written, the newest marked but not chosen.
- **No id: the picker.** When none can be named the refusal gives the reason and points at a
  bare `ccy --resume --teams <seats>` (owner's ruling Q70), which reaches Claude Code as
  `--resume` with nothing after it, so its own picker runs; the seat's SessionStart hook
  records the conversation picked. The arguments are still never rewritten and nothing is
  resumed on its own.

## 3.124.39 — container 2.84.76

`ccy-teams seats abandon` no longer refuses every run because of a regular file under the seat
store's `control/` (issue #404). `ccy-teams` is rebuilt on the host; the image is unchanged.

- **Its known-team check reads only session folders.** The launcher's `disconnect.log` sits in
  `control/` beside the session folders; the check read it as a session, could not, and refused
  with 78, so every run needed `--allow-known-team`. A regular file is now skipped, a symlink is
  judged by its target (a session folder linked into place is still read), and anything else (a
  broken symlink, a socket, a named pipe) is refused as a source that cannot be read, naming it.

## 3.124.38 — container 2.84.76

A teamchat seat of a team whose server is gone for good can now be released, on the owner's word,
and a run with nothing to release there says so (issue #386). A session record whose file is not named after its `name=` (one edited or renamed
by hand) is acted on through the file it was read from (issue #398, after #396), and the daily
Claude Code update check says when the image's Claude Code is newer than the newest screen
capture (issue #397). `ccy-sessions`, `ccy-teams` and the `claude-yolo` front are rebuilt on the
host, and the image is rebuilt for its copy of the seat store. (3.124.32 to 3.124.37 and
containers 2.84.73 to 2.84.75 were steps on the branches, including an automatic abandonment
that was withdrawn, and were never deployed.)

- **`ccy-teams seats abandon <team> [<member>...] --reason "<text>" [--allow-known-team <team>]`.**
  Run in the checkout the seats were taken in. It releases the team's held seats (or the members
  named) without a logout and without contacting any server: the session's copy of the seat and
  the pool's `held/` go to quarantine as a release moves them, and `released.json` records
  `abandoned` with the reason, the caller and the time. One line per seat on stdout.

- **Its refusals**: no or empty `--reason` (64); nothing of the team held in this checkout's
  pool, as when run from another directory or for a mistyped team (78, naming the team and the
  pool); a team with a status record on this machine, one a session's `desired.json` lists, or a
  source that cannot be read, unless `--allow-known-team` repeats the team (78, naming the file);
  a seat whose member link of that team is running, or whose seat lock cannot be looked at (75).
  A pool that cannot be read is exit 1. A session once launched with the team keeps it listed
  until relaunched, so after a purge or rename the override is the expected route; a session
  directory with no `desired.json` lists nothing. The check is per team: a session's live seat
  of another team neither blocks it nor is touched.

- A release (a session's end, the seat sweep) is unchanged: only a logout the server confirms,
  or a token it no longer knows, ends it; every other failure is retried.

- **Ending a session** (the `ccy-sessions` picker's End, `ccy --stop`'s hard stop, a
  `ccy --teams` launch that forgets its record) removes every record answering to the session,
  each by its own file, and never another session's record that happens to sit in the file
  named after it. Before, the record survived as a stale record the next restore failed on.

- **A restored or restarted session's trampoline** removes the file its record was read from
  when the session ends. Its stop file stays named after the session (issue #401), where
  `verify-restore` and `ccy-teams restart` read why an unattended launch stopped.

- **The refusals** of `restore`, `restore --check` and `declare` name the file the record was
  read from. A `declare` refused before any record exists names no file, since none is kept.

- **ccy-teams** names an unreadable record by its file.

- **The daily Claude Code update check** now reports when the image's Claude Code is newer than
  the newest screen capture the idle checks were tested on (issue #397). A newer Claude Code may
  draw a layout no capture shows, as #391's did, so the check says on stderr to take a mid-turn
  and an idle capture (`tmux capture-pane -p -e`), redact them keeping the layout and every
  escape, and add them as goldens named for the version. It is a report: the update check
  carries on as before. The captures are built into the front, so the comparison needs no
  checkout and no network; versions compare numerically per component.

## 3.124.31 — container 2.84.72

A teamchat hook input that could not be used now names the hook it came from (issue #394), and
`ccy-sessions verify-restore` says why a restored session is still `SETTING-GOING` (issue
#395). The image is rebuilt for its `teamchat`; `ccy-sessions` is rebuilt on the host.
(3.124.26 to 3.124.30 and containers 2.84.69 to 2.84.71 were steps on the two branches and
were never deployed.)

- **link.log** says `link: a hook's input was unusable at <event> (<reason>, <n> bytes); <count> so far`, where `<event>` is Claude Code's hook event (`SessionStart`, `UserPromptSubmit`,
  `Stop`, `SessionEnd`) and `<n>` the bytes the hook read: a size, never the content.
- **session.json** keeps the latest as `unusable.hook_last` (event, reason, bytes), and
  **status.json** carries it as `unusable_hook_last`.
- **The status line** reads `teamchat hook input unusable: <n> (last: <event>, <reason>, <bytes> bytes)`.
- **A session still waiting to be set going is explained.** For each session that
  `set-going` has not yet typed into, verify-restore says on stderr whether a
  `ccy-sessions set-going` is running to do it, or that none is and `ccy-sessions set-going`
  is the command to run once the boot's own set-going unit has ended. Skipping set-going is no longer the advice: since 3.124.23 (#391) it
  sees a running turn in the newer Claude Code layout and does not type into it.

## 3.124.25 — container 2.84.68

One stale session record no longer fails every restore on the host (issue #396). Host only:
`ccy-sessions` is rebuilt by `play-claude-yolo.yml`; the image is unchanged from 3.124.21.

- **`ccy-sessions restore [--dry-run] [NAME...]`.** With names, only those records are
  restored and judged, so a caller restoring one session gets that session's verdict; a name
  with no record is a usage mistake (exit 64) and nothing starts; after `--` a name may start
  with `-`. This boot's restore manifest keeps its entries for every session not named, so
  `set-going` and `verify-restore` still see them. With no names, every record, as before.
  `restore --check` still judges every record.
- **A stale record is named as one.** A record with no conversation to resume that is not
  marked `fresh-if-no-conversation` can never be restored; its message says so and how to
  remove it.
- **`ccy-sessions forget [--] NAME`** removes that one record (`<name> FORGOTTEN`): the file it
  was read from, whatever that file is called. Refused while a live session has the name, or
  when two records answer to it.
- **`restore --dry-run` is a gate.** It prints `would fail <name>: <why>` on stdout for each
  record that would fail, and exits 1 when there is one.

## 3.124.23 — container 2.84.68

The host tools that wait for a session to be idle see a running turn in the newer Claude Code
screen layout (issue #391). The image is unchanged from 3.124.21.

- **A turn is seen wherever Claude Code shows it.** Newer Claude Code puts "esc to interrupt"
  in the mode line under the input box, and its spinner line above the box carries no hint, so
  `ccy-sessions set-going` and `wind-down`, `ccy --stop` and the team restarts read a running
  turn as idle and could type into it. A pane is now busy when the hint is below the box, in
  the status lines above it, or when a spinner line (its glyph at the start of the line) is
  within 12 lines above it. Real captures of Claude Code 2.1.331, idle and mid-turn, are its
  test goldens.

## 3.124.21 — container 2.84.68

A session's own take that stopped part way is taken again at its next launch (issue #393). The
image is rebuilt for the `teamchat` it carries.

- **An unfinished take is not kept.** A launch kept any seat whose held/ named its session, so a
  session whose take had stopped after held/ was made (a homeserver that did not answer) started
  with no seat directory. A launch now keeps a seat only when the session's keeper holds it or
  its seat directory is there; otherwise the take runs again, releasing the leftover first.

## 3.124.20 — container 2.84.67

A teamchat seat is no longer taken for a session that has no ccy session record (issue #393).
The image is rebuilt for the `teamchat` it carries.

- **A take needs the session's record.** The seat sweep releases any holding whose session has
  no record in ccy's session registry, every minute, even while the session's keeper holds the
  seat. A launch with `--teams` from a pane already on ccy's tmux, or with no terminal, writes
  no record, so its seat was moved out from under it about a minute after it started, and the
  session went on unable to send. The seat store now refuses such a take before anything is
  made (`seat.ErrNoRecord`), and `ccy --teams` stops with exit 78 naming the starts that write
  the record: ccy (or cc) at a terminal outside ccy's tmux, or `ccy-sessions declare` then
  `ccy-sessions restore`. A restart and a restore keep their record and take as before.

## 3.124.19 — container 2.84.66

A seat no longer wedges its store after a ping is delivered over the socket (issue #392). The
image is rebuilt for the `teamchat` it carries.

- **A ping delivered over the socket is ledgered with its verb.** The written-yes write after
  the user line and the proof's write built the ledger entry without the ping's verb, which the
  store requires (n3d-D30), so every write that settled the delivery was refused. The link
  retried it every proof round: high CPU, a fast-growing `link.log`, and the item left pending
  and `written: unknown`. Every entry is now built by one constructor, `state.LedgerOf`, and
  the project rule `project_ledger_built_by_hand` holds that.
- **A wedged seat recovers with no hand edit.** The refused write never reached disk, and the
  item kept its verb in `pending`. When the session is relaunched on the rebuilt image, the item
  is returned to pending as a repeat, so the session sees that ping once more, and the fixed
  link then ledgers it.

## 3.124.18 — container 2.84.65

No launch fails falsely on a lost process-substitution child (issues #321, #322). The image is
unchanged.

- **Line-based listings are captured first**: the GPU device flags, every network listing (the
  project's engine, the other engine, the re-scans after a compose start, the any-network
  offer and the compose wait in `lib/network-management.bash`), the IdentityFile lines of an
  ssh alias, and the launch and replay arguments of a tmux session (and `cc`'s arguments).
  Each was read through `< <(cmd)` with `wait "$!"` collecting `cmd`'s status, and bash can
  reap the substitution before that wait, which then fails ("pid N is not a child of this
  shell") and stops the launch. It failed a CI run at the GPU device flags. bash always waits
  for a command substitution, so the capture's status is checked as before, and a failing
  listing still stops the launch.
- An empty listing is no entries, as before. Each argument builder is given last arguments it
  always prints whole, cut off again after the capture, so an empty last argument to a
  tmux-insulated session or to `cc` is kept, and no arguments stay none.
- The NUL-separated readers (the teams canonical arguments and the restart arguments) keep
  `< <(...)` with their wait, since a variable cannot hold a NUL.

## 3.124.17 — container 2.84.65

The image carries a fixed `teamchat` (issue #385).

- **An admin redaction in the questions room is built for once.** When the questions index build
  reaches the head, the sync's first questions batch can start behind it. An unlimited timeline
  was folded whole, so a redaction the build had already met was folded again and owed a second
  full rebuild. The sync now skips through the index's last folded event on an unlimited timeline
  too, as it already did on a limited one (SPEC-n3f, the first questions batch).

## 3.124.15 — container 2.84.64

The memory caps on a host under 20 GiB of RAM (issue #383). The image is unchanged. 3.124.14
was this change's first step on its branch and was never released.

- **A container's default memory cap is the agents slice's `MemoryMax`**, read from the unit
  the play installs, instead of being worked out again from the RAM. The one host_vars setting
  `ccy_agents_slice_memory_max_mb` therefore sets both the slice and each container's cap, for
  every launch path, `ccy-sessions-restore.service` included. `CCY_MEMORY_MAX` still overrides
  it. A slice unit with no `MemoryMax=<n>M` line, or one under the floor or over the RAM, is
  refused, naming the play or the setting.
- **Small hosts get a slice.** The play's default is the RAM less 16 GiB as before; where that
  leaves under 4 GiB, 4 GiB, or three quarters of the RAM where that is less. Every machine from
  a 4 GiB server up gets a cap, and the cap never shrinks as the RAM grows. Hosts with 20 GiB or
  more are unchanged. The slice throttles 1 GiB below its max, or a quarter below on a slice
  under 4 GiB.
- **The floor is 2 GiB** (was 4 GiB), and `--memory-reservation` is 2 GiB below the cap, or
  half the cap where that is less.
- **The play refuses before it changes anything.** Its slice-size assert is now its first task,
  so a refused machine keeps the launcher it had; before, it failed with the new launcher
  installed and no slice, and every launch was refused.

## 3.124.13 — container 2.84.64

The agent team bus v2 batch (Plan 00209) and the container memory and pids caps (Plan 00263).
It was built in steps on parallel branches, the questions verbs, host `cc` on teamchat and the
caps, and merged on the v2 integration branch. Their intermediate numbers, 3.122.51 to 3.124.12
and containers 2.84.44 to 2.84.63, were never
released, and some were used by more than one branch; this entry is the one release of all of
it. The image carries the new `teamchat`.

- **Every team member reads the questions room, and a human's answer reaches the seat that
  asked** (backlog R0 step 7, issue #364). Each non-parked member is invited to the questions
  room; its power levels let only the humans and the coordinator post, and a worker joins only
  to read a post by its ID, so `teamchat verify --room questions` works for it. When a human
  answers a question asked for a worker (`ask-human --for`), the coordinator's link relays it to
  that worker at once, once across restarts; the worker's link fetches the human's own post and
  delivers it as HUMAN with `room: questions`, the question and a `relayed by:` line. A relay
  that does not name a team human's post is dropped. A relayed answer survives a restart of the
  link or its sync, keeping its question and `relayed by:` line, is never lost to the receiver's
  rate limit, and its `reply:` line is `teamchat say --to-coordinator`.

- **No answer is lost to a shared millisecond.** Two posts can carry the same server time; a
  room's floor was that time alone, so a post sent in the same millisecond as the one before it
  (an owner's answer, say) was taken as already seen and never delivered or relayed. A floor now
  names the events at its millisecond already taken, in the seat store (`floor_ids`) and in the
  room's marker, and a restore's export of what it loses keeps the events of the backup's own
  millisecond. Rule `project_floor_by_time` holds the class. More than 128 events in one
  millisecond no longer jam a seat's sync: its floor then falls to just below that millisecond,
  and the events fetched again are dropped as already held.

- **A host kit built by another Go toolchain is assembled again.** `teamchat kit assemble`
  kept a kit whose parts were all present, so the same source built by an updated Go left the
  old binary in place and the play's hash check failed on every run. A kit is now whole only
  when every file holds the bytes this build writes; otherwise it is replaced atomically.

- **A room the code was not written for is refused, never taken for main.** `teamchat reply`
  to a post in the reports room, and a fetch, read or restored item of a room other than main
  and questions, is refused naming the room. Rule `project_room_default` holds the class.

- **A seat's duty, and `teamchat whoami`** (PROPOSAL-seat-kinds.md). A v2 seat is a
  coordinator, a worker or a host in each team it holds; a team can set a member's duty in
  `duties`. The duty comes from the host in the session's desired membership and is shown in
  `status.json` beside the seat's full handle. `teamchat whoami --json` prints each held seat's
  team, handle, role and duty, for the hooks daemon's role probe.

- **Host `cc --teams` on teamchat** (Task 5.1, DESIGN-host-cc-v2.md).

  - `ccy-teams internal cc-run` is host `cc`'s session as one command word on both systems. On
    agent-bus it runs what `cc-teams.bash` ran (the same program, arguments and settings bytes).
    On teamchat it takes the seats as a ccy launch does, runs
    `teamchat run --claude --kind host` with the seat store's session roots, and ends the
    session as ccy does (any status: record removed, seats released; SIGHUP or SIGTERM: seats
    kept). A host launch with no tmux session name, or a list on both systems, is refused.
  - The host chooser offers teamchat teams, and the Matrix consent names a teamchat seat by its
    pool handle.
  - `teamchat kit assemble`: the install play has the member program place its host kit whole
    (program, plugin, hooks, skill and settings). The kit is assembled beside its directory and
    renamed into place. A whole kit is left alone and anything else is replaced, so a failed run
    is repaired by the next one. The play fails unless every part is there before the kit's
    `current` link moves.
  - `teamchat run --extra-settings FILE`: a `--claude` launch may name one settings file of its
    own user, merged under the kit's settings (the kit's keys win). A file that sets
    `crossSessionInbound`, `hooks` or `statusLine`, is a link or another user's, or is no JSON
    object is refused (78). Host `cc` passes its deny rules this way.
  - `cc-claude -- claude <args>` is the wrapper form `teamchat run` uses. Any other first `--`
    goes to claude unchanged, so `cc -- <prompt>` works as before.
  - `teamchat reach` inside a `run --state` session: the keeper records the run's state root,
    and `reach` reads the team's bundle below it.
  - A teamchat session's conversation is found: `ccy --stop`, the boot restore and its check, a
    team restart and a wind-down read it from the seat store, not as a v1 session's.

- **The host seat's lane: deny rules on every `cc --teams` session** (Plan 00263 owner decision
  D3). This applies to agent-bus (v1) sessions as well as teamchat ones, and to every seat
  whatever its duty. cc's deny file stops a host seat running `go test`, `go build`, `go vet`,
  `golangci-lint`, `make`, `pytest`, `npm test`, `semgrep`, `podman build`, `ansible-playbook`
  and the QA scripts that run tests or builds (`qa-all`, `qa-changed`, `qa-go-qa`, `qa-go-deps`,
  `qa-go-vuln`, `qa-helper-tests`, `qa-plan-tests`, `qa-hook-handlers`). That work belongs in a
  container. The light `qa-deployed-drift.bash` stays allowed. Plain `cc` without `--teams` is
  unchanged.

- **The questions verbs** (backlog R0, DESIGN-questions-v2.md).

  - The link and the command line serve `ask-human` (a `Why a human:` section, `--for`,
    `--check` sends nothing, `--skeleton`), `thread` (notifying by default, quiet with
    `--note`), `close`, `retitle`, `bump` (answered and recently notified questions are
    skipped) and `questions --waiting/--for/--digest`.
  - The coordinator's questions posts are numbered in order and counted, and the coordinator
    is told once of a post that was not counted. The question index is rebuilt after an admin
    redaction.
  - A human's reply attaches to its question, top level included. A size refusal names the
    size and the limit.
  - `teamchat verify <id> --room questions` checks an answer in the questions room.
  - The teamchat skill teaches these verbs. A question's reminder says `teamchat bump Q<n>`.

- **Every ccy and ccc container is capped, so a runaway session cannot take the host down**
  (Plan 00263, stage 1a pulled forward). Every container ccy runs (the session, the help,
  version and update probes, the token check and sign-in) and both of ccc's are started with
  one limit set: `--cgroup-parent agents.slice`, a pids limit of 16384 (was 4096), a memory cap
  of the machine's RAM less 16 GiB (`--memory`), and `--memory-reservation` 2 GiB below it
  (on cgroup v2 that is `memory.low`, a reclaim protection, not a throttle). `CCY_MEMORY_MAX`
  overrides the cap per machine; it cannot turn it off. A machine where RAM less 16 GiB is
  under 4 GiB is refused, naming `CCY_MEMORY_MAX`. `agents.slice` (installed by
  `play-claude-yolo.yml`: `MemoryMax` RAM less 16 GiB, `MemoryHigh` 1 GiB below) caps all of
  them together; a host without its unit is refused. A running session keeps its old limits
  until it is restarted. See [Container limits](ccy.md#container-limits).

- **systemd-oomd no longer kills desktop apps on memory pressure.** Fedora's default
  `ManagedOOMMemoryPressure=kill` on `user@.service` is set back to `auto` by a system drop-in
  (`play-systemd-user-tweaks.yml`); the old user-manager drop-in never applied.

- **`--continue` with team seats is refused** (owner's ruling Q67), exit 64, naming
  `ccy --resume <conversation id> --teams <seats>` and where to find the id; ccy never rewrites
  the arguments.

## 3.122.50 — container 2.84.43

- **A lone Enter is no longer lost to tmux copy mode either** (Plan 00257). 3.122.49 took a pane
  out of copy mode before a line was typed, but four Enters pressed on their own still went
  straight to the pane: the answer "Exit and stop tasks" to Claude's "Background work is
  running" question when ccy-teams shutdown, `ccy --stop` or ccy-sessions' Close types `/exit`,
  and the second Enter given to a `/exit`, `/compact` or wind-down line still in the box. In
  copy mode the mode took it, the question was counted as answered, and the timeout that
  followed blamed the question's cursor or "a second Enter". Each now takes the pane out of copy
  or view mode first. Under any other tmux mode no Enter is pressed, and the session fails
  saying what was not answered or entered again, and that it is still running. Typing a line
  into a pane that enters a mode mid-line is now described accurately: a key of the line can end
  the mode, so the box may hold the line's tail. The image is unchanged.

## 3.122.49 — container 2.84.43

- **A line typed into a session is no longer lost to tmux copy mode** (Plan 00257, wind-down
  triage). When someone attached to a session had scrolled back, its pane was in copy mode:
  every key typed went to the mode, while the screen beneath still showed an empty input box,
  so ccy-teams wind-down and shutdown, `ccy --stop`, ccy-sessions' Close and wind-down and the
  restore's set-going could report a line as typed, or a session as compacted, that Claude never
  received. Before typing, the pane is now taken out of copy or view mode. A pane in another
  tmux mode (a tree or buffer chooser), or one that stays in its mode, fails with nothing typed.
  A pane that enters a mode while the line is being typed fails with no Enter pressed, and the
  report says the line may be lost.
- **ccy-teams no longer prints a container-checkout warning when it opens** in an LXC
  container's checkout. Opening the list starts no session. The refusal is still shown where a
  session would start from that folder: the list's header ("A new ccy session is unavailable:
  …") and a row's Start line. The image is unchanged.

## 3.122.48 — container 2.84.43

- **A close now says what happens at its bounds** (Plan 00257 Q52 review). The Close question
  and progress line in ccy-sessions, `ccy --stop`, its `--help` line and the `ccy-teams shutdown`
  preview said a turn "is never interrupted", but a host session still not ready at the bound is
  stopped. They now say: a turn is given up to 300 s from the start of the wait and is never
  interrupted while it runs; a prompt never seen busy gets 30 s; a session still not ready then
  is stopped (its tmux session killed) on the host, or left running in its LXC container and
  reported failed. `docs/ccy.md` describes the same waits. No behaviour change; the image is
  unchanged.

## 3.122.47 — container 2.84.43

- **No behaviour change.** The wording of a close's timeout note (3.122.46) is now chosen by a
  switch over every screen state, not by comparing with "busy", as the project rule
  `project_screen_state_compared` requires. The image is unchanged.

## 3.122.46 — container 2.84.43

- **Closing a session waits up to 300 s only for a turn it has seen running; a pane with no
  prompt still gets 30 s** (Plan 00257 SPEC-team-close D2, TC8, TC12; sessclose C4, C8, G2; Plan
  00201 SPEC-shutdown SD10, SD12). This applies to `ccy-teams shutdown` (the team row's Close every
  session), `ccy --stop` and ccy-sessions' Close, with or without `--no-compact` (Close it
  without compacting): each waits for a running turn to end, up to 300 s, never interrupting it,
  before it types `/compact` or `/exit`, and `--no-compact` no longer cuts a turn off. A pane that
  shows no prompt and has not been seen in a turn (claude starting, a dialog, a hung screen) is
  given 30 s, as before 3.122.45, which had made it wait 300 s too. Once a turn has been seen,
  the wait stays 300 s even if the pane then shows no prompt (a dialog of that turn). The note
  says which case it was: on the host "a turn was still running after 300 s" or "its prompt was
  not ready within 30 s" (then the session is stopped); in an LXC container "busy past the bound"
  or "no prompt", left running. `ccy --stop`, the Close question and progress line, and the
  shutdown's preview now say that a turn is given up to 300 s. The image is unchanged.

## 3.122.45 — container 2.84.43

- **Closing a session never interrupts a turn** (Plan 00257 SPEC-team-close D2, TC8, TC12, the
  owner's answer to Q52; sessclose C4, Plan 00201 SPEC-shutdown SD10). `ccy-teams shutdown`
  (the team row's Close every session), `ccy --stop` and ccy-sessions' Close no longer press
  Escape at a busy box: they wait for the turn to end and the box to be ready and empty, up to
  300 s (was 30 s after the Escape), the same bound the team's Compact every session gives a busy
  session. A box still busy then is stopped as before on the host ("its prompt was not ready
  within 300 s"), and in an LXC container fails as "busy past the bound", left running. Unsent
  text is still never typed over. The image is unchanged.

## 3.122.44 — container 2.84.43

- **ccy-teams' team row names its two lines that act on every session by what they do**
  (Plan 00257 SPEC-team-close D1, the owner's answer to Q52). "Shut down every session of
  `<team>`" is now **Close every session of `<team>` (compact, then exit)**, and "Wind down the
  team's sessions" is now **Compact every session of `<team>` (stays open)**. Their questions
  follow: crumbs `<team> › Close`, "Close N sessions of `<team>`?", and `<team> › Compact`,
  "Compact N sessions of `<team>`?". The commands keep their verbs: `ccy-teams shutdown` and
  `ccy-teams wind-down`. The image is unchanged.

## 3.122.43 — container 2.84.43

- **Shutting down a v2 (teamchat) team says a host seat's run ended only when it can tell**
  (Plan 00257 SPEC-team-close TC2, TC12). A seat whose holding names a session is "no session
  running" (exit 0) only when that session's seat lock is free and no live ccy session has its
  name. A seat lock not there yet (a launch writes the holding before its keeper makes the
  lock, so the session may still be starting), a lock the probe refuses, or a free lock with a
  live session of the same name is now not reachable (exit 1), with that reason, and nothing is
  typed. Each holder's seat lock is checked again once the question is answered, just before
  its close begins; one that
  changed while confirming is not reachable and not typed into. A seat store pool entry that is
  not a checkout's pool is named once and the other checkouts are still read, so a live holder
  there is closed (the run still exits 1). The message no longer says when the seat sweep
  releases a crashed holder's seat. The image is rebuilt: the seat store package it builds from
  answers what a seat lock says of its keeper.

## 3.122.42 — container 2.84.42

- **Shutting down a v2 (teamchat) team closes a host seat's holder only while its run is live**
  (Plan 00257 SPEC-team-close TC2, TC12). A holding outlives a crashed or rebooted session, and
  tmux reuses names, so a later ccy session under the holder's name was sent `/compact` and
  `/exit`. A session is now closed only when its seat lock of the team is held, the seat store's
  own live-keeper test. A seat whose holder's run ended is named "no session running" (exit 0),
  with what the seat sweep does with the holding, instead of a session outside tmux (exit 1). A
  seat store pool entry that is not a checkout's pool is now an error, not skipped. The image is
  rebuilt: the seat store package it builds from gained the shared live-keeper reader.

## 3.122.41 — container 2.84.41

- **Shutting down a v2 (teamchat) team finds its host seats by the seat store's holdings**
  (Plan 00257 SPEC-team-close TC2, TC12). A ccy session is closed only when a holding of the
  team's seat names it, the same answer the launcher's exit acts on; a desired membership is
  no longer asked, since it outlives its session and a later session under the same tmux name
  was sent `/compact` and `/exit`. A seat held by a session outside ccy's tmux, or with a holding
  record that cannot be read, is now not reachable (exit 1) instead of "no session"; each member
  is named once. LXC seats' unit states are matched to their units by systemd's `Id`, not by
  position. The image is rebuilt: the seat store package it builds from gained the shared
  holdings reader.

## 3.122.40 — container 2.84.40

- **The ccy-teams board asks its v2 LXC seats' start lines once a refresh** (Plan 00257
  SPEC-team-close TC16). Whether each v2 LXC seat's row offers Start its session is asked in one
  round for the whole board: one container listing, one LXC path and one `systemctl show` per
  container for all its seats' units, instead of the three root calls per row. What is offered
  is unchanged. The image is unchanged.

## 3.122.39 — container 2.84.40

- **Shutting down a v2 (teamchat) team closes its host seats too** (Plan 00257 SPEC-team-close
  TC2, TC12). Each ccy session on this host whose desired membership, in the owner's seat store,
  names a seat of the team is closed as any host seat is (`/compact`, then `/exit`). A member
  with no session here has nothing to shut down when its seat is in this host's seat store, and
  is not reachable from here otherwise. A v2 LXC member that no entry of the team's LXC record
  names (a missing record included) is now not reachable, with the reason, instead of "no
  running session" and exit 0. The image is unchanged.

## 3.122.38 — container 2.84.40

- **A tmux server or session is read as gone only in tmux's own words** (Plan 00257
  SPEC-team-close TC12). ccy-teams, ccy-sessions and the session close read "no server" or "no
  session" only from tmux's exact answer with its exit 1. Before, any "No such file or directory"
  counted, which lxc-attach, runuser or env print too when an LXC seat's tmux is never reached, so
  shutdown named such a seat "no session running" and exited 0; it is now not reachable, with the
  reason, and exits 1. A new project rule, `project_tmux_gone_text`, keeps the reading in one
  place. The image is unchanged.

## 3.122.37 — container 2.84.40

- **Starting a v2 LXC seat's session never restarts one that runs** (Plan 00257 SPEC-team-close
  TC16, SPEC-n3 SU4). The seat row's Start its session in its LXC container now runs
  `teamchat-admin lxc start --member <container>/<seat key>`, a new verb: the unit's failed
  state reset, then systemd's start, which leaves a unit that already runs as it is. Before, it
  ran `lxc restart` after checking the unit was not running, so a session that started between
  the check and the restart was ended. `lxc apply`'s offline line for a unit that is down names
  `lxc start` too. The image is unchanged.

## 3.122.36 — container 2.84.40

- **ccy-teams lists v2 (teamchat) teams and shuts their LXC seats down** (Plan 00257
  SPEC-team-close.md TC15-TC17). A v2 team is on the board from its status record, its
  homeserver unit's state and its members, an LXC seat with its container and whether its
  session was on the bus at the last health check. Its Shut down closes each LXC seat's session on the seat's own tmux server
  in its running container (`/compact`, then `/exit`; never stopped); its LXC seat's row offers
  Start its session where it can work, through `teamchat-admin lxc restart --member`. No v1 flow
  acts on a v2 team. A shutdown with only session-less or offline seats now says "has no running
  session" and lists them. The image is unchanged.

## 3.122.35 — container 2.84.40

- **ccy-teams' Shut down closes the team's LXC members' sessions too** (Plan 00257
  SPEC-team-close.md). An LXC member whose container runs is sent `/compact`, waited for, then
  `/exit`, in its session in the container through `sudo lxc-attach`, as a host session is. It
  is never stopped, nor its container or its unit: one that does not end is left running and
  named as failed ("exit refused", "busy past the bound"). A running container with no session
  in it has nothing to shut down; one `lxc-attach` cannot reach is named as unreachable.
  `sessclose` gained the container target and `tmuxccy` a server named by its socket's path
  (`tmux -S`), for a v2 LXC seat's own server.

## 3.122.34 — container 2.84.40

- **ccy-teams offers Start its session in its LXC container only where it can work**
  (Plan 00257). The line shows only on this host's LXC member whose `agent_bus_lxc_members`
  entry has `service: true`. Other hosts' members and members without a unit no longer show
  it. Nothing in the image changed: the declaration reader that gained the `service` flag
  (`src-go/internal/bus/declare`) is not built into the image, so the container version bump to
  2.84.40 was not needed, and it costs one image rebuild that changes nothing inside.

## 3.122.33 — container 2.84.39

- **The terminator's flood test is deterministic** (Plan 00257). `teamchat tls` has an
  unexported admission hook that tests wait on, so `TestT9AFloodAtTheCapHoldsNoSlot` dials the
  other source only once every flood connection is held or refused. Nothing a member or an
  owner sees changes.

## 3.122.32 — container 2.84.38

- **No LXC member's session starts with its container** (Plan 00257, the owner's order). Its
  unit has no `[Install]` section and `Restart=no`; neither the agent-bus play nor `lxc apply`
  enables, links or starts it, and each removes the boot start an earlier run set up, stopping
  that session. ccy-teams has a new line on an LXC member's menu, Start its session in its LXC
  container, which is the one start of a v1 member's session; a v2 seat's is
  `teamchat-admin lxc restart --member`.

## 3.122.31 — container 2.84.37

- **The TLS terminator relays a chunk whose size has spaces or tabs before its extension's `;`**
  (`5 ;name=value`), which RFC 9112 section 7.1.1 allows; a space after a size with no extension
  is still refused.

## 3.122.30 — container 2.84.36

- **The TLS terminator refuses a connection over its bounds at once**: the liveness check that
  made a source at its cap wait for its dead connections is gone. Dead connections are freed by
  the 2-minute idle limit while a member's link backs off and reconnects.

## 3.122.29 — container 2.84.35

- **The TLS terminator holds up to 1024 connections**, and one source address at most 256 of
  them by default (`connections_per_source`, 1 to 256), so by default no one address holds every
  slot. The terminator's descriptor limit grows with it.

## 3.122.28 — container 2.84.34

- **The TLS terminator's per-source cap is the team's own** (`connections_per_source`, 1 to 256,
  default 256; `teamchat tls --per-source`), and a source at its cap has its connections checked
  for life (a short TCP keepalive) before a new one is refused, so seats behind one address that
  reconnect after their host was suspended are let in.
- **The terminator's request gate is stricter**: a chunk size must be hexadecimal digits alone,
  and an HTTP/1.0 request with a transfer encoding is refused.

## 3.122.27 — container 2.84.33

- **teamchat's tests name each fake-clock timer by the function that arms it** where two limits
  share a value (`clock.(*Fake).AwaitDueFrom`, rule `project_shared_due`). A terminator test
  could be answered by the handshake's 10 s bound while it meant the first request's, and failed
  now and then on a loaded host.

## 3.122.26 — container 2.84.32

- **A line typed into a session counts as entered only when its box is seen empty or busy**
  (issue #288). `ccy-sessions` set-going, shutdown, `ccy --stop` and the team wind-down type
  through one submitter, which took any screen not showing typed text as "entered". A screen
  with no input box (a dialog, Claude Code's editor, a redraw) is no longer taken: the
  submitter keeps looking, and a screen that still has no box gets no further Enter; set-going
  reports it as a fault, and shutdown and the wind-down leave it to their bounded waits. When a
  line stays in the box after every Enter, the failure now quotes the box and the line Claude
  Code shows above it, such as "Removed 1 invisible character · review and press Enter to
  send". A line Claude Code holds for review is read as text still to enter, so the next Enter
  sends it. A new Go rule, `project_screen_state_compared`, makes every reader of the box name
  each state it can be in. No image rebuild.

## 3.122.25 — container 2.84.32

- **teamchat host fixes** (Plan 00257 Task B.5). The image's `teamchat` is built from packages
  this work changes: the TLS terminator (`teamchat tls`, which runs on the bus host, not in the
  container) relays only the Matrix API and refuses the homeserver's admin routes, bounds the
  connections each source address may hold and logs each refusal, and the shared host path
  names gain the health unit's drop-in. Nothing a ccy session does changes; the image is
  rebuilt once so its `teamchat` is this source's.

## 3.122.24 — container 2.84.30

- **gitx's watch-list calls change** (Plan 00258). The git calls only the old watch-list
  mirrors used are removed from `internal/gitx`, and the full-clone, fetch, fast-forward and
  shallow-clone calls of the new `watchlist` command are added. The ccy Go commands that link
  gitx are rebuilt; none of them calls what changed, and the image does not change.

## 3.122.23 — container 2.84.30

- **Go structs reordered so padding wastes no memory** (Plan 00245). govet's fieldalignment
  found 103 structs that padding made bigger than they needed to be. Their fields are reordered,
  and the analyzer now fails the Go gate on a new one. Some of the reordered packages are built
  into the image's `teamchat` and `pingbus-status-line`, so the image is rebuilt once. Nothing a
  session does changes. The JSON keys of status.json, the questions index and lxc-online.json
  come out in a new order; every reader decodes them by key.

## 3.122.22 — container 2.84.29

- **A teamchat launch runs on a host without agent-bus** (Plan 00209 Task 4.5(a), the v2
  cutover). The launcher refused every `--teams` launch when `agent-bus` (v1) was not
  installed, a teamchat-only list included. `ccy-teams internal seat-check` and `seat-take`
  already decide each list's system, so the launcher's own check is removed: an agent-bus list
  with agent-bus missing is refused there (78), naming `play-agent-bus.yml`, and a teamchat list
  never calls agent-bus. The launcher and `ccy-teams` change; the image does not.
- **`ccy --teams` chooses teamchat seats** (Plan 00209 Task 4.3). The team list shows this
  checkout's teamchat teams first, and a teamchat team, chosen or named alone, gets its one
  pool seat here, or the seat chosen of several; with no seat here it is refused (78).

## 3.122.21 — container 2.84.29

- **A question's type and a closed question's title** (Plan 00211 SPEC §8.2, §8.4; owner,
  2026-11-17). `pingbus ask-human --type T` shows the question's type as an icon after `Q<n>`:
  `decision` ❓ (the default), `action` 📨, `approval` 🔐, `suggestion` 💡, `confirm` ℹ️.
  `thread Q<n> --close` posts `✅ CLOSED — Q<n>` and edits the root it posted to
  `Q<n> ✅ CLOSED — ...`; `questions --retitle-closed` does the same once for questions closed
  earlier. The pingbus zipapp and its skill change, so the image is rebuilt once.

## 3.122.20 — container 2.84.28

- **stdin can be read as one request line followed by a stream** (issue #324, Plan 00209
  SPEC-carry SC-C2, sc-D11). `internal/stdinread` gains `ReadLine`: the first line, with the same
  notice, bound and terminal refusal as `Read`, and the rest of the input left unread.
  teamchat-admin's `ctl-child` reads its request through it, so `carry.place` can take a team's
  lost exports after its request. The package is built into the image's `teamchat` and
  `pingbus-status-line`, so the image is rebuilt once. Nothing a session does changes.

## 3.122.19 — container 2.84.27

- **teamchat's paths and state name the sealed carry of a team** (issue #324, Plan 00209
  SPEC-carry CN1-CN5). `internal/teamchat/paths` gains the seal, drill and import records, the
  root-only carry inbox and staging names, the archive cap's setting, and `TeamStateRoots`, the
  closed list of every path that holds a team's state; `internal/teamchat/state` gains
  `OpenOwnedFile`, the streamed twin of `ReadOwnedFile`. Both packages are built into the
  image's `teamchat`, so it is rebuilt once; nothing a session does changes.

## 3.122.18 — container 2.84.26

- **pingbus never waits in silence on stdin** (issue #260). A command run with no input in
  an agent's shell gets an open pipe that never ends, and `pingbus thread Q<n> --close` waited
  on it with no word. `pingbus` and `agent-bus` now read stdin through `helpers/stdin_text`,
  which says on stderr that it is waiting once nothing has arrived for a second. pingbus's
  text verbs refuse a terminal at once and give up after a minute. `thread --close` reads no
  stdin unless a note is asked for with `--note -`. The image carries `helpers/stdin_text/`,
  so it is rebuilt once. The Go commands read stdin the same way (`internal/stdinread`):
  `teamchat say`, `reply` and `report` give up after a minute of silence on stdin (exit 64,
  naming the bound), the hooks and status lines say they are waiting but are never cut off,
  and the launcher's questions (`ccy --build-lock`, the Enter that clears `--export-token`)
  keep taking piped answers but fail one that has not come in a minute; a typed answer is
  never bounded. `ccy --secret-screen` still shows its text as it arrives and says when
  nothing has come, with no bound, as what feeds it may first wait on a password.

## 3.122.15 — container 2.84.21

- **The `~/.ssh` key listings no longer fail a launch at random** (issue #321). Read through
  `< <(find ...)` and checked with `wait "$!"`, the listing's process was once reported as
  "not a child of this shell" under load, which failed the launch. Both listings now capture
  their output first, which bash always waits for, and check its status. The image is unchanged.

## 3.122.14 — container 2.84.21

- **The GitHub account keys are looked for at the top of `~/.ssh` only**, where
  `play-github-cli-multi.yml` writes them. With 3.122.13 a subfolder of `~/.ssh` that could not
  be read (a ControlMaster socket folder) refused every launch; an unreadable `~/.ssh` still
  does. When the listing fails, the gh account that was active before the probe is put back
  first. The image is unchanged.

## 3.122.13 — container 2.84.21

- **A command read through `< <(cmd)` that fails stops the launch** (issue #295). bash never
  checks the status of a process substitution, so a `podman network ls` that could not run
  read as "no networks", an unreadable `~/.ssh` as "no keys", and a failed argument builder
  as an empty argv. ccy and `cc` now collect each one's status with `wait "$!"` and stop
  with a message saying what failed. No `~/.ssh` is still no keys, and the other engine
  (docker under podman) not answering still skips its cross-engine check, now with a note
  on stderr. The image is unchanged.

## 3.122.12 — container 2.84.21

- **A dropped team's kept Element profile is named** (issue #299). Each Element profile the
  agent-bus Element play writes holds a marker file, `agent-bus-team`, naming its team. A
  marked profile of a team no longer declared, such as one last moved to Lightning, is never
  removed, as it may hold a signed-in session; the play shows it as kept for the owner to
  delete. The image carries `helpers/agent_bus/`, so it is rebuilt once. The launcher itself
  is unchanged apart from the versions.

## 3.122.11 — container 2.84.20

- **`pingbus`** names an unknown option (`unrecognized arguments: --to-coordinator,NAME`)
  instead of saying that `say`, `report`, `ask-human` or `thread` reads its message from stdin
  when the message was on stdin. The image carries `helpers/pingbus/`, so it is rebuilt once.
  The launcher itself is unchanged apart from the versions.

## 3.122.10 — container 2.84.19

- **A mouse click never answers a prompt** in a ccy session or a host `cc` session. The
  launcher passes `CLAUDE_CODE_DISABLE_MOUSE_CLICKS=${CLAUDE_CODE_DISABLE_MOUSE_CLICKS:-1}`
  into the container, and `cc-claude` sets the same default on the host, so a stray click (to
  focus a window, or to select text) no longer picks a permission answer or a menu item.
  Exporting the variable on the host overrides it, as with the other defaults. The image is
  unchanged.

## 3.122.9 — container 2.84.19

- **ccy-teams opens each team in its own Matrix client** (Plan 00254 Phase 6). A team opens in
  Lightning when its own `client:` says so, else when `agent_bus_matrix_client` does; otherwise
  it opens in Element, which stays the default. The menu, the set-up offer and every message
  name the client, and a person's session count is said to be of sessions on the homeserver,
  from any client. Setting a team up checks that client's launcher. The image is unchanged:
  the Go packages that changed (`declare`, `systemd`, `teams`) are built on the host only.

## 3.122.8 — container 2.84.19

- **`declare element-remote`** writes the client entry of an agent-bus team hosted on another
  machine (`base_url`, `ca_file`, `client`) in the host vars, without anyone opening the file.
  The image carries `helpers/agent_bus/declare.py`, so it is rebuilt once. The launcher itself
  is unchanged apart from the versions.

## 3.122.7 — container 2.84.18

- **An agent-bus team may open in Lightning** (Plan 00254 Tasks 5.2 to 5.4). The image carries
  `helpers/agent_bus/element.py`, which now accepts an entry's `client` (`element` or
  `lightning`) and writes Element's profile and launcher for an Element team only, and the one
  Matrix client list (`helpers/pingbus/matrix_clients.json`), which now names the folder
  holding each team's Lightning instance; the cc deny rules and the kit launcher name it too. So
  the image is rebuilt once. The launcher itself is unchanged apart from the versions.

## 3.122.6 — container 2.84.17

- **An `allowed-hostnames` file that cannot be read stops the launch** (issue #293). The
  launcher reads the rule under `check_allowed_hostname || exit 1`, which turns errexit off, so
  a file it could not open ran its read loop zero times and read as "no restriction": a `never`
  was ignored. It now names the file and stops. A last line with no newline is read too, so a
  `never` typed without one is honoured; it was dropped before, by the bash and by
  `restore --check`'s Go port alike. `restore --check` calls an unreadable rule file
  `UNRESTORABLE host-check-failed`, as the launch now stops on it.
- **Every launcher library loop that reads a file checks that the file could be read**: the
  project mounts file (an unreadable one was skipped, and the launch went on without its
  mounts), the restart budget, the session record and restore manifest readers and the usage
  headers. The new semgrep rule `bash-loop-redirect-unchecked` holds every shipped script to it.
- No image change.

## 3.122.5 — container 2.84.17

- **An agent-bus team entry may name `ca_file`, its CA on this machine** (Plan 00254 Task
  4.4). The image carries `helpers/agent_bus/element.py`, which now accepts and checks the key
  (an absolute plain path, `https` teams only), so the image is rebuilt once. The launcher
  itself is unchanged apart from the versions.

## 3.122.0 — container 2.84.16

- **`ccy-sessions wind-down` compacts every live session before a planned reboot, while its
  prompt cache is warm** (issue #290). Each session finishes a running turn (never
  interrupted), is sent `/compact` and has its end waited for, all within one deadline
  (`--wait`, default 600 s). The session is left running and its record kept: the reboot ends
  it and the restore brings it back on a small context. One line per session (`COMPACTED`,
  `COMPACTED-AFTER-TURN`, `NOT-FINISHED`, `SKIPPED`, `FAILED`, each with why); exit 1 if any is
  `NOT-FINISHED` or `FAILED`. The per-session step is `sessclose`'s new `Compact` (`CompactAll`
  for several against one deadline), the same compaction a close does without the `/exit`.
- **A restored session is never compacted after the reboot** (issue #290). `set-going` types
  `continue` whatever the context's size: a compaction after a reboot reads the whole context
  on a cold cache, so it is done before the reboot instead, by `wind-down`. The compact floor
  (`ccy_restore_compact_floor_tokens`) stays, for `ccy-teams wind-down` only. A transcript with
  no context size no longer leaves a session untouched (`context-unreadable` is gone), and a
  `compacting` entry an older set-going wrote is left for verify-restore to judge.
- **The self-update cycle winds the sessions down before it reboots**, in place of the last
  fixed minute of its countdown: after the one-minute warning it runs
  `ccy-sessions wind-down --wait 600` and reboots when that returns. Past the deadline it
  reboots anyway, and its result's detail names each session that was not compacted. An INT or
  TERM during the wind-down withdraws the warning, as in the countdown.
- No image change.

## 3.121.5 — container 2.84.16

- **`ccy-sessions restore --check` refuses the rest of what a launch would refuse from files**
  (issue #284), and so do `declare` and the self-update cycle's pre-reboot hold. Each was
  called `RESTORABLE` while its launch at boot stopped at once:

  - a recorded `--ssh-key` that is not a file: `UNRESTORABLE ssh-key-missing` (a relative one
    is looked for in the session's folder, where its launch runs);
  - a boot launch's container engine (the record's `--engine`, else podman) that ccy does not
    know or that is not installed: `engine-unusable`;
  - a recorded `--network` the boot launch's engine (the record's `--engine`, else podman: the
    restore unit is never given a shell's `CCY_CONTAINER_ENGINE`) does not list:
    `network-missing`. The engine is asked for its network list,
    read-only, as the launcher asks; a list that cannot be read is `network-check-failed`;
  - a project whose `.claude/ccy/allowed-hostnames` rules this host out (`never`, or no
    pattern matching it): `host-not-allowed`, by the launcher's own rule ported to Go
    (`internal/allowedhosts`). A rule file that cannot be read is restorable with a note,
    because the launch goes ahead then; a hostname that cannot be read is `host-check-failed`;
  - an SSH key passphrase file the restore would be given that cannot be used: every record is
    `passphrase-file-unusable`, as the restore starts nothing then. The file is the
    `CCY_RESTORE_SSH_PASSPHRASE_FILE` variable when set, else the one the restore unit's
    `ssh-unlock.conf` drop-in names;
  - a cc record when every token in the pool is past its stamp: `token-pool-expired`. A pool
    that cannot be read is restorable with a note, as cc then starts on the Desktop account.

  Not judged, because only a probe at boot can tell and they are often transient: a `--teams`
  seat held elsewhere, the boot network preflight, GitHub reachability and the `claude --help`
  flag check. A launch stopped by one keeps its record and `verify-restore` names it.

- **`ccy-teams restart` tells a refused start from a question.** A started session that does
  not take its seats has its pane read as `verify-restore` reads it: a launcher that stopped
  where nobody could answer fails at once with `NOT-STARTED <reason>` and the sentence it
  wrote, one that exited fails at once, and one still not seated after 180 s names the
  question it waits at, or says its screen shows none ccy knows.

- **The bash `ccy_restore_verdict` is removed** (`lib/session-registry.bash`), with its tests
  and its parity check against the Go `restore.Judge`: nothing has called it since
  `ccy-sessions` moved to Go. No image rebuild.

## 3.121.4 — container 2.84.16

- **The image is rebuilt only when the source its builder stage builds from changes, and every
  such change bumps the container version** (issue #285). `image-source-paths`, the key the
  builder stage is built at and the paths it takes from that commit, was all of `src-go`; the
  pre-commit container version gate counted only the Go the stage builds. So a change to
  another Go command rebuilt the image with the container version unchanged. The list is now
  generated by `scripts/git-hooks/lib/ccy-image-source-paths.bash` from the stage's own
  `go build` lines and `bundle.py`, as git pathspecs (the commands' packages by `go list -deps`
  for amd64 and arm64, test files excluded, the module files, `helpers/pingbus` and
  `helpers/agent_bus`), and the gate counts image inputs by the same list. A list that is not
  the script's output stops the commit (`CCY-IMAGE-SOURCES`,
  [QA.md](../CLAUDE/QA.md#ccy-image-sources)). The builder stage turns off globbing while it
  takes the paths. Rebuilt once for this version; after it, a Go change outside the image's
  three commands leaves the image as it was. A comment- or blank-line-only change to that source
  (a `helpers/pingbus` comment, say) now needs the container bump too, since it moves the key.

## 3.121.3 — container 2.84.15

- **`ccy-sessions restore --check` judges a ccy record's `--token`** (issue #283), and so do
  `declare` and the self-update cycle's pre-reboot hold: the record's token is found as the
  launch finds it and its usage read with the launch's own reader (`ccy-token-usable`'s). A
  token with no usage left is `UNRESTORABLE token-used-up`, naming the window and when it
  clears; a token that is gone is `token-missing`, one that has expired `token-expired`, and a
  usage check that fails (the launch stops on it too) `token-check-failed`. Usage that cannot
  be read stays `RESTORABLE`, with a note, as the launch starts on it.
- **A launch that stops where nobody could answer keeps its record** (issue #283). A boot
  restore or a restart's relaunch that stops for want of a person (a used-up token, a launch
  question, a key that needs a passphrase, a spent restart budget) now ends with
  `ccy_unattended_stop <reason> <sentence>` (`lib/unattended-stop.bash`): it writes the reason
  to the stop file the pane's trampoline names (`stopped/<session>` beside the registry,
  cleared on the next start) and exits 88 instead of 1. The trampoline keeps the session's
  record for 88 alone and holds the window on "did not start: nobody was there to answer, so
  its record is kept for the next restore". `verify-restore` and `set-going` report such a
  session `NOT-STARTED <reason>` (`token-used-up`, `token-select`, `ssh-passphrase-needed`,
  `restart-budget-spent`, `github-probe-unanswered`, ...) rather than `DEAD launcher-exited`, and the next restore
  starts it again. A restart's own faults (relaunch arguments that cannot be built, the
  history directory, the image update) still exit 1. The Semgrep rule
  `ccy-unattended-refusal-status` holds every unattended stop to `ccy_unattended_stop`.
  No image rebuild.

## 3.120.4 — container 2.84.15

- **The image is rebuilt only when its own source changes** (issue #277): the play keyed the
  `ccy-builder` stage on its checkout's HEAD, so every play run at a new commit rebuilt that
  stage and gave the image a new id, whatever the commit changed. It now passes the last commit
  that changed a path `image-source-paths` lists (`src-go`, `helpers/pingbus`,
  `helpers/agent_bus`), and records that commit in `/opt/claude-yolo/source-commit` for the
  launcher's rebuilds, so a commit that touches none of them leaves the image as it was and the
  play's "Detect Whether Claude YOLO Image Was Rebuilt" reports no change. The stage takes only
  those paths from the commit (`git archive`), so a build that reads any other path fails
  instead of building from source the key does not cover. The image is labelled
  `ccy-source-commit` with the commit. One rebuild, for the new label and stage.

## 3.120.3 — container 2.84.14

- **A record whose first restore would stop at the compose question is called unrestorable**
  (issue #270): `ccy-sessions restore --check`, and so `declare`, report a ccy record whose
  project has compose files and which holds no `compose=` answer as
  `UNRESTORABLE no-compose-answer`, naming `declare ... -- --compose start|skip`. A record
  launched with `--no-network` meets no compose question and is not refused. The restore itself
  still starts such a record, to be answered in its pane. `declare --help` says that
  `--compose start|skip` among CCY-ARGS becomes the record's `compose=` answer. In the pane, a
  provisioned record (`fresh-if-no-conversation=yes`) is said to be provisioned without a
  compose answer; only an unprovisioned one is said to maybe predate ccy 3.89.1.
- **A declared session that never took a turn starts fresh** (issue #270): its
  `conversation.json` names a conversation with no transcript, which the restore refused as
  `no-conversation`. A record marked `fresh-if-no-conversation=yes` now starts fresh then, as it
  does with no `conversation.json`, in the boot restore, its check and `ccy-teams` restart alike:
  one decision (`conversation.StartPlan`, held by the project rule `project_start_decision`).
  No image rebuild.

## 3.120.2 — container 2.84.14

- **A token or password ccy shows leaves no copy in the terminal's scrollback** (issue #261): a
  terminal keeps what its normal screen showed, and tmux a pane's history, so a secret printed
  there "once" stayed readable long after. `ccy --create-token` now shows `claude setup-token`'s
  output, which holds the new token, on the terminal's alternate screen, cleared when you press
  Enter (copy the token first if it is not picked up automatically), and a token pasted by hand
  is no longer echoed. The interactive token export does the same. The new front flag
  `claude-yolo --secret-screen` is how the bash launcher shows a secret: on a terminal the
  alternate screen, cleared on Enter; piped or redirected, the text as it is. In the image, the
  agent team bus's `agent-bus human password` shows the new password the same way. The image is
  rebuilt once.

## 3.119.10 — container 2.84.13

- **teamchat names the cause of a failed Matrix call** (issue #265). Before, the logs gave only
  its class, "the homeserver did not answer usably". That one text covers a TLS handshake that
  failed against the seat's pinned CA, a timeout and a refused connection alike.
  - Every such line now gives the class, then the failed call's own text: method, path, status
    and the fixed detail, never a token.
  - While a team stays down, a change of its cause is logged, at most once every five minutes.
  - A refused inbox socket is logged with the path the hook reported, the process chain the link
    walked and the socket Claude Code would place for each pid on that chain.
  - A health problem for rooms that could not be read names the cause, when it fits the record's
    bound.
  - The rule `project_class_without_detail` holds this. The image is rebuilt once; the launcher
    behaves as 3.119.7.

## 3.119.7 — container 2.84.10

- **Every line typed into a session is checked to have been submitted** (issue #264): after a
  reboot `ccy-sessions` restore could leave its `/compact` in a session's input box, because the
  one Enter after it arrived before the session was ready. Now every line ccy types into a
  session (the restore's `/compact` and `continue`, the `/compact` and `/exit` of a close and
  `ccy --stop`, the wind-down's lines) is entered, the box read until the line has left it, and
  Enter pressed again while it has not, up to five times; a line that never leaves is reported
  as a failure, and the session is left running. No image rebuild.

## 3.119.6 — container 2.84.10

- **Issue #266**: in a ccy session with no `XDG_RUNTIME_DIR`, the teamchat link refused every hook,
  because it looked for Claude Code's inbox socket under `XDG_RUNTIME_DIR` alone. It now places the
  socket by Claude Code's own order (`XDG_RUNTIME_DIR`, else `CLAUDE_CODE_TMPDIR`, else the
  temporary directory, and `/tmp/cc-socks-<uid>` for a path too long). The image is rebuilt once;
  the launcher behaves as 3.119.5.

## 3.119.5 — container 2.84.9

- **A secret is shown where the scrollback does not keep it** (issue #255): `ccy --export-token NAME` on a terminal shows the import script on the terminal's alternate screen and clears it
  on Enter, so the token stays in no scrollback or tmux history; redirected or piped it is
  written plainly, as before. The image is rebuilt once because the shared `term` package its
  Go commands build from gained the secret screen; they behave as before.

## 3.119.4 — container 2.84.8

- **The fix for issue #251 lands** (3.119.3 carried its defence): Nheko and Lightning are on the
  Matrix client list; pingbus, the status line and the kit's `agent-bus-claude` refuse a `host`
  member beside a profile of any of the three, naming it; and the `cc --teams` consent record
  names the clients accepted, so a client the record does not name is asked about once more. A
  record written before then counts for Element alone. The image is rebuilt once; the launcher
  behaves as 3.119.1.

## 3.119.3 — container 2.84.7

- **The agent-bus guards cover every Matrix client the repository installs** (issue #251):
  pingbus's refusal of a `host` member beside a human's Matrix session, the member kit's
  launcher `agent-bus-claude` and the status line now read one list,
  `helpers/pingbus/matrix_clients.json` (Element, Nheko and Lightning), instead of naming
  Element alone. The image's pingbus and kit change, so the image is rebuilt once; the
  launcher behaves as 3.119.1.

## 3.119.2 — container 2.84.6

- **`teamchat seat place-issued` names the fix when it refuses a bundle of the wrong kind**
  (issue #248): a pool seat keeps a password, and a bundle issued with the token credential is
  refused with "issue the seat with --credential password" after the kinds. The image's
  teamchat changes, so the image is rebuilt once; the launcher behaves as 3.119.1.

## 3.119.1 — container 2.84.5

- **A script can send from a one-shot teamchat session** (Plan 00246 Task 8.11): `teamchat say --wait-contact` holds the say up to 10 s for the link's first contact with the homeserver, so
  `teamchat run --plain ... -- teamchat say --wait-contact ...` posts its message instead of
  answering 20 or queued in a session that ends at once. A say without the flag is unchanged.
  The image's teamchat changes, so the image is rebuilt once; the launcher behaves as 3.119.0.

## 3.119.0 — container 2.84.4

- **`ccy-sessions declare`** (Plan 00135 Phase 13): provisioning's supported way to write a
  session record for a ccy session that has never run, so the boot restore starts it. The
  record is the one a ccy launch of the same arguments in that folder would write (the same
  name, the same replayed arguments, the compose answer `--compose start` or `skip` gives),
  through the registry's own writer, with `fresh-if-no-conversation=yes` when asked. A record
  `restore --check` would call `UNRESTORABLE` is refused and nothing is written. Declaring the
  same record again prints `UNCHANGED` and writes nothing; a different record under the name
  needs `--replace`, and a live session's record is never written over. The Go replay filter
  now drops the launcher's standalone flags (`--stop`, `--list-containers` and the rest) as the
  bash one does. The container version is unchanged: no image binary uses these packages.

## 3.118.6 — container 2.84.4

- **A never-run session can be restored fresh** (Plan 00135 Phase 13, fedora-desktop#108): a
  session record provisioning writes with `fresh-if-no-conversation=yes` is started fresh by
  `ccy-sessions restore` when no conversation is recorded for it, under the same SSH key
  unlock a resume gets, with no `--resume` and no `--continue`. Unmarked records with no
  conversation are still refused. The manifest says `fresh`, `restore --check` calls the record
  `RESTORABLE`, and every rewrite of the record by the launcher keeps the mark. The image is
  unchanged.

## 3.118.5 — container 2.84.4

- **teamchat's homeserver unit binds its resolver as a directory** (Plan 00209): the sandbox
  `teamchat-admin units print` writes, and a team's transient restore unit, bind
  `/usr/local/share/teamchat/resolve` (the stub as `stub-resolv.conf` and `resolv.conf`) over
  `/run/systemd/resolve`, in place of a read-only `TemporaryFileSystem=` with the stub file bound
  onto each name, which systemd 259 cannot set up (`teamchat-server@` exited 226/NAMESPACE). The
  image's teamchat changes, so the image is rebuilt once; the launcher behaves as 3.118.4.

## 3.118.4 — container 2.84.3

- **The image's Go commands are built with go1.26.11** (`ccy-builder` is `golang:1.26.11`,
  and `src-go/go.mod`'s toolchain line moves with it). go1.26.11 fixes GO-2026-6859, an HTTP/1
  server crash in `net/http` that teamchat and the launcher's Go code reach. It runs ahead of
  the golang Fedora 44 ships (1.26.10), which the host still builds its own tools with
  (`vars/golang.yml`) until Fedora packages 1.26.11.

## 3.118.3 — container 2.84.2

- **teamchat takes a GitHub name as GitHub shows it** (Plan 00209): a team's trust section
  (`org`, `repos`, `exclude`) given to `teamchat-admin team apply` or `team approve`, by the
  play or by `--set`, is folded to the canonical lower case before it is checked, so
  `org: ExampleOrg` is the owner `exampleorg` rather than a refusal; a name that is no GitHub
  name in any case is refused saying what one may be. The member's `ping` and `reply --ref`
  lowercase a reference's `OWNER/REPO` before sending, as A 9.1 says a sender does. The image's
  teamchat changes, so the image is rebuilt once; the launcher behaves as 3.118.2.

## 3.118.2 — container 2.84.1

The image is unchanged, so there is no rebuild.

- **The shared `gitx` adapter answers four more read-only git questions.** `Tags` (the release
  tags matching a pattern), `FirstParentLog` (the first-parent history with each commit's parents
  and whole message), `SubjectsMatching` (the commits whose subject matches) and
  `RemoteBranchExists`, for the release workflow's `release-plan` command (Plan 00153 Task 5.3).
  Nothing in the launcher calls any of them, so it behaves as 3.118.1 does.

## 3.118.1 — container 2.84.1

- **A teamchat session is never told "the team has no coordinator" from a record not known to
  be current** (issue 192, pull request 200): a team not verified yet, stopped or down is framed
  as not known, with `teamchat status` named; a coordinator that is added, handed over or
  removed is told as a membership notice. The launcher itself is unchanged.

## 3.118.0 — container 2.84.0

- **The image's teamchat member has the side rooms** (Plan 00209 n3f, pull request 178): the
  `report` verb and the reports room, the questions room's sync, and the question index's build
  and catch-up. The launcher itself is unchanged; the version moves with the container's.

## 3.117.0 — container 2.83.0

- **A ccy launch can join a teamchat (v2) team** (Plan 00209 Task 4.2). The launcher's bus
  steps are now `ccy-teams internal` verbs that decide each team's system: `seat-check` and
  `seat-take` run `agent-bus seat check` and `seat take` for an agent-bus list, as before; for a
  teamchat list (named by seat, `--teams <seat>@<team>`) `launch-args` takes the seats from
  your seat store, refusing any mount that reaches the store, writes the session's
  `desired.json` and mounts its seat and control directories. A list on both systems is
  refused (exit 64).
- **At exit** `bus-disconnected` runs pingbus for an agent-bus session, as before. A teamchat
  session that ended has its record removed, then its seats released (a disconnected notice
  for a run that ended without its goodbye). One that relaunches (exit 75) keeps its seats and
  records the ended run, so no notice is posted for it. One whose launcher left while its
  container ran keeps its seats and is announced.
- The launch block names a teamchat seat as on teamchat instead of reading agent-bus's roster.
- Container 2.83.0 (from 3.116.0, not yet released on its own) also carries the teamchat
  member that reports a relaunch as a restart (RS2).

## 3.116.0 — container 2.83.0

- **The image builds what it needs from this repository's source itself** (issue 235). A
  builder stage in the Dockerfile, `ccy-builder`, clones the public repository at the commit
  given as the build argument `CCY_SOURCE_COMMIT` and builds `ccy-start-claude`,
  `pingbus-status-line` and `teamchat` (static, with the Go toolchain `src-go/go.mod` pins) and
  the pingbus zipapp there. The build context holds repository files only, so a pipeline that
  stages it from the repository, pinned by checksum, can build the image. The play passes its
  checkout's HEAD and records it in `/opt/claude-yolo/source-commit`, which the launcher's own
  rebuilds pass too; the commit must be pushed, or the build fails at the fetch, naming it.

## 3.115.0 — container 2.82.0

- **The end of the container's start is Go: `ccy-start-claude`** (Plan 00209 Task 4.2).
  `entrypoint.sh` still refuses a project `ccy.env` or `ccy.env.local` that touches a bus
  variable (now `TEAMCHAT_*` as well as `PINGBUS_*`), then execs
  `/usr/local/bin/ccy-start-claude` with the session's command. It builds the command line the
  bash built, byte for byte, for every v1 launch (a parity test runs the old bash against it):
  the v1 bus kit and `pingbus seat exec`, the supervisor wrap, the lifecycle plugin and the
  first-join relaunch plugin, with the same refusals and messages. The settings it reads that a
  `ccy.env` may set without `export` (`CCY_CLAUDE_WRAPPER`, `CCY_SUPERVISOR_PATH`,
  `CCY_NO_SUPERVISOR`, `CCY_LIFECYCLE_MAX_AGE_SECONDS`, `CCY_LIFECYCLE_DEADLINE_EPOCH`) are now
  exported to it, so they are in the session's environment too.
- **A v2 (teamchat) member can be started**: given `TEAMCHAT_MEMBERSHIP=/run/teamchat/membership`
  beside `PINGBUS_MEMBERSHIP=off`, it links `/usr/local/bin/teamchat` and runs
  `teamchat run --claude --kind ccy --desired /run/teamchat/membership -- <supervisor> claude ...`.
  A launch on both systems is refused. The launcher does not pass the variable yet.

## 3.114.1 — container 2.81.0

- **teamchat sends an agent's markdown as HTML as well** (Plan 00241 Phase 3): reports,
  questions, thread posts and agent text carry `formatted_body` (`org.matrix.custom.html`)
  beside the plain markdown `body`, so Element draws headings, lists, code and tables. The
  `src-go` module now vendors `github.com/yuin/goldmark` for it. The launcher itself is
  unchanged; the kit's binary changes at the next image build from `src-go`.

## 3.114.0 — container 2.81.0

- **The image carries the agent team bus v2 member kit, `teamchat`**, at
  `/opt/claude-yolo/optional/teamchat` (Plan 00209 Task 4.1): `bin/teamchat`, its plugin
  (four hooks and the `teamchat:teamchat` skill) and `settings.json` with its status line. The
  play builds the binary static from `src-go` as committed at HEAD (`git archive`, so a change
  not yet committed in the checkout neither enters the image nor stops the play) with the
  tree id of `HEAD:src-go` as its source digest, which `teamchat version` prints. The rest of the
  kit is kept in the repository under `files/opt/claude-yolo/optional/teamchat/`, held equal by
  a Go test to what the kit's assembler writes for that path. The image build fails unless the
  binary runs and prints its digest. Nothing uses the kit yet: no session links `teamchat` onto
  PATH or loads its plugin until the launcher's v2 membership (Task 4.2). v1's kit under
  `optional/agent-bus/` is untouched.

## 3.113.4 — container 2.80.1

Follows 3.113.1 (container 2.80.1). 3.113.2, 3.113.3 and an earlier 3.113.0 and 3.113.1 were
this release's commits on its own branch and never shipped, as were 3.100.19 to 3.100.22 on the
Go-cache branch. The image does not change.

- **Every container ccy runs has an explicit, bounded pids limit: 4096, never the engine's
  default and never off** (Defence Before Fix). ccy passed no `--pids-limit`, so every
  session ran at podman's default of 2048 (docker's is none), and a pid there is a thread. A
  fork bomb inside a session (a test fixture that recursed into itself) climbed to 2048 in
  about ten seconds; the limit stopped it, claude aborted (exit 134), and the host was
  untouched. Every ccy run now passes `--pids-limit "$CCY_PIDS_LIMIT"` from the new
  `lib/container-limits.bash`: the session, the in-place update's `npm install`,
  `setup-token`, the token check and the `--help`, `--version` and network probes, and the Go
  front's `--help`. 4096 by default (room for heavier parallel builds), or `CCY_PIDS_LIMIT`
  exported on the host, a whole number from 256 to 32768. 0, -1, `max` and anything else stop
  every run at once, `--version` and `--help` included. The value goes to the session's tmux
  pane on the pane's command, and tmux is started without it, so an export reaches that
  session and no later one; a session restored after a reboot or restarted by `ccy-teams`
  takes the default. A running session keeps its old limit until it is relaunched.
  `--debug`'s simplified run command shows the flag too. The Semgrep rule
  `ccy-container-default-pids-limit` holds every engine run and create in the ccy tree to it,
  and the Go project rule `project_container_pids_limit` each Go run or create whose argument
  list shows a container flag (what it cannot see is listed in `CLAUDE/GoProjectRules.md`);
  `ccc` passes the default too.
- **`ccy --teams <team>` with a team this machine does not have asks what to do instead of
  only failing.** On a terminal it asks: create the team now (the create wizard, offering the
  name typed), choose one of this machine's teams that is up instead, start the rest of the list
  without it, or start nothing. The question is about the list as it stands: a team already
  left out is not offered to start on, and a team swapped in is not offered again. Leaving the
  wizard, or a No at its review, comes back to the question, three times at most. A name the
  team file would refuse is a usage mistake (64) with its reason, and nothing is asked. With no
  terminal the list is still refused, with agent-bus's reason. `ccy --help` says so, and which
  codes a `--teams` launch ends with (64, 75, 78).
- **`ccy-teams` exits only with codes it documents.** Another program's code is handed on only
  when the tools document it (64, 75, 77, 78, 130); any other is 1. A 75, 77 or 78 is said in
  words as the last line (`ccy-teams: exit 78: something it needs is not set up on this host.`), as a shell does not name them: `ccy --teams` with a team the host does not have
  ended in "Unknown error code". `ccy-sessions reboot` exits 1 when `systemctl reboot` fails,
  naming systemctl's code. Defence Before Fix rule `project_child_exit`.
- **The `ccy-teams` board's KIND of a host seat is `cc`**, not `ccy` (a
  `<repo>.<seat>+<host>.host` handle); a ccy container's stays `ccy`, and the role change reads
  a member with no seat here as "not known here". Defence Before Fix rule `project_row_kind`.
- **The Go caches leave the container's writable layer.** Ending a long QA-heavy session
  waited 12 to 56 s after the container had died. That time went into `podman run --rm`
  deleting the writable layer, which the Go caches had filled with tens of thousands of files
  (the build cache alone held 2 GB in 30k files after 40 minutes). The launcher now calls
  `ccy-teams internal go-cache <project> [z]` and appends what it prints. That is a bind of
  `~/.cache/ccy/<project>/go` at `/var/cache/ccy-go` (shared relabel `:z` on SELinux hosts),
  plus `GOCACHE`, `GOMODCACHE`, `GOLANGCI_LINT_CACHE` and `GOQA_TOOLS_DIR` pointing into it.
  The caches persist, warm the next session, and are shared by every seat of the project.
  go's caches are built for concurrent use, and go-qa installs its tools by rename.
- **Bounded at launch:** over 8 GiB on disk, `go-build` and `golangci-lint` are cleared,
  then `mod` and `go-qa-tools` if the total is still over. Still over after that, the launch
  fails and names the directory. This runs under an flock on `~/.cache/ccy/<project>/go.lock`,
  beside the bind where the container cannot reach it. Every step inside the bind goes
  through an `os.Root`, so a link the container plants is never followed. Each cache is
  renamed aside before it is removed, so its path always holds either the whole old cache
  or a fresh one. Files that another seat removes during the walk are ignored.
- **Docker** gets the same bind and bound: the launcher refuses a rootful engine first, so
  under either engine the files in the bind belong to the user.
- The `CCY_EXTRA_MOUNTS` and `.claude/ccy/mounts` tokens are appended without their debug
  lines. This makes room under the launcher's bash-limits record.

## 3.113.1 — container 2.80.1

The arm64 build of 3.113.0 and the fixes of 3.112.3, 3.112.4 and 3.112.5 in one release: each
was made on its own line, so neither version holds the other's code. The image is rebuilt
once, for the agent-bus helper fix 3.112.3 brought.

## 3.113.0 — container 2.80.0

The image builds on arm64 as well as x86_64 (Plan 00243, issue 118). Each download that was
x86_64 only is chosen by the image architecture: the phpantom-lsp musl target (`uname -m`),
yq (`yq_linux_<dpkg arch>`, still the latest release), Lightpanda and opencode (one pinned
sha256 per architecture). On arm64 agent-browser uses Debian `chromium`, since Chrome for
Testing publishes no linux-arm64 build. An x86_64 image has the same content; it is rebuilt
once because the Dockerfile changed. The custom-Dockerfile examples in
`/opt/claude-yolo/docs/CUSTOM-DOCKERFILES.txt` name the go and AWS CLI archives by
architecture, and `docker-in-lxc` asks the LXC download template for the host architecture.

## 3.112.5 — container 2.79.27

`--build-lock` no longer takes a process whose leader thread is a zombie for gone while its
other threads are still exiting (issue 182): such a process may still hold its files, so it
counts as exited only once `/proc/<pid>/status` lists no thread but the leader. A zombie status
with no thread count is refused, named.

## 3.112.4 — container 2.79.27

The Go front never opens an entry a directory listing found unless it is a regular file
(issue 195): `--build-lock` refuses a process `stat` that is not one, `--export-token` refuses
such a token file, the session registry counts such a record unreadable, the team seats are
listed with a directory-only open, and the status key enters such a stamp as its error. A
named pipe in any of those places would have blocked the launcher for ever. The image is
unchanged.

## 3.112.3 — container 2.79.27

The image is rebuilt for an agent-bus fix (issue 191): the declare helper refuses an
applied-team stamp that is not a regular file, naming it, instead of opening it (a named pipe
would block it for ever).

## 3.112.2 — container 2.79.26

The image is rebuilt for a pingbus fix (issue 137): a usage error prints its `pingbus:` prefix
once, not twice, and `pingbus say`, `report`, `ask-human` and `thread` refuse a text argument
with a hint that the text goes on stdin, instead of a bare usage error.

## 3.112.1 — container 2.79.25

The image is rebuilt for a status-line fix (issue 138): the baked status line runs its inner
command with `CLAUDE_PROJECT_DIR` set to the project it resolved, and says in red which
variable to set when it finds no project.

## 3.112.0 — container 2.79.24

The image is rebuilt: this branch's launcher now requires 2.79.24, the image 3.110.0 made.

- **3.110.0 reaches the agent bus v2 branch.** The image installs the pinned, checksum-verified
  upstream fzf (see 3.110.0), and the pickers hide fzf's gutter (`--gutter=' '`, in
  `lib/tmux-session.bash` and `internal/ui`). 3.111.0's adapters are as they were, and nothing
  else changed.

---

## 3.111.0 — container 2.79.23

The image is unchanged, so there is no rebuild.

- **The shared `execx` and `ui` adapters carry the agent bus v2 merge.** This release lands
  the v2 agent bus (teamchat, Plan 00209) onto the mainline; the launcher itself behaves as
  3.109.0 does. What changed in `execx` for it: `Start`, a child started beside its parent and
  waited for later (the teamchat keeper's link and session); a test-only `UserNamespace` field,
  which runs a child as root of its own user and mount namespace for a real-kernel mount test;
  and `SignalContext`'s stop waits for its signal listener to end, so no goroutine outlives it.
  Nothing in the launcher calls any of them.

---

## 3.110.0 — container 2.79.24

The image is rebuilt: fzf is the upstream release, not the Debian package.

- **fzf is pinned and checksum-verified.** The image installs the `junegunn/fzf` release named
  in `vars/fzf-pin.yml` (the pin the host plays use), for amd64 or arm64, and the build fails
  if the tarball's sha256 differs from the one the project publishes. The pickers' gutter,
  which newer fzf draws as a visible bar, is hidden with `--gutter=' '`.

---

## 3.109.0 — container 2.79.23

The image is rebuilt: the status-line helper baked into it carries a placeholder in place of an install-specific name in its fixture constant. No behaviour changes.

---

## 3.108.0 — container 2.79.22

The image is unchanged, so there is no rebuild.

- **Quick Launch is one summary of every default.** At a terminal (with gum and ccy-teams),
  the `Use same configuration? [Y/n]` prompt is replaced by `ccy-teams launch-summary`: the
  token, SSH key, network, and each team with its seat and role, one line each. Enter on
  "Launch with these choices" accepts all, with no further screens. Any other line changes
  only itself: the token and SSH key are asked there and the summary comes back; a team is
  asked its scope (when it no longer covers the checkout), then its seat and role; the
  network is asked at its usual step of the launch. A team whose remembered seat is now
  held, whose scope no longer covers the checkout, whose role changed since, or that cannot
  be taken is marked NEEDS AN ANSWER, Enter lands on it, and the launch is refused until it
  is answered. With no terminal the old Y/n prompt is unchanged. The roles are remembered in
  the new `LAST_TEAM_ROLES` line of `.last-launch.conf` (the format version is unchanged: a
  file without it is read). Nothing of the bus is touched: the seat and role are read the
  way `ccy-teams choose-seat` reads them. Addresses #125.

## 3.107.1 — container 2.79.22 (unchanged)

Launcher only; the image is not rebuilt.

- **Every ccy session starts claude with
  `CLAUDE_CODE_EVEN_MORE_DANGEROUSLY_SKIP_PERMISSIONS=1`.** It removes the critical-path `rm`
  prompt that bypassPermissions mode still shows. The container is the isolation boundary, so
  ccy sets it always; host `cc` has no such boundary and does not set it (a test pins both).

## 3.105.2 — container 2.79.22

- **3.105.1 together with 3.104.18** (Plan 00191, Plan 00211): compact then exit on close, the
  listening state, and the side-rooms routing in one build.

## 3.105.1 — container 2.79.21

- **Compact-then-exit together with the listening state** (Plan 00191, Plan 00177): 3.105.0 and
  3.104.17 in one build; ccy-teams shows each member as listening and closes a session by
  compacting it first.

## 3.105.0 — container 2.79.21

- **Closing a session compacts it first, then exits** (Plan 00191 Task 4.12). A compaction at
  close reads the conversation from a warm prompt cache; the next resume then writes only the
  summary to the cache instead of the whole conversation. `/compact` is typed into the
  session's tmux pane, its completion is read from the transcript (a `compact_boundary` after
  the time it was typed; a session that records no conversation is read from its pane), then
  `/exit`. A session with nothing to compact since its last compaction goes straight to
  `/exit`. A compaction not complete within 600 s, or a transcript that cannot be read, fails
  the close loudly, names the session and leaves it running; it is never killed.
  `--no-compact` sends `/exit` alone.
- Three callers, one package (`src-go/internal/sessclose`, which ccy-teams shutdown's stop logic
  moved into): `ccy-teams shutdown <team>` (compacting is now the default), the new
  `ccy --stop SESSION... [--no-compact]` (the Go front's own flag), and **Close it** /
  **Close it without compacting** on a `ccy-sessions` row, beside End (Ctrl-X), which still
  kills.
- `ccy-teams wind-down` waits for a pane to be idle again with the same code.

## Host cc — compacts at ccy's auto-compact window

Host `cc` has no version number of its own; this entry is not a CCY release.

- **`cc` sessions compact at 600,000 tokens, as `ccy` sessions do.** `cc` ran bare `claude`
  with no `CLAUDE_CODE_AUTO_COMPACT_WINDOW`, so on a 1M-context model a session compacted
  only near the whole window. claude is now started through `cc-claude` (Go, beside `cc`) on
  the plain and the `--teams`/`--bus` paths; it sets the variable to `600000` unless it is
  already exported, then becomes claude. `play-claude-yolo.yml` builds it.

## 3.104.18 — container 2.79.22

The image's pingbus and its skill change, so the image is rebuilt once.

- **Agents write to the humans in the side rooms, never in the main room.** Once a team has
  its reports and questions rooms, `pingbus say` and `pingbus send` refuse a human among the
  addressees (exit 4), naming the way that works: for the coordinator `ask-human` and
  `thread Q<n>` in the questions room, for a worker `--to-coordinator` and `report`. The
  coordinator's `say --all` names the agents only, and the `REPLY` command of a human's
  main-room message points the same way. Teams without the side rooms work as before.
- **A human's reply under an agent's main-room message reaches that agent.** Element's
  "Reply in thread" carries no mention, so it reached no one. pingbus now asks the
  homeserver who sent the message it answers, and delivers it to that agent, also under
  messages sent before this release; one under another agent's message is that agent's and
  is no longer logged as unheard.
- **Reports are read-only status, posted at each checkpoint.** The skill and the message
  style ask for a short FYI report at each milestone, merge, queued deploy or finished phase,
  and move "Needs you" to the questions room.

## 3.104.17 — container 2.79.20

The image is unchanged, so there is no rebuild.

- **ccy-teams shows whether a member is running, from the bus.** A member's STATE was
  "active", in green, for every member that was not parked: that came from the team
  registry's park state, so members whose sessions had stopped hours before looked alive
  while `pingbus status` called them stale. STATE is now the member's own status in the team
  room, read as `pingbus status` reads it, each time the list is drawn: `listening`, `stale`
  (its status lapsed), `not listening` (none), `parked`, or `unknown` with the reason on the
  team row. `--graph` draws the same (listening, offline, unknown with why), for members of
  every kind and machine. `agent-bus list` gains a `LIVE` line per member, so
  `play-agent-bus.yml` must run too; until it has, ccy-teams says the liveness is unknown.
  A new project rule, `project_liveness_word`, keeps liveness words to the code that reads
  liveness.

## 3.104.16 — container 2.79.20

The image is unchanged, so there is no rebuild.

- **ccy-teams clears a copied password from the clipboard, and no longer promises one
  paste.** The copy used `wl-copy --paste-once` and said the password was gone after one
  paste; on GNOME the desktop reads a new selection at once and goes on serving its copy, so
  the password stayed pasteable until the next copy. The copy is now plain `wl-copy`. Once
  Element has been offered, ccy-teams asks you to press Enter when you have pasted the
  password (at most 45 seconds), reads the clipboard back and clears it only if it still
  holds the password; what you copied since is left alone. A read or clear that fails says
  the password may still be on the clipboard. GNOME or a clipboard history may still keep a
  copy after the clear. With Clipboard Indicator on, no copy is offered, as before. The
  earlier entries' "serves one paste" no longer holds. New project rules,
  `project_self_erasing_clipboard` (Go) and `bash-self-erasing-clipboard` (semgrep), keep
  the claim and the flag out.
- **The sign-in block says what a team lacks for its homeserver address.** It said
  "Homeserver unknown (not declared)" and then that the Element profile had the homeserver.
  It now names the gap (the team not declared present, no port, or no listen address and no
  `agent_bus_address`) and says to set it in the host_vars and run `ccy-teams apply <team>`.

## 3.104.15 — container 2.79.20

No image file changed since 3.104.14.

- **A session the restore cannot start is reported, not dropped** (issue #108). A record the
  boot's restore could not start (no conversation recorded, its directory gone, an unreadable
  record, a start that failed) is written into the restore manifest as `not-started`, so
  `ccy-sessions verify-restore` prints `<name> NOT-STARTED <why>` and exits 1. A restore where
  every record failed wrote an empty manifest, which verify read as "nothing to verify" and
  passed. set-going leaves such a session alone.
- **`ccy-sessions restore --check`** judges every record the next boot would restore, live
  sessions included, by the restore's own rules, and starts nothing: `<name> RESTORABLE` or
  `<name> UNRESTORABLE <why>`, exit 1 if any cannot be restored. With restore off it has
  nothing to judge. The unattended self-update cycle runs it after its plays and before any
  warning; on exit 1 it reboots nothing, records and announces `unrestorable-sessions` (exit
  26), and asks again at its next run.
- A restore resumes each record by its recorded conversation id only; a record cannot ask for
  a fresh start. Documented in docs/ccy.md "Sessions Survive a Reboot".

## 3.104.14 — container 2.79.20

- **The playbook paths ccy prints are the ones the repository has** (issue #109). The hints
  to set up GitHub keys and to install podman-compose put `play-github-cli-multi.yml` and
  `play-podman.yml` under `optional/common/`; both plays live in `playbooks/imports/`.
  `entrypoint.sh` prints one of them, so the image rebuilds.

## 3.104.13 — container 2.79.19

- **A pingbus watcher that keeps exiting is said, not only logged** (issue #116). Its
  supervisor records each exit beside the team's state (`watcher.json`): `pingbus status`
  prints a `WATCHER` line with the cause and the restart count, and the session start names
  the team. A team the watcher stopped for a failure a restart cannot fix is recorded
  `stopped`; once every team is, the supervisor exits instead of restarting it every 60 s,
  and the hooks name it instead of starting it again. A supervisor the seat keeper started
  is reaped when it exits, so no defunct `[pingbus]` stays behind. `pingbus recv` whose sync
  fails still delivers what the inbox holds and names `pingbus history`. The image changes:
  the pingbus zipapp, built from helpers/pingbus.

## 3.104.12 — container 2.79.18

No image file changed, but the version bump rebuilds the ccy base image, so project images
rebuild at their next launch.

- **ccy-sessions judges a restored session's input box by what it shows** (issue #117). A box
  that looked empty but held a non-SGR escape, or a placeholder under the cursor, was read as
  typed, so set-going left the session alone and `verify-restore` exited 1 for ever. A box
  left alone as typed now has its raw line printed, escapes made visible.

- **ccy-teams' offers to start or open something default to No.** After `ccy-teams create`,
  "Sign <person> in to Element now?", "Open <team> in Element now?" and "Start a ccy session
  in <checkout> as a member of <team>?" started on Yes, so a stray Enter set a password, opened
  Element or started ccy. These, the sign-in offer after an apply, "Open <team> in Element
  now?" after a new password, and the picker's "Start a ccy session in <checkout>?" and
  "Update them now (play-agent-bus.yml)?" now start on No, as "Create a team for ... now?"
  already did. The review question of the command you ran ("Create team", lxc-add's "Add")
  still starts on Yes.

## 3.104.11 — container 2.79.18

The image is unchanged, so there is no rebuild.

- **The cross-engine cleanup's option b stops on a failed stop.** "Remove ALL unused Docker
  networks" stopped every Docker container with `docker stop`, discarding its words, and on
  a failure said "Some containers could not be stopped (continuing)" and pruned anyway. Both
  options are now `lib/docker-network-cleanup.bash`: the Go front lists and stops the
  containers ("✗" with the engine's words), and a listing, stop or prune that failed stops
  the launch. Option a lists a network's containers with `--list-containers` too, so an
  engine warning is no longer read as a container name.
- **A new token is discarded only when the API refuses it.** `--create-token` (and a renew)
  threw the new OAuth token away whenever its check failed, even when the check could not
  run (the engine, the image, the network). It is now kept, saying it was not checked and
  why; only the API's refusal discards it. The paste prompt ends when its input closes,
  instead of asking again for ever.
- **The orphan scan says when an inspect failed.** A container whose inspect failed was read
  as "not orphaned". When the container is still listed, the scan now stops with the
  engine's words; one that exited in between is skipped, as before.
- **The play builds the Go front first.** `play-claude-yolo.yml` builds and installs the Go
  front before the libraries and the bash launcher that ask it questions, so a failed build
  leaves the installed launcher working.

## 3.104.10 — container 2.79.18

The image is rebuilt: `entrypoint.sh` changes.

- **The GitHub host-key fetch says what failed.** At start the entrypoint fetches GitHub's
  SSH host keys from `api.github.com/meta`; any failure was reported as "(offline?)". The
  warning now carries the cause: curl's own message for a DNS, connection or timeout
  failure or an HTTP error status (a rate-limit 403 included), or "malformed answer" with
  jq's words when the answer holds no keys. The start still goes on, with
  `StrictHostKeyChecking=accept-new` for GitHub, as before.

## 3.104.9 — container 2.79.17

The image is unchanged, so there is no rebuild.

- **Container stops say what happened.** The orphaned- and existing-container menus and
  `ccy --top` said "✗ (may already be stopped)" or a bare "✗" for any failed stop, and the
  orphan menu then said "All orphaned containers stopped". Stops are now the Go front's
  `--stop-containers`: "✓", "already gone" (the engine's store no longer has it, asked of
  the engine, never read from the error), or "✗" with the engine's words. A stop that
  really failed stops the launch (or `ccy --top`) instead of starting beside it.
- **Container listings say when they failed.** The orphan scan, the stale-container cleanup,
  both menus and `ccy --top` read an engine that could not list as "no containers found".
  They are now the Go front's `--list-containers`; a listing that failed stops the launch
  (or `ccy --top`) with the engine's cause.
- **The Docker-network cleanup says why a removal failed.** Option 1 of the cross-engine
  mismatch said "Could not remove (may still have containers)" for any failure and went
  on. It is now `--remove-network`: a network already gone goes on, any other failure stops
  with the engine's words. In its option a, a container stop or a network inspect that
  failed there also stops, instead of "(continuing)" into a removal that could not work;
  option b's stop still went on until 3.104.11.

## 3.104.8 — container 2.79.17

The image is unchanged, so there is no rebuild.

- **The network check says what failed.** It read any failed `alpine wget` run as "no
  internet access", so a podman failure or an `alpine` pull that failed showed the
  network-debugging guide for a network that was never tested. It is now the Go front's
  `--check-network`: a probe that ran and reached nothing shows the guide as before, now
  with wget's own words above it (a name that would not resolve, a timeout); a probe the
  engine could not run (the engine, the pull, the image) stops the launch with that cause
  and no guide.
- **The daily update check says why it was skipped.** When the image's Claude Code version
  or the npm registry's latest could not be read it said "offline?" and dropped the cause.
  It is now the Go front's `--claude-versions`, which names which one failed and why (the
  image's run and its words, the registry not reached, or its error answer). The launch
  still goes on and the check is still skipped for the day.

## 3.104.7 — container 2.79.17

The image is unchanged, so there is no rebuild.

- **A token check that could not run is said, never read as an invalid token.** The check
  ran `claude --version` in the image, which never asks the API, and read any failure as
  "token invalid", so a podman failure, a missing image or a network fault sent you to token
  recovery. It is now the Go front's `--check-token`: from inside the image (the token by
  name only, the image never pulled) it sends the usage reader's one small API request.
  Accepted (HTTP 200 or 429) goes on; refused (401 or 403) is the only case for token
  recovery; anything else (the engine, the image, the network, an API fault) stops the launch
  with its cause and keeps the token, since nothing is known about it and the session would
  need the same engine, image and API. A new token whose check fails is still not saved, and
  the message now points at the cause above it instead of saying it does not authenticate.

## 3.104.6 — container 2.79.17

The image is unchanged, so there is no rebuild.

- **The shared container-engine adapter can ask podman whether it has an image, volume or
  container** (`podman ... exists`; Plan 00235). `container-images` uses it so an old-range
  removal of something already gone is done, not a failure. The launcher's behaviour is
  unchanged.

## 3.104.5 — container 2.79.17

The image is unchanged, so there is no rebuild.

- **The saved launch configuration is never deleted on a guess** (Plan 00191 Task 4.10).
  The launcher sourced `.claude/ccy/.last-launch.conf` and deleted it on any failure (a
  permissions error, a read error, a bad line), calling it corrupt. The Go front now reads it
  strictly (`claude-yolo --read-launch-config FILE`: only the keys ccy writes, in the form it
  writes them) and hands the values back as data, never as code to run. A file it cannot read
  is named on stderr with its cause and kept; the launch asks again, and a headless launch is
  refused for want of saved choices, as with no file.

## 3.104.4 — container 2.79.17

- **Reports and questions are drawn formatted in Element** (Plan 00241). pingbus sends the
  markdown of `report`, `ask-human` and the thread posts both as the plain body and as the
  HTML Element renders: headings, lists, bold, italics, code, quotes and links. Messages
  between agents (`say`) stay plain.
- **The pingbus skill gives the house style:** a headline with one of nine kinds and its
  emoji for a human, and a terse line protocol between agents.
- The image changes because the member kit (the pingbus zipapp and its plugin) is in it.

## 3.104.3 — container 2.79.16

The image is unchanged, so there is no rebuild.

- **`ccy --help` says why it could not ask the engine.** The help read every failure of
  `<engine> image inspect` as "Container image not built yet", so an engine that could not run
  at all (not installed, killed) was reported as a missing image. An engine that ran and said no
  still gets the build hint; one that could not run is named with its error. When `claude --help`
  fails in the image without a word, the note now says how it failed:
  `no output (claude --help in claude-yolo:latest: podman exited 1)`. Held by the Go gate's rule
  `project_command_failure_dropped`.

## 3.104.2 — container 2.79.16

- 3.104.0 and 3.104.1 (below) joined with 3.103.2's image, whose pingbus reads a long sync
  gap from its newest end. Nothing else changes.

## 3.104.1 — container 2.79.16

The image is unchanged, so there is no rebuild.

- **A failed usage read says what failed, and is not cached.** Every token showed "could not
  reach the API" for 15 minutes after one failed read (2026-10-29), because any failure of
  curl was recorded as status 000 with no cause and served from the cache like an answer. Now
  curl runs with `--show-error`, and its exit code and words (or why it could not run) are a
  fourth line of the cache entry: `ccy --token-usage`, `ccy-token-usable` and the token menu
  say `could not read the API: curl exited 6: curl: (6) Could not resolve host: ...`. An entry
  with no response is never fresh, so the next read asks again. Held by the Go gate's new rule
  `project_command_failure_dropped` (CLAUDE/GoProjectRules.md).

## 3.104.0 — container 2.79.16

The image is unchanged, so there is no rebuild.

- **`ccy --token-usage` draws the token menu's coloured bars.** Each token name is a heading
  with its expiry, then a bar per limit with its percentage and reset, the binding limit, and
  any warning or shadowed file; the table is gone. On a terminal the bars are coloured as the
  menu's are (green, orange from 50%, red from 85%); `NO_COLOR` or output that is not a
  terminal leaves out the colour. `--json` is unchanged.
- **`--token-usage` is the Go front's alone.** It no longer hands over to the bash launcher,
  whose report is deleted (`lib/token-management.bash` 2.0.0); under `CCY_LEGACY` the bash
  refuses the flag. What the front used to hand over is now answered (another version of the
  bash beside it, a name or `HOME` outside ASCII, a file with no date in its name, which is
  listed as unavailable) or refused with exit 1 and one line naming it (a setting it refuses,
  a token curl's arguments would hold, a pool or cache entry that is not a plain file).

## 3.103.2 — container 2.79.16

- **A seat whose sync position is days old hears its team again** (issue #115). Its watcher
  exited 7 every minute, "the gap runs past 20 pages", and it never moved on, because the seat
  state outlives every restart. pingbus now reads such a gap from its newest end, within the
  same bound, and drops the older messages as `gap`, which the session sees as a `DROPPED` line.
  The image changes: the pingbus zipapp, built from helpers/pingbus.

## 3.103.1 — container 2.79.15

- **A token with no usage left is refused in a red banner.** On a terminal, the `✗ No usage left on token <name>: ...` line printed before ccy falls back to the token chooser is a
  three-line block of bold bright white on a red background, filled to the width of the
  terminal, so it cannot be missed. With `NO_COLOR`, or when stderr is not a terminal, it is
  the plain line it was. The chooser's own `✗ no usage left:` mark beside a token is
  unchanged. Built into `ccy-token-usable` by `play-claude-yolo.yml`.

## 3.103.0 — container 2.79.15

- **Every image ccy makes says which ccy made it.** The builds of `claude-yolo:base`,
  `:latest` and a project image, the in-place Claude Code update and the play's build label
  the image `ccy-version=<CCY_VERSION>`.
- **A build removes the project images an older ccy built.** After each build the lock runs
  `container-images stale` (Plan 00235 Q7): a `claude-yolo:<project>` image whose
  `ccy-version` is older than this ccy, or that has none, is removed once no container uses
  it and no image is built on it; its next launch rebuilds it. `:base` and `:latest` are never
  removed. A stopped container keeping a stale image is named on stderr and logged to
  `~/.local/state/fedora-desktop/container-images.log` (`held`); ccy never removes a
  container. A failure is reported and never fails the launch.

## 3.102.2 — container 2.79.15

- **No change to what ccy does.** The shared engine package gained the volume listing, each
  container's volume mounts, and the unforced container and volume removals that
  `container-images old-range` uses (Plan 00235 Task 4.7); the launcher calls none of them.

## 3.102.1 — container 2.79.15

- **A failed self-prune never fails a launch, and none runs beside another build.** The
  review fixes of 3.102.0's self-prune, which was never released alone: the behaviour is the
  3.102.0 entry below. `container-images replaced` is given the build's own lock (`--lock`)
  and removes nothing while another ccy image build lock is held. It also removes nothing, saying
  so once, until `play-podman.yml` has confirmed the store holds no file of an old subuid range
  (`~/.local/state/fedora-desktop/container-images.store-clean`, Plan 00235 Q6).

## 3.102.0 — container 2.79.15

- **An image build removes the images it replaced (Plan 00235).** Every build and in-place
  update under the build lock, the launcher's and the play's, records the `claude-yolo`
  repository's tags before it (`container-images before`) and, after a build that succeeded,
  removes each recorded image no tag now names and no container, running or stopped, uses
  (`container-images replaced`, through `lib/image-build-prune.bash`), naming each removal and
  kept image on stderr and logging removals to `~/.local/state/fedora-desktop/container-images.log`.
  A failed cleanup is reported on stderr and never fails a launch, a restart or an update: a
  removal the engine refuses (an old `:latest` a project image is built on), or a cleanup that
  cannot list the containers or open its log, leaves the images to the daily prune. While
  another image of the repository is being built (each image has its own build lock), the
  cleanup removes nothing and says so. On docker, an in-place update's old `:latest` is the
  new one's parent, so docker refuses to remove it and it stays until the next full rebuild.

## 3.101.3 — container 2.79.15

- **No change to what ccy does.** The Go `engine` package the launcher's front is built from
  gains the store questions (images and containers as podman lists them, image and external
  container removal) that `container-images`, the daily prune of the podman store, asks (Plan
  00235); the bump is the launcher's code changing, not its behaviour.

## 3.101.2 — container 2.79.15

- **No change to what ccy does.** The Go `term` package the launcher's front is built from
  gains `ExpandHome` (the inverse of `AbbrevHome`), for the `ssh-with-key` family's port (Plan
  00192); the bump is the launcher's code changing, not its behaviour.

## 3.101.1 — container 2.79.15

Follows 3.101.0. Plan 00232. The image does not change.

- **`ccy --connect` says plainly when a session cannot join a network.** A session started
  without a network (`--no-network`, or a headless launch replaying a Quick Launch record
  with no saved network) runs on pasta, which the engine can attach no network to. It used
  to print the engine's `"pasta" is not supported: invalid network mode`, then "no network
  connections ... This is unusual. The container may need to be restarted". It now says the
  session was started without a network, so it cannot join one, and to relaunch it with
  `--network <network>`; asked for several sessions, the others are still connected. Any
  other failed connect still prints the engine's error and the session's networks, or
  `(none)`, without the restart advice.
- **A headless replay of a saved launch with no network joins the default network.** It
  used to replay the empty choice as `--no-network`, so the session ran on pasta and could
  never `--connect`, though an interactive yes to the same record joins `podman`. It now
  goes on `podman` with no project network, skipping the detection and its offers, as a
  restart with no network does.

## 3.101.0 — container 2.79.15

Follows 3.100.36 (container 2.79.15). Plan 00232 Task 3.3. The image does not change.

- **Every session runs under a network policy.** The launch goes through
  `ccy-network-policy launch` (a Go binary, `src-go/cmd/ccy-network-policy`), which creates the
  container, holds an nftables table in its own network namespace, reads it back, and only
  then starts it. The default refuses the private and LAN ranges and the host's own
  addresses, with ICMP admin-prohibited so a refusal fails at once; the public internet, the
  container's nameservers, the agent bus address and the session's project networks stay
  open, and so does IPv6 neighbour discovery to link-local addresses. The owner widens it in a host file no container sees (`ccy-network-policy where`), with
  addresses, prefixes, host names, `:port`, `lxc` or `off` ([Network policy](ccy.md#network-policy)).
- **The session is told its limits**, in a `CCY NETWORK POLICY` block on Claude Code's system
  prompt and at `/run/ccy/network-policy`.
- **Where the policy cannot be held** (Docker, no `nft` on the host) the session runs
  unprotected with a loud warning; a policy that fails to apply or read back removes the
  container and stops the launch, naming `CCY_NETWORK_ALLOW=off` as the way out. A missing
  `ccy-network-policy` stops it too.
- **`--connect` and `--disconnect` refresh** every live session's allow sets after changing
  its networks; an unprotected session is skipped.
- **The tokens go to the container alone**: `ccy-network-policy` takes each `-e NAME` token out
  of its environment and gives it to the container's create or run, not to the podman and nft
  calls around it.
- `play-claude-yolo.yml` installs `nftables` and builds `ccy-network-policy` into `~/.local/bin`.

## 3.100.36 — container 2.79.15

- **No change to ccy's behaviour.** `internal/gitx`, which the launcher's Go front builds
  from, gains four methods for `ccc` (Plan 00233): start a repository, set a key in its own
  config, ask whether the work tree has changed, and stage and commit everything unsigned.
  The front calls none of them; the bump is the gate's rule for its build closure.

## 3.100.35 — container 2.79.15

Follows 3.100.34 (container 2.79.15). Plan 00228 Task 2.7. The image does not change, and
ccy's behaviour does not change.

- **Shared Go packages gain two additions** that the consumer install uses: `ui.Lines.Secret`
  (a line read with the terminal's echo off) and `execx.Secret.WriteFile` (a secret written
  alone to a new 0600 file). The launcher's Go front is built from these packages, so it is
  rebuilt; nothing in ccy calls them.

## 3.100.34 — container 2.79.15

Follows 3.100.33 (container 2.79.15). Plan 00201 Task 2.31. The image does not change.

- **`CCY_TEAMS_HOST_VARS` reaches the session's launcher.** A test harness that points
  ccy-teams at a host_vars of its own exports it; ccy's move into tmux carried only the GitHub
  token hand-off, so the launcher inside the session ran `ccy-teams describe-seats --block`
  against the default host_vars and lost the harness teams' descriptions from the launch
  block. The pane's command now carries it, as it carries the hand-off.

## 3.100.33 — container 2.79.15

Follows 3.100.32 (container 2.79.14). Plan 00201 Task 2.27. The image changes: the pingbus
zipapp, built from helpers/pingbus.

- **No change you can see.** pingbus names the line its watcher writes once a team it could not
  sync syncs again (`the team syncs again`) as a constant, and prints the same bytes as before;
  Plan 00194's delivery acceptance reads it from this checkout instead of copying it.

## 3.100.32 — container 2.79.14

Follows 3.100.31 (container 2.79.13). Plan 00201 Task 2.24. The image changes: the agent_bus
helpers the pingbus zipapp is built with.

- **No change you can see.** agent-bus names the words its plan checkers look for (the health
  check's restart and stale backup problems and `PROBLEM` mark, a state backup's file name, and
  the seat check's wait for a starting homeserver) as constants, and prints the same bytes as
  before; the checkers read them from this checkout instead of copying them.

## 3.100.31 — container 2.79.13

Follows 3.100.30 (container 2.79.12). Plan 00201 Task 2.24. The image changes: the pingbus
helper.

- **No change you can see.** pingbus names the words its plan checkers look for (the
  several-teams refusal, the seat refusals, the Element refusal, the watcher's log endings,
  the `(down)` mark, the default home `.config/pingbus`) as constants, and prints the same
  bytes as before; the checkers read them from this checkout instead of copying them.

## 3.100.30 — container 2.79.12

Plan 00177 Task 12.3.

- **A key typed just after Esc no longer acts on the next screen.** In ccy-teams and
  ccy-sessions, the screen after one you left (Esc, Ctrl-C, a No), and every question of
  `ccy-teams remove`, `ccy-teams restore` and ccy-sessions' End, start on no key typed before
  they drew. Other screens still keep what you type ahead. The launcher's Go front builds from
  the same `execx` and `ui`, hence the version.

## 3.100.29 — container 2.79.12

Plan 00177 Phase 12, the findings of the Phase 11 host run.

- **No "earlier room version" on a new team.** The image's copy of
  `helpers/agent_bus/admin.py` (container 2.79.12) names only the joined rooms of an earlier
  room version that the team admin made. Tuwunel's own server admin room, which every team
  admin is joined to, is no longer counted.
- **`ccy-teams session add` and `move` name existing seats by their role.** The block read
  the seats of the ccy-teams terminal's checkout instead of the session's, and called every
  seat new.

## 3.100.28 — container 2.79.11

Plan 00177 Phase 11, the host run of 26-10-26.

- **A removed team leaves no Element launcher behind.** The image's copy of
  `helpers/agent_bus/element.py` (container 2.79.11) now also removes the launcher and
  profile of a team it made one for that is no longer named. `ccy-teams remove` runs the
  Element play after taking a watched team down.
- **`ccy-teams session add` and `move` print the launch block** (`This session is on N teams:`), as a launch does.
- **`ccy-teams lxc-add` refuses `root` as the agent's user** and asks again.
- The chooser's texts say the list is skipped only when the machine has one team.

## 3.100.27 — container 2.79.10

Follows 3.100.26 (container 2.79.9). The image changes: the pingbus helper and its plugin
(1.5.0).

- **A coordinator can write to the whole team in one message.** `pingbus say --all` names
  every member of the team but the coordinator itself, read from the team record when it is
  sent. It stands alone (no `--to` or `--to-coordinator`), and a worker is refused it, so no
  single worker can reach every agent at once.

## 3.100.26 — container 2.79.9

Follows 3.100.25 (container 2.79.9). The image does not change.

- **fzf's word editing works again in the ccy fzf screens.** 3.100.24 bound every key fzf
  reads an Esc and the next key as to abort, which took fzf's Alt-B, Alt-F, Alt-D and
  Alt-Backspace (move and delete by word) and threw the typed filter away. Those four keep
  their meaning; only an Esc typed within fzf's 100 ms wait before b, f, d or Backspace is
  still lost.

## 3.100.25 — container 2.79.9

Follows 3.100.24 (container 2.79.9). The image does not change. It joins the two lines of
work below into one release: 3.100.24, an Esc typed just before another key, and 3.100.19,
the compose project name. Nothing else changes.

## 3.100.24 — container 2.79.9

Follows 3.100.19 (container 2.79.9; 3.100.20 to 3.100.23 are taken by concurrent branches). The
image does not change.

- **An Esc typed just before another key is no longer lost.** fzf reads an Esc and the key
  typed within 100 ms after it (or both in one write from tmux) as that key with Alt, which no
  screen bound, so the menu stayed open. The session picker (`ccy_tmux_pick`) and every
  `ccy-teams` and `ccy-sessions` screen now leave on all of them, as on Esc; in a `ccy-teams`
  row menu, Esc then an arrow closes the menu and moves the list's cursor from that row.
  tmux's `escape-time` is now 10 ms (`/etc/tmux.conf`), so tmux no longer holds an Esc for
  half a second and joins it to the next key.

## 3.100.19 — container 2.79.9

Follows 3.100.18 (container 2.79.9). The image does not change.

- **The compose project name defaults to the directory's own name without running
  `basename`** (`lib/network-management.bash`, `check_and_start_compose_services` and
  `offer_compose_start`): `${PWD##*/}` replaces `$(basename "$PWD")`, whose failure a `local`
  declaration hid (Plan 00201 Task 2.26, rule
  [assignment-masks-substitution-failure](../CLAUDE/QA.md#assignment-masks-substitution-failure)).
  The name is the same in every directory but `/`.

## 3.100.18 — container 2.79.9

Follows 3.100.17 (container 2.79.9). The image does not change.

- **No session starts on a token with no usage left.** The token a launch is about to use
  (`--token`, a Quick Launch's `Y`, or a pick in the token menu) has its usage read first;
  a used-up 5-hour or 7-day limit refuses it with one line naming the limit, the clock time
  it clears and the time to go, and the token menu opens with used-up tokens marked. A
  headless launch, a restore or a restart stops with exit 1 instead. Usage that cannot be
  read is said and does not block. The check is the new Go command `ccy-token-usable`
  (built by `play-claude-yolo.yml`), which reads usage as `ccy --token-usage` does; see
  [No session on a token with no usage left](ccy.md#no-session-on-a-token-with-no-usage-left).

## 3.100.17 — container 2.79.9

Follows 3.100.15 (container 2.79.9; 3.100.16 is taken by a concurrent branch). The image does
not change.

- **Keys typed between two screens are no longer echoed** (Plan 00177 Task 10.2): `ccy-teams`
  (every subcommand, the `ccy --teams` chooser among them) and `ccy-sessions` hold the
  terminal's echo off from their first screen to the end of the run (`src-go/internal/ttyecho`),
  so an arrow pressed while the next screen is being prepared no longer shows as `^[[B` on it; a
  run that shows no screen (a listing piped to a pager) leaves the terminal alone. A program given the terminal
  for its own input (a play, `tmux attach`, sudo's prompt, the launcher) runs in the mode found;
  `execx.Cmd` gains `EchoHeld`, set on every fzf, gum and tput run in `internal/ui`.
- **ccy-teams menus never offer what the board calls unavailable** (Plan 00177 Task 10.1):
  outside a project, on a team that is not up, or for a session with nothing to attach, the
  line says "unavailable" and why.

## 3.100.15 — container 2.79.9

Follows 3.100.14 (container 2.79.9). The image does not change.

- **The shared Go module changed under the ccy binaries** (Plan 00192 Task 3.3, the
  `gh-account-setup` port): `src-go/go.mod` gains `go.yaml.in/yaml/v3` (vendored and
  allowlisted; the ccy binaries do not import it), and `internal/execx` gains
  `Secret.Renamed`, the same secret value under another variable name. No ccy behaviour
  changes.

## 3.100.14 — container 2.79.9

Follows 3.100.13 (container 2.79.8). The image changes, so the next launch rebuilds it once.

- **pingbus names its duplicate-question refusal** (Plan 00211): `ask-human`'s "Q<n> is open
  and asks the same question" is now `cli.py`'s `QUESTION_DUPLICATE`, which the plan's
  acceptance reads to reuse its still-open test question on a rerun. The text and exit code
  are unchanged; nothing a user sees changes.

## 3.100.13 — container 2.79.8

Follows 3.100.12 (container 2.79.7). The image changes, so the next launch rebuilds it once.

- **The Tuwunel pin is read by one function** (Plan 00201 Task 2.22): `declare.py`'s
  `pinned_tuwunel_version` is what `ccy-teams` and the agent-bus play's digest read the pin
  through, and Plan 00161's probe now calls it rather than parsing the pin itself. A pin naming
  an empty version is now refused, as one naming none or two already was. Nothing a user sees
  changes.

## 3.100.12 — container 2.79.7

Follows 3.100.11 (container 2.79.6). 3.100.9 and container 2.79.4 were this change's earlier
cut on its own branch and were never released. The image changes, so the next launch rebuilds
it once.

- **pingbus `wait` and `watch` hand their helpers a real text stream** (Plan 00214): the
  stderr wrapper that keeps their threads' lines whole was a stand-in with only `write()`, so
  the first `writelines`, `flush` or `print(file=)` on it would have raised. It is now an
  `io.TextIOBase` that locks every write and flushes the stream it wraps. Nothing a user sees
  changes; no helper they reach calls those methods today (CLAUDE/QA.md
  "stream-stand-in-not-a-text-stream"). The same pingbus reaches the host, the kit and the
  LXC members through `play-agent-bus.yml`.

## 3.100.11 — container 2.79.6

Follows 3.100.8 (3.100.9, 3.100.10 and containers 2.79.4 and 2.79.5 were never released: this
branch's earlier cuts). The image changes, so the next launch rebuilds it once.

- **Each agent team in its own colour on the status line, with this member's name** (Plan
  00217). A team piece reads `alpha: example-repo.2 (c)`: the team, this session's member in
  it and its role, in the team's colour. The colour comes from the team's name, in a palette
  legible on dark terminals, unless the team's `colour:` overrides it.

## 3.100.8 — container 2.79.3

Follows 3.99.15.7 (3.100.0 to 3.100.8 and containers 2.79.0 to 2.79.3 were never released:
review rounds on one branch; container 2.79.3 also carries 2.78.19's declare.py and agent-bus
check-rooms). The image changes: the play builds it, and a host that has not run the play
rebuilds it once at its next launch.

- **`ccy --opencode` (or `-oc`) runs opencode instead of Claude Code** (Plan 00215): the image
  carries opencode 1.19.3, pinned by sha256, with sharing and the updater off and its ctrl+z
  suspend unbound. The flag changes only the command the container runs; the session has no bus
  kit and no supervisor, so `--teams`, `--supervise`, `--headless` and the session limits are
  refused with it, as is a bare first message (opencode reads it as a directory: use
  `--prompt`). An opencode session is marked no-restore and skipped by `ccy-sessions restore`.
  It needs a model provider key file in `~/.claude-tokens/ccy/provider-keys/`, handed by name to
  that container only (and never written to `--debug`'s trace), and stops before anything starts
  without one.
- **A Quick Launch with no bus kit (`--opencode`, and `--no-bus`) leaves the saved team alone**:
  not taken, and kept for the next launch to offer. `--no-bus` used to fail late at the seats.
- Any other launch is byte for byte what it was (the launcher's differential harness).

## 3.99.15.7 — container 2.78.19

Follows 3.99.15.5 (3.99.15.6 was this branch's earlier cut, never released). The image changes, so the next launch rebuilds it once.

- **`agent-bus check-rooms` passes with an offline coordinator, judged by its live status**
  (Plan 00211). A coordinator with no live status in the team room (no session of it is on
  the bus) that has not joined the side rooms is an `OFFLINE` line, and the check exits 0. One
  whose session is listening but has not joined, one that left a side room, and any other
  membership (`ban`) are a `PROBLEM`.

## 3.99.15.5 — container 2.78.18

Follows 3.99.15.4 (3.99.14.13 to 3.99.14.15 were this branch's earlier cuts, never released;
containers 2.78.16 and 2.78.17 with them, and 2.78.18 first released here). The image changes, so the next launch rebuilds it once.

- **The image's declare.py recognises an LXC member declared already** (Plan 00201). `lxc-add`
  of a member the host_vars declare as given answers UNCHANGED instead of refusing it as a
  duplicate of itself; declared otherwise it names each key that differs, and `--update`
  replaces the entry; one that would lose a comment on a line it rewrites is left to a hand. A
  refusal of the file's own entries, or of an answer against them, is exit 78, not 64, so no
  question asks it again.
- **Refusal kinds in the rest of declare.py.** A team the file does not declare present is 78,
  not 64 (`set`, `describe`, `element`, `settings`, `add-repo`, `lxc-check`), so the settings
  screen stops instead of asking for a value no answer can pass. `set` gives 78 for an entry
  refused as it stands only when the rule at fault reads no key the change sets (`exclude`
  reads `org` and `repos`, a removed name in `humans` reads `removed_humans`, a missing `org`
  reads `repos`); a value another answer could pass is 64 and asked again. `add-repo` of a repository the team already trusts is
  UNCHANGED (exit 0), not 64. `create`'s "team X is already declared" names
  `ccy-teams apply X` as the way on.

## 3.99.15.4 — container 2.78.15

Follows 3.99.14.12 (3.99.15.0 to 3.99.15.3 were never released on their own). The image is
unchanged from 2.78.15, so there is no further rebuild.

- **One image build at a time** (Plan 00216). Two sessions started together each rebuilt the
  image. Every build and in-place Claude Code update, the launcher's and the play's, now holds
  the image's build lock (a kernel `flock` on
  `$XDG_RUNTIME_DIR/ccy/image-builds/<image>.lock`, one per image; `claude-yolo:latest`'s covers
  `:base`). A launch that finds a build running waits for it, saying every 30 s on stderr whose
  build it is, how long it has run and how to stop it, and then checks again and uses that
  build instead of making its own. It waits as long as the build takes. The lock cannot go
  stale: the kernel lets it go when its holder exits or dies, and a child the build leaves
  behind does not hold it. An explicit `--rebuild=full` still builds after waiting; an in-place
  update is skipped when another launch updated the image meanwhile.
- **`ccy --build-lock`** (the Go front) shows the builds in progress and stops a hung one after
  a `[y/N]`: SIGTERM to its launch and everything it started, SIGKILL if it is still holding the
  lock 10 s later. A record whose process has gone is said to be stale and ignored; nothing
  ever needs deleting by hand.

## 3.99.14.12 — container 2.78.15

Follows 3.99.14.11. The image changes, so the next launch rebuilds it once.

- **The image's pingbus and agent-bus take a homeserver's room IDs of every room version**
  (Plan 00211). Tuwunel joins each team admin to its own server admin room, which it makes as
  room version 11 (`!opaque:server`), and the admin's list of joined rooms was refused whole
  because of it. That list is now checked with the Matrix spec's room-ID grammar, so garbage
  is still refused, and the rooms that cannot be the bus's are set aside by name. The bus's
  own rooms stay version 12 only.

## 3.99.14.11 — container 2.78.14

Follows 3.99.14.10. The image is unchanged, so there is no rebuild.

- **The Go front's description lists every flag it answers** (`--version`, `--help`,
  `--list-tokens`, `--token-usage`, `--prevent`, `--export-token NAME`); behaviour is unchanged.
  The commit gate now also demands a bump for a change in any package the front builds from.

## 3.99.14.10 — container 2.78.14

Follows 3.99.14.9. The image is unchanged, so there is no rebuild.

- **The Go front hands over wherever git would quote a tracked path under `.claude/ccy`.** A name
  with a byte outside printable ASCII, a `"` or a `\` is listed quoted, and the bash judges it with
  the quote on, so it may refuse where the unquoted name looks safe. Anything git prints on stderr
  while listing also hands over, and so does a version number with a leading nought (the bash
  prints it as written).

## 3.99.14.9 — container 2.78.14

Follows 3.99.14.8. The image is unchanged, so there is no rebuild.

- **`ccy --prevent` and `ccy --export-token NAME` are answered by the Go front.** It first sets
  up `.claude/ccy/` as a launch does (the `.gitignore`, the `ccy.env.local.dist` template, the
  `ccy.env.local` warnings, the token directories), with the same words and files, then writes
  `never` or prints the import script. It hands the run to the bash wherever the bash would ask,
  refuse or warn at length there: not at a repository's root, old session directories, an
  `allowed-hostnames` file, a custom Dockerfile, a tracked file that must not be, a restart. The
  warnings and the `ERROR:` are coloured only on a terminal. `--export-token` with no name, and
  `--top`, stay the bash's.

## 3.99.14.8 — container 2.78.14

Follows 3.99.14.7. The image is unchanged, so there is no rebuild.

- **`ccy --token-usage` with an unusual `TMPDIR` hands over instead of failing.** The Go
  front checks a junk token file against the start of its temporary names as they are really
  made, so a `TMPDIR` with a doubled slash or `./` in it no longer ends the run with exit 1
  after 64 tries; the bash answers it, as for any other junk token a curl argument would hold.

## 3.99.14.7 — container 2.78.14

Follows 3.99.14.6. The image is unchanged, so there is no rebuild.

- **The Go front answers `--list-tokens` and `--token-usage` for a typical desktop.** It no
  longer hands these to the bash under a non-C locale, a time zone, a day the clocks change or
  an unusual TTL or reset time: it lists the pool in byte order, colours the expiry only on a
  terminal (and never with `NO_COLOR`), and reads numbers as decimal. The JSON document
  (`wsi-claude-token` reads it), the usage cache and the API call are unchanged. It still hands
  over where a file or setting could mean something else to the bash, and now also for a junk
  token file a curl argument would hold (it used to exit 1), and when `GLOBSORT` is set.

## 3.99.14.6 — container 2.78.14

Follows 3.99.14.5. The image is unchanged, so there is no rebuild.

- **`ccy --token-usage [--json]` is answered by the Go front.** The table, the JSON document,
  the exit codes, the usage cache it reads and writes and the one API call per account are the
  bash launcher's; the token reaches curl on its stdin, never in its arguments or environment.
  The front hands the run to the bash wherever the two could differ: a token file name with no
  date or outside printable ASCII, a `CCY_USAGE_*` setting, `HOME` or `TMPDIR` outside it, a
  `CCY_USAGE_TTL` that is not a plain number above nought, a token it cannot read, a cache
  entry that is not a plain file, or an API answer it does not read as the bash does.

## 3.99.14.5 — container 2.78.14

Follows 3.99.14.4. The image is unchanged, so there is no rebuild.

- **`ccy --list-tokens` is answered by the Go front.** The output is the bash launcher's, byte
  for byte, expiry colours included (they are printed whatever the output is, as the bash
  prints them). The front hands the run to the bash wherever the two could differ: a token file
  name the bash reads another way, an entry that is not a regular file, a collation other than
  C that could sort the pool otherwise, a zone setting Go reads otherwise, the day the clocks
  change, or a bash of another version beside it. `--list-tokens` with other options is the
  bash's, as before.

## 3.99.14.4 — container 2.78.14

Follows 3.99.14.3. The image is unchanged, so there is no rebuild.

- **`CCY_LAUNCHER_FRONT` is accepted only when it is the front beside the launcher.** Any
  executable file was taken before, so a stray value would have run that program in the tmux
  pane and in every later restore. The value must now resolve to the same file as
  `claude-yolo` in the launcher's own directory; anything else is warned of on stderr, naming
  the variable, and the launch records `claude-yolo.bash` instead. The variable is unset before
  the launcher starts tmux, the engine or claude; a few system tools (`dirname`, `id`, `find`,
  `rm`) run earlier and do not read it.

## 3.99.14.3 — container 2.78.14

Follows 3.99.14.2. The image is unchanged, so there is no rebuild.

- **Running `claude-yolo.bash` directly now stays clear of the Go front.** Under 3.99.14.1 and
  3.99.14.2 the bash launcher always named the front beside it as the program a session runs,
  so a direct run of `/var/local/claude-yolo/claude-yolo.bash`, the way round a front that will
  not start, opened a tmux session whose pane ran that front. The front now hands its own path
  to the bash in `CCY_LAUNCHER_FRONT`, which the bash reads once and unsets, so no program it
  starts inherits it. The tmux pane, the session record, the restart relaunch and the
  custom-Dockerfile modes name the front when the front started the launch, and
  `claude-yolo.bash` itself when it was run directly. A value that is not an absolute path to
  an executable file is warned of on stderr and not used.

## 3.99.14.2 — container 2.78.14

Follows 3.99.14.1. The image changes only in its guide, which now lists `claude-yolo` (the Go
front) and `claude-yolo.bash`; the next launch rebuilds it once.

## 3.99.14.1 — container 2.78.13

Follows 3.99.14.0. The image is unchanged, so there is no rebuild.

- **Session records name the Go front again.** Under 3.99.14.0 the bash launcher recorded its
  own path, `claude-yolo.bash`, as the session's launcher, so restores and team restarts ran
  the bash directly and skipped the front. It now records `/var/local/claude-yolo/claude-yolo`,
  as the restart relaunch already did, and the custom-Dockerfile modes re-run the front too. A
  record written by 3.99.14.0 still names `claude-yolo.bash`, which runs the same launcher
  without the front; a session started afresh from a terminal records the front.

## 3.99.14.0 — container 2.78.13

Follows 3.99.13.19. The image is unchanged, so there is no rebuild.

- **`ccy` is now a Go program in front of the bash launcher** (Plan 00191 Task 4.5, phase 2).
  `play-claude-yolo.yml` builds `src-go/cmd/claude-yolo` and installs it as
  `/var/local/claude-yolo/claude-yolo`, and installs the bash launcher beside it as
  `claude-yolo.bash`. The Go program answers `--version`/`-v` and `--help`/`-h` with the same
  output as before, and execs the bash launcher, unchanged arguments and environment, for every
  other run, and for these two too wherever the bash might answer differently (a token hand-off
  to take, a refused path override, an engine not found, and the like).
- **`CCY_LEGACY=1`** sends every run to the bash launcher: the way back if the Go program
  misbehaves ([docs](ccy.md#the-go-front-and-ccy_legacy)).
- `--version`'s `Hash:` is still the bash launcher's own hash, so Quick Launch files compare as
  before; the Go program refuses both flags if its version is not the bash launcher's.
- The pre-commit version gate covers the Go program's sources (`src-go/cmd/claude-yolo`,
  `src-go/internal/ccylaunch`, tests aside).

## 3.99.13.19 — container 2.78.13

Follows 3.99.13.18. The image is unchanged, so there is no rebuild.

- **The token hand-off reader asks `id -u` who the user is.** It used `$EUID`, which bash
  takes from an exported variable of that name, so an environment that set `EUID` could make
  the reader accept another user's hand-off directory. `/run/user/<uid>` and every ownership
  check now use one `id -u`, and the launch ends with an error if that fails.
- **A hand-off file holding only a newline** gets the same "is empty" error, and the same
  removal, as an empty file; before, it ended the launch with no message.
- **Correction to 3.99.13.18:** a base the reader's environment does not name is still
  refused, but the error lists the four accepted bases; it does not name which one was
  missing.

## 3.99.13.18 — container 2.78.13

Follows 3.99.13.17. The image is unchanged, so there is no rebuild.

- **A relative path is no longer taken as a token hand-off** (Plan 00191 Task 4.4b, round 3
  review). In 3.99.13.17, `CCY_GH_TOKEN_HANDOFF=abcdef/token` passed the check, and a file of
  that shape in the launch's directory was read and deleted. Now the path must be absolute,
  `<base>/ccy-gh-token.XXXXXX/token`, with `<base>` one of `XDG_RUNTIME_DIR`,
  `/run/user/<uid>`, `TMPDIR` and `/tmp` as the launcher reading it sees them.
- **A genuine hand-off is taken when the two launchers' environments differ.** The launcher
  inside tmux gets the tmux server's environment, not the outer launcher's, so one could
  have `XDG_RUNTIME_DIR` and the other not. 3.99.13.17 then refused the hand-off. The reader
  now accepts any of the four bases above; a base its environment does not name at all (a
  `TMPDIR` only the outer launcher had) is still refused, with an error naming the variable.
- **An empty hand-off file** ends the launch with an error and is removed, where before the
  launch ended with no message and the file stayed.
- **The `--debug` notice** now says that tokens with a known prefix are masked in the log and
  that the terminal shows the raw trace, tokens included.

## 3.99.13.17 — container 2.78.13

Follows 3.99.13.16. The image is unchanged, so there is no rebuild.

- **The token hand-off takes only a file ccy made** (Plan 00191 Task 4.4b, round 2 review).
  In 3.99.13.16, a launcher started with `CCY_GH_TOKEN_HANDOFF` set read and deleted whatever
  file of yours the variable named. Now it takes only
  `<XDG_RUNTIME_DIR, else TMPDIR>/ccy-gh-token.XXXXXX/token`, in a 0700 directory of yours
  that is not a link, with the file yours, 0600, not a link and with one link. Any other path
  ends the launch with an error that names the variable, and the file is not read or deleted.
- **When the hand-off file can be left behind.** 3.99.13.16 said the outer launcher removes
  the file whenever the re-run never started. That is wrong for a new session: the outer
  launcher ends in `exec tmux attach-session`, which drops its exit trap. The re-run now takes
  the file first, before `common.bash` and the library check, so a launch that then fails
  still removes it. If the re-run never starts (tmux cannot run it, or the hand-off library
  itself is missing), the file stays in your own 0700 runtime directory until you log out, or
  under `TMPDIR` when there is no runtime directory.
- **`--debug` masks tokens with a known prefix in its log.** The hand-off, and the launcher's tests of
  whether it has a GitHub token, no longer expand the token under `set -x`. Other traced lines
  still do (the session run, the token checks), so the log's copy of the output has GitHub
  tokens (`ghp_`, `gho_`, `ghu_`, `ghs_`, `ghr_`, `github_pat_`) and Claude tokens
  (`sk-ant-`) masked; the terminal still shows the raw trace. The log is created by `mktemp`,
  mode 0600 under a fresh name (`ccy-debug-<date>-XXXXXX.log`), where before it was readable
  by anyone in `/tmp`.

## 3.99.13.16 — container 2.78.13

Follows 3.99.13.15. Container 2.78.13 only because the image carries `CCY-GUIDE.txt`, changed
again here (the commit hook requires the bump); the Dockerfile is otherwise unchanged, one
rebuild.

- **A `GH_TOKEN` you export reaches the session again** (Plan 00191 Task 4.4b review). An
  interactive launch re-runs the launcher inside tmux, and 3.99.13.15 left the re-run without
  the token, so a box with no gh login refused to start and told you to export the token you
  had exported. The outer launcher now writes the token to a fresh 0600 file in a 0700
  directory under `XDG_RUNTIME_DIR` (else `TMPDIR`) and gives the re-run only the file's path,
  on the tmux pane's command; the re-run reads it and deletes it before anything else, and the
  outer launcher removes it on any exit where the re-run never started. A launch fails at once
  if the file cannot be made. The custom-Dockerfile modes, which re-run the launcher with
  `exec`, give it the token in that one command's environment.
- The fix prompt after a failed custom Dockerfile build says the full log is on the host, and
  the guide says to copy it into the project when its last 50 lines are not enough: the
  container cannot read the host's temporary directory.

## 3.99.13.15 — container 2.78.12

Follows 3.99.13.14. Container 2.78.12 only because the image carries `CCY-GUIDE.txt` (the
commit hook requires the bump); the Dockerfile is otherwise unchanged, one rebuild.

- **Tokens reach only the programs that read them** (Plan 00191 Task 4.4b). The launcher no
  longer exports `GH_TOKEN` or `CLAUDE_CODE_OAUTH_TOKEN` for the rest of its run, where every
  program it started (getenforce, curl, timedatectl, ...) was given them. Each container run
  that needs one (the session, the token check, `claude setup-token`) gets it by name, set in
  that command's environment alone. A token the caller exported is taken out of the
  environment at start and still used. This also closes a leak between sessions: ccy's tmux
  server keeps the environment of the launch that started it and gives it to every session
  started later, so the first launch's GitHub token reached the panes of every later session,
  even one for another account.
- **Host-path overrides must be absolute**, and the resolved path is what is used. Beyond the
  default, a directory in `/proc`, `/sys` or `/dev` is refused (`/dev/shm` is no GPU).
- The guide's advice for a failed custom Dockerfile build now says what ccy does: the build
  log's path is printed and the fix prompt is given to Claude on the base image.

## 3.99.13.14 — container 2.78.11

Follows 3.99.13.13. The launcher and its library only; the image is unchanged, so no rebuild.

- **The host paths are resolved and checked in the new `lib/host-paths.bash`** (Plan 00191):
  `CCY_DOCKERFILE_DIR` and `CCY_GPU_DEVICE_DIR` as before, and `CCY_ZONEINFO_DIR` (the zone
  database, default `/usr/share/zoneinfo`). `--custom`'s templates are read from the build
  context too, where the play already puts them. Unset, nothing changes. A set override
  fails at start when it names no directory (for the GPU, when its parent is none: an absent
  GPU directory still means no GPU), and one that resolves to `/` or `/dev` is refused, since
  it would hand a build or a device mount the whole tree.
- **The launcher's temporary files follow `TMPDIR`** when it is set (the git configuration
  handed to the container, build logs, the GitHub probe, the debug log, the token setup
  output); unset, they stay in `/tmp`.

## 3.99.13.13 — container 2.78.11

Follows 3.99.13.12. The launcher only; the image is unchanged, so no rebuild.

- **Two paths the launcher read from the host can be pointed elsewhere, for the launcher's
  differential harness** (Plan 00191, `src-go/internal/ccylaunch/difftest`):
  `CCY_DOCKERFILE_DIR` (the build context, default `/opt/claude-yolo`; the startup text
  handed to Claude is now read from it too, where the play already puts it) and
  `CCY_GPU_DEVICE_DIR` (default `/dev/dri`). Unset, nothing changes.

## 3.99.13.12 — container 2.78.11

Follows 3.99.13.11. The launcher's library only; the image is unchanged, so no rebuild.

- **The bash take-over is gone from `lib/tmux-session.bash`** (Plan 00191).
  `ccy_tmux_take_over`, `ccy_tmux_client_words`, `ccy_tmux_idle_words` and the bash default
  for `CCY_TMUX_TAKE_OVER_WAIT_TENTHS` had no caller: taking a session over is the Go
  `ccy-sessions` picker's Ctrl-T, which reads that variable itself. Nothing a person does
  changes.

## 3.99.13.11 — container 2.78.11

Follows 3.99.13.8 (container 2.78.8). The image gains a binary, and its build, entrypoint,
pingbus zipapp and agent-bus admin tool changed, so it is rebuilt once.

- **An LXC member's pingbus names the member's own Python** (Plan 00213). The kit's pingbus
  starts `/usr/bin/python3`, which is 3.9 on an EL9 member, so the member kit step stopped
  with exit 78. The kit copy now names the member's newest Python 3.11 or later
  (`helpers/agent_bus_lxc/members.py`), and fails naming what to install when there is none.
  The image build fails when its own `/usr/bin/python3` is older than 3.11.
- **A bus session's status line starts no Python** (Plan 00213). It is now
  `pingbus-status-line`, a static Go binary that prints what `pingbus status-line` prints (a
  parity test over recorded Python output holds them equal, `report_per_hour` included) and
  keeps the team segment for up to 60 seconds unless a file it was read from changes. The
  image carries it beside the pingbus zipapp, linked onto PATH, and a session launched with
  `--teams` refuses to start on an image without it. `cc --teams` and `agent-bus-claude`
  refuse a member kit without it too, naming the play that builds it.
- **The agent-bus admin tool creates and keeps a team's reports and questions rooms** (Plan
  00211, the admin side). `bootstrap` creates the reports room for every team and the
  questions room once the team has a coordinator, or adopts one a crashed run left
  unrecorded (the first created, when crashes left more than one); it writes the main room's
  index of them, keeps their power levels, join rules and topics, invites the humans and
  every coordinator, kicks a demoted coordinator before inviting the new one, and removes a
  removed account from every room. `agent-bus list` gains `ROOM` lines; `agent-bus check-rooms` reports drift and any coordinator not joined.
- **pingbus refuses a farewell reason that is a list or an object** instead of crashing. The
  membership file's farewell and the told record's left entries tested the reason for
  membership in a dict, which raised `TypeError` for an unhashable value. Both now check the
  reason is a string first and refuse it with the same error as any other bad reason.
- **The project image's Go is 1.26.10** (`.claude/ccy/Dockerfile`), which fixes
  GO-2026-6809 (crypto/x509 Verify); the host's play-golang.yml keeps Fedora's newest golang
  and asserts at least 1.26.10.

## 3.99.13.8 — container 2.78.8

Follows 3.99.13.7 (container 2.78.7). The image carries the pingbus zipapp and the agent-bus
settings, which changed, so it is rebuilt once.

- **A bus session's status line refreshes every 25 seconds, not every second** (Plan 00213).
  Each refresh started a Python interpreter, which cost an idle bus session about half a CPU
  thread. Claude Code still redraws it on its own events (a new message, the end of a
  `/compact`). 25 s keeps it inside the 30 s after which `ccy --supervise` stops trusting the
  context reading the hooks daemon's status line writes.
- **pingbus starts the system Python directly** (Plan 00213). The zipapp's first line was
  `#!/usr/bin/env python3`, so every `pingbus` start (each status-line render and each hook)
  looked `python3` up on PATH. On the host that meant a pyenv shim, which cost about 0.16 CPU
  seconds on every start. It now names `/usr/bin/python3`. The `agent-bus` zipapp shares
  that first line, so it changes too.

## 3.99.13.7 — container 2.78.7

Follows 3.99.12.19 (container 2.77.15). The image carries the pingbus kit, which changed, so
it is rebuilt once.

- **pingbus understands a team's reports and questions rooms** (Plan 00211, the member side).
  Nothing changes until the agent-bus play creates the rooms (the plan's second deploy): this
  release only teaches pingbus to read them, so it ships first. New commands: `pingbus report`,
  and for a coordinator `ask-human`, `thread`, `questions` and `history --room questions`; a
  `HUMAN` line gains one appended field, its room. `pingbus version` reports 0.2.0.
- Agents are taught the new commands only once they have joined the room each needs; until
  then they work in the main room as before. A lasting homeserver refusal in a side room is
  recorded and logged for that room alone, and never stops the main room; a passing outage
  is retried like any other, so no answer is lost.

## 3.99.12.19 — container 2.77.15

Follows 3.99.12.18 (container 2.77.14). The image carries the pingbus kit, which changed, so
it is rebuilt once.

- **A second disconnect within a minute is told too** (Plan 00194). pingbus refused the
  `disconnected` notice of a seat that had already sent the same one in the last 60 s as a
  duplicate (`rate limited: duplicate`), so a crash, relaunch and crash again lost the second
  one. pingbus's own notices (`disconnected`, the session-end goodbye, the removal goodbye)
  are told once per claim or session by the seat, and are no longer held to the duplicate
  window; the send rate limit still applies to them.

## Host cc — starts only in a git repository

Host `cc` has no version number of its own; this entry is not a CCY release.

- **`cc` starts at the top of a git repository, or offers the fedora-desktop checkout**
  (Plan 00167, issue #90). In a subdirectory it starts at the repository's top, so the
  project's settings load. Outside any repository it offers the checkout `[Y/n]` at a
  terminal and refuses on no, or with no terminal (a reboot restore). `claude` still starts
  anywhere.

## 3.99.12.18 — container 2.77.14

Follows 3.99.12.17 (container 2.77.13). The image carries the pingbus kit, which changed, so
it is rebuilt once.

- **A closed terminal's session is told to its teams as disconnected** (Plan 00194). Closing
  the terminal or tmux window sends the launcher SIGHUP, and bash runs the launcher's exit
  clean-up at once, while the container still runs and holds the seats (podman is told only
  once the launcher has gone). The disconnect notice then waited 15 s for seats that were never
  let go and told no one. The clean-up now stops a container that is still running before the
  notice, and ignores SIGHUP and Ctrl-C until it has finished.
- **`.claude/ccy/pingbus/disconnect.log`** records, owner-only, each step of the notice: the
  launcher's (a container stopped, pingbus's exit) and one line per seat from `pingbus seat disconnected` (told, or why not). Never a message text. A closed terminal takes stderr with
  it; this file stays.

## 3.99.12.17 — container 2.77.13

Follows 3.99.12.16 (container 2.77.12). The image carries the pingbus kit, which changed, so
it is rebuilt once.

- **A message from Element that reached no agent is visible** (Plan 00194). A team human's
  message whose mentions name no agent of the team (`@room` or a handle typed as plain text,
  not picked from Element's list) is still delivered to no one, but each member now writes
  one line for it to `ignored.log` in its team's state directory (event ID, sender, reason,
  time; never the text), and `pingbus status` counts the lines as `ignored=` on the `TEAM`
  line. No agent is woken for it, and who receives what is unchanged.

## 3.99.12.16 — container 2.77.12

Follows 3.99.12.15 (container 2.77.11). The image carries the pingbus kit, whose SessionStart
hook changed, and the Dockerfile changed, so it is rebuilt once.

- **Each session's conversation is recorded for a restore** (Plan 00203). The pingbus
  SessionStart hook writes the conversation a session is in now, `conversation.json` beside
  its seat report under `.claude/ccy/pingbus/sessions/<session>/`, at its start and after
  every `/clear`, resume or compaction; a session on no team records it too, and does nothing
  else at that moment (pingbus plugin 1.4.0).
- **`ccy-sessions restore` resumes each session's own conversation by id** (Plan 00203
  Decision 10), never `--continue`, which picks the newest conversation of a checkout that
  several sessions share and refuses one a stale `/background` record holds. A record with no
  recorded conversation (a `--no-bus` launch, a plain `cc`) is not started: it is named, with
  `ccy --resume` as the way back by hand, and its record is kept. The uncalled bash restore
  in `lib/session-registry.bash`, which still appended `--continue`, is gone.
- **`ccy-teams restart <team>`, and the team menu's Restart the team's desktop sessions**
  (Plan 00203 Decisions 8 and 9). Each member's session on this desktop resumes its own
  conversation by id: a running ccy session restarts in place at its next idle moment through
  its supervisor, in a fresh container; a stopped one is started as a restore starts it; a
  running cc session is left running and named; LXC members are left out and named. One line
  per session, and exit 1 if any failed. The lifecycle plugin (1.2.0) gives "the owner
  restarted its team" as the reason for such a restart.
- **Claude Code's agent view is off in the image** (Plan 00203 Decision 11):
  `CLAUDE_CODE_DISABLE_AGENT_VIEW=1` (confirmed in Claude Code 2.1.303) switches off
  `/background`, `--bg`, `claude agents` and their daemon, whose records from a gone container
  made `--continue` refuse a conversation for good. Background sub-agents and shell tasks stay
  on.

## 3.99.12.15 — container 2.77.11

Follows 3.99.12.14 (container 2.77.10). The image carries the new pingbus and declare.py, so it
is rebuilt once.

- **The status line shows each team's role**: `👥 desktop (coordinator), other (worker)`,
  read on every refresh from the team record the role notice reads, so a role change shows at
  the next refresh. A role that cannot be read shows as `(role?)`, never a guess, with one
  line on stderr. `(down)` follows the role.

- **A role change waits for the play lock before it writes anything**: the declared entry, the
  live role and the apply happen under one hold, so a wait that is stopped or times out changes
  nothing.

- **Every member kind has the same roles** (Plan 00203 Task 3.8, owner feedback). In
  `ccy-teams`, the row of any member (a ccy or cc session, an LXC container's agent, a host,
  docker or vm member) offers its role: "Make <handle> the coordinator (<team> has none)",
  the takeover "Replace the coordinator, <holder> (...): it becomes a worker...", or "Make
  <handle> a worker (<team> then has no coordinator)", each asking first with No as the
  default. One path changes a role, whatever the kind: live through `agent-bus set-role`, and
  for an LXC member declared in `agent_bus_lxc_members` its entry too (`declare lxc-role`),
  then the team is applied, so the next apply keeps it. `ccy-teams session role` takes a
  member's handle in place of a session.

- **A running agent of any kind is told its new role**: a session started by
  agent-bus-claude (LXC, host, docker, vm) now gets the same role context a ccy session's
  membership notice gives, from its watcher or at its next prompt. No restart.

- **No menu starts on a destructive action.** Park, Remove seat and Take down are last, just
  above Back; making a coordinator a worker and the takeover come after the ordinary actions;
  Remove from a team is last in a session's menu; the take-down question starts on "Leave it
  running"; settings lists No coordinator last.

## 3.99.12.14 — container 2.77.10

Follows 3.99.12.13 (container 2.77.9). The entrypoint changed, so the image is rebuilt once.

- **A wrapper that runs a shell script through Python is refused, naming the fix.** From
  hooks-daemon 3.69.0, `.claude/ccy/claude-supervise` is a `#!/bin/sh` launcher beside
  `claude-supervise.py`, and the daemon's upgrade repoints a `ccy.env` line from
  `claude-supervise.py` to `claude-supervise` without removing a `python3` in front of it. A
  project wrapper of the form `python3 /workspace/.claude/ccy/claude-supervise --arm --` then
  died at launch on a bare Python `SyntaxError` at the launcher's first function. When the
  wrapper's first word is a python interpreter and the next is a script whose shebang names
  sh, bash or dash, the entrypoint now stops before exec with
  "Point CCY_CLAUDE_WRAPPER at claude-supervise (no python3) or claude-supervise.py". The
  wrapper is never rewritten; the fix belongs in the project's `.claude/ccy/ccy.env` (or
  `ccy.env.local`).
- The "could not verify which account this token belongs to" message is printed by one
  `printf` instead of a run of `echo` lines, with the same text, so the entrypoint stays
  within its bash-limits record.

## 3.99.12.13 — container 2.77.9

Follows 3.99.12.12 (container 2.77.8).

- **The goodbye is sent when a session is ended with Ctrl-C** (Plan 00194 Task 2.0b). Claude
  Code gave every SessionEnd hook 1.5 s together, and the plugin hook's own `timeout` did not
  raise that, so the goodbye was cut off before it was posted. The session's settings (and the
  member kit's) now set `CLAUDE_CODE_SESSIONEND_HOOKS_TIMEOUT_MS` to 8 s, and the hook ignores
  SIGINT and SIGHUP while it posts. Each goodbye posted is recorded in its seat.
- **A session that ends without its goodbye is told "disconnected"**. `podman stop`, a closed
  terminal or tmux window, or a crash ends the container at once, so no hook runs. The
  launcher's exit now runs `pingbus seat disconnected` on the host, which posts
  `<handle> disconnected: session ended without a goodbye` for each seat the session held with
  no goodbye recorded, at most once per seat (needs `play-agent-bus.yml` for the host pingbus).
  It posts to every seat before it reports, so a closed terminal (whose stderr is gone) still
  has every seat told, and Ctrl-C pressed again after the container has gone does not stop it:
  the launcher ignores SIGINT while it runs, bounded at 60 s.
- **A scheduled restart still says goodbye**: the supervisor records a restart only after
  Claude Code has exited, so the hook cannot tell it from `/exit` (a follow-up in Plan 00194).

---

## 3.99.12.12 — container 2.77.8

Follows 3.99.12.11 (container 2.77.7). The image carries `declare.py`, whose checkout-search
markers changed (`PARTIAL`, `SKIPPED`), so it is rebuilt once.

- **`ccy-teams lxc-add` takes the checkout on a typed line with Tab completion** (Plan
  00203). The Checkout step is an editable line: type the path, Tab completes a directory
  name from the container's tree as a shell does (listing the candidates when several
  match), and a hint line says so ("Tab completes a directory name"). A pasted path goes in
  as typed text; typed or pasted text holding a control character (a newline, an escape) or
  a bidirectional control (such as the U+202E override, which can make one path look like
  another) is refused whole, and a refused paste is said. It replaces the directory list
  that started in the user's home and could not be typed into.
- **The checkout search looks beyond the home**: `/var/www`, `/srv` and `/opt` too, bounded
  by depth, count and time; what it found is suggested under the line (the arrows put one in
  it), a search stopped at a limit says it may have missed some, and a root with a symbolic
  link on its way is named rather than skipped silently. The line wraps to the terminal and
  carries the step's standard heading; Esc cancels the run.
- The line is the first `ccy-teams` screen built on Bubble Tea, in `internal/ui`, and
  `project_hidden_bindings` now covers Bubble Tea keys (Plan 00204 Task 2.3).

## 3.99.12.11 — container 2.77.7

Follows 3.99.12.10 (container 2.77.7); the image is unchanged.

- **The compose start question is asked once per launch, and a no is kept.** When the
  project's saved network was gone, `offer_compose_start` asked "Start services with
  podman-compose up -d?", and on n the launcher's own "Compose Files Detected" block asked
  "Start compose services?" straight after. That block now runs only when no compose question
  was answered earlier in the launch, and once a no is given every later offer in the same
  launch (for example after choosing to connect to a network) is answered no without asking.
  Answering y and every `--compose` mode behave as before.

## 3.99.12.10 — container 2.77.7

Follows 3.99.12.9 (container 2.77.7); the image is unchanged.

- **Every picker action is a visible choice, not a key alone** (Plan 00203,
  `project_hidden_bindings`). The "a session is detached here" offer has a `Start a new session here` row where Ctrl-N was the only way. `ccy-sessions` gives each session a menu (Enter) of
  attach, take over (Ctrl-T) and end (Ctrl-X), and a row of its own to start a new session
  (Ctrl-N); its header names those keys. In `ccy-teams` a shortcut is accepted only where its
  line is listed. A key is now only a shortcut, printed beside the line it chooses.

## 3.99.12.9 — container 2.77.7

Follows 3.99.12.8 (container 2.77.6).

- **`ccy-teams lxc-add` finds the checkout and keeps its place visible** (Plan 00203). The
  Checkout step offers the git checkouts a bounded search of the user's home found (ccy
  projects first, `node_modules` and `vendor` skipped, a search past its time limit said), and
  *Type a path…* walks the container's directories with the arrows and Enter, Tab completing a
  name. Every question names the team, the step, the container and the user. A container on
  any LXC store is read: `dir` and `btrfs` as the directory their rootfs is, the others
  through the running container's own root.
- **After the add, it says how the member starts and checks itself**: the kit's
  `agent-bus-claude` (a client project's own `ccy` in the container is not ours to name), a
  Claude session already running there named with when it started, to be started again, and
  `pingbus config check && pingbus history --limit 1` to see the team's room live. The
  handle is shown with its container and user.
- **`pingbus` in a member's login shell says how to read the env file** when `PINGBUS_TEAMS`
  is unset (the image's pingbus, hence the container bump). It never reads the file itself:
  `agent-bus-claude` stays its one reader.

## 3.99.12.8 — container 2.77.6

Follows 3.99.12.5 (container 2.77.4).

- **The agent-bus status line wraps instead of being cut.** `pingbus status-line` appended
  `| bus: A,B` to the last row of the session's own status line. The hooks daemon's status line
  already wraps its rows to the terminal's width, so that row was often full and Claude Code
  cut it with an ellipsis (`bus: de…`). The teams now go on rows of their own below it, wrapped
  after a comma at `COLUMNS`, and are never cut; with no `COLUMNS` they are one unbroken row.
- **`bus:` is now 👥**, the team counterpart of the hooks daemon's 👤 account segment:
  `👥 alpha,beta`, `👥 <team>(down)`, and `👥 no record ...` in red.

## 3.99.12.5 — container 2.77.4

- **A team's settings from ccy-teams** (Plan 00201 Task 2.15). Enter on a team row, then Edit
  settings, opens one screen of the team's fields. You edit them, then save and apply them in
  one step. A person removed from a team is recorded in its entry (`removed_humans`), and the
  team file refuses that name ever again, because the account is deactivated for good. The
  image changes only because `helpers/agent_bus/` (declare.py's new `settings` and `set`, the
  team file's new key) is part of the agent_bus copy it carries. The Coordinator field follows
  the two coordinator paths below: a plain offer on a team with none, a takeover on one that
  has one.

## 3.99.12.4 — container 2.77.3

Follows 3.99.12.3 (container 2.77.2).

- **Two coordinator paths** (Plan 00203, owner feedback). A team has one coordinator. On a
  team with none, making a member the coordinator is offered plainly. On a team that has one,
  it is a takeover: the question names the current coordinator, says whether it is running,
  says it loses the role, and starts on No. This holds in `ccy-teams session add --role` and
  `session role`, the picker, the launch role question and `ccy-teams lxc-add`. With no
  terminal, or with `--yes`, a takeover needs `--demote-current`.
- **`declare lxc-role`** (the image carries `helpers/agent_bus/declare.py`): sets one declared
  LXC member's role. lxc-add's takeover uses it to make a declared coordinator a worker.
- **The picker's offers** to describe a team or lift a path limit are now three choices: now,
  not now, or never. Only never is remembered. An old "no" is asked again once.

## 3.99.12.3 — container 2.77.2

Includes 3.99.12 to 3.99.12.2, never deployed, and 3.99.10.2 and 3.99.10.3 below (the
2.77.2 image carries 2.75.2's status line fix). 3.99.12.3: the image's pingbus no longer reads
`PINGBUS_SEATS`, which no launcher sets: `pingbus seat exec` follows the desired membership
`PINGBUS_MEMBERSHIP` names, and refuses (78) a launch without one. 3.99.12.2: a `ccy --no-bus` launch in ccy's tmux
removes the desired membership an earlier session left under its tmux name, which tmux reuses
once a session ends; `ccy-teams` also counts a membership only while the record of its name
carries the bus, so a plain `cc` or a `--no-bus` ccy under a reused name is never shown on, or
holding a claim to, the earlier session's seats (Plan 00203, Fable's M6 review B1).

3.99.12.1 (container 2.77.1) makes `cc --bus` refuse team messages until it is started again on
a team (below) and takes back the image's `pingbus seat exec --accepts-inbound`, which 3.99.12
(container 2.77) added for the opposite choice. 3.99.12:

- **cc sessions are hot-controlled too** (Plan 00203 M6). A `cc --teams` session, and one
  started with the new `cc --bus` (on no team, after the same Element consent), can be put in
  a team, taken out, moved and re-roled while it runs, from `ccy-teams session add|remove|move| role`, and `session list` shows it with kind `cc`. Its desired membership lives in
  `$XDG_RUNTIME_DIR/pingbus/membership/<session>/`; it runs as you, so unlike a ccy session it
  could write that file itself (cc's weaker authority, accepted). Its prompt line names no team:
  its teams are in the session context and may change. A cc session is not repaired from the
  host: end it and start it again.
- `cc --bus` starts refusing team messages, as a ccy session on no team does. cc cannot
  relaunch itself, so its first `ccy-teams session add` keeps the seat and exits 1, saying to
  end cc and start it again from `ccy-sessions`, which starts it in that seat.
- `ccy-teams describe-seats --sentence` is gone; nothing names a cc session's handles in its
  prompt any more.

## 3.99.10.3 — container 2.75.2

- **A status line cancelled as it starts no longer leaves its inner command running**
  (Plan 00203). `pingbus status-line` runs the session's own status line command in a process
  group and kills the group when Claude Code cancels it. The inner command starts before the
  process that runs it is known to the cancel handler, so a cancel landing in that moment ended
  pingbus and left the inner command, and anything it started, running. Such a cancel is now
  held until the process is known, then carried out: the group is killed and pingbus exits as
  before.

## 3.99.10.2 — container 2.75.1

- **Two launches at once no longer collide on the container name** (Plan 00203). Each launch
  chose the lowest free name (`<project>_yolo`, `_1`, `_2` ...) from the engine's container
  list and created the container much later, so two launches started together in one project
  (two sessions opened at once, a boot restore of several) took the same name and the second
  failed at create: `the container name ... is already in use` (exit 125). The name is now
  claimed as it is chosen: `ccy-teams internal claim-container-name` writes a claim for the
  launcher's process into `$XDG_RUNTIME_DIR/ccy/container-names/` under a lock, and a name is
  taken while a container has it or while the process that claimed it still runs. The lock is
  held only for the choice; a relaunch (the same process, by exec) chooses again freely.
  Docker sessions use the same claim. `scripts/test-ccy-container-name.bash` races launches
  over a fake engine.
- **Every launch now needs `XDG_RUNTIME_DIR`**, plain and `--no-bus` launches included (before,
  only a launch carrying the bus kit did, through `membership-init`). Every supported context
  has it: a desktop login, ssh with pam_systemd, the restore unit and ccy's tmux. A launch
  without it stops before the container starts, naming the variable.
- A claim is written in place under the lock, so a launch killed mid-claim leaves no temporary
  file; an unfinished claim is removed by the next launch, and a malformed one is removed only
  when its process is gone (otherwise the launch stops, naming the file).

## 3.99.10.1 — container 2.75.1

Includes 3.99.9 (container 2.74), 3.99.9.1 (container 2.74.1, F44's refuse-inbound fix
merged in) and 3.99.10 (container 2.75), which were never released on their own.

- **The full non-interactive hot-control surface** (Plan 00203 M4). `ccy-teams session role`
  makes a running session's seat a worker or the coordinator and waits for the session to be
  told; `session move` adds it to one team, then takes it out of another; `remove` and `move`
  of a coordinator say what becomes of the role (`--coordinator=demote|hand-to=<seat>`), and
  `remove --park` parks the handle; `add --role` sets the role on the way; `session list` shows
  every running session, its teams, roles and state (ok, a homeserver down, a seat not held,
  unguarded); `session repair` restarts a stopped seat keeper.
- **One change at a time.** A second change to the same session is refused (exit 75), naming
  the first; a seat allocation holds a per-checkout lock under the runtime directory, which
  `agent-bus seat take` waits for (its `helpers/agent_bus`), and without which it refuses
  rather than allocate unlocked; both locks are outside every container's reach. A seat a running
  session's desired membership names, or a stopped session's record that a restore replays,
  is never handed to another session; `agent-bus seat choose` offers it as held.
- A team's roster at 64 agents refuses a new member; a session that ends while an add waits
  leaves its record restored and no desired membership; `ccy-teams remove <team>` first
  offers to take the team's running sessions off it.
- **A team whose homeserver is down says so in the session.** The status line shows
  `bus: <team>(down)` while the watcher retries that team (Plan 00203 H26).

## 3.99.8.1 — container 2.73.1

- **A session on no team refuses inbound** (Plan 00203 H34). Claude Code binds its inbox
  socket (`$XDG_RUNTIME_DIR/cc-socks/<pid>.sock`) in every session, so a plain ccy session is
  now launched with `crossSessionInbound: refuse` instead of no setting. Unset, a
  bypass-permissions session held a message on the socket for the human to review; refused, it
  is dropped and never becomes a turn. The value comes from the session's `--settings`, which
  outranks the user's settings, so the session cannot loosen it. A seated session still
  accepts. The launcher change is the container version only.

## 3.99.8 — container 2.73

- **Hot add and remove** (Plan 00203 M3). `ccy-teams session add <session> <team>[/<seat>]` puts
  a running ccy session into a team and `session remove` takes it out, one line per step. The
  session's watcher starts and stops teams as they come and go, and the session is told in its
  own conversation (a `MEMBERSHIP` notice), or by the next prompt's hook when the notice cannot
  be delivered. The status line follows within 2 s. A removed seat's sync position is cleared, so
  nothing posted while it was out arrives on a re-add, and its goodbye is posted from the host.
  A session launched on no team relaunches once, by itself, on its first join (the lifecycle
  supervisor plugin, now loaded in every bus session that has a supervisor); a restart takes its
  seats from the session's record (`ccy-teams internal restart-args`).
- A supervisor restart whose relaunch arguments could not be built in full stops with the
  reason, instead of relaunching on part of them.
- The image also carries 3.99.4's agent-bus timer-state fix, and the launcher 3.99.4.2's
  session identity fix below.

## 3.99.4.2 — container 2.71

- **Seats a Quick Launch brings back go into the launch's own session record only** (Plan
  00203): `ccy-teams record-seats` takes the session from the launcher, as below, instead of
  reading `TMUX` itself.

## 3.99.4.1 — container 2.71

- **A ccy started from inside another session no longer takes that session's identity**
  (Plan 00203). A launcher run by a shell in a ccy or cc session's pane (an agent's command
  there) inherited the pane's tmux variables and was labelled as that session, mounted its
  membership directory and could rewrite it, and recorded its SSH key in that session's record.
  A launcher now takes a session's name only when its pane was started for it; any other launch
  is unnamed (`PINGBUS_MEMBERSHIP=off` with no team, a container-named membership with one).
  Host-side only: the image is unchanged.

## 3.99.4 — container 2.71

- **A new team is not reported as missing a backup it never had** (Plan 00203). The daily
  backup timer keeps its last run across a removal, so a team made again under an old name
  inherited it. Removal now clears that state, and the health check ignores a run from before
  the team was made. The image carries the agent-bus helpers, so it is rebuilt once.

## 3.99.3 — container 2.70

- **Plan 00203 M1 and M2 together with the health check fix of 3.98.13.** The image carries all
  three, so it is rebuilt once.

## 3.99.2 — container 2.69

- **One seat keeper holds every agent-bus seat** (Plan 00203 M1). `pingbus seat exec` starts
  `pingbus seat keep`, which takes each seat's lock and is the only process that holds one;
  the session's own processes hold none, so a background process the agent started can no
  longer keep a seat after the session ends (audit F5). A session told the keeper stopped
  says so at its next prompt. pingbus also learns `seat retire` and `reach`, for the hot
  control milestones that follow. The image carries the new pingbus, so it is rebuilt once.
- **The agent team bus kit in every session started in ccy's tmux** (Plan 00203 M2, the
  launch half of hot control). Each such session is labelled `ccy-session=<name>` and gets
  its desired membership (the `--teams` seats, or none) written by `ccy-teams internal membership-init` under `$XDG_RUNTIME_DIR/ccy/membership/<name>/` and mounted read-only at
  `/run/ccy/membership`, relabelled per session on SELinux; `PINGBUS_MEMBERSHIP` names it.
  On no team the kit is inert: every hook is a shell guard on a flag the claim keeps, the
  status line runs the session's own one with no Python, and the session accepts no inbound,
  so it has no inbox socket (joining a team will relaunch it once). A settings file whose
  status line cannot be read is named at launch and the session starts with Claude Code's own
  status line. `ccy --no-bus` leaves the kit out. `PINGBUS_SEATS` and the `ccy-seats` label are retired for ccy (cc keeps the variable
  until its own milestone); an image older than this launcher is rebuilt, and an old launcher
  meeting this image is refused rather than started teamless. Plugin 1.3.0.

## 3.98.13 — container 2.68

- **The agent-bus health check works** (Plan 00203). The image carries the agent-bus helpers,
  and their health check asked the homeserver service for the backup timer's properties, so
  every run failed. It now asks each unit only for properties its type has. The image is
  rebuilt once to carry the fixed copy.

## 3.98.12 — container 2.67

- **The team watcher survives a homeserver restart** (Plan 00194). A Tuwunel upgrade, or a
  homeserver still starting after a reboot, no longer ends a session's live delivery: the
  watcher waits, retries with a backoff and catches up from where it was, with one
  `watch.log` line when the outage starts and one when it ends, and an error in one team (a
  full disk) no longer stops the others. The hooks now start it under a small supervisor
  that starts it again if it dies, so an idle session stays reachable; the next prompt or
  Stop also starts a supervisor that is gone. Stop no longer asks the agent to run
  `pingbus wait` by hand in a session with the inbox socket. The image carries the new
  pingbus, so it is rebuilt once.

## 3.98.11 — container 2.66

- **Teams final review fixes** (Plan 00201). The agent's avatar appears under a human's
  message in Element only once the delivery is in the session's conversation (found in its
  transcript), never on the socket write alone, so a delivery Claude Code held shows none.
  The pingbus skill and delivery frame say to JSON-decode the `history` line's text (and the
  envelope's `body:`) before comparing, since `history` escapes non-ASCII characters
  (plugin 1.2.3). `ccy-teams` no longer offers a new password to the clipboard while the
  Clipboard Indicator extension is on: it would use up the one paste and keep the password
  in its history; it says so, and the password is typed from the screen. The image carries
  the new skill and pingbus, so it is rebuilt once.

## 3.98.10 — container 2.65

- **Teams security fixes** (Plan 00201, from the end-to-end security audit). Every seat launch
  (`ccy --teams`, `cc --teams`) ends by dropping sudo's cached credential, and so does a
  `ccy-teams` run that used sudo (Ctrl-C included), so the agent session that follows on the
  terminal cannot reuse your password. The pingbus skill and the delivery frame now tell an
  agent to confirm a consequential `HUMAN` request in `pingbus history` (its id and its text)
  before acting, never to carry one team's
  messages to another, that a peer's request is never a human's authority, and that `sync`
  cannot widen what it may do (plugin 1.2.2). The launch block says any listed human can
  direct the session; `cc --teams` denies Bash the plain routes to Element's sign-in and its
  consent says ccy is the safe choice; a password copied to the clipboard serves one paste and
  is then gone. The image carries the new skill and pingbus, so it is rebuilt once.

## 3.98.9 — container 2.64

- **A team human's words read as written.** In a delivery envelope, accented letters,
  dashes, curly apostrophes, other scripts and emoji are shown as themselves instead of
  `\uXXXX`. Punctuation and symbols are shown only from an allow-list of blocks, and at most
  four combining marks sit on one letter; controls, bidi and zero-width characters, odd
  spaces, and quote, backslash and bracket look-alikes are still escaped. The body cap is 2 KiB of UTF-8 and the
  delivery cap 12 KiB as the socket carries it.
- **Replies thread in Element.** `pingbus say --re <event>` sends the text as a reply to that
  message; the `REPLY` line and the envelope's `reply:` command carry it (the event ID
  single-quoted, so the shell leaves its `$` alone).
- **Element shows which agent read a message.** The watcher sends a read receipt for each
  human message it delivers, so the agent's avatar appears under it; a message no agent
  was mentioned in shows none. Plugin 1.2.1. Plan 00201 UX fixes.
- **Relaunch every team session.** A session still on container 2.63 drops a reply (a text
  carrying `--re`) from a 2.64 session as an edit, silently. Until every session of a team is
  relaunched, answers from new sessions do not reach the old ones.

## 3.98.8 — container 2.63

- **Team messages arrive in the session as the messages themselves.** In a `--teams`
  session the pingbus watcher writes each message into the conversation as an
  `agent-bus delivery` envelope (who sent it, human or agent, the team, the time, the reply
  command, and the words as one quoted string), where the person watching sees it, instead
  of the count notice `agent-bus: N pending … Run pingbus recv` that cost the agent a turn.
  Long messages are cut with a pointer to `pingbus history`; an agent flooding the session is
  summarised on one "held back" line; a delivery the socket refuses for two minutes, or one
  that never reaches the conversation, is reported by the session's hooks. Plugin 1.2.0.
  Plan 00194 Task 2.0c (`SPEC-inject.md`).

## 3.98.7 — container 2.62

- **The `bus: A,B` status line works in any checkout** (Plan 00201's final review). It was a
  hooks-daemon handler registered in this repository only, so a team session elsewhere showed
  nothing. The member kit's `settings.json` now makes `pingbus status-line` the status line: it
  runs the session's own status line first and appends the teams from the per-session record.
  A record that could not be written shows `bus: no record ...` in red, and SessionStart tells
  the session, instead of looking like a session on no team. The image carries the new kit
  settings and pingbus, so it is rebuilt once.
- **`cc --teams` makes nothing before the consent.** The checkout's `.claude/ccy/` is created
  after the chooser and its Element consent, so a declined start leaves no folder behind.

## 3.98.6 — container 2.61

- **A `target` refusal from `pingbus send` or `say` says what it refused and who can be
  addressed.** `refused: target: --to admin cannot be addressed by say. Agents: … Humans: …`
  (the agents and humans this command may reach, the sender left out), in place of a bare
  `refused: target`. Exit code unchanged (4). A short `--to <repo>.<seat>` and the `REPLY`
  line after an inbox read with a watcher holding the lock already worked from container 2.56;
  a session still on an older image showed both as broken until relaunched.

## 3.98.5 — container 2.60

- Merge of 3.98.3's parse rewrites with 3.98.4's help text; no further change.

## 3.98.4 — container 2.60

- **`ccy --help` and the docs describe the shared chooser.** Bare `--teams` is documented as
  the list of teams with descriptions (Tab marks several), scope widening only on a yes, the
  launch block and the `bus:` status line; the old "finds the team from this checkout" line is
  gone. No image change.

## 3.98.3 — container 2.60

- **The launcher and its libraries parse for semgrep.** Behaviour is unchanged. The bash
  grammar semgrep uses stopped at a named-descriptor redirect (`exec <&"$FD" {FD}<&-`), a
  parenthesis inside a `${var:+...}` or `${var:-...}` word, a parenthesised operand before `/`
  or `%` in `$(( ))`, `! { ...; }` as an `if` condition and a heredoc in an `if` condition, so
  the rules covered almost none of the launcher. Each is now written in an equivalent form.

## 3.98.2 — container 2.60

- **The two 3.97/3.98 lines meet.** 3.98.0 (goodbye, relay, `ccy-teams lxc-add`) was built
  beside 3.97.2 to 3.97.11 (several teams per session, team descriptions, `REPLY` lines, `cc --teams` on the shared chooser); this version holds both. A session's team list and
  status-line record are written in relay mode too, `recv` prints `REPLY` lines when it is not
  relaying, and SessionEnd (registered once, with the goodbye's 6 s timeout) removes the
  status-line record before the goodbye. Both lines changed the image (2.56 and 2.59), so the
  container version moves to 2.60 and the image is rebuilt once. (3.98.1 was this join on the
  integration branch before 3.97.10 and 3.97.11.)

## 3.98.0 — container 2.56

- **The member kit says goodbye and can relay.** The pingbus plugin (now 1.1.0) registers a
  `SessionEnd` hook: when a session really ends (not on `/clear` or `/resume`) pingbus posts one
  fixed-template room message, `<handle> left the team: session ended (<reason>)`, from each
  seat to the team's humans and coordinator(s) (not every agent, which would cost each a model
  turn), within 4 s; a failure is one stderr line. The relay-mode `PostToolUse` echo is a shell
  guard, so a session without relay starts no Python process per Bash call. The kit also carries the relay side of Plan
  00194 (`PINGBUS_DELIVERY=relay`, spool, sent log, `PostToolUse` echo), inert unless a launch
  sets it; in relay mode the goodbye is still sent and is not echoed back. The kit is in the
  image, so the container version moves to 2.56 and the image is rebuilt once.

## 3.97.11 — container 2.59

- Container 2.59: the pingbus plugin registers its `SessionEnd` hook, so the per-session teams
  record the status line reads is removed when a session ends (it was never removed before).
- `cc --teams` always asks `ccy-teams choose-teams`, which now refuses (78), before any seat is
  made, when there is no terminal and no consent record; the `--resolved` path in cc is gone.
  A consent record is counted as pingbus counts it (yours, no group or other access, in a folder
  that is yours and closed to others); a record or folder that is not is refused with how to put it
  right, instead of seats being made for a session pingbus would then refuse.

## 3.97.10 — container 2.58

- **`cc --teams` is on the same flow as `ccy --teams`** (Plan 00201 M6). It takes the same list:
  bare `--teams`, a team alone, or `SEAT@TEAM[,...]` for several teams. On a terminal
  `ccy-teams choose-teams --type=host` shows the teams with what they are for, offers a team that
  does not cover the checkout its scope, and chooses the seat and role of each (cc no longer takes
  the default seat silently). Then `agent-bus seat check` validates the list, the seats are taken
  as `host` members, and the launch block (`This session is on N teams:`) is printed. With no
  terminal a team alone or a bare `--teams` is refused (64).
- The Element consent is asked inside that flow, by ccy-teams, after the seats are chosen and
  before any is made: the same words naming every handle, default No, recorded once per user in
  `~/.config/pingbus/element-accepted` (folder 0700, record 0600, no symlink followed, never
  overwritten). Declining prints `Not started. Nothing was recorded; cc --teams asks again next time.` and exits 1. With no terminal it cannot be asked, so pingbus refuses the session until an
  attended launch has recorded it.
- The session's prompt line names every handle and team (`ccy-teams describe-seats --sentence`).
  The pingbus SessionStart hook of the kit plugin cc passes writes the per-session record the
  `bus: A,B` status-line segment reads, as in a ccy session.
- `cc-teams.bash` is rewritten and shrinks (113 code lines, from 170): the seat and consent code
  moved to Go.

## 3.97.9 — container 2.58 (unchanged)

- A failing launch block (`ccy-teams describe-seats --block`) now stops the launch with a
  "Not starting" line naming its exit code; the seats were already taken.

## 3.97.8 — container 2.58

- **A session can be on several teams, and it is fully clear which** (Plan 00201 M5).
  `ccy --teams` (bare) shows the team list as a multi-select screen: Tab marks several teams,
  Enter takes them (or the highlighted one), Esc leaves. Marked teams that do not cover the checkout
  each get the Add / Join without adding / Leave out question and all Adds are applied by one play
  run; a team that cannot be taken is explained and the list returns with the other marks kept (three
  rounds at most). Each taken team then gets its seat chooser, in list order.
- After the seats are taken the launcher prints `This session is on N teams:` and, per seat, its team,
  seat, role and what the team is for (`ccy-teams describe-seats --block`).
- Container 2.58: SessionStart adds `agent-bus: this session is on teams A, B.` as its first line
  for two or more teams. `pingbus send` and `say` infer the team on a several-team session: from
  `--re` (an event held by exactly one team's inbox) or from `--to` (every name fits exactly one
  team's record; a team with no verified record yet blocks inference); otherwise they exit 64 and
  list the active teams with their descriptions, and `--team` always wins. A status-line segment
  shows `bus: A,B` from a per-session record the SessionStart hook writes (mode 0600, removed at
  SessionEnd), never from the shared hooks daemon's environment.

## 3.97.7 — container 2.57 (unchanged)

- A headless bare `--teams` is refused with the reason: choosing a team needs a terminal, so
  name the seat with `--teams <seat>@<team>`.

## 3.97.6 — container 2.57 (unchanged)

- **`ccy --teams` with no value (or a team alone) is answered by `ccy-teams choose-teams`.**
  It replaces the hard stop "No team on this machine works on OWNER/REPO". It lists every team
  with what it is for and whether it covers the checkout, offers creating one, and for a team
  that does not cover the checkout offers to add the repository to its scope (host_vars edit and
  one play run, no homeserver restart) before the seat and role are chosen. With nobody to ask,
  a bare `--teams` is refused (64). `ccy-teams for-checkout --choose` and `ccy_seats_resolve`
  are gone.

## 3.97.5 — container 2.57

- No behaviour change; a two-assignment command that semgrep's bash grammar rejects is
  rewritten so the patterns gate scans the launcher again.

## 3.97.4 — container 2.57

- **A team's description reaches its agents, through the room topic.** The admin sets the
  team room's `m.room.topic` to the team's description on every apply (the fixed sentence when
  there is none); the syncer reads it (only from an event the admin sent, and only if it passes
  the 1 to 120 character grammar) into `about.json`. `pingbus status` prints an `ABOUT` line
  after a trusted team's `TEAM` line, and SessionStart adds "agent-bus: team TEAM is for: ..."
  per team that has one. The trusted team record is unchanged and old readers ignore the topic,
  so there is no upgrade-first hazard: a member on an older image or an older host zipapp (the
  agent-bus play updates that one) simply shows no description. A description change restarts no
  homeserver. The client and skill are in the image, so the container version moves to 2.57 and
  the image is rebuilt once.

## 3.97.3 — container 2.56

- **A plain launch is on no team.** Quick Launch takes the saved team only when a person
  answers yes to the offer that shows it; end of input (Ctrl-D) at the prompt is not a yes. A
  headless launch, a launch with no terminal to ask on and a session restore still take the
  saved token, keys and network, but never the saved seats: their summary shows the team as
  none and they say the saved one is not taken. Only `--teams` (for a restore, the session's
  own record) puts such a session in a team. A headless `ccy` run after
  a `--teams` session in the same checkout had been labelled with that session's seat (Plan
  00161 acceptance, M2.9). The image is unchanged.

## 3.97.2 — container 2.56

- **`pingbus recv` prints a ready reply command, and `--to` takes a seat's short name.** After
  each message from an agent or a human, `recv` prints a `REPLY` line holding the exact
  `pingbus --team TEAM say --to NAME` to answer it. `--to` on `send` and `say` accepts
  `<repo>.<seat>` when exactly one member has it; an ambiguous or unknown name is refused (exit
  64\) naming the candidates or the team's members. `send --help` and `say --help` show the
  forms. The client and skill are in the image, so the container version moves to 2.56 and the
  image is rebuilt once.

## 3.97.1 — container 2.55

- **The member kit carries the coordinator role.** `pingbus` takes `--to-coordinator` on `send`
  and `say`, copies the team's coordinator on what a worker tells a human, and says at session
  start which role the agent has and who the coordinator is; the skill gives role guidance. The
  kit is in the image, so the container version moves to 2.55 and the image is rebuilt once.

## 3.97.0 — container 2.54

- **`ccy --teams` offers the seat's role.** With a team alone (or a bare `--teams`) the seat
  chooser is now `ccy-teams choose-seat`, which, once a seat that exists is chosen, asks whether
  to keep its role, make it the team's coordinator (naming the current one, who becomes a
  worker) or stop it being one; sudo runs only when the role changes. A seat that is new joins
  as a worker. The role lives in the team record, so Quick Launch, which reuses the saved seat,
  brings it back, and its summary now names the team's seats with their roles
  (`ccy-teams describe-seats`). The bash chooser in `lib/agent-bus-seats.bash` is gone.

## 3.96.2 — container 2.54

- **Recording the Quick Launch team fails the launch when the session cannot be named.**
  `ccy-teams record-seats` now finds the current ccy tmux session itself (through the Go tmux
  adapter) and refuses, naming the tmux error, when it cannot; the launcher stops on that. The
  image is unchanged.

## 3.96.1 — container 2.54

- **A restore never gives a session a team.** The Quick Launch team is taken only by a launch
  that asks (or a headless one), never by a session restore, and it is written into that
  session's own registry record (`ccy-teams record-seats`), so a reboot restore replays the
  seats from the record: a session launched without a team restores without one. The image is
  unchanged.

## 3.96.0 — container 2.54

- **`ccy --teams` with no value finds the team.** It asks `ccy-teams for-checkout` which team
  works on this checkout's GitHub `owner/repo`: the one match is used (and said), several are
  chosen between, none is an error. Then it goes on as `--teams <team>`, with the seat chooser.
- **Quick Launch remembers the team.** The saved configuration holds the launch's seats
  (`LAST_TEAMS`, so its format is now 2: an older file is discarded with the usual message).
  Using the previous configuration launches into them again; an explicit `--teams` overrides
  them. `save_launch_config` is inlined at its one call. The image is
  unchanged.

## 3.95.10 — container 2.54

- **The single-attach hook quotes the session name.** `ccy_tmux_single_attach_hook` put a bare
  `-t "#{session_name}"` in a command tmux expands and `sh` then reads, so a directory-derived
  session name could run commands, and the target prefix-matched a longer name. It now uses
  `-t =#{q:session_name}`: shell-quoted by tmux, exact match. The image is unchanged.

## 3.95.9 — container 2.54

- **A library comment told the truth.** `lib/tmux-session.bash` said `ccy-sessions` used the
  take-over helpers; nothing calls them since the Go port. Comment only. The image is
  unchanged.

## 3.95.8 — container 2.54

- **The bash library drops what only the old `ccy-sessions` called.** The picker's
  confirm question, the CPU, network, token and key probe with its column heading, the
  terminals-on-a-session lookup, the Claude screen-state reader and the transcript lookup
  by resume id are gone: the Go binary reads all of them itself (`src-go/internal/sessprobe`,
  `internal/screen`, `internal/transcript`), and `ccy` and `cc` never called them. The
  picker row keeps its name, state, optional extra column and directory. The image is
  unchanged.

## 3.95.7 — container 2.54

- **`ccy-sessions` is now a Go binary.** The command moves from a bash script to
  `src-go/cmd/ccy-sessions` (Plan 00191), built by `play-claude-yolo.yml` from this checkout
  and installed at the same path with the same mode, so the boot restore unit, the
  set-going unit, `shutdown-with-update` and the self-update cycle call it as before. The
  picker, `--list`, `notify`, `reboot`, `restore`, `set-going` and `verify-restore` keep
  their output and exit codes. The bash libraries stay for the launchers' own use (the tmux
  insulation, the session registry); 3.95.8 removed the functions only the old command
  called. The image is unchanged.

## 3.95.6 — container 2.54

- **`ccy-teams` is now a Go binary.** The command moves from a bash template to
  `src-go/cmd/ccy-teams` (Plan 00191), built by `play-claude-yolo.yml` from this checkout
  and installed at the same path with the same mode. Behaviour is the same except that it
  never stops to prompt for a sudo password when it runs the installer: it calls
  `sudo -n`, so a refusal is reported at once. The image is unchanged.

## 3.95.5 — container 2.54

- **The session pickers use the terminal's own colours.** `ccy-sessions` and `ccy-teams`
  draw their list in the terminal theme's colours, with one amber accent for the pointer,
  matches and title, in place of fzf's default palette. `ccy-teams`' questions use the same
  accent. The image is unchanged.
- **A yes/no in the picker can default to yes.** `ccy_tmux_confirm` takes an optional
  fourth argument, `yes`, for a harmless step the person came to take (`ccy-teams`'
  "Copy the password?"); every other question still starts on Exit.

## 3.95.4 — container 2.54

- **Container 2.54: the image carries the pingbus that logs a ping the forge rate-limited
  as `forge-rate`, no longer `rate`.** `rate` is the bus's own flood limit, so the log could
  not tell a spent GitHub quota from a flood. Drop reasons are local log text, never sent to
  another member, so an older pingbus is unaffected. The version bump rebuilds the image once.
  No launcher behaviour change.

## 3.95.3 — container 2.53

- **Container 2.53: the image carries the pingbus that keeps each repository's answer in the
  forge cache file, drops a received ping the forge rate-limited as `rate` (not
  `unresolved`), and understands a team's `exclude`.** The pingbus zipapp is built into the
  image (`optional/agent-bus/`), so a session started from the old image ran the old one.
  The version bump rebuilds the image once. No launcher behaviour change.

## 3.95.2 — container 2.52

- **Container 2.52: the image carries the current pingbus and its skill.** Both are built
  into the image (`optional/agent-bus/`, the pingbus zipapp and the plugin's skill file), and
  they changed after container 2.51 (seat, config, forge and protocol changes, and the
  skill's text), so a session started from the old image ran the old ones. The version bump
  rebuilds the image once. No launcher behaviour change.

## 3.95.1 — container 2.51

- **No behaviour change.** The check that decides whether `--teams <team>` can show its
  seat chooser is no longer written in the shape of a question's own guard, so the test that
  removes each guard in turn again notices a missing one.

## 3.95.0 — container 2.51

- **`ccy --teams <team>` asks which seat.** A team named with no seat is the normal form
  (`ccy --teams long-term-support`). On a terminal, ccy shows this checkout's seats in the
  team in a gum chooser: each one's full handle (`<repo>.<N>+<host>.podman`), what runs in it
  (`ccy (podman)`) and whether it is free or held by a running session. The default is the
  lowest free seat, else the next free number. ccy names the handle before taking it, and
  writes the chosen `<seat>@<team>` into the launch's arguments, so a restart or a restore
  comes back in the same seat. A launch with nobody to answer (headless, no terminal, a
  restore, a restart) must name the seat. A team name with capitals is answered with its
  lower-case spellings (`longtermsupport`, `long-term-support`). Needs the matching
  agent-bus (`agent-bus seat choose`, `seat check --resolved`; play-agent-bus.yml).
- **The re-attach offer keeps `--teams`.** With `--teams`, ccy offers only the detached
  sessions that hold one of the requested seats, and shows each one's seats. When none
  does, it says so in one line and starts a new session. Before, Enter attached to any
  detached session and silently dropped `--teams`. Without `--teams` nothing changes.

## 3.94.2 — container 2.51

- **The shared picker shows colour.** `ccy_tmux_pick` runs fzf with `--ansi`, so a row or
  the header may carry colour and fzf still hands back the chosen row as plain text.
  ccy-teams colours its status words with it (Plan 00177); rows without colour look as
  before.

## 3.94.1 — container 2.51

- **A project image follows its base image.** A project with `.claude/ccy/Dockerfile` was
  rebuilt only when the base image's `claude-yolo-version` label changed, but the base's
  build context (the pingbus zipapp, its plugin) changes without that label moving. The
  project image then kept the old pingbus. ccy now records the base image's ID and rebuilds
  the project image when it differs. The first launch of each such project after this
  version rebuilds its image once.

## 3.94.0 — container 2.51

- **A running session's restore mark can be changed.** `ccy_registry_set_restore` in
  `lib/session-registry.bash` sets whether a session is started again after a reboot, the
  mark `--no-restore` sets at launch, and keeps the rest of its record. `ccy-teams` uses it
  for Ctrl-R. No rebuild.

## 3.93.3 — container 2.51

- **3.93.2 and 3.91.3 in one launcher.** The token usage report and import cleanup, with
  3.91.3's unmarked-packet GitHub probe. Nothing else changes. No rebuild.

## 3.93.2 — container 2.51

- **3.93.1 and 3.91.2 in one launcher.** The token usage report, import cleanup and
  3.91.1's SSH probe reply below, together with 3.91.2's Chrome download with curl and its
  one-key agent log on a failed forwarded key. The image is 3.91.2's: one rebuild on the
  next launch for a machine still on container 2.50.

## 3.93.1 — container 2.50

- **3.93.0 and 3.91.1 in one launcher.** The token usage report and import cleanup below,
  together with 3.91.1's GitHub SSH probe that shows ssh's own reply. Nothing else changes.

## 3.93.0 — container 2.50

- **A token import offers to remove the files that would shadow it.** A name launches with
  its earliest-dated file, so an old (often expired) `NAME.DATE.token` left on a machine
  wins over a renewal imported beside it. The script `ccy --export-token NAME` prints now
  lists the other dated files of that name after writing the new one and asks whether to
  remove them, default no. `CCY_TOKEN_IMPORT_REMOVE_OTHERS=1` removes and `=0` keeps
  without asking; with no terminal to ask, they are kept. It removes only
  `NAME.YYYY-MM-DD.token` files of that exact name and names each one. Export refuses a
  name outside letters, digits, `_` and `-`, since the name is written into the script.
- **Shadowing is reported where it bites.** `ccy --token-usage` flags a name whose launch
  file shadows a later one, and says `SHADOWED RENEWAL` with the file to remove when the
  launch file is unusable. `ccy --token NAME` warns whenever the name has more than one
  dated file, naming the one it uses.
- **A usage cache entry is one file, published by one rename.** Each name's entry is now
  `<name>.result`: the token file it was read with, the HTTP status and the figures. Fetch
  part-files are named by the worker's own PID. Two fetches of one name, from the menu or
  from two ccy processes, can no longer leave an entry whose file name and figures come
  from different fetches.

## 3.92.1 — container 2.50

- **`CCY_USAGE_TTL=0 ccy --token-usage` reports the figures it just read.** Every entry
  was judged out of date at age 0, so forcing a fresh read reported every token unavailable
  and exited 1. Only an entry older than the start of the run and past the TTL is out of
  date now.

## 3.92.0 — container 2.50

- **`ccy --token-usage [--json]` prints every token's usage limits and exits.** The figures
  the token menu shows when you press `u`, without the menu: no terminal, repository or
  container, and nothing written but the usage cache. One row per token name with the 5-hour
  and 7-day percentage and reset time, or one JSON object (keys listed in `ccy --help`).
  It fetches through the same cache as `u`, so it costs the same one small request per
  account and nothing within 15 minutes. A name with two token files is read with the
  earliest-dated one, the file `ccy --token NAME` launches with, and the other is listed
  as shadowed and never sent. Exit 1 when no token's usage could be read. No rebuild.
- **The usage menu no longer shifts a weekly figure into the 5-hour row.** A cache record
  was split with `IFS=$'\t' read`, and tab is IFS whitespace, so an empty 5-hour field was
  dropped and every later field moved up one. Records now split with every field in place.
- **A usage cache entry records the token file it was read with**, and a fetch for a
  different file of the same name refetches instead of reusing it. `--token-usage` never
  reports figures read with another file. The menu is not fixed by this: it lists every
  valid file, so two files of one name still share one cache entry and show one set of
  figures, and each `u` now spends one request on that entry. Open gap.

## 3.91.3 — container 2.51

- **The GitHub probe sends its packets unmarked.** By default OpenSSH tags its packets
  with a DSCP priority marking (`IPQoS ef cs0`). On a Wi-Fi network that drops marked
  frames, every probe timed out at the TCP connect, on port 22 and on 443 alike. Plain
  TCP, curl and container traffic crossed the same link without trouble, and ccy refused
  to start. The probe runs with `-F /dev/null`, which ignores the system ssh config as
  well as `~/.ssh/config`, so it now passes `-o IPQoS=none` itself. The rest of the
  host's ssh gets the same setting from `/etc/ssh/ssh_config.d/40-ipqos.conf`, which
  `play-basic-configs.yml` deploys. No rebuild.

## 3.91.2 — container 2.51

- **The image build fetches Chrome with curl.** `agent-browser install` gives each attempt
  at the 190 MB Chrome for Testing zip 120 seconds in total, a limit nothing can change.
  On a link slower than about 1.6 MB/s, every attempt fails partway through and the image
  build fails with it; two builds out of three failed that way on one host in a day. The
  Dockerfile now reads the same Stable version and URL from Chrome for Testing and
  downloads the zip with curl. curl has no total limit, and each pass resumes the partial
  file, ten passes at most. The zip is unpacked into the folder `agent-browser install`
  checks, and the build fails unless the install then reports Chrome as already installed.
  One rebuild on the next launch.
- **A forwarded key that fails the GitHub probe prints the one-key agent's log.** The log
  records what your ssh-agent answered. It lives in a directory ccy removes when it stops,
  so until now it was gone before anyone could read it.

## 3.91.1 — container 2.50

- **A failed GitHub SSH probe shows ssh's own reply.** The launcher probes each chosen key
  against GitHub before it starts the container. When no `Hi <login>!` came back, it
  discarded ssh's output and said the key "is not registered with any GitHub account".
  That was wrong whenever the cause was a dropped connection or an agent that would not
  sign, and it left nothing to tell them apart. The probe now prints ssh's reply, the
  endpoint and ssh's exit status on stderr. The error says which reply means an unknown
  key and which means the network.

## 3.91.0 — container 2.50

- **A container git that cannot read the repository stops the session** (Plan 00169). A
  host git 2.48 or later writes `extensions.relativeWorktrees` into the shared `.git/config`
  when a worktree is added with `--relative-paths`; the image's git 2.39 then refuses the
  whole repository, and every session started with no git and no hooks daemon, silently.
  The entrypoint now runs `git -C /workspace rev-parse --git-dir` straight after git is
  configured. If it fails, it prints the container's `git --version`, then git's own
  message verbatim, and exits 1 before Claude starts. The launcher only starts from a
  directory holding `.git`, so the check has no non-repository case to allow. One rebuild
  on the next launch.

## 3.90.1 — container 2.49

- **Transcript times are read as UTC in any zone.** `ccy_transcript_took_input_since` and
  `ccy_transcript_compacted_since` turn a transcript's `Z` timestamps into epochs with jq's
  `fromdateiso8601`. jq 1.6 (the Debian image's) adds an hour to such a time whenever the local
  zone is in daylight saving, so once 3.90.0 gave containers the host's zone, input typed
  just after a send was dated an hour late and counted as later than it was. jq now runs
  with `TZ=UTC` for both.

## 3.90.0 — container 2.49

- **Containers run in the host's time zone** (Plan 00165). A container shares the host's
  clock but not its zone: the image's `/etc/localtime` is `Etc/UTC` and nothing set `TZ`,
  so the status line and `date` in every session showed UTC, not the desktop
  clock's local time. The launcher now passes `-e TZ=<zone>`, the host's IANA zone name from
  `timedatectl show -p Timezone --value`, or from the target of the host's `/etc/localtime`
  link when timedatectl gives nothing usable. The name must exist under the host's
  `/usr/share/zoneinfo`; if neither source gives one, the launch stops with the reason
  instead of starting on UTC. `TZ` rather than podman's `--tz=local`, because docker has no
  `--tz` and an `export TZ=...` in a project's `ccy.env` or `ccy.env.local` still wins.
- **Container 2.49** installs `tzdata` by name. The base image has it today, but without
  `/usr/share/zoneinfo` glibc reads `TZ=Europe/London` as UTC without a word, and the
  floating `node:lts-slim` base will move to a Debian release that does not install it by
  default. One rebuild on the next launch.

## 3.89.1 — container 2.48

- **A restore answers the compose question from the session's record** (fedora-desktop#87,
  Plan 00135). A session restored after a reboot found its project's compose network with
  the containers stopped and waited at `Start services with podman-compose up -d? [Y/n]`
  with nobody there. A session's record now keeps how the compose services stood when the
  session started (`compose=started|declined|running`, an optional key; the record format
  stays 1), and a restore replays it as the new `--compose start|skip` flag (`ask`, the
  default, asks). A record from an older ccy has no answer: its restore asks in the pane,
  says why, and records the answer.
- **A restore never ends on a stack that will not start.** Ending the launch would make the
  session's record go with it, and the session would never be restored again. A restore
  tries `up -d` three times, ten seconds apart, then asks the compose question in its pane
  (y tries again, n carries on without the services and leaves the record saying started,
  Ctrl+C ends the session), where `verify-restore` reports it. `--compose start` given to a
  launch outside a restore still ends that launch with the reason.
- **No launch question is read with nobody to answer it.** Under `--headless`, or with
  stdin that is not a terminal, each launch question takes its one safe answer or stops the
  launch naming the question and the flag that answers it, instead of reading the session's
  input, hanging, or ending on EOF with nothing said. A restore and a restart take the same
  safe answers (keeping old session directories, continuing without a vanished network or
  without an SSH key, GitHub over 443). `--debug` is refused under `--headless` or with no
  terminal, since its layer chooser asks.
- **Behaviour change: a launch with no terminal no longer starts the compose services by
  default.** Before, such a launch reached the compose question, read end-of-input, and took
  the default, yes, running `up -d`; under `--headless` with piped input it read the
  session's own input as the answer. It now stops, naming `compose-start` and
  `--compose start|skip`. Give the flag to any scripted or `--headless` launch in a project
  whose compose services may be stopped.

## 3.88.2 — container 2.48

- **Flags after `--` are forwarded without being judged** (Plan 00161, found by U20's M2).
  ccy checks each `--flag` meant for claude against `claude --help` before any container
  work, and its own comment said flags after `--` were skipped, but they were judged too.
  The third of three back-to-back headless launches was refused for `--input-format --verbose --model`, all after `--`, when the host's `claude --help` answered with
  something other than the help. Now only flags before `--` are judged, and help text with
  no `Usage:` line counts as no help, so the check falls back to the image's or skips.

## 3.88.1 — container 2.48

- **A headless launch never stops at a container menu** (Plan 00161, found by U20's M2).
  `ccy --headless` in a checkout with another ccy container running reached the "Existing
  Containers Detected" menu, and its stdin was the session's own input: every read got an
  invalid answer and it looped for ever. A headless launch now takes the answers a restore
  and a restart already take: it starts alongside the project's running containers, and
  leaves containers without a terminal running. Several seats of one team in one checkout
  are each such a container.
- **Both container menus give up** when their input closes, or after three wrong answers,
  and the launch exits 1. Quitting with `q` still exits 0.

## 3.88.0 — container 2.48

- **A restored session is set going** (Plan 00135 Phase 8, fedora-desktop#88). A session
  restored with `--continue` came back at an empty prompt and waited for a person. Typing
  `/compact` into it from outside after the restore landed behind work already under way.
  `ccy-sessions set-going`, run by the new `ccy-sessions-set-going.service` after the
  restore, now waits for each started session's Claude prompt to draw. It then reads the
  context size from the conversation's transcript and types `/compact` at or above
  `ccy_restore_compact_floor_tokens` (150,000 by default), else `continue`. A session found
  already running is never typed into. One whose prompt never draws, that is busy, or whose
  context cannot be read is left alone and named, as is one with someone attached or text
  in its input box. Two sessions that resume one conversation get one set going, the other
  is named `shares-conversation-with-<name>`; a `--resume <id>` launch is judged on that
  conversation; a session with no supervisor gets `continue` once its compaction ends. The
  restore manifest is now format 2, written under a lock, and records what each session
  got; a second restore in a boot keeps what set-going did. A format-1 manifest from an
  earlier restore in the same boot is refused by name.
- **`verify-restore` checks the input was taken.** A session set going whose transcript
  shows no input within two minutes is `NOT-SET-GOING compact-not-started` (or
  `continue-not-started`), and one left alone is `NOT-SET-GOING <reason>`; neither counts
  as OK. `--wait` stops once the restore has settled (nothing `STARTING` or
  `SETTING-GOING`, the same report twice running) rather than only when every session is
  OK. `fedora-desktop-self-update verify` waits up to 25 minutes instead of 5; a failed
  verify keeps the check owed, so a later run checks again, and a pass clears its unit's
  failed state (exit 25 when it cannot). Gated by `scripts/test-ccy-session-registry.bash`,
  `scripts/test-ccy-sessions-reboot.bash`, `scripts/test-self-update-cycle.bash` and
  `tests/helpers/self_update/test_cycle.py`.

## 3.87.1 — container 2.48

- **Key files that need a passphrase are forwarded from your ssh-agent, alone** (Plan
  00163). When a selected key file needs a passphrase and the session's agent holds a key
  with its fingerprint, ccy no longer mounts the file and asks for the passphrase. It starts
  its one-key agent (`ssh_agent_filter.py`, installed beside the launcher's libraries), which
  lists and signs with the selected keys only and refuses everything else, adding, removing
  and locking keys and every agent extension included, and mounts its socket where
  `--ssh-agent` mounts the agent; passphrase-less key files are mounted beside it. It does so
  only when that leaves no selected key needing a passphrase, and never beside
  `--ssh-agent`. The headless, restart and restore checks take the same decision
  (`ccy_agent_forward_select`), so a launch they pass never stops at a prompt. A headless
  launch, a restart and a restore of such a session start with no prompt; commit signing
  names the key's public half. The fingerprint is taken from the key file itself, and a
  `.pub` beside it that names another key stops the match. Saved Quick Launch choices and
  session records still name the key files. The one-key agent lives in an owner-only
  directory on `XDG_RUNTIME_DIR`, serves at most 16 clients, and stops with the launcher
  (known by pid and start time). It is covered by the runtime hash (`lib/*.py`) and the
  pre-commit version gate. The refusals for a key that needs a passphrase now say to
  `ssh-add` it, not to use `--ssh-agent`. Plain `--ssh-agent` is unchanged. Gated by
  `tests/helpers/ssh_agent_filter/` (a real ssh-agent holding two keys),
  `scripts/test-ccy-ssh-handling.bash`, `scripts/test-ccy-git-signing.bash`,
  `scripts/test-ccy-restart-request.bash` and `scripts/test-ccy-container-version-hook.bash`.

## 3.86.3 — container 2.48

- **Quick Launch keeps its saved choices across ccy versions** (Plan 00135 Task 7.5). The
  saved `.claude/ccy/.last-launch.conf` was deleted on every `CCY_VERSION` change, so after
  most deploys the next launch went through every prompt again, a session restored with no
  launch flags stopped at them, and a headless launch was refused. The file is now kept
  while its format (`SAVED_CONFIG_VERSION`, still 1, raised only when the keys or their
  meaning change) matches, whichever ccy version wrote it. It is discarded, as before, when
  the format differs or is missing, and now also when `LAST_TOKEN`, `LAST_SSH_KEYS` or
  `LAST_NETWORK` is missing; values the file does not set are no longer taken from the
  environment. Files written by earlier versions are format 1 with the same keys, so they
  are kept. The saved token, keys and network go through the same checks as before. Same
  version with a different hash (an unbumped change) still warns, but no longer discards.
  Gated by `scripts/test-ccy-teams.bash`.

## 3.86.2 — container 2.48

- **Every `PINGBUS_*` variable is refused from `ccy.env` and `ccy.env.local`** (Plan
  00161 D62). The entrypoint checked only `PINGBUS_SEATS`, `PINGBUS_TEAMS` and
  `PINGBUS_HOME`, so a `PINGBUS_FORGE_TOKEN` or `PINGBUS_FORGE_TOKEN_FILE` in either file
  still reached pingbus, though both files are meant to say nothing about the bus. It now
  compares every `PINGBUS_*` variable before and after sourcing them, and a launch in which
  either file set, changed or unset any of them is refused, naming each one. Gated by
  `scripts/test-ccy-agent-bus.bash`, which now also replays the entrypoint's
  `pingbus seat exec -- …` command line through the real zipapp.
- **A headless launch's Quick Launch banner goes to stderr.** With no launch-choice flag,
  the banner and "Headless launch: using the previous configuration." were printed on
  stdout, which is the headless session's own output. The whole Quick Launch block now
  writes to stderr, the interactive prompt included (it already did). Gated by
  `scripts/test-ccy-teams.bash`.

## 3.86.1 — container 2.47

- **`--no-supervise` runs `claude` unwrapped even when the project arms a wrapper.** A
  project's `ccy.env` (or `ccy.env.local`) arms the supervisor with
  `export CCY_CLAUDE_WRAPPER="${CCY_CLAUDE_WRAPPER:-…}"`, and `--no-supervise` forwards no
  value to beat it, so the project's wrapper came back and the flag did nothing in such a
  project. The entrypoint now sets every wrapper aside under `--no-supervise`, saying on
  stderr which one it did not use. A headless session driven through a pipe (Plan 00161's
  acceptance) needs this: the PTY supervisor is not for piped input. Gated by
  `scripts/test-ccy-agent-bus.bash`.

## 3.86.0 — container 2.46

- **`ccy --teams <seat>@<team>[,…]` puts a session in agent team bus teams** (Plan 00161),
  one seat in each team; a plain `ccy` is in no team. The list is checked on the host by
  `agent-bus seat check` before any prompt, SSH or token work (64 a malformed list, 78 a
  team not running here, 78 with no `agent-bus` installed), and `agent-bus seat take`
  creates any missing seat and refuses a held one (75) just before the container starts.
  The container gets `PINGBUS_SEATS` and the `ccy-seats` label, and a restart or restore
  comes back with `--teams <canonical list>`. Gated by `scripts/test-ccy-teams.bash`.
- **The entrypoint takes seats only from the launcher.** With `PINGBUS_SEATS` it puts
  `pingbus seat exec --` in front of both final exec lines, which claims every seat and
  checks each bundle, and adds the bus plugin and settings. `PINGBUS_SEATS`, `PINGBUS_TEAMS`
  or `PINGBUS_HOME` set, changed or unset by `ccy.env` or `ccy.env.local` refuses the
  launch (every `PINGBUS_*` variable since 3.86.2), as does a
  `PINGBUS_TEAMS` or `PINGBUS_HOME` from the launcher (a ccy older than the image). 3.85.0's
  `PINGBUS_TEAMS` opt-in in `ccy.env.local` is gone. Gated by `scripts/test-ccy-agent-bus.bash`.
- **`ccy.env.local.dist` version 3** drops the `PINGBUS_TEAMS` block and says that
  `HOOKS_DAEMON_HOSTNAME` also names a new seat's host. A `ccy.env.local` based on version 2
  gets the usual launch warning: take any `PINGBUS_TEAMS` line out of it.
- **A headless launch never prompts for its launch choices.** With no `--token`,
  `--ssh-key`, `--ssh-agent`, `--no-ssh`, `--network` or `--no-network` it takes the saved
  Quick Launch choices without asking (an empty saved key or network meaning `--no-ssh` or
  `--no-network`), and is refused when there are none. A key that needs a passphrase
  refuses a headless launch before the container starts, naming `ssh-add`.

## 3.85.2 — container 2.45

- **A checkout's own signing setting decides whether a signing key is needed.** ccy read
  `commit.gpgsign` and `tag.gpgsign` only from `~/.gitconfig`, so a repository whose
  local config turns signing off was refused a launch without an SSH identity ("every
  commit would fail"), though git in it makes no signed commits. Each setting is now
  taken from the project's local config when set there, else from `~/.gitconfig`; a
  project that turns signing on needs a key even when `~/.gitconfig` does not. Gated by
  `scripts/test-ccy-git-signing.bash`.

## 3.85.1 — container 2.45

- **The informational options work from any directory.** `ccy --version` (`-v`),
  `ccy --help` (`-h`) and `ccy --list-tokens` on its own now print and exit before the
  repository-root check, so they no longer fail with "Not in a git repository root
  directory" when run from a home directory. Every other invocation, `--list-tokens`
  combined with other options included, still refuses to run outside a repository root.
  Gated by `scripts/test-ccy-info-flags.bash`.

## 3.85.0 — container 2.45

- **A checkout can join the agent team bus (Plan 00161).** The image carries the member
  kit under `/opt/claude-yolo/optional/agent-bus/`: the `pingbus` zipapp, which
  `play-claude-yolo.yml` builds from `helpers/` with the same reproducible builder as
  `agent-bus-install`, the Claude Code plugin and its settings. It is inert until the
  checkout's `ccy.env.local` sets `PINGBUS_TEAMS`. Then the entrypoint runs
  `pingbus config check` against the bundles under `PINGBUS_HOME` (default
  `/workspace/.claude/ccy/pingbus`) and refuses to start if it fails. It links `pingbus`
  onto `PATH` and gives `claude` `--plugin-dir` and `--settings` right after its name, so
  they land inside a supervisor wrapper's `--`. `PINGBUS_TEAMS` set anywhere before
  `ccy.env.local` is read (`ccy.env`, the image, the environment) is refused: a session can
  edit those, but not the read-only `ccy.env.local`.
- **`ccy.env.local.dist` version 2** adds the commented `PINGBUS_TEAMS` block. A
  `ccy.env.local` based on version 1 gets the launch warning: compare the two files.

## 3.84.0 — container 2.44

- **`ccy.env.local` is read-only inside the container.** When `.claude/ccy/ccy.env.local`
  exists, ccy binds it read-only over the writable workspace. A session can no longer
  rewrite the install's own settings, such as the role the hooks daemon matches. Change it
  where the install's IaC places it, on the host. With no file there is no mount, so the
  guard covers only a file that exists. A `ccy.env.local` that is not a regular file stops
  the launch.

## 3.83.0 — container 2.44

- **ccy writes `.claude/ccy/ccy.env.local.dist` itself.** On every launch ccy writes its
  tracked template for `ccy.env.local` and keeps it current. The template has commented
  placeholders for one install's own settings, never secrets, starting with the hooks
  daemon's host role `HOOKS_DAEMON_HOSTNAME`. Its first line is
  `# ccy.env.local.dist version N`. A checkout's `ccy.env.local` is placed by that
  install's IaC and starts with `# based on ccy.env.local.dist version N`. The launch warns
  when that version is older than the dist's, or missing. ccy never writes
  `ccy.env.local`. A dist written by a newer ccy elsewhere is left alone, with a warning.

## 3.82.1 — container 2.44

- **`--max-age`, `--run-for` and `--until` work with the hooks daemon's supervisor
  launcher.** From its release after 3.68.0, the daemon's deployed `ccy.env` arms the
  supervisor through its own launcher, `.claude/ccy/claude-supervise --arm --`, which execs
  its sibling `claude-supervise.py`. The entrypoint accepted only a wrapper naming
  `claude-supervise.py` itself, so in a project armed that way a session limit passed the
  host's checks and every prompt, then refused inside the container. It now finds the supervisor through either form and reads the plugin API from the
  `.py` beside the launcher. `ccy --supervise` was the way round it until this release.

## 3.82.0 — container 2.43

- **A restored session no longer stops at the SSH key menu when its key was chosen there.**
  A session started with `--token`, `--network` or `--no-network` skips Quick Launch, so a
  key picked at the "Select SSH key" menu was in no argument and its restore after a reboot
  waited at the same menu with nobody to answer. The launcher now adds `--ssh-key <file>` to
  the session's restore record once the key is chosen. A session with no launch choice in
  its arguments is left to Quick Launch; its saved settings are discarded on every ccy version
  change, this one included, so the first restore after an upgrade still prompts. A
  forwarded agent, or no key, cannot be replayed: that restore still stops at the menu, and
  `ccy-sessions verify-restore` reports it as `WAITING-AT-PROMPT ssh-key`.
- **`ccy-sessions reboot` refuses before warning anyone if it could not reboot.** It asks
  logind's `CanReboot` first. Any answer but `yes` (`challenge` from a login with no
  terminal, where polkit refuses `systemctl reboot`) is refused up front, with
  `sudo /usr/local/bin/reboot-with-update --in N` as the way round it. Every session that cannot be warned
  is listed in the same refusal, by name, with its options: end it, or install the daemon in
  its project. A `systemctl reboot` that fails is reported as a failure, not a cancellation;
  the sessions are still told the warned reboot is not happening.
- **`ccy-sessions verify-restore` runs.** It read each session's screen with
  `capture-pane -t =<session>`, which tmux takes as a session target but not as a pane
  target, so it failed on the first session with `can't find pane`. It now asks for
  `=<session>:`.

## 3.81.0 — container 2.43

- **`.claude/ccy/ccy.env.local.dist` can be tracked.** It is the commented template for the
  untracked `ccy.env.local`: placeholders for settings specific to one install, such as the
  hooks daemon's host role, and never secrets. The generated `.claude/ccy/.gitignore` lets
  it through, an older one is given the exception on the next launch, and the tracked-files
  guard accepts it. `ccy.env.local` itself stays ignored, and the guard still refuses to
  start if it is tracked. The template's content and its updates come from the hooks daemon.

## 3.80.0 — container 2.43

- **A project can keep untracked ccy settings in `.claude/ccy/ccy.env.local`.** The
  entrypoint sources it inside the container right after `ccy.env`, so its values win over
  the project's. `.claude/ccy/.gitignore` already ignores it. Use it for a setting that
  belongs to one checkout and must not be committed.

## 3.79.1 — container 2.42

- **Attach and take-over count a session's terminals the way the one-terminal rule does.**
  They read tmux's attached count, which leaves out a terminal that has been told to leave
  but has not yet gone, or one that is suspended; the server-side rule counts every client
  tmux lists. In that gap a take-over attached, the rule detached the new terminal at once,
  and the take-over still reported success. Both now ask `list-clients`, wait until it shows
  no other terminal, and say so — `ccy-sessions` exits 1 — when this terminal was not left
  on the session.
- **A terminal that leaves just before the take-over detaches it is not an error.** tmux
  fails that detach for want of a client; the take-over now looks again and attaches when
  the session is free. A session that ends during the wait is reported at once, not after
  the five seconds.
- **Ctrl-T asks tmux who holds the session, whatever the row says,** so a session held by a
  suspended terminal (shown as "detached") can be taken over too. After three failed tries
  the picker names the sessions a take-over was tried on instead of saying nothing changed.

## 3.79.0 — container 2.42

- **`ccy-sessions` can take over a session that is open in another terminal.** A session is
  attached from one terminal only, so a terminal that dropped without letting go — an SSH
  connection that died while its tmux client stayed connected — held its session, and every
  other terminal was refused it with "open elsewhere". Ctrl-T on such a row asks first,
  naming the other terminal and how long it has been idle (`/dev/pts/3 (idle 3 h)`), then
  detaches that terminal and attaches this one. Only the other terminal's tmux client is
  detached: the session and everything in it keep running. If the session ended meanwhile
  it is reported and nothing is attached; if tmux refuses the detach, or the other terminal
  has not let go within five seconds, nothing is attached either and the reason is shown.
  Ctrl-T on a detached row simply attaches it, as Enter does.
- **Enter on an "open elsewhere" row, and `ccy`/`cc` at launch, point at Ctrl-T.** The
  launch-time offer still lists only detached sessions — a project open in another terminal
  on purpose starts a second session without a question — and names `ccy-sessions` Ctrl-T
  as the way to take one of the others over.

## 3.78.1 — container 2.42

- **`--until HH:MM` takes "today" from the time it is given.** The parser asked the clock
  for today's date but compared the result with the time it was passed, so the two agreed
  only when that time was the clock's. At launch they are the same moment and nothing
  changes; the unit test, which injects a fixed time, passed only on the day it was
  written and failed on every other day, including CI on 2026-10-04.

## 3.78.0 — container 2.42

- **`ccy-sessions` names each session's token and SSH key...** Two new columns, read off the
  `ccy-token` and `ccy-ssh-keys` labels every ccy container already carries, in the same one
  engine query that fills the network column: `none` when the session was given none, `-`
  for a `cc` session or a container that has exited, `unknown` when the engine could not be
  asked. Several keys are joined with commas.
- **…and how busy each one is.** A CPU column, after the state: the CPU time used by
  everything the session runs (its container's processes and its own on the host) over a
  one-second sample, as `top` shows it, so 100% is one whole core. The list takes about a
  second longer to appear because of it.
- **`ccy-sessions --list` (`-l`) prints the table and exits.** A heading and one row per
  session on stdout; nothing opens and no terminal is needed, so it works over ssh and in a
  pipe. No sessions prints nothing on stdout and says so on stderr.
- No image change, so no rebuild.

## 3.77.1 — container 2.42

- **`--max-age`, `--run-for` and `--until` give a session a lifetime.** `--max-age 3d`
  restarts the session on a fresh container (and so the newest Claude Code) once it has run
  that long. `--run-for 2h` and `--until 17:30` tell the session once, at the deadline, that
  its time is up; they never end it. Durations are days, hours and minutes (`90m`, `12h`,
  `1d12h`). All three are off unless given; `CCY_MAX_AGE` sets a default for `--max-age` and
  `CCY_RESTART_WARN_MINUTES` the warning lead (default 10). The session is warned when it is
  idle inside that window; a session busy through the whole window gets no warning.
- **Done by a supervisor plugin the image ships**
  (`/opt/claude-yolo/supervisor-plugins/ccy_lifecycle.py`, root owned, outside the project
  mount), which is why the container version moves to 2.42. The entrypoint adds it to the
  supervisor's command line only when an option is set; without one the wrapper line is
  unchanged. Two sessions in one project keep separate `--max-age` clocks.
- **Refused before any prompt** when a value is bad (with an example), with `--no-supervise`,
  or when the project has no supervisor or one older than the hooks-daemon supervisor plugin
  API (upgrade the hooks daemon there). The host only reads the supervisor file. The
  entrypoint checks a wrapper set by `CCY_CLAUDE_WRAPPER` or `ccy.env` the same way.
- **A session can ask to be restarted, and CCY honours it.** The supervisor ends the session
  at an idle point, writes `.claude/ccy/state/restart-request.json` and exits with status 75.
  When the container exits with 75 and that file is fresh and well formed, CCY removes it,
  updates Claude Code in the image, and relaunches with `--resume <session-id>`. The
  relaunch asks nothing: it carries the token file, SSH keys (or `--ssh-agent` / `--no-ssh`),
  GitHub-443 mode and network the session actually used, including choices made at prompts,
  and takes the one safe answer at the prompts that have one. It stops with the manual
  `ccy --resume <id>` command instead of waiting, for an SSH key that needs a passphrase
  (unless a server restore's passphrase file is in force; 3.76.0's `SSH_ASKPASS` unlock needs
  someone present, so it does not apply), an expired token, or a token that fails validation.
  For unattended restarts use a key with no passphrase, or `--ssh-agent`, which exposes every
  key the agent holds. On an unattended launch the GitHub identity check gives up after 60 s
  (`CCY_UNATTENDED_PROBE_SECONDS`) rather than wait on an agent that asks before signing. A deadline is absolute and survives the restart; the `--max-age` clock
  starts again. The supervisor's "restarted, now on Claude Code X" marker is left for the
  next supervisor to read.
- **It cannot loop.** At most 3 restarts per project per hour (`CCY_RESTART_MAX`,
  `CCY_RESTART_WINDOW_SECONDS`), counted in `~/.cache/claude-yolo-restart-history/`, which a
  rebuild does not touch. Then CCY stops with the command to resume by hand. The request file
  is written by code in the container, so it is refused unless it is a regular file under
  4 KiB, JSON, less than five minutes old, with a UUID session id. Status 75 with no usable
  request is reported on stderr and passed through. If the image update fails, CCY stops
  rather than relaunching on the old version.
- **Deployment and checks.** The play deploys the two new libraries. A test checks it deploys
  every `lib/*.bash`. The pre-commit hook requires a container version bump for a change to
  the Dockerfile or any file its `COPY` lines take from the repo. Unit-tested in
  `scripts/test-ccy-lifecycle.bash`, `scripts/test-ccy-restart-request.bash`,
  `scripts/test-ccy-container-version-hook.bash` and `tests/helpers/ccy_lifecycle/`.
  A live restart needs trying on a host.

## 3.76.0 — container 2.41

- **One encrypted key file unlocks with no prompt when your own `SSH_ASKPASS` helper can
  answer for it.** A key file is unlocked twice, on the host and again in the container, and
  the agent route that avoids both prompts hands the container every key the agent holds
  and runs it without SELinux confinement. Now, when `SSH_ASKPASS` names an executable and
  exactly one encrypted key file is selected, the launcher asks that program once, in
  ssh-add's own words, and feeds the answer to both unlocks through the stage a session
  restore already uses. The container gets that one key file, read-only, and stays confined.
  The answer sits in an owner-only file on the runtime directory for the length of the
  launch, is removed once it has been copied where it is needed, and is never in argv or the
  environment. The launcher names the terminal for a helper that asks through gpg. Several
  keys, a passphrase-less key, the forwarded agent, a launch with no terminal, or a helper
  that gives no answer leave the ordinary prompting as it was.
- **The ssh-agent row says what it hands over.** It now says the container can use every key
  the agent holds. The agent is no longer the default when it holds the key the menu would
  pick (3.74.0 made it so; a key file with a helper is the narrower route to the same no-prompt
  result).

## 3.75.0 — container 2.41

- **Ctrl+V pastes an image from the host clipboard into a session.** Claude Code reads the
  clipboard with `wl-paste`, which the image did not carry. It now ships `wl-clipboard`,
  which reads the host clipboard through the Wayland socket the launcher already mounts, so
  no new access is granted. GNOME makes `wl-paste` win focus before it may read, and Claude
  waits on it with no timeout, so a wrapper caps each call at 5 s and fails with a message
  rather than freezing the paste. Proven on a GNOME Wayland host (Plan 00151). `imgpaste`
  remains the route on hosts with no local clipboard.

## 3.74.0 — container 2.40

- **A key the remote and the account both name is listed once.** The remote's own key can be
  one of the `github_` account keys; the menu showed it twice, with the push and agent marks
  on only one line. It is now one line carrying both.

## 3.73.0 — container 2.40

- **An ssh-agent that already holds your account key is the way to a session with no
  passphrase prompt, and the key menu now says so.** A key file picked at the menu is
  unlocked twice, on the host and again in the container. The session's ssh-agent asks for
  neither, but nothing pointed at it. CCY now matches each `github_` key against the agent
  by fingerprint. A key the agent holds is marked "also in your ssh-agent", and the agent
  row names the keys it holds. When no key is verified to push and the remote names no key
  of its own, the agent is the default where there was none. A verified pusher, or the
  remote's own key, still wins. When a key that can push is also in the agent, the agent
  is listed beside it on the short list.

## 3.72.1 — container 2.40

Fixes to 3.72.0's unattended unlock, found in review before it reached any host.

- **A ccy you start yourself on a server after a reboot works again.** The restore left
  `CCY_RESTORE_SSH_PASSPHRASE_FILE` in its environment. It starts ccy's tmux server, so
  every later pane inherited the variable, and a ccy started there refused it and exited.
  The restore now drops it before tmux runs. Only the restored commands get the path.
- **A launcher killed during its SSH key probe leaves nothing behind.** A reboot's SIGTERM
  could leave the probe's passphrase copy, and its ssh-agent with the unlocked key. A trap
  set before the probe now removes both.
- **`podman exec` into a restored container no longer inherits `SSH_ASKPASS`.** The
  launcher only mounts the askpass stage. The entrypoint sets the askpass variables for its
  own `ssh-add` alone, which is why the image moves to 2.40.

## 3.72.0 — container 2.39

- **A session restored on a headless server unlocks its SSH key with nobody at the
  keyboard** (Plan 00135). It used to stop at the passphrase prompt, on the host and again
  in the container. On a server with `ccy_restore_sessions: true` and a GitHub identity,
  `play-claude-yolo.yml` now writes the vault's `github_ssh_passphrase` to an owner-only
  file. It also adds a drop-in that names that file to `ccy-sessions-restore.service`. The
  restore feeds it to `ssh-add` through `SSH_ASKPASS`, the way `run.bash --headless`
  loads the same key. Interactive launches, and every desktop, prompt as before.
- **Only the restore path uses it.** `CCY_RESTORE_SSH_PASSPHRASE_FILE` on any other launch
  is refused. The passphrase goes only to `ssh-add`: never into argv, a log or the pane.
- **A missing or wrong passphrase fails at once.** A missing, empty or other-readable
  passphrase file stops the restore before any session starts. A key the passphrase does
  not open fails that launch. The askpass helper refuses ssh-add's "try again", which
  real ssh-add would otherwise repeat for ever.
- **Each passphrase copy is removed once its key is added.** The host's copy goes after
  the probe unlock. The container's copy and helper are removed by the entrypoint before
  Claude starts, which is why the image moves to 2.39.

## 3.71.0

- **The SSH key menu offers only the keys that can push to the project's remote**, when
  the push probe finds any (Plan 00145). ENTER takes the first, in either list. `a` shows
  every identity, and picking one there that is not confirmed to push asks
  `Use it anyway? [y/N]` first: a probed key is named as unable to push, and the remote's
  own key or the agent, which are never probed, as unchecked. When no key can push (a new
  repo, or one nobody has access to yet) the menu lists every identity as before, with no
  extra question.
- **The key menu fails the launch on closed input or after three invalid picks**, instead
  of looping on the prompt. A number too long to compare is invalid; it used to slip
  through as a pick.

## 3.70.1

- **A forwarded agent that is empty or locked is named as such**, with how to unlock it,
  rather than reported as not holding the key.
- **A host key given as a `key::` literal is named by its type**, and the refusal no
  longer tells you to `ssh-add` the literal.

## 3.70.0

- **The container signs with the session's own SSH key, through an ssh-agent** (Plan 00139
  D5). The login keys now sign, so no private key is copied in for signing any more. A
  key chosen at launch signs through the container's agent. A session given only a
  forwarded agent signs with the key git on the host picks for the project, as its
  public half, provided that agent holds it. A launch that would sign with a key no agent
  holds is refused, and the refusal says how to load it.
- **`--no-ssh` with signing on is refused.** The session has no key to sign with, and
  every commit it made would fail.

## 3.69.1

- **The relabel check no longer stops launches that podman would have started.**
  - A directory you cannot open, owned by one of your container uids (a container's data
    directory, say), made `find` fail and the launch stop. Such a directory is now passed
    over, because podman can open it from inside its user namespace. One owned by anyone
    else is still listed.
  - A warning podman printed was read as part of its uid map, which then looked unreadable.
    Only podman's output is parsed now; its warnings reach the terminal.
- **A walk that did not finish now stops the launch**, before the fix as well as after it.
  Previously an incomplete walk was counted as complete, and could be followed by "now
  yours".
- **A session with a forwarded agent is not relabelled.** It runs with SELinux labelling
  disabled, so nothing it reads needs the label, and the relabel check does not run.
- **The test runs as any user.** It no longer chowns fixtures, which needed root and turned CI
  red. A stub uid map decides which entries count as foreign.

## 3.69.0 — container 2.38

- **Each browser command allows one open session at a time** (Plan 00140). Every
  agent-browser session name is a separate browser: four names gave four Chromiums,
  about 14 processes each. Agents followed upstream's advice to start a named session
  per task, and bare `close` shut only one, so browsers piled up. The idle reaper could
  not stop this, because each new session starts its own timer. The three wrappers now
  go through `agent-browser-session-guard`. It refuses (exit 3) a command that would
  start another session while one is open, and names the open session to reuse or
  close. Reusing a session and commands that start no browser (`close`, `session`,
  `skills`, `--help`, ...) are never refused. A project that needs two at once sets
  `CCY_BROWSER_MAX_SESSIONS` in its `ccy.env`.
- **`agent-browser-headless --headed true` no longer opens a window.** The CLI takes the
  last copy of a repeated flag (measured for `--session`, `--namespace` and `--headed`),
  so a caller's own copy overrode the wrapper's. The Dockerfile said the opposite. The
  commands now refuse (exit 2) a copy of any flag they set themselves.
- **The browsing skill has agents name their session on every command** and close it by
  name, rather than `close --all`, which also closed other agents' sessions.

## 3.68.0

- **A project podman cannot relabel is explained, and a fix is offered.** Since 3.65.0 a
  Permissive host relabels the workspace (`:z`). Rootless podman then fails on the first
  entry owned outside your user namespace, often a root-owned leftover of a `sudo` run.
  It exited 126 with only `lsetxattr … operation not permitted`, so ccy could not start in
  that project. The launch now finds those entries first and names each with its owner.
  It prints the command that lists them and the `sudo chown` that fixes them, and asks
  (y/N) whether to run that fix now. See
  [SELinux-enforcing hosts](ccy.md#selinux-enforcing-hosts).

## 3.67.4

- **The refusal's remedy works in a bare repository, and when ccy starts inside `.git`.**
  With no work tree, git names the config relative to the git directory, so the command
  named a bare `config` and left the key in place.

## 3.67.3

- **The refusal's remedy works from a subdirectory, and for any path.** git names the
  repository's own config relative to its top level, so a project opened in a
  subdirectory was told to edit a file that does not exist. A path git would quote, such
  as one with an accent or an apostrophe, produced a command that would not run. The
  path is now read NUL-separated and printed shell-quoted, and the test runs each
  printed remedy to prove it removes the key.

## 3.67.2

- **Every launch names the signing key it staged** (`✓ Commit signing: …`). Which key
  a project gets follows its remotes, which the container can change, so the choice is
  shown rather than silent. [ccy.md](ccy.md) names the risk.
- **A refusal names the file that holds the untrusted `user.signingkey`.** For an
  `[include]` in the project's config, the old `--local --unset` remedy left the value in
  place.

## 3.67.1

- **The signing key is taken only from `~/.gitconfig`, what it includes, and the system
  config.** A `user.signingkey` in the project's own `.git/config`, which the container
  can write, named a file the launcher then copied in on the next launch: any file the
  user can read. That now refuses the launch, whether signing is on or off, and names
  the command that removes the setting.
- **A `~/.gitconfig` whose last line has no newline is no longer broken by the appended
  `[user]` section.** The section starts on a line of its own.

## 3.67.0

- **The container signs with the key git picks for the project** (Plan 00139).
  `play-github-cli-multi.yml` now gives each GitHub account a signing key of its own,
  which git uses in a repository whose remote is that account's `github.com-<alias>`
  host; other repositories keep the machine key. The launcher asks git on the host
  which key the project gets, stages that one, and appends a `[user]` section naming
  it to the gitconfig copy. The last value wins, so the copy's machine key and the
  account includes, whose host paths the container cannot read, are overridden.

## 3.66.0

- **Commits and tags made inside the container are signed** (Plan 00139).
  `play-git-configure-and-tools.yml` now signs every commit on the host with an SSH signing
  key. The launcher copies that key into the directory that carries the container's
  gitconfig, which is mounted read-only, and points the copy's `user.signingkey` at it. On
  the host the copy sits only in the session's private temporary directory, which is
  removed when the session ends. Inside the container it is readable by anything the
  session runs, `--no-ssh` included.
- **A launch with signing switched on and no usable key is refused.** That covers a missing
  key file, no `user.signingkey`, a format other than SSH, and a literal `key::` public key,
  which needs an agent. The message names the play to re-run. The alternative was a
  container in which every commit failed.

## 3.65.1

- **The SELinux launch message no longer says the mounts that are not relabelled are
  unreadable on every host.** Only an Enforcing host blocks extra project mounts and display
  sockets. A Permissive host lets them be read and logs each access.

## 3.65.0

- **A Permissive SELinux host relabels the workspace too.** It used to be treated like a
  Disabled one, so nothing was relabelled. Nothing is refused on a Permissive host, but every
  `container_t` read of a `user_home_t` file was logged as an AVC denial, and the running
  sessions produced most of the host's audit log. The verdict is now `permissive`, which
  relabels exactly as `enforcing` does: the workspace gets `:z`, the config import gets `Z`,
  and keys are staged into a private tmpfs. The launch prints `🔒 SELinux permissive`.
  `Disabled`, and an engine that does not label, still relabel nothing. (Plan 00134 T3.1,
  common 1.5.2.)

## 3.64.3

Fixes from the third review of `ccy --disconnect` (network-management 1.9.3), plus one older
restore bug.

- **A restore record keeps a trailing empty argument.** Forgetting a network collected the
  kept words through a command substitution, which drops trailing newlines. A record ending
  in `""` lost that argument while the output said only `--network NET` was removed. `--check`
  also listed such a record as naming the network. The words are now collected into an array.
- **A session that ends while its record is being edited is not brought back.** The record
  is checked again just before it is rewritten. A session that ends in the instant between
  that check and the move can still get its record back, and the next restore would start it.
- **A hand-edited Quick Launch line fails instead of reporting success.** A `LAST_NETWORK`
  line with a trailing space, a comment or a CR still reads as naming the network, but is not
  the exact line the rewrite replaces. The config is now read again after the rewrite. If it
  still names the network, the command fails and prints the line.
- **`--help`** names all three places `--disconnect` clears.
- **A restored ccy session no longer passes `--supervise` to claude.** A record with a `--`
  had `--supervise` appended after it, so claude received it as an unknown option. It now goes
  before the `--`, and a `--supervise` after it counts as claude's word, not ccy's.

## 3.64.2

`ccy --disconnect` forgets the network wherever a later launch would read it
(network-management 1.9.2).

- **Quick Launch no longer rejoins it.** A launch onto a network writes it into
  `.claude/ccy/.last-launch.conf` as `LAST_NETWORK`. The next plain `ccy` offers that
  config (default Yes) and a session restore takes it unasked, so 3.64.0 and 3.64.1 still
  rejoined the network after saying it was forgotten. `--disconnect` now blanks
  `LAST_NETWORK` when it names that network and keeps every other line.
- **A restore after a reboot no longer rejoins it.** A session started with
  `--network NET` keeps that in its restore record. `--disconnect NET` now takes the pair
  out of this project's records. Words after `--`, other networks, other projects' and
  `cc` records are left alone. An unreadable record fails the command, since it may still
  name the network.
- **The same rule for the last-network refusal.** The session keeps the network until it
  ends, but nothing saved names it any more, so starting it again with a plain `ccy`
  leaves it out. The refusal now says that after clearing, not before.
- **A named `--disconnect NET` with no container running** forgets NET wherever it is
  saved, not only when it is the saved default.
- **No terminal to ask on** now gives a clear message and names
  `ccy --disconnect <network>` instead of bash's redirection error.
- **`ccy --connect` stops when the engine cannot list its networks**, with that as the
  reason. It no longer reports "Network not found", "no longer exists" or "No
  user-defined networks found" for an engine failure.

## 3.64.1

Fixes to `ccy --disconnect` from its review (network-management 1.9.1).

- **An engine that cannot list its containers is now a failure.** 3.64.0 read it as "no
  containers running", so a bare `--disconnect` cleared the saved default and exited 0.
  Now `--connect` and `--disconnect` stop with the engine's error, and change nothing.
- **A container's last network is never detached.** A session launched onto one network
  is on it alone, and detaching it would cut the session off, the Claude API included.
  The detach is refused and no container changes, but a saved default naming that
  network is still cleared, so the next launch does not join it.
- **A bare `--disconnect` with no container running asks first.** It names the saved
  default and asks `[y/N]` on the terminal. Enter, a no, end of input, or no terminal
  keeps it.
- The network list is read with `container inspect`.
- The `--custom` help line is aligned again.

## 3.64.0

New `ccy --disconnect [NETWORK]`, the undo for a wrong `--connect` (network-management
1.9.0).

`--connect` saves the network as the project's default, and every later plain `ccy` in
the project reconnects to it. Nothing in ccy removed that default: `--no-network` skipped
it for one launch, and `--network` at launch never replaced it. So a mistaken
`--connect` stuck.

- `--disconnect NET` detaches `NET` from every running container of the project that is
  on it. The engine's error is shown if it refuses, and nothing more is changed.
- With no name, it offers the project networks the container(s) are on. The engine's
  default network is not offered. A typo re-prompts, up to three tries.
- The saved default is cleared when it names the network, and otherwise named and kept.
  With no container running, a saved default can still be cleared.
- `--connect` now says it saved a default, that later launches reconnect to it, and the
  `--disconnect` command that undoes it.
- A restored session never replays `--disconnect`.

## 3.63.0

Every line that names the token a launch will use now shows its expiry, coloured. That
covers the `--token NAME` confirmation, the interactive selection's confirmation, and the
Quick Launch summary. A saved token name with no matching file says so. The selection
menu, `--list-tokens` and the export menu already coloured it.

The colour bands change (token-management 1.14.0):

- red: the token cannot be used, because it has expired or it expires today, which
  `is_token_valid` already refuses;
- yellow: 14 days or fewer left;
- green: more than 14 days left.

Before, the bands were red at 5 days or fewer, orange at 30 or fewer, and green beyond.
This ports a change from May that was never merged (commit 304bd599). Its only
difference was that it showed a token expiring today in yellow.

## 3.62.0

`ccy-sessions reboot` now withdraws its warning whenever it stops short. A warning that
fails part-way, a refused reboot, or an interrupt in the countdown sends
`reboot-cancelled` to every project already warned, as `shutdown-with-update` does. A
TERM while the reboot itself runs is ignored, because it is the machine going down.
`shutdown-with-update` gained the same guard afterwards (it is not a launcher file, so
no version bump; commit 263367e8).

`ccy-sessions verify-restore` names a waiting session only by the prompts in
`ccy_known_prompts`. Two prompts a restored launch can reach were missing, so a session
waiting at either read as `OK` for `cc` or `STARTING` for `ccy`:

- "Stop compose services?", asked after claude exits in a project with compose services;
- the pause before the token setup container, which printed its text with `echo` above a
  bare `read -r` (token-management 1.13.0).

Both are now `CCY_PROMPT_*` constants. `scripts/test-ccy-session-registry.bash` derives every
`read -p` in the launcher and its libraries, and fails on one that is neither registered nor
listed with the reason a restore cannot reach it. It also fails on an interactive `read` with
no prompt at all.

The restore replay filter now reads its decisions from four named flag groups
(`ccy_registry_flag_class`). The same test derives the launcher's flags from its parser and
fails on any flag that is in no group, so a new one-shot flag cannot be replayed at every
boot unnoticed. Replay behaviour is unchanged for every existing flag.

A session registry path that exists but is not a readable directory now fails the restore.
Before, it globbed to nothing and reported "nothing to restore" on a boot that restored
nothing.

## 3.61.0

A session brought back by `ccy-sessions restore` could sit at a prompt after an unattended
reboot with nothing to say so. Restore now starts each pane as
`env CCY_SESSION_RESTORE=1 <launcher> …`. `ccy` reads that marker once and unsets it, then
answers the three prompts that have one answer which cannot lose work: it uses the saved
Quick Launch configuration, leaves pre-reboot containers running (a restore never stops a
container it cannot prove dead), and starts alongside sibling sessions in the same project.
Each is announced on stderr. `cc` drops the marker so `claude` never inherits it.

Every other prompt still waits in the pane. The prompt texts are now constants in
`common-pure.bash`, used both by the code that prints them and by the new
`ccy-sessions verify-restore [--wait SECONDS]`. That command reads the manifest restore
writes (`~/.local/state/ccy/last-restore`, stamped with the boot id) and prints `OK`,
`STARTING`, `WAITING-AT-PROMPT <prompt>` or `DEAD <reason>` per session. It exits non-zero
unless every session is `OK`.

## 3.60.3

`cc` failed to start after deploying only `play-claude-yolo.yml`
(`ccy_registry_wants_restore: command not found`). That play deployed the libraries and
`play-claude-code.yml` deployed `cc`, so the new `tmux-session.bash` ran under an older
`cc` that never sourced `session-registry.bash`. The two plays are now one:
`play-claude-yolo.yml` installs the host Claude Code CLI and `cc` as well as CCY, and
`play-claude-code.yml` is gone. The missing-curl usage note names the merged play.

## 3.60.2

Review nits to 3.60.1. `ccy-sessions reboot` arms its cancellation trap before the first
warning goes out, so an interrupt mid-loop still withdraws it, and a failed one-minute
warning withdraws the first one before giving up. The missing-tool message for
`systemd-run`/`systemd-escape` no longer points at the tmux play.

## 3.60.1

Review fixes to 3.60.0, before it reached a machine. `ccy-sessions reboot` refused to
proceed when tmux could not list sessions only on the restore path; now on the warning path
too, so a listing failure can no longer read as "no sessions" and reboot unwarned. Ctrl-C
during the countdown sends `reboot-cancelled` to every project that was warned. A `cc`
record drops a bare opening instruction on replay, as a `ccy` record already did. A start
that fails after its record was written removes the record. `ccy --help` lists
`--no-restore`.

## 3.60.0

**Sessions survive a reboot** ([issue #44](https://github.com/LongTermSupport/fedora-desktop/issues/44), Plan 00135). Every `ccy` and `cc` session now writes a record under
`~/.local/state/ccy/sessions/` while it runs; the record goes when the launcher returns and
stays when the session is killed, so what is still there at boot is what was running at
shutdown. Three things read it:

- **`ccy-sessions restore`** — starts each recorded session again, detached, in its
  directory, with its arguments minus the one-shot ones (`--rebuild`, `--prompt`, an opening
  instruction, `--prevent`, `--connect`, the token modes, `--ssh-agent`, …) plus `--continue`
  and, for `ccy`, `--supervise`. Shipped as `ccy-sessions-restore.service` in the user
  manager. **Opt-in and off by default**: `ccy_restore_sessions: true` in `host_vars`
  enables it; nothing changes on a machine that has not asked.
- **`ccy-sessions reboot --in N`** — warns every live session's project through its own
  hooks-daemon CLI (`signal reboot-warning`, daemon ≥ 3.65.0), again at one minute, then
  `systemctl reboot`. A project with no daemon CLI is a refusal: named, nothing signalled,
  nothing rebooted. `--dry-run` reboots nothing. `notify reboot-warning --minutes N` and
  `notify reboot-cancelled` are the halves on their own.
- **`ccy --no-restore`** — marks a one-off session as not to be brought back.

`ccy-sessions` no longer needs a terminal for these subcommands; the picker still does.
Ending a session from the picker (Ctrl-X) removes its record. New library
`lib/session-registry.bash`; `lib/tmux-session.bash` gains `ccy_tmux_start_detached`,
shared by the interactive start and the restore so both produce the same session.

## 3.59.0

**`ccy-sessions` says which network each session is on.** The picker had the session name,
its state and its directory; the one thing you could not see was the network its container
is connected to, which is the whole point of `ccy --network`. Rows now carry it as a fourth
column, between the state and the directory.

The value comes from the container engine, not from the launcher's saved config and not
from the `--network` flag on the launch command line. Both of those record what was asked
for; `ccy --connect <net>` attaches a network to a container that is already running, so
only the engine knows what a session is on now.

Four words, kept distinct because a reader cannot act on an ambiguity:

| Column         | Means                                                                    |
| -------------- | ------------------------------------------------------------------------ |
| `<name>`       | the network(s) the engine reports for that session's container           |
| `none`         | the container is on no named network — `--no-network`, or a bare default |
| `no container` | nothing to ask about: a `cc` session, or a container that has exited     |
| `unknown`      | a probe failed; the reason is printed above the list                     |

A session is matched to its container through the process tree — the engine client naming
the container is a descendant of the session's pane. Session numbering (`-2`) and container
numbering (`_1`) run independently, so the two cannot be paired by name.

Cost is flat in the number of sessions: one `tmux list-panes`, one process table, and one
`podman ps` — none at all when no session has a container.

Also fixed: `ccy-sessions --help` printed `t -euo pipefail` as its last line and would have
clipped the help text as the header grew. It now stops at the first non-comment line.

## 3.58.3

**Docs only: the window is read with `/autocompact`, not `/config`.** Both this changelog
and `docs/ccy.md` said the environment variable takes the window out of `/config`'s hands.
`/config` never had it — it carries the auto-compact on/off toggle and nothing else. The
resolved figure and where it came from are printed by `/autocompact` with no argument:

```
Auto-compact window: 600k tokens (from CLAUDE_CODE_AUTO_COMPACT_WINDOW)
```

**Note the `600k`.** The display formats with compact notation, so it reads the value back in
the one spelling you must not write. What you read is not a specification of what you may
set: `600k` on the way out means 600,000; `600k` on the way in means 600. This entry first
quoted the line as `600,000 tokens`, which was a guess at the formatter.

Found by an operator opening `/config` and seeing no such row. No behaviour changes.

## 3.58.2

**Docs only: the 3.58.1 note explained the bug wrongly.** It said `600k` had produced a
600-token window. It had not — the resolver floors the parsed value at 100,000, so the real
ceiling was 100,000 tokens. The launcher comment, `docs/ccy.md` and the 3.58.1 entry below
now state the mechanism as extracted from the shipped CLI, and the 3.58.0 entry is marked
superseded. No behaviour changes; the forwarded value is `600000` as it was in 3.58.1.

## 3.58.1

**Fix: the auto-compact window is written in full digits.** 3.58.0 passed
`CLAUDE_CODE_AUTO_COMPACT_WINDOW=600k`. The environment variable does not accept a `k`
suffix, so sessions ran with a **100,000-token** window instead of the intended 600,000 —
a six-fold tighter ceiling, and the reason sessions kept compacting far earlier than
expected.

Traced in the shipped CLI (2.1.274). The variable is parsed by a generic numeric helper
shared with `BASH_MAX_OUTPUT_LENGTH`, which accepts a plain integer, scientific notation or
group-separated digits and has no suffix handling: `600k` falls through to
`parseInt("600k")` = 600. The resolver then floors the result at 100,000, which is what
turned a nonsense figure into a plausible-looking session rather than an obvious failure.
The `auto`/`500k` grammar does exist — it belongs to the `/autocompact` command and the
`--autocompact` flag, not to the environment variable.

The value is now `600000`. The ceiling is unchanged in intent: still 600,000 tokens, still
a deliberate cost guard for the 1M-context models this workflow runs.

Only sessions started after this lands are affected — the variable is set at container
creation, so an already-running session keeps whatever it was launched with. Restart a
session to pick it up.

## 3.58.0

> **Superseded by 3.58.1 and 3.58.3.** Three things below are wrong, not one: the `600k`
> value never worked; the grammar stated is the `/autocompact` command's, not the
> environment variable's; and the window was never a `/config` setting, so the variable
> takes nothing out of `/config`'s hands. Copy nothing from here — see the 3.58.1 and
> 3.58.3 entries above.

**Sessions get an auto-compact ceiling.** Claude Code reads
`CLAUDE_CODE_AUTO_COMPACT_WINDOW` to decide how large a session may grow before
auto-compaction summarises it. Left unset it follows the model's own context window, so a
long session accumulates context — and cost — well past the point where compacting would
have been cheaper. CCY now sets it to `600k` tokens for every session it launches.

The value is in tokens; the accepted grammar is `auto`, or `100k`..`1M`. Upstream's
recommended value is `auto`, which defers to the model and therefore caps nothing, so this
default is a deliberate override rather than an oversight — `600k` is a guard for the
1M-context models this workflow runs. The effective threshold is `min(this value, the model's context window)`, and the environment variable beats the `autoCompactWindow`
setting, which means the window can no longer be changed from `/config`.

Both overrides still work, because the launcher uses the same `${VAR:-default}` idiom as its
sibling variables: a host `export` before launch wins, and so does an `export` line in a
project's tracked `.claude/ccy/ccy.env`, which the entrypoint sources after the launcher's
environment is in place and before it `exec`s `claude`. The example in
[ccy.md](ccy.md#overriding-the-auto-compact-window) uses `export` for that reason — a bare
assignment does not survive the `exec`.

## 3.57.0

**The container can tell which machine it is running on.** A container's `HOSTNAME` is the
short container id podman assigns it, so nothing inside a CCY session could distinguish one
host from another. `CCY_HOST_HOSTNAME` now carries the host's own name in.

There is no standard for this. The nearest convention is Kubernetes' `NODE_NAME`, injected
per-pod via the downward API — likewise a bespoke variable the platform chooses to provide.
CCY does the same under a name that cannot be confused with the container's own: `HOSTNAME`
is deliberately **not** shadowed, because a process that wants the container id must keep
being able to read it.

The value is `uname -n` reduced to its first label, so a host configured with a FQDN and one
configured with a short name report the same machine — the value tracks the machine, not the
host's DNS setup. It must be a valid RFC 1123 label: it becomes a `podman run -e` argument
and is then read by shells in the container, so the grammar is what stops anything else
travelling with it. An empty or malformed nodename **aborts the session** rather than
starting without the variable, because an absent `CCY_HOST_HOSTNAME` is indistinguishable
from "the launcher is too old to set it", and a consumer cannot tell those apart.

Derivation lives in `ccy_host_hostname` (`lib/common-pure.bash`) and is unit-tested
(`scripts/test-ccy-host-hostname.bash`): plain names, FQDNs, a trailing dot, and the
refusals — empty, whitespace, spaces, a shell metacharacter, a dollar sign, an embedded
newline, leading and trailing hyphens, and an underscore.

> **Note for this repository.** The pre-commit secret scanner builds its denylist from
> `environment/localhost/host_vars/localhost.yml`, where the hostname is **not** stored —
> `RUN_BASH_HOSTNAME` is applied via `hostnamectl` and never written back. So the scanner
> does not yet know the live hostname, and this variable makes it easier for that name to
> reach a file. Teaching the denylist to learn it is tracked separately, because a hostname
> that happens to be a common English word would otherwise block every commit containing
> that word until it was added to `.claude/public-token-allowlist.yml`.

## 3.56.0

**ccy starts on a host with no GPU.** `podman run` was handed `--device /dev/dri:/dev/dri`
unconditionally, and on a headless server or a serial-console VM, where no DRM driver is
loaded and `/dev/dri` does not exist, podman aborted the whole session before Claude started:
`Error: stat /dev/dri: no such file or directory`, exit 125. Every desktop has a GPU, so it
never showed there. The device flags are now produced by `gpu_device_flags` in
`lib/common-pure.bash`, a pure function of the path: present, the container gets the render
nodes exactly as before; absent, it gets none and a debug line says so. Hardware-accelerated
browser rendering was the only consumer, and a headless box has nothing to accelerate.
Unit-tested (`scripts/test-ccy-gpu-device.bash`) with a present directory, an absent path, a
plain file, and a check that the launcher consumes the array where the old line stood.

## 3.55.0

**A ccy container on an SELinux-enforcing host can now read its workspace.** Measured on a
headless box: `container_t` is denied `read` on `user_home_t` (the project) and `ssh_home_t` (a
key), so ccy started and then could not see the project. Desktops never showed it because they
are not enforcing. Now, when `getenforce` says `Enforcing` AND the engine reports labelling,
the workspace is mounted with the shared relabel (`:z`, so a second session on the same project
still reads it), the per-session config import with the private one, and key files are staged
into an owner-only tmpfs directory under `$XDG_RUNTIME_DIR` mounted `:Z,ro` — the person's own
key file is never relabelled. `unknown` (either answer unreadable) relabels too; a permissive
host's `podman run` line is unchanged. Extra project mounts and display sockets are not
relabelled and stay unreadable on such a host; the launch says so.
`scripts/test-ccy-selinux-verdict.bash` drives the decision.

## 3.54.1

**An alias key written as `IdentityFile ~/…` was reported missing.** `ssh -G` prints the
value as written, tilde and all; the first live run on a deploy-key box therefore failed the
existence test and stopped with "the key this box was given is missing". A leading `~/` is now
expanded against `$HOME` before the test.

## 3.54.0 — container 2.37

**A box with no GitHub account can run ccy with its deploy key, and a person logged in
over `ssh -A` can push through it.**

- **The project remote's alias is a key source.** When the remote is
  `git@<alias>:owner/repo.git`, ccy asks `ssh -G <alias>` what the alias means; if it is
  bound to `github.com` or `ssh.github.com`, the first existing `IdentityFile` is the
  project's own key (a per-repository deploy key on a headless box). It is offered in the
  key menu, and selected outright when there is no `github_` key and no agent. The
  container receives a `Host <alias>` stanza (`SSH_CONFIG_EXTRA_B64`) and pins the alias's
  endpoint in `known_hosts` (`SSH_KNOWN_HOSTS_PINS`), so the remote URL works inside
  unchanged. A deploy key authenticates as `owner/repo`; ccy reports it as a deploy key
  and never treats it as an account. An alias whose key file is missing is an error that
  names the alias and the path, not a fall-through to "no keys".
- **`--ssh-agent`.** Mounts `$SSH_AUTH_SOCK` into the container and points the
  container's `SSH_AUTH_SOCK` at it; the entrypoint then starts no agent of its own and
  wires mounted key files by `IdentityFile` instead of `ssh-add`, so nothing is ever added
  to the person's agent. The identity is probed through the agent like a key. The
  container runs with `--security-opt label=disable`, announced in a launch banner:
  measured on an Enforcing host, `container_t` may not connect to a socket served by an
  unconfined agent process, and relabelling the socket file does not change that. The
  menu offers the agent whenever `ssh-add -l` lists a key.
- **An exported `GH_TOKEN` is cross-checked.** When an account identity is known (agent
  or key) the token's owner must match it, the same check the `gh-token-<alias>` path
  makes; with no account identity it is used unverified as before. The "not
  authenticated" error now names `export GH_TOKEN=…` as the alternative to `gh auth login`.

`scripts/test-ccy-ssh-handling.bash` drives the alias resolution, URL parsing, stanza
rendering, agent checks and identity classification against a stub `ssh`.

## 3.53.3

**Every picker has an "Exit" row.** Leaving is a visible choice in the list, not only Esc
or `q`. The yes/no picker's rows are now "Yes, …" and "Exit", and it starts on Exit, so
Enter alone is the safe answer.

## 3.53.2

**`ccy-sessions` failed with "key names required".** The yes/no picker (end a session,
start ccy when nothing is running) passed an empty `--expect` to fzf, which refuses it.
The flag is now passed only when there are keys. Plan 00111's acceptance drives both the
yes/no picker and `ccy-sessions` itself, so an fzf usage error cannot ship again.

## 3.53.0

**`cc` survives the terminal too, and `ccy-sessions` is a real picker.**

- The host `cc` wrapper re-executes itself inside tmux before its token chooser, exactly
  as `ccy` does, on the same server. Its sessions are `cc-<project>`; `cc` in a project
  directory offers a detached one back; `ccy-sessions` lists both kinds. From the keyboard
  it feels the same as `ccy` — the only difference is that nothing is in a container.
- `ccy-sessions` uses fzf: arrow keys to choose, Enter attaches, Ctrl-X ends a session
  (after a [y/N]), Ctrl-N starts a new `ccy` in the current directory by running `ccy`
  itself — only from a git project folder — and Esc leaves. A session that is open in
  another terminal is labelled so and Enter on it is refused; it can still be ended. The
  numbered `k<number>` menu is gone. fzf is installed by `play-claude-yolo.yml`.
- `get_project_name` moved from `common.bash` to `common-pure.bash` so `cc`, which loads
  only the engine-free library, names its session the same way `ccy` names its container.
- The terminal's window title now reads `tmux: <session>  (F12 then Detach leaves it running)` inside any session, via the system-wide `tmux.conf` from `play-tmux-sessions.yml`.
  With the status bar off it is the one visible sign of being inside tmux.
- One picker for the whole human layer. The offer `ccy` and `cc` show for a detached session
  is the same bordered fzf list as `ccy-sessions` — name, state, directory — drawn by
  shared library functions, with room around it and a title on the frame. Every key acts on
  its own: Enter attaches, Ctrl-N is new, Esc or `q` leaves; no Enter after a letter.

## 3.52.1

**The tmux re-exec happens before the first prompt, and "inside tmux" is checked, not
assumed.** From the `qa-reviewer` pass on 3.52.0.

- 3.52.0 placed the re-exec after the Quick Launch and SSH key prompts, so every launch
  answered them, entered tmux, and answered them again. It now sits before anything
  prompts; `--create-token` / `--update-token` are excluded like `--headless`.
- Inside a tmux of your own, ccy reads that server's cgroup: a server started from a
  terminal tab (`*-spawn-*.scope`) dies with the tab, so ccy refuses and says to detach and
  run from the plain shell. A server outside any terminal's scope is left alone. Under
  `--debug` (stdout redirected) it says the session is not insulated instead of silently
  skipping.
- The offer matches sessions by the directory they were started from, not by name: two
  checkouts of one repo share a project name, and project `app` would have claimed
  `ccy-app-2`, which belongs to project `app-2`.
- A failed `tmux list-sessions` is an error, no longer read as "no sessions".
- `play-claude-yolo.yml` installs `tmux` itself and creates `~/.local/bin` before copying
  `ccy-sessions`, so a standalone run of that play on a fresh host works.
- Plan 00111's acceptance now runs the deployed launcher itself, not only the library.

## 3.52.0

**A session survives the death of its terminal.**

Every interactive `ccy` now re-executes itself inside a tmux session before the first
prompt. The tmux server owns the pty; the terminal emulator only holds a disposable tmux
client. When the emulator dies — a Wayland protocol error killed a single-process Ptyxis
and with it four running sessions at once, which is what prompted this — the session
detaches instead of ending, and `ccy` from the same project directory re-attaches it.

- Sessions live on CCY's own server, `tmux -L ccy`, never a server a user happened to start
  from a plain tab. The client that creates the server runs under
  `systemd-run --user --scope`, so the server's cgroup is a `ccy-tmux-*.scope` under
  `systemd --user`, not the terminal's scope. Both are checked by Plan 00111's acceptance.
- Names mirror containers: `ccy-<project>`, `ccy-<project>-2`, … A launch in a project
  that has a *detached* session (the one a dead terminal left) offers it: Enter attaches,
  `n` starts a new one, `q` leaves. Otherwise it starts the next free name.
- One terminal per session, enforced twice: a session open in another terminal is never
  offered, and a server-side `client-attached` hook detaches any second client at once, so
  even a race cannot mirror one `claude` into two terminals.
- New `ccy-sessions` command: the view across every project — a numbered list with state
  and directory, a number to attach a detached one, `k<number>` to end one. Deployed by the
  same play, sources the same library.
- No-op when already inside tmux, when there is no terminal, and in `--headless` mode. The
  modes that exit without a session (`--top`, `--help`, token management, …) are never
  wrapped, so their output does not vanish with a closing session.
- A launcher failure inside the session holds the window open until Enter, so the error is
  readable rather than lost with the session.
- New `lib/tmux-session.bash`; the launcher sources it and the play deploys it.
  `docs/ccy.md` has the user-facing detail; `docs/tmux-sessions.md` covers the shared tmux
  configuration this rides on.

## 3.51.0

**The token menu always terminates, and every refusal names its real cause.**

Follow-up to 3.50.0, from the `qa-reviewer` pass on that change.

3.50.0 made host mode able to return non-zero, so `cc` grew an `if ! select_token …` to
handle it. Bash suppresses `errexit` for the whole dynamic extent of a command in a
condition, which switched `set -e` off *inside* `select_token` — including its
`read -r -p` menu. On EOF (Ctrl-D, or a non-TTY) `read` failed, the empty-selection branch
looped straight back to it, and the menu spun at roughly 250k lines/second instead of
exiting. Measured: 13 lines and a clean exit before, 1.5 million lines and a timeout after.
`ccy` calls the same function through `||`, also a condition, so container mode had the
hole already — it is fixed for both at once, in `select_token` where it belongs.

- **EOF is "cancelled"**, with a message and a clean return, never a re-prompt
  (`CLAUDE/InteractiveScripts.md` rule 03).
- **Retries are bounded** at three invalid selections, then it gives up (rule 02). Two
  independent defences, because either alone leaves a way to spin.
- **Return codes are a documented contract**: `0` chose, `1` usage error, `2` cancelled,
  `3` no usable token. `cc` reports each distinctly — previously every non-zero was
  reported as "all your tokens are expired", which named a date that does not exist for an
  old-format token and blamed the pool for a cancelled prompt.
- **A stranded credential backup is surfaced.** With `CLAUDE_CONFIG_DIR` set, a backup
  parked under `$HOME/.claude` by an earlier run was invisible to every later run and
  silently unrecoverable. `cc` now refuses and spells out the recovery.

Container behaviour is otherwise unchanged. `scripts/test-ccy-token-mode.bash` covers the
menu paths under a hard timeout, so an unbounded loop fails the gate rather than hanging
CI; each case asserts the message that names which defence fired, because the exit status
alone cannot tell them apart.

---

## 3.50.0

**Host `cc` no longer switches Claude account without being asked.**

`select_token` answered "no valid token" in opposite ways per mode. Host mode printed a
banner, set an empty `SELECTED_TOKEN` and returned 0; `cc` read that as "Desktop" and
launched plain `claude` on the host OAuth account. Container mode returned 1 and `ccy`
hard-stopped. So `ccy` could never run without a named token, while `cc` silently ran as a
different account — no error, no non-zero exit, no prompt.

An empty pool falling through to Desktop is the designed behaviour. The bug was that the
branch could not tell an empty pool from "the pool has tokens, all past their expiry
stamp" — and that stamp is a flat `+90 days` **guess** made at creation (`claude setup-token` does not report real expiry), with `is_token_valid` counting "expires today"
as expired. A token that still authenticates perfectly dropped off the menu on day 90.

Host mode now short-circuits only when the pool holds no token files at all. With expired
tokens present it returns 1 like container mode, and `cc` reports it and stops rather than
picking an account for you. Container mode is untouched, so `ccy` behaviour is unchanged.

Three `cc` hardening fixes ship with it, all of the same silent-degradation shape:

- **`CLAUDE_CONFIG_DIR` is honoured** for the credential park. It relocates the whole
  config directory, credentials included on Linux, so hardcoding `$HOME/.claude` *would*
  park a file `claude` was not reading — the real credential shadowing the injected token
  while `/status` still reported the env token as active. Deduced from the documented
  scope, not observed: nothing in this repo sets the variable.
- **The park is asserted.** Belt-and-braces only: the `mv` sits in an `if` body under
  `set -e`, so a failing move already aborted. The assert covers the narrower case of a
  move that exits 0 and still leaves the source behind.
- **The backup is never clobbered.** With both a live and a parked credential present (a
  named-token session killed after `claude` wrote a fresh one), `mv -f` destroyed the
  parked Desktop credential, after which "Desktop" authenticated as the leftover. That
  state is now refused with the two recovery commands spelled out, because which file to
  keep is not something a script can decide.

Full trace and the dated fit to the report:
`CLAUDE/Plan/00048-cc-token-source-parity/JOURNAL/00048-Journal-26-09-12.md`.

---

## 3.49.2

**`CCY_HASH` derives the set it hashes, instead of naming it.**

3.41.0 widened the integrity hash from the launcher alone to "the launcher plus every
library it sources", and did it by reusing `CCY_LIBS` — the hand-written load-order list.
That list was already one file short of `lib/`: `common-pure.bash` had existed since
2026-06-10 and is sourced unconditionally by `common.bash`, so it was never hashed.
Measured: appending a line to it left `CCY_HASH` unchanged, and the "modified without
version bump" guard stayed silent.

The two halves of that fix also disagreed. `scripts/git-hooks/pre-commit` globs
`files/var/local/claude-yolo/lib/*.bash` and did require a bump for it; the runtime hash
did not. `CCY_LIBS` exists so those cannot disagree, and they did.

The hash now walks `lib/*.bash` itself, `LC_ALL=C`-sorted — the locale matters, because
bash's glob order puts `common-pure.bash` either side of `common.bash` depending on
collation, which would move the hash between machines. `CCY_LIBS` keeps its real job:
load order and the presence check. An eighth library is covered the day it lands.

## 3.49.1 — container 2.36

**`CCY_CHILD_CLAUDE_MAX_DEPTH` is validated at session start.**

`entrypoint.sh` already refused to start on a `CCY_CHILD_CLAUDE` that was not `1`, `0` or
unset, because a typo that silently disables a feature the project asked for is a bad
failure mode. Its companion variable got no such check: any string was exported, and the
start-up banner printed `max depth <that string>` as though the bound were configured.

`ccy-claude` does re-check it and refuses to run on a non-numeric value, so nothing unsafe
followed — but the operator was told at start that a bound was in force which would not
hold, and only found out at first use. Both variables now fail the same way, at the same
moment, naming the file to fix.

Image content changed, so this needs a one-time `ccy --rebuild`.

## 3.49.0

**Project mounts: a tracked `.claude/ccy/mounts` file declares extra host binds.**

A project that needs a host path in every session, such as a Drive folder served by an
rclone FUSE mount, could only get it through the per-launch `CCY_EXTRA_MOUNTS` export,
which had to be remembered each time. `ccy.env` could not carry it: that file is sourced
in-container after the mounts are fixed. The launcher now reads `.claude/ccy/mounts` on
the host, one `src:dst[:ro|rw]` per line, and appends the binds.

The file is tracked, so a clone declares binds of the cloner's host paths. Every line is
therefore validated by a pure, fixture-proven function before a container exists:
absolute paths only, no `..`, no credential or launcher-state directories, not the home
directory or the project or anything above it, no system directories on either side,
`ro`/`rw` only, no SELinux relabels, no duplicate targets, and the host path must exist.
Any problem lists every finding and refuses the launch. `CCY_NO_PROJECT_MOUNTS=1` skips
the file for one session. `mounts` joins the tracked-file whitelist, and the generated
`.claude/ccy/.gitignore` gains its exception on existing projects.

## 3.48.1

**Browser mode stub is a tracked file; caller flags verified** (container image 2.35).

The blocking stub moves out of an inline `printf` in the Dockerfile into
`files/var/local/claude-yolo/agent-browser-mode-required`, staged into the build context
by the playbook like `entrypoint.sh`, so it is shellchecked by `qa-all.bash`. It now also
tells the agent to substitute its chosen command for `agent-browser` in the upstream
reference's examples, and that re-adding the npm package is not the fix. Measured and
recorded: a caller-supplied `--headed` does not override the wrapper's flag.

**Action for any project that names `agent-browser` directly** in scripts, hooks or
`CLAUDE.md`: switch to one of the three mode-named commands. The bare name exits 2. Do
not re-add the `agent-browser` npm package in a project Dockerfile; that recreates the
bare symlink and removes the choice again.

## 3.48.0

**Browser mode is an explicit choice** (container image 2.34).

The image used to set `"headed": true` for every `agent-browser` call, so an agent doing
background research popped Chromium windows onto the desktop just as readily as one
running an acceptance test the user wanted to watch. The bare `agent-browser` name is
now blocked: it prints a decision matrix and exits 2. Three mode-named wrappers replace
it, each on its own daemon namespace so they never fight over one browser:

- `agent-browser-headed` — Chromium with a window on the desktop, for when the user
  asked to watch.
- `agent-browser-headless` — the same Chromium with no window, for screenshots, PDFs
  and geometry nobody is watching.
- `agent-browser-lite-headless` — Lightpanda, DOM and text only, for reading, scraping
  and research. This replaces `agent-browser-lite`, which is now blocked too, as is the
  impossible `agent-browser-lite-headed`.

The `browsing` skill, the in-container guide and the startup banner all carry the same
matrix, and tell the agent that when it is unsure whether the user wants to watch, the
answer is no.

## 3.47.0

**Base image is generic tools only** (container image 2.33).

Ansible (via pipx, with jmespath and passlib) and semgrep are removed from the base
image. Both were added in March for this repository's own playbook and QA work and
have been landing in every client project's container since. The base image now
carries only the general-purpose toolset the startup banner lists.

**Action for any project that used them:** add the tools to that project's
`.claude/ccy/Dockerfile`. `Dockerfile.example-ansible` is the template, and
fedora-desktop's own project Dockerfile is a worked example. The in-container startup
banner carries a "BASE IMAGE CHANGES" notice so a project agent sees this on its first
session in the rebuilt image, and `CLAUDE/ContainerRules.md` records the layering rule.

## 3.46.3

**Container drops numpy and pytest again** (container image 2.32).

3.46.2 put a single project's test dependency into the base image that every
project inherits. That was the wrong layer: a repo-specific tool belongs in that
repo's `.claude/ccy/Dockerfile`, which is where fedora-desktop now installs
`python3-pytest`, `python3-numpy` and `python3-pil` for its `tests/clip_scan/`
suite. The base image is back to its 2.30 package set.

## 3.46.2

**Container gains numpy and pytest** (container image 2.31).

`tests/clip_scan/` needs numpy and pytest, which the image never carried, so the
clip-scan suite could not run inside CCY and Plan 00040 could only cite a May result
from a throwaway venv. Both now come from apt. Superseded by 3.46.3.

## 3.46.1

**Comment-only: renumbered plan references** (container image 2.30).

A plan-tree housekeeping pass found eight plan numbers each claimed by two folders and
renumbered the newer folder of each pair (00094 to 00101). Comments in the launcher,
the Dockerfile, the entrypoint and `lib/token-management.bash` that cited the old
numbers now cite the new ones. No behaviour changes. The container version moves
because the Dockerfile and entrypoint hashes changed, which is what the rebuild check
keys on.

## 3.46.0

**Opt-in child-claude spawn mode** (container image 2.29).

Claude Code removes `CLAUDE_CODE_OAUTH_TOKEN` from the environment it hands to Bash
subprocesses, so a child `claude` launched from an agent's shell answers `Not logged in`.
Comparing PID 1's environment against the Bash-tool shell inside a container, exactly two
names are missing: that one, and `GH_TOKEN`, which the entrypoint unsets itself after
`gh auth login`. Everything else CCY passes survives.

A project now opts in with one line in its tracked `.claude/ccy/ccy.env`:

```bash
export CCY_CHILD_CLAUDE=1
```

The entrypoint then installs `ccy-claude` onto `PATH` and a `child-claude` skill into the
session, and **removes that skill again** when the flag is absent. The removal is not a
nicety: `/root/.claude` is a symlink to `/workspace/.claude/ccy`, so the skills directory
persists across containers, and without it the mode could be switched on but never off.
`CCY_CHILD_CLAUDE_MAX_DEPTH` (default 1) bounds how deep the spawn tree may go.

`ccy-claude` recovers the token from `/proc/1/environ` and passes arguments through
verbatim. It injects nothing — no model, no settings file, and deliberately no
`--dangerously-skip-permissions`.

This adds no security boundary and does not claim one. The reasoning, the designs that
were rejected and the executable gate are owned by the `CCY_CHILD_CLAUDE` section of
[ccy.md](ccy.md#per-project-configuration), which this entry deliberately does not repeat.
Plan 00092.

**Abandoned browser windows are reaped after five minutes** (same image, 2.29).

Agents were opening `agent-browser` sessions and leaving them: a headed session is a real
Chrome window on the user's desktop, and upstream's idle timeout defaults to an hour. The
image now sets `AGENT_BROWSER_IDLE_TIMEOUT_MS=300000`. A project that wants a longer
window overrides it in `ccy.env`, which is sourced after the image environment and wins.

The timeout is the safety net. The `browsing` skill now leads with the actual rule: the
same command chain that finishes the task ends with `close --all`, and `session list` must
be empty before the agent reports done.

## 3.45.1

**`.claude/ccy/CLAUDE.md` and `README.md` no longer trip the tracked-files security gate**
(common lib 1.5.1).

The launcher's pre-session check treats any tracked file in `.claude/ccy/` outside a small
whitelist as sensitive session data and blocks launch with a demand to purge it via
`git filter-repo` — a destructive history rewrite. The whitelist covered `.gitignore`,
`Dockerfile`, `allowed-hostnames`, `ccy.env` and `claude-supervise*`, but not project
documentation, so a legitimately committed `.claude/ccy/CLAUDE.md` made ccy refuse to start
and steered users toward rewriting their repository history over a harmless markdown file.
`CLAUDE.md` and `README.md` are now whitelisted; they hold no session or secret data.

## 3.45.0

**GitHub SSH probes no longer misdiagnose an idle passphrase prompt as "port 22 blocked"**
(ssh-handling lib 1.3.0).

ssh opens the TCP connection first and prompts for the key passphrase second, while the
connection sits open. GitHub's sshd enforces a ~2-minute `LoginGraceTime`, so a launch left
waiting at the passphrase prompt outlived the connection: the late-typed passphrase failed
instantly on the dead socket, a second prompt appeared (the 443 probe), and ccy offered
443 mode even though port 22 was fine — a prompt relaunch always worked.

Now every selected key is unlocked into a **private throwaway ssh-agent** before any
connection is opened. `ssh-add` talks to no server, so the prompt can wait indefinitely;
the probes then sign via the agent. One passphrase prompt per key for the whole
validation (the 22-then-443 path used to prompt twice), a mistyped passphrase re-offers
the prompt in a bounded loop, and the agent — which holds only ccy's selected keys, never
the user's `SSH_AUTH_SOCK` — is killed when validation returns. Headless launches skip
the agent (nothing can answer a prompt there) and behave exactly as before.

## 3.44.1

**Usage display: an over-limit reading is no longer a false SCALE MISMATCH**
(token-management lib 1.12.1).

The API reported a raw 5h-utilization of `1.01` — fraction scale, i.e. 1% *over* the
5-hour limit — and the display declared SCALE MISMATCH, because the conflict check
assumed no bucket can report above 100%. A bucket past its limit legitimately can. The
refutation thresholds now allow the over-limit band (fraction ≤ 2, percent ≤ 200); a
genuine percent-scale value like `34` still trips the mismatch instantly. The bar stays
clamped at 100% and the label shows the true figure (`101%`).

## 3.44.0

**Resync with `plan-00066-ccy-ci-runner` (Plan 00090) — lands the rootless-engine assertion
(Plan 00072), previously unmerged.**

That branch (internally Plan 00068) diverged from this line at 3.28.0 — this line then
independently reached its own, unrelated 3.28.0 (`CLAUDE_CODE_MAX_SUBAGENTS_PER_SESSION`,
below). The branch's real 3.28.0 work was never released here until now: `engine_assert_rootless()`
replaces the old check that only *looked* rootless-aware —

- a docker-only branch comparing the **context name** to the string `"rootless"`, which a
  context can be named regardless of what it actually points at, and which `DOCKER_HOST`
  overrides entirely;
- the comment *"Podman running as non-root is inherently rootless - no check needed"*, an
  inference standing in for a check.

`ccy` runs `claude --dangerously-skip-permissions` and bind-mounts the project at
`/workspace`; that is safe only while the engine is rootless, so container uid 0 maps to an
unprivileged host user via userns. The uid-0 guard earlier in this script constrains the
*client* and cannot say what the *engine* is — a non-root user can still drive a rootful
engine via `CONTAINER_HOST`/`DOCKER_HOST` pointing at a system socket, or a docker context.
`engine_assert_rootless()` (`lib/common.bash`) now asks the engine directly: podman
`{{.Host.Security.Rootless}}`, docker `{{.SecurityOptions}}`. The decision itself is the
pure `engine_rootless_verdict()` (`lib/common-pure.bash`), unit-tested with no engine
present (`scripts/test-ccy-rootless-guard.bash`, 15 cases) — **unknown is a refusal, not a
pass**: an unreadable engine is not an engine known to be safe.

Host-side launcher+lib change only — `REQUIRED_CONTAINER_VERSION` unchanged.

## 3.43.1

**A runner-supplied `GH_TOKEN` is now used directly when there is no SSH key — not a bug fix.**

`build_ssh_mounts_and_validate()` (`lib/ssh-handling.bash`) had one fallback branch for
"no SSH key selected / no GitHub username detected" that ran `GH_TOKEN="$(gh auth token 2>&1)"` unconditionally. The initial assumption was that this clobbered a `GH_TOKEN` the
caller (e.g. a CI runner launching with `--no-ssh` and a pre-set token) had already
exported. Measured before shipping: it did not — `gh` gives an exported `GH_TOKEN`
precedence over its own stored credentials, so `GH_TOKEN=x gh auth token` already echoes
back `x` (`rc=0`, no `gh auth login` required). The runner path worked before this change.

The fallback now checks for a caller-supplied `GH_TOKEN` first and uses it directly —
unverified, since there is no SSH identity to cross-check it against — only falling
through to `gh auth token` when the caller supplied nothing. `gh`'s GH_TOKEN precedence
is documented (`gh help environment`), not a hidden quirk — the value here is making it
explicit and self-documenting in our own code rather than relying on the reader knowing
gh's precedence rules, and dropping the `gh auth token` subprocess call (and the "gh must
already be logged in" requirement that comes with it) from this path entirely.
`entrypoint.sh` needed no change: it already skips the `GITHUB_USERNAME` cross-check when
that variable is empty, which it always is on this path. `gh` itself must still be
installed — an earlier, unconditional `command_exists gh` check in the same function
still gates this path.

---

## 3.43.0 (container 2.28)

**The supervisor is on by default when the project has one.**

3.42.0 removed the image-level ctrl+z patch and handed that job to the PTY supervisor —
and then left the supervisor opt-in, which meant every project without a `ccy.env` arming
it had *no* ctrl+z guard at all. A safety net that is only in place where someone
remembered to ask for it is not a safety net.

`entrypoint.sh` now enables the supervisor whenever the project ships one at
`/workspace/.claude/ccy/claude-supervise.py` (deployed by the hooks daemon under
`ccy.deploy_supervisor: true`). Precedence, highest first: a host `CCY_CLAUDE_WRAPPER`
export or `ccy --supervise` → the project's `ccy.env` → this default.

**Unarmed by default, and the split is deliberate.** The terminal-key guard is pure
protection and belongs in every session. Automatic compaction changes what a session
*does* — it injects a real `/compact` — so it stays an explicit opt-in via `--arm` in
`ccy.env` or the new meaning of `ccy --supervise`. Unarmed, the compaction trigger injects
one harmless visible marker per session instead.

**Neither failure mode is swallowed.** A supervisor that does not parse **fails the
launch** — checked with `ast.parse` before `exec`, so nothing is written to the project —
and the error names the file and the `--no-supervise` bypass. Running unwrapped instead
would silently downgrade the only ctrl+z guard, and since this is now the default path a
corrupt file would otherwise take every session in every project down with it. An
**absent** supervisor prints that ctrl+z is unguarded in this session; absence is normal,
but a silence there reads as "protected".

It is invoked as `python3 <path> --` rather than executed directly, so a missing exec bit
on the git-tracked file cannot break the launch — a state the daemon's own
`ccy_supervisor_integrity` handler exists to warn about, so it does happen.

Flags:

- `--supervise` — force it on and **armed**. Its old default was the bare command
  `claude-supervise`, which is not on `PATH` in the image and never was
  (fedora-desktop issue #31), so the flag could only ever fail at exec. It now names the
  real supervisor the daemon deploys.
- `--no-supervise` (or `CCY_NO_SUPERVISOR=1`) — run `claude` unwrapped. No
  auto-compaction **and no ctrl+z guard**. Passing both flags is an error.

---

## 3.42.0 (container 2.27)

**The ctrl+z patch is gone — the supervisor guards the key instead.**

Claude Code's terminal UI intercepts `Ctrl+Z` and sends itself `SIGSTOP`, which is
unrecoverable inside a container with no shell to run `fg` in. CCY dealt with that by
byte-patching the handler out of Claude Code at image build: first a platform boolean in
`cli.js`, later a same-length edit inside the native `bin/claude.exe` SEA blob.

That approach was structurally fragile and always would be. It had to locate an anchor
inside a **minified upstream artifact**, so the anchor churned release-to-release and the
patch soft-failed — the failure surfaced only as a sentinel file and a launch warning. It
also had to be re-applied after every daily in-place `npm i -g …@latest`, because a fresh
install ships an unpatched binary. A dedicated network-dependent QA gate existed purely to
re-prove the patch against each new Claude Code release.

None of that is needed now. The hooks-daemon PTY supervisor (`.claude/ccy/claude-supervise.py`,
hooks-daemon **Plan 00173**, daemon ≥ 3.44) guards the key from **outside** Claude Code:
`strip_suspend()` removes the `0x1a` SUSP byte from forwarded stdin so Ink's handler is
never reached, and `install_input_signal_guards()` swallows `SIGTSTP`/`SIGQUIT` as a second
layer. `Ctrl+C` still works, and a rate-limited `⛔ Ctrl+Z ignored — use /exit to quit`
notice renders on the status line so the keypress is visibly inert. Because it needs no
knowledge of Claude Code's internals, no upstream release can break it and an updated
binary is protected the moment it starts.

Removed: `ccy-ctrl-z-patch.js`, its Dockerfile `COPY`/`RUN` build step, the playbook task
that staged it into the build context (replaced by a `state: absent` cleanup for hosts
provisioned by an earlier run), `CCY_DISABLE_SUSPEND`, the `.ctrlz-patch-status` sentinel
warning in `entrypoint.sh`, the patch re-run inside `update_claude_inplace()`,
`scripts/qa-ctrl-z-patch.bash` and the `scripts/qa-ccy/` npm harness.

**Know the residual.** The supervisor is opt-in — `entrypoint.sh` wraps `claude` only when
`CCY_CLAUDE_WRAPPER` is set, from a project's tracked `.claude/ccy/ccy.env` or from
`ccy --supervise`. A session with no supervisor armed now has **no** in-container ctrl+z
guard and can still be frozen by the keypress. Arm the supervisor for the project rather
than reintroducing a patch.

---

## 3.41.0 (container 2.26)

**The integrity hash covered one file of seven.** `CCY_HASH` was `md5sum` of the launcher
alone. The launcher sources six libraries from `lib/`, and those six total more bytes than
the launcher does — so a behaviour change in `lib/token-management.bash` produced an
unchanged hash, and the "DEVELOPER ERROR: CCY script modified without version bump" guard
never fired. Measured over this repo's history: **71 commits touched `lib/`, and 22 of them
did not touch the launcher at all**, so no bump was ever required and none was made.

`CCY_HASH` now hashes the launcher plus every library it sources, in load order. The library
list is declared once (`CCY_LIBS`) and drives the presence check, the load order and the
hash, so those three cannot disagree about what "the CCY script" is. The matching
`pre-commit` gate was extended the same way: staging any `lib/*.bash` file now requires a
version bump, and — since `CCY_VERSION` lives in the launcher — requires staging the
launcher too.

> **Corrected in 3.49.2.** The paragraph above was true of the intent and not of the code.
> `CCY_LIBS` listed six libraries and `lib/` held seven — `common-pure.bash`, sourced by
> `common.bash`, was never hashed — so this release fixed one file of seven by covering
> six of eight, and the `pre-commit` half (a `*.bash` glob) covered a wider set than the
> hash did. The hash derives its own set now.

This bump also settles the accumulated drift. Every saved launch configuration reconfigures
once on the version change, which is the normal upgrade path; nothing else is needed.

Found by the Plan 00081 sweep for *a partial result read as a complete one* (F7).

---

## 3.40.1 (container 2.26)

**Comment-only correction; no code change.** The `CCY_VERSION` comment described two of the
five labels 3.40.0 shipped, omitting the identity trio that `podfreeze`'s `--github` /
`--token` / `--ssh-key` axes depend on. That line is the first thing a reader meets in the
script, so an incomplete summary there outlives the changelog entry that corrects it.

The version bump exists because the script's hash is validated against its declared version;
it is not a behaviour change, and nothing needs redeploying on its account alone.

---

## 3.40.0 (container 2.26)

**A session container is now labelled as one.** `podman run` gains
`--label ccy=true --label ccy-project=<project>`, set at run time on the container CCY
launches.

The image already carried a `claude-yolo-version` label, and tooling had been using it to
find CCY sessions. That label is **inherited by anything built FROM the CCY image**, so it
identifies a *lineage*, not a *session* — it is exactly as true of a throwaway
`podman run <ccy-image> sleep 60` as of a live Claude session. This was not a theoretical
concern: a container-control tool asking for "all CCY containers" was observed selecting a
CCY-derived throwaway that was no such thing.

A run-time label cannot be inherited, so `ccy=true` is a positive, exact signal that this
container is a live session, and `ccy-project` says which project it belongs to.

**Three identity labels** are set alongside them, so sessions can be selected by *who they
are running as* rather than only by project: `ccy-github=<username>`, `ccy-token=<token config name>`, and `ccy-ssh-keys=<space-separated key basenames>`. Each falls back to the
literal `none` when that identity is absent, so the label is always present and a filter
never silently matches nothing because a key was missing. This makes
"freeze every session running as account X" a single `--filter` away.

The values are whatever the launch resolved — they are **not** secrets (a username, a
config name, and key *filenames*; no key material, no token value), but they are
identifiers, so treat `podman ps` output the same way as any other host state before
pasting it somewhere public.

Nothing reads any of these labels inside the container and no behaviour changes; they exist
for host-side tooling to select on (`podman ps --filter label=ccy=true`).

Containers started by an earlier CCY carry none of them until they are restarted. **The
fallback for those is the session NAME pattern** `<project>_yolo[_N]` /
`<project>_browser[_N]`, which CCY constructs for every session and which therefore covers
them exactly. Do **not** fall back to the image's inherited `claude-yolo-version` label: it
is inherited by anything built FROM the CCY image, so it re-acquires the very false positive
these run-time labels exist to remove.

See `CLAUDE/Plan/00079-podman-container-control`.

---

## 3.39.0 (container 2.26)

**A fenced CI runner could not launch ccy at all.** The internet-reachability preflight
(`podman run --rm --network <net> alpine wget http://google.com`) runs on every launch with
a network attached, unconditionally, and needs both an unpinned `alpine` pull and plain-http
egress to `google.com` — two requirements a tightly egress-fenced host has no reason to grant
just to satisfy a generic liveness probe when it has already proven its own egress by other
means before ever invoking `ccy`.

`CCY_SKIP_NETWORK_PREFLIGHT=1` bypasses the check entirely, same idiom as the existing
`CCY_SKIP_TOKEN_OWNER_CHECK` (`lib/ssh-handling.bash`) — a named, explicit opt-out for one
specific preflight, not a general trust switch. Unset by default, so behaviour is unchanged
for every existing caller.

---

## Library 1.12.0 — token-management.bash

**The usage block now says which limit is actually binding.**

The response carries `anthropic-ratelimit-unified-representative-claim`, naming the
bucket the API itself considers representative (`five_hour`, `seven_day`,
`seven_day_opus`, …). It was recorded when the header set was first mapped and then
never captured, which left one question unanswerable from the display: the probe uses
Haiku because the weekly buckets are **per-model**, so "is this weekly figure the
allowance I actually care about?" could only be guessed at. A `seven_day_opus` claim
now states outright that it is not.

```
       5-hour limit   ███░░░░░░░░░░░░░░░░░   14%   resets in 4 hours
       weekly limit   ████████░░░░░░░░░░░░   41%   resets in 5 days
       binding limit: 5-hour limit
```

Unknown bucket names pass through verbatim rather than being dropped — a future
`seven_day_haiku` is far more useful visible than silently absent.

The cache record gains a **fifth** field, appended last, so a 4-field record written by
an older library still renders exactly as before.

## Library 1.11.0 — token-management.bash

**Every account displayed `<1%` usage, whatever it had actually used.**

The `anthropic-ratelimit-unified-*-utilization` headers express utilisation as a
fraction (`0`–`1`), and the API documents that nowhere. Plan 00101 shipped on the other
reading, so a real 41% arrived as `0.41`, rendered as 0.41%, and displayed as `<1%` —
the guard that exists to avoid claiming an account is untouched was doing all the work,
on every account, for a week.

Settled by measurement rather than by argument. The cache already holds the values
exactly as the API sent them — a decision made a day earlier so that flipping the scale
would not cost a refetch — so the plan's `triage.bash` read them straight off disk and
spent nothing: **eight samples across four accounts, every one between 0.04 and 0.41.**

`CCY_USAGE_SCALE` now defaults to `fraction`. Override with `CCY_USAGE_SCALE=percent`.

**The inference is now self-refuting**, which matters more than the flip. No sample
above `1` was ever seen, and one would have settled it outright — so this is strong
evidence, not proof. Previously a wrong scale was invisible by construction: the bar
clamps to 100%, so a value read 100× too large would draw a full green bar and look
correct. A raw value the assumed scale cannot produce — above `1` under `fraction`,
above `100` under `percent` — now prints `SCALE MISMATCH`, naming the value and the
override, instead of a bar. If the header ever changes to `0`–`100`, ccy says so on the
first fetch rather than reporting 100% forever.

Also: a bucket the API did not report says so on its own row instead of vanishing
(1.10.1). The renderer's own comment said a silently missing bucket *"reads as this
account has no weekly limit, which would be a lie"*, and the code three lines below it
did exactly that. Reachable whenever only one of the two buckets comes back.

## 3.38.0 (container 2.26)

**The daily update check could report "✓ Claude Code is up to date ()" on a machine
where nothing had been read at all.**

Both version probes ended `… | grep -oP … | head -1 || echo "unknown"`. This file sets
`set -e` but never `pipefail`, so a pipeline's status is the *last* command's — and
`head -1` succeeds on empty input. The `|| echo "unknown"` therefore **never fired**.
A container that would not start, or a registry that could not be reached, produced an
**empty** version string rather than `unknown`, which walked straight past the offline
guard immediately below it:

- both empty → the two compare equal → *"✓ Claude Code is up to date ()"*, and the
  daily stamp is refreshed, so the check does not run again that day;
- one empty → *"📦 Updating Claude Code: → 2.x.y"* and an in-place `npm install -g`
  driven by a comparison against a version nothing had measured.

Both probes now capture the command's own status first and require a non-empty result
before trusting it, so an unreachable container or registry reaches the offline guard
it was always meant to reach.

Five smaller instances of the same shape, all of which answered a question the code
had failed to ask:

| Where                    | Was                                                                                                  | Now                                                  |
| ------------------------ | ---------------------------------------------------------------------------------------------------- | ---------------------------------------------------- |
| `--networks` listing     | engine unreachable printed as "no networks found"                                                    | names what the engine said                           |
| `claude --help` in image | "help unavailable", reason discarded                                                                 | prints the engine's own message                      |
| network prune            | inspect failure read as "no containers attached", so nothing was stopped and the removal then failed | reports that containers were not stopped             |
| token discovery          | `ls` failure and "no tokens" were one empty string                                                   | a glob, whose no-match is a fact about the directory |
| update-check stamp       | unreadable stamp became mtime 0                                                                      | says so, then re-checks                              |

All of it found by Plan 00076, which made this file visible to the linters for the
first time — it is extensionless and was mode `0644`, so semgrep never read its
shebang and never assigned it a language.

---

## 3.37.2 (container 2.26)

**A Docker context that cannot be queried is no longer reported as a context that is
not rootless.**

The rootless-Docker check read `container_cmd context inspect` with its exit status
discarded. If the query failed — daemon down, socket unreachable, `docker` missing —
the result was an empty string, which compares unequal to `rootless`, so ccy printed
*"Claude Code YOLO mode requires rootless Docker / Current Docker context: default"*
and sent the user off to reconfigure a context that may have been perfectly correct.

This is the same shape as the GitHub-outage misreport fixed in 3.36.0: a failed query
laundered into a confident statement about configuration. The check now distinguishes
the two, naming what the engine actually said and pointing at the daemon.

Found by Plan 00076, in the pass that made this file visible to the linters for the
first time.

---

## 3.37.1 (container 2.26)

**Housekeeping, from the first time this file was ever linted.**

No behaviour change. The launcher had never been examined by any of the repo's bash
gates — it is extensionless and was committed mode `0644`, and every gate identifies
bash by filename extension or execute bit. `qa-bash.bash` looks for `*.sh`/`*.bash`
**or** an executable file with a shebang, so it matched neither branch; semgrep is
stricter still, refusing to read the shebang of a non-executable file at all
(`target_manager.py:1024`), so it never even classified the file as bash. See
Plan 00076.

What linting it found:

| Change                                                              | Why                                                                                                                                                                                            |
| ------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Removed `CONFIG_LOADED`                                             | Assigned in three places, read in none. Quick-launch takes effect by populating `SPECIFIED_TOKEN`/`SSH_KEYS`/`SPECIFIED_NETWORK`; the flag tracked that a second time and nothing consulted it |
| Removed `HOST_GID`                                                  | Captured under a comment about "proper file ownership" and never used. `HOST_UID` is still read, for the never-run-as-root check                                                               |
| Removed `PODMAN_DEFAULT_DETECTED`                                   | Assigned twice, read never — the inner `if` in the network scan existed only to set it                                                                                                         |
| Library loading unrolled from a `for` loop into five `source` lines | With a computed `$lib.bash` filename shellcheck can resolve none of them. Each line now carries a `# shellcheck source=` directive, so the five libraries are actually analysed                |

Load order is unchanged, and a missing library still fails naming the file — now
*before* anything is sourced rather than part-way through, so a partial load is no
longer possible. Verified both paths against a stub library tree.

---

## 3.37.0 (container 2.26)

**`ccy --top` no longer dies mid-table when a container exits while it is being listed.**

Four captures in the container libraries read a command's output while discarding its
exit status. Under the launcher's `set -e`, a bare `var=$(cmd)` does not leave an empty
string when `cmd` fails — it **aborts the enclosing function**. Every one of these had a
comment claiming the empty-string behaviour it did not have:

| Site                              | What actually happened                                                                        |
| --------------------------------- | --------------------------------------------------------------------------------------------- |
| `docker-health.bash` status table | a container exiting between the listing and the `inspect` killed the whole `ccy --top` render |
| `docker-health.bash` zombie scan  | the same race silently **truncated** the zombie list — every container after it was lost      |
| `docker-health.bash` engine query | an engine that could not be asked aborted the scan rather than reporting nothing found        |
| `network-management.bash`         | the `--connect` failure diagnostic vanished exactly when the container had gone away          |

All four now carry an explicit `|| var=""` fallback, so the documented behaviour and the
real behaviour agree. The last one matters most: it is the error-reporting path, so the
failure suppressed the report of the failure.

Found by the review pass for Plan 00075, which exists for this defect class — a command's
failure silently becoming data, or in this case silently becoming a dead function.

---

## 3.36.0 (container 2.26)

**A GitHub outage no longer blocks launch with a bogus configuration error.**

After picking an SSH key, CCY cross-checks that the `gh-token-<alias>` token belongs to
the same account the key authenticates as — a mismatch means the `github_accounts` mapping
disagrees with the key registrations. The check ran:

```bash
token_user=$(GH_TOKEN="$GH_TOKEN" gh api user --jq .login 2>/dev/null)
```

and compared whatever came back, **discarding the exit status**. When GitHub answers 502,
it returns a JSON error body, `gh` writes that body to stdout, and the whole blob was
treated as an account name. The result was a mangled report — with the error JSON spliced
into the middle of the sentence — telling the user their `github_accounts` mapping was
wrong and to go and edit `localhost.yml`. The mapping was fine. GitHub was down. A check
that misdiagnoses an outage as a config error is worse than no check.

The lookup is now retried (3 attempts, backing off) and its answer **validated as a GitHub
login** before any comparison. That validation is what catches the genuinely nasty variant:
an error body returned with a *zero* exit status, which checking the status alone would
still let through.

When the API cannot be reached, CCY now says so, quotes what GitHub actually replied,
points at githubstatus.com, and offers an explicit override:

```bash
CCY_SKIP_TOKEN_OWNER_CHECK=1 ccy
```

The override is deliberately explicit rather than a silent fallback: it skips a real safety
check, so it should be a decision, not a default.

## 3.35.0 (container 2.26)

**The usage display is now bars, and says what it means.** 3.34.0 rendered a compact line
per account — `5h <1% r4h · wk <1% r6d`. It was unreadable: `r4h` means nothing unless you
already know, and the compression bought columns nobody needed. Replaced with a bar per
limit, coloured green/orange/red by how much is used against a dim track, aligned across
accounts, and the reset time written out — "resets in 4 hours", "resets in 20 minutes".

```
  1) work       expires 2026-11-02
       5-hour limit   ██████████████████░░   91%   resets in 2 hours
       weekly limit   █████████████░░░░░░░   63%   resets in 3 days
```

**Two new switches for the undocumented utilisation scale.** The API sends a float and
does not say whether it is a percentage (`0`–`100`) or a fraction (`0`–`1`) — a 100×
difference. `CCY_USAGE_DEBUG=1` shows the raw value the API sent next to each bar, using
the figures already fetched rather than spending another request; `CCY_USAGE_SCALE=fraction`
switches the interpretation. The scale is read in exactly one function, so this stays a
switch rather than an assumption spread through the renderer.

The cache now holds the values rather than a pre-rendered line, since the bars need the
numbers. Cache format changed, so the deploy discards any existing cache.

## 3.34.0 (container 2.26)

**Usage limits in the token menu, on request.** Press `u` at token selection and each
account's 5-hour and weekly utilisation appears next to it, with reset countdowns and
green/orange/red colouring. See
[Seeing usage limits before you pick](ccy.md#seeing-usage-limits-before-you-pick).

**Why it is a keypress and not automatic.** The figures are only available as
`anthropic-ratelimit-unified-*` headers on a real API response, so reading them costs a
genuine billed request per account — one that consumes a sliver of the allowance it
reports. Fetching at launch would spend quota nobody asked to spend. The probe uses Haiku
with a one-character prompt and `max_tokens: 1`; the weekly buckets are per-model, so the
Opus and Sonnet allowances are untouched. Results cache for 15 minutes, so a second press
in the same sitting is free. `CCY_TOKEN_USAGE=0` removes the option.

An account that cannot be read degrades to a dim note and the other rows still render —
the fetch runs in workers that record their outcome rather than raising, so a dead network
can never take the menu (and the launch) down with it.

Utilisation arrives as a float whose scale is undocumented. A non-zero value that rounds
to zero renders `<1%` rather than `0%`, so the display never claims an account is
untouched when it is not.

## 3.33.0 (container 2.26)

**Reverts 3.32.0.** Superseded within the day by 3.34.0 above; neither 3.32.0 nor this
release was ever deployed.

The 3.32.0 feature read usage from `GET /api/oauth/usage`, which is free to call. It does
not work with the credential CCY stores: every `sk-ant-oat01` setup-token gets
`403 — "OAuth token does not meet scope requirement user:profile"`, from that route and
from `/api/oauth/profile` alike. The scope is fixed when `claude setup-token` mints the
token, so no client-side change can obtain it. Do not re-add a call to those routes with a
setup-token.

## 3.32.0 (container 2.26)

**Per-token usage limits in `--list-tokens`, fetched automatically at launch.** Removed in
3.33.0 — see above.

## 3.31.1 (container 2.26)

Scope fix on the state repair introduced in 3.31.0, found by the new `qa-reviewer` agent.

**There is a third transcript store, and it is world-writable.** The hooks daemon's
`pre_compact` transcript archiver writes verbatim conversation archives to
`.claude/hooks-daemon/untracked/transcripts/` — 8.3 MB of them in the repo this was found
in, at mode `0666` inside a `0777` directory. The daemon calls `os.umask(0)` when it
daemonizes, so **no umask in `entrypoint.sh` can ever reach it**: it does not fail to
inherit the launcher's umask, it deliberately overwrites its own.

The 3.31.0 preflight covered only `$PWD/.claude/ccy`, so the repair reported success while
that material stayed open one directory away. The preflight now covers the whole
`$PWD/.claude` tree. This is safe for git, which records only the execute bit — clearing
group/other read bits produces no diff on tracked files.

**The repair is permanent, not a migration.** Because the daemon re-creates world-writable
files continuously (observed reappearing within the same minute as a repair), the
launch-time pass must keep running even after the umask ships. Do not remove it.

## 3.31.0 (container 2.26)

Claude Code's session state is plaintext, and Anthropic documents that OS file permissions
are its only protection ([Plaintext storage](https://code.claude.com/docs/en/claude-directory)).
Neither launcher set a umask, so the default `022` left all of it group/other-readable —
887 of 990 files and 331 of 348 directories in the store this was measured in, including
verbatim pre-edit file bodies under `file-history/`. Note that `projects/`, the directory
holding the transcripts, was already `700`: the exposure was everywhere *except* the
obvious place.

Two halves, both required:

- **`umask 077`** in `entrypoint.sh` (container) and `/var/local/claude-code/cc` (desktop),
  so new state is owner-only by construction. The desktop store matters most — it has no
  container boundary at all.
- **A launch-time repair pass**, because the umask does nothing for state already on disk.
  It clears group/other bits while leaving owner bits untouched, so execute permissions
  survive; a blanket `600` would have broken 129 plugin and skill scripts. Symlinks are
  excluded, since `chmod` through one applies to its target. It is advisory: it reports and
  repairs but never blocks a launch.

The desktop store's equivalent repair lives in `play-claude-code.yml`, which already
deploys the `cc` wrapper that creates it.

Container 2.26 is required because `entrypoint.sh` is image content — until the image is
rebuilt, the umask is not in effect and the repair decays between launches.

## 3.30.2 (container 2.25)

Two defects found by the new acceptance gate
(`CLAUDE/Plan/Completed/00097-lightweight-agent-browser-engine/acceptance.bash`), which
asserts what a live container *delivers* rather than what the repo *contains*. Both were
invisible to every earlier check because both fail silently.

**The browsing skill never reached the agent.** The Dockerfile baked it into
`/root/.claude/skills/browsing/`, and `entrypoint.sh` then `rm -rf`s `/root/.claude` and
replaces it with a symlink to `/workspace/.claude/ccy` so sessions persist per project.
The skill was therefore deleted on every single container start — it shipped in the image
and no agent could ever load it. This predates the second engine, but it made Plan
00070's central deliverable (the rule telling the agent which engine to pick) inert.
Skills are now staged at `/opt/claude-yolo/skills/` and installed by the entrypoint
*after* the symlink exists, the same way the PHPantom plugin already worked. The copy is
unconditional, so a rebuilt image always delivers current guidance.

**The two engines fought over one daemon.** `agent-browser` keeps a per-namespace daemon
that is bound to the engine it started with, and both engines were using the default
namespace. Reading a page with `agent-browser-lite` and then reaching for Chromium failed
with `Custom Chrome arguments (--args) are not supported with Lightpanda` — reproduced
3/3 — and `close --all` did not cure it, because the close returns before the daemon has
gone. That directly contradicted the skill's "fall back freely, the syntax is identical".
`agent-browser-lite` now passes `--namespace lightpanda`, giving each engine its own
daemon socket; the two interleave in any order with no teardown at all (verified 6/6
alternating calls). The engines keep separate sessions as a result, so re-`open` the URL
after switching — the skill says so.

## 3.30.1 (container 2.24)

Reworked the browsing skill's engine-choice rule around **whether the user needs to see
what is happening**.

3.30.0 framed the choice as content vs pixels, which quietly treated headed Chromium as a
cost to be avoided. That is backwards. The Chromium window appears on the user's desktop
through Wayland forwarding, and when someone is sitting there working on a web page, being
able to watch is often the most valuable thing the browser does — they catch the wrong
page, the missed cookie banner or the broken layout before the agent does.

The rule is now two questions in order:

1. **Does the user want or need to see this?** If they are present and the work is about
   the page itself (design, UI testing, debugging a layout) → `agent-browser`, headed,
   and do not pass `--headed false`.
2. **Otherwise, does it need pixels or geometry at all?** No → `agent-browser-lite`.
   Yes but unattended (batch runs, nobody watching) → `agent-browser --headed false`.

Since both engines run JavaScript with equal fidelity, the choice is only ever about
visibility and pixels — never about whether the page will actually work. The skill also
now tells the agent to state which engine it picked and why when the answer is unclear, so
the user can redirect it before the work is done rather than after.

Skill and guide text are baked into the image, so this ships as container 2.24.

## 3.30.0 (container 2.23)

Added a **second browser engine**: Lightpanda 0.3.6, reachable as `agent-browser-lite`.

`agent-browser` already had a native `--engine lightpanda` flag — only the binary was
missing from the image, so this is a pinned download plus a config file, not a parallel
browser stack. Measured in a CCY container on the same page through the same CLI:

| Engine     | Wall time | Processes | Peak RSS |
| ---------- | --------- | --------- | -------- |
| Chromium   | 1177 ms   | 15        | ~1345 MB |
| Lightpanda | 379 ms    | 1         | ~25 MB   |

JavaScript fidelity is equal, not reduced: Lightpanda matched Chromium on all eight
capability fixtures tested — `fetch()`, ES modules with private fields, custom elements
with shadow DOM, and a React 18 client-side render — and returned equal or more text on
real pages.

**Chromium remains the default and is unchanged.** Lightpanda has no layout or paint
pipeline and, crucially, fails *silently* outside its scope: `screenshot` exits 0 while
writing a placeholder image, and `get box` exits 0 while returning fabricated geometry
(`height: 100000000`). Because an agent checking the exit code would be misled, the cheap
engine is opt-in per invocation rather than a default, and the browsing skill teaches the
boundary: content → `agent-browser-lite`, pixels or geometry → `agent-browser`.

Also replaced the `browsing` skill's command reference. Its 730 lines of
`COMMANDLINE-USAGE.md` / `EXAMPLES.md` documented an `agent-browser run "navigate …"`
syntax that the CLI no longer has — all 97 examples would have failed with
`Unknown command: run`. agent-browser now ships its own version-matched skills, so the
skill points at `agent-browser skills get core --full` instead of keeping a copy that
drifts. The play removes the two obsolete files from the build context, since the copy
task only ever added files and the Dockerfile copies the whole directory.

## 3.29.0

Dropped the `CLAUDE_CODE_MAX_SUBAGENTS_PER_SESSION` forwarding added in 3.28.0 — it was dead
config, and picking a bigger number was never the fix.

Upstream removed the cumulative session-lifetime sub-agent cap outright in Claude Code
**2.1.224**: *"Removed the 200-subagent-per-session spawn cap; long-running sessions no
longer refuse new agents (concurrency and depth limits still apply)."* The environment
variable is now a documented no-op, and CCY tracks `@latest` (2.1.228 at the time of this
release), so every CCY session is already past the removal.

CCY now sets **no** sub-agent fan-out limits. The two dials that remain are the right kind of
guard and keep their upstream defaults — `CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS` (20, bounds
instantaneous CPU/memory/rate-limit load) and `CLAUDE_CODE_MAX_SUBAGENT_SPAWN_DEPTH` (3,
bounds recursive fan-out). Neither penalises a session for living a long time; both are
tunable per project via `.claude/ccy/ccy.env`.

Host-side launcher change only — no image content change.

## 3.28.0

*Superseded by 3.29.0. Unrelated to the `plan-00066-ccy-ci-runner` branch's own, different
3.28.0 (the rootless-engine assertion) — the two lines bumped to the same number
independently after diverging; that work is absorbed above at 3.44.0, not here.*

Forwarded `CLAUDE_CODE_MAX_SUBAGENTS_PER_SESSION` into the container with a CCY default of
10000, to lift Claude Code's then-current cumulative cap of 200 for long unattended sessions.

Host-side launcher change only — no image content change.

## 3.27.1

3.27.0 was assigned to two different script contents during dogfooding (the
`DISABLE_MOUSE`-only interim on container 2.21, then the both-vars-removed final on 2.22), so
CCY's runtime self-hash guard correctly flagged a version-unchanged content change on the
second deploy. This bump re-keys the hash; no behaviour change versus the intended 3.27.0
final.

## 3.27.0

CCY stops hardcoding both fullscreen/mouse environment variables in `entrypoint.sh` so Claude
Code's own defaults apply — the classic renderer by default, with `/tui fullscreen` opting in
per repo via the symlinked `.claude/ccy/settings.json`, or `CLAUDE_CODE_NO_FLICKER=1` in
`.claude/ccy/ccy.env`.

1. **Dropped `CLAUDE_CODE_DISABLE_MOUSE=1`.** With mouse capture off, fullscreen sessions on
   Wayland terminals (GNOME-Terminal/VTE, even kitty) fall back to DECSET-1007 alternate
   scroll, and the wheel emits arrow keys that clobber the prompt. Letting Claude Code capture
   the mouse makes it handle the wheel natively inside the alt-screen (verified on
   GNOME-Terminal).
2. **Dropped `CLAUDE_CODE_DISABLE_ALTERNATE_SCREEN=1`.** That kill switch (Plan 00047, Path D)
   only existed because fullscreen scroll was broken while mouse tracking stayed off, so
   fixing (1) removes the reason to force the classic renderer — fullscreen is a normal opt-in
   again.

Resolves Plan 00047 via a simpler path than the abandoned Path C+ (per-emulator wheel remap)
and Path D (drop fullscreen). `REQUIRED_CONTAINER_VERSION` 2.20 → 2.22 forces a one-time
rebuild so the new entrypoint takes effect. Ref: `LongTermSupport/fedora-desktop#31`.

## 3.26.2

Whitelisted `.claude/ccy/claude-supervise*` in the tracked-file safety net
(`lib/common.bash`) — the same fix 3.26.1 made for `ccy.env`. The vendored PTY supervisor
that `CCY_CLAUDE_WRAPPER` points at is legitimately git-tracked, but
`check_ccy_gitignore_safety()` flagged it as a false "SENSITIVE FILES TRACKED IN GIT" alert.
Uses a `claude-supervise*` glob (any extension or none) so it is not locked to a Python
implementation.

Host-side launcher change only. Ref: `LongTermSupport/fedora-desktop#31`.

## 3.26.1

Whitelisted `.claude/ccy/ccy.env` in the tracked-file safety net. The per-project config file
added in 3.26.0 was correctly tracked in git, but `check_ccy_gitignore_safety()` only allowed
`.gitignore`/`Dockerfile`/`allowed-hostnames`, so it raised a false "SENSITIVE FILES TRACKED
IN GIT" alert.

Host-side launcher change only. Ref: `LongTermSupport/fedora-desktop#31`.

## 3.26.0

Per-project CCY config: `entrypoint.sh` now sources `/workspace/.claude/ccy/ccy.env` (if
present) inside the container, immediately before the `claude` exec, so a project can declare
`CCY_CLAUDE_WRAPPER` and friends in a tracked file instead of ad-hoc host exports.

Sourced **in-container only**, never on the host, so a project cannot run host code via it. A
host-set or `--supervise` value (non-empty, forwarded) still wins over a project default that
uses the `${CCY_CLAUDE_WRAPPER:-<default>}` idiom. Complements the 3.25.0 supervisor seam.

`REQUIRED_CONTAINER_VERSION` 2.19 → 2.20 forces a rebuild. Ref:
`LongTermSupport/fedora-desktop#31`.

## 3.25.0

Optional, default-off supervisor-wrap seam: the new `--supervise` flag sets a default
`CCY_CLAUDE_WRAPPER` (`claude-supervise --`, operator-overridable) and forwards it into the
container, where `entrypoint.sh` prepends it to the `claude` invocation. Unset means
byte-for-byte unchanged behaviour. The supervisor binary is provided separately, so there is
no image-content change. Ref: `LongTermSupport/fedora-desktop#31`.

## 3.24.0

Container base bumped to `node:lts-slim` (was `node:20-slim`) so the bundled Claude Code
satisfies its rising Node engine floor (2.1.x needs >= 22); the floating LTS tag auto-tracks
future majors at build time.

Also fixed the long-soft-failing ctrl+z patch: Claude Code 2.1.198 removed the
platform-boolean guard and now gates suspend on a shared `ano()` call, so
`ccy-ctrl-z-patch.js` no-ops the single-purpose `handleSuspend()` method itself
(guard-refactor-proof) instead of chasing the condition.

**Critical:** `update_claude_inplace()` now re-applies the patch after the daily in-place npm
update. The fresh install ships an *unpatched* binary, which previously re-enabled the ctrl+z
freeze until the next full rebuild; the Dockerfile keeps the patch script at
`/opt/claude-yolo/` so it is available for that.

`REQUIRED_CONTAINER_VERSION` 2.18 → 2.19 forces a one-time rebuild.

## 3.23.0

Daily per-image Claude Code auto-update: on launch, once per 24h per image, compare the
running image's bundled Claude Code against npm latest and run the fast in-place npm update
when behind — a no-op when current.

Gates on the final resolved `IMAGE_NAME` (the project image when a custom Dockerfile exists,
else `claude-yolo:latest`), so old project images self-update on their next session; a second
session the same day is zero-impact. Soft-fails offline; `CCY_AUTO_UPDATE=0` falls back to
notify-only. Cache moved to the per-image directory `~/.cache/claude-yolo-update-checks`.

## Earlier

- **3.22.0** — GitHub SSH-over-443 launch banner
- **3.21.0** — inherited `GITHUB_SSH_443`
- **3.20.0** — SSH-over-443 auto-fallback
- **3.19.0** — `--github-443`

Full detail for these and everything before them is in git history:

```bash
git log --follow -p -- files/var/local/claude-yolo/claude-yolo
```
