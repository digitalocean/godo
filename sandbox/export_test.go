package sandbox

import "context"

// ShellIOForTest is the local terminal surface used by ShellForTest.
type ShellIOForTest = shellIO

// ShellForTest runs Shell with an injected local terminal (for tests).
func ShellForTest(sb *Sandbox, ctx context.Context, opts *ShellOptions, local ShellIOForTest) error {
	return sb.Exec.shellWith(ctx, opts, local)
}
