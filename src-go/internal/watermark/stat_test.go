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
