package seat

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// ErrInvalid is a record, bundle or secret that fails its rules (SR1-SR3).
var ErrInvalid = errors.New("seat: invalid")

const (
	recordVersion = 1
	// BundleVersion is seat.json's version: v 2 replaced plain_http_hosts by tls_ca (Plan 00246
	// X15). The other records carry no bundle and stay at recordVersion.
	BundleVersion = 2
	// maxRecord bounds every record the store reads (SW3).
	maxRecord = 16 << 10
	// maxSecret bounds a credential, as S19 bounds a token.
	maxSecret = 4096
	// checkToken stands in for the token a member client needs when only its URL rule is asked.
	checkToken = "unused"
	keyClaim   = "claim"
)

const (
	// MaxBundle is the cap on a seat.json a reader takes, every record's.
	MaxBundle = maxRecord
	// MaxSecret is the cap on a credential ParseSecret takes.
	MaxSecret = maxSecret
)

// Bundle is a seat's seat.json in the pool's form (C 3.7.2): no claim and no release time.
// TLSCA is the team CA certificate in PEM that BaseURL is pinned to (Plan 00246 X15): required
// for an https BaseURL and empty, though the key is always there, for a loopback http one.
type Bundle struct {
	V          int          `json:"v"`
	Team       paths.TeamID `json:"team"`
	ServerName string       `json:"server_name"`
	UserID     string       `json:"user_id"`
	AdminID    string       `json:"admin_id"`
	MainRoom   string       `json:"main_room"`
	BaseURL    string       `json:"base_url"`
	TLSCA      string       `json:"tls_ca"`
	DeviceID   string       `json:"device_id"`
	IssuedMS   int64        `json:"issued_ms"`
	Issuer     paths.Digest `json:"issuer"`
	// CommsKind is set only in the bundle of a seat of the comms channel (Plan 00024). A mail
	// account, the reader of mail-in or the sender of mail-out, is in one room each and cannot read
	// main: its MainRoom is then that one room, and this says which, mail-in or mail-out. The room
	// seat, which is in main and meta as well, carries room-seat. An ordinary seat's bundle has no
	// such key, and a build that does not know the key refuses the bundle for it, so an old reader
	// fails closed and never takes a mail room for main or the room seat for an ordinary one.
	CommsKind string `json:"comms_kind,omitempty"`
}

// keyCommsKind is the bundle's one optional key.
const keyCommsKind = "comms_kind"

// validCommsKind is whether kind is one a comms bundle carries: a mail room a mail account is in, or
// the room seat's.
func validCommsKind(kind string) bool {
	return proto.IsMailKind(kind) || kind == proto.KindRoomSeat
}

var bundleKeys = []string{
	"v", "team", "server_name", "user_id", "admin_id", "main_room", "base_url", "tls_ca",
	"device_id", "issued_ms", "issuer",
}

// HeldBundle is seat.json as a take writes it, into held/ and the session's seat directory:
// the pool's with the take's claim and the seat's last release time, nil for a seat never
// released (C 3.7.2).
type HeldBundle struct {
	Bundle

	Claim      paths.ClaimID `json:"claim"`
	ReleasedMS *int64        `json:"released_ms"`
}

// Handle is the seat's handle, the localpart of user_id; a decoded bundle always has one.
func (b Bundle) Handle() proto.Handle {
	h, ok := proto.AgentHandle(b.UserID, b.ServerName)
	if !ok {
		panic("seat: Handle of a bundle that was not decoded")
	}
	return h
}

// MemberConfig is the member client configuration this bundle gives: its URL and the CA that URL
// is pinned to (X15, X16). Every client built from a bundle starts here, so none forgets the CA;
// the caller adds the clocks.
func (b Bundle) MemberConfig(token string) matrix.Config {
	return matrix.Config{BaseURL: b.BaseURL, CAPEM: b.TLSCA, Token: token}
}

// Encode is the pool's seat.json.
func (b Bundle) Encode() ([]byte, error) {
	if err := b.check(); err != nil {
		return nil, err
	}
	return json.Marshal(b)
}

// Encode is the held seat.json.
func (h HeldBundle) Encode() ([]byte, error) {
	if err := h.check(); err != nil {
		return nil, err
	}
	return json.Marshal(h)
}

// DecodeBundle reads a pool seat.json (SR1).
func DecodeBundle(data []byte) (Bundle, error) {
	var b Bundle
	if err := refuseOtherVersion(data); err != nil {
		return Bundle{}, err
	}
	if err := decodeStrict(data, bundleKeys, &b); err != nil {
		return Bundle{}, err
	}
	return b, b.check()
}

