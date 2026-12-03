# SPEC: add a seat from its own checkout

The intended behaviour of `ccy-teams seats add <team> [--host] [--human-text]`, of the launch's
in-process add (`Adder.NewSeat`, register R5), and of the serving side they reach
(`teamchat-admin member serve`, `member add --seat next`, `member list`), as Plan 00269's D1-D5
design them. Each expectation is numbered and testable through fakes: the runner (`execx`), the
issuer, the pools, the status record, the declaration reader and the `ui` prompt seam. Built test
first: each expectation's test is written and seen red before its code (src-go/CLAUDE.md, "How a
port is built").

Placeholders: team A, the laptop (the machine the seat will run on), the serving host (the
machine whose homeserver serves team A), `<route>` (an entry in the owner's own ssh
configuration), `<repo>`, `<site>`, `<type>`.

The old tools are read only for requirements: today's `seatadd` (local issue through password
sudo), the documented hand pipe (`docs/agent-bus-cross-network.md`, "A member on another
machine") and another repository's two scripts. Departures from them are marked **Departure**.

## 1. Inputs

- **S1. Arguments.** `seats add` takes exactly one team (`paths.ParseTeamID`) and the flags
  `--host` (a host `cc` seat, type `host`; otherwise type `podman`) and `--human-text` (the seat
  takes the humans' text; default no). Anything else, a second team or none is 64 with one line
  naming the fault, the usage line and `ccy-teams --help`. Nothing else is read from argv: no
  seat number, handle, route, password or credential kind is ever an argument.
- **S2. The checkout** is the working directory, as the launch sees it. Its prefix is
  `<repo>+<site>.<type>`: repo by `guestfacts.RepoName` (origin's last component, else the
  checkout's base name), site the machine's declared `teamchat_site` (else `guestfacts.DefaultSite`;
  no hostname is read), type from `--host`.
- **S3. The route** to a team served elsewhere is read from the team's `teamchat_teams` entry in
  this machine's host_vars (`served_by`, D2), never asked, never kept in a seat store, never
  taken from the environment.
- **S4. The launch's add** (`Adder.NewSeat`) takes the team the launch names, the launcher's
  member type (`podman` for `ccy`, `host` for `cc`) and the working directory; it never takes
  `--human-text` (a launched seat takes no human text).

## 2. The decision table (D1-D5)

Judged in this order, before anything is issued. "Status record" is the team's
`status.Record` on this machine; "entry" is the team's `teamchat_teams` entry.

| Case                   | What this machine holds                                                    | The verb                                                                   | Exit |
| ---------------------- | -------------------------------------------------------------------------- | -------------------------------------------------------------------------- | ---- |
| **local**              | a status record                                                            | issues here through `SudoIssuer` (unchanged route), places                 | 0    |
| **remote**             | no status record; an entry with `served_by`                                | checks the route, issues over it through `SSHIssuer`, places               | 0    |
| **removed**            | no status record; an entry with `state: absent`                            | refused, naming the removal (R59, `system.ErrTeamGone`)                    | 78   |
| **declared, not here** | no status record; an entry present with no `served_by`                     | refused, naming the missing install and the play that installs it (R59)    | 78   |
| **undeclared**         | no status record; no entry                                                 | refused, naming the entry to add to host_vars (S11)                        | 78   |
| **no sudo rule**       | remote, and the serving host's `sudo -n` asks a password                   | refused, naming D1's rule and that the serving host's own IaC declares it  | 78   |
| **route down**         | remote, and the route check fails                                          | refused, naming the route entry and ssh's own one-line reason              | 1    |
| **lost**               | an enrolled handle under this checkout's prefix in no pool on this machine | asks the owner in words (S30); yes reissues and places, no adds a new seat | 0    |
| **held elsewhere**     | an enrolled handle in another checkout's pool on this machine              | never offered, never reissued; the add takes a new seat                    | 0    |
| **race**               | two adders at once                                                         | none: the serving side chooses under its lock (S20; S25's retry retired)   | 0    |
| **cancelled**          | the owner answers Esc or ctrl-c at a question                              | nothing issued, nothing placed                                             | 130  |

- **S5.** The table is one function of the facts above, tested row by row with each fact a fake;
  no row reads the words of another program's error.
- **S6.** A source that cannot be read (the status record, host_vars, a pool) is 1 naming it,
  never a row of the table (`system.Life`'s rule).
- **S7. local** keeps today's behaviour, with the number chosen by the serving side (S20).
- **S8. remote** runs the route check (S12), then the issue (S13), then the place (S26), in that
  order; a failure at any step stops the run and the later steps do not run.

## 3. The route (D2)

- **S9. `served_by`** on a `teamchat_teams` entry is a string that names an ssh host alias: one
  token of `[A-Za-z0-9._-]`, 1-64 bytes, not starting with `-` (so it can never be read as an ssh
  option). The strict reader (`teamchat/declare`) accepts it only beside `team` and `state`, and
  refuses it beside any install field (`port`, `networks`, `humans`, `coordinator`, ...), naming
  both fields.
- **S10.** `system.Life` answers a fifth case, served elsewhere by a declared route: its seats can
  be taken, and the route is part of the answer. Seats already placed for an undeclared remote
  team keep today's "no record and no entry" answer.
- **S11. undeclared** is refused 78: "Team A has no status record on this machine and host_vars
  does not say which machine serves it. Add `served_by: <ssh host>` to its teamchat_teams entry in
  \<host_vars file>, then run this again." **Departure:** today's refusal prints a hand pipe with
  `member add ... | teamchat seat place-issued`; it goes (R90's class: a command a person must
  complete).
- **S12. The route check** runs `ssh -T <route> /usr/local/sbin/teamchat-admin version` (no sudo,
  `ClassAny`). A failure is "The serving host of team A could not be reached over ssh (<route>):
  \<ssh's last stderr line>", 1. Nothing is issued.

## 4. The issue

- **S13. `SSHIssuer`'s argv** is exactly `ssh -T <route> sudo -n /usr/local/sbin/teamchat-admin member serve`:
  never `ssh -t`, no other argument, nothing secret, the route as given by S9. The request
  (S15) is its stdin. Its stdout is the answer, held in memory; its stderr is kept for a
  failure only.

- **S14. No password is asked, fed or held.** `sudo -n` never prompts. After the route check
  and before the issue, the verb asks the serving host whether the rule is there:
  `ssh -T <route> sudo -n -l /usr/local/sbin/teamchat-admin member serve`. ssh's own failure
  (exit 255) is S12's refusal; any other non-zero exit means sudo would want a password, and the
  verb refuses 78: "The serving host has no rule that lets your login issue seats without a
  password. Its own IaC adds this sudoers rule:
  `<owner-login> ALL=(root) NOPASSWD: /usr/local/sbin/teamchat-admin member serve`". The
  case is told by exit codes, never by matching sudo's words.

- **S15. The request** is one JSON object on stdin, at most 4 KiB, decoded strictly (no unknown,
  repeated or missing key, nothing after the value):

  | Key          | Type             | With op       | Value                                                           |
  | ------------ | ---------------- | ------------- | --------------------------------------------------------------- |
  | `v`          | integer          | all           | exactly 1                                                       |
  | `op`         | string           | all           | `add`, `reissue` or `list`                                      |
  | `team`       | string           | all           | a `paths.ParseTeamID` team                                      |
  | `prefix`     | string           | `add`, `list` | a `proto.ParsePrefix` prefix whose type is `podman` or `host`   |
  | `avoid`      | array of strings | `add`         | seat parts (S20), at most 64, each a valid seat part            |
  | `human_text` | boolean          | `add`         |                                                                 |
  | `handle`     | string           | `reissue`     | a member handle whose type is `podman` or `host`, not the probe |

  It holds no secret. The credential kind is not a key: `member serve` always asks for
  `password`.

- **S16. `member serve` refusals**, each before any work, 64 with one line naming the key or
  value and nothing on stdout: any argument at all; an empty stdin; a stdin over the cap; not
  strict JSON; content after the value; a key the op does not take; a missing key; an `op`
  outside the three; a type other than `podman` or `host` (so no `lxc` kind and no token is
  reachable); the probe handle. A stdin nothing arrives on is given up on at
  `stdinread.PipedGiveUp` (`project_stdin_seam`).

- **S17. `member serve` runs** exactly one of `member add --team T --prefix P --seat next --avoid <parts> --kind <type> --human-text <bool> --credential password`, `member reissue --team T --handle H --credential password` or `member list --team T --prefix P`, in process (the verbs'
  own functions, not a child `teamchat-admin`), and answers what that verb answers, with its exit.

- **S18. The sudoers rule** D1 gives is exactly
  `<owner-login> ALL=(root) NOPASSWD: /usr/local/sbin/teamchat-admin member serve`: one
  command line, its arguments matched whole: no wildcard, and no `""` (which means "no
  arguments" only as a Cmnd's whole argument list, so after `member serve` it would match
  nothing). This repository installs no sudoers rule; the docs give this line as the
  serving host's IaC to declare. A test holds the docs' line to the argv of S13.

- **S19. A failure of the issue** carries `ssh`'s exit and the last line of stderr, never stdout
  (which may hold a credential on a partial answer). Stdout is cleared on every failure path.

## 5. The number (D3)

- **S20. `member add --seat next --avoid <parts>`**: the serving host chooses the lowest number
  under the prefix that the roster keeps for no handle (in any state, n2d-D3) and that is not in
  `--avoid`, under its own team lock, claims it, and answers its handle. `--avoid` is the seat
  parts this checkout's pool already uses (a launch chooses by seat part alone). `--seat next`
  takes `--avoid` (comma-separated, distinct, at most 64; the child's request carries it as an
  array, `avoid`); `--seat <n>` refuses it (64). The local path uses the same, so the choice
  has one home, on the serving side (`apply.nextFree`; `seatadd`'s `freeHandle` is removed). A pending add numbered under the prefix on a seat not
  avoided is the same verb asked again (n2d-D15): a `next` after a crash finishes that seat and
  answers its credential, never leaving it enrolled with no holder. **Departure:** SPEC-n2d MO4
  said "there is no `--seat next`"; this plan brings it back for pool seats only, chosen under
  the lock (n3b-D2's reason, LXC entries that declare their seat, is untouched), and Task 2.1
  amended MO4, MO5, n2d-D15 and n2d-D21.
- **S21.** No number is free under the prefix: refused 70 naming the prefix's limit, in words
  ("team A has no free seat for this repository on this machine").
- **S22. The issued document** names the handle the serving side chose; the laptop checks that
  the document's handle is under its prefix and its seat part not in `--avoid`, else refuses
  ("the serving host answered a seat that is not this checkout's") and places nothing.

## 6. The typed refusal (Task 1.2)

- **S23. A refusal of a handle's state is typed.** `apply` answers `*apply.StateRefusal{Op, Handle, State}` for every refusal of MO3 that is about the handle's roster state: an `add` of
  a handle `enrolled`, `parked`, `lost`, `retired` or `claimed`, and a `return`, `reissue`,
  `park`, `retire` or `set` of a handle in no state the verb takes, or not a member (`State`
  empty). Its message is the one MO3 already gives. It is a refusal (70), as before.
- **S24. The child answers it** as the error class `state`, its error object carrying `handle`
  and `state` beside `class` and `message` (`state` may be empty only for "not a member"; both
  keys are present only with class `state`). Root decodes the two keys strictly, maps the class to
  70, and prints them in the document's `error` object: on a failure the document root prints
  is `{"v":1,"changed":[...],"error":{"class":"<class>","handle":"<h>","state":"<s>"}}`,
  `handle` and `state` only with class `state`. The message stays on stderr. A caller tells the
  cases by `class` and `state`, never by the message. **Departure:** SPEC-n2a CC5 and CC6 fix
  the child's error object as exactly `class` and `message` with five classes, and SPEC-n2d CV3
  gives root's document as `{"v":1,"changed":[...]}` with no `error` member; this amends all
  three (a sixth class, two keys under it, and an `error` member on root's failure document).
- **S25. `seatadd` recognises it.** An issuer that reads the document's error object answers
  `*seatadd.Refused{Handle, State}`. **Retired by Task 2.1:** with the number chosen under the
  serving side's lock (S20) no add races another, so `Add` reports every refusal as it is (1)
  and asks nothing again; the recovery below held only while `seatadd` chose the number itself.
  Until then, `Add` given a `Refused` for the handle it
  asked, in any state, takes that number as taken and chooses again with that seat part avoided: at
  most three tries, then 1, "another adder took each seat chosen; run this again", with the last refusal. A `Refused`
  for any other handle, and any other failure, is 1 with the serving side's message.
  Any state counts because `freeHandle` (removed by Task 2.1) avoided every number the roster keeps in any
  state: a refusal of the asked handle means the roster changed since the status record was read
  (another adder, enrolled or still `claimed`), so the number is not this run's. A `claimed`
  handle left by an earlier run that did not finish is not abandoned: SPEC-n2d MO5 completes its
  pending add when any later verb runs. **Departure:** today a race is reported as `member add`'s
  words and the run ends.

## 7. The place and the secret

- **S26. The place** is `placeissued.Place` in process for this checkout's pool, under the
  allocation lock; the document is handed as a reader over the bytes in memory and the bytes are
  cleared (`clear`) when the run leaves the function, on every path.
- **S27. Secrets.** The issued answer is never in argv, never on a screen, never in a file
  outside the pool, never in an error or a note. `ssh`'s argv holds no secret (S13). A test runs
  every path (ok, each refusal, each failure) with a fake answer holding a marker secret and
  asserts the marker in no argv, no stderr, no stdout and no file but the pool record.
- **S28. Issued but not placed.** The seat stays enrolled on the serving host with its handle
  in no pool here: the run refuses 1, "A seat of team A was issued for this checkout but could
  not be placed here: <cause>. Run `ccy-teams seats add A` again at a terminal; it offers to
  recover that seat." (`ccy-teams seats add A --host` for a host seat, so the next run looks
  among the host seats.) The next run at a terminal finds it as **lost** (S30); headless it is
  S33's refusal. **Departure:** the old message printed a `member reissue --handle <handle>`
  pipe (R90's class).

## 8. Recovery of a lost seat (D4)

- **S29. `member list --team T --prefix P`** (ClassRoot, read-only, reached through `member serve`'s `list`) answers one JSON document: each handle under the prefix with its `state`, its
  enrolment time and its last activity (ms since the epoch, or null), and nothing secret. The
  document is `{"v":1,"team":T,"prefix":P,"members":[{"handle","state","enrolled_ms","last_active_ms"}]}`,
  sorted by handle. `enrolled_ms` is an enrolled handle's roster `since_ms` (the add's time, or the
  last park's for a member parked and returned), null in any other state. `last_active_ms` is an
  enrolled handle's `last_active_ms` in the team's status record (PLAN.md decision 3.1-a), null
  with no record, no row or no time there, or in any other state; a null is "no record yet",
  never "never". A status record that cannot be read fails the list.
- **S30. Classification.** Each `enrolled` handle under this checkout's prefix is: in this
  checkout's pool (held here: nothing to do); in another checkout's pool on this machine
  (`seatcheckouts`: never touched, never offered); in no pool on this machine (lost here). Only
  a lost-here handle is offered.
- **S31. The question**, at a terminal, through the `ui` prompt seam with a heading (`flow.Here`
  crumbs): "A seat of team A for this repository on this machine was enrolled on <date> and was
  last active on <when>, but its credential is not on this machine. Give it a new credential? It
  keeps its history; anything still signed in with the old credential is signed out." A null last
  activity reads "has no record yet of when it was last active". The two
  choices are named rows: "Recover that seat" and "Add a new seat". Several lost seats are one row
  each, told apart by enrolment and last activity ("last active: no record yet" for a null), never
  by number.
- **S32. Recover** runs `member serve`'s `reissue` for that handle and places it (S26); the
  handle is never shown as a thing to type.
- **S33. Headless** (no terminal on stdin or stderr, a restore): nothing is chosen; with a lost
  seat the run refuses 78: "A seat of team A this checkout used before is enrolled but not on
  this machine. Run `ccy-teams seats add A` at a terminal to choose: recover it, or add a new
  one." With no lost seat a headless run adds a new seat.

## 9. What the person sees

- **S34. No seat number, no handle to type.** No note, question or refusal of these paths
  names a seat number, a handle as an instruction, or a command line a person must complete. The
  seat is named as "a new seat of team A for this checkout" and the result as the launch line
  `ccy --teams <seat>@A` or `cc --teams <seat>@A` on stdout (the payload a script reads, which the
  person does not type: a bare `ccy --teams A` or `cc` in the checkout finds it). R90's detector
  (Plan 00265 Task 4.2) holds this. **Departure:** today's first note prints the seat number and
  the handle.
- **S35. Notes** go to stderr, one line each, in words: "Issuing a new seat of team A on the
  serving host (<route>)...", "Placing it in this checkout...", "The seat is in this checkout;
  start it with: ccy --teams A". A stderr that cannot be written fails the run at its end (as
  today).
- **S36. Exit codes**: 0 placed; 1 a failure (unreachable route, a refusal from the serving side,
  a place that failed, a source that cannot be read); 64 usage; 78 a configuration the owner
  changes (removed, declared-not-here, undeclared, no sudo rule, a lost seat headless); 130
  cancelled at a question. Another program's exit code is never handed on as the verb's own
  (`project_child_exit`).

## 10. The launch

- **S37. `Adder.NewSeat`** takes the same path as `seats add` for the launcher's kind: local,
  remote and lost alike, with S31's question at a terminal. A remote team no longer ends the
  launch 78; the cases that refuse still refuse with the same words and exits as S36.
- **S38.** `cc` or `ccy --teams A` in a checkout with no seat of team A, on a machine where team
  A is declared `served_by`, asks before issuing: "This checkout has no seat of team A. Fetch one
  from the serving host (<route>)?", named rows "Fetch a seat" and "Cancel". Headless, it refuses
  78 naming `ccy-teams seats add A`.
- **S39.** A team `system.Life` calls gone (removed, declared-not-here) is never offered a seat,
  and this path never deletes a seat (R75's `seats forget` does).
- **S40. A running container's network policy.** Reported by another team's seat, not checked
  here: a running ccy container's network policy holds only the buses resolved at its launch, so
  a seat of a team whose bus is elsewhere, added to a container already running, cannot reach its
  homeserver, and `ccy-teams session add` fails when the seat is not held within its 10 s apply
  bound (`internal/teams/hot`). The one-step add that puts a seat into a running container
  either widens that container's policy for the team's bus or refuses before issuing anything,
  78, naming the missing policy entry and the command that adds it; it never issues and places a
  seat the container cannot reach. The intended widening is the one `ccy --connect` makes for
  live sessions, to be confirmed for a team's bus before it is relied on. Not built in Phase 1;
  tracked upstream in the ccy tooling's issue tracker.
