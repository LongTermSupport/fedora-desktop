package hookhandlers

import (
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// configFile is the daemon's configuration, whose plugins.plugins list is the only way a project
// handler module is loaded.
const configFile = ".claude/hooks-daemon.yaml"

type daemonConfig struct {
	Plugins struct {
		Plugins []struct {
			Path      string `yaml:"path"`
			EventType string `yaml:"event_type"`
		} `yaml:"plugins"`
	} `yaml:"plugins"`
}

// unregistered is K9: every handler module (a .py file directly in an event directory of
// .claude/hooks/handlers whose name does not start with "_") has a plugins.plugins entry with its
// path and its directory as the event type, and every entry names such a module. Each mismatch is
// a finding; a configuration that cannot be read or parsed is an error.
func unregistered(fsys fs.FS) ([]string, error) {
	raw, err := fs.ReadFile(fsys, configFile)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", configFile, err)
	}
	var cfg daemonConfig
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("cannot parse %s: %w", configFile, err)
	}
	modules, err := fs.Glob(fsys, testsRoot+"/*/*.py")
	if err != nil {
		return nil, fmt.Errorf("cannot list %s: %w", testsRoot, err)
	}
	modules = slices.DeleteFunc(modules, func(m string) bool { return strings.HasPrefix(path.Base(m), "_") })
	registered := map[string]string{}
	var found []string
	for _, p := range cfg.Plugins.Plugins {
		registered[p.Path] = p.EventType
		if !slices.Contains(modules, p.Path) {
			found = append(found, fmt.Sprintf("%s is registered but is not a handler module under %s", p.Path, testsRoot))
		}
	}
	for _, m := range modules {
		event, isRegistered := registered[m]
		want := path.Base(path.Dir(m))
		switch {
		case !isRegistered:
			found = append(found, fmt.Sprintf("%s has no entry in %s plugins.plugins, so the daemon never loads it "+
				"(add path, event_type %q, handlers and enabled)", m, configFile, want))
		case event != want:
			found = append(found, fmt.Sprintf("%s is registered as %s but sits in %s/", m, event, want))
		}
	}
	return found, nil
}
