# R81 correctness review: `teamchat history --since/--until/--shape`

Diff reviewed: `git diff 8bdd4ac7f..173cd84c8 -- src-go` (worktree HEAD 173cd84c8).
Tests run: `go test -p 2 ./internal/teamchat/member/teamsync/ -run 'History|Shape'` passes.
No file other than this report was edited.

What was checked and is correct: since and until are both inclusive (`ev.TS < since` stops,
`ev.TS <= until` keeps), and the client floors an RFC 3339 time with a fraction to the
millisecond, which is right for inclusive ends. Items come out oldest first in both modes.
`given`/`NextSinceMS` index correctly, with no off-by-one. The client and the engine apply the
same limits (100 latest, 1000 window). The engine refuses `until` without `since`, `until < since`
and negative times. The `omitempty` fields round-trip through `decodeStrict`: absent stays absent,
and an explicit `since_ms:0` is refused, which is the strict behaviour. The role check compares
`Roster.Coordinator()` with `a.Self`, as `proto/filter.go` does. A shape record holds no content
field: it has only the type, the item kind, the relation, the target id and the byte length, so I
found no way for a body to leak. The page bound refuses rather than truncates when it runs out of
pages while `end` is still given.

## Findings

### 1. Paging cursor can stop advancing (medium)

`member/teamsync/history_window.go:61-63` (`next := items[len(given)].ts`) and
`member/records/records.go` `Window.NextSinceMS`.

**What is wrong:** `next_since_ms` is the timestamp of the first item that was not given. If the
page's first item and the first item not given share a millisecond, the next page starts at the
same `since`, returns the same items, and gets the same `next_since_ms` again. The cursor never
advances. The doc comment says duplicates at the boundary millisecond are expected. It does not
cover a whole page sitting in one millisecond, which turns duplicates into an endless loop.

**Failing scenario:** `history --since T --limit 1` with two events at origin_server_ts T. Every
page gives event 1, `more:true`, `next_since_ms:T`. A coordinator or script that follows the
cursor loops for ever and never sees event 2. The same happens at any `--limit N` when N+1
events share one millisecond. That is rare with a single server, but possible in bursts such as
a roster write followed by a notice, or several seats posting at once.

**Fix direction:** add a tie-breaker to the cursor, for example the event id or the number of
items already given at `next_since_ms`. Alternatively, refuse or flag a page whose
`next_since_ms == since_ms`.

**Test gap:** no test puts two events in the same millisecond. `spaced()` always steps the wall
clock by one minute.

### 2. An empty chunk with `end` present ends the read and the window is reported as whole (medium)

`member/teamsync/history_window.go:89` (`if page.End == "" || len(page.Chunk) == 0`).

**What is wrong:** the Matrix client-server spec for `/messages` says an empty `chunk` does not
mean there are no more events, and clients should keep paginating until `end` is absent. Synapse
does return empty chunks with an `end` token when filtering removes a whole batch. The filter
here is `types` in item mode, or history-visibility filtering in either mode. The read then
returns what it has, the `window` record says `more:false`, and the caller treats the window as
complete. This is the "silently truncated" case the plan's refusal-on-bound is meant to rule out.

**Failing scenario:** a window read in item mode (`Types:[m.room.message]`) reaches a stretch of
100 state or non-message events. Synapse answers `{"chunk":[],"end":"t123"}`. The loop returns,
and every in-window message older than that stretch is missing, with no error.

**Note:** the same `len(page.Chunk)==0` stop already exists in `session.go:414`, `heard.go:63`
and `builder.go:266`. This is a class issue under Defence Before Fix, not only an R81 one. The
fake homeserver never returns an empty chunk with `end`, so no test can catch it.

### 3. The window stops at the first event older than `since` in topological order (low)

`member/teamsync/history_window.go:81-83`.

**What is wrong:** `/messages dir=b` pages in topological (DAG) order, not by
`origin_server_ts`. The read stops at the first event with `ts < since`. Any in-window event that
is topologically older than an out-of-window event with a smaller timestamp is dropped silently.
Examples are a server clock stepped back by NTP, or an event with a skewed timestamp.

**Failing scenario:** the server clock steps back 2 s at time T. The event before the step has
ts=T and the one after has ts=T-1.5 s. A window with since=T-1 s ends at the second event and
never reaches any other event with ts >= since. On a single homeserver this is unlikely, but the
window gives no sign that it happened.

### 4. A missing or non-integer `origin_server_ts` ends the window silently (low)

`member/teamsync/history_window.go:118-141` (`eventOf`, which decodes TS with `encoding/json`).

**What is wrong:** an event with no `origin_server_ts` decodes to TS 0. Because 0 < since, the
read returns early and calls the window whole. A float value, which `encoding/json` refuses for
int64, fails the whole read instead. `readMessage`/`originTs` treats the same input as -1. The
two readers of the same field disagree, and the window's boundary decision is the one that
truncates silently. The fail-fast reading is to refuse an event whose timestamp is missing or
not an integer.

### 5. The bound refuses a complete window on the last allowed page (nit)

`member/teamsync/history_window.go:71-94`.

**What is wrong:** suppose the last allowed page ends exactly on the window's first event, so
every event on it is >= since, and `end` is still present. The read is refused with "more than
N events back" even though the window was complete. It cannot know without one more page. This
is conservative, never a wrong answer, but the message overstates the case. Reading one extra
page before refusing would settle it.

### 6. Test gaps that would let real bugs through

- No case of two events in the same millisecond at the page boundary (finding 1).
- No fake page with `chunk:[]` and an `end` (finding 2).
- No window test with `--shape` and a `--limit` below the window's event count, so the
  next_since_ms of shape items with non-message types is not exercised.
- No test that a parked coordinator, or a session with no coordinator, is refused by role. Only
  the worker case is covered.
- There is no engine-level test that `Shape` passes through unchanged and that a worker's shape
  read of the latest items is allowed. That behaviour is intended per the verb text but has no
  test.

## Not findings, noted for the owner

- `--since` taken as Unix milliseconds: a caller who passes Unix seconds (a 10-digit number) gets
  a 1970 start. The read then walks the whole room and is refused at the 20,000-event bound. That
  is loud, not silent, so it is acceptable.
- Shape mode is open to workers in latest mode (no role check). The verb text implies this is
  intended. Shape exposes sender, type, relation targets and byte sizes of every event, including
  state events, to any seat.
