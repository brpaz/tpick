// Package runner defines the contract between the UI and the test runners.
package runner

import (
	"context"
	"time"
)

// Test is a test found in a project.
type Test struct {
	Name string
	// Package is the runner's unit of execution, such as a Go import path.
	Package string
	// File is relative to the project root.
	File string
	Line int
	// End is the last line of the declaration, or 0 when unknown.
	End int
}

// Status is the outcome of a test.
type Status string

// Test outcomes.
const (
	StatusPass Status = "pass"
	StatusFail Status = "fail"
	StatusSkip Status = "skip"
)

// Result is the outcome of one test, subtest or package.
type Result struct {
	// Name is empty for a package level failure, such as a build error.
	Name     string
	Package  string
	Status   Status
	Duration time.Duration
	Output   string
	// Subtest marks a result whose duration is part of another's.
	Subtest bool
	// File and Line are where to look at the result, when the runner knows.
	File string
	Line int
}

// Adapter integrates one test runner.
type Adapter interface {
	Name() string
	// Detect reports whether the runner applies to the project at root.
	Detect(root string) bool
	// Discover lists the tests under root. It can return tests together with an
	// error when only part of the project could be read.
	Discover(ctx context.Context, root string) ([]Test, error)
	// Run executes the given tests, or every test under root when none are
	// given. Failing tests are reported in the results, not as an error.
	Run(ctx context.Context, root string, tests []Test) ([]Result, error)
}
