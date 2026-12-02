package shutdown

import (
	"context"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/sessclose"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/board"
)

// V2Note is a member of a v2 team that has no session to act on, and why.
type V2Note struct{ Member, Why string }

// V2Session is a live session of a v2 team on this machine: a host seat's ccy session on ccy's
// tmux (Guest nil), or an LXC seat's session in its container (Guest says where and how to reach
// it). Handle names the seat or seats it holds; Where says in words what it is.
type V2Session struct {
	Name, Handle, Where string
	Attached            int
	Guest               *sessclose.Guest
}

// V2Found is what this machine holds of a v2 team: the sessions to act on, the members out of
// reach from here (another machine, a lock that cannot be read), the ones offline (a container
// stopped) and the seats with no session.
type V2Found struct {
	Sessions                 []V2Session
	Unreached, Offline, Idle []V2Note
}

// ResolveV2 is shutdown's finding of a v2 team's sessions on this machine, for a flow that acts
// on them another way (a wind-down compacts them and ends none).
func (s *Shutdown) ResolveV2(ctx context.Context, snap *board.Snapshot, team string) V2Found {
	p := s.planV2(ctx, snap, team)
	found := V2Found{
		Unreached: notes(p.unreached), Offline: notes(p.offline), Idle: notes(p.idle),
	}
	for _, j := range p.jobs {
		found.Sessions = append(found.Sessions, V2Session{
			Name: j.name, Handle: j.handle, Where: j.where, Attached: j.attached, Guest: j.guest,
		})
	}
	return found
}

// planV2 is what a shutdown acts on for a v2 team: its host seats and its LXC seats.
func (s *Shutdown) planV2(ctx context.Context, snap *board.Snapshot, team string) plan {
	var p plan
	s.resolveV2Host(snap, team, &p)
	s.resolveV2Lxc(ctx, snap, team, &p)
	return p
}

func notes(in []unreached) []V2Note {
	out := make([]V2Note, len(in))
	for i, u := range in {
		out[i] = V2Note{Member: u.member, Why: u.why}
	}
	return out
}
