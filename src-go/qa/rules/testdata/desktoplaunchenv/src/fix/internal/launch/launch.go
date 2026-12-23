// Package launch starts desktop applications for the person at the desktop.
package launch

import "fix/internal/execx"

const gioProg = "gio"

// Reopen is the defect: gio launch behind a user scope, which forks it from the caller, so the
// application gets the caller's whole environment (an agent's token in, the session's IM out).
func Reopen(launcher string) execx.Cmd {
	return execx.Cmd{Name: "systemd-cat", Args: []string{"--identifier=x", "systemd-run", "--user", "--scope", "--", "gio", "launch", launcher}} // want `desktop application launched with the caller's environment`
}

// Added adds to the caller's environment: everything of the caller's is still there.
func Added(desktop string, session []string) execx.Cmd {
	return execx.Cmd{Name: gioProg, Args: []string{"launch", desktop}, Env: session} // want `desktop application launched with the caller's environment`
}

// NotClean says CleanEnv false out loud.
func NotClean(url string) execx.Cmd {
	return execx.Cmd{Name: "xdg-open", Args: []string{url}, CleanEnv: false} // want `desktop application launched with the caller's environment`
}

// Chosen takes whether to clean from its caller: not provably clean.
func Chosen(app string, clean bool) execx.Cmd {
	return execx.Cmd{Name: "gtk-launch", Args: []string{app}, CleanEnv: clean} // want `desktop application launched with the caller's environment`
}

// Flatpak runs an app straight from flatpak.
func Flatpak(app string) execx.Cmd {
	return execx.Cmd{Name: "flatpak", Args: []string{"run", app}} // want `desktop application launched with the caller's environment`
}

// GioOpen opens a file in its default application.
func GioOpen(path string) execx.Cmd {
	return execx.Cmd{Name: gioProg, Args: []string{"open", path}} // want `desktop application launched with the caller's environment`
}

// Session is the fix: the session's environment and nothing of the caller's.
func Session(desktop string, session []string) execx.Cmd {
	return execx.Cmd{Name: "systemd-run", Args: []string{"--user", "--scope", "--", "gio", "launch", desktop}, Env: session, CleanEnv: true}
}

// AssignedClean sets CleanEnv after the literal.
func AssignedClean(url string, session []string) execx.Cmd {
	c := execx.Cmd{Name: "xdg-open", Args: []string{url}}
	c.Env, c.CleanEnv = session, true
	return c
}

// Mime is gio, but starts no application.
func Mime(mime string) execx.Cmd {
	return execx.Cmd{Name: gioProg, Args: []string{"mime", mime}}
}

// FlatpakList is flatpak, but starts no application.
func FlatpakList() execx.Cmd {
	return execx.Cmd{Name: "flatpak", Args: []string{"list", "--app"}}
}
