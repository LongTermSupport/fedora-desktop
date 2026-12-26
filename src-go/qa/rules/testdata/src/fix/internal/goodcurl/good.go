// Package goodcurl hears of an HTTP error.
package goodcurl

import "fix/internal/execx"

func long(url string) execx.Cmd {
	return execx.Cmd{Name: "curl", Args: []string{"--fail", "-S", "-s", url}}
}

func withBody(url string) execx.Cmd {
	return execx.Cmd{Name: "curl", Args: []string{"--fail-with-body", url}}
}

func short(url string) execx.Cmd {
	return execx.Cmd{Name: "curl", Args: []string{"-fsSL", url}}
}

func grouped(url string) execx.Cmd {
	return execx.Cmd{Name: "curl", Args: []string{"-sSfo", "out", url}}
}

// status reads the HTTP status itself.
func status(url string) execx.Cmd {
	return execx.Cmd{Name: "curl", Args: []string{"-s", "-o", "/dev/null", "-w", "%{http_code}", url}}
}

func responseCode(url string) execx.Cmd {
	return execx.Cmd{Name: "curl", Args: []string{"-w", "\n%{response_code}\n", url}}
}

func statusLong(url string) execx.Cmd {
	return execx.Cmd{Name: "curl", Args: []string{"--write-out", "%{http_code}", url}}
}

func statusJoined(url string) execx.Cmd {
	return execx.Cmd{Name: "curl", Args: []string{"-sSw%{http_code}", url}}
}

func statusEquals(url string) execx.Cmd {
	return execx.Cmd{Name: "curl", Args: []string{"--write-out=%{http_code}", url}}
}

func held(url, dest string, have bool) execx.Cmd {
	args := []string{"-fL", "-o", dest}
	if have {
		args = append(args, "-z", dest)
	}
	args = append(args, url)
	return execx.Cmd{Name: "curl", Args: args}
}

func declared(url string) execx.Cmd {
	var args = []string{"--fail"}
	args = append(args, url)
	return execx.Cmd{Name: "curl", Args: args}
}

// Another program's words are its own.
func other(url string) execx.Cmd { return execx.Cmd{Name: "git", Args: []string{"clone", url}} }

// notACommand has the same field names.
type notACommand struct {
	Name string
	Args []string
}

func label() notACommand { return notACommand{Name: "curl"} }
