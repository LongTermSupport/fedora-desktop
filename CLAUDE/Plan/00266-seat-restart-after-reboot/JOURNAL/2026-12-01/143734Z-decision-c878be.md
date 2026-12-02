## 14:37 · decision · —

The owner's make-safe licence for the non-developer install (relayed and verified by the coordinator, 1 Dec 14:36:46Z, the owner's answer to Q35, verbatim): "ah ok the non devleoper stuff - I don't actively use this. You can make this stuff fail safe if needs be - the non developer fedora-desktop is embryonic WIP and not under active dev - for known security issues you can "make safe" for now".

Applied to review 3's B1 for ccc: rather than ship the full hotfix to F44, ccc refuses to start, naming issue #452, until the proper fix lands. Removing only the post-session auto-commit would not be safe: prepareFolder also runs host git on ~/CCC before each session, on a .git a previous session could have changed. The proper fix is deferred, not dropped: #452 lists it and points at the first-cut hotfix on ci/ccc-hotfix. The same licence covers other known security issues in non-developer capability: make safe now, fix properly later, each with its own issue.
