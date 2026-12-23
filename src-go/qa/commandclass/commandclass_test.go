package commandclass

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

const header = "# path\tclass\tfamily\texempt\truntime\n"

func TestParseReadsRowsAndRefusesBadOnes(t *testing.T) {
	rows, err := Parse(header +
		"~/.local/bin/ccy-sessions\tBOTH\tccy\t-\t-\n" +
		"image:/usr/local/bin/wl-paste\tMACHINE\tccy\twraps the program of the same name\t-\n" +
		"image:/usr/local/bin/teamchat\tHUMAN\tteamchat\t-\tsrc-go/internal/ccystart/ccystart.go\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[1].Exempt == "" || rows[2].Runtime == "" || rows[0].Family != "ccy" || rows[0].Line != 2 {
		t.Fatalf("rows read as %+v", rows)
	}
	for name, bad := range map[string]string{
		"columns":       "~/.local/bin/x\tHUMAN\tfd\t-\n",
		"class":         "~/.local/bin/x\tPERSON\tfd\t-\t-\n",
		"relative":      "bin/x\tHUMAN\tfd\t-\t-\n",
		"no family":     "~/.local/bin/_fd-x\tMACHINE\t-\t-\t-\n",
		"bad family":    "~/.local/bin/_fd-x\tMACHINE\tF D\t-\t-\n",
		"duplicate":     "~/.local/bin/x\tHUMAN\tfd\t-\t-\n~/.local/bin/x\tHUMAN\tfd\t-\t-\n",
		"empty exempt":  "~/.local/bin/x\tMACHINE\tfd\t\t-\n",
		"trailing dir":  "~/.local/bin/\tHUMAN\tfd\t-\t-\n",
		"blank runtime": "~/.local/bin/x\tHUMAN\tfd\t-\t\n",
	} {
		if _, err := Parse(header + bad); err == nil {
			t.Errorf("%s: a bad table parsed", name)
		}
	}
}

// play is a play with each install route the gate reads into a PATH directory, one into a
// directory off PATH, a removal, a loop it cannot expand and an unpacked archive.
const play = `- hosts: desktop
  vars:
    bin_dir: "/home/{{ user_login }}/.local/bin"
  tasks:
    - name: Build a command
      ansible.builtin.include_tasks: ../../tasks/build-go-command.yml
      vars:
        go_command_name: ccy-token-usable
        go_command_dest: "/home/{{ user_login }}/.local/bin/ccy-token-usable"
    - name: Install a release command
      ansible.builtin.import_tasks: ../../tasks/ccy-release-command.yml
      vars:
        ccy_command_name: ccy-release-tool
        ccy_command_dest: "/home/{{ user_login }}/.local/bin/ccy-release-tool"
    - name: Copy helpers
      ansible.builtin.copy:
        src: "{{ item }}"
        dest: "{{ bin_dir }}/{{ item }}"
        mode: "0755"
      loop:
        - lan-scan
        - qnap-finder
    - name: Copy a helper by map item
      ansible.builtin.template:
        src: x.j2
        dest: "/usr/local/bin/{{ item.name }}"
      loop:
        - name: from-map
    - name: Copy into a directory
      copy:
        src: files/usr/local/bin/_fd-abrt-prune-stale.bash
        dest: /usr/local/bin/
    - name: Link one
      ansible.builtin.file:
        src: /usr/local/bin/shutdown-with-update
        dest: /usr/local/bin/reboot-with-update
        state: link
    - name: Remove an old one
      ansible.builtin.file:
        path: /usr/local/bin/gone
        state: absent
    - name: Off PATH
      ansible.builtin.copy:
        src: a
        dest: /var/local/claude-yolo/a
    - name: Unknown loop
      ansible.builtin.copy:
        src: b
        dest: "{{ bin_dir }}/{{ item.name }}-push"
      loop: "{{ mounts }}"
    - name: Into a templated directory
      ansible.builtin.copy:
        src: c
        dest: "{{ kit_dir.path }}/tool"
    - name: Unpack
      ansible.builtin.unarchive:
        src: /tmp/tool.tgz
        dest: /usr/local/bin
`

// sharedTask is the shared Go build task, whose own dest is its caller's go_command_dest.
const sharedTask = `- name: Install it
  ansible.builtin.copy:
    src: "{{ scratch }}"
    dest: "{{ go_command_dest }}"
`

