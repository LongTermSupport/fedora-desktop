// The rule galaxy-requirement-unpinned (issue #342): every Ansible collection or role this
// repository installs names its own source repository and a full commit, so no install depends on
// the Galaxy index or on a name that can move. It reads every tracked requirements file, and every
// `ansible-galaxy ... install` in a Dockerfile, workflow or shell script; a command built from a
// list in a playbook or in Go is outside what it reads.
package toolchain

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
	"go.yaml.in/yaml/v3"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/repofiles"
)

var (
	fullCommit  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	pinnedGit   = regexp.MustCompile(`^git\+https://[^,\s]+,[0-9a-f]{40}$`)
	galaxyWords = regexp.MustCompile(`\bansible-galaxy\s+(?:(?:collection|role)\s+)?install\b(.*)`)
	quoted      = regexp.MustCompile(`"[^"\n]*"|'[^'\n]*'`)
)

// withoutMessages drops each quoted text that holds a space: it is a message, and no requirement
// holds one. A command handed to a shell as one quoted text is therefore not read.
func withoutMessages(line string) string {
	return quoted.ReplaceAllStringFunc(line, func(text string) string {
		if strings.ContainsAny(text, " \t") {
			return ""
		}
		return text
	})
}

type galaxyEntry struct {
	Name    string `yaml:"name"`
	Src     string `yaml:"src"`
	SCM     string `yaml:"scm"`
	Type    string `yaml:"type"`
	Version string `yaml:"version"`
}

type galaxyRequirements struct {
	Roles       []galaxyEntry `yaml:"roles"`
	Collections []galaxyEntry `yaml:"collections"`
}

func isSourceURL(s string) bool {
	return strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "git@")
}

// unpinnedRequirements names each entry of a requirements file that has no source repository of
// its own or no full commit.
func unpinnedRequirements(data []byte) ([]string, error) {
	var req galaxyRequirements
	if err := yaml.Unmarshal(data, &req); err != nil {
		return nil, fmt.Errorf("parse requirements: %w", err)
	}
	var found []string
	for _, role := range req.Roles {
		if role.SCM != "git" || !isSourceURL(role.Src) || !fullCommit.MatchString(role.Version) {
			found = append(found, "role "+role.Name+role.Src)
		}
	}
	for _, c := range req.Collections {
		if c.Type != "git" || !isSourceURL(c.Name) || !fullCommit.MatchString(c.Version) {
			found = append(found, "collection "+c.Name)
		}
	}
	return found, nil
}

// galaxyInstalls returns, for each install command of a script, its arguments that are not flags,
// and whether it reads a requirements file instead.
func galaxyInstalls(script string) []galaxyInstall {
	var lines []string
	for _, line := range strings.Split(script, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") {
			lines = append(lines, line)
		}
	}
	joined := strings.ReplaceAll(strings.Join(lines, "\n"), "\\\n", " ")
	var installs []galaxyInstall
	for _, line := range strings.Split(joined, "\n") {
		match := galaxyWords.FindStringSubmatch(withoutMessages(line))
		if match == nil {
			continue
		}
		installs = append(installs, parseInstall(commandWords(match[1])))
	}
	return installs
}

// commandWords are the words of one command, unquoted, up to where the shell would end it.
func commandWords(rest string) []string {
	var words []string
	for _, field := range strings.Fields(rest) {
		word := strings.Trim(field, `"'`)
		if slices.Contains([]string{"&&", "||", ";", "|"}, word) || strings.HasPrefix(word, "2>") {
			break
		}
		words = append(words, word)
	}
	return words
}

func parseInstall(words []string) galaxyInstall {
	var install galaxyInstall
	for i := 0; i < len(words); i++ {
		flag, value, joinedValue := strings.Cut(words[i], "=")
		takesFile := slices.Contains([]string{"-r", "--role-file", "--requirements-file"}, flag)
		takesValue := takesFile || slices.Contains(flagsWithValue, flag)
		if takesValue && !joinedValue && i+1 < len(words) {
			i++
			value = words[i]
		}
		switch {
		case takesFile:
			install.fromFile = true
			if !isReadRequirements(value) {
				install.unread = append(install.unread, "-r "+value)
			}
		case !takesValue && !strings.HasPrefix(words[i], "-"):
			install.named = append(install.named, words[i])
		}
	}
	return install
}

type galaxyInstall struct {
	named    []string
	unread   []string
	fromFile bool
}

// flagsWithValue take the next word, which is therefore not a requirement. The value of a flag
// not listed here is read as a name, and so refused.
var flagsWithValue = []string{
	"-p", "--collections-path", "--roles-path", "-s", "--server", "--token", "--api-key",
	"--timeout", "--keyring",
}

