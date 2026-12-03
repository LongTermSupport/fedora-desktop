# Plan 00266 Phase A: what each task built

The detail behind the ticked Phase A tasks in [PLAN.md](PLAN.md). The rules themselves are in
[DESIGN.md](DESIGN.md).

## Task A.1: the class and its detectors

The semgrep rule `ccy-host-applies-checkout-config` (`.semgrep/bash-conventions.yml`, blocking in
`qa-patterns`) was red on exactly `lib/common.bash:425` and `lib/network-management.bash:941`;
the Go rule `project_checkout_config_pin` was red on `internal/sessions/restore.go:220` only.

The sweep found three more instances, put to the coordinator:

- `.claude/ccy/.last-launch.conf` applied by a headless launch (its SSH key and network). Fixed
  (ccy 3.124.107): the rules hold `.last-launch.conf` (semgrep red on
  `claude-yolo:542,3370,3386` and `lib/network-management.bash:124`; the Go rule's fixture red on
  both new names), the claude-yolo front alone reads and writes the file through `checkoutpin`
  (K5), a launch nobody attends takes only content ccy wrote or a person approved
  (`ccy-teams approve last-launch`), and an attended one shows a changed file with a warning.
- Host git in a mounted checkout (`.git/config`): Task A.6 below.
- A host `cc` in a checkout a container also mounts (`.claude/settings.json` hooks): the owner's
  decision, #445.

## Task A.2: `.claude/ccy/mounts` as an allowlist

`src-go/internal/checkoutpin` (K1-K4, V1-V3): `ccy-teams internal project-mounts` replaces the
bash reader and validator; only the approved content applies; `ccy-teams approve mounts <checkout>` (a terminal and a yes) records its SHA-256 under `~/.local/state/ccy/approved/`. The
deny list now covers what the host runs as the user, every directory above a denied path, and
the path a link resolves to.

## Task A.3: the compose start under restore

`ccy_compose_up` asks `ccy-teams internal checkout-pin compose <unattended>` first; the digest
covers the compose files, overrides, `.env` and every file they include or extend.

## Task A.4: the record's launcher from a fixed table

