# Conformance review 6: probe-failure-permits (#640)

Reviewer: DBF conformance reviewer, sixth review. Final commit `a839fed28` (work `801b8802b`,
cases red `35c955c58`, defence `e86757693`). Method: SPEC.md sections 3, 4 and 7 read first.

## Reproduction

- Red, at `35c955c58`, in a detached checkout of my own (removed afterwards):
  `./scripts/qa-ansible.bash` is green there (the tree has no instance, as in earlier reviews);
  the rule is in the 32 listed checks. The red is the Go test: `go test -count=1 ./ansible/`
  fails with `TestProbeFailurePermitsJudgesWhatTheGatedTaskDoes`, the fifth review's cases.
- Green, at `a839fed28`: `go test -count=1 ./ansible/` passes, and `./scripts/qa-ansible.bash`
  exits 0 with `probe-failure-permits` in the list of 32 checks.
- Live list: through a throwaway test (deleted) that runs the rule's own `ruleTasks` and
  `stopsLive` over every file `yamlFiles` returns for `playbooks/` and `tasks/`, the stop side
  reports 129 tasks, 14 of them command or shell: the 11 of the fifth review, plus
  `play-nvm-install.yml:29`, `play-python.yml:344` and `play-rust-dev.yml:113` (the three
  `curl ... | bash` installers). The report's 14 matches, handlers included. None is gated on a
  failed probe (the rule is green on the tree).
- Parse rejections: the parser rejects none of the command and shell scripts. My count of them
  is 196 without handlers and 202 with (`runTasks` and `ruleTasks`), not 187 (finding 6).

## Findings on the five of the fifth review

1. Jinja block tag: resolved (`jinjaWord` makes a statement or comment tag a space;
   `kill {% if a %}-9{% endif %} {{ pid }}` and `podman stop {{ c }} {# note #} -t 0` are live).
2. Parameter modifier and brace list: resolved (`${tmp:-/tmp}` and `${TMPDIR:-/tmp}` stay
   temporary; the `%` and `:-/` forms and `{a,b}` are live).
3. Stdin scripts: resolved for a heredoc and here-string to a shell or ssh, `sudo -nu`,
   `find -exec sh -c`, and a shell fed by a pipe. See finding 4 for forms of the same hazard that
   are not covered.
4. Verbs matched on raw text: resolved for comments, quoted strings and heredocs written to
   files, but the fix lost catches (findings 1 and 2).
5. Parse-rejection count: recorded; see finding 6 for its number.

## New findings

### 1. `xargs` and `find -exec` of a stop verb are missed (about the work, high)

SPEC clauses 3.1 (the rule no narrower than the class) and 3.3.

`stopsLiveCommand` is now anchored at the command word. The `xargs` branch of
`simpleCommandStopsLive` recurses into `simpleCommandStopsLive(commandWords(rest))`, which
checks only `rm` and the halt commands, never `stopsLiveCommand`. The old unanchored match saw
`podman stop` in the raw text of these. Through the throwaway test, all false at `a839fed28`:
`echo x | xargs podman stop`, `xargs -n1 systemctl stop`, `xargs -r pkill`,
`podman ps | xargs -r podman rm`, `find /x -exec podman stop {} \;`,
`find /x -exec systemctl stop {} \;`. Each is a stop of live state in the class, and the old
rule caught them (the verb was in the text), so this is a regression the anchoring made, not a
gap that was always there. Resolve: judge the command a runner-like `xargs` or `find -exec`
hands on with `stopsLiveCommand` as well, with a red case for each.

### 2. Runners not in the list now hide a verb the old match saw (about the work, medium)

SPEC clauses 3.1 and 4.

`pkexec systemctl stop x`, `runuser -u u -- podman stop x`, `flatpak-spawn --host podman stop x`,
`distrobox enter x -- podman stop y`, `parallel podman stop ::: a b` and
`chroot /r systemctl stop x` are all false now. The old unanchored text match caught each.
The report refers "a runner not listed hides its command" to the owner, but that is a bound
the practitioner sets (section 4: where a class's bounds sit is the practitioner's), and the
anchoring made it narrower than before without saying that it dropped what the old rule caught.
`flatpak-spawn --host` and `pkexec` are common on this repository's own host type. Resolve: add
these runners (with red cases), or keep a fallback that judges the verb after an unknown command
word, and state in the report what the anchoring dropped.

### 3. `{J}` makes a temporary path with a second Jinja expression live (about the work, medium; also about QA.md and the report)

SPEC clauses 3.1 and 3.3 (a stop side wider than the hazard, undocumented).

