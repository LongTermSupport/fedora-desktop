# An HTTP error taken for the answer (issue #801)

Specification: Defence Before Fix 1.1.0.

## The class

A request made with curl whose HTTP error is taken for its answer, because curl was not told to fail
and the HTTP status is not printed. The rules see the request in the forms their catalogue sections
name; the forms they do not see are listed there as limits.

The wider class, in the third search's words: an HTTP request whose error response is taken for the
answer, because the client reaches a server that answers with an HTTP error status and the code goes
on as if that body were the document it asked for, nothing in the code making the status a failure or
reading it; the hazard is that the error page is then installed, run, parsed or stored as the
requested content. The curl request is the form the rules here see; the other forms are the
Ansible `uri` module with its status check cleared, and HTTP clients in other languages.

The three curl requests the first search found are fixed; the three shell requests that were left in a
third-party tool's installed scripts take the fail flag since that tool's newer deploy landed here.
The third search, an independent one (below), found four more instances of the wider class that no rule here reads
(two Ansible `uri` tasks whose `failed_when: false` clears the status check, and two curl examples in a
shipped guide); they are not yet fixed, and the commits that fix them are named below when they exist.

## The rules

- Go: [project_curl_no_fail](../GoProjectRules.md#project_curl_no_fail), over both modules, tests
  included.
- Shell: [curl-answer-no-fail](../QA.md#curl-answer-no-fail), over every published shell script.

Both block and have no allowlist. The limits of each, and why the two differ on an answer thrown
away, are in the catalogue sections.

The next wider shell rule, every curl with neither a fail flag nor a printed status, was not built: it
would report a request that asks only whether anything answers, where any answer is the one wanted.
The next wider Go rule, an answer from Go's own HTTP client whose status is not judged, was not
built. The reason is the third search ([its report](2026-12-31-http-error-read-as-answer-search-3.md)):
it read the first-party Go code that makes a request and found none whose status goes unread (the
client in `internal/toolrange` accepts only a 200, the `curl` commands built in Go carry a fail flag
or read the printed status). That is a finding about this repository today, not a reason the class
could not arise in Go, so the rule is not built and not ruled out. The same search did not review
calls of the `gh` command, because a hook refused the search: that no such call is an instance is
not shown.

## The sweep

Text search over shell, playbooks, templates, Python and JavaScript for curl, and over the Go modules
for a curl command and for Go's own HTTP client, each hit read. Backticks were searched for after the
shell rule was written: none hold a curl.

- Go: six requests, one in the class.
- Shell: two requests in the class.
- Python and JavaScript: none.

All three are fixed. That search was made by the author of the rules, before them for Go and after the
Go rule for shell.

A second search was made by another reader, over shell, container files,
playbooks, Python, Go and documentation, the spellings the rules do not see included. It found no
further request in the class in this repository's own code. It also tried 30 lines against the shell
rule; the four cases it raised are now in the fixtures, red by a local run before the rules were
changed.

What each found: the author's search found the three requests; the second found none further in this
repository's own code, and raised four forms the shell rule read wrongly, which the first had not
tried. No search ran before the shell rule was written, so none was independent of it.

A third search was made after the rules, by a general-purpose agent briefed with the class sentence
and its hazard only, kept out of the rules' own files, the earlier records and the earlier findings,
and told to use at least two techniques (a text search for every request maker, a read of the places
that consume the result, and a check of what each tool does with an HTTP error by itself). Its
[report](2026-12-31-http-error-read-as-answer-search-3.md) lists four instances, 29 rows of
non-instances with their reasons, and one uncertain case. The four instances are two Ansible `uri`
tasks in `play-photography.yml` whose `failed_when: false` clears the status check before the result
is read, and two `RUN curl` examples in the shipped container guide. The uncertain one, U1, is a lab
probe in a plan folder that passes when the word `versions` is in the body, whatever the status; it
installs nothing, and it is not counted as an instance. The second search said it had covered
playbooks and documentation and found none of the four. It missed two instances of the curl class
itself (the two `RUN curl` examples: no fail flag, no printed status, in documentation it said it
read) as well as the two `uri` tasks, so its "no further request in the class" was wrong, not
only narrow.

A conformance review of an earlier state of this work did not approve it. Its text is not kept in
this repository, so this record cannot show that each finding was answered; the commits named below
changed what it raised as far as the record can tell. A second, independent read-only review of a
later state (the pushed head of this branch when the review was made) did not approve it either: it raised nine
findings, of which the shell half being narrower than the class and the searches not being independent
are the main two. Its text is not kept in this repository, and the work answering it is still to do,
so this record does not claim the findings are answered. After the first review the shell rule was widened to more ways a request is captured, and no longer takes a
flag of a following command, of a comment or given as data for curl's. The cases were red before the change and pass
after it by a run of the rule's pattern under Python, not semgrep; the same run found no match in the
tracked scripts outside the third-party ones. A request piped on uncaptured, or written to a file
read later, is a gap of the shell rule as it stands. The reason given earlier, that a pattern cannot
follow the answer, does not hold for this repository: the shell side can parse bash (the `fetchfail`
check under `src-go/qa/internal` does), so the shell half is to be rebuilt on that parser, and the gap
stays open until it is.

Two limits found by a later read, not blockers: the Go rule takes a value of `-d` or `-H` for a flag
(the words `-d`, `-f` pass), and the shell rule misses a curl on the line after the `$(` that opens
a substitution.

Limits of that evidence: semgrep's regex engine is not Python's, so its first run on the forge is the
first test of the pattern there; and that a long line cannot make the pattern backtrack without end is
reasoned, not measured. Single-quoted shell is read as code; documentation quoted there is refused, a
known false refusal.

## Red and green

- Go rule: one finding at the commit that adds it, none after the fix.
- Shell rule: two findings at the commit that adds it, none after the fix.
- The cases added after the second search: one in Go and six in shell, red by a local run in the
  commit that adds them (the shell cases with the rule's pattern run by Python, not by semgrep) and
  as wanted after the rules were changed. The changed rules still find the same three requests, and
  nothing else in the files that capture curl.
- The tests of all three requests answer with an HTTP error. They were red in the commit before the
  fix and pass after it.
- The commits: the Go rule red at `ab11cf4fe`, the requests' tests red at `6eeeaa502`, the shell rule
  red at `2c931218c`, the fix at `d6f4a13ea`. The Go gate and the shell pattern gate hold the rules.
- The later cases, each pair a red commit and the commit that fixes it: more ways a request is
  captured, red at `b873015ea` and fixed at `ed9573fd8`; quoted shell and comments, red at
  `267d089c3` and fixed at `36e87a628`. The run is the shell pattern gate, `scripts/qa-patterns.bash`,
  which self-tests every rule against `.semgrep/bash-conventions.bash`.
- The shell rule was widened to a program named by a full path, one after an environment assignment
  and one after `sudo` with a user or group option (`sudo -u bob`, `sudo -nu bob`,
  `sudo --user bob`). Six cases the old rule missed were added, red at `85aaa96bf`; the widening is
  the fix at `aee273aea`. A run of the self-test over both pairs, old rule and new rule on the same
  fixture, found the old rule missing exactly those six lines and the new one none, with no other
  rule of the file changed. The sweep of the wider rule was a text search over tracked shell and the
  scripts under `files/` and `scripts/` for the three forms: the only lines were the fixture's own.
  Forms still unseen (a path held in a variable or written `./curl`, a pipe, a file read later,
  `env`, `nice` or `xargs` as the wrapper, a request after `;` or `||`) are the limits listed in the
  catalogue section.
- One order of arguments is untested: a redirect written before the fail flag, as in
  `curl -sS "$url" 2>&1 -f`. Alone in a small file the rule reads it as carrying the flag, but semgrep's bash grammar
  cannot parse that line in the fixture file, whether inside `$( )` or not, so no fixture holds it.
