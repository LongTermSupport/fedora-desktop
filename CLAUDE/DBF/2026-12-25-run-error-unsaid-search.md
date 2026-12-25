# Searches for issue 762: runs whose error nobody is told of

These are the searchers' reports, shortened, with two things taken out: how each place goes wrong, and the rows of places in
code owned elsewhere, which were reported to the owners. How each place was judged and what was done about it is in the
[record](2026-12-25-run-error-unsaid.md). All paths are under `src-go/internal/`.

No searcher ran anything, changed a file, or opened the rules or the DBF records.

## First search

**Technique:** text search for the runner's uses and for `ErrWaitDelay`, then excerpts around each call. The brief was the
issue's own, narrower class: `ErrWaitDelay` alone.

**Read:** 224 files import `execx`, 110 of them not tests. Excerpts were read in 69 files, and 20 command files were checked
at the call only.

**Not read:** 21 files. A guard refused the search that would have covered them, and the searcher did not try it again. The
second search read them.

| Place                                                                                     | The searcher's word |
| ----------------------------------------------------------------------------------------- | ------------------- |
| `metadeploy/batch.go:180`                                                                 | confident           |
| `sshkey/copyid.go:74`                                                                     | confident           |
| `ftpcamera/verify.go:94-105`                                                              | confident           |
| `wsi/prepare.go:53-64`                                                                    | confident           |
| `wsi/record.go:62,109`                                                                    | unsure              |
| `reclaim/actions.go:131-156`, `reclaim/report.go:174-185`                                 | unsure              |
| `sysupdate/sysupdate.go:133-152`                                                          | unsure              |
| `reclaim/actions.go:345,467`                                                              | unsure              |
| `reclaim/report.go:110-127`, `ftpcamera/wifipass.go:134`, `ftpcamera/network.go:257-275`  | unsure              |
| `ftpcamera/upload.go:359`, `reclaim/actions.go:116`, `lightning/restart.go:479`           | outside             |
| `nord/connect.go:115`, `wsitoken/app.go:289`, `wsi/deliver.go:35`, the kit's `sudo.Ready` | outside             |
| every other call seen                                                                     | outside             |

**Found by text only:** the mentions of `ErrWaitDelay`. **By reading only:** every other row.

## Second search

**Technique:** 22 files read whole, with the reading tool alone: the 21 the first search left out, and the runner itself.

**Exposure:** opening the files loaded `src-go/CLAUDE.md`, which has one line on a neighbouring rule. The searcher did not
search from it.

| Place                                          | The searcher's word |
| ---------------------------------------------- | ------------------- |
| `nvidiastatus/sections.go:217-235`             | unsure              |
| `nvidiastatus/sections.go:238,297,308,315,339` | unsure              |
| `rclonecache/app.go:334-341`                   | unsure              |
| `engine/store.go:308-311`                      | outside             |
| the calls in 11 more files                     | handled at the call |
| 8 files                                        | make no direct run  |

It listed the wrappers it had not followed. That list is why the third search was made.

## Third search

**Technique:** every result followed outward through its wrappers to the person or the exit code. The brief was the wider
class.

**Followed:** about 190 wrappers, by the searcher's estimate. Not followed: four runs in two packages whose names suggest a
secret, and part of the kit's git checks.

| Place                                                                                                                                     | The searcher's word |
| ----------------------------------------------------------------------------------------------------------------------------------------- | ------------------- |
| `wsi/transcribe.go:216-219`                                                                                                               | in the class        |
| `wsi/record.go:116-119`                                                                                                                   | in the class        |
| `ghaccount/app.go:933-951`                                                                                                                | in the class        |
| `open/launch.go:135-141`                                                                                                                  | in the class        |
| `ftpcamera/remote.go:119-125`                                                                                                             | in the class        |
| `ftpcamera/remote.go:155-163`                                                                                                             | in the class        |
| `ftpcamera/network.go:96-105`                                                                                                             | unsure              |
| `reclaim`, `convert`, the rclone tools, `sshkey`, `metadeploy`, `wsimedia`, `wsipost`, `nvidiastatus`, `stt`, `watermark`                 | outside             |
| the rest of `sysupdate`, `wsi`, `ftpcamera`, `nord` and `open`                                                                            | outside             |
| `vmtest`, the git wrappers, `setuprclone`, `consumer`, `diskalert`, `chatclientinfo`, `watchlist`, `release`, `toolrange`, `checkoutgate` | outside             |

