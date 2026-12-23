# Stat-error-only-compared-with-nil: independent search (Plan 00266, class 1 of 2)

Searcher: independent. The dispatch named the rule file and fixtures only to keep out of; it
did not state the rule's pattern, so the search ran from the class sentence alone. I did not
open `src-go/qa/rules/staterror.go`, `testdata/staterror` or `CLAUDE/GoProjectRules.md`, and ran
no linter or detector. Scope: first-party Go under `src-go/` (internal/ and qa/, vendor/
excluded). Test files are counted but not judged (section F).

"Met" = the stat error is only compared with nil and never read (not wrapped, printed,
returned, or passed to errors.Is / os.IsNotExist / errors.As / any function), so a stat that
fails is taken as absence (or, in the `err != nil` direction, as "not there").
"T" = found by text search, then confirmed by reading. "R" = found by reading only.
All paths below are relative to the project root `src-go/` unless they start with `src-go/`.

## A. Instances (confident the class sentence is met)

### A1. Helper whose bool result callers use

| # | file:line | code | what the caller decides | by |
|---|-----------|------|--------------------------|----|
| 1 | src-go/internal/ftpcamera/sort.go:86-89 `isRegular` | `info, err := os.Stat(path); return err == nil && info.Mode().IsRegular()` | upload.go:68 and :93 skip the file; upload.go:204 returns `sortVanished` (file "gone") | T (known) |
| 2 | src-go/internal/ftpcamera/sort.go:91-94 `isDir` | `... return err == nil && info.IsDir()` | teardown.go:134, server.go:172/507, prune.go:59/64, remote.go:139/184/190, sort.go:210: "not a directory" -> skip or fail | T (known) |
| 3 | src-go/internal/vmtest/lab.go:155-158 `isDir` | same shape | callers of `isDir` in vmtest | T (known) |
| 4 | src-go/internal/ccyenv/ccyenv.go:36-39 `InContainerAt` | `info, err := os.Stat(dir); return err == nil && info.IsDir()` | whether this process is "in a CCY container" (host vs container refusals) | T |
| 5 | src-go/internal/ccyenv/ccyenv.go:23 `Missing` | `if info, err := os.Stat(file); err == nil && info.Mode().IsRegular() { return "" }` | else prints "CCY is not installed here ... missing" (an unreadable lib dir is reported as not installed) | T |
| 6 | src-go/internal/ccylaunch/hostdirs.go:50 `hostDirOK` | `info, err := os.Stat(checked); return err == nil && info.IsDir()` | accepts or refuses a host-dir override | T |
| 7 | src-go/internal/ccylaunch/tokenusage.go:209-212 `isDir` | `return err == nil && info.IsDir()` | :191 `case !isDir(r.dir)`: "no token directory at ... (create a token)" | T |
| 8 | src-go/internal/ccylaunch/tokenusage.go:245 | `if info, err := os.Lstat(r.cacheDir); err == nil && !info.IsDir() { return "the usage cache is not a directory" }` | failure to look is taken as "usable" (inverse sense) | T |
| 9 | src-go/internal/ccystart/ccystart.go:247-250 `isFile` | `info, err := os.Stat(path); return err == nil && info.Mode().IsRegular()` | :185/:217 refuse "kit ... is missing"; :266 picks the supervisor wrapper (`wrapper == "" && isFile(supervisor)`); :336, :347, :386, :389 | T |
| 10 | src-go/internal/matrixclients/list.go:365-368 `isDir` | `return err == nil && info.IsDir()` | :348 `if !isDir(parent)` | T |
| 11 | src-go/internal/metadeploy/list.go:116-119 `executable` | `return err == nil && info.Mode()&0o111 != 0` | batch.go:161/165/177/180 run or skip triage/deploy/acceptance scripts; list.go:122/127 | T |
| 12 | src-go/internal/metadeploy/list.go:110 | `if info, err := os.Stat(e.Path); err == nil && info.IsDir() { e.dir = true }` | an entry whose stat failed is taken as a plain file | T |
| 13 | src-go/internal/pingbus/statusline/statusline.go:315-318 `isDir` | `return err == nil && info.IsDir()` | :212 `hasProject && isDir(project)` | T |
| 14 | src-go/internal/rclonecache/app.go:232-235 `isDirectory` | `return err == nil && info.IsDir()` | :222 `if !isDirectory(path) { return "", target, nil }` (treated as not present) | T |
| 15 | src-go/internal/reclaim/actions.go:30-35 `isDir` | `if info, err := os.Stat(p); err == nil && info.IsDir() { return "" }; return "Not a directory: "+p` | :333, :366 refuse to clean a cache/trash dir | T |
| 16 | src-go/internal/stt/recording.go:141-144 `hasManifest` | `return err == nil && !info.IsDir()` | :103, :127 classify a path as a folder recording | T |
| 17 | src-go/internal/teamchat/member/statusline/inner.go:217-220 `isDir` | `return err == nil && info.IsDir()` | :65 `if isDir(project)` | T |
| 18 | src-go/internal/teams/board/collect.go:361-364 `hasSeatDir` | `info, err := os.Stat(seatDir(dir)); return err == nil && info.IsDir()` | :347 `... \|\| !hasSeatDir(dir) { continue }`: a checkout whose seat dir cannot be looked at is skipped from the seat list | T |
| 19 | src-go/internal/teams/hot/cc.go:30-33 `isCC` | `info, err := os.Lstat(membership.CCDir(...)); return err == nil && info.IsDir()` | whether a session is a cc session (picks the cc path) | T |
| 20 | src-go/internal/teams/ops/ops.go:115-118 `exists` | `_, err := os.Stat(path); return err == nil` | wired as `FileExists`: ops.go:397 "launcher is not there" fails; :420 `if o.FileExists(...)` "launcher is still there" (an unlookable launcher counts as removed, so a delete check passes) | T |
| 21 | src-go/internal/watermark/app.go:365-368 `isRegular` | `return err == nil && info.Mode().IsRegular()` | :195 "missing exiftool config"; :309 | T |
| 22 | src-go/internal/wsi/app.go:94-97 `isSocket` | `return err == nil && info.Mode()&fs.ModeSocket != 0` | no caller found by text search in wsi/ | T |
| 23 | src-go/qa/ansible/walk.go:27-30 `dirExists` | `info, err := fs.Stat(fsys, dir); return err == nil && info.IsDir()` (fs.FS) | playux.go:779, sudoers.go:101, run.go:173/180: a dir that cannot be looked at is skipped as absent | T |
| 24 | src-go/qa/cmd/qa-hook-handlers/main.go:41-44 `isDir` | `return err == nil && info.IsDir()` | a QA gate's presence test | T |
| 25 | src-go/internal/sessions/restore.go:332-335 `restoreEnabled` | `_, err := os.Stat(HOME+"/.config/systemd/user/.../ccy-sessions-restore.service"); return err == nil` | :344 "restore is off ... nothing to check" and exit OK; declare.go:154 warns "restore off"; notify.go:34 picks `reboot-warning` vs `shutdown-warning` | T |
| 26 | src-go/internal/gitx/repo.go:343-346 | `a, errA := os.Stat(named); b, errB := os.Stat(want); return errA == nil && errB == nil && os.SameFile(a, b)` | "is the same file", false on any stat failure | T |
| 27 | src-go/internal/teamchat/member/guest/find.go:212-215 `executableFile` | `info, err := os.Stat(p); return err == nil && info.Mode().IsRegular() && unix.Access(p, unix.X_OK) == nil` | find.go:120, :209 decide a shell / unit program is usable | T |
| 28 | src-go/internal/teamchat/member/guest/check.go:155-158 | `info, err := os.Stat(path); if err == nil && info.Mode().IsRegular() && unix.Access(...) == nil { return path, true }` | loop over PATH dirs; a dir that cannot be looked at is passed over | T |
| 29 | src-go/internal/sessions/restore.go:301 | `if info, err := os.Stat(join(rec.Dir, name)); err == nil && info.Mode().IsRegular() { found = append(found, name) }` | which compose files a record's checkout has (decides "compose unanswered") | T |
| 30 | src-go/internal/tokens/pool.go:46-49 | `info, err := os.Stat(...); if err == nil && info.Mode().IsRegular() { p.Files = append(...) }` | a token file whose stat fails drops out of the pool | T |