// DecodeHeldBundle reads a held seat.json (SR1).
func DecodeHeldBundle(data []byte) (HeldBundle, error) {
	var h HeldBundle
	if err := refuseOtherVersion(data); err != nil {
		return HeldBundle{}, err
	}
	if err := decodeStrict(data, append(slices.Clone(bundleKeys), keyClaim, "released_ms"), &h); err != nil {
		return HeldBundle{}, err
	}
	return h, h.check()
}

// MemberBundle is seat.json as a member's seat directory holds it: a guest's pool form, or a
// session's held form, which Held is then (nil for a guest's). Bundle is the pool fields of
// either.
type MemberBundle struct {
	Bundle Bundle
	Held   *HeldBundle
}

// DecodeMemberBundle reads a member's seat.json in exactly one of the two shapes seat writes
// (SPEC-n3 MS3), chosen by the claim key: with one it is a held seat.json, without one a pool
// seat.json, each decoded strictly.
func DecodeMemberBundle(data []byte) (MemberBundle, error) {
	v, err := proto.Parse(data)
	if err != nil || v.Kind() != proto.KindObject {
		return MemberBundle{}, invalid("seat.json: not a JSON object")
	}
	if _, held := v.Get(keyClaim); !held {
		b, poolErr := DecodeBundle(data)
		if poolErr != nil {
			return MemberBundle{}, poolErr
		}
		return MemberBundle{Bundle: b}, nil
	}
	h, heldErr := DecodeHeldBundle(data)
	if heldErr != nil {
		return MemberBundle{}, heldErr
	}
	return MemberBundle{Bundle: h.Bundle, Held: &h}, nil
}

func (h HeldBundle) check() error {
	if err := h.Bundle.check(); err != nil {
		return err
	}
	if h.Claim.String() == "" {
		return invalid("seat.json: no claim")
	}
	if h.ReleasedMS != nil && *h.ReleasedMS < 0 {
		return invalid("seat.json: released_ms is negative")
	}
	return nil
}

func (b Bundle) check() error {
	if b.V != BundleVersion {
		return invalidVersion(b.V)
	}
	if b.Team.String() == "" || b.ServerName != paths.ServerName(b.Team) {
		return invalid("seat.json: server_name is not the team's")
	}
	if _, ok := proto.AgentHandle(b.UserID, b.ServerName); !ok {
		return invalid("seat.json: user_id is not an agent handle on the team's server")
	}
	if b.AdminID != proto.AdminID(b.ServerName) {
		return invalid("seat.json: admin_id is not the team's admin")
	}
	if !proto.ValidRoomID(b.MainRoom) {
		return invalid("seat.json: main_room is not a room ID")
	}
	c, err := matrix.NewMember(b.MemberConfig(checkToken))
	if err != nil {
		return invalid("seat.json: base_url and tls_ca are not a member URL and the CA certificate pinned to it")
	}
	c.Close()
	if b.DeviceID != paths.SeatDevice {
		return invalid("seat.json: device_id is not the seat's")
	}
	if b.CommsKind != "" && !validCommsKind(b.CommsKind) {
		return invalid("seat.json: comms_kind is none of mail-in, mail-out and room-seat")
	}
	if b.IssuedMS < 0 {
		return invalid("seat.json: issued_ms is negative")
	}
	if b.Issuer.String() == "" {
		return invalid("seat.json: no issuer")
	}
	return nil
}

func invalid(detail string) error { return fmt.Errorf("%w %s", ErrInvalid, detail) }

func invalidVersion(got int) error {
	return invalid(fmt.Sprintf("seat.json: v is %d, this build reads only v %d", got, BundleVersion))
}

// refuseOtherVersion refuses a seat.json whose v is an integer other than BundleVersion, naming
// it, before the keys are judged: an old bundle is told its version, not that a key it never had
// is missing. A document that is not an object with such a v is left to decodeStrict.
func refuseOtherVersion(data []byte) error {
	if got, ok := versionOf(data); ok && got != BundleVersion {
		return invalidVersion(int(got))
	}
	return nil
}

// versionOf is the integer v of a JSON object within the cap, and whether there is one.
func versionOf(data []byte) (int64, bool) {
	if len(data) > maxRecord {
		return 0, false
	}
	v, err := proto.Parse(data)
	if err != nil || v.Kind() != proto.KindObject {
		return 0, false
	}
	ver, ok := v.Get("v")
	if !ok || ver.Kind() != proto.KindInt {
		return 0, false
	}
	return ver.Int(), true
}

