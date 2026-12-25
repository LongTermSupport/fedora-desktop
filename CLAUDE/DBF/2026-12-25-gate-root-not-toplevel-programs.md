# The programs that changed files for issue #791

Their text as run, for [part two of the record](2026-12-25-gate-root-not-toplevel-part-2.md). They are kept as
evidence and are not tools: each fits the tree of its commit only.

## agent-x-rule.py

Made `bb57a6cb7`, by the sub-agent.

```python
"""One-off: replace the rule half of test_git_top.py. Run from the worktree root."""
import pathlib

path = pathlib.Path("tests/helpers/test_git_top.py")
text = path.read_text(encoding="utf-8")
keep = text.index("class TestCheckedTop(")
new = pathlib.Path("untracked/notes-791/x-rule-new.txt").read_text(encoding="utf-8")
path.write_text(new + "\n\n" + text[keep:], encoding="utf-8")
```

## agent-x-fast.py

Made `bb57a6cb7`, by the sub-agent.

```python
import pathlib

p = pathlib.Path("tests/helpers/test_git_top.py")
s = p.read_text(encoding="utf-8")


def swap(old, new):
    global s
    assert s.count(old) == 1, (s.count(old), old)
    s = s.replace(old, new)


swap("""    scopes = _scopes(tree)
    roots = Derived(""", """    scopes = _scopes(tree)
    asked = list(commands(scopes))
    if not asked:
        return []
    roots = Derived(""")
swap("""    for command in commands(scopes):
        if command.texts""", """    for command in asked:
        if command.texts""")
swap("        asked = command.directories() if command.call is None else [cwd] if cwd is not None else []\n",
     "        given = command.directories() if command.call is None else [cwd] if cwd is not None else []\n")
swap("for directory in asked if roots.has", "for directory in given if roots.has")
swap("""    constants = {node.value for""", """    if not asked:
        return []
    constants = {node.value for""")
p.write_text(s, encoding="utf-8")
```

## agent-x-cycletest.py

Made `31df1c8ab`, by the sub-agent.

```python
import pathlib

p = pathlib.Path("tests/helpers/self_update/test_cycle.py")
s = p.read_text(encoding="utf-8")
tail = '\n\nif __name__ == "__main__":\n'
assert s.count(tail) == 1
new = '''

class TestTheRealHostsRemoteCheck(unittest.TestCase):
    """What the cycle asks of the real host's clone, whose other tests answer from a fake."""

    URL = "https://github.com/example/fedora-desktop.git"

    def test_it_reads_the_clones_own_remote_and_refuses_a_directory_in_another_repository(self) -> None:
        with tempfile.TemporaryDirectory() as scratch:
            pair = GitPair(scratch)
            git(pair.own, "remote", "add", "origin", self.URL)
            git(pair.other, "remote", "add", "origin", self.URL + "x")
            for variables in pair.environments():
                with self.subTest(variables=sorted(variables)), pair.named(variables):
                    self.assertIsNone(_real_host(pair.own).check_remote(self.URL))
                    self.assertIn("not the top of one", _real_host(pair.copy).check_remote(self.URL + "x") or "")
'''
p.write_text(s.replace(tail, new + tail), encoding="utf-8")
```

## x-mkplan-only.py

Made `071ff5985`.

```python
"""Name the one excluded file in both rules' messages and QA.md, with a real-engine test.

Usage: x-mkplan-only.py <worktree>
"""

import pathlib
import sys

root = pathlib.Path(sys.argv[1])


def edit(rel, *pairs):
    path = root / rel
    text = path.read_text()
    for old, new in pairs:
        if text.count(old) != 1:
            raise SystemExit(f"{rel}: found {text.count(old)} times: {old[:90]}")
        text = text.replace(old, new)
    path.write_text(text)


edit(
    ".semgrep/bash-conventions.yml",
    ('(scripts/lib/checked-top.bash). See CLAUDE/QA.md\n      "qa-suite-own-checkout-git".\n',
     '(scripts/lib/checked-top.bash). One file is not read, CLAUDE/Plan/mkplan.bash: the hooks\n'
     '      daemon writes it and owns its fix. See CLAUDE/QA.md "qa-suite-own-checkout-git".\n'),
    ('CLAUDE/PlanScriptStandards.md). See CLAUDE/QA.md "plan-root-from-git".\n',
     'CLAUDE/PlanScriptStandards.md). One file is not read, CLAUDE/Plan/mkplan.bash: the hooks\n'
     '      daemon writes it and owns its fix. See CLAUDE/QA.md "plan-root-from-git".\n'),
)
edit(
    "CLAUDE/QA.md",
    ("`CLAUDE/Plan/mkplan.bash` is\nthe hooks daemon's file and is not read.\n",
     "One file is\nleft out, by its exact path: `CLAUDE/Plan/mkplan.bash`, which the hooks daemon writes and whose fix it\n"
     "owns (hooks-daemon #1148). The exclusion goes when that fix lands.\n"),
    ("`CLAUDE/Plan/mkplan.bash` is the hooks daemon's file and is not read.\n",
     "One file is left out, by its exact path: `CLAUDE/Plan/mkplan.bash`, for the reason\n"
     "[qa-suite-own-checkout-git](#qa-suite-own-checkout-git) gives.\n"),
)
path = root / "src-go/qa/cmd/qa-patterns/real_test.go"
path.write_text(path.read_text() + '''
// Of the plan scripts only the daemon's own CLAUDE/Plan/mkplan.bash is left out of the two checkout
// rules: a neighbour, and a file of the same name in another folder, are read.
func TestRealSemgrepLeavesOutOnlyTheDaemonsPlanHelper(t *testing.T) {
	script := "#!/usr/bin/bash\\nREPO_ROOT=\\"$(git rev-parse --show-toplevel)\\"\\ngit -C \\"$REPO_ROOT\\" ls-files\\n"
	got := realRun(t, map[string]string{
		"CLAUDE/Plan/mkplan.bash":         script,
		"CLAUDE/Plan/mkplan-2.bash":       script,
		"CLAUDE/Plan/00001-x/mkplan.bash": script,
	})
	if strings.Contains(got.stdout, "CLAUDE/Plan/mkplan.bash:") {
		t.Errorf("the daemon's file was read:\\n%s", got.stdout)
	}
	for _, rel := range []string{"CLAUDE/Plan/mkplan-2.bash", "CLAUDE/Plan/00001-x/mkplan.bash"} {
		for rule, line := range map[string]string{"plan-root-from-git": ":2", "qa-suite-own-checkout-git": ":3"} {
			if !strings.Contains(got.stdout, "REPORT "+rule+" (blocks with #791): "+rel+line+"\\n") {
				t.Errorf("%s did not report %s%s:\\n%s", rule, rel, line, got.stdout)
			}
		}
	}
}
''')
```

## x-runbash.py

Made `26374f30f`.

```python
"""Shape D of issue 791, run.bash. Usage: x-runbash.py <worktree> red|green."""

import pathlib
import sys

root, step = pathlib.Path(sys.argv[1]), sys.argv[2]


def edit(rel, *pairs):
    path = root / rel
    text = path.read_text()
    for old, new in pairs:
        if text.count(old) != 1:
            raise SystemExit(f"{rel}: found {text.count(old)} times: {old[:90]}")
        text = text.replace(old, new)
    path.write_text(text)


def red():
    edit(
        "scripts/test-run-bash-git-ref.bash",
        ('"$(run_fd no-such-branch "$d" "$origin" pull)"\nfi\n',
         '"$(run_fd no-such-branch "$d" "$origin" pull)"\n'
         "\n"
         "    # A directory that is no checkout of its own, inside another repository: that one stays as it is.\n"
         '    outer="$work/outer"; stale_checkout "$outer"; mkdir "$outer/plain"\n'
         '    outer_was="$(head_of "$outer") $(branch_of "$outer") $(origin_of "$outer")"\n'
         '    check "a plain directory inside another repository, with a ref: aborts" "aborted" "$(run_fd "$c2" "$outer/plain" "$origin" pull)"\n'
         '    check "  and that repository is untouched" "$outer_was" "$(head_of "$outer") $(branch_of "$outer") $(origin_of "$outer")"\n'
         '    check "a plain directory inside another repository, no ref, pull: aborts" "aborted" "$(run_fd "" "$outer/plain" "$origin" pull --ff-only)"\n'
         '    check "  and that repository is untouched" "$outer_was" "$(head_of "$outer") $(branch_of "$outer") $(origin_of "$outer")"\n'
         "fi\n"),
    )
    edit(
        "scripts/test-run-bash-optional.bash",
        ("# git and gh stand-ins for create_github_issue: FAKE_NOT_A_REPO=1 makes the checkout no repository\n"
         "# (a real failure of the issue step); gh must never be called, as every case declines or fails first.\n",
         "# git and gh stand-ins for create_github_issue: FAKE_NOT_A_REPO=1 makes the checkout no repository\n"
         "# (a real failure of the issue step), FAKE_PREFIX a directory below another one's top; gh must\n"
         "# never be called, as every case declines or fails first.\n"),
        ('case "$*" in\n    "rev-parse --git-dir") echo .git ;;\n',
         'if [ "$1" = -C ]; then [ "$2" = "$PWD" ] || { echo "fake git: asked in $2" >&2; exit 97; }; shift 2; fi\n'
         'case "$*" in\n    "rev-parse --git-dir") echo .git ;;\n'
         '    "rev-parse --show-prefix") printf \'%s\\n\' "${FAKE_PREFIX:-}" ;;\n'),
        ("run_case 'y\\n' main-failure\n",
         "run_case 'A\\ny\\n' menu FAKE_RC=\"play-a.yml=4\" FAKE_PREFIX=sub/\n"
         'check "a directory below another checkout\'s top: no issue is offered" "no" "$(said "Issue creation cancelled")"\n'
         'check "and it says why" "yes" "$(said "is not the top level of a git checkout")"\n'
         "\n"
         "run_case 'y\\n' main-failure\n"),
    )


def green():
    edit(
        "run.bash",
        ("  set -o pipefail\n  IFS=$'\\n\\t'\n\n  # Safety net: always clean up",
         "  set -o pipefail\n  IFS=$'\\n\\t'\n"
         "  unset GIT_DIR GIT_WORK_TREE  # git is asked about the directories named here, never the caller's\n\n"
         "  # Safety net: always clean up"),
        ('  local dir="$1"\n  local dirty\n  dirty="$(git -C "$dir" status --porcelain)"\n',
         '  local dir="$1" dirty\n  dirty="$(git -C "$dir" status --porcelain)"\n'),
        ("  elif [[ -n \"$ref\" || $# -gt 0 ]]; then\n",
         "  elif [[ -n \"$ref\" || $# -gt 0 ]]; then\n"
         '    if ! _out="$(command git -C "$dir" rev-parse --show-prefix 2>&1)" || [[ -n "$_out" ]]; then\n'
         '      fatal "use ${dir}" "${dir} exists and is not the top of a git checkout of its own" "git said: ${_out}; move the directory away and run again"\n'
         "    fi\n"),
        ('  local playbook_name="$1"\n  local exit_code="$2"\n  local error_log=""\n  \n',
         '  local playbook_name="$1" exit_code="$2" error_log=""\n'
         "  local fedora_version branch commit kernel sanitized_log prefix\n  \n"),
        ("  if ! git rev-parse --git-dir > /dev/null 2>&1; then\n"
         '    error "Not in a git repository. Cannot create issue."\n',
         '  if ! prefix="$(git -C "$PWD" rev-parse --show-prefix 2>&1)" || [[ -n "$prefix" ]]; then\n'
         '    error "$PWD is not the top level of a git checkout (git said: ${prefix}). Cannot create issue."\n'),
        ("  local fedora_version branch commit kernel\n  fedora_version=", "  fedora_version="),
        ("  branch=$(git branch --show-current)\n  commit=$(git rev-parse --short HEAD)\n",
         '  branch=$(git -C "$PWD" branch --show-current)\n  commit=$(git -C "$PWD" rev-parse --short HEAD)\n'),
        ("  local sanitized_log\n  sanitized_log=", "  sanitized_log="),
        ('RUN_BASH_VERSION="1.42.1"', 'RUN_BASH_VERSION="1.42.2"'),
    )
    edit(
        "docs/run-bash-changelog.md",
        ("## 1.42.1 — a program",
         "## 1.42.2 — an existing checkout is used only at its own top level (issue #791)\n\n"
         "Before `run.bash` updates or pins an existing `~/Projects/fedora-desktop`, it checks that the\n"
         "directory is the top level of a git checkout of its own, and stops with the directory's name when it\n"
         "is not. The offer to file a GitHub issue after a failed play makes the same check. `GIT_DIR` and\n"
         "`GIT_WORK_TREE` from the caller's environment are not used.\n\n"
         "## 1.42.1 — a program"),
    )
    # The old words named only one of the two cases the check now refuses.
    path = root / "scripts/test-run-bash-optional.bash"
    path.write_text(path.read_text().replace('"$(said "Not in a git repository")"', '"$(said "is not the top level of a git checkout")"'))


{"red": red, "green": green}[step]()
```

