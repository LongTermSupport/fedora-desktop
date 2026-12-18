# Conformance review 4: probe-failure-permits (issue #640)

Fourth review, of the work up to `7d8d4cd30` and the report as revised in `1a5657a8a`. It judges
whether the third review's findings 1 to 6 are resolved, and what the new shell lexer
(`scriptLexer`, `lexScript`, `commandWords`, `shellScript`, `remoteScript`, `skipFindOptions`)
brings in. Specification: `SPEC.md` 1.1.0, sections 3, 4, 7 and 8.

## Reproduction

- Red, at `61e0f1144`, in a read-only detached checkout of my own (removed afterwards):
  `go test -count=1 ./ansible/` in `src-go/qa` fails three tests:
  `TestProbeFailurePermitsProvesItselfAgainstTheFlaggedFixture` (the flagged fixture finds lines
  `[... 165 169 192]` where `[... 165 169 177 182 187 192]` are expected, so the three new
  `EXPECT-FINDING` lines are missed), `TestProbeFailurePermitsIsSilentOnTheCleanFixture` and
  `TestProbeFailurePermitsJudgesWhatTheGatedTaskDoes`. Reproduced.
- Green, at `1a5657a8a`, in a second checkout: the same test run passes (`ok`), and the built
  `qa-ansible` over that tree prints `✓ ansible: no violation of the 32 checks (... , probe-failure-permits)`,
  so the rule ran and is in the listing. Reproduced.
- Earlier reproductions (red at `e86757693`, the `dc0634c86` scan) stand and were not repeated.
- Both checkouts were removed with `git worktree remove` (no force). The probe tests I wrote in
  my own worktree are deleted; the worktree is clean except this file.

## Findings 1 to 6 of review 3

| #   | Verdict                                     | Evidence                                                                                                                                                                             |
| --- | ------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 1   | resolved                                    | the regex now names `distrobox\|toolbox` with `rm`, `stop`, `kill`; `play-claude-yolo.yml:1742` is reported again in the live count below                                            |
| 2   | resolved for what it named                  | `rm -f /tmp/a/../../etc` and `rm -rf {{ tmp }}/../etc` are reported; the naming convention is referred (see "The referral")                                                          |
| 3   | resolved for quoted scripts, with finding B | `bash -c reboot`, `bash -lc 'reboot'`, `sh -ec 'reboot'`, `ssh host reboot`, `ssh -p 22 host 'rm -rf /data'`, `x="$(rm -rf /data)"`, a 6-deep `bash -c` nest all report              |
| 4   | resolved for the runners named, with C, D   | `/usr/bin/env reboot`, `timeout 10 reboot`, `timeout --signal=KILL 10 reboot`, `sudo -u root -- reboot`, `exec 2>&1; reboot` report. Misses the review allowed to be recorded: see C |
| 5   | resolved                                    | `rm -rf /tmp/x 2>/dev/null` silent, `rm  -rf  /tmp/x /etc` reported; `find -L` and the line continuation are in the green table and fixtures, which pass                             |
| 6   | partly                                      | the "naming convention" and the disclosure of the dropped forms are in; the count of 11 is wrong and the "reads as the shell does" claim is too strong (findings G and H)            |

## What the lexer brings in

No panic, and no recursion that fails to end: a fuzz of 300,000 random scripts over quotes,
`$(`, backticks, `<`, `>`, `{{`, `rm`, `bash -c`, `eval`, `trap`, `ssh`, `xargs`, `find` and
`sudo` ran clean in about 9 s; `eval ` repeated 2,000 times, and six levels of `bash -c '...'`,
finish and report. By reading, every nested script is a strict part of the text that held it (a
word of a command), so the recursion shortens at each step. Unbalanced quotes end at the end of
the text, and an unclosed `$(`, backtick or `{{` runs to the end; `until` and `jinja` always
advance. The positional counts of `timeout` (1), `flock` (1) and `ssh` (1) are right for their
common shapes (`flock -c` and `su -c` are not covered, finding C).

