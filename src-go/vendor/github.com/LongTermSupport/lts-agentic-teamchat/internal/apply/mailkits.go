package apply

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/declare"
	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// announcePage is one page of the meta room read for kit announces.
const announcePage = 100

// Announced gives, by sender, the kit level of each sender's newest kit announce in room stamped
// at or after oldestMS by the homeserver. It reads backward and stops at the first older event,
// over at most maxPages; past that it returns what it read with the cap's error.
func Announced(
	ctx context.Context, p matrix.Pager, room string, oldestMS int64, maxPages int,
) (map[string]int64, error) {
	found := map[string]int64{}
	req := matrix.MessagesRequest{
		Dir: matrix.Backward, Limit: announcePage, Types: []string{proto.MessageType},
	}
	visit := func(page matrix.MessagesPage) (bool, error) {
		for _, raw := range page.Chunk {
			v, err := proto.Parse(raw)
			if err != nil {
				continue
			}
			if ts, ok := v.Get("origin_server_ts"); !ok || ts.Int() < oldestMS {
				return true, nil
			}
			sender, level, ok := announceIn(v)
			if _, seen := found[sender]; ok && !seen {
				found[sender] = level
			}
		}
		return false, nil
	}
	_, err := matrix.ReadPages(ctx, p, room, req, maxPages, visit)
	return found, err
}

// announceIn is a meta room event's sender and kit level, when it is a kit announce.
func announceIn(v proto.Value) (string, int64, bool) {
	sender, ok := v.Get("sender")
	if !ok {
		return "", 0, false
	}
	content, ok := v.Get("content")
	if !ok {
		return "", 0, false
	}
	c, reason := proto.DecodeContent(content, proto.MetaKeys)
	return sender.Str(), c.Kit, reason == "" && c.Key == proto.KeyKitAnnounce
}

// newChannel is whether the team declares a mail channel the rooms record holds no mail-in room
// for yet.
func (r *run) newChannel() bool {
	return r.team.Comms != (proto.Comms{}) && r.files.rooms.MailIn == ""
}

// channelTeam is the team a converge derives the roster from. Only `team apply` makes a new mail
// channel: every other operation converges as if none were declared, so a member can still be
// removed while the channel waits.
func (r *run) channelTeam() declare.Team {
	team := r.team
	if r.newChannel() && r.op != OpTeamApply {
		team.Comms = proto.Comms{}
	}
	return team
}

// KitsBehind is each member of the team that has no announce, fresh at now, of a kit that drops the
// room seat's text (Plan 00024 Task 1.11), sorted. meta is the meta room, "" before there is one. A
// parked member counts: nothing says which kit it comes back on. The three mail accounts do not
// read main.
func KitsBehind(
	ctx context.Context, p matrix.Pager, team declare.Team, f RosterFile, meta string, now time.Time,
) ([]string, error) {
	announced := map[string]int64{}
	if meta != "" {
		var err error
		oldest := now.Add(-proto.KitAnnounceFresh).UnixMilli()
		if announced, err = Announced(ctx, p, meta, oldest, matrix.NoPageCap); err != nil {
			return nil, fmt.Errorf("the kit announces in the meta room: %w", err)
		}
	}
	mail := []string{team.Comms.Reader, team.Comms.Sender, team.Comms.RoomSeat}
	var behind []string
	for _, handle := range slices.Sorted(maps.Keys(f.Members)) {
		state := f.Members[handle].State
		if (state != MemberEnrolled && state != MemberParked) || slices.Contains(mail, handle) {
			continue
		}
		if announced[proto.UserID(handle, team.ServerName)] < proto.KitDropsRoomSeat {
			behind = append(behind, handle)
		}
	}
	return behind, nil
}

// NotAppliedForKits is why a new channel is not applied while behind are on no kit known to drop
// the room seat's text, and the way through.
func NotAppliedForKits(behind []string) error {
	return fmt.Errorf("comms is approved, not applied: refused at apply, "+
		"no kit announce of level %d or later in the last %s from %s: "+
		"run each on a current kit and apply again, or remove from the team a seat that will not run",
		proto.KitDropsRoomSeat, proto.KitAnnounceFresh.Round(time.Minute), strings.Join(behind, ", "))
}

// checkMailKits refuses the run while a member is behind.
func (r *run) checkMailKits(ctx context.Context, step string) error {
	behind, err := KitsBehind(ctx, r.d.Admin, r.team, r.files.roster, r.files.rooms.Meta, r.d.Now())
	if err != nil {
		return failed(step, err)
	}
	if len(behind) == 0 {
		return nil
	}
	return refused(step, NotAppliedForKits(behind))
}
