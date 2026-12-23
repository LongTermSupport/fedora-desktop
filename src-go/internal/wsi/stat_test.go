package wsi

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// The free-space check counts fragments, not the I/O size: 10240 free fragments of 1 KiB are
// 10 MiB even where the preferred I/O size is 4 KiB (issue #657: freeKB multiplied by Bsize,
// reporting 40 MiB, so a 10 MiB floor passed on a disk with less).
func TestFreeKBCountsFragmentsNotTheIOSize(t *testing.T) {
	st := syscall.Statfs_t{Bsize: 4096, Frsize: 1024, Blocks: 40960, Bavail: 10240}
	if kb, err := freeKBOf("/home/<user>", st); err != nil || kb != 10240 {
		t.Fatalf("freeKBOf = %d, %v; want 10240 KiB", kb, err)
	}
	st.Frsize = 0
	if _, err := freeKBOf("/home/<user>", st); err == nil {
		t.Fatal("a fragment size of 0 must be refused")
	}
	if _, err := freeKB(t.TempDir()); err != nil {
		t.Fatalf("freeKB of a real directory: %v", err)
	}
}

func TestW19ARecordingThatCannotBeLookedAtIsNotReportedMissing(t *testing.T) {
	k := newKit(t)
	k.linkLoop = true
	if code := k.exec("--session-token", "t"); code != 1 {
		t.Fatalf("exit %d, want 1; stderr %s", code, k.errb.String())
	}
	k.wantStderr("Recording file cannot be looked at: " + k.wav())
}

// A socket that cannot be looked at is an error, not a socket that is not there.
func TestW12ASocketThatCannotBeLookedAtIsAnErrorNotAbsent(t *testing.T) {
	loop := filepath.Join(t.TempDir(), "loop")
	if err := os.Symlink("loop", loop); err != nil {
		t.Fatal(err)
	}
	if is, err := isSocket(filepath.Join(loop, "ydotool.socket")); is || err == nil {
		t.Fatalf("isSocket under a link loop = %v, %v; want false and an error", is, err)
	}
	if is, err := isSocket(filepath.Join(t.TempDir(), "absent")); is || err != nil {
		t.Fatalf("isSocket of an absent path = %v, %v; want false and no error", is, err)
	}
}

func TestW12AndW29ASocketThatCannotBeLookedAtIsNamedNotReportedMissing(t *testing.T) {
	k := newKit(t)
	k.missing = []string{"socket-unlookable"}
	if code := k.exec("-a"); code != 1 {
		t.Fatalf("exit %d", code)
	}
	k.wantStderr("[ERROR] ydotool socket cannot be looked at: " + k.socket)

	k = newKit(t)
	k.desktop()
	k.onState["TRANSCRIBING"] = func() { k.missing = append(k.missing, "socket-unlookable") }
	if code := k.exec("-a"); code != 1 {
		t.Fatalf("exit %d", code)
	}
	k.wantStderr("[ERROR] ydotool socket cannot be looked at: " + k.socket)
}
