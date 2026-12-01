# Plan 00272 design: a seat views a picture a human sends

Issue #455. Every path below is under `src-go/internal/teamchat/` unless it says otherwise; line
numbers are as read on 1 Dec 2026 at the plan's base commit.

## A. What happens to a picture today

1. **It reaches the member.** The sync filter keeps event types, not msgtypes:
   `proto/filter.go:20` (`TimelineTypes` holds `m.room.message`), so an `m.image` event is in
   the timeline. Main is synced by every member; questions by the coordinator alone
   (`proto/filter.go:38-40`).
2. **It is refused as `type`.** `proto.DecodeHuman` reads `m.text` only
   (`proto/content.go:595-602`); the judge's human path refuses with that reason
   (`proto/verdict.go:384-387`, `refuse` at `proto/verdict.go:205-211`), and `type` is an
   ignore reason. The design says so in A 7.5's `msgtype` row
   (`CLAUDE/Plan/00209-agent-bus-v2-in-go/DESIGN-v2-A-protocol.md:1042`: "files, images: ignored
   `type` and counted as unheard").
3. **It is counted unheard and bounced.** `teamsync/session.go:1062-1075` counts a `type` ignore
   as unheard (UH1); `proto/bounce.go:41-44` owes the human a bounce with reason `type` from
   each member the post mentions (Plan 00267).
4. **A relayed or re-fetched picture is dropped.** `proto.Judge.Fetched`
   (`proto/relay.go:57-82`) drops anything `DecodeHuman` refuses as `provenance`; `verify` reads
   through the same decoder (`member/teamsync/verbs.go:86-109`, called at :221) and calls the
   event not authentic.

So the human is told their picture bounced, and the seat never knows it existed.

## B. The pieces the change touches

| Piece                     | Where                                                                                                                  | What changes                                                         |
| ------------------------- | ---------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------- |
| Human decoder             | `proto/content.go:583-629` (`Human`, `DecodeHuman`)                                                                    | an attachment read from `m.image` / `m.file` content                 |
| Judge, bounce, unheard    | `proto/verdict.go:380-405`, `proto/bounce.go:41-44`, `teamsync/session.go:1062-1075`                                   | a well-formed picture is delivered, not `type`                       |
| Relay / re-fetch / verify | `proto/relay.go:57-82`, `teamsync/verbs.go:86-148`, `teamsync/lookup.go:260`                                           | the same decoder, so these agree                                     |
| Entry and envelope        | `proto/envelope.go:56-76` (`Entry`), `:353-389` (`closingLines`)                                                       | an `attachment:` line                                                |
| Goldens                   | `proto/testdata/envelope/*.txt`, pinned by `proto/corpus_test.go:145-158`                                              | new `human-attachment*.txt` cases; templates at `corpus_test.go:162` |
| Item to entry             | `member/deliver/deliver.go:325-339`                                                                                    | carries the attachment                                               |
| Records                   | `member/records/records.go:82-94` (`Human`), `:388-402` (`Verified`)                                                   | an `attachment` object; a new `media` record                         |
| Verb table                | `member/cli/verbs.go:283` (`verify`, the model)                                                                        | a `media` verb                                                       |
| Wire and engine           | `member/wire/request.go:197-199` (`VerifyArgs`), `member/client/client.go:125`, `member/engine/serve.go:52,236-252`    | `MediaArgs` and `Engine.media`                                       |
| Team half                 | `member/teamsync/verbs.go:180-230` (`Verify`)                                                                          | `Team.Media`: re-fetch, judge, download, write                       |
| Matrix client             | `matrix/client.go:327-338` (`call`), `:411-458` (`once`), `:484-513` (`judge`)                                         | `Client.Download` with its own cap                                   |
| Seat paths                | `paths/paths.go:603-629` (`Seat`)                                                                                      | `Seat.Media()`                                                       |
| Safe writes               | `member/homefs/homefs.go:1-14`                                                                                         | the file is placed through it                                        |
| Fake homeserver           | `matrix/fakehs/fakehs.go:419-460` (routes), `matrix/fakehs/http.go:238-245` (`write`)                                  | upload and authenticated download                                    |
| Skill                     | `member/kit/skill.txt` and its copy `files/opt/claude-yolo/optional/teamchat/plugin/teamchat/skills/teamchat/SKILL.md` | a sentence on the line                                               |
| Spec                      | `DESIGN-v2-A-protocol.md` 7.5 and 13.2 (Plan 00209)                                                                    | the new rows                                                         |

## C. Security of the content

The picture and everything in its event are the sender's words, the same as a message body.

- **Name.** The file is `<seat dir>/media/<event id less its `$`>.<ext>`, the extension from the
  sniffed type. Never the sender's `body` or `filename`. The event id grammar is already
  `proto.ValidEventID`, `[A-Za-z0-9_-]{43}` after `$` (`corpus_test.go` template `id`), so it is a
  safe file name.
- **Where.** `paths.Seat` holds the seat's token beside its store (`paths/paths.go:612-619`); the
  media directory is a subdirectory of its own, mode 0700, so a listing of it shows pictures only.
- **Symlinks and races.** Every write goes through `homefs`, which opens below a root fd with
  `openat2` `RESOLVE_BENEATH|RESOLVE_NO_SYMLINKS` and places a file by exclusive create
  (`member/homefs/homefs.go:1-14`). A second fetch of the same id replaces atomically; a reader
  sees old or new, never part.
- **Size.** The sender's `info.size` is shown as a claim only. The fetch reads at most cap+1
  bytes and refuses over the cap. The homeserver accepts no upload over 10,000,000 bytes
  (`host/render.go:191`), so that is the ceiling of any cap.
- **Type.** Judged by sniffing the bytes (`net/http.DetectContentType`, stdlib, which names
  `image/png`, `image/jpeg`, `image/gif` and `image/webp`), never by `info.mimetype` or the
  answer's `Content-Type`. A claim that disagrees with the sniff is refused and says both.
- **Pixel bomb.** A small file can declare huge dimensions. `image.DecodeConfig` (stdlib) reads
  PNG, JPEG and GIF headers; WebP's header (VP8, VP8L, VP8X) is read by a small parser. Over the
  pixel cap is refused.
- **Redirects.** The transport follows none (`matrix/transport.go:48,172`), and a 3xx answer is
  an error, "redirect refused" (`matrix/client.go:501-502`). The download keeps both, so it never
  leaves the team's homeserver. The token goes only in the Authorization header
  (`matrix/client.go:10-12`).
- **Which server.** Federation is off (`host/render.go` `allow_federation = false`), so an
  `mxc://` URI whose server name is not the team's is refused without a request. Its media id
  must match `[A-Za-z0-9_-]+`, bounded, before it becomes a path segment.
- **Which event.** `teamchat media '<id>'` re-fetches the event from the homeserver and judges it
  as `verify` does: a team human's message in main or questions. A forged envelope cannot point
  the verb at an agent's upload or an outsider's.

## D. The endpoint

- **Authenticated media** (Matrix 1.11, MSC3916): `GET /_matrix/client/v1/media/download/{serverName}/{mediaId}`,
  with the access token. The pinned Tuwunel is v1.9.4
  (`files/usr/local/share/teamchat/tuwunel.pin:10`). The fake homeserver's recorded versions
  answer, from 1.9.3, advertises `v1.11` and `org.matrix.msc3916.stable`
  (`matrix/fakehs/static/client-versions.json`); Task 1.1 runs against the pinned v1.9.4 and
  refreshes the static files if its answers differ.
- **Legacy** `GET /_matrix/media/v3/download/...` takes no token and is deprecated. The verb never
  calls it, and a 404 from v1 is an error, never a fallback.
- The answer is raw bytes, not JSON. `Client.once` reads at most 32 MiB into memory and sends
  `Accept: application/json` (`matrix/client.go:45,435`); `Download` is a call of its own with
  the cap given by the caller and no JSON accept, and goes through the same status judgement.
- **To check against the real server (Task 1.1):** that a member's token downloads media uploaded
  by a human in a room it shares; whether Tuwunel checks room membership on download at all (a
  worker fetching a relayed questions-room picture depends on it); the error a missing id gives.

## E. Encrypted rooms

The questions room, and every team room, is unencrypted, by construction:

- the homeserver's config renders `allow_encryption = false` (`host/render.go:180`; the test
  homeserver the same, `matrix/tuwunelhs/tuwunelhs.go:302`);
