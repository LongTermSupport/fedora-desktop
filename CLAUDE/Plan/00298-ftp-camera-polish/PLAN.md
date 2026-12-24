# Plan 00298: ftp camera polish

**Status**: In Progress
**Created**: 2026-12-23
**Owner**: dev
**Priority**: Medium

## Overview

One polish pass on `ftp-camera` (`src-go/internal/ftpcamera`, `playbooks/imports/optional/common/play-ftp-camera.yml`), the owner's words: "the ftp camera process needs some polish". It groups issues #720 to #724 into five slices, each built test first and each reviewed before it lands.

Facts to re-verify when a slice starts: the modes and flags are in `args.go` (`--push`, `--async`, `--async-copy`, default) with the help text in `usage.txt`; the vsftpd log is followed by name (`server.go` `tailLog`, `tail -F -n 0`) and `OK UPLOAD` lines are read by `uploadOf`; `verify.go` already holds a completeness check, and `usage.txt` says `OK UPLOAD` is not proof the file arrived; `--push` is `remote.go push` (`rclone copy` straight to the remote) while `--async-copy` copies through the mount found by `mountPath`/`findMount`; the play labels the upload directory `public_content_rw_t` and sets the `ftpd_use_passive_mode` boolean, sets no other ftpd boolean, and does not read whether the domain is permissive.

## Goals

- The default launch is an async copy with no hotspot and no viewer, after one confirm (#720).
- A session cannot go blind when the log rotates (#721).
- No file is handled while it is still being written (#722).
- Recovery goes through the mount so recovered photos reach the local cache (#724).
- The SELinux denials are explained and the ftpd boolean and file context are planned (#723).

## Non-Goals

- The host-wide SELinux mode decision: the owner's.
- The cloud mount's cache sizing: dropped by the owner under Plan 00297.

## Tasks

### Phase 1: slices that do not touch the server loop

- [x] ✅ **Task 1.1 (#720)**, landed at F44 `f438bd318`: default launch is async copy, hotspot off, viewer off, one confirm; other combinations come from the config file's `LAUNCH_*` keys. The bounded re-prompt is dropped: the confirm is a two-row choice (start or cancel), so no answer can be invalid. With no gum or fzf there is no confirm, so the plain default mode (no copy) starts and the configured launch never does. Red first: tests pin the default config values, the single prompt, that the hotspot and viewer do not start, and the no-picker case.
- [x] ✅ **Task 1.2 (#724)**: recovery goes through the mount and copies only the files the mount lacks, as `--async-copy` does. Decided in the journal before the code: `--copy` is the recovery (it skips a file the mount holds at the same size, and re-sends a short one), `--push` is kept as the direct upload with its help saying it bypasses the mount's cache, and the three places that said to rerun `--push` now say `--copy`. Tests: recovery writes under the mount path and runs no `rclone copy`, and files already present are not copied again.

### Phase 2: the server loop (in this order)

- [x] ✅ **Task 2.1 (#721)** (done with Task 2.2 on one branch, the directory watch; the journal records the decision, the first by-descriptor try that vsftpd's per-connection log open ruled out, and what the log used to give): a session cannot go blind on log rotation. Choose between holding logrotate off during a session, following by descriptor (which follows the rotated file, the wrong one too), or watching the upload directory with inotify so the log is a hint and not the only source. The choice is recorded in the journal, with its reason, before any code; the directory watch with the log kept for arrival lines is the expected pick. Red first, for whichever is chosen: rotate the log mid-session and still see every upload.
- [x] ✅ **Task 2.2 (#722)** (the settle window `UPLOAD_STABLE_SECS`, then the completeness check; see Task 2.1): no file is handled while still being written: require that no other transfer of the same name is open, or that size and mtime are stable for a short interval. First step: reproduce the resend with a fake and read `verify.go` to find which check should have held. Red first.

### Phase 3: SELinux

- [ ] ⬜ **Task 3.1 (#723)**: a read-only `triage.bash` that reads whether `ftpd_t` is permissive, the AVCs, and which boolean or file context each denial wants. Then plan the ftpd boolean and the file-context fix either way, and add a play check that reads the domain's mode and says it in the run output. No `setenforce`, no `semanage permissive` from the play. Red first for what the play text can prove; the rest is a host triage queued through `meta-deploy.list`. TRIAGE RAN (host in permissive mode, no session running): audit2why's 660 explained denials are all ftpd_t on `public_content_rw_t` (write, create, add_name) and name `ftpd_anon_write` or `ftpd_full_access`; the booleans were all off but passive; the upload directory and its rule are already `public_content_rw_t`. Decision: set `ftpd_anon_write` (the narrow one) in the play, install `setools-console` (the triage's `sesearch` was missing, rc 127), say the mode in the run output. Still open: ftpd_t reading the tool's `/run/vsftpd-camera.conf` (labelled `var_run_t`, 4 denials of each read, open and getattr); the triage now asks the policy what ftpd_t may read there, to be run again after the play, and the answer decides a label or a different place for that file. Done when the play has run, the second triage shows the boolean on and answers the config-file question, and the last read has judged it.
  Play check list (what the reader confirms in the diff): the seboolean `ftpd_anon_write` is `persistent: true` and `ftpd_full_access` is never set; `getenforce` has `changed_when: false` and `check_mode: false`; the debug message only reads the mode and the play runs no `setenforce` or `semanage permissive`; `setools-console` sits in the package list; the file-context task and `restorecon` are unchanged. Expected second triage (after the play, host mode unchanged): booleans section shows `ftpd_anon_write` on and `ftpd_full_access` off; the policy section prints an `allow ftpd_t public_content_rw_t` rule under `ftpd_anon_write`; the runtime-config section prints the file's label and what `matchpathcon` says; the last section says whether `ftpd_t` may read `var_run_t` or `ftpd_var_run_t` files. Decision rule: if only `ftpd_var_run_t` is readable, the tool writes `/run/vsftpd-camera.conf` with that label (a file context or a different directory, then a play check); if `var_run_t` is readable, nothing changes; either way an enforcing host needs no further boolean.

### Phase 4: review

- [ ] ⬜ **Task 4.1**: the `qa-reviewer` agent, then the QA reviewer's review of the whole plan. First read done on the landed 1.1 to 2.2 work: its findings are fixed (the recovery hints, the launch keys in the play, the `--exclude` literal test, `usage.txt`, the play summary, `SPEC-ftp-camera.md`, the play queued). Left for the last read, after 3.1: the log-rotation test (the follower's own `tail -F` rotates it; only a real tail can be tested) and the two nit tests that prove less than they claim. Host check for the first run: start `ftp-camera` against the real upload tree, then count the `inotify wd:` lines in `/proc/<inotifywait pid>/fdinfo/*` (the watch runs with `-q`, which hides inotifywait's own "Watches established" line) and compare with the number of directories outside `photos/` and `videos/`, to confirm the library is not watched.

## Success Criteria

- [ ] Each of #720 to #724 is closed by a landed change with its test, or by a ruling recorded here.
- [ ] A default launch with the default config asks once and runs the async copy with hotspot and viewer off.
- [ ] A session sees every upload with the log silent or rotated: the uploads come from the watch of the upload tree, tested with an empty log (a real tail rotates the log; no test can).

## Delivery & Milestones

Each slice is its own branch, test first, go-qa-ci reviewing, landed by a signed merge on a `ci/` branch with CI green. Public text names no host, user or home path.
