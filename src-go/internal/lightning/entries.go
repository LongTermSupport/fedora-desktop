package lightning

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/bus/pycompat"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/bus/seat"
	"github.com/LongTermSupport/lts-agentic-teamchat/tripwire"
)

// The clients a team may open in (element.py CLIENTS); an entry without one is an Element team.
const (
	clientElement   = "element"
	clientLightning = "lightning"
)

// entry is one validated team of the list; diagnostics is its lightning_diagnostics (L16),
// lookFrom its lightning_look_from (L18), "" when it names none, and tripwire its
// lightning_tripwire (L20), nil when it has none.
type entry struct {
	team, baseURL, client, lookFrom string
	diagnostics                     bool
	tripwire                        *tripwire.Tripwire
}

// The list's grammar, element.py's and the pingbus rules it calls: protocol.TEAM_NAME_PATTERN,
// teamfile.DNS_LABEL_PATTERN and SERVER_NAME_TLD. A team with no server_name has the default,
// <team>.agent-bus.internal, which the rule always accepts, so it is not built here.
const (
	teamPattern   = `[a-z][a-z0-9-]{0,23}`
	serverNameTLD = "internal"
	serverNameMax = 253
)

var (
	teamName = regexp.MustCompile(`^` + teamPattern + `$`)
	dnsLabel = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
)

// The entry's keys (element.py PROFILE_KEYS).
const (
	keyBaseURL     = "base_url"
	keyCAFile      = "ca_file"
	keyClient      = "client"
	keyDiagnostics = "lightning_diagnostics"
	keyLookFrom    = "lightning_look_from"
	keyTripwire    = "lightning_tripwire"
	keyServerName  = "server_name"
	keyTeam        = "team"
)

// entryKeys are the keys in the order a refusal lists them.
var entryKeys = []string{keyBaseURL, keyCAFile, keyClient, keyDiagnostics, keyLookFrom, keyTripwire, keyServerName, keyTeam}

