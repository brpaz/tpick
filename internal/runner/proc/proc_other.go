//go:build !unix

package proc

import "os/exec"

func killTree(*exec.Cmd) {}
