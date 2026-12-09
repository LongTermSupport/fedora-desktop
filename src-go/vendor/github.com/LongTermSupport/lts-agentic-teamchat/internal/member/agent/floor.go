package agent

import (
	"strings"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/modelladder"
)

// The launch floor (Plan 00003 Task 2.2): a seat whose launch frame carries a floor starts at or
// above it. The floor is the declaration's, carried by the launch line; nothing here derives it.

// The environment variables Claude Code reads a model and an effort from.
const (
	envModel  = "ANTHROPIC_MODEL"
	envEffort = "CLAUDE_CODE_EFFORT_LEVEL"
)

// The launch flags Claude Code takes a model and an effort on.
const (
	flagModel  = "--model"
	flagEffort = "--effort"
)

const (
	msgModelBelow  exits.Template = "the model {} is below the floor of this seat's role, {} at {} effort: the launch is refused"
	msgModelOff    exits.Template = "the model {} is not on the model ladder, so it cannot be held to the floor of this seat's role, {} at {} effort: the launch is refused"
	msgEffortBelow exits.Template = "the effort {} is below the floor of this seat's role, {} at {} effort: the launch is refused"
	msgEffortOff   exits.Template = "the effort {} is not on the effort ladder, so it cannot be held to the floor of this seat's role, {} at {} effort: the launch is refused"
)

// floorArgs is what a launch under floor appends to claude's arguments: --model and --effort at the
// floor for whichever the command line and the environment leave unnamed. A model or effort either
// names, flag or variable, must be on the ladder and at or above the floor, else the launch is
// refused: the flag and the variable are both judged, so neither can hide a value below it.
func floorArgs(f RunFacts) ([]string, error) {
	floor := f.Floor
	if floor == nil {
		return nil, nil
	}
	var args []string
	named, err := namedModel(f, *floor)
	if err != nil {
		return nil, err
	}
	if !named {
		args = append(args, flagModel, pinnedModel(*floor))
	}
	named, err = namedEffort(f, *floor)
	if err != nil {
		return nil, err
	}
	if !named {
		args = append(args, flagEffort, floor.Effort.String())
	}
	return args, nil
}

// pinnedModel is the floor's model as claude is asked for it: the long id for a floor from a
// version, the family's name for a family floor.
func pinnedModel(floor modelladder.Floor) string {
	if !floor.Versioned {
		return floor.Family.String()
	}
	return modelladder.Model{Family: floor.Family, Major: floor.Major, Minor: floor.Minor}.String()
}

// namedModel is whether the command line or the environment names a model, an error when one it
// names is not at or above the floor.
func namedModel(f RunFacts, floor modelladder.Floor) (bool, error) {
	named := false
	for _, text := range givenValues(f, flagModel, envModel) {
		named = true
		m, err := modelladder.ParseModel(text)
		if err != nil {
			f.Logf("launch refused: model %q: %v", text, err)
			return true, exits.New(exits.CodeLaunch, nil, msgModelOff, exits.Name(text), exits.Name(floor.Model()), exits.Name(floor.Effort.String()))
		}
		if !floor.AllowsModel(m) {
			f.Logf("launch refused: model %q is below the floor %s", text, floor.Model())
			return true, exits.New(exits.CodeLaunch, nil, msgModelBelow, exits.Name(text), exits.Name(floor.Model()), exits.Name(floor.Effort.String()))
		}
	}
	return named, nil
}

// namedEffort is namedModel for the effort.
func namedEffort(f RunFacts, floor modelladder.Floor) (bool, error) {
	named := false
	for _, text := range givenValues(f, flagEffort, envEffort) {
		named = true
		e, err := modelladder.ParseEffort(text)
		if err != nil {
			f.Logf("launch refused: effort %q: %v", text, err)
			return true, exits.New(exits.CodeLaunch, nil, msgEffortOff, exits.Name(text), exits.Name(floor.Model()), exits.Name(floor.Effort.String()))
		}
		if !floor.AllowsEffort(e) {
			f.Logf("launch refused: effort %q is below the floor %s", text, floor.Effort)
			return true, exits.New(exits.CodeLaunch, nil, msgEffortBelow, exits.Name(text), exits.Name(floor.Model()), exits.Name(floor.Effort.String()))
		}
	}
	return named, nil
}

// givenValues is every value the command line gives flag, `--flag value` or `--flag=value`, then the
// environment variable's value, each only when it is given; a flag with nothing after it gives "".
func givenValues(f RunFacts, flag, env string) []string {
	var out []string
	for i, a := range f.Cmd {
		if value, ok := strings.CutPrefix(a, flag+"="); ok {
			out = append(out, value)
			continue
		}
		if a != flag {
			continue
		}
		if i+1 < len(f.Cmd) {
			out = append(out, f.Cmd[i+1])
		} else {
			out = append(out, "")
		}
	}
	if v := f.Getenv(env); v != "" {
		out = append(out, v)
	}
	return out
}
