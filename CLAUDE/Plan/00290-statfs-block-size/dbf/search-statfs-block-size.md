# Search: statfs byte counts computed with a size other than the fragment size

Searcher: independent DBF searcher. The dispatch did not contain the rule. Scope: `git ls-files`
minus `src-go/vendor/`, `CLAUDE/Plan/Completed/`, `untracked/`, `src-go/qa/rules/`,
`src-go/qa/go-qa.toml`. No detector or linter was run. (The Write tool was unavailable, so this
file was written through Bash.)

## Result

In-class instances: 1. Correct readers: 3 statfs readers plus consumers. Unsure: 0.

### In class

1. `src-go/internal/wsi/app.go:81-90`, `freeKB`. Confident. Found by text search (`Bsize`, `Statfs`).

       if st.Bsize <= 0 { return 0, fmt.Errorf("statfs %s: block size %d", dir, st.Bsize) }
       return st.Bavail * uint64(st.Bsize) / 1024, nil

   Bavail is in Frsize units and Bsize is multiplied in. The zero guard also tests Bsize, so it
   does not protect the Frsize path. The result feeds `Env.FreeKB` (app.go:52, wired at
   app.go:74). The only consumer is `src-go/internal/wsi/prepare.go:219-223`, which compares it
   with `minFreeKB = 10240` (prepare.go:32): the free-space check the hazard describes. The
   consumer does no block arithmetic itself.

### Correct readers (coverage)

- `src-go/internal/diskspace/diskspace.go:45-54`, `Statfs`. Guards `Frsize <= 0`, then
  `size := uint64(st.Frsize)`, `Total: st.Blocks * size`, `Free: st.Bavail * size`. Correct.
  Callers go through it and do no block arithmetic:
  - `src-go/internal/diskalert/diskalert.go:69,184`
  - `src-go/internal/sysupdate/sysupdate.go:50,58` and `tidy.go:95-100`
- `src-go/internal/vmtest/prune.go:74-96`, `freeBytes` and `freeOf`. Uses `st.Frsize`, guards
  `Frsize <= 0` and overflow, returns `blocks * st.Frsize`. Correct. Test `prune_test.go:396-407`
  uses Bsize 4096, Frsize 1024. Consumers `prune.go:460`, `retention.go:262` take FreeBytes only.
- `src-go/internal/vmtest/prune.go:105`, `st.Blocks * 512`: this is `syscall.Stat_t` from
  `Lstat`, not `Statfs_t`. `st_blocks` is in 512-byte units, so it is correct and outside the class.
- Test-only: `diskalert_test.go`, `tidy_test.go`, `diskspace_test.go` use `Space` fakes or call
  `Statfs`; no arithmetic.

### Not in class, noted

- `fedora-install/setup-netinstall-boot.bash:232-233,247-249,930-936`: `df --output=avail`
  gives 1 KiB units (default 1K blocks), so `* 1024` and `/ 1024` are correct.
  `btrfs filesystem usage -b` (line 228) is in bytes. No `stat -f` space read.
- Three shell files (`.claude/init.sh:2205`, `.claude/provision.sh:1051`, and the hooks-daemon
  skill install script at line 170) use `stat -f %m`, which is BSD mtime, not a filesystem
  query. False matches.
- `src-go/internal/reclaim/report.go`: `df -h ... --output=target,size,used,avail,pcent` and
  `du -s -B1`; no block-size multiplication.
- `scripts/collect-diagnostics.bash:305,310`: `df -hT` and a btrfs capture, diagnostic text only.
- Python: no tracked file uses `os.statvfs`, `os.fstatvfs` or `shutil.disk_usage`. The
  `psutil` hit at line 2667 of `.claude/init.sh` is a comment.
- JavaScript/GNOME extensions: no Gio `FILESYSTEM_FREE`/`FILESYSTEM_SIZE` and no `fs.statfs`.
  Node's `fs.statfs` returns `bsize` (optimal transfer block size) with `blocks`, `bfree`,
  `bavail`, and has no `frsize`. A Node reader could not avoid the ambiguity; none exists here.
- Docs and plans mentioning the class (`CLAUDE/GoProjectRules.md:3289-3292`, plan 00192 vmtest
  F7 reports, plan 00209 SPEC-n2e, plan 00257, plan 00266) are descriptions, not code.

## Text search (commands run)

All over `git ls-files -z`, filtered with `grep -zv` for the excluded trees, then `xargs -0 grep -nIE`.

1. `Statfs|statvfs|Bavail|Bfree|f_bavail|f_bfree|f_blocks|f_bsize|f_frsize|Frsize|Bsize|stat (-f|--file-system)|disk_usage|statfs|filesystem-(free|size)|query_filesystem_info`
   (whole tree).
2. `df` as a word, non-markdown files.
3. `\.Blocks\b|\.Bfree|Fstatfs|x/sys/unix|Ffree|\bBlocks:` over non-test files. No `unix.Statfs`
   or `Fstatfs` exists anywhere.
4. `FILESYSTEM_(FREE|SIZE|USED)|filesystem::|fs\.statfs|statfsSync|\.bsize`: no hits.
5. `os\.statvfs|shutil\.disk|psutil|disk_usage`: only the comment in the init script.
6. `free_space|freeSpace|free_kb|freeKB|avail(able)?_(bytes|kb|space)|\bfree_bytes|FreeBytes|DiskFree|freeBytes`
   (hand-rolled and intermediate names; led to the consumers).
7. `\bdu -|findmnt.*(AVAIL|SIZE)|lsblk.*(SIZE|FSAVAIL)|--output=(avail|size)|\bbtrfs filesystem`.
8. `grep -rln 'Bsize\|Blocks' src-go --include=*.go` outside vendor and qa/rules: other hits are
   unrelated words (`RelabelBlocks`, `duplicateManagedBlocks`).
9. A list of Python/JS/TS files filtered for `statvfs|statfs|available|free`: no statfs reader.

`grep` exited 123 once only because one tracked path was not a readable file here.

## Reading (by hand)

`wsi/app.go:78-92`, the `prepare.go` call site and constant, `diskspace.go`,
`vmtest/prune.go:74-108`, `sysupdate/tidy.go:88-112`, `diskalert/diskalert.go:180-192`, and the
`setup-netinstall-boot.bash` `df` sites.

## What each technique found that the other could not

- Text search alone: the single in-class line, the complete list of statfs readers across all
  languages, and the absence of `unix.Statfs`, `Fstatfs`, Python, JS or `stat -f` space readers.
  Reading could not have covered 10264 files.
- Reading alone: that `freeKB` also guards on Bsize, not Frsize; that `Stat_t.Blocks * 512`
  at `prune.go:105` is a different struct with a correct unit; that `df --output=avail`
  arithmetic uses 1 KiB correctly; that the FreeKB result reaches a threshold check. Text
  search matched these lines but could not classify them.
- Neither technique found a second Bsize-multiplied reader; further searches found nothing new.