## x-b85.py

Made `e3f0180c4`.

```python
"""Record the helpers' route to test_git_top as deviation B85. Usage: x-b85.py <worktree>."""

import json
import pathlib
import re
import sys

root = pathlib.Path(sys.argv[1])
log = pathlib.Path("/workspace/untracked/kept-fd4-notes/t791-changed.txt").read_text()
names = sorted(set(re.findall(r"--- FAIL: TestGoldenReplay\w+/(\S+)", log)))
why = "a changed Python file under helpers/ also runs the unit test that reads every helper (B85)"

path = root / "src-go/qa/changed/testdata/deviations.json"
text = path.read_text()
entries = json.loads(text)
if json.dumps(entries, indent=2, ensure_ascii=False) + "\n" != text:
    raise SystemExit("the file is not written the way this program writes it")
for name in names:
    entry = entries.setdefault(name, {"bugs": [], "reason": ""})
    entry["bugs"].append("B85")
    entry["reason"] = f"{entry['reason']}; {why}" if entry["reason"] else why
path.write_text(json.dumps(entries, indent=2, ensure_ascii=False) + "\n")

path = root / "CLAUDE/Plan/00192-bash-line-in-the-sand-go-for-tooling/SPEC-qa-changed.md"
lines = path.read_text().split("\n")
at = [i for i, line in enumerate(lines) if line.startswith("| B84 |")]
if len(at) != 1:
    raise SystemExit(f"B84 rows: {len(at)}")
head, width = "| B85 | `QC` routing                         | ", len(lines[at[0]])
row = (
    "The rule `suite-git-root-unchecked` reads the Python files under `helpers/` too (issue #791), so the row of B84 "
    "also matches a changed one. The scenarios that change such a file gain `tests.helpers.test_git_top`, pinned as "
    "deviation B85."
)
lines.insert(at[0] + 1, (head + row).ljust(width - 2) + " |")
path.write_text("\n".join(lines))

path = root / "src-go/qa/changed/classify_test.go"
text = path.read_text()
old = (
    '\t\t"tests.helpers.gnome.test_check_panel_contract",\n\t\t"tests.helpers.test_git_top",\n'
    '\t\t"tests.helpers.plan_acceptance.test_cited_constant_copy_rule",\n'
)
new = (
    '\t\t"tests.helpers.test_git_top",\n\t\t"tests.helpers.gnome.test_check_panel_contract",\n'
    '\t\t"tests.helpers.plan_acceptance.test_cited_constant_copy_rule",\n'
)
note = "\t// does the rule that reads every suite (issue #752).\n"
if text.count(old) != 1 or text.count(note) != 1:
    raise SystemExit("classify_test.go is not as expected")
text = text.replace(old, new).replace(note, "\t// does the rule that reads every suite and helper (issues #752 and #791).\n")
path.write_text(text)
print(len(names), "scenarios")
```

## x-shapeA.py

Made `3711f75ba` and `1afb66c3c`.

```python
"""Shape A of issue 791: plan scripts walk up to ansible.cfg. Usage: x-shapeA.py <worktree>."""

import pathlib
import sys

plans = pathlib.Path(sys.argv[1]) / "CLAUDE/Plan"
OWN = '"$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"'


def walk(var, start=OWN, indent=""):
    lines = [
        f"{var}={start}",
        f'while [[ "${var}" != "/" && ! -e "${var}/ansible.cfg" ]]; do',
        f'    if [[ -e "${var}/.git" ]]; then',
        f"        printf '[FATAL] no ansible.cfg between this script and the repo root %s\\n' \"${var}\" >&2",
        "        exit 1",
        "    fi",
        f'    {var}="$(dirname "${var}")"',
        "done",
        f'[[ -e "${var}/ansible.cfg" ]] || {{ printf \'[FATAL] no ansible.cfg above this script\\n\' >&2; exit 1; }}',
    ]
    return "\n".join(indent + line for line in lines) + "\n"


def edit(name, *pairs):
    path = plans / name
    text = path.read_text()
    for old, new in pairs:
        if text.count(old) != 1:
            raise SystemExit(f"{name}: found {text.count(old)} times: {old[:80]}")
        text = text.replace(old, new)
    path.write_text(text)


BARE = 'REPO_ROOT="$(git rev-parse --show-toplevel)"\n'
FROM_PLAN = 'REPO_ROOT="$(git -C "$PLAN_DIR" rev-parse --show-toplevel)"\n'
FROM_FILE = 'REPO_ROOT="$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)"\n'

SCRIPT_DIR = 'SCRIPT_DIR=' + '"$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"\n'
PLAN_DIR = 'PLAN_DIR=' + '"$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"\n'
IF_BLOCK = (
    'if ! REPO_ROOT="$(cd "$SCRIPT_DIR" && git rev-parse --show-toplevel 2>&1)"; then\n'
    '    echo "Cannot locate repo root (not a git checkout?): $REPO_ROOT" >&2\n'
    "    exit 1\n"
    "fi\n"
)
edit(
    "00055-container-process-watchdog/acceptance.bash",
    ("# so resolve the repo root via git rather than a fixed parent-dir hop.\n",
     "# so walk up to the repo root rather than take a fixed parent-dir hop.\n"),
    (IF_BLOCK, walk("REPO_ROOT")),
    (SCRIPT_DIR, ""),
)
edit("00055-container-process-watchdog/deploy.bash", (SCRIPT_DIR + IF_BLOCK, walk("REPO_ROOT")))
edit(
    "00058-github-version-pin-updates/deploy.bash",
    ('repo_root="$(git rev-parse --show-toplevel)"\n', walk("repo_root")),
)
for name in (
    "00061-headless-server-provisioning/acceptance.bash",
    "Cancelled/00100-ccy-token-usage-limits/deploy.bash",
    "Completed/00057-lxc-net-networkmanager-bridge-race/deploy.bash",
    "Completed/00075-fail-signal-discard-sweep-and-gate/deploy.bash",
    "Completed/00094-rclone-rc-auth-instead-of-no-auth/deploy.bash",
    "Completed/00101-ccy-token-usage-via-ratelimit-headers/acceptance.bash",
    "Completed/00101-ccy-token-usage-via-ratelimit-headers/deploy.bash",
):
    edit(name, (BARE, walk("REPO_ROOT")))
for name in (
    "Completed/00076-bash-gate-coverage-hole-nonexecutable-scripts/acceptance.bash",
    "Completed/00076-bash-gate-coverage-hole-nonexecutable-scripts/deploy.bash",
    "Completed/00077-ansible-inject-facts-as-vars-deprecation/acceptance.bash",
    "Completed/00081-secret-scanner-and-qa-gate-coverage-holes/acceptance.bash",
    "Completed/00083-plan-index-hygiene-and-comment-handlers/triage.bash",
):
    edit(name, (FROM_PLAN, walk("REPO_ROOT")))
for name in (
    "00063-headless-run-bash-server-cloud-provisioning/acceptance.bash",
    "Completed/00082-run-bash-github-accounts-none/acceptance.bash",
):
    edit(name, (FROM_FILE, walk("REPO_ROOT")))

edit("Completed/00099-rclone-rc-auth-broke-unmigrated-clients/acceptance.bash", (PLAN_DIR + FROM_PLAN, walk("REPO_ROOT")))

# The path of the script inside the container is $PLAN_DIR less the root, so both are spelled alike.
INNER = '    repo_root="$(git -C "$PLAN_DIR" rev-parse --show-toplevel)"\n'
for name in ("acceptance.bash", "triage.bash"):
    edit("Completed/00097-lightweight-agent-browser-engine/" + name, (INNER, walk("repo_root", '"$PLAN_DIR"', "    ")))
edit(
    "Completed/00097-lightweight-agent-browser-engine/acceptance.bash",
    (FROM_PLAN, walk("REPO_ROOT", '"$PLAN_DIR"')),
)

# A driver written to a file and run elsewhere has no plan directory of its own: it is told.
edit(
    "00203-teams-hot-control-and-robustness/_acceptance-m6.inc.bash",
    ('checkout="$(git rev-parse --show-toplevel)"\n', 'checkout="${M6_CHECKOUT:?}"\n'),
    ('"M6_HOME_FILE=${M6_EV}/${name}.home")\n', '"M6_HOME_FILE=${M6_EV}/${name}.home" "M6_CHECKOUT=${PLAN_REPO_ROOT}")\n'),
)

# Before the function: the root is found, or the script has stopped.
path = plans / "Cancelled/00100-ccy-token-usage-limits/triage.bash"
lines = path.read_text().split("\n")
start = lines.index('    if repo_root="$(git rev-parse --show-toplevel)"; then')
end = next(i for i in range(start + 1, len(lines)) if lines[i] == "    fi")
body = [line[4:] if line.startswith("        ") else line for line in lines[start + 1 : end]]
if any(line.strip() == "else" and line.startswith("    else") for line in lines[start:end]):
    raise SystemExit("00100 triage: the if has an else branch")
lines[start : end + 1] = walk("repo_root", indent="    ").rstrip("\n").split("\n") + body
path.write_text("\n".join(lines))
```

## x-shapeA-env.py

Made `3711f75ba` and `1afb66c3c`.

```python
import pathlib
p = pathlib.Path("/workspace/untracked/kept-fd4-notes/x-shapeA.py")
t = p.read_text()
old = """'checkout="${M6_CHECKOUT:?}"\\n'),
"""
new = """'checkout="${M6_CHECKOUT:?}"\\n'),
    ('"M6_HOME_FILE=${M6_EV}/${name}.home")\\n', '"M6_HOME_FILE=${M6_EV}/${name}.home" "M6_CHECKOUT=${PLAN_REPO_ROOT}")\\n'),
"""
assert t.count(old) == 1
p.write_text(t.replace(old, new))
```

## x-shapeB.py

Made `3711f75ba` and `1afb66c3c`.

