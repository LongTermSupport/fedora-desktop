## 19:30 · decision · —

Plan revised to cover all of issue #450 (items a-e), with the skill section and the room ids first.

- Skill: "Status digests to the human" added as a subsection of section 4 of the coordinator skill
  (`member/kit/coordinator.txt`), copied byte for byte to the plugin's `coordinator/SKILL.md`
  (held by `TestThePluginSkillCopiesAreTheKits`). A subsection, not a new numbered section, so
  the skill's cross-references (sections 7, 8, 14) keep their numbers. Section 3 now says a digest
  links to threads but asks nothing, since it said "never as a report".
- Room ids: chosen verb is `teamchat status`, whose `room` record gains `room_id` and `server`.
  The digest was rejected for this: it posts as a side effect and prints only a `sent` record.
- Container 2.84.122 / ccy 3.124.146 for the skill (baked into the image); play-claude-yolo and
  play-teamchat are already queued in meta-deploy.list.
