## 06:16 · correction · 26-12-08/15:49 — The git-prompt-fetch shim ran without root; a qa-ansible rule now catches the class

The forwarding shim for the old git-prompt-fetch name (play-git-configure-and-tools.yml, "Forward
the Old git-prompt-fetch Name to \_git-prompt-fetch") wrote root-owned /usr/local/bin/git-prompt-fetch
from a become: false play with no become of its own, so every run of the play failed with
"Destination /usr/local/bin not writable"; the arm64 install workflow caught it on F44.

Defence Before Fix: the class is a play's task that writes a root-only path, or gives a file to
root, without running as root. qa-ansible gained the rule system-write-without-become
(src-go/qa/ansible/systemwrite.go, CLAUDE/QA.md section of the same name; fixtures in
tests/fixtures/ansible-system-write-without-become/), reported with the play-UX findings, so it is
blocking wherever qa-ansible runs. It was red on this task alone; the sweep over the whole tree
found no other instance (the other "Forward the Old ..." shims of this plan already run as root).
The task now has become: true. The changed-plays entry of meta-deploy.list already runs the play.