// releaseTask is the shared release-command task, whose own dest is its caller's ccy_command_dest.
const releaseTask = `- name: Install it
  ansible.builtin.copy:
    src: "{{ scratch }}"
    dest: "{{ ccy_command_dest }}"
`

const dockerfile = `FROM x
RUN tar -xzf /tmp/fzf.tar.gz -C /usr/local/bin fzf \
    && install -m 0755 /tmp/yq /usr/bin/yq
RUN printf 'x' \
        > /usr/local/bin/wl-paste \
    && /usr/bin/chromium --version \
    && rm -f /usr/local/bin/agent-browser \
    && for name in a b; do \
         ln -sf /opt/claude-yolo/refuse "/usr/local/bin/$name"; \
       done
RUN for tool in $TOOLS; do \
      ln -s /opt/x "/usr/local/bin/$tool"; \
    done
RUN for t in c; do ln -s /opt/x /usr/local/bin/${t}-tool; done
COPY y /usr/local/bin/$name-after
RUN npm install -g @scope/pkg@1.2 plain \
    && npm i --global other@^2 && npm install local-only
COPY entrypoint.sh /usr/local/bin/entrypoint.sh
COPY --from=ccy-builder /out/ccy-start-claude /usr/local/bin/_ccy-start-claude
`

func repoFS() fstest.MapFS {
	return fstest.MapFS{
		"playbooks/imports/play-x.yml":           {Data: []byte(play)},
		"tasks/build-go-command.yml":             {Data: []byte(sharedTask)},
		"tasks/ccy-release-command.yml":          {Data: []byte(releaseTask)},
		"files/var/local/claude-yolo/Dockerfile": {Data: []byte(dockerfile)},
		"playbooks/imports/README.md":            {Data: []byte("not yaml: [")},
	}
}

func TestDiscoverFindsEveryRouteOntoPath(t *testing.T) {
	installs, err := Discover(repoFS())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, in := range installs {
		got = append(got, in.Path)
		if in.Source == "" {
			t.Errorf("%s has no source", in.Path)
		}
	}
	want := []string{
		"/usr/local/bin/<unarchive tool.tgz>",
		"/usr/local/bin/_fd-abrt-prune-stale.bash",
		"/usr/local/bin/from-map",
		"/usr/local/bin/reboot-with-update",
		"image:/usr/bin/yq",
		"image:/usr/local/bin/$name-after",
		"image:/usr/local/bin/$tool",
		"image:/usr/local/bin/_ccy-start-claude",
		"image:/usr/local/bin/a",
		"image:/usr/local/bin/b",
		"image:/usr/local/bin/c-tool",
		"image:/usr/local/bin/entrypoint.sh",
		"image:/usr/local/bin/fzf",
		"image:/usr/local/bin/wl-paste",
		"{{ kit_dir.path }}/tool",
		"~/.local/bin/ccy-release-tool",
		"~/.local/bin/ccy-token-usable",
		"~/.local/bin/lan-scan",
		"~/.local/bin/qnap-finder",
		"~/.local/bin/{{ item.name }}-push",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("installs:\n got %q\nwant %q", got, want)
	}
}

// varsFilePlay loads a vars file and imports a task file whose dest is a value of that vars
// file, as a play that shares its install with another play does.
const varsFilePlay = `- hosts: desktop
  vars_files:
    - "{{ root_dir }}/vars/links.yml"
  tasks:
    - name: Install the shared programs
      ansible.builtin.import_tasks: "{{ root_dir }}/tasks/shared-install.yml"
    - name: Link the play's own
      ansible.builtin.file:
        src: /usr/local/lib/x/own
        dest: "{{ own_link }}"
        state: link
`

const sharedInstall = `- name: Link the shared program
  ansible.builtin.file:
    src: /usr/local/lib/x/shared
    dest: "{{ shared_link }}"
    state: link
`

const linksVars = `own_link: /usr/local/bin/from-play-vars-file
shared_link: /usr/local/sbin/from-importer-vars-file
`

