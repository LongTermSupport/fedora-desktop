# Conformance review 7: probe-failure-permits (#640)

Reviewer: DBF conformance reviewer, seventh review, narrow scope (the sixth review's findings 1
to 3, the change that fixed them, the report's sixth-review record, and finding 6's counts).
Final commit `23a5cdc15` (work `afce95722`, red `435903e66`, defence `e86757693`). Method: SPEC.md
sections 3, 4 and 7 read first.

## Verdict

Conforming for landing under the coordinator's cap. Findings 1 to 3 of the sixth review are
resolved. No finding below is a live instance on the real tree. One finding (A) is a wrong
result of the kind the cap names: a form the rule on F44 caught and the rule now misses, found
in the family of finding 2. It has no live instance, and the report's claim "remaining: none
known" for runners is no longer true. Under the cap it needs a referral or a one-line fix; it
does not by itself stop the landing, but the coordinator should decide, since the cap names a wrong
result as a reason for another round. Say it plainly: **A is a wrong result (a miss), not a live
instance.**

## Reproduction

- Red, at `435903e66`, in a detached checkout of my own
  (`untracked/worktrees/ci-review7-red`, removed afterwards): `go test -count=1 ./ansible/` fails
  with `TestProbeFailurePermitsJudgesWhatTheGatedTaskDoes` on exactly the seven cases of the
  sixth review: `podman ps -q | xargs podman stop`, `pgrep web | xargs -r pkill`,
  `find /run/web ... -exec podman stop {} \;`, `pkexec reboot`, `runuser -u web -- podman stop web`,
  `flatpak-spawn --host podman stop web` (each false, want true), and
  `rm -rf {{ tmp_dir.path }}/{{ item }}` (true, want false).
- Green, at `23a5cdc15` (my worktree): `go test -count=1 ./ansible/` passes, and
  `./scripts/qa-ansible.bash` exits 0 with `probe-failure-permits` as the 32nd of the 32
  listed checks.
- Live list: through a throwaway test (deleted; the worktree is clean but for this file) that
  runs the rule's own `ruleTasks` and `stopsLive` over every file `yamlFiles` returns for
  `playbooks/` and `tasks/`: 129 stop-side tasks, 14 of them command or shell, handlers included:
  `play-qobuz.yml:47,134`, `play-rust-dev.yml:113`, `play-speech-to-text.yml:1019`,
  `play-unifi-controller.yml:718`, `play-docker-overlay2-migration.yml:259,282,287`,
  `play-virtualbox-windows.yml:64`, `play-claude-yolo.yml:1742`, `play-markless.yml:38`,
  `play-nvm-install.yml:29`, `play-podman.yml:108`, `play-python.yml:344`. The report's 14
  matches, and the 14 are the same set as the sixth review's (no new live task from
  `commandStopsLive`, the runners or `braceList`). None is gated on a failed probe (the gate is
  green).

## Findings 1 to 3 of the sixth review

1. `xargs` and `find -exec` of a stop verb: resolved. Through the throwaway test, true:
   `xargs podman stop`, `xargs -n1 systemctl stop`, `xargs -r pkill`, `xargs -I{} podman stop {}`,
   `xargs -I {} ...`, `xargs -i ...`, `xargs -0 -P4 -I{} sh -c 'podman stop {}'`, `xargs -r -a f podman stop`,
   `xargs --max-args=1 ...`, `xargs --no-run-if-empty ...`, `xargs -t podman rm`,
   `find /x -exec podman stop {} +`, `-exec systemctl stop {} \;`, `-execdir podman rm {} +`,
   `-exec sudo podman stop`, `-exec sh -c 'podman stop {}'`, `-ok pkill {}`. Not reported
   (correct): `find /x -exec echo podman stop {} \;`, `-exec ls`, `xargs echo`,
   `xargs -I{} echo {}`.
2. Runners `pkexec`, `runuser`, `flatpak-spawn --host`: resolved for the forms the review
   named. True: `pkexec systemctl stop`, `pkexec --user u ...`, `pkexec env A=1 ...`,
   `runuser -u u -- podman stop`, `runuser -u u podman stop`, `flatpak-spawn --host podman stop`,
   `--host --env=A=1 ...`, `--directory /x --host ...`, `flatpak-spawn --host rm -rf /home/u/x`.
   The option tables do not swallow the command word: `pkexec ls`, `runuser -u u -- ls` and
   `flatpak-spawn --host ls` are false (no false report), and every value option takes one
   word only. See A for the form that is still missed.
3. `{J}` and temporary paths: resolved. False (temporary): `rm -f {{ tmp_dir }}/{{ item }}`,
   `rm -f "{{ tmp_dir.path }}/{{ item }}.tar"`, `/tmp/{{ item }}.tar`, `/tmp/{{ name }}`,
   `rm -f /tmp/x.{{ ext }}`, `rm -f {{ tmp_dir.path }}/{{ item | basename }}`, `rm -rf /tmp/a{b}c`
   (no comma or range, not an expansion), `/tmp/${x}`. True (live, correct): `rm -rf /tmp/{a,b}`,
   `/tmp/{1..3}`, `{{ tmp_dir }}/{a,b}`, `{{ foo }}/x`, `/tmp/{{ a }}/{{ b }}/..`,
   `rm -f /tmp/{{ x }}{,.bak}`. The documented exclusion describes the rule again.

## Wrong results the change might have brought in (scope item 3)

- `find ... -exec rm` under a temporary path stays silent: false for `find /tmp/x -exec rm -f {} \;`,
  `find {{ tmp_dir.path }} -exec rm -rf {} +` and `find /var/tmp/a -name x -exec rm {} +`;
  true for `find /home/u -exec rm {} +` and `\;`. The `rm` branch is kept apart from the new
  `else if` (`-exec rm` sets `removes`, and the path test applies), so the change did not widen it.
