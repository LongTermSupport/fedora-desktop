package checkoutpin

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// A1 (relaxed, the default): nothing is refused. The first content seen is the baseline and is
// not told; a later change is told once, and the same content again is not told again.
func TestAdmitRelaxedNeverRefuses(t *testing.T) {
	s, dir := store(t), checkout(t)
	a, err := s.Admit(LevelRelaxed, dir, KindMounts, digestA, []string{"rw /srv"})
	if err != nil || a.Refused != nil || a.Told != "" {
		t.Fatalf("first sight: %+v, %v", a, err)
	}
	a, err = s.Admit(LevelRelaxed, dir, KindMounts, digestB, []string{"rw /srv", "rw /data"})
	if err != nil || a.Refused != nil || !strings.Contains(a.Told, dir+"/"+Mounts) || !strings.Contains(a.Told, "rw /data") {
		t.Fatalf("changed: %+v, %v", a, err)
	}
	if a, err = s.Admit(LevelRelaxed, dir, KindMounts, digestB, nil); err != nil || a.Told != "" {
		t.Fatalf("the same content told again: %+v, %v", a, err)
	}
}

// Admitted is the re-check before each `up -d` (V4): it passes the approved content at every
// level, and below max the content Admit last admitted, never other content, and never at max.
func TestAdmittedPassesOnlyWhatAdmitLetIn(t *testing.T) {
	s, dir := store(t), checkout(t)
	if err := s.Admitted(LevelRelaxed, dir, KindCompose, digestA); err == nil {
		t.Fatal("content nothing admitted passed")
	}
	if err := s.Record(dir, KindCompose, digestA, nil, testAt); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Admit(LevelRelaxed, dir, KindCompose, digestB, nil); err != nil {
		t.Fatal(err)
	}
	for _, level := range levels {
		if err := s.Admitted(level, dir, KindCompose, digestA); err != nil {
			t.Errorf("%s, the approved content: %v", level, err)
		}
	}
	for level, pass := range map[Level]bool{LevelRelaxed: true, LevelBalanced: true, LevelMax: false} {
		if err := s.Admitted(level, dir, KindCompose, digestB); (err == nil) != pass {
			t.Errorf("%s, the content admitted: %v", level, err)
		}
	}
	if err := s.Admitted(LevelRelaxed, dir, KindCompose, digestC); err == nil {
		t.Error("content changed after the admission passed")
	}
}

// A2: the approved content is admitted at every level and nothing is told.
func TestAdmitApprovedContent(t *testing.T) {
	s, dir := store(t), checkout(t)
	if err := s.Record(dir, KindCompose, digestA, []string{"service web"}, testAt); err != nil {
		t.Fatal(err)
	}
	for _, level := range levels {
		if a, err := s.Admit(level, dir, KindCompose, digestA, []string{"service web"}); err != nil || a.Refused != nil || a.Told != "" {
			t.Errorf("%s: %+v, %v", level, a, err)
		}
	}
}

// A3 (balanced): a change within the approved reach is admitted and told; a change that widens
// it is refused naming what widens and the approve verb, with no word of a terminal.
func TestAdmitBalancedRefusesOnlyWidening(t *testing.T) {
	s, dir := store(t), checkout(t)
	if err := s.Record(dir, KindMounts, digestA, []string{"rw /srv", "ro /data"}, testAt); err != nil {
		t.Fatal(err)
	}
	a, err := s.Admit(LevelBalanced, dir, KindMounts, digestB, []string{"ro /srv/sub", "ro /data"})
	if err != nil || a.Refused != nil || a.Told == "" {
		t.Fatalf("narrowed: %+v, %v", a, err)
	}
	a, err = s.Admit(LevelBalanced, dir, KindMounts, digestC, []string{"rw /data"})
	if err != nil || a.Refused == nil || !slices.Equal(a.Widens, []string{"rw /data"}) {
		t.Fatalf("widened: %+v, %v", a, err)
	}
	msg := a.Refused.Error()
	for _, want := range []string{"rw /data", "ccy-teams approve mounts " + dir, "coordinator"} {
		if !strings.Contains(msg, want) {
			t.Errorf("refusal %q lacks %q", msg, want)
		}
	}
	if strings.Contains(msg, "terminal") {
		t.Errorf("a balanced refusal asks for a terminal: %q", msg)
	}
}

// A4 (max): any content not approved is refused, narrowing too, and the refusal names a terminal.
func TestAdmitMaxRefusesAnyChange(t *testing.T) {
	s, dir := store(t), checkout(t)
	if err := s.Record(dir, KindMounts, digestA, []string{"rw /srv"}, testAt); err != nil {
		t.Fatal(err)
	}
	a, err := s.Admit(LevelMax, dir, KindMounts, digestB, []string{"ro /srv"})
	if err != nil || a.Refused == nil || !strings.Contains(a.Refused.Error(), "at a terminal") || !strings.Contains(a.Refused.Error(), "changed since") {
		t.Fatalf("max narrowed: %+v, %v", a, err)
	}
}

