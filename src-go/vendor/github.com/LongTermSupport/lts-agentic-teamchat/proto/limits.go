package proto

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
)

// Limits are the roster's team limits (A 11.1), the same for every member.
type Limits struct {
	SendPerMinute       int64
	SendBurst           int64
	RecvPerSenderMinute int64
	AckTimeoutS         int64
	HaltAckTimeoutS     int64
	WindDownAckTimeoutS int64
	HumanMaxAgeS        int64
	ReportPerHour       int64
	DeliverPerSender    int64
	ReceiptWarnS        int64
	// The coalesce windows of a delivery (Plan 00008): an agent burst settles CoalesceQuietS after
	// its last item, at most CoalesceCeilingS after its first; a human's posts settle HumanSettleS
	// after the last, at most HumanCeilingS after the first, and TypingCapS bounds how long a
	// human's typing holds them.
	HumanSettleS     int64
	HumanCeilingS    int64
	TypingCapS       int64
	CoalesceQuietS   int64
	CoalesceCeilingS int64
	// RestartReceiptS is how long a restart request waits for its host's receipt before the
	// coordinator is told none came (Plan 00013).
	RestartReceiptS int64
	// The liaison's timers (Plan 00004 D7): how long a liaison may be offline before it counts as
	// absent, how old a relayed human answer may be before it is flagged stale, and how long a
	// question handed to the liaison waits before the coordinator may ask the humans directly.
	LiaisonOfflineS int64
	LiaisonRelayS   int64
	LiaisonHandoffS int64
}

// limitKey is one row of A 11.1: its wire key, default, bounds and field.
type limitKey struct {
	key           string
	def, low, max int64
	field         func(*Limits) *int64
}

var limitKeys = []limitKey{
	{"send_per_minute", 20, 1, 60, func(l *Limits) *int64 { return &l.SendPerMinute }},
	{"send_burst", 10, 1, 30, func(l *Limits) *int64 { return &l.SendBurst }},
	{"recv_per_sender_minute", 60, 10, 600, func(l *Limits) *int64 { return &l.RecvPerSenderMinute }},
	{"ack_timeout_s", 900, 60, 86400, func(l *Limits) *int64 { return &l.AckTimeoutS }},
	{"halt_ack_timeout_s", 300, 30, 3600, func(l *Limits) *int64 { return &l.HaltAckTimeoutS }},
	{"wind_down_ack_timeout_s", 1800, 60, 7200, func(l *Limits) *int64 { return &l.WindDownAckTimeoutS }},
	{"human_max_age_s", 86400, 3600, 604800, func(l *Limits) *int64 { return &l.HumanMaxAgeS }},
	{"report_per_hour", 6, 1, 60, func(l *Limits) *int64 { return &l.ReportPerHour }},
	{"deliver_per_sender", 10, 1, 60, func(l *Limits) *int64 { return &l.DeliverPerSender }},
	{"receipt_warn_s", 600, 60, 86400, func(l *Limits) *int64 { return &l.ReceiptWarnS }},
	{"human_settle_s", 3, 1, 60, func(l *Limits) *int64 { return &l.HumanSettleS }},
	{"human_ceiling_s", 10, 3, 300, func(l *Limits) *int64 { return &l.HumanCeilingS }},
	{"typing_cap_s", 60, 10, 600, func(l *Limits) *int64 { return &l.TypingCapS }},
	{"coalesce_quiet_s", 2, 1, 60, func(l *Limits) *int64 { return &l.CoalesceQuietS }},
	{"coalesce_ceiling_s", 10, 2, 300, func(l *Limits) *int64 { return &l.CoalesceCeilingS }},
	{"restart_receipt_s", 300, 60, 3600, func(l *Limits) *int64 { return &l.RestartReceiptS }},
	{"liaison_offline_s", 600, 60, 3600, func(l *Limits) *int64 { return &l.LiaisonOfflineS }},
	{"liaison_relay_s", 900, 60, 3600, func(l *Limits) *int64 { return &l.LiaisonRelayS }},
	{"liaison_handoff_s", 1800, 60, 86400, func(l *Limits) *int64 { return &l.LiaisonHandoffS }},
}