// decodeStrict decodes one record: at most maxRecord bytes, proto's strict JSON (no repeated
// key, nothing after the value, integers only), an object holding every key of want and no
// other, then into out, where each typed field's own decoder checks it. Every key must be
// lowercase ASCII, as every record's keys are, since encoding/json matches a field name
// case-insensitively and would take `ISSUED_MS` as a second `issued_ms`.
func decodeStrict(data []byte, want []string, out any) error {
	if len(data) > maxRecord {
		return invalid("record: larger than its cap")
	}
	v, err := proto.Parse(data)
	if err != nil {
		return fmt.Errorf("%w record: %w", ErrInvalid, err)
	}
	if v.Kind() != proto.KindObject {
		return invalid("record: not an object")
	}
	for _, m := range v.Members() {
		if strings.IndexFunc(m.Key, func(r rune) bool { return (r < 'a' || r > 'z') && r != '_' }) >= 0 {
			return invalid("record: a key that is not lowercase ASCII")
		}
	}
	for _, key := range want {
		if _, ok := v.Get(key); !ok {
			return invalid("record: no " + key)
		}
	}
	// The key is omitted when empty on the way out, so a present one that is empty, null or not a
	// string must be refused here, where its presence can still be seen.
	if k, ok := v.Get(keyCommsKind); ok && (k.Kind() != proto.KindString || !validCommsKind(k.Str())) {
		return invalid("record: comms_kind is none of mail-in, mail-out and room-seat")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("%w record: %w", ErrInvalid, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return invalid("record: content after the value")
	}
	return nil
}

// HeldRecord is held/held.json, the holding record (C 3.7.1).
type HeldRecord struct {
	V       int               `json:"v"`
	Session paths.SessionName `json:"session"`
	Claim   paths.ClaimID     `json:"claim"`
	SinceMS int64             `json:"since_ms"`
}

// ReleasedRecord is released.json, the seat's last release (C 3.7.2). Abandoned is set only
// for a seat released without its logout on the owner's word (Store.Abandon, issue 386).
type ReleasedRecord struct {
	V          int           `json:"v"`
	Claim      paths.ClaimID `json:"claim"`
	ReleasedMS int64         `json:"released_ms"`
	Abandoned  *Abandonment  `json:"abandoned,omitempty"`
}

// Abandonment is released.json's abandoned: why the seat was released without its logout, who
// said so (a user name, or a uid), and when.
type Abandonment struct {
	Reason string `json:"reason"`
	By     string `json:"by"`
	AtMS   int64  `json:"at_ms"`
}

// NoticeRecord is held/notice.json, the disconnected notice judged for one run (C 3.7.3
// release step 3): posted (or a goodbye found), or not possible for good, and why. A not-posted
// record with UntilMS is a transient failure still being retried until then, or, past it, one a
// release gave up (n2e-D7).
type NoticeRecord struct {
	V       int           `json:"v"`
	Claim   paths.ClaimID `json:"claim"`
	Run     paths.RunID   `json:"run"`
	Posted  bool          `json:"posted"`
	Why     string        `json:"why,omitempty"`
	UntilMS int64         `json:"until_ms,omitempty"`
}

func encodeRecord(v any) ([]byte, error) { return json.Marshal(v) }

func decodeHeldRecord(data []byte) (HeldRecord, error) {
	var r HeldRecord
	if err := decodeStrict(data, []string{"v", "session", keyClaim, "since_ms"}, &r); err != nil {
		return HeldRecord{}, err
	}
	if r.V != recordVersion || r.SinceMS < 0 {
		return HeldRecord{}, invalid("held.json: v is not 1 or since_ms is negative")
	}
	return r, nil
}

func decodeReleasedRecord(data []byte) (ReleasedRecord, error) {
	var r ReleasedRecord
	if err := decodeStrict(data, []string{"v", keyClaim, "released_ms"}, &r); err != nil {
		return ReleasedRecord{}, err
	}
	if r.V != recordVersion || r.ReleasedMS < 0 {
		return ReleasedRecord{}, invalid("released.json: v is not 1 or released_ms is negative")
	}
	v, err := proto.Parse(data)
	if err != nil {
		return ReleasedRecord{}, fmt.Errorf("%w record: %w", ErrInvalid, err)
	}
	if ab, found := v.Get("abandoned"); found && !wellFormedAbandoned(ab, r.Abandoned) {
		return ReleasedRecord{}, invalid("released.json: abandoned is not an object of exactly reason, by and at_ms, each well formed")
	}
	return r, nil
}

// wellFormedAbandoned is whether released.json's abandoned, as parsed (v) and decoded (a), is
// an object of exactly the keys reason, by and at_ms (spelled so: encoding/json matches a key
// case-insensitively), with one line of text in each of the first two and at_ms not negative.
func wellFormedAbandoned(v proto.Value, a *Abandonment) bool {
	if a == nil || v.Kind() != proto.KindObject || len(v.Members()) != 3 {
		return false
	}
	for _, key := range []string{"reason", "by", "at_ms"} {
		if !hasKey(v, key) {
			return false
		}
	}
	return a.Check() == nil
}

// Check is whether a is a well formed abandonment: a reason and a caller, each one line of
// text, and a time not negative.
func (a Abandonment) Check() error {
	if a.Reason == "" || !oneLine(a.Reason) || a.By == "" || !oneLine(a.By) || a.AtMS < 0 {
		return invalid("abandonment: the reason and the caller must each be one line of text, and at_ms not negative")
	}
	return nil
}

func decodeNoticeRecord(data []byte) (NoticeRecord, error) {
	var r NoticeRecord
	if err := decodeStrict(data, []string{"v", keyClaim, "run", "posted"}, &r); err != nil {
		return NoticeRecord{}, err
	}
	if r.V != recordVersion || r.Posted == (r.Why != "") || !oneLine(r.Why) {
		return NoticeRecord{}, invalid("notice.json: v is not 1, or why is not one line given only when not posted")
	}
	if r.UntilMS < 0 || r.Posted && r.UntilMS != 0 {
		return NoticeRecord{}, invalid("notice.json: until_ms is negative, or on a posted notice")
	}
	return r, nil
}

// oneLine is text with no control character.
func oneLine(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// Kind is a seat's credential: the key it is issued under and the pool file that keeps it.
type Kind string

// The credentials (C 3.6.3): a pool seat's password (DC16 (c')), a guest seat's token.
const (
	KindPassword Kind = "password"
	KindToken    Kind = "token"
)

// Secret is a credential: printable ASCII without a space, 1 to maxSecret bytes. Formatting it
// never shows it, and it is never marshalled; Reveal is for the one place that stores or sends
// it.
type Secret struct{ s string }

// ParseSecret checks a credential.
func ParseSecret(s string) (Secret, error) {
	if s == "" || len(s) > maxSecret {
		return Secret{}, invalid("credential: not 1 to 4096 bytes")
	}
	for i := range len(s) {
		if s[i] < 0x21 || s[i] > 0x7e {
			return Secret{}, invalid("credential: not printable ASCII without a space")
		}
	}
	return Secret{s}, nil
}

// Reveal is the credential itself.
func (s Secret) Reveal() string { return s.s }

// Format prints a placeholder, whatever the verb.
func (Secret) Format(f fmt.State, _ rune) {
	if _, err := io.WriteString(f, "[secret]"); err != nil {
		return
	}
}

// MarshalText refuses, so a credential cannot reach JSON or text by accident.
func (Secret) MarshalText() ([]byte, error) {
	return nil, errors.New("seat: a credential is not marshalled")
}

// Issued is the bundle member add, return and reissue answer (SR3): the pool's seat.json and
// one credential.
type Issued struct {
	Seat   Bundle
	Kind   Kind
	Secret Secret
}

// Encode is the issued bundle's one JSON document, the only encoder that writes a secret.
func (i Issued) Encode() ([]byte, error) {
	if i.Kind != KindPassword && i.Kind != KindToken {
		return nil, invalid("issued bundle: no credential kind")
	}
	if _, err := ParseSecret(i.Secret.s); err != nil {
		return nil, err
	}
	seat, err := i.Seat.Encode()
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{"seat": json.RawMessage(seat), string(i.Kind): i.Secret.s})
}

// DecodeIssued reads an issued bundle strictly.
func DecodeIssued(data []byte) (Issued, error) {
	v, err := proto.Parse(data)
	if err != nil || v.Kind() != proto.KindObject || len(v.Members()) != 2 {
		return Issued{}, invalid("issued bundle: not an object of a seat and one credential")
	}
	seat, ok := v.Get("seat")
	if !ok {
		return Issued{}, invalid("issued bundle: no seat")
	}
	for _, kind := range []Kind{KindPassword, KindToken} {
		cred, has := v.Get(string(kind))
		if !has {
			continue
		}
		if cred.Kind() != proto.KindString {
			return Issued{}, invalid("issued bundle: the credential is not a string")
		}
		secret, err := ParseSecret(cred.Str())
		if err != nil {
			return Issued{}, err
		}
		b, err := DecodeBundle(seat.Compact())
		if err != nil {
			return Issued{}, err
		}
		return Issued{Seat: b, Kind: kind, Secret: secret}, nil
	}
	return Issued{}, invalid("issued bundle: no password or token")
}
