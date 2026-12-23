package ftpcamera

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const renamedMarker = "after rotation, to the renamed file"

// seesRenamedFile starts the real tail with args over a log, waits until it is following, renames
// the log and makes a new empty one in its place (what logrotate's create does), then writes to
// the renamed file (what vsftpd, which does not reopen its log, does). It reports whether tail
// printed that line.
func seesRenamedFile(t *testing.T, follow ...string) bool {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "vsftpd.log")
	appendLine(t, log, "before tail started")
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "tail", append(slices.Clone(follow), "-n", "0", log)...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	lines := make(chan string, 256)
	go func() {
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	waitFollowing(t, log, lines)
	if err := os.Rename(log, log+".1"); err != nil {
		t.Fatal(err)
	}
	// A by-name tail reports the log gone, then waits for it to appear; a second is its turn to
	// notice, as it has in a real rotation where the new file is made after the rename.
	<-time.After(time.Second)
	if err := os.WriteFile(log, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	// A by-name tail moves to the new file once it notices the rename, and says so by printing a
	// line written there; a by-descriptor tail never does, so this wait ends on its bound. Only then
	// is the renamed file written to, so tail has had its turn to decide which file it follows.
	appendLine(t, log, "written to the new file")
	sawLine(lines, "written to the new file")
	appendLine(t, log+".1", renamedMarker)
	saw := sawLine(lines, renamedMarker)
	cancel()
	if err := cmd.Wait(); err != nil && ctx.Err() == nil {
		t.Fatalf("tail: %v", err)
	}
	return saw
}

// waitFollowing writes probe lines until tail prints one: tail starts at the end, so a probe
// written before it opened the file is lost, and one that comes back shows it is following.
func waitFollowing(t *testing.T, log string, lines <-chan string) {
	t.Helper()
	for range 100 {
		appendLine(t, log, "probe")
		select {
		case <-lines:
			return
		case <-time.After(200 * time.Millisecond):
		}
	}
	t.Fatal("tail never followed the log")
}

// sawLine reads lines until want comes, or none comes for a short while: the wait for a line that
// may never arrive is the control's answer.
func sawLine(lines <-chan string, want string) bool {
	deadline := time.After(3 * time.Second)
	for {
		select {
		case l, ok := <-lines:
			if !ok {
				return false
			}
			if l == want {
				return true
			}
		case <-deadline:
			return false
		}
	}
}

func appendLine(t *testing.T, path, line string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(line + "\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// Issue 721: the session follows the log by descriptor, so a rotation that renames the file
// vsftpd is writing to does not blind it. There is no by-name control here: whether tail -F loses
// the line depends on how quickly it notices the rename, and it did not lose it under every
// timing in this test; the loss was seen by hand and is in the plan journal. What this test pins
// is that the form the session runs keeps the line, with the file renamed and a new one made.
func TestFollowByDescriptorSurvivesLogRotation(t *testing.T) {
	if _, err := exec.LookPath("tail"); err != nil {
		t.Skip("no tail")
	}
	if !seesRenamedFile(t, strings.Fields(tailFollow)...) {
		t.Errorf("tail %s did not print a line written to the renamed log", tailFollow)
	}
}
