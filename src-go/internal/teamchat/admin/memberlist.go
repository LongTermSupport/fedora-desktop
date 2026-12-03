package admin

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/apply"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// maxRosterFile caps the roster file member list reads, as restore and the seal cap it.
const maxRosterFile = 1 << 20

// memberList is `member list --team T --prefix P` (Plan 00269 D4, SPEC-seat-add S29), which
// member serve's list reaches: each handle under the prefix with its state, as one JSON document
// on stdout. It reads the team's roster file as restore and the seal do (owned by teamchat-ctl,
// checked): no team lock, no child, nothing written. An enrolled handle's enrolled_ms is the
// roster's since_ms: the add's time, or the last park's for a member parked and returned (a
// return and a reissue leave it); any other state's is null. An enrolled handle's last_active_ms
// is its row's in the team's status record, which the health tick writes from its view of each
// member's presence (decision 3.1-a); null with no record, no row or no time there. A record that
// cannot be read is an error, never a null.
func memberList(_ context.Context, e Env, args []string) term.ExitCode {
	team, prefix, err := listFlags(args)
	if err != nil {
		return failWith(e, err)
	}
	sys, code := e.system()
	if code != term.ExitOK {
		return code
	}
	roster, err := readRoster(sys, team)
	if err != nil {
		return failWith(e, err)
	}
	active, err := lastActive(sys, team)
	if err != nil {
		return failWith(e, err)
	}
	var items []proto.Value
	for _, handle := range slices.Sorted(maps.Keys(roster.Members)) {
		h, ok := proto.ParseHandle(handle)
		if !ok || h.IsProbe() || h.Prefix() != prefix {
			continue
		}
		m := roster.Members[handle]
		enrolled, lastSeen := proto.Null(), proto.Null()
		if m.State == apply.MemberEnrolled {
			enrolled = proto.Int(m.SinceMS)
			if at, known := active[handle]; known {
				lastSeen = proto.Int(at)
			}
		}
		items = append(items, proto.Obj(
			proto.M(keyHandle, proto.Str(handle)), proto.M("state", proto.Str(m.State)),
			proto.M("enrolled_ms", enrolled), proto.M("last_active_ms", lastSeen),
		))
	}
	doc := proto.Obj(
		proto.M("v", proto.Int(wireMajor)), proto.M(flagTeam, proto.Str(team.String())),
		proto.M(keyPrefix, proto.Str(prefix.String())), proto.M("members", proto.Arr(items...)),
	)
	return answer(e, string(doc.Compact())+"\n")
}

// readRoster is the team's roster file, which teamchat-ctl must own; a team with none (never
// applied here) is an error naming it.
func readRoster(sys *System, team paths.TeamID) (apply.RosterFile, error) {
	ctl, err := sys.CtlIDs()
	if err != nil {
		return apply.RosterFile{}, fmt.Errorf("the %s account: %w", paths.CtlUser, err)
	}
	uid, err := fileOwner(ctl.UID)
	if err != nil {
		return apply.RosterFile{}, fmt.Errorf("the %s account: %w", paths.CtlUser, err)
	}
	path := sys.Host.Root + paths.RosterFile(team)
	raw, found, err := state.ReadOwnedFile(path, maxRosterFile, uid)
	switch {
	case err != nil:
		return apply.RosterFile{}, fmt.Errorf("the roster file of team %s: %w", team, err)
	case !found:
		return apply.RosterFile{}, fmt.Errorf("team %s has no roster file (%s): run team apply", team, path)
	}
	return apply.DecodeRosterFile(raw, team)
}

// lastActive is each member's last activity the team's status record holds, by handle; none
// for a team with no record yet. The record is status.Read's, as the board reads it.
func lastActive(sys *System, team paths.TeamID) (map[string]int64, error) {
	rec, found, err := status.Read(sys.Host.Root+paths.StatusFile(team), team)
	if err != nil {
		return nil, fmt.Errorf("the status record of team %s: %w", team, err)
	}
	out := map[string]int64{}
	if !found {
		return out, nil
	}
	for _, m := range rec.Members {
		if m.LastActiveMS != nil {
			out[m.Handle] = *m.LastActiveMS
		}
	}
	return out, nil
}

// listFlags are member list's --team and --prefix, both required.
func listFlags(args []string) (paths.TeamID, proto.Prefix, error) {
	flags, err := parseFlags(args, []string{flagTeam, keyPrefix})
	if err != nil {
		return paths.TeamID{}, proto.Prefix{}, err
	}
	team, err := teamFlag(flags)
	if err != nil {
		return paths.TeamID{}, proto.Prefix{}, err
	}
	s, given := flags[keyPrefix]
	if !given {
		return paths.TeamID{}, proto.Prefix{}, usagef("--%s is required", keyPrefix)
	}
	p, ok := proto.ParsePrefix(s)
	if !ok {
		return paths.TeamID{}, proto.Prefix{}, usagef("--%s %q is not <repo>+<site>.<type>", keyPrefix, s)
	}
	return team, p, nil
}
