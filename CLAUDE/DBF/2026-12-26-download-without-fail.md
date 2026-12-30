# Defence Before Fix: a download that is run or installed is told to fail on an HTTP error (issue #798)

State: the fixes are on F44 (merge `a731fb0f8`). The rule is ready on its branch and unmerged: the one
known place left was the owner's decision (below), and it now has its `-f`. The
findings of six conformance reviews are answered here; the seventh,
of the changes that answer the sixth and all that came after, found that they conform.

## Specification followed

Method specification 1.1.0, detector specification 1.0.0, toolchain specification 0.2.0, as fetched
by the refresh script.

## Toolchain

- **Languages the class occurs in here:** shell, in scripts, templates, plays, Dockerfiles and the
  code blocks of documents. Guides used: shell and Go.
- **Entry point:** `scripts/qa-all.bash`; `scripts/qa-changed.bash` for a diff.
- **Rule host:** the project's own, the nested Go module `src-go/qa`, which already parses shell
  with `mvdan.cc/sh`. No existing rule covered the class. The gate that already reads the shell of
  plays is not in the gate table yet, so a rule placed there would block nothing; this rule has a
  gate of its own.
- **Listing:** `grep download-without-fail scripts/qa-gates.tsv` prints the gate's row, without
  running it.
- **Identifier:** each finding prints `download-without-fail` and names `CLAUDE/QA.md`;
  `grep -n '^### download-without-fail' CLAUDE/QA.md` finds its section offline.
- **One rule alone:** `scripts/qa-download-fail.bash`.

## Defect and class

**Originating instance:** `playbooks/imports/play-nvm-install.yml:31`, an installer piped to bash.

**Class:** a `curl` whose output is run, sourced, unpacked or installed, and which is not told to
fail on an HTTP error.

**Hazard:** without the option curl exits 0 when the server answers with an error, so the error page
is the download and the next command is given a page instead of a program.

## Rule

`download-without-fail`, in `src-go/qa/internal/fetchfail` (the judge) and `src-go/qa/downloadfail`
(what is judged). Message: "Add --fail (-f) to the curl", with the section of `CLAUDE/QA.md`.

It reads the syntax tree and asks two things of each curl: does the script show the option, and does
something run, source, unpack or install the output, by a pipe, a substitution, a variable, an input
or a file named again later.

Only `--fail` does by itself. `--fail-with-body` writes the error page all the same and tells of the error
only by the exit status, so it does where the script surely stops on that status. An option held in an array or a variable counts when the script has surely given it by
the time the curl runs and nothing may have taken it away since.

**Kept outside, because the hazard cannot arise there:**

- An answer that is read and never run (`curl -s "$url" | jq …`): no program is taken from it.
- `wget` and Ansible's `get_url`: they fail on an HTTP error by default.
- `uri`: it fails on a status it was not told to accept.
- A download moved or copied to a place the script writes out, or to another name beside the first: it is
  followed there, and is a finding once something runs it there or the place is a command directory.
- An archive or a package that is only listed or asked about (`tar -t`, `unzip -l`, `rpm -q`).
- A saved file that a failure keeps from being run. Either curl was given `--fail-with-body` and one
  address, so its exit status tells of the error, or a checksum tool in check mode is given a sum that
  names the file, which the error page does not have, in a script that makes no sum of that file itself.
  The failure stops the script when the run stands after `&&` or in the branch taken on success, when the
  other branch or `||` surely leaves, when the download is tried again until it works, or when `set -e` is
  surely on, or a trap on `ERR` that surely exits is surely set, and nothing around the command makes it
  pass over the failure. `set -e` is not on inside a `$(…)` that does not set it, the trap is not in a
  function or a shell inside without `set -E`, and a `return` leaves a function only. A curl before the
  end of a pipe has the pipe's status only where `pipefail` is surely on. Then the page is on the disk and
  nothing runs it.
- A saved file a shell only reads for its syntax (`bash -n`).

How this was confirmed: each way to stop is a pair of cases, one where it holds and at least one beside it
where it does not, and the test with the real curl and bash holds that the page runs in the second only.
No script in the tree is cleared by any of them: a build of the gate with the clearing switched off, but
for the fixture's own two files, reported the same one place over the same 929 files.

