package sandbox

import "time"

// SetExecGrace shortens ExecGrace for a test and returns a function that
// restores it.
func SetExecGrace(d time.Duration) (restore func()) {
	old := execGrace
	execGrace = d
	return func() { execGrace = old }
}
