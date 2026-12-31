// Package declare is the host's reader of the v2 declarations (Plan 00209,
// DESIGN-v2-C-host.md 3.8; SPEC-n2b.md DR1-DR8 and AG1-AG7): the types `declare check`,
// `team apply` and `team approve` share, their strict JSON reader, the canonical `team.json`,
// and the approval gate of DC18 over a team's security fields (`approved.json`, the comparison
// and the approve logic). It reads JSON only: the host_vars YAML reader is
// declare/hostvars, which `teamchat-admin` never imports (DC17).
//
// A handle's site is declared and read from nothing else (SPEC-cross-network X25): the machine's
// teamchat_site (default local), which an LXC entry that names none takes, or the entry's own
// site. No code reads a hostname into a handle, and machinehost.go is the one file of teamchat
// that reads the machine's hostname at all (project_hostname_read, X27), so that CheckSites can
// refuse a declared site that spells it, a dot-label of it or a DNS label of a team's url host
// (X26). That refusal is best effort: a machine is known by names the code cannot see.
//
// A handle that already embeds a hostname is a permanent identity (X28): nothing here renames
// it, and CheckSites judges a site declared from now on. The owner retires and reissues such a
// handle if it is wanted gone.
//
// This package is teamchat's published API (Plan 00270 Task 1.3): another repository's code
// imports it, so a change to its exported names is a change to teamchat's API, made with its
// callers.
package declare

import (
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/LongTermSupport/lts-agentic-teamchat/duty"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
	"github.com/LongTermSupport/lts-agentic-teamchat/tripwire"
)

// maxInput is the largest declaration read (DR2).
const maxInput = 1 << 20

// State is a team's or an LXC member's declared state.
type State string

// The declared states.
const (
	StatePresent State = "present"
	StateAbsent  State = "absent"
)

// The declaration's own keys (C 3.8). The top-level keys are paths' host_vars names.
const (
	keyTeam, keyName, keyState, keyPurge       = "team", "name", "state", "purge"
	keyPort, keyServerName, keyDescription     = "port", "server_name", "description"
	keyNetworks, keyURL                        = "networks", "url"
	keyHumans, keyCoordinator, keyTrust        = "humans", "coordinator", "trust"
	keyContainer, keyUser, keyCheckout         = "container", "user", "checkout"
	keySite, keySeat, keyHumanText, keyService = "site", "seat", "human_text", "service"
	keyLXCMembers, keyAddress, keyVersion      = "lxc_members", "address", "v"
	keyColour, keyCarriedFrom                  = "colour", "carried_from"
	keyClient                                  = "client"
	keyLightningDiagnostics                    = "lightning_diagnostics"
	keyLightningLookFrom                       = "lightning_look_from"
	keyLightningTripwire                       = "lightning_tripwire"
	keyConnectionsPerSource                    = "connections_per_source"
	keyServedBy                                = "served_by"
)

// DrillPrefix starts every restore drill scratch team's id (issue #324). No team in host_vars may
// use it, so a real team never collides with a drill's, and the drill's clean-up, which removes
// only a marked team of this prefix, can never reach a declared one. The drill's own input and
// its team.json carry it, so only the declaration refuses it.
const DrillPrefix = "rd-"

// maxRoute is the longest served_by (SPEC-seat-add S9).
const maxRoute = 64

// HostVarSite is the machine's site, the host_vars key beside paths' HostVar names (paths is
// another slice's file; the name moves there with them).
const HostVarSite = "teamchat_site"

// Declaration is the v2 keys of host_vars.
type Declaration struct {
	// Address is teamchat_address, empty when undeclared.
	Address string
	// Site is teamchat_site, empty when undeclared (a handle is then made with the default,
	// local): the one site of a machine's members, which an LXC entry that names none takes.
	// It is the only source of a handle's site besides an entry's own (SPEC-cross-network X25).
	Site string
	// Teams are the teams this machine installs (or removes): never one served elsewhere.
	Teams []Team
	// Served are the teams declared served on another machine (served_by, Plan 00269 D2): this
	// machine installs nothing for them, no Element entry may name one, and an LXC entry that does
	// is a Remote member.
	Served  []ServedTeam
	LXC     []LXCMember
	Element []ElementTeam
}

