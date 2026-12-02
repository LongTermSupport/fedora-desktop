package checkoutpin

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// resolveSource is the real path a mounts source names (K8): every link on the way followed.
// A source not there yet resolves through its nearest existing directory, with the rest of
// its path as written, so a source made later as that directory is the same source and one
// made as a link is not. there is whether the source itself exists.
func resolveSource(src string) (resolved string, there bool, err error) {
	resolved, err = filepath.EvalSymlinks(src)
	if err == nil {
		return resolved, true, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", false, err
	}
	rest := filepath.Base(src)
	for dir := filepath.Dir(src); ; dir = filepath.Dir(dir) {
		realDir, err := filepath.EvalSymlinks(dir)
		if err == nil {
			return filepath.Join(realDir, rest), false, nil
		}
		if !errors.Is(err, fs.ErrNotExist) || dir == "/" {
			return "", false, err
		}
		rest = filepath.Join(filepath.Base(dir), rest)
	}
}

// writableSource is a host path a container of this launch may write, and what lets it.
type writableSource struct {
	path, by string
	line     int
}

// extraWritable are CCY_EXTRA_MOUNTS' read-write host sources, each resolved; a source that
// does not resolve binds nothing to write. The launcher hands the words (split on blanks) to the
// engine's run, so each spelling podman and docker read as a bind is read here: -v and --volume
// with the value as the next word, joined (-vSRC) or after = (-v=SRC, --volume=SRC), and
// --mount (alike) with type=bind and src= or source=. A word it cannot read is refused, never
// skipped, so a spelling it does not know cannot hide a read-write bind (Plan 00266 security
// review 2, N3).
func extraWritable(extra string) ([]writableSource, error) {
	var out []writableSource
	fields := strings.Fields(extra)
	for i := 0; i < len(fields); i++ {
		flag, value, joined := extraFlag(fields[i])
		if flag == "" {
			return nil, fmt.Errorf("CCY_EXTRA_MOUNTS holds %q, which ccy cannot judge: give each mount as -v SRC:DST[:OPTS] or --mount type=bind,src=SRC,dst=DST", fields[i])
		}
		if !joined {
			if i+1 == len(fields) {
				return nil, fmt.Errorf("CCY_EXTRA_MOUNTS ends with %s and no value", fields[i])
			}
			i++
			value = fields[i]
		}
		src, err := extraSource(flag, value)
		if err != nil {
			return nil, fmt.Errorf("CCY_EXTRA_MOUNTS %s %s: %w", flag, value, err)
		}
		if src == "" {
			continue
		}
		realPath, err := filepath.EvalSymlinks(src)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("CCY_EXTRA_MOUNTS source %s cannot be resolved: %w", src, err)
		}
		out = append(out, writableSource{path: realPath, by: "CCY_EXTRA_MOUNTS"})
	}
	return out, nil
}

// extraFlag is a CCY_EXTRA_MOUNTS word's flag (-v or --mount; "" for any other word), and its
// value when the word holds it.
func extraFlag(word string) (flag, value string, joined bool) {
	for _, f := range []struct{ spelling, flag string }{{"--volume", "-v"}, {"--mount", "--mount"}} {
		if word == f.spelling {
			return f.flag, "", false
		}
		if v, ok := strings.CutPrefix(word, f.spelling+"="); ok {
			return f.flag, v, true
		}
	}
	if word == "-v" {
		return "-v", "", false
	}
	if v, ok := strings.CutPrefix(word, "-v"); ok && !strings.HasPrefix(v, "-") {
		return "-v", strings.TrimPrefix(v, "="), true
	}
	return "", "", false
}

// extraSource is the host path a -v or --mount value binds read-write, "" for one read-only or
// not a host path (a named volume, a tmpfs).
func extraSource(flag, value string) (string, error) {
	if flag == "-v" {
		parts := strings.Split(value, ":")
		if len(parts) < 2 || parts[0] == "" {
			return "", errors.New("is not SRC:DST[:OPTS]")
		}
		if !strings.HasPrefix(parts[0], "/") {
			return "", namedVolume(parts[0])
		}
		if len(parts) > 2 && slices.Contains(strings.Split(parts[2], ","), "ro") {
			return "", nil
		}
		return parts[0], nil
	}
	return mountSource(value)
}

