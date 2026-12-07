package seatsoak

import (
	"errors"
	"strings"
	"testing"
)

const running = `Daemon: RUNNING
PID: 4242
Socket: /run/teamchat-session-k/hooks-daemon-1a2b3c4d-5e6f7a.sock (exists)
PID file: /run/teamchat-session-k/hooks-daemon-1a2b3c4d-5e6f7a.pid
Per-event listeners: 31/31 active (/run/teamchat-session-k/hooks-daemon-9f8e7d6c-5e6f7a-events)
`

func TestParseStatusReadsARunningDaemon(t *testing.T) {
	s, err := ParseStatus(running)
	if err != nil {
		t.Fatal(err)
	}
	want := Status{Running: true, PID: 4242, SocketExists: true, Listeners: Listeners{Shown: true, Bound: 31, Wired: 31}}
	if s != want {
		t.Errorf("got %+v, want %+v", s, want)
	}
}

func TestParseStatusReadsTheOtherAnswers(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		want       Status
	}{
		{"not running", "Daemon: NOT RUNNING\nSocket: /x.sock\n", Status{}},
		{"no listener line", "Daemon: RUNNING\nPID: 7\nSocket: /x.sock (MISSING)\n", Status{Running: true, PID: 7}},
		{"short", strings.Replace(running, "31/31", "0/31", 1), Status{Running: true, PID: 4242, SocketExists: true, Listeners: Listeners{Shown: true, Wired: 31}}},
		{"no events dir", "Daemon: RUNNING\nPID: 7\nSocket: /x.sock (exists)\nPer-event listeners: transport enabled but events dir not found\n", Status{Running: true, PID: 7, SocketExists: true, Listeners: Listeners{Shown: true}}},
	} {
		got, err := ParseStatus(tc.text)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func TestParseStatusRefusesWhatItCannotRead(t *testing.T) {
	for _, text := range []string{
		"",
		"Daemon: RUNNING\n",
		"Daemon: RUNNING\nPID: seven\n",
		"Daemon: RUNNING\nPID: 7\nPer-event listeners: x/31 active (d)\n",
		"Daemon: RUNNING\nPID: 7\nPer-event listeners: 3/y active (d)\n",
	} {
		if _, err := ParseStatus(text); !errors.Is(err, ErrStatus) {
			t.Errorf("%q: got %v, want ErrStatus", text, err)
		}
	}
}

func sample(from string, pid int) Sample {
	return Sample{From: from, Status: Status{Running: true, PID: pid, SocketExists: true, Listeners: Listeners{Shown: true, Bound: 31, Wired: 31}}}
}

func TestJudgePassesOneDaemonSeenFromBothSides(t *testing.T) {
	if err := Judge([]Sample{sample(FromSession, 9), sample(FromAttach, 9), sample(FromSession, 9)}); err != nil {
		t.Fatal(err)
	}
}

func TestJudgeFailsEachWayTheDaemonCanBeLost(t *testing.T) {
	down := sample(FromAttach, 9)
	down.Status = Status{}
	noSocket := sample(FromSession, 9)
	noSocket.Status.SocketExists = false
	short := sample(FromSession, 9)
	short.Status.Listeners.Bound = 30
	noDir := sample(FromSession, 9)
	noDir.Status.Listeners = Listeners{Shown: true}
	for name, samples := range map[string][]Sample{
		"none":        nil,
		"pid changed": {sample(FromSession, 9), sample(FromSession, 10)},
		"other side":  {sample(FromSession, 9), sample(FromAttach, 11)},
		"not running": {sample(FromSession, 9), down},
		"no socket":   {noSocket},
		"short":       {short},
		"no dir":      {noDir},
	} {
		if err := Judge(samples); !errors.Is(err, ErrUnstable) {
			t.Errorf("%s: got %v, want ErrUnstable", name, err)
		}
	}
}

func TestJudgeAcceptsNoListenerLineWhenTheRelayIsOff(t *testing.T) {
	s := sample(FromSession, 9)
	s.Status.Listeners = Listeners{}
	if err := Judge([]Sample{s}); err != nil {
		t.Fatal(err)
	}
}
