**Verdict: FIX-BEFORE-SHIP.** Ten of the twelve first-review findings are fixed and hold up. Findings 3 and 5 (compose) can still be bypassed in two ways, and the narrowing of `project_checkout_config_pin` needs the owner's ruling.

## 1. The twelve findings

| # | Status | Evidence (C = I checked it, U = unchecked) |
|---|---|---|
| 1 env.local bind | FIXED | C: `common.bash:573-577` binds a 0600 copy that `CopyOut` writes into `CONFIG_TEMP` (`mktemp -d`, `claude-yolo:2307`). A link at the name is refused (`checkoutfile.go:58-70`), a non-regular file is refused (`pin.go:475`), and `os.Root` blocks a parent directory that links out. A hard link gives nothing the container cannot already read. |
| 2 tmux `;` | FIXED | C: `tmuxccy.go:118` and `tmux-session.bash:47,481`. I sourced the library with a stub `tmux` and `x;` arrived as `x\;`. `test-ccy-tmux-targets.bash` gave 29/0 on real tmux 3.5a, with the injection words. An escaped word did not inject (`invalid option: @injected`). An inline `bash -c` copy of the escape did not escape for me, yet the library file did; I did not run down why. |
| 3 attended compose | PARTLY | C: the `Compose` method in `checkoutpin/command.go` now asks [y/N] and records only on yes. The bypass is in S1 below. |
| 4 mounts real path | FIXED (one residual) | C: `command.go:128` puts each resolved source in the digest, and `mountsource.go:73` refuses a source inside the checkout or another rw source. Residual is N2. |
| 5 compose digest | PARTLY | C: `pin.go:24-46` covers builds, env_file and configs, refuses links, and allows no variable but `${PWD}`. Bypasses in S1 and S2. |
| 6 .gitignore / dist | FIXED | C: `WriteFile` makes an exclusive temporary and renames it (`checkoutfile.go:73-106`), so a link or hard link at the name is replaced, never written through. |
| 7 Dockerfile | FIXED | C: `dockerfile.go:57-110` reads once, verifies, and writes a 0600 copy. The launcher hashes and builds that copy (`claude-yolo:2029,2045,2128`). Temp-dir leak in N4. |
| 8 Quick Launch | FIXED | C: `launchconfig.go:68-76,103-138`: unattended or no terminal is refused. Otherwise the choices are shown through `Shown` and `YesNo` defaults to no. |
| 9 approve compose | FIXED | C: the screen and the recorded digest come from the same `ComposeRead` (`command.go:271-280`). |
| 10 detector class | FIXED (gaps below) | C: all rules are registered in `table.go:532`, and the semgrep rules are in `bash-conventions.yml`, which the `patterns` gate runs (`qa-gates.tsv:45`). |
| 11 format chars | FIXED | C: `display.go:16-37` uses `IsPrint`. Residual is N5. |
| 12 `--` divergence | FIXED | C: `replaycheck.go:85`. |

## Should fix

**S1. Compose is checked, then the engine reads the files again by path.** `network-management.bash:913-922`
- The check verifies the digest, then `"$@" up -d` lets the engine re-read the files from the checkout. On failure it retries up to 3 times, 10 s apart, with no re-check.
- A live container of the same checkout can rewrite `compose.yml` inside that window. Under `--engine docker` the result runs as root.
- K7 (`pin.go:44-46`) documents this race. Finding 7 removed the same race for the Dockerfile by building a private copy; compose did not get that.
- Fix: verify again before each try, and pass `-f` for exactly the hashed files.
- U: whether seats of one team ever share a checkout while a restore is running.

**S2. The `.env` check for `COMPOSE_FILE` can be dodged by spelling.** `pin.go:329,464`
- C: the regex only matches an unquoted key at the start of a `\n` line; Go's `(?m)^` ignores a line that starts after a bare `\r`.
- U: python-dotenv (which I believe podman-compose uses) accepts `'COMPOSE_FILE'=x` and `\r` line ends. Either spelling would make `up -d` read files the digest never saw.
- Fix: parse the keys as dotenv does, or refuse any `COMPOSE_*` key. Explicit `-f` (S1) also closes this.