// A5: the reach recorded is held to its digest: a reach file of other content counts as none,
// so everything widens; one that is not a reach file is an error.
func TestReachIsHeldToItsDigest(t *testing.T) {
	s, dir := store(t), checkout(t)
	if err := s.Record(dir, KindMounts, digestA, []string{"rw /srv"}, testAt); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.path(dir, KindMounts)+reachSuffix, []byte(reachHeader+"\nsha256="+digestB+"\nrw /srv\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if a, err := s.Admit(LevelBalanced, dir, KindMounts, digestC, []string{"ro /srv"}); err != nil || a.Refused == nil {
		t.Fatalf("a reach of other content was used: %+v, %v", a, err)
	}
	if err := os.WriteFile(s.path(dir, KindMounts)+reachSuffix, []byte("garbage\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Admit(LevelBalanced, dir, KindMounts, digestC, nil); err == nil {
		t.Fatal("a malformed reach file passed")
	}
}

// A6: widening of mounts is by source path and option (a narrower path or ro is covered); of the
// other kinds, any line not approved.
func TestWidening(t *testing.T) {
	approved := []string{"rw /a", "ro /b"}
	for _, tc := range []struct {
		now  []string
		want []string
	}{
		{[]string{"ro /a/x", "rw /a", "ro /b/y"}, nil},
		{[]string{"rw /b"}, []string{"rw /b"}},
		{[]string{"ro /ab"}, []string{"ro /ab"}},
		{[]string{"ro /"}, []string{"ro /"}},
	} {
		if got := Widening(KindMounts, tc.now, approved); !slices.Equal(got, tc.want) {
			t.Errorf("Widening(%q) = %q, want %q", tc.now, got, tc.want)
		}
	}
	if got := Widening(KindLastLaunch, []string{"network x", "SSH key k"}, []string{"SSH key k"}); !slices.Equal(got, []string{"network x"}) {
		t.Errorf("last-launch widening = %q", got)
	}
}

// A7: the last-launch reach is the keys forwarded, the network joined and the team seats and
// roles; the token and the bookkeeping keys are not reach.
func TestLastLaunchReach(t *testing.T) {
	got := LastLaunchReach([]Setting{
		{"LAST_TOKEN", "work"},
		{"LAST_SSH_KEYS", "/k/one /k/two"},
		{"LAST_NETWORK", "net"},
		{"LAST_TEAMS", "a@t, b@t"},
		{"LAST_TEAM_ROLES", "coordinator"},
		{"LAST_LAUNCH_DATE", "x"},
	})
	want := []string{"SSH key /k/one", "SSH key /k/two", "network net", "team seat a@t", "team seat b@t", "team role coordinator"}
	if !slices.Equal(got, want) {
		t.Fatalf("LastLaunchReach = %q", got)
	}
	if got := LastLaunchReach([]Setting{{"LAST_NETWORK", ""}, {"LAST_SSH_KEYS", ""}}); len(got) != 0 {
		t.Fatalf("empty choices reach %q", got)
	}
}

// A8: the compose reach is each service and what of it reaches past its container (binds,
// ports, privileges, the host's namespaces, devices, networks), item by item; what does not
// (the image, the command, the environment) is not reach.
func TestComposeReach(t *testing.T) {
	files := []PinnedFile{{Name: "compose.yml", Compose: true, Content: []byte(
		"services:\n  web:\n    image: nginx\n    command: [x]\n    environment: {A: b}\n    ports: [\"8080:80\"]\n    volumes: [\"/srv:/s:ro\", \"data:/d\"]\n    privileged: true\n    build: {context: ., ssh: [default]}\n" +
			"volumes:\n  data: {}\n")}, {Name: ".env", Content: []byte("A=1\n")}}
	got := ComposeReach(files)
	for _, want := range []string{
		"service web", `service web ports "8080:80"`, `service web volumes "/srv:/s:ro"`, `service web volumes "data:/d"`,
		"service web privileged true", `service web build.ssh "default"`, "volume data {}",
	} {
		if !slices.Contains(got, want) {
			t.Errorf("ComposeReach lacks %q: %q", want, got)
		}
	}
	for _, line := range got {
		if strings.Contains(line, "nginx") || strings.Contains(line, "command") || strings.Contains(line, "environment") {
			t.Errorf("not reach: %q", line)
		}
	}
	narrowed := ComposeReach([]PinnedFile{{Name: "compose.yml", Compose: true, Content: []byte("services:\n  web:\n    image: nginx:2\n    ports: [\"8080:80\"]\n")}})
	if w := Widening(KindCompose, narrowed, got); len(w) != 0 {
		t.Errorf("a narrowed compose widens: %q", w)
	}
	bad := ComposeReach([]PinnedFile{{Name: "compose.yml", Compose: true, Content: []byte("services: [\n")}})
	if len(bad) != 1 || !strings.HasPrefix(bad[0], "compose.yml cannot be judged") {
		t.Errorf("an unreadable file's reach = %q", bad)
	}
}