### A2. Inline: the nil comparison decides existence / presence

| # | file:line | code | what it decides | by |
|---|-----------|------|------------------|----|
| 31 | src-go/internal/restore/manifest.go:437 | `if _, statErr := os.Stat(s.Path); statErr == nil { m, readErr := s.Read() ... held = m }` | the held manifest of this boot; a manifest that cannot be looked at is "none held" and the restore starts fresh (closest to the plan's hazard) | T |
| 32 | src-go/internal/teams/host/host.go:203 | `if _, err := os.Stat(join(h.RootDir,"helpers","agent_bus","declare.py")); err == nil { return nil }` | else `ErrCheckoutGone` ("the checkout has gone") | T |
| 33 | src-go/internal/conversation/conversation.go:293 | `if _, err := os.Lstat(join(dir, ".git")); err == nil { return dir, nil }` (walk up) | which checkout holds a cc session's conversation record; an unreadable `.git` makes the walk climb to a different checkout | T |
| 34 | src-go/internal/convert/app.go:160 | `if _, err := os.Lstat(j.path); err == nil && !opts.force { return ... "already exists; use --force" }` | an output that cannot be looked at is taken as not there and is written over | T |
| 35 | src-go/internal/watermark/app.go:221 | `if _, err := os.Stat(output); err == nil { if !r.opts.force { return fail(... already exists) } ...}` | same as 34 | T |
| 36 | src-go/internal/ftpcamera/server.go:203 | `if _, err := os.Stat(c.env.ConfigPath); err == nil { cfg, err := c.loadConfig() ... }` | config present, or default hotspot profile | T |
| 37 | src-go/internal/ghaccount/app.go:1030 | `if _, err := os.Stat(key + ".pub"); err == nil && login != "" { r.checkRegistered(...) }` | doctor skips the registration check when the pub key "is not there" | T |
| 38 | src-go/internal/ghaccount/app.go:1033 | `if _, err := os.Stat(key); err == nil && r.sshTest(...) != sshVerified { healthy = false }` | an unreadable key skips the test and reports healthy (:1021 reads the error of a separate stat of the same key) | T |
| 39 | src-go/internal/metadeploy/app.go:152 and :155 | `if _, err := os.Stat(join(dir,"ansible.cfg")); err == nil { return dir, nil }` / `... ".git" ... err == nil { return "", fmt.Errorf("no ansible.cfg between ...") }` | repository-root walk; a marker that cannot be looked at is passed over | T |
| 40 | src-go/internal/matrixclients/list.go:158 | `if _, err := os.Lstat(flatpak); err == nil { found = append(found, Found{c, flatpak}) }` | which clients are present | T |
| 41 | src-go/internal/teams/hot/running.go:58 | `if info, err := os.Lstat(run.Dir); err == nil && info.IsDir() { ... membership.Read(run.Dir) ...}` | no membership read, hence no `Bus` classification, when the dir cannot be looked at | T |
| 42 | src-go/internal/vmtest/fetch.go:127 and :143 | `_, statErr := os.Stat(dest); if statErr == nil { args = append(args, "-z", dest) } ... if statErr != nil { return failf("no local copy ...") }` (assigned, tested lines later, only against nil) | whether a local copy exists for the conditional download | T |
| 43 | src-go/internal/vmtest/fetch.go:135 | `info, err := os.Stat(partial); if err == nil && info.Size() > 0 { os.Rename(partial, dest) ...}` | moved into place only if the stat worked; else falls to "not modified" | T |
| 44 | src-go/internal/vmtest/link.go:81 | `if _, err := os.Lstat(dir); err == nil { return failf("link %s exists ...") }` | link-up refuses only when the stat worked | T |
| 45 | src-go/internal/vmtest/link.go:393 and src-go/internal/vmtest/member.go:501 | `if _, err := os.Lstat(dir); err == nil { os.RemoveAll(dir) ... }` | link-down / member-down: an unlookable dir is taken as already gone and not removed | T |
| 46 | src-go/internal/vmtest/member.go:281 | `if _, serr := os.Lstat(dir); serr == nil \|\| listed { return failf("member %s already exists ...") }` | member-up free check | T |
| 47 | src-go/internal/wsi/log.go:88 | `if info, err := os.Stat(l.file); err == nil && info.Size() > maxLogSize { os.Rename(...".old") }` | rotation silently skipped when the stat fails | T |
| 48 | src-go/internal/promptgit/promptgit.go:115 | `if info, err := os.Stat(join(dir,"git")); err == nil && os.SameFile(info, selfInfo) { continue }` | a PATH dir that cannot be looked at is kept (the wrapper could stay on PATH); `selfInfo` at :108 reads its error | T |
| 49 | src-go/qa/deployeddrift/run.go:299 and :302 | `if info, err := fs.Stat(fsys, binDir); err != nil \|\| !info.IsDir() { return nil, fatalf("source directory not found: ...") }` (same for "playbooks") | an unreadable dir is reported as "not found" | T |
| 50 | src-go/qa/deployeddrift/run.go:405 | `if _, err := fs.Stat(r.fsys, p.play); err != nil { return fatalf("pair %s: the play that deploys it is missing: %s", ...) }` | failure to look reported as "missing" | T |
| 51 | src-go/qa/docs/links.go:233 | `if _, err := g.env.Lstat(join(root, dir, ".git")); err == nil { return dir }` | nested-repository detection (g.env.Lstat is a function value, set to os.Lstat in qa/cmd/qa-docs/main.go:41) | T |
| 52 | src-go/internal/teamchat/matrix/tuwunelhs/tuwunelhs.go:194 | `if info, serr := os.Lstat(path); serr != nil \|\| !info.Mode().IsRegular() { continue }` | a /proc entry that cannot be looked at is skipped (a process not counted) | T |
| 53 | src-go/internal/rclonerc/rclonerc.go:203 | `info, err := fs.Stat(c.Proc, name); if err != nil { continue }` | a pid whose cmdline cannot be looked at is dropped from the rclone-mounts list | T |
| 54 | src-go/internal/ftpcamera/server.go:486 | `if info, err := d.Info(); err == nil { fn(path, info) }` (DirEntry.Info, an lstat) | an arrival that cannot be looked at is left out of the summary | R |
| 55 | src-go/internal/term/term.go:151 | `null, err := os.Stat(os.DevNull); return err != nil \|\| !os.SameFile(info, null)` | a failing stat of /dev/null is taken as "terminal" | T |
| 56 | src-go/internal/nvidiastatus/sections.go:191 | `_, statErr := env.Stat(akmodsKey); f.keyFile = statErr == nil` (env.Stat is a func field set to os.Stat in app.go:50) | whether the akmods key file is reported present | R |

## B. Unsure

| file:line | code | why unsure |
|-----------|------|------------|
| src-go/internal/term/term.go:147 | `info, err := f.Stat(); if err != nil \|\| ... { return false }` | (*os.File).Stat of an open handle, not a path; decision is "not a terminal" |
| src-go/qa/internal/stdinread/stdinread.go:163 | `info, err := f.Stat(); if err != nil { return false }` | same: handle stat |
| src-go/internal/registry/restore.go:359 | `if top, err := os.Stat(dir); err == nil && !top.IsDir() { return false, fmt.Errorf(... not a directory) }` | this err is unread, but the next stat (:363) reads its own error; the nil test only adds a refusal |
| src-go/internal/playlock/playlock.go:276 | `if fi, lerr := os.Lstat(path); lerr == nil && fi.Mode()&os.ModeSymlink != 0 { return ... "is a symlink" }` | only picks the wording of an error already being returned |
| src-go/internal/teamchat/member/kit/place.go:105 | `if _, err := os.Lstat(final); err == nil { missing, err := Missing(kit) ... }` | failure to look makes the kit be placed again, a safe default |
| src-go/internal/vmtest/lab.go:136 `readable` | `func readable(path string) bool { return readableErr(path) == nil }` | the stat error is wrapped with %w inside `readableErr` (which keeps absent and unlookable apart), then thrown away by `readable` |
| src-go/internal/sessions/app.go:506, src-go/internal/wsi/app.go:92, src-go/internal/sessions/restore.go:738 | `syscall.Access(...) == nil`, `os.Open ... err != nil -> false` | not a stat call (access/open); same shape, listed for the record |

## C. Looked like the class, checked: the error is read (not the class)

- ghaccount/app.go:802-835 and 1021, ftpcamera/sort.go:170 (`else if !errors.Is(statErr, fs.ErrNotExist)`), fetchage/fetchage.go:115 and :145, lightning/lightning.go:763, nord/log.go:42, rclonecache/walk.go:79, open/mime.go:45, consumer/app.go:440, vmtest/hostonly.go:152, registry/registry.go:226, qa/js/eslint.go:46/55, ccc/folder.go:123, containerimages/prune.go:891, qa/docs/links.go:212, qa/suitepass/suitepass.go:71, sshkey/probe.go:167, teams/login/v2open.go:53/85/130, watchlist/app.go:446/453/463, teamchat/host/remove.go:304.
- teamchat/ctl/restore.go:134 `lstat` (returns the error; every caller tests ENOENT: restore.go:47/113/142, carry.go:227); teamchat/restore/fs.go:229; teamchat/member/homefs/homefs.go:307 and teamchat/seat/fs.go:203 (`found = err == nil` but the error is also tested for ENOENT and returned); teamchat/member/agent/agent.go:196 (error printed with %v); pingbus/statusline/world.go:38-50 (errno kept in the record).
- consumer/app.go:286, ghaccount/app.go:263, setuprclone/app.go:230, vaultlist/vaultlist.go:205 (`lookFailure(err)`); declare/verdict.go:78/122/146 (`statOrError(info, err)`); checkoutpin/checkouttree.go:91 (returns err); lightning/watch/tripwire.go:177/482, teamchat/teamlock/teamlock.go:175, teams/seatsweep/seatsweep.go:270, qa/internal/semgrepreport/selftestfake/selftestfake.go:43 (err assigned or joined); reclaim/report.go:142, setuprclone/app.go:252.
- Every other non-test `os.Stat`/`os.Lstat`/`fs.Stat`/`fs.Lstat`/`root.Lstat`/`f.Stat`/`Fstatat` hit (about 150 more) reads the error in the next lines (wrapped with `%w`, returned, tested with `errors.Is`, or printed).

## D. Forms a syntactic rule would find hard, and where they occur

- Helper bool result, no `if` at the stat: items 1-30.
- `return err == nil && ...` / `return err != nil || ...`: items 1-7, 9-11, 13-14, 16-19, 21-24, 26, 55.
- Assigned, tested lines later: item 42 (vmtest/fetch.go:127 -> :143); item 43 (:135).
- `switch`: none in the class (every `switch` on a stat error reads it with errors.Is).
- Compound `if` with other conditions: items 8, 12, 41, 47, 48, 49, 52.
- Via `fs.FS`: items 23, 49, 50, 53.
- Via a function value / struct field: items 51 and 56. freeze/host.go:97 (`env.Stat`) reads its error; carry `Files.Stat` and guestroot `root.Stat` read theirs.
- Via `DirEntry.Info()`: item 54 (the other nine `.Info()` uses read the error).
- Via `os.Root`: every `root.Lstat` hit reads its error.
- `unix.Fstatat` / `unix.Lstat` / `syscall.Stat`: every use returns, wraps or records the error (checked: agent.go:196, ctl/restore.go:136, restore/fs.go:171/229, restore/staged.go:82, backup/meta.go:96, wire/lxc.go:137, homefs.go:307, seat/fs.go:203, statusline/world.go:41-43).

## E. Python and bash (counts only, not judged, not opened one by one)

- Python in helpers/ (tests excluded): `os.path.exists/isfile/isdir/islink/lexists` 81 call sites; `Path.exists()/is_file()/is_dir()/is_symlink()` 76; `os.stat/os.lstat/.stat()` 46. The `os.path.*` and `Path.exists()` calls return False on an OSError by construction, so each carries the shape; the `os.stat/lstat` calls (mostly helpers/agent_bus, agent_bus_lxc, pingbus, play_lock, self_update) sit in `try ... except OSError` or not, and I did not read them.
- Bash: `[ -e|-f|-d|-r|-x|-L|-s|-p|-b|-S ]`, `[[ ... ]]` and `test` file tests: 1605 lines in 409 files under scripts/, CLAUDE/Plan/ and files/.

## F. Test files (counts only)

`os.Stat/Lstat/.Stat(/fs.Stat/.Lstat(` in `*_test.go` under src-go: 507 hits; my nil-only heuristic flags 95. Helper-shaped (`_, err := os.Stat(path); return err == nil`): consumer/app_test.go:245, convert/app_test.go:83, ftpcamera/sort_test.go:18, sessions/recordfile_test.go:34, stt/app_test.go:290, teamchat/member/cli/guest_test.go:406, teamchat/member/wiring/e2e_sends_test.go:220, teamchat/member/wiring/e2e_failpoints_test.go:176, teams/chooser/consent_test.go:34, vmtest/kit_test.go:143. The rest are `if _, err := os.Stat(p); err == nil { t.Fatal(...) }` assertions.

## G. Searches and files used

Text searches (grep -rnE, `--include=*.go`, vendor and the excluded rule paths removed):
- `os\.(Stat|Lstat)\(|\.Stat\(|fs\.Stat\(|\.Lstat\(|fs\.Lstat\(` (313 non-test hits, 507 test hits)
- `(unix|syscall)\.(Fstatat|Stat|Lstat|Fstat|Statx|Statfs|Fstatfs)\(` (about 40 hits)
- function values: `os\.(Stat|Lstat)\b[^(]`, `:\s*(os|fs)\.(Stat|Lstat)`, `Stat\s+func`, `Lstat\s+func`, `statFn`
- wrapper names: `func .*(exists|isDir|isFile|isRegular|isExecutable|executable|present|readable|isSymlink|isSocket|dirExists|fileExists|pathExists|Exists|IsDir|Absent|...)\(`, then callers of each helper by name (isDir, isRegular, isFile, isDirectory, executable, executableFile, isSocket, hasManifest, hasSeatDir, dirExists, restoreEnabled, FileExists, exists)
- `\.Info\(\)` with an error (10 hits); `syscall.Access|unix.Access|Faccessat|Statx|Fstatat`
- Python: `os\.path\.(exists|isfile|isdir|islink|lexists)\(`, `\.(exists|is_file|is_dir|is_symlink)\(\)`, `os\.(stat|lstat)\(`; bash: `(\[\[?|test) +!? *-[efdrxLsSpb] `.

Reading: scratch scripts `untracked/scratch/filt.py`, `filt2.py`, `filt3.py` (not committed; they list stat hits whose error variable has no use but a nil comparison in scope); I then read every flagged hit and a 4-line printout of the other hits, and opened the surrounding function and the callers for items in A and B. Files opened for excerpts: ccyenv.go, hostdirs.go, tokenusage.go, ccystart.go, ftpcamera/{sort,server,upload,teardown}.go, vmtest/{fetch,link,member,lab}.go, wsi/{app,log}.go, sessions/{restore,declare,notify,routes,app}.go, teams/{ops,host,hot,board}/..., metadeploy/{app,list,batch}.go, restore/manifest.go, qa/deployeddrift/run.go, qa/docs/links.go, teamchat/ctl/{restore,carry}.go, teamchat/member/{kit/place,guest/find,guest/check,agent,homefs}, teamchat/seat/fs.go, teamchat/restore/{fs,staged}.go, teamchat/backup/meta.go, teamchat/admin/wire/lxc.go.

## H. Attribution of findings to technique

- Text search only: the count of every stat call (313 non-test) so none was skipped; the Python (81 + 76 + 46), bash (1605) and test-file (507) counts.
- Reading only: item 54 (`DirEntry.Info()` has no `Stat` in its name), item 56 and item 51 (a `Stat`/`Lstat` field of a struct set to `os.Stat`; the call site is `env.Stat(...)` and the file does not call `os` at the stat), the callers' decisions, the wrapper chain `readable` -> `readableErr` (B), and the lookalikes in C.
- Both: items 1-53 and 55, found by text then confirmed by reading. My first filter script missed the multi-assign helper (item 26) and the `switch` shape; the reading pass caught them.

## I. Could not check

- Callers of `isSocket` (wsi/app.go:94): none found by text search; it may be dead code or called through a different name.
- Callers of `hostDirOK` (item 6) and `isCC` (item 19) were not followed to the end.
- The 507 test-file hits were counted, not read one by one (95 flagged by the heuristic).
- The Python and bash sites were counted, not read.
- vendor/: vendor/github.com/godbus/dbus/v5/conn_other.go:81 and conn_unix.go:22 have the same shape but are third-party and were left out.