func TestDiscoverReadsTheVarsFilesAPlayAndItsImportedTasksSee(t *testing.T) {
	fsys := fstest.MapFS{
		"playbooks/imports/play-v.yml": {Data: []byte(varsFilePlay)},
		"tasks/shared-install.yml":     {Data: []byte(sharedInstall)},
		"vars/links.yml":               {Data: []byte(linksVars)},
	}
	installs, err := Discover(fsys)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, in := range installs {
		got[in.Path] = in.Source
	}
	want := map[string]string{
		"/usr/local/bin/from-play-vars-file":      "playbooks/imports/play-v.yml:10",
		"/usr/local/sbin/from-importer-vars-file": "tasks/shared-install.yml:4",
	}
	if len(got) != len(want) {
		t.Fatalf("installs %v, want %v", got, want)
	}
	for p, src := range want {
		if got[p] != src {
			t.Errorf("%s: source %q, want %q (installs %v)", p, got[p], src, got)
		}
	}
	delete(fsys, "vars/links.yml")
	if _, err := Discover(fsys); err == nil || !strings.Contains(err.Error(), "vars/links.yml") {
		t.Fatalf("a vars file a play names but the tree lacks gave %v, want an error naming it", err)
	}
}

func TestDiscoverNpmReadsEachGlobalInstall(t *testing.T) {
	pkgs, err := DiscoverNpm(repoFS())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range pkgs {
		got = append(got, p.Package+"@"+p.Source)
	}
	want := []string{
		"@scope/pkg@" + Dockerfile + ":16",
		"other@" + Dockerfile + ":16",
		"plain@" + Dockerfile + ":16",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("npm packages:\n got %q\nwant %q", got, want)
	}
}

// A word the gate cannot read as a package is refused, never counted as one: a flag that may
// take its value as the next word (--prefix /x), and a shell variable whose packages are unknown.
func TestDiscoverNpmRefusesAFlagValueAndAVariable(t *testing.T) {
	for name, run := range map[string]string{
		"a flag with a separate value": "RUN npm install -g --prefix /opt/x plain\n",
		"a short flag":                 "RUN npm install -g -C /opt/x plain\n",
		"a variable":                   "RUN npm install -g plain $EXTRA\n",
		"a braced variable":            "RUN npm i --global ${EXTRA}\n",
	} {
		fsys := fstest.MapFS{Dockerfile: {Data: []byte(run)}}
		_, err := DiscoverNpm(fsys)
		if err == nil || !strings.Contains(err.Error(), Dockerfile+":1") {
			t.Errorf("%s: read without a refusal naming the line: %v", name, err)
		}
	}
	fsys := fstest.MapFS{Dockerfile: {Data: []byte("RUN npm install -g --no-fund --loglevel=warn plain@1\n")}}
	pkgs, err := DiscoverNpm(fsys)
	if err != nil || len(pkgs) != 1 || pkgs[0].Package != "plain" {
		t.Fatalf("a valueless flag and a --name=value flag: read as %+v, %v", pkgs, err)
	}
}

func TestParseNpmRefusesABadLine(t *testing.T) {
	lines, err := ParseNpm("# package\tcommand\n@scope/pkg\tpkg\nplain\tplain\n")
	if err != nil || len(lines) != 2 || lines[0].Package != "@scope/pkg" || lines[1].Line != 3 {
		t.Fatalf("read as %+v, %v", lines, err)
	}
	for name, bad := range map[string]string{
		"one column":   "plain\n",
		"three":        "plain\tplain\tx\n",
		"upper case":   "Plain\tplain\n",
		"dup command":  "a\tx\nb\tx\n",
		"spaced name":  "a\tx y\n",
		"empty column": "\tx\n",
	} {
		if _, err := ParseNpm(bad); err == nil {
			t.Errorf("%s: a bad npm table parsed", name)
		}
	}
}