**Known to be reported although a person might judge it sound:** a script that compares the HTTP status
itself, or tests curl's exit status from a variable; a signature checked, or sums from a file that was
downloaded too; a script made
strict by its first line only, which `bash file` does not read, or only by `bash -e` on the call's own
line; a download given to a program that fails on a page of text, such as
`tar` or `gpg` (fourth referral for each); a saved file
moved or copied to a place the script does not write out; a text whose curl takes its options from a
variable of the script around it; a file written on another host and one of the same name run here. A curl whose options come from the caller or
from `"$@"` is reported because the script does not show them. None is in the tree.

**Next wider rule:** a curl with `--fail` in a pipe whose shell has no `pipefail`. Not built: curl
then writes no error page, so the next command is given nothing and the hazard named above does not
arise. It is a class of its own. The three places the search met were reported to their owner.

## Proof

- **Red:** commit `764a761d0`, the defence alone. `scripts/qa-download-fail.bash` reported 9 places
  in 7 files, the originating instance among them, and exited 1.
- **On every run** the gate first proves the rule against
  `tests/fixtures/download-without-fail/flagged.bash` and `clean.bash`, and fails if either differs.
- **Unit tests** hold 431 cases that are reported and 243 that are not, in five files, and 22 names of
  files, each written in three ways.
- **The behaviour itself:** a test in `src-go/qa/cmd/qa-download-fail` runs the real curl and bash
  against a local server that answers 404 with a page. In 93 cases the page runs exactly where the
  rule reports the command.
- **Ten later changes.** Commit `7081563f6`: a curl whose options cannot be read is a finding.
  Commit `bf8c99ab0`: `--fail-with-body` in a pipe or a substitution, and an output given as a shell's
  input, through a group or a subshell, to a shell with a cluster of options, to a keyring, or saved
  under the name in its address. Commit `41ccccfc7`: `--fail-with-body` everywhere, line
  filters in a pipe, a saved file printed or filtered to a shell, a saved key, `su`, and an option set
  only when some test holds; a package manager in the same group that is not given the download is no
  longer reported. Of the cases added with it, 24 to be reported and one not to be were seen red
  first. Commit `175390202`: assignments of an option followed in the order they are
  made, through called functions; lines read by `read`, `mapfile` or a `for`; a held text run as a command;
  a curl under `xargs`; `$SHELL`; every file one curl writes, in the directory it names; and a download
  given another name beside the first is followed instead of reported. The first 21 cases written for it
  were seen red on the judge of `41ccccfc7`. Commit `467a71ca6` widens the judge: a file
  written by `dd` or `sponge`; an output given to `>(…)` or to a shell's own text; a run by a function made
  earlier and called later; and an option taken back by `--no-fail`, written over in its array, standing
  only in another word's place, or given for another address. It also stops reporting what "Kept outside"
  now lists. Of the first 51 cases written for it in `forms_test.go`, 32 were seen red on the judge of
  `175390202`; the others hold what must not change. The cases of `guard_test.go` were written before the
  judge they test and first run with it. The cases added to the test with the real curl showed one form
  still passed, a file a shell's own text writes and the script then runs; it was seen red and is followed.
  Commit `afc022652` makes the judge stricter about a script that stops first: one address,
  `set -e` as `$(…)` keeps it, a `return` outside a function, a function that may not end the script, and a
  sum the script makes itself. It stops reporting a download tried again until it works, a status a group,
  a subshell, an assignment or a function hands on, and a file only read for its syntax. Of its 65 cases in
  `guard_test.go`, 31 were seen red before the change they test; the others hold what must not change.
  Commit `25bd331d4` follows `set -e` into a subshell, and out of a group or a function
  that a `!` turns round. Four of its 21 cases in `guard_test.go` were seen red first; the planted faults below
  asked for most of the rest. It also widens the judge twice: a text a shell here is given to run is judged as a script
  of its own, at its own lines, and a file that a login, a shell or the session reads by itself is in use once it
  is written. Of the first 45 cases of texts in `shelltext_test.go`, 27 of the 28 to be reported were seen red
  first, as were the files; ten more cases were asked for by the planted faults and passed at once.
  Commit `48520f6b9` judges a text a shell is given with a count of its own; one case was seen red first.
  Commit `81205e148` widens the judge to tools that do what a file tells them to and to more programs that
  start another, and reads `pipefail` and a trap on `ERR`. Its cases are a commit of their own before it,
  `522aa870f`: all 65 to be reported, 16 of the 17 scripts that stop, and 4 of the nine with the real curl
  were seen red there; the other 28 and 27 beside them hold what must not change.
  Commit `cc078a0ab` reads a name in angle brackets in a document's block as one word, and fails the run
  on a block that names curl and still cannot be parsed. Both tests were seen red first. It also gives a case to
  twelve places of the judge no test had reached; those cases passed at once.
  Over the whole tree the gate reported the same one place before
  and after each of the ten, the last time at `5cf8c1f56`.
