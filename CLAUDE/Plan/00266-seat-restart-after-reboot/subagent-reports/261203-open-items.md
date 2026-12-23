# Plan 00266 open items: the class "a path that could not be looked at is taken for absent"

Nothing was committed. All paths are under `src-go/` unless they start with `CLAUDE/`. Red runs
used a self-pointing symlink (ELOOP, works as root). Test output was read from files under
`untracked/scratch/`.

## 1. `vmtest` `readable` (R2)

Callers read (every one, by line, before the change): `build.go:176` (picks which file's size the
disk floor uses), `build.go:533` (moves the LUKS passphrase beside the base), `fetch.go:174` (key),
`lab.go:218,220,222` (deployed files), `steps.go:201` (fixture), `run.go:95` (checker),
`run.go:150`, `member.go:310` (base present), `run.go:237` (passphrase), `freshness.go:46`
(kickstart), `:246` (glob matches), `:304`, `:394` (base present), `verify.go:32`,
`member.go:412` (keys), `hostonly.go:92`, `:147`.

Decision: the Part B sentence cannot be written for the yes/no. A `false` was taken for absence by
the callers in three ways that give a wrong decision, not only a wrong message:

- `steps.go:201` took it as "this scenario prepares nothing" and ran the scenario unprepared.
- `run.go:95` passed over the scenario's own checker for its profile's, and the run passed with the
  wrong checker (red output: `exit 0, want 1`, verdict pass).
- `freshness.go:394` (ensure-base) took a base it could not look at as not built and went on to
  download and rebuild over it (red output: curl was run).
- `build.go:176`, `:533`, `freshness.go:246` also decided on the yes/no (floor size, passphrase left
  behind, base dropped from the list).

The rest said "no X; deploy the lab" or "is absent" for a path that is there.

Fix: `readable` is gone. `haveFile(path) (bool, error)` (`lab.go`) is false with no error when the
path is absent (`fsx.Absent`: not there or below a file), and an error naming the path when it
could not be looked at, is not a regular file or cannot be opened. `requireFile`, `haveFiles` and
`needDeployed` are its callers' forms. Every caller above now carries the error; the absent
messages are unchanged byte for byte (the existing tests that pin them still pass).
`hostonly.go:92` keeps its "is not readable" text after a stat that already read its error, and now
appends the cause (`readableErr`). `retention_test.go` and `readable_test.go` follow the new form.

Red tests (`vmtest/unlookable_files_test.go`, all five seen red before the change, green after):
`TestAFileTheLabCannotLookAtIsNotAnAbsentOne` (3 subtests: manifest, base record of a run, base
record of a member), `TestEnsureBaseDoesNotRebuildOverADiskItCannotLookAt`,
`TestAnOwnCheckerThatCannotBeLookedAtIsNotPassedOver`,
`TestAFixtureThatCannotBeLookedAtIsNotNoFixture`; plus `TestHaveFileTellsAbsenceFromAFailureToLook`
(table incl. below-a-file and a directory).

Instances: 16 callers found, 16 fixed, 0 remaining. Callers with no direct red test (they use the
same helper, the change is the message): `fetch.go:174`, `verify.go:32`, `member.go:412`,
`run.go:237`, `freshness.go:46`, `:304`, `build.go:176`, `:533`, `hostonly.go:147`.

## 2. Remaining `fs.ErrNotExist` / `os.IsNotExist` uses (R8)

Changed to `fsx.Absent`: `vmtest/freshness.go` (recipe stat and read, two sites),
`vmtest/hostonly.go` (`secretFileOK` stat, the scrub artefact stat). A path below a file in these
files can only arise below the lab home, which `loadLab` has already checked, so no test can put
one there; the change is consistency with `lookAt`.

Judged, not changed:

- `keeper/prepare.go:377` (`session.pid` read in leftover cleanup): the directory it is read in
  is the run directory whose `keeper.lock` was taken a few lines above (`:366` region), so its
  parent is proven a directory; ENOTDIR cannot come from this read. Nothing to convert.
- `keeper/prepare.go:597` (`holderEnding`): the non-match branch is `false` ("not ending"), and the
  caller (`:566`) then stops waiting and returns the busy refusal. A run tree with a file where a
  run directory should be is refused, never taken as an ended holder. Converting to
  `fsx.Absent` would turn that corruption into "holder gone" and let the seat be retaken; the
  refusal is the safe side.
- `teamchat/migrate/v1/record.go:65` (`absent`, a record path must not exist): any other error is
  returned, so ENOTDIR refuses the write (a record cannot be written there anyway). `:194`: ENOTDIR
  falls to the next branch, "state root could not be looked at: %w", which is true. `:329`: ENOTDIR
  is returned with the path (fail-closed). `team.go:79,97`: same shape; the non-match branch
  returns the error.

The structural criterion used: a `ErrNotExist` test is a defect for this class only where the
non-matching error is taken as the thing being absent. At every site judged the non-matching
branch returns the error, so ENOTDIR is refused with its cause, not taken for absent.

NOT judged site by site: the other ~330 sites under `internal/` (214 non-test files; 141 have a
match followed by `return nil`/`continue`/`return false`) and 40 under `qa/` (the `qa` module
already has `qa/internal/absent`). I did not read them one by one; this is a remaining count, not a
verdict. Reason: it is a different class from the one the rule `project_stat_error_dropped` and
`project_error_folded_to_absence` defend ("ENOTDIR counts as absent" is a consistency question; the
sites I read all refuse, not fold). What next, per the method: a project rule "an absence test must
be `fsx.Absent` where its package reads below a path it did not create", proven red on the
`vmtest` pair, then the sweep. That is the owner's call to scope (it touches ~370 sites).

## 3. The two race-only stats (R3)

