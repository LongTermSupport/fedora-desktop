## 11:16 · decision · — — The claude play follows play-teamchat in the main run

The main run's order changes: play-claude-yolo.yml now follows play-teamchat.yml in
playbook-main.yml (the team coordinator's decision, reversible by revert).

Why: the claude play now installs the pinned teamchat, so that an unattended cycle that moves a
coupled pin moves both tools (the DBF unit on branch fix-selfupdate-teamchat-pin). It installs
into the owner group and program directories that only play-teamchat.yml creates, and refuses
where they are absent. Imported before play-teamchat.yml, the claude play stopped the main run on
a fresh host that declares teamchat.

The move also fixes a latent fault already on F44: the claude play's notice-verb probe (where
ccy_screen_watch is set) asserted a teamchat that only the later play-teamchat.yml installs.

What the main run does now, in order, on a host that declares teamchat (teamchat_teams or
teamchat_owner_group):

1. The plays before it, as before, up to play-python.yml.
2. play-claude-code-consumer.yml (ccc), which builds its own image through
   tasks/claude-yolo-image.yml and reads the pinned ccy release; it needs nothing play-claude-yolo
   installs.
3. play-comms.yml to play-vpn.yml, unchanged.
4. play-teamchat.yml: the owner group, the program directories, the teamchat install and the
   teams.
5. play-claude-yolo.yml: cc and ccy, then the shared teamchat install finds the group and
   directories, sees the pinned version in place and changes nothing; then the notice-verb probe
   finds the teamchat just installed.
6. play-gsettings.yml, play-ZZ-repo-cleanup.yml, play-ZZZ-passwordless-sudo.yml, as before.

A host that declares no teamchat skips play-teamchat.yml and the claude play's teamchat install,
both under the same gate. In the unattended cycle the claude play runs alone, and its check
refuses only a host whose teamchat was never provisioned.

A test in tests/helpers/self_update/test_affected_plays.py holds the order (play-vpn before
play-teamchat before play-claude-yolo). It was red against the old order: 30 not less than 20.
