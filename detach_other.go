//go:build !unix

package explorerleaf

import "os/exec"

// detachFromTerminal does nothing where there is no job control (Windows).
func detachFromTerminal(cmd *exec.Cmd) {}
