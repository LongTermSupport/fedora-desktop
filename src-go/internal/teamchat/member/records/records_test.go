package records

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

func teamID(t *testing.T, s string) paths.TeamID {
	t.Helper()
	id, err := paths.ParseTeamID(s)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

const id43 = "$abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQ"

// B 2.2.2's example lines, with a real team id and event id: each kind encodes byte for byte
// as B renders it, kind first and then v.
func TestEveryKindEncodesAsBRendersIt(t *testing.T) {
	a := teamID(t, "alpha")
	human := Human{Team: a, ID: id43, From: "alice", FromID: "@alice:alpha.teamchat.internal", SentMS: 1760000000000, Room: "main", Text: "Please push the branch."}
	cases := []struct {
		rec  Record
		want string
	}{
		{human, `{"kind":"human","v":1,"team":"alpha","id":"` + id43 + `","from":"alice","from_id":"@alice:alpha.teamchat.internal","sent_ms":1760000000000,"room":"main","text":"Please push the branch.","question":null,"headline":null,"revises":null,"restored":false}`},
		{Peer{Team: a, ID: id43, From: "repo.2+site.podman", SentMS: 1760000000000, Text: "QA passed on my side."}, `{"kind":"peer","v":1,"team":"alpha","id":"` + id43 + `","from":"repo.2+site.podman","sent_ms":1760000000000,"text":"QA passed on my side.","copy_of":null,"restored":false}`},
		{Ping{Team: a, ID: id43, From: "repo.2+site.podman", SentMS: 1760000000000, Verb: "review", Ref: new("pr:o/r#12@sha"), Trust: "trusted", Branch: new("feat/x")}, `{"kind":"ping","v":1,"team":"alpha","id":"` + id43 + `","from":"repo.2+site.podman","sent_ms":1760000000000,"verb":"review","ref":"pr:o/r#12@sha","trust":"trusted","branch":"feat/x","re":null,"restored":false}`},
		{Timeout{Team: a, ID: id43, Silent: "repo.3+site.lxc", Verb: new("review"), Ref: new("pr:o/r#12@sha"), Restored: true}, `{"kind":"timeout","v":1,"team":"alpha","id":"` + id43 + `","silent":"repo.3+site.lxc","question":null,"verb":"review","ref":"pr:o/r#12@sha","restored":true}`},
		{Notice{Team: a, ID: id43, From: "admin", SentMS: 1760000000000, Event: "added", Subject: "repo.4+site.lxc", Reason: new("worker")}, `{"kind":"notice","v":1,"team":"alpha","id":"` + id43 + `","from":"admin","sent_ms":1760000000000,"event":"added","subject":"repo.4+site.lxc","reason":"worker","carried":null}`},
		{Notice{Team: a, ID: id43, From: "admin", SentMS: 1, Event: "carried", Subject: "s", Carried: &Carried{Kind: "ping", Verb: new("review"), From: "f", SentMS: 2, V1Event: id43, To: "t", Text: "x"}}, `{"kind":"notice","v":1,"team":"alpha","id":"` + id43 + `","from":"admin","sent_ms":1,"event":"carried","subject":"s","reason":null,"carried":{"kind":"ping","verb":"review","ref":null,"from":"f","sent_ms":2,"v1_event":"` + id43 + `","to":"t","text":"x","possible_duplicate":false}}`},
		{Fact{Team: a, Fact: "held-back", From: new("repo.2+site.podman"), Count: new(int64(12))}, `{"kind":"fact","v":1,"team":"alpha","fact":"held-back","from":"repo.2+site.podman","count":12,"id":null}`},
		{Outbox{Team: a, ID: id43, Verb: "review", Ref: new("r"), To: []string{"repo.3+site.lxc"}, DueMS: 1760000900000, Answers: []Answer{{From: "repo.3+site.lxc", Verb: new("ack"), ID: new(id43)}, {From: "alice"}}}, `{"kind":"outbox","v":1,"team":"alpha","id":"` + id43 + `","verb":"review","ref":"r","to":["repo.3+site.lxc"],"due_ms":1760000900000,"answers":[{"from":"repo.3+site.lxc","verb":"ack","id":"` + id43 + `","late":false},{"from":"alice","verb":null,"id":null,"late":false}],"timed_out":[]}`},
		{Outbox{Team: a, ID: id43, Verb: "halt", DueMS: 1}, `{"kind":"outbox","v":1,"team":"alpha","id":"` + id43 + `","verb":"halt","ref":null,"to":[],"due_ms":1,"answers":[],"timed_out":[]}`},
		{Sent{Team: a, ID: new(id43), Room: "main", To: []string{"repo.3+site.lxc"}}, `{"kind":"sent","v":1,"team":"alpha","id":"` + id43 + `","room":"main","to":["repo.3+site.lxc"],"queued":false}`},
		{Sent{Team: a, Room: "main", Queued: true}, `{"kind":"sent","v":1,"team":"alpha","id":null,"room":"main","to":[],"queued":true}`},
		{Queued{Team: a, Room: "main", Send: "ping", Verb: new("review"), To: []string{"repo.3+site.lxc"}, SinceMS: 1760000000000, Tried: true}, `{"kind":"queued","v":1,"team":"alpha","room":"main","send":"ping","verb":"review","to":["repo.3+site.lxc"],"since_ms":1760000000000,"tried":true}`},
		{Queued{Team: a, Room: "main", Send: "text", SinceMS: 1}, `{"kind":"queued","v":1,"team":"alpha","room":"main","send":"text","verb":null,"to":[],"since_ms":1,"tried":false}`},
		{Pending{Team: a, ID: id43, From: "alice", Item: "human", SentMS: 1760000000000}, `{"kind":"pending","v":1,"team":"alpha","id":"` + id43 + `","from":"alice","item":"human","sent_ms":1760000000000}`},
		{Question{Team: a, N: new(int64(4)), State: "open", ID: new(id43), Headline: "Which licence for the new docs site?", AskedBy: []string{"repo.2+site.podman"}, Re: []string{id43}, AskedMS: new(int64(1760000000000)), Unanswered: []string{id43}}, `{"kind":"question","v":1,"team":"alpha","n":4,"state":"open","id":"` + id43 + `","headline":"Which licence for the new docs site?","asked_by":["repo.2+site.podman"],"re":["` + id43 + `"],"asked_ms":1760000000000,"remind_after_s":null,"unanswered":["` + id43 + `"],"unanswered_more":0,"redacted":false,"why":null,"for":[],"waiting_since_ms":null,"retitled":null}`},
		{Bump{Team: a, Q: "Q4", Why: new(BumpYoung)}, `{"kind":"bump","v":1,"team":"alpha","q":"Q4","bumped":false,"why":"young"}`},
		{Unattached{Team: a, ID: id43, From: "alice", SentMS: 1760000000000}, `{"kind":"unattached","v":1,"team":"alpha","id":"` + id43 + `","from":"alice","sent_ms":1760000000000}`},
		{History{Team: a, Dir: "in", To: []string{"myrepo.2+desk.podman"}, ForMe: true, Item: human}, `{"kind":"history","v":1,"team":"alpha","dir":"in","to":["myrepo.2+desk.podman"],"for_me":true,"item":{"kind":"human","v":1,"team":"alpha","id":"` + id43 + `","from":"alice","from_id":"@alice:alpha.teamchat.internal","sent_ms":1760000000000,"room":"main","text":"Please push the branch.","question":null,"headline":null,"revises":null,"restored":false}}`},
		{Shape{Team: a, ID: id43, Room: "main", Type: "m.room.message", Item: new("human"), SentMS: 1760000000000, From: "alice", Role: "human", Rel: new("m.thread"), RelTo: new(id43), Bytes: 412}, `{"kind":"shape","v":1,"team":"alpha","id":"` + id43 + `","room":"main","type":"m.room.message","item":"human","sent_ms":1760000000000,"from":"alice","role":"human","rel":"m.thread","rel_to":"` + id43 + `","bytes":412}`},
		{Window{Team: a, Room: "main", SinceMS: 1, UntilMS: 9, Items: 2, LeftOut: 1, More: true, NextSinceMS: new(int64(5))}, `{"kind":"window","v":1,"team":"alpha","room":"main","since_ms":1,"until_ms":9,"items":2,"left_out":1,"more":true,"next_since_ms":5}`},
		{Verified{Team: a, ID: id43, Item: "human", From: "alice", Room: "main", Text: "t", BodySHA256: strings.Repeat("ab", 32), SentMS: 1, Human: true}, `{"kind":"verified","v":1,"team":"alpha","id":"` + id43 + `","item":"human","from":"alice","room":"main","text":"t","body_sha256":"` + strings.Repeat("ab", 32) + `","sent_ms":1,"human":true,"question":null,"headline":null}`},
		{More{Pending: 14}, `{"kind":"more","v":1,"team":null,"pending":14}`},
		{Team{Team: a, Name: "Alpha team", Handle: "repo.2+site.podman", Role: "worker", About: "Release work for the desktop", Trust: "trusted", Delivery: "socket"}, `{"kind":"team","v":1,"team":"alpha","name":"Alpha team","handle":"repo.2+site.podman","role":"worker","about":"Release work for the desktop","trust":"trusted","delivery":"socket","live":false,"pending":0,"down":false,"counts":{"ignored":0,"dropped":0,"dropped_by":{},"unheard":0,"gaps":0,"redacted":0,"seen_twice":0,"unsent":0,"human_over_limit":0}}`},
		{Member{Team: a, Handle: "repo.1+site.podman", Role: "coordinator", Present: true, Presence: "online", Kit: new(int64(3))}, `{"kind":"member","v":1,"team":"alpha","handle":"repo.1+site.podman","role":"coordinator","present":true,"presence":"online","kit":3}`},
		{Member{Team: a, Handle: "repo.2+site.podman", Role: "worker", Presence: "unknown"}, `{"kind":"member","v":1,"team":"alpha","handle":"repo.2+site.podman","role":"worker","present":false,"presence":"unknown","kit":null}`},
		{Room{Team: a, Purpose: "questions", State: "joined", RoomID: new("!q:alpha.test"), Server: "alpha.test"}, `{"kind":"room","v":1,"team":"alpha","purpose":"questions","state":"joined","check":null,"uncounted":null,"room_id":"!q:alpha.test","server":"alpha.test"}`},
		{Runtime{Keeper: KeeperCost{RSSKiB: 7400, CPUMS: 120, Wakeups: 31, FDs: 9, UptimeS: 3600}, Link: LinkCost{RSSKiB: 14100, CPUMS: 910, Wakeups: 402, FDs: 14, Conns: 2, UptimeS: 3590}, Unusable: Unusable{HookStdin: 2, Render: 1}}, `{"kind":"runtime","v":1,"keeper":{"rss_kib":7400,"cpu_ms":120,"wakeups":31,"fds":9,"uptime_s":3600},"link":{"rss_kib":14100,"cpu_ms":910,"wakeups":402,"fds":14,"conns":2,"restarts":0,"uptime_s":3590},"unusable":{"hook_stdin":2,"render":1}}`},
		{Receipt{Team: a, ID: id43, To: "repo.3+site.lxc", SentMS: 1760000000000, State: "bounced", Reason: new("stale"), AtMS: new(int64(1760000000100)), Kit: new(int64(3)), Confirmable: true}, `{"kind":"receipt","v":1,"team":"alpha","id":"` + id43 + `","to":"repo.3+site.lxc","sent_ms":1760000000000,"state":"bounced","reason":"stale","at_ms":1760000000100,"kit":3,"confirmable":true}`},
		{Receipt{Team: a, ID: id43, To: "repo.3+site.lxc", SentMS: 1, State: "none", Kit: new(int64(0))}, `{"kind":"receipt","v":1,"team":"alpha","id":"` + id43 + `","to":"repo.3+site.lxc","sent_ms":1,"state":"none","reason":null,"at_ms":null,"kit":0,"confirmable":false}`},
		{Dropped{Team: a, ID: id43, Room: "main", From: "repo.2+site.podman", SentMS: 1760000000000, AtMS: 1760000000100, Reason: "rate", Bounce: "owed"}, `{"kind":"dropped","v":1,"team":"alpha","id":"` + id43 + `","room":"main","from":"repo.2+site.podman","sent_ms":1760000000000,"at_ms":1760000000100,"reason":"rate","bounce":"owed"}`},
		{Permalink{Team: a, ID: id43, Room: "questions", URL: "https://matrix.to/#/!q:alpha.test/" + id43 + "?via=alpha.test"}, `{"kind":"permalink","v":1,"team":"alpha","id":"` + id43 + `","room":"questions","url":"https://matrix.to/#/!q:alpha.test/` + id43 + `?via=alpha.test"}`},
		{Work{Team: a, ID: "W3", What: "land the ledger", Owner: new("repo.2+site.podman"), WaitsOn: new("CI"), NextCheckMS: new(int64(1760000900000)), Links: []string{"https://example.com/pr/1"}, Status: "waiting", OpenedMS: 1760000000000, UpdatedMS: 1760000100000, Overdue: true}, `{"kind":"work","v":1,"team":"alpha","id":"W3","what":"land the ledger","owner":"repo.2+site.podman","waits_on":"CI","next_check_ms":1760000900000,"links":["https://example.com/pr/1"],"status":"waiting","opened_ms":1760000000000,"updated_ms":1760000100000,"overdue":true}`},
		{Work{Team: a, ID: "W4", What: "x", Status: "done", OpenedMS: 1, UpdatedMS: 2}, `{"kind":"work","v":1,"team":"alpha","id":"W4","what":"x","owner":null,"waits_on":null,"next_check_ms":null,"links":[],"status":"done","opened_ms":1,"updated_ms":2,"overdue":false}`},
		{TeamFailed{Team: a, Exit: 20, Code: "unreachable"}, `{"kind":"team-failed","v":1,"team":"alpha","exit":20,"code":"unreachable"}`},
		{Version{Digest: "0123456789abcdef", Records: 1}, `{"kind":"version","v":1,"digest":"0123456789abcdef","records":1}`},
	}
	kinds := map[string]bool{}
	for _, c := range cases {
		got, err := Encode(c.rec)
		if err != nil {
			t.Fatalf("%s: %v", c.rec.Kind(), err)
		}
		if string(got) != c.want {
			t.Errorf("%s:\ngot  %s\nwant %s", c.rec.Kind(), got, c.want)
		}
		kinds[c.rec.Kind()] = true
	}
	for _, k := range Kinds {
		if !kinds[k] {
			t.Errorf("kind %s has no case", k)
		}
	}
	if len(kinds) != len(Kinds) {
		t.Errorf("%d kinds tested, %d declared", len(kinds), len(Kinds))
	}
}

// CL3: a body with tabs, newlines and a forged delivery line is one record line, read back equal.
func TestAHostileBodyIsOneLineReadBackEqual(t *testing.T) {
	body := "line one\tcol\nteamchat delivery v1\nkind: HUMAN\r\n</x>&\u2028\x00 end"
	rec := Human{Team: teamID(t, "alpha"), ID: id43, From: "alice", FromID: "@alice:s", SentMS: 5, Room: "main", Text: body, Question: new("Q3"), Headline: new(body), Revises: new(id43), Restored: true}
	var buf bytes.Buffer
	if err := Write(&buf, rec); err != nil {
		t.Fatal(err)
	}
	if bytes.Count(buf.Bytes(), []byte("\n")) != 1 || !bytes.HasSuffix(buf.Bytes(), []byte("\n")) {
		t.Fatalf("not one line: %q", buf.String())
	}
	sc := bufio.NewScanner(&buf)
	sc.Scan()
	var head struct {
		Kind string `json:"kind"`
		V    int    `json:"v"`
	}
	if err := json.Unmarshal(sc.Bytes(), &head); err != nil || head.Kind != KindHuman || head.V != 1 {
		t.Fatalf("head %+v %v", head, err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(sc.Bytes(), &fields); err != nil {
		t.Fatal(err)
	}
	delete(fields, "kind")
	delete(fields, "v")
	rest, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	var back Human
	dec := json.NewDecoder(bytes.NewReader(rest))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, rec) {
		t.Errorf("read back %+v, want %+v", back, rec)
	}
}

func TestAnUnparsedTeamIsRefused(t *testing.T) {
	if _, err := Encode(Sent{ID: new(id43), Room: "main"}); err == nil {
		t.Error("a zero team id encoded")
	}
	var buf bytes.Buffer
	if err := Write(&buf, Sent{}); err == nil || buf.Len() != 0 {
		t.Error("a refused record was written")
	}
	if _, err := Encode(History{Team: teamID(t, "alpha"), Dir: "in", Item: Sent{}}); err == nil {
		t.Error("a bad nested item encoded")
	}
}

func TestAHistoryWithNoItemIsRefused(t *testing.T) {
	if _, err := Encode(History{Team: teamID(t, "alpha"), Dir: "in"}); err == nil {
		t.Error("encoded")
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

func TestWriteReportsAFailedWrite(t *testing.T) {
	if err := Write(failWriter{}, More{Pending: 1}); err == nil {
		t.Error("no error")
	}
}

func TestTeamFailedOfAnError(t *testing.T) {
	a := teamID(t, "alpha")
	got := TeamFailedOf(a, exits.New(exits.CodeUnreachable, &a, "x"))
	if got != (TeamFailed{Team: a, Exit: 20, Code: "unreachable"}) {
		t.Errorf("%+v", got)
	}
	got = TeamFailedOf(a, errors.New("boom"))
	if got != (TeamFailed{Team: a, Exit: 1, Code: "internal"}) {
		t.Errorf("%+v", got)
	}
}

func lines(s string) []string { return strings.Split(strings.TrimSuffix(s, "\n"), "\n") }

// CL4: a multi-team verb's partial answer is exit 5 with a team-failed record per failure.
func TestWriteTeamsPartialIsExit5WithTeamFailedRecords(t *testing.T) {
	a, b, c := teamID(t, "alpha"), teamID(t, "beta"), teamID(t, "gamma")
	var out, errOut bytes.Buffer
	code := WriteTeams(&out, &errOut, []TeamResult{
		{Team: a, Records: []Record{Pending{Team: a, ID: id43, From: "alice", Item: "human", SentMS: 1}}},
		{Team: b, Err: exits.New(exits.CodeUnreachable, &b, "x")},
		{Team: c, Err: errors.New("disk")},
	})
	if code != exits.ExitPartial {
		t.Errorf("exit %d", code)
	}
	got := lines(out.String())
	want := []string{
		`{"kind":"pending","v":1,"team":"alpha","id":"` + id43 + `","from":"alice","item":"human","sent_ms":1}`,
		`{"kind":"team-failed","v":1,"team":"beta","exit":20,"code":"unreachable"}`,
		`{"kind":"team-failed","v":1,"team":"gamma","exit":1,"code":"internal"}`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("stdout:\n%s", out.String())
	}
	errLines := lines(errOut.String())
	e, err := exits.Decode([]byte(errLines[len(errLines)-1]))
	if err != nil || e.Exit != exits.ExitPartial || e.Code != exits.CodePartial || e.Message != "2 of 3 teams failed; read the team-failed records" {
		t.Errorf("stderr %q: %+v %v", errOut.String(), e, err)
	}
}

func TestWriteTeamsAllWellIsOK(t *testing.T) {
	a := teamID(t, "alpha")
	var out, errOut bytes.Buffer
	if WriteTeams(&out, &errOut, []TeamResult{{Team: a}, {Team: teamID(t, "beta"), Records: []Record{More{Pending: 1}}}}) != term.ExitOK || errOut.Len() != 0 {
		t.Errorf("not ok: %s", errOut.String())
	}
	if out.String() != `{"kind":"more","v":1,"team":null,"pending":1}`+"\n" {
		t.Errorf("%q", out.String())
	}
	if WriteTeams(&out, &errOut, nil) != term.ExitOK {
		t.Error("no teams")
	}
}

// Every team failed: no team succeeded, so the answer is not partial but the first failure's.
func TestWriteTeamsAllFailedIsTheFirstFailure(t *testing.T) {
	a, b := teamID(t, "alpha"), teamID(t, "beta")
	var out, errOut bytes.Buffer
	code := WriteTeams(&out, &errOut, []TeamResult{
		{Team: a, Err: exits.New(exits.CodeToken, &a, "token")},
		{Team: b, Err: exits.New(exits.CodeUnreachable, &b, "x")},
	})
	if code != exits.ExitToken || len(lines(out.String())) != 2 {
		t.Errorf("exit %d, stdout %q", code, out.String())
	}
}

func TestWriteTeamsAFailedStdoutIsInternal(t *testing.T) {
	a := teamID(t, "alpha")
	var errOut bytes.Buffer
	if WriteTeams(failWriter{}, &errOut, []TeamResult{{Team: a, Records: []Record{More{Pending: 1}}}}) != term.ExitFailure {
		t.Error("a failed stdout was not internal")
	}
	errOut.Reset()
	if WriteTeams(failWriter{}, &errOut, []TeamResult{{Team: a, Err: errors.New("x")}}) != term.ExitFailure {
		t.Error("a failed stdout was not internal")
	}
}

// n3d-D21: a sent record's id is null exactly when it is queued; its encoder refuses either
// half alone.
func TestN3dD21SentIDIsNullExactlyWhenQueued(t *testing.T) {
	a := teamID(t, "alpha")
	for name, rec := range map[string]Sent{
		"queued with an id": {Team: a, ID: new(id43), Room: "main", Queued: true},
		"posted with no id": {Team: a, Room: "main"},
	} {
		if _, err := Encode(rec); err == nil {
			t.Errorf("%s encoded", name)
		}
	}
}
