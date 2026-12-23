Plan 00272 review: none of the findings block the plan, but nine should be fixed before Phase 2 starts. I checked the plan against the code at the current base and agree with its file and line citations. I did not build or run anything.

**Confirmed:**

- `homefs` refuses symlinks and replaces a file atomically (`member/homefs/homefs.go:1-14`).
- A redirect is refused (`matrix/client.go:501`).
- Event ids are `^\$[A-Za-z0-9_-]{43}$` (`proto/ids.go:45`).
- `max_request_size` is 10,000,000 (`host/render.go:191`).
- Go's content sniffer recognises webp.
- A worker can re-fetch a questions-room event by joining on its invite (`teamsync/verbs.go` `getEvent`), so a relayed picture works if Task 1.1 finds Tuwunel does not check room membership on download.
- Receipts are owed per content key (`proto/receipt.go:153`), so delivering a picture changes none of them. `m.video` and `m.audio` are still bounced as `type`, which stays consistent.

**Should-fix:**

1. **Edits (PLAN 2.1, DESIGN C "Which event").** The plan does not say where the URL of an edited picture comes from. For an edit, the `url` and `info` must be read from `m.new_content` only, never from the top-level content, because the two can differ and the sender controls both. Say whether an edit may turn text into a picture or swap the `mxc` URL. Add a test where the two URLs differ.
2. **`info` should be optional (Task 2.1).** Some clients leave out `info`, or `info.size`. As written, such a picture fails as `schema` and is bounced. Make `info` optional and print "size not stated". The type is decided by sniffing anyway.
3. **Pixel cap (Q1, DESIGN C).** 8000x8000 is the size the API rejects, not a safe limit. The agent's file reader decodes the whole image in memory: 64 Mpx is about 256 MB, on a host that has already run out of memory. Animated GIF, APNG and animated WebP multiply that by the frame count, and `image.DecodeConfig` reads only the canvas size. Lower the cap (for example 4096x4096) and either refuse animation or count frames against the cap. Add an animated-bomb refusal test to 3.3.
4. **Mismatch refusal (Goals, C "Type").** Refusing when the stated type disagrees with the sniffed one adds no safety, since the sniff already decides type and extension. It would refuse ordinary misnamed uploads. Show both types and use the sniff (YAGNI).
5. **Prompt injection in pixels (Task 4.1).** The skill sentence must say the picture's content, including any text in it, is the sender's words and untrusted, like a body. The plan says this about the event but never tells the agent.
6. **Download deadline (Task 1.3).** Add a deadline on the whole download, not only the byte cap; a server that trickles bytes ties up the verb. Error text must carry neither the token nor the response body.
7. **Upload route (Task 1.2).** Upload is `POST /_matrix/media/v3/upload`; there is no v1 upload. Name it so fakehs models the right path.
8. **Homeserver media is not backed up and never expires (missing task).** `admin_signal_execute` runs `server backup-database`, which saves RocksDB only, not Tuwunel's media directory. A restore therefore turns old `attachment:` lines into 404s, and the media store grows without limit. Record this in DESIGN G, or add Tuwunel media retention settings to `host/render.go`.
9. **Bound the media id (DESIGN C "Which server").** "Bounded" needs a number, for example 255. The server name must equal the team's anchor exactly; give it a test case.

**Nits:**

- A file name can start with `-` (the id after `$`). The path is printed absolute, so this is harmless; say so.
- WebP's header parser is fine on the standard library; it does not need `x/image`.
- PLAN Overview says "re-fetches and judges as verify does". Say that `Team.Media` calls `t.verify`'s room loop (main, then questions with the join), so the questions handling cannot drift from it.
- The coordinator skill may have its own size cap. Task 4.1 should check it the same way it checks the seat skill's 3 bytes of room.

**Owner questions:**

- **Q1** has an obvious default once the cap is lowered as in finding 3; no owner question is needed.
- **Q2** is already answered by the issue: refuse. Drop it.
- **Q3** is a real owner decision about how humans use the team. Keep it, and spell out that a drag-and-drop picture in main gets an `unheard` bounce under the default.
- **Q4** has an obvious default: age-sweep like `dropped`, since every other seat file is bounded. The current default lets disk use grow up to 5 MiB per fetch. In ccy the media directory sits on the host-mounted seat directory (`/run/teamchat/seats`), so the files persist on the host.

**Tests:** 5.1 over Tuwunel is the right proof. 3.3 needs the animated-bomb case (finding 3) and the edit-URL case (finding 1). The "agent's file reader opens it" risk is only covered by the owner's live check; say that in Success Criteria.