- **How much of the judge the tests reach:** 99.3% of its statements at `cc078a0ab`. Of the six left, five are
  ends that, by reading, no script leads to, and one is the bound on how deep a text in a text is followed.

**Planted faults:** a program changed one condition of the judge at a time, in a copy, and ran the
package's tests. The program and its 406 faults, those of every earlier round that still have their passage among them,
are in `src-go/qa/internal/fetchfail/testdata/faults/`. To repeat the run: `python3 -I plant.py <new folder>`. Each
passage stands in the judge exactly once. The program runs the tests once with nothing planted, counts a fault as
caught only when a test says it failed or the judge calls itself without end, and runs the judge's own package
only, on purpose: the tests in `cmd/qa-download-fail` that run the real curl check curl's facts, not the judge's
conditions. The run of 334 faults was made by another reader, in a checkout of its own. Of its two misses one was
given a case. The other was a line that only made the judge follow a text less far: it was removed, after a case
that was red with it, and its fault with it. The run of 333 faults is a different one: the whole list at
`48520f6b9`, also made by a reader in a checkout of its own. One of its 333 made the judge call itself without
end, so no test could say it failed; it counts as caught, in a column of its own. The runs before it did
not tell the two apart, which the table shows as "not told". The first run of the 393, on the judge of
`81205e148`, was made in parts by a program that calls this one's own judging for each fault. No test noticed 13
of them, and three did not compile. The judge was right in all 13, so each was given a case, which passed at once,
and the three were reworded. The 16 were then tried again alone and caught, and the whole
list, run again at `3bb131684` by the same program, had no miss. Thirteen faults were added for the places
`cc078a0ab` gave a case, and each was tried alone: one was missed and got a case, one showed a condition wider than it
had to be, which was made simpler. All 13 are caught. The whole list of 406 was then run at `ca93210bc`, by another reader in a checkout
of its own and with the program's own command: every one was caught.

| Run                                 | Faults | A test went red | The judge did not end | No test noticed | Did not compile |
| ----------------------------------- | ------ | --------------- | --------------------- | --------------- | --------------- |
| First judge                         | 53     | 41              | not told              | 11              | 1               |
| First judge, cases added            | 55     | 55              | not told              | 0               | 0               |
| Widened judge                       | 103    | 86              | not told              | 15              | 2               |
| Widened judge, cases added          | 103    | 101             | not told              | 2               | 0               |
| Judge of `bf8c99ab0`, one more case | 102    | 102             | not told              | 0               | 0               |
| Third widening                      | 123    | 121             | not told              | 2               | 0               |
| Third widening, cases added         | 123    | 123             | not told              | 0               | 0               |
| Fourth widening                     | 161    | 152             | not told              | 7               | 2               |
| Fourth widening, cases added        | 165    | 162             | not told              | 3               | 0               |
| Fourth widening, more cases added   | 164    | 164             | not told              | 0               | 0               |
| Fifth change                        | 227    | 204             | not told              | 16              | 7               |
| Fifth change, cases added           | 236    | 234             | not told              | 2               | 0               |
| Fifth change, more cases added      | 240    | 240             | not told              | 0               | 0               |
| Sixth change                        | 286    | 269             | not told              | 11              | 1               |
| Sixth change, cases added, stopped  | 252    | 250             | not told              | 2               | 0               |
| Seventh change, stopped             | 260    | 247             | not told              | 13              | 0               |
| Seventh change, cases added         | 334    | 332             | not told              | 2               | 0               |
| Eighth change, at `48520f6b9`       | 333    | 332             | 1                     | 0               | 0               |
| Ninth change, at `81205e148`        | 393    | 376             | 1                     | 13              | 3               |
| Ninth change, cases added           | 393    | 392             | 1                     | 0               | 0               |
| Tenth change, at `ca93210bc`        | 406    | 406             | not told              | 0               | 0               |

