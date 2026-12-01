package sandbox_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/digitalocean/godo/sandbox"
)

type fakeShellIO struct {
	stdin    *io.PipeReader
	stdinW   *io.PipeWriter
	stdout   bytes.Buffer
	stdoutMu sync.Mutex
	rows     int
	cols     int
	resize   chan struct{}
}

func newFakeShellIO() *fakeShellIO {
	r, w := io.Pipe()
	return &fakeShellIO{
		stdin:  r,
		stdinW: w,
		rows:   24,
		cols:   80,
		resize: make(chan struct{}, 1),
	}
}

func (f *fakeShellIO) IsTerminal() bool { return true }
func (f *fakeShellIO) MakeRaw() (func() error, error) {
	return func() error { return nil }, nil
}
func (f *fakeShellIO) Size() (int, int, error) { return f.rows, f.cols, nil }
func (f *fakeShellIO) Stdin() io.Reader        { return f.stdin }
func (f *fakeShellIO) Stdout() io.Writer {
	return writerFunc(func(p []byte) (int, error) {
		f.stdoutMu.Lock()
		defer f.stdoutMu.Unlock()
		return f.stdout.Write(p)
	})
}
func (f *fakeShellIO) NotifyResize() (<-chan struct{}, func()) {
	return f.resize, func() {}
}
func (f *fakeShellIO) out() string {
	f.stdoutMu.Lock()
	defer f.stdoutMu.Unlock()
	return f.stdout.String()
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func TestShellRequiresTTY(t *testing.T) {
	_, sb := sandboxWithCommands(t)
	err := sb.Shell(context.Background(), nil)
	if err == nil || !strings.Contains(err.Error(), "TTY") {
		t.Fatalf("Shell = %v, want TTY error", err)
	}
}

func TestShellAttachesPTYWritesStdinAndResizes(t *testing.T) {
	a, sb := sandboxWithCommands(t)

	releaseExit := make(chan struct{})
	var stdinN, resizeN int
	var mu sync.Mutex

	a.handlers[execPath] = func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Fatal("ResponseWriter is not a Flusher")
		}
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, ev(`{"started":{"exec_id":"ex-shell"}}`)+stdout([]byte("welcome\n")))
		flusher.Flush()
		select {
		case <-releaseExit:
		case <-r.Context().Done():
			return
		}
		fmt.Fprint(w, execExit(0, "10"))
		flusher.Flush()
	}
	a.handlers["POST /v2/sandboxes/sb-1/exec/ex-shell/stdin"] = func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		stdinN++
		mu.Unlock()
		fmt.Fprint(w, `{"offset":"5"}`)
	}
	a.handlers["POST /v2/sandboxes/sb-1/exec/ex-shell/resize"] = func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		resizeN++
		mu.Unlock()
		fmt.Fprint(w, `{}`)
	}

	local := newFakeShellIO()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- sandbox.ShellForTest(sb, ctx, &sandbox.ShellOptions{Cwd: "/workspace"}, local)
	}()

	// Wait until stdout shows the welcome banner from the PTY stream.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(local.out(), "welcome\n") {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !strings.Contains(local.out(), "welcome\n") {
		t.Fatal("timed out waiting for PTY stdout")
	}

	if _, err := local.stdinW.Write([]byte("pwd\n")); err != nil {
		t.Fatal(err)
	}
	local.rows, local.cols = 40, 120
	local.resize <- struct{}{}

	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		ok := stdinN > 0 && resizeN > 0
		mu.Unlock()
		if ok {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	mu.Lock()
	gotStdin, gotResize := stdinN, resizeN
	mu.Unlock()
	if gotStdin == 0 || gotResize == 0 {
		t.Fatalf("stdin=%d resize=%d calls=%v", gotStdin, gotResize, a.calls)
	}

	close(releaseExit)
	_ = local.stdinW.Close()

	if err := <-done; err != nil {
		t.Fatalf("ShellForTest: %v", err)
	}

	var startBody, resizeBody map[string]interface{}
	for i, call := range a.calls {
		switch call {
		case execPath:
			startBody = a.bodies[i]
		case "POST /v2/sandboxes/sb-1/exec/ex-shell/resize":
			resizeBody = a.bodies[i]
		}
	}
	pty, _ := startBody["pty"].(map[string]interface{})
	if startBody["workdir"] != "/workspace" || pty == nil || pty["rows"] != float64(24) || pty["cols"] != float64(80) {
		t.Errorf("start body = %+v", startBody)
	}
	if resizeBody["rows"] != float64(40) || resizeBody["cols"] != float64(120) {
		t.Errorf("resize body = %+v", resizeBody)
	}
}
