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

// SetSleep replaces the wait between retries and polls for a test, and returns
// a function that restores it.
func SetSleep(f func(ctx context.Context, d time.Duration) error) (restore func()) {
	old := sleep
	sleep = f
	return func() { sleep = old }
}

// SetNow replaces the clock the part URL expiry reads for a test.
func SetNow(f func() time.Time) (restore func()) {
	old := now
	now = f
	return func() { now = old }
}

// SetPartURLBatch changes how many parts one window sends for a test.
func SetPartURLBatch(n int) (restore func()) {
	old := partURLBatch
	partURLBatch = n
	return func() { partURLBatch = old }
}

// PollDelay is the wait after the attempt-th status poll.
func PollDelay(attempt int) time.Duration { return pollDelay(attempt) }

// SetDirectFileLimit changes the largest direct upload for a test. A negative
// limit forces every upload onto the staged transport.
func SetDirectFileLimit(n int64) (restore func()) {
	old := directFileLimit
	directFileLimit = n
	return func() { directFileLimit = old }
}
