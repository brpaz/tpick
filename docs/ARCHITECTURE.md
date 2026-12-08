# Architecture

- `cmd/tpick`: entry point, injects build metadata.
- `internal/app`: composition root.
- `internal/commands/root`: CLI definition; running without a sub-command opens the TUI with the available adapters.
- `internal/session`: decides what to run (all, file and line, last run); shared by the picker and `tpick run`.
- `internal/headless`: `tpick run`, plain text output and exit status.
- `internal/report`: self-contained HTML report.
- `internal/tui`: Bubble Tea fuzzy picker and results view. Depends only on the `runner` contract.
- `internal/runner`: `Adapter` interface and the `Test` / `Result` types.
- `internal/runner/gotest`: Go adapter. Discovers by parsing the files `go list` reports (no compilation, gives file and line, including subtests named in the source); runs `go test -json` once per package.
- `internal/runner/vitest`: Vitest adapter. Uses `vitest list` and the JSON reporter; selects tests by `file:line`, rediscovering first so that edits do not shift the selection.
- `internal/runner/pytest`: pytest adapter. Loads an embedded plugin that records tests and outcomes as JSON lines; selects tests by node id.
- `internal/runner/cargo`: Rust adapter. Discovers by following `mod` declarations from the targets `cargo metadata` reports (no compilation); runs `cargo test` once per target and parses its text output.
- `internal/runner/playwright`: Playwright Test adapter. Uses `--list` and the JSON reporter; selects tests by `file:line`, rediscovering first so that edits do not shift the selection.
- `internal/runner/node`: locates project-installed Node binaries.
- `internal/runner/proc`: command execution and cancellation shared by the adapters.
- `internal/history`: last run per project, stored in the user cache directory.
- `internal/config`: user configuration file and per-project `.tpick.toml`.
- `internal/editor`: builds the command that opens a file at a line.

Decisions are recorded in [`decisions/`](decisions/).