```python
"""Shape B of issue 791: plan scripts ask git only about a checked top. Usage: x-shapeB.py <worktree>.

Run it after x-shapeA.py: two files are in both.
"""

import pathlib
import sys

plans = pathlib.Path(sys.argv[1]) / "CLAUDE/Plan"


def snippet(name, who, fail, indent="    ", var="PLAN_REPO_ROOT", local=True):
    """The lines that put the checked root into `top`, or stop with `fail`."""
    up = "../../../../" if name.startswith(("Completed/", "Cancelled/")) else "../../../"
    lines = ["local top"] if local else []
    lines += [
        f"# shellcheck source-path=SCRIPTDIR source={up}scripts/lib/checked-top.bash",
        f'top="$(source "${{{var}}}/scripts/lib/checked-top.bash" && cd -- "${{{var}}}" && checked_top "{who}")" || {fail}',
    ]
    return "".join(indent + line + "\n" for line in lines)


def edit(name, *pairs):
    path = plans / name
    text = path.read_text()
    for old, new, want in pairs:
        if text.count(old) != want:
            raise SystemExit(f"{name}: found {text.count(old)} times, not {want}: {old[:90]}")
        text = text.replace(old, new)
    path.write_text(text)


def asks(name, count, var="PLAN_REPO_ROOT"):
    return (f'git -C "${{{var}}}" ', 'git -C "${top}" ', count)


def before(anchor, name, who, fail, **kw):
    return (anchor, snippet(name, who, fail, **kw) + anchor, 1)


def after(anchor, name, who, fail, **kw):
    return (anchor, anchor + snippet(name, who, fail, **kw), 1)


N = "00109-desktop-drift-detection-and-fedora-desktop-panel/acceptance.bash"
edit(
    N,
    (
        'remote_url=""\nif ! remote_url="$(git -C "${PLAN_REPO_ROOT}" remote get-url origin 2>&1)"; then\n',
        'remote_url=""\n'
        "# shellcheck source-path=SCRIPTDIR source=../../../scripts/lib/checked-top.bash\n"
        'if ! top="$(source "${PLAN_REPO_ROOT}/scripts/lib/checked-top.bash" && cd -- "${PLAN_REPO_ROOT}" && checked_top "plan 00109 check 17" 2>&1)"; then\n'
        '    bad "this checkout cannot be asked for its remote" "${top}"\n'
        'elif ! remote_url="$(git -C "${top}" remote get-url origin 2>&1)"; then\n',
        1,
    ),
    asks(N, 1),
)

N = "00161-agent-team-bus-matrix/_acceptance-steps.inc.bash"
edit(
    N,
    after("    local current remote merge url sha planPath\n", N, "plan 00161", "return 1"),
    before('    url="$(git -C "${PLAN_REPO_ROOT}" remote get-url origin)" || return 1\n', N, "plan 00161", "return 1"),
    asks(N, 7),
)
N = "00161-agent-team-bus-matrix/_acceptance-u20.inc.bash"
edit(
    N,
    before('    git -C "${PLAN_REPO_ROOT}" status --porcelain=v1 >"${dir}/git-status" || return 1\n', N, "plan 00161 u20", "return 1"),
    after("    local seat dir host path\n    u20_record_checkout \"$(u20_ev after-launch)\" || return 1\n", N, "plan 00161 u20", "return 1"),
    asks(N, 3),
)
N = "00169-ccy-image-keeps-its-tools-current/triage-probe.bash"
edit(N, after("    local format keys status\n", N, "plan 00169", "return 1", var="repoRoot"), asks(N, 2, "repoRoot"))
N = "00171-stt-insert-never-ignored-icon-in-sync/acceptance.bash"
edit(
    N,
    before("extFiles=()\n", N, "plan 00171", "exit 1", indent="", var="repoRoot", local=False),
    asks(N, 1, "repoRoot"),
)
for N, who, anchor in (
    ("00194-agent-bus-live-delivery-supervisor-plugin/_acceptance-goodbye.inc.bash", "plan 00194", "    local url file\n"),
    ("00201-ccy-teams-many-teams-per-session-descriptions-and-a-picker/_acceptance-consent.inc.bash", "plan 00201 consent", "    local url org\n"),
    ("00201-ccy-teams-many-teams-per-session-descriptions-and-a-picker/_acceptance-m7.inc.bash", "plan 00201 m7", "    local url org ports\n"),
    ("00203-teams-hot-control-and-robustness/_acceptance-m3.inc.bash", "plan 00203 m3", None),
    ("00203-teams-hot-control-and-robustness/_acceptance-m4.inc.bash", "plan 00203 m4", None),
    ("00203-teams-hot-control-and-robustness/_acceptance-m6.inc.bash", "plan 00203 m6", None),
):
    ask = '    url="$(git -C "${PLAN_REPO_ROOT}" remote get-url origin)" || return 1\n'
    edit(N, before(ask, N, who, "return 1"), asks(N, 1))
N = "00262-split-tool-repos/measure-qa-changed.bash"
edit(
    N,
    before('after="${AFTER:-origin/qa-changed-lean}"\n', N, "plan 00262", "exit 1", indent="", local=False),
    asks(N, 2),
)
N = "00265-teamchat-v2-smoke-test-register/r79-private-names.bash"
edit(N, before('commonDir="$(git -C ', N, "plan 00265 r79", "exit 1", indent="", local=False), asks(N, 1))
N = "00276-lightning-local-build/_lightning-local-build.inc.bash"
edit(
    N,
    (
        "    local origin\n    if [[ -n \"${llbLtsUrl}\" ]]; then\n        return 0\n    fi\n"
        '    if ! origin="$(git -C "${PLAN_REPO_ROOT}" remote get-url origin)"; then\n'
        '        llb_fail "[FAIL] this checkout has no origin remote, so',
        "    local origin top\n    if [[ -n \"${llbLtsUrl}\" ]]; then\n        return 0\n    fi\n"
        "    # shellcheck source-path=SCRIPTDIR source=../../../scripts/lib/checked-top.bash\n"
        '    if ! top="$(source "${PLAN_REPO_ROOT}/scripts/lib/checked-top.bash" && cd -- "${PLAN_REPO_ROOT}" && checked_top "plan 00276")" \\\n'
        '        || ! origin="$(git -C "${top}" remote get-url origin)"; then\n'
        '        llb_fail "[FAIL] this checkout is not its own work tree\'s top level or has no origin remote, so',
        1,
    ),
)

N = "Completed/00083-plan-index-hygiene-and-comment-handlers/triage.bash"
edit(
    N,
    before('REPORTS_DIR="$PLAN_DIR/logs"\n', N, "plan 00083", "exit 1", indent="", var="REPO_ROOT", local=False),
    ('git -C "$REPO_ROOT" ', 'git -C "$top" ', 7),
)
N = "Completed/00124-chrome-install-gpg-failure-on-upgraded-host/probe-chrome.bash"
edit(
    N,
    before(
        "    printf -- '- checkout: %s\\n' \"${repoRoot}\"\n", N, "plan 00124",
        '{ note_unanswered "which commit this checkout is at"; return 1; }', var="repoRoot",
    ),
    asks(N, 2, "repoRoot"),
)
N = "Completed/00125-ci-qa-gate-red-and-machine-dependent/probe-qa-verdicts.bash"
edit(
    N,
    after('BRANCH="${3:-}"\n', N, "plan 00125", "exit 1", indent="", var="REPO_ROOT", local=False),
    ('cd "${REPO_ROOT}" && g', 'cd "${top}" && g', 5),
)
N = "Completed/00142-qa-tool-pin-does-not-converge-under-pipx-uv/reproduce-pipx-uv.bash"
edit(
    N,
    before('if ! git -C "${REPO_ROOT}" show ', N, "plan 00142", "exit 2", indent="", var="REPO_ROOT", local=False),
    asks(N, 1, "REPO_ROOT"),
)
N = "Completed/00157-cc-desktop-launcher-broken/triage.bash"
edit(N, after("checkout_history() {\n", N, "plan 00157", "return 1", indent="  "), asks(N, 2))
N = "Completed/00228-consumer-install-without-github/acceptance.bash"
edit(
    N,
    before(
        'head="$(git -C ', N, "plan 00228",
        'could_not_establish "this checkout is not its own work tree\'s top level"', indent="", local=False,
    ),
    asks(N, 2),
)
```

## x-shapeB2.py

Made `3711f75ba` and `1afb66c3c`.

```python
"""Shape B of issue 791, the two places on no list of findings. Usage: x-shapeB2.py <worktree>.

Run it after x-shapeB.py: measure-qa-changed.bash has its checked `top` from there.
"""

import pathlib
import sys

plans = pathlib.Path(sys.argv[1]) / "CLAUDE/Plan"


def edit(path, *pairs):
    text = path.read_text()
    for old, new, want in pairs:
        if text.count(old) != want:
            raise SystemExit(f"{path}: found {text.count(old)} times, not {want}: {old[:90]}")
        text = text.replace(old, new)
    path.write_text(text)


found = list(plans.glob("Completed/00183-*/triage-probe.bash"))
if len(found) != 1:
    raise SystemExit(f"00183: {found}")
LIB = "../../../../scripts/lib/checked-top.bash"
OLD = "got \"%s\"\\n' " + '"${probe}" "${checkout}" >&2\n        return 1\n    fi\n'
edit(
    found[0],
    (
        OLD,
        OLD
        + f"    # shellcheck source-path=SCRIPTDIR source={LIB}\n"
        + f'    checkout="$(source "$(dirname "${{BASH_SOURCE[0]}}")/{LIB}" && cd -- "${{checkout}}" && checked_top "plan 00183")" || return 1\n',
        1,
    ),
)
edit(
    plans / "00262-split-tool-repos/measure-qa-changed-one.bash",
    (
        "--remove <dir>...    remove these worktrees if present\n",
        "--remove <checkout> <dir>...    remove these worktrees of it if present\n",
        1,
    ),
    ('    shift\n    for dir in "$@"; do\n', '    checkout="$2"\n    shift 2\n    for dir in "$@"; do\n', 1),
    ('git -C "${dir%/*}" worktree remove', 'git -C "${checkout}" worktree remove', 1),
)
edit(
    plans / "00262-split-tool-repos/measure-qa-changed.bash",
    ('"${one}" --remove "${wtRoot}/before"', '"${one}" --remove "${top}" "${wtRoot}/before"', 2),
)
```

## x-shapeC.py

Made `3711f75ba` and `1afb66c3c`.

```python
"""Shape C of issue 791: plan Python tools ask git about a checked top. Usage: x-shapeC.py <worktree>."""

import pathlib
import sys

plans = pathlib.Path(sys.argv[1]) / "CLAUDE/Plan"
PLAN = "00192-bash-line-in-the-sand-go-for-tooling/"


def edit(path, *pairs):
    text = path.read_text()
    for old, new, want in pairs:
        if text.count(old) != want:
            raise SystemExit(f"{path}: found {text.count(old)} times, not {want}: {old[:90]}")
        text = text.replace(old, new)
    path.write_text(text)


def checked(root, indent="    "):
    lines = (f"sys.path.insert(0, {root})", "from tests.helpers.git_top import checked_top", "")
    return "".join(indent + line + "\n" if line else "\n" for line in lines)


edit(
    plans / PLAN / "golden-capture/capture.py",
    ('    for label in ("bypass", "shipped"):\n        tree = root / label\n',
     checked("str(REPO)") + '    top = checked_top(REPO)\n    for label in ("bypass", "shipped"):\n        tree = root / label\n', 1),
    ('["git", "-C", str(REPO), "show"', '["git", "-C", top, "show"', 2),
)
for name in ("qa-changed-golden/capture.py", "qa-all-golden/capture.py"):
    edit(
        plans / PLAN / name,
        ("import subprocess\nimport tempfile\n", "import subprocess\nimport sys\nimport tempfile\n", 1),
        ("def legacy_files(rev):\n", "def legacy_files(rev, top):\n", 1),
        ('sh(["git", "show", f"{rev}:{rel}"], REPO)', 'sh(["git", "show", f"{rev}:{rel}"], top)', 1),
        ('    rev = sh(["git", "rev-parse", opts.rev], REPO)\n    legacy = legacy_files(rev)\n',
         checked("str(REPO)") + '    top = checked_top(REPO)\n    rev = sh(["git", "rev-parse", opts.rev], top)\n'
         "    legacy = legacy_files(rev, top)\n", 1),
    )
edit(
    plans / PLAN / "reclaim-parity/parity.py",
    ('    if impl == "bash":\n        src = subprocess.run(["git", "-C", ROOT, "show"',
     '    if impl == "bash":\n' + checked("ROOT", "        ")
     + '        src = subprocess.run(["git", "-C", checked_top(ROOT), "show"', 1),
)
found = list(plans.glob("00201-*/sweep_red_at.py"))
if len(found) != 1:
    raise SystemExit(f"sweep_red_at.py: {found}")
edit(
    found[0],
    ('test_cited_constant_copy_rule")\n',
     'test_cited_constant_copy_rule")\ntop = importlib.import_module("tests.helpers.git_top").checked_top(".")\n', 1),
    ('["git", "ls-tree", "-r", "--name-only", rev, "CLAUDE/Plan"], capture_output=True, text=True,\n                       check=True)',
     '["git", "-C", top, "ls-tree", "-r", "--name-only", rev, "CLAUDE/Plan"],\n                       capture_output=True, text=True, check=True)', 1),
    ('    source = subprocess.run(["git", "show", f"{rev}:{rel}"], capture_output=True, text=True, check=True).stdout\n',
     '    source = subprocess.run(["git", "-C", top, "show", f"{rev}:{rel}"],\n'
     "                            capture_output=True, text=True, check=True).stdout\n", 1),
)
```