// The red/green proof of the npm declaration: an installed package with no line, and a line
// whose package is no longer installed, are each a finding; declared, the commands are installs.
func TestCheckNpmIsRedOnAnUndeclaredPackageAndAStaleLine(t *testing.T) {
	pkgs := []NpmInstall{{Package: "@scope/pkg", Source: "Dockerfile:1"}, {Package: "plain", Source: "Dockerfile:2"}}
	lines, err := ParseNpm("@scope/pkg\tpkg\n@scope/pkg\tpkg-server\ngone\tgone\n")
	if err != nil {
		t.Fatal(err)
	}
	installs, findings := CheckNpm(lines, pkgs)
	text := strings.Join(findings, "\n")
	if len(findings) != 2 ||
		!strings.Contains(text, NpmTablePath+" line 3: no global npm install in "+Dockerfile+" installs the package gone") ||
		!strings.Contains(text, "Dockerfile:2: npm installs the package plain globally and "+NpmTablePath+" declares none") {
		t.Fatalf("red: findings\n%s", text)
	}
	if len(installs) != 2 || installs[0].Path != "image:/usr/local/bin/pkg" || installs[1].Source != "Dockerfile:1 (npm @scope/pkg)" {
		t.Fatalf("installs %+v", installs)
	}

	lines, err = ParseNpm("@scope/pkg\tpkg\nplain\tplain\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, findings = CheckNpm(lines, pkgs); len(findings) != 0 {
		t.Fatalf("green: findings %q", findings)
	}
}

// The red/green proof of the runtime column: a row naming a file that does not link its path, or
// a file that is not there, is a finding; the file holding the path is green.
func TestCheckRuntimeIsRedOnALinkerThatDoesNotLinkTheRow(t *testing.T) {
	rows, err := Parse(header +
		"image:/usr/local/bin/teamchat\tBOTH\tteamchat\t-\tsrc/start.go\n" +
		"~/.local/bin/linked\tHUMAN\tfd\t-\tsrc/home.sh\n" +
		"image:/usr/local/bin/ghost\tHUMAN\tfd\t-\tsrc/gone.sh\n")
	if err != nil {
		t.Fatal(err)
	}
	fsys := fstest.MapFS{
		"src/start.go": {Data: []byte(`Link: "/usr/local/bin/teamchat-renamed",`)},
		"src/home.sh":  {Data: []byte(`ln -s x "$HOME/.local/bin/linked"`)},
	}
	findings, err := CheckRuntime(fsys, rows)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(findings, "\n")
	if len(findings) != 2 ||
		!strings.Contains(text, "image:/usr/local/bin/teamchat: the runtime column names src/start.go, which does not link /usr/local/bin/teamchat;") ||
		!strings.Contains(text, "image:/usr/local/bin/ghost: the runtime column names src/gone.sh, which does not exist") {
		t.Fatalf("red: findings\n%s", text)
	}
	fsys["src/start.go"] = &fstest.MapFile{Data: []byte(`Link: "/usr/local/bin/teamchat",`)}
	fsys["src/gone.sh"] = &fstest.MapFile{Data: []byte(`ln -s x /usr/local/bin/ghost`)}
	if findings, err = CheckRuntime(fsys, rows); err != nil || len(findings) != 0 {
		t.Fatalf("green: %q, %v", findings, err)
	}
}

