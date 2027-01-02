// Package badcurl takes whatever a server sent for the answer.
package badcurl

import "fix/internal/execx"

// curlBin is the program by a name.
const curlBin = "curl"

// ask is the originating request: an error page becomes the transcript.
func ask(server, wav string) execx.Cmd {
	return execx.Cmd{ // want `curl without --fail`
		Name: "curl",
		Args: []string{"-S", "-s", server + "/inference", "-F", "file=@" + wav},
	}
}

func named(url string) execx.Cmd {
	return execx.Cmd{Name: curlBin, Args: []string{"-sSL", url}} // want `curl without --fail`
}

func byPath(url string) execx.Cmd {
	return execx.Cmd{Name: "/usr/bin/curl", Args: []string{url}} // want `curl without --fail`
}

// intoF writes to a file called f: the letter is -o's value.
func intoF(url string) execx.Cmd {
	return execx.Cmd{Name: "curl", Args: []string{"-sof", url}} // want `curl without --fail`
}

// early only ends a run of several transfers sooner.
func early(url string) execx.Cmd {
	return execx.Cmd{Name: "curl", Args: []string{"--fail-early", url}} // want `curl without --fail`
}

// thrownAway keeps no answer, and its caller still takes exit 0 for one.
// pin: passes before and after.
func thrownAway(url string) execx.Cmd {
	return execx.Cmd{Name: "curl", Args: []string{"-sS", "-o", "/dev/null", url}} // want `curl without --fail`
}

// sent hands the server the words of a status format, and prints none.
func sent(url string) execx.Cmd {
	return execx.Cmd{Name: "curl", Args: []string{"-s", "--data", "%{http_code}", url}} // want `curl without --fail`
}

func held(url string, quiet bool) execx.Cmd {
	args := []string{"-L"}
	if quiet {
		args = append(args, "-s")
	}
	args = append(args, url)
	return execx.Cmd{Name: "curl", Args: args} // want `curl without --fail`
}

func handedIn(args []string) execx.Cmd {
	return execx.Cmd{Name: "curl", Args: args} // want `curl without --fail`
}

func none() execx.Cmd {
	return execx.Cmd{Name: "curl"} // want `curl without --fail`
}
