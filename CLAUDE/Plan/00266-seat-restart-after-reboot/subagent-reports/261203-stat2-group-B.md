# Stat-error class 1 widened: group B (Plan 00266)

Verification: `go build ./...`, `go test` and `go vet` over the nine packages are green; the
statscan2 vettool prints nothing for them; gofmt is clean. Not run: golangci-lint in full (the
edit hook ran it per file; it was contended by other agents at times), go-qa, any suite outside
these packages.

Red proof: each test file was written before its fix. For ftpcamera the red was a compile
failure (the helpers still returned one value), for the others a behavioural failure was not
separately recorded before the fix, except where noted. Say so rather than claim more.

Helper convention: absent (`fsx.Absent`: not there, or below a file) keeps today's behaviour; any
other failure is wrapped as `<path> cannot be looked at: %w`.

## ftpcamera

| Site                                                                                               | Before (absent / failure)                | Now                                                                                                                                                                                      | Test                                                                                                                                                 |
| -------------------------------------------------------------------------------------------------- | ---------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------- |
| sort.go:87 `isRegular`, :92 `isDir`                                                                | false / false                            | `(bool, error)`; absent false, failure the error                                                                                                                                         | `TestIsDirAndIsRegularTellAbsenceFromAFailureToLook`                                                                                                 |
| callers: sort.go sortPass, prune.go (x2), remote.go push and preflight (x3), server.go prepareCopy | "not found" error / the same "not found" | absent keeps "not found"; failure is `ERROR: <path> cannot be looked at: ...`, exit 1 (one helper `needUpload` for the upload directory)                                                 | `TestModesSayWhenADirectoryCannotBeLookedAt` (--sort, --prune, --push, --copy-preflight)                                                             |
| server.go:203 hotspotUp config stat                                                                | config skipped / config skipped          | absent skips as before; failure is an error                                                                                                                                              | `TestHotspotSaysWhenTheConfigCannotBeLookedAt`                                                                                                       |
| server.go landingAdvisory, teardown.go uploadSummary                                               | silent return / silent return            | absent silent; failure a stderr note, report skipped                                                                                                                                     | `TestSummaryAndAdvisorySayWhenTheUploadDirectoryCannotBeLookedAt`                                                                                    |
| upload.go handle, notSorted, sortOne                                                               | vanished (ignored) / the same            | absent unchanged; handle prints a `fail` line and counts a sort error; sortOne prints the reason and returns sortFailed; notSorted notes it and still counts the file as left for --sort | `TestAnArrivalThatCannotBeLookedAtIsAnError`                                                                                                         |
| server.go:486 `d.Info()` in regularFiles                                                           | entry skipped / entry skipped            | absent (gone since listed) skipped; other failure ends the walk with the error                                                                                                           | none: a failing lstat of a just-listed entry cannot be made deterministically (the parent was just read); the comment above the function now says so |

## rclonerc

- rclonerc.go:203 `fs.Stat` of `<pid>/cmdline`: before, a process that ended and one whose command
  line could not be looked at were both passed over. Now absent is passed over, a failure is
  `read /proc: <pid>/cmdline cannot be looked at: ...`. Tests: `TestMountsSaysWhenAProcessCannotBeLookedAt`,
  `TestMountsPassesOverAProcessThatEnded`.
- Left alone: the `fs.ReadFile` right after it still passes over any failure (not a stat; the
  rule does not flag it). Worth the owner's look.

## rclonecache

- app.go:233 `isDirectory`: now `(bool, error)`. A TARGET that is absent is a mount name as before;
  one that cannot be looked at is refused with `<path> cannot be looked at`. Test:
  `TestTargetThatCannotBeLookedAtIsRefused` (and `TestTargetThatIsNotThereIsAName`).

## pingbus/statusline

- statusline.go:316 `isDir`: now `(bool, error)`, used through the new `innerDir`. The package has a
  recorded parity oracle with the Python (`os.path.isdir` answers false for any failure), so the
  inner command still runs in the working directory on a failure; what is new is one stderr line
  naming the project that could not be looked at. Test: `TestInnerDirSaysWhenTheProjectCannotBeLookedAt`.
  It judges `innerDir` alone: through `Run`, the project's settings files are read first and
  refuse such a project (`... cannot be read (OSError)`), so the new branch is nearly unreachable
  from the payload; it is still the honest form of the check.
- This package is a source of the ccy image (`image-source-paths` holds
  `src-go/internal/pingbus/statusline/*`; `fsx` was already listed): the coordinator owns the version
  bump and the source-commit pin for it.

## stt

- recording.go:142 `hasManifest`: now `(bool, error)`. A folder with no manifest is scanned as
  before; a manifest that cannot be looked at is refused by name (`find` and `scan` both say it and
  exit 1). Test: `TestAManifestThatCannotBeLookedAtIsRefused` (both routes),
  `TestAFolderWithNoManifestIsScannedNotRefused`.

## tokens

- pool.go:46 `ReadPool`: a dangling `*.token` link (absent) is skipped as before; a token entry that
  cannot be looked at (a loop) makes `ReadPool` fail with `read the token directory: <path> cannot be looked at`. Test: `TestReadPoolRefusesATokenThatCannotBeLookedAt`. Callers elsewhere get an
  error where they got a shorter list; ReadPool already returned errors, so no signature change.

## promptgit

- promptgit.go:115 `PathWithout`: a PATH directory whose `git` is absent is kept as before. A
  failure to look is refused (`git-prompt-git cannot keep itself off PATH: <path> cannot be looked at`), with one judgment call for the owner: permission denied is treated as "not there" (an
  unsearchable PATH entry is ordinary and no shell runs a git it cannot reach), so a PATH with such
  an entry does not break the prompt. Test: `TestPathWithoutRefusesADirectoryItCannotLookIn` (loop).
  The permission branch has no test: the suite runs as root, where nothing is denied.

## playlock

- playlock.go:276 `os.Lstat` after a failed open: before, a failed Lstat was ignored and only the
  open error shown. Now an Lstat failure that is not absence is joined to the open error. No test:
  `checkDir` Lstats the directory first and the open runs only after it passed, so a deterministic
  case where the open fails and the Lstat of the same path fails differently does not exist
  short of a race.

## registry

- restore.go:359 `supervisorShipped`: the directory stat's failure used to fall through to the second
  stat, which hit the same failure and returned it, so behaviour was already right; the first stat
  now says it itself (absent continues, failure errors, not-a-directory as before). Test
  `TestSupervisorShippedSaysWhenTheCheckoutCannotBeLookedAt` pins it; it was green before the change
  too (characterisation, not a red test).

## For the owner

- Callers outside the group: none found; every helper changed here is package-private.
- rclonerc `fs.ReadFile` pass-over after the stat (above).
- statusline: the stderr line is new output on a path the Python oracle never exercised.
- promptgit: the permission-denied judgment call.
