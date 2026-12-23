// Package kit assembles a member kit directory (Plan 00209 SPEC-n3 KT1, PK1, PK2, n3-D4, B
// 2.12): the static binary, the plugin whose hooks.json names `<kit>/bin/teamchat hook <event>`
// by absolute path for Claude Code's four events and whose skills are teamchat:teamchat and
// teamchat:coordinator (register R44), and the settings with the status line. The
// commands embed the kit's own path, so a kit is assembled for the path it will be placed at
// (the host kit's is valid unchanged in a guest, whose path is the same).
package kit

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"golang.org/x/sys/unix"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Hook is one Claude Code hook event and the argument `teamchat hook` takes for it.
type Hook struct {
	Event string
	Arg   string
	// Matcher is the tools the hook runs for, when the event is one that has them; "" names none.
	Matcher string
}

// Hooks are the plugin's hooks (B 2.8), and nothing else. PreToolUse is the tool guard: the
// sub-agent guard (Plan 00005) and the role's (Plan 00004). It runs for every tool, since a
// liaison's unclassified tool is refused by name.
var Hooks = []Hook{
	{Event: "SessionStart", Arg: "session-start"},
	{Event: "UserPromptSubmit", Arg: "user-prompt-submit"},
	{Event: "Stop", Arg: "stop"},
	{Event: "SessionEnd", Arg: "session-end"},
	{Event: "PreToolUse", Arg: "pre-tool-use", Matcher: "*"},
}

// StatusLineRefresh is the status line's refreshInterval in seconds (B 2.9): below the 30 s
// heartbeat, so a stale segment is seen within one beat.
const StatusLineRefresh = 25

// skill is the plugin's SKILL.md (B 2.12), checked against the binary by this package's tests.
//
//go:embed skill.txt
var skill []byte

// coordinatorSkill is the coordinator's standard procedure (register R44), the plugin's second
// skill; only the SessionStart frame of a coordinator seat names it.
//
//go:embed coordinator.txt
var coordinatorSkill []byte

// liaisonSkill is the liaison's procedure, the plugin's third skill; only the SessionStart frame
// of a liaison seat names it.
//
//go:embed liaison.txt
var liaisonSkill []byte

// outputStyle is the plugin's output style for a team seat (issue 167): the binary carries it
// beside its hooks, not in the fetched skill set, so a kit's style is always the one its binary was
// built with. The launcher selects it per seat as paths.OutputStyleName; it never forces itself on.
//
//go:embed outputstyle.txt
var outputStyle []byte

// Embedded is the skill set the binary carries: the version of last resort for a host that has
// never fetched one (Plan 00014 D3).
func Embedded() skills.Skills {
	return skills.Skills{Version: "embedded", Files: map[string][]byte{
		skills.Member:      skill,
		skills.Coordinator: coordinatorSkill,
		skills.Liaison:     liaisonSkill,
	}}
}

// skillDir is the skill's directory in the plugin: Claude Code names a plugin's skill
// <plugin>:<directory>, so this makes it paths.SkillName; coordinatorSkillDir makes
// paths.CoordinatorSkillName; liaisonSkillDir makes paths.LiaisonSkillName.
const (
	skillDir            = "skills/" + paths.Product
	coordinatorSkillDir = "skills/coordinator"
	liaisonSkillDir     = "skills/liaison"
)

// Skill is the path of kit's SKILL.md.
func Skill(kit paths.Kit) string { return kit.PluginDir() + "/" + skillDir + "/SKILL.md" }

// CoordinatorSkill is the path of kit's coordinator SKILL.md.
func CoordinatorSkill(kit paths.Kit) string {
	return kit.PluginDir() + "/" + coordinatorSkillDir + "/SKILL.md"
}

// LiaisonSkill is the path of kit's liaison SKILL.md.
func LiaisonSkill(kit paths.Kit) string {
	return kit.PluginDir() + "/" + liaisonSkillDir + "/SKILL.md"
}

// outputStyleDir is the plugin's directory of output styles; the file below it, seat.md, makes
// paths.OutputStyleName.
const outputStyleDir = "output-styles"

// OutputStyle is the path of kit's output style.
func OutputStyle(kit paths.Kit) string {
	return kit.PluginDir() + "/" + outputStyleDir + "/seat.md"
}

// VersionFile is the kit's file naming the skills version it was assembled with: a kit's
// identity is its binary and this version (Plan 00014 D4), the directory staying named by the
// binary's digest.
const VersionFile = "skills-version"

