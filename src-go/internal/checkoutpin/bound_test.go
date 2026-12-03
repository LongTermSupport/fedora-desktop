package checkoutpin

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/fsx"
)

// sparse makes name in dir a sparse file of size bytes: it costs a container nothing to plant,
// and would not fit in memory were it read whole.
func sparse(t *testing.T, dir, name string, size int64) {
	t.Helper()
	write(t, dir, name, "")
	if err := os.Truncate(filepath.Join(dir, name), size); err != nil {
		t.Fatal(err)
	}
}

// Review 3, item 2: every read of the compose walk is bounded at the read. A compose file, an
// included one, an env_file and the .env, each a sparse 1 TiB file, are refused naming the file,
// never read whole (the test would run out of memory or time were they).
func TestComposeReadRefusesAHugeFile(t *testing.T) {
	const huge = 1 << 40
	for name, plant := range map[string]func(dir string){
		"compose file": func(dir string) { sparse(t, dir, "compose.yml", huge) },
		"included": func(dir string) {
			write(t, dir, "compose.yml", "include: [more.yml]\n")
			sparse(t, dir, "more.yml", huge)
		},
		"env_file": func(dir string) {
			write(t, dir, "compose.yml", "services:\n  a:\n    image: x\n    env_file: big.env\n")
			sparse(t, dir, "big.env", huge)
		},
		".env": func(dir string) {
			write(t, dir, "compose.yml", "services: {}\n")
			sparse(t, dir, ".env", huge)
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := checkout(t)
			plant(dir)
			_, _, _, err := ComposeRead(dir)
			if !errors.Is(err, fsx.ErrTooLarge) {
				t.Fatalf("a 1 TiB file was not refused as too large: %v", err)
			}
		})
	}
}

// The bounds: a compose file at maxComposeFileBytes is read, one byte more is refused, a .env
// over MaxFileBytes is refused, and files each under their bound but over maxComposeBytes in
// all are refused naming the total.
func TestComposeReadBounds(t *testing.T) {
	dir := checkout(t)
	body := "services: {}\n"
	write(t, dir, "compose.yml", body+"#"+strings.Repeat("x", maxComposeFileBytes-len(body)-2)+"\n")
	if _, _, _, err := ComposeRead(dir); err != nil {
		t.Fatalf("a compose file at the bound: %v", err)
	}
	write(t, dir, "compose.yml", body+"#"+strings.Repeat("x", maxComposeFileBytes-len(body)-1)+"\n")
	if _, _, _, err := ComposeRead(dir); !errors.Is(err, fsx.ErrTooLarge) {
		t.Fatalf("a compose file one byte over: %v", err)
	}

	env := checkout(t)
	write(t, env, "compose.yml", body)
	sparse(t, env, ".env", MaxFileBytes+1)
	if _, _, _, err := ComposeRead(env); !errors.Is(err, fsx.ErrTooLarge) {
		t.Fatalf("a .env over MaxFileBytes: %v", err)
	}

	total := checkout(t)
	var refs []string
	for i := range maxComposeBytes/maxComposeFileBytes + 1 {
		name := "e" + strings.Repeat("x", i) + ".env"
		refs = append(refs, name)
		write(t, total, name, strings.Repeat("#", maxComposeFileBytes-1)+"\n")
	}
	write(t, total, "compose.yml", "services:\n  a:\n    image: x\n    env_file: ["+strings.Join(refs, ", ")+"]\n")
	_, _, _, err := ComposeRead(total)
	if !errors.Is(err, fsx.ErrTooLarge) || !strings.Contains(err.Error(), "in all") {
		t.Fatalf("files over the total: %v", err)
	}
}

// The mounts file and the saved launch choices are held to MaxFileBytes too.
func TestFileDigestRefusesAHugeFile(t *testing.T) {
	for _, name := range []string{Mounts, LastLaunch} {
		dir := checkout(t)
		sparse(t, dir, name, 1<<40)
		if _, _, _, err := fileDigest(dir, name); !errors.Is(err, fsx.ErrTooLarge) || !strings.Contains(err.Error(), name) {
			t.Fatalf("%s at 1 TiB: %v", name, err)
		}
	}
}
