# src-go — the Go module

One module, `github.com/LongTermSupport/fedora-desktop/src-go`, for this repository's large
interactive tools (Plan 00191, Plan 00192). `vmtest`, `ftp-camera`, `watermark`, `wsi`, `open`, `rclone-cache-status`, `rclone-tail`, `gh-account-setup`, `setup-rclone`, `reclaim`, `nord`, `nvidia-status`, the `ssh-with-key` family and `consumer-install` live here; their
bash originals are gone (`scripts/gh-account-setup.bash`, `scripts/setup-rclone.bash` and
`scripts/nvidia-status.bash` stay, as the wrappers that build and run the Go commands).
`convert` is new, with no bash original. ccy's own commands (`claude-yolo`, `ccy-teams`,
`ccy-sessions` and the rest) are built, tested and released in ccy's repository (Plan 00270);
this checkout installs ccy's pinned release and holds none of their source.

## Moved code is deleted, not frozen

Code that moved to its own repository (ccy, teamchat, the kit) is deleted here in the commit
that stops using it. The owner ended the "frozen copy" paradigm: a copy kept as a frozen tree
is a bodge on a bodge, and no gate exemption is made for one. A freeze is at most a short
handover while the last reader is moved.

- `src-go/extracted-trees.tsv` lists the moved trees. A deleted tree keeps its row, so it cannot
  come back; `qa-extracted-trees` refuses a file added or modified under a listed tree. A tree
  is listed in the commit that deletes it here: a row for a tree still here fails, but for the
  handovers named in `qa/extractedtrees/table_test.go`, a list that only shrinks. It is
  scaffolding, and Plan 00270's last task removes it once no frozen tree is left.
- Versions are tracked: ccy's and teamchat's commands install from their signed release at the
  pinned version (`files/usr/local/share/ccy/ccy-release.pin`), checked against the release
  signers, and the kit module is a vendored tag bump. Tracking a version range instead (issue
  666\) is an open question for the owner, not a rule.
- What still stays here for now, with its reason, is in
  [Plan 00270 Task 4.4](../CLAUDE/Plan/00270-go-repo-split/PLAN.md): `cmd/ccy-start-claude` and
  `internal/ccystart` leave only with the Dockerfile that builds them, and the trees behind
  the pinned play commands go with their plays' switch to the release.

## Layout

- `cmd/<tool>/main.go` — a thin `main`: read the environment, call one `run` function that
  returns an exit code, `os.Exit` it. No logic beyond that; `run` is tested.
- `internal/<tool>/` — the tool's flows, with `cmd/<tool>/main.go` as the thin front. A tool's
  dispatcher is the wiring only; each flow is a package under it that says what it owns in its
  package doc. A package takes the few adapters it uses as fields; none imports a sibling flow
  it does not call.
- `internal/vmtest/` — the VM lab's host CLI (spec `SPEC-vmtest.md`, E1-E82): every verb,
  through `execx` to virsh, virt-install, qemu-img, ssh and curl, and through one seam
  (`python3 -P -m helpers.vmtest.<module>`) to the lab's Python helpers, which stay Python. The
  lab's own retention (the disk and RAM floors, the run and build sweep, the overlay prune rule)
  is Go (`retention.go`); the bridge spool's sweep stays in `helpers/vmtest/retention.py`,
  because spool.py's pinned descriptors are the bridge helpers' too.
- `internal/ftpcamera/` — the camera FTP session tool (spec `SPEC-ftp-camera.md`, E1-E66): the
  launcher, the sort, push, copy and prune modes, and the vsftpd session with its log
  followers and teardown; root through `sudo`, systemctl through `systemd`, and the rclone
  remote control through `rclonerc` (the Go twin of `rclone-rc-auth.bash`, for the rclone
  helpers when they are ported).
- `internal/rclonecache/` — the `rclone-cache-status` command (spec
  `SPEC-rclone-cache-status.md`, E1-E21): the rclone mounts with each mount process's
  arguments (`rclonerc.Client.Mounts`, from `findmnt -J` and `/proc`), `vfs/stats` through
  `rclonerc.Client.Ask`, and a directory walked against its VFS cache mirror; no Python, no
  `numfmt`.
- `internal/rclonetail/` — the `rclone-tail` command (spec `SPEC-rclone-tail.md`, E1-E17): a
  tick per interval over the same mounts, `vfs/stats` and `core/stats` through
  `rclonerc.Client.Ask`, the rate on `Env.Now`, the wait on `Env.After`, SIGINT and SIGTERM
  through `Env.OnStop`; the cache snapshot bracketing a stream is `rclonecache.App` run in
  process.
- `internal/ghaccount/` — the `gh-account-setup` command (spec `SPEC-gh-account-setup.md`):
  each account's gh login with the scopes `helpers/github_scopes` names, its SSH key (the
  vault's passphrase given to `ssh-keygen` and `ssh` through the command itself as
  `SSH_ASKPASS`, never in argv), the key's upload and the SSH check, and gh's active account
  put back however the run ends; `github_accounts` read from `host_vars` as YAML.
- `internal/consumer/` — the `consumer-install` command (Plan 00228), which `./run.bash --consumer` execs: a consumer host_vars written once, the vault password made at random,
  Ansible through pipx, the main playbook, then a numbered menu of the optional plays whose
  every play says `audience: all`; no gh, no SSH key, root through the kit's `sudo`.
- `internal/importrewrite/` — the `go-import-rewrite` command (Plan 00270 Tasks 2.3 and 2.5):
  import paths rewritten across one module over `go/ast` and printed by `go/format`, never by
  text substitution, for a tree moved to another module; `--skip DIR` leaves a tree alone and
  `--dry-run` lists the files. Not
  deployed: run from `src-go/` with `go run ./cmd/go-import-rewrite`.
- `internal/setuprclone/` — the `setup-rclone` command (spec `SPEC-setup-rclone.md`, E1-E23):
  rclone's wizard in the foreground, the rclone configuration vaulted by `ansible-vault` from
  its stdin, `rclone_mounts` edited as two top-level blocks of the `host_vars` text and read
  back as YAML before the atomic write, and the rclone play run in the checkout.
- The kit's `hostvars` (vendored, Plan 00270) — the `host_vars` editing setup-rclone and vault-list share: the file read
  as YAML nodes (a `!vault` value is data), a top-level key's block replaced in the text, the
  edit compared on read-back, and the file replaced whole with its mode kept.
- `internal/vaultlist/` — the `vault-list` command (Plan 00265 R79, V1-V6 in its package doc):
  values added to a `host_vars` list whose every item is vault-encrypted (`private_name_terms`),
  each asked with the echo off through `ui.Lines.Secret`, encrypted by `./vault.bash encrypt`
  from its stdin, and the list decrypted again (`ansible-vault decrypt`) after the write to
  check it; only counts are printed.
- `internal/reclaim/` — the `reclaim` command (spec `SPEC-reclaim.md`, E1-E31a): the disk report
  and a numbered menu on `/dev/tty` of cleanups, each behind a default-no confirmation; root
  through the kit's `sudo`, ncdu through `execx.Foregrounder`, podman and docker pruned as the
  user (it is one of their owners); the biggest-files walk, the `~/.cache` and trash
  removals, and the Rust build trees (`buildtrees.go`, Plan 00293: found by cargo's
  `CACHEDIR.TAG`, aged by their newest entry, removed only when stale and cargo's lock is free;
  `reclaim build-trees` lists them) in Go. `testdata/scenarios.json` is the scenario table the Go (`TestScenarios`) and
  the bash it replaced (the plan's `reclaim-parity/parity.py`) were both judged by.
- `internal/nord/` — the `nord` command (spec `SPEC-nord.md`, E1-E24): NordVPN's `.ovpn`
  configs imported into NetworkManager and connected, switched and disconnected through `nmcli`
  (nord is one of its owners), profiles named by UUID after each listing, the password stored
  in the profile only through nmcli's editor on its stdin (`nmcli connection edit`, an
  `execx.Feed`); the chooser is
  `ui.Lines.Choose` on `/dev/tty`, NetworkManager's state asked through the kit's `systemd`.
- `internal/nvidiastatus/` — the `nvidia-status` command (spec `SPEC-nvidia-status.md`,
  E1-E26): the NVIDIA driver's report, from mokutil, rpm, modinfo, `/proc/modules`,
  `/proc/driver/nvidia/version`, nvidia-smi, glxinfo, vulkaninfo, vainfo (libva's default
  driver, then NVIDIA's by name) and journalctl, each question asked once under a fixed bound;
  facts first, then the words, and the exit status is the verdict. It only reads.
- `internal/sshkey/` — `ssh-with-key`, `scp-with-key` and `ssh-copy-id-with-key` (spec
  `SPEC-ssh-with-key.md`, E1-E20), three thin `cmd/` mains over one package: one login key,
  `ssh -G` asked before connecting whether ssh's configuration would offer another, and the
  program exec'd; with `-A`, the run re-executes itself under `ssh-agent` (its command mode, so
  the agent ends with the run), adds the chosen keys with `ssh-add` and runs the program through
  `execx.Foregrounder`. ssh-copy-id-with-key checks itself, with the new key alone, whether the
  key is installed, then runs `ssh-copy-id -f`. No passphrase passes through it.
