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
