package sandbox

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/digitalocean/godo"
)

// AgentExec runs commands in the sandbox of an agent session, through the
// harness API (AgentHandle.Exec). Get it from AgentSandbox.Exec. It returns the
// same *ExecResult as Exec, with the duration measured here.
//
// The harness exec waits for the process and returns its output at once. It has
// no environment, stdin, output callbacks, terminal or streaming: those options
// return an *UnsupportedError, and so do Start and Stream.
type AgentExec struct {
	box *AgentSandbox
}

// Run runs an executable and its arguments and waits for it to exit. Cwd,
// Timeout, TimeoutSeconds and Check are honored, as in Exec.Run.
func (e *AgentExec) Run(ctx context.Context, argv []string, opts *ExecOptions) (*ExecResult, error) {
	if opts == nil {
		opts = &ExecOptions{}
	}
	switch {
	case len(opts.EnvVars) > 0:
		return nil, noOption("EnvVars")
	case len(opts.Stdin) > 0:
		return nil, noOption("Stdin")
	case opts.OnStdout != nil || opts.OnStderr != nil:
		return nil, noOption("OnStdout and OnStderr")
	}
	timeout, err := execTimeoutSeconds(opts.TimeoutSeconds, opts.Timeout)
	if err != nil {
		return nil, err
	}
	if len(argv) > 0 && strings.TrimSpace(argv[0]) == "" {
		return nil, errors.New("sandbox: the executable (argv[0]) must not be empty")
	}
	begin := time.Now()
	out, err := e.box.Agent.Exec(ctx, argv, &godo.HostedAgentSandboxExecRequest{Workdir: opts.Cwd, TimeoutSeconds: timeout})
	if err != nil {
		return nil, err
	}
	res := &ExecResult{
		OK:         out.ExitCode == 0,
		ExitCode:   int32(out.ExitCode),
		Stdout:     out.Stdout,
		Stderr:     out.Stderr,
		DurationMS: time.Since(begin).Milliseconds(),
	}
	if opts.Check && !res.OK {
		return res, &CommandError{Result: res}
	}
	return res, nil
}

// RunShell runs a shell command (bash -lc <command>) and waits for it to exit.
func (e *AgentExec) RunShell(ctx context.Context, command string, opts *ExecOptions) (*ExecResult, error) {
	if strings.TrimSpace(command) == "" {
		return nil, errors.New("sandbox: command must not be empty")
	}
	return e.Run(ctx, []string{"bash", "-lc", command}, opts)
}

func noOption(name string) error {
	return unsupported(`an agent sandbox (kind "session") has no box.Exec option %s: the harness exec does not take it, see box.Agent.Exec`, name)
}

// Start is not supported on an agent sandbox: the harness exec has no stdin,
// terminal or streaming.
func (e *AgentExec) Start(ctx context.Context, argv []string, opts *ExecStartOptions) (*ExecSession, error) {
	return nil, refused("Exec.Start", "box.Agent.Exec")
}

// Stream is not supported on an agent sandbox: the harness exec does not stream.
func (e *AgentExec) Stream(ctx context.Context, argv []string, opts *ExecOptions) (*ExecStream, error) {
	return nil, refused("Exec.Stream", "box.Agent.Exec")
}
