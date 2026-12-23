# Conformance review 3: probe-failure-permits (issue #640)

Reviewer: the DBF conformance reviewer, run as a general agent with the plugin's role definition.
Specification: SPEC.md (the cached copy). Defence commit `e86757693`; final work commit
`4da3e89c4`; final commit `59e84ac8f`. Entry point: `./scripts/qa-ansible.bash`.

## Reproduction

Worktree I made: one detached checkout at `e3685ec6a` (named `dbf-rev3-red` under
`untracked/worktrees/`), removed with `git worktree remove` (no --force). Green runs were made in
the branch worktree at `59e84ac8f`. The earlier reproductions (`e86757693`, `1a41e583f`,
`dc0634c86`, `7df37345b`, `cc79e928b`) stand from reviews 1 and 2.

| Run                                                               | Result                                                                                                                                                                                                                                                                                                                 |
| ----------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Red: `e3685ec6a`, `go test -count=1 -run ProbeFailure ./ansible/` | exit 1. Three tests fail: the flagged fixture (the 25 expected lines are not all found), the clean fixture (reports the two new clean cases), and `...JudgesWhatTheGatedTaskDoes` with exactly 12 failing `stopsLiveScript` rows. Reproduced; the report's "12 table rows" and "2 new flagged, 2 new clean" are right. |
| Green: `59e84ac8f`, `go test -count=1 ./ansible/`                 | `ok`. Reproduced.                                                                                                                                                                                                                                                                                                      |
| Green: `59e84ac8f`, `./scripts/qa-ansible.bash` on the live tree  | exit 0, "no violation of the 32 checks", `probe-failure-permits` in the printed list (loaded). Reproduced.                                                                                                                                                                                                             |

The red commit holds only tests and fixtures (diffstat: `probefailure.go` changed by comments
only, 8 lines), so it stands alone. The green commit changes the rule.

## Review 2's findings

| #   | Finding                                  | Result                                                                                                                                                                                   |
| --- | ---------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| A   | bare-word `rm` wider than the hazard     | Resolved for the cases named: `git rm`, `dnf rm`, `printf 'rm ...'`, `rm -f $tmp`, `rm -f /tmp/x` are silent, with clean-fixture cases. New narrowness and holes: findings 2 to 5 below. |
| B   | reboot on a later line, `sudo -n reboot` | Resolved: `echo done; reboot`, a reboot on line 2, `sudo -n reboot` and `sudo -u root reboot` are all reported.                                                                          |
| C   | count 14 vs 13                           | Resolved: the report says 13.                                                                                                                                                            |
| D   | stale verdict line                       | Resolved: the section now records the second review and says a third is due. It still has no verdict line for this review, which the coordinator adds (not a finding).                   |

## The live tree, old against new

I ran the old rule (464a232f9's `stopsLiveCommand`, with its `\brm\s` and command-position
reboot alternatives) and the new `stopsLiveScript` over every `command` and `shell` task under
`playbooks/` and `tasks/` (a throwaway test, deleted; the worktree is clean). Tasks either
reports:

| Task                                                                          | New   | Old  | Right?                                                                                                                         |
| ----------------------------------------------------------------------------- | ----- | ---- | ------------------------------------------------------------------------------------------------------------------------------ |
| `play-qobuz.yml:47`, `rm -rf hifi-rs*` (relative path, a downloaded archive)  | true  | true | Wrong in the hazard's terms (a download, not live state), but unchanged; not under a failure `when:`. A latent false positive. |
| `play-qobuz.yml:134`, `rm -rf rescrobbled*`                                   | true  | true | Same.                                                                                                                          |
| `play-unifi-controller.yml:718`, `podman stop unifi-mongodb`                  | true  | true | Right.                                                                                                                         |
| `play-docker-overlay2-migration.yml:259`, `docker stop $(docker ps -q)`       | true  | true | Right.                                                                                                                         |
| `play-docker-overlay2-migration.yml:282`, `:287`, `systemctl --user stop ...` | true  | true | Right.                                                                                                                         |
| `play-podman.yml:108`, `podman system migrate`                                | true  | true | Right.                                                                                                                         |
| `play-claude-yolo.yml:1742`, `distrobox rm playwright-tests --force`          | false | true | **Wrong to drop**: it removes a container (finding 1).                                                                         |
| `play-github-cli-multi.yml:578`, `trap 'rm -f "$tmp_key"' EXIT`               | false | true | Right (its own temporary key), though by luck: the quoted trap is hidden from the scan (finding 3).                            |
| `play-markless.yml:38`, `trap 'rm -rf "$work"' EXIT` (`work=$(mktemp -d)`)    | false | true | Right (a `mktemp -d` directory), but again only because the trap is quoted, not because `$work` was judged.                    |