// Team is one teamchat_teams entry, its defaults filled. An absent team holds only what it
// declared.
type Team struct {
	ID          paths.TeamID
	State       State
	Purge       bool
	Name        string
	Port        int
	ServerName  string
	Description string
	// Networks are the CIDRs the team's members may connect from (SPEC-cross-network X1), in
	// canonical masked form. The addresses the homeserver listens on are derived from them at
	// apply time and are not declared.
	Networks []string
	// URL is the members' base URL: the declared one, or https://<address>:<port> (DR3, X12).
	URL         string
	Humans      []string
	Coordinator string
	// Standbys are the seats that stand in for the coordinator (Plan 00002 Task 1.1): none, or one
	// entry, never the coordinator itself.
	Standbys []string
	// Comms is the mail channel's three accounts (Plan 00024 Task 1.8), the zero value when the
	// team declares none.
	Comms proto.Comms
	// Duties are the declared duty overrides by member handle, nil when the team declares none
	// (PROPOSAL-seat-kinds.md); DutyOf is a member's duty.
	Duties map[string]duty.Duty
	// Policy is the declared policy (Plan 00003), the zero value when the team declares none.
	Policy Policy
	// Models are the model and effort each seat declares it runs, by member handle, nil when the
	// team declares none (Plan 00003 Task 2.1).
	Models map[string]SeatModel
	// Nicknames are the short labels a person reads in place of a seat's handle, by member handle,
	// nil when the team declares none (Plan 00023). A label is never an address.
	Nicknames map[string]string
	// ReceiptSenders are, by member handle, the localpart of the account whose restart receipt
	// counts for that seat (Plan 00013 D5), nil when the team declares none.
	ReceiptSenders map[string]string
	Trust          proto.Forge
	// Colour is the colour override as stored hex (n3e-D4), empty when the team declares none.
	Colour string
	// ConnectionsPerSource is the most connections the team's terminator lets one source
	// address hold (1 to paths.MaxConnectionsPerSource, its default for a present team).
	ConnectionsPerSource int
	// CarriedFrom is free text naming where the team was carried from, empty when it declares
	// none. Only its presence has effect: a first `team apply` of a marked team is refused until
	// `team import` has placed it (SPEC-carry SG6).
	CarriedFrom string
}

// ServedTeam is a teamchat_teams entry with served_by: a team whose homeserver runs on another
// machine, reached over Route, an entry of the owner's ssh configuration (SPEC-seat-add S9). Its
// State absent says it was removed.
type ServedTeam struct {
	ID    paths.TeamID
	State State
	Route string
	// Coordinator and Duties are the team's, as a local entry declares them, so a seat of it
	// here keeps the duty its own machine gave it; empty and nil when the entry declares none.
	Coordinator string
	Duties      map[string]duty.Duty
}

// LXCMember is one teamchat_lxc_members entry.
type LXCMember struct {
	Team      paths.TeamID
	Container string
	User      paths.GuestUser
	Checkout  string
	Site      string
	Seat      int
	HumanText bool
	Service   bool
	State     State
	// Remote is a member of a team served on another machine (served_by): the seat is adopted
	// from its own record, never enrolled on a roster this machine does not run (issue 70).
	Remote bool
	// FreshIfNoConversation lets the seat start without a conversation to resume (Plan 00013 D4).
	FreshIfNoConversation bool
}

// The Matrix clients a team may open in; an entry naming none is an Element team.
const (
	ClientElement   = "element"
	ClientLightning = "lightning"
)

// ElementTeam is one teamchat_element_teams entry: the team and, optionally, the client it opens
// in and its Lightning settings, under the names the v1 list used. The homeserver's url and
// server name are never declared: they are the team's approved record's.
type ElementTeam struct {
	Team                 paths.TeamID
	Client               string // ClientElement or ClientLightning
	LightningDiagnostics bool
	LightningLookFrom    string // another team listed for Lightning; "" when none
	// LightningTripwire is the entry's lightning_tripwire (Plan 00268 Task 1.8); nil when it
	// names none, which leaves the play's default.
	LightningTripwire *ElementTripwire
}

// ElementTripwire is a Lightning team's memory tripwire as declared: Off for false (no tripwire,
// whatever the play's default), else its trip line and limit, each a whole number of M or G,
// the limit at least tripwire.MinMargin above the line.
type ElementTripwire struct {
	Off       bool
	Trip, Max string
}

// Decode reads a declaration strictly (DR1-DR6).
func Decode(raw []byte) (Declaration, error) {
	v, err := parse(raw)
	if err != nil {
		return Declaration{}, err
	}
	return FromValue(v)
}

