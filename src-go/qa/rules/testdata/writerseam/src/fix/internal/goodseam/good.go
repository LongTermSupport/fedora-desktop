// Package goodseam hands on only writers that replace a file whole.
package goodseam

import (
	"os"

	"fix/internal/seamio"
)

// Env is a command's seams.
type Env struct {
	WriteFile func(path string, data []byte) error
}

var replaced = Env{WriteFile: seamio.Replace}

func exclusive(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		return err
	}
	return f.Close()
}

func appendTo(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		return err
	}
	return f.Close()
}

// inPlace writes in place, and is only ever called by name.
func inPlace(path string, data []byte) error { // want inPlace:`writes its parameter 0 in place`
	return os.WriteFile(path, data, 0o600)
}

func use(write func(string, []byte) error) error { return write("x", nil) }

// Wired is the clean forms.
func Wired() []error {
	return []error{
		use(exclusive),
		use(appendTo),
		inPlace("z", nil),
		seamio.WriteReport("w", nil),
		func(p string, d []byte) error { return os.WriteFile(p, d, 0o600) }("v", nil),
		replaced.WriteFile("u", nil),
	}
}
