package proto

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The token board's wire (Plan 00017). A coordinator sends the `tokens` ping; a seat answers it
// with a `teamchat.tokens` event whose object is closed: the usage windows, the instant the seat
// read them, and a reason when it has no windows to give. The wire carries no token name, no value
// and no path: nothing in the object can hold one but a field the decoder refuses by name.
const (
	// KeyTokens is the answer's typed key.
	KeyTokens = "teamchat.tokens"
	// VerbTokens is the coordinator's request.
	VerbTokens = "tokens"

	// MaxTokensObject is the byte cap of the typed object, well under MaxContent.
	MaxTokensObject = 1024
	// MaxTokensWindows is the most windows an answer carries: one each of TokensWindowNames.
	MaxTokensWindows = 2
)

// The usage windows an answer may name.
const (
	WindowFiveHour = "5h"
	WindowWeekly   = "weekly"
)

// The reasons an answer carries no windows. The set is closed.
const (
	TokensNoSource   = "no-source"
	TokensUnreadable = "unreadable"
	TokensInvalid    = "invalid"
	TokensStale      = "stale"
)

var (
	// TokensKeys are the typed keys the answer is decoded under.
	TokensKeys = []string{KeyTokens}
	// TokensWindowNames are the window names, closed.
	TokensWindowNames = []string{WindowFiveHour, WindowWeekly}
	// TokensReasons are the reasons, closed: no source for the figures (the file is not placed),
	// a source that cannot be read, a source that does not hold the allow-listed shape, and a
	// source older than the staleness threshold.
	TokensReasons = []string{TokensNoSource, TokensUnreadable, TokensInvalid, TokensStale}

	tokensFields = []string{"v", "kit", "windows", "read_ms", "reason"}
	windowFields = []string{"window", "percent_hundredths", "resets_at"}
	echoable     = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,24}$`)
)

// TokensWindow is one usage window: percent used in hundredths of a percent (0 to 10000, so 25.5
// percent is 2550) and the UTC instant it resets. The bus carries integers only (A 2.1), so the
// two-decimal figure of the seat's snapshot travels as the integer count of hundredths.
type TokensWindow struct {
	Window     string
	Hundredths int64
	ResetsAt   time.Time
}

// MaxHundredths is 100 percent in hundredths.
const MaxHundredths = 10000

// FormatHundredths is a figure in hundredths as a percent number with at most two decimals and no
// trailing zero: 2550 is "25.5", 10000 is "100", 5 is "0.05", -1 is "-0.01".
func FormatHundredths(h int64) string {
	sign := ""
	if h < 0 {
		sign, h = "-", -h
	}
	whole, frac := h/100, h%100
	switch {
	case frac == 0:
		return sign + strconv.FormatInt(whole, 10)
	case frac%10 == 0:
		return sign + strconv.FormatInt(whole, 10) + "." + strconv.FormatInt(frac/10, 10)
	}
	return sign + strconv.FormatInt(whole, 10) + "." + string(rune('0'+frac/10)) + string(rune('0'+frac%10))
}

var percentText = regexp.MustCompile(`^(-?)(0|[1-9][0-9]{0,8})(?:\.([0-9]{1,2}))?$`)

// ParsePercent reads a JSON number's text as a percent with at most two decimals into hundredths:
// no exponent, no leading zero, no more than two decimals, and 0 to 100 inclusive. ok is false for
// any other text, so a figure is carried as received or refused, never rounded.
func ParsePercent(text string) (int64, bool) {
	m := percentText.FindStringSubmatch(text)
	if m == nil {
		return 0, false
	}
	whole, err := strconv.ParseInt(m[2], 10, 64)
	if err != nil {
		return 0, false
	}
	frac := int64(0)
	if m[3] != "" {
		f, err := strconv.ParseInt(m[3], 10, 64)
		if err != nil {
			return 0, false
		}
		frac = f
		if len(m[3]) == 1 {
			frac *= 10
		}
	}
	h := whole*100 + frac
	return h, m[1] == "" && h <= MaxHundredths
}

// TokensAnswer is the `teamchat.tokens` object: Windows, or a Reason when there are none, and
// ReadMs, the instant (Unix ms) the seat read its figures.
type TokensAnswer struct {
	Windows []TokensWindow
	ReadMs  int64
	Reason  string
}

// Encode is the typed object of the answer, kit last.
func (a TokensAnswer) Encode() Value {
	windows := make([]Value, 0, len(a.Windows))
	for _, w := range a.Windows {
		windows = append(windows, Obj(M("window", Str(w.Window)), M("percent_hundredths", Int(w.Hundredths)),
			M("resets_at", Str(w.ResetsAt.UTC().Format(time.RFC3339)))))
	}
	members := []Member{M("v", Int(WireMajor)), M("windows", Arr(windows...)), M("read_ms", Int(a.ReadMs))}
	if a.Reason != "" {
		members = append(members, M("reason", Str(a.Reason)))
	}
	return kitted(members)
}

// TokensObjectProblem is "" when obj is a well-formed answer object, else the one refusal, named.
func TokensObjectProblem(obj Value) string {
	_, problem := ParseTokensObject(obj)
	return problem
}

// ParseTokensObject decodes the typed object strictly: an unknown field, a window not in
// TokensWindowNames, a repeated window, a third window, a percent outside 0..100 (carried as integer hundredths, so 25.5 is 2550), a reset that is
// not a UTC instant, a reason outside TokensReasons, a reason with windows, neither, and an object
// over MaxTokensObject bytes are each refused, the refusal naming what is wrong. A name the sender
// chose is quoted only when it is short and plain, so a credential in a field name is never echoed.
func ParseTokensObject(obj Value) (TokensAnswer, string) {
	if obj.Kind() != KindObject {
		return TokensAnswer{}, "teamchat.tokens is not an object"
	}
	if size := obj.Size(); size > MaxTokensObject {
		return TokensAnswer{}, "teamchat.tokens is " + strconv.Itoa(size) + " bytes; at most " + strconv.Itoa(MaxTokensObject) + " bytes"
	}
	if problem := unknownField(obj, tokensFields); problem != "" {
		return TokensAnswer{}, problem
	}
	windows, problem := parseWindows(obj)
	if problem != "" {
		return TokensAnswer{}, problem
	}
	f := readFields(obj, ReasonSchema)
	a := TokensAnswer{Windows: windows, ReadMs: f.integer("read_ms", true, -1, ReasonSchema), Reason: f.str("reason", false, ReasonSchema)}
	switch {
	case !f.has("read_ms") || a.ReadMs < 0:
		return TokensAnswer{}, "read_ms is missing or not a non-negative integer"
	case f.has("reason") && f.rule != "":
		return TokensAnswer{}, "reason is not a string"
	case f.has("reason") && !slices.Contains(TokensReasons, a.Reason):
		return TokensAnswer{}, "reason " + named(a.Reason) + " is not one of " + strings.Join(TokensReasons, ", ")
	case a.Reason != "" && len(windows) > 0:
		return TokensAnswer{}, "reason and windows together: an answer with a reason carries no windows"
	case a.Reason == "" && len(windows) == 0:
		return TokensAnswer{}, "no windows and no reason: an answer carries one or the other"
	}
	return a, ""
}

func parseWindows(obj Value) ([]TokensWindow, string) {
	raw, ok := obj.Get("windows")
	switch {
	case !ok:
		return nil, "windows is missing"
	case raw.Kind() != KindArray:
		return nil, "windows is not an array"
	case len(raw.Items()) > MaxTokensWindows:
		return nil, "windows holds " + strconv.Itoa(len(raw.Items())) + " windows; at most " + strconv.Itoa(MaxTokensWindows) + " windows"
	}
	var out []TokensWindow
	for _, item := range raw.Items() {
		w, problem := parseWindow(item)
		if problem != "" {
			return nil, problem
		}
		if slices.ContainsFunc(out, func(o TokensWindow) bool { return o.Window == w.Window }) {
			return nil, "window " + named(w.Window) + " is repeated"
		}
		out = append(out, w)
	}
	return out, ""
}

func parseWindow(item Value) (TokensWindow, string) {
	if item.Kind() != KindObject {
		return TokensWindow{}, "a window is not an object"
	}
	if problem := unknownField(item, windowFields); problem != "" {
		return TokensWindow{}, problem
	}
	f := readFields(item, ReasonSchema)
	name := f.str("window", true, ReasonSchema)
	hundredths := f.integer("percent_hundredths", true, 0, ReasonSchema)
	resets := f.str("resets_at", true, ReasonSchema)
	switch {
	case f.has("window") && !slices.Contains(TokensWindowNames, name):
		return TokensWindow{}, "window " + named(name) + " is not one of " + strings.Join(TokensWindowNames, ", ")
	case f.rule != "":
		return TokensWindow{}, "a window needs window, percent_hundredths (an integer) and resets_at (a string)"
	case hundredths < 0 || hundredths > MaxHundredths:
		return TokensWindow{}, "percent " + FormatHundredths(hundredths) + " is outside 0..100"
	}
	at, err := time.Parse(time.RFC3339, resets)
	if err != nil || !strings.HasSuffix(resets, "Z") {
		return TokensWindow{}, "resets_at is not a UTC instant (RFC 3339 ending in Z)"
	}
	return TokensWindow{Window: name, Hundredths: hundredths, ResetsAt: at.UTC()}, ""
}

// unknownField is the refusal naming the first member of obj that is not in allowed.
func unknownField(obj Value, allowed []string) string {
	for _, m := range obj.Members() {
		if !slices.Contains(allowed, m.Key) {
			return "unknown field " + named(m.Key)
		}
	}
	return ""
}

// named is s quoted when it is short and plain, and "(withheld)" otherwise or when it has the
// shape of a credential: a refusal never repeats what a sender could have made a secret.
func named(s string) string {
	if !echoable.MatchString(s) {
		return "(withheld)"
	}
	if _, secret := SecretShape(s, ""); secret {
		return "(withheld)"
	}
	return strconv.Quote(s)
}

func decodeTokensObject(c *Content, obj Value) string {
	a, problem := ParseTokensObject(obj)
	if problem != "" {
		return ReasonSchema
	}
	c.Tokens = a
	return ""
}

// JudgeTokensAnswer accepts a `teamchat.tokens` from a coordinator or worker of the roster by the
// event's sender, and refuses any other by name: a stranger, a parked seat, a human, the probe, the
// liaison. The answer is a seat's own report, so the verb table's senders (which cover the
// request) do not decide it.
func JudgeTokensAnswer(r Roster, sender string) error {
	if r.AddressableAgent(sender) {
		return nil
	}
	m, member := r.Members[sender]
	switch {
	case member && m.Parked:
		return refused(ReasonSender, sender+" is a parked member and sends no tokens answer")
	case member && m.Role == RoleProbe:
		return refused(ReasonSender, sender+" is the probe and sends no tokens answer")
	case member:
		return refused(ReasonSender, sender+" is a "+m.Role+", not a coordinator or worker, and sends no tokens answer")
	case r.IsHuman(sender):
		return refused(ReasonSender, sender+" is a human, not a seat, and sends no tokens answer")
	}
	return refused(ReasonSender, sender+" is not a member of the roster and sends no tokens answer")
}

// TokensAnswer composes a seat's answer to the coordinator's `tokens` ping, the answer form
// (A 7.2), in the main room. The body is a fixed sentence; the figures are in the typed object.
func (c Composer) TokensAnswer(a TokensAnswer, answers string) (Outgoing, error) {
	if _, err := c.agent(); err != nil {
		return Outgoing{}, err
	}
	if c.class() == SenderProbe || !ValidEventID(answers) {
		return Outgoing{}, refused(ReasonTarget, "a tokens answer answers a tokens ping by its event")
	}
	if problem := TokensObjectProblem(a.Encode()); problem != "" {
		return Outgoing{}, refused(ReasonSchema, problem)
	}
	coordinator, ok := c.Roster.Coordinator()
	if !ok {
		return Outgoing{}, refused(ReasonTarget, "a tokens answer is addressed to the coordinator, and this roster names none")
	}
	body := "token usage answer"
	content := agentContent(MsgNotice, body, []string{coordinator}, AnswerTo(answers), KeyTokens, a.Encode())
	if _, err := decodeSent(content, TokensKeys); err != nil {
		return Outgoing{}, err
	}
	if err := c.screen(body); err != nil {
		return Outgoing{}, err
	}
	return Outgoing{Purpose: PurposeMain, Content: content}, nil
}