// maxBinary caps the binary read into the kit.
var maxBinary int64 = 256 << 20

const (
	dirMode  = 0o755
	fileMode = 0o644
	binMode  = 0o755
)

// shellSafeGrammar is the characters a kit path may hold: Claude Code runs a hook's and the
// status line's command through a shell, so the path must need no quoting.
var shellSafeGrammar = regexp.MustCompile(`^[A-Za-z0-9/._-]+$`)

func shellSafe(p string) bool {
	return shellSafeGrammar.MatchString(p) && filepath.IsAbs(p) && filepath.Clean(p) == p && p != "/"
}

var errInto = errors.New("the kit is assembled into an existing, empty directory of this user's that no one else can write")

// Assemble writes the kit for kit's path into the directory into, which must exist, be empty,
// be this user's and not group- or other-writable. Every directory and the binary are 0755 and
// every other file 0644, set by fchmod whatever the umask; nothing is opened through a link.
func Assemble(into string, kit paths.Kit, binary io.Reader) error {
	return AssembleWith(into, kit, binary, Embedded())
}

// AssembleWith is Assemble with the skill texts taken from set, which is validated before
// anything is written.
func AssembleWith(into string, kit paths.Kit, binary io.Reader, set skills.Skills) error {
	if err := set.Validate(); err != nil {
		return err
	}
	if !shellSafe(kit.String()) {
		return errors.New("the kit path must be absolute, clean and hold only A-Z a-z 0-9 / . _ -")
	}
	if !filepath.IsAbs(into) || filepath.Clean(into) != into {
		return errInto
	}
	root, err := openRoot(into)
	if err != nil {
		return err
	}
	return errors.Join(assemble(root, kit, binary, set), root.close())
}

// entry is one file or directory of the kit; a nil content is a directory.
type entry struct {
	path    string
	mode    uint32
	content io.Reader
	limit   int64
}

// entries is the kit's entries with the embedded skill set, which Place judges a kit against.
func entries(kit paths.Kit, binary io.Reader) []entry {
	return entriesWith(kit, binary, Embedded())
}

func entriesWith(kit paths.Kit, binary io.Reader, set skills.Skills) []entry {
	plugin := "plugin/" + paths.PluginName
	doc := func(path string, v proto.Value) entry { return entry{path, fileMode, document(v), maxDocument} }
	return []entry{
		{"bin", dirMode, nil, 0},
		{"bin/" + paths.MemberBinary, binMode, binary, maxBinary},
		doc("settings.json", settings(kit)),
		{VersionFile, fileMode, bytes.NewReader([]byte(set.Version + "\n")), maxDocument},
		{"plugin", dirMode, nil, 0},
		{plugin, dirMode, nil, 0},
		{plugin + "/.claude-plugin", dirMode, nil, 0},
		doc(plugin+"/.claude-plugin/plugin.json", manifest()),
		{plugin + "/hooks", dirMode, nil, 0},
		doc(plugin+"/hooks/hooks.json", hooks(kit)),
		{plugin + "/" + outputStyleDir, dirMode, nil, 0},
		{plugin + "/" + outputStyleDir + "/seat.md", fileMode, bytes.NewReader(outputStyle), maxDocument},
		{plugin + "/skills", dirMode, nil, 0},
		{plugin + "/" + skillDir, dirMode, nil, 0},
		{plugin + "/" + skillDir + "/SKILL.md", fileMode, bytes.NewReader(set.Files[skills.Member]), maxDocument},
		{plugin + "/" + coordinatorSkillDir, dirMode, nil, 0},
		{plugin + "/" + coordinatorSkillDir + "/SKILL.md", fileMode, bytes.NewReader(set.Files[skills.Coordinator]), maxDocument},
		{plugin + "/" + liaisonSkillDir, dirMode, nil, 0},
		{plugin + "/" + liaisonSkillDir + "/SKILL.md", fileMode, bytes.NewReader(set.Files[skills.Liaison]), maxDocument},
	}
}

func assemble(root *dir, kit paths.Kit, binary io.Reader, set skills.Skills) error {
	return build(root, entriesWith(kit, binary, set))
}

