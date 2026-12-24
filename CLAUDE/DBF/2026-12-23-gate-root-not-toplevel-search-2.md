# Independent search 2: git asked about a directory not checked to be a work tree's top (#752)

## The class searched

A gate, test suite or script that judges or changes a checkout asks git about a directory
without first checking that the directory is the top level of the work tree git finds there.
In a copy lying inside another checkout, git answers for the outer repository.

Forms expected before searching: git with -C on a variable; a cd to the script's parent then
plain git; git in the inherited working directory; rev-parse --show-toplevel used to DERIVE a
root (a walk up, not a check); --git-dir or --is-inside-work-tree used as if it proved a top;
Go Dir fields, -C and wrapper methods; Python cwd, -C and helper functions; workflow run steps.

Accepted as a check: checked_top, gittree.Open, a comparison with --show-toplevel,
--show-prefix required empty (affected_plays.checkout_files), and an explicit GIT_DIR or
--git-dir naming the directory's own .git, which cannot walk up.

## Disclosure

The dispatch held no rule or pattern. No rule or detector directory was opened and no detector
was run. Seen in passing: the branch's commit subjects (session context), a rule identifier in
a comment of gittree.go (a file named as a check to use), rule file names in search hits of
scripts/qa-routing.tsv, and Python file names under .semgrep/ in a file listing.

## Coverage

| Area | Files in area | How covered |
| --- | --- | --- |
| 1. Go tests, both modules | 687 | text search over all; matches read |
| 2. Go non-test | 518 | text search over all; git wrappers and callers read |
| 3. Python | 443 (tests 217, helpers 140, Plan 70, scripts and handlers 16) | text search; callers traced; plus callback_plugins |
| 4. Shell by extension | scripts 184, Plan 347, files 53, fedora-install and .claude 17 | text search; also run.bash and extensionless hooks and tools |
| 5. .github workflows and actions | 8 | text search |

Counts are files in the area, not files read line by line. Vendor and testdata were left out.

## In class

65 sites (one per file, or per function in run.bash): 19 outside CLAUDE/Plan/, of which 2
are unsure, and 46 under CLAUDE/Plan/.

Technique: T = found by text search; R = needed reading to decide or to find.
"Up N" means a directory N levels above the test's or script's own.

### Go tests (6), none with a check

| Site | Question | Directory | Why in class | By |
| --- | --- | --- | --- | --- |
| src-go/internal/checkoutguards/staticunits_test.go:51 | -C abs ls-files -z | up 3 | judges the listed files; safe.directory is no top check | T |
| src-go/qa/bashlimits/trees_test.go:28 | ls-files -z --cached | up 3, made absolute | judges which bash files are excluded | T |
| src-go/qa/changed/realtree_test.go:527 (publishedUnder) | ls-files --cached --others on a subdirectory | real root from callers | callers: realtree 420, 512, 719, 798, 861; rulegate 235; walkers 111, 184, 238 | T, R |
| src-go/qa/ghscopes/trees_test.go:69 | ls-files -z --cached | up 3, made absolute | judges the excluded set | T |
| src-go/qa/pushgate/pushgate_test.go:630 | ls-files -z | up 3, made absolute | judges the watch commands in tracked files | T |
| src-go/qa/internal/qalock/qalock_test.go:496 | rev-parse --show-toplevel, then the lock path | os.Getwd() | derives the top, so it passes for the outer repository and judges its common dir | R |

### Go non-test (1)

| Site | Question | Directory | Why in class | By |
| --- | --- | --- | --- | --- |
| src-go/cmd/release-plan/main.go:26-42, asking at internal/release/app.go:210 and release.go:102,127,168,199 | tags, log, file at ref, remote branch | os.Getwd() | decides and prepares a release from whatever tree git finds (in release.yml the checkout is a top) | T, R |

### Python (12)