The fifth list first had 247 faults, of which 20 did not match the judge's text and were rewritten or
dropped; two of its next 238 did not and were rewritten. Two conditions that altered no result were
removed from the judge. For `bf8c99ab0` one fault was dropped with the condition it changed: that condition altered no result,
so it was removed from the judge; the last run of the fifth list dropped one more for the same reason.
Five faults of the sixth list did not match the judge's text and are in no column. Two runs were stopped
before their end because the machine was too busy; their rows count only the faults that were tried. Three
more conditions that altered no result were removed from the judge after them, and a case was added for
every other fault that no test had noticed. The added cases also showed errors in the judge, which were put right.

## Independent search

[The search file](2026-12-26-download-without-fail-search.md). Its first part ran before any rule
existed and was given only the class and the hazard.

- **Text search** surfaced the 13 instances. Reading could not have checked that no other published
  file names curl.
- **Reading** settled which hits were instances, and alone found the three pipes without `pipefail`:
  no word marks them.
- **What both missed:** one block in a finished plan's research note, which the rule found. Both began
  from the same list of hits, so they were not independent of each other there.
- **Two further techniques** followed, after the first review: every line that names curl and shows no
  option, and, from the other end, every line that runs, unpacks or installs something. Clause 3.1: "A
  second technique that turns up new [Instances] means a third is owed". The third found the one
  place the rule had found and nothing else. The fourth found nothing the others had missed.

## Scope decision

This section was first committed in `f2ff8796c`, after the fixes. The search and the red commit came
before them; the written decision did not.

**Class sentence, unchanged:** a `curl` whose output is run, sourced, unpacked or installed, and
which is not told to fail on an HTTP error.

| Part of the sentence    | Does the rule detect it?                                                   |
| ----------------------- | -------------------------------------------------------------------------- |
| "a `curl`"              | In part: in shell, by name or path, behind `sudo`, `xargs` and the like.   |
|                         | Not in Go or Python, nor named by a variable (first referral).             |
| "is run, sourced"       | In part: the forms the unit cases hold, by pipe, substitution, input,      |
|                         | variable or saved file. Not those of the first referral.                   |
| "unpacked or installed" | In part: the archive tools, package managers, command directories and      |
|                         | keyrings the judge lists. A tool it does not list is not known to it.      |
| "not told to fail"      | In part: `-f` in any cluster, `--fail`, or an array or variable the script |
|                         | surely fills. What cannot be read is reported. A change of the options the |
|                         | judge does not follow is in the first referral.                            |

**Each finding of the search:**

| Finding                                    | Verdict                                                      |
| ------------------------------------------ | ------------------------------------------------------------ |
| the two plays                              | caught                                                       |
| the six commands in documents              | caught                                                       |
| two examples in a plain text document      | in the class, not seen: the format marks no shell (referral) |
| three places in files another project owns | in the class; those files are judged by no gate here         |
| one place whose output is only parsed      | outside: no program is taken from it                         |
| three pipes without `pipefail`             | outside: with `--fail` no error page is written              |
| a finished plan's note (third technique)   | caught; left as it is until the second referral is answered  |

How the two "outside" verdicts were confirmed: the parsed file was followed to each command that reads
it, and none runs it; the third technique read every other curl whose output is only read. That
`--fail` writes no page is held by the test with the real curl.

