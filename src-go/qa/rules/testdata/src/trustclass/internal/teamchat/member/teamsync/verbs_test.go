package teamsync

import (
	"trustclass/internal/teamchat/member/records"
	"trustclass/internal/teamchat/proto"
)

// A test names the classes to assert them: not flagged.
func expected(p records.Ping) bool {
	return p.Trust == proto.TrustExternal || p.Trust == "trusted"
}
