## 10:12 · decision · —

Owner decision on restored seats and SSH keys (questions room, 7 Dec, verified human sender), verbatim: "keep the desktop restrictions. SSH agent that is running shoudl be useable for a restarted seat, but beyond that there should be no plain text SSH passwords anwyhere on the laptop".

This answers the coordinator's open item: whether to put the restore-only passphrase file of Plan 00135 Task 6.2 on the laptop. That option was recommended, and it is now rejected. The desktop keeps its current behaviour. The new Task B.9 makes a restored desktop seat use the SSH agent that is already running, and keeps every passphrase off disk on a desktop.
