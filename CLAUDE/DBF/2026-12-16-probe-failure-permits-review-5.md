# Conformance review 5: probe-failure-permits (issue #640)

Fifth review, of the work up to `7a0537c6f` and the report as revised in `1a5e7d9c0`. It judges
whether the fourth review's findings A to H are resolved, and what the change to a bash parser
(`mvdan.cc/sh`, with `jinjaAsWords`, `statementStopsLive`, `wordText`, `argvWords`, `suScript`,
`ruleTasks`) brings in. Specification: `SPEC.md` 1.1.0, sections 3, 4, 7 and 8.

## Reproduction

- Red, at `0e12bd080`, in a read-only detached checkout of my own (`rev5-red` under
  `untracked/worktrees/`, removed afterwards with `git worktree remove`): `go test -count=1 ./ansible/` in `src-go/qa` exits 1. `TestProbeFailurePermitsProvesItselfAgainstTheFlaggedFixture`
  fails (finding lines end `... 192 197`, where `... 192 200 206` are expected: the two new
  `EXPECT-FINDING` lines are missed), and `TestProbeFailurePermitsJudgesWhatTheGatedTaskDoes`
  fails 16 table rows of `stopsLiveScript` (the output lists them). The report says 16 rows and 2
  new lines: matches. The diff of the red commit holds a row for each of findings A to F.
  Reproduced.
- Green, at `1a5e7d9c0`, in a second checkout (`rev5-green`, removed afterwards): the same test
  run passes (`ok`, exit 0), and `./scripts/qa-ansible.bash` prints `✓ ansible: no violation of the 32 checks (..., probe-failure-permits)`, so the rule ran and is in the listing.
  Reproduced.
- Earlier reproductions (red at `e86757693`, the `dc0634c86` scan) stand and were not repeated.
- My probe tests (a listing of the real tree, and a table of 60 scripts) were written in my own
  worktree and deleted; the worktree is clean except this file.

## Findings A to H of review 4

| #   | Verdict                                                 | Evidence                                                                                                                                                                                            |
| --- | ------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| A   | resolved                                                | `true # don't` newline `reboot` reports; the `cat > f <<'EOF'` body holding an `rm` is silent; `bash <<'EOF'` with an `rm` reports; a heredoc a shell reads is judged (but see finding 3)           |
| B   | resolved                                                | `PATH=/usr/sbin:$PATH reboot` and `DIR=/var/lib rm -rf /data` report                                                                                                                                |
| C   | resolved                                                | `su -c`, `systemd-run`, `taskset`, `nsenter`, `watch`, `flock -c`, `find -exec /bin/rm` report; the bound is stated under Rule and referred (see "The referral"). Forms outside the list: finding 3 |
| D   | resolved                                                | `rm -rf $(ls /data)` and `` rm -rf `ls /data` `` report                                                                                                                                             |
| E   | resolved for the form named; finding 1 is its neighbour | `{% if x %}rm -rf /data{% endif %}` reports; a tag between the words of one command is not read (finding 1)                                                                                         |
| F   | resolved                                                | `command -v reboot` is silent                                                                                                                                                                       |
| G   | resolved                                                | see "The live list"; the rule now reads handlers, and the count of 11 is right                                                                                                                      |
| H   | resolved for the sentence it named                      | the Rule now names the parser; two claims about what it reads are still too strong (findings 3 and 4)                                                                                               |

## The live list