Class "host executes a session record's launcher path". The Go rule
`project_record_launcher_exec` was red on exactly `sessions/restore.go:565` and
`teams/restart/jobs.go:302` (a team restart's start, found by the sweep). `registry.Launcher` is
the table (`ccy` → `/var/local/claude-yolo/claude-yolo`, `cc` → `/var/local/claude-code/cc`);
`planRestore` refuses any other prefix as `launcher-unknown`, so `restore --check` agrees. The
suites reach their fakes through `CCY_SESSIONS_LAUNCHER_DIR`, host-only environment that no
container can set (the same trust as `CCY_LIB`, which names the code the launcher sources).

## Task A.5: the replay allowlist

`registry.ReplayRefusal`, enforced inside `startArgs` (the only builder of replayed arguments)
and asked first by `planRestore` and the team restart, so a refused record is
`arguments-refused`, naming the word and the fix. cc replays only `--bus`, `--teams`, and
claude's `--model` and `--verbose`. For ccy, a host-action flag no launch records is refused; its
unknown flags and words after `--` still replay, since they reach the claude inside the
container (DESIGN.md, "How the replay works").

## Task A.6: git in a mounted checkout

Class "host git runs a mounted checkout's own config"; DESIGN.md "Git in a mounted checkout" has
the rule (ccy 3.124.128, container 2.84.111).

- The Go rule `project_git_unhardened` was red on exactly `gitx.go:44`, `:175`,
  `promptfetch.go:33` and `upstream.go:84`.
- The semgrep rule `ccy-host-git-unhardened` was red on `lib/common.bash:459,675,681` and
  `image-source-digest:24,28,33,38`.
- The real-git test `gitx/harden_real_test.go` failed on the unhardened package: the planted
  fsmonitor ran on the reads and the planted pre-commit hook refused the commit.

Report: [subagent-reports/261126-phase-a-part4.md](subagent-reports/261126-phase-a-part4.md).

## Security review findings 2 and 12

From [the Phase A security review](subagent-reports/261126-phase-a-security-review.md); report
[subagent-reports/261201-sec-tmux.md](subagent-reports/261201-sec-tmux.md) (ccy 3.124.129).

- [x] ✅ **Finding 2** (HIGH, a replayed word ending in `;` ran tmux commands). Class "words
  handed to tmux's command parser unescaped". The Go rule `project_tmux_command_word` was red on
  nine words at four sites (`tmuxccy/start.go:82-84`, `tmuxccy.go:101`, `:230`,
  `takeover.go:91`). The semgrep rule `tmux-command-word-unescaped` was red on
  `lib/tmux-session.bash` and `scripts/test-bash-history-search.bash`. One escape,
  `tmuxccy.commandWord`, is spelled `${w/%;/\\;}` in bash. Real-tmux tests failed at the old
  code and pass now.
- [x] ✅ **Finding 12** (LOW, parser divergence on `--`). `ccyReplayRefusal` refuses a value
  flag followed by `--`, as the launcher's loop reads `--` first.
- [x] ✅ **Finding 10** (the detector class too narrow), bash half; report
  [subagent-reports/261201-sec-bash10.md](subagent-reports/261201-sec-bash10.md) (ccy
  3.124.130). Class "host code names a checkout file by path, so a planted link redirects it".
  The semgrep rule `ccy-host-checkout-path-by-name` was red at `ea9e78073` on fifteen lines:
  the sessions migration, `--prevent`, `--custom`/`--custom-docker`, the `.claude` chmod
  sweep, the restart request, the `allowed-hostnames` and supervisor reads, and an awk prefix
  in `ccy-image-source-paths.bash`. Each now asks the front's `--checkout-file` (F26), which
  acts through an `os.Root` (`checkoutpin` C4-C8). Left for the owner: `ccdt`'s bind of a
  checkout's `.claude/ccy`, which no race-free fix keeps as it is.

## Review 2 findings

From [the second Phase A security review](subagent-reports/261201-phase-a-security-review-2.md);
report for S1, S2, N1, N2, N3 and N5:
[subagent-reports/261201-sec-r2a.md](subagent-reports/261201-sec-r2a.md) (ccy 3.124.132,
container 2.84.112). S3, N4 and the two rule narrowings are another lane's.

- [x] ✅ **S1** (compose checked once, then read again by path over three tries). Class "host
  launcher runs compose on files it did not check at that try"; the semgrep rule
  `ccy-compose-files-unpinned` was red at `1cbea77f2` on `lib/network-management.bash:915` only.
  Each try now runs `ccy-teams internal checkout-pin compose-files` (V4), which checks the digest
  again and writes `-f` for exactly the files the engine would read and `--env-file` for a
  private copy of the `.env`. Left: the compose files themselves are still read from the
  checkout an instant after the check, since both engines resolve relative paths from a compose
  file's directory (podman-compose has no `--project-directory`).
- [x] ✅ **S2** (a `.env` `COMPOSE_FILE` dodged by spelling). Explicit `-f` makes both engines
  ignore `COMPOSE_FILE` (compose-go's `WithConfigFileEnv`, podman-compose's `if not args.file`),
  and the check now refuses every spelling either dotenv reader accepts (a quoted key, `:`,
  `\r` line ends), each tested. No detector can say a hand check disagrees with a foreign
  parser; the class is closed by the `-f` words, which the semgrep rule above holds.
- [x] ✅ **N1** (a FIFO swapped in hangs a read). Class "an open through an `os.Root` that waits
  on a FIFO"; the Go rule `project_root_read_blocks` was red on ten opens in both modules, all
  fixed (`fsx.OpenRegularIn`, `OpenDirIn`, `ReadRegularIn`).
- [x] ✅ **N2** (deny list against an unresolved `$HOME`). The deny list is built again from the
  real paths of the home directory, the extra entries and the shared temporary directories;
  D-Bus activation files, user tmpfiles, the user's Flatpak tree and more login files are
  denied. No detector expresses "one side of a comparison resolved, the other not".
- [x] ✅ **N3** (`CCY_EXTRA_MOUNTS` read in two spellings). Every `-v`/`--volume`/`--mount`
  spelling is read and a word it cannot judge is refused. No detector expresses "a hand parse of
  another program's grammar that skips what it does not know".
- [x] ✅ **N5** (a newline in a file name forged approval-screen lines). `Shown` escapes a
  newline like any control character; every say is one line. The seam is the one detector: all
  of `Command`'s output goes through `say`.

Report for S3, N4 and the two rule narrowings:
[subagent-reports/261201-sec-r2b.md](subagent-reports/261201-sec-r2b.md) (ccy 3.124.133,
container 2.84.113).

- [x] ✅ **S3** (host git checks the config, then git reads it again). Class "host git runs a
  program a mounted checkout's config names, between gitx's check and git's own read". Every
  fixed-name program key is now an override on git's own command line (gpg programs, signing,
  `log.showSignature`, `merge.verifySignatures`, `core.alternateRefsCommand`, editors, pager,
  submodules, auto gc, remote helpers and git:// by `protocol.allow`); credential helpers are
  reset and only the host's named again; the remote verbs pass `--upload-pack`. The real-git
  test `TestRealGitOverridesHoldWithoutTheCheck` was red on the old hardening. A filter named
  by the checkout's attributes stays behind the check, the one residual (owner's call).
  `project_git_unhardened` now also flags a checked verb run past the check in gitx: red on its
  fixture, and it found `CommitAll`'s commit. `release-plan` runs only in GitHub Actions.
