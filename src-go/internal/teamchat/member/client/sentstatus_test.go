package client

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// Plan 00267 C5: status with an event id or --all-open asks the link for the sent-status op, on
// a send's 30 s deadline (it reads the reports room); plain status stays status.
func TestStatusOfASendAsksSentStatus(t *testing.T) {
	for _, tc := range []struct {
		args     []string
		op       string
		want     string
		deadline time.Duration
	}{
		{[]string{"status", eventID}, wire.OpSentStatus, `{"all_open":false,"id":"` + eventID + `","team":null}`, 30 * time.Second},
		{[]string{"status", "--all-open", "--team", "alpha"}, wire.OpSentStatus, `{"all_open":true,"id":null,"team":"alpha"}`, 30 * time.Second},
		{[]string{"status"}, wire.OpStatus, `{"team":null}`, 2 * time.Second},
	} {
		w := newWorld(t)
		l := w.listen(doneOK)
		if code := w.do(tc.args...); code != term.ExitOK {
			t.Fatalf("%v: exit %d %q", tc.args, code, w.stderr.String())
		}
		req := l.request(t)
		got, err := json.Marshal(args(t, req))
		if err != nil {
			t.Fatal(err)
		}
		if req.Op != tc.op || string(got) != tc.want {
			t.Fatalf("%v: %s %s", tc.args, req.Op, got)
		}
		if req.DeadlineMS != (boot0 + tc.deadline).Milliseconds() {
			t.Fatalf("%v: deadline %d", tc.args, req.DeadlineMS)
		}
	}
}

// An event id and --all-open together is 64 usage, before anything is sent.
func TestStatusTakesAnIDOrAllOpenNotBoth(t *testing.T) {
	w := newWorld(t)
	if code := w.do("status", eventID, "--all-open"); code != exits.ExitUsage {
		t.Fatalf("exit %d", code)
	}
	if e := w.errorObject(); e.Code != exits.CodeUsage {
		t.Fatalf("%+v", e)
	}
}

// Plan 00267 C6: dropped lists the drop ledger, --since in seconds, --redeliver one id; on a
// send's 30 s deadline, as a redeliver re-fetches the item.
func TestDroppedRequestBytes(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"dropped"}, `{"redeliver":null,"since_s":null,"team":null}`},
		{[]string{"dropped", "--since", "3600", "--team", "alpha"}, `{"redeliver":null,"since_s":3600,"team":"alpha"}`},
		{[]string{"dropped", "--redeliver", eventID}, `{"redeliver":"` + eventID + `","since_s":null,"team":null}`},
	} {
		w := newWorld(t)
		l := w.listen(doneOK)
		if code := w.do(tc.args...); code != term.ExitOK {
			t.Fatalf("%v: exit %d %q", tc.args, code, w.stderr.String())
		}
		req := l.request(t)
		got, err := json.Marshal(args(t, req))
		if err != nil {
			t.Fatal(err)
		}
		if req.Op != wire.OpDropped || string(got) != tc.want || req.DeadlineMS != (boot0+30*time.Second).Milliseconds() {
			t.Fatalf("%v: %s %s %d", tc.args, req.Op, got, req.DeadlineMS)
		}
	}
}

// --since and --redeliver together is 64 usage; --since is a whole number of 1 or more.
func TestDroppedRefusesItsBadForms(t *testing.T) {
	for _, a := range [][]string{{"dropped", "--since", "60", "--redeliver", eventID}, {"dropped", "--since", "0"}} {
		w := newWorld(t)
		if code := w.do(a...); code != exits.ExitUsage {
			t.Fatalf("%v: exit %d", a, code)
		}
	}
}