The daemon's files are kept out of every gate by the standing table `scripts/qa-trees.tsv`. This work
added no row to it and no exclusion, marker or allowlist anywhere. Clause 3.1: "If an independent
search finds [Instances] the [Rule] missed, the [Class] was drawn too narrowly and the [Rule] MUST be
widened until it catches them." Where it is not widened, the reason is in the first referral.

**Does a runner's check pin the reported behaviour?** Yes, since `bf8c99ab0`: the test with the real
curl and bash. Before it, the cases held only what the rule says of a script.

## Sweep and count

**Judged:** every published shell file, shell template, play and task file, Dockerfile, and shell or
Dockerfile block of a Markdown file.

**Not judged:** workflows, systemd units, cron jobs and desktop files; a play task's `argv` list; plain
text documents; the fenced blocks of a Markdown file marked `yaml`, marked as another language or not
marked at all; Go and Python programs; the trees `scripts/qa-trees.tsv` keeps out of every gate. The
search's third and fourth techniques read those, and found only the places listed under Fixes. A text
search of every Markdown line that pipes, substitutes or saves a curl without the option, made for the
fourth review, found no command in such a block.

| Tree                             | Files judged sound | Files with a finding | Findings |
| -------------------------------- | ------------------ | -------------------- | -------- |
| the defence alone, `764a761d0`   | 922                | 7                    | 9        |
| with the fixes and all widenings | 928                | 1                    | 1        |

Every document block that names curl is judged. Two could not be parsed before `cc078a0ab`, because they hold
names in angle brackets; both are judged now, and neither is a finding.

## Fixes

Eight places in six files, commit `e80182110`, each examined by itself: `-f` added to the curl. The two
plays also gained `-S`, so curl still prints its error. None was satisfied by suppressing the rule.

- **Fixed:** 8.
- **Remaining, seen by the rule:** 1, in a finished plan's note (second referral).
- **Remaining, in code this work may not change:** 5, reported to the owners (third referral).

## Decisions referred to the owner

**1. Forms the rule does not see.** "Leaving a [Rule] narrower than an independent search under
clause 3.1 showed it should be, where the reason is that the wider check is harder to build without
[False positives] rather than that the [Hazard] is absent from what it would add."

- What: a plain text document has no marks around its shell, so prose would be judged as commands. A
  curl inside a Go or Python program needs a judge for each language. A curl named by a variable, or
  written in a quoted string that no shell here is seen to run, shows no command to judge. A pipe through a
  program that is not known to pass its text on ends there. The tools and the programs that start another
  that the reviews named are in the judge's lists; one that is in no list is not known to it. A download that crosses a function (printed by it, wrapped in it, or named in its
  arguments), two tasks or a new container needs the script followed beyond one command. A download
  saved under the name in an address the script does not show has no name to look for, and neither has
  one run through a pattern, by `find`, or after `cd`. An array emptied by `unset`, filled by `read`, or
  changed at the end of a loop for its next turn is read as if it were not. A file run by a `trap`, by a
  loop's name, by its plain name where the curl has a variable, or saved under a name curl fills in (`#1`)
  is not followed. A Markdown block that is not
  marked as shell may hold any language. The full list is in `CLAUDE/QA.md`.
- Found there: two examples, counted in the third referral. Fixed there: none. Of the
  curls in Go and Python, those whose output is run or installed carry the option; two in Go do not
  carry it, and their output is read or thrown away, never run.
- What stopped it, item by item:
  - prose: a text rule over it reports sentences that only mention a command;
  - Go and Python: an argument list there does not show what is done with the output, so a rule over the
    list alone reports downloads that are only read, as the two in Go are;
  - an unknown tool, or an unknown program in a pipe: to report every unknown name would report
    each program that only reads its input. A name that is known to run it is added with a case;
  - a name the script does not write out (a variable, a pattern, `find`, a loop, `cd`, `#1`), a download
    that crosses a function, two tasks or a container, a trap's file, and an array changed out of the
    judge's sight: what is run there is not shown, and to take it for the download reports runs of
    other files;
  - a Markdown block not marked as shell: to read it as shell reports text of other languages.
