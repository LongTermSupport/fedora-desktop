# Correctness review: decision 4.1-a part (d), diff 4bc89fc78..01f1db6d6

Scope: the diff only, with the code around it read. Touched Go packages tested
(`admin`, `reissue`, `member/cli`, `member/guest`): all pass. (`qa/seattext` is not in the
`src-go` main module, so that `go test` path could not run from there; not investigated.)

## Findings

### 1. HIGH (pre-existing, carried into the new pipe): ssh drops the empty `-p ''`, so the remote sudo runs `member`

- `src-go/internal/teamchat/reissue/reissue.go:52`, `docs/agent-bus-lxc-members.md:548` and `:563`
- Why: ssh does not pass an argument vector. It joins its arguments with spaces and the remote
  shell parses the result again. The local `''` becomes an empty argument, and the join turns it
  into nothing: the remote line is `sudo -S -p  teamchat-admin member reissue --team ...`.
  The remote shell then gives sudo `-p teamchat-admin` (the prompt) and the command `member`. The
  result is `sudo: member: command not found`, or something worse if `member` is on the bus's
  PATH. The `member add` pipe at :548 has the same fault. Checked:
  `f(){ printf %s "$*"; }; f sudo -S -p "" teamchat-admin member` gives
  `sudo -S -p  teamchat-admin member`.
- Test gap: the `fakeSSH` in `reissue_test.go:615` is a shell function that receives a real
  argument vector. It never reproduces ssh's join and re-parse, so `TestLXCPipeFailsFast`
  passes on a pipe that cannot work.
- Fix: quote the prompt for the remote shell, `sudo -S -p "''"`, or send the whole remote
  command as one quoted string. Make the fake ssh model ssh: after the `ssh` and host words,
  run `bash -c "$*"` (or check the joined and re-split words) so this fault fails the test.
  Under Defence Before Fix this is a class: an empty or space-holding argument passed through
  ssh. Sweep every `ssh <host> ...` text the repo prints.

### 2. MEDIUM (introduced): an unreadable roster cache now breaks plain `seat handle`, which needs no role

- `src-go/internal/teamchat/member/guest/handle.go:174-179` (`cachedRole`), reached from
  `placedHandle` on every call
- Why: `placedHandle` now reads every placed seat's `roster.json` even when `--role` is not
  given, and any error other than NotExist is returned. A cache that is truncated, over its cap,
  of a wrong `v`, or otherwise fails `DecodeRosterCache` therefore makes the single-seat case
  fail. That case worked before this diff, and it is the very renewal pipe this part makes fail
  fast. It also disagrees with the engine: `engine/roster.go:loadRoster` treats a cache that
  does not decode as no cache, and logs it. A crash mid-write, or a cache from an older format,
  is the kind of state in which a token gets reissued.
- Fix: treat a `*state.InvalidError` (or any decode failure) as `roleUnknown`, the same as a
  missing file, and keep only real I/O errors as errors. Better still, read roles only when
  `role != ""` or when more than one seat is found (they are needed only for the choice and the
  wording). Add a test: one seat placed, with a corrupt `roster.json`, `seat handle` without
  `--role` returns the handle.

### 3. LOW (introduced): `--role` trusts each seat's own possibly stale cache, so a role change can choose the wrong seat

- `handle.go:405` / `cachedRole`: each seat's role comes only from that seat's own cache, at
  whatever rev it last saw
- Why: take seat A, which was coordinator, and seat B, which became coordinator at a later rev,
  where neither session has run since the handover. This is plausible exactly when tokens are
  dead and are being reissued. A's cache says coordinator and B's says worker, so
  `--role coordinator` picks A, and the wrong seat is renewed. If only B ran, both say
  coordinator and the result is a safe ambiguity refusal. So the fault is a wrong choice, not a
  crash.
- Fix: every placed seat is of the same team, and each verified cache holds the whole roster.
  Take the verified roster with the highest rev among the found seats, and read every seat's
  role from that one (look up each `b.UserID` in it). Add a test with two caches at different
  revs that disagree.

### 4. NIT: `handleArg` echoes the rejected value

