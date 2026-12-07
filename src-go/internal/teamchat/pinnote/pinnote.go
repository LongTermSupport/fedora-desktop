// Package pinnote is the route a checkout pin's note takes to the team's coordinator
// (fedora-desktop issue #524): when ccy applies pinned checkout content no approval covers, or
// refuses it, the coordinator of each team holding a seat in the checkout is sent a text, as that
// seat, with the seat's own host-held token, so the coordinator can approve it (`ccy-teams
// approve`) or have the file fixed. A note never blocks a start: whatever fails is a line saying
// why, which the caller prints on stderr.
//
//   - N1. Tell reads main as the seat (proto.VerifyMain under the room's anchors), finds the
//     unparked coordinator and posts the text to it as the seat's `teamchat.text`; the
//     transaction id is the text's ("tc-pinnote-" and the first 32 hex of its SHA-256), so a
//     note repeated at every start is posted once per seat token.
//   - N2. A text past proto.MaxText is cut in its middle, keeping its end (the approve line).
//   - N3. What the seat is told of its coordinator is proto.ClaimCoordinator's: a room that
//     does not verify is not known (its why names the failed check, never an absence); no
//     unparked coordinator in a verified room, or a seat that is the coordinator itself, is a
//     why and nothing is sent; so is a text the composer refuses (one
//     holding what looks like a secret). A transient failure (the homeserver unreachable, rate
//     limited, a cancelled context) is an error.
//   - H1. Coordinators is the host's side: the seat store under the state home, the checkout's
//     key, the pool seats it holds (seat.ReadHoldings), and for each team the first holding
//     whose held bundle reads, through which Tell runs under its own bound (Bound). It returns
//     one line per team, told or why not; a checkout no team holds a seat in is one line saying
//     so.
//
// This package is teamchat's published API (Plan 00270 Task 1.3): another repository's code
// imports it, so a change to its exported names is a change to teamchat's API, made with its
// callers.
package pinnote

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"time"
	"unicode/utf8"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/matrix"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/bundle"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/homefs"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
)

// Bound is how long one team's note may take: a start waits on it.
const Bound = 30 * time.Second

// keptTail is how much of a text's end a cut keeps (N2): the approve line.
const keptTail = 400

// Client is the part of the seat's member client a note uses.
type Client interface {
	RoomState(ctx context.Context, roomID string) ([]json.RawMessage, error)
	Send(ctx context.Context, roomID, eventType, txnID string, content json.RawMessage) (string, error)
}

// Seat is the seat the note is sent as, from its host-held bundle.
type Seat struct {
	Server, Team, MainRoom string
	Handle                 string
	Token                  string
}

func (s Seat) self() string { return proto.UserID(s.Handle, s.Server) }

// Tell is N1-N3: "" when the note is posted, else why not.
func Tell(ctx context.Context, c Client, s Seat, text string) (string, error) {
	raw, err := c.RoomState(ctx, s.MainRoom)
	if err != nil {
		return judged(ctx, "the homeserver refused seat "+s.Handle+"'s read of team "+s.Team+"'s main room", err)
	}
	r, verifyErr := proto.VerifyMain(proto.StateEvents(raw), proto.Anchors{Server: s.Server, Team: s.Team, MainRoom: s.MainRoom, Self: s.self()})
	coordinator := unparkedCoordinator(r)
	switch proto.ClaimCoordinator(verifyErr == nil, coordinator) {
	case proto.CoordinatorNotKnown:
		return failedBecause("team "+s.Team+"'s main room does not verify as seat "+s.Handle+" reads it", verifyErr), nil
	case proto.CoordinatorAbsent:
		return "team " + s.Team + " has no coordinator that is not parked", nil
	case proto.CoordinatorNamed:
	}
	if coordinator == s.self() {
		return "seat " + s.Handle + " is its team's coordinator, so there is nobody else to tell", nil
	}
	text = bounded(text)
	composer := proto.Composer{Server: s.Server, Self: s.self(), Token: s.Token, Roster: r}
	out, composeErr := composer.Text(proto.Text{To: []string{coordinator}, Text: text}, "", "checkout pin note")
	if why := failedBecause("the note does not compose", composeErr); why != "" {
		return why, nil
	}
	if _, err := c.Send(ctx, s.MainRoom, proto.MessageType, txnID(text), json.RawMessage(out.Content.Compact())); err != nil {
		return judged(ctx, "the homeserver refused the note", err)
	}
	return "", nil
}

// unparkedCoordinator is the roster's unparked coordinator, "" for none: the form
// proto.ClaimCoordinator decides on.
func unparkedCoordinator(r proto.Roster) string {
	if id, ok := r.Coordinator(); ok {
		return id
	}
	return ""
}

