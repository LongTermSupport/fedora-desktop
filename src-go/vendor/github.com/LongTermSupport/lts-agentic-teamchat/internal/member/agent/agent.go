// Package agent is the agent program a run launches, reached through one value, so that another
// agent arrives as an adapter and not as a refactor (SPEC-n3 6.1, Plan 00215 decision O4). An
// Agent is the run's launch value, not its member kind. The keeper asks its Adapter how to
// prepare the launch, the link asks its Capabilities, and nothing else branches on the value
// (project_agent_branch).
package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/modelladder"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// Agent is a run's launch value: the agent program CMD starts.
type Agent string

// The agents, whose strings are the launch values of session.pid and the launch frame.
const (
	Claude Agent = state.LaunchClaude
	Plain  Agent = state.LaunchPlain
)

// Capabilities are the questions the run asks of its agent. Delivery is the agent's best mode
// (state.DeliverySocket or state.DeliveryNone; inbound refuse lowers socket to wait in the
// link); SessionStart is whether the run awaits the agent's first SessionStart.
type Capabilities struct {
	Delivery     string
	SessionStart bool
}

// Preparer makes the launch: what the keeper appends to CMD.
type Preparer interface {
	Prepare(f RunFacts) (Launch, error)
}

// Adapter is one agent's capabilities and preparer.
type Adapter struct {
	Capabilities Capabilities
	Preparer     Preparer
}

// Launch is what the keeper's argv holds after CMD.
type Launch struct {
	Args []string
}

// RunFacts are the run's facts and the keeper's functions a Preparer is given; no adapter is
// given a root it can write. Home is the launch's HOME as read; ClaudeConfigDir is the
// keeper's absolute, clean CLAUDE_CONFIG_DIR, or nil. ExtraSettings is run's --extra-settings
// file, "" when none was given. WriteRunFile creates a file directly under
// Run.Dir(), mode 0600, and on a failure has logged it and returns the error to hand on.
// Conversation reads the conversation record, its error naming the state root or the record.
// Notef writes one line for the person on the keeper's stderr, before CMD starts (B47).
type RunFacts struct {
	Inbound        string
	ResumeRecorded bool
	// RefuseFresh is whether this seat is never started fresh by accident (an LXC seat): a
	// --resume-recorded that finds nothing to resume is then refused unless the host's session
	// environment sets FreshStartEnv to "1" (Plan 00013 D4).
	RefuseFresh     bool
	ExtraSettings   string
	Kit             paths.Kit
	Run             paths.Run
	Cwd             string
	Home            string
	ClaudeConfigDir *string

	// Floor is the launch frame's effective floor for the seat's role, nil when it carries none;
	// Cmd is CMD as the launch gave it and Getenv reads the keeper's environment, both used only
	// under a floor.
	Floor  *modelladder.Floor
	Cmd    []string
	Getenv func(string) string

	ReadTrusted  func(path string, limit int) ([]byte, error)
	WriteRunFile func(path string, data []byte) error
	Conversation func() (state.Conversation, error)
	Logf         func(format string, args ...any)
	Notef        func(format string, args ...any)
}

// FreshStartEnv is the session environment variable the host sets to "1" for a seat that may
// be started without a conversation to resume (Plan 00013 D4); the host writes it from its
// own record, never from a request.
const FreshStartEnv = "TEAMCHAT_FRESH_START"

const msgNoFreshStart exits.Template = "--resume-recorded found no conversation to resume ({}), and this seat is not marked for a fresh start ({} is not 1 in its session environment), so it is not started"

// MaxSettings is the cap on the kit's settings file.
const MaxSettings = 64 << 10

// inboundKey is the settings key that carries the run's inbound to the plugin.
const inboundKey = "crossSessionInbound"

// The refusals of the kit's settings, each naming what is wrong with them.
const (
	msgSettingsRead      exits.Template = "the kit's settings {} cannot be read"
	msgSettingsUntrusted exits.Template = "the kit's settings {} cannot be trusted: {}"
	msgSettingsNotObject exits.Template = "the kit's settings {} are not a JSON object"
	msgSettingsHoldKey   exits.Template = "the kit's settings {} hold the inbound key, which only the run sets"
)

// Untrusted is a trusted read's refusal of a file: Why is its fixed wording of what is wrong
// with the file (the mode and which bits, the owner, the kind of file, the size), never the
// file's content.
type Untrusted struct{ Why string }

func (u *Untrusted) Error() string { return "untrusted file: " + u.Why }

// settingsRefusal is the launch's refusal of the kit's settings for the cause err names, with
// has the inbound key when err is nil.
func settingsRefusal(path string, err error) error {
	if u, ok := errors.AsType[*Untrusted](err); ok {
		return exits.New(exits.CodeRuntime, nil, msgSettingsUntrusted, exits.Name(path), exits.Words(u.Why))
	}
	var syntax *json.SyntaxError
	var typed *json.UnmarshalTypeError
	switch {
	case err == nil:
		return exits.New(exits.CodeRuntime, nil, msgSettingsHoldKey, exits.Name(path))
	case errors.Is(err, errNotObject) || errors.As(err, &syntax) || errors.As(err, &typed):
		return exits.New(exits.CodeRuntime, nil, msgSettingsNotObject, exits.Name(path))
	}
	return exits.New(exits.CodeRuntime, nil, msgSettingsRead, exits.Name(path))
}

// errNotObject is settings that read as JSON null.
var errNotObject = errors.New("null, not an object")

const msgExtraSettingsUntrusted exits.Template = "the extra settings {} cannot be trusted: {}"

const msgExtraSettings exits.Template = "the extra settings {} are not a regular file of this user holding a JSON object without crossSessionInbound, hooks or statusLine"