## x-shape-shellcheck.py

Made `3711f75ba` and `1afb66c3c`.

```python
"""New shellcheck findings in the edited copy. Usage: x-shape-shellcheck.py <main checkout> <edited copy>."""

import collections
import json
import pathlib
import subprocess
import sys

main, copy = pathlib.Path(sys.argv[1]), pathlib.Path(sys.argv[2])


def findings(root, name):
    ran = subprocess.run(
        ["shellcheck", "-x", "-f", "json", name], cwd=root, capture_output=True, text=True, check=False
    )
    if ran.returncode > 1:
        raise SystemExit(f"shellcheck failed on {name}: {ran.stderr}")
    return [(f["code"], f["message"], f["line"]) for f in json.loads(ran.stdout) if f["file"] == name]


new = 0
names = sorted(str(p.relative_to(copy)) for p in (copy / "CLAUDE/Plan").rglob("*.bash"))
for name in names:
    before = collections.Counter(f[:2] for f in findings(main, name))
    for code, message, line in findings(copy, name):
        # SC1091: a file the partial copy does not hold.
        if code == 1091 and "checked-top" not in message:
            continue
        if before[(code, message)]:
            before[(code, message)] -= 1
            continue
        new += 1
        print(f"SC{code} {name}:{line} {message}"[:260])
print(f"{len(names)} files, {new} new")
```

## x-points2.py

Made `25f92fe79` and `fa7df98bd`.

```python
"""The remaining places of issue 791. Usage: x-points2.py <worktree> red|green."""

import pathlib
import sys

root = pathlib.Path(sys.argv[1])
step = sys.argv[2]


def edit(name, *pairs):
    path = root / name
    text = path.read_text()
    for old, new in pairs:
        if text.count(old) != 1:
            raise SystemExit(f"{name}: found {text.count(old)} times: {old[:80]}")
        text = text.replace(old, new)
    path.write_text(text)


def red():
    edit(
        "src-go/internal/disktriage/worktrees_test.go",
        (
            '\ttop      string // the top level git names; "" is the directory asked about\n',
            '\ttop      string // the top level git names; "" is the directory asked about\n'
            "\ttops     map[string]string // the top level git names for one directory, before top\n",
        ),
        ("\treturn cmp.Or(f.top, dir), nil\n", "\treturn cmp.Or(f.tops[dir], f.top, dir), nil\n"),
    )
    path = root / "src-go/internal/disktriage/worktrees_test.go"
    path.write_text(
        path.read_text()
        + """
// A worktree directory that lost its own .git is answered for by the checkout around it: that
// checkout's clean state says nothing about the files here, so the worktree is kept.
func TestAWorktreeAnsweredForByAnotherCheckoutIsKept(t *testing.T) {
	outer, inner := t.TempDir(), t.TempDir()
	g := &fakeGit{
		tops:   map[string]string{inner: outer},
		trees:  []gitx.Worktree{{Path: "/r", Branch: "F44"}, {Path: inner, Branch: "done"}},
		merged: []string{"done"},
	}
	empty := func(string) (fs.FS, error) { return fstest.MapFS{}, nil }
	w := judged(t, g, empty)[inner]
	if w.Reclaim != "" || !strings.Contains(w.Refusal, "not the top level of its work tree") || !strings.Contains(w.Refusal, outer) {
		t.Fatalf("worktree judged by the checkout around it: %+v", w)
	}
}
"""
    )
    edit(
        "scripts/test-docker-in-lxc.bash",
        ("# git: answers only `git remote get-url origin`, with", "# git: answers only `git --git-dir=.git remote get-url origin`, so never for a repository around this\n# one, with"),
        ('if [ "$*" != "remote get-url origin" ]; then\n', 'if [ "$*" != "--git-dir=.git remote get-url origin" ]; then\n'),
    )


TOP_TASK = '''    # git finds a repository by walking up: a directory with a broken .git inside another
    # checkout would be answered for by that checkout.
    - name: {name}
{become}      ansible.builtin.command:
        argv:
          - git
          - -C
          - "{{{{ {var} }}}}"
          - rev-parse
          - --show-prefix
      register: {register}
      changed_when: false
{check}      failed_when: {register}.rc != 0 or {register}.stdout != ''

'''


def green():
    edit(
        "src-go/internal/disktriage/worktrees.go",
        (
            "\tdirty, err := g.Dirty(ctx, t.Path)\n\tif err != nil {\n\t\tif directoryGone(disk, t.Path) {\n",
            "\tdirty, err := dirtyAtTop(ctx, g, t.Path)\n\tvar notTop *hostgit.NotTopError\n\tif errors.As(err, &notTop) {\n\t\treturn notTop.Error(), nil\n\t}\n\tif err != nil {\n\t\tif directoryGone(disk, t.Path) {\n",
        ),
        (
            "// ignoredNotRegenerable names",
            "// dirtyAtTop is whether the work tree at dir has a change git counts, asked only once git answers\n"
            "// for dir itself: one that lost its .git is answered for by the checkout around it.\n"
            "func dirtyAtTop(ctx context.Context, g Git, dir string) (bool, error) {\n"
            "\tif err := hostgit.CheckTop(ctx, g, dir); err != nil {\n\t\treturn false, err\n\t}\n"
            "\treturn g.Dirty(ctx, dir)\n}\n\n"
            "// ignoredNotRegenerable names",
        ),
    )
    edit(
        "files/var/local/docker-in-lxc",
        ("    said=$(git remote get-url origin 2>&1) || rc=$?\n", "    said=$(git --git-dir=.git remote get-url origin 2>&1) || rc=$?\n"),
        ("    git_remote=$(git remote get-url origin 2>&1) || rc=$?\n", "    git_remote=$(git --git-dir=.git remote get-url origin 2>&1) || rc=$?\n"),
    )
    edit(
        "fedora-install/push.bash",
        ("""git -C "$repo_dir" remote get-url origin; then\n""", """git --git-dir="$git_dir" remote get-url origin; then\n"""),
    )
    edit(
        "playbooks/imports/play-git-hooks-security.yml",
        (
            "    - name: Configure git to use tracked hooks directory\n",
            TOP_TASK.format(name="Verify the checkout is the top of its own repository", var="repo_path", register="own_top", become="", check="      check_mode: false\n")
            + "    - name: Configure git to use tracked hooks directory\n",
        ),
    )
    edit(
        "playbooks/imports/optional/common/play-vm-test-lab.yml",
        (
            "    # lab.env is how the deployed CLI learns",
            TOP_TASK.format(name="Verify the checkout is the top of its own repository", var="root_dir", register="vm_test_top", become="      become: false\n", check="      check_mode: false\n")
            + "    # lab.env is how the deployed CLI learns",
        ),
    )
    census = root / "src-go/qa/ansible/testdata/probe-census.tsv"
    lines = census.read_text().splitlines(keepends=True)
    tail = "\tcommand\tcustom\t-\t-\t0\tout\tno read outside its own task: nothing acts on the result\n"
    for name, after in (
        ("playbooks/imports/play-git-hooks-security.yml:own_top", "playbooks/imports/play-git-hooks-security.yml:hooks_path_check\t"),
        ("playbooks/imports/optional/common/play-vm-test-lab.yml:vm_test_top", "playbooks/imports/optional/common/play-vm-test-lab.yml:vm_test_session_uri\t"),
    ):
        at = [i for i, line in enumerate(lines) if line.startswith(after)]
        if len(at) != 1:
            raise SystemExit(f"census: {after}: {len(at)}")
        lines.insert(at[0] + 1, name + tail)
    census.write_text("".join(lines))


{"red": red, "green": green}[step]()
```

## x-gowiden.py

Made `4ed4ed50d` and `639edbbb7`.

```python
"""Widen project_qa_git_tree to the reading forms of git's writing commands. Usage: x-gowiden.py <worktree> red|green."""

import pathlib
import sys

rules = pathlib.Path(sys.argv[1]) / "src-go/qa/rules"
step = sys.argv[2]


def edit(rel, *pairs):
    path = rules / rel
    text = path.read_text()
    for old, new in pairs:
        if text.count(old) != 1:
            raise SystemExit(f"{rel}: found {text.count(old)} times: {old[:90]}")
        text = text.replace(old, new)
    path.write_text(text)


def red():
    forms = (
        '{"git", "config", "--get", "core.bare"}',
        '{"git", "-C", "..", "tag", "--list"}',
        '{"git", "branch", "--show-current"}',
        '{"git", "remote", "get-url", "origin"}',
        '{"git", "worktree", "list"}',
    )
    path = rules / "testdata/qagittree/src/fix/qa/badsuite/bad_test.go"
    path.write_text(
        path.read_text()
        + "\n// A command that can also write is a question in its reading form.\n"
        "func TestReadsWithACommandThatAlsoWrites(t *testing.T) {\n"
        "\tfor _, got := range []string{\n"
        + "".join(
            f"\t\t(proc.OS{{}}).Run(proc.Cmd{{Argv: []string{form}, Dir: \"../..\"}}), // want `a suite asks git about a directory nobody checked`\n"
            for form in forms
        )
        + '\t} {\n\t\tif got == "" {\n\t\t\tt.Fatal()\n\t\t}\n\t}\n}\n'
    )
    edit(
        "testdata/qagittree/src/fix/qa/goodgit/suite_test.go",
        (
            '"commit", "-q"}}),\n',
            '"commit", "-q"}}),\n'
            '\t\t(proc.OS{}).Run(proc.Cmd{Argv: []string{"git", "config", "user.name", "t"}, Dir: dir}),\n'
            '\t\t(proc.OS{}).Run(proc.Cmd{Argv: []string{"git", "tag", "v1"}, Dir: dir}),\n'
            '\t\t(proc.OS{}).Run(proc.Cmd{Argv: []string{"git", "remote", "add", "origin", dir}, Dir: dir}),\n',
        ),
    )


def green():
    edit(
        "gittree.go",
        (
            "// gitWrites are the git commands a test makes or changes a repository of its own with. Some also read\n"
            "// (config --get, tag --list, branch --show-current, remote get-url), and those forms are not caught.\n",
            "// gitWrites are the git commands a test makes or changes a repository of its own with.\n",
        ),
        (
            "// gitValueOptions are git's own",
            "// gitReads are the words that make one of gitWrites a question: config --get reads, config alone sets.\n"
            "var gitReads = map[string][]string{\n"
            '\t"branch":   {"--list", "--show-current", "--contains"},\n'
            '\t"config":   {"--get", "--get-all", "--get-regexp", "--list", "-l"},\n'
            '\t"remote":   {"get-url", "show", "-v"},\n'
            '\t"tag":      {"--list", "-l", "--contains", "--points-at"},\n'
            '\t"worktree": {"list"},\n'
            "}\n\n// gitValueOptions are git's own",
        ),
        ("Not caught: a reading form of one of those, such as config --get or tag --list; a package", "Not caught: a package"),
        (
            "a repository (gitWrites).\n",
            "a repository (gitWrites), unless one of its words makes it a question (gitReads).\n",
        ),
        (
            'if verb := gitWord(words[1:]); verb != "" && !slices.Contains(gitWrites, verb) {\n',
            'if verb := gitWord(words[1:]); verb != "" && (!slices.Contains(gitWrites, verb) || readsWith(verb, words)) {\n',
        ),
        (
            "// commandWords is the words",
            "// readsWith is whether one of words makes the writing command verb a question.\n"
            "func readsWith(verb string, words []string) bool {\n"
            "\treturn slices.ContainsFunc(words, func(w string) bool { return slices.Contains(gitReads[verb], w) })\n"
            "}\n\n// commandWords is the words",
        ),
    )


{"red": red, "green": green}[step]()
```

## x-pywiden.py

Made `3edda5061`.

