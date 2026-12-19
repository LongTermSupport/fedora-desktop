package sysupdate

import (
	"context"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// usageOutput is `btrfs filesystem usage -b` with the unallocated figure in bytes, the shape
// btrfs-progs prints: the Overall block's "Device unallocated", then a section for each profile
// and for each device, whose own "Unallocated:" lines are not the figure.
func usageOutput(unallocated uint64) string {
	return "Overall:\n" +
		"    Device size:\t\t 1000204886016\n" +
		"    Device allocated:\t\t  500000000000\n" +
		"    Device unallocated:\t\t  " + itoa(unallocated) + "\n" +
		"    Used:\t\t\t  400000000000\n\n" +
		"/dev/nvme0n1p3, ID: 1\n" +
		"   Device size:\t\t 1000204886016\n" +
		"   Unallocated:\t\t  " + itoa(unallocated) + "\n"
}

func itoa(n uint64) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

func (w *tidyWorld) btrfsUnallocated(root uint64) {
	w.fake.On([]string{"btrfs", "filesystem", "usage", "-b", "/"}, execx.Result{Stdout: []byte(usageOutput(root))})
}

func TestTidyReportsTheUnallocatedSpaceOfEachBtrfsFilesystemOnce(t *testing.T) {
	w := newTidyWorld()
	w.btrfsUnallocated(120 * gib)
	failed := Tidy(context.Background(), w.env())
	if len(failed) != 0 {
		t.Fatalf("nothing should have failed: %v; stderr %q", failed, w.errOut.String())
	}
	if !w.fake.Called("btrfs filesystem usage -b /") {
		t.Fatalf("btrfs usage was not read for /; calls %v", w.lines())
	}
	if strings.Count(strings.Join(w.lines(), "\n"), "btrfs filesystem usage") != 1 {
		t.Fatalf("the /home subvolume shares /'s device, so btrfs is asked once; calls %v", w.lines())
	}
	out := w.errOut.String()
	if !strings.Contains(out, "/: 120.0 GiB unallocated (floor 50 GiB)") {
		t.Fatalf("want the figure and the floor in stderr %q", out)
	}
	if strings.Contains(out, "WARNING: / has only") && strings.Contains(out, "unallocated") {
		t.Fatalf("120 GiB is above the floor: %q", out)
	}
}

func TestUnallocatedSpaceUnderTheFloorIsWarnedLoudlyAndJournalled(t *testing.T) {
	w := newTidyWorld()
	w.btrfsUnallocated(30 * gib)
	failed := Tidy(context.Background(), w.env())
	if len(failed) != 0 {
		t.Fatalf("a low figure is a warning, not a failed part: %v", failed)
	}
	out := w.errOut.String()
	for _, want := range []string{
		"*** WARNING: / has only 30.0 GiB unallocated, under its floor of 50 GiB",
		"btrfs balance start -dusage=0 /",
		"reclaim",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("want %q in stderr %q", want, out)
		}
	}
	if !w.fake.Called("logger -t " + JournalTag + " -p user.err -- / has only 30.0 GiB unallocated, under its floor of 50 GiB; if its data chunks are mostly empty, the safe first step is btrfs balance start -dusage=0 / (it moves nothing and frees the empty chunks), then the monthly balance's rising usage list reclaims the rest; if they are full, reclaim shows what can go") {
		t.Fatalf("the warning must reach the next boot's report; calls %v", w.lines())
	}
}

func TestExactlyTheFloorIsNotWarned(t *testing.T) {
	w := newTidyWorld()
	w.btrfsUnallocated(50 * gib)
	Tidy(context.Background(), w.env())
	if strings.Contains(w.errOut.String(), "under its floor") {
		t.Fatalf("50 GiB is the floor, not under it: %q", w.errOut.String())
	}
}

// A figure that cannot be read is a failed part, never a quiet pass.
func TestABtrfsUsageThatCannotBeReadIsAFailedPart(t *testing.T) {
	w := newTidyWorld()
	w.fake.On([]string{"btrfs", "filesystem", "usage", "-b", "/"}, execx.Result{ExitCode: 1, Stderr: []byte("ERROR: cannot access '/': Permission denied\n")})
	failed := Tidy(context.Background(), w.env())
	if strings.Join(failed, ",") != "btrfs unallocated report" {
		t.Fatalf("failed %v", failed)
	}
}

func TestBtrfsUsageWithNoUnallocatedLineIsAFailedPart(t *testing.T) {
	w := newTidyWorld()
	w.fake.On([]string{"btrfs", "filesystem", "usage", "-b", "/"}, execx.Result{Stdout: []byte("Overall:\n    Device size:\t\t 100\n")})
	failed := Tidy(context.Background(), w.env())
	if strings.Join(failed, ",") != "btrfs unallocated report" {
		t.Fatalf("failed %v", failed)
	}
}

func TestAHostWithNoBtrfsFilesystemRunsNoBtrfsCommand(t *testing.T) {
	w := newTidyWorld()
	w.files[MountInfo] = "24 22 259:4 / /data\\040disk rw,relatime shared:3 - ext4 /dev/sda1 rw\n"
	Tidy(context.Background(), w.env())
	for _, line := range w.lines() {
		if strings.HasPrefix(line, "btrfs ") {
			t.Fatalf("no btrfs filesystem here, yet %q ran", line)
		}
	}
}
