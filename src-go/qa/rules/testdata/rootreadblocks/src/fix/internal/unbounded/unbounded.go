// Package unbounded reads a checkout's files with no bound, or by name past its os.Root, every
// way the rule sees; and the bounded and root-confined forms it passes.
package unbounded

import (
	"bufio"
	"errors"
	"io"
	"os"
	"path/filepath"

	"fix/internal/fsx"
)

// ReadAll is review 3's defect: readUpTo's io.ReadAll of the file opened, with no limit.
func ReadAll(root *os.Root, name string) ([]byte, error) {
	f, err := fsx.OpenRegularIn(root, name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f) // want `io\.ReadAll reads f, a file in an untrusted directory, with no bound`
}

// Helper hands the file to a function of its own, which the rule cannot see bound it.
func Helper(root *os.Root, name string) ([]byte, error) {
	f, err := fsx.OpenRegularIn(root, name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readAny(f) // want `unbounded\.readAny reads f, a file in an untrusted directory, with no bound`
}

func readAny(r io.Reader) ([]byte, error) { return io.ReadAll(io.LimitReader(r, 1<<20)) }

// Copied copies the file whole.
func Copied(root *os.Root, w io.Writer) error {
	f, err := fsx.OpenRegularIn(root, "big")
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(w, f) // want `io\.Copy reads f, a file in an untrusted directory, with no bound`
	return err
}

// WrittenTo copies the file whole through its own method.
func WrittenTo(root *os.Root, w io.Writer) error {
	f, err := fsx.OpenRegularIn(root, "big")
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteTo(w) // want `os\.File\.WriteTo reads f, a file in an untrusted directory, with no bound`
	return err
}

// Scanned wraps the file in a reader the rule does not know.
func Scanned(root *os.Root) (int, error) {
	f, err := root.OpenFile("lines", os.O_RDONLY|0x800, 0)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	n := 0
	for s := bufio.NewScanner(f); s.Scan(); n++ { // want `bufio\.NewScanner reads f, a file in an untrusted directory, with no bound`
	}
	return n, nil
}

// Direct reads the open's result in the same expression.
func Direct(root *os.Root) ([]byte, error) {
	f, err := os.OpenInRoot("/checkout", "x")
	if err != nil {
		return nil, err
	}
	_ = root
	return io.ReadAll(f) // want `io\.ReadAll reads f, a file in an untrusted directory, with no bound`
}

// ByName opens the checkout as a root and then reads one of its files by name, past the root.
func ByName(checkout string) ([]byte, error) {
	root, err := os.OpenRoot(checkout)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return os.ReadFile(filepath.Join(checkout, "compose.yml")) // want `os\.ReadFile opens a path in checkout by name, past its os\.Root`
}

// ByNameLocal does it through a local.
func ByNameLocal(checkout string) (*os.File, error) {
	root, err := os.OpenRoot(checkout)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	p := checkout + "/.env"
	return os.Open(p) // want `os\.Open opens a path in checkout by name, past its os\.Root`
}

// Bounded is the fix: fsx.ReadUpTo, io.LimitReader, a fixed read, and the root's own methods.
func Bounded(root *os.Root, name string) ([]byte, error) {
	f, err := fsx.OpenRegularIn(root, name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if _, err := f.Stat(); err != nil {
		return nil, err
	}
	head := make([]byte, 16)
	if _, err := io.ReadFull(f, head); err != nil {
		return nil, err
	}
	if _, err := io.ReadAll(io.LimitReader(f, 1<<20)); err != nil {
		return nil, err
	}
	return fsx.ReadUpTo(f, name, 1<<20)
}

// Written opens files to write: a new one exclusively, and one write-only; neither is a read
// of what the directory holds, and the root's own directory is no file of it.
func Written(root *os.Root, chown func(*os.File) error) error {
	f, err := root.OpenFile("new", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if err := chown(f); err != nil {
		return err
	}
	g, err := root.OpenFile("log", os.O_WRONLY|os.O_APPEND|0x800, 0)
	if err != nil {
		return err
	}
	d, err := root.Open(".")
	if err != nil {
		return err
	}
	return errors.Join(chown(g), chown(d))
}

// Elsewhere reads a file by name in a directory it opened no root on.
func Elsewhere(state string) ([]byte, error) {
	return os.ReadFile(filepath.Join(state, "record"))
}