- `src-go/internal/teamchat/admin/verbs.go:101` (`--handle %q is not a member handle`)
- Why: the value is refused because it does not parse as a handle in canonical form, so it is
  usually not a handle. It is still free text a person typed, echoed back. That fits R90's
  intent, but the seattext gate should be checked to be satisfied with a `%q` of a
  `--handle` value. Optional: drop the value from the message.

## Test gaps (beyond 1-3)

- `TestLXCPipeFailsFast` with `FAIL_REISSUE` checks only the exit code. It does not show that
  `place-lxc` was given an empty stdin and refused it (the real `place-lxc` should fail on
  empty input too). That is acceptable with pipefail, but it is not asserted.
- Nothing checks a cache whose roster is of another team, or at a rev other than the file's
  rev. These are the two checks in `decodedRoster`, and either could be removed without a test
  going red.

## Checked and found sound

- Pipe precedence in bash: `A && B && C | D` parses as `A && B && (C | D)`. A failed
  `handle=$(...)` gives the substitution's status, so the reissue is never run. `pipefail`
  inside `( ... )` does not leak into the caller's shell. The local `"$handle"` is safe after
  the ssh re-parse, because the handle grammar (`[a-z0-9_.+-]`) has no shell metacharacters.
- `handleArg`: `ParseHandle` plus a canonical round-trip is the same parser the child uses
  (`apply/member.go:264`), so no handle the child would accept is refused. It applies to
  reissue, return, park, retire and set, all before any team read.
  `TestAnEmptyHandleIsRefusedBeforeTheChild` shows that nothing reaches the child.
- Roster cache verification in `decodedRoster`: the same anchors as the engine
  (`b.ServerName`, team, `b.MainRoom`, `teams.go:176`) and the same rev check as
  `decodeCached`. The member key is `b.UserID`, which is the roster's member-id key. A missing
  member gives `""`, which is `roleUnknown`, so the seat is never chosen.
- The role choice counts only exact role matches. Unknown roles never match, two matches are
  refused (CodeAmbiguousMember), and none is not-found. `checkRole` in the CLI and the check in
  `HandleOffHost` agree. An unset flag is `""`, and an empty `--role` is refused by `oneOf`.
- R90: no refusal names a seat. The fills are a count, a team, a role word and the role
  counts. Seat keys are hashes (`paths.LXCSeatKey`), so a path in an I/O error does not leak a
  seat number. The `Words` fills fit `wordsGrammar` and the 64-character limit.
- Exit codes: usage 64 for a bad role or handle, not-found, ambiguous-member; nothing on stdout
  when refused.
- Version bump: `CCY_VERSION` 3.124.530, and `REQUIRED_CONTAINER_VERSION` matches the
  Dockerfile label 2.84.530, with a changelog entry. The other callers of `LXCPipe`
  (`rotate.go:44`, `:190`, `reissue.go:41`) pick up the new text. No old
  `--handle "$(ssh` text is left outside tests and testdata.
- Public repo: placeholders only (`<bus>`, `<container>`, `example-org`, `thing`, `site`); no
  install-specific names.

## Disposition (worker)

- 1 (ssh drops sudo's empty prompt) fixed as a class: the fake ssh in `TestLXCPipeFailsFast`
  now joins its words and runs them through `bash -c`, with sudo, teamchat and teamchat-admin as
  functions (red: "sudo: prompt teamchat-admin", then green); the bus's command is quoted whole in
  `reissue.LXCPipe`, both pipes of `docs/agent-bus-lxc-members.md`, Plan 00246's
  `SPEC-cross-network.md` and `INSTALL-PATH.md`, and the rule fixture. Left: the semgrep fixture
  `.semgrep/place-issued-token.fixture`, which is input text for another rule, not a command.
  No detector reads shell inside docs; the Go text is held by the run test.
- 2 fixed: roles are read only when several seats are found or `--role` is given, and a cache
  that does not read or decode is no cache, as the engine treats it.
- 3 fixed: every seat's role comes from the newest verified roster any of them caches
  (`TestHandleOffHostReadsTheNewestRoster`, written after the fix; by reading, the old code
  gave "several coordinators" there).
- 4 kept: the echoed value is the caller's own argument, never a seat a person is told to type.
- Test gaps: the failed-reissue case now also checks nothing was placed.