```python
"""suite-git-root-unchecked reads the rest of the project's Python. Usage: x-pywiden.py <worktree>."""

import pathlib
import sys

root = pathlib.Path(sys.argv[1])


def edit(name, *pairs):
    path = root / name
    text = path.read_text()
    for old, new in pairs:
        if text.count(old) != 1:
            raise SystemExit(f"{name}: found {text.count(old)} times: {old[:80]}")
        text = text.replace(old, new)
    path.write_text(text)


edit(
    "tests/helpers/test_git_top.py",
    (
        "        cwd = command.keyword(\"cwd\")\n"
        "        given = command.directories() if command.call is None else [cwd] if cwd is not None else []\n",
        "        given = command.directories() if command.call is None else command.handed_directory()\n",
    ),
    (
        "    def keyword(self, name: str) -> ast.expr | None:\n",
        "    def handed_directory(self) -> list[ast.expr]:\n"
        '        """The call\'s `cwd=`, or what follows the list in a call of the module\'s own runner: `sh([...], top)`."""\n'
        '        cwd = self.keyword("cwd")\n'
        "        if cwd is not None:\n"
        "            return [cwd]\n"
        "        return self.call.args[1:2] if self.call and _callee(self.call) not in RUNNERS else []\n"
        "\n"
        "    def keyword(self, name: str) -> ast.expr | None:\n",
    ),
    (
        "    def test_a_shell_string_is_reported(self) -> None:\n",
        "    def test_a_directory_given_to_the_modules_own_runner_is_reported(self) -> None:\n"
        "        self.reported((\n"
        "            ('def sh(args, cwd):\\n    pass\\nsh([\"git\", \"log\"], ROOT)', \"ROOT\"),\n"
        "            ('sh([\"git\", \"log\"], str(ROOT))', \"str(ROOT)\"),\n"
        "        ))\n"
        "        self.clean(('sh([\"git\", \"log\"], checked_top(ROOT))', 'sh([\"git\", \"log\"], scratch)'))\n"
        "\n"
        "    def test_a_shell_string_is_reported(self) -> None:\n",
    ),
    (
        "        listed = subprocess.run([\"git\", \"-C\", checked_top(ROOT), \"ls-files\", \"-z\", \"--cached\", \"--others\",\n"
        '                                 "--exclude-standard", "--", "tests/*.py", "helpers/*.py"],\n',
        "        listed = subprocess.run([\"git\", \"-C\", checked_top(ROOT), \"ls-files\", \"-z\", \"--cached\", \"--others\",\n"
        '                                 "--exclude-standard", "--", "*.py"],\n',
    ),
    (
        '        for tree, judge, fix in (\n'
        '            ("tests/", findings, "take the directory from checked_top"),\n'
        '            ("helpers/", helper_findings, f"check the directory with --show-prefix and give git {OWN_ENV}()"),\n'
        "        ):\n"
        "            under = [path for path in paths if path.startswith(tree)]\n"
        "            self.assertGreater(len(under), 10, tree)\n",
        '        helpers = [path for path in paths if path.startswith("helpers/")]\n'
        "        for under, judge, fix in (\n"
        '            ([path for path in paths if path not in helpers], findings, "take the directory from checked_top"),\n'
        '            (helpers, helper_findings, f"check the directory with --show-prefix and give git {OWN_ENV}()"),\n'
        "        ):\n"
        "            self.assertGreater(len(under), 10)\n",
    ),
)
```

## x-pywiden2.py

Made `3edda5061`.

```python
"""What goes with x-pywiden.py: fixtures, routing, spec, QA.md. Usage: x-pywiden2.py <worktree>."""

import pathlib
import sys

root = pathlib.Path(sys.argv[1])


def edit(name, *pairs):
    path = root / name
    text = path.read_text()
    for old, new, count in pairs:
        if text.count(old) != count:
            raise SystemExit(f"{name}: found {text.count(old)} times: {old[:80]}")
        text = text.replace(old, new)
    path.write_text(text)


edit(
    ".semgrep/exit-count.py",
    ('["git", "merge-base", "--is-ancestor", *chunk]', '["git", "-C", ".", "merge-base", "--is-ancestor", *chunk]', 1),
    ('argv = ["git", "status"]', 'argv = ["git", "-C", ".", "status"]', 1),
)
edit(
    "scripts/qa-routing.tsv",
    ("reads every Python suite and helper, so a change to one runs it.", "reads every Python file, so a change to one runs it.", 1),
    ("also\ttests/*.py,helpers/*.py\tunit-tests:tests.helpers.test_git_top", "also\t*.py\tunit-tests:tests.helpers.test_git_top", 1),
)
edit(
    "CLAUDE/Plan/00192-bash-line-in-the-sand-go-for-tooling/SPEC-qa-changed.md",
    (
        "reads the Python files under `helpers/` too (issue #791), so the row of B84 also matches a changed one.",
        "reads every Python file (issue #791), so the row of B84 matches any changed one.",
        1,
    ),
)
edit(
    "CLAUDE/QA.md",
    (
        "**What it is.** A Python suite or helper that asks git about a directory nobody checked is the top of its own\n"
        "checkout. The rule is a unit test, `tests/helpers/test_git_top.py`, and reads every Python file under `tests/` and\n"
        "`helpers/`. A git command is a list,",
        "**What it is.** A Python file that asks git about a directory nobody checked is the top of its own\n"
        "checkout. The rule is a unit test, `tests/helpers/test_git_top.py`, and reads every Python file of the\n"
        "project. It judges the files under `helpers/` as helpers and all others as suites. A git command is a list,",
        1,
    ),
    (
        "is given by `-C`, `--git-dir`, `--work-tree` or `cwd=`.\n",
        "is given by `-C`, `--git-dir`, `--work-tree` or `cwd=`, or follows the list in a call of the file's own runner.\n",
        1,
    ),
)
```

## x-pywiden3.py

Made `3edda5061`.

```python
"""The routing data that goes with the wider Python and plan-helper reading. Usage: x-pywiden3.py <worktree>."""

import json
import pathlib
import sys

root = pathlib.Path(sys.argv[1])


def edit(name, old, new):
    path = root / name
    text = path.read_text()
    if text.count(old) != 1:
        raise SystemExit(f"{name}: found {text.count(old)} times: {old[:80]}")
    path.write_text(text.replace(old, new))


edit(
    "scripts/qa-routing.tsv",
    "also\tCLAUDE/Plan/mkplan.bash\tgo\t-\tqa/bashlimits,qa/cmd/qa-find-race,qa/ghscopes\n",
    "also\tCLAUDE/Plan/mkplan.bash\tgo\t-\tqa/bashlimits,qa/cmd/qa-find-race,qa/cmd/qa-patterns,qa/ghscopes\n",
)
edit(
    "src-go/qa/changed/classify_test.go",
    '\t\t".semgrep/unread.py":  {"gitleaks", "go", "hooks-path", "nested-scratch"},\n',
    '\t\t".semgrep/unread.py":  {"gitleaks", "go", "hooks-path", "nested-scratch", "unit-tests"}, // unit-tests: B85\n',
)
NAME = "src-go/qa/changed/testdata/deviations.json"
known = json.loads((root / NAME).read_text())
for scenario in ("file-untracked-skip-py", "git-modified-untracked-deleted"):
    bugs, reason = known[scenario]["bugs"], known[scenario]["reason"]
    head = f'  "{scenario}": {{\n    "bugs": [\n' + ",\n".join(f'      "{bug}"' for bug in bugs)
    edit(NAME, head + "\n", head + ',\n      "B85"\n')
    # The reason's text stands in more than one scenario, so it is changed inside this one alone.
    path = root / NAME
    text = path.read_text()
    at = text.index(f'  "{scenario}": {{')
    end = text.index("\n  }", at)
    block = text[at:end]
    if not block.endswith('"'):
        raise SystemExit(f"{scenario}: the reason is not last")
    added = "; a changed Python file also runs the unit test that reads every Python file (B85)"
    path.write_text(text[:at] + block[:-1] + added + '"' + text[end:])
    changed = json.loads(path.read_text())[scenario]
    if changed["bugs"] != [*bugs, "B85"] or changed["reason"] != reason + added:
        raise SystemExit(f"{scenario}: not as meant")
```

## x-flip.py

Made `81a46c555`, after the diff of the reporting mode was reversed with `git apply -R`.

```python
"""The five checkout-root rules block; the reporting mode goes. Run after `git apply -R reporting.diff`.

Usage: x-flip.py <worktree>
"""

import pathlib
import sys

root = pathlib.Path(sys.argv[1])


def edit(name, *pairs):
    path = root / name
    text = path.read_text()
    for old, new, count in pairs:
        if text.count(old) != count:
            raise SystemExit(f"{name}: found {text.count(old)} times, not {count}: {old[:80]}")
        text = text.replace(old, new)
    path.write_text(text)


for gone in ("reporting.go", "reporting_test.go"):
    (root / "src-go/qa/internal/semgrepreport" / gone).unlink()

edit(
    "src-go/qa/rules/table.go",
    ("RunnerVerdictInStatus, RunnerVerdictDropped}\n", "RunnerVerdictInStatus, RunnerVerdictDropped, QAGitTree}\n", 1),
    (
        "// ReportingUntil is the issue that makes the rules of Reporting block.\n"
        'const ReportingUntil = "#791"\n'
        "\n"
        "// Reporting is the rules that print their findings and fail nothing (src-go/qa/reportdriver). A rule is\n"
        "// here only while its class still has known instances outside the code it reads: QAGitTree moves to All\n"
        "// with issue #791.\n"
        "func Reporting() []*analysis.Analyzer {\n"
        "\treturn []*analysis.Analyzer{QAGitTree}\n"
        "}\n"
        "\n",
        "",
        1,
    ),
)
edit(
    "src-go/qa/rules/rules_test.go",
    ("analysis.Validate(slices.Concat(All(), Reporting()))", "analysis.Validate(All())", 1),
    (
        "\tif all, reporting := len(All()), len(Reporting()); all != 99 || reporting != 1 {\n"
        '\t\tt.Fatalf("want 99 blocking rules and 1 reporting, got %d and %d", all, reporting)\n',
        "\tif got := len(All()); got != 100 {\n"
        '\t\tt.Fatalf("want 100 rules, got %d", got)\n',
        1,
    ),
)
edit(
    "src-go/qa/cmd/qa-patterns/real_test.go",
    ('\t"path/filepath"\n\t"strings"\n', '\t"path/filepath"\n\t"regexp"\n\t"strings"\n', 1),
    ('if strings.Contains(got.stdout, "CLAUDE/Plan/mkplan.bash:") {', 'if strings.Contains(got.stdout, "✗ CLAUDE/Plan/mkplan.bash\\n") {', 1),
    (
        '\t\tfor rule, line := range map[string]string{"plan-root-from-git": ":2", "qa-suite-own-checkout-git": ":3"} {\n'
        '\t\t\tif !strings.Contains(got.stdout, "REPORT "+rule+" (blocks with #791): "+rel+line+"\\n") {\n'
        '\t\t\t\tt.Errorf("%s did not report %s%s:\\n%s", rule, rel, line, got.stdout)\n'
        "\t\t\t}\n"
        "\t\t}\n",
        '\t\tfound := regexp.MustCompile("(?m)^  ✗ " + regexp.QuoteMeta(rel) + "\\n    .*plan-root-from-git:2 .*qa-suite-own-checkout-git:3 ")\n'
        "\t\tif got.code != patterns.ExitFailed || !found.MatchString(got.stdout) {\n"
        '\t\t\tt.Errorf("exit %d, %s was not refused by both rules:\\n%s", got.code, rel, got.stdout)\n'
        "\t\t}\n",
        1,
    ),
)
edit(
    "tests/helpers/test_git_top.py",
    (
        "    def test_the_sweep_prints_what_it_finds_in_the_suites_and_the_helpers(self) -> None:\n"
        '        """It reports and does not fail until issue #791 has fixed the class; then it asserts none."""\n',
        "    def test_no_python_file_asks_git_about_a_directory_nobody_checked(self) -> None:\n",
        1,
    ),
    (
        "            for path in under:\n"
        '                for line in judge((ROOT / path).read_text(encoding="utf-8"), path):\n'
        '                    print(f"REPORT {RULE_ID} (blocks with #791): {line}: {fix}", file=sys.stderr)\n',
        '            found = [line for path in under for line in judge((ROOT / path).read_text(encoding="utf-8"), path)]\n'
        '            self.assertEqual(found, [], f"{RULE_ID} (CLAUDE/QA.md): {fix}")\n',
        1,
    ),
)
edit(
    "CLAUDE/QA.md",
    (
        "**It reports, and blocks with issue #791.** A finding is one `REPORT` line, which `qa-changed` and\n"
        "`qa-all` also show under a passing check, and it fails nothing. The same holds for the other rules of\n"
        "the class. Issue #791 fixes every place they report and then makes all of them block.\n"
        "\n",
        "",
        1,
    ),
    (
        "all others as suites. A git command is a list, a list bound to a name, or a shell string that starts with `git `; its directory\n"
        "is given by `-C`, `--git-dir`, `--work-tree` or `cwd=`, or follows the list in a call of the file's own runner.\n",
        "all others as suites. A git command is a list, a list bound to a name, or a shell string that starts\n"
        "with `git `; its directory is given by `-C`, `--git-dir`, `--work-tree` or `cwd=`, or follows the list in a call\n"
        "of the file's own runner.\n",
        1,
    ),
    ("**It reports, and blocks with issue #791**, as [qa-gate-bare-git](#qa-gate-bare-git) does.\n\n", "", 4),
)
edit(
    "CLAUDE/GoProjectRules.md",
    (
        "**It reports, and blocks with issue #791.** It is in `Reporting`, not in `All`\n"
        "(`src-go/qa/rules/table.go`): `scripts/qa-go-qa.bash` runs it after the blocking rules, prints a\n"
        "`REPORT` line per finding and does not fail on one, because the class still has known instances outside Go.\n"
        "\n",
        "",
        1,
    ),
    (
        "changes a repository (`gitWrites`) is clean. In the main module",
        "changes a repository (`gitWrites`) is clean, unless one of its words makes it a question (`gitReads`:\n"
        "`config --get`, `tag --list`, `branch --show-current`, `remote get-url`). In the main module",
        1,
    ),
    (
        "held in a variable; a top level asked for and not compared; the reading forms of `gitWrites`, such as\n"
        "`config --get`, `tag --list`, `branch --show-current` and `remote get-url` (issue #791).\n",
        "held in a variable; a top level asked for and not compared.\n",
        1,
    ),
)
```