| Site | Question | Directory | Why in class | By |
| --- | --- | --- | --- | --- |
| tests/helpers/test_path_run_bootstrap.py:33 | -C ROOT ls-files | script's parents | judges the listed helpers | T |
| tests/helpers/play_ledger/test_retired_history.py:75 | rev-parse --is-shallow-repository, log | cwd=REPO_ROOT | judges the retired-plays map against another history | T |
| tests/helpers/self_update/test_listed_past_git_rule.py:59 | ls-files | REPO_ROOT | called at :153 with no guarded call before it | T, R |
| tests/helpers/self_update/test_vaulting_plays.py:39 | ls-files of playbooks and tasks | REPO | judges the plays listed | T |
| callback_plugins/play_ledger.py:141,142,205, through helpers/play_ledger/repo.py:39 | rev-parse HEAD, status | the checkout holding the plugin | records the outer commit and dirty set as this run's | R |
| helpers/play_ledger/check_freshness.py:128, through git_history.py:41 | fetch | script's parents | changes the outer repository's refs before any guarded call | R |
| .claude/hooks/handlers/session_start/hooks_path.py:37 | config --get core.hooksPath | CLAUDE_PROJECT_DIR or script's parents | judges this checkout's hooks by the outer config | T |
| CLAUDE/Plan/00192-bash-line-in-the-sand-go-for-tooling/golden-capture/capture.py:181,185 | -C REPO show | script-relative | writes golden files from the outer history | T |
| CLAUDE/Plan/00192-bash-line-in-the-sand-go-for-tooling/qa-changed-golden/capture.py:353,363 | show, rev-parse | REPO | same | T |
| CLAUDE/Plan/00192-bash-line-in-the-sand-go-for-tooling/qa-all-golden/capture.py:309,324 | show, rev-parse | REPO | same | T |
| CLAUDE/Plan/00192-bash-line-in-the-sand-go-for-tooling/reclaim-parity/parity.py:57 | -C ROOT show | script-relative | compares against the outer history | T |
| CLAUDE/Plan/00201-ccy-teams-many-teams-per-session-descriptions-and-a-picker/sweep_red_at.py:15,24 | ls-tree, show | inherited cwd | judges whichever tree the caller stands in | T |

### Shell outside Plan (5)

| Site | Question | Directory | Why in class | By | Confidence |
| --- | --- | --- | --- | --- | --- |
| scripts/check-pinned-versions.bash:72 | rev-parse --show-toplevel | inherited cwd; derives the root | judges the pins of whatever tree the caller is in; scripts/test-check-pinned-versions.bash runs it in the inherited cwd | T, R | sure |
| scripts/release.bash:158-297 | status, branch, fetch, commit, tag, push | cd to script's parent (:34) | changes the outer repository | T, R | sure |
| scripts/mark-branches-superseded.bash:295-296 | rev-parse --git-dir, then cd to --show-toplevel | inherited cwd | --git-dir proves only that some repository encloses it; then fetches and pushes | T, R | sure |
| run.bash:817-849 (fd_checkout), with :1342 and :3500 | status, remote set-url, checkout, pull | the fedora-desktop clone under HOME, or a cache clone | only the directory's existence is tested: a plain directory inside another tree is changed as that tree | R | unsure (needs an enclosing repository under HOME) |
| run.bash:1772-1788 (create_github_issue) | rev-parse --git-dir, branch, HEAD | cwd | reports another repository's commit into an issue | R | unsure |

### Plan shell (41), none with a check

Numbers below are plan folder numbers under CLAUDE/Plan/ (some are in Completed/ or
Cancelled/).

Root DERIVED by rev-parse --show-toplevel, so a copy resolves to the outer root (22 files, T):

- from the script's own directory: 00055/acceptance.bash:138, 00055/deploy.bash:16,
  00063/acceptance.bash:20, 00076/acceptance.bash:50, 00076/deploy.bash:86,
  00077/acceptance.bash:84, 00081/acceptance.bash:96, 00082/acceptance.bash:22,
  00083/triage.bash:45 (then ls-files and grep), 00097/acceptance.bash:105,146,
  00097/triage.bash:123, 00099/acceptance.bash:78
- from the caller's cwd: 00057/deploy.bash:19, 00058/deploy.bash:18,
  00061/acceptance.bash:24, 00075/deploy.bash:81, 00094/deploy.bash:41,
  00100/deploy.bash:61, 00100/triage.bash:296, 00101/acceptance.bash:73,
  00101/deploy.bash:88, 00203/_acceptance-m6.inc.bash:174

Root found without git (PLAN_REPO_ROOT, a walk for a marker file, or an argument), then
git -C on it (18 files, T to find, R for how the root is made):

- 00109/acceptance.bash:893,899 (remote url, ls-remote)
- 00124/probe-chrome.bash:301,302; 00125/probe-qa-verdicts.bash:82,103,104
- 00142/reproduce-pipx-uv.bash:150; 00157/triage.bash:180,182
- 00161/_acceptance-steps.inc.bash:121-147,540; 00161/_acceptance-u20.inc.bash:391,392,703
- 00169/triage-probe.bash:53,56; 00171/acceptance.bash:117
- 00194/_acceptance-goodbye.inc.bash:303
- 00201/_acceptance-consent.inc.bash:141; 00201/_acceptance-m7.inc.bash:376
- 00203/_acceptance-m3.inc.bash:233; 00203/_acceptance-m4.inc.bash:183
  (00203/_acceptance-m6.inc.bash:209 is in the file counted above)
- 00228/acceptance.bash:78,79
- 00262/measure-qa-changed.bash:72,89 (adds a worktree, so changes the repository)
- 00265/r79-private-names.bash:64; 00276/_lightning-local-build.inc.bash:325

Daemon-owned (1): CLAUDE/Plan/mkplan.bash:788,1066,1164 derives repo_root by
--show-toplevel from the plan directory, then writes the counter and fetches.

