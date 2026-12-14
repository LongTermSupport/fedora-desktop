// Package store keeps a fetched skill version on disk with the last good one beside it (Plan
// 00014 Task 2.3). A version is written whole into a temporary directory in the store's own
// directory, renamed into place, and only then does the current link move to it by an atomic
// rename; a failed or partial write never touches the version in use.
//
// Layout: versions/<tag>/<skill files>, and two symlinks, current and previous, into versions/.
package store

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills"
)

// ErrNone is a store with no such version saved yet.
var ErrNone = errors.New("no such skill version is stored")

// ErrVersion is a version that is not a stable tag name, so it is no directory name.
var ErrVersion = errors.New("the version is not vMAJOR.MINOR.PATCH")

// ErrChanged is a version already stored with other content: a tag's text never changes.
var ErrChanged = errors.New("the version is stored with other content")

var versionRE = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

const (
	currentLink  = "current"
	previousLink = "previous"
	versionsDir  = "versions"
	tmpPrefix    = ".tmp-"
	linkPrefix   = ".link-"
	dirMode      = 0o755
	fileMode     = 0o644
)

// The file system calls whose failure the tests inject.
var (
	rename    = os.Rename
	symlink   = os.Symlink
	mkdirTemp = os.MkdirTemp
	readDir   = os.ReadDir
)

// Store is the directory the skill versions are kept in.
type Store struct {
	Dir string
}

// Current is the version in use.
func (s Store) Current() (skills.Skills, error) { return s.read(currentLink) }

// Previous is the last good version beside the current one.
func (s Store) Previous() (skills.Skills, error) { return s.read(previousLink) }

func (s Store) read(link string) (skills.Skills, error) {
	target, err := os.Readlink(filepath.Join(s.Dir, link))
	if errors.Is(err, os.ErrNotExist) {
		return skills.Skills{}, fmt.Errorf("%w: %s", ErrNone, link)
	}
	if err != nil {
		return skills.Skills{}, err
	}
	version := filepath.Base(target)
	if !versionRE.MatchString(version) {
		return skills.Skills{}, fmt.Errorf("%w: %s points at %q", ErrVersion, link, target)
	}
	return s.load(version)
}

func (s Store) load(version string) (skills.Skills, error) {
	set := skills.Skills{Version: version, Files: map[string][]byte{}}
	for _, name := range skills.Required {
		b, err := os.ReadFile(filepath.Join(s.Dir, versionsDir, version, filepath.FromSlash(name)))
		if err != nil {
			return skills.Skills{}, fmt.Errorf("the stored version %s is damaged: %w", version, err)
		}
		set.Files[name] = b
	}
	return set, set.Validate()
}

// Save stores set and makes it current, the version that was current becoming the previous one.
// Every error leaves the current version as it was.
func (s Store) Save(set skills.Skills) error {
	if err := set.Validate(); err != nil {
		return err
	}
	if !versionRE.MatchString(set.Version) {
		return fmt.Errorf("%w: %q", ErrVersion, set.Version)
	}
	if err := os.MkdirAll(filepath.Join(s.Dir, versionsDir), dirMode); err != nil {
		return err
	}
	if err := s.clearStale(); err != nil {
		return err
	}
	if err := s.place(set); err != nil {
		return err
	}
	if err := s.promote(set.Version); err != nil {
		return err
	}
	return s.prune()
}

// place makes versions/<tag>, or confirms the one there holds the same content.
func (s Store) place(set skills.Skills) error {
	final := filepath.Join(s.Dir, versionsDir, set.Version)
	if _, err := os.Stat(final); err == nil {
		have, err := s.load(set.Version)
		if err != nil {
			return err
		}
		for _, name := range skills.Required {
			if !bytes.Equal(have.Files[name], set.Files[name]) {
				return fmt.Errorf("%w: %s", ErrChanged, set.Version)
			}
		}
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	tmp, err := mkdirTemp(s.Dir, tmpPrefix)
	if err != nil {
		return err
	}
	if err := writeFiles(tmp, set); err != nil {
		return errors.Join(err, os.RemoveAll(tmp))
	}
	if err := rename(tmp, final); err != nil {
		return errors.Join(err, os.RemoveAll(tmp))
	}
	return nil
}

func writeFiles(dir string, set skills.Skills) error {
	for _, name := range skills.Required {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
			return err
		}
		if err := writeSynced(path, set.Files[name]); err != nil {
			return err
		}
	}
	return nil
}

func writeSynced(path string, b []byte) (err error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	if _, err = f.Write(b); err != nil {
		return err
	}
	return f.Sync()
}

// promote points current at version and previous at the version current was.
func (s Store) promote(version string) error {
	old, err := os.Readlink(filepath.Join(s.Dir, currentLink))
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return err
	case filepath.Base(old) == version:
		return nil
	default:
		if err := s.swapLink(previousLink, old); err != nil {
			return err
		}
	}
	return s.swapLink(currentLink, versionsDir+"/"+version)
}

// swapLink points the link name at target by renaming a new link over it.
func (s Store) swapLink(name, target string) error {
	tmp := filepath.Join(s.Dir, linkPrefix+name)
	if err := symlink(target, tmp); err != nil {
		return err
	}
	if err := rename(tmp, filepath.Join(s.Dir, name)); err != nil {
		return errors.Join(err, os.Remove(tmp))
	}
	return nil
}

// clearStale removes what an earlier interrupted Save left.
func (s Store) clearStale() error {
	entries, err := readDir(s.Dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), tmpPrefix) || strings.HasPrefix(e.Name(), linkPrefix) {
			if err := os.RemoveAll(filepath.Join(s.Dir, e.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

// prune removes the versions that are neither current nor previous.
func (s Store) prune() error {
	keep := map[string]bool{}
	for _, link := range []string{currentLink, previousLink} {
		target, err := os.Readlink(filepath.Join(s.Dir, link))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		keep[filepath.Base(target)] = true
	}
	entries, err := readDir(filepath.Join(s.Dir, versionsDir))
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !keep[e.Name()] {
			if err := os.RemoveAll(filepath.Join(s.Dir, versionsDir, e.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}