// A runtime column of ReleaseRuntime says a program of the pinned ccy release links the command:
// its source is not in this tree, so the gate reads none, and holds only that the release is
// pinned here. With no pin file it is red, naming the pin; with one it is green.
func TestCheckRuntimeTakesTheCcyReleaseAsTheLinkerOnlyWhileItIsPinned(t *testing.T) {
	rows, err := Parse(header + "image:/usr/local/bin/teamchat\tBOTH\tteamchat\t-\t" + ReleaseRuntime + "\n")
	if err != nil {
		t.Fatal(err)
	}
	fsys := fstest.MapFS{}
	findings, err := CheckRuntime(fsys, rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 || !strings.Contains(findings[0],
		"image:/usr/local/bin/teamchat: the runtime column names the pinned ccy release, but "+CcyReleasePin+" does not exist") {
		t.Fatalf("red: findings %q", findings)
	}
	fsys[CcyReleasePin] = &fstest.MapFile{Data: []byte("ccy_version: v0.0.1\n")}
	if findings, err = CheckRuntime(fsys, rows); err != nil || len(findings) != 0 {
		t.Fatalf("green: %q, %v", findings, err)
	}
}

// A row's linker is the file a change to which can change its verdict: the runtime file itself,
// or the pin for a ReleaseRuntime row; none for a row with no runtime column.
func TestALinkerIsTheFileTheVerdictReads(t *testing.T) {
	for _, c := range []struct{ runtime, want string }{
		{"src/start.go", "src/start.go"},
		{ReleaseRuntime, CcyReleasePin},
		{"", ""},
	} {
		if got := (Row{Runtime: c.runtime}).Linker(); got != c.want {
			t.Errorf("Linker of runtime %q = %q, want %q", c.runtime, got, c.want)
		}
	}
}

// Gate joins the three readings: the npm table's commands are installs matched to rows, and a
// table with an npm package undeclared is red before the rows are even judged.
func TestGateJoinsTheNpmDeclarationAndTheRuntimeCheck(t *testing.T) {
	fsys := fstest.MapFS{
		Dockerfile: {Data: []byte("FROM x\nRUN npm install -g plain\n")},
	}
	rows, err := Parse(header + "image:/usr/local/bin/plain\tHUMAN\t-\t-\t-\n")
	if err != nil {
		t.Fatal(err)
	}
	res, _, err := Gate(fsys, rows)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(res.Findings, "\n")
	if !strings.Contains(text, "npm installs the package plain globally") || !strings.Contains(text, "image:/usr/local/bin/plain: no install of it was found") {
		t.Fatalf("red without the npm table:\n%s", text)
	}
	fsys[NpmTablePath] = &fstest.MapFile{Data: []byte("plain\tplain\n")}
	res, installs, err := Gate(fsys, rows)
	if err != nil || len(res.Findings) != 0 || len(installs) != 1 || res.Matched != 1 {
		t.Fatalf("green: %q installs %+v matched %d, %v", res.Findings, installs, res.Matched, err)
	}
	fsys[NpmTablePath] = &fstest.MapFile{Data: []byte("plain\n")}
	if _, _, err := Gate(fsys, rows); err == nil {
		t.Fatal("a malformed npm table was read")
	}
}

func TestAnUnreadablePlayIsAnError(t *testing.T) {
	fsys := repoFS()
	fsys["playbooks/broken.yml"] = &fstest.MapFile{Data: []byte("- a: [\n")}
	if _, err := Discover(fsys); err == nil || !strings.Contains(err.Error(), "playbooks/broken.yml") {
		t.Fatalf("a broken play read as %v", err)
	}
}

func TestCheckHoldsEachInstallToItsRow(t *testing.T) {
	rows, err := Parse(header +
		"~/.local/bin/ccy-token-usable\tMACHINE\tccy\t-\t-\n" +
		"~/.local/bin/_wsi-postprocess\tHUMAN\twsi\t-\t-\n" +
		"image:/usr/local/bin/wl-paste\tMACHINE\tccy\twraps the program of the same name\t-\n" +
		"image:/usr/local/bin/_ccy-start-claude\tMACHINE\tccy\t-\t-\n" +
		"image:/usr/local/bin/_wsi-start\tMACHINE\tccy\t-\t-\n" +
		"image:/usr/local/bin/teamchat\tHUMAN\tteamchat\t-\tsrc-go/internal/ccystart/ccystart.go\n" +
		"~/.local/bin/gone\tHUMAN\tfd\t-\t-\n")
	if err != nil {
		t.Fatal(err)
	}
	installs := []Install{
		{Path: "~/.local/bin/ccy-token-usable", Source: "p.yml:1"},
		{Path: "~/.local/bin/_wsi-postprocess", Source: "p.yml:2"},
		{Path: "image:/usr/local/bin/wl-paste", Source: "Dockerfile:3"},
		{Path: "image:/usr/local/bin/_ccy-start-claude", Source: "Dockerfile:4"},
		{Path: "image:/usr/local/bin/_wsi-start", Source: "Dockerfile:5"},
		{Path: "~/.local/bin/new-one", Source: "p.yml:6"},
	}
	installs = append(installs, Install{Path: "{{ kit_dir.path }}/tool", Source: "p.yml:7", Unplaced: true})
	res := Check(rows, installs)
	text := strings.Join(res.Findings, "\n")
	for _, want := range []string{
		"~/.local/bin/ccy-token-usable: a MACHINE command on PATH without the _ccy- prefix",
		"~/.local/bin/_wsi-postprocess: a HUMAN command",
		"image:/usr/local/bin/_wsi-start: a MACHINE command on PATH without the _ccy- prefix",
		"~/.local/bin/new-one (p.yml:6): installed onto PATH but not in " + TablePath,
		"~/.local/bin/gone: no install of it was found",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("findings lack %q:\n%s", want, text)
		}
	}
	if len(res.Findings) != 5 {
		t.Errorf("want 5 findings, got %d:\n%s", len(res.Findings), text)
	}
	if res.Matched != 5 || res.Discoverable != 6 || res.Unplaced != 1 {
		t.Errorf("coverage %d of %d", res.Matched, res.Discoverable)
	}
}

