package lightning

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/bus/pycompat"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/bus/seat"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/matrixclients"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/declare"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/unitfiles"
)

// The v2 path (Plan 00282 Task 1.2): the command teamchat-lightning, run by the teamchat
// Lightning play. Its names are all formed from paths.Product, so none starts with v1's family and
// the v1 removal's globs never match one. Its list on stdin is a teamchat_element_teams entry's
// own keys, client, lightning_diagnostics, lightning_look_from, lightning_tripwire (as v1's,
// L20) and team; a team's url and server
// name are its approved record's, never declared, and the CA is the play's. Its user check is v2's
// recorded consent, which v1's refusal of pingbus bundles does not replace on the v1 path.
const (
	// CommandName is the v2 command's name and the file the play installs it as.
	CommandName = unitfiles.LightningCommand
	// UnitWatch is the diagnostics watchdog's user unit (L17); its text is unitfiles'.
	UnitWatch = unitfiles.LightningWatchUnit
	// UnitCapped is the template unit that says an instance was stopped at its memory cap.
	UnitCapped = unitfiles.LightningCappedUnit
	// CapDropIn is the drop-in of Lightning's Flatpak scopes that holds the memory cap.
	CapDropIn = "teamchat-memory-cap.conf"
)

// V2Env is what the v2 path reads beyond the list: the approved record of a team and the consent.
type V2Env struct {
	// ApprovedURL is the url of team's approved record, with whether the team has one.
	ApprovedURL func(team string) (url string, approved bool, err error)
	// Consented is nil when home holds the user's valid recorded consent (element.Consented).
	Consented func(home string, uid int) error
}

// LauncherV2 is a team's Lightning launcher under a home on the v2 path.
func LauncherV2(home, team string) string { return launcherIn(home, paths.Product, team) }

// FileApprovedURL reads a team's approved record from its file: its url, or none for a team
// never approved; a team name that is not a team's is an error.
func FileApprovedURL(file func(paths.TeamID) string) func(string) (string, bool, error) {
	return func(team string) (string, bool, error) {
		id, err := paths.ParseTeamID(team)
		if err != nil {
			return "", false, err
		}
		approved, err := declare.FileApprovals{Path: file, GID: -1}.Load(id)
		if err != nil || approved == nil {
			return "", false, err
		}
		return approved.URL, true, nil
	}
}

// unit is the v2 verb `unit <name>`: the text of a user unit the play places, as unitfiles makes
// it, on stdout. It touches no home and reads no list.
func (a App) unit() term.ExitCode {
	if len(a.Args) != 2 {
		return a.fail(term.ExitUsage, a.usage())
	}
	f, ok := unitfiles.LookupUserUnit(a.Args[1])
	if !ok {
		return a.fail(term.ExitUsage, "unit: no user unit named "+a.Args[1])
	}
	if err := writeAll(a.Stdout, f.Text); err != nil {
		return a.fail(term.ExitFailure, "writing the unit: "+err.Error())
	}
	return term.ExitOK
}

// v2Verb runs a verb only the v2 path has (unit, close, reopen); ok is false for any other verb
// or on the v1 path.
func (a App) v2Verb(verb string) (term.ExitCode, bool) {
	if a.V2 == nil {
		return 0, false
	}
	switch verb {
	case verbUnit:
		return a.unit(), true
	case verbClose, verbReopen, verbRestart, verbSkew:
		return a.restart(verb), true
	}
	return 0, false
}

// verbUnit is the v2 verb `unit <name>`.
const verbUnit = "unit"

// V2HelpVerbs is each verb teamchat-lightning takes: HelpVerbs, unit, close, reopen, restart and skew.
func V2HelpVerbs() [][]string {
	return append(HelpVerbs(), []string{verbUnit}, []string{verbClose}, []string{verbReopen},
		[]string{verbRestart}, []string{verbSkew})
}

func (a App) usage() string {
	if a.V2 != nil {
		return strings.ReplaceAll(usage, v1Family+"-lightning", CommandName) + "; or " + CommandName + " " + verbUnit + " <name>" +
			"; or " + CommandName + " " + verbClose + "|" + verbReopen + "|" + verbRestart + " --record <absolute file>" +
			"; " + verbReopen + " also takes " + flagCommit + " <repository commit>, " + verbRestart + " needs it" +
			"; or " + CommandName + " " + verbSkew + " " + flagCommit + " <repository commit>"
	}
	return usage
}

func (a App) prefix() string {
	if a.V2 != nil {
		return CommandName + ": "
	}
	return prefix
}

// otherFamily is the launcher family of the path this tree is not: v2's for v1, v1's for v2.
func (t tree) otherFamily() string {
	if t.ownFamily() == v1Family {
		return paths.Product
	}
	return v1Family
}

func (a App) family() string {
	if a.V2 != nil {
		return paths.Product
	}
	return ""
}

// entries is the stdin list, on the path the App is.
func (a App) entries(text string) ([]entry, error) {
	if a.V2 == nil {
		return parseEntries(text)
	}
	return a.parseV2(text)
}

