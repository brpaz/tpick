package root

import (
	"context"
	"os"
	"path/filepath"

	"github.com/urfave/cli/v3"

	"github.com/brpaz/tpick/internal/config"
	"github.com/brpaz/tpick/internal/editor"
	"github.com/brpaz/tpick/internal/history"
	"github.com/brpaz/tpick/internal/runner"
	"github.com/brpaz/tpick/internal/runner/cargo"
	"github.com/brpaz/tpick/internal/runner/gotest"
	"github.com/brpaz/tpick/internal/runner/playwright"
	"github.com/brpaz/tpick/internal/runner/pytest"
	"github.com/brpaz/tpick/internal/runner/vitest"
	"github.com/brpaz/tpick/internal/session"
	"github.com/brpaz/tpick/internal/tui"
)

const (
	Name  = "tpick"
	usage = "TUI to discover, fuzzy-pick and run tests"
)

// runnerNames are the keys accepted in the project configuration.
var runnerNames = []string{"go", "vitest", "pytest", "cargo", "playwright"}

// options holds the configuration for the root command.
type options struct {
	version  string
	commands []*cli.Command
}

// Option is a functional option for configuring the root command.
type Option func(*options)

// WithVersion sets the version string shown by --version.
func WithVersion(v string) Option {
	return func(o *options) { o.version = v }
}

// WithCommand appends a single sub-command to the root command.
// Call it multiple times to register multiple sub-commands.
func WithCommand(cmd *cli.Command) Option {
	return func(o *options) { o.commands = append(o.commands, cmd) }
}

// New returns the root *cli.Command with the supplied options applied.
func New(opts ...Option) *cli.Command {
	o := &options{
		version: "0.0.0-dev",
	}
	for _, opt := range opts {
		opt(o)
	}

	return &cli.Command{
		Name:                  Name,
		Version:               o.version,
		Usage:                 usage,
		EnableShellCompletion: true,
		Commands:              append([]*cli.Command{runCommand()}, o.commands...),
		Flags:                 selectionFlags(),
		Action:                pick,
	}
}

// adapters returns every runner, configured for the project.
func adapters() ([]runner.Adapter, error) {
	project, err := config.LoadProject(config.ProjectFile, runnerNames)
	if err != nil {
		return nil, err
	}
	return []runner.Adapter{
		gotest.New(project.Args["go"]...),
		vitest.New(project.Args["vitest"]...),
		pytest.New(project.Args["pytest"]...),
		cargo.New(project.Args["cargo"]...),
		playwright.New(project.Args["playwright"]...),
	}, nil
}

// lastRuns is nil without a cache directory, which only disables --last.
func lastRuns() session.History {
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil
	}
	return history.New(filepath.Join(dir, Name))
}

// pick opens the interactive picker.
func pick(ctx context.Context, cmd *cli.Command) error {
	all, err := adapters()
	if err != nil {
		return err
	}
	var cfg config.Config
	if dir, err := os.UserConfigDir(); err == nil {
		if cfg, err = config.Load(filepath.Join(dir, Name, "config.toml")); err != nil {
			return err
		}
	}
	return tui.Run(ctx, tui.Options{
		Root:     ".",
		Adapters: all,
		History:  lastRuns(),
		Editor:   editor.New(cfg.Editor, os.Getenv("VISUAL"), os.Getenv("EDITOR")),
		File:     cmd.String("file"),
		Line:     cmd.Int("line"),
		Last:     cmd.Bool("last"),
	})
}
