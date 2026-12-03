# Plan 00286: independent review

Scope: PLAN.md and inventory.md checked against the tree at the branch tip. Most of the
inventory's `file:line` evidence I spot-checked is correct (token-usable.bash:19,
docs/ccy.md:1940, ps1-prompt:89, git-prompt-hardened.bash:26, wsi-claude-process:29,
postProcess.js:52, extension.js:1073/1104, wsi-stream:49, wsi-model-manager:95, prepare.go:29,
history-search.bash:37, the unit ExecStart lines, play-prevent-ssh-suspend.yml:38,
gh-multi-profile.sh:19, play-podfreeze.yml:65-68 for the Plan 00079 precedent). The five
help-test `notOurs` exclusions are right, and so is the claim that Go skips `_` directories.
The findings below are what does not hold.

01. **HIGH: Q4's recommended "remove the old name in the same play run" breaks callers that are
    already loaded, and the plan's shim test ("a caller outside this repository's plays") does
    not catch them.**
    Evidence: files/var/local/ps1-prompt:89 bakes `$(git-fetch-age)` into an exported `PS1`.
    Every terminal already open keeps that string, so once the play removes
    `/usr/local/bin/git-fetch-age`, every prompt in those terminals prints "command not found"
    until the shell is restarted. The same applies to:

    - `bash-history-rank` (Ctrl+R function from history-search.bash:37, defined in open shells);
    - `git-prompt-fetch` (git-prompt-hardened.bash:26);
    - `gh-print-auth-url` (the gh function from profile.d/gh-multi-profile.sh:19);
    - the GNOME extension's `wsi-postprocess`, `wsi-lower-media-volume` and `wsi-article-window`.
      The extension's JS stays in gnome-shell's memory until the next login on Wayland.

    All of these callers are inside this repository, but they are live in processes that the
    play does not restart.
    Fix: reframe Q4 around "a caller the play run cannot refresh" (open shells, the loaded shell
    extension, running user units, projects' own Dockerfiles `FROM claude-yolo:base`). Recommend
    a forwarding shim with a set removal point (next release, or after a login) for each name
    whose callers are shell functions, PS1 or extension JS.

02. **HIGH: the detector as described cannot find every install, so "fails when an installed
    executable is missing from the table" would pass green while missing installs.** The plan
    names three install forms: `go_command_dest`, copy/template into a PATH directory, and
    Dockerfile `COPY`. The tree also installs through:

    - names held in variables: play-teamchat.yml:115-116 (`tc_member_link`, `tc_admin_link`, used
      at :584-603 with `state: link`); tasks/deploy-freeze.yml:41 (`go_command_name: "{{ freeze_tool }}"`);
    - loops: play-network-tools.yml:122 and play-collaboration.yml:42 (`{{ item }}`);
      play-rclone.yml:546 (`{{ item.name }}-push`);
    - `get_url`: play-gnome-shell-extensions.yml:48;
    - Dockerfile `RUN printf > /usr/local/bin/...` and `ln -s`, not `COPY`: Dockerfile:213-220
      (wl-paste), :452-480 (agent-browser-\*), :587 (pingbus-status-line);
    - runtime links made by programs: src-go/internal/ccystart/ccystart.go:60,66
      (`/usr/local/bin/pingbus`, `/usr/local/bin/teamchat`) and entrypoint.sh:476 (`ccy-claude`);
    - an installer script: files/usr/local/sbin/agent-bus-install:500-501.

    Fix: in the plan, say how the gate resolves Jinja variables and loops: evaluate play `vars:`,
    or require the table row to name the play and the task, or reject a dest whose name is
    templated unless it has a table row. Add Dockerfile `RUN` redirects and `ln` to the scan. List
    the runtime-linked names as rows the gate cannot discover. Make Task 3.2's `triage.bash` the
    completeness proof: list the real PATH directories on the host and in a fresh container, and
    diff them against the table.

03. **HIGH: Task 2.1 renames `pingbus-status-line`, which Plan 00282 deletes.**
    Plan 00282 PLAN.md:488-489 (Task 4.1) deletes `cmd/pingbus-status-line`, and its
    RESEARCH-sweep.md:647 removes the Dockerfile builder and link lines. The Non-Goals list (PLAN
    line 45) excludes v1 tools but names only `agent-bus-install`, `agent-bus-lightning` and v1
    `pingbus`. It also misses `agent-bus`, `agent-bus-claude` and `pingbus-status-line`. The image's
    status line is also matched as text against users' settings files
    (src-go/internal/pingbus/statusline/settings.go:145-150, `kitCommandName`). A rename would
    have to change that as well, which is wasted work.
    Fix: move `pingbus-status-line` (both rows), `agent-bus` and `agent-bus-claude` into the v1
    non-goal, drop it from Task 2.1, and recount.

04. **MEDIUM: the counts do not add up.**

    - "Ten of the 38 MACHINE ones are already off PATH" counts `pingbus-status-line` once as "host
      pingbus-status-line" (off PATH). Its single row also stands for the image link on PATH
      (inventory.md:36). The on-PATH families listed at inventory.md:192-203 add up to 29, not 28:
      ccy 4, teamchat 2, git/ssh 5, wsi 12, other 6.
    - The PLAN's "28 … leaving 26" therefore gives 27. Once pingbus-status-line goes with 00282
      (finding 3), it is 26 again, but for a different reason.
    - `ssh-with-agent.bash` and `rclone-rc-auth.bash` are called "off PATH" (inventory.md:205-208),
      but they sit in `~/.local/bin`, which is a PATH directory, with mode 0644
      (play-basic-configs.yml:498, play-rclone.yml:486).

    Fix: count per (name, install location), not per name, and say what the gate does with a
    non-executable file in a PATH directory (see finding 5).

05. **MEDIUM: the plan contradicts itself on the two sourced libraries.** PLAN lines 70-72 list
    `rclone-rc-auth.bash` and `ssh-with-agent.bash` for allowlist row moves, which implies a
    rename. Inventory.md:205-208 says they are off PATH and keep their names (Q1a). Task 2.2
    omits `ssh-with-agent.bash`, and Task 2.4 has no rclone task.

    As the detector is worded ("a MACHINE row installs to a PATH directory"), it will flag both,
    because they are in `~/.local/bin`.
    Fix: decide one way. Either the gate keys on "executable in a PATH directory" (then they are
    exempt and need no allowlist row move), or both are renamed and get tasks. A cleaner option
    is to move sourced libraries out of `~/.local/bin` to `~/.local/lib/<family>/`; that could be
    a Q.

06. **MEDIUM: "the `_` name exists only at install time, through `go_command_dest`" is
    incomplete.** Other Go build paths name the output directly:

    - Dockerfile:87 (`go build -o /out/ccy-start-claude`), copied at :533;
    - Dockerfile:88, the build of pingbus-status-line;
    - tasks/teamchat-build-go-commands.yml, through play-teamchat.yml:426-479.

    Several tests also tie the deployed name to the build name or to a literal dest string:

    - src-go/internal/chatclientinfo/hole_test.go:104 asserts
      `go_command_name: <basename(dest)>` beside its dest;
    - src-go/internal/teams/seatsweep/seatsweep_test.go:318;
    - scripts/test-cc-teams.bash:281;
    - scripts/test-ccy-agent-bus.bash:339.

    Fix: name each build path in the convention section, and add "tests that assert the dest
    string or name == basename(dest)" to the caller sweep checklist for each rename.

07. **MEDIUM: renaming a dest without renaming the source file silently drops coverage from
    `qa-deployed-drift`, and the plan does not say which is renamed.**

    - qa-deployed-drift compares `files/home/.local/bin/<name>` with `~/.local/bin/<name>`, and
      compares only when the deployed copy exists (CLAUDE/QA.md:800-830). A source `wsi-setting`
      deployed as `_wsi-setting` is then simply never compared. That is a skip that prints a pass,
      the Plan 00081 F4 failure mode, which QA.md:826-829 already records for `.j2`.
    - Fix: say that the source file under `files/` is renamed to the `_` name together with the
      dest, so that repo path and deployed path stay identical.
    - Add a deployeddrift check that every `files/home/.local/bin` file has a matching play
      `dest:` basename.

08. **MEDIUM: dropping `.py` in the rename breaks Python QA and a test.**

    - tests/helpers/kernel_versions/test_manage_kernel_versions.py:18,24 loads
      `manage-kernel-versions.py` through `importlib.util.spec_from_file_location`. That call
      infers its loader from the `.py` suffix and returns None for an extensionless path.
    - ruff and the Python gates select files by `*.py`, so `_fd-manage-kernel-versions` and
      `_wsi-faster-whisper-transcribe` would leave ruff's scope unless they are added explicitly.

    Fix: keep the extension on the source file and rename only the dest (but see finding 7), or
    list the ruff include and test-loader changes in Task 2.3 and Task 2.4.

09. **MEDIUM: the inventory misses PATH installs, and the convention has no rule for
    third-party programs.**

    - Missing installs: `/usr/bin/gnome-shell-extension-installer`
      (play-gnome-shell-extensions.yml:45-50, get_url). Its only caller is Ansible
      (:74), so it is MACHINE by the plan's own definition, and it is on PATH.
    - `/usr/bin` (also the image's `/usr/bin/yq`, Dockerfile:239) is not in the Goals' list of
      PATH directories (PLAN line 34-35).
    - `agent-bus-claude` is not listed. It is linked into LXC members' `/usr/local/bin`
      (docs/agent-bus-lxc-members.md:58,298); it is v1 (finding 3).
    - Members' PATH directories (LXC, VM, docker members, where teamchat is linked too) are
      neither in nor out of scope.
    - Third-party programs: fzf, speedtest, ART and gnome-shell-extension-installer keep upstream
      names. Today only "impersonates another program" is exempt.

    Fix: add `/usr/bin` to the scanned set, add an "upstream program under its upstream name"
    exemption kind (or a Q), and state member hosts' PATH as in or out of scope.

10. **LOW: the help test would not catch a help text that still names the old command.**
    helpcheck_test.go:212-216 only requires stdout to contain `filepath.Base(bin)`, the
    directory name, as a substring. A renamed `_ccy-token-usable` whose usage line still says
    `ccy-token-usable` passes, as does one that says `_ccy-token-usable`.
    Fix: in each rename task, update the usage line to the installed name, or extend helpcheck
    with a table of installed names.

11. **LOW: wrong reason for `ccc`.** Inventory.md:17 and :183-184 say `ccc` is excluded
    because it "passes args through to ccy". helpcheck_test.go:45 says "turned off (issue
    #452): every run refuses until it comes back".

12. **LOW: Task 2.1's `entrypoint.sh` rename is under-scoped.**

    - Its source is allowlisted (scripts/bash-limits.allowlist:48), but PLAN lines 70-72 omit it
      from the allowlist list.
    - It is also copied by tasks/claude-yolo-image.yml:49-50 and listed at :334.
    - It is the image `ENTRYPOINT` (Dockerfile:633), which nobody tab-completes.
    - Projects' own images built `FROM claude-yolo:base` (docs/ccy.md:1200) are callers outside
      the repo.

    Fix: consider exempting `entrypoint.sh` by kind ("container ENTRYPOINT"), or add those sites
    to the task.

13. **LOW: classification notes.**

    - `faster-whisper-transcribe` has a human-facing doc: docs/features/speech-to-text.md:178-179
      ("when you run that script by hand"), so it is BOTH, or the doc should change.
    - `wsi-resolve-model --realtime` (speech-to-text.md:173) is prose about the play, not an
      instruction, so MACHINE stands.
    - `chat-client-info` is HUMAN only under Q5(a); tie that row to Q5 explicitly.

14. **LOW: missing owner question: where the rule is written down.** Nothing says which doc
    states the convention: CLAUDE.md, AnsibleStyle.md, or a new section in QA.md/GoProjectRules.md.
    Task 1.2 picks "GoProjectRules.md or QA.md" for the gate only.

Public-repo check: no hostnames, usernames, checkout paths or other estates' names were found
in PLAN.md, inventory.md or the JOURNAL. The only "home" path hits are the
`files/home/bashrc-includes` repository paths.

## Response (plan author)

Applied in PLAN.md and inventory.md: 01 (Q4 reframed around callers a play run cannot refresh; shim recommended for those names), 02 (detector sources widened; templated dests need a row naming play and task; run-time links are marked rows; triage.bash diffs real PATH), 03 (v1 tools incl. pingbus-status-line, agent-bus, agent-bus-claude moved to the Plan 00282 non-goal), 04 and 05 (counted per install location: 29; the two 0644 libraries are not commands and keep their names), 06 (build paths and dest-asserting tests named), 07 (source and dest renamed together), 08 (extensions kept), 09 (/usr/bin scanned; upstream-name exemption kind; members out of scope), 10 (usage line updated per rename), 11 (ccc reason fixed), 12 (entrypoint.sh exempt by kind), 13 (faster-whisper-transcribe and chat-client-info tied to Task 1.1 and Q5), 14 (convention documented in QA.md, Task 1.2; not an owner question).
