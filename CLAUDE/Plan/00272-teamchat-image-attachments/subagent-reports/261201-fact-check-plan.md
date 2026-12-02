# Fact-check of Plan 00272 PLAN.md and DESIGN.md

Paths are under `src-go/internal/teamchat/` unless stated. Read-only; no builds or tests run.

## REFUTED

1. **DESIGN D: "Tuwunel 1.9.3, the pinned build the fake homeserver models"**. The pinned build is
   v1.9.4: `files/usr/local/share/teamchat/tuwunel.pin:10` has `tuwunel_version: v1.9.4`, and tests use
   1.9.4 (`admin/world_test.go:312`). Only `matrix/fakehs/static/client-versions.json` records `1.9.3`.
   Effect: the fake's static file is one release behind the pin. Task 1.1 should run against the pinned
   v1.9.4 and refresh the static files if they differ. The `v1.11` and `org.matrix.msc3916.stable`
   claim is true of that file.

## Minor line drift (claim true, cite off)

- `proto.Judge.Fetched` is `proto/relay.go:57-82` (the comment starts at 53), not 52-79.
- `MaxEntryBytes` is `proto/delivery.go:18`, not 17.
- The questions-room clause of the filter is `proto/filter.go:38-40`.
- "A request beyond the model stays a 500 (CheckModelled)" holds for a handler that records a gap
  (`fakehs.go:527-541`). A route the table lacks answers 404 `M_UNRECOGNIZED` and is not recorded
  (`fakehs.go:602`; test at `fakehs_test.go:309`). Task 1.2 must add the routes for this to hold.

## Verified (evidence)

| Claim                                                                                                                    | Verdict           | Evidence                                                                                         |
| ------------------------------------------------------------------------------------------------------------------------ | ----------------- | ------------------------------------------------------------------------------------------------ |
| Skill is 8189 of 8192 bytes                                                                                              | VERIFIED          | `wc -c member/kit/skill.txt` = 8189; `member/kit/text_test.go:27` `maxSkill = 8 << 10`           |
| Plugin copy identical; `TestThePluginSkillCopiesAreTheKits` exists                                                       | VERIFIED          | `cmp` says same; `text_test.go:632`                                                              |
| Sync filter keeps types, not msgtypes                                                                                    | VERIFIED          | `proto/filter.go:20`                                                                             |
| Questions synced by the coordinator alone                                                                                | VERIFIED          | `filter.go:38-40`                                                                                |
| `DecodeHuman` reads `m.text` only; Human struct/DecodeHuman at 583-629                                                   | VERIFIED          | `proto/content.go:583-629`, `:600-602`                                                           |
| Judge human path refuses; `refuse` at 205-211; `type` an ignore reason                                                   | VERIFIED          | `proto/verdict.go:384-387`, `:205-211`, `:27`, `:51`                                             |
| Bounce `type` to mentioned members                                                                                       | VERIFIED          | `proto/bounce.go:43-44`                                                                          |
| `unheard` counts `type`                                                                                                  | VERIFIED          | `teamsync/session.go:1062-1075`                                                                  |
| `Fetched` drops DecodeHuman refusals as `provenance`                                                                     | VERIFIED          | `proto/relay.go:73-76`                                                                           |
| `verify` uses the same decoder, called at :221                                                                           | VERIFIED          | `teamsync/verbs.go:221`; readers `:75-148`; `Verify` at `:180`                                   |
| Unheard-for-no-agent bounce is `unheard`, coordinator only                                                               | VERIFIED          | `bounce.go:45-46`                                                                                |
| Event id grammar `$` + 43 of `[A-Za-z0-9_-]`                                                                             | VERIFIED          | `proto/ids.go:45`                                                                                |
| Entry at 56-76; `closingLines` 353-389; no `attachment` yet                                                              | VERIFIED          | `proto/envelope.go`                                                                              |
| Corpus test 145-158 and templates at 162                                                                                 | VERIFIED          | `proto/corpus_test.go`                                                                           |
| deliver.go:325-339, records.go:82-94 and 388-402, verbs.go:283, request.go:197-199, serve.go:236-252                     | VERIFIED          | read at those lines                                                                              |
| Fake routes at 419-460; static versions file; `write` at 238-245                                                         | VERIFIED          | `fakehs.go`, `fakehs/http.go`; no media or upload route today                                    |
| `Fault.Redirect` exists                                                                                                  | VERIFIED          | `fakehs.go:148`, `http.go:224`                                                                   |
| `Client.once` reads at most 32 MiB, sends `Accept: application/json`                                                     | VERIFIED          | `matrix/client.go:45,435,447`                                                                    |
| Redirects never followed; 3xx is "redirect refused"                                                                      | VERIFIED          | `matrix/transport.go:48,172`; `matrix/client.go:502`; the 401, 403 and 404 classes at `:504-508` |
| Token only in Authorization header                                                                                       | VERIFIED          | `matrix/client.go:10-12,178`                                                                     |
| `paths.Seat` token beside the store (612-619); no `Media()` yet                                                          | VERIFIED          | `paths/paths.go:604-629`                                                                         |
| `homefs`: openat2 below a root fd, exclusive create, atomic replace, 0700 and 0600                                       | VERIFIED          | `member/homefs/homefs.go:1-14`, `Create` `:182`, `Replace` `:207`                                |
| Upload cap 10,000,000                                                                                                    | VERIFIED          | `host/render.go:191` `max_request_size`                                                          |
| `allow_federation` and `allow_encryption` off                                                                            | VERIFIED          | `host/render.go:176,180`; `matrix/tuwunelhs/tuwunelhs.go:302`                                    |
| Rooms created with no encryption; an encrypted room is drift                                                             | VERIFIED          | `proto/rooms.go:70`; `rooms/rooms.go:311-312`                                                    |
| Plan 00209 DESIGN A 7.5 `msgtype` row at line 1042; A 13.2 exists                                                        | VERIFIED          | `DESIGN-v2-A-protocol.md:1042`, `:1944`                                                          |
| `CCY_VERSION` and the `REQUIRED_CONTAINER_VERSION` / Dockerfile label pair; `CCY_SOURCE_COMMIT` and `image-source-paths` | VERIFIED          | `claude-yolo:17,108`; `Dockerfile:110,56`; `image-source-paths` lists `src-go/cmd/teamchat/*`    |
| `docs/ccy-changelog.md`; `meta-deploy.list`; `play-claude-yolo.yml` and `play-teamchat.yml` exist                        | VERIFIED          | file reads                                                                                       |
| `dropped` keeps a week                                                                                                   | VERIFIED          | `member/state/store.go:296`                                                                      |
| Plan 00267 Task 1.1 and Task 7.6                                                                                         | VERIFIED          | `00267-.../PLAN.md:62,228`                                                                       |
| Claude API 5 MiB and 8000x8000 limits; Element sends no mention on upload; Tuwunel's download and membership behaviour   | UNVERIFIABLE-HERE | external; Task 1.1 settles Tuwunel                                                               |