Behaviour probed against the shell's own meaning (`stopsLiveScript`; "hidden" is a stop that
runs but is not reported, "reported" is a harmless line reported):

| Script                                                                                  | Result   | Shell meaning                         |
| --------------------------------------------------------------------------------------- | -------- | ------------------------------------- |
| `true # don't` newline `reboot`                                                         | hidden   | reboots (the `'` in a comment)        |
| `cat <<EOF` / `it's fine` / `EOF` / `reboot`                                            | hidden   | reboots (the `'` in the heredoc body) |
| `cat > f <<'EOF'` / `rm -rf /var/cache/foo` / `EOF`                                     | reported | writes a file, removes nothing        |
| `PATH=/usr/sbin:$PATH reboot`                                                           | hidden   | reboots                               |
| `DIR=/var/lib rm -rf /data`                                                             | hidden   | removes                               |
| `rm -rf $(ls /data)` and `` rm -rf `ls /data` ``                                        | hidden   | removes                               |
| `{% if x %}rm -rf /data{% endif %}` (one line)                                          | hidden   | removes when x                        |
| `find /data -type f -exec /bin/rm {} \;`                                                | hidden   | removes                               |
| `su -c 'reboot'`, `systemd-run --scope rm -rf /data`                                    | hidden   | stops                                 |
| `taskset 1 reboot`, `nsenter -t 1 -m reboot`, `watch reboot`, `flock /lock -c 'reboot'` | hidden   | stops                                 |
| `command -v reboot`                                                                     | reported | asks only                             |

Whole-line `#` comments are removed before the lexer by `commandText`, which is why the plain
`# don't` case on its own line does not hide anything; an inline comment is not removed.

## Findings

### A. Quote characters in an inline comment or a heredoc body hide what follows (about the work), medium, clause 3.1

The lexer has no comment and no heredoc. A `'` or `"` after `#` on a code line, or inside a
heredoc body, opens a quote that runs to the next one or to the end of the script, so every later
simple command is hidden; a heredoc body is also lexed as commands, so a script written to a file
is reported as if it ran. Apostrophes in comments are ordinary in this repository's shell blocks
(the check is `commandText` stripping whole-line comments only). This is the class the previous
review's finding 3 named (a script hidden), in a new place, and the green table has no row for
either. Resolve: end a word at an unquoted `#` that starts a word; read a heredoc body as data
(drop it unless its command is a shell reading stdin), with clean and flagged fixture rows; or
record both as misses.

### B. Command words hidden by an assignment whose value holds a `/` (about the work), low-medium, clause 3.1

`commandWords` treats `NAME=value` as an assignment only when the word has no `/`, so
`PATH=/usr/sbin:$PATH reboot` and `DIR=/var/lib rm -rf /data` take `PATH=...` as the command word
(by base name `sbin:$PATH`/`lib`...) and hide the stop. The `/` test is there to keep a path with
`=` in it from being an assignment; the right test is "starts with a valid name, then `=`".
Resolve with a red row for each, and the test on the name.

### C. The wrapper list is not the set of wrappers, and the misses are not recorded (about the work and the report), low, clause 3.1

`su -c`, `systemd-run`, `taskset`, `nsenter`, `watch`, `flock -c` and `find -exec /bin/rm` (the
path form is not applied inside `find`, only in `xargs`) hide the stop. Review 3's finding 4
allowed "record them as misses"; the revised report lists the runners it knows as a fact and says
nothing of the others. Resolve: add the ones whose hazard is the same (their operand is the
command), or record the set as a known narrowing under the class and refer it.

### D. An operand that is a substitution counts as no operand (about the work), low-medium, clause 3.1

`$(` and a backtick end the simple command, so `rm -rf $(ls /data)` is `rm -rf` with no operand,
and the removal "of no path" is not reported. Finding 5 of review 3 made the opposite point: a
removal of an unknown path is live. Resolve: a substitution in an operand position is a word
(live), as the quoted form already is (`rm -rf "$(...)"` reports).

