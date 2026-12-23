// Package seamio writes files at paths its callers name.
package seamio

import (
	"os"
	"path/filepath"
)

// WriteReport writes data at path in place, truncating what is there.
func WriteReport(path string, data []byte) error { // want WriteReport:`writes its parameter 0 in place`
	return os.WriteFile(path, data, 0o600)
}

// Replace writes data beside path and renames it over path.
func Replace(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".tmp.*")
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