- The choice for unknown names: as built, a name in no list is not reported; or the other way round, every
  consumer is reported unless it is a known reader, which needs a list of readers and reports each new one.
- To try next: an analyzer for Go argument lists, then one for Python's.
- Default: stated in the rule's limits, not built.

**2. The one known place.** "Accepting a known [Instance] as unfixed for any reason."

- What: one line in a research note of a finished plan, which each run of the gate prints. Fixed: 8.
  Remaining: this one.
- What stopped it: finished plans are not edited without the owner's word.
- The choice: add `-f` to that one line, or keep archived documents out of the rule. The second would
  be a suppression, since that text carries the hazard.
- Cost of fixing: one word.
- Default: the rule stays unmerged, at full width.
- Answered by the owner (2026-12-30): add `-f` to that one line. Done, in the research note of plan
  00097 on the installation of a headless browser shell. Fixed: 9. Remaining: none.

**3. Five places in code this work may not change.** "An [Instance] in code the [Practitioner] is not
permitted to change is reported the same way, as a blocked decision with its count, and is never a
reason to narrow the [Rule] so that it stops seeing it."

- What: three in files another project owns and replaces whole on each upgrade; two in a document of a
  second project, whose own release is what is used, so a change here would reach nobody.
- Fixed: none here. Remaining: 5.
- What stopped it: both are other projects' files.
- To try next: nothing here. Both owners have the places and have said they will take them up.
- Cost of fixing: one option in each.
- Default: wait for their releases.

**4. Checks the rule does not take for one that stops the script.** "Where the
[Practitioner] is not confident that code they are about to exclude is free of the [Hazard], that
exclusion is a [Suppression] and belongs to the [Owner], whatever it is called."

- What: an HTTP status compared by the script, curl's exit status kept in a variable and tested later, a
  signature checked, or sums read from a file that was downloaded too. Also a script made strict by
  its first line only, or only by `bash -e` on the call's own line; and a
  download given to `tar`, `unzip`, `gpg` or `rpm`, which fail on a page of text but are named in the class
  ("unpacked or installed"), so they are reported by design. A checksum the script holds, and the exit status of a curl given `--fail-with-body`, are
  followed in the forms "Kept outside" lists and in no other.
- Found there: none in the tree. Fixed: none. Remaining: none.
- What stopped it, item by item. A status compared, or an exit status kept: it rests on the values
  compared. A signature, or sums downloaded too: it rests on what the server sent for them. A first line
  or `bash -e`: it rests on how the script is started. The text of the script does not show these, and a
  check wrongly taken for a sound one would clear a curl whose page is run. `tar`, `unzip`, `gpg` and
  `rpm`: the class names them, so to leave them out is to narrow it.
- To try next: accept one written form, a comparison of the status with `200` that leaves otherwise.
- Cost of leaving it: such a script has to add `-f`, which is right for it too.
- Default: reported, as built.

## Permanence

`scripts/qa-gates.tsv` runs the gate in `qa-all.bash`; `qa-changed.bash` runs it for any file that can
hold a download. CI runs those two, as read from `.github/workflows/qa.yml`; this work did not change
the workflow. The second referral is answered and its place has its `-f`; a green run through the
entry point is still to be shown, by CI on this branch.

**Edits made by a program:** the 62 recorded scenarios of `qa-changed` that now name the new check. The
program below was run once on a copy and once on `src-go/qa/changed/testdata/deviations.json`; it added
deviation B86 with one reason to each scenario the replay test named. The replay's own update flag
wrote the expected outputs. A second program compared each of the 62 with its earlier form: no line
was gone, and the only lines added were the new check's name (one in each of the 62), and its pass
line and log line (one of each in 21 of them).

```python
held = json.loads(text)
if written(held) != text:
    sys.exit("the file is not in the form this writes: nothing changed")
names = re.findall(
    r"^    --- FAIL: TestGoldenReplayMatchesTheBashExceptForNumberedDeviations/(\S+)", log, re.MULTILINE)
for name in names:
    if name not in held:
        held[name] = {"bugs": ["B86"], "reason": WHY}
        continue
    held[name]["bugs"].append("B86")
    held[name]["reason"] += "; " + WHY
path.write_text(written(dict(sorted(held.items()))), encoding="utf-8")
```