## Fourth search

**Technique:** by machine. A trial form of the first rule counted a function of the same package as a run when it runs a
command and gives its error as the last result.

- Over the tree with every fix in: 35 findings in `src-go`, 0 in `src-go/qa`. Each was read. None is in the class: the error
  is said through a function value or a helper, or returned, or it belongs to a stop the program asked for, or the path ends
  in a failure.
- Over the tree before the third search's fixes: it named none of the four places that search found.

**What it cannot see:** a wrapper in another package, and one whose last result is not an error.

It is a form of the rule, so it does not count as one of the independent techniques of clause 3.1.

## Fifth search

**Technique:** backwards from the end of each command: what does it print or exit with, and which run decided that? Two
readers, since the first ran out of room after 25 of 38 commands; the second took the nine the first had not traced.

**Read:** the commands of `src-go/cmd` that are this repository's. Four were traced only in part by the first reader; of
these the second finished `ftp-camera` (but its teardown and network), `meta-deploy` and `tool-versions`.

| Place                                                                                                                             | The searcher's word |
| --------------------------------------------------------------------------------------------------------------------------------- | ------------------- |
| `open/launch.go:126-141`                                                                                                          | in the class        |
| `wsi/record.go:116-119`                                                                                                           | in the class        |
| `vmtest/probe.go:54`, `vmtest/guest.go:346`, `vmtest/copycheck.go:57`                                                             | in the class        |
| `disktriage/worktrees.go:126`, `rclonerc/rclonerc.go:136-143`                                                                     | unsure              |
| `setuprclone/app.go:452`, `toolrange/pins.go` (`read`)                                                                            | unsure              |
| `vmtest/guest.go:130`, `vmtest/run.go:453`                                                                                        | unsure              |
| `ftpcamera/upload.go:241`, `ftpcamera/server.go:91`, `ftpcamera/remote.go:125`                                                    | unsure              |
| `vmtest`'s other runs, `ftpcamera/prune.go`, `open/choose.go`, `consumer/app.go`, `nvidiastatus/app.go`, `reclaim/actions.go:312` | outside             |

## Sixth search

**Technique:** from the branch. Every branch taken because an error is set was listed by plain text, package by
package and then the commands, and the reader asked of each whether the error is in what the branch returns, prints or stores. Neither the
runner nor the outcome was the starting point.

**Read:** 1,965 branches listed; the 151 whose body never names the error were shown and judged. A branch that names it was
not read one by one. Six ranges of `vmtest` went unread by the searcher after a refused command, and were read
afterwards by the author: a list file, a date, the installer's log and a size, which are no runs, and two that return the
error.

| Place                                                                    | The searcher's word                      |
| ------------------------------------------------------------------------ | ---------------------------------------- |
| any                                                                      | none in the class                        |
| `wsi/prepare.go:304,348`, `ftpcamera/upload.go:237`, `vmtest/run.go:447` | a true failure that leaves out its cause |
| `rclonerc/rclonerc.go:123`, `nord/connect.go:128`, `convert/app.go:221`  | unsure, of the same kind                 |

## Seventh search

**Technique:** forward from every run. Each call that starts a command was listed by plain text, and the reader wrote down
where its error goes on every path: returned, tested, said, dropped, never tested, or stored, and then who reads the store.
It did not start from error branches and skipped no call for naming its error.

**Read:** every listed call, on the tree at `96249bbdb`, the vendored kit among them; the trees that moved to ccy's
repository were left out. The updater behind `tool-versions` and one part of `gh-account-setup` were not followed to the top.

| Place                                                                                 | The searcher's word                                        |
| ------------------------------------------------------------------------------------- | ---------------------------------------------------------- |
| `open/launch.go:135`                                                                  | in the class; judged outside here, for the reason given    |
| two more of this repository's, both named by an earlier search                        | one in the class, one unsure; both taken as in the class   |
| `vmtest`'s and other tools' failures that add the run's error to a cause of their own | in the class; judged outside here, since the error is said |
| places that turn a signal into an exit status, and two others                         | unsure; judged outside here, since the failure stands      |
| failures that show the program's words or a signal's number and not the error         | true, without the cause                                    |
| the kit's, and another repository's                                                   | reported to their owners, and not listed here              |
