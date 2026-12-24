package installplay

import (
	"bytes"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The programs are the teamchat release the pin names (Plan 00270 Task 3.3), never a build of
// this checkout. Its version, its source digest (the tagged commit's tree, which both programs
// print and which names their homes and the member kit's directory) and the sha256 of each binary
// are reviewed here; those per-asset pins are the integrity proof. The tests below hold the pin's
// shape, and the play to the pin: each binary downloaded against its pinned sha256 before it is
// placed, read back against it, and run to check it names the pinned release, all before anything
// is linked.
const (
	releasePinFile = "files/usr/local/share/teamchat/teamchat-release.pin"
	// releaseDigest is how the play spells the release's source digest.
	releaseDigest = "{{ tc_digest }}"
	releaseURL    = "https://github.com/LongTermSupport/lts-agentic-teamchat/releases/download/{{ tc_release.teamchat_version }}"
)

// releasePin is the pin file.
type releasePin struct {
	Version string            `yaml:"teamchat_version"`
	Digest  string            `yaml:"teamchat_source_digest"`
	SHA256  map[string]string `yaml:"teamchat_sha256"`
}

func loadReleasePin(t *testing.T) releasePin {
	t.Helper()
	dec := yaml.NewDecoder(bytes.NewReader(readRepo(t, releasePinFile)))
	dec.KnownFields(true)
	var pin releasePin
	if err := dec.Decode(&pin); err != nil {
		t.Fatalf("%s: %v", releasePinFile, err)
	}
	return pin
}

var (
	releaseVersion = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)
	treeDigest     = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// The pin names a release version and a tree digest, and one sha256 for each command and Go
// architecture of the architecture table, and nothing else.
func TestThePinCoversEveryArchitectureAndNothingElse(t *testing.T) {
	pin := loadReleasePin(t)
	if !releaseVersion.MatchString(pin.Version) || !treeDigest.MatchString(pin.Digest) {
		t.Errorf("the pin's version %q or source digest %q is not well formed", pin.Version, pin.Digest)
	}
	want := map[string]bool{}
	for _, row := range loadArchTable(t) {
		for _, command := range []string{"teamchat", "teamchat-admin"} {
			want[command+"-linux-"+row["goarch"]] = true
		}
	}
	for asset := range want {
		if !sha256Line.MatchString(pin.SHA256[asset]) {
			t.Errorf("the pin has no sha256 for %s (%q)", asset, pin.SHA256[asset])
		}
	}
	for asset := range pin.SHA256 {
		if !want[asset] {
			t.Errorf("the pin names %s, which no architecture of %s installs", asset, archTableFile)
		}
	}
}

// The play reads the pin, names both programs and the kit by the release's digest, and builds
// nothing.
func TestThePlayInstallsThePinnedRelease(t *testing.T) {
	p := loadPlay(t)
	if got := text(p.Vars["tc_release"]); !strings.Contains(got, "lookup('tool_release', root_dir ~ '/"+releasePinFile+"')") {
		t.Errorf("tc_release = %q, want the release the tool's pin or lock names", got)
	}
	for name, want := range map[string]string{
		"tc_digest":      "{{ tc_release.teamchat_source_digest }}",
		"tc_release_url": releaseURL,
	} {
		if got := text(p.Vars[name]); got != want {
			t.Errorf("play variable %s = %q, want %q", name, got, want)
		}
	}
	var programs []string
	for _, item := range sequence(p.Vars["tc_programs"]) {
		programs = append(programs, text(mapping(item)["asset"])+" "+text(mapping(item)["home"]))
	}
	if want := []string{
		"teamchat-admin-linux-{{ teamchat_arch[tc_arch].goarch }} teamchat-admin-" + releaseDigest,
		"teamchat-linux-{{ teamchat_arch[tc_arch].goarch }} teamchat-member-" + releaseDigest,
	}; !slices.Equal(programs, want) {
		t.Errorf("tc_programs = %q, want %q", programs, want)
	}
	// loadPlay refuses any import but the shared release install, so no build task file is read.
	play := playText(t)
	for _, built := range []string{"go build", "GOARCH", "build-go-command", "SourceDigest", "src-go"} {
		if strings.Contains(play, built) {
			t.Errorf("the play still names %q: it installs the release and builds nothing", built)
		}
	}
}

// taskAt is the index of the flattened task of that name.
func taskAt(t *testing.T, tasks []map[string]any, name string) int {
	t.Helper()
	i := slices.IndexFunc(tasks, func(task map[string]any) bool { return task["name"] == name })
	if i < 0 {
		t.Fatalf("the play has no task %q", name)
	}
	return i
}

// argsOf is the module arguments of a task, which must call that module.
func argsOf(t *testing.T, task map[string]any, module string) map[string]any {
	t.Helper()
	args, ok := task[module].(map[string]any)
	if !ok {
		t.Fatalf("task %q does not call %s", task["name"], module)
	}
	return args
}

// Each binary is downloaded against its pinned sha256 into the scratch directory and only then
// placed, and every download in the play carries a checksum.
func TestThePlayChecksEachDownloadAgainstItsPin(t *testing.T) {
	tasks := flatten(loadPlay(t).Tasks)
	download := taskAt(t, tasks, "Download Each Program Against Its Pinned Checksum")
	place := taskAt(t, tasks, "Place Each Program at Its Digest-Named Home")
	if download > place {
		t.Errorf("the programs are placed at %d, before they are downloaded and checked at %d", place, download)
	}
	if got := argsOf(t, tasks[download], "ansible.builtin.get_url")["checksum"]; got != "sha256:{{ tc_release.teamchat_sha256[item.asset] }}" {
		t.Errorf("a program is downloaded against %v", got)
	}
	if got := argsOf(t, tasks[place], "ansible.builtin.copy")["src"]; got != "{{ tc_release_dir.path }}/{{ item.asset }}" {
		t.Errorf("a program is placed from %v, not the checked download", got)
	}
	for _, task := range tasks {
		if args, ok := task["ansible.builtin.get_url"].(map[string]any); ok && args["checksum"] == nil {
			t.Errorf("task %q downloads with no checksum", task["name"])
		}
	}
}

// Each program placed is read back against its pinned sha256 and run, and must name the pinned
// release (teamchat --version the tag and the digest, teamchat-admin version the digest), before
// teamchat-admin is linked or the member kit assembled: a pin whose digest is not the binaries'
// would name their homes and the kit by a digest they do not print.
func TestBothProgramsMustNameThePinnedReleaseBeforeAnythingIsLinked(t *testing.T) {
	tasks := flatten(loadPlay(t).Tasks)
	place := taskAt(t, tasks, "Place Each Program at Its Digest-Named Home")
	sums := taskAt(t, tasks, "Check the Programs Against the Pinned Checksums")
	names := taskAt(t, tasks, "Check Both Programs Name the Pinned Release")
	for _, later := range []string{"Link the Admin Program", "Assemble the Member Kit", "Point the Kit's Current Link at This Build"} {
		if i := taskAt(t, tasks, later); place >= sums || sums >= names || names >= i {
			t.Errorf("%q runs at %d, before the programs are checked (placed %d, sums %d, names %d)", later, i, place, sums, names)
		}
	}
	that := sequence(argsOf(t, tasks[names], "ansible.builtin.assert")["that"])
	for _, want := range []string{
		"tc_admin_version.stdout == tc_digest",
		"tc_member_version.stdout == tc_release.teamchat_version ~ ' ' ~ tc_digest",
	} {
		if !slices.Contains(that, any(want)) {
			t.Errorf("the release check lacks %q: %v", want, that)
		}
	}
	for register, want := range map[string][]any{
		"tc_admin_version":  {"{{ tc_lib_dir }}/teamchat-admin-" + releaseDigest, "version"},
		"tc_member_version": {"{{ tc_lib_dir }}/teamchat-member-" + releaseDigest, "--version"},
	} {
		i := slices.IndexFunc(tasks, func(task map[string]any) bool { return task["register"] == register })
		if i < 0 || i > names {
			t.Fatalf("no task registers %s before the release check", register)
		}
		if got := sequence(argsOf(t, tasks[i], "ansible.builtin.command")["argv"]); !slices.Equal(got, want) {
			t.Errorf("%s is read by %v, want %v", register, got, want)
		}
	}
}

// Every place the play names a program's home, the kit directory or the current link names it
// by the release's digest.
func TestTheProgramsAndTheKitAreNamedByTheReleaseDigest(t *testing.T) {
	play := playText(t)
	for _, right := range []string{
		"teamchat-member-" + releaseDigest, "{{ tc_kit_root }}/" + releaseDigest, "src: \"" + releaseDigest + "\"",
		"teamchat-admin-" + releaseDigest,
	} {
		if !strings.Contains(play, right) {
			t.Errorf("the play does not name %q", right)
		}
	}
}
