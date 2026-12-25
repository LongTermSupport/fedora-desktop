# Fourth conformance review: git in a directory a play did not check (issue #792)

The reviewer's report on `5d8b7be45`, as returned. What a local guard matched in one command is left out, marked `[…]`.

**Verdict on `5d8b7be45`:** I found no new must-fix in what I checked. D stays open, so the branch must not merge yet.

**Refusal.** An awk command printing the QA.md section `play-git-directory-unchecked` was refused ([…]). I stopped that line:
**I read nothing of that section**, by any tool. The gate run batched with it did run.

**Reproduced**

- Gate on the worktree: exit 0, 40 checks, the rule listed.
- `--root` red: exit 1, 8 findings, all this rule. `--root` old: exit 1, 18, likewise.
- `go test` of both packages: ok (cached).

**Third review**

- **A resolved.** The verbs are added; fixtures hold `lfs pull` and init-then-log.
- **B resolved.** Fixtures hold both forms and the sudo and login-shell reverse.
- **C resolved.** A fixture holds `--sort version:refname origin`. I found no realistic new miss or false report.
- **E resolved in the record** (referral withdrawn, reason under "Outside the class"). I did not read the program.
- **F resolved.**
- **G:** the `--help` line now names the `files/` exclusion. QA.md's sentence and table row are **unverified** (refusal).

**D: the record is truthful.** It says the rule is unmerged until the owner answers; locally, the red commit is only on the
fix branch and its remote. The section 3.3 and 4 quotations are verbatim.

**Remarks** (all reasoning only, no test holds them)

1. WORK 3.1, new false report: `GIT_CEILING_DIRECTORIES=/x sudo -HE git -C "$d" log` (also `-EH`, or with the variable
   exported). Only the exact word `-E` counts as keeping it. It fails loudly and is uncommon; cheap to fix.
2. WORK 3.1, new misses, far: `GIT_DIR=/x bash -c 'sudo git log'`, `GIT_DIR=/x bash -c 'unset GIT_DIR; git pull'`,
   `GIT_DIR=/x env -i bash -c 'git log'`. The inner text is now skipped whole.
3. WORK 3.1, new, far: `note git -C "$d" init; git -C "$d" log` is clean if `note` only prints.
4. WORK 3.1, new, far: `pkgs=(git lfs)` is now reported; `run git -C 1 pull` is now unread.
5. WORK 3.1, not from this commit: `su "$u" -lc 'git pull'` is not read.
6. RECORD 3.6: "Two reviewers hold … The third calls" reads as three people. It means reviews two and three; the first does
   not say "unmerged".

**Programs run:** git (show, diff, branch), `qa-ansible.bash` (four runs), `go test`, awk, Read. I wrote no file myself; the
gate writes its JSON under `/tmp`.

**Not checked:** the QA.md section; whether red and old match their commits; the Python helper; the record's counts (98 files,
11 places, nine programs, 4242 files); whether the owner has been asked (issue #793); `qa-changed` and CI; lint and full QA.