// build makes each entry below its parent, which an earlier entry made; every directory it
// opened is synced and closed, last made first.
func build(root *dir, list []entry) (err error) {
	open := map[string]*dir{".": root}
	var made []*dir
	defer func() {
		for _, d := range slices.Backward(made) {
			err = errors.Join(err, d.close())
		}
	}()
	for _, e := range list {
		parent, name := open[filepath.Dir(e.path)], filepath.Base(e.path)
		if e.content != nil {
			if err := parent.create(name, e.mode, e.content, e.limit); err != nil {
				return err
			}
			continue
		}
		d, err := parent.mkdir(name)
		if err != nil {
			return err
		}
		open[e.path] = d
		made = append(made, d)
	}
	return nil
}

const maxDocument = 64 << 10

func document(v proto.Value) io.Reader { return bytes.NewReader(append(v.Compact(), '\n')) }

func command(kit paths.Kit, args string) proto.Value {
	return proto.Obj(proto.M("type", proto.Str("command")), proto.M("command", proto.Str(kit.Binary()+" "+args)))
}

func settings(kit paths.Kit) proto.Value {
	line := command(kit, "status-line")
	members := append(line.Members(), proto.M("refreshInterval", proto.Int(StatusLineRefresh)))
	return proto.Obj(proto.M("statusLine", proto.Obj(members...)))
}

func manifest() proto.Value {
	return proto.Obj(
		proto.M("name", proto.Str(paths.PluginName)),
		proto.M("description", proto.Str("teamchat's hooks for the member session this kit launches")),
	)
}

func hooks(kit paths.Kit) proto.Value {
	events := make([]proto.Member, len(Hooks))
	for i, h := range Hooks {
		entry := []proto.Member{proto.M("hooks", proto.Arr(command(kit, "hook "+h.Arg)))}
		if h.Matcher != "" {
			entry = append([]proto.Member{proto.M("matcher", proto.Str(h.Matcher))}, entry...)
		}
		events[i] = proto.M(h.Event, proto.Arr(proto.Obj(entry...)))
	}
	return proto.Obj(proto.M("hooks", proto.Obj(events...)))
}

// dir is an open directory the kit is written below, by its fd only.
type dir struct {
	fd   int
	path string
}

func openRoot(path string) (*dir, error) {
	fd, err := unix.Open(path, unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errInto, err)
	}
	d := &dir{fd: fd, path: path}
	if err := d.checkRoot(); err != nil {
		return nil, errors.Join(err, unix.Close(fd))
	}
	return d, nil
}

func (d *dir) checkRoot() error {
	var st unix.Stat_t
	if err := unix.Fstat(d.fd, &st); err != nil {
		return err
	}
	if int(st.Uid) != os.Geteuid() || st.Mode&0o022 != 0 {
		return errInto
	}
	dup, err := unix.Dup(d.fd)
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(dup), d.path)
	names, err := f.Readdirnames(1)
	err = errors.Join(ignoreEOF(err), f.Close())
	if err != nil {
		return err
	}
	if len(names) > 0 {
		return errInto
	}
	return unix.Fchmod(d.fd, dirMode)
}

func ignoreEOF(err error) error {
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

// mkdir makes a new directory below d, 0755, and opens it.
func (d *dir) mkdir(name string) (*dir, error) {
	if err := unix.Mkdirat(d.fd, name, dirMode); err != nil {
		return nil, fmt.Errorf("making %s/%s: %w", d.path, name, err)
	}
	fd, err := unix.Openat(d.fd, name, unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("opening %s/%s: %w", d.path, name, err)
	}
	if err := unix.Fchmod(fd, dirMode); err != nil {
		return nil, errors.Join(err, unix.Close(fd))
	}
	return &dir{fd: fd, path: d.path + "/" + name}, nil
}

// create writes a new file below d from r, at most limit bytes and at least one, then syncs it.
func (d *dir) create(name string, mode uint32, r io.Reader, limit int64) (err error) {
	fd, err := unix.Openat(d.fd, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, mode)
	if err != nil {
		return fmt.Errorf("creating %s/%s: %w", d.path, name, err)
	}
	f := os.NewFile(uintptr(fd), d.path+"/"+name)
	defer func() { err = errors.Join(err, f.Close()) }()
	if err = f.Chmod(os.FileMode(mode)); err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(r, limit+1))
	switch {
	case err != nil:
		return fmt.Errorf("writing %s/%s: %w", d.path, name, err)
	case n == 0 || n > limit:
		return fmt.Errorf("%s/%s: the content is empty or over %d bytes", d.path, name, limit)
	}
	return f.Sync()
}

// close syncs d, so its new entries are durable, and closes it.
func (d *dir) close() error {
	return errors.Join(unix.Fsync(d.fd), unix.Close(d.fd))
}
