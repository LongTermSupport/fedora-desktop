## 16:19 · action · —

Task 1.2, edge three: `internal/teams/seatchoice` moved to `internal/teamchat/seatchoice`, group
teamchat. Its one ccy dependency was `WaysOn`, which prints tmux's attach line
(`tmuxccy.AttachLine`); `WaysOn` and its four tests moved to the new ccy package
`internal/teams/seatways`, and its three callers (`teams`, `chooser`, `teamchatlaunch`) import it
from there. What stays in `seatchoice` (the rows, the order, the kinds, `AddCommand`) imports only
`teamchat/proto`. The guest's `seatchoice` ratchet row is gone. The Row assertions of the
starting-up and not-running tests stay with `Row`. No behaviour change.
