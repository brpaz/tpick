package root

import (
	"context"
	"os"
	"path/filepath"

	"github.com/urfave/cli/v3"

	"github.com/brpaz/tester/internal/config"
	"github.com/brpaz/tester/internal/editor"
	"github.com/brpaz/tester/internal/history"
	"github.com/brpaz/tester/internal/runner"
	"github.com/brpaz/tester/internal/runner/cargo"
	"github.com/brpaz/tester/internal/runner/gotest"
	"github.com/brpaz/tester/internal/runner/playwright"
	"github.com/brpaz/tester/internal/runner/pytest"
	"github.com/brpaz/tester/internal/runner/vitest"
	"github.com/brpaz/tester/internal/tui"
)

const (
	Name  = "tester"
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
		Commands:              o.commands,
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "file", Usage: "run the tests of `PATH` on startup"},
			&cli.IntFlag{Name: "line", Usage: "with --file, run only the test at line `N`"},
			&cli.BoolFlag{Name: "last", Usage: "rerun the previous selection on startup"},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			project, err := config.LoadProject(config.ProjectFile, runnerNames)
			if err != nil {
				return err
			}
			opts := tui.Options{
				Root: ".",
				Adapters: []runner.Adapter{
					gotest.New(project.Args["go"]...),
					vitest.New(project.Args["vitest"]...),
					pytest.New(project.Args["pytest"]...),
					cargo.New(project.Args["cargo"]...),
					playwright.New(project.Args["playwright"]...),
				},
				File: cmd.String("file"),
				Line: cmd.Int("line"),
				Last: cmd.Bool("last"),
			}
			// Without a cache directory only --last is unavailable.
			if dir, err := os.UserCacheDir(); err == nil {
				opts.History = history.New(filepath.Join(dir, Name))
			}
			var cfg config.Config
			if dir, err := os.UserConfigDir(); err == nil {
				if cfg, err = config.Load(filepath.Join(dir, Name, "config.toml")); err != nil {
					return err
				}
			}
			opts.Editor = editor.New(cfg.Editor, os.Getenv("VISUAL"), os.Getenv("EDITOR"))
			return tui.Run(ctx, opts)
		},
	}
}
