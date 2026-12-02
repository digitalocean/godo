package sandbox

import (
	"context"
	"time"
)

// SetExecGrace shortens ExecGrace for a test and returns a function that
// restores it.
func SetExecGrace(d time.Duration) (restore func()) {
	old := execGrace
	execGrace = d
	return func() { execGrace = old }
}

// ShellIOForTest is the local terminal surface used by ShellForTest.
type ShellIOForTest = shellIO

// ShellForTest runs Exec.Shell with an injected local terminal.
func ShellForTest(sb *Sandbox, ctx context.Context, opts *ShellOptions, local ShellIOForTest) (int, error) {
	return sb.Exec.shellWith(ctx, opts, local)
}
