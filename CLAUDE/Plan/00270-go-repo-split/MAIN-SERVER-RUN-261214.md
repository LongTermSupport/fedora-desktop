# A full `playbook-main.yml` run on a server-profile host that runs live sessions (code at af03696dc)

Read for planning a full unattended run (`run.bash` headless, `RUN_BASH_GIT_REF` pinned,
`RUN_BASH_SUDO_PASSWORD_FILE`) on a host whose default target is not `graphical.target`, so
`provisioning_profile` is `server` (`environment/localhost/group_vars/desktop.yml:25-26`), and which
hosts live ccy sessions in rootless podman containers, host tmux sessions and teamchat services.
Every reference is to commit af03696dc. Each import below answers: (a) does the server profile skip
it; (b) if it runs, can it stop, restart or kill a container, a tmux or cc session, teamchat, the
podman service, or networking; (c) does it make a lasting policy change.

## Plays that can touch a live session or the network

| Play                                       | What can happen                                                                                                                                                           | Where                                                                 |
| ------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------- |
| play-podman (run twice)                    | `podman system migrate` stops every rootless container when `podman ps` lists nothing **or fails** ([#640](https://github.com/LongTermSupport/fedora-desktop/issues/640)) | play-podman.yml:86-97; second run via play-claude-code-consumer.yml:9 |
| play-lxc-install-config                    | **starts** firewalld now if it is off; reloads NetworkManager; restarts NetworkManager on version skew; restarts lxc-net; `sysctl -p`                                     | :105-109, :593-596, :324-331, :598-601, :586-587                      |
| play-teamchat (only if teams are declared) | `team apply` restarts each team unit whose base unit or member program changed: a homeserver outage for that team                                                         | play-teamchat.yml:726-730, :845-853                                   |
| play-vpn                                   | installs firewalld (enabled at boot by preset) where it is absent ([#641](https://github.com/LongTermSupport/fedora-desktop/issues/641))                                  | play-vpn.yml:16-23, :37-42                                            |
| play-AB-dnf-upgrade                        | `dnf "*" latest`: podman, conmon, crun, tmux, systemd, kernel; no reboot task                                                                                             | play-AB-dnf-upgrade.yml:81-85, :266-288                               |
| play-github-cli-multi                      | fails the whole run if a pre-3.70 ccy session is live; rewrites `~/.ssh/config`                                                                                           | :845-873, :452-500                                                    |
| play-network-wait-tuning                   | masks and stops NetworkManager-wait-online (boot ordering only)                                                                                                           | :74-82                                                                |

No play reboots the host. A headless run reboots only with `RUN_BASH_REBOOT=1` (run.bash:3938-3945).

## The priority plays

**play-ZZZ-passwordless-sudo.** It runs, and on the server profile it installs no NOPASSWD rule:
`passwordless_sudo_granted` is false whenever `provisioning_profile == 'server'` (:40-42). The
blockinfile then removes this play's block if present (:63-72) and deletes the kickstart first-boot
rule `/etc/sudoers.d/99-fedora-desktop-setup` if it exists (:74-78).

**play-AB-dnf-upgrade.** It runs (no profile check) and upgrades every package to the latest in the release
(:81-85). It removes half-installed kernels (:254-264) and only prints "REBOOT REQUIRED" for a
kernel change (:266-288). The play stops nothing itself. The packages' own scriptlets are outside
the play and unchecked here: a tmux upgrade leaves running servers on the old binary, and a client of
a new protocol version cannot attach to them; a systemd upgrade re-executes the managers; running
conmon processes keep running.

**play-podman.** It runs as the login user (`become: false`, :9). The store is repaired as root first
(:62-68, tasks/podman-store-repair.yml). `podman ps --quiet` (:86-90) gates `podman system migrate`
(:92-97), which stops every running rootless container, on `rc != 0 or no lines`. A failed probe is
treated as "nothing running" (#640). The user's podman.socket is started and enabled (:50-61), the
container-images prune runs once if it has never succeeded (:212-228), and its timer starts
(:230-236). `play-claude-code-consumer.yml:9` imports this play a second time in the same run.

**play-teamchat.** It is imported only when host_vars define `teamchat_teams` or `teamchat_owner_group`
(playbook-main.yml:51-52). It refuses to run unless firewalld is already running (:267-287). When a
base unit or the member program changes, it applies every present team (:731-744), and `team apply`
(:845-853) restarts each unit whose unit text or program differs from the one it was started on. It
reloads systemd (:719-722) and labels team ports under SELinux (:746-807).

**play-tmux-sessions.** It installs tmux and writes `/etc/tmux.conf` (:20-28). Its configuration check uses
its own socket, `tmux -L config-check … kill-server` (:37-42), and never touches a running server.

**play-vpn.** It installs wireguard-tools, NetworkManager-openvpn, firewalld and python3-firewall (:16-23).
The GNOME applet is skipped on server (:27-32). It writes the openvpn rule permanently with
`offline: true` (:37-42): no reload and no NetworkManager restart. Installing firewalld where it is
absent enables a firewall at the next boot (#641).

**play-claude-yolo.** No session or container is stopped. It reloads systemd, starts
teamchat-seats.timer, stops ccy-token-failover.timer where it is not declared, and stops the old
failover units only with `retire_old`. The image build (tasks/claude-yolo-image.yml:473-499) re-tags
`claude-yolo:latest` under ccy's build lock and removes only images no container uses; running
containers keep their image.

## The other imports

The full per-play reading follows: the server-profile gate, the live effects and the lasting changes
of every remaining import, then run.bash's image build and `RUN_BASH_CCY_RESTORE_SESSIONS`.

Premises: `install_audience: developer` by default (group_vars/desktop.yml:31). The gnome-scope plays
end with `meta: end_play` when `scope == 'gnome' and provisioning_profile == 'server'`.
`shutdown_with_update_sudoers: true` by default (group_vars/desktop.yml:36). A run that sets it false
afterwards removes the rule only on the next run of play-basic-configs.

| Import                       | Server profile                                                                  | Live effect                                                                              | Lasting change                                                                                                      |
| ---------------------------- | ------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------- |
| play-AA-preflight-sanity     | runs                                                                            | none (asserts, :15-84)                                                                   | none                                                                                                                |
| play-basic-configs           | runs (ABRT :830-921, fwupd :926-966 skipped)                                    | none                                                                                     | NOPASSWD rule for shutdown-with-update (:466-474); ptrace_scope=1 live (:511-519); root gets `~/.ssh/id` (:543-553) |
| play-prevent-ssh-suspend     | runs (gsettings skipped :86, :117)                                              | restarts its own ssh-suspend-guard (:123-128)                                            | a new enabled suspend guard service                                                                                 |
| play-suspend-and-lid-policy  | runs unless no suspend state (:91-93)                                           | upower restart and udev reload if changed (:422-455)                                     | logind lid drop-in (:108-126), from next logind start                                                               |
| play-network-wait-tuning     | runs                                                                            | stops NM-wait-online (:74-82)                                                            | NM-wait-online masked: network-online.target no longer waits at boot                                                |
| play-mask-intel-lpmd         | runs                                                                            | stops intel_lpmd if present (:55-61)                                                     | intel_lpmd masked                                                                                                   |
| play-systemd-user-tweaks     | runs                                                                            | linger on (:35-44); user@UID started, not restarted (:46-55); pid 1 reload (:184-191)    | user@.service oomd drop-in (:159-170)                                                                               |
| play-nvm-install             | runs                                                                            | none                                                                                     | none                                                                                                                |
| play-git-configure-and-tools | runs                                                                            | none                                                                                     | cli.github.com dnf repo (:465-486); global git config                                                               |
| play-git-hooks-security      | runs                                                                            | none                                                                                     | none                                                                                                                |
| play-firefox                 | skipped (:21-23)                                                                |                                                                                          |                                                                                                                     |
| play-github-cli-multi        | runs                                                                            | fails the run on a live pre-3.70 session (:845-873); rewrites `~/.ssh/config` (:452-500) | keys uploaded to GitHub (:557, :749); old signing keys deleted (:878-898)                                           |
| play-fonts                   | skipped (:27-29)                                                                |                                                                                          |                                                                                                                     |
| play-rpm-fusion              | runs                                                                            | `@multimedia` with allowerasing may swap packages (:40-47)                               | RPM Fusion repos with `disable_gpg_check` (:14-20)                                                                  |
| play-browsers                | skipped (:38-40)                                                                |                                                                                          |                                                                                                                     |
| play-toolbox-install         | skipped (:25-27)                                                                |                                                                                          |                                                                                                                     |
| play-lxc-install-config      | runs                                                                            | see the table at the top                                                                 | firewalld enabled; lxcbr0 trusted; NM unmanaged lxcbr0; `Host "10.0.*.*"` StrictHostKeyChecking=no (:235-247)       |
| play-podman                  | runs                                                                            | see above                                                                                | podman.socket enabled; prune timer                                                                                  |
| play-python                  | runs                                                                            | pipx QA tools reinstalled at their pins (:133-190)                                       | none                                                                                                                |
| play-claude-yolo             | runs                                                                            | see above                                                                                | see above                                                                                                           |
| play-claude-code-consumer    | its own play skipped (:35-37); imports play-golang and play-podman first (:8-9) | play-podman again                                                                        |                                                                                                                     |
| play-comms                   | skipped (:25-27)                                                                |                                                                                          |                                                                                                                     |
| play-gnome-shell             | skipped (:24-26)                                                                |                                                                                          |                                                                                                                     |
| play-gnome-shell-extensions  | skipped (:38-40)                                                                |                                                                                          |                                                                                                                     |
| play-markless                | runs                                                                            | none                                                                                     | none                                                                                                                |
| play-terminal-emulators      | skipped (:26-28)                                                                |                                                                                          |                                                                                                                     |
| play-tmux-sessions           | runs                                                                            | none                                                                                     | `/etc/tmux.conf` for new servers                                                                                    |
| play-vscode                  | skipped (:22-24)                                                                |                                                                                          |                                                                                                                     |
| play-vpn                     | runs (applet skipped)                                                           | none                                                                                     | firewalld installed and enabled at boot where absent                                                                |
| play-teamchat                | only with teams declared                                                        | see above                                                                                | SELinux module and port labels                                                                                      |
| play-gsettings               | skipped (:20-22)                                                                |                                                                                          |                                                                                                                     |
| play-ZZ-repo-cleanup         | runs                                                                            | none                                                                                     | two COPR repos removed (:32-47)                                                                                     |
| play-ZZZ-passwordless-sudo   | runs                                                                            | none                                                                                     | removes this play's NOPASSWD block and the first-boot rule if present                                               |

play-basic-configs, play-git-configure-and-tools, play-git-hooks-security, play-python and
play-podman each import play-golang.yml first (golang `state: latest`).

## run.bash

**Image build.** run.bash builds no image itself. A full run calls `scripts/gh-account-setup.bash --setup-all` (run.bash:3487), then `ansible-playbook playbooks/playbook-main.yml`
(run.bash:3580-3585). The ccy image is built by play-claude-yolo through
tasks/claude-yolo-image.yml:473-499, as above.

**`RUN_BASH_CCY_RESTORE_SESSIONS`.** `1` writes `ccy_restore_sessions: true` into localhost.yml and `0`
writes false. Unset leaves the file as it is (run.bash:672-699, help :1123-1128). play-claude-yolo
reads it as `ccy_restore_sessions | default(false) | bool`, so it defaults to false. True enables the
user unit `ccy-sessions-restore.service` for the next boot without starting it (:932-938); false
removes its wants link (:942-946). Neither value starts, stops or restarts a session during the run.
On a server host with GitHub accounts, true also requires the saved `github_ssh_passphrase`; an
unattended run with it missing stops (:228-240, tasks/ask-and-save-secret.yml:63-71).

## Unchecked here

- Package scriptlets during the dnf upgrade (tmux, systemd, podman, conmon).
- Which units order themselves after network-online.target once NM-wait-online is masked.
- Whether rootless podman egress (pasta or slirp4netns) is affected by firewalld starting for the first time.
- Whether `ccy_image_build_locked` calls the image prune (the comment at tasks/claude-yolo-image.yml:471-472 says it does).
