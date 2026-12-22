# Records the README demo and screenshots. Run from the repository root:
#   nix run github:NixOS/nixpkgs/a349d4b3ce421fa2a68b233bf13609665ebf0884#vhs -- docs/demo/demo.tape
# nixpkgs is pinned: VHS 0.12.0 exits successfully without writing any file.
Output docs/assets/demo.gif

Require go

Set Shell bash
Set FontSize 16
Set Width 1000
Set Height 600
Set Padding 16
# The red is deeper than usual so that the white text of the failure badges is readable.
Set Theme {"background": "#1e1e2e", "foreground": "#cdd6f4", "black": "#45475a", "red": "#e0445f", "green": "#a6e3a1", "yellow": "#f9e2af", "blue": "#89b4fa", "magenta": "#f5c2e7", "cyan": "#94e2d5", "white": "#bac2de", "brightBlack": "#585b70", "brightRed": "#e0445f", "brightGreen": "#a6e3a1", "brightYellow": "#f9e2af", "brightBlue": "#89b4fa", "brightMagenta": "#f5c2e7", "brightCyan": "#94e2d5", "brightWhite": "#ffffff", "cursor": "#f5e0dc", "selection": "#585b70"}
Set TypingSpeed 120ms

# Keeps the recording independent of the user's history, editor and binaries.
Hide
Type "export DEMO=$(mktemp -d) && go build -o $DEMO/bin/tpick ./cmd/tpick && export PATH=$DEMO/bin:$PATH GOCACHE=$(go env GOCACHE) XDG_CACHE_HOME=$DEMO XDG_CONFIG_HOME=$DEMO && cd docs/demo/sample && clear" Enter
Wait+Line@120s />\s*$/
Show

Type "tpick"
Sleep 500ms
Enter
Wait+Screen@60s /TestTotalWithDiscount/
Sleep 2s
Screenshot docs/assets/picker.png

Type "/"
Sleep 500ms
Type "ship"
Sleep 1s
Enter
Sleep 1s
Enter
Wait+Screen@60s /want 0/
Sleep 2s
Screenshot docs/assets/failure.png
Sleep 1s

Escape
Sleep 1s
Escape
Sleep 1s
Type "a"
Wait+Screen@60s /passed/
Sleep 3s
Screenshot docs/assets/results.png
Sleep 1s

Type "q"
Sleep 1s
