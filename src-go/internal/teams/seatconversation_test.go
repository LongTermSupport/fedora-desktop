package teams

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/conversation"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/membership"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/transcript"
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
		!strings.Contains(errOut.String(), "ccy-proj") {
		t.Fatalf("stdout %q stderr %q", out.String(), errOut.String())
	}
}

// Plan 00265 R90: the repair names the team; its one recorded seat is the one set.
func TestSeatConversationSetTakesATeam(t *testing.T) {
	checkout := t.TempDir()
	plantV1Seat(t, checkout, "ccy-proj", "dev1", "team-a", seatConvID)
	if err := conversation.RecordSeats(checkout, "dev1@team-a", seatConvID, conversation.SourceLaunch, 1791000000000); err != nil {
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
