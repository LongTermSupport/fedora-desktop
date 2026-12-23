# Independent search: unattended-moved pin whose coupled partner is deployed by a non-allowlisted play

Searcher: independent; the dispatch named the class and hazard, not the rule. Worktree fix-sut, branch fix-selfupdate-teamchat-pin.
Allowlist (helpers/self_update/unattended-plays.json): only `playbooks/imports/play-claude-yolo.yml`.
Read-only except this file. No linter or detector was run. `python3 -m helpers.self_update.affected_plays --changed <path>` was run as existing path-to-play behaviour.

## Forms expected before searching

1. Two pin files that must be equal (ccy and teamchat release pins), one play per pin.
2. A pin read by several plays, only one of them allowlisted.
3. A value baked into a built artefact (ldflag, image label) from one pin while the thing it must match is installed elsewhere.
4. Toolchain floors (Go) that a build in the allowlisted play depends on, installed by another play.
5. Asserts in the allowlisted play that probe a host tool another play installs.
6. Pins duplicated across files "until X is retired".

## Searches run

- grep over the tree (excluding .git, Plan, JOURNAL, vendor where noted) for: ccy_teamchat_version, ccy_image_go, "must match", teamchat-release, tuwunel.pin, ccy-release.pin, ccy-release-command, ccy-release-tree, claude-yolo-image.yml, deploy-freeze, fzf-pin, install-fzf, golang_min_version, GOTOOLCHAIN, SKIP-NOT-ALLOWED, and NOT-ALLOWED / not_allowed / skipped in helpers/self_update.
- git ls-files filtered for pin and release files.
- affected_plays --changed for ccy-release.pin, teamchat-release.pin, teamchat/tuwunel.pin, vars/fzf-pin.yml (the last three runs timed out or were not read; no conclusions rest on them).
- Reading: play-claude-yolo.yml (imports; ccy command installs; lines 925-960), play-teamchat.yml header and vars, tasks/ccy-release-command.yml, ccy-release-tree.yml, claude-yolo-image.yml, deploy-freeze.yml, play-claude-code-consumer.yml, vars/version-pins.yml, vars/golang.yml, both pin files, src-go/qa/toolchain/ccyreleasedrift_test.go and ccyimagego_test.go, helpers/self_update/cycle.py `_plays_to_run` (372-386).

## Instances (4)

### 1. teamchat host pin vs ccy pin (the originating instance) - confident
- Moved unattended: files/usr/local/share/ccy/ccy-release.pin (ccy_version v0.1.69, ccy_teamchat_version), deployed by play-claude-yolo.yml via tasks/ccy-release-tree.yml and tasks/claude-yolo-image.yml:17 (the image carries teamchat).
- Partner: files/usr/local/share/teamchat/teamchat-release.pin (teamchat_version), installed only by playbooks/imports/play-teamchat.yml (reads it at line 132).
- Coupling asserted: src-go/qa/toolchain/ccyreleasedrift_test.go:17-23 and 76-92 (finding at 92); comments in both pin headers.
- affected_plays on a teamchat-release.pin change prints only `UNRESOLVED play-teamchat.yml ... {{ tc_digest }}` (line 561), so nothing runs it unattended.

### 2. Host teamchat `notice` verb probe inside the allowlisted play - confident (variant)
- play-claude-yolo.yml:930-956: when ccy_screen_watch is true the play runs `teamchat help notice` on the host and asserts rc 0. Host teamchat comes from play-teamchat.yml (instance 1's partner).
- The cycle moves ccy-teams and ccy-session-screen-watch (lines 825, 917) but not the teamchat they need, so here the mismatch fails the allowlisted play instead of passing.

### 3. Freeze tools from the same ccy pin - confident
- tasks/deploy-freeze.yml:37-39 installs podfreeze / lxcfreeze through tasks/ccy-release-command.yml from the same pin (plays optional/common/play-podfreeze.yml, play-lxcfreeze.yml).
- affected_plays on a ccy pin change: RUN play-claude-yolo.yml, SKIP-NOT-ALLOWED for both freeze plays and play-claude-code-consumer.yml.
- vars/version-pins.yml:213-216 states the pin is installed by play-claude-yolo.yml and the two freeze plays.
- No assertion that these must match was found; "must match" is unconfirmed (same release family).

### 4. ccc command vs ccy image - unsure (coupling real, effect not traced)
- play-claude-code-consumer.yml:50-90 builds the shared image through tasks/claude-yolo-image.yml, reads REQUIRED_CONTAINER_VERSION from the release launcher, and bakes it into ccc (`go_command_ldflags: -X main.RequiredVersion=...`).
- The play is SKIP-NOT-ALLOWED on a ccy pin change. After an unattended update the shared image is rebuilt at the new container version while ccc still carries the old RequiredVersion. What ccc does on that mismatch was not traced.

## Couplings judged NOT instances

- ccy_image_go (ccy-release.pin) vs ccy_image_go_floor (vars/golang.yml): held by ccyimagego_test.go:57-70, a test only; the floor is read by no play; ccy_image_go and the Dockerfile ARG it is checked against move together in the one allowlisted play (tasks/ccy-release-tree.yml refuses a mismatch).
- Host Go (golang_min_version) vs Go builds in play-claude-yolo.yml: that play does `import_playbook: play-golang.yml` (line 8), so the toolchain moves with it. Not split.
- ccy_container_version vs launcher REQUIRED_CONTAINER_VERSION, ccy_libs, ccy_lib_commands, ccy_sha256: all from one tarball and one play, checked by tasks/ccy-release-tree.yml.
- fzf (vars/fzf-pin.yml): imported by play-claude-yolo.yml:788 and by play-basic-configs, play-cli-tools, deploy-freeze; all install one /opt/fzf-<version> with one symlink, a single shared pin, so no split.
- agent-bus/tuwunel.pin vs teamchat/tuwunel.pin ("a bump changes both", version-pins.yml:187-189): neither is deployed by an allowlisted play; agent-bus-install appears only in play-agent-bus-v1-removal.yml. No unattended mover.
- vars/ccy-arch.yml: one file read by the same command task for every play.

## Where a non-allowlisted play's input changes and nothing tells a person

- helpers/self_update/cycle.py:372-386 (`_plays_to_run`) returns only `report.run`. The SKIP-NOT-ALLOWED marker (affected_plays.py:1182) is printed by the CLI; grep for NOT-ALLOWED, not_allowed and skipped in cycle.py, update.py, alerts.py and gate.py finds nothing. A changed teamchat or freeze or ccc input gives no alert, journal line or report on the host.
- The only person-facing signal is the ValueError at cycle.py:381 for an UNRESOLVED reference in an allowlisted play, not for skipped plays.
- A teamchat-release.pin change alone yields an UNRESOLVED line for play-teamchat.yml and one SKIP-NOT-ALLOWED line (counted by the completed run; the play name was not printed in the run output I kept), and no RUN.

## Technique attribution

- Text search found: instance 1 (pin lines, test, comments), instance 3 (deploy-freeze.yml import, manifest comment), the pin file list, and the empty grep for SKIP-NOT-ALLOWED readers in the cycle code.
- Reading found, and text search could not: instance 2 (an assert on a host tool another play owns, no shared string), instance 4 (the coupling is an ldflag fed from a slurped launcher line), and the judgements that play-golang.yml is imported by the allowlisted play and that fzf is one shared binary.
- Text search could not check: runtime effect of the ccc mismatch (not traced) and whether affected_plays marks a play skipped (confirmed by running the helper as existing behaviour).