// DefaultLimits are A 11.1's defaults.
func DefaultLimits() Limits {
	var l Limits
	for _, k := range limitKeys {
		*k.field(&l) = k.def
	}
	return l
}

// DecodeLimits reads a roster's `limits` object: an absent key takes its default, unknown keys
// are ignored, and a value outside its bounds is an error, never clamped (A 11.1).
func DecodeLimits(v Value) (Limits, error) {
	f := readFields(v, "limits")
	l := DefaultLimits()
	for _, k := range limitKeys {
		*k.field(&l) = f.integer(k.key, false, k.def, "limits")
	}
	if f.rule != "" {
		return Limits{}, &RosterError{Rule: f.rule}
	}
	return l, l.Validate()
}

// Validate holds every limit to its bounds.
func (l Limits) Validate() error {
	for _, k := range limitKeys {
		if n := *k.field(&l); n < k.low || n > k.max {
			return &RosterError{Rule: "limits"}
		}
	}
	return nil
}

// Encode is the `limits` object with every key.
func (l Limits) Encode() Value {
	members := make([]Member, 0, len(limitKeys))
	for _, k := range limitKeys {
		members = append(members, M(k.key, Int(*k.field(&l))))
	}
	return Obj(members...)
}

// DetailReportPerHour is the detail of a `rate` refusal that came from the report window
// (`report_per_hour`, A 11.1) and not from the send bucket, whose refusal has none: the caller
// answers the first as 14 `report-rate` and the second as 14 `rate`.
const DetailReportPerHour = "report_per_hour"

// The fixed windows of A 11.2 and 11.1, in milliseconds. DeliveryWindowMs is the window of B's
// delivery budget, deliver_per_sender items per sender per 600 s (A 11.1, 11.4).
const (
	msPerMinute       = 60_000
	DuplicateWindowMs = 60_000
	ReportWindowMs    = 3_600_000
	ReceiveWindowMs   = msPerMinute
	DeliveryWindowMs  = 600_000
)

// A ping whose forge check fails transiently (ForgeTransient) is checked again every
// ForgeRetryEveryMs, until ForgeRetryLimitMs after it was first judged, then dropped and
// bounced (Plan 00267 DESIGN A row 42).
const (
	ForgeRetryEveryMs = 30_000
	ForgeRetryLimitMs = 600_000
)

// ForgeTransient is whether a forge check's drop reason may pass if the check is made again:
// the forge did not answer in time, or a rate limit refused it. Provenance is final.
func ForgeTransient(reason string) bool {
	return reason == ReasonUnresolved || reason == ReasonForgeRate
}

// The causes of an `unresolved` forge check, a closed set: they ride beside the reason (a
// receipt's `cause`, a verdict's Cause), so the reason sets stay as they were.
const (
	// CauseNotFound is a 404 (or a 403): the thing is not there, or the member's forge account
	// cannot see it, which the forge answers alike for a private repository.
	CauseNotFound = "not-found"
	// CauseForgeDown is a forge that did not answer in time, or answered 5xx.
	CauseForgeDown = "forge-down"
	// CauseNoLogin is a member with no forge login, or one the forge refused.
	CauseNoLogin = "no-login"
)

// ForgeCauses is the closed set of unresolved causes. A rate limit is not among them: it is its
// own reason, forge-rate.
var ForgeCauses = []string{CauseNotFound, CauseForgeDown, CauseNoLogin}

// ForgeCauseText is a cause as a person reads it, "" for none or one outside the set.
func ForgeCauseText(cause string) string {
	switch cause {
	case CauseNotFound:
		return "not found or no access"
	case CauseForgeDown:
		return "forge unreachable"
	case CauseNoLogin:
		return "no forge login"
	}
	return ""
}

// CauseFits is whether cause may ride beside reason: one of ForgeCauses, and only beside
// unresolved.
func CauseFits(reason, cause string) bool {
	return reason == ReasonUnresolved && slices.Contains(ForgeCauses, cause)
}