Through a throwaway test using the rule's own `ruleTasks` and `stopsLive` over every YAML file
under `playbooks/` and `tasks/` that `yamlFiles` returns (the rule's scan), the stop side reports
126 tasks, of which 115 are module forms (`file` absent, `systemd` stopped and the like) and 11
are command or shell tasks. The 11:

- `play-qobuz.yml` 47 and 134
- `play-speech-to-text.yml:1019` (handler, `pkill`)
- `play-unifi-controller.yml:718`
- `play-docker-overlay2-migration.yml` 259, 282, 287
- `play-virtualbox-windows.yml:64` (handler, `systemctl restart`)
- `play-claude-yolo.yml:1742`
- `play-markless.yml:38`
- `play-podman.yml:108`

The report's 11 matches, handlers included, and its listing matches these files and lines. None
is gated on a failed probe (the rule is green on the tree). No command or shell task is reported
from `tasks/`.

Parse failures: of the 187 command or shell scripts under that scope (argv lists left out), the
parser rejects none, so no script is judged live because it did not parse. The report does not
give this number (finding 5).

## What the parser change brings in

Probed with a table of 60 scripts against the shell's meaning. 43 behave as the shell would; the
other 17 are the findings below, grouped.

### 1. A Jinja block tag between the words of one command hides its operands (about the work), low-medium, clause 3.1

`jinjaAsWords` turns each `{% ... %}` into a line break, which ends a simple command. A tag
inside a command's arguments therefore cuts the command: `rm -rf {% if x %}/a{% endif %}`,
`rm {% if x %}-rf{% endif %} /data`, `rm -rf {% for d in dirs %}{{ d }} {% endfor %}` and
`rm -rf {% if x %}/data{% else %}/other{% endif %}` all return not live (the `rm` is left with no
operand, and a removal of no path is silent). The remediation of finding E handled the tag in
front of a command, not in the middle of one. No such line exists in `playbooks/` or `tasks/`
today (searched), so this is a hidden class member with no instance, which is the practitioner's
bound to fix or record. Resolve: read a tag in the middle of a line as a word break (a space),
and as a line break only when the tag stands at the start of a command; or record it under Rule.

### 2. `wordText` reduces a parameter with a modifier to its bare name (about the work), low, clause 3.1

A `${tmp%/*}` or `${tmpdir:-/}` is written as `$tmp`/`$tmpdir`, which the temporary-file
convention trusts, though the modifier changes the path (`${tmp%/*}` is the parent directory;
`${tmpdir:-/}` is `/` when unset): `rm -rf ${tmp%/*}` and `rm -rf ${tmpdir:-/}` return not live.
Similarly a brace list is read as one word, so `rm -rf /tmp/{a,../etc}` passes the `..` test
(the `/../` it looks for is not in the text). The report refers the naming convention, with the
unset-variable example, but this is the same convention reaching further than the referral says.
Resolve: a `ParamExp` with any modifier (`Exp`, `Slice`, `Repl`, `Length`) is a word that is
not temporary, and a brace list is judged by each element; or extend the referral to say a
modifier is trusted.

### 3. Shells that read a script from somewhere other than `-c` or a heredoc on a shell word (about the work and the report), low-medium, clause 3.1 and clause 7

Reboots that return not live: `echo reboot | sh`, `cat <<EOF | sh` (heredoc to `cat`, piped to a
shell), `bash <<< 'reboot'` (here-string), and `ssh host bash -s <<EOF` and `ssh host <<EOF`
(heredoc to `ssh`, which the rule judges for its operands but not for its stdin). Also
`sudo -nu root reboot` (the combined flag `-nu` is not a value option, so `root` is taken for the
command word), `find /var -exec sh -c 'rm -rf {}' \;`, and a command named by a variable
(`cmd=reboot; $cmd`). The last three belong to the runner-list bound the report refers; the
first five are not runner names but ways a shell reads a script, and the report's Rule section
says "a script handed to ... `ssh`, `watch`, or a heredoc a shell reads, is judged as a script",
which a reader takes to cover `ssh host <<EOF`. Resolve: judge a heredoc or here-string whose
command is `ssh` (or any shell), and a pipeline whose last command is a shell fed by something
that prints a script; or state these under Rule as limits, with the runner list's referral.

### 4. The tool verbs are matched on the raw text, so a comment, a quoted string or a heredoc written to a file reports (about the work and the report), low-medium, clause 3.1 upper bound and clause 7

`stopsLiveScript` first runs `stopsLiveCommand` over the whole text, before the parse. A verb in
an inline comment (`echo hi # podman stop x`), in a quoted string (`echo "podman stop x"`) or in
the body of a heredoc written to a file (`cat > f <<'EOF'` / `podman stop x` / `EOF`) is reported
as a stop. The same heredoc with `rm -rf` in it is silent (finding A, resolved), so the two
halves of the stop side disagree. `CLAUDE/QA.md` says "A heredoc written to a file (`cat > f <<EOF`): it is data until something runs the file", and the report's Rule says every simple
command of the syntax tree counts, which this half does not follow. No instance on the real tree
comes of it (the live list above is genuine), so the false positive costs nothing today; it
makes the stop side wider than the hazard. Resolve: run the tool-verb match over each simple
command's words, not the raw text, or record it as a known bound in Rule and QA.md and correct
the heredoc sentence there.

### 5. The count of scripts the parser rejects is not recorded (about the report), low, clause 7

The report says a script bash cannot parse is judged live, and says why. It does not say how many
such scripts there are in `playbooks/` and `tasks/` (none of 187, by my run), which is what
makes "judged live" a recorded rarity and not an open door. Resolve: add the count and the scope
it was taken over.

## The referral

The runner-list referral quotes section 4's bullet "Leaving a [Rule] narrower than an independent
search under clause 3.1 showed it should be, where the reason is that the wider check is harder
to build without [False positives] rather than that the [Hazard] is absent from what it would
add. The [Instances] the search found are fixed regardless; what stays with the [Owner] is the
[Class] left partly undefended." That is SPEC.md section 4, the last "must go to whoever owns the
codebase" bullet, word for word. The bullet fits: the reason it gives (an unknown command's first
operand read as a command word would report `cp` and `ln` for an operand named `rm`) is false
positives, not an absent hazard, and the class's bound is left partly undefended. It gives the
count (no instance in this repository), what stopped it and what to try next. One caveat: the
bullet speaks of what "an independent search" showed, and the runners came from the reviews, not
the search file; the report's earlier text treats the reviewer's destructive-side search as a
third technique, so I accept it. Not a finding. The forms in finding 3 that are runner-list
misses (`sudo -nu`, `find -exec sh -c`, `$cmd`) fall under it once the report names them.

## What I checked and found right

- The Proof section's commit ordering and the red and green counts (16 rows, 2 lines).
- `ruleTasks` reads each play's handlers once, and a probe registered in a handler is counted
  through `probeRegisters(ruleTasks(...))` in `fileProbeRegisters`; handlers in a file with no
  `hosts` are already a task list. Nothing is judged twice.
- `argvWords` lists are judged as given; the 15 false reports of the first parser run are gone
  (the live list above holds only real stops).
- A `{{ '{{' }}` tag, a `{# comment #}`, a quoted `}}` and the 6-deep `bash -c` nest do not break
  the parse; the table's `{{ '{{' }}`/`{% raw %}` rows report as expected.
- `QA.md`'s runner list matches the `runners` map and the `su`, `flock`, `watch` handling.

## Verdict

Not yet conforming, narrowly. The fourth review's findings A to H are resolved, the live list
matches the report's 11, and the parse fails nowhere on the real tree. Five findings stand: four
about the work (1 to 4, all low or low-medium, with no instance on the real tree), of which 3 and
4 also make a sentence of the report or of QA.md wrong, and one about the report alone (5, the
parse-failure count).