**S3. Host git checks the repo config, then runs git, which reads it again.** `gitx/harden.go:210-216`
- `checkedRun` reads the config, then starts git, which reads it again. A live container can add a `filter.*.clean` in between, so `status` or `add` runs it.
- C: the hardening list has no `gpg.program`, `gpg.ssh.program` or `log.showSignature`. `release.go:37,69` run `log` without the check. `local.go:36` already forces `commit.gpgsign=false`.
- U: whether `release-plan` ever runs on the host in a mounted checkout.

## Detector rules (all blocking; red/green proof taken from the fix reports, not re-run)

- **`project_pin_record_unconfirmed`:** misses a Confirm in an unrelated branch or one whose answer is ignored (documented).
- **`project_checkout_path_seam`:** misses a path held in a field or parameter, and anything outside `.claude/ccy` (compose files, `.env`).
- **`project_git_unhardened` / `ccy-host-git-unhardened`:** cover how git is invoked, not which config keys run a program (S3).
- **`project_tmux_command_word` / `tmux-command-word-unescaped`:** miss tmux run through a variable or a word escaped earlier (documented).
- **`ccy-host-checkout-path-by-name`:** excludes existence tests and relative names outside `.claude/ccy`.
- **`ccy-host-applies-checkout-config`:** keys on one `checkout-pin` line anywhere in the function, so it cannot see S1.
- Fixture counts (ruleid/ok) are 4/6, 6/8, 15/16 and 7/7, in rule order.

## 4. Rule narrowings (owner's decision)

- **`project_checkout_config_pin`, other packages' constants (816f46c0d):** this is a narrowing, not only a false-positive fix.
  - `checkoutpin.ReadFile(dir, checkoutpin.Mounts)` from another package reads a pinned file through the os.Root seam without `Verify`. After this change neither Go rule flags it.
  - C: there is no live instance. The one use is `inrepo.go:64` (an `Lstat` presence check).
  - Fix: exempt existence-only uses, or make `ReadFile` refuse the pinned names.
- **The `teamtest` exemption** (`checkoutpath.go:117-128`): this is a false-positive fix, but it is keyed on the function's signature.
  - Any function with a `testing.*` parameter is exempt, in any package.
  - C: no production code imports `teamtest`.
  - Fix: exempt by package instead.

## 3. New attack surface

- **F26 verbs:** these take REL relative to the checkout (`IsLocal`) and work through `os.Root`. `put` reads a host-chosen source. C.
- **`edit`:** runs on a copy in a `MkdirTemp` directory (0700), and writes back only when the editor exits 0. Running outside the checkout keeps `.dir-locals.el` and `.editorconfig` from applying. Modelines in the content still apply, as before. C.
- **Private copies:** files are 0600 inside 0700 `mktemp -d` directories with random names. C.
- **Approve verbs:** they need a terminal, and every line goes through `Shown`. C.

## Nits / low

- **N1.** Between the `Lstat` and the read in `readPinned` (`pin.go:468-478`), a container can swap in a FIFO. The read then blocks forever, hanging an unattended restore (no timeout). C.
- **N2.** In `HostProblems` (`mounts.go:150-168`), a resolved real path is compared with deny entries built from the unresolved `$HOME`. If `$HOME` sits under a link (`/home` linked to `/var/home`), the deny list stops matching. C (code), U (on any target host). `~/.local/share/dbus-1` (D-Bus service files that run programs on activation) is not denied.
- **N3.** `extraWritable` only reads the `-v SRC` and `--volume SRC` forms. C.
- **N4.** The `ccy-dockerfile-*` temp dir is removed only at `claude-yolo:2213`. The refusal exit and the empty-result path leak it. C.
- **N5.** `Shown` passes `\n`, so a compose include whose filename holds a newline can add fake lines to the `── name ──` header of the approval screen. C.

## 5. #445

Nothing here makes it worse. `edit` running away from the checkout is a small improvement.

## Gates

`go test ./internal/checkoutpin/` passes. `test-ccy-tmux-targets.bash` gave 29 passes and 0 failures. I did not run `qa-all` (sub-agent rule) or `plan-qa --sweep`.