// parse is proto's strict JSON, capped at maxInput.
func parse(raw []byte) (proto.Value, error) {
	if len(raw) > maxInput {
		return proto.Value{}, fmt.Errorf("declaration: over %d bytes", maxInput)
	}
	v, err := proto.Parse(raw)
	if err != nil {
		return proto.Value{}, fmt.Errorf("declaration: %w", err)
	}
	return v, nil
}

// FromValue reads a declaration from an already parsed value, the YAML reader's way in.
func FromValue(v proto.Value) (Declaration, error) {
	root := node{v: v}
	f, err := root.object(nil, paths.HostVarAddress, HostVarSite, paths.HostVarTeams, paths.HostVarLXCMembers, paths.HostVarElementTeams)
	if err != nil {
		if root.v.Kind() != proto.KindObject {
			return Declaration{}, &FieldError{Field: "the declaration", Problem: "is not an object"}
		}
		return Declaration{}, err
	}
	var d Declaration
	if f.has(paths.HostVarAddress) {
		if d.Address, err = f.at(paths.HostVarAddress).checked(validAddress, "is not an IP address in canonical form, or is unspecified"); err != nil {
			return Declaration{}, err
		}
	}
	if f.has(HostVarSite) {
		if d.Site, err = f.at(HostVarSite).checked(validSite, "is not a site label in its normal form"); err != nil {
			return Declaration{}, err
		}
	}
	if d.Teams, d.Served, err = readTeams(f, paths.HostVarTeams, d.Address); err != nil {
		return Declaration{}, err
	}
	if d.LXC, err = readLXC(f, paths.HostVarLXCMembers, d.presentTeams(), d.presentServed()); err != nil {
		return Declaration{}, err
	}
	for i := range d.LXC {
		if d.LXC[i].Site == "" {
			d.LXC[i].Site = d.Site
		}
	}
	if d.Element, err = readElement(f, d.presentTeams()); err != nil {
		return Declaration{}, err
	}
	return d, nil
}

func (d Declaration) presentTeams() map[string]bool {
	present := map[string]bool{}
	for _, t := range d.Teams {
		if t.State == StatePresent {
			present[t.ID.String()] = true
		}
	}
	return present
}

// presentServed is the teams declared present and served on another machine (served_by).
func (d Declaration) presentServed() map[string]bool {
	served := map[string]bool{}
	for _, t := range d.Served {
		if t.State == StatePresent {
			served[t.ID.String()] = true
		}
	}
	return served
}

// optList is k's list, empty when k is absent.
func (f fields) optList(k string) ([]node, error) {
	if !f.has(k) {
		return nil, nil
	}
	return f.at(k).list()
}

// readTeams reads the team entries: those installed here, and those served elsewhere.
func readTeams(f fields, key, address string) ([]Team, []ServedTeam, error) {
	items, err := f.optList(key)
	if err != nil {
		return nil, nil, err
	}
	out := make([]Team, 0, len(items))
	var served []ServedTeam
	ids, ports := map[string]bool{}, map[int]bool{}
	for _, item := range items {
		if _, elsewhere := item.v.Get(keyServedBy); elsewhere && item.v.Kind() == proto.KindObject {
			s, err := readServed(item)
			if err != nil {
				return nil, nil, err
			}
			if err := claimID(item, s.ID.String(), ids); err != nil {
				return nil, nil, err
			}
			served = append(served, s)
			continue
		}
		t, err := readTeam(item, address)
		if err != nil {
			return nil, nil, err
		}
		if err := claimID(item, t.ID.String(), ids); err != nil {
			return nil, nil, err
		}
		if t.Port != 0 {
			if ports[t.Port] {
				return nil, nil, item.key(keyPort).fail("is another team's port")
			}
			ports[t.Port] = true
		}
		out = append(out, t)
	}
	return out, served, nil
}

// claimID records a team entry's id in ids, refusing one declared twice or one in the restore
// drill's prefix, which no declared team may use.
func claimID(item node, id string, ids map[string]bool) error {
	if strings.HasPrefix(id, DrillPrefix) {
		return item.key(keyTeam).fail("starts with " + DrillPrefix + ", which only the restore drill's scratch teams use")
	}
	if ids[id] {
		return item.key(keyTeam).fail("is declared twice")
	}
	ids[id] = true
	return nil
}