// isReadRequirements says whether this rule reads the file an install names: a requirements file
// by name, at a path within the tree.
func isReadRequirements(file string) bool {
	return isRequirementsFile(file) && !path.IsAbs(file) && !strings.Contains(file, "$") &&
		!strings.HasPrefix(path.Clean(file), "..")
}

func unpinnedInstalls(script string) []string {
	var found []string
	for _, install := range galaxyInstalls(script) {
		found = append(found, install.unread...)
		for _, name := range install.named {
			if !pinnedGit.MatchString(name) {
				found = append(found, name)
			}
		}
		if !install.fromFile && len(install.named) == 0 {
			found = append(found, "an install that names nothing")
		}
	}
	return found
}

func isRequirementsFile(rel string) bool {
	base := path.Base(rel)
	return strings.HasPrefix(base, "requirements") && (path.Ext(base) == ".yml" || path.Ext(base) == ".yaml")
}

func isInstallScript(rel string) bool {
	base := path.Base(rel)
	switch {
	case strings.Contains(base, "Dockerfile"):
		return true
	case path.Dir(rel) == ".github/workflows":
		return path.Ext(base) == ".yml" || path.Ext(base) == ".yaml"
	case path.Ext(base) == ".bash" || path.Ext(base) == ".sh":
		return !strings.HasPrefix(base, "test-") && !strings.HasPrefix(rel, "tests/")
	}
	return false
}

func TestEveryGalaxyRequirementIsPinned(t *testing.T) {
	root, err := filepath.EvalSymlinks(repoRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	tracked, err := repofiles.List(proc.OS{}, root, "tracked-files")
	if err != nil {
		t.Fatal(err)
	}
	requirements, scripts := 0, 0
	for _, rel := range tracked {
		if !isRequirementsFile(rel) && !isInstallScript(rel) {
			continue
		}
		data, readErr := os.ReadFile(filepath.Join(root, rel))
		if readErr != nil {
			t.Fatal(readErr)
		}
		var found []string
		if isRequirementsFile(rel) {
			requirements++
			if found, err = unpinnedRequirements(data); err != nil {
				t.Fatalf("%s: %v", rel, err)
			}
		} else {
			scripts++
			found = unpinnedInstalls(string(data))
		}
		for _, what := range found {
			t.Errorf("%s: galaxy-requirement-unpinned: %s (name the source repository and a full commit)", rel, what)
		}
	}
	if requirements == 0 || scripts == 0 {
		t.Fatalf("read %d requirements files and %d scripts: the rule judged nothing of one kind", requirements, scripts)
	}
}

func TestGalaxyPinRuleOnMadeUpFiles(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"
	collection := func(name, kind, version string) string {
		return "collections:\n  - name: " + name + "\n    type: " + kind + "\n    version: \"" + version + "\"\n"
	}
	url := "https://example.com/org/repo.git"
	for label, c := range map[string]struct {
		file string
		want int
	}{
		"a source and a full commit":   {collection(url, "git", sha), 0},
		"a short commit":               {collection(url, "git", sha[:12]), 1},
		"a branch":                     {collection(url, "git", "main"), 1},
		"a tag":                        {collection(url, "git", "1.2.3"), 1},
		"a version range":              {collection("community.general", "git", ">=1.0.0,<2.0.0"), 1},
		"a name with no source":        {"collections:\n  - name: community.general\n    version: " + sha + "\n", 1},
		"a bare name":                  {"collections:\n  - name: community.general\n", 1},
		"a pinned role":                {"roles:\n  - src: " + url + "\n    scm: git\n    version: " + sha + "\n", 0},
		"a role from the index":        {"roles:\n  - name: org.role\n", 1},
		"a role at a moving reference": {"roles:\n  - src: " + url + "\n    scm: git\n    version: master\n", 1},
	} {
		found, err := unpinnedRequirements([]byte(c.file))
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		if len(found) != c.want {
			t.Errorf("%s: %d findings, want %d: %q", label, len(found), c.want, found)
		}
	}
	for label, c := range map[string]struct {
		script string
		want   int
	}{
		"a requirements file":    {"RUN ansible-galaxy collection install -r requirements.yml", 0},
		"a pinned repository":    {`RUN ansible-galaxy collection install "git+` + url + "," + sha + `"`, 0},
		"a range over two lines": {"RUN ansible-galaxy collection install \\\n    \"a.b>=1,<2\" \\\n    \"c.d\"", 2},
		"a repository, no commit": {
			"ansible-galaxy collection install git+" + url, 1,
		},
		"a role by name":    {"ansible-galaxy role install org.role", 1},
		"a comment":         {"# ansible-galaxy collection install a.b", 0},
		"a message":         {`error "ansible-galaxy install failed: see above"`, 0},
		"a message inside":  {`echo "run: ansible-galaxy install -r requirements.yml" >&2`, 0},
		"a quoted range":    {`ansible-galaxy collection install ">= 1"`, 1},
		"a following chain": {"ansible-galaxy install -r requirements.yml && echo done", 0},

		"a requirements file in a folder": {
			"ansible-galaxy install --requirements-file=ci/requirements-ci.yaml", 0,
		},
		"a file the rule does not read": {"ansible-galaxy install -r collections.yml", 1},
		"a file outside the tree":       {"ansible-galaxy install -r /x/requirements.yml", 1},
		"a file held in a variable":     {`ansible-galaxy install -r "$FILE"`, 1},
		"an unread file, long form":     {"ansible-galaxy install --role-file=roles.yml", 1},
		"a collections path": {
			"ansible-galaxy install -r requirements.yml --collections-path /x", 0,
		},
		"a name beside a collections path": {
			"ansible-galaxy collection install a.b --collections-path /x", 1,
		},
		"the other flags that take a value": {
			"ansible-galaxy install -r requirements.yml --roles-path /x -s g --server u --token t", 0,
		},
		"a name beside those flags": {
			"ansible-galaxy install --roles-path /x -s g --token t org.role", 1,
		},
		"a pinned repository without .git": {
			"ansible-galaxy install git+https://example.com/org/repo," + sha, 0,
		},
		"a branch of a repository without it": {
			"ansible-galaxy collection install git+https://example.com/org/repo,main", 1,
		},
		"a repository over http": {"ansible-galaxy install git+http://example.com/r.git," + sha, 1},
		"a commit one short":     {"ansible-galaxy install git+" + url + "," + sha[:39], 1},
		"a commit one long":      {"ansible-galaxy install git+" + url + "," + sha + "0", 1},
		"a commit in upper case": {"ansible-galaxy install git+" + url + "," + strings.ToUpper(sha), 1},
		"a branch":               {"ansible-galaxy install git+" + url + ",main", 1},
		"a flag not listed":      {"ansible-galaxy install -r requirements.yml --unlisted /x", 1},
	} {
		if found := unpinnedInstalls(c.script); len(found) != c.want {
			t.Errorf("%s: %d findings, want %d: %q", label, len(found), c.want, found)
		}
	}
}

// pinnedSet is the url,commit of every collection a requirements file names.
func pinnedSet(t *testing.T, data []byte) []string {
	t.Helper()
	var req galaxyRequirements
	if err := yaml.Unmarshal(data, &req); err != nil {
		t.Fatal(err)
	}
	var set []string
	for _, c := range req.Collections {
		set = append(set, "git+"+c.Name+","+c.Version)
	}
	slices.Sort(set)
	return set
}

func readRepoFile(t *testing.T, rel string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), rel))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// The project image is rebuilt only when its Dockerfile changes, so it repeats the commits and
// this holds them to requirements.yml.
func TestProjectImageInstallsWhatRequirementsName(t *testing.T) {
	var named []string
	for _, install := range galaxyInstalls(string(readRepoFile(t, ".claude/ccy/Dockerfile"))) {
		named = append(named, install.named...)
	}
	slices.Sort(named)
	if want := pinnedSet(t, readRepoFile(t, "requirements.yml")); !slices.Equal(named, want) {
		t.Errorf("the project Dockerfile installs %q, requirements.yml names %q", named, want)
	}
}