// checkUser is v1's refusal of a user holding pingbus bundles, or v2's recorded consent.
func (a App) checkUser(list matrixclients.List, home string) error {
	if a.V2 == nil {
		return checkUser(list, home, a.UID)
	}
	if err := a.V2.Consented(home, a.UID); err != nil {
		return refuse("%s", err.Error())
	}
	return nil
}

var v2Keys = []string{keyClient, keyDiagnostics, keyLookFrom, keyTripwire, keyTeam}

// parseV2 reads the list as teamchat_element_teams entries, resolving each Lightning team's url
// from its approved record.
func (a App) parseV2(text string) ([]entry, error) {
	v, err := pycompat.Loads(text, pycompat.LoadOptions{NoDuplicateKeys: true})
	if err != nil {
		return nil, refuse("the team list: not valid JSON (%v)", err)
	}
	items, ok := v.(pycompat.List)
	if !ok {
		return nil, refuse("the team list: must be a JSON array")
	}
	entries := make([]entry, 0, len(items))
	for i, item := range items {
		e, err := a.parseV2Entry(i+1, item)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(entries, func(seen entry) bool { return seen.team == e.team }) {
			return nil, refuse("the team list: a team is listed more than once")
		}
		entries = append(entries, e)
	}
	return entries, checkLookSources(entries)
}

func (a App) parseV2Entry(position int, v pycompat.Value) (entry, error) {
	d, ok := v.(*pycompat.Dict)
	if !ok {
		return entry{}, refuse("entry %d: must be an object", position)
	}
	for _, key := range d.Keys() {
		if !slices.Contains(v2Keys, key) {
			return entry{}, refuse("entry %d: the only keys are %s", position, strings.Join(v2Keys, ", "))
		}
	}
	if !has(d, keyTeam) {
		return entry{}, refuse("entry %d: %s is required", position, keyTeam)
	}
	team, ok := text(d, keyTeam)
	if !ok || !teamName.MatchString(team) {
		return entry{}, refuse("entry %d: team must match %s", position, teamPattern)
	}
	refuseKey := func(key, why string) error { return refuse("team %s: %s %s", team, key, why) }
	client, why := checkClient(d)
	if why != "" {
		return entry{}, refuseKey(keyClient, why)
	}
	diagnostics, why := checkDiagnostics(d, client)
	if why != "" {
		return entry{}, refuseKey(keyDiagnostics, why)
	}
	lookFrom, why := checkLookFrom(d, team, client)
	if why != "" {
		return entry{}, refuseKey(keyLookFrom, why)
	}
	tripwire, why := checkTripwire(d, diagnostics)
	if why != "" {
		return entry{}, refuseKey(keyTripwire, why)
	}
	e := entry{team: team, client: client, diagnostics: diagnostics, lookFrom: lookFrom, tripwire: tripwire}
	if client != clientLightning {
		return e, nil
	}
	url, err := a.approvedURL(team, refuseKey)
	if err != nil {
		return entry{}, err
	}
	e.baseURL = url
	return e, nil
}

// checkRecordedURLs refuses, before anything is written, an instance that already exists with a
// homeserver other than its team's approved one. v1 and v2 share a team's instance folder, and a
// settings file is never rewritten (it holds the signed-in session), so a team carried over from
// v1 would otherwise open v1's homeserver from the v2 launcher.
func (t tree) checkRecordedURLs(entries []entry) error {
	for _, e := range entries {
		if e.client != clientLightning {
			continue
		}
		text, found, err := readSettings(filepath.Join(t.team(e.team), settingsIn))
		if err != nil {
			return err
		}
		if recorded, ok := recordedURL(text); found && recorded != e.baseURL {
			if !ok {
				recorded = "(none)"
			}
			return refuse("team %s: its Lightning instance already records the homeserver %s, but the approved "+
				"record's is %s; the instance (and its signed-in session) is left as it is. Remove the team's "+
				"instance folder %s to start it afresh on the approved homeserver, or approve the url it records",
				e.team, recorded, e.baseURL, t.team(e.team))
		}
	}
	return nil
}

// recordedURL is the url= line of a settings file's [homeserver] group.
func recordedURL(text string) (string, bool) {
	inGroup := false
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			inGroup = line == "[homeserver]"
			continue
		}
		if value, ok := strings.CutPrefix(line, "url="); ok && inGroup {
			return strings.TrimSpace(value), true
		}
	}
	return "", false
}

// approvedURL is a Lightning team's url from its approved record, held to the rules a v1
// base_url was.
func (a App) approvedURL(team string, refuseKey func(key, why string) error) (string, error) {
	url, approved, err := a.V2.ApprovedURL(team)
	if err != nil {
		return "", err
	}
	if !approved {
		return "", refuse("team %s: it has no approved record, so its homeserver's url is not known; "+
			"run the teamchat play and approve the team first", team)
	}
	if err := seat.CheckBaseURL(pycompat.Str(url), seat.IPHost(url), refuseKey); err != nil {
		if isRefusal(err) {
			return "", err
		}
		return "", refuseKey(keyBaseURL, "is not a URL")
	}
	return url, nil
}
