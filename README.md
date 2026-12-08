# tester

![GitHub go.mod Go version](https://img.shields.io/github/go-mod/go-version/brpaz/tester?style=for-the-badge)
![Go Report Card](https://goreportcard.com/badge/github.com/brpaz/tester?style=for-the-badge)
![GitHub Workflow Status](https://img.shields.io/github/actions/workflow/status/brpaz/brpaz/tester/ci.yml?branch=main&style=for-the-badge)](https://github.com/brpaz/tester/actions)
![License](https://img.shields.io/github/license/brpaz/tester?style=for-the-badge)](./LICENSE)

> TUI to discover, fuzzy-pick and run tests

## 🚀 Getting Started

### Installation

TBD

## Usage

Run `tester` in the root of a Go, Rust, Vitest, Playwright or pytest project.

- Vitest 3 or later must be installed in the project.
- Playwright tests run headless in every project of `playwright.config.*`; the browsers must be installed.
- pytest is taken from `.venv`, `venv` or `$VIRTUAL_ENV`, then `uv run` or `poetry run` when there is a lock file, then `PATH`.

| Key | Action |
|---|---|
| `/` | Fuzzy filter |
| `enter` | Run the highlighted test |
| `f` | Run its file |
| `a` | Run all |
| `o` | Open the test, or the failure, in the editor |
| `n` | Select the next failure (results view) |
| `r` | Rerun (results view) |
| `esc` | Cancel / back |
| `q` | Quit |

```sh
tester --file ./pkg/foo_test.go            # run a file
tester --file ./pkg/foo_test.go --line 42  # run the test at line 42
tester --last                              # rerun the previous selection
```

### Extra arguments

`.tester.toml`, in the directory `tester` runs from, adds arguments to each runner's test command:

```toml
[args]
go = ["-race", "-tags=integration"]
cargo = ["--features", "foo"]
pytest = ["-x"]
vitest = ["--coverage"]
playwright = ["--project=chromium", "--headed"]
```

They apply to test runs. Discovery also honours Go's `-tags`. Cargo arguments go before `--`, so they cannot target the test harness.

### Opening files

Set the editor in `~/.config/tester/config.toml` (Linux; the OS config directory elsewhere):

```toml
editor = "zed {file}:{line}"
# editor = "nvim +{line} {file}"
```

The value is split on spaces and run without a shell. When unset, `$VISUAL` then `$EDITOR` are used.

### Editor integration

Any editor that can run a shell command with the current file and line can use `tester`. Add the command to the editor's task or keymap configuration, run it from the project root, and replace `<file>` and `<line>` with the editor's variables:

| Action | Command |
|---|---|
| Test at cursor | `tester --file <file> --line <line>` |
| Test file | `tester --file <file>` |
| Repeat last run | `tester --last` |

## 🤝 Contributing

All contributions are welcome. Please check [CONTRIBUTING.md](CONTRIBUTING.md) for details.

## 🫶 Support

If you find this project helpful and would like to support its development, there are a few ways you can contribute:

[![Sponsor me on GitHub](https://img.shields.io/badge/Sponsor-%E2%9D%A4-%23db61a2.svg?&logo=github&logoColor=red&&style=for-the-badge&labelColor=white)](https://github.com/sponsors/brpaz)

<a href="https://www.buymeacoffee.com/Z1Bu6asGV" target="_blank"><img src="https://www.buymeacoffee.com/assets/img/custom_images/orange_img.png" alt="Buy Me A Coffee" style="height: auto !important;width: auto !important;" ></a>

## 👱 Contributors

- [Bruno Paz](https://brunopaz.dev) - Creator and maintainer

## ❤️ Acknowledgements

## 📃 License

Distributed under the MIT License. See [LICENSE](LICENSE) file for details.

## 📩 Contact

- 📧 **Email**: [oss@brunopaz.dev](mailto:oss@brunopaz.dev)
- 🐞 **Issues**: [GitHub Issues](https://github.com/brpaz/tester/issues)
- 🖇️ **Source**: [https://github.com/brpaz/tester](https://github.com/brpaz/tester)
