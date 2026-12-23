## 19:27 · decision · — — ptrace_scope=1 moves to play-basic-configs.yml

D5's ptrace half moved out of this plan's play. A desktop that never runs the opt-in, server-only
play-self-update.yml kept Fedora's kernel.yama.ptrace_scope = 0, so the hardening reached only
the self-update servers. play-basic-configs.yml (always run, every profile and audience) now
writes /etc/sysctl.d/60-fedora-desktop-ptrace.conf, applies it and reads it back.
play-self-update.yml keeps only the read-back and refuses to install the cycle without 1; its
"off" path no longer removes the drop-in, which it no longer owns. acceptance.bash check 3 now
points at play-basic-configs.yml. The defect class is held by the qa-ansible rule
hardening-in-optional-play (CLAUDE/QA.md). Task 4.7's text stays as the record of what was built.
