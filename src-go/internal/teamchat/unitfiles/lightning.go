package unitfiles

import (
	"path/filepath"
	"slices"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/v1names"
)

// The desktop user's two Lightning units (Plan 00282 Task 1.2): the diagnostics watchdog and the
// template unit that says an instance was stopped at its memory cap. Go is their one source, as for
// the host units: the command teamchat-lightning prints each (`teamchat-lightning unit <name>`), the
// play places that text under the user's home, and the unit gates judge it (v1names' units test).
const (
	// LightningCommand is the command the watch unit runs and the play installs.
	LightningCommand = paths.Product + "-lightning"
	// LightningWatchUnit is the diagnostics watchdog's user unit.
	LightningWatchUnit = LightningCommand + "-watch.service"
	// LightningCappedUnit is the template unit a Lightning scope's OnFailure= starts, the failed
	// scope being its instance.
	LightningCappedUnit = LightningCommand + "-capped@.service"
	// UserUnitDir is the user units' directory, relative to the user's home.
	UserUnitDir = ".config/systemd/user"
)

// lightningWatchUnit watches the instances of every Lightning team of the v2 list that has
// diagnostics on. The play enables it only while one has. It reads /proc and the log's
// modification time, and for a team with lightning_tripwire it limits the instance's scope and,
// at the trip line, captures and stops that one process.
const lightningWatchUnit = `[Unit]
Description=Watch the agent teams' Lightning instances for a stalled GUI thread
# A Lightning instance launched with lightning_diagnostics on writes a memory line to its
# diagnostic log every 5 s; when that log falls silent while the instance's memory climbs, this
# records once, beside the log, each thread's CPU and a backtrace of every thread. For a team
# with lightning_tripwire it sets the instance scope's MemoryHigh and MemoryMax and, at the trip
# line, captures the instance beside its log and stops that one process.

[Service]
ExecStart=%h/.local/libexec/` + LightningCommand + ` watch
# A look that fails ends the watch with 1; it starts again.
Restart=on-failure
RestartSec=30
Nice=10
` + v1names.InaccessiblePaths + `

[Install]
WantedBy=default.target
`

// lightningCappedUnit is started by the memory-cap drop-in's OnFailure=, with the failed scope as
// %i. A scope fails when the kernel kills its process at the cap (result oom-kill); Lightning
// quitting on its own leaves it inactive. Nothing restarts Lightning: an automatic restart would
// hide a runaway, so the human reopens it from its launcher.
const lightningCappedUnit = `[Unit]
Description=Say that the Lightning instance in %i was stopped

[Service]
Type=oneshot
ExecStart=/usr/bin/notify-send --urgency=critical --app-name=Lightning "Lightning was stopped" "Its Flatpak scope %i failed, as a kill at its memory cap fails it. Reopen it from its team launcher. Why: journalctl --user -u %i --no-pager"
` + v1names.InaccessiblePaths + "\n"

// UserUnits is the two user units the Lightning play installs, in the order it places them; each
// Path is relative to the user's home.
func UserUnits() []File {
	return []File{
		{LightningWatchUnit, filepath.Join(UserUnitDir, LightningWatchUnit), lightningWatchUnit},
		{LightningCappedUnit, filepath.Join(UserUnitDir, LightningCappedUnit), lightningCappedUnit},
	}
}

// LookupUserUnit is the user unit named name, as UserUnits has it.
func LookupUserUnit(name string) (File, bool) {
	units := UserUnits()
	i := slices.IndexFunc(units, func(f File) bool { return f.Name == name })
	if i < 0 {
		return File{}, false
	}
	return units[i], true
}
