# Fold-absence class: independent search (Plan 00266, class 2 of 2)

The dispatch named the class in prose only (no rule text or pattern), so the search started from the class description. I did not open src-go/qa/rules or CLAUDE/GoProjectRules.md, and I ran no detector or linter. The throwaway scanners I wrote are under untracked/scratch/fold/ (not committed).

Scope: all first-party Go under src-go and src-go/qa (vendor, rules and testdata excluded; tests excluded from the review). Also helpers/, files/, scripts/ and run.bash.

## 1. Originating instances (history, read with git show)

| Site | Callee | What it did |
|---|---|---|
| 5f561ee8c^:src-go/internal/conversation/seatrecord.go:658-660 | transcript.For | any err became "the conversation %s has no transcript on this host: %s is not there" |
| 5f561ee8c^:src-go/internal/conversation/seatrecord.go:711-715 | transcript.For | any err became SeatError{CaseNoTranscript}, "... has no transcript ... is not there" |
| conversation.go ~267 | transcript.For | wrapped errNoTranscript and err with %w, folding every error |

I read the seatrecord.go lines in `git show`. I did not re-read the old conversation.go. In the current tree the same three sites test `errors.Is(err, transcript.ErrAbsent)` (seatrecord.go:663, 724; conversation.go:268). They are no longer instances.

## 2. Instances in the current tree

Confidence is "confident" (carries the hazard) or "unsure". "T" is text search, "R" is reading, and "AST" is a go/ast scan I wrote, which I count as reading-assisted. Every site below is `if err != nil` (or `statErr != nil`) with no errors.Is, errors.As, IsNotExist or fsx.Absent on that err.

### 2a. File-system calls that report absence

