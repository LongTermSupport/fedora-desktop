package state

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/homefs"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// StoreHandle is the seat ID, the handle, of the member whose store is in seat's directory root,
// for a reader that is not that member (`teamchat failures --member`). A seat directory with no
// store yet has none, "" and no error; a store that does not read is an error.
func StoreHandle(root *homefs.Root, seat paths.Seat) (string, error) {
	s, err := Read(root, seat.Store(), MaxStore, DecodeStore)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	h, ok := proto.AgentHandle(s.UserID, paths.ServerName(s.Team))
	if !ok {
		return "", fmt.Errorf("state: the store's user is no agent of team %s", s.Team)
	}
	return h.String(), nil
}