So the new logic dropped one true positive and two correct drops, and reports no task the old
one did not. Neither `distrobox rm` task has a failure `when:`, so the live sweep is unchanged.

## Findings

### 1. `distrobox rm` is no longer detected (about the work), low-medium, clause 3.1

The `\brm\s` word caught `distrobox rm <name> --force` (a container removal) only by accident,
and the command-word version drops it: `stopsLiveCommand` names podman, docker and nerdctl but
not distrobox, and `distrobox` is not a command word `simpleCommandStopsLive` knows. A container
removal is "remove live state" in the class sentence, and the report's Rule row says "a container
... removed" without limiting it to three engines. No gated instance exists today (the task has
no failure `when:`), so no sweep result changes, but the rule is narrower than the class by a
tool it used to catch. Resolve: add `distrobox (rm|stop)` (and `toolbox rm`) to
`stopsLiveCommand` with a table row and fixture case, or name the engines covered and record the
miss with the referral the report already carries for spellings.

### 2. The temporary-path test can be satisfied by a path that is not temporary (about the work), low-medium, clause 3.1

`isTempPath` is a prefix test (`/tmp/`, `/var/tmp/`, `$tmp`, `${tmp`, `{{tmp`, `{{_tmp`, lower-cased).
Silent (not reported) in my run: `rm -rf /tmp/../etc`, `rm -rf /tmp/x/../../home/u`,
`rm -rf $tmp/../..`, `rm -rf $tmpdir_unset/` (an unset or empty variable named `tmp...` makes this
`rm -rf /`), `rm -rf $TMPDIR`, `rm -rf $tmp_live_state`. A variable merely named `tmp*` is trusted.
A mistake can satisfy it, and the hazard is exactly a removal that runs when the play knows
least. Cheaper to narrow: refuse a path with a `..` segment, and refuse `$tmp*` followed by
`..`. A prefix match on a variable name cannot be made sound, so the report should say the
exclusion rests on a naming convention (it says "a variable or Jinja expression named `tmp...`",
which is honest, but it does not list the `..` form as a known hole). Resolve: reject `..`
segments and add table rows, or record the convention as the stated bound with the `..` and
unset-variable forms listed as accepted misses.

### 3. Quoted scripts hide a removal or a reboot (about the work), medium, clause 3.1

`inertWords` turns every quoted string into one word, so what a quote carries is never judged.
Silent: `bash -c 'rm -rf /live'`, `sh -c "reboot"`, `ssh host 'reboot'`,
`trap 'rm -rf /live' EXIT`. The old `\brm\s` caught the first and fourth (it matched inside the
quote), so this is a drop against `464a232f9`, not only a missed spelling; the two live traps
above are right only for this reason. `sh -c`/`bash -c` is a normal way for a play to run a
destructive line. The report's Excluded paragraph says `rm` "as a word in a quoted string" is not
an `rm` command, which is true of `printf 'rm ...'` but not of a quoted command string passed to
a shell. Resolve: for a command word of `sh`, `bash`, `zsh`, `dash` or `eval` followed by `-c`
(and `ssh host '...'` if wanted), judge the string argument as a script with a recursive call;
add rows. Or record shell-in-a-string as an in-class miss and refer it.

