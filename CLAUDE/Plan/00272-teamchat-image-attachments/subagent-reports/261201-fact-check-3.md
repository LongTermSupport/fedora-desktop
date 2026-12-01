# Fact check 3 of Plan 00272 (diff claims only, against HEAD of v2-smoke)

All paths below are under src-go/internal/teamchat/ unless stated.

## REFUTED

1. DESIGN D "Upload ... Only the tests upload (as the human), and fakehs models that path."
   States as current fact that fakehs models upload. `git grep -i upload HEAD -- matrix` returns
   nothing, so fakehs has no upload route. PLAN Task 1.2 says it will add one. Fix: "fakehs will
   model" (Task 1.2).

## Table

| #   | Claim                                                                            | Verdict           | Evidence                                                                                                                                                                                  |
| --- | -------------------------------------------------------------------------------- | ----------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | questions synced by the coordinator alone, `proto/filter.go:38-40`               | VERIFIED          | filter.go:38 `coordinator == a.Self && questionsReady`, :39 appends Questions                                                                                                             |
| 2   | `Judge.Fetched` at `proto/relay.go:57-82`                                        | VERIFIED          | relay.go:57 func, :82 closing brace; DecodeHuman reason becomes provenance at :73-76                                                                                                      |
| 3   | `Team.verify` room loop `verbs.go:185-229`: main, then questions with join       | VERIFIED          | verbs.go:185 func, :195-201 rooms, :210 questionsJoinError, :221 readRoomMessage                                                                                                          |
| 4   | `decodeEdit` reads body from `m.new_content` only, `content.go:642-653`          | VERIFIED          | content.go:644 `need(keyNewContent)`, :647 body from newContent, :648 msgtype(newContent)                                                                                                 |
| 5   | `MaxEntryBytes` at `proto/delivery.go:18`                                        | VERIFIED          | delivery.go:18                                                                                                                                                                            |
| 6   | Pinned Tuwunel is v1.9.4 at `tuwunel.pin:10`                                     | VERIFIED          | files/usr/local/share/teamchat/tuwunel.pin:10 `tuwunel_version: v1.9.4`                                                                                                                   |
| 7   | fakehs versions file records 1.9.3                                               | VERIFIED          | matrix/fakehs/static/client-versions.json `"version": "1.9.3"` (msc3916 key not read in full)                                                                                             |
| 8   | Transport bounds only dial and TLS handshake, `transport.go:157-164`             | VERIFIED          | DialContext with dialLimit :157,161; TLSHandshakeTimeout :164; no ResponseHeader or overall timeout; client.go has no http.Client Timeout                                                 |
| 9   | `Client.once` 32 MiB, JSON accept, `client.go:45,435`                            | VERIFIED          | client.go:45 `maxAnswerBytes = 32 << 20`; :435 `Accept` contentTypeJSON                                                                                                                   |
| 10  | 3xx is "redirect refused", `client.go:501-502`                                   | VERIFIED          | client.go:502                                                                                                                                                                             |
| 11  | upload limit 10,000,000 at `host/render.go:191`                                  | VERIFIED          | `max_request_size` "10000000" at :191                                                                                                                                                     |
| 12  | `admin_signal_execute` runs `server backup-database` at `render.go:188`          | VERIFIED          | render.go:188                                                                                                                                                                             |
| 13  | `error_on_unknown_config_opts` refuses unknown options                           | VERIFIED          | render.go:189 sets "true" (the semantics are Tuwunel's, not checkable here)                                                                                                               |
| 14  | the installer's tar adds secrets and state, not the media directory              | VERIFIED (partly) | agent-bus-backup@.service header comment says "a tar of the team's secrets and state"; the installer's tar list was not read                                                              |
| 15  | drop ledger prunes past `state.DroppedKeepMS` on next write, `storewrite.go:425` | VERIFIED          | storewrite.go:425 `s.PruneDropped(now - state.DroppedKeepMS)` in `bounce`                                                                                                                 |
| 16  | `maxCoordinatorSkill` at `member/kit/text_test.go:483`, 24 KiB                   | VERIFIED          | text_test.go:483 `= 24 << 10`                                                                                                                                                             |
| 17  | coordinator skill is 14,075 bytes today                                          | VERIFIED          | `git show HEAD:.../kit/coordinator.txt \| wc -c` is 14075; the plugin SKILL.md copy is also 14075                                                                                         |
| 18  | skill.txt is 8189 of 8192 bytes                                                  | VERIFIED (size)   | `wc -c` is 8189; the 8192 cap was not read                                                                                                                                                |
| 19  | the `homefs` write path replaces atomically                                      | VERIFIED          | homefs.go:10 "a replace writes ... " (temp file renamed over), :55 tempSuffix                                                                                                             |
| 20  | fakehs Upload route "models that path"                                           | REFUTED           | see above                                                                                                                                                                                 |
| 21  | Tuwunel's media retention setting is unknown                                     | UNVERIFIABLE-HERE | `host/testdata/tuwunel-1.9.4-keys.txt` lists media keys (`prune_missing_media`, `conduit_media_directory_*`) but no obvious retention key; Task 1.1 should settle it from the real binary |
| 22  | MSC3916 and Tuwunel's behaviour on download or upload                            | UNVERIFIABLE-HERE | External; Task 1.1 owns it                                                                                                                                                                |

Claims in the diff that only repeat unchanged cites (envelope, paths, deliver, session, lookup)
were not rechecked. Two ruling claims (D1, D2, Q3 and H's table of review findings) are
intentions and the review report was not re-read.