// kitOwnedKeys are the settings keys only the kit and the run set: extra settings naming one
// are refused, not overridden (decision H4).
var kitOwnedKeys = []string{inboundKey, "hooks", "statusLine"}

// For is a's adapter. cli's parse and the launch frame's check refuse any other value first.
func For(a Agent) (Adapter, error) {
	switch a {
	case Claude:
		return Adapter{Capabilities: Capabilities{Delivery: state.DeliverySocket, SessionStart: true}, Preparer: claude{}}, nil
	case Plain:
		return Adapter{Capabilities: Capabilities{Delivery: state.DeliveryNone}, Preparer: plain{}}, nil
	}
	return Adapter{}, fmt.Errorf("agent: launch %q is not claude or plain", string(a))
}

// plain is a plain command: nothing read, nothing appended.
type plain struct{}

func (plain) Prepare(RunFacts) (Launch, error) { return Launch{}, nil }

// claude is Claude Code (B 2.4.1 step 5): the kit's settings, over any extra settings, with
// the inbound key, written to the run before the resume rule runs, then the resume, the plugin
// and those settings.
type claude struct{}

func (claude) Prepare(f RunFacts) (Launch, error) {
	pinned, err := floorArgs(f)
	if err != nil {
		return Launch{}, err
	}
	settings := f.Kit.Settings()
	obj, err := readObject(f, settings)
	if _, has := obj[inboundKey]; err != nil || has {
		f.Logf("read %s: %v", settings, err)
		return Launch{}, settingsRefusal(settings, err)
	}
	obj, err = underExtra(f, obj)
	if err != nil {
		return Launch{}, err
	}
	obj[inboundKey], err = json.Marshal(f.Inbound)
	if err != nil {
		return Launch{}, err
	}
	out, err := json.Marshal(obj)
	if err != nil {
		return Launch{}, err
	}
	if err := f.WriteRunFile(f.Run.Settings(), out); err != nil {
		return Launch{}, err
	}
	var args []string
	if f.ResumeRecorded {
		r, why := resume(f)
		if why != "" && f.RefuseFresh && f.Getenv(FreshStartEnv) != "1" {
			f.Logf("no resume: %s", why)
			return Launch{}, exits.New(exits.CodeRuntime, nil, msgNoFreshStart, exits.Words(why), exits.Name(FreshStartEnv))
		}
		if why != "" {
			f.Logf("no resume: %s", why)
			f.Notef("teamchat run: --resume-recorded found no conversation to resume, so this session starts fresh: %s", why)
		}
		args = append(args, r...)
	}
	args = append(args, "--plugin-dir", f.Kit.PluginDir(), "--settings", f.Run.Settings())
	return Launch{Args: append(args, pinned...)}, nil
}

// readObject reads path through the trusted read as one JSON object, never nil.
func readObject(f RunFacts, path string) (map[string]json.RawMessage, error) {
	data, err := f.ReadTrusted(path, MaxSettings)
	if err != nil {
		return nil, err
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err != nil {
		return nil, err
	}
	if obj == nil {
		return nil, errNotObject
	}
	return obj, nil
}

// underExtra is the kit's object merged over the extra settings' (H4): the kit's keys win,
// and extra settings naming a key the kit owns are refused.
func underExtra(f RunFacts, kit map[string]json.RawMessage) (map[string]json.RawMessage, error) {
	if f.ExtraSettings == "" {
		return kit, nil
	}
	extra, err := readObject(f, f.ExtraSettings)
	if err == nil {
		for _, k := range kitOwnedKeys {
			if _, has := extra[k]; has {
				err = fmt.Errorf("holds %s", k)
			}
		}
	}
	if err != nil {
		f.Logf("read %s: %v", f.ExtraSettings, err)
		if u, ok := errors.AsType[*Untrusted](err); ok {
			return nil, exits.New(exits.CodeLaunch, nil, msgExtraSettingsUntrusted, exits.Name(f.ExtraSettings), exits.Words(u.Why))
		}
		return nil, exits.New(exits.CodeLaunch, nil, msgExtraSettings, exits.Name(f.ExtraSettings))
	}
	maps.Copy(extra, kit)
	return extra, nil
}

// resume is --resume <id> when the conversation record names a session whose transcript is in
// the session's project directory; else nothing, and why not.
func resume(f RunFacts) (args []string, why string) {
	conv, err := f.Conversation()
	if err != nil {
		return nil, err.Error()
	}
	id := conv.SessionID
	if id == "" || filepath.Base(id) != id || strings.HasPrefix(id, ".") {
		return nil, "the conversation record names no session id"
	}
	path := filepath.Join(claudeDir(f), "projects", projectDir(f.Cwd), id+".jsonl")
	var st unix.Stat_t
	if err := unix.Fstatat(unix.AT_FDCWD, path, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil || st.Mode&unix.S_IFMT != unix.S_IFREG {
		return nil, fmt.Sprintf("the transcript %s is not a regular file (%v)", path, err)
	}
	return []string{"--resume", id}, ""
}

// claudeDir is Claude Code's configuration directory: CLAUDE_CONFIG_DIR when absolute and
// clean, else ~/.claude.
func claudeDir(f RunFacts) string {
	if f.ClaudeConfigDir != nil {
		return *f.ClaudeConfigDir
	}
	return filepath.Join(f.Home, ".claude")
}

// projectDir is the project directory Claude Code derives from a working directory: every byte
// that is not a letter or a digit as '-'.
func projectDir(cwd string) string {
	b := []byte(cwd)
	for i, c := range b {
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
			b[i] = '-'
		}
	}
	return string(b)
}
