# Use Go and Bubble Tea for the TUI

## Context and Problem Statement

`tester` needs a terminal UI to fuzzy-pick tests and show results across several test runners. Most of the complexity is in spawning runners and parsing their output, not in rendering.

## Considered Options

* Go with Bubble Tea
* Rust with Ratatui

## Decision Outcome

Chosen option: "Go with Bubble Tea", because Bubbles ships a filterable list, viewport and spinner, and goroutines map directly onto streaming runner output.

### Consequences

* Good, because little UI code is needed for the picker.
* Bad, because there is less control over rendering than with Ratatui.
