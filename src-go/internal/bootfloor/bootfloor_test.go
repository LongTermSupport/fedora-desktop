package bootfloor

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const mib = uint64(1) << 20

// A laptop's /boot: two kernels, the newer with the larger initramfs, the rescue image (larger
// than either, and never made again by a kernel update), the loader directory and a stray file.
func sampleBoot() []File {
	return []File{
		{Name: "vmlinuz-6.18.4-200.fc44.x86_64", Size: 17 * mib},
		{Name: "initramfs-6.18.4-200.fc44.x86_64.img", Size: 163 * mib},
		{Name: "System.map-6.18.4-200.fc44.x86_64", Size: 10 * mib},
		{Name: "config-6.18.4-200.fc44.x86_64", Size: 6 * mib},
		{Name: "vmlinuz-6.17.0-100.fc44.x86_64", Size: 16 * mib},
		{Name: "initramfs-6.17.0-100.fc44.x86_64.img", Size: 60 * mib},
		{Name: "System.map-6.17.0-100.fc44.x86_64", Size: 10 * mib},
		{Name: "config-6.17.0-100.fc44.x86_64", Size: 6 * mib},
		{Name: "vmlinuz-0-rescue-0123456789abcdef", Size: 17 * mib},
		{Name: "initramfs-0-rescue-0123456789abcdef.img", Size: 220 * mib},
		{Name: "symvers-6.18.4-200.fc44.x86_64.xz", Size: 1 * mib},
		{Name: "elf-memtest86+-5.31", Size: 1 * mib},
	}
}

func TestTheNewestSetIsOneKernelsFourFilesAndTheRescueImageIsNotOne(t *testing.T) {
	set, err := Newest(sampleBoot())
	if err != nil {
		t.Fatal(err)
	}
	if set.Version != "6.18.4-200.fc44.x86_64" || set.Bytes != 196*mib {
		t.Fatalf("want 6.18.4-200.fc44.x86_64 at 196 MiB (vmlinuz, initramfs, System.map, config), got %+v", set)
	}
}

func TestAKdumpImageCountsInItsKernelsSet(t *testing.T) {
	files := sampleBoot()[4:8]
	files = append(files, File{Name: "initramfs-6.17.0-100.fc44.x86_64kdump.img", Size: 120 * mib})
	set, err := Newest(files)
	if err != nil {
		t.Fatal(err)
	}
	if set.Version != "6.17.0-100.fc44.x86_64" || set.Bytes != 212*mib {
		t.Fatalf("want the kdump image folded into 6.17.0-100.fc44.x86_64 (212 MiB), got %+v", set)
	}
}

// After the nouveau omit the newest kernel's set is small (60 MiB initramfs) while the older
// sets still carry the 163 MiB one. The next kernel is built like the newest, so the newest set
// sizes the floor; sizing it by the largest would hold the first update after the fix, and a
// held kernel never rolls the large old sets off. Newest is by version order, numeric per
// component: 6.9 is older than 6.18, though it sorts after it as a string.
func TestTheNewestSetByVersionSizesTheFloorNotTheLargest(t *testing.T) {
	files := []File{
		{Name: "vmlinuz-6.9.12-100.fc44.x86_64", Size: 17 * mib},
		{Name: "initramfs-6.9.12-100.fc44.x86_64.img", Size: 163 * mib},
		{Name: "System.map-6.9.12-100.fc44.x86_64", Size: 10 * mib},
		{Name: "config-6.9.12-100.fc44.x86_64", Size: 6 * mib},
		{Name: "vmlinuz-6.18.4-200.fc44.x86_64", Size: 17 * mib},
		{Name: "initramfs-6.18.4-200.fc44.x86_64.img", Size: 60 * mib},
		{Name: "System.map-6.18.4-200.fc44.x86_64", Size: 10 * mib},
		{Name: "config-6.18.4-200.fc44.x86_64", Size: 6 * mib},
	}
	v, err := Judge(files, 250*mib)
	if err != nil {
		t.Fatal(err)
	}
	if v.Newest.Version != "6.18.4-200.fc44.x86_64" || v.Newest.Bytes != 93*mib {
		t.Fatalf("want 6.18.4-200.fc44.x86_64 at 93 MiB as the newest set, got %+v", v.Newest)
	}
	if v.Needed != 93*mib+93*mib/2 || !v.OK() {
		t.Fatalf("1.5 x 93 MiB is 139.5 MiB, so 250 MiB free passes; got %+v ok=%v", v, v.OK())
	}
	if !strings.Contains(v.Summary(), "the newest kernel set, 6.18.4-200.fc44.x86_64") {
		t.Fatalf("summary %q", v.Summary())
	}
}