// bounded is N2: text cut to proto.MaxText bytes in its middle, at rune boundaries.
func bounded(text string) string {
	if len(text) <= proto.MaxText {
		return text
	}
	const gap = " … "
	tail := text[len(text)-keptTail:]
	for !utf8.ValidString(tail) {
		tail = tail[1:]
	}
	head := text[:proto.MaxText-len(gap)-len(tail)]
	for !utf8.ValidString(head) {
		head = head[:len(head)-1]
	}
	return head + gap + tail
}

// failedBecause is a refusal's why: what failed and the error that says how, "" for no error.
// A refusal of the room or the composer is an outcome, never a transient error.
func failedBecause(what string, err error) string {
	if err == nil {
		return ""
	}
	return what + " (" + err.Error() + ")"
}

// txnID is N1's transaction id, the text's.
func txnID(text string) string {
	sum := sha256.Sum256([]byte(text))
	return "tc-pinnote-" + hex.EncodeToString(sum[:])[:32]
}

// judged is a failed call: transient (and a cancelled context) is an error, any other refusal
// of the homeserver a why.
func judged(ctx context.Context, what string, err error) (string, error) {
	me, isMatrix := errors.AsType[*matrix.Error](err)
	if ctx.Err() != nil || !isMatrix || me.Transient() || errors.Is(err, matrix.ErrRateLimited) || errors.Is(err, matrix.ErrUnreachable) {
		return "", err
	}
	return what + " (" + me.Error() + ")", nil
}

// Coordinators is H1: text to the coordinator of each team holding a seat in checkout (its real
// path), one line per team.
func Coordinators(ctx context.Context, getenv func(string) string, checkout, text string) []string {
	holdings, store, key, err := holdingsOf(getenv, checkout)
	if err != nil {
		return []string{"the coordinators could not be told: the checkout's seats could not be read (" + err.Error() + ")"}
	}
	var lines []string
	done := map[paths.TeamID]bool{}
	for _, h := range holdings {
		if done[h.Seat.Team] || !h.Complete {
			continue
		}
		done[h.Seat.Team] = true
		lines = append(lines, "team "+h.Seat.Team.String()+": "+tellTeam(ctx, store.PoolSeat(key, h.Seat.Team, h.Seat.Name).Held(), text))
	}
	if len(lines) == 0 {
		return []string{"no team holds a seat in " + checkout + ", so the note was sent to nobody"}
	}
	return lines
}

// holdingsOf is the pool seats checkout holds, with the store and the checkout's key.
func holdingsOf(getenv func(string) string, checkout string) ([]seat.Holding, paths.Store, paths.CheckoutKey, error) {
	stateHome, err := paths.StateHome(getenv("HOME"), getenv("XDG_STATE_HOME"))
	if err != nil {
		return nil, paths.Store{}, paths.CheckoutKey{}, err
	}
	store, err := paths.SeatStore(stateHome)
	if err != nil {
		return nil, paths.Store{}, paths.CheckoutKey{}, err
	}
	key, err := paths.CheckoutKeyOf(checkout)
	if err != nil {
		return nil, paths.Store{}, paths.CheckoutKey{}, err
	}
	holdings, err := seat.ReadHoldings(store, key)
	return holdings, store, key, err
}

// tellTeam is one team's line: the note told through the held bundle in dir, or why not.
func tellTeam(ctx context.Context, dir, text string) string {
	pair, err := readHeld(dir)
	if err != nil {
		return "not told: its seat's bundle could not be read (" + err.Error() + ")"
	}
	b := pair.Bundle.Bundle
	handle, ok := proto.Localpart(b.UserID, b.ServerName)
	if !ok {
		return "not told: its seat's bundle names a user that is not on its homeserver"
	}
	token := pair.Token.Reveal()
	client, err := matrix.NewMember(b.MemberConfig(token))
	if err != nil {
		return "not told: its seat's bundle names a homeserver the member client refuses (" + err.Error() + ")"
	}
	defer client.Close()
	bounded, cancel := context.WithTimeout(ctx, Bound)
	defer cancel()
	why, err := Tell(bounded, client, Seat{Server: b.ServerName, Team: pair.Team.String(), MainRoom: b.MainRoom, Handle: handle, Token: token}, text)
	switch {
	case err != nil:
		return "not told: " + err.Error()
	case why != "":
		return "not told: " + why
	}
	return "its coordinator was told"
}

// readHeld reads the held pair in dir, opened from the directory above it, which the host keeps
// its own (member/client's readHeld, whose package is the image's and stays unchanged).
func readHeld(dir string) (bundle.Pair, error) {
	root, err := homefs.Open(filepath.Dir(dir), homefs.Owned)
	if err != nil {
		return bundle.Pair{}, err
	}
	pair, err := bundle.ReadPairAt(root, dir, nil)
	if closeErr := root.Close(); closeErr != nil && err == nil {
		return bundle.Pair{}, closeErr
	}
	if errors.Is(err, fs.ErrNotExist) {
		return bundle.Pair{}, errors.New(dir + " holds no seat.json and token pair")
	}
	return pair, err
}
