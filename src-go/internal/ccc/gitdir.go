package ccc

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// maxConfigBytes bounds the folder's .git/config read: git init and ccc write a few lines.
const maxConfigBytes = 64 << 10

// allowedConfig is every key git init and ccc's own setup write in the folder's .git/config,
// with the values git writes for the core keys (nil: any value). Anything else is refused: a
// session that wrote .git/config could otherwise name a program the host's git runs.
var allowedConfig = map[string][]string{
	"core.repositoryformatversion": {"0"},
	"core.filemode":                {"true", "false"},
	"core.bare":                    {"false"},
	"core.logallrefupdates":        {"true"},
	"core.symlinks":                {"true", "false"},
	"core.ignorecase":              {"true", "false"},
	"user.name":                    nil,
	"user.email":                   nil,
}

// checkGitDir refuses the folder's .git unless it is what ccc made: a real folder (not a link,
// not a gitfile), not a linked work tree (no commondir), a config of only allowedConfig's keys,
// no hook but git's *.sample files, and no info/attributes beyond an empty one. No link is
// followed. It runs on the host before ccc's git touches the folder, because the folder was
// the container's to write.
func checkGitDir(folder string) error {
	gitDir := filepath.Join(folder, ".git")
	refuse := func(format string, args ...any) error {
		return fmt.Errorf("ccc will not run git on %s: %s; move %s aside and run ccc again, and ccc makes a new one (your files are kept)",
			folder, fmt.Sprintf(format, args...), gitDir)
	}
	info, err := os.Lstat(gitDir)
	if err != nil {
		return refuse("cannot look at .git (%v)", err)
	}
	if !info.IsDir() {
		return refuse(".git is not a real folder (%s)", info.Mode().Type())
	}
	if _, err := os.Lstat(filepath.Join(gitDir, "commondir")); !errors.Is(err, fs.ErrNotExist) {
		return refuse(".git/commondir is there, which points git at another repository")
	}
	config, err := readNoFollow(filepath.Join(gitDir, "config"), maxConfigBytes)
	if err != nil {
		return refuse("cannot read .git/config as a plain file (%v)", err)
	}
	if err := checkConfig(config); err != nil {
		return refuse(".git/config %v", err)
	}
	if err := checkHooks(filepath.Join(gitDir, "hooks")); err != nil {
		return refuse("%v", err)
	}
	if err := checkAttributes(filepath.Join(gitDir, "info")); err != nil {
		return refuse("%v", err)
	}
	return nil
}

// readNoFollow reads a regular file of at most limit bytes, refusing a link at its last name
// and anything that is not a regular file (a FIFO would block: O_NONBLOCK).
func readNoFollow(path string, limit int64) ([]byte, error) {
	f, err := os.OpenFile(filepath.Clean(path), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	data, err := readRegular(f, limit)
	if cerr := f.Close(); err == nil && cerr != nil {
		err = cerr
	}
	return data, err
}

func readRegular(f *os.File, limit int64) ([]byte, error) {
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file (%s)", info.Mode().Type())
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("larger than %d bytes", limit)
	}
	return data, nil
}

// checkConfig holds a git config text to allowedConfig, line by line and strictly: a section
// header alone on its line with no subsection, "key = value" or a bare key, comments and
// blank lines. A form git reads differently (a key after the header, a continued value) is
// refused rather than parsed.
func checkConfig(data []byte) error {
	section := ""
	lines := bufio.NewScanner(bytes.NewReader(data))
	for lines.Scan() {
		line := strings.TrimSpace(lines.Text())
		switch {
		case line == "" || line[0] == '#' || line[0] == ';':
			continue
		case strings.HasSuffix(line, `\`):
			return fmt.Errorf("has a continued line %q", line)
		case line[0] == '[':
			name, ok := strings.CutSuffix(line[1:], "]")
			if !ok || !isWord(name) {
				return fmt.Errorf("has a section header ccc does not write: %q", line)
			}
			section = strings.ToLower(name)
			continue
		}
		key, value, hasValue := strings.Cut(line, "=")
		key = strings.ToLower(section + "." + strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		if !hasValue {
			value = "true"
		}
		allowed, ok := allowedConfig[key]
		if !ok || section == "" {
			return fmt.Errorf("sets %s, which ccc does not write", key)
		}
		if allowed != nil && !slices.Contains(allowed, value) {
			return fmt.Errorf("sets %s = %q, which ccc does not write", key, value)
		}
	}
	if err := lines.Err(); err != nil {
		return fmt.Errorf("cannot be read line by line (%w)", err)
	}
	return nil
}

func isWord(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}

// checkHooks allows no hooks folder, or a real one holding only git's *.sample files.
func checkHooks(dir string) error {
	info, err := os.Lstat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("cannot look at .git/hooks (%w)", err)
	case !info.IsDir():
		return fmt.Errorf(".git/hooks is not a real folder (%s)", info.Mode().Type())
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("cannot list .git/hooks (%w)", err)
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".sample") || !e.Type().IsRegular() {
			return fmt.Errorf(".git/hooks holds %s, which is not one of git's sample files", e.Name())
		}
	}
	return nil
}

// checkAttributes allows no info folder, or a real one with no attributes file or an empty one.
func checkAttributes(infoDir string) error {
	info, err := os.Lstat(infoDir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("cannot look at .git/info (%w)", err)
	case !info.IsDir():
		return fmt.Errorf(".git/info is not a real folder (%s)", info.Mode().Type())
	}
	path := filepath.Join(infoDir, "attributes")
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	data, err := readNoFollow(path, 0)
	if err != nil {
		return fmt.Errorf(".git/info/attributes is not an empty plain file (%w)", err)
	}
	if len(data) != 0 {
		return errors.New(".git/info/attributes is not empty")
	}
	return nil
}
