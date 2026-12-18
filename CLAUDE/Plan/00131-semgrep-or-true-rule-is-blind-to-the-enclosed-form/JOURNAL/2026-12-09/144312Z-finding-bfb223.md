## 14:43 · finding · — — Final review PASS; line 71 and the rule's advice fixed

The final qa-reviewer returned PASS for this plan's box and raised two findings, both fixed.

First, `rclone-cache-warm` line 71 (`findmnt ... 2>/dev/null || MOUNT_LINE=""`) was a Task 2.3 site left as it was, with no recorded owner decision: it reported a findmnt fault as "not under an rclone mount" and discarded the message. It now reads `MOUNT_LINE=$(findmnt ...) || [[ $? -eq 1 ]]`; findmnt exits 1 for "no match", run here against a real and an absent target. The bash-limits gate passes.

Second, the rule's own advice (three semgrep messages in `.semgrep/bash-conventions.yml` and the AgentNotes bullet) recommended `var=$(cmd) || var=""`, the very pattern Task 2.3 calls a defect when every failure is treated as "empty". The advice now names `|| [[ $? -eq 1 ]]` for a command whose exit 1 means "nothing found", and keeps `|| var=""` only where every failure truly means empty.

Still open: the `play-clean-paste.yml` and `play-rclone.yml` host runs (queued), and the `qa-all` box, which CI judges on the release flow.
