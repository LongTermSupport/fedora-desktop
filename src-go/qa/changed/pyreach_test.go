package changed

import (
	"reflect"
	"strings"
	"testing"
)

func TestPyReachesFollowsThePathsATestBuildsFromItsOwnLocation(t *testing.T) {
	const test = "tests/helpers/pkg/test_x.py"
	cases := map[string]struct {
		text string
		want []string
	}{
		"parents and segments": {
			"REPO_ROOT = pathlib.Path(__file__).resolve().parents[3]\nDOC = REPO_ROOT / \"docs\" / \"agent-bus.md\"\n",
			[]string{"docs/agent-bus.md"},
		},
		"a constant naming the file": {
			"REPO_ROOT = pathlib.Path(__file__).resolve().parents[3]\nPINS = \".qa-versions\"\npinned = (REPO_ROOT / PINS).read_text()\n",
			[]string{".qa-versions"},
		},
		"a chain through another constant": {
			"ROOT = Path(__file__).resolve().parents[3]\nKIT = ROOT / \"files\" / \"opt\"\nREADME = KIT / \"README.md\"\n",
			[]string{"files/opt", "files/opt/README.md"},
		},
		"os.path.join from dirname": {
			"REPO_ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), \"..\", \"..\", \"..\"))\nP = os.path.join(REPO_ROOT, \"scripts\", \"qa-gates.tsv\")\n",
			[]string{"scripts/qa-gates.tsv"},
		},
		"a chain over two lines inside brackets": {
			"REPO_ROOT = pathlib.Path(__file__).resolve().parents[3]\ndockerfile = (REPO_ROOT / \"files\" / \"var\"\n    / \"local\" / \"claude-yolo\" / \"Dockerfile\").read_text()\n",
			[]string{"files/var/local/claude-yolo/Dockerfile"},
		},
		"joinpath and a multi-segment string": {
			"R = Path(__file__).parents[3]\nx = R.joinpath(\"src-go/internal\", \"x.json\").read_text()\n",
			[]string{"src-go/internal/x.json"},
		},
		"a file beside the test": {
			"HERE = Path(__file__).resolve().parent\nF = HERE / \"fixtures\" / \"a.txt\"\nG = Path(__file__).with_name(\"b.txt\")\n",
			[]string{"tests/helpers/pkg/fixtures/a.txt", "tests/helpers/pkg/b.txt"},
		},
		"an unknown last segment reaches the directory": {
			"REPO_ROOT = pathlib.Path(__file__).resolve().parents[3]\nfor name in names:\n    (REPO_ROOT / \"docs\" / name).read_text()\n",
			[]string{"docs"},
		},
		"an imported root constant is the repository": {
			"from helpers.x import REPO_ROOT\nP = REPO_ROOT / \"vars\" / \"a.yml\"\n",
			[]string{"vars/a.yml"},
		},
		"a repo_root call is the repository": {
			"P = al._repo_root(_HERE) / \"src-go/x.json\"\n",
			[]string{"src-go/x.json"},
		},
		"the bare root, a path leaving the repository and a scratch directory are no reach": {
			"REPO_ROOT = pathlib.Path(__file__).resolve().parents[3]\nup = REPO_ROOT / \"..\" / \"x\"\nroot = Path(tmp)\nf = root / \"docs\" / \"a.md\"\nd = tmp_path / \"docs\"\n",
			nil,
		},
		"comments and strings that only mention a path build nothing": {
			"# REPO_ROOT / \"docs\" / \"a.md\"\nx = \"REPO_ROOT / 'docs'\"\n\"\"\"REPO_ROOT / \"docs\"\n\"\"\"\n",
			nil,
		},
		"an f-string segment is unknown": {
			"REPO_ROOT = pathlib.Path(__file__).resolve().parents[3]\nP = REPO_ROOT / \"docs\" / f\"{n}.md\"\n",
			[]string{"docs"},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := pyReaches(c.text, test); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("pyReaches = %q, want %q", got, c.want)
			}
		})
	}
}

func TestPyReachesResolvesAPlanFolderTestFromItsFolder(t *testing.T) {
	text := "PLAN_DIR = Path(__file__).resolve().parent\nREPO = PLAN_DIR.parents[2]\nS = REPO / \"scripts\" / \"x.bash\"\nL = PLAN_DIR / \"check.bash\"\n"
	got := pyReaches(text, "CLAUDE/Plan/00001-x/test_a.py")
	want := []string{"scripts/x.bash", "CLAUDE/Plan/00001-x/check.bash"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("pyReaches = %q, want %q", got, want)
	}
}

func TestPyMentionsAreWholePathsInTheCodesStrings(t *testing.T) {
	cases := map[string]bool{
		`x = "./.qa-versions"`:                                        true,
		`PINS = ".qa-versions"`:                                       false,
		`self.assertIn("see docs/agent-bus.md.", text)`:               true,
		`x = "./docs/agent-bus.md"`:                                   true,
		`"""Reads docs/agent-bus.md's commands."""`:                   false,
		"# docs/agent-bus.md\nx = 1":                                  false,
		`x = "my-docs/agent-bus.md"`:                                  false,
		`x = "docs/agent-bus.md.bak"`:                                 false,
		`x = "docs/agent-bus.mdx"`:                                    false,
		`x = "src/docs/agent-bus.md"`:                                 false,
		"def f():\n    \"\"\"docs/agent-bus.md\"\"\"\n    return 1\n": false,
	}
	for text, want := range cases {
		rel := "docs/agent-bus.md"
		if strings.Contains(text, ".qa-versions") {
			rel = ".qa-versions"
		}
		if got := pyMentions(text)[rel]; got != want {
			t.Errorf("pyMentions(%q)[%q] = %v, want %v", text, rel, got, want)
		}
	}
}
