**Verdict: FIX-BEFORE-SHIP.** Every fix that review 4 asked for is in place and holds. The new prompt git still runs a program the checkout names, through a submodule, with no race needed. Separately, the prompt's background fetch copies host repositories into the checkout.

Scope: `git diff d1d6fb08f 6a8b173e5 -- ':!CLAUDE/Plan' ':!docs'`. The threat is a container that writes a checkout (its `.git` and its compose files) and wants the host to run its code, or to read or mount host files into the container. P = proved on real git 2.47.3 under `untracked/scratch/r5/` (since deleted). C = checked by reading code. U = unchecked.

Counts: **2 blocking, 1 should-fix, 3 nits.**

## Blocking

**B1. A submodule's own filter runs under the prompt's hardened status.** Locations: `gitx/promptgit.go:51-52` and `:72-73`, and `bash-git-prompt gitstatus.sh:20-21,40` at the pinned commit. Status: P.

- **How the prompt reaches it:**

  - `promptVerb` accepts `status` with any subset of `promptStatusFlags`. `--ignore-submodules` is allowed but not required.
  - bash-git-prompt passes `--ignore-submodules` only when `GIT_PROMPT_IGNORE_SUBMODULES=1`. The default is 0, and the play does not set it (C: grep).
  - So the prompt's status recurses into every populated submodule. It does this by starting a child `git status` in the submodule's directory.

- **What the child escapes:**

  - git's `prepare_submodule_repo_env` drops `GIT_DIR`, `GIT_COMMON_DIR` and `GIT_WORK_TREE` for the child, but keeps `GIT_CONFIG_COUNT`/`KEY`/`VALUE`. So `core.fsmonitor` and `core.hooksPath` still apply in the child.
  - The child reads the submodule's own config, which `checked` never saw. That config comes from `sub/.git/config`, or from `.git/modules/<name>/config`, whose content the walk does not judge.
  - A `filter.<x>.clean` in that config therefore runs.

- **Attack:** the checkout gets:

  - an index gitlink `160000 <sha> sub`;
  - `sub/.git` with `filter.x.clean = <payload>`;
  - `sub/.gitattributes` holding `* filter=x`;
  - one stat-dirty tracked file in `sub`.

  The owner `cd`s into the checkout on the host, and the prompt draws.

- **Proof (P):**

  - Setup: the outer repository pinned exactly as `command()` pins it (`GIT_DIR=…/.git/.`, `GIT_COMMON_DIR`, `GIT_WORK_TREE`), with `core.fsmonitor`, `core.hooksPath`, `submodule.recurse=false`, `status.submoduleSummary=false` and `core.worktree` in the command scope.
  - `git --no-optional-locks status --porcelain --branch --untracked-files=normal` created the payload's marker file.
  - `git config --list --show-scope --includes` on the outer repository showed no filter, so `checked` passes it.
  - `--ignore-submodules` (all) stopped it, and so did `=dirty`. `--ignore-submodules=untracked` did not stop it (P).
  - gitx's own `status` calls (`local.go:34`, `upstream.go:31`) pass `=dirty`, so they are not affected (C).

- **Fix:**

  - `PromptGit` should refuse, or rewrite, a `status` without `--ignore-submodules` or `--ignore-submodules=all|dirty`.
  - Set `GIT_PROMPT_IGNORE_SUBMODULES=1` in the `.bashrc` block, so the prompt still shows a status.
  - Add a real-git test for the submodule filter.

- **Defence Before Fix:** extend `project_git_unhardened` so that every gitx `status` carries `--ignore-submodules=dirty|all`. The class is a verb that starts a child git in a repository that is neither pinned nor checked. Sweep the other verbs for submodule recursion: `fetch` is closed by `fetch.recurseSubmodules=false`. `add`, `commit` and `merge` should be confirmed (U).

**B2. The prompt's fetch takes its URL from the checkout, so a container can make the host copy any repository it can reach into the checkout.** Locations: `gitx/promptfetch.go:25-36`, `harden.go:74` (`protocol.file.allow=always`), and `programKey` (`harden.go:172-194`), which does not treat `remote.*.url`, `remote.*.pushurl` or `url.*.insteadOf` as dangerous.