// readServed reads an entry with served_by: team, state and the route, and the optional
// coordinator and duties its seats' copies carry, as a local entry declares them; nothing else,
// since this machine installs nothing for it (SPEC-seat-add S9).
func readServed(n node) (ServedTeam, error) {
	for _, m := range n.v.Members() {
		if !slices.Contains(servedKeys, m.Key) {
			return ServedTeam{}, n.key(m.Key).fail("is an install field, which a team served elsewhere (served_by) does not take")
		}
	}
	f, err := n.object(servedKeys[:3], keyCoordinator, keyDuties)
	if err != nil {
		return ServedTeam{}, err
	}
	var s ServedTeam
	if s.ID, err = teamID(f.at(keyTeam)); err != nil {
		return ServedTeam{}, err
	}
	if s.State, err = state(f.at(keyState)); err != nil {
		return ServedTeam{}, err
	}
	if s.Route, err = f.at(keyServedBy).checked(ValidRoute, "is not an ssh host alias: 1-64 of [A-Za-z0-9._-], not starting with -"); err != nil {
		return ServedTeam{}, err
	}
	if f.has(keyCoordinator) {
		if s.Coordinator, err = f.at(keyCoordinator).coordinator(); err != nil {
			return ServedTeam{}, err
		}
	}
	if f.has(keyDuties) {
		if s.Duties, err = f.at(keyDuties).duties(); err != nil {
			return ServedTeam{}, err
		}
	}
	if err := checkDuties(s.Coordinator, s.Duties, f); err != nil {
		return ServedTeam{}, err
	}
	return s, nil
}

// servedKeys are the keys an entry with served_by may carry.
var servedKeys = []string{keyTeam, keyState, keyServedBy, keyCoordinator, keyDuties}

// ValidRoute is a served_by value: one ssh host alias token that ssh can never read as an option.
func ValidRoute(s string) bool {
	if s == "" || len(s) > maxRoute || s[0] == '-' {
		return false
	}
	for _, r := range s {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-'
		if !ok {
			return false
		}
	}
	return true
}

var teamOptional = []string{
	keyName, keyPurge, keyPort, keyServerName, keyDescription, keyNetworks, keyURL,
	keyHumans, keyCoordinator, keyStandbys, keyComms, keyDuties, keyPolicy, keyModels, keyNicknames, keyReceiptSenders, keyTrust, keyColour, keyCarriedFrom, keyConnectionsPerSource,
}

// readTeam reads one team entry (DR3).
func readTeam(n node, address string) (Team, error) {
	f, err := n.object([]string{keyTeam, keyState}, teamOptional...)
	if err != nil {
		return Team{}, err
	}
	var t Team
	if t.ID, err = teamID(f.at(keyTeam)); err != nil {
		return Team{}, err
	}
	if t.State, err = state(f.at(keyState)); err != nil {
		return Team{}, err
	}
	if t.Purge, err = f.optBool(keyPurge, false); err != nil {
		return Team{}, err
	}
	if t.Purge && t.State != StateAbsent {
		return Team{}, f.at(keyPurge).fail("is allowed only with state absent")
	}
	if t.State == StatePresent {
		for _, k := range []string{keyPort, keyDescription, keyNetworks, keyHumans, keyTrust} {
			if !f.has(k) {
				return Team{}, f.at(k).fail("is required for a present team")
			}
		}
	}
	if err := readValues(&t, f, address); err != nil {
		return Team{}, err
	}
	return t, nil
}

func teamID(n node) (paths.TeamID, error) {
	s, err := n.str()
	if err != nil {
		return paths.TeamID{}, err
	}
	id, err := paths.ParseTeamID(s)
	if err != nil {
		return paths.TeamID{}, n.fail("is not a valid team id, or is reserved")
	}
	return id, nil
}

func state(n node) (State, error) {
	s, err := n.str()
	if err != nil {
		return "", err
	}
	if State(s) != StatePresent && State(s) != StateAbsent {
		return "", n.fail("is not present or absent")
	}
	return State(s), nil
}

