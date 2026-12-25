package toolchain

import (
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

// A pull request into a release line needs a title that is a conventional commit header
// (pr-title.yml, a required check), and that holds for the release pull request too: the workflow
// and scripts/release.bash both open one. Its title must also release nothing itself, so its type
// is neither feat nor fix (src-go/internal/releasever).

const releaseScript = "scripts/release.bash"

var (
	// titleHeader is the line of pr-title.yml that holds the check's own pattern.
	titleHeader = regexp.MustCompile(`(?m)^\s*header='(.+)'$`)
	// openedTitle is the title of a pull request opened on one line, or on the first line of a
	// command that goes on.
	openedTitle = regexp.MustCompile(`gh pr create [^\n]*--title "([^"]*)"`)
	// releasing is a title that would itself make a release.
	releasing = regexp.MustCompile(`(?i)^(feat|fix)\b`)

	titleVersion = strings.NewReplacer("${version}", "44.2.0", "$VERSION", "44.2.0")
)

// releaseTitleFindings is what is wrong with the title of each release pull request opened.
func releaseTitleFindings(root fs.FS) ([]string, error) {
	check, err := fs.ReadFile(root, prTitleWorkflow)
	if err != nil {
		return nil, err
	}
	line := titleHeader.FindSubmatch(check)
	if line == nil {
		return nil, fmt.Errorf("%s holds no header='...' pattern", prTitleWorkflow)
	}
	header, err := regexp.Compile(string(line[1]))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", prTitleWorkflow, err)
	}
	var findings []string
	for _, file := range []string{releaseWorkflow, releaseScript} {
		text, err := fs.ReadFile(root, file)
		if err != nil {
			return nil, err
		}
		titles := openedTitle.FindAllSubmatch(text, -1)
		if len(titles) != strings.Count(string(text), "gh pr create ") || len(titles) == 0 {
			return nil, fmt.Errorf("%s: a gh pr create whose --title is not read here, or none at all", file)
		}
		for _, found := range titles {
			title := titleVersion.Replace(string(found[1]))
			switch {
			case strings.Contains(title, "$"):
				return nil, fmt.Errorf("%s: the title %q holds a variable this test does not know", file, title)
			case !header.MatchString(title):
				findings = append(findings, fmt.Sprintf("%s: the title check refuses %q", file, title))
			case releasing.MatchString(title):
				findings = append(findings, fmt.Sprintf("%s: %q would make a release of its own", file, title))
			}
		}
	}
	return findings, nil
}

func TestTheReleasePullRequestPassesTheTitleCheck(t *testing.T) {
	findings, err := releaseTitleFindings(os.DirFS(repoRoot(t)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range findings {
		t.Error(f)
	}
}

func TestTheReleaseTitleRule(t *testing.T) {
	const check = "        run: |\n          header='^[A-Za-z]+(\\([^()]*\\))?!?: [^ ]'\n"
	const good = "gh pr create --base x --title \"chore(release): $VERSION\" \\\n  --body y\n"
	for name, c := range map[string]struct {
		check, workflow, script string
		findings                int
		refused                 bool
	}{
		"both pass":                {check, good, good, 0, false},
		"a title with no type":     {check, "gh pr create --title \"Release $VERSION\"\n", good, 1, false},
		"the script's too":         {check, good, "gh pr create --title \"Release ${version}\"\n", 1, false},
		"a title that releases":    {check, "gh pr create --title \"fix: $VERSION\"\n", good, 1, false},
		"no pull request opened":   {check, "", good, 0, true},
		"a title on the next line": {check, "gh pr create --base x \\\n  --title \"chore: $VERSION\"\n", good, 0, true},
		"an unknown variable":      {check, "gh pr create --title \"chore: $OTHER\"\n", good, 0, true},
		"a check with no pattern":  {"run: |\n", good, good, 0, true},
		"a pattern that is broken": {"header='('\n", good, good, 0, true},
	} {
		t.Run(name, func(t *testing.T) {
			findings, err := releaseTitleFindings(fstest.MapFS{
				prTitleWorkflow: {Data: []byte(c.check)},
				releaseWorkflow: {Data: []byte(c.workflow)},
				releaseScript:   {Data: []byte(c.script)},
			})
			if len(findings) != c.findings || (err != nil) != c.refused {
				t.Fatalf("got %q and the error %v, want %d finding(s), refused %v", findings, err, c.findings, c.refused)
			}
		})
	}
}
