# Stat-sweep correctness review (987d14320..5f561ee8c, src-go)

Method: read the whole diff, then the surrounding code of the riskiest sites. `go vet ./internal/...` is clean.
`go test` is green on sessions, gitx, matrixclients, teams/board, teams/restart, kit, ccylaunch, lightning, transcript and promptgit.
`StatErrorDropped` is registered in `src-go/qa/rules/table.go` (the last entry of `All()`), and `rules_test.go` counts 85.
The class definition in `staterror.go` matches what the sweep did.

## Findings

### 1. MEDIUM: kit.Place no longer repairs a kit whose directory part has been replaced by a file

`src-go/internal/teamchat/member/kit/place.go:53-56`, called from `place.go:104-111`.

`errors.Is(err, fs.ErrNotExist)` is true only for ENOENT. A path below a regular file gives ENOTDIR, which is neither ENOENT nor ErrNotExist.

- Failing input: the kit directory exists and `bin` (or `plugin`, `plugin/<name>/hooks`, ...) is a regular file. `names()` lists `bin/<member binary>`, so `Lstat(kit/bin/<binary>)` returns ENOTDIR.
- Old result: that part counted as missing, `Place` rebuilt the kit and renamed it over the broken one.
- New result: `Missing` returns an error, and `Place` returns `looking at the kit's bin/<binary>: not a directory` without repairing anything.
- The doc comment on `Place` says "a failure at any point is repaired by the next run". This shape is now never repaired, and it is exactly the "kit that is not whole" the function exists to replace.
- Fix: treat ENOTDIR as absence here, with `errors.Is(err, syscall.ENOTDIR)` or `unix.ENOTDIR` beside ErrNotExist. Or Lstat the parts in order and stop at the first part of the wrong kind. Add a test with `bin` as a file.

### 2. LOW: ENOTDIR is now a "failure to look" in sites where it is plainly absence

The same cause as finding 1: a path component that is a file is ENOTDIR, not ErrNotExist. Three more sites change behaviour.

- `sessions/restore.go:177` `planRestore`. A record dir whose parent was later replaced by a file used to be `directory-gone` ("remove it if the project is gone"). It is now `directory-unreadable` with "could not be looked at: not a directory" and no advice. A restore that wants the record removed is not pointed at that.
- `matrixclients/list.go` `Accepted`. If `$HOME/.config` is a file, `Lstat(.config/pingbus)` is ENOTDIR, so `Accepted` returns an error where it used to return no record. In `lightning.checkUser` that becomes "cannot be checked for pingbus bundles" rather than "no valid record". It is only reached when the user's directory exists, so it is rare.
- `gitx/repo.go` `dirIdentity`. A git dir path below a file is now an error, where it was an empty identity that git then refused. Acceptable, but the message differs.

Not blocking. One shared helper that counts ENOTDIR as absence would fix all of these, and the detector's advice ("errors.Is(err, fs.ErrNotExist)") should say so.

### 3. LOW: tokenusage `entry()` still reports a non-ENOENT Lstat failure as "not a regular file"

`ccylaunch/tokenusage.go:158`. The condition `err != nil || !info.Mode().IsRegular()` returns "a usage cache entry is not a regular file: <name>" for ELOOP or EACCES, so the failure is taken for a wrong-kind file, the same hazard on the cache path.

- The rule does not flag it, because there the error test is not the plain `!= nil` shape.
- Impact is small: it is a cache, and the message still refuses.
- Also in `row()`, `info` is now used from `entry()`. It is nil whenever the entry is absent, and the code is only safe because `line(nil,0) != n.file` returns early. That holds only while `n.file` is non-empty. A defensive `info == nil` check would be cheap.

### 4. INFO: names and messages

- `ghaccount/app.go` returns `errVaultFileMissing` for a password file that could not be looked at. The printed text is right, but a caller keying on the sentinel treats it as "missing".
- `restore.go` reuses `whySSHKeyMissing` ("ssh-key-missing") for an ssh key that could not be looked at. The sentence says so, but the machine word does not. The test pins `ssh-key-missing`, so this is deliberate and consistent.
- `reclaim.isLink` returns true for a path it could not look at, so the caller refuses. That is the safe direction, and the message names the path.

## Checked and found correct

- Callers of the changed signatures all take the new value: `TokenReader.LaunchFile` (sessions/tokens.go, with its fake and tests), `List.Accepted` (lightning only), `kit.Missing` (Place only), `gitx.dirIdentity` and `walkedAlready` (repo.go, promptgit.go), `usageReport.entry` (tokenusage.go, usable.go).
- No %w was lost. `needFiles` wraps `ErrHostKit` and the cause with two `%w` (valid Go). `Accepted`, `Missing`, `transcript.*` and `LaunchFile` all wrap.
- Absence still takes the old branch at every site. A directory legitimately absent on a fresh install does not newly refuse: `LaunchFile` returns "none" for a missing token pool, and `Accepted`, `Missing` and `dirIdentity` return empty on ENOENT.
- `teams/board` `readSeats`: a seat directory that cannot be looked at is stored as an error read. `seatsRead` prints it and sets `Incomplete`, so the board stays up.
- Tests use self-symlink loops (ELOOP), which also fail for root, so none of them skip as root. Each one asserts the failure text and, where it matters, the absence of the old "missing" text, so they fail on the old code.
- `transcript.Newest` treats an entry that vanished between listing and stat as skippable. A looped or unreadable entry now fails the whole call, which is stricter but intended and tested.

## Files read

- The full `git diff 987d14320..5f561ee8c -- src-go`, all 75 files.
- `src-go/qa/rules/staterror.go` (first 70 lines) and `src-go/qa/rules/table.go` (registration, via the diff).
- `src-go/internal/teamchat/member/kit/place.go` and `kit.go` (lines 112-135).
- `src-go/internal/teams/board/fetch.go` and `collect.go` (lines 465-500).
- `src-go/internal/promptgit/promptgit.go` (lines 70-110).
