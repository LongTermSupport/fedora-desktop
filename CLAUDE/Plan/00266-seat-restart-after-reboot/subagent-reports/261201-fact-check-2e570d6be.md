# Fact check, PHASE-A-BUILT.md diff (HEAD 2e570d6be)

REFUTED first:
- R1 "the `gs`/`gd` aliases are git a person types": gs=git status, gd=git pull (play-git-configure-and-tools.yml:391-392). Both are typed aliases, but `gd` is `git pull`, not a diff. The claim reads as diff/status; wording is misleading, not the sweep.

| # | Claim | Verdict | Evidence |
|---|---|---|---|
| 1 | `internal/promptgit` over `gitx.PromptGit` | VERIFIED | src-go/internal/promptgit/promptgit.go; gitx/promptgit.go:42 |
| 2 | filter-refusing status, only the verbs used | VERIFIED | gitx/promptgit.go:17 |
| 3 | installed as /usr/local/libexec/git-prompt/git | VERIFIED | play-git-configure-and-tools.yml:293,303 |
| 4 | /var/local/git-prompt-hardened.bash sourced after gitprompt.sh, takes setGitPrompt's place, function-local PATH, `(git refused)` | VERIFIED | files/var/local/git-prompt-hardened.bash:18,31,48; AnsibleStyle.md:81-82 |
| 5 | test suite: planted core.fsmonitor red/green, .git link refused | VERIFIED | scripts/test-git-prompt-hardened.bash:85-87,111,116,123 |
| 6 | rule host-prompt-git-unhardened in qa-prompt-git.bash, deviation B71 in qa-changed | VERIFIED (B71 listed in src-go/qa/changed/testdata/deviations.json; gate in qa-gates.tsv:91) |
| 7 | red on HEAD's ~/.bashrc block and AnsibleStyle.md copy, both fixed | UNVERIFIABLE-HERE | both now source the hook; the earlier red state needs the prior commit run |
| 8 | git-fetch-age reads files only | VERIFIED | fetchage.go:7 |
| 9 | bash-git-prompt sources checkout's .bash-git-rc after a grep check; #454 | UNVERIFIABLE-HERE | no .bash-git-rc in repo; the code is in the external bash-git-prompt; #454 needs GitHub |
