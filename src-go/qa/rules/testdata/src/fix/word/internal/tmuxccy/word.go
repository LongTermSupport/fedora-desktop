// Package tmuxccy builds tmux argv: every word not spelled in the source passes through
// commandWord, so none can end the command it is part of.
package tmuxccy

import (
	"fix/internal/execx"
	"slices"
	"strings"
)

const tmuxBinary = "tmux"

func commandWord(w string) string {
	if strings.HasSuffix(w, ";") {
		return w[:len(w)-1] + `\;`
	}
	return w
}

func commandWords(ws []string) []string {
	out := make([]string, len(ws))
	for i, w := range ws {
		out[i] = commandWord(w)
	}
	return out
}

// StartAsItWas is the defect: the name, the directory and the launcher's words reach tmux's
// parser as they are, so a word ending in ';' ends new-session.
func StartAsItWas(socket, name, dir string, command []string) execx.Cmd {
	return execx.Cmd{Name: "systemd-run", Args: slices.Concat([]string{
		"--user", "--scope", "--unit", "ccy-tmux-" + name, "--", tmuxBinary, "-L", socket,
		"new-session", "-d", "-s", name, "-c", dir, "--", // want `tmux's command parser` `tmux's command parser`
	}, command, []string{";", "set-hook", "-g", "client-attached", hook(socket)})} // want `tmux's command parser` `tmux's command parser`
}

// Start is the fix: every word not spelled here is escaped; the wrapper's own words before
// tmux, and the socket after -L, are not tmux's parser's.
func Start(socket, name, dir string, command []string) execx.Cmd {
	return execx.Cmd{Name: "systemd-run", Args: slices.Concat([]string{
		"--user", "--scope", "--unit", "ccy-tmux-" + name, "--", tmuxBinary, "-L", socket,
		"new-session", "-d", "-s", commandWord(name), "-c", commandWord(dir), "--",
	}, commandWords(command), []string{";", "set-hook", "-g", "client-attached", commandWord(hook(socket))})}
}

// RunAsItWas hands its caller's words on as they are, behind server options in a variable.
func RunAsItWas(server, args []string) execx.Cmd {
	return execx.Cmd{Name: tmuxBinary, Args: append(server, args...)} // want `tmux's command parser` `tmux's command parser`
}

// Run is the fix.
func Run(path string, args []string) execx.Cmd {
	return execx.Cmd{Name: tmuxBinary, Args: append([]string{"-S", path}, commandWords(args)...)}
}

// Attach targets a session built from a name: the whole word is escaped.
func Attach(socket, name string) (execx.Cmd, execx.Cmd) {
	return execx.Cmd{Name: tmuxBinary, Args: []string{"-L", socket, "attach-session", "-t", "=" + name}}, // want `tmux's command parser`
		execx.Cmd{Name: tmuxBinary, Args: []string{"-L", socket, "attach-session", "-t", commandWord("=" + name)}}
}

// Hidden is an argv no rule can read.
func Hidden(argv []string) execx.Cmd {
	return execx.Cmd{Name: "/usr/bin/tmux", Args: argv} // want `tmux's command parser`
}

// NotTmux is another program: its words are not tmux's.
func NotTmux(name string) execx.Cmd {
	return execx.Cmd{Name: "systemd-escape", Args: []string{"--", name}}
}

func hook(socket string) string {
	return "if-shell 'test $(tmux -L " + socket + " list-clients) -gt 1' 'detach-client'"
}
