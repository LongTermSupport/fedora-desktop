# Defence Before Fix: a download that is run or installed is told to fail on an HTTP error (issue #798)

State: the fixes are on F44 (merge `a731fb0f8`). The rule is ready on its branch and unmerged: one
known place is left, and what happens to it is the owner's decision (below). The conformance review is
still to come.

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
- **Listing and identifiers:** `scripts/qa-gates.tsv` and `CLAUDE/QA.md`. The identifier
  `download-without-fail` resolves to its section there.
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

It reads the syntax tree and asks two things of each curl: does anything in the script show the
option, and does something run, source, unpack or install the output, by a pipe, a substitution, a
variable or a file named again later.

**Kept outside, because the hazard cannot arise there:**

- An answer that is read and never run (`curl -s "$url" | jq …`): no program is taken from it.
- `wget` and Ansible's `get_url`: they fail on an HTTP error by default.
- `uri`: it fails on a status it was not told to accept.

**Known to be reported although a person might judge it sound:** a script that compares the HTTP
status itself before it runs the file, and a download copied to a backup. Neither is in the tree.

**Next wider rule:** a curl with the option in a pipe whose shell has no `pipefail`. Not built: with
the option curl writes no error page, so the hazard named above does not arise. It is a class of
its own. The three places the search met were reported to their owner.

## Proof

- **Red:** commit `764a761d0`, the defence alone. `scripts/qa-download-fail.bash` reported 9 places
  in 7 files, the originating instance among them.
- **On every run** the gate first proves the rule against
  `tests/fixtures/download-without-fail/flagged.bash` and `clean.bash`, and fails if either differs.
- **Unit tests** hold one case for each form that is reported and each that is not.
- **A later tightening**, commit `7081563f6`: a curl whose options come from an array nobody can read
  is a finding, an array read as `${name[*]}` or with a default is read as the array it is, and a
  name behind a backslash is the same command. Four cases were red before the change. Over the whole
  tree the gate reported the same one place before and after.

**Planted faults:** a program changed one condition of the judge at a time, in a copy, and ran the
package's tests.

| Run    | Faults | A test went red | No test noticed | Did not compile |
| ------ | ------ | --------------- | --------------- | --------------- |
| First  | 53     | 41              | 11              | 1               |
| Second | 55     | 55              | 0               | 0               |

Between the two, 14 cases were added. Two of them were red on the judge as it stood: a download given
to an interpreter as its text (`python3 -c "$(curl …)"`, `perl -e "$(curl …)"`) is now a finding. The
faults cover how the option is read (8), how the command's name is found (5), and what the output is
followed through and used for (42).

## Independent search

[The search file](2026-12-26-download-without-fail-search.md). It ran before any rule existed and was
given only the class and the hazard.

- **Text search** surfaced all 13 instances.
- **Reading** settled which hits were instances, and alone found the three pipes without `pipefail`.
- **What the search did not list:** one block in a finished plan's research note, which the rule
  found.

## Scope decision

**Class sentence, unchanged:** a `curl` whose output is run, sourced, unpacked or installed, and
which is not told to fail on an HTTP error.

| Part of the sentence    | Does the rule detect it?                                                     |
| ----------------------- | ---------------------------------------------------------------------------- |
| "a `curl`"              | Yes in shell, by name or path, behind `sudo`, `env`, `timeout` and the like. |
|                         | Not in Go or Python, nor named by a variable (first referral).               |
| "is run, sourced"       | Yes: a pipe, a substitution, a variable, a saved file. Unit cases.           |
| "unpacked or installed" | Yes: archive tools, package managers, a command directory. Unit cases.       |
| "not told to fail"      | Yes: `-f` in any cluster, `--fail`, `--fail-with-body`, or an array the      |
|                         | script fills with one. What cannot be read does not count as told.           |

**Each finding of the search:**

| Finding                                      | Verdict                                                      |
| -------------------------------------------- | ------------------------------------------------------------ |
| the two plays                                | caught                                                       |
| the six commands in documents                | caught                                                       |
| two examples in a plain text document        | in the class, not seen: the format marks no shell (referral) |
| three places in the hooks daemon's own files | in the class; those files are judged by no gate here         |
| one place whose output is only parsed        | outside: no program is taken from it                         |
| three pipes without `pipefail`               | outside: with the option no error page is written            |

The daemon's files are kept out of every gate by the standing table `scripts/qa-trees.tsv`. This work
added no row to it and no exclusion, marker or allowlist anywhere. Clause 3.1: "If an independent
search finds [Instances] the [Rule] missed, the [Class] was drawn too narrowly and the [Rule] MUST be
widened until it catches them." Where it is not widened, the reason is in the first referral.

## Sweep and count

Every published shell file, shell template, play and task file, Dockerfile, and shell or Dockerfile
block of a Markdown file. No narrowing.

| Tree                                          | Judged sound | Findings |
| --------------------------------------------- | ------------ | -------- |
| the defence alone, `764a761d0`                | not recorded | 9        |
| with the fixes and the tightening `7081563f6` | 928          | 1        |

Two document blocks cannot be parsed as bash; every run prints them as not judged.

## Fixes

Eight places in six files, commit `e80182110`, each examined by itself: `-f` added to the curl. The two
plays also gained `-S`, so curl still prints its error. None was satisfied by suppressing the rule.

- **Fixed:** 8.
- **Remaining, seen by the rule:** 1, in a finished plan's note.
- **Remaining in code owned by other projects:** 5, reported to the owners.

## Decisions referred to the owner

**1. Forms the rule does not see.** "Leaving a [Rule] narrower than an independent search under
clause 3.1 showed it should be, where the reason is that the wider check is harder to build without
[False positives] rather than that the [Hazard] is absent from what it would add."

- What: a plain text document has no marks around its shell, so prose would be judged as commands. A
  curl inside a Go or Python program needs a judge for each language. The full list is in
  `CLAUDE/QA.md`.
- Found there: two examples, in a file owned by another project. The curls in Go and Python that a
  second reader listed all carry the option.
- To try next: an analyzer for Go argument lists, then one for Python's.
- Default: stated in the rule's limits, not built.

**2. The one known place.** "Accepting a known [Instance] as unfixed for any reason."

- What: `candidate-chromium-headless-shell-playwright.md:63`, a research note of the finished Plan
  00097\. Finished plans are not edited without the owner's word.
- The choice: add `-f` to that one line, or keep archived documents out of the rule.
- Cost of fixing: one word.
- Default: the rule stays unmerged, at full width.

## Permanence

`scripts/qa-gates.tsv` runs the gate in `qa-all.bash`; `qa-changed.bash` runs it for any file that can
hold a download. CI runs those two, as read from `.github/workflows/qa.yml`; this work did not change
the workflow. The gate is red on the branch for the one known place, so there is no green run through
the entry point yet.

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

## Toolchain and detector gaps

None met. The parser reads every form the judge needs.

## The original defect

`playbooks/imports/play-nvm-install.yml` and `play-python.yml` download with `-fsS`, so a failed
download stops the step. The rule's cases hold the piped form.

## Conformance review

Pending.