func runIn(t *testing.T, root string, args ...string) (code ExitCode, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	env := Env{Stdout: &out, Stderr: &errOut, Cwd: root, Resolve: filepath.EvalSymlinks, ReadFile: os.ReadFile, DirFS: os.DirFS}
	return Main(args, env), out.String(), errOut.String()
}

func write(t *testing.T, root, rel, text string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The red/green proof: an unprefixed MACHINE install fails; the same tree with it renamed passes.
func TestMainIsRedOnAnUnprefixedMachineCommandAndGreenOnceRenamed(t *testing.T) {
	root := t.TempDir()
	install := "- hosts: x\n  tasks:\n    - ansible.builtin.copy:\n        src: a\n        dest: /usr/local/bin/NAME\n"
	write(t, root, "playbooks/play.yml", strings.Replace(install, "NAME", "fetch-age", 1))
	write(t, root, TablePath, header+"/usr/local/bin/fetch-age\tMACHINE\tgit\t-\t-\n")
	code, out, errText := runIn(t, root)
	if code != ExitFailed || !strings.Contains(errText, "without the _git- prefix") {
		t.Fatalf("red: exit %d\n%s%s", code, out, errText)
	}

	write(t, root, "playbooks/play.yml", strings.Replace(install, "NAME", "_git-fetch-age", 1))
	write(t, root, TablePath, header+"/usr/local/bin/_git-fetch-age\tMACHINE\tgit\t-\t-\n")
	code, out, errText = runIn(t, root)
	if code != ExitOK || !strings.Contains(out, "COMMAND-CLASS-OK") || !strings.Contains(out, "COVERAGE: 1 of 1") {
		t.Fatalf("green: exit %d\n%s%s", code, out, errText)
	}
	if !strings.Contains(out, "pip and pipx installs are not read") {
		t.Errorf("the COVERAGE line must say what the gate does not read:\n%s", out)
	}
}

func TestMainUsage(t *testing.T) {
	code, out, errText := runIn(t, t.TempDir(), "--help")
	if code != ExitOK || !strings.Contains(out, "usage:") {
		t.Fatalf("--help: %d %s %s", code, out, errText)
	}
	code, out, errText = runIn(t, t.TempDir(), "--nope")
	if code != ExitCannotRun {
		t.Fatalf("--nope: %d %s %s", code, out, errText)
	}
	code, out, errText = runIn(t, t.TempDir())
	if code != ExitCannotRun || !strings.Contains(errText, TablePath) {
		t.Fatalf("no table: %d %s %s", code, out, errText)
	}
}

// The gate is blocking, so the real tree must be green, and the same tree with one unprefixed
// MACHINE install added (its row declared, as a new command takes) must be red on that one.
func TestTheRepositoryIsGreenAndOneUnprefixedMachineInstallTurnsItRed(t *testing.T) {
	repo := filepath.Join("..", "..", "..")
	body, err := os.ReadFile(filepath.Join(repo, TablePath))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := Parse(string(body))
	if err != nil {
		t.Fatal(err)
	}
	res, installs, err := Gate(os.DirFS(repo), rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Findings) != 0 {
		t.Fatalf("the repository is red:\n%s", strings.Join(res.Findings, "\n"))
	}
	added, err := Parse(string(body) + "~/.local/bin/fd-added-helper\tMACHINE\tfd\t-\t-\n")
	if err != nil {
		t.Fatal(err)
	}
	res = Check(added, append(installs, Install{Path: "~/.local/bin/fd-added-helper", Source: "playbooks/imports/play-added.yml:1"}))
	if len(res.Findings) != 1 || !strings.Contains(res.Findings[0], "~/.local/bin/fd-added-helper: a MACHINE command on PATH without the _fd- prefix") {
		t.Fatalf("the added install read as:\n%s", strings.Join(res.Findings, "\n"))
	}
}

// The repository's own table parses.
func TestTheRepositoryTableParses(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("..", "..", "..", TablePath))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(string(body)); err != nil {
		t.Fatal(err)
	}
}