// readValues reads every other key the entry carries, and fills a present team's defaults.
func readValues(t *Team, f fields, address string) error {
	var err error
	readers := []struct {
		key  string
		read func(node) error
	}{
		{keyName, func(n node) error { t.Name, err = n.checked(validDisplayName, "is not a display name"); return err }},
		{keyPort, func(n node) error { t.Port, err = port(n); return err }},
		{keyServerName, func(n node) error {
			t.ServerName, err = n.checked(validServerName, "is not a lower-case DNS name of two labels or more")
			return err
		}},
		{keyDescription, func(n node) error {
			t.Description, err = n.checked(proto.ValidDescription, "is not 1-120 characters, trimmed, free of control characters")
			return err
		}},
		{keyNetworks, func(n node) error { t.Networks, err = n.networks(); return err }},
		{keyURL, func(n node) error { t.URL, err = n.url(); return err }},
		{keyHumans, func(n node) error { t.Humans, err = n.humans(); return err }},
		{keyCoordinator, func(n node) error { t.Coordinator, err = n.coordinator(); return err }},
		{keyStandbys, func(n node) error { t.Standbys, err = n.standbys(); return err }},
		{keyComms, func(n node) error { t.Comms, err = n.comms(); return err }},
		{keyDuties, func(n node) error { t.Duties, err = n.duties(); return err }},
		{keyPolicy, func(n node) error { t.Policy, err = n.policy(t.Humans); return err }},
		{keyModels, func(n node) error { t.Models, err = n.models(); return err }},
		{keyNicknames, func(n node) error { t.Nicknames, err = n.nicknames(); return err }},
		{keyReceiptSenders, func(n node) error { t.ReceiptSenders, err = n.receiptSenders(); return err }},
		{keyTrust, func(n node) error { t.Trust, err = n.trust(); return err }},
		{keyColour, func(n node) error { t.Colour, err = n.colour(); return err }},
		{keyConnectionsPerSource, func(n node) error { t.ConnectionsPerSource, err = connectionsPerSource(n); return err }},
		{keyCarriedFrom, func(n node) error {
			t.CarriedFrom, err = n.checked(proto.ValidDescription, "is not 1-120 characters, trimmed, free of control characters")
			return err
		}},
	}
	for _, r := range readers {
		if f.has(r.key) {
			if err := r.read(f.at(r.key)); err != nil {
				return err
			}
		}
	}
	if err := checkDuties(t.Coordinator, t.Duties, f); err != nil {
		return err
	}
	if err := checkStandbys(t.Coordinator, t.Standbys, t.Duties, f); err != nil {
		return err
	}
	if err := checkComms(t.Comms, t.Coordinator, t.Standbys, t.Duties, f); err != nil {
		return err
	}
	if err := checkModels(*t, f); err != nil {
		return err
	}
	if err := checkReceiptSenders(t.Humans, t.ReceiptSenders, f); err != nil {
		return err
	}
	if t.State != StatePresent {
		return nil
	}
	if t.Name == "" {
		t.Name = t.ID.String()
	}
	if t.ServerName == "" {
		t.ServerName = paths.ServerName(t.ID)
	}
	if t.ConnectionsPerSource == 0 {
		t.ConnectionsPerSource = paths.MaxConnectionsPerSource
	}
	if t.URL == "" {
		if address == "" {
			return f.at(keyURL).fail("is required when teamchat_address is not declared")
		}
		t.URL = defaultURL(address, t.Port)
	}
	if problem := URLProblem(t.URL, t.Port); problem != "" {
		return f.at(keyURL).fail(problem)
	}
	return nil
}

func validDisplayName(s string) bool {
	_, err := paths.ParseDisplayName(s)
	return err == nil
}

// defaultURL is https://<address>:<port>, brackets around an IPv6 address (X12: every member URL
// but a loopback one is https).
func defaultURL(address string, port int) string {
	host := address
	if a, err := netip.ParseAddr(address); err == nil && a.Is6() {
		host = "[" + address + "]"
	}
	return "https://" + host + ":" + strconv.Itoa(port)
}

// connectionsPerSource is a team's per-source cap: 1 to paths.MaxConnectionsPerSource.
func connectionsPerSource(n node) (int, error) {
	i, err := n.integer()
	if err != nil {
		return 0, err
	}
	if i < 1 || i > paths.MaxConnectionsPerSource {
		return 0, n.fail("is not 1-" + strconv.Itoa(paths.MaxConnectionsPerSource))
	}
	return int(i), nil
}

func port(n node) (int, error) {
	i, err := n.integer()
	if err != nil {
		return 0, err
	}
	p, err := paths.ParsePort(int(i))
	if err != nil || int64(p.Int()) != i {
		return 0, n.fail("is not a port, 1-65535")
	}
	return p.Int(), nil
}