`text` is the file, `log` the output of the replay test, `WHY` the one reason, and `written` the JSON
form the file is kept in (two spaces, one newline at the end).

A third program changed the judge after the second review: the three files `fetchfail.go`, `use.go`
and `forms.go`. It holds pairs of an old and a new passage, stops unless the old one stands exactly
once, and writes the new one; the commit's diff of those files is its whole text. It ran on two copies
and then once on the real files; the edit guards were asked about each of the three and refused none.
A fourth, of the same form, did so after the third review for those three files and `forms_test.go`
(four asked about, none refused); `options.go` was written by hand. A fifth, of the same form, did so
after the fourth review for `fetchfail.go`, `forms.go`, `options.go` and `use.go`: run on one copy, four
files asked about and none refused, then run once on the real files and the whole diff read. `guard.go`
and the tests were written by hand.

## Toolchain and detector gaps

The parser reads every form the judge needs. The project has no resolver command for a gate's
identifier; the section in `CLAUDE/QA.md` named by the message serves.

## The original defect

`playbooks/imports/play-nvm-install.yml` and `play-python.yml` download with `-fsS`, so a failed
download stops the step. The test with the real curl reproduces the defect in the form those plays had
(the page runs) and in the form they have now (it does not). The plays themselves are held by the gate.

## Conformance review

**First review**, of `764a761d0` and `f666b9ac9`: does not conform yet. It reproduced the red run (9
findings in 7 files) and the one remaining finding. [The review](2026-12-26-download-without-fail-review.md)
gives its findings as returned.

| Finding                                         | About      | Resolved by                                        |
| ----------------------------------------------- | ---------- | -------------------------------------------------- |
| 1. `--fail-with-body` in a pipe                 | the work   | in part by `bf8c99ab0`; whole by `41ccccfc7`       |
| 2. common forms missed                          | the work   | `bf8c99ab0`: reported, but for one: see below      |
| 3. an option held in a plain variable           | the work   | `bf8c99ab0`: a variable given one value is read    |
| 4. the search was not saturated                 | both       | two further techniques; what each found is stated  |
| 5. five remaining instances not referred        | the record | third referral                                     |
| 6. no word on a check of the behaviour          | both       | the test with the real curl; stated under Scope    |
| 7. order and confirmation of the scope decision | the record | order stated; confirmations and unseen forms added |
| 8. "no narrowing" overstated                    | the record | what is not judged is listed                       |
| 9. counts, commands, the two blocks             | the record | given above                                        |
| 10. the known place's second choice             | the record | called a suppression                               |

Of the forms in finding 2, the one not reported is `curl -LO "$URL"` with a file run after it: the
address is in a variable, so the script does not show which name curl saves under. With the address
written out it is reported. It is in the first referral.

**Second review**, of `764a761d0` and `bf8c99ab0`: does not conform yet. It reproduced the red run and
the one remaining finding again.

| Finding                                                    | About      | Resolved by                                  |
| ---------------------------------------------------------- | ---------- | -------------------------------------------- |
| W1. `--fail-with-body` saved or held, without `set -e`     | the work   | `41ccccfc7`: the option never counts as told |
| W2. a pipe through line filters, a saved file or key, `su` | the work   | `41ccccfc7`: each is reported                |
| W3. an option set only when a test holds                   | the work   | in part by `41ccccfc7`; see finding 1 below  |
| W4. a package manager that is not given the download       | the work   | `41ccccfc7`: no longer reported              |
| R1. the sentence on curls in Go and Python                 | the record | corrected in the first referral              |
| R2. the third technique's find not in the table            | the record | row added                                    |
| R3. a curl named by a variable not in the referral         | the record | named there                                  |
| R4. two lines on `--fail-with-body` overstated             | the record | both corrected                               |

**Third review**, of `764a761d0` and `41ccccfc7`: does not conform yet. It reproduced the red run and the
one remaining finding again.

