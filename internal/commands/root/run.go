package root

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"syscall"

	"github.com/urfave/cli/v3"

	"github.com/brpaz/tpick/internal/headless"
	"github.com/brpaz/tpick/internal/report"
)

// selectionFlags choose what to run.
func selectionFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{Name: "file", Usage: "run the tests of `PATH`"},
		&cli.IntFlag{Name: "line", Usage: "with --file, run only the test at line `N`"},
		&cli.BoolFlag{Name: "last", Usage: "rerun the previous selection"},
	}
}

func runCommand() *cli.Command {
	return &cli.Command{
		Name:  "run",
		Usage: "run tests without the picker, all of them by default",
		Flags: append(selectionFlags(),
			&cli.StringFlag{Name: "report", Usage: "write a report, as `html=PATH`"},
			&cli.BoolFlag{Name: "open", Usage: "open the report when done"},
		),
		Action: runAction,
	}
}

func runAction(ctx context.Context, cmd *cli.Command) error {
	path, err := reportPath(cmd.String("report"))
	if err != nil {
		return err
	}
	if cmd.Bool("open") && path == "" {
		return errors.New("--open needs --report")
	}
	adapters, err := adapters()
	if err != nil {
		return err
	}

	// Test processes run in their own group, so an interrupt has to be forwarded
	// to them by cancelling the context.
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()

	rep, runErr := headless.Run(ctx, headless.Options{
		Root:     ".",
		Adapters: adapters,
		History:  lastRuns(),
		File:     cmd.String("file"),
		Line:     cmd.Int("line"),
		Last:     cmd.Bool("last"),
		Out:      os.Stdout,
	})
	if path == "" || (runErr != nil && !errors.Is(runErr, headless.ErrFailed)) {
		return runErr
	}

	if err := writeReport(path, rep); err != nil {
		return errors.Join(runErr, err)
	}
	fmt.Println("report:", path)
	if cmd.Bool("open") {
		if err := openFile(path); err != nil {
			return errors.Join(runErr, fmt.Errorf("open report: %w", err))
		}
	}
	return runErr
}

func reportPath(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	format, path, ok := strings.Cut(value, "=")
	if !ok || format != "html" || path == "" {
		return "", fmt.Errorf("invalid --report %q, expected html=PATH", value)
	}
	return path, nil
}

// writeReport keeps the file private, since test output can hold secrets.
func writeReport(path string, rep report.Report) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	return errors.Join(restrict(file), report.WriteHTML(file, rep), file.Close())
}

// restrict covers a file that already existed, whose mode OpenFile keeps.
// Devices and pipes are left alone.
func restrict(file *os.File) error {
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return err
	}
	return file.Chmod(0o600)
}

func openFile(path string) error {
	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	return exec.Command(opener, path).Run() //nolint:gosec // the user chooses the report path
}