| # | file:line | Code, and the error kind folded | Caller does | Conf. | Found by |
|---|---|---|---|---|---|
| 1 | src-go/qa/deployeddrift/run.go:405 | `if _, err := fs.Stat(r.fsys, p.play); err != nil { return fatalf("pair %s: the play that deploys it is missing: %s", ...) }`. Stat can return ENOENT, EACCES, ELOOP, ENOTDIR. err is dropped. | fatal gate failure naming a missing play | confident | AST+R |
| 2 | src-go/internal/vmtest/fetch.go:75 | `expected, err := checksumEntry(...); if err != nil { return failf("%s has no SHA256 entry for %s", ...) }`. checksumEntry returns the os.ReadFile error or errors.New("no single entry"), so two kinds. err is dropped. | fails the fetch | confident | AST+R |
| 3 | src-go/internal/vmtest/freshness.go:83 | `body, err := os.ReadFile(f); if err != nil { return "", failf("no %s; deploy the lab first", f) }`. The Stat just before it succeeded, so the error here is a read error. err is dropped. | fails and tells the user to redeploy | confident | AST+R |
| 4 | src-go/internal/vmtest/lab.go:171 | `os.ReadFile(envPath)` err becomes `failf("no %s; deploy the lab with %s first")`. err is dropped. | fails | confident | AST+R |
| 5 | src-go/internal/vmtest/member.go:397 | `os.ReadFile(portFile)` err becomes `failf("no member %s is up (no %s); start one with ...")`. err is dropped. | fails | confident | AST+R |
| 6 | src-go/internal/setuprclone/app.go:253 | `if _, err := os.Stat(...); err != nil { return r.failf("%s is missing: %v", rel, err) }`. The cause is printed but "missing" is asserted. | fails | confident | AST+R |
| 7 | src-go/internal/teamchat/migrate/v1/record.go:195 | `os.Lstat(base)` err becomes `fmt.Errorf("teamchat-admin's state root %s is missing (v2's play makes it): %w", ...)`. Wrapped, same shape as the original. | returns the error | confident | AST+R |
| 8 | src-go/internal/stt/recording.go:94 | `info, err := os.Stat(abs); if err != nil { a.say(p + " is not there: " + err.Error()); return errFailed }` | prints and fails | confident | AST+R |
| 9 | src-go/internal/rclonerc/rclonerc.go:58 | `data, err := os.ReadFile(path); if err != nil { return advise("rclone RC credential file not found: %s ...") }`. err is dropped. | advises deploying the play | confident | AST+R |
| 10 | src-go/internal/consumer/app.go:565 | `vaultPresent(file)` (Stat error, or errVaultEmpty) becomes `failf("The vault password %s is missing (%v)...")`. Two kinds, with the cause printed. | fails | confident | AST+R |
| 11 | src-go/internal/ccylimits/ccylimits.go:192 | `slice, err := readRegular(unit)` returns the Stat error, a "not a regular file" error, or the ReadFile error. The branch says "%s is not installed (%s is missing)". err is dropped. | `&Refused{...}` that blocks a launch | confident | AST+R |
| 12 | src-go/internal/teamchat/element/element.go:459 | `fi, err := os.Lstat(path); if err != nil { return fmt.Errorf("%w: no consent recorded at %s (%w)", ErrRefused, path, err) }`. Wrapped with %w, as the original was. | refusal (fails closed) | confident | AST+R |
| 13 | src-go/internal/teamchat/element/element.go:492 | `os.Lstat(dir)` err becomes `"%w: no consent recorded (%w)"` | refusal (fails closed) | confident | AST+R |
| 14 | src-go/internal/teamchat/member/client/reach.go:90 | `root, err := homefs.Open(r.Dir(), homefs.Private); if err != nil { return exits.New(exits.CodeNoSession, nil, msgNoSession) }`. msgNoSession reads "this is not a teamchat session: TEAMCHAT_RUNTIME is not set". Open can return a pathError (any errno), ErrConfig, or an owner/mode failure from checkDir. The same function two lines on does test `errors.Is(err, fs.ErrNotExist)` for the read. | exits as "not a session" | confident | R (via scan3 on the call) |
| 15 | src-go/internal/teamchat/member/whoami/whoami.go:66 | `homefs.Open(run.Dir(), ...)` err becomes `CodeNoLink, msgNoStatus` ("this session's teamchat has no status.json yet..."). Line 73 of the same function does discriminate ErrNotExist for the read. | exits "no status yet" | confident | R |
| 16 | src-go/internal/teamchat/member/client/nolink.go:48 | `homefs.Open` err becomes `Down{State: DownFailed}`. The doc comment says "a run directory it cannot open is the keeper gone". That is an absence reading for every error, but as a state, not a message. | the caller treats the link as failed | unsure | R |
| 17 | src-go/internal/teamchat/member/statusline/segment.go:105 | `homefs.Open` err becomes `runFacts{}`. The doc says "cannot be opened is a link not held". | the status line shows the link as not held | unsure | R |

### 2b. Non-file-system calls