## x-prodjudge.py

Made `5df04651e`.

```python
"""Says in the rule's catalogue text which Python files are judged as helpers."""

import pathlib
import sys

OLD = "It judges the files under `helpers/` as helpers and all others as suites."
NEW = "It judges tests, rule fixtures and the tools under `CLAUDE/` as suites, and all others as helpers."

page = pathlib.Path(sys.argv[1]) / "CLAUDE/QA.md"
text = page.read_text(encoding="utf-8")
if text.count(OLD) != 1:
    sys.exit(f"{page}: the sentence is there {text.count(OLD)} times, wanted once")
page.write_text(text.replace(OLD, NEW), encoding="utf-8")
print("CLAUDE/QA.md: 1 sentence")
```

## x-guardprobe.py

Made no commit: it asks the guards about each changed file.

```python
"""Ask the edit guards about each file a program changed on a copy, before the real run.

Usage: x-guardprobe.py <worktree> <changed copy> <empty folder for the payloads> [<copy of the old state>]
One Edit payload per file: the file's real path, the lines taken out as old_string and only the new lines as
new_string. The daemon's probe writes nothing. Prints each refusal whole, then the counts.
"""

import concurrent.futures
import difflib
import json
import pathlib
import subprocess
import sys

tree, copy, payloads = (pathlib.Path(arg).resolve() for arg in sys.argv[1:4])
base = pathlib.Path(sys.argv[4]).resolve() if len(sys.argv) > 4 else tree
PROBE = "/workspace/.claude/hooks-daemon/bin/hooks-daemon"


def changed():
    for path in sorted(copy.rglob("*")):
        rel = path.relative_to(copy)
        real = base / rel
        if path.is_symlink() or not path.is_file():
            continue
        if not real.is_file():
            yield rel, "", path.read_text()
        elif path.read_bytes() != real.read_bytes():
            yield rel, real.read_text(), path.read_text()


def ask(item):
    number, (rel, old, new) = item
    lines = list(difflib.ndiff(old.splitlines(), new.splitlines()))
    payload = {
        "tool_name": "Edit",
        "cwd": str(tree),
        "tool_input": {
            "file_path": str(tree / rel),
            "old_string": "\n".join(line[2:] for line in lines if line.startswith("- ")),
            "new_string": "\n".join(line[2:] for line in lines if line.startswith("+ ")),
        },
    }
    file = payloads / f"{number}.json"
    file.write_text(json.dumps(payload))
    done = subprocess.run([PROBE, "probe", "PreToolUse", "--file", str(file)], cwd="/workspace",
                          capture_output=True, text=True, check=False, timeout=120)
    return rel, done


items = list(enumerate(changed()))
refused = unjudged = 0
with concurrent.futures.ThreadPoolExecutor(3) as pool:
    for rel, done in pool.map(ask, items):
        text = done.stdout + done.stderr
        if "BLOCKED" in text or '"deny"' in text:
            refused += 1
            print("REFUSED", rel, "exit", done.returncode, "\n", text[:3000])
        elif done.returncode or "not judged" in text.lower() or "budget" in text:
            unjudged += 1
            print("UNJUDGED", rel, "exit", done.returncode, "\n", text[:600])
print(f"{len(items)} files probed, {refused} refused, {unjudged} not judged")
```

## x-unsetgit.py

Made the 18 suites' line in `e44cb0cab`.

```python
"""Put `unset GIT_DIR GIT_WORK_TREE` after the strict-mode line of each suite the rule names.

Usage: x-unsetgit.py <tree> <gate output>. The gate output holds, per file, a line with the path and
a line with <rule>:<line>. Only scripts/test-*.bash are changed: the gates are edited by hand, since
there the line goes after checked_top.
"""

import pathlib
import re
import sys

tree = pathlib.Path(sys.argv[1])
report = pathlib.Path(sys.argv[2]).read_text(encoding="utf-8")
found = re.findall(r"✗ (scripts/test-[\w-]+\.bash)\n\s+script-repo-in-caller-git:(\d+) ", report)
if len(found) != 18:
    sys.exit(f"expected 18 suites, the report names {len(found)}")
for name, number in found:
    path = tree / name
    lines = path.read_text(encoding="utf-8").splitlines(keepends=True)
    at = int(number)
    if not lines[at - 1].startswith("set -"):
        sys.exit(f"{name}:{at} is not the strict-mode line")
    lines.insert(at, "unset GIT_DIR GIT_WORK_TREE\n")
    path.write_text("".join(lines), encoding="utf-8")
    print(f"{name}:{at + 1}")
```

## x-qadoc.py

Made the `CLAUDE/QA.md` part of `4e99380f7`.

````python
"""Add the catalogue sections of the two new rules to CLAUDE/QA.md under the tree named first."""
import pathlib
import sys

path = pathlib.Path(sys.argv[1]) / "CLAUDE/QA.md"
text = path.read_text()


def swap(old, new):
    global text
    if text.count(old) != 1:
        raise SystemExit(f"expected once, found {text.count(old)}: {old[:60]!r}")
    text = text.replace(old, new)


swap("""[plan-root-from-git](#plan-root-from-git), and the Python suites have
[suite-git-root-unchecked](#suite-git-root-unchecked).
""", """[plan-root-from-git](#plan-root-from-git), and Python has
[suite-git-root-unchecked](#suite-git-root-unchecked). A repository a script keeps or makes has
[plan-kept-repo-by-directory](#plan-kept-repo-by-directory) and
[script-repo-in-caller-git](#script-repo-in-caller-git).
""")

swap("""### suite-git-root-unchecked
""", """### plan-kept-repo-by-directory

**What it is.** A plan script that takes a kept repository from `plan_git_cache` and then runs
`git -C` or `cd` on that directory.

**Why it is banned.** The folder is kept between runs, so it can be there without being a whole
repository, and git given a directory may answer from a repository around it (issue #791).

**How to fix a finding.** Name the repository, so that git reads that one or fails:

```bash
git --git-dir="$mirror" rev-parse --git-dir >/dev/null || fail "$mirror is not a git repository"
git --git-dir="$mirror" fetch origin
```

**What it does not see.** A kept repository whose path does not come from `plan_git_cache`, and one
handed to a function under another name.

### script-repo-in-caller-git

**What it is.** A script in `scripts/`, suites included, that makes a repository (`git init`,
`git clone`, `git worktree add`) with no `unset GIT_DIR GIT_WORK_TREE` on an earlier line. A file has
one finding, at the first repository it makes.

**Why it is banned.** Those two variables decide which repository git uses, before `-C` and before the
current directory. A script that makes its own repository must act on that one only (issue #791).

**How to fix a finding.** Put this line after `set -…`. A gate that calls `checked_top` puts it after
that call, because `checked_top` reads the variables:

```bash
unset GIT_DIR GIT_WORK_TREE
```

`qa-all.bash` and `qa-changed.bash` drop both variables for every check they start
([suite-env-isolated](#suite-env-isolated)). The line in the script covers a run by hand.

**What it does not see.** A repository made through a wrapper with another name than `in_git` or
`git_in`, and a fixture repository made by a Python or Go test.

### suite-git-root-unchecked
""")

swap("""(`BASH_FUNC_*`), `BASH_ENV` and `ENV`. It also replaces""",
     """(`BASH_FUNC_*`), `BASH_ENV` and `ENV`, and `GIT_DIR` and `GIT_WORK_TREE`. It also replaces""")

path.write_text(text)
````

## x-search4.py

Made the public form of the fourth search.

```python
"""Make the public form of the fourth search: the places and commands, without how each one goes wrong.

Usage: x-search4.py <the searcher's file> <the file to write>
"""
import pathlib
import sys

source, target = (pathlib.Path(arg) for arg in sys.argv[1:3])
lines = source.read_text().splitlines()
# The rows of code owned elsewhere, which its owners have.
ELSEWHERE = {str(number) for number in (*range(7, 11), *range(13, 18), *range(20, 24))}


def is_row(line):
    return line.startswith("|")


out = []
drop = False
for line in lines:
    if is_row(line):
        cells = [cell.strip() for cell in line.strip().strip("|").split("|")]
        if cells[-1] == "What goes wrong":
            drop = True
        if drop:
            if cells[0] in ELSEWHERE:
                continue
            cells = cells[:-1]
        out.append("| " + " | ".join(cells) + " |")
        continue
    drop = False
    out.append(line)
text = "\n".join(out) + "\n"


def cut(start, end, new):
    """Replace from the only `start` up to the next `end`."""
    global text
    if text.count(start) != 1:
        raise SystemExit(f"expected once, found {text.count(start)}: {start!r}")
    first = text.index(start)
    last = text.index(end, first)
    text = text[:first] + new + text[last:]


cut("Tree: commit aa47c15f1.", "## Technique", """Tree: commit aa47c15f1. Found by reading; no case below was reproduced by running it.
Result: 27 repositories, 35 places with no check (28 outside the plan folders, 7 inside).

This is the searcher's report with two things taken out: how each place goes wrong, and the rows of 13 places in
code owned elsewhere, which were reported to the owners. The other rows keep their numbers. What was done about each
is in the [record](2026-12-25-gate-root-not-toplevel-part-2.md).

""")
cut('"Env only" means', "## Repositories", "")
cut("Rows 4, 5, 11 and 12 rest on", "## Uses with no check, in the plan folders", """Rows 4, 5, 11 and 12 rest on general knowledge of the Ansible git module, whose source is not in this tree.

""")
cut("  00183, 00194, 00201, 00232, 00254). None clears", "- **run.bash:**", """  00183, 00194, 00201, 00232, 00254). Not counted, as with the other fixtures below.
""")
cut("play-vm-test-lab.yml (334) need an empty `--show-prefix`.", "- **Python `require_top`", """play-vm-test-lab.yml (334) need an empty `--show-prefix`.
""")
cut("checked by the definition. Most suites seen", "### The repository is whichever", """checked by the definition. Not counted.

""")
target.write_text(text)
```

## x-review2.py

Made `cf856952d`, but for one sign of the pattern, which was changed with the editor.

