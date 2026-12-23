<!--
The first conformance review of DBF #707, by the defence-before-fix:conformance-reviewer agent,
of commits 2c068b56b to a9e9a3b10. The agent had no file-writing tool, so its reply was saved by
the hooks daemon and is committed here verbatim. The project's markdown formatter may reflow the
layout on write; no word is changed. How each finding was resolved is in the report,
2026-12-23-meta-deploy-sudo-prompt.md, under Conformance review.
-->

# Conformance review: DBF #707 (meta-deploy asks the sudo password once)

**Verdict: DOES NOT CONFORM. 7 findings: 2 high, 3 medium, 2 low.**

The fix is sound and the password path is clean on the code I read. What fails is the method record. The "no pattern exists" conclusion is not sustained, and the owner referral cites the wrong clause.

## Reproduction

Commits reviewed: search `2c068b56b`, fix `7a4a6d1b7`, final `a9e9a3b10`. I ran everything in the fix-707 worktree, read-only. I did not use a separate detached worktree. I did not run qa-all or Ansible.

- **Go tests at the final commit:** `GOFLAGS=-p=4 GOMAXPROCS=4 go test -count=1 -race ./internal/metadeploy/ ./cmd/meta-deploy/` printed `ok ... internal/metadeploy 1.355s` and `ok ... cmd/meta-deploy 1.032s`. Exit 0.
- **End-to-end suite:** `bash scripts/test-meta-deploy.bash` ended `passed: 57`. This agrees with the report's "57 of 57".
- **Red proof:** there is none to reproduce, because no rule exists. The report says the tests were seen failing to build. Test and fix are the same commit (`7a4a6d1b7`), so no red run survives as a commit of its own.
- **Text attempt 1:** `git grep -E -e '--ask-become-pass|ask_become_pass' -- '*.bash' '*.sh' '*.yml' '*.cfg'` gave 10 lines in 2 files: `run.bash` and `scripts/make-playbooks-executable.bash`. This agrees with the report.
- **Text attempt 2:** the report says 56 files, and I could not reproduce that figure. The same pattern over `CLAUDE/Plan` and `scripts` gave 114 files with no filter. Excluding `Completed` and `Cancelled` and keeping only `.bash` and `.sh` gave 55. The report does not state a pathspec, so the 56 cannot be rerun as written.
- **Not verified:** the real end-to-end behaviour on a password-sudo host. It needs a live host, and `man sudo` was not installed here.

## Password path

I checked this from `sudoask.go`, `batch.go`, `app.go`, `run.bash` and the vendored `execx`. I found no leak path in the code.

- **Source:** `openDevTTY` opens `/dev/tty` with `O_RDWR`. `ui.Lines` takes In, Out and Err from that same handle, and echo goes off through `ttyecho.Off`. Nothing reads stdin, the environment or a file (`sudoask.go:113-119`, `70`).
- **Delivery:**
  - The value is held as an `execx.Secret` in `batch.sudo`.
  - It goes out only as `Cmd.Feed`. `execx` turns that into a `strings.NewReader` Stdin (`secret.go:114`), which `os/exec` copies into an anonymous pipe.
  - `execx` refuses a command whose argv contains the value (`checkSecrets`). `fed()` also refuses a Feed together with a Stdin.
- **Environment:** `unitEnv` adds only `RUN_BASH_HEADLESS=1` and `RUN_BASH_SUDO_PASSWORD_FILE=/dev/fd/0`, which is a path. The value is never added.
- **Logs and summary:** `summary.txt` is built only from result rows and owner-step files (`batch.go:345-373`). The logs hold the unit's own output. The only labels printed are `META_DEPLOY_SUDO` or the text "sudo needs a password here: it was asked once".
- **run.bash side:** it reads the descriptor (`hl_resolve_secret` regex `^/dev/fd/([0-9]+)$`, then `cat <&fd`). It keeps the value in the non-exported `HL_SUDO_PASSWORD`. It probes with `printf | sudo -k -S -p ''` (printf is a builtin, so no argv). It hands Ansible `--become-password-file -` from `< <(printf ...)`. No file is written on the single-play route (`run.bash:431-436`, `2335-2337`).
- **Refresh step:** `freshSudo` runs `sudo -S -p "" -v` with a Feed. It does not use `-k`, so the credential stays valid.
- **No terminal:** `Ask` returns "this host's sudo needs a password and there is no terminal to ask the sudo password on ... run ... from a terminal". `App.Run` prints `[FATAL] ... Nothing ran` before any unit starts (`app.go:166-168`). It fails closed and names the sudo step.
- **Memory:** the value lives only in the meta-deploy process. Units are its children, so ptrace_scope=1 stops them reading it.