func TestVersionOrderIsNumericPerComponent(t *testing.T) {
	cases := []struct{ older, newer string }{
		{"6.9.12-100.fc44.x86_64", "6.18.4-200.fc44.x86_64"},
		{"6.18.4-200.fc44.x86_64", "6.18.10-200.fc44.x86_64"},
		{"6.18.4-99.fc44.x86_64", "6.18.4-200.fc44.x86_64"},
		{"6.18.9-200.fc44.x86_64", "6.19.0-0.rc3.30.fc44.x86_64"},
		{"6.19.0-0.rc3.30.fc44.x86_64", "6.19.0-0.rc10.30.fc44.x86_64"},
		{"6.19.0-0.rc10.30.fc44.x86_64", "6.19.0-200.fc44.x86_64"},
		{"6.18.4-200.fc44.x86_64", "6.18.4-200.fc44.x86_64+debug"},
		{"6.18.4-200.fc44.x86_64+debug", "6.18.5-200.fc44.x86_64"},
	}
	for _, c := range cases {
		if compareVersions(c.older, c.newer) >= 0 || compareVersions(c.newer, c.older) <= 0 {
			t.Errorf("want %s older than %s", c.older, c.newer)
		}
	}
	if compareVersions("6.18.4-200.fc44.x86_64", "6.18.4-200.fc44.x86_64") != 0 {
		t.Error("a version equals itself")
	}
}

func TestTheNewestSetIgnoresTheRescueImageAndNamingOrder(t *testing.T) {
	files := []File{
		{Name: "vmlinuz-6.19.0-0.rc3.30.fc44.x86_64", Size: 2 * mib},
		{Name: "vmlinuz-0-rescue-0123456789abcdef", Size: 300 * mib},
		{Name: "vmlinuz-6.9.12-100.fc44.x86_64", Size: 5 * mib},
	}
	set, err := Newest(files)
	if err != nil {
		t.Fatal(err)
	}
	if set.Version != "6.19.0-0.rc3.30.fc44.x86_64" || set.Bytes != 2*mib {
		t.Fatalf("want the rc kernel 6.19.0 as newest, got %+v", set)
	}
}

func TestABootWithNoKernelSetHasNoNewestSet(t *testing.T) {
	_, err := Newest([]File{{Name: "vmlinuz-0-rescue-0123456789abcdef", Size: mib}, {Name: "grub2", Size: 0}})
	if !errors.Is(err, ErrNoKernel) {
		t.Fatalf("want ErrNoKernel, got %v", err)
	}
}

// No vmlinuz-<version> in /boot (a UKI, ostree, a container): no kernel set lands there, so
// no floor applies, and the verdict passes with a note saying why.
func TestABootWithNoKernelSetPassesWithANote(t *testing.T) {
	v, err := Judge([]File{{Name: "grub2", Size: 0}}, 1)
	if err != nil {
		t.Fatalf("no kernel set is a pass, not an error: %v", err)
	}
	if !v.OK() || !v.NoKernel {
		t.Fatalf("want a passing no-kernel verdict, got %+v", v)
	}
	if !strings.Contains(v.Summary(), "no kernel set in /boot") {
		t.Fatalf("summary %q", v.Summary())
	}
}

func TestTheFloorIsOneAndAHalfTimesTheNewestSet(t *testing.T) {
	v, err := Judge(sampleBoot(), 143*mib)
	if err != nil {
		t.Fatal(err)
	}
	if v.Needed != 294*mib || v.Free != 143*mib || v.OK() {
		t.Fatalf("want 294 MiB needed, 143 MiB free, below the floor; got %+v ok=%v", v, v.OK())
	}
	msg := v.Refusal()
	wants := []string{
		"/boot has 143 MiB free", "294 MiB", "196 MiB", "6.18.4-200.fc44.x86_64",
		"No kernel is removed automatically", "never the running one", "dnf upgrade --exclude='kernel*'",
	}
	for _, want := range wants {
		if !strings.Contains(msg, want) {
			t.Fatalf("want %q in the refusal %q", want, msg)
		}
	}
}

func TestFreeSpaceAtTheFloorIsEnough(t *testing.T) {
	v, err := Judge(sampleBoot(), 294*mib)
	if err != nil {
		t.Fatal(err)
	}
	if !v.OK() {
		t.Fatalf("exactly the floor free must pass: %+v", v)
	}
	if !strings.Contains(v.Summary(), "294 MiB free, floor 294 MiB") {
		t.Fatalf("summary %q", v.Summary())
	}
}

func TestAnOddSetRoundsTheFloorUp(t *testing.T) {
	v, err := Judge([]File{{Name: "vmlinuz-1", Size: 3}}, 4)
	if err != nil {
		t.Fatal(err)
	}
	if v.Needed != 5 || v.OK() {
		t.Fatalf("1.5 x 3 bytes is 4.5, so 5 are needed and 4 is short: %+v", v)
	}
}

func TestReadDirListsTheRegularFilesWithTheirSizes(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "vmlinuz-1"), []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "loader"), 0o700); err != nil {
		t.Fatal(err)
	}
	files, err := ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0] != (File{Name: "vmlinuz-1", Size: 3}) {
		t.Fatalf("want the one regular file, got %+v", files)
	}
}

func TestReadDirOfAMissingDirectoryIsAnError(t *testing.T) {
	_, err := ReadDir(filepath.Join(t.TempDir(), "none"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("want a not-exist error, got %v", err)
	}
}