```python
"""Widen the rules script-repo-in-caller-git, plan-kept-repo-by-directory and suite-git-root-unchecked, and their tests."""

import pathlib
import sys

root = pathlib.Path(sys.argv[1])


def edit(rel, pairs):
    path = root / rel
    text = path.read_text()
    for old, new in pairs:
        if text.count(old) != 1:
            raise SystemExit(f"{rel}: {text.count(old)} of: {old[:80]}")
        text = text.replace(old, new)
    path.write_text(text)


WORD = """(?:[^ \\t\\n"'';|&()#]|"[^"\\n]*"|''[^''\\n]*'')+"""
OPTIONS = f"(?:(?:-[cC][ \\t]+{WORD}|-{WORD})[ \\t]+)*"
CLEAN = "(?:unset (?:-v )?(?:GIT_DIR GIT_WORK_TREE|GIT_WORK_TREE GIT_DIR)|plan_init)\\b"
RULE = (
    f"\\A(?:(?!{CLEAN})[^\\n]*\\n)*?\\K(?![ \\t]*#|{CLEAN})[^\\n]*"
    f"\\b(?:git|(?:in_git|git_in)(?:[ \\t]+{WORD})?)[ \\t]+{OPTIONS}"
    "(?:init|clone|worktree[ \\t]+add)(?=[ \\t\\n;|&)]|\\z)"
)

edit(".semgrep/bash-conventions.yml", [
    ("""pattern-regex: '\\A(?:(?![ \\t]*unset GIT_DIR GIT_WORK_TREE\\b)[^\\n]*\\n)*?\\K(?![ \\t]*(?:#|unset GIT_DIR GIT_WORK_TREE\\b))[^\\n]*\\b(?:git|in_git|git_in)[ \\t]+(?:(?:-[cC][ \\t]+)?(?:"[^"\\n]*"|[^ \\t\\n"]+)[ \\t]+)*?(?:init|clone|worktree[ \\t]+add)[ \\t]'""",
     f"pattern-regex: '{RULE}'"),
    ("""  # made; the clean cases are in src-go/qa/cmd/qa-patterns/real_test.go, since a fixture is one file.
  #
""",
     """  # made; the clean cases are in src-go/qa/cmd/qa-patterns/real_test.go, since a fixture is one file.
  # The drop is a line of its own at the first column, so it is not one inside a function; in a plan
  # script plan_init is one, because it drops both.
  #
"""),
    ("""      it. See CLAUDE/QA.md "script-repo-in-caller-git".
    paths:
      include:
        - 'scripts/**/*.bash'
""",
     """      it; in a plan script plan_init does it. See CLAUDE/QA.md "script-repo-in-caller-git".
    paths:
      include:
        - 'scripts/**/*.bash'
        - 'CLAUDE/Plan/**/*.bash'
        - 'CLAUDE/Plan/**/*.sh'
"""),
    ("|\\bcd[ \\t]+(?:--[ \\t]+)?)[ \\t]*\"?\\$\\{?\\1", "|\\b(?:cd|pushd)[ \\t]+(?:--[ \\t]+)?)[ \\t]*\"?\\$\\{?\\1"),
    ("directory (git -C, or cd), so when", "directory (git -C, cd or pushd), so when"),
])

edit(".semgrep/bash-conventions.bash", [
    ("    # ok: plan-kept-repo-by-directory\n    keptThree=",
     "    # ruleid: plan-kept-repo-by-directory\n    keptFour=\"$(plan_git_cache four)\"\n"
     "    pushd \"${keptFour}\" >/dev/null || return 1\n"
     "    # ok: plan-kept-repo-by-directory\n    keptThree="),
])

edit("src-go/qa/cmd/qa-patterns/real_test.go", [
    ("""// first. A strict-mode line in a script it writes later does not ask for a second one.
""",
     """// first, and so does a plan script, where plan_init drops them. A strict-mode line in a script it
// writes later does not ask for a second one.
"""),
    ("""		"scripts/test-dropped.bash":  strict""",
     """		"scripts/test-named.bash":    strict + "git --git-dir=\\"$work/repo\\" init -q\\n",
		"scripts/test-quoted.bash":   strict + "git -c user.name=\\"a b\\" -c 'x.y=1 2' init\\n",
		"scripts/test-helper.bash":   strict + "in_git \\"$work/repo\\" init -q\\n",
		"scripts/test-function.bash": strict + "f() {\\n    " + drop + "}\\n" + create,
		"CLAUDE/Plan/00001-x/a.bash": strict + create,
		"CLAUDE/Plan/00001-x/b.bash": strict + "plan_init \\"${BASH_SOURCE[0]}\\"\\n" + create,
		"scripts/test-order.bash":    strict + "unset GIT_WORK_TREE GIT_DIR\\n" + create,
		"scripts/test-message.bash":  strict + "in_git \\"$work/repo\\" commit -qm init --allow-empty\\n",
		"scripts/test-dropped.bash":  strict"""),
    ("""		"test-kept": "3", "test-late": "3", "test-clone": "3", "test-worktree": "3",
	} {
		found := regexp.MustCompile("(?m)^  ✗ scripts/" + rel +""",
     """		"scripts/test-kept": "3", "scripts/test-late": "3", "scripts/test-clone": "3", "scripts/test-worktree": "3",
		"scripts/test-named": "3", "scripts/test-quoted": "3", "scripts/test-helper": "3", "scripts/test-function": "6",
		"CLAUDE/Plan/00001-x/a": "3",
	} {
		found := regexp.MustCompile("(?m)^  ✗ " + rel +"""),
    ("""range []string{"test-dropped", "test-comment"} {
		clean := regexp.MustCompile("(?m)^  ✗ scripts/" + rel +""",
     """range []string{
		"scripts/test-dropped", "scripts/test-comment", "scripts/test-order", "scripts/test-message", "CLAUDE/Plan/00001-x/b",
	} {
		clean := regexp.MustCompile("(?m)^  ✗ " + rel +"""),
])

edit("tests/helpers/test_git_top.py", [
    ("- or no directory at all, which is the caller's.\n", "- or no directory at all, or `.`: both are the caller's.\n"),
    ("""    return (call is not None and _callee(call) in RUNNERS and not command.directories()
            and command.keyword("cwd") is None and all""",
     """    here = all(_text(directory) == "." for directory in command.directories())
    return (call is not None and _callee(call) in RUNNERS and here
            and command.keyword("cwd") is None and all"""),
    ("""    def test_a_directory_given_to_the_modules_own_runner_is_reported(self) -> None:
""",
     """    def test_the_callers_directory_by_its_name_is_reported(self) -> None:
        self.reported((
            ('subprocess.run(["git", "-C", ".", "log"], check=True)', "no directory"),
            ('argv = ["git", "-C", "."]\\nsubprocess.run([*argv, "log"], check=True)', "no directory"),
        ))
        self.clean(('subprocess.run(["git", "-C", ".", "log"], cwd=scratch, check=True)',))

    def test_a_directory_given_to_the_modules_own_runner_is_reported(self) -> None:
"""),
])
```

## x-record2.py

Made the record's and the catalogue's changes after the second review.

```python
"""Bring the DBF record of #791, part two, to the state after its second review, and the catalogue with it."""

import pathlib
import re
import sys

root = pathlib.Path(sys.argv[1])


def edit(rel, pairs):
    """Replace each old text once; any run of spaces in it stands for any run, as tables are realigned."""
    path = root / rel
    text = path.read_text()
    for old, new in pairs:
        pattern = r"\s+".join(re.escape(word) for word in old.split())
        found = re.findall(pattern, text)
        if len(found) != 1:
            raise SystemExit(f"{rel}: {len(found)} of: {old[:80]}")
        text = text.replace(found[0], new)
    path.write_text(text)


edit("CLAUDE/DBF/2026-12-25-gate-root-not-toplevel-part-2.md", [
    ("**State: fixed, second review pending.**", "**State: fixed.**"),
    ("**Is the reported behaviour pinned by a test?** Yes: the suites listed under Proof run each repaired tool in a directory inside another repository and expect a refusal.",
     "**Is the reported behaviour pinned by a test?** Yes, for the tools whose suites are listed under Proof: each is run in a\n"
     "directory inside another repository and must refuse. The changes with no such test are named there too."),
    ("| every script in `scripts/` |", "| `*.bash` in `scripts/`, and the plan scripts |"),
    ("| `unset GIT_DIR GIT_WORK_TREE` before a repository is made |",
     "| `unset GIT_DIR GIT_WORK_TREE`, or `plan_init`, before a repository is made |"),
    ("a package that calls `CheckTop` after its other questions, or on another directory.",
     "a package that calls `CheckTop` after its other questions, or on another directory: the rule\n"
     "  judges a package, not each question it asks."),
    ("its path; a kept repository whose path does not come from `plan_git_cache`.",
     "its path; a kept repository whose path does not come from `plan_git_cache`, or that is used under a second name or in\n"
     "  another file than the one that names it. A message that quotes such a command is taken for one."),
    ("The scripts among them lie at the top of", "The scripts among them lie at the top of"),
    ("the plan scripts and plan Python tools, `run.bash`, the helpers, `disk-triage`.",
     "the plan scripts and plan Python tools, `run.bash`, the helpers.\n"
     "- *In the class, missed by the rule that reads the file, fixed:* the linked worktrees in `disk-triage`. Its package already\n"
     "  called `CheckTop` for another question. Referred below."),
    ("| fixed in `plan_init`, which every plan script calls |", "| fixed in `plan_init`; the rule now reads plan scripts |"),
    ("the Python rule gave 19 lines in 7 helpers, nine in five plan tools, and three in two handlers.",
     "the Python rule gave 19 lines in 7 helpers, nine in five plan tools, two in a rule fixture, and three in two handlers.\n"
     "- After the second review the wider rules named **nine scripts** at `cf856952d`, eight of them in plan folders, and the\n"
     "  same fixture again."),
    ("| Plan folders | 49 | 43 scripts, the plan library, and five Python tools |",
     "| Plan folders | 53 | 47 scripts, the plan library, and five Python tools |"),
    ("| Suites that make a repository | 18 | one line each |",
     "| Suites that make a repository | 18 | the line that drops the variables, and new cases in some |"),
    ("| One each | 3 | `run.bash`, `fedora-install/push.bash`, `src-go/internal/disktriage` |",
     "| One each | 4 | `run.bash`, `fedora-install/push.bash`, `src-go/internal/disktriage`, `.semgrep/exit-count.py` |"),
    ("| **Total** | **98** |", "| **Total** | **103** |"),
    ("| The Python rule, every other file | nine lines in five plan tools, on the tree of `071ff5985` | `3edda5061` |",
     "| The Python rule, every other file | 11 lines in six files, on the tree of `071ff5985` | `3edda5061` |\n"
     "| The rules after the second review | `cf856952d`: nine scripts, two lines in a rule fixture | the next commit |"),
    ("**1. Shell outside", "**1. Shell outside"),
    ("**2. The Python and plan rules judge a file, not each function or each clone (#792).** The same bullet. Four places were missed that way (rows 19, 31, 34 and 35) and are fixed.",
     "**2. The Go rule judges a package, and the Python and plan rules a file, not each function or each clone (#792).** The same\n"
     "bullet. Five places were missed that way (rows 19, 31, 34 and 35, and `disk-triage`) and are fixed."),
    ("**Second round:** pending.",
     "**Second round**, on the text and tree this branch had before its last two commits: *does not conform (spec 1.1.0)*, seven\n"
     "findings. The report is in\n"
     "[2026-12-25-gate-root-not-toplevel-part-2-review-2.md](2026-12-25-gate-root-not-toplevel-part-2-review-2.md).\n\n"
     "| Finding | About | Resolved by |\n"
     "| --- | --- | --- |\n"
     "| 1. No rule reads plan scripts for the caller's variables | work, record | `cf856952d`: the rule reads them; eight fixed |\n"
     "| 2. The linked worktrees in `disk-triage` | record | placed as missed, and referral 2 names the Go rule |\n"
     "| 3. Forms the rule on made repositories misses or misreads | work | `cf856952d`, with a case for each |\n"
     "| 4. The rule on kept repositories | work, record | `pushd` in `cf856952d`; the other limits under Rule |\n"
     "| 5. The directory `.` | work, record | `cf856952d`; the fixture and its count are in the tables |\n"
     "| 6. \"Each repaired tool\" | record | Defect and class |\n"
     "| 7. Two false sentences | record | the tables under Rule and Sweep and count |"),
])

edit("CLAUDE/QA.md", [
    ("A plan script that takes a kept repository from `plan_git_cache` and then runs `git -C` or `cd` on that directory.",
     "A plan script that takes a kept repository from `plan_git_cache` and then runs\n"
     "`git -C`, `cd` or `pushd` on that directory."),
    ("A kept repository whose path does not come from `plan_git_cache`, and one handed to a function under another name.",
     "A kept repository whose path does not come from `plan_git_cache`, one used\n"
     "under another name, and one used in another file than the one that names it."),
    ("**What it is.** A script in `scripts/`, suites included, that makes a repository (`git init`, `git clone`, `git worktree add`) with no `unset GIT_DIR GIT_WORK_TREE` on an earlier line.",
     "**What it is.** A script in `scripts/`, suites included, or a plan script that makes a repository\n"
     "(`git init`, `git clone`, `git worktree add`) with no `unset GIT_DIR GIT_WORK_TREE` on an earlier line.\n"
     "The line starts at the first column, so one inside a function does not count. In a plan script\n"
     "`plan_init` counts, because it drops both."),
    ("The line in the script covers a run by hand.",
     "The line in the script covers a run by hand. A plan library\n"
     "that makes a repository carries the line itself."),
    ("and a fixture repository made by a Python or Go test.",
     "and a fixture repository made by a Python or Go test. It takes a message\n"
     "that names such a command for the command; the line does no harm there."),
    ("from another suite, and a command with no directory. In a helper",
     "from another suite, and a command with no directory or with `.`. In a helper"),
])
```

