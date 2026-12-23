**Verdict: FIX-BEFORE-SHIP.** One new blocking finding: a repository's `core.worktree` sends the host's `add`/`commit` to any directory, and I checked it on real git. Residual (a) also has to be fixed or explicitly accepted by the owner. The rest of the review-2 fixes hold.

C = I checked it, U = unchecked.

## Blocking

**B1. `core.worktree` (or a `.git` gitfile) in a mounted repo points the host's git at any directory. No race is needed.** `gitx/harden.go:54-87` does not override it. `programKey` (`harden.go:153-175`) does not refuse it, because it names no program.
- C, on git 2.47.3: I set `core.worktree` to a second directory, then ran `status`, `add --all` and `commit` from the first repo. They staged and committed that directory's file, and `cat-file HEAD:key` printed its content.
- A relative value resolves from `.git`, so `../../.ssh` reaches `~/.ssh` without knowing the home path. C (git docs, not run).
- Real path, C: `ccc/app.go:178-182` runs `Dirty`, then `CommitAll` on `~/CCC` after every session. The ccc container mounts that folder, including `.git`. Host files therefore land in objects the next ccc session reads, which is a secret read.
- Second path, C: on this checkout, `checkoutgate.go:127` runs `ChangedPaths` (`git status`). There the same trick only blinds the gate.
- Cheapest fix: in `command()`, set `GIT_DIR=<dir>/.git` and `GIT_WORK_TREE=<dir>` (the environment outranks `core.worktree`). Refuse a `.git` that is a link or gitfile, unless it is a known linked worktree. Extend `project_git_unhardened` to require both variables.

## 1. Review-2 items

| # | Status | Evidence |
|---|---|---|
| S1 | PARTLY | C: before each try, `network-management.bash:913` runs `compose-files`. `composeargs.go:33-70` checks the record again and writes `-f` for exactly the approved names plus a private `--env-file`. The YAML is still read by path: residual (a). |
| S2 | FIXED | C: `pin.go:472-489` splits on `\r` and `\n` and handles `export`, quotes and `:`. With `-f` given, `COMPOSE_FILE` is unused (U, the engine side). |
| S3 | PARTLY | C: `harden.go:54-90` overrides keys with fixed names, and `local.go:36` `commit` now goes through `checkedRun`. Filters are residual (b). B1 is a gap in the same class. |
| N1 | FIXED | C: `fsx/openin.go:38-63` does Lstat, then an `O_NONBLOCK` open, then fstat plus `SameFile`. A FIFO, device or link swapped in is refused. A hard link gains nothing. Tests pass. |
| N2 | FIXED (code) | U on a host where `/home` is a link. |
| N3 | FIXED, one doubt | C: `mountsource.go:53-150` refuses unknown words and keys. `-v ./x:/y` counts as "not a host path" (`:115`). U: podman and newer docker accept `./` relative binds. The input is host-set, so low severity. |
| N4 | FIXED | C: `dockerfile.go` cleans up with a `defer` and `os.Remove`. |
| N5 | FIXED | C: newlines are escaped (`display.go`). |

**New, should fix (oversize, C):** `readPinned` passes no limit (`pin.go:491-492`), and `readUpTo` then calls `io.ReadAll` (`:521-523`). This read is used for every compose file, the `.env`, every included or `env_file` file (`pin.go:310,325,350`) and `lastlaunch.go:170`. A container can plant a sparse 100 GiB `compose.yml` and push the host's `ccy-teams` into an out-of-memory kill. That breaks restore and can disturb other host processes. The 1 MiB cap from `1d68a6e05` covers only `checkoutfile.go:57`. `fsx.ReadRegularIn` (used by `allowedhosts.go:102` and `release/app.go:220`) has no cap either. Fix: make `readPinned` use `MaxFileBytes`, and give `ReadRegularIn` a limit.

## 2. Residuals

**(a) Compose YAML read race: must fix, or the owner signs it off with this threat model in view.**
- Between `compose-files` exiting and the engine opening the file, the launcher runs `mapfile` and the engine starts; podman-compose is a Python start. That leaves a window of milliseconds to hundreds of milliseconds.
- A container that keeps swapping two versions of `compose.yml` by rename wins a fair share of tries. It gets 3 tries per launch, and launches repeat.
- Payload: any bind or privileged service. Under docker that is root. Under rootless podman it is the user's whole home.
- C: I found no rule that one checkout has only one live container (grep only), and a compose service from a partly failed try can itself mount the checkout read-write.
- Cheapest sound fix: `ComposeRead` already parses every key that holds a path. Have it write a private copy with each relative path made absolute (volume sources, `build.context`, `env_file`, `configs`/`secrets` `file`, `include`, `extends.file`). Pass `-f <copy>` and `-p <current project name>`, since the project name otherwise comes from the copy's directory.
- U: I could not run either engine; neither is installed here.

**(b) Filter drivers: acceptable, with reason, once B1 is fixed.**
- C: three host code paths reach status, add, commit or merge. checkoutgate (this checkout, through `run.bash`), ccc (`~/CCC`, after its own session) and watchlist (`watchlist/app.go:384,404`).
- checkoutgate: `run.bash` already runs playbooks written by the container in this same checkout, as root. A filter race gives nothing more.
- ccc: the race needs a second, concurrent ccc session on `~/CCC`. The check holds against the session that just ended.
- watchlist: U whether it ever runs on the host; I found no play that installs it.
- sessions, ccy-teams and `git-prompt-fetch` use only fetch and read verbs, which reach no filter (C, from the gitx callers).

## 3. New surface

- `compose-files`: C. It takes only fixed argument words, an absolute private directory, and a directory that `privateDir` confirms (Lstat, 0700). Words are NUL-separated, the names come from fixed lists, and on refusal nothing is written.
- fsx helpers: sound, apart from having no size cap.
- Private `.env` copy: 0600, written atomically. U: whether docker compose or podman-compose still also load `<project>/.env` when `--env-file` is given.

## 4. Rules

- C: `go test ./rules/ -run 'RootReadBlocks|GitHarden|CheckoutConfigPin|CheckoutPathSeam'` passes. All four are registered (`table.go:532`).
- C: the checkoutpin, gitx and fsx tests pass.
- I did not re-run `semgrep --test`. The fixture (`bash-conventions.bash:954-970`) has ruleid and ok cases.

What the rules miss:
- `ccy-compose-files-unpinned` excuses any line containing `"${pinned[@]}"`, even when `compose-files` never ran. It cannot see residual (a).
- `project_root_read_blocks` misses unbounded reads, and a plain `os.Open` or `os.ReadFile` of a checkout path.
- `project_git_unhardened` covers how git is invoked and which keys run programs. It cannot see `core.worktree` or gitfile redirection (B1).
- `project_checkout_config_pin` and `project_checkout_path_seam` are back at full reach (C, per the fixtures and tests). They still miss a path held in a field, and anything outside `.claude/ccy`.

## Gates

`qa-all` and `plan-qa --sweep` were not run (sub-agent rule). I changed no files. The B1 probe used a temporary directory in `/tmp`, which I removed.