- Shared adapters, each behind an interface with a fake. `execx`, `term`, `ui`, `sudo`,
  `systemd`, `gitx`, `fsx`, `ghlogin`, `stdinread`, `duration`, `shellword` and `ttyecho` below
  (with `clock`, `hostvars`, `reexec` and the test kit's `testkit/fifotest`, `leakcheck`,
  `procend`, `testchild`, `testconn` and `unitsandbox`) are packages of the kit module,
  `github.com/LongTermSupport/lts-agentic-go-kit`, required at its pinned tag and vendored
  (Plan 00270); `src-go/extracted-trees.tsv` keeps a row for each so their old
  `internal/<package>` trees cannot come back here; the rest are this module's `internal/<package>/`. Each, the
  kit's and this module's alike: `execx`
  (the command runner every external call goes through, and its recording `Fake`), `term`
  (exit codes, error printing), `ui` (gum and fzf prompts), `sudo`, `systemd`,
  `gitx`, `agentbus`, `declare`, `marker`, `transcript`, `sessprobe`, `fsx` (atomic file writes), `incontainer` (is this a CCY container: the host tools that stay, setup-rclone and vault-list, refuse there; ccy's own `ccyenv` is in ccy's repository),
  `ghlogin` (gh's github.com logins, and each one's own token as GH_TOKEN, so a call acts as one
  login without `gh auth switch`),
  `stdinread` (the one reader of a command's piped stdin: a notice on stderr once nothing has
  arrived for a second, a bound after which it refuses, a terminal refused on request; issue
  #260, rule `project_stdin_seam`),
  `duration` (`duration.Times`, a Duration times a number that refuses a product past int64,
  for a number no refusal in its package bounds: `project_duration_overflow`),
  `shellword` (POSIX shell quoting for a command shown to a person or a value a shell reads),
  `ttyecho` (the terminal's echo held off from an interactive command's first screen to the end
  of its run, so keys typed between two screens are not echoed but kept for the next screen,
  except a screen `ui.Drain` marks to discard them: the one after a leave, and every screen of a
  destructive flow; a child given the terminal runs in the mode found)
  and `desktopenv` (the environment a desktop application is
  started with: the user manager's, never the caller's, which may be an agent's; D1-D3,
  issue #587, rule `project_desktop_launch_caller_env`).
- `internal/howended/` — how a failed command ended (its status or its signal) without the output
  its error carries, for a message whose reader was already shown that output.
- `internal/watermark/` — the watermark command (spec `SPEC-wsi-watermark.md`, M1-M14): its
  config files read as `KEY=VALUE` data, the magick and exiftool argv, through `execx`.
- `internal/wsi/` — the batch speech-to-text recorder the panel starts (same spec, W1-W36; W36 is the paste rules of `paste-rules.json`):
  one select loop over the stop signals, the timers and the recorder (`pw-record` through
  `execx` with `Interrupt: SIGINT`); the sibling helpers (`_wsi-stop-grace`, `_wsi-setting`,
  `_wsi-resolve-model`) stay bash and Python and run from the binary's directory. Its batch
  limit's one home is `limit.go` (`scripts/qa-stt-limits.bash`); `scripts/test-wsi-stop-grace.bash`
  builds and drives the binary end to end.
- `internal/sysupdate/` — the `update-only` command (issue #600): the update steps of
  `shutdown-with-update` (firmware, dnf, Flatpak, pipx, rustup, then the akmods wait) as one
  ordered `Run`, and `Verdict`, whether a reboot is needed (a newer installed kernel, or
  `dnf needs-restarting -r`). `update-only` prints one `REBOOT-NEEDED` line and never shuts down
  or reboots; installed root-owned at `/usr/local/bin/update-only` by `play-basic-configs.yml`,
  and run through the sudoers rule that admits that path with no arguments. `Tidy`
  (`update-only --tidy`, Plan 00289) is the clean-up `shutdown-with-update` runs as root after
  its updates (the journal vacuumed to the play's cap, each filesystem's free space); it is
  refused to a non-root caller and never handed to sudo. The dnf step holds the kernel back
  (`--exclude=kernel*`) while `/boot` is under its kernel floor, and a failed upgrade of a loose
  run is retried once with `--skip-unavailable` on the same argv (listed, said and journalled;
  a strict run stops at the first failure, issue #699), `Tidy` reports that floor, and `update-only --boot-floor` is the
  check the dnf actions hook runs (any user, never sudo; rule in [docs/ccy.md](../docs/ccy.md)).
- `internal/bootfloor/` — the `/boot` floor: 1.5 x the newest installed kernel set by
  rpm version order (`vmlinuz`, `initramfs`, `System.map`, `config` of one version; the rescue
  image is not one).
- `internal/open/` — the `open` command (spec `SPEC-open.md`, E1-E31): a target's type
  (`mimetype`, `xdg-mime`, `file`), the desktop apps `gio mime` names, found in the XDG
  application directories, and the terminal handlers as a table of argv (an optional pager fed
  by an `os.Pipe`, no shell); the chooser is `ui.Picker`, or a numbered menu on `/dev/tty`
  without fzf. Its one run-time program name is the handler the person chose (a
  `dynamicNames` row).
- `internal/convert/` — the `convert` command (Plan 00210 `SPEC-convert.md`, E1-E15): the
  conversion table (input type, output formats, the engine for each pair) is data in
  `table.go`; each engine spells its program in its own `execx.Cmd` (pandoc for Markdown to
  DOCX) and writes a temporary that is renamed into place only on success.
- `internal/wsipost/` — `_wsi-postprocess`, the panel menu's Post-Process Last Transcription
  items (Plan 00208, P1-P8 in its package doc): Claude post-processing of the last
  transcription, through the sibling `_wsi-claude-process`.
- `internal/wsitoken/` — `_wsi-claude-token`, the one chooser of the Claude account
  post-processing runs as (Plan 00208, K1-K8 in its package doc): the named token, or the one
  with the most allowance left by `ccy --token-usage --json`; `_wsi-claude-process` runs it.
- `internal/wsimedia/` — `_wsi-lower-media-volume`, the playing media lowered to a third of its
  volume while a recording runs (Plan 00212, V1-V10 in its package doc): the MPRIS players on
  the session bus through `busctl`, their streams' volumes through `pactl --format=json`, held
  until the panel's TERM or the parent's end; a stream still at the volume it set is restored
  exactly, and a player with no stream found is paused and played again instead.
- `internal/ccystart/` — `ccy-start-claude`, the end of the ccy container's start (Plan 00209
  Task 4.2, `LAUNCH-ccy.md`): the supervisor wrap, the lifecycle and first-join relaunch plugins,
  the v1 bus kit step and the final exec, ported from `entrypoint.sh` (v1 byte for byte, held by
  `parity_test.go` against the frozen bash tail), and a v2 session's `teamchat run`. Built
  static by the ccy Dockerfile's builder stage (`ccy-builder`), the image's one command built
  from this module (its `teamchat` is the pinned teamchat release, Plan 00270): it clones this
  repository at the commit the build is
  given (`CCY_SOURCE_COMMIT`, the last commit that changed the packages it
  builds from, issues 277 and 285: `image-source-paths`, generated by
  `scripts/git-hooks/lib/ccy-image-source-paths.bash`, so a new import there means regenerating
  it) and builds with the toolchain `go.mod` pins (issue 235).
- `internal/fetchage/` — `_git-fetch-age` (source `cmd/git-fetch-age`), the shell prompt's stale-fetch mark (Plan 00183,
  A1-A15 in its package doc): the age of the newest `FETCH_HEAD` of the checkout's repository
  with a record in it (an empty one is a fetch that failed or is running), read from files
  only; it starts no process.
- `internal/promptfetch/` — `_git-prompt-fetch` (source `cmd/git-prompt-fetch`), bash-git-prompt's background fetch made unable
  to prompt (Plan 00183, F1-F9 in its package doc): `git fetch` with ssh in BatchMode (added to
  the ssh command git would use), no terminal prompt, no askpass, stdin from `/dev/null`,
  bounded by `FetchBound`; the host's ssh keys reach only the remotes in `/etc/git-trusted-remotes`
  (gitx's `trusted.go`, Plan 00266 review 5), and an https remote gets no login (the owner's decision, F10).
- `internal/promptgit/` — `git-prompt-git`, the shell prompt's own git (Plan 00266 review 4,
  P1-P6 in its package doc): installed as `/usr/local/libexec/git-prompt/git`, which the prompt
  hook puts first on PATH for bash-git-prompt's calls only; each call runs through
  `gitx.PromptGit` (hardened, pinned, only the verbs the prompt uses), and a checkout whose
  `.git` points elsewhere is exit 78 with no git run.
- `internal/releasever/` — the next release version from the commits since the last release
  (Plan 00153 Task 5.2, issue 82; V1-V6 in its package doc): `feat` is a minor, `fix` a patch, a
  breaking marker is refused on a Fedora-major branch that already has a release, no releasable
  commit is no release. Pure; `internal/release` is its caller.
- `internal/toolrange/` — the `tool-versions` command (Plan 00299, T1-T6 in its package doc): which
  release of our own tools a host takes from a version range, the newest allowed one whose signed
  sums, signed tag and own version file agree; a root-owned lock of what is on, `update` through
  the owning play inside the play lock, a probe, and `rollback`. It refuses to run while the
  checkout has no `vars/tool-ranges.yml`, and to change anything while that file's
  `tool_ranges_enabled` is not `true`. The plays read a release through
  `lookup('tool_release', <pin path>)` (`lookup_plugins/`, `helpers/tool_release`): the pin while
  the switch is off, the lock when it is on.
- `internal/tlstrust/` — `tls-trust-check` (Plan 00254 Task 4.2, T1-T10 in its package doc): a
  TLS handshake to one https url verified against exactly the roots `SSL_CERT_FILE` and
  `SSL_CERT_DIR` name, as Lightning's rustls reads them, with no Common Name fallback. Built
  static by `tasks/lightning-team-ca.yml` and run inside Lightning's Flatpak sandbox.
- `internal/lightning/` — `agent-bus-lightning` (Plan 00254 Task 5.2, L1-L25 in its package
  doc): one Lightning instance (its own XDG data, config and cache), a homeserver settings file
  and a launcher per team the human watches in Lightning; a stale launcher of its own removed, an
  instance never; a team's `lightning_diagnostics` adds traces and a log file to its launcher,
  and its `lightning_look_from` seeds a new instance's settings with another team's look (the
  appearance keys only; `copy-look` copies them into a closed existing instance, Plan 00276).
  The v2 command's `close` and `reopen` verbs (`restart.go`, L21-L26, issue #543) quit every
  running team instance with one SIGTERM through a pidfd, recording each team's launcher, and
  open the same teams again with `gio launch` in the desktop session's environment (L28,
  `desktopenv`), waiting until each runs again on the installed repository commit; Plan
  00276's deploy runs them around an install.
  Its `skew` and `restart` verbs (L29, L30, issue #542) read each running team instance's
  repository commit from its sandbox and report it CURRENT or SKEW against the installed one
  (read only), and close and open again only the skewed ones; Plan 00276's `restart.bash` runs
  them for the owner, and its deploy runs `skew` after an install.
  Its `watch` verb (`internal/lightning/watch`, W1-W23, Plan 00268; W23, issue #541: a guard
  every second over the armed instances' scopes, between the full looks every 15 s, so a fast climb is
  captured before the kernel's kill) is the diagnostics watchdog
  the `agent-bus-lightning-watch` user service runs, over only the teams whose launcher of its
  own path is in place (v1 and v2 share the teams folder; a team with its v2 launcher in place
  is the v2 path's alone, and the v1 path neither watches it nor writes or removes its
  tripwire file): it reads `/proc` and the logs'
  modification times, and records a stalled instance's threads once beside its log; for a team
  with `lightning_tripwire` it sets the instance scope's MemoryHigh and MemoryMax (through
  the kit's `systemd`), and at the trip line captures the instance beside its log, then stops
  that one process through a pidfd (SIGABRT for a core, SIGKILL after a bounded grace). Built and
  run by `play-agent-bus-element.yml`. Its v2 path (`v2.go`, Plan 00282 Task 1.2) is the command
  `teamchat-lightning`, built and run by `play-teamchat-element.yml`: its list is a
  `teamchat_element_teams` entry's own keys (`team`, `client`, `lightning_diagnostics`,
  `lightning_look_from`, `lightning_tripwire`), a team's url is its approved record's, the user check is v2's recorded
  consent, every name starts with `teamchat`, and an existing instance recording another
  homeserver is refused, never reused or rewritten.
- `internal/metadeploy/` — `meta-deploy` (issue 488), which `CLAUDE/Plan/meta-deploy.bash`
  builds and execs through `scripts/lib/go-tool.bash`: the queue in `meta-deploy.list` validated
  whole, `--only <entry>` (repeatable) selecting entries, each unit run through `execx` with
  its output teed to a capture log, and the summary and exit status. `scripts/test-meta-deploy.bash`
  drives the wrapper end to end.
- `internal/teamchat/loadgen/` — `teamchat-loadgen` (Plan 00268 Task 2.1, LG1-LG8 in its
  package doc): a test team on a lab homeserver (named under `.test`, on a loopback IP; anything
  else is refused) and teamchat's traffic sent into it through `proto.Composer`, by pattern and
  rate or as a replay of `teamchat-admin team traffic --json`; its `sample` verb (LG10-LG15,
  Task 2.2) appends a CSV row of the one running Lightning's memory, CPU and cgroup and the
  run's cumulative events every 30 s, reading /proc and /sys/fs/cgroup as `fs.FS`. A test
  tool, run from the checkout or copied into the reproduction's lab guest, never deployed.
- `internal/release/` — `release-plan`, the release workflow's one Go command (Plan 00153 Task
  5.3, R1-R7 in its package doc): what a push to `F<major>` calls for (`decide`: nothing, prepare a
  release, or tag a merged release commit), the changelog entry to commit (`prepare`) and the
  notes of a published release (`notes`). git is asked through `gitx`, a merged pull request's
  title and body through `gh api`; each failed answer is an error, never "nothing to release".
  Reuse these; a second way to run a command or prompt the user is a defect.

