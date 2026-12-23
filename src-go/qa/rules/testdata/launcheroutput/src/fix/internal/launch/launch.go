// Package launch starts desktop applications through launchers that return while the
// application they start runs on.
package launch

import (
	"bytes"
	"io"
	"os"

	"fix/internal/execx"
)

const gioProg = "gio"

// Reopen is the defect: gio launch with its output captured, so the application inherits the
// pipe and the run waits on it.
func Reopen(launcher string) execx.Cmd {
	return execx.Cmd{Name: "gio", Args: []string{"launch", launcher}} // want `launcher run with its output captured`
}

// Viewer is the sweep's second shape: io.Discard is not a file, so the output is still a pipe.
func Viewer(path string) execx.Cmd {
	return execx.Cmd{Name: "setsid", Args: []string{"-f", "geeqie", path}, Stdout: io.Discard, Stderr: io.Discard} // want `launcher run with its output captured`
}

// Chosen is a stream handed in as an interface: not provably a file.
func Chosen(desktop string, out io.Writer, null *os.File) execx.Cmd {
	return execx.Cmd{Name: gioProg, Args: []string{"launch", desktop}, Stdout: out, Stderr: null} // want `launcher run with its output captured`
}

// Buffer captures into a buffer it names.
func Buffer(url string) execx.Cmd {
	var b bytes.Buffer
	return execx.Cmd{Name: "xdg-open", Args: []string{url}, Stdout: &b, Stderr: &b} // want `launcher run with its output captured`
}

// Assigned sets one stream later and leaves the other captured.
func Assigned(app string) execx.Cmd {
	c := execx.Cmd{Name: "gtk-launch", Args: []string{app}} // want `launcher run with its output captured`
	c.Stdout = os.Stdout
	return c
}

// Wrapped is the launcher behind a scope and a session: still a launcher.
func Wrapped(desktop string) execx.Cmd {
	return execx.Cmd{Name: "systemd-run", Args: []string{"--user", "--scope", "--", "setsid", "-w", "gio", "launch", desktop}} // want `launcher run with its output captured`
}

// Files gives both streams a file: no pipe, nothing to wait on.
func Files(desktop string, null *os.File) execx.Cmd {
	return execx.Cmd{Name: gioProg, Args: []string{"launch", desktop}, Stdout: null, Stderr: os.Stderr}
}

// AssignedFiles sets both streams to files after the literal.
func AssignedFiles(app string, log *os.File) execx.Cmd {
	c := execx.Cmd{Name: "xdg-open", Args: []string{app}}
	c.Stdout, c.Stderr = log, log
	return c
}

// Mime is gio, but not a launch: it returns when it has answered.
func Mime(mime string) execx.Cmd {
	return execx.Cmd{Name: gioProg, Args: []string{"mime", mime}}
}

// Waits is setsid that waits for its child, not a launcher.
func Waits(prog string) execx.Cmd {
	return execx.Cmd{Name: "setsid", Args: []string{"-w", prog}}
}
