# Second conformance review: git in a directory a play did not check (issue #792)

The reviewer's report on `8b80949f6`, as returned. One identifier of a local guard is left out, marked `[…]`.

**Verdict: does not conform.**

**Refusal.** […] blocked my run of the red export's own gate, because I redirected its output to `/tmp`, also against your
"write no file". I stopped that line and did not retry, so **red at 44e3d2a67 through its own gate is unverified**.

**Reproduced**, with the final export's gate:

- `--root` red tree: exit 1, 8 findings of the rule (not a substitute for the red run).
- `--root` ec6f3e19b: exit 1, 18 of the rule (22 in all); the record's 4+4+9+1 split matches.
- Green: exit 0; the rule is among 40 loaded checks.
- `go test` of `gitdirectory`, and of `ansible` filtered to PlayGit and Installer: exit 0.
- Sampled export files match their commits.

**First review:** 2 and 8 resolved. 1: count given, see 8. 3: listed forms have fixtures, but see 2 and 6. 4: partly (1). 5:
partly (10). 6: bullet fixed (9). 7: not resolved (7).

**Findings.** Code behaviour is from reading it; the shell examples are unproven as fixtures.

01. WORK (3.3B): `git_here() { cd /tmp; git "$@"; }; git_here status` passes: `git "$@"` counts as handed on and the call as
    "here". So does `cd /tmp; git_here status`. Resolve: no hand-on excuse in a here-function that moves; judge or name a
    caller's `cd`.
02. WORK (3.1), misses in forms QA.md says are read:
    - `sudo -Hu "$u" git pull` (also `-iu`): the user is taken as the command. 1ca788d80 caught it, so this is a regression.
    - `bash -euo pipefail -c 'git pull'`: option reading stops at `pipefail`.
03. WORK (3.1), new miss: `git ls-remote --sort=version:refname origin` is clean because a word holds `:`.
04. WORK (upper bound), false reports QA.md does not allow for:
    - `for d in a; do export GIT_CEILING_DIRECTORIES=/x; git log; done` (also `while`, `case`).
    - `export GIT_DIR=/x; bash -c 'git log'`.
    - `grep git -C 2 f`.
05. WORK (3.1): in the check task itself, `git -C /x push; git -C /x rev-parse --show-prefix` with the right `failed_when`
    passes, though the push runs first.
06. WORK/RECORD: `a(){ git clone u "$dir"; }; b(){ git -C "$dir" log; }` passes, as any other function's clone clears the name.
    QA.md says "made before it".
    - Also unnamed: `git -C /x -C sub` is judged as `sub`; `"$git_bin" -C "$d" log`, `su u -c 'git pull'` and `eval` are not
      seen.
07. WORK (3.1): the second search technique found new things and no third ran. The record offers the rule's own run instead,
    which 3.1 excludes: "The [Rule] itself is never one of the techniques". Run a third.
08. WORK (s4): 11 known places under `files/` await the owner, yet the rule would merge without that scope. s4 says to leave it
    "unmerged rather than merged in a weakened form". The class was also reworded to "written in a play". Get the owner's
    answer first.
09. RECORD (s4, 3.4): referral 2 gives no fixed or remaining count, and says "one such program" while also naming two helpers
    and the health units' programs.
10. RECORD:
    - The record first appears in 1ca788d80, after the fixes. Nothing shows the Scope decision preceded the sweep, or says the
      class sentence changed.
    - QA.md says files templated or copied from `files/` are not read, but shell includes with `src` are read.
    - "In no play", of the four `files/` places, is unclear and unshown.

The clause 3.3 and section 4 quotations in the record are verbatim; 13 unsure rows is right.

**Programs run:** bash, git (log, show, diff, rev-parse, hash-object, grep, ls-files), cat, ls, awk, grep, wc, echo, timeout,
`qa-ansible.bash` (three runs and `--help`), `go test`, Read. I wrote no file myself; the gate writes its own JSON under `/tmp`.

**Not checked:** the red run above; my examples as fixtures; "98 files, 11 places"; `qa-changed` and CI routing; the alias
suite; lint and full QA.

**PRIVATE:** none. A narrow search of `playbooks/`, `tasks/`, `vars/` and `fedora-install/` for the forms in 1-3 and 6 found no
live instance.