var lxcOptional = []string{keySite, keyHumanText, keyService, keyState, keyFreshIfNoConversation}

// keyFreshIfNoConversation marks a seat that may be started fresh when resuming finds nothing
// (Plan 00013 D4); false when absent.
const keyFreshIfNoConversation = "fresh_if_no_conversation"

// readLXC reads the LXC entries (DR4); each names a present team.
func readLXC(f fields, key string, present, served map[string]bool) ([]LXCMember, error) {
	items, err := f.optList(key)
	if err != nil {
		return nil, err
	}
	out := make([]LXCMember, 0, len(items))
	seen := map[string]bool{}
	for _, item := range items {
		m, err := readLXCMember(item, present, served)
		if err != nil {
			return nil, err
		}
		k := m.Team.String() + "\x00" + m.Container + "\x00" + m.Checkout + "\x00" + strconv.Itoa(m.Seat)
		if seen[k] {
			return nil, item.fail("repeats another entry's team, container, checkout and seat")
		}
		seen[k] = true
		out = append(out, m)
	}
	return out, nil
}

func readLXCMember(n node, present, served map[string]bool) (LXCMember, error) {
	f, err := n.object([]string{keyTeam, keyContainer, keyUser, keyCheckout, keySeat}, lxcOptional...)
	if err != nil {
		return LXCMember{}, err
	}
	m := LXCMember{HumanText: true, State: StatePresent}
	if m.Team, err = teamID(f.at(keyTeam)); err != nil {
		return LXCMember{}, err
	}
	m.Remote = !present[m.Team.String()] && served[m.Team.String()]
	if !present[m.Team.String()] && !m.Remote {
		return LXCMember{}, f.at(keyTeam).fail("is not a team declared present")
	}
	if m.Container, err = f.at(keyContainer).checked(validContainer, "is not a container name"); err != nil {
		return LXCMember{}, err
	}
	if m.User, err = guestUser(f.at(keyUser)); err != nil {
		return LXCMember{}, err
	}
	if m.Checkout, err = f.at(keyCheckout).checked(paths.ValidGuestPath, msgCheckout); err != nil {
		return LXCMember{}, err
	}
	if m.Seat, err = f.at(keySeat).seat(); err != nil {
		return LXCMember{}, err
	}
	if err = readLXCOptional(&m, f); err != nil {
		return LXCMember{}, err
	}
	if m.Service && !paths.ValidUnitPath(m.Checkout) {
		return LXCMember{}, f.at(keyCheckout).fail("is not a path a session unit can carry, of [A-Za-z0-9/._-]")
	}
	return m, nil
}

func readLXCOptional(m *LXCMember, f fields) error {
	var err error
	if f.has(keySite) {
		if m.Site, err = f.at(keySite).checked(validSite, "is not a site label in its normal form"); err != nil {
			return err
		}
	}
	if m.HumanText, err = f.optBool(keyHumanText, true); err != nil {
		return err
	}
	if m.Service, err = f.optBool(keyService, false); err != nil {
		return err
	}
	if m.FreshIfNoConversation, err = f.optBool(keyFreshIfNoConversation, false); err != nil {
		return err
	}
	if f.has(keyState) {
		if m.State, err = state(f.at(keyState)); err != nil {
			return err
		}
	}
	return nil
}

func guestUser(n node) (paths.GuestUser, error) {
	s, err := n.str()
	if err != nil {
		return paths.GuestUser{}, err
	}
	u, err := paths.ParseGuestUser(s)
	if err != nil {
		return paths.GuestUser{}, n.fail("is not a user name")
	}
	return u, nil
}

