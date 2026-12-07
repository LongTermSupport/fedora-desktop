// Package badseam hands on writers that write a file in place.
package badseam

import (
	"os"
	"path/filepath"

	"fix/internal/seamio"
)

// Env is a command's seams.
type Env struct {
	WriteFile func(path string, data []byte) error
}

// writePrivate is the defect: os.WriteFile truncates, then writes.
func writePrivate(path string, data []byte) error { // want writePrivate:`writes its parameter 0 in place`
	return os.WriteFile(path, data, 0o600)
}

// The defect: the in-place writer wired into the seam.
var defect = Env{WriteFile: writePrivate} // want `writePrivate writes the file it is given in place`

func create(path string, data []byte) error { // want create:`writes its parameter 0 in place`
	f, err := os.Create(filepath.Clean(path))
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		return err
	}
	return f.Close()
}

func truncate(path string, data []byte) error { // want truncate:`writes its parameter 0 in place`
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		return err
	}
	return f.Close()
}

// helper writes through another in-place writer.
func helper(data []byte, path string) error { // want helper:`writes its parameter 1 in place`
	return writePrivate(path, data)
}

type rooted struct{ root *os.Root }

func (r rooted) write(name string, data []byte) error { // want write:`writes its parameter 0 in place`
	return r.root.WriteFile(name, data, 0o600)
}

func use(write func(string, []byte) error) error { return write("x", nil) }

// Wired is every way a writer is handed on.
func Wired(r rooted) []error {
	var w func(string, []byte) error
	w = create // want `create writes the file it is given in place`
	return []error{
		use(truncate),           // want `truncate writes the file it is given in place`
		use(r.write),            // want `write writes the file it is given in place`
		use(seamio.WriteReport), // want `WriteReport writes the file it is given in place`
		use(func(p string, d []byte) error { // want `a function literal writes the file it is given in place`
			return os.WriteFile(p, d, 0o600)
		}),
		use(func(p string, d []byte) error { // want `a function literal writes the file it is given in place`
			return helper(d, p)
		}),
		use(w),
		defect.WriteFile("y", nil),
	}
}
