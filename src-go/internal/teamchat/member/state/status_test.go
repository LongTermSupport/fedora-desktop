package state

import (
	"strings"
	"testing"
)

const (
	statusTeam = `{"team":"alpha","role":"coordinator","duty":"coordinator","down":false,"failed":null,"delivery":"socket","live":true,"pending":0,"missing":0,` +
		`"member":"repo.1","handle":"repo.1+site.podman","colour":"#2dd4bf","stalled":false}`
	statusDoc = `{"v":1,"run":"` + sampleRun + `","written_ms":1760000000000,"desired":"applied","unusable_hook_stdin":0,` +
		`"unusable_hook_last":null,"teams":[` + statusTeam + `]}`
	statusHookLast = `"unusable_hook_stdin":3,"unusable_hook_last":{"event":"Stop","reason":"size","bytes":1048577}`
)

// unusable_hook_last is null exactly when unusable_hook_stdin is 0, and holds one of the four
// events, the three reasons and a size the hook can read.
func TestStatusHookLast(t *testing.T) {
	last := edit(t, statusDoc, `"unusable_hook_stdin":0,"unusable_hook_last":null`, statusHookLast)
	accepts(t, DecodeStatus, last, edit(t, last, `"Stop"`, `"SessionStart"`), edit(t, last, `"bytes":1048577`, `"bytes":0`))
	s, err := DecodeStatus([]byte(last))
	if err != nil || s.UnusableHookLast == nil || *s.UnusableHookLast != (UnusableHook{Event: HookStop, Reason: UnusableSize, Bytes: MaxHookStdin + 1}) {
		t.Fatalf("unusable_hook_last = %+v, %v", s.UnusableHookLast, err)
	}
	refusesAll(t, statusFile, last, DecodeStatus, []refusal{
		{`"Stop"`, `"SECRET"`, CodeSchema},
		{`"reason":"size"`, `"reason":"SECRET"`, CodeSchema},
		{`"bytes":1048577`, `"bytes":1048578`, CodeSchema},
		{`"bytes":1048577`, `"bytes":-1`, CodeSchema},
		{`"unusable_hook_stdin":3`, `"unusable_hook_stdin":0`, CodeSchema},
	})
	refusesAll(t, statusFile, statusDoc, DecodeStatus, []refusal{
		{`"unusable_hook_stdin":0`, `"unusable_hook_stdin":1`, CodeSchema},
		{`"unusable_hook_last":null,`, ``, CodeSchema},
	})
}