- `find -exec ... +`: `execCommand` ends the command at `+` as well as `;`, so the `+` form is
  judged as the `;` form (both true for a stop verb, both false for `ls`). The earlier
  `find -exec sh -c` catch is kept through `commandStopsLive` and `simpleCommandStopsLive`'s shell
  branch (true).
- xargs `-I{}` forms: caught (above), and `-I {}` too, because `xargsValueOptions` holds `-I`.
  An option joined to its value (`-I{}`, `-n1`) starts with `-` and has no table entry, so it is
  skipped as one word, which is right.
- Lost forms: none against `801b8802b` (the diff of `afce95722` only adds: three runners,
  `commandStopsLive`, the `else if`, `braceList` replacing `ContainsAny("{}")`, which is narrower
  only on a brace without a comma or range). Against the unanchored rule on F44, one form is
  lost: A.

## Findings

### A. `runuser -c SCRIPT` hides a verb the rule on F44 saw (about the work, medium; a wrong result, no live instance)

SPEC clause 3.1 (rule no narrower than the class); the same family as the sixth review's
finding 2.

`runuser` was added as a runner for `runuser -u USER -- CMD`, but its other usual form is
`runuser [-l] USER -c 'SCRIPT'`, where the script is given as `-c`'s value, as `su -c` is. The
rule handles `su -c` (`suScript`) and `sh -c`, not `runuser -c`. Through the throwaway test, all
false at `23a5cdc15`: `runuser -l u -c 'podman stop x'` and `runuser u -c 'podman stop x'`. The
unanchored rule on F44 caught both (the verb is in the raw text). So `afce95722` closed the
`--`/`-u` form but left the `-c` form lost, and the report's "every runner the reviews named is
now named; remaining: none known" holds for the names and not for this form. Live instance:
none (the 14 are unchanged; no `runuser` in the stop-side list). Resolve: treat `runuser`'s `-c`
or `--command` as `suScript` does (a red case for each form), or refer it (SPEC section 4, the bullet
"Leaving unbuilt the next wider [Rule] ...", with a filed issue) and correct the report's
"remaining: none known".

### B. A scalar `argv` given as a Jinja expression is not judged (about the work, low, pre-existing, gap)

SPEC clause 3.1.

`argvWords` reads only a YAML list. Fifteen command tasks in `playbooks/` and `tasks/` give
`argv:` as one Jinja scalar (`play-ftp-camera.yml:186`, `play-self-update.yml:589`,
`play-unifi-controller.yml:101,174,659`, `play-github-cli-multi.yml:266,879`,
`play-gnome-shell-extensions.yml:157`, `play-teamchat.yml:661,841,850,879`,
`tasks/build-go-command.yml:78`, `tasks/podman-store-old-range.yml:102,113`); their text is
empty, so `stopsLiveScript("")` is false. F44's rule read no `argv` at all, so this is not a
regression, and none of the fifteen runs a stop verb (I read three: `openssl passwd`,
`podman_store_old_range_bin old-range reown`, `go install`). This is a gap with no live
instance and no wrong result against F44; it is not a ground for another round. It is not
named in the report: record it with the other referrals.

### C. `xargs rm` of a temporary path is reported (about the work, low, pre-existing, gap)

`echo x | xargs rm -f /tmp/a` and `xargs -I{} rm /tmp/{}` are true: the `xargs` branch returns
true for any `rm` and does not judge the paths. The diff shows the line unchanged by `afce95722`
(`cmd[0] == "rm" ||`), so this is the 801b8802b behaviour; it is a false positive on a
temporary file the report's Excluded text says is not reported. No real task has it (the 14).
Resolve with the next change to the rule, or name it.

## Report claims (scope items 5 and 6)

- The sixth-review record (report lines 478 to 501) and the two referrals (#667, #668) quote
  the section 4 bullet verbatim: SPEC.md line 782 to 784, "Leaving unbuilt the next wider [Rule]
  that clause 3.1 required the [Practitioner] to name, where it was rejected because no
  [Instance] of it exists today rather than because the [Hazard] cannot arise there." The text
  in the report matches. Both fall under it: each is a wider rule (a verb after a global option, a
  substituted script) not built for want of an instance, with the count fixed (0 of 0) and what to try
  next. The "what stops it" for both is the coordinator's review cap, which is a process reason,
  not the bullet's ground; the ground the bullet names (no instance) is stated, so the referral
  stands. The report's claim that findings 1 to 3 are wrong results the anchoring of `801b8802b`
  brought in, and that F44's rule caught them, is true (and A is the same kind).
- Finding 6: the correction is right. By my own count of the command and shell tasks whose
  script is text (not an `argv` list), through `runTasks` 196 and through `ruleTasks` (handlers
  added) 202; the rule's parser rejects none of them. The 187 of earlier reports is the
  non-empty-text count with handlers (181 without); the 15 more are the scalar `argv` tasks
  of B, whose text is empty, so "202 parsed, none rejected" counts 15 empty scripts that
  parse trivially. The wording "an earlier count of 187 left out some the rule reads" is
  accurate; it would be exact to say the 15 are scalar-`argv` tasks the rule reads as empty (B).
  The pointer to both records of the 14 (fourth review 11, fifth review 3 more) is correct.

## What I checked

Red and green through the entry point and the Go test; the 14 live; the forms above; the
afce95722 diff; SPEC lines 761 to 805 against the report's quotations; the counts 196, 202.
Throwaway tests deleted; my detached checkout removed; no commit, branch or tag made.