An expression that is not named `tmp…` is now `{J}`, and `isTempPath` refuses any brace. The
consequence reaches past the `{J}` expression itself: a path built from a temporary name plus a
second expression is live. Through the throwaway test, all true: `rm -f {{ tmp_dir }}/{{ item }}`,
`rm -f "{{ tmp_dir.path }}/{{ item }}.tar"`, `rm -f /tmp/{{ item }}.tar`, `rm -rf /tmp/{{ name }}`.
Under the earlier `J` placeholder these were temporary. They are the common way a play names a
file in its own temporary directory, so the rule now reports removals of the play's own
temporary files, which the report's Scope text and QA.md say are excluded. No real task is
affected today (the 14 are unchanged but for the three curl installers), so the cost is none until
the gate side is met, but the documented exclusion ("under `/tmp/`... a Jinja expression named
`tmp…`, with no brace list") no longer describes the rule. Resolve: keep the placeholder for a
non-`tmp` expression free of braces for the temporary-prefix test (a brace list is the shell's
`{a,b}`, not a Jinja word), or state the narrowing in QA.md and the report.

### 4. A shell fed by a pipe is live, but its equivalents are not (about the work, low)

SPEC clause 3.1.

`curl -s u | bash`, `| sudo bash`, `| env X=1 sh`, `wget -qO- u | sh`, `sh -s` and `bash -` are
live; the same installers by `bash <(curl -s u)`, `sh -c "$(curl -s u)"`, `. <(curl -s u)`,
`curl -s u | python3 -`, and `bash script.sh` where the script is another file, are not. If a
script the rule cannot see is judged live on the stdin side, the process-substitution and
`-c "$(…)"` forms run equally unseen scripts. Judgement call on a real task: reporting the
three installers as live is consistent with the unparseable-script policy, and none is gated,
so no task is wrongly reported today; the miss is the inconsistency. Resolve: treat a shell
whose script is a process substitution or a bare `$( )` the same, or record why not.

### 5. Global flags before a verb and `kill --` are missed, as in every version (about the work, low, pre-existing)

`podman --remote stop c`, `podman -r stop c`, `docker -H h stop c`, `podman --log-level=debug rm c`,
`kill -9 -- {{ pid }}` and a command word that is itself an expression (`{{ engine }} stop c`)
are false. The old pattern missed these too, so the anchoring did not cause them; they are in
the class and the search did not look for them. Resolve: allow global options between the tool
and its verb, or name each as a miss with the clause 3.3 reason.

### 6. The report's script count is not reproducible, and one pointer is wrong (about the report, low)

- "none of the 187 command and shell scripts" (report line 70 and QA.md). Counting the tasks
  whose command or shell text the rule parses (argv lists left out) gives 196 through
  `runTasks`, and 202 through `ruleTasks`, which adds handlers the rule now judges. The claim
  that none is rejected holds in every count; the number 187 does not. State the count and what
  it counts (handlers in or out).
- Report line 100 says the 14 tasks "are listed in the fifth review's record". The fifth review
  lists 11; the other three are named only in the report's last section (line 452). Point to both.

## Judgements asked for

- Anchoring loses forms the old match caught: yes, findings 1 and 2. Kill with Jinja operands
  is not lost: `kill {{ pid }}`, `kill -9 {{ pid }}`, `kill "{{ pid }}"` and `kill -TERM $(…)`
  are live, since `{J}` and `$( )` both start with a character the kill pattern accepts.
- Every shell reading stdin from a pipe is live: reports the three real installers and nothing
  else in the tree, and misses no real task. Not wrong on the real tree; inconsistent for
  equivalent forms (finding 4).
- `{J}`: changes judgements wrongly for a temporary path with a second expression (finding 3);
  for a `{{ foo }}/x` it is correct.
- Report and QA.md claims now wrong: the exclusion text for temporary files (finding 3), "a
  runner not listed ... referred" as an owner matter (finding 2), the count 187 and the pointer
  (finding 6). The statement that the stop side's 14 match the tree holds.

## Verdict

Not conforming, narrowly. Resolved: findings 1, 2 of the fifth review, and the red/green proof
for the five. Unresolved: a regression in the stop side the anchoring caused (findings 1 and 2),
and a widening of the temporary-path exclusion (finding 3). Counts: findings about the work 5
(1 high, 2 medium, 2 low), about the report 1 (low), with the report text of findings 2 and 3
to correct together with their fixes.

The throwaway tests I wrote were deleted; the worktree is clean but for this file, and my
detached checkout was removed.