## x-review3.py

Made the changes to the two patterns after the third review, in two runs.

```python
"""Third review of issue 791: a line that only prints a message is no command.

Usage: x-review3.py <checkout> kept|made
"""

import pathlib
import sys

root = pathlib.Path(sys.argv[1])
path = root / ".semgrep/bash-conventions.yml"
text = path.read_text(encoding="utf-8")

# A whole line of echo or printf words with no command substitution, no backtick and no separator
# outside its quotes; >&2 may end it. Doubled quotes: the pattern stands in a single-quoted scalar.
MESSAGE = (
    r"""[ \t]*(?:echo|printf)[ \t]+(?:"(?:[^"\\`$\n]|\\[^\n]|\$(?!\())*"|''[^''\n]*''"""
    r"""|[^"''\\`$;|&()<>\n]|\$(?!\()|>&[0-9])*(?:\n|\z)"""
)


def swap(old, new):
    global text
    if text.count(old) != 1:
        sys.exit(f"expected once, found {text.count(old)}: {old[:60]}")
    text = text.replace(old, new)


if sys.argv[2] == "kept":
    swap(
        r"""plan_git_cache\b[^\n]*\n(?:[^\n]*\n)*?(?![ \t]*#)[^\n]*(?:\bgit""",
        r"""plan_git_cache\b[^\n]*\n(?:[^\n]*\n)*?(?![ \t]*#|""" + MESSAGE + r""")[^\n]*(?:\bgit""",
    )
else:
    swap(
        r"""GIT_WORK_TREE GIT_DIR)|plan_init)\b)[^\n]*\n)*?\K(?![ \t]*#|(?:unset""",
        r"""GIT_WORK_TREE GIT_DIR)|plan_init(?![ \t]*\())\b)[^\n]*\n)*?\K(?![ \t]*#|"""
        + MESSAGE
        + r"""|(?:unset""",
    )
    swap(
        r"""GIT_WORK_TREE GIT_DIR)|plan_init)\b)[^\n]*\b(?:git|""",
        r"""GIT_WORK_TREE GIT_DIR)|plan_init(?![ \t]*\())\b)[^\n]*\b(?:git|""",
    )
    swap(r"""(?:(?:-[cC][ \t]+(?:""", r"""(?:(?:(?:-[cC]|--(?:git-dir|work-tree|namespace))[ \t]+(?:""")

path.write_text(text, encoding="utf-8")
```

## x-review3doc.py

Made the record's and the catalogue's changes after the third review.

```python
"""Third review of issue 791: the catalogue text and the record.

Usage: x-review3doc.py <checkout> <red commit> <kept commit> <made commit>
"""

import pathlib
import sys

root = pathlib.Path(sys.argv[1])
red, kept, made = (f"`{sha[:9]}`" for sha in sys.argv[2:5])


def edit(name, pairs):
    path = root / name
    text = path.read_text(encoding="utf-8")
    for old, new in pairs:
        if text.count(old) != 1:
            sys.exit(f"{name}: expected once, found {text.count(old)}: {old[:70]}")
        text = text.replace(old, new)
    path.write_text(text, encoding="utf-8")


edit(
    "CLAUDE/QA.md",
    [
        (
            """`git_in`, and a fixture repository made by a Python or Go test. It takes a message
that names such a command for the command; the line does no harm there.
""",
            """`git_in`, options that come from a variable or an array, a command continued on the next line, and a
fixture repository made by a Python or Go test. It takes the line that drops the variables for one even
inside a here-document or a function whose body starts at the first column. A line that only prints a
message is left alone; a message over several lines, or in a here-document, is read as a command, and the
line does no harm there.
""",
        ),
        (
            """under another name, and one used in another file than the one that names it.
""",
            """under another name, and one used in another file than the one that names it. A line that only prints a
message is left alone.
""",
        ),
    ],
)

edit(
    "CLAUDE/DBF/2026-12-25-gate-root-not-toplevel-part-2.md",
    [
        (
            """  another file than the one that names it. A message that quotes such a command is taken for one.
""",
            """  another file than the one that names it; `git -C .`; an option from a variable or an array; a command
  continued on the next line. The line that drops the caller's variables counts wherever it starts at the
  first column, in a here-document too. A message over several lines that quotes a command is taken for one.
""",
        ),
        (
            """The four plays that use Ansible's git module, the VM guests' checks and the two plan probes have no test of this. They were
changed by hand and read.
""",
            """**Changed with no test of the behaviour:**

- the four plays that use Ansible's git module, and the checkout check in `play-git-hooks-security` and
  `play-vm-test-lab`;
- the VM guests' checks, `fedora-install/push.bash` and the two plan probes;
- the plan scripts, but for Plan 00276's mirror and the plan library: a rule holds their form, and no test
  runs them. That includes the eight of `51ba70013`.

These changes were read, and `ansible-lint` in CI judges the plays.
""",
        ),
        (
            """**2. The Go rule judges a package, and the Python and plan rules a file, not each function or each clone (#792).** The same
bullet. Five places were missed that way (rows 19, 31, 34 and 35, and `disk-triage`) and are fixed. A rule by function would flag the many functions whose caller has
checked.
""",
            """**2. The Go rule judges a package and the Python rule a file, not each function; the plan rules know a directory by its
variable's name (#792).** The same bullet. Five places were missed so: rows 19 and 31 and `disk-triage` in a file or
package that checks elsewhere, rows 34 and 35 because the clone's variable had another name. All are fixed. A rule by
function would flag the many functions whose caller has checked, and one for every name each command whose directory
was checked before.
""",
        ),
        (
            "**Second round**, on the text and tree this branch had before its last two commits:",
            "**Second round**, on the text and tree this branch had before `cf856952d`:",
        ),
        (
            "| 3. Forms the rule on made repositories misses or misreads | work         | `cf856952d`, with a case for each                        |",
            f"| 3. Forms the rule on made repositories misses or misreads | work         | `cf856952d`; the printed message in {made} |",
        ),
    ],
)

record = root / "CLAUDE/DBF/2026-12-25-gate-root-not-toplevel-part-2.md"
text = record.read_text(encoding="utf-8").rstrip("\n")
record.write_text(
    text
    + f"""

**Third round**, on `fbb6ac5e0`: *does not conform (spec 1.1.0)*, five findings, one of them medium in the work. The
report is in [2026-12-25-gate-root-not-toplevel-part-2-review-3.md](2026-12-25-gate-root-not-toplevel-part-2-review-3.md).

| Finding | About | Resolved by |
| --- | --- | --- |
| 1. Printed messages taken for commands | work, record | cases red in {red}, fixed in {kept} and {made} |
| 2. Changes with no test, not all named | record | the list under Proof |
| 3. Why rows 34 and 35 were missed | record | referral 2 |
| 4. Forms and marks of the rule on made repositories | work, record | {made} for two; the others under Rule and in `CLAUDE/QA.md` |
| 5. Which commits the second round read | record | the sentence above its table |
""",
    encoding="utf-8",
)
```

## x-review4doc.py

Made the catalogue's change after the fourth review. The record was changed with the editor.

```python
"""Fourth review of issue 791: which printed lines the two rules leave alone, in CLAUDE/QA.md.

Usage: x-review4doc.py <checkout>
"""

import pathlib
import sys

path = pathlib.Path(sys.argv[1]) / "CLAUDE/QA.md"
text = path.read_text(encoding="utf-8")
for old, new in (
    (
        "than the one that names it. A line that only prints a\nmessage is left alone.\n",
        "than the one that names it. It leaves a printed\n"
        "message alone as [script-repo-in-caller-git](#script-repo-in-caller-git) does, with the same limits.\n",
    ),
    (
        "A line that only prints a\nmessage is left alone; a message over several lines, or in a here-document, "
        "is read as a command, and the\nline does no harm there.\n",
        "A line that is one\n`echo` or `printf`, with nothing after it but `>&2`, is left alone, and a substitution in Bash 5.3's\n"
        "brace form inside it is not seen. A message over several lines, in a here-document, through another\n"
        "helper or into a file is read as the command it quotes; the line that drops the variables does no harm there.\n",
    ),
):
    if text.count(old) != 1:
        sys.exit(f"expected once, found {text.count(old)}: {old[:60]}")
    text = text.replace(old, new)
path.write_text(text, encoding="utf-8")
```

## Files one guard could not judge in full

The guard for protected files could not follow every path of these 21 in time. It refused none, and the
other guards judged them.

- `CLAUDE/Plan/00109-desktop-drift-detection-and-fedora-desktop-panel/acceptance.bash`
- `CLAUDE/Plan/00161-agent-team-bus-matrix/_acceptance-steps.inc.bash`
- `CLAUDE/Plan/00161-agent-team-bus-matrix/_acceptance-u20.inc.bash`
- `CLAUDE/Plan/00169-ccy-image-keeps-its-tools-current/triage-probe.bash`
- `CLAUDE/Plan/00171-stt-insert-never-ignored-icon-in-sync/acceptance.bash`
- `CLAUDE/Plan/00194-agent-bus-live-delivery-supervisor-plugin/_acceptance-goodbye.inc.bash`
- `CLAUDE/Plan/00201-ccy-teams-many-teams-per-session-descriptions-and-a-picker/_acceptance-consent.inc.bash`
- `CLAUDE/Plan/00201-ccy-teams-many-teams-per-session-descriptions-and-a-picker/_acceptance-m7.inc.bash`
- `CLAUDE/Plan/00203-teams-hot-control-and-robustness/_acceptance-m3.inc.bash`
- `CLAUDE/Plan/00203-teams-hot-control-and-robustness/_acceptance-m4.inc.bash`
- `CLAUDE/Plan/00203-teams-hot-control-and-robustness/_acceptance-m6.inc.bash`
- `CLAUDE/Plan/00262-split-tool-repos/measure-qa-changed.bash`
- `CLAUDE/Plan/00265-teamchat-v2-smoke-test-register/r79-private-names.bash`
- `CLAUDE/Plan/00276-lightning-local-build/_lightning-local-build.inc.bash`
- `CLAUDE/Plan/Completed/00083-plan-index-hygiene-and-comment-handlers/triage.bash`
- `CLAUDE/Plan/Completed/00124-chrome-install-gpg-failure-on-upgraded-host/probe-chrome.bash`
- `CLAUDE/Plan/Completed/00125-ci-qa-gate-red-and-machine-dependent/probe-qa-verdicts.bash`
- `CLAUDE/Plan/Completed/00142-qa-tool-pin-does-not-converge-under-pipx-uv/reproduce-pipx-uv.bash`
- `CLAUDE/Plan/Completed/00157-cc-desktop-launcher-broken/triage.bash`
- `CLAUDE/Plan/Completed/00183-prompt-shows-stale-tracking-ref/triage-probe.bash`
- `CLAUDE/Plan/Completed/00228-consumer-install-without-github/acceptance.bash`
