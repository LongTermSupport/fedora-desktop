package teams

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/conversation"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/transcript"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/membership"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

const seatConvID = "0f1e2d3c-4b5a-4968-8776-655443322110"

// plantV1Seat writes a v1 session of checkout that held seat@team, with its conversation
// recorded (sessionID "" records none) and that conversation's transcript.
func plantV1Seat(t *testing.T, checkout, session, seat, team, sessionID string) {
	t.Helper()
	dir := filepath.Join(checkout, ".claude/ccy/pingbus/sessions", session)
	files := map[string]string{
		filepath.Join(dir, "applied.json"): `{"v":1,"generation":1,"seats":[{"team":"` + team + `","seat":"` + seat +
			`","handle":"proj.` + seat + `+local.podman","state":"held"}],"refused":[]}`,
	}
	if sessionID != "" {
		files[filepath.Join(dir, "conversation.json")] = `{"v":1,"session":"` + session + `","session_id":"` + sessionID +
			`","source":"startup","written_ms":1791000000000}`
		files[filepath.Join(checkout, ".claude/ccy/projects/-workspace", sessionID+".jsonl")] = "{}\n"
	}
	for path, body := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func seatConversation(checkout string) (*SeatConversation, *bytes.Buffer, *bytes.Buffer) {
	var out, errOut bytes.Buffer
	return &SeatConversation{
		Stdout: &out, Stderr: &errOut,
		Getenv: func(k string) string {
			if k == "HOME" {
				return "/nonexistent"
			}
			return ""
		},
		Getwd: func() (string, error) { return checkout, nil },
		NowMS: func() int64 { return 1793000000000 },
	}, &out, &errOut
}

// Issue 409: the recorded id of the seat's session, alone on stdout, for the launcher's refusal.
func TestSeatConversationPrintsTheRecordedID(t *testing.T) {
	checkout := t.TempDir()
	plantV1Seat(t, checkout, "ccy-proj", "dev1", "team-a", seatConvID)
	c, out, errOut := seatConversation(checkout)
	if code := c.Run([]string{"dev1@team-a"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if out.String() != seatConvID+"\n" || errOut.Len() != 0 {
		t.Fatalf("stdout %q stderr %q", out.String(), errOut.String())
	}
}

func TestSeatConversationRefusesASeatWithNoRecord(t *testing.T) {
	checkout := t.TempDir()
	plantV1Seat(t, checkout, "ccy-proj", "dev1", "team-a", "")
	c, out, errOut := seatConversation(checkout)
	if code := c.Run([]string{"dev1@team-a"}); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	if out.Len() != 0 || !strings.HasPrefix(errOut.String(), "ccy-teams seats conversation: no recorded conversation") ||
		!strings.Contains(errOut.String(), "ccy-proj") ||
		!strings.Contains(errOut.String(), "ccy --teams team-a --fresh") || !strings.Contains(errOut.String(), "cc --teams team-a --fresh") {
		t.Fatalf("stdout %q stderr %q", out.String(), errOut.String())
	}
}

// Plan 00266 Phase B review (261203 reports): a host cc seat with no seat record (its session
// ended before cc-run wrote one) is answered by the session records under cc, never assumed ccy;
// a conversation both launchers' session records name is refused, as which ran it cannot be told.
func TestSeatConversationWithNoSeatRecordAsksBothLaunchers(t *testing.T) {
	checkout, home := gitCheckout(t), t.TempDir()
	plantV1Seat(t, checkout, "cc-proj", "dev1", "team-a", seatConvID)
	if err := os.Remove(filepath.Join(checkout, ".claude/ccy/projects/-workspace", seatConvID+".jsonl")); err != nil {
		t.Fatal(err)
	}
	plantCCTranscript(t, checkout, home)
	c, out, errOut := seatConversation(checkout)
	withHome(c, home)
	if code := c.Run([]string{"dev1@team-a"}); code != term.ExitOK || out.String() != seatConvID+"\n" {
		t.Fatalf("an unrecorded cc seat: exit %d: stdout %q stderr %q", code, out.String(), errOut.String())
	}
	both := gitCheckout(t)
	plantV1Seat(t, both, "cc-proj", "dev1", "team-a", seatConvID)
	plantCCTranscript(t, both, home)
	c, out, errOut = seatConversation(both)
	withHome(c, home)
	if code := c.Run([]string{"dev1@team-a"}); code != term.ExitFailure || out.Len() != 0 || !strings.Contains(errOut.String(), "both") {
		t.Fatalf("a conversation under both launchers: exit %d: stdout %q stderr %q", code, out.String(), errOut.String())
	}
}

// Plan 00265 R90: the repair names the team; its one recorded seat is the one set.
func TestSeatConversationSetTakesATeam(t *testing.T) {
	checkout := t.TempDir()
	plantV1Seat(t, checkout, "ccy-proj", "dev1", "team-a", seatConvID)
	if err := conversation.RecordSeatsOf(membership.KindCcy, checkout, "dev1@team-a", seatConvID, conversation.SourceLaunch, 1791000000000); err != nil {
		t.Fatal(err)
	}
	c, out, errOut := seatConversation(checkout)
	if code := c.Run([]string{"team-a", "--set", seatConvID}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if out.String() != seatConvID+"\n" || !strings.Contains(errOut.String(), "the seats dev1@team-a now resume") ||
		!strings.HasSuffix(errOut.String(), ": ccy --teams team-a\n") {
		t.Fatalf("stdout %q stderr %q", out.String(), errOut.String())
	}
}

// Issue #448: --set keeps the launcher the seat's record names, so a host cc seat's repair finds
// its transcript under Claude's home and stays a cc seat.
func TestSeatConversationSetKeepsACCSeatACCs(t *testing.T) {
	checkout, home := t.TempDir(), t.TempDir()
	if err := conversation.RecordSeatsOf("cc", checkout, "dev1@team-a", seatConvID, conversation.SourceExit, 1791000000000); err != nil {
		t.Fatal(err)
	}
	c, out, errOut := seatConversation(checkout)
	c.Getenv = func(k string) string {
		if k == "HOME" {
			return home
		}
		return ""
	}
	if code := c.Run([]string{"team-a", "--set", seatConvID}); code != term.ExitFailure || !strings.Contains(errOut.String(), home+"/.claude/projects/") {
		t.Fatalf("no cc transcript: exit %d: %s", code, errOut.String())
	}
	dir, err := transcript.Dir("cc", checkout, home+"/.claude")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, seatConvID+".jsonl"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	errOut.Reset()
	if code := c.Run([]string{"team-a", "--set", seatConvID}); code != term.ExitOK || out.String() != seatConvID+"\n" ||
		!strings.HasSuffix(errOut.String(), ": cc --teams team-a\n") {
		t.Fatalf("exit %d: stdout %q stderr %q", code, out.String(), errOut.String())
	}
	ran, err := conversation.SeatRan(checkout, membership.Seat{Team: "team-a", Seat: "dev1"}, conversation.Here(c.Getenv))
	if err != nil || ran.Launcher != "cc" {
		t.Fatalf("after --set the seat ran %+v, %v", ran, err)
	}
}

// plantCCTranscript writes the host cc transcript of seatConvID for checkout under home.
func plantCCTranscript(t *testing.T, checkout, home string) {
	t.Helper()
	dir, err := transcript.Dir(membership.KindCC, checkout, home+"/.claude")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, seatConvID+".jsonl"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// gitCheckout is a temporary directory that is a git checkout, where cc records its conversation.
func gitCheckout(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

// withHome is c reading HOME as home.
func withHome(c *SeatConversation, home string) {
	c.Getenv = func(k string) string {
		if k == "HOME" {
			return home
		}
		return ""
	}
}

// Plan 00266 review finding 4: seats with no record yet take the launcher whose transcript holds
// the conversation, so the #431 repair can record a host cc conversation; one found under both
// launchers is refused, as which one ran it cannot be told.
func TestSeatConversationSetOnUnrecordedSeatsTakesTheTranscriptsLauncher(t *testing.T) {
	checkout, home := t.TempDir(), t.TempDir()
	plantCCTranscript(t, checkout, home)
	c, out, errOut := seatConversation(checkout)
	withHome(c, home)
	if code := c.Run([]string{"dev1@team-a", "--set", seatConvID}); code != term.ExitOK || out.String() != seatConvID+"\n" ||
		!strings.HasSuffix(errOut.String(), ": cc --teams team-a\n") {
		t.Fatalf("exit %d: stdout %q stderr %q", code, out.String(), errOut.String())
	}
	both := t.TempDir()
	plantCCTranscript(t, both, home)
	plantV1Seat(t, both, "ccy-proj", "dev1", "team-a", seatConvID)
	c, _, errOut = seatConversation(both)
	withHome(c, home)
	if code := c.Run([]string{"dev1@team-a", "--set", seatConvID}); code != term.ExitFailure || !strings.Contains(errOut.String(), "both") {
		t.Fatalf("a conversation under both launchers: exit %d: %s", code, errOut.String())
	}
}

// Plan 00266 review finding 5: the plain query answers for a host cc seat by its cc record, and
// its refusal names cc's launch line, never ccy's.
func TestSeatConversationAnswersForACCSeat(t *testing.T) {
	checkout, home := t.TempDir(), t.TempDir()
	if err := conversation.RecordSeatsOf(membership.KindCC, checkout, "dev1@team-a", seatConvID, conversation.SourceExit, 1791000000000); err != nil {
		t.Fatal(err)
	}
	c, out, errOut := seatConversation(checkout)
	withHome(c, home)
	if code := c.Run([]string{"team-a"}); code != term.ExitFailure || !strings.Contains(errOut.String(), "cc --teams team-a --fresh") ||
		strings.Contains(errOut.String(), "ccy --teams") {
		t.Fatalf("a cc seat with no transcript: exit %d: %s", code, errOut.String())
	}
	plantCCTranscript(t, checkout, home)
	errOut.Reset()
	if code := c.Run([]string{"team-a"}); code != term.ExitOK || out.String() != seatConvID+"\n" {
		t.Fatalf("exit %d: stdout %q stderr %q", code, out.String(), errOut.String())
	}
}

func TestSeatConversationUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"a@b", "c@d"}} {
		c, out, errOut := seatConversation(t.TempDir())
		if code := c.Run(args); code != term.ExitUsage || out.Len() != 0 || !strings.Contains(errOut.String(), "seats conversation <team>[,<team>...]") {
			t.Fatalf("%q: exit %d, stdout %q stderr %q", args, code, out.String(), errOut.String())
		}
	}
}

func TestSeatConversationNeedsTheWorkingDirectory(t *testing.T) {
	c, out, errOut := seatConversation("")
	c.Getwd = func() (string, error) { return "", errors.New("gone") }
	if code := c.Run([]string{"dev1@team-a"}); code != term.ExitFailure || out.Len() != 0 || !strings.Contains(errOut.String(), "gone") {
		t.Fatalf("exit %d, stdout %q stderr %q", code, out.String(), errOut.String())
	}
}

// `ccy-teams seats conversation` is dispatched to it, its id on the payload stream.
func TestDispatchSeatsConversation(t *testing.T) {
	h := newHarness(t)
	checkout := t.TempDir()
	plantV1Seat(t, checkout, "ccy-proj", "dev1", "team-a", seatConvID)
	h.app.SeatConversation.Getwd = func() (string, error) { return checkout, nil }
	if code := h.app.Run([]string{"seats", "conversation", "dev1@team-a"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if h.Out.String() != seatConvID+"\n" {
		t.Fatalf("stdout %q", h.Out.String())
	}
}
