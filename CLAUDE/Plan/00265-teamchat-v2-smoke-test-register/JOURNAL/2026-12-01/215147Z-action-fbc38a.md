## 21:51 · action · R8 — R8 U6: a promotion's notice names the coordinator skill

R8's U6 fixed. A session promoted while running gets the MEMBERSHIP notice and no new
SessionStart frame, so its coordinator line now says to load the teamchat:coordinator skill.
The name is `proto.CoordinatorSkill`, read by the frame line too, and a `paths` test holds it
equal to the kit's `paths.CoordinatorSkillName` (proto cannot import paths). Red first:
`TestMembershipNotice` and `TestEnvelopeCorpus`, run in a detached worktree under
untracked/scratch, because this checkout's proto tests did not compile under another job's
unfinished limits_test.go. Found: A 13.3 describes a second sentence on the coordinator's line
that no code renders; left for Plan 00209. U5 still open. ccy 3.124.160, container 2.84.136.