## Rules

- **Test first.** The test file exists before the source file (the TDD hook enforces it).
  Every flow is unit tested through the fakes, without a terminal.

- **No discarded errors.** Never `_ =` or `_ :=` an error; return it or handle it.

- **No suppression.** No `//nolint`; fix what the linter reports. `.golangci.yml` is strict on
  purpose.

- **Exit codes** are `term.ExitCode` (`ExitOK`, `ExitFailure`, `ExitUsage`, `ExitCancelled`);
  every run function returns one and only a `main` turns it into the `int` for `os.Exit`;
  diagnostics go to stderr, the payload to stdout ([StderrHygiene.md](../CLAUDE/StderrHygiene.md)).

- **Secrets never in argv.** A password goes to its consumer on stdin; a token a program reads
  by name (`podman run -e NAME`, gh's `GH_TOKEN`) goes as an `execx.Secret` in `Cmd.Secrets`,
  which refuses a command whose argv holds the value and prints as its name only. Take one
  from the environment with `execx.TakeSecret`, so no unrelated child inherits it.

- **Pickers and menus: visible choices, not magic keys.** Every action in a `ui` picker is
  a named row or menu line; a key is only an accelerator, printed beside its action
  ([InteractiveScripts.md](../CLAUDE/InteractiveScripts.md) rule 14).

- **Every screen has a heading.** Each `ui` question and pick takes a `ui.Heading` (crumbs,
  a wizard's step, a context line with the answers so far) as a required argument, and refuses
  to draw without crumbs (`ui.ErrNoHeading`). It is wrapped to the width `tput cols` gives
  through the runner, never truncated.

- **Project rules.** `qa/` is a nested module (so the QA tooling's dependencies stay out of
  this `go.mod` and out of the binaries) of `go/analysis` rules for the defect classes the ports hit: one process seam, owned programs,
  tmux target forms, no wall clock in tests, no real-time bound a test can shorten, teamchat's
  launch value branched on only in its agent seam, a teamchat send's room decided for each room
  by name (never main's path for every room but one), no Duration built from a number nothing bounds, one home abbreviation, a `WaitDelay` that names
  its error, stdin read only through the kit's `stdinread` or a `ui` prompt (an open pipe never ends), tmux's "not there"
  answer read only by tmuxccy's one classifier (lxc-attach and runuser print the same words), a teamchat
  refusal's message naming its cause and next step, never only its reason code, a Matrix
  `/messages` read ended only by a page with no end token, never by an empty page, and paged only
  through `matrix.ReadPages`, whose page cap is a typed error and never a quiet end, no action reachable only by a key (a key reaches fzf only as a `ui.Action`, and a Bubble Tea key only the kit's `ui`, through a
  `key.Binding` with help; Tab completing a text input is navigation).
  [GoProjectRules.md](../CLAUDE/GoProjectRules.md) is the catalogue.
  A new defect class found here gets a rule there before its fix.

## Dependencies

This module may depend on third-party modules, vendored, pinned and allowlisted (Plan 00204
decision D2). `go.mod` names each module and its version, `go.sum` locks the content of each,
and `vendor/` holds their source, committed, so every build compiles only what is in the
checkout, offline (`-mod=vendor`, Go's default when `vendor/` exists, and set explicitly by
`tasks/build-go-command.yml`). Nothing is installed system-wide.

- **Every module is on `go-deps.allowlist` with its reason**: the direct ones and every module
  they pull in. A pseudo-version (an untagged commit) or a `replace` directive needs a row of
  its own saying why. A row nothing needs is removed. Adding a module is a decision: high
  quality, maintained, and worth its weight in the binaries.
- **Add or bump** with `go get <module>@<tag>`, then `go mod tidy` and `go mod vendor`, and
  commit `go.mod`, `go.sum`, `vendor/` and the allowlist together; the diff of `vendor/` is the
  review of the new code. Never edit a file under `vendor/`.
- **Gates**: `scripts/qa-go-deps.bash` (the allowlist, pinning, `go mod verify` (the module
  cache unchanged since download), `go mod tidy` and `vendor/` byte for byte what
  `go mod vendor` writes, the last two checking every module against `go.sum`) and `scripts/qa-go-vuln.bash`
  (`govulncheck` over this module, reading `vendor/`), both in `qa-all` and `qa-changed`.
  govulncheck itself is pinned by the `tool` directive of `qa/go.mod` and runs as
  `go tool govulncheck`. The pre-commit secret scan skips `vendor/` only when `qa-go-deps`
  passes over the staged tree.
- **Only the kit's `ui` imports the TUI libraries** (Charm: Bubble Tea, Bubbles, Lip Gloss); the
  flows build semantic screens. The kit's `ui/frame` is their first user, and its
  `ui/pathinput` (a path line with Tab completion) the first a command runs. A project rule will
  hold this (`project_seam_imports`, Plan 00204 Task 2.2); until it lands, review holds it.

## How a port is built: spec first, tests first

A new port is built to a spec of intended behaviour, not to a replay of the old tool (bash or
Python). The old tool is treated as a prototype: the Go version fixes and improves it. The plan's
`SPEC-<tool>.md` states each behaviour as a numbered, testable expectation (inputs, output
lines, exit codes, failure modes, all fail-fast); the old tool is read only to find the
requirements, and is not assumed correct. Where it was wrong, the spec states the right
behaviour and notes the departure. Each expectation gets a Go test written first and seen to
fail, then the code (red and green recorded in the plan journal). A port that replaces the old
tool in place runs on the live tree before cut-over, and any difference from the old tool's
result is explained. `SPEC-qa-ansible.md` and `qa/ansible` are the model. Do not record the old
tool's output as an oracle of its behaviour. An oracle against the old tool is optional, and
where there is one it checks only what the two must share while both run side by side: on-disk
formats and locks, wire formats, and the output other programs parse. It never pins the old
tool's internals, wording or process structure; where that shared contract is itself bad, the
spec says so as a departure. A rebuild that runs beside the old tool as a separate system and
shares none of these has no contract to check, so it has no oracle: its expectation tests stand
alone.

## Parity oracles (earlier ports)

The replays below came from earlier ports and stay as regression tests; they are not
extended. Where one gets in the way, replace it with expectation tests rather than recording again.

Some Go tests run the real bash libraries and Python helpers and compare results, so a change
to those files reruns the Go gate. The bash suites that drove ccy-teams and ccy-sessions left
with their source for ccy's repository (Plan 00270).

## Build and deploy

`tasks/build-go-command.yml` builds a command on the host from the checkout
(`go build -trimpath -buildvcs=false` with `GOFLAGS=-mod=vendor`, offline from `vendor/`, as
the login user, into `~/.cache/ccy-go-build`) and
installs it with a checksum-compared `copy`; it takes the command name, install path, mode and
optional ldflags. ccy's commands are not built here: `play-claude-yolo.yml` and
`tasks/deploy-freeze.yml` (which `play-podfreeze.yml` and `play-lxcfreeze.yml` import) install
the launcher's front `claude-yolo`, `ccy-teams`, `ccy-sessions`, `cc-project-dir`, `cc-claude`,
`cc-token`, `ccy-token-usable`, `ccy-network-policy`, `podfreeze` and `lxcfreeze` from the pinned
`lts-agentic-ccy` release (`tasks/ccy-release-command.yml`, each refused unless its sha256 is
the one `files/usr/local/share/ccy/ccy-release.pin` gives), and `play-claude-code-consumer.yml`
installs `ccc` from the same release, after asserting the release launcher requires the
container the image was built as (issue #736); the trees still here for some of them are not
deployed, and those of `claude-yolo`, `ccy-teams`, `ccy-sessions` and `ccc` are gone. A
test here that needs one of them runs the pinned release's binary, fetched and sha256-checked by
`scripts/lib/ccy-test-release-pin.bash`. `build-go-command.yml` is imported by `play-claude-yolo.yml` for `chat-client-info`,
and by
`play-vm-test-lab.yml` for `vmtest`, `play-ftp-camera.yml` for `ftp-camera`,
`play-image-watermarking.yml` for `watermark`, `play-speech-to-text.yml` for `wsi` and
`play-cli-tools.yml` for `open`, `convert` and `reclaim`, `play-nordvpn-openvpn.yml` for `nord`, `play-rclone.yml` for `rclone-cache-status` and `rclone-tail`,
`play-basic-configs.yml` for `_git-fetch-age`, `update-only` (root-owned, the update steps with no shutdown, issue #600) and the `ssh-with-key` family, and `play-git-configure-and-tools.yml` for
`_git-prompt-fetch` (each imports `play-golang.yml` too); `watermark`, `_git-fetch-age` and
`_git-prompt-fetch` are installed root-owned
in `/usr/local/bin` (`go_command_owner: root`; only that copy runs as root). Each binary lands
at its old path, except that a command only programs call is installed as `_<family>-<name>`
from a source directory without the `_` (the Go tool skips `_` directories): `ccy-token-usable`
and `ccy-network-policy` land as `_ccy-token-usable` and `_ccy-network-policy`, `wsi-postprocess`, `wsi-claude-token` and
`wsi-lower-media-volume` as `_wsi-postprocess`, `_wsi-claude-token` and
`_wsi-lower-media-volume`, the image's `ccy-start-claude` as `_ccy-start-claude` (Plan 00286,
`src-go/command-classes.tsv`). A new deployed command takes a row in
`scripts/go-binary-suites.tsv`. `gh-account-setup`, `setup-rclone`, `vault-list` and `consumer-install` are not deployed: they run from the
checkout (before any play, and to edit its `host_vars`), so `scripts/gh-account-setup.bash`,
`scripts/setup-rclone.bash`, `scripts/vault-list.bash` and `scripts/consumer-install.bash` build them there (`run_go_command` in
`scripts/lib/go-tool.bash`, the same flags) and execs it, so a signal sent to a wrapper reaches its command.
`tool-versions` is not deployed either: `scripts/tool-versions.bash` builds and execs it the same way.
`checkout-gate` is not deployed either: `run.bash` builds and runs it the same way, in a subshell,
before any play it runs.
`nvidia-status` is not deployed either: `play-nvidia.yml` tells the person to run
`scripts/nvidia-status.bash` from the checkout, which builds it the same way, as
`CLAUDE/Plan/meta-deploy.bash` builds `meta-deploy` (it hands the units a clean environment:
the build's `GOFLAGS` and `GOTOOLCHAIN` are not theirs). Never
install a binary by hand: the play is the only route
([InfrastructureAsCode.md](../CLAUDE/InfrastructureAsCode.md)).

## Build tags

Build tags select code the default build leaves out. `.golangci.yml`
names no build tags, so golangci-lint's default run sees the untagged build only, and a gate that
judges a tagged build sets the tag itself.

- `busfailpoints`: teamchat's armed failpoints (`failpoint/armed.go`; in the default build,
  `failpoint/hit.go`'s `Hit` is an empty function) and the tests that crash at them (keeper,
  link, and wiring's end-to-end failpoint rows). The `teamchat-failpoints-lint`, `-vet` and
  `-test` stages of `qa/go-qa.toml` lint, vet and test `./internal/teamchat/...` built with it
  (`go test -race -shuffle=on -count=2`, every test twice); go-qa's built-in tools judge the inert build.
  The `project-rules-tagged` stage runs the project rules (`qa/rules`) over `./internal/teamchat/...`
  with the tag, which the analyzers stage (untagged build only) cannot reach. These stages and
  `teamchat-cross-build` are `when = "full"`: `qa-all` runs them, a `--changed` run never does.
- `teamchatrelease`: the release build of teamchat. `failpoint`'s gate test, run by go-qa's
  built-in test runner, builds `./cmd/teamchat` with it and holds that the binary carries no
  failpoint name. `member/cli/release_test.go` (every verb built, CL2) carries the tag; Task
  3.3's build runs it, and no gate runs it yet.
- `tuwunel`: the tests against a real Tuwunel (Plan 00209 SPEC-matrix M44, SPEC-n3 n3-D5) and their helper package
  `matrix/tuwunelhs`, which skips when `FAKEHS_TUWUNEL_BIN` names no binary. Only the
  `project-rules-tagged` stage judges this build (the project rules, vet-wise); a change to these
  files is also checked by hand with `go test -race -tags tuwunel` and
  `golangci-lint run --build-tags tuwunel` over `./internal/teamchat/...`, with
  `FAKEHS_TUWUNEL_BIN` set.
- `lxchost` (`internal/teamchat/host/lxc/seatsoak`): the host test that an LXC seat's hooks
  daemon stays up (issue #531), against root's real LXC; run by hand on the host (its command is
  in `host_lxchost_test.go`), never by a gate. The `project-rules-tagged` stage judges its build;
  a change to it is also checked with `golangci-lint run --build-tags lxchost` over the package.

## QA

`scripts/qa-go-qa.bash` is the Go gate: go-qa-ci's `go-qa`, pinned by the `tool` directive of
`qa/go.mod` and configured by `qa/go-qa.toml`, over both modules (format, golangci-lint, vet with
its bundled analyzers and the project rules, dead code, govulncheck, module files, build,
`go test -race`, a 90% coverage floor per module). Its `help-detector` stage runs
`internal/helpcheck` (every command and verb answers `--help`) on every src-go change, diff
runs included. `qa-all.bash` runs it whole and
`qa-changed.bash` in go-qa's diff mode for a `src-go/` change. A local run uses Go's test cache
(source order, `-race` on the changed packages only in diff mode); a CI run is forced
(`-shuffle=on -count=1`, uncached), and a cached run refuses a `GOFLAGS` holding `-count` or
`-shuffle`. A test that reads files outside its module root is not rechecked by the cache. A test that re-runs its own binary
(the closed-stdout checks) does it through the kit's `qakit/cmdmaintest`, whose `Main` is the
package's `TestMain`: the process ends only in a `main` or a `TestMain`. Details:
[QA.md](../CLAUDE/QA.md).

`qa/bashlimits` + `qa/cmd/qa-bash-limits` (in the nested `qa` module, which holds the
`mvdan.cc/sh` parser dependency) are the QA gate that holds every bash file to the tooling-is-Go
limits (`scripts/qa-bash-limits.bash` runs it; allowlist `scripts/bash-limits.allowlist`; the
measure is defined in the package doc). It is a QA tool, never deployed, so it has no bash oracle
suite; its Go tests (including real temporary git repositories) are the proof.

`qa/changed` + `qa/cmd/qa-changed` (same nested module) are `scripts/qa-changed.bash`, the
diff-scoped QA run before each commit: the script only builds and runs the command. The routing
of a changed file to checks is data (`scripts/qa-routing.tsv`, `scripts/qa-trees.tsv`), the
checks are a registry in `changed/checks.go`, and the proofs are its Go tests, a golden replay of
the bash it replaced (`changed/golden_test.go`, difference only as a numbered bug pinned in
`testdata/deviations.json`) and the black-box suite `scripts/test-qa-changed.bash`. The project
rules run over this nested module too (go-qa runs the driver over both modules):
every process it starts goes through the one seam `qakit/proc` (shared with
`qa/bashlimits`' git runner), faked in tests, and its tests read no wall clock.

`qa/all` + `qa/cmd/qa-all` + `qa/gates` (same nested module) are `scripts/qa-all.bash`, the full
QA run before a push: the script only builds and runs the command. **What it runs is data:
`scripts/qa-gates.tsv`**, one row per gate in run order, loaded strictly by `qa/gates`, which
also holds the three stage-line readers (case count, detail pattern, the helper-tests counts
file) and is read by `qa/changed` for its suite population; the docs gate checks the same file
against `CLAUDE/QA.md`. A gate whose reader finds nothing fails. The proofs are its Go tests (a
fake process seam over the real table, every gate failing in turn), a golden replay of the bash
it replaced (`qa/all/golden_test.go`, recorded by `CLAUDE/Plan/00192-.../qa-all-golden/capture.py`;
difference only as a numbered bug of `SPEC-qa-all.md` section 10 pinned in
`testdata/deviations.json`), and the real tree (`scripts/test-qa-changed.bash`, the docs gate).
`qa/ansible` + `qa/cmd/qa-ansible` (same nested module) are `scripts/qa-ansible.bash`, the static
Ansible gate (its checks are listed by `qa-ansible --help`, from the package's one catalogue,
which also builds its pass line and its report): the script only builds and runs the command. It
starts no process itself: the one `git ls-files` it needs (it judges only what git would
publish) is injected and run by the command through the seam. Its spec is the intended behaviour
(`SPEC-qa-ansible.md`, expectations E1-E19 and E16a), proven by unit tests and end-to-end scenario trees
(the backreference rule also against `tests/fixtures/ansible-regex-backref/`, the letter
escape rule against `tests/fixtures/ansible-regex-class-escape/`, the root umask
rule against `tests/fixtures/ansible-root-umask/`, the pipx name rule against
`tests/fixtures/ansible-pipx-name-not-canonical/`, the play-UX rules against
`tests/fixtures/ansible-play-ux/`),
not by a recording of the old bash; `scripts/test-qa-ansible-failfast.bash` drives the built tool.

`qa/ansiblesyntax` + `qa/cmd/qa-ansible-syntax` (same nested module) are
`scripts/qa-ansible-syntax.bash`, `ansible-playbook --syntax-check` over every playbook, or the
named ones (S16, which `qa-changed` uses): the script
only builds and runs the command. Ansible stays the engine; the tool owns the playbook set (the
`yaml` list of `qa/internal/repofiles`, the `tracked-playbooks` yardstick), the prerequisites (a password
file the config names is asked of `ansible-config`, never opened) and the judgement. Spec
`SPEC-qa-ansible-syntax.md` (S1-S15); its unit tests and the real-engine tests in
`qa/cmd/qa-ansible-syntax` are the proof.

`scripts/qa-nokill-containerwatch.bash` is the no-kill gate for the container-watch watchdog: the
script fetches ccy's release command `qa-nokill-containerwatch` at the pinned version, as
`scripts/qa-lxc-attach-streams.bash` below does (`exec_release_gate` in
`scripts/lib/ccy-test-release-pin.bash`); the tool's source and unit tests live in ccy's
repository. Its spec is `SPEC-qa-nokill-containerwatch.md` (expectations E1-E15). ccy builds it on
its own fork of `qakit/proc`, which lacks the tree reaping of issue #610: that decides how the
one `git ls-files` child is ended, not what the gate judges.

`qa/teamchatseparate` + `qa/cmd/qa-teamchat-separate` (same nested module) are
`scripts/qa-teamchat-separate.bash`, the gate `teamchat-keeps-off-v1` (Plan 00209 D 4.1): no
file v2 of the agent-team bus owns holds a v1 name. The script only builds and runs the command.
The name list `v1-names.txt` and the allowlist `allowed.tsv` are its data; the expectations
(K1-K7) are its package doc, proven by unit tests over a fake tree and a real work tree in the
command package. `internal/teamchat/paths`, the one source of every v2 name, reads the same list
in its own test.

`qa/untrackedaudit` + `qa/cmd/qa-untracked-audit` (same nested module) are
`scripts/qa-untracked-audit.bash` (Plan 00245, Defence Before Fix): old non-scratch files in
`untracked/`, unpushed branches, old dirty work trees and stashes. The data is
`scripts/untracked-policy.yml`; the tree is read through `fs.FS`, git through `qakit/proc`
and the clock is injected, so the unit tests use a fake tree and a fake git. It is local only (CI
has no `untracked/`) and waits on its sweep before it joins `scripts/qa-gates.tsv`
([QA.md](../CLAUDE/QA.md)).

`qa/nestedscratch` + `qa/cmd/qa-nested-scratch` (same nested module) are
`scripts/qa-nested-scratch.bash` (Defence Before Fix): no commit introduces a path with an
`untracked/` segment (only the top-level `untracked/.gitignore`) or a file over 5 MiB. Modes
`staged` (pre-commit), `push` (pre-push), `range` (CI, over the new commits) and `tree` (the
`nested-scratch` gate of `scripts/qa-gates.tsv`); git goes through `qakit/proc`, faked in
the unit tests, with a real-git test that proves the range red on a file added then deleted.

`qa/ansiblepause` + `qa/cmd/qa-ansible-pause` (same nested module) are
`scripts/qa-ansible-pause.bash`, the rule pause-without-register: the script only builds and runs
the command. A line scan (the annotation is a comment, which a YAML load drops) over the `yaml`
list of `qa/internal/repofiles` under `playbooks/` and `tasks/`; `SPEC-qa-ansible-pause.md` (E1-E17) is the
specification, and the rule is proven against `tests/fixtures/ansible-pause` by its Go tests.

`qa/procreadshell` + `qa/cmd/qa-proc-read-shell` (same nested module) are
`scripts/qa-proc-read-shell.bash`, the shell half of the rule proc-read-ends-with-process (issue
#797; the Python half is `qa/cmd/qa-walk-open`): the script only builds and runs the command. The
judge is `qa/internal/procread`, over the `mvdan.cc/sh` syntax tree; the package owns which texts
are shell: the `shell` list of `qa/internal/repofiles`, shell templates and the scripts of plays
(`qa/internal/playscripts`, shared with `qa/probeexitrules`). Every run proves the rule against
`tests/fixtures/proc-read-shell` first.

`qa/downloadfail` + `qa/cmd/qa-download-fail` (same nested module) are
`scripts/qa-download-fail.bash`, the rule download-without-fail (issue #798): the script only
builds and runs the command. The judge is `qa/internal/fetchfail`, over the `mvdan.cc/sh` syntax
tree; the package owns which texts are shell: the `shell` list of `qa/internal/repofiles`, shell
templates and the scripts of plays (`qa/internal/playscripts`, shared with `qa/probeexitrules`),
Dockerfile steps, and the fenced shell blocks of Markdown files. Every run proves the rule against
`tests/fixtures/download-without-fail` first.

`qa/vmtestmanifest` + `qa/cmd/qa-vmtest-manifest` (same nested module) are
`scripts/qa-vmtest-manifest.bash`, the VM-test scenario manifest gate: the script only builds and
runs the command. `vars/vm-test-scenarios.yml` is decoded strictly as YAML (`go.yaml.in/yaml/v3`),
handed as JSON to the host's own Python validator (`helpers/vmtest/validate_manifest.py`, run
through `qakit/proc`, which gained `Cmd.Stdin` for it; one definition of a valid manifest, so
the gate needs python3), then cross-checked against the guest scripts that `qa/internal/repofiles` lists as
published: each runnable scenario's `planned` against the `PLANNED` assignment read from its
checker's `mvdan.cc/sh` syntax tree, each `guest-prepare-*` fixture against a declared reboot, and
orphaned guest scripts. `SPEC-qa-vmtest-manifest.md` (V1-V17) is the specification, proven by unit
tests over real temporary git repositories with a fake validator and by the real validator in
`qa/cmd/qa-vmtest-manifest`.

`qa/toolchain` + `qa/cmd/qa-toolchain` (same nested module) are `scripts/qa-toolchain.bash`, the
gate that the QA tools are the versions `.qa-versions` pins (go: not older than the higher go directive of `src-go/go.mod` and `qa/go.mod`):
the script only builds and runs the command. The pin file is parsed with the `mvdan.cc/sh` parser
and `go.mod` with `x/mod/modfile`, never sourced or awk-ed; tool drift is exit 1 (the machine is
wrong), an unreadable pin file or go.mod exit 2 (the gate cannot judge). Version runs go through `qakit/proc`, faked in the
unit tests; `SPEC-qa-toolchain.md` (T1-T16) is the specification.

`qa/docs` + `qa/cmd/qa-docs` (same nested module) are `scripts/qa-docs.bash`, the documentation
integrity gate: the script only builds and runs the command. Markdown is read with a CommonMark
parser (`goldmark`, with its table extension: links, headings and the gate rows of `CLAUDE/QA.md`
come from the syntax tree), `playbooks/playbook-main.yml` as YAML, and `scripts/qa-gates.tsv` by
`qa/gates`, so the inventory check and `qa-all` cannot disagree on what a gate is. The scan is the
`markdown` list of `qa/internal/repofiles` (what git would publish) narrowed to the core documents, a link
target is asked its trackedness through the `tracked-files` list, and an empty scope, an unread
file or an unparsed file is exit 2. git goes through `qakit/proc`, faked in the unit tests;
`SPEC-qa-docs.md` (D1-D26) is the specification, proven by unit tests over on-disk trees and
real-git tests in `qa/cmd/qa-docs`, and `scripts/test-qa-docs-exit-codes.bash` drives the built
tool over fixture trees.

`qa/readywait` + `qa/cmd/qa-ready-wait-rules` (same nested module) are
`scripts/qa-ready-wait-rules.bash`, the gate for `ready-wait-ignores-child-exit`: the script only
builds and runs the command. Python stays semgrep's (`.semgrep/ready-wait.yml` is the data); the
shell half is a rule in Go over the `mvdan.cc/sh` syntax tree (it replaced `helpers/ready_wait`), and each half is proven
against its fixture in `.semgrep/` on every run. Spec `SPEC-qa-ready-wait-rules.md` (R1-R26), proven
by unit tests over a fake semgrep and real-semgrep tests in `qa/cmd/qa-ready-wait-rules`.

`qa/patterns` + `qa/cmd/qa-patterns` (same nested module) are `scripts/qa-patterns.bash`, the
bash-convention gate: semgrep stays the engine and `.semgrep/bash-conventions.yml` the data; the Go
owns scope (what git would publish), the rule self-test against its fixture, the scan mirror and
the refusal to pass over a script semgrep did not read or parse. git and semgrep go through
`qakit/proc`, faked in the unit tests; `SPEC-qa-patterns.md` (P1-P18) is the specification.

`qa/ghscopes` + `qa/cmd/qa-gh-scopes` (same nested module) are `scripts/qa-gh-scopes.bash`, the
`gh-scope-outside-ssot` and `owner-question-number` gate: semgrep stays the engine and `.semgrep/gh-scopes.yml` the data; the
Go owns scope (what git would publish, handed by name, minus what `scripts/qa-trees.tsv` keeps
out of every gate, read through `qa/internal/qatrees`), the rule self-test against its fixture and
the refusal to pass over a file semgrep did not read (the rule's own `paths.exclude` globs say
which are not expected). `SPEC-qa-gh-scopes.md` (G1-G16) is the specification. The same engine,
given its `FindRace` spec, is `qa/cmd/qa-find-race` and `scripts/qa-find-race.bash`, the gate for
`.semgrep/find-race.yml` (`find-race-negated-stat-test`, issue #152, and `find-owner-uid-only`, issue #563), and given its `ArchPin`
spec is `qa/cmd/qa-arch-pin` and `scripts/qa-arch-pin.bash`, the gate for `.semgrep/arch-pin.yml`
(`arch-pinned-artefact`, Plan 00243), and given its `ArgvLeak` spec is
`qa/cmd/qa-argv-leak` and `scripts/qa-argv-leak.bash`, the gate for
`.semgrep/argv-leak.yml` (`secret-in-argv`, issue #220), and given its `PlaceIssuedToken` spec is
`qa/cmd/qa-place-issued-token` and `scripts/qa-place-issued-token.bash`, the gate for
`.semgrep/place-issued-token.yml` (`token-bundle-into-place-issued`, issue #248), and given its
`BootHold` spec is `qa/cmd/qa-boot-hold` and `scripts/qa-boot-hold.bash`, the gate for
`.semgrep/boot-hold.yml` (`unit-holds-boot-target`, issue #263, and `unit-local-bin-off-path`,
fedora-desktop#635, a rule of the spec's `ownRules`, named and summed apart), and given its `GHPoll` spec is
`qa/cmd/qa-gh-poll` and `scripts/qa-gh-poll.bash`, the gate for `.semgrep/gh-poll.yml`
(`github-poll-too-often`), and given its `SecretScreen` spec
is `qa/cmd/qa-secret-screen` and `scripts/qa-secret-screen.bash`, the gate for
`.semgrep/secret-screen.yml` (`secret-on-normal-screen` and its three sibling rules, issue #261,
each proven against its own fixture), and given its `TempExclusive` spec is
`qa/cmd/qa-temp-exclusive` and `scripts/qa-temp-exclusive.bash`, the gate for
`.semgrep/temp-exclusive.yml` (`temp-not-exclusive`, shell and Python, Plan 00265 R36, and
`suite-dir-in-scratch`, issue #787, a rule of the spec's `ownRules`), and
given its `NoticeStack` spec is `qa/cmd/qa-notice-stack` and `scripts/qa-notice-stack.bash`, the
gate for `.semgrep/notice-stack.yml` (`repeated-notice-stacks`, issue #565); the
real-semgrep tests of each are in its command package.

`qa/planscriptlogging` + `qa/cmd/qa-plan-script-logging` (same nested module) are
`scripts/qa-plan-script-logging.bash`, the Plan 00130 gate: the script only builds and runs the
command. It walks the active plan folders on disk (an ignored `logs/` directory must be seen, so
not a git listing), finds plan scripts by name or shell shebang (`discovery.ShellShebang`), parses
each with `mvdan.cc/sh` and reports a bare `exec` redirected into an output process substitution;
an unparseable or unreadable file is exit 2. It starts no process.
`SPEC-qa-plan-script-logging.md` (L1-L14) is the specification, proven by unit tests over in-memory
trees and a real-file-system test in the command package.

`qa/plancoherence` + `qa/cmd/qa-plan-coherence` (same nested module) are
`scripts/qa-plan-coherence.bash`, the Plan 00069 gate: the script only builds and runs the command. It
reads every `CLAUDE/Plan/**/PLAN.md` (not under `Cancelled/`) through `fs.FS`, outside fenced code, and
reports a done task with an open child and an open task saying DEFERRED (C1-C2 in its package doc);
no plan found is exit 2. It starts no process, and is proven by unit tests over in-memory trees.

`scripts/qa-lxc-attach-streams.bash` is the gate for `lxc-attach-file-stream` (Plan 00211, Defence
Before Fix): the script fetches ccy's release command `qa-lxc-attach-streams` at the version
`files/usr/local/share/ccy/ccy-release.pin` names, refused unless its sha256 is the pinned one
(`scripts/lib/ccy-test-release-pin.bash`), and runs it with `--trees scripts/qa-trees.tsv`; the
tool's source lives in ccy's repository. It judges every tracked shell script but
`CLAUDE/Plan/Completed/` and is proven against `.semgrep/lxc-attach-streams.bash` on every run.

`qa/versionpins` + `qa/cmd/qa-version-pins` (same nested module) are `scripts/qa-version-pins.bash`,
the Plan 00109 gate on `vars/version-pins.yml`: the script only builds and runs the command. The
manifest and each `.yml` target are read with the YAML library's node API (repeated keys, wrong
types and unknown keys are findings); the `var: value` line form is the one
`helpers/version_pins/check_pins.py` reads. A missing, unreadable or unparsed file, or no pins, is
exit 2; a wrong manifest or pin is exit 1, and every finding is reported. It starts no process.
`SPEC-qa-version-pins.md` (V1-V25) is the specification, proven by unit tests over in-memory trees
and real-file-system tests (symlinks, the live manifest) in the command package.

`qa/godeps` + `qa/cmd/qa-go-deps` and `qa/cmd/qa-go-vuln` (same nested module) are
`scripts/qa-go-deps.bash` and `scripts/qa-go-vuln.bash`, the gates on this module's dependencies
([Dependencies](#dependencies)): the scripts only build and run the commands. `go.mod` is parsed
with `x/mod/modfile`; the go commands (`go mod verify`, which checks the module cache against the
hashes recorded at download, `go mod tidy -diff` and `go mod vendor -o` into a scratch tree
compared byte for byte, which check `go.sum`, and `go tool govulncheck`) run through
`qakit/proc` with `GOFLAGS` emptied, `GOWORK=off`, `GOTOOLCHAIN=local`, the public proxy and
checksum database pinned and no module exempted from them; govulncheck alone runs with
`GOTOOLCHAIN` set to `go.mod`'s toolchain line, because it judges the standard library of the Go
it runs on and the binaries carry the pinned one's (issue #626; no toolchain line is exit 2). A go command that could not reach the
proxy (a cold cache offline) could not judge: exit 2, unless a definite finding makes it exit 1. A reachable
vulnerability is exit 1; a govulncheck that could not judge (no vulnerability database) is exit
2, never a pass. Plan 00204's `SPEC-qa-go-deps.md` is the specification, proven by unit tests
over a fake go and by the real go over a module with no dependencies.

`qa/sttrules` + `qa/cmd/qa-speech-to-text-rules` (same nested module) are
`scripts/qa-speech-to-text-rules.bash`, the gate for the rules in `.semgrep/speech-to-text.yml`:
semgrep stays the engine and the rule file the data (decoded as YAML and written out again, one
rule file per language, so an extensionless Python script never meets a JavaScript rule); the Go
owns scope (the `js` and `python` lists of `qa/internal/repofiles`, or the named files), the proof that
every rule has a `ruleid:` line in its language's fixture and matches it, and the refusal to pass
over a file semgrep did not read. `SPEC-qa-speech-to-text-rules.md` (S1-S17) is the specification.
The same engine, given its `HookHandlers` spec, is `qa/cmd/qa-hook-handler-rules` and
`scripts/qa-hook-handler-rules.bash`, the gate for `.semgrep/hook-handlers.yml` (code the hooks
daemon loads; Python only, proven against `.semgrep/hook-handlers.py`); its real-semgrep tests
are in the command package. Given its `WalkOpen` spec it is `qa/cmd/qa-walk-open` and
`scripts/qa-walk-open.bash`, the gate for `.semgrep/walk-open.yml` (`walk-opens-non-regular-file`,
issue #191; Python only, proven against `.semgrep/walk-open.py`) and runs the judge of
`proc-read-ends-with-process` (issue #797: `procread.py`, a script over Python's `ast` that the
command embeds and runs with `python3 -I`, proven against `.semgrep/proc-read.py` every run). Given its `StdinWait` spec it is
`qa/cmd/qa-stdin-wait` and `scripts/qa-stdin-wait.bash`, the gate for `.semgrep/stdin-wait.yml`
(`stdin-read-unbounded`, issue #260; Python only, proven against `.semgrep/stdin-wait.py`). Given
its `ExitCount` spec it is `qa/cmd/qa-exit-count` and `scripts/qa-exit-count.bash`, the gate for
`.semgrep/exit-count.yml` (`exit-count-read-as-code`, Plan 00286; Python only, proven against
`.semgrep/exit-count.py`). Given its `StatvfsSize` spec it is `qa/cmd/qa-statvfs-size` and
`scripts/qa-statvfs-size.bash`, the gate for `.semgrep/statvfs-size.yml` (`statvfs-block-size`,
Plan 00290; Python only, proven against `.semgrep/statvfs-size.py`). Given its `PathRunImport`
spec it is `qa/cmd/qa-path-run-import` and `scripts/qa-path-run-import.bash`, the gate for
`.semgrep/path-run-import.yml` (`path-run-import-unbootstrapped`, issue #708; Python only, proven
against `.semgrep/path-run-import.py`, its two all-silent fixtures held silent by the command's
real-semgrep tests). A
file every rule of its language excludes by `paths.exclude` is never handed to semgrep (S10a);
the glob matcher is `semgrepreport.CompileExcludes`, shared with the ghscopes engine.

`qa/helpertests` + `qa/cmd/qa-helper-tests` (same nested module) are `scripts/qa-helper-tests.bash`,
the helper unit-test gate: the script only builds and runs the command. The stdlib `unittest` runner
(`helpers/qa_environment/unittest_counts.py`) stays Python and the engine; the Go owns scope (a walk
of `tests/helpers` checked against the `tracked-helper-tests` list of `qa/internal/repofiles`; none found or
one lost is exit 2), the module names (each segment an identifier), the environment (the machine's
git configuration kept out), and the judgement: the counts file is read back with `gates.HelperRun`
(the integer sibling of `gates.HelperCounts`, which `qa-all` reads) and must agree with the request,
so a run that did not happen cannot pass. `SPEC-qa-helper-tests.md` (H1-H13, G1) is the specification,
proven by unit tests over a fake tree and runner and a real git tree with the real runner in the
command package.

`qa/hookhandlers` + `qa/cmd/qa-hook-handlers` (same nested module) are `scripts/qa-hook-handlers.bash`,
the gate on the project's hooks-daemon handler tests (Plan 00191 Task 4.6): the script only builds
and runs the command. pytest stays the engine, run by the daemon venv's interpreter (its own
resolver names it) with the pytest of the interpreter that venv was built from
(`sys._base_executable`) appended to its path; the Go owns finding the daemon and that
interpreter, the isolation and the judgement. K1-K8 in its package
doc are the specification, proven by unit tests over a fake runner.

`qa/plantests` + `qa/cmd/qa-plan-tests` (same nested module) are `scripts/qa-plan-tests.bash`, the
gate on every active plan folder's own Python tests (`CLAUDE/Plan/NNNNN-*/**/test_*.py`; not
`Completed/`): the script only builds and runs the command. The helper-tests runner
(`unittest_counts.py`, with `--chdir`) stays the engine, one process per directory, run from that
directory; the Go owns scope (a walk checked against the `tracked-plan-tests` list of
`qa/internal/repofiles`, whose `IsPlanTest` is the one predicate), the environment and the judgement of each
directory's counts (`gates.HelperRun`). P1-P9 in its package doc are the specification, proven by
unit tests over a fake tree and runner and by real git trees with the real runner in the command
package.

`qa/python` + `qa/cmd/qa-python` (same nested module) are `scripts/qa-python.bash`, the Python gate:
ruff and python3 stay the engines; the Go owns scope (what git would publish, by shebang or `.py`
name, never by mode; both lists come from `qa/internal/repofiles`), the one-process compile, the substitution and compile of Python templates, the
`ruff --show-files` proof that ruff read every file, and the judgement. `SPEC-qa-python.md` (Y1-Y23) is the specification.
`qa/js` + `qa/cmd/qa-js` (same nested module) are `scripts/qa-js.bash`, the JavaScript gate:
`node --check` and the project's ESLint 8 stay the engines (ESLint run as `--no-eslintrc --config extensions/.eslintrc.json --no-inline-config`, so nothing beside the repository's config changes the
rules; `qa-changed`'s per-file eslint is given the same pins); the Go owns scope (the `js` list of
`qa/internal/repofiles`), the proof that ESLint read every file it was given, the exit 2 for missing tooling
(`extensions/node_modules`) and the judgement. `SPEC-qa-js.md` (J1-J16) is the specification.
`qa/bash` + `qa/cmd/qa-bash` (same nested module) are `scripts/qa-bash.bash`, the shell gate:
`bash -n` and shellcheck stay the engines (shellcheck with `--norc --external-sources` and an
empty `SHELLCHECK_OPTS`, so nothing beside a script changes the rules); the Go owns scope (the
`shell` list of `qa/internal/repofiles`), the `tracked-shell` coverage guard, the suppression ratchet
(`# shellcheck disable=` against `scripts/shellcheck-disable.allowlist`, `shell=` against the
shebang; `--directives FILE...` runs only this, for `qa-changed`) and the judgement.
`SPEC-qa-bash.md` (S1-S20) is the specification.
`qa/internal/repofiles` + `qa/cmd/qa-discovery` (same nested module) are the shared source-file
discovery every Go gate asks (`repofiles.List` with a list name; no bash wrapper): the kit's
`qakit/discovery`, given this repository's table of ungated trees (`scripts/qa-trees.tsv`, always
the judged tree's own) and its three own lists (playbooks, helper tests, plan tests). It lists what
git would publish, one predicate per language, and the tracked yardsticks each gate measures its
coverage against.
`SPEC-qa-discovery.md` (D1-D19) is the specification; the `markdown` and `tracked-files` lists are
the docs gate's.

`qa/deployeddrift` + `qa/cmd/qa-deployed-drift` (same nested module) are
`scripts/qa-deployed-drift.bash`, the repo-against-host gate: the script only builds and runs the
command. It reads the repo and the host through `fs.FS`; the one git question (is this a linked
worktree) is asked by the command through the seam. `SPEC-qa-deployed-drift.md` (E1-E18) is the
specification, proven by unit tests over in-memory trees.

`qa/ciscope` + `qa/cmd/qa-ci-scope` (same nested module) are `scripts/qa-ci-scope.bash`, the
first job of `.github/workflows/qa.yml`: it decides a CI run's diff base (issues #245 and #552,
C1-C13 in its package doc): a protected push against the head before it, any other branch
against the tip of the protected line it contains (a pull request: its base), and no base for
the release flow, a tag, a manual run or a protected push with no usable head before it. The
mode is not its: the job hands the files changed since the base to `actions-qa scope`, whose
full-run triggers are `.github/actions-qa-ci.yml`'s. The policy is `scripts/branch-policy.toml`;
git goes through `qakit/proc`, faked in the unit tests. Not a gate.

`qa/ccyversionbase` + `qa/cmd/qa-ccy-version-base` (same nested module) are
`scripts/qa-ccy-version-base.bash`, which the `pre-commit` hook runs for every commit: it names the
commit the ccy version gates judge the commit against (outside a merge, the latest commit shared
with a protected line's tip; in a merge, its parent on a protected line of
`scripts/branch-policy.toml`, or none for two work branches) and refuses a merge whose
`CCY_VERSION` or container LABEL is below a parent's (issue #298, B1-B8 in its package doc;
`--protected-tip` serves `scripts/qa-ccy-merge-commits.bash`, CI's judgement of merge commits). The
rule is [ContainerRules.md](../CLAUDE/ContainerRules.md#ccy-version-bump-requirement).

The kit's `testkit/testchild` is how a test reads the
stderr of a child that is its own test binary: without the `program not built with -cover` line
a `-cover` build with no instrumented package writes (rule `project_self_child_stderr`).

`qa/branchhygiene` + `qa/cmd/qa-branch-hygiene` (same nested module) are
`scripts/qa-branch-hygiene.bash`, the branch-policy job (`scripts/branch-policy.toml`; cap on open
work branches, merged branches deleted, dormancy limits, parked branches): the script only builds
and runs the command. Unlike every gate above it is not in `qa-gates.tsv` or `qa-changed`; only
`.github/workflows/branch-hygiene.yml` runs it, because it judges the repository's global state
([QA.md](../CLAUDE/QA.md#branch-hygiene--the-repositorys-branches-judged-daily)). The rule is pure
over branch facts, the policy and an injected clock; git goes through `qakit/proc`, faked in
the unit tests. `qa/branchdelete` + `qa/cmd/branch-delete-list` are `scripts/branch-delete-list.bash`,
the one way to build a bulk delete list (issue #150): it reads the policy through
`branchhygiene.ReadPolicy` and origin's refs through one `git ls-remote --symref origin`, and
refuses the whole list, naming each offender, rather than filtering it. Not a gate either.

`qa/plandrift` + `qa/cmd/plan-drift` are `scripts/plan-drift.bash` (Plan 00284, D1-D5 in its
package doc): each plan folder in the work tree compared with the same plan on other origin lines
since each split from HEAD, by git plumbing only (`ls-tree`, `cat-file --batch`, `merge-base`,
`hash-object`) through `qakit/proc`. Advice, never a gate: a coordinator runs it before a
dispatch and the session-start handler `plan_drift.py` runs the wrapper. Its tests build real
fixture repositories ([QA.md](../CLAUDE/QA.md#branch-hygiene--the-repositorys-branches-judged-daily)).

The kit's `qakit/rootpath` is the one place a gate turns `--root`/`--scripts` into its root: absolute,
clean, symlink-free, an unresolvable root being exit 2. No gate resolves a root on its own; each
carries a symlinked-root test, because an engine that prints realpaths leaks the checkout path
when the root is stripped unresolved. A gate whose tests run on a fake tree takes the resolver as
a field (`rootpath.RootVia`). `rootpath.Under` turns a file a gate was named into its path from
that root, refusing one outside it (`qa-ansible-pause` and `qa-ansible-syntax` use it).

The QA module's process runner is the kit's `qakit/proc`. It can stream a command's output to a
writer (a report stage's output reaches the terminal live and in order). A timeout or an interrupt ends the command's whole tree, nested
process groups and sessions included, and `Run` returns once they are gone (issue #610: a
command started through the runner by a command the runner started is in a group of its own);
`project_group_kill_seam` keeps every process-group and session call out of this module. Its `Priority.Ensure` is how a QA command becomes a background job
(nice 19, ionice idle, by re-executing itself from a lowered thread; `QA_FULL_PRIORITY=1` opts
out), and `qa/internal/qalock` is the one QA lock (flock(2) on a file in the git common
directory, a wait that names the holder, inherited by nested runs): `qa-all`, `qa-changed` and
`qa/cmd/qa-lock` (which `scripts/qa-go-qa.bash` runs go-qa under) take both
([QA.md](../CLAUDE/QA.md#qa-runs-one-at-a-time-the-qa-lock-and-low-priority)).

A new gate's command and package are built on five shared packages, never on a copy of their code:
`cmdmain`, `cmdmaintest`, `emit`, `rootargs` and `rootpath`, all from the kit's `qakit`
(`github.com/LongTermSupport/lts-agentic-go-kit`, required by `qa/go.mod`).
`qa/internal/qatrees` only says where the table of ungated trees lives; its reader is the kit's
`qakit/qatrees`. `cmdmain` is for the `main`: every command's `run` starts with
`cmdmain.RefuseClosedStdout()` (a closed stdout cannot carry the verdict: exit 2), and a command
that writes a machine report wires `cmdmain.WriteReport` (mode 0644, read by other accounts) or
`cmdmain.WriteReportPrivate` (0600) in a `newEnv` function, so a test can pin the choice with
`cmdmaintest`. `emit` is the two-stream writer that remembers its first write error (`Line`,
`Text`, `Block` for a usage text) and `emit.Finish`, the one exit-code rule for an unwritable
stdout or stderr. `rootargs` is the `-h`/`--root DIR`/`--scripts DIR` grammar (a missing, empty or
`-`-leading value is refused, an unknown argument is a typed error answered with the usage text);
a gate with more flags keeps its own parser. `rootpath` (above) resolves what `rootargs` read.
`cmdmaintest` is the test side: `RefusesClosedStdout` (through `Child`, which re-runs the test
binary; the package declares `func TestMain(m *testing.M) { os.Exit(cmdmaintest.Main(m)) }`) and
`WritesReportWithMode`.
