// Package config reads the user configuration file.
package config

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/BurntSushi/toml"
)

// Config is the content of the configuration file.
type Config struct {
	// Editor is a command line with {file} and {line} placeholders.
	Editor string `toml:"editor"`
}

// Load reads the file at path. A missing file yields the defaults.
func Load(path string) (Config, error) {
	var c Config
	if _, err := toml.DecodeFile(path, &c); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return c, fmt.Errorf("config %s: %w", path, err)
	}
	return c, nil
}