// The self-update play looks for each collection's installed directory. A git requirement's name
// is its repository, so the play maps each one to the collection it installs.
func TestSelfUpdatePlayKnowsEveryCollection(t *testing.T) {
	text := string(readRepoFile(t, "playbooks/imports/optional/common/play-self-update.yml"))
	var plays []struct {
		Vars struct {
			Names map[string]string `yaml:"self_update_collection_names"`
		} `yaml:"vars"`
	}
	if err := yaml.Unmarshal([]byte(text), &plays); err != nil || len(plays) == 0 {
		t.Fatalf("play-self-update.yml: %v (%d plays)", err, len(plays))
	}
	want := map[string]string{
		"https://github.com/ansible-collections/community.general.git":                     "community.general",
		"https://github.com/ansible-collections/ansible.posix.git":                         "ansible.posix",
		"https://github.com/ansible-collections/community.library_inventory_filtering.git": "community.library_inventory_filtering_v1",
	}
	var req galaxyRequirements
	if err := yaml.Unmarshal(readRepoFile(t, "requirements.yml"), &req); err != nil {
		t.Fatal(err)
	}
	for _, c := range req.Collections {
		if got := plays[0].Vars.Names[c.Name]; got == "" || got != want[c.Name] {
			t.Errorf("self_update_collection_names[%q] = %q, want %q", c.Name, got, want[c.Name])
		}
	}
	if !strings.Contains(text, "map('extract', self_update_collection_names)") {
		t.Error("the play does not look up each collection's installed name through self_update_collection_names")
	}
}
