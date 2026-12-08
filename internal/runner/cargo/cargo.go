// Package cargo is the runner adapter for "cargo test".
package cargo

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/brpaz/tpick/internal/runner"
	"github.com/brpaz/tpick/internal/runner/proc"
)

// Adapter runs Rust tests with the cargo found in PATH.
type Adapter struct{ args []string }

// New returns a cargo adapter. The args are added to every test run.
func New(args ...string) *Adapter { return &Adapter{args} }

// Name identifies the runner.
func (a *Adapter) Name() string { return "cargo" }

// Detect reports whether root has a Cargo manifest.
func (a *Adapter) Detect(root string) bool {
	_, err := os.Stat(filepath.Join(root, "Cargo.toml"))
	return err == nil
}

// target is a compilation unit that can hold tests.
type target struct {
	pkg     string
	kind    string // "lib", "bin" or "test"
	name    string
	source  string
	doctest bool
	// tested is false for targets that "cargo test" skips unless named.
	tested bool
	// manifest is the Cargo.toml of the package.
	manifest string
}

// id is how a target is stored in runner.Test.Package.
func (t target) id() string { return t.pkg + " " + t.kind + " " + t.name }

func (t target) flags() []string {
	flags := []string{"test", "--package", t.pkg}
	if t.kind == "lib" {
		return append(flags, "--lib")
	}
	return append(flags, "--"+t.kind, t.name)
}

type workspace struct {
	// root is the directory compiler paths are relative to.
	root    string
	targets []target
}

func metadata(ctx context.Context, root string) (workspace, error) {
	out, err := proc.Output(proc.Command(ctx, root, "cargo", "metadata", "--no-deps", "--format-version", "1"))
	if err != nil {
		return workspace{}, proc.Error("cargo metadata", err)
	}
	var meta struct {
		WorkspaceRoot string `json:"workspace_root"`
		Packages      []struct {
			Name         string
			ManifestPath string `json:"manifest_path"`
			Targets      []struct {
				Name    string
				Kind    []string
				SrcPath string `json:"src_path"`
				Doctest bool
				Test    bool
			}
		}
	}
	if err := json.Unmarshal(out, &meta); err != nil {
		return workspace{}, fmt.Errorf("decode cargo metadata: %w", err)
	}

	ws := workspace{root: meta.WorkspaceRoot}
	for _, p := range meta.Packages {
		for _, t := range p.Targets {
			var kind string
			switch {
			case slices.Contains(t.Kind, "bin"):
				kind = "bin"
			case slices.Contains(t.Kind, "test"):
				kind = "test"
			case slices.ContainsFunc(t.Kind, func(k string) bool { return strings.HasSuffix(k, "lib") || k == "proc-macro" }):
				kind = "lib"
			default:
				continue
			}
			ws.targets = append(ws.targets, target{
				pkg: p.Name, kind: kind, name: t.Name, source: t.SrcPath,
				doctest: t.Doctest, tested: t.Test, manifest: p.ManifestPath,
			})
		}
	}
	return ws, nil
}

// relative returns path relative to root, which may be reached through symlinks.
func relative(root, path string) string {
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	if rel, err := filepath.Rel(root, path); err == nil {
		return rel
	}
	return path
}

// Discover reads the sources of each target, without compiling them.
func (a *Adapter) Discover(ctx context.Context, root string) ([]runner.Test, error) {
	ws, err := metadata(ctx, root)
	if err != nil {
		return nil, err
	}
	var tests []runner.Test
	var errs []string
	for _, t := range ws.targets {
		found, err := scanTarget(t.source)
		if err != nil {
			errs = append(errs, err.Error())
		}
		for _, f := range found {
			file := relative(root, f.file)
			// A workspace can be larger than the directory tpick runs in.
			if filepath.IsLocal(file) {
				tests = append(tests, runner.Test{Name: f.name, Package: t.id(), File: file, Line: f.line})
			}
		}
	}
	if len(errs) > 0 {
		return tests, fmt.Errorf("read sources: %s", strings.Join(errs, "; "))
	}
	return tests, nil
}