// ForgeHeld is whether verdict v is a forge failure to hold and check again: transient, and not
// final. A final failure (a cause no retry changes: no forge login, a repository the forge
// answers 404 or 403) is a drop, bounced at once with its cause.
func ForgeHeld(v Verdict) bool {
	return v.Outcome == Drop && ForgeTransient(v.Reason) && !v.Final
}

// ForgeChecksPerSender is a sender's uncached receive checks per ReceiveWindowMs, past which its
// pings drop unresolved with no request: one of the member's own bounds on forge requests
// (n3d-D31), not a roster limit.
const ForgeChecksPerSender int64 = 6

// The share of the forge's rate window that receive checks leave for sends (n3d-D31).
const (
	forgeReserveShare     = 5
	forgeDefaultRateLimit = 5000
)

// ForgeReceiveReserve is the requests left in the forge's rate window below which receive checks
// stop asking: a fifth of limit (X-RateLimit-Limit), or of GitHub's 5000 when it is not given.
func ForgeReceiveReserve(limit int64) int64 {
	if limit <= 0 {
		limit = forgeDefaultRateLimit
	}
	return limit / forgeReserveShare
}

// Bucket is the sender's token bucket in integer credit (P61): a token is msPerMinute credit,
// and send_per_minute credit accrues per millisecond, so refill is exact.
type Bucket struct {
	Credit, AtMs int64
}

// FullBucket is a bucket holding its whole burst.
func FullBucket(l Limits, nowMs int64) Bucket {
	return Bucket{Credit: l.SendBurst * msPerMinute, AtMs: nowMs}
}

// Take spends one token if the bucket holds one. A clock that goes back refills nothing.
func (b *Bucket) Take(l Limits, nowMs int64) bool {
	if nowMs > b.AtMs {
		b.Credit += (nowMs - b.AtMs) * l.SendPerMinute
		b.AtMs = nowMs
	}
	b.Credit = min(b.Credit, l.SendBurst*msPerMinute)
	if b.Credit < msPerMinute {
		return false
	}
	b.Credit -= msPerMinute
	return true
}

// credit is the bucket's credit at now, refilled and capped as Take does, without changing it.
func (b Bucket) credit(l Limits, nowMs int64) int64 {
	c := b.Credit
	if nowMs > b.AtMs {
		c += (nowMs - b.AtMs) * l.SendPerMinute
	}
	return min(c, l.SendBurst*msPerMinute)
}

// Held is the whole tokens the bucket holds at now: the sends Take would admit at once.
func (b Bucket) Held(l Limits, nowMs int64) int64 {
	return b.credit(l, nowMs) / msPerMinute
}

// Until is how long from now until the bucket holds n tokens, so Take admits n sends at once
// then; false for n past the burst, which it never holds.
func (b Bucket) Until(l Limits, n, nowMs int64) (int64, bool) {
	if n > l.SendBurst {
		return 0, false
	}
	need := n*msPerMinute - b.credit(l, nowMs)
	if need <= 0 {
		return 0, true
	}
	return (need + l.SendPerMinute - 1) / l.SendPerMinute, true
}

// DuplicateKey is A 11.2's duplicate identity: the verb or kind, the reference, the `re`, the
// distinct addressees sorted, and the SHA-256 of the free text (empty for a ping, whose text
// is empty). Absent values are empty strings.
func DuplicateKey(verbOrKind, ref, re string, to []string, text string) string {
	sorted := slices.Clone(to)
	slices.Sort(sorted)
	sorted = slices.Compact(sorted)
	addressees := make([]Value, 0, len(sorted))
	for _, id := range sorted {
		addressees = append(addressees, Str(id))
	}
	digest := ""
	if text != "" {
		sum := sha256.Sum256([]byte(text))
		digest = hex.EncodeToString(sum[:])
	}
	return string(Arr(Str(verbOrKind), Str(ref), Str(re), Arr(addressees...), Str(digest)).Compact())
}

// DupWindow holds the duplicate keys sent in the last DuplicateWindowMs, with when.
type DupWindow struct {
	Sent map[string]int64
}

// Seen is whether key was sent within the window.
func (w *DupWindow) Seen(key string, nowMs int64) bool {
	at, ok := w.Sent[key]
	return ok && nowMs-at < DuplicateWindowMs
}