Gaps, none of them a leak:

- `TestPasswordIsWrittenNowhere` uses `fakeAsker` and `execx.Fake`. The real `os/exec` pipe, `/dev/fd/0` and `run.bash` are never run together. The e2e suite stubs sudo as passwordless (`scripts/test-meta-deploy.bash`, new lines 26-32). So the Go-to-bash contract is held by reading, not by a run.
- A unit that echoes its own stdin, or runs under `set -x`, is the only way the value reaches a log. The fed path is `run.bash` only, so I judge the risk low.

## Findings

### F1 (high): a rule was achievable, so the "no pattern exists" conclusion is not sustained

Clauses 2, 3.1; section 4 bullet 4 ("Deciding that a [Class] will not be defended at all, where a [Rule] for it is achievable").

Section 2 requires an attempt, not a pre-judgement. Both attempts were the widest possible text forms: the whole BECOME flag (10 sites) and the whole priming vocabulary (about 56 files). Neither was narrowed to find where the false positives stop. Two shapes are expressible:

1. **Unit scripts that can prompt.** A rule over the scripts the queue runs (plan-folder triage, deploy and acceptance scripts, named scripts, and what they source). It would fire on a `sudo` call that does not carry `-n`, outside a `plan_prime_sudo` or `sudo -n -v` probe.
   - The search found D1 and D2 by plain text (`CLAUDE/DBF/…-search.md:131-132`).
   - The fix was this exact pattern: `sudo` becomes `sudo -n` (`acceptance.bash`, `old-range-steps.bash`).
   - D3 (a heredoc sent to a guest), D5 (a `sudo -u` drop-user sandbox) and D6 (a Cancelled folder) are the false-positive set. Each can get a clause 3.3 Part B sentence.
2. **The queue as data.** The report itself says (Rule, "next wider rule considered") that a check over `meta-deploy.list` refusing a `changed-plays` entry "is expressible". It then declines to build it.

The statement "none of these is a shape in the code" is therefore too strong. It holds for "this unit asks on this host". It does not hold for "this unit contains a sudo that cannot be answered without a prompt".

To resolve it, do one of:

- build the rule or rules above, with a fixture and a red commit;
- write a bounded, measured attempt showing why these two fail on false positives;
- refer "not defended / not built" to the owner under the right bullet (see F2).

### F2 (high): the owner referral cites the wrong bullet, and it keeps an instance unfixed on the practitioner's own recommendation

Section 4 bullets 3, 4 and 5; clause 3.4.

- The referral for `changed-plays` quotes only "Accepting a known [Instance] as unfixed for any reason".
- The unbuilt data check (F1, item 2) falls under the bullet "Leaving unbuilt the next wider [Rule] ...". More fundamentally it falls under "Deciding that a [Class] will not be defended at all, where a [Rule] ... is achievable". Neither is quoted.
- The report recommends option (a), "leave it as it is". Section 4 says the practitioner decides "what each fix should be". That includes the fix the report calls "refused by the coordinator" (option c, meta-deploy running each changed play itself) and the "0600 file" option (b).
- A coordinator's refusal for "duplicates run.bash's play lock and order" is a design preference. It is not a blocker of the kind section 4 contemplates. So the instance is not "blocked": it is left, on a preference, with a recommendation to keep it.
- The referral also lacks "what stopped the fixing and what to try next", which section 4 requires ("What to do whilst waiting": count, what it would cost to fix).
- Section 4's allowance for a full-width rule merged with one recorded known instance was not considered.

To resolve it:

- fix `changed-plays` without a file, or
- state concretely what blocks it, with the cost of fixing and the next thing to try, and quote the correct bullets.

### F3 (medium): the recorded "sentence" is not one sentence, and it is not the sentence the report quotes

Clauses 2 and 8.7; clause 3.1 (a quotation must be verbatim).

- The report says: "The sentence, recorded in `CLAUDE/GoProjectRules.md` ('Defect classes that cannot be a rule')". It then quotes: "No pattern exists: a text rule on the BECOME prompt ... each a path a person runs by hand ... Neither tells a unit that asks from one that does not."
- `GoProjectRules.md` actually holds a long multi-sentence paragraph (about lines 3475-3487). It says "every one a path a person runs by hand". It has no "Neither tells a unit that asks from one that does not". It adds the reasons and the "What holds it" text.
- Section 2 asks for one sentence naming two techniques, recorded where decisions are enumerable. The record is findable by its heading, which is acceptable under 8.7.
- The two techniques are two text greps. They are not independent in the sense section 2 means. Technique 2 matches the remedy (priming), not the hazard, so it could never separate asking units from quiet ones.

To resolve it: make the record one sentence, and make the report quote exactly that sentence.

### F4 (medium): a misquoted clause, and a Part B reason that rests on absence of an instance

Clauses 3.1, 3.3 Part B; section 4 bullet 4.

- The report says: Clause 3.3 Part B asks for each outside finding "why the hazard cannot arise there". That phrase is not in the specification. Part B (SPEC.md:476-479) reads "write down why the [Hazard] cannot arise in the code being excluded". This is a paraphrase in quotation marks.
- E1-E4 (Go `sudo.Ready` users, search confidence `U` or `N`) are called "Outside today: no queue entry kind runs these commands". That is the absence of an instance, not why the hazard cannot arise there. Section 4 bullet 4 says absence of an instance is "not authority to exclude".
- D4 (00201 `acceptance-consent`, a tmux-pane password wait) is marked "In class if queued ... Fixed" by editing its header comment. Nothing stops it being queued. A queue-data check (F1) would hold this.

To resolve it: quote verbatim, and give E1-E4 and D4 a hazard-based sentence or a rule.

### F5 (medium): no red proof survives as a commit, and the tests-first claim is unevidenced

Clause 3.3 Part A, applied to the substitute the report uses (tests in place of a rule); report section Proof.

The report says the tests were "seen red" as a build failure of the tests alone. The tests and the code are the same commit, `7a4a6d1b7`, so nothing in git shows that. If the tests are what hold the class, a red-then-green pair of commits is the evidence a reader can check.

### F6 (low): one claim is hedged and not checked

Report, Scope decision rows B1, B3 and C.

- B1: "Overturned" rests on a quotation from sudo's manual page. The manual page is not installed here, so I could not check it.
- C: "`plan_prime_sudo`'s `sudo -n -v` passes on a fresh credential" is true by reading `_planlib.inc.bash:377-381`. It depends on `tty_tickets` giving the unit the same ticket as meta-deploy's `sudo -v`. No run on a password host shows that. The search file says "no host run was made".
- B3: refreshing once before each unit does not cover a lapse inside a long unit. The fixes turn that into a failure (`sudo -n`) rather than a prompt, which is acceptable. The report's "a lapse cannot reach them" applies to playbook entries only.

### F7 (low): the count and sweep wording is loose

Clause 3.4.

- "11 in-class sites or families, 10 fixed, 1 referred" mixes search ids with the queue-promise comments.
- Technique 2's "56 files" has no stated scope (see Reproduction).
- A5 and E1-E4 are called "Outside" with the same reasoning concern as F4.
- State which items were fixed individually and which by pattern. Row C says "by pattern", but D1 and D2 do not.

## What I checked and found conforming

- The independent search ran before the fix and without sight of a rule. It records what each technique found that the other could not (search file lines 203-225).
- The no-terminal path and the single feed path.
- Both test commands pass.
- The report's quotation of section 2 is verbatim.
- The quotation of section 4's first bullet is verbatim.
- The `changed-plays` limitation is stated plainly to the owner and to the run, and is not hidden.