// volumeName is a name podman and docker take as a named volume's ([a-zA-Z0-9][a-zA-Z0-9_.-]*).
var volumeName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

// namedVolume refuses a -v source that is neither an absolute path nor a volume name: ./x, ../x
// and . are binds the engine resolves from the launcher's directory, the checkout a container
// writes, and ~ and $HOME reach no shell to expand them, so ccy cannot tell what they bind
// (Plan 00266 security review 3, item 4).
func namedVolume(src string) error {
	if volumeName.MatchString(src) {
		return nil
	}
	return fmt.Errorf("binds %s, which is not an absolute host path: give the source as one", src)
}

// mountSource is extraSource for a --mount value: type=bind with src= or source=, unless
// readonly, ro, readonly=true or ro=true. A key it does not know is refused.
func mountSource(value string) (string, error) {
	kind, src, readOnly := "volume", "", false
	for _, kv := range strings.Split(value, ",") {
		k, v, hasValue := strings.Cut(kv, "=")
		switch k {
		case "type":
			kind = v
		case "src", "source":
			src = v
		case "dst", "destination", "target", "relabel", "bind-propagation", "U", "z", "Z", "chown", "idmap", "tmpfs-size", "tmpfs-mode", "notmpcopyup", "volume-nocopy":
		case "readonly", "ro":
			readOnly = !hasValue || v == "true" || v == "1"
		default:
			return "", fmt.Errorf("has the key %q, which ccy cannot judge", k)
		}
	}
	switch {
	case kind != "bind":
		return "", nil
	case src == "":
		return "", errors.New("is a bind with no src=")
	case !filepath.IsAbs(src):
		return "", fmt.Errorf("binds %s, which is not an absolute host path: give the source as one", src)
	case readOnly:
		return "", nil
	}
	return src, nil
}

// writableProblem is why a resolved source lies where a container of this launch could write
// a part of it, and so make that part a link to any host path; "" when it does not. A source
// is judged against every other writable source, never against its own line.
func writableProblem(resolved string, line int, writable []writableSource) string {
	for _, w := range writable {
		if w.line == line && w.by == "" {
			continue
		}
		if resolved == w.path || under(resolved, w.path) {
			by := w.by
			if by == "" {
				by = Mounts + " line " + strconv.Itoa(w.line)
			}
			return "host path " + resolved + " is inside " + w.path + ", which a container of this launch writes (" + by +
				", read-write), so it could make a part of the path a link to any host path"
		}
	}
	return ""
}

// mountsApproval is the digest a mounts approval records (K8): the file's bytes and, for each
// mount, where its source resolves, so a link on the way retargeted after the approval is a
// change like any other.
func mountsApproval(content []byte, mounts []Mount, resolved []string) string {
	text := string(content)
	for i, m := range mounts {
		text += "\x00" + strconv.Itoa(m.Line) + "\x00" + resolved[i]
	}
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// realDenied is the home directory's real path and the deny list a resolved source is judged
// against: Denied as written and Denied again from the real paths of the home directory, of
// extra and of the shared temporary directories. A source is judged where it resolves, so a
// list built only from a home reached through a link (/home a link to /var/home) would match
// nothing (Plan 00266 security review 2, N2).
func realDenied(home string, extra []string) (realHome string, denied []string, err error) {
	realHome, _, err = resolveSource(home)
	if err != nil {
		return "", nil, fmt.Errorf("the home directory %s cannot be resolved: %w", home, err)
	}
	var realExtra []string
	for _, p := range slices.Concat(extra, sharedTmpDirs) {
		r, _, err := resolveSource(p)
		if err != nil {
			return "", nil, fmt.Errorf("%s cannot be resolved: %w", p, err)
		}
		realExtra = append(realExtra, r)
	}
	return realHome, slices.Concat(Denied(home, extra), Denied(realHome, realExtra)), nil
}