func TestDecodeStatus(t *testing.T) {
	none := edit(t, statusDoc, `[`+statusTeam+`]`, `[]`)
	accepts(t, DecodeStatus, statusDoc, none,
		edit(t, statusDoc, `"role":"coordinator"`, `"role":null`),
		edit(t, statusDoc, `"duty":"coordinator"`, `"duty":null`),
		edit(t, statusDoc, `"handle":"repo.1+site.podman"`, `"handle":null`),
		edit(t, statusDoc, `"duty":"coordinator"`, `"duty":"worker"`),
		edit(t, statusDoc, `"duty":"coordinator"`, `"duty":"host"`),
		edit(t, edit(t, statusDoc, `"down":false`, `"down":true`), `"desired":"applied"`, `"desired":"refused"`),
		edit(t, statusDoc, `"teams":[`, `"teams":[`+strings.ReplaceAll(statusTeam, "alpha", "beta")+`,`),
		edit(t, statusDoc, `"member":"repo.1"`, `"member":null`),
		edit(t, statusDoc, `"member":"repo.1","handle":"repo.1+site.podman"`, `"member":"my_repo-x.bob","handle":"my_repo-x.bob+site.podman"`),
		edit(t, statusDoc, `"member":"repo.1"`, `"member":null`),
		edit(t, statusDoc, `"stalled":false`, `"stalled":true`),
		edit(t, edit(t, statusDoc, `"live":true`, `"live":false`), `"delivery":"socket"`, `"delivery":"wait"`))
	for _, why := range []string{FailedUnauthorized, FailedForbidden, FailedTrust, FailedBundle} {
		accepts(t, DecodeStatus, edit(t, statusDoc, `"failed":null`, `"failed":"`+why+`"`))
	}
	s, err := DecodeStatus([]byte(statusDoc))
	if err != nil || len(s.Teams) != 1 || *s.Teams[0].Role != "coordinator" || *s.Teams[0].Duty != "coordinator" || *s.Teams[0].Member != "repo.1" ||
		*s.Teams[0].Handle != "repo.1+site.podman" ||
		s.Teams[0].Colour != "#2dd4bf" || s.Teams[0].Stalled {
		t.Fatalf("DecodeStatus = %+v, %v", s, err)
	}
	strictRefusals(t, statusFile, statusDoc, "pending", MaxStatus, DecodeStatus)
	refusesAll(t, statusFile, statusDoc, DecodeStatus, []refusal{
		{`"written_ms":1760000000000`, `"written_ms":-424242`, CodeSchema},
		{`"desired":"applied"`, `"desired":"SECRET"`, CodeSchema},
		{`"unusable_hook_stdin":0`, `"unusable_hook_stdin":-1`, CodeSchema},
		{`[` + statusTeam + `]`, `null`, CodeSchema},
		{`"teams":[`, `"teams":[` + statusTeam + `,`, CodeSchema},
		{`"team":"alpha"`, `"team":"SECRET"`, CodeSchema},
		{`"role":"coordinator"`, `"role":"SECRET"`, CodeSchema},
		{`"duty":"coordinator"`, `"duty":"reviewer"`, CodeSchema},
		{`"duty":"coordinator"`, `"duty":""`, CodeSchema},
		{`,"duty":"coordinator"`, ``, CodeSchema},
		{`"down":false`, `"down":null`, CodeSchema},
		{`"failed":null`, `"failed":"SECRET"`, CodeSchema},
		{`"delivery":"socket"`, `"delivery":"SECRET"`, CodeSchema},
		{`"delivery":"socket"`, `"delivery":"wait"`, CodeSchema},
		{`"live":true`, `"live":null`, CodeSchema},
		{`"live":true,`, ``, CodeSchema},
		{`"pending":0`, `"pending":-1`, CodeSchema},
		{`"pending":0`, `"pending":2049`, CodeSchema},
		{`"missing":0`, `"missing":-1`, CodeSchema},
		{`"missing":0`, `"missing":17`, CodeSchema},
		{`"member":"repo.1"`, `"member":"repo.1+site.podman"`, CodeSchema},
		{`"member":"repo.1"`, `"member":"Repo.1"`, CodeSchema},
		{`"member":"repo.1"`, `"member":"SECRET"`, CodeSchema},
		{`"handle":"repo.1+site.podman"`, `"handle":"repo.1"`, CodeSchema},
		{`"handle":"repo.1+site.podman"`, `"handle":"repo.2+site.podman"`, CodeSchema},
		{`,"handle":"repo.1+site.podman"`, ``, CodeSchema},
		{`"member":"repo.1"`, `"member":""`, CodeSchema},
		{`"colour":"#2dd4bf"`, `"colour":"#2DD4BF"`, CodeSchema},
		{`"colour":"#2dd4bf"`, `"colour":"teal"`, CodeSchema},
		{`"colour":"#2dd4bf"`, `"colour":""`, CodeSchema},
		{`"colour":"#2dd4bf"`, `"colour":null`, CodeSchema},
		{`"stalled":false`, `"stalled":null`, CodeSchema},
		{`[` + statusTeam + `]`, `[` + teamsJSON(maxTeams+1, strings.ReplaceAll(statusTeam, "alpha", "%s")) + `]`, CodeSchema},
	})
}

// TestStatusCap holds the largest status.json within its cap: every team at the longest id and
// the widest values, the longest member name among them.
func TestStatusCap(t *testing.T) {
	team := `{"team":"%s","role":"coordinator","duty":"coordinator","down":false,"failed":"unauthorized","delivery":"socket","live":true,"pending":2048,"missing":16,` +
		`"member":"` + strings.Repeat("r", 48) + `.` + strings.Repeat("s", 12) + `","handle":"` + strings.Repeat("r", 48) + `.` +
		strings.Repeat("s", 12) + `+` + strings.Repeat("t", 63) + `.podman","colour":"#2dd4bf","stalled":true}`
	doc := edit(t, statusDoc, `[`+statusTeam+`]`, `[`+teamsJSON(maxTeams, team)+`]`)
	doc = edit(t, doc, `"unusable_hook_stdin":0,"unusable_hook_last":null`,
		`"unusable_hook_stdin":9007199254740991,"unusable_hook_last":{"event":"UserPromptSubmit","reason":"utf8","bytes":1048577}`)
	if len(doc) > MaxStatus/2 {
		t.Fatalf("the largest status.json is %d bytes", len(doc))
	}
	accepts(t, DecodeStatus, doc)
}

func TestStatusRoundTrip(t *testing.T) {
	s, err := DecodeStatus([]byte(statusDoc))
	check(t, err)
	roundTrips(t, s, MaxStatus, DecodeStatus)
}