// readElement reads the Element entries (DR5): a present team each, at most once.
func readElement(f fields, present map[string]bool) ([]ElementTeam, error) {
	items, err := f.optList(paths.HostVarElementTeams)
	if err != nil {
		return nil, err
	}
	out := make([]ElementTeam, 0, len(items))
	seen := map[string]bool{}
	for _, item := range items {
		ef, err := item.object([]string{keyTeam}, keyClient, keyLightningDiagnostics, keyLightningLookFrom, keyLightningTripwire)
		if err != nil {
			return nil, err
		}
		id, err := teamID(ef.at(keyTeam))
		if err != nil {
			return nil, err
		}
		switch {
		case !present[id.String()]:
			return nil, ef.at(keyTeam).fail("is not a team declared present")
		case seen[id.String()]:
			return nil, ef.at(keyTeam).fail("has a profile already")
		}
		seen[id.String()] = true
		e, err := elementSettings(ef, id)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, checkLookSources(items, out)
}

// DefaultLightningDiagnostics is what a Lightning team's missing lightning_diagnostics means: on.
// The reader and any play that deploys the declaration take it from here, so one entry has one
// meaning. An Element team has no diagnostics (the key is refused there).
func DefaultLightningDiagnostics() bool { return true }

// elementSettings reads an entry's client and Lightning keys; each Lightning key is only for a
// team whose client is Lightning.
func elementSettings(ef fields, id paths.TeamID) (ElementTeam, error) {
	e := ElementTeam{Team: id, Client: ClientElement}
	client, err := ef.optStr(keyClient, ClientElement)
	if err != nil {
		return e, err
	}
	if client != ClientElement && client != ClientLightning {
		return e, ef.at(keyClient).fail("must be " + ClientElement + " or " + ClientLightning)
	}
	e.Client = client
	if e.LightningDiagnostics, err = ef.optBool(keyLightningDiagnostics, client == ClientLightning && DefaultLightningDiagnostics()); err != nil {
		return e, err
	}
	if e.LightningDiagnostics && client != ClientLightning {
		return e, ef.at(keyLightningDiagnostics).fail("is only for a team whose client is " + ClientLightning)
	}
	if ef.has(keyLightningTripwire) {
		tw, err := elementTripwire(ef, client)
		if err != nil {
			return e, err
		}
		e.LightningTripwire = &tw
	}
	if !ef.has(keyLightningLookFrom) {
		return e, nil
	}
	from, err := teamID(ef.at(keyLightningLookFrom))
	switch {
	case err != nil:
		return e, err
	case client != ClientLightning:
		return e, ef.at(keyLightningLookFrom).fail("is only for a team whose client is " + ClientLightning)
	case from == id:
		return e, ef.at(keyLightningLookFrom).fail("must name another team")
	}
	e.LightningLookFrom = from.String()
	return e, nil
}

// elementTripwire reads an entry's lightning_tripwire, as the v1 path's checkTripwire does, on a
// Lightning team only (the play strips a false only there): false, or, on a team whose
// lightning_diagnostics is not false, an object of exactly trip and max making a
// tripwire.Tripwire (the play turns diagnostics on by default, and the tripwire's watch runs only
// then). The entry names the key.
func elementTripwire(ef fields, client string) (ElementTripwire, error) {
	n := ef.at(keyLightningTripwire)
	if client != ClientLightning {
		return ElementTripwire{}, n.fail("is only for a team whose client is " + ClientLightning)
	}
	if n.v.Kind() == proto.KindBool && !n.v.Bool() {
		return ElementTripwire{Off: true}, nil
	}
	if ef.has(keyLightningDiagnostics) && !ef.at(keyLightningDiagnostics).v.Bool() {
		return ElementTripwire{}, n.fail("is only for a team whose " + keyLightningDiagnostics + " is not false")
	}
	if n.v.Kind() != proto.KindObject {
		return ElementTripwire{}, n.fail("must be false or an object of exactly trip and max")
	}
	tf, err := n.object([]string{"trip", "max"})
	if err != nil {
		return ElementTripwire{}, err
	}
	trip, err := tf.at("trip").str()
	if err != nil {
		return ElementTripwire{}, err
	}
	maxSize, err := tf.at("max").str()
	if err != nil {
		return ElementTripwire{}, err
	}
	if _, err := tripwire.New(trip, maxSize); err != nil {
		return ElementTripwire{}, n.fail(err.Error())
	}
	return ElementTripwire{Trip: trip, Max: maxSize}, nil
}

// checkLookSources holds that each look source is itself listed for Lightning.
func checkLookSources(items []node, entries []ElementTeam) error {
	for i, e := range entries {
		if e.LightningLookFrom == "" {
			continue
		}
		listed := slices.ContainsFunc(entries, func(o ElementTeam) bool {
			return o.Team.String() == e.LightningLookFrom && o.Client == ClientLightning
		})
		if !listed {
			return items[i].key(keyLightningLookFrom).fail("must name a team listed for " + ClientLightning)
		}
	}
	return nil
}