| Finding                                                  | About      | Resolved by                                         |
| -------------------------------------------------------- | ---------- | --------------------------------------------------- |
| 1. an option that is not in effect counts as given       | the work   | `175390202`: assignments followed in order          |
| 2. five more forms not reported                          | the work   | `175390202`: each is reported                       |
| 3. a download only given another name is reported        | the work   | `175390202`: followed under its new name            |
| 3. a checksum, a status or an exit status checked first  | the work   | see finding 5 below                                 |
| 3. the comment on `--fail-with-body` beside `-f`         | the work   | `175390202`: reworded; still reported, see below    |
| 4. those forms not in the referral, the "Yes" overstated | the record | limits, referral and scope table corrected          |
| 5. other fenced blocks not listed as not judged          | the record | listed; searched, and no such command found in them |

The curl here refuses `-f` and `--fail-with-body` together and writes nothing; another version may take
the later one, which writes the page. The judge does not know which curl a script will meet, so it
reports the pair.

**Fourth review**, of `764a761d0` and `175390202`: does not conform yet. It reproduced the red run and the
one remaining finding again.

| Finding                                                   | About      | Resolved by                                         |
| --------------------------------------------------------- | ---------- | --------------------------------------------------- |
| 1. a file written by `dd` is not followed                 | the work   | `467a71ca6`: followed, by its own operands          |
| 2. `>(…)`, a shell's own text, a function made earlier    | the work   | `467a71ca6`: each is reported                       |
| 3. four more ways an option is not in effect              | the work   | `467a71ca6`: each is reported                       |
| 4. an archive listed, data moved elsewhere, a joined `-m` | the work   | `467a71ca6`: no longer reported                     |
| 5. the known false reports are for this work to settle    | the work   | `467a71ca6`: a checksum and an exit status followed |
| 5. a status comparison may be doubtful                    | the work   | fourth referral, which now holds what is left       |
| 6. a move, a function and unlisted tools not stated       | the record | stated here, in the first referral and in `QA.md`   |

**Fifth review**, of `764a761d0` and `467a71ca6`: does not conform yet. It reproduced the red run and the
one remaining finding again.

| Finding                                             | About      | Resolved by                                         |
| --------------------------------------------------- | ---------- | --------------------------------------------------- |
| 1. scripts cleared though the page runs             | the work   | `afc022652`: each is reported                       |
| 2. sound scripts still reported                     | the work   | in part by `afc022652`; the rest: fourth referral   |
| 3. "Kept outside" and the fourth referral overstate | the record | both rewritten, with how each was confirmed         |
| 4. four forms not seen and not in the limits        | both       | `builtin` followed; three in `QA.md` and referral 1 |

Of finding 2, only `#!/bin/bash -e` is still reported: `bash file` does not read that line, so the script's
text does not show that it is strict.

**Sixth review**, of `764a761d0` and `48520f6b9`: does not conform yet. It reproduced the red run, the one
remaining finding, the unit tests and all the planted faults.

| Finding                                                 | About      | Resolved by                                          |
| ------------------------------------------------------- | ---------- | ---------------------------------------------------- |
| W1. tools and programs left out for the wrong reason    | the work   | `81205e148`: each it names is followed               |
| W2. `pipefail` and a trap on `ERR` are in the script    | the work   | `81205e148`: both are read                           |
| R1. the last row of the fault table says too much       | the record | a column of its own, and the run is named            |
| R2. "What stopped it" does not fit every item           | the record | given item by item in the first and fourth referrals |
| R3. the state and the review table name no sixth review | the record | both changed, and this table added                   |

**Seventh review**, in two parts, `48520f6b9` to `0883dca31` and from there to `5cf8c1f56`: conforms, with three
remarks and nothing that blocks. It found the five findings of the sixth answered. The first remark is that a
program that starts another is only followed if the judge has its name; the limits and the first referral say so,
and the owner's choice about unknown names covers it. It read the changes and ran the 406 planted faults; it did not run the red proof or the unit tests
again. Its second remark is about the case of a copy with one name, which stays; its third is about two
redirections written as one, which `QA.md` states.