### 4. Wrappers and path forms hide the command word (about the work), low-medium, clause 3.1

Silent: `/usr/bin/rm -rf /live`, `\rm -rf /live`, `/sbin/reboot`, `env FOO=1 rm -rf /live`,
`nice rm -rf /live`, `timeout 5 reboot`, `sudo env rm -rf /live`, `doas reboot`. The old `\brm\s`
caught the first four rm forms. `commandWords` knows only `sudo` (with options), `exec`, `nohup`,
`command`, `time` and shell keywords. Resolve: take the basename of the command word and drop
`env`, `nice`, `ionice`, `timeout N`, `doas`, `flock`, or record them as misses.

### 5. Redirections are counted as operands, so a temporary-file `rm` is reported (about the work), low, clause 3.1

`rm -f $tmp 2>/dev/null`, `rm -f $tmp >/dev/null` and `rm -f $tmp 2>&1` are all reported: the
redirection word is an operand that is not temporary. A cleanup line with a redirect is a normal
shape, so finding A of review 2 is only partly resolved. Also: `find -L /tmp/x -delete` is
reported (a leading `-L` is read as "no path", so the working directory), and `rm -f \<newline>$tmp`
is reported. No live instance and none gated. Resolve: drop redirection words (`N>`, `>`, `&>`,
`2>&1` fragments) from the operands, and skip find's leading options, with clean-fixture rows.

### 6. Report claims that are now too strong (about the report), low

- Excluded paragraph: "an `rm` of the play's own temporary files ... which it made for its own
  run" is stated as the exclusion; the rule's test is a name prefix (finding 2), and the
  `mktemp -d` variable `$work` is judged live (it is silent only through finding 3's quote
  hiding). Say it is a naming convention.
- Rule paragraph: "`reboot`, `shutdown`, `poweroff` or `halt` on any line" and "after `sudo` and
  its options, `exec`, assignments and shell keywords" are accurate; but "an `rm` ... of a path
  that is not the play's own temporary file" is silent about quoting, wrappers and path forms
  (findings 3 and 4), which dropped against the prior rule. The Proof row for `4da3e89c4` says
  only that "the live sweep stays green"; it does not say a detection was dropped
  (`distrobox rm`, finding 1) or that quoted scripts are no longer read.
- The review 2 record table says finding A is resolved by "`rm` judged by command word and
  operand; the exclusion is recorded". The exclusion is recorded; findings 2 and 5 show it is not
  yet drawn at the hazard's edge.

## What I checked and found right

Command-word logic that holds: separators (`;`, `&&`, `||`, `|`, `&`, newline, `(`, `)`, `$(`,
backtick) split correctly (`echo done; reboot`, `echo $(reboot)`, `echo a|reboot`, `rm ... &`,
`case ... ;;`, `{ rm ...; }`, `! rm`, `time rm`, `FOO=1 reboot` are all reported);
`echo reboot`, `command -v rm`, `echo hi # reboot`, a `# reboot` comment line, `git rm`, `dnf rm`,
`rm` with no operand and `unlink`/`rmdir` are silent as designed; `xargs rm`, `ls | xargs -n1 rm`
and `find ... -delete` over a live path are reported; `kill -0` and `systemctl unmask` stay clean.
No suppression or baseline. The red commit stands alone and reproduces; the green is through the
project's entry point with the rule loaded.

## Verdict

Not yet conforming, narrowly. Review 2's findings A to D are resolved for the cases they named,
and the red and green reproduce. The command-word rewrite brought in one dropped true positive
(`distrobox rm`), a temporary-path test that a `..` or an unset `tmp*` variable satisfies, quoted
scripts and wrapper or path forms that hide a removal or a reboot (both caught by the old
`\brm\s` for rm), and a redirection false positive. None changes the live sweep, which is green
with no gated instance. Findings: about the work 5 (1 to 5); about the report 1 (6).
