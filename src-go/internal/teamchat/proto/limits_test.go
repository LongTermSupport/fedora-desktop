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

// Plan 00267 C4: a slot is the window's next free time, never a refusal. Under the limit it is
// now; at the limit it is when the oldest admission that keeps the window full leaves it, and
// each slot taken is an admission, so a burst is spread one window's limit at a time.
func TestASlotIsTheWindowsNextFreeTime(t *testing.T) {
	var w Window
	const span = 1000
	slot := func(key string, now int64) int64 {
		t.Helper()
		at, ok := w.Slot(key, 3, span, now)
		if !ok {
			t.Fatalf("a slot within the horizon was refused, now %d", now)
		}
		return at
	}
	for i := range 3 {
		if at := slot("me", int64(10*i)); at != int64(10*i) {
			t.Fatalf("slot %d under the limit = %d, want now", i, at)
		}
	}
	want := []int64{1000, 1010, 1020, 2000, 2010}
	for i, at := range want {
		if got := slot("me", 30); got != at {
			t.Fatalf("slot %d past the limit = %d, want %d", i+4, got, at)
		}
	}
	if got := slot("me", 2500); got != 2500 {
		t.Fatalf("a slot once the burst has left the window = %d, want now", got)
	}
	if got := slot("other", 30); got != 30 {
		t.Fatalf("keys share slots: %d", got)
	}
	if w.Admit("me", 3, span, 2500) {
		t.Fatal("a window full of slots admitted one more")
	}
}

// Plan 00267 C4's ceiling: a slot later than HoldHorizonMs from now is refused and not
// recorded, so a sustained flood cannot push a sender's next real item out without bound; the
// slot at the horizon itself is taken.
func TestASlotPastTheHorizonIsRefused(t *testing.T) {
	var w Window
	const span = 1000
	for i := range int64(2) + HoldHorizonMs/span*2 {
		at, ok := w.Slot("me", 2, span, 0)
		if want := i / 2 * span; !ok || at != want {
			t.Fatalf("slot %d = %d, %v; want %d", i, at, ok, want)
		}
	}
	before := len(w.Times["me"])
	if at, ok := w.Slot("me", 2, span, 0); ok {
		t.Fatalf("a slot past the horizon was taken, at %d", at)
	}
	if len(w.Times["me"]) != before {
		t.Fatal("a refused slot was recorded")
	}
}

// Admit keeps a key's times in order when slots already sit in the future (a sender whose class
// changed between Slot and Admit), since the window's span check reads them oldest first.
func TestAdmitKeepsTheTimesInOrder(t *testing.T) {
	var w Window
	for range 3 {
		if _, ok := w.Slot("me", 1, 1000, 0); !ok {
			t.Fatal("slot refused")
		}
	}
	if !w.Admit("me", 4, 1000, 1500) {
		t.Fatal("admit refused under its limit")
	}
	if got := w.Times["me"]; !slices.IsSorted(got) {
		t.Fatalf("times %v, not in order", got)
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

// Plan 00267 Task 3.2: a transient forge answer holds the item and asks again after its age,
// within the retry bounds, until its deadline: the hold horizon from its send, or a ping's
// answer deadline when sooner; at the deadline it is no longer held.
func TestAForgeRetryWaitsItsAgeUntilItsDeadline(t *testing.T) {
	l := DefaultLimits()
	note := Verdict{Event: Event{OriginTs: 1_000}, Content: Content{Key: KeyPing, Ping: Ping{Verb: "done"}}}
	review := Verdict{Event: Event{OriginTs: 1_000}, Content: Content{Key: KeyPing, Ping: Ping{Verb: "review"}}}
	cases := []struct {
		name string
		v    Verdict
		now  int64
		at   int64
		ok   bool
	}{
		{"a young item waits the least", note, 2_000, 2_000 + ForgeRetryMinMs, true},
		{"an older item waits its age", note, 1_000 + 120_000, 1_000 + 240_000, true},
		{"the wait is capped", note, 1_000 + 2_000_000, 1_000 + 2_000_000 + ForgeRetryMaxMs, true},
		{"no later than the horizon", note, 1_000 + HoldHorizonMs - 10, 1_000 + HoldHorizonMs, true},
		{"at the horizon it drops", note, 1_000 + HoldHorizonMs, 0, false},
		{"a sender's clock ahead waits the least", note, 0, ForgeRetryMinMs, true},
		{"no later than a ping's answer deadline", review, 1_000 + 800_000, 1_000 + 900_000, true},
		{"at a ping's answer deadline it drops", review, 1_000 + 900_000, 0, false},
	}
	for _, c := range cases {
		at, ok := ForgeRetry(c.v, l, c.now)
		if at != c.at || ok != c.ok {
			t.Errorf("%s: ForgeRetry = %d, %v; want %d, %v", c.name, at, ok, c.at, c.ok)
		}
	}
	for reason, held := range map[string]bool{ReasonUnresolved: true, ReasonForgeRate: true, ReasonProvenance: false, ReasonRate: false, "": false} {
		if ForgeHeld(reason) != held {
			t.Errorf("ForgeHeld(%q) = %v", reason, !held)
		}
	}
}