- [x] ✅ **N4** (Dockerfile temp dir left behind). `checkout-pin dockerfile` removes the
  directory whenever it copies nothing into it; tested.
- [x] ✅ **Narrowing 1** (`project_checkout_config_pin`). `checkoutpin`'s constants are reported
  at each use outside it again; red on the fixture's raw `ReadFile` of `Mounts`; the false
  positive is gone through `checkoutpin.DockerfilePresent`.
- [x] ✅ **Narrowing 2** (`project_checkout_path_seam`). Only `_test.go` files and `teamtest` are
  exempt; red on a production function taking `testing.TB`.

## Review 3

From [the third Phase A security review](subagent-reports/261201-phase-a-security-review-3.md);
report: [subagent-reports/261201-sec-r3.md](subagent-reports/261201-sec-r3.md).

- [x] ✅ **B1** (a checkout's `core.worktree`, `core.bare` or `.git` file sends the host's git
  to any directory). Class "host git works in a directory a mounted checkout chose". `gitx` finds
  the repository itself (`repo.go`; the writing verbs take exactly the directory named) and pins
  `GIT_DIR` and `GIT_WORK_TREE`, with `core.worktree` and `core.bare` in the command scope; a
  `.git` link is refused, a gitfile unless it is a linked worktree git made (the back link in the
  main repository's `worktrees/<name>/gitdir`). `project_git_unhardened` now requires both pins
  in the seam and flags a repository named or a built command's `Dir`/`Env`/`Unset` replaced
  elsewhere in gitx (red on HEAD's seam and `FetchUnattended`); `ccy-host-git-unhardened` now
  requires `--git-dir`/`--work-tree` (red on the seven launcher lines, all pinned). The real-git
  test `TestRealGitIgnoresTheCheckoutsWorkTreeChoice` committed the second directory's file
  without the pins. Left: a `.git` swapped for a link between the check and git's start.
- [x] ✅ **Item 2** (no size cap on checkout reads). `fsx.ReadRegularIn` and `ReadUpTo` bound
  every read (`allowedhosts`, `release`, `pinclock` first); `checkoutpin` now reads through
  them only: a compose-walk file 4 MiB, the walk 16 MiB in all, the `.env`, mounts file and
  saved launch choices 1 MiB (sparse 1 TiB tests). The walk parses the bytes it hashed, never a
  second read. `project_root_read_blocks` now also flags an unbounded read of a file opened in
  an untrusted directory and a by-name call on a directory the function opened a root on (red
  on `readUpTo`; on the tree, `teamchat/testfiles`, `teamchat/migrate/v1`, `qa/bashlimits` and
  `selftestfake`, all fixed).
- [x] ✅ **Item 3** (residual (a), the compose YAML read race). V4 hands the engine a private
  copy (`composecopy.go`): each compose file rewritten with every checkout path it hands on by
  name made absolute, the env files beside it, in a directory named as the checkout so both
  engines derive the same project name (read from podman-compose's `_parse_compose_file` and
  compose-go's `withNamePrecedenceLoad`; `--env-file` stops both reading the project `.env`).
  An include's `.env` joins the digest and `project_directory` is refused.
  `ccy-compose-files-unpinned` now needs the compose-files chain on the line and refuses an
  extra `-f`/`--file`/`--project-directory`/`--env-file`. Left (U): neither engine run here.
- [x] ✅ **Item 4** (`-v ./x` taken as a named volume). A source neither absolute nor a volume
  name is refused, and a relative `--mount` bind source too.

## Review 4

From [the fourth Phase A security review](subagent-reports/261201-phase-a-security-review-4.md);
report: [subagent-reports/261201-sec-r4.md](subagent-reports/261201-sec-r4.md).

- [x] ✅ **B1′** (a `.git` directory redirects from inside, past both pins). Class "host git
  works in a repository a mounted checkout's `.git` chose". `gitx`'s `command` pins
  `GIT_COMMON_DIR` too, and the one maker of a repository, `pinned`, first walks the git
  directory (`linkFreeGitDir`, bounded at 500,000 entries and 16 levels): any entry not a
  directory or regular file (a link, a FIFO), a `commondir`, `objects/info/alternates` or
  `objects/info/http-alternates` is refused, for a linked worktree in its main repository's
  `.git`. Real-git `TestRealGitRefusesAGitDirThatReachesAnother` committed into the other
  repository before the fix (absolute and relative `commondir`, `refs` and `objects` linked).
  `project_git_unhardened` requires `GIT_COMMON_DIR` in the seam and flags a `repo` with a git
  directory made outside `pinned`, or a `pinned` that never walks (red on HEAD's `repo.go`, four
  places, and its seam). `ccy-host-git-unhardened` requires `GIT_COMMON_DIR=` and now sees git
  after `NAME=value` prefixes (red on the seven launcher lines, all pinned). Left: a link planted
  inside `.git` between the walk and git's start; the launcher's bash git (reads only) is not
  walked.
- [x] ✅ **ccc make-safe** (the owner's licence, journal 2026-12-01 143734Z; issue #452). C0: an
  `App` nobody turned on (the field is unexported, so the built command cannot) refuses every
  run, `--help` included, with "ccc is turned off for now: ..." and exit 1, before `~/CCC` is
  made or git or podman runs. `TestTheBuiltCccIsTurnedOff` (red: `--help` exited 0) and
  `TestTurnedOffRefusesBeforeAnything`; the other ccc tests turn it on. `docs/installation.md`
  and `docs/playbooks.md` say it is turned off; `play-claude-code-consumer.yml` is queued.
- [x] ✅ **Item 3** (`git-fetch-age` read checkout files unbounded, by name). A16: the config
  (1 MiB), the `.git` file and the `commondir` (4096 bytes) are read through an `os.Root` with
  `fsx.ReadRegularIn`; `TestPlantedFilesAreRefusedNotRead` hung on a FIFO config before.
  `project_root_read_blocks` now flags a by-name read of a path with a `.git` piece (red on
  `fetchage.go:70` and the `internal/gitread` fixture); the sweep of every package naming `.git`
  found nothing else.
- [x] ✅ **Item 4, nits.** A service's `devices` host paths are link-free like bind sources (short
  and long syntax; a CDI name is no path; a relative device path is refused), red in
  `TestComposeRefusesLinkedCheckoutPaths` and `TestComposeRefusesWhatItCannotJudge`. The compose
  copy directory is made in the launcher's `CONFIG_TEMP`, which `cleanup` (the EXIT trap, run on
  HUP and INT too) removes, so an interrupt leaves no `.env` copy; no new trap and no added bash
  line. The compose-restore suite checks every copy was made there and removed.
- [x] ✅ **bash-git-prompt** (the host prompt ran plain git in any checkout; #445's open half, for
  the prompt). Class "a shell prompt runs git unhardened in whatever directory the shell is in".
  `git-prompt-git` (`internal/promptgit`, over `gitx.PromptGit`: the hardening, the repository
  found and pinned, a status refused when the checkout's config names a filter, only the verbs
  and flags the prompt uses) is installed as `/usr/local/libexec/git-prompt/git`;
  `/var/local/git-prompt-hardened.bash`, sourced after `gitprompt.sh`, takes `setGitPrompt`'s
  place with a wrapper that puts that directory first on a function-local `PATH` and marks a
  refused checkout `(git refused)`. `scripts/test-git-prompt-hardened.bash`: a planted
  `core.fsmonitor` runs from the prompt alone (red) and not with the hook; a `.git` link is
  refused. Rule `host-prompt-git-unhardened` (`qa-prompt-git.bash`, deviation B71 in qa-changed)
  is red on HEAD's `~/.bashrc` block and `CLAUDE/AnsibleStyle.md`'s copy of it, both fixed; the
  sweep of `files/` found no other prompt git (`git-fetch-age` reads files only; the `gs` and `gd`
  aliases, `git status` and `git pull`, run only when a person types them). Left: bash-git-prompt sources the checkout's `.bash-git-rc`
  after a grep check, a race a container can win (#454).