// Record enters key at now and forgets the keys that left the window.
func (w *DupWindow) Record(key string, nowMs int64) {
	if w.Sent == nil {
		w.Sent = map[string]int64{}
	}
	for k := range w.Sent {
		if !w.Seen(k, nowMs) {
			delete(w.Sent, k)
		}
	}
	w.Sent[key] = nowMs
}

// SendGate is the sender's flood control: the duplicate window, then the bucket (A 11.2).
type SendGate struct {
	Bucket Bucket
	Recent DupWindow
}

// NewSendGate is a gate with a full bucket and an empty window.
func NewSendGate(l Limits, nowMs int64) SendGate {
	return SendGate{Bucket: FullBucket(l, nowMs)}
}

// Admit records one send, or returns its refusal (duplicate, rate) having recorded nothing.
// A notice is exempt from the duplicate window (dedupe false) and does not enter it.
func (g *SendGate) Admit(l Limits, key string, dedupe bool, nowMs int64) string {
	if dedupe && g.Recent.Seen(key, nowMs) {
		return ReasonDuplicate
	}
	if !g.Bucket.Take(l, nowMs) {
		return ReasonRate
	}
	if dedupe {
		g.Recent.Record(key, nowMs)
	}
	return ""
}

// Window counts admissions per key over a sliding span: the report window (one key, the
// member), the receive flood (per sender; a refusal is never recorded, so a flood cannot
// extend its own window) and the delivery budget (per DeliveryKey).
type Window struct {
	Times map[string][]int64
	// Taken is each admission recorded while Journal is set, in order: what one judging took, so
	// its caller can keep the slots of only the part of it written (Plan 00267 finding #3). A
	// window kept for a process's life leaves Journal unset, so the list never grows there.
	Taken   []Slot
	Journal bool
}

// list adds key's admission at to Taken when the window keeps the list.
func (w *Window) list(key string, at int64) {
	if w.Journal {
		w.Taken = append(w.Taken, Slot{key, at})
	}
}

// Slot is one admission a window recorded: its key and time.
type Slot struct {
	Key string
	At  int64
}

// Record enters s, a slot another window took, as key's latest admission.
func (w *Window) Record(s Slot) {
	w.take(s.Key, w.Times[s.Key], s.At)
}

// Count is the admissions of key within the span.
func (w *Window) Count(key string, spanMs, nowMs int64) int {
	return len(w.recent(key, spanMs, nowMs))
}

// Admit records one admission of key unless limit are already within the span.
func (w *Window) Admit(key string, limit int64, spanMs, nowMs int64) bool {
	times := w.recent(key, spanMs, nowMs)
	if int64(len(times)) >= limit {
		return false
	}
	w.take(key, times, nowMs)
	w.list(key, nowMs)
	return true
}

// Reserve admits one event of key at the window's next free slot (Plan 00267 C4) and is that
// slot: now while fewer than limit are within the span, else the time the limit-th latest
// admission leaves it. A reserved slot counts as admitted, so each later admission or
// reservation is judged after it.
func (w *Window) Reserve(key string, limit int64, spanMs, nowMs int64) int64 {
	times, at := w.nextSlot(key, limit, spanMs, nowMs)
	w.take(key, times, at)
	w.list(key, at)
	return at
}

// ReserveBy is Reserve bounded: a next free slot later than latestMs is refused, false, and
// records nothing, so a refusal never pushes a later slot further off. A slot free now is
// given whatever latestMs says, as it holds nothing.
func (w *Window) ReserveBy(key string, limit, spanMs, nowMs, latestMs int64) (int64, bool) {
	times, at := w.nextSlot(key, limit, spanMs, nowMs)
	if at > nowMs && at > latestMs {
		return 0, false
	}
	w.take(key, times, at)
	w.list(key, at)
	return at, true
}

// nextSlot is key's admissions within the span and its next free slot: now while fewer than
// limit are within it, else the time the limit-th latest leaves it.
func (w *Window) nextSlot(key string, limit, spanMs, nowMs int64) ([]int64, int64) {
	times := w.recent(key, spanMs, nowMs)
	at := nowMs
	if n := int64(len(times)); limit > 0 && n >= limit {
		at = max(nowMs, times[n-limit]+spanMs)
	}
	return times, at
}

