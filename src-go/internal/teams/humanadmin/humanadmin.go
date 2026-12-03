// Package humanadmin runs teamchat-admin's human verbs for the flows of ccy-teams that act on a v2
// (teamchat) team's person: `human password` and `human devices`, as root through the repo's sudo
// adapter.
//
// Each verb is one argv given to sudo whole, never a shell string; the team and the name are
// parsed before anything runs. The verb makes the new password itself (32 letters and digits, shown
// once) and prints it in its one JSON answer, which is captured, never printed: the password is
// asked of no one, so it is on no argv, in no log and in no error. A verb that failed after it set
// the password still hands the password over beside the error, because it was set and is shown
// nowhere else.
package humanadmin

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// Sudo is the part of internal/sudo the verbs use: the credential made ready on the terminal, then
// one root command whose streams come back unprinted.
type Sudo interface {
	Ready(ctx context.Context, why string) error
	Capture(ctx context.Context, argv ...string) (execx.Result, error)
}

// Admin runs the human verbs on this machine.
type Admin struct{ Sudo Sudo }

// Device is one session (a signed-in device) of a person on the team's homeserver; LastSeenMS is 0
// when the homeserver reports none.
type Device struct {
	ID         string
	LastSeenMS int64
}

// answer is the verb's document: the fields of `human password` and `human devices`.
type answer struct {
	Password string `json:"password"`
	Devices  []struct {
		ID         string `json:"id"`
		LastSeenMS *int64 `json:"last_seen_ms"`
	} `json:"devices"`
}

// Password sets name's password on team and answers the new one. An error beside a non-empty
// password means the password was set and the verb failed afterwards.
func (a Admin) Password(ctx context.Context, team, name string) (string, error) {
	res, err := a.run(ctx, "password", team, name)
	defer clear(res.Stdout)
	var ans answer
	if derr := json.Unmarshal(res.Stdout, &ans); derr != nil || ans.Password == "" {
		if err == nil {
			err = fmt.Errorf("human password answered no password")
		}
		return "", err
	}
	return ans.Password, err
}

// Devices lists the sessions name has on team's homeserver.
func (a Admin) Devices(ctx context.Context, team, name string) ([]Device, error) {
	res, err := a.run(ctx, "devices", team, name)
	if err != nil {
		return nil, err
	}
	var ans answer
	if derr := json.Unmarshal(res.Stdout, &ans); derr != nil {
		return nil, fmt.Errorf("human devices answered a document that cannot be read: %w", derr)
	}
	devices := make([]Device, len(ans.Devices))
	for i, d := range ans.Devices {
		devices[i] = Device{ID: d.ID}
		if d.LastSeenMS != nil {
			devices[i].LastSeenMS = *d.LastSeenMS
		}
	}
	return devices, nil
}

// run is one human verb as root: its checked flags, sudo made ready, and the captured answer. The
// error carries stderr only.
func (a Admin) run(ctx context.Context, verb, team, name string) (execx.Result, error) {
	id, err := paths.ParseTeamID(team)
	if err != nil {
		return execx.Result{}, fmt.Errorf("human %s: the team: %w", verb, err)
	}
	if !proto.ValidHumanName(name) {
		return execx.Result{}, fmt.Errorf("human %s: %q is not a person's name", verb, name)
	}
	if err = a.Sudo.Ready(ctx, "A person's "+verb+" is read or set by teamchat-admin human "+verb+", run as root."); err != nil {
		return execx.Result{}, fmt.Errorf("nothing was changed: sudo is not ready (%w)", err)
	}
	argv := []string{paths.AdminBinaryPath, "human", verb, "--team", id.String(), "--name", name}
	res, err := a.Sudo.Capture(ctx, argv...)
	if err != nil {
		return res, fmt.Errorf("sudo %s failed (%w): %s", strings.Join(argv, " "), err, strings.TrimSpace(string(res.Stderr)))
	}
	return res, nil
}