This code is older than this diff. It sits inside the threat model, and the new hook still starts it every few minutes (`git-prompt-hardened.bash:23`, from bash-git-prompt's `FETCH_REMOTE_STATUS`, which defaults to on).

- **Local path (P):** the checkout sets `remote.origin.url=/path/to/a/host/repo` and `remote.origin.fetch=+refs/*:refs/remotes/origin/*`.
  - Test: the fetch exactly as `FetchUnattended` builds it (pinned, command-scope hardening, credential helpers reset, `--upload-pack=git-upload-pack`).
  - Result: exit 0. Afterwards `git show refs/remotes/origin/heads/master:s.txt` in the checkout printed the host repository's file.
  - So any git repository or bundle the owner can read lands in objects the container reads.
- **Credentialed remote (U, by code):** `checked` keeps the host's credential helpers (`hostHelpers`), and ssh uses the owner's keys and agent.
  - So `https://github.com/<org>/<private>` or `git@github.com:<org>/<private>.git` fetches any private repository the host's accounts can read, including accounts the container holds no token for.
  - `FetchAll` and `FetchUpstream` (`clone.go:22`, `upstream.go:83`) have the same shape. U: whether either one runs on a container-written checkout.
- **Fix:** the owner has to decide the policy. Options:
  - Refuse a repository-scope `remote.*.url` or `url.*.insteadOf` that is a local path or `file://`. For the fetch verbs, set `protocol.file.allow=never`.
  - For the unattended prompt fetch, drop the host credential helpers, or allow only the URLs that the host's own scopes name.

## Should fix

**S1. The walk is the prompt's cost, every draw** (`repo.go:63-66,96`, C, timing U).

- `linkFreeGitDir` walks up to 500,000 entries on each `within`.
- One prompt draw makes about six prompt-git calls: the hook's `rev-parse`, `--show-toplevel`, `status`, `--git-dir`, `--git-path` and `remote`. Each one walks again, and the `status` call reads the config as well.
- So a container can fill `.git` to just under the cap, and every prompt in that directory then stats about 3 million entries.
- Fix: a much lower cap for the prompt; for example, refuse loose objects past N and tell the owner to run `git gc`. Or walk once per draw.

## Nits

- **N1.** The CDI check that `devices` skips is wider than CDI's grammar (`checkoutpin/composerefs.go:207`). Any relative entry that contains `=` (for example `a=b/../x`) is skipped rather than refused. The approved hash limits this. U: whether podman or docker resolve such a device as a path. Fix: match the CDI qualified-name grammar (`vendor/class=name`), and refuse everything else that is not absolute.
- **N2.** bash-git-prompt puts `remote.origin.url` into PS1 without escaping when `GIT_PROMPT_WITH_USERNAME_AND_REPO=1` (`gitprompt.sh:636-646`). PS1 expands `$(…)` (promptvars is on), and `promptgit` allows `config --get remote.origin.url`. This is off by default and the play does not set it (C). It is worth a comment in the hook, so nobody turns it on. Branch and tag names are safe: they go in as `\${GIT_BRANCH}`, and refnames forbid spaces and control characters (C).
- **N3.** The hardening exists only because the hook replaces `setGitPrompt` by name. If gitprompt.sh is re-sourced on its own in a live shell, without the hook after it, the plain call comes back. Only the owner can do that, so it is not reachable from the container.

## Earlier findings

| Item                                      | Holds?                    | Evidence                                                                                                                                                                                                                                |
| ----------------------------------------- | ------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| R4 B1′ commondir (absolute or relative)   | YES                       | C: `GIT_COMMON_DIR` is pinned (`harden.go:139`). A top-level `commondir` is refused (`repo.go:71,112`). The linked-worktree commondir is proved by `SameFile` and then overridden by the env.                                           |
| R4 B1′ refs/objects/HEAD links            | YES, accepted TOCTOU left | C: `linkFreeGitDir` refuses any entry in the common directory that is not a directory or regular file, and a linked worktree's git dir sits inside it. The walk root is a directory found by `Lstat`, or a path through `EvalSymlinks`. |
| R4 B1′ alternates                         | YES                       | C: `objects/info/alternates` and `http-alternates` are refused, and `GIT_ALTERNATE_OBJECT_DIRECTORIES` is unset.                                                                                                                        |
| R4 B1′ rule                               | YES                       | C: `gitPins` now includes `GIT_COMMON_DIR` (`qa/rules/githarden.go:94`).                                                                                                                                                                |
| R4 ccc not refusing                       | YES                       | C: `run` returns before `parseArgs` while `enabled` is false. `enabled` is unexported, and `cmd/ccc` is the only importer. `main` reads only `/proc/meminfo` and the user entry before `Run`.                                           |
| R4 fetchage plain reads                   | YES                       | C: the config, gitfile and commondir are read with `fsx.ReadRegularIn` under `os.OpenRoot` and a bound. Opening the root follows a `.git` link, but only to read a mark.                                                                |
| R4 devices not link-free                  | YES                       | C: they are now added to the bind set. See N1.                                                                                                                                                                                          |
| R4 .env copy left on interrupt            | YES                       | C: the copy goes into `CONFIG_TEMP` (`claude-yolo:2307`), and `${CONFIG_TEMP:?}` fails fast.                                                                                                                                            |
| R4 §4 prompt runs plain git               | PARTLY                    | C/P: fsmonitor, pager, hooks and the outer repository's filters are closed. Bypassed by B1.                                                                                                                                             |
| K7, #453, link inside .git after the walk | Accepted, not made worse  | C.                                                                                                                                                                                                                                      |
| R3 bounded reads, ./x mounts              | YES                       | Unchanged by this diff.                                                                                                                                                                                                                 |

## Gates

No Go build or test was run, as the brief asked. The only tracked file changed is this report.
