package ftpcamera

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// watchArgv is the upload tree's watch: one stream of create, modify, close and rename events,
// each line "<epoch seconds>|<events>|<path>".
var watchArgv = []string{
	"inotifywait", "-m", "-r", "-q", "-e", "create,modify,close_write,moved_to",
	"--format", "%T|%e|%w%f", "--timefmt", "%s",
}

// upl is one upload as the watch sees it: created at secs after the test's start, closed once
// its bytes have gone at kbs.
type upl struct {
	name  string
	bytes int
	kbs   float64
	at    int
}

// ups is uploads of the given names, all at the test's start, too small to be rate checked.
func ups(names ...string) []upl {
	var out []upl
	for _, n := range names {
		out = append(out, upl{name: n, bytes: 6, kbs: 900})
	}
	return out
}

// evLine is one line of the watch's output, secs after the test's start.
func (k *kit) evLine(secs int, events, rel string) string {
	return fmt.Sprintf("%d|%s|%s", testStart.Add(time.Duration(secs)*time.Second).Unix(), events, filepath.Join(k.upload, rel))
}

// watchUploads scripts the camera's uploads as the watch reports them, and holds the vsftpd log
// follower open and silent: the session's uploads come from the watch, not the log.
func (k *kit) watchUploads(ups ...upl) {
	k.feedOn(true, tailArgv)
	k.feedOn(false, watchArgv[:4], k.uploadLines(ups)...)
}

// uploadLines is the watch's output for the uploads: each one created, then closed once its
// bytes have gone at its speed.
func (k *kit) uploadLines(ups []upl) []string {
	var lines []string
	for _, u := range ups {
		secs := int(float64(u.bytes) / 1024 / u.kbs)
		lines = append(lines, k.evLine(u.at, "CREATE", u.name), k.evLine(u.at+secs, "CLOSE_WRITE,CLOSE", u.name))
	}
	return lines
}

// Issue 721: the session's uploads come from the upload tree, so a log that says nothing, as a
// rotated one does until its next line, does not stop one. Rotation itself is tail -F's to
// follow and is not tested here: only a real tail rotates a file. A log follower that fails
// ends the session, loudly (TestLogLineTooLongStopsTheFollower).
func TestUploadIsSortedFromTheWatchWithAnEmptyLog(t *testing.T) {
	k := serverKit(t)
	k.env["UPLOAD_STABLE_SECS"] = "10"
	k.exifDates(map[string]string{"A.JPG": "2026/10/15"})
	k.put("A.JPG", jpegBytes(), testStart)
	k.watchUploads(upl{name: "A.JPG", bytes: 6, kbs: 900, at: 0})
	k.wantCode(k.runCtx(interruptAt(k), "--async"), term.ExitOK)
	if !exists(t, filepath.Join(k.upload, "photos/2026/10/15/JPG/A.JPG")) {
		t.Error("A.JPG was not sorted although the watch reported it closed")
	}
	// The clock stands at the end of the settle window: the upload was handled once it was quiet.
	k.wantOut("  [09:30:10] sort  A.JPG  → photos/2026/10/15/JPG/\n")
}

// A transfer's speed is measured from the watch's events; vsftpd's rate text is not read.
func TestWeakLinkRateComesFromTheWatchEvents(t *testing.T) {
	k := serverKit(t)
	k.env["LINK_SLOW_KBS"] = "250"
	// 2,048,000 bytes in 16 s is 125 KB/s; the same size in 4 s is 500 KB/s. The files are there
	// at their size: the check reads it from the file, not from a log line.
	for _, n := range []string{"SLOW.JPG", "FAST.JPG"} {
		k.put(n, make([]byte, 2048000), testStart)
	}
	k.put("SMALL.JPG", make([]byte, 10), testStart)
	k.watchUploads(
		upl{name: "SLOW.JPG", bytes: 2048000, kbs: 125, at: 0},
		upl{name: "FAST.JPG", bytes: 2048000, kbs: 500, at: 60},
		upl{name: "SMALL.JPG", bytes: 10, kbs: 1, at: 120},
	)
	k.wantCode(k.runCtx(interruptAt(k), "--async"), term.ExitOK)
	k.wantErr("Detected: transfer ran at 125.0 KB/s (below 250 KB/s)\n")
}

// A file whose first write the watch missed has no measured rate: said, not guessed.
func TestMissedStartIsSaidNotGuessed(t *testing.T) {
	k := serverKit(t)
	k.feedOn(true, tailArgv)
	k.put("BIG.JPG", make([]byte, 2000000), testStart)
	k.feedOn(false, watchArgv[:4], k.evLine(0, "CLOSE_WRITE,CLOSE", "BIG.JPG"))
	k.wantCode(k.runCtx(interruptAt(k), "--async"), term.ExitOK)
	k.wantErr("  note: BIG.JPG: the watch did not see the transfer start, so its speed was not checked\n")
}

