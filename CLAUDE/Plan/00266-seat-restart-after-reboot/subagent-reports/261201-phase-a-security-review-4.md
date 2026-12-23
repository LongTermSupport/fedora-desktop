**Verdict: FIX-BEFORE-SHIP.** The pins close review 3's B1 as reported. On real git, though, two forms of the same redirect class still send the host's `add`/`commit` into another repository, with no race needed. Everything else holds, with one gap in the compose race and one in the size caps.

C = checked (command or code read), U = unchecked.

## Blocking

**B1′. A `.git` *directory* can still redirect writes, past both pins** (`gitx/repo.go:112-113`). `repoAt` accepts any `.git` directory and never looks inside it. On git 2.47.3, C, with exactly `command()`'s environment (`GIT_DIR=<ck>/.git/.`, `GIT_WORK_TREE`, `core.worktree`, `core.bare=false`):
- A `commondir` file in `.git`, absolute or **relative** (`../../victim/.git`), made `add --all` and `commit` land on the victim repository's branch. The victim got commits `4ee5250` and `c904c06`, carrying the checkout's files.
- With `GIT_COMMON_DIR` also pinned, the commondir file stopped working (the victim was untouched). C.
- **`.git/refs` and `.git/objects` as symlinks to another repository's** still committed into it (`b3aee8f`), with all three variables pinned. C.
- **Who reaches this:** on this branch, `ccc` `snapshot` runs `Dirty` and `CommitAll` on a `.git` the session wrote (`ccc/app.go:178-182`). I found no reference to #452 in `internal/ccc`, so the "ccc refuses until #452" make-safe is not on this branch (C, grep only). A container can therefore write a commit onto any branch of any host repository it can name relatively, and `HEAD` is its own choice. That includes this checkout, whose branches feed `run.bash`.
- watchlist's `FastForwardToOriginHead` (`clone.go:31`, a merge) on such a `.git` would check out *another repository's tree* into the work tree, which is a secret read. U: whether watchlist ever runs on a directory a container writes.
- **Fix:**
  - Add `GIT_COMMON_DIR=<gitDir>` to the plain-directory pin.
  - In `repoAt`, refuse a plain `.git` that holds a `commondir`, `objects/info/alternates` or `info/alternates`.
  - Refuse a link at `.git/{refs,objects,HEAD,packed-refs,index,logs,info}` and anywhere under `refs/`.
  - Extend `project_git_unhardened`'s `gitPins` (`qa/rules/githarden.go:85`) to require `GIT_COMMON_DIR`.
  - Add real-git tests for the commondir and symlinked-refs cases.

## 1. Review-3 items

| Item | Status | Evidence |
|---|---|---|
| B1 | PARTLY | C: `core.worktree` (in any scope, include/includeIf too, since the env outranks it), `core.bare`, a gitfile, and a `.git` link are closed (`harden.go:120-140`, `repo.go:104-171`). The linked-worktree proof checks the back link and commondir by `SameFile`. Inherited `GIT_*` repository variables are unset (`harden.go:113,138`). safe.directory: a root-owned checkout fails closed (U, not run). Bypassed by B1′. |
| Bounded reads | FIXED in checkoutpin/fsx | C: `fsx.ReadUpTo` reads at most limit+1 bytes and refuses a negative bound (`openin.go:94-106`). `OpenRegularIn` refuses a FIFO or device. A zero-size /proc-style file is bounded anyway. The sparse 1 TiB tests pass. **Missed in the same class, C:** `fetchage/fetchage.go:70,121,136` reads `.git/config`, a gitfile and `commondir` with plain `os.ReadFile`. `git-fetch-age` runs in the host prompt in any checkout, so a FIFO hangs the prompt and a sparse file pushes it to OOM. The rule cannot see it (below). |
| (a) compose YAML race | PARTLY | C: the engine reads only the private copy (`composeargs.go:54-58,115`). The copy is re-parsed by `composeUses` and must have no relative path that has to be link-free and no file read from the checkout (`composecopy.go:154-170`). The tree is 0700, written with `O_EXCL` and rebuilt on each try. **Left, C (code; engines U):** a bind source is still handed by path, and K7 (`pin.go:44-46`) admits that a link made between the check and the bind is not refused. A live container can swap `./data` for a link to `../../.ssh` in the same window, and the payload is the same as review 3's: under rootless podman, the user's home. This needs the owner's sign-off, or a refusal to start while another container of the checkout is running. |
| ./x mounts | FIXED | C: `mountsource.go` refuses `./`, `../`, `.`, `~/` and `$HOME/` sources, and a relative `--mount` src. The tests pass. |

**Other compose path keys, C on code:**
- `x-*` is not walked, but it is part of the hashed, approved bytes, so it is no bypass of the pin.
- `configs`/`secrets` with `external` have no file. `additional_contexts`, `ssh` and `extends` are rewritten.
- `devices` is allowed (`composerefs.go:44`) but is not in K7's link-free set. An approved device path inside the checkout could be re-linked. U whether either engine accepts a device path that is relative or inside the checkout.

**Copy directory, C:**
- It is `mktemp -d`, so 0700.
- It is `rm -rf`'d on success and on give-up (`network-management.bash:912-922`). There is no trap, so an interrupt leaves the `.env` copy in `/tmp`. Private to the user; nit.

## 2. Project name

Kept equal, C on code, engines U:
- `dir` is the realpath (`command.go:342-350`, `pin.go:141-158`), and the -f before this commit was `<realpath>/<name>`. The copy's directory is `filepath.Base(realpath)`, so the base name each engine normalises is identical.
- A first file in a subdirectory keeps its subdirectory name in the mirror.
- `name:` survives the `yaml.Node` round-trip.
- `COMPOSE_PROJECT_NAME` from the `.env` reached the engine through the same `--env-file` before and after.
- Two checkouts with the same base name collided before too; this is not new.
- U: whether docker's changed `working_dir`/`config_files` labels or env_file paths change the config hash and recreate the containers.

## 3. Rules

- C: `go test ./rules/ -run 'RootReadBlocks|GitHarden|CheckoutConfigPin|CheckoutPathSeam'` passes. Both changed analyzers are in `table.go:532`.
- C: `semgrep --test` on bash-conventions gives 19/19, and the `patterns` stage is in `qa-gates.tsv:45`.
- C: the `gitx` and `checkoutpin` package tests pass.
- Still missed:
  - `project_git_unhardened` does not require `GIT_COMMON_DIR` and cannot see repository content such as commondir or links (B1′).
  - `project_root_read_blocks` judges only os.Root and fsx opens, so a plain `os.ReadFile` of a checkout path (fetchage) passes. Review 3 already listed this; it is unchanged.
  - `ccy-compose-files-unpinned` cannot see the bind-source race.

## 4. New or newly visible

- **Should fix, out of this diff but in the threat model:** bash-git-prompt runs plain git (`status` and friends) in the host shell in any checkout. None of gitx's hardening applies, so `core.fsmonitor` in a container-written `.git/config` would run on the host when the user `cd`s into it. C: `play-git-configure-and-tools.yml` sets no `GIT_CONFIG_*`. U: `gitstatus.sh` is not installed here to read. The only hardening I found for any git there covers `git-prompt-fetch`, the prompt's fetch.
- Nothing else introduced, C: `writeInTree` names come from the walk, which refuses paths outside the checkout, and `O_EXCL` is used into a fresh directory.

## Gates

`qa-all.bash` and `plan-qa --sweep` were not run (sub-agent rule). I changed no tracked file. The git probes ran in `untracked/scratch/qa4`, which I have deleted.