| # | file:line | Code, and the error kinds the callee can return | Caller does | Conf. | Found by |
|---|---|---|---|---|---|
| 18 | src-go/internal/ghlogin/ghlogin.go:85 | `res, err := r.Run(ctx, gh auth token ...); if err != nil { return fmt.Errorf("gh holds no token for %s: %w", login, err) }`. Run can return NotInstalledError, ExitError (non-zero exit), a start failure, or a ctx error. Only a non-zero exit plausibly means "no token". | returns the error | confident | AST+R |
| 19 | src-go/internal/ftpcamera/upload.go:263 | `Runner.Run(findmnt -T mount -t fuse.rclone)` err becomes "%s is no longer served by an rclone mount: %w". findmnt exiting 1 means not mounted. A missing findmnt or a start failure also lands here. src-go/internal/rclonerc/rclonerc.go:123 discriminates the exit code for the same tool and is correct. | upload step fails | confident | AST+R |
| 20 | src-go/internal/teamchat/member/guest/identity.go:101 | `acct, err := sys.LookupName(...); if err != nil { return identityError(msgNoAccount, name) }`. msgNoAccount reads "guest user {} has no passwd entry". LookupName wraps os/user.Lookup, which returns UnknownUserError, or other errors from the lookup itself. | refuses the identity | unsure (it fails closed, but the wording is wrong for the second kind) | R |
| 21 | src-go/internal/teamchat/host/lxc/apply.go:366 | `origin, err := r.d.Origin(ctx, id); if err != nil { return &host.Error{... fmt.Errorf("team %s has no install stamp: %w", id, err)} }`. Origin is a func field, wired to health.Stamps{}.Origin (wire/lxc.go:53). I did not read that callee. | apply step fails | unsure (callee unread) | AST |
| 22 | src-go/qa/python/ruff.go:165, 175, 182 | `json.Unmarshal(raw["filename" / "location" / "message"], &x); err != nil` becomes "has no filename / location / message". A missing key gives "unexpected end of JSON input", and a present key of the wrong type gives UnmarshalTypeError. Line 165 drops err. | gate fails | unsure (the two kinds are both malformed input) | AST+R |
| 23 | src-go/internal/wsimedia/app.go:707 | the decode err becomes errors.Join("no CanPause in the reply", err). The kinds are bad JSON and a wrong type. | returns the error | unsure | AST+R |

Probe-by-running forms (runTool and proc were not read, so I cannot say what error kinds they return):

| # | file:line | What it says | Conf. |
|---|---|---|---|
| 24 | src-go/qa/bash/discover.go:23, 30 | "shellcheck not installed (%w)", "bash not installed: %w" | unsure |
| 25 | src-go/qa/js/node.go:21 | "node not installed ..." | unsure |
| 26 | src-go/qa/python/ruff.go:20, 28 | "ruff not installed (%w)", "python3 not installed: %w" | unsure |

Hedged messages that print err but name both readings:
- src-go/internal/reclaim/actions.go:304: "(nothing unused, or preview unavailable: err)".
- src-go/internal/reclaim/actions.go:412: "(trash empty or unavailable: err)".
Both are unsure, probably not instances.

### 2c. exec.LookPath folded to "not installed" / "not on PATH" / "NOT FOUND"