- rooms are created with no encryption (`proto/rooms.go:70`);
- a room found encrypted is drift (`rooms/rooms.go:311-312`).

So a picture is a plain `url: mxc://...`. An encrypted attachment would carry `file` (an
EncryptedFile with keys) instead of `url`; content with `file` and no `url` is refused as
`schema`, since teamchat holds no room keys and must not pretend to.

## F. The delivery line

A HUMAN entry for a picture keeps `kind`, `from`, `id` and `body` (the caption, or the file name
Element puts in `body`, JSON-quoted as every body is). After `body:` it gains one line:

```
attachment: image/png, 48213 bytes as the sender states; view it: teamchat media '<id>'
attachment: application/pdf, 48213 bytes as the sender states; not fetched: teamchat fetches png, jpeg, webp and gif only
```

The type and size slots are checked against grammars before rendering (a type token, a decimal
in range), so a sender's `info` cannot inject a line. The entry stays within `MaxEntryBytes`
(`proto/delivery.go:18`), which a test renders.

## G. Release

- The member binary ships in the ccy image (built from `CCY_SOURCE_COMMIT` by the image's builder
  stage) and in the host kit `play-teamchat.yml` builds for LXC seats. So: `CCY_VERSION` in
  `files/var/local/claude-yolo/claude-yolo` and the container version (`REQUIRED_CONTAINER_VERSION`
  there and the Dockerfile's `claude-yolo-version` label) both bump, with a `docs/ccy-changelog.md`
  entry; `image-source-paths` is regenerated only if a new repo package is imported.
- `CLAUDE/Plan/meta-deploy.list` gains this plan's folder, whose `deploy.bash` runs
  `play-claude-yolo.yml` and `play-teamchat.yml`, and whose `acceptance.bash` checks the deployed
  binaries answer `teamchat help media`. A human sending a picture is NOT ESTABLISHABLE by a
  script; it is listed for the owner.
