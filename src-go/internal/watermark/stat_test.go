package watermark

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestM8AnImageThatCannotBeLookedAtIsNotReportedMissing(t *testing.T) {
	k := newKit(t)
	k.semantic()
	loop := filepath.Join(k.dir, "loop.jpg")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	if code := k.exec(loop); code != 2 {
		t.Fatalf("exit %d, want 2; stderr %q", code, k.errb.String())
	}
	got := k.errb.String()
	if strings.Contains(got, "no such file") || !strings.Contains(got, "cannot look at "+loop) {
		t.Fatalf("stderr %q must say the image cannot be looked at, not that it is missing", got)
	}
}

// loopIn makes a self-pointing link in the kit's directory, so a stat of anything under it fails
// with ELOOP: a path that cannot be looked at, which is not one that is not there.
func (k *kit) loopIn() string {
	k.t.Helper()
	loop := filepath.Join(k.dir, "loop")
	if err := os.Symlink("loop", loop); err != nil {
		k.t.Fatal(err)
	}
	return loop
}

func TestM6AnExiftoolConfigThatCannotBeLookedAtIsNotReportedMissing(t *testing.T) {
	k := newKit(t)
	loop := k.loopIn()
	k.env["WATERMARK_EXIFTOOL_CONFIG"] = filepath.Join(loop, "exif.config")
	if code := k.exec("a.jpg"); code != 5 || !strings.Contains(k.errb.String(), "cannot look at "+filepath.Join(loop, "exif.config")) {
		t.Fatalf("exit %d, stderr %q", code, k.errb.String())
	}
	if strings.Contains(k.errb.String(), "missing exiftool config") {
		t.Fatalf("stderr %q", k.errb.String())
	}
}

func TestM7AConfigLayerThatCannotBeLookedAtIsRefusedNotSkipped(t *testing.T) {
	k := newKit(t)
	k.semantic()
	loop := k.loopIn()
	k.sysConf = filepath.Join(loop, "defaults.conf")
	img := k.image("a.jpg", jpegBytes)
	if code := k.exec(img); code != 2 || !strings.Contains(k.errb.String(), "cannot look at "+k.sysConf) {
		t.Fatalf("exit %d, stderr %q", code, k.errb.String())
	}
}