// take records at as key's latest admission after times.
func (w *Window) take(key string, times []int64, at int64) {
	if w.Times == nil {
		w.Times = map[string][]int64{}
	}
	w.Times[key] = append(slices.Clone(times), at)
}

// MaxHoldMs is the longest the receive window or the delivery budget holds an agent's event
// (Plan 00267 finding #1): a slot later is refused and the event dropped `rate`.
const MaxHoldMs = 3_600_000

// HoldBy is the latest slot an agent's event of content c, sent at originTs, may be held to at
// nowMs: MaxHoldMs on, and a ping awaiting an answer no later than its deadline, which its
// sender's TIMEOUT follows; true when the deadline is the bound, so a refusal is `expired`.
func HoldBy(c Content, originTs, nowMs int64, l Limits) (int64, bool) {
	by := nowMs + MaxHoldMs
	if c.Key != KeyPing {
		return by, false
	}
	if deadline, expects := PingDeadlineMs(originTs, c.Ping.Verb, l); expects && deadline < by {
		return deadline, true
	}
	return by, false
}

// HoldRefusal is the drop reason of an event refused a slot by HoldBy's bound.
func HoldRefusal(deadline bool) string {
	if deadline {
		return ReasonExpired
	}
	return ReasonRate
}

// SeedWindow is a window holding times, the admissions of key a store remembers, oldest first
// whatever order they are given (the caller's slice is not changed): the report window of a
// `report`, seeded from `outbox.reports` (n3f-D6).
func SeedWindow(key string, times []int64) Window {
	return Window{Times: map[string][]int64{key: slices.Sorted(slices.Values(times))}}
}

// Oldest is the oldest admission of key within the span. It leaves the span spanMs after it was
// admitted, which is when a refused report may be sent again.
func (w *Window) Oldest(key string, spanMs, nowMs int64) (int64, bool) {
	times := w.recent(key, spanMs, nowMs)
	if len(times) == 0 {
		return 0, false
	}
	return times[0], true
}

// Within is a copy of the admissions of key within the span, oldest first: the times to store.
func (w *Window) Within(key string, spanMs, nowMs int64) []int64 {
	return slices.Clone(w.recent(key, spanMs, nowMs))
}

// Prune forgets every key with nothing left in the span.
func (w *Window) Prune(spanMs, nowMs int64) {
	for key := range w.Times {
		if times := w.recent(key, spanMs, nowMs); len(times) == 0 {
			delete(w.Times, key)
		} else {
			w.Times[key] = times
		}
	}
}

func (w *Window) recent(key string, spanMs, nowMs int64) []int64 {
	times := w.Times[key]
	i := 0
	for i < len(times) && nowMs-times[i] >= spanMs {
		i++
	}
	return times[i:]
}

// DeliveryKey is the delivery budget's key, one per (team, sender) (A 11.1). A team id holds
// no space, so the pair cannot collide.
func DeliveryKey(team, sender string) string { return team + " " + sender }

// The server-wait rules of A 11.3.
const (
	MaxSendTries       = 3
	defaultRetryWaitMs = 5000
	maxSleptWaitMs     = 60_000
)

// RetryWait is how long to wait before retrying a 429 (A 11.3): `Retry-After` in seconds, else
// the reset header (Unix seconds) against now, else the body's `retry_after_ms`, else 5 s. A
// wait over 60 s is reported, not slept (report true).
func RetryWait(retryAfter, reset string, bodyMs int64, hasBody bool, nowS int64) (int64, bool) {
	var waitMs int64
	switch {
	case digits(retryAfter):
		waitMs = mustDigits(retryAfter) * 1000
	case digits(reset):
		waitMs = max(0, mustDigits(reset)-nowS) * 1000
	case hasBody && bodyMs >= 0:
		waitMs = bodyMs
	default:
		waitMs = defaultRetryWaitMs
	}
	return waitMs, waitMs > maxSleptWaitMs
}

// digits is a header of at most nine decimal digits, surrounding spaces allowed.
func digits(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 9 {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func mustDigits(s string) int64 {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return 0
	}
	return n
}