Every LookPath field in the tree is `exec.LookPath` (set in cmd/*/main.go and in the freeze, convert, nord and similar entry points). `exec.LookPath` for a bare name returns ErrNotFound, or ErrDot when the name resolves only relative to the current directory. For a name containing "/" it returns the stat or permission error. Every site below is `if _, err := X.LookPath(name); err != nil` with no examination of err, and the constant names I checked are bare. So the hazard is narrow (ErrDot, or a slash in the name), but the shape is exactly the class. The correct precedent is src-go/internal/execx/exec.go:102, which tests `errors.Is(err, exec.ErrNotFound)` and otherwise returns `find %s: %w`.

All of these are "unsure" for hazard and "confident" for shape. The set is:
- ghaccount/app.go:294
- lxcfreeze/engine.go:72 (appends to the missing list) and :84
- lxcfreeze/lister.go:149
- netpolicy/app.go:190 (lookErr)
- nord/checks.go:48, 66
- podfreeze/engine.go:77
- rclonecache/app.go:88
- rclonetail/app.go:150
- setuprclone/app.go:247, 305
- teams/chooser/chooser.go:300
- teams/chooser/consent.go:76
- teams/chooser/summary.go:103
- teams/chooser/widen.go:35
- teams/create/wizard.go:262
- teams/lxcadd/adder.go:341
- teams/ops/takedown.go:72
- watermark/app.go:185, 188 ("missing tool: ...")
- wsi/prepare.go:151 (sets path = "NOT FOUND" for display)
- wsi/transcribe.go:160
- open/mime.go:76 and open/desktop.go:45
- convert/app.go:165
- ccylaunch/front.go:537, 549
- tmuxccy/start.go:59, 63 (via panes.go:133 requireTool, which wraps "find %s: %w" and the caller then says "not installed")
- qa/toolchain/versions.go:116, 144
- qa/changed/run.go:275 ("%s not found: %w")

That is about 38 call sites. I took open/desktop.go:45 and convert/app.go:165 from the AST scan output and did not open their code.

Boolean forms over LookPath with the same shape and no literal: open/handlers.go:212 (`onPath`) and ccylaunch/tokenusage.go:206 (`found`).

### 2d. Boolean "exists" helpers (no message literal)

These are `return err == nil && info.IsDir()` and similar. They fold every Stat error into "not a directory / not there". They sit outside the class text because no absence message is returned, so I list them without judging:
- ccyenv/ccyenv.go:38
- ccylaunch/tokenusage.go:211
- ccylaunch/hostdirs.go:51
- ccystart/ccystart.go:249
- ftpcamera/sort.go:88, 93
- matrixclients/list.go:367
- metadeploy/list.go:118
- pingbus/statusline/statusline.go:317
- rclonecache/app.go:234
- stt/recording.go:143
- sessions/restore.go:334 (the doc says a dangling link counts as off)
- vmtest/hostonly.go:37 (the doc says "a missing list is never permission")
- sessions/restore.go:740 (`readable`)

Silent skips on a Stat or Read error, with no literal:
- rclonerc/rclonerc.go:204, 211 (`continue`, for a /proc entry that vanished or any other error)
- ftpcamera/prune.go:45 (`continue`; I did not open it)

## 3. Checked and not an instance

- Every branch in src-go/internal/conversation now goes through errors.Is on ErrNotExist, errNotRecorded, errNoTranscript or ErrAbsent.
- transcript/transcript.go (absent() only after errors.Is(..., fs.ErrNotExist)).
- sessions/restore.go:179-185 (a guard with fsx.Absent runs before the branch).
- teams/login/v2open.go:131-135 (errors.Is guard first).
- tmuxccy/tmuxccy.go:176 and panes.go:91 (goneAnswer).
- rclonerc.go:123 (exit-code check).
- ui/choose.go and ui/picker.go (exit-code switch).
- ccclaude/app.go:101 and ccproject/app.go:117 (execx.IsNotInstalled).
- lightning/entries.go:124 (isRefusal).
- teamchat/migrate/v1/export.go:335 (errors.AsType).
- checkoutpin/command.go:158 (resolveSource returns an `exists` bool).
- v2wizard/remove.go:96 ("could not be read, so it is not known" is worded honestly).
- engine/recv.go:350 ("has no record" means the record would not encode).
- containerimages/prune.go:811 ("is not recorded" means a write failed).

About 60 further text hits use "is not a number / a URL / a team id / an object". They are validation messages, not absence.

## 4. What each technique found

Text search found:
- The first-pass list of sentinel names and absence literals. The sentinel names are `transcript.ErrAbsent` and the conversation-package errors.
- The "is missing" and "not there" strings in rclonerc.go, record.go, recording.go and setuprclone.
- The Python and bash hits (section 6).

Text search could not tell a guarded branch from an unguarded one. Of the roughly 900 literal hits, most are guarded or are validation.

Reading, via my AST scan, found what text could not:
- Instances whose message sits in a named constant (msgNoSession, msgNoStatus, msgNoAccount). Grep for absence words never sees them. They came from scan3, which flags `err != nil` bodies that never use err and whose call was a Stat, Read, Open or Lookup, and from reading the constants.
- Instances where err is dropped and the literal is a format with no absence word in the usual list ("no %s; deploy the lab first").
- The bool and `continue` variants.
- The `if err != nil` bodies that use err only to print or wrap it.

The AST scan can only be as good as its word list (see section 7).

## 5. Searches and queries used

- Text: grep -rniE over src-go --include=*.go, excluding vendor and rules, for these literals (case-insensitive):
  - not there, does not exist, doesn't exist, no longer exist(s), not found, no such, gone, absent, no transcript, not recorded, nonexistent, not present, no record, is missing, are missing, missing
  - sentinel names matching (Err|err)...(Absent|NotExist|Missing|NoTranscript|NotRecorded|NotFound|NoSuch|Gone|Nothing)
- AST scan 1 (untracked/scratch/fold/scan.go): every `if X != nil` whose body holds a string literal or sentinel matching the absence words and that has no errors.Is, errors.As, IsNotExist or Absent call in the body. 171 hits, 130 in non-test code.
- AST scan 2 (scan2.go): a second word list ("cannot find", "not installed", "not running", "has no", "not set", "unknown" and others). It added about 93 hits, which I read.
- AST scan 3 (scan3.go): `err != nil` bodies that never mention err and whose preceding call is Stat, Lstat, ReadFile, ReadDir, Readlink, Open, OpenFile, LookPath, Access, Find, Lookup, Read, Load, Get or Resolve. 82 hits, all read.
- grep for `return err == nil` and `err == nil` helpers.
- Python: an ast scan of `except Exception/BaseException/OSError/IOError/bare` handlers with absence-word literals, over helpers/, files/, scripts/ and playbooks/.
- Bash: grep for `|| echo/die`, `if !`, `then` lines near absence words in scripts/, files/ and run.bash.
- Reads: the old seatrecord.go via git show, and about 45 callees and sites in the current tree (listed in sections 2 and 3).

## 6. Python and bash

Python:
- Broad handlers with an absence-word literal: 3 (helpers/pingbus/hooks.py:999, helpers/pingbus/notify.py:126, helpers/vmtest/bridge_run.py:379). All three look at errno/strerror or call isinstance in the handler body.
- Unexamined handlers of this shape: 0.
- helpers/agent_bus/bridge.py:54 matches `"does not exist" in err` against stderr text. That is string matching on the message, not an errno check.
- I did not scan narrow `except FileNotFoundError` handlers (these discriminate), `except subprocess.CalledProcessError`, or `except (A, B)` tuples naming no broad class.
- About 14 `unlink(missing_ok=True)` hits are unrelated.

Bash:
- Non-test, the `[ ! -f/-d path ] ... "is missing / is not a directory"` shape: 3.
  - files/var/local/claude-yolo/lib/container-limits.bash:86-87 (`[ ! -f "$CCY_AGENTS_SLICE_UNIT" ]` then "is not installed ... is missing"). This is the bash twin of #11.
  - files/var/local/claude-yolo/lib/host-paths.bash:42-43 ("is not a directory").
  - files/var/local/claude-code/cc-teams.bash:116 (`type -P` fails, then "is not installed").
- scripts/mark-branches-superseded.bash:132 (`command -v ... || die "required tool not found"`) is a pure probe whose only failure is not found.
- Test suites: about 19 `[ -e x ] && echo present || echo absent` assertions in scripts/test-*.bash. A stat error reads as "absent". These are test display, not production.

## 7. Could not check

- Callees I did not read: health.Stamps.Origin (#21), qa runTool/proc (#24-26), homefs.checkDir beyond the Open signature, the user.Lookup wrapper's other error kinds, and the argument of every LookPath site beyond the constants I saw.
- My AST word lists only match message text. A message built by a helper that takes the error and returns text (a `why(err)` function, a switch on the callee, or a table of messages) is missed. So are `err == nil` with an else branch, and `switch` or `default` cases that assert absence.
- Absence asserted by a constant I did not recognize. msgNoSession-style constants were found only because the call before them was a Stat, Read, Open or Lookup. A constant after another kind of call, for example a parse or a network call, could be missed.
- Test code: 41 AST hits in *_test.go were not reviewed. Vendor and src-go/qa/rules were excluded by instruction.
- The Python scan covers only broad handlers, and bash was grepped, not parsed.