// The library is the tool's own output: its moves are not uploads.
func TestEventsUnderTheLibraryAreNotUploads(t *testing.T) {
	k := serverKit(t)
	k.put("photos/2026/10/15/JPG/Z.JPG", jpegBytes(), testStart)
	k.feedOn(true, tailArgv)
	k.feedOn(false, watchArgv[:4],
		k.evLine(0, "MOVED_TO", "photos/2026/10/15/JPG/Z.JPG"),
		k.evLine(0, "CREATE,ISDIR", "photos/2026/10/16"),
	)
	k.wantCode(k.runCtx(interruptAt(k), "--async"), term.ExitOK)
	if strings.Contains(k.out.String(), "Z.JPG  (") || strings.Contains(k.out.String(), "sort  Z.JPG") {
		t.Errorf("the sorted library file was handled: %q", k.out.String())
	}
}

func TestParseEvent(t *testing.T) {
	ev, ok := parseEvent("1760520660|CLOSE_WRITE,CLOSE|/srv/ftp-camera/DSC1.JPG")
	if !ok || ev.kind != evClose || ev.name != "/srv/ftp-camera/DSC1.JPG" || ev.at.Unix() != 1760520660 {
		t.Fatalf("got %+v, %v", ev, ok)
	}
	for line, kind := range map[string]eventKind{
		"1|CREATE|/x/a":    evCreate,
		"1|MODIFY|/x/a":    evModify,
		"1|MOVED_TO|/x/a":  evMoved,
		"1|CLOSE_WRITE|/a": evClose,
	} {
		if got, ok := parseEvent(line); !ok || got.kind != kind {
			t.Errorf("%q: got %+v, %v; want kind %v", line, got, ok, kind)
		}
	}
	for _, line := range []string{"", "no separators", "x|CREATE|/a", "1|CREATE,ISDIR|/a", "1|ACCESS|/a", "1|CREATE"} {
		if _, ok := parseEvent(line); ok {
			t.Errorf("%q was taken as an event", line)
		}
	}
}

// A resend that arrives while the session waits out the window of the first copy must restart
// the wait. The watch's lines are read while the session sleeps, so the resend is known before
// the window ends; the upload is handled once the resend has settled, never at the first end.
func TestResendDuringTheWindowRestartsTheWait(t *testing.T) {
	k := serverKit(t)
	k.env["UPLOAD_STABLE_SECS"] = "10"
	k.exifDates(map[string]string{"A.JPG": "2026/10/15"})
	k.put("A.JPG", jpegBytes(), testStart)
	k.feedOn(true, tailArgv)
	lf := k.feedLive(watchArgv[:4], k.evLine(0, "CREATE", "A.JPG"), k.evLine(0, "CLOSE_WRITE,CLOSE", "A.JPG"))
	ctx := interruptAt(k)
	grace := k.onSleep
	k.onSleep = func(d time.Duration) {
		if d == 10*time.Second {
			lf.send(k.evLine(3, "MODIFY", "A.JPG"))
			lf.send(k.evLine(5, "CLOSE_WRITE,CLOSE", "A.JPG"))
		}
		if d == 5*time.Second {
			lf.end()
		}
		grace(d)
	}
	k.wantCode(k.runCtx(ctx, "--async"), term.ExitOK)
	// The window of the first close ended at 10 s, the resend's at 15 s.
	k.wantOut("  [09:30:15] sort  A.JPG  → photos/2026/10/15/JPG/\n")
}

// The watch is not placed on the library: the pattern is held as a literal, and matched
// against the paths it must and must not exclude.
func TestWatchExcludesTheLibraryOnly(t *testing.T) {
	const upload = "/srv/ftp-camera"
	args := watchArgs(upload)
	if got, want := args[len(args)-3:], []string{"--exclude", "^/srv/ftp-camera/(photos|videos)($|/)", upload}; !slicesEqual(got, want) {
		t.Fatalf("watch args end %q, want %q", got, want)
	}
	re := regexp.MustCompile(args[len(args)-2])
	for path, want := range map[string]bool{
		upload + "/photos":                      true,
		upload + "/photos/2026/10/15/JPG/A.JPG": true,
		upload + "/videos/2026/10/15/MP4/V.MP4": true,
		upload + "/A.JPG":                       false,
		upload + "/photos-old/A.JPG":            false,
		upload + "/sub/photos/A.JPG":            false,
		"/srv/ftp-camera2/photos/A.JPG":         false,
	} {
		if re.MatchString(path) != want {
			t.Errorf("%s: excluded %v, want %v", path, !want, want)
		}
	}
}