## Outside the class

| Sites | Why the hazard cannot arise, or why not counted |
| --- | --- |
| qa-gitleaks.bash, qa-ccy-version-bump.bash, qa-ccy-merge-commits.bash | checked_top |
| scripts/test-secret-scan.bash:601, test-ccy-container-version-hook.bash:551 | checked_top |
| scripts/git-hooks/lib/secret-scan.bash:243 | compares with --show-toplevel |
| scripts/git-hooks/ pre-commit, commit-msg, pre-push and the other libs | git runs a hook for its own repository at the top; a hand run in a copy was not counted (unsure) |
| Other scripts/qa- wrappers, branch-delete-list.bash, plan-drift.bash | thin wrappers with no git of their own |
| gittree.Open users in src-go/qa (bash, bashlimits, branchdelete, branchhygiene, ccyversionbase, changed, ciscope, discovery, ghscopes, hookhandlers, plandrift, privatenames, nestedscratch, pushgate, qalock, qaverdict, unsigned, untrackedaudit, the gate commands) | checked at open |
| src-go/cmd/checkout-gate | internal/checkoutgate isTopLevel |
| internal/watchlist | requires the clone's own .git |
| internal/vmtest, internal/toolrange | ask about a URL, not a directory |
| internal/disktriage, bus/seat, promptgit, promptfetch | act on discovered repositories or the user's project from the cwd, where walking up is the intent |
| Go tests on temporary repositories or fake runners (including the toplevel_test.go files, qa-push-gate, golden, collect, vmtest-manifest) | the test made the top |
| Go tests running gates on the real root (discovery realtree, rulegate session, qa-push-gate with Cwd up 4) | the gate opens the tree itself |
| Python reaching git only through checkout_files: the tests test_affected_plays, coupled_pins, dropped_input, helper_reach, program_read, input_tree; the helpers affected_plays, coupled_pins, self-update decide | --show-prefix must be empty |
| changed_plays.judge and its tests (changed_since, main_order_at, text_at) | _unrecorded calls candidate_plays before any verdict is returned (unsure: the guard is transitive and its order incidental) |
| Python tests with their own temporary repositories; github_signing scratch init | the test made the top |
| hidden_git_mutation.py:259 | asks whether one script is committed; an outer "not committed" blocks |
| pingbus, agent_bus/checkout.py, cc-teams.bash, ccy lib/ reads, docker-in-lxc, _bash-history-rank, the git prompt | the subject is the user's project from the cwd |
| lib/common.bash check_dockerfile_gitignored | explicit --git-dir of the cwd's own .git |
| 00270/_extract-steps.inc.bash src_git | explicit GIT_DIR |
| fedora-desktop-self-update, self-update update.py and cycle.py, the 00137 clone | a fixed system path the program cloned itself, with no enclosing repository |
| pyenv/install_pyenv_versions.py | requires the root's own .git |
| VM guest acceptance scripts | a disposable guest's own clone under HOME |
| Plan scripts on scratch repositories, own mirrors or a downloaded source (00081, 00139, 00169 acceptance, 00183, 00254, 00276 mirror) | the script made the repository |
| .claude/provision.sh:559-565 | compares the top level. init.sh and provision.sh are daemon-owned; provision.sh:1631,1636 asks about the project path unchecked and was left uncounted |
| Workflows and the composite action | run in the runner's actions/checkout directory, a top with nothing enclosing it |

## What each technique found

Text search alone: the literal git calls, and so most of the tables. Reading could not have
covered areas of this size.

Reading alone:

- the ledger callback's two unchecked questions (no "git" word at the call site);
- the freshness fetch that runs before any guarded call;
- that checkout_files and changed_plays.judge guard many apparent hits, moving them out;
- that --git-dir tests and --show-toplevel derivations are not top checks;
- that run.bash tests only that the directory exists before changing a clone;
- the nine callers behind the one publishedUnder site.

## Searches run

- git grep for git verbs, git -C and git -c forms over scripts, run.bash, files,
  fedora-install, .claude, Plan and .github; the word git and _git over scripts;
- users of checked_top and show-toplevel, and who runs the git hooks;
- Python: "git" argument lists, def git and _git calls, REPO_ROOT passed to helpers, cwd;
- Go tests: real process runners, relative root derivations and filepath.Abs, git arguments;
- Go code: "git" literals, gitx and hostgit importers, wrapper method calls, gittree.Open users.

## Limits

- A read guard refused several compound or loose searches; they were redone as smaller
  git grep calls over named paths.
- Saturation is weaker for the Plan folder than elsewhere: most sites were judged from the
  matching line and its root derivation, not the whole script.
- fedora-install/ks.cfg:631-640 runs git in an existing setup directory. It is not a bash
  file and was not judged (unsure).
