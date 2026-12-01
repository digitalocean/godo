package sandbox

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
)

// codeInterpreterDone marks the end of one Run() snippet on stdout.
const codeInterpreterDone = "__DO_SBX_CODE_DONE__"

// codeInterpreterBootstrap is a tiny Python worker that keeps a globals dict
// across snippets. Lifetime matches the exec stream: disconnect drops state.
const codeInterpreterBootstrap = `
import sys, traceback
G = {}
DONE = "` + codeInterpreterDone + `"
while True:
    header = sys.stdin.readline()
    if not header:
        break
    header = header.strip()
    if not header:
        continue
    try:
        n = int(header)
    except ValueError:
        sys.stderr.write("invalid length header\n")
        sys.stderr.flush()
        sys.stdout.write(DONE + "\n")
        sys.stdout.flush()
        continue
    code = sys.stdin.read(n)
    try:
        exec(compile(code, "<sandbox>", "exec"), G, G)
    except SystemExit:
        raise
    except BaseException:
        traceback.print_exc(file=sys.stderr)
        sys.stderr.flush()
    sys.stdout.write(DONE + "\n")
    sys.stdout.flush()
`

// CodeInterpreter runs Python snippets in one long-lived guest process so
// variables persist across Run calls. State lasts only while this client keeps
// the exec stream open: disconnect, Close, sandbox pause/delete, or the data
// plane stream timeout drops the interpreter. This is an MVP; a durable
// reconnectable code session is a follow-up.
type CodeInterpreter struct {
	mu   sync.Mutex
	exec *Exec
	sess *ExecSession

	events <-chan codeEvent
	cancel context.CancelFunc
	closed bool
}

type codeEvent struct {
	stdout string
	stderr string
	err    error
	exit   bool
}

// CodeResult is the outcome of one CodeInterpreter.Run.
type CodeResult struct {
	Stdout string
	Stderr string
}

// CodeInterpreter returns a Python interpreter bound to this sandbox. Call
// Close when finished. The first Run starts the guest process.
func (s *Sandbox) CodeInterpreter() *CodeInterpreter {
	return &CodeInterpreter{exec: s.Exec}
}

// Run executes a Python snippet in the shared interpreter. Successive calls
// share globals (for example x = 5 then print(x * 2)). A nil or blank code
// returns an error. Concurrent Run calls on the same interpreter are
// serialized.
func (ci *CodeInterpreter) Run(ctx context.Context, code string) (*CodeResult, error) {
	if strings.TrimSpace(code) == "" {
		return nil, errors.New("sandbox: code must not be empty")
	}
	ci.mu.Lock()
	defer ci.mu.Unlock()
	if ci.closed {
		return nil, errors.New("sandbox: code interpreter is closed")
	}
	if err := ci.ensureStarted(); err != nil {
		return nil, err
	}

	payload := fmt.Sprintf("%d\n%s", len(code), code)
	if err := ci.sess.WriteStdin(ctx, []byte(payload), false); err != nil {
		return nil, err
	}

	var stdout, stderr strings.Builder
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case ev, ok := <-ci.events:
			if !ok {
				return nil, errors.New("sandbox: code interpreter stream ended")
			}
			if ev.err != nil {
				return nil, ev.err
			}
			if ev.exit {
				ci.closed = true
				return nil, errors.New("sandbox: code interpreter process exited")
			}
			if ev.stdout != "" {
				stdout.WriteString(ev.stdout)
			}
			if ev.stderr != "" {
				stderr.WriteString(ev.stderr)
			}
			if idx := strings.Index(stdout.String(), codeInterpreterDone); idx >= 0 {
				out := stdout.String()[:idx]
				// Drop the marker line (and a trailing newline if present).
				rest := stdout.String()[idx+len(codeInterpreterDone):]
				rest = strings.TrimPrefix(rest, "\n")
				if rest != "" {
					// Unexpected trailing output stays with this result.
					out += rest
				}
				return &CodeResult{Stdout: out, Stderr: stderr.String()}, nil
			}
		}
	}
}

// Close stops the interpreter process and releases the stream.
func (ci *CodeInterpreter) Close() error {
	ci.mu.Lock()
	defer ci.mu.Unlock()
	ci.closed = true
	if ci.cancel != nil {
		ci.cancel()
	}
	if ci.sess != nil {
		return ci.sess.Close()
	}
	return nil
}

func (ci *CodeInterpreter) ensureStarted() error {
	if ci.sess != nil {
		return nil
	}
	runCtx, cancel := context.WithCancel(context.Background())
	keep := true
	sess, err := ci.exec.Start(runCtx, []string{"python3", "-u", "-c", codeInterpreterBootstrap}, &ExecStartOptions{
		KeepStdinOpen: &keep,
	})
	if err != nil {
		cancel()
		return err
	}
	ci.sess = sess
	ci.cancel = cancel

	ch := make(chan codeEvent, 16)
	ci.events = ch
	go func() {
		defer close(ch)
		outDec, errDec := &textDecoder{}, &textDecoder{}
		for ev, err := range sess.Events(runCtx) {
			if err != nil {
				if runCtx.Err() != nil {
					return
				}
				select {
				case ch <- codeEvent{err: err}:
				case <-runCtx.Done():
				}
				return
			}
			switch ev.Type {
			case EventStdout:
				if text := outDec.decode(ev.Data); text != "" {
					select {
					case ch <- codeEvent{stdout: text}:
					case <-runCtx.Done():
						return
					}
				}
			case EventStderr:
				if text := errDec.decode(ev.Data); text != "" {
					select {
					case ch <- codeEvent{stderr: text}:
					case <-runCtx.Done():
						return
					}
				}
			case EventExit:
				if text := outDec.flush(); text != "" {
					select {
					case ch <- codeEvent{stdout: text}:
					case <-runCtx.Done():
						return
					}
				}
				if text := errDec.flush(); text != "" {
					select {
					case ch <- codeEvent{stderr: text}:
					case <-runCtx.Done():
						return
					}
				}
				select {
				case ch <- codeEvent{exit: true}:
				case <-runCtx.Done():
				}
				return
			}
		}
	}()
	return nil
}
