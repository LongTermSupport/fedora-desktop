package proto

import (
	"slices"
	"strings"
	"testing"
)

func TestDefaultLimitsAreA11(t *testing.T) {
	want := Limits{
		SendPerMinute: 20, SendBurst: 10, RecvPerSenderMinute: 60, AckTimeoutS: 900,
		HaltAckTimeoutS: 300, WindDownAckTimeoutS: 1800, HumanMaxAgeS: 86400, ReportPerHour: 6, DeliverPerSender: 10,
	}
	if DefaultLimits() != want {
		t.Fatalf("DefaultLimits = %+v", DefaultLimits())
	}
	if err := want.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestLimitBoundsAreInclusive(t *testing.T) {
	bounds := map[string][2]int64{
		"send_per_minute": {1, 60}, "send_burst": {1, 30}, "recv_per_sender_minute": {10, 600},
		"ack_timeout_s": {60, 86400}, "halt_ack_timeout_s": {30, 3600}, "wind_down_ack_timeout_s": {60, 7200}, "human_max_age_s": {3600, 604800},
		"report_per_hour": {1, 60}, "deliver_per_sender": {1, 60},
	}
	if len(bounds) != len(limitKeys) {
		t.Fatalf("limitKeys has %d keys", len(limitKeys))
	}
	for key, b := range bounds {
		for value, ok := range map[int64]bool{b[0]: true, b[1]: true, b[0] - 1: false, b[1] + 1: false} {
			_, err := DecodeLimits(Obj(M(key, Int(value))))
			if (err == nil) != ok {
				t.Errorf("%s = %d: err %v", key, value, err)
			}
		}
	}
	l := DefaultLimits()
	l.SendPerMinute = 3
	back, err := DecodeLimits(l.Encode())
	if err != nil || back != l {
		t.Fatalf("Encode round trip = %+v, %v", back, err)
	}
}

func TestBucketRefillsInIntegerCredit(t *testing.T) {
	l := DefaultLimits()
	b := FullBucket(l, 0)
	for i := range 10 {
		if !b.Take(l, 0) {
			t.Fatalf("burst refused at %d", i)
		}
	}
	if b.Take(l, 0) {
		t.Fatal("eleventh send at once admitted")
	}
	if b.Take(l, 2999) {
		t.Fatal("refilled before 3 s at 20 per minute")
	}
	if !b.Take(l, 3000) {
		t.Fatal("not refilled after 3 s")
	}
	b.Take(l, 1000)
	if b.AtMs != 3000 {
		t.Fatalf("a clock going back moved the bucket: %d", b.AtMs)
	}
	full := FullBucket(l, 0)
	full.Take(l, 10_000_000)
	if full.Credit != (10-1)*msPerMinute {
		t.Fatalf("credit over capacity: %d", full.Credit)
	}
}

// Held is the whole tokens the bucket holds at now, refilled and capped as Take does, and Until
// how long until it holds n, which Take would then admit n times at once; never for n past the
// burst. Neither changes the bucket.
func TestBucketHeldAndUntil(t *testing.T) {
	l := DefaultLimits()
	b := Bucket{Credit: msPerMinute, AtMs: 1000}
	if got := b.Held(l, 1000); got != 1 {
		t.Errorf("Held = %d, want 1", got)
	}
	if got := b.Held(l, 1_000_000); got != l.SendBurst {
		t.Errorf("Held long after = %d, want the burst %d", got, l.SendBurst)
	}
	if got := b.Held(l, 0); got != 1 {
		t.Errorf("Held with the clock gone back = %d, want 1", got)
	}
	for n, want := range map[int64]int64{0: 0, 1: 0, 2: 3000, 3: 6000} {
		got, ok := b.Until(l, n, 1000)
		if !ok || got != want {
			t.Errorf("Until(%d) = %d, %v; want %d", n, got, ok, want)
		}
		c := b
		for i := range n {
			if !c.Take(l, 1000+want) {
				t.Errorf("Until(%d) = %d, but take %d is refused then", n, want, i+1)
			}
		}
	}
	// 59 999 credit short at 20 a millisecond is 2999.95 ms: rounded up, never early.
	if got, ok := (Bucket{Credit: msPerMinute + 1, AtMs: 0}).Until(l, 2, 0); !ok || got != 3000 {
		t.Errorf("Until rounds up: %d, %v; want 3000", got, ok)
	}
	if _, ok := b.Until(l, l.SendBurst+1, 1000); ok {
		t.Error("Until past the burst is reachable")
	}
	if b.Credit != msPerMinute || b.AtMs != 1000 {
		t.Errorf("Held or Until changed the bucket: %+v", b)
	}
}

func TestDuplicateKey(t *testing.T) {
	a := DuplicateKey("review", "commit:o/r@x", "", []string{"@b:s", "@a:s"}, "")
	b := DuplicateKey("review", "commit:o/r@x", "", []string{"@a:s", "@b:s", "@a:s"}, "")
	if a != b || !strings.HasSuffix(a, `,""]`) {
		t.Fatalf("keys %s and %s", a, b)
	}
	t1 := DuplicateKey("text", "", "", []string{"@a:s"}, "hello")
	t2 := DuplicateKey("text", "", "", []string{"@a:s"}, "hello!")
	if t1 == t2 || !strings.Contains(t1, "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824") {
		t.Fatalf("text digest wrong: %s", t1)
	}
}

func TestSendGate(t *testing.T) {
	l := DefaultLimits()
	l.SendBurst = 2
	g := NewSendGate(l, 0)
	key := DuplicateKey("halt", "", "", []string{"@a:s"}, "")
	if r := g.Admit(l, key, true, 0); r != "" {
		t.Fatalf("first send refused %q", r)
	}
	if r := g.Admit(l, key, true, 1); r != ReasonDuplicate {
		t.Fatalf("repeat in window gave %q", r)
	}
	if !g.Recent.Seen(key, 59_999) {
		t.Fatal("the window forgot a key before 60 s")
	}
	if r := g.Admit(l, "other", true, 1); r != "" {
		t.Fatalf("second key refused %q", r)
	}
	if r := g.Admit(l, "third", true, 1); r != ReasonRate {
		t.Fatalf("over the bucket gave %q", r)
	}
	if g.Recent.Seen("third", 1) {
		t.Fatal("a refused send entered the window")
	}
	if r := g.Admit(l, key, false, 60_000); r != "" {
		t.Fatalf("a notice was refused %q", r)
	}
	if g.Recent.Seen(key, 60_000) {
		t.Fatal("the window keeps a key at 60 s, or a notice entered it")
	}
}

func TestSlidingWindows(t *testing.T) {
	var w Window
	for i := range 6 {
		if !w.Admit("me", 6, ReportWindowMs, int64(i)) {
			t.Fatalf("report %d refused", i)
		}
	}
	if w.Admit("me", 6, ReportWindowMs, 3_599_999) {
		t.Fatal("seventh report in the hour admitted")
	}
	if !w.Admit("me", 6, ReportWindowMs, 3_600_000) {
		t.Fatal("the oldest report did not leave the window")
	}
	if w.Count("me", ReportWindowMs, 3_600_000) != 6 || w.Count("other", ReportWindowMs, 0) != 0 {
		t.Fatal("Count wrong")
	}
	if !w.Admit("other", 1, ReportWindowMs, 0) {
		t.Fatal("keys share a window")
	}
	w.Prune(ReportWindowMs, 10*ReportWindowMs)
	if len(w.Times) != 0 {
		t.Fatalf("Prune kept %v", w.Times)
	}
	if DeliveryKey("t", "@a:s") == DeliveryKey("t@", "a:s") {
		t.Fatal("delivery keys collide")
	}
}

// n3f G6 (RP3, n3f-D6): the report window is seeded from the store's `outbox.reports` at each
// report, names its oldest time for the refusal's message, and gives back the times to store.
func TestTheReportWindowIsSeededFromTheStore(t *testing.T) {
	const me = "@repo.2+site.podman:alpha.teamchat.internal"
	w := SeedWindow(me, []int64{3000, 1000, 2000})
	if got := w.Count(me, ReportWindowMs, 4000); got != 3 {
		t.Fatalf("a seeded window counts %d, want 3", got)
	}
	if oldest, ok := w.Oldest(me, ReportWindowMs, 4000); !ok || oldest != 1000 {
		t.Fatalf("Oldest = %d %v, want 1000: the seed is sorted, oldest first", oldest, ok)
	}
	if w.Admit(me, 3, ReportWindowMs, 4000) {
		t.Fatal("a window seeded with 3 admitted a 4th at limit 3")
	}
	// The oldest leaves the span exactly ReportWindowMs after it was admitted.
	if _, ok := w.Oldest(me, ReportWindowMs, 1000+ReportWindowMs-1); !ok {
		t.Fatal("the oldest left the span a millisecond early")
	}
	if oldest, ok := w.Oldest(me, ReportWindowMs, 1000+ReportWindowMs); !ok || oldest != 2000 {
		t.Fatalf("after the oldest left, Oldest = %d %v, want 2000", oldest, ok)
	}
	if !w.Admit(me, 3, ReportWindowMs, 1000+ReportWindowMs) {
		t.Fatal("the slot the oldest left was not free")
	}
	if got := w.Within(me, ReportWindowMs, 1000+ReportWindowMs); !slices.Equal(got, []int64{2000, 3000, 1000 + ReportWindowMs}) {
		t.Fatalf("Within = %v: the times to store, oldest first, the expired one gone", got)
	}
	got := w.Within(me, ReportWindowMs, 1000+ReportWindowMs)
	got[0] = -1
	if again := w.Within(me, ReportWindowMs, 1000+ReportWindowMs); again[0] != 2000 {
		t.Fatal("Within gave the window's own slice, which a caller can change")
	}
	if _, ok := w.Oldest("someone else", ReportWindowMs, 0); ok {
		t.Fatal("an unknown key has an oldest time")
	}
	empty := SeedWindow(me, nil)
	if len(empty.Times[me]) != 0 || empty.Count(me, ReportWindowMs, 0) != 0 {
		t.Fatal("an empty seed is not an empty window")
	}
	seed := []int64{5, 4}
	SeedWindow(me, seed)
	if seed[0] != 5 {
		t.Fatal("SeedWindow sorted the caller's slice")
	}
}

func TestRetryWait(t *testing.T) {
	cases := []struct {
		name              string
		retryAfter, reset string
		bodyMs            int64
		wantMs            int64
		hasBody           bool
		wantReport        bool
	}{
		{name: "retry-after", retryAfter: " 7 ", reset: "999", wantMs: 7000},
		{name: "reset", retryAfter: "soon", reset: "1012", wantMs: 12000},
		{name: "reset past", reset: "990", wantMs: 0},
		{name: "body", bodyMs: 1500, hasBody: true, wantMs: 1500},
		{name: "default", wantMs: 5000},
		{name: "long", retryAfter: "61", wantMs: 61000, wantReport: true},
		{name: "sixty", retryAfter: "60", wantMs: 60000},
		{name: "negative body", bodyMs: -1, hasBody: true, wantMs: 5000},
	}
	for _, c := range cases {
		ms, report := RetryWait(c.retryAfter, c.reset, c.bodyMs, c.hasBody, 1000)
		if ms != c.wantMs || report != c.wantReport {
			t.Errorf("%s: RetryWait = %d, %v; want %d, %v", c.name, ms, report, c.wantMs, c.wantReport)
		}
	}
	if MaxSendTries != 3 {
		t.Fatal("tries")
	}
}

func TestTheFixedWindowsAreA11(t *testing.T) {
	windows := map[string][2]int64{
		"duplicate": {DuplicateWindowMs, 60_000}, "report_per_hour": {ReportWindowMs, 3_600_000},
		"recv_per_sender_minute": {ReceiveWindowMs, 60_000}, "deliver_per_sender": {DeliveryWindowMs, 600_000},
	}
	for name, w := range windows {
		if w[0] != w[1] {
			t.Errorf("%s window %d ms, want %d", name, w[0], w[1])
		}
	}
	budget := DefaultLimits().DeliverPerSender
	var w Window
	for i := range budget {
		if !w.Admit("sender", budget, DeliveryWindowMs, i) {
			t.Fatalf("delivery %d refused", i)
		}
	}
	if w.Admit("sender", budget, DeliveryWindowMs, DeliveryWindowMs-1) || !w.Admit("sender", budget, DeliveryWindowMs, DeliveryWindowMs) {
		t.Fatalf("the delivery budget is not %d per 600 s", budget)
	}
}

// n3d-D31's forge bounds: a sender's uncached receive checks per receive window sit far below
// the flood limit, and receive checks keep a fifth of the rate window for sends.
func TestTheForgeBoundsAreN3dD31s(t *testing.T) {
	if ForgeChecksPerSender != 6 || ForgeChecksPerSender >= DefaultLimits().RecvPerSenderMinute {
		t.Fatalf("ForgeChecksPerSender = %d", ForgeChecksPerSender)
	}
	if ForgeReceiveReserve(5000) != 1000 || ForgeReceiveReserve(0) != 1000 {
		t.Fatalf("reserve %d of 5000, %d with no limit; want 1000", ForgeReceiveReserve(5000), ForgeReceiveReserve(0))
	}
}

// A hold has a bound (Plan 00267 finding #1): a next free slot past latest is refused and
// records nothing, so a sustained flood cannot push later slots without limit; a slot free now
// is given whatever latest says, as it holds nothing.
func TestReserveByRefusesASlotPastItsBound(t *testing.T) {
	var w Window
	for range 3 {
		w.Reserve("a", 3, ReceiveWindowMs, 10)
	}
	if at, ok := w.ReserveBy("a", 3, ReceiveWindowMs, 10, ReceiveWindowMs+9); ok || at != 0 {
		t.Fatalf("a slot past its bound = %d, %v; want refused", at, ok)
	}
	if n := w.Count("a", ReceiveWindowMs, 10); n != 3 {
		t.Fatalf("a refused reservation was recorded: %d in the window", n)
	}
	if at, ok := w.ReserveBy("a", 3, ReceiveWindowMs, 10, ReceiveWindowMs+10); !ok || at != ReceiveWindowMs+10 {
		t.Fatalf("a slot at its bound = %d, %v", at, ok)
	}
	if at, ok := w.ReserveBy("b", 3, ReceiveWindowMs, 10, 5); !ok || at != 10 {
		t.Fatalf("a free slot with a bound already past = %d, %v; want now", at, ok)
	}
}

// HoldBy is MaxHoldMs from now, and for a ping awaiting an answer its deadline when that is
// sooner, which then names the drop `expired`.
func TestHoldBy(t *testing.T) {
	l := DefaultLimits()
	text := Content{Key: KeyText}
	if by, deadline := HoldBy(text, testNow, testNow, l); by != testNow+MaxHoldMs || deadline {
		t.Errorf("text = %d, %v", by, deadline)
	}
	halt := Content{Key: KeyPing, Ping: Ping{Verb: VerbHalt}}
	if by, deadline := HoldBy(halt, testNow, testNow, l); by != testNow+l.HaltAckTimeoutS*1000 || !deadline {
		t.Errorf("halt = %d, %v", by, deadline)
	}
	if by, deadline := HoldBy(halt, testNow-MaxHoldMs, testNow, DefaultLimits()); by != testNow-MaxHoldMs+l.HaltAckTimeoutS*1000 || !deadline {
		t.Errorf("an old halt = %d, %v", by, deadline)
	}
}

// Plan 00267 finding #3's partial write: a window lists each admission it recorded, in order,
// and a refusal lists none, so a judging's slots can be kept for the part of it written; a slot
// recorded on another window counts there as the judging's did. Only a window asked to keep the
// list does, so a window kept for a process's life (the forge-check limit) does not grow.
func TestAWindowListsTheSlotsItTook(t *testing.T) {
	var plain Window
	plain.Admit("a", 3, ReceiveWindowMs, 10)
	plain.Reserve("b", 1, ReceiveWindowMs, 10)
	if plain.Taken != nil {
		t.Fatalf("a window not asked to list its slots lists %v", plain.Taken)
	}
	w := Window{Journal: true}
	w.Admit("a", 3, ReceiveWindowMs, 10)
	w.Reserve("b", 1, ReceiveWindowMs, 10)
	w.Reserve("b", 1, ReceiveWindowMs, 10)
	if _, ok := w.ReserveBy("b", 1, ReceiveWindowMs, 10, 20); ok {
		t.Fatal("a slot past its bound was given")
	}
	want := []Slot{{"a", 10}, {"b", 10}, {"b", 10 + ReceiveWindowMs}}
	if !slices.Equal(w.Taken, want) {
		t.Fatalf("taken = %v, want %v", w.Taken, want)
	}
	var kept Window
	kept.Record(w.Taken[1])
	if at := kept.Reserve("b", 1, ReceiveWindowMs, 10); at != 10+ReceiveWindowMs {
		t.Fatalf("a slot recorded is not counted: the next is %d", at)
	}
}

// Plan 00267 C4: an admission over the limit is reserved the window's next free slot, never
// refused, and the slots reserved meanwhile count as admitted, so each later one is later still
// and the limit holds over every span.
func TestReserveGivesTheNextFreeSlot(t *testing.T) {
	var w Window
	for i := range 3 {
		if at := w.Reserve("a", 3, ReceiveWindowMs, int64(i)); at != int64(i) {
			t.Fatalf("admission %d within the limit = %d, want now", i, at)
		}
	}
	want := []int64{ReceiveWindowMs, ReceiveWindowMs + 1, ReceiveWindowMs + 2, 2 * ReceiveWindowMs}
	for i, at := range want {
		if got := w.Reserve("a", 3, ReceiveWindowMs, 10); got != at {
			t.Fatalf("reservation %d = %d, want %d", i, got, at)
		}
	}
	if w.Admit("a", 3, ReceiveWindowMs, ReceiveWindowMs+5) {
		t.Fatal("an admission took a reserved slot")
	}
	if at := w.Reserve("b", 3, ReceiveWindowMs, 10); at != 10 {
		t.Fatalf("another key = %d", at)
	}
}
