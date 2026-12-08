package config

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// ProjectFile is the name of the per-project configuration file.
const ProjectFile = ".tester.toml"

// Project is the configuration of one project.
type Project struct {
	// Args are extra arguments for the test command, by runner name.
	Args map[string][]string `toml:"args"`
}

// LoadProject reads the file at path, rejecting anything it does not know, so
// that a typo is not silently ignored. A missing file yields the defaults.
func LoadProject(path string, runners []string) (Project, error) {
	var p Project
	meta, err := toml.DecodeFile(path, &p)
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, fmt.Errorf("config %s: %w", path, err)
	}
	if unknown := meta.Undecoded(); len(unknown) > 0 {
		return p, fmt.Errorf("config %s: unknown key %q", path, unknown[0].String())
	}
	for name := range p.Args {
		if !slices.Contains(runners, name) {
			return p, fmt.Errorf("config %s: unknown runner %q, expected one of %s", path, name, strings.Join(runners, ", "))
		}
	}
	return p, nil
}
