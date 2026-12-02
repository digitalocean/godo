package sandbox

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"golang.org/x/term"
)

// ShellOptions are the options for Sandbox.Shell and Exec.Shell. Every field is
// optional.
type ShellOptions struct {
	// Argv is the command to run. Nil or empty starts the guest's default shell.
	Argv []string
	// Cwd is the working directory.
	Cwd string
	// EnvVars are environment variables for the process.
	EnvVars map[string]string
	// TimeoutSeconds bounds the shell. Zero means the service default.
	TimeoutSeconds int64
}

// Shell attaches the local terminal to a PTY in the sandbox and blocks until
// the remote process exits or ctx ends. Stdin must be a TTY. An empty Argv
// starts the guest's default shell.
func (s *Sandbox) Shell(ctx context.Context, opts *ShellOptions) error {
	return s.Exec.Shell(ctx, opts)
}

// Shell attaches the local terminal to a PTY in the sandbox and blocks until
// the remote process exits or ctx ends. Stdin must be a TTY.
func (e *Exec) Shell(ctx context.Context, opts *ShellOptions) error {
	return e.shellWith(ctx, opts, localShellIO{})
}

// shellIO is the local side of an interactive shell. Tests inject a fake.
type shellIO interface {
	IsTerminal() bool
	MakeRaw() (restore func() error, err error)
	Size() (rows, cols int, err error)
	Stdin() io.Reader
	Stdout() io.Writer
	NotifyResize() (<-chan struct{}, func())
}

type localShellIO struct{}

func (localShellIO) IsTerminal() bool {
	return term.IsTerminal(int(os.Stdin.Fd()))
}

func (localShellIO) MakeRaw() (func() error, error) {
	fd := int(os.Stdin.Fd())
	state, err := term.MakeRaw(fd)
	if err != nil {
		return nil, err
	}
	return func() error { return term.Restore(fd, state) }, nil
}

func (localShellIO) Size() (int, int, error) {
	cols, rows, err := term.GetSize(int(os.Stdin.Fd()))
	return rows, cols, err
}

func (localShellIO) Stdin() io.Reader  { return os.Stdin }
func (localShellIO) Stdout() io.Writer { return os.Stdout }

func (localShellIO) NotifyResize() (<-chan struct{}, func()) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGWINCH)
	out := make(chan struct{}, 1)
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-ch:
				select {
				case out <- struct{}{}:
				default:
				}
			case <-done:
				return
			}
		}
	}()
	return out, func() {
		signal.Stop(ch)
		close(done)
	}
}

func (e *Exec) shellWith(ctx context.Context, opts *ShellOptions, local shellIO) error {
	if opts == nil {
		opts = &ShellOptions{}
	}
	if !local.IsTerminal() {
		return errors.New("sandbox: shell requires a local TTY (run from a terminal, not a pipe)")
	}

	rows, cols, err := local.Size()
	if err != nil || rows < 1 || cols < 1 {
		rows, cols = 24, 80
	}
	termName := os.Getenv("TERM")
	if termName == "" {
		termName = "xterm-256color"
	}

	sess, err := e.Start(ctx, opts.Argv, &ExecStartOptions{
		Cwd:            opts.Cwd,
		EnvVars:        opts.EnvVars,
		TimeoutSeconds: opts.TimeoutSeconds,
		PTY:            &PTYOptions{Rows: rows, Cols: cols, Term: termName},
	})
	if err != nil {
		return err
	}
	defer sess.Close()

	restore, err := local.MakeRaw()
	if err != nil {
		return fmt.Errorf("sandbox: put terminal in raw mode: %w", err)
	}
	defer func() { _ = restore() }()

	return attachShell(ctx, sess, local)
}

// attachShell wires a started PTY exec to local IO until the process exits.
func attachShell(ctx context.Context, sess *ExecSession, local shellIO) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	resizeCh, stopResize := local.NotifyResize()
	defer stopResize()

	var wg sync.WaitGroup
	errCh := make(chan error, 3)

	wg.Add(1)
	go func() {
		defer wg.Done()
		_, err := sess.Wait(ctx, &AttachOptions{
			OnStdout: func(text string) { _, _ = io.WriteString(local.Stdout(), text) },
			OnStderr: func(text string) { _, _ = io.WriteString(local.Stdout(), text) },
		})
		errCh <- err
		cancel()
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		buf := make([]byte, 32*1024)
		in := local.Stdin()
		for {
			if ctx.Err() != nil {
				return
			}
			n, err := in.Read(buf)
			if n > 0 {
				if werr := sess.WriteStdin(ctx, append([]byte(nil), buf[:n]...), false); werr != nil {
					if ctx.Err() != nil {
						return
					}
					errCh <- werr
					cancel()
					return
				}
			}
			if err == io.EOF {
				_ = sess.CloseStdin(ctx)
				return
			}
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				errCh <- err
				cancel()
				return
			}
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-ctx.Done():
				return
			case <-resizeCh:
				rows, cols, err := local.Size()
				if err != nil || rows < 1 || cols < 1 {
					continue
				}
				if err := sess.Resize(ctx, rows, cols); err != nil && ctx.Err() == nil {
					errCh <- err
					cancel()
					return
				}
			}
		}
	}()

	err := <-errCh
	cancel()
	wg.Wait()
	if err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}