- `registry.SetRestore` (`registry/registry.go`, the stat after `Get`): reads the stat error. A
  non-absent error is "could not look at session %s's record while changing it; nothing was
  written: %w"; absent is `ErrNoRecord` ("ended while its record was being changed"). It does not
  drop the error (fixed in `5f561ee8c`). It had no seam, so no test could fail it. Added the seam
  (`Store.stat`, set to `os.Stat` by `New`) and the test
  `TestSetRestoreSaysWhyTheRecordCouldNotBeLookedAtBeforeTheRewrite` (ENOENT and ELOOP; asserts the
  words and that nothing is written). It was a compile failure before the seam existed.
- `ccylaunch/exporttoken.go:68` (`readExport`, `os.Lstat` of a token file just listed): reads the
  error. A non-`ErrNotExist` error is "the token file cannot be looked at: <file>: <cause>"; a
  not-exist is "the token file cannot be read: <file>" (it is true: the file was listed and has
  gone). Not dropping the error. No test: `Front` has no stat seam (its fields are `LookPath`,
  `IsTerminal`, `CreateTemp`, `OpenTTY`, `Signal`, `Pause`), and the listing and the stat differ
  only by a race. Adding an exported seam to `Front` touches the cmd main and the difftest harness
  for a branch already shown correct by reading; left, as a recorded gap, not an excuse: the way
  to close it is one `Lstat func` field.

## 4. Search rows (R6)

Rows 16-26 are in `261203-dbf-fold-absence-search.md` (class 2), not the stat-nil search.

| Row                     | Real file:line                                                             | Verdict                                                                                                                                                                                                                                                               |
| ----------------------- | -------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 16                      | `teamchat/member/client/nolink.go:48`                                      | Error NOT read; justified, not changed (below)                                                                                                                                                                                                                        |
| 17                      | `teamchat/member/statusline/segment.go:105`                                | Error NOT read; justified, not changed (below)                                                                                                                                                                                                                        |
| 21                      | `teamchat/host/lxc/apply.go:366`                                           | Read: `ErrNotStamped` gives "no install stamp", any other error "could not be read: %w" (`apply.go:367-372`); the callee `health.Stamps.Origin` (`health/files.go:62-70`) returns the `ReadStamp` error unchanged and `ErrNotStamped` only for `!found`. Not in class |
| 22                      | `qa/python/ruff.go:165,175,182` (now ~166-185)                             | Read: every `json.Unmarshal` error is wrapped with `%w` in a "cannot be read" message. Not in class                                                                                                                                                                   |
| 23                      | `wsimedia/app.go:707`                                                      | Cause read: `errors.Join(errors.New("no CanPause in the reply"), err)`; `decode` (`:631-642`) says not-JSON or wrong type. The summary wording is loose, the cause is printed. Not a path or absence                                                                  |
| 24-26                   | `qa/bash/discover.go:23,30`, `qa/js/node.go:21`, `qa/python/ruff.go:20,28` | "not installed" is chosen by `proc.IsNotInstalled`, which is `errors.Is(err, exec.ErrNotFound)` (`qa/internal/proc/proc.go:106-108`); any other error is "could not run X: %w". The classifier discriminates. Fixed/not in class                                      |
| `ftpcamera/prune.go:45` | `hasJPG`, `os.ReadDir` error `continue`                                    | REAL INSTANCE, FIXED (below)                                                                                                                                                                                                                                          |
| `reclaim/actions.go`    | `:346`, `:468`                                                             | Messages name both readings and carry `err.Error()`; the error is a failed `flatpak`/`trash-list` stream, not a path look, and does not gate the removal. Outside the class                                                                                           |

**`ftpcamera/prune.go` (found and fixed).** `hasJPG` took a failed `ReadDir` of the `JPG`/`JPEG`
sibling for "no JPG here", so a RAW whose JPG folder could not be looked in was listed as an
orphan and, after `y`, removed as root. Red test
`TestPruneDoesNotCallARawAnOrphanWhenItsJpgFolderCannotBeLookedIn` (self-loop `JPG`): seen red
with the RAW listed and `Prune complete: 1 of 1 files removed`. Now `hasJPG` returns
`(bool, error)`: `fsx.Absent` continues, any other error stops the scan ("could not scan ..."),
nothing is offered or removed. One instance, fixed.

**Rows 16 and 17: the evidence and the Part B sentence.** `ReadDown` (`nolink.go:46-50`) and
`readRun` (`segment.go:103-106`) discard the `homefs.Open` error. The only things either result
becomes are the exit-69 recovery text (`nolink.go:93-103`, "teamchat has stopped in this session;
end this session and launch it again" or `ccy-teams restart <session>`) and the status-line words
(`segment.go:148-160`, "teamchat stopped: relaunch this session"). A run directory that cannot be
opened, whether absent, loop, EACCES or owned by another account (`homefs.Open` also refuses
those), has no keeper serving this session, and the recovery for every cause is the same relaunch;
the text claims "stopped", not "absent", and no branch behind it creates, removes or skips
anything. The contract in the doc comment ("never fails") is the specification (LN3). Not
verified, and left as a decision for the owner: whether a person would want the cause shown. The
one silent part is `segment.go:84-90` with `held && !ok`, which shows no teams; that is the status
line's blank-on-any-error contract (`segment` returns "" for none).

## Verification

`go test` on `internal/vmtest`, `internal/ftpcamera`, `internal/registry`; `go vet` on the same;
`go build ./...` in `src-go`. `src-go/qa` was not touched. Results are in the final reply.
The class 2 rule is still not in `All()` and was not touched.

## Left

- Section 2's ~370 unjudged `ErrNotExist` sites (reason and next step above).
- `exporttoken.go:68` has no test (no seam).
- Rows 16 and 17 stay as a stated judgement.