### E. A Jinja block tag on the same line hides the command (about the work), low, clause 3.1

`{%` is read as a command word, so `{% if x %}rm -rf /data{% endif %}` is a command named `{%`.
Tags on their own lines are fine (a newline ends the command). Resolve: treat a `{% ... %}` run
as a word break the way `{{ ... }}` is a word, or record it.

### F. `command -v reboot` is reported (about the work), low, clause 3.1 upper bound

`command` is a runner with no operand count; its `-v` is skipped as an option, and `reboot`
becomes the command word. A probe of which command exists is not a stop. `type` and `which` are
silent. Resolve: `command -v`/`-V` is not a runner, with a clean row.

### G. The count of 11 live reports is wrong (about the report), medium, clause 7 (the record matches the commits)

The report says the stop side reports 11 command or shell tasks "in `playbooks/` and `tasks/`
at `7d8d4cd30`". Running `stopsLiveScript` over the command and shell tasks `runTasks` yields, on
the real tree, gives 9, not 11:

- `play-qobuz.yml` lines 47 and 134
- `play-unifi-controller.yml:718`
- `play-docker-overlay2-migration.yml` lines 259, 282, 287
- `play-claude-yolo.yml:1742`
- `play-markless.yml:38`
- `play-podman.yml:108`

The other two items the report lists, the `pkill` of `play-speech-to-text.yml` (the handler
`restart wsi-stream-server`) and the `systemctl restart` of `play-virtualbox-windows.yml` (the
handler `akmod`), are in `handlers:`, which `runTasks` leaves out ("Handlers are left out"), so
the rule never judges them. The revised report therefore names two tasks as reported that the
gate cannot see, and says nothing of the handlers. Resolve: state 9, and say that handlers are
not scanned (a handler with a `when:` that reads a probe is not judged; whether the class reaches
handlers is a bound the report should decide and record, with the search's view of them).

### H. "The script is read as the shell reads it" claims more than the lexer does (about the report), low, clause 3.1

The Rule section says the script is "read as the shell reads it (quotes, escapes, line
continuations, redirections left out)". Findings A, D and E show forms the lexer does not read
(comments, heredocs, substitution operands, Jinja tags). Resolve: say what it reads and list the
limits (as findings A to F are), or fix them.

## The referral

The new referral (the temporary-file exclusion rests on a name) quotes its section 4 text
verbatim: "Where the [Practitioner] is not confident that code they are about to exclude is free of
the [Hazard], that exclusion is a [Suppression] and belongs to the [Owner], whatever it is
called." is SPEC.md section 4's "Uncertainty is itself an [Escalation] trigger" paragraph (the
line break is the only difference), and "Suppressing an [Instance], or removing or disabling an
existing [Rule] (clauses 3.4 and 3.5)." is the section's second "must go to the owner" bullet,
word for word. The bullet fits: the exclusion of the `tmp…` forms is a suppression of what the
rule would report. It gives the count (no instance gated on a failed probe), what stopped it and
what to try next. Not a finding. The two earlier referrals still quote the "Leaving unbuilt the
next wider [Rule]" bullet verbatim.

## What I checked and found right

- The distrobox and toolbox forms, the `..` refusal, redirections, `find -L`, shell and ssh
  scripts and `"$(…)"`, as the table above.
- The Proof section's commit ordering matches `git log`: `d22716659` and `61e0f1144` red,
  `7d8d4cd30` green, `1a5657a8a` the record.
- The review-3 file is committed, and the review table for it matches its findings.

## Verdict

Not yet conforming, narrowly. Review 3's findings 1 to 5 are resolved for the cases named, and the
lexer ends and does not panic. Eight findings stand, six about the work (A to F, the first three
medium or low-medium) and two about the report (G, H); C counts for both. The report's count of 11
is a record that does not match the code (9, plus two handlers the rule does not read).