// parseEntries is element.py parse_profiles over the stdin text (L3).
func parseEntries(text string) ([]entry, error) {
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
		e, err := parseEntry(i+1, item)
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

// checkLookSources holds that each look source is itself listed for Lightning.
func checkLookSources(entries []entry) error {
	for _, e := range entries {
		named := func(other entry) bool { return other.team == e.lookFrom && other.client == clientLightning }
		if e.lookFrom != "" && !slices.ContainsFunc(entries, named) {
			return refuse("team %s: %s must name a team listed for %s", e.team, keyLookFrom, clientLightning)
		}
	}
	return nil
}

// parseEntry is element.py _parse_one, in its order, up to the team's name.
func parseEntry(position int, v pycompat.Value) (entry, error) {
	d, ok := v.(*pycompat.Dict)
	if !ok {
		return entry{}, refuse("entry %d: must be an object", position)
	}
	for _, key := range d.Keys() {
		if !slices.Contains(entryKeys, key) {
			return entry{}, refuse("entry %d: the only keys are %s", position, strings.Join(entryKeys, ", "))
		}
	}
	for _, key := range []string{keyTeam, keyBaseURL} {
		if !has(d, key) {
			return entry{}, refuse("entry %d: %s is required", position, key)
		}
	}
	team, ok := text(d, keyTeam)
	if !ok || !teamName.MatchString(team) {
		return entry{}, refuse("entry %d: team must match %s", position, teamPattern)
	}
	return parseTeam(team, d)
}

// parseTeam is the rest of _parse_one, for an entry whose team is known: each refusal names it.
func parseTeam(team string, d *pycompat.Dict) (entry, error) {
	refuseKey := func(key, why string) error { return refuse("team %s: %s %s", team, key, why) }
	baseURL, isText := text(d, keyBaseURL)
	var hosts []string
	if isText {
		hosts = seat.IPHost(baseURL)
	}
	if err := seat.CheckBaseURL(value(d, keyBaseURL), hosts, refuseKey); err != nil {
		if isRefusal(err) {
			return entry{}, err
		}
		return entry{}, refuseKey(keyBaseURL, "is not a URL")
	}
	if has(d, keyServerName) {
		if why := checkServerName(value(d, keyServerName)); why != "" {
			return entry{}, refuseKey(keyServerName, why)
		}
	}
	if caFile := value(d, keyCAFile); caFile != nil && !isNone(caFile) {
		if why := checkCAFile(caFile, baseURL); why != "" {
			return entry{}, refuseKey(keyCAFile, why)
		}
	}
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
	tw, why := checkTripwire(d, diagnostics)
	if why != "" {
		return entry{}, refuseKey(keyTripwire, why)
	}
	return entry{team: team, baseURL: baseURL, client: client, diagnostics: diagnostics, lookFrom: lookFrom, tripwire: tw}, nil
}

// tripwireKeys are a lightning_tripwire's keys.
var tripwireKeys = []string{"max", "trip"}

// checkTripwire is element.py _check_tripwire: lightning_tripwire, when named, is an object of
// exactly trip and max, each a whole number of M or G, max at least tripwire.MinMargin above
// trip, on a team whose lightning_diagnostics is true (the watch that trips it runs only then,
// and its capture reads that log). It is the tripwire and the refusal, "" when there is none.
func checkTripwire(d *pycompat.Dict, diagnostics bool) (*tripwire.Tripwire, string) {
	found, ok := d.Get(keyTripwire)
	if !ok {
		return nil, ""
	}
	if !diagnostics {
		return nil, "is only for a team whose " + keyDiagnostics + " is true"
	}
	obj, isObject := found.(*pycompat.Dict)
	if !isObject || !slices.Equal(slices.Sorted(slices.Values(obj.Keys())), tripwireKeys) {
		return nil, "must be an object of exactly trip and max"
	}
	trip, tripText := text(obj, "trip")
	maxSize, maxText := text(obj, "max")
	switch {
	case !tripText:
		return nil, "trip must be a whole number of M or G, such as 3G"
	case !maxText:
		return nil, "max must be a whole number of M or G, such as 4G"
	}
	tw, err := tripwire.New(trip, maxSize)
	if err != nil {
		return nil, err.Error()
	}
	return &tw, ""
}

// checkClient is the entry's client, element when it names none, and the refusal, "" when there
// is none.
func checkClient(d *pycompat.Dict) (string, string) {
	if !has(d, keyClient) {
		return clientElement, ""
	}
	named, ok := text(d, keyClient)
	if !ok || (named != clientElement && named != clientLightning) {
		return "", "must be one of " + clientElement + ", " + clientLightning
	}
	return named, ""
}

// checkLookFrom is element.py _check_look_from: lightning_look_from, when named, is another
// team's name, on a lightning team (L18); that the team is listed for lightning is
// parseEntries' check. It is the value and the refusal, "" when there is none.
func checkLookFrom(d *pycompat.Dict, team, client string) (string, string) {
	found, ok := d.Get(keyLookFrom)
	if !ok {
		return "", ""
	}
	from, isText := found.(pycompat.Str)
	switch {
	case !isText || !teamName.MatchString(string(from)):
		return "", "must name a team (" + teamPattern + ")"
	case client != clientLightning:
		return "", "is only for a team whose client is " + clientLightning
	case string(from) == team:
		return "", "must name another team"
	}
	return string(from), ""
}

// teamDefaults is team-defaults.json, the one home of the defaults the plays merge into a
// Lightning team that names neither key and this validator applies to the same team (issue 604).
//
//go:embed team-defaults.json
var teamDefaults []byte

// defaultDiagnostics is the shared default for a Lightning team that names no lightning_diagnostics.
func defaultDiagnostics() (bool, error) {
	var defaults struct {
		Diagnostics *bool `json:"lightning_diagnostics"`
	}
	if err := json.Unmarshal(teamDefaults, &defaults); err != nil {
		return false, fmt.Errorf("team-defaults.json: %w", err)
	}
	if defaults.Diagnostics == nil {
		return false, errors.New("team-defaults.json: no lightning_diagnostics")
	}
	return *defaults.Diagnostics, nil
}

// checkDiagnostics is element.py _check_diagnostics: lightning_diagnostics is true or false, and
// true only for a lightning team; absent, it is the shared default (team-defaults.json) for a
// lightning team and false for an element team. It is the value and the refusal, "" when there is
// none.
func checkDiagnostics(d *pycompat.Dict, client string) (bool, string) {
	found, ok := d.Get(keyDiagnostics)
	if !ok {
		if client != clientLightning {
			return false, ""
		}
		on, err := defaultDiagnostics()
		if err != nil {
			return false, "cannot take its default: " + err.Error()
		}
		return on, ""
	}
	on, isBool := found.(pycompat.Bool)
	switch {
	case !isBool:
		return false, "must be true or false"
	case bool(on) && client != clientLightning:
		return false, "is only for a team whose client is " + clientLightning
	}
	return bool(on), ""
}

// has is whether the entry names key, null included.
func has(d *pycompat.Dict, key string) bool {
	found, ok := d.Get(key)
	return ok && found != nil
}

// value is the entry's key, nil when it names none.
func value(d *pycompat.Dict, key string) pycompat.Value {
	found, ok := d.Get(key)
	if !ok {
		return nil
	}
	return found
}

func text(d *pycompat.Dict, key string) (string, bool) {
	s, ok := value(d, key).(pycompat.Str)
	return string(s), ok
}

func isNone(v pycompat.Value) bool {
	switch v.(type) {
	case pycompat.None:
		return true
	default:
		return false
	}
}

// checkServerName is teamfile.check_server_name: its refusal, "" when there is none.
func checkServerName(v pycompat.Value) string {
	s, ok := v.(pycompat.Str)
	if !ok || len(s) > serverNameMax {
		return fmt.Sprintf("must be a DNS name of at most %d characters", serverNameMax)
	}
	labels := strings.Split(string(s), ".")
	if len(labels) < 2 || slices.ContainsFunc(labels, func(label string) bool { return !dnsLabel.MatchString(label) }) {
		return "must be a lower-case DNS name with at least two labels"
	}
	if labels[len(labels)-1] != serverNameTLD {
		return "must end in ." + serverNameTLD + ", which is never delegated"
	}
	return ""
}

// checkCAFile is element.py _check_ca_file: an absolute, plain path to a file, and only an https
// team has one. It is the refusal, "" when there is none.
func checkCAFile(v pycompat.Value, baseURL string) string {
	if !strings.HasPrefix(strings.ToLower(baseURL), "https:") {
		return "is only for a team whose base_url is https"
	}
	s, ok := v.(pycompat.Str)
	path := string(s)
	if !ok || !strings.HasPrefix(path, "/") || strings.HasSuffix(path, "/") {
		return "must be an absolute path to a file"
	}
	if strings.ContainsAny(path, "\x00\n\r") || slices.Contains(strings.Split(path, "/"), "..") {
		return "must be a plain path, with no parent step or control character"
	}
	return ""
}
