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
	notTTY   bool
	rawErr   error
	stdin    *io.PipeReader
	stdinW   *io.PipeWriter
	mu       sync.Mutex
	stdout   bytes.Buffer
	rows     int
	cols     int
	resize   chan struct{}
	restored bool
}

func newFakeShellIO() *fakeShellIO {
	r, w := io.Pipe()
	return &fakeShellIO{stdin: r, stdinW: w, rows: 24, cols: 80, resize: make(chan struct{}, 1)}
}

func (f *fakeShellIO) IsTerminal() bool { return !f.notTTY }
func (f *fakeShellIO) MakeRaw() (func() error, error) {
	if f.rawErr != nil {
		return nil, f.rawErr
	}
	return func() error {
		f.mu.Lock()
		f.restored = true
		f.mu.Unlock()
		return nil
	}, nil
}
func (f *fakeShellIO) Size() (int, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.rows, f.cols, nil
}
func (f *fakeShellIO) Stdin() io.Reader { return f.stdin }
func (f *fakeShellIO) Stdout() io.Writer {
	return writerFunc(func(p []byte) (int, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.stdout.Write(p)
	})
}
func (f *fakeShellIO) NotifyResize() (<-chan struct{}, func()) { return f.resize, func() {} }
func (f *fakeShellIO) out() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stdout.String()
}
func (f *fakeShellIO) wasRestored() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.restored
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestShellRequiresTTY(t *testing.T) {
	_, sb := sandboxWithCommands(t)
	local := newFakeShellIO()
	local.notTTY = true
	_, err := sandbox.ShellForTest(sb, context.Background(), nil, local)
	want := "sandbox: shell requires a local TTY (run from a terminal, not a pipe)"
	if err == nil || err.Error() != want {
		t.Fatalf("Shell = %v, want %q", err, want)
	}
}

func TestShellRestoresTerminalOnError(t *testing.T) {
	a, sb := sandboxWithCommands(t)
	a.handlers[execPath] = func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, ev(`{"started":{"exec_id":"ex-shell"}}`)+stdout([]byte("hi")))
		// The stream ends with no exit event: an error.
	}
	local := newFakeShellIO()
	_, err := sandbox.ShellForTest(sb, context.Background(), nil, local)
	if err == nil {
		t.Fatal("Shell = nil error, want a stream error")
	}
	if !local.wasRestored() {
		t.Error("terminal was not restored")
	}
}

func TestShellAttachesPTYForwardsInputAndResizeAndReturnsExitCode(t *testing.T) {
	a, sb := sandboxWithCommands(t)

	releaseExit := make(chan struct{})
	var mu sync.Mutex
	var resizeBody map[string]interface{}
	var gotStdin, gotResize bool

	a.handlers[execPath] = func(w http.ResponseWriter, r *http.Request) {
		flusher := w.(http.Flusher)
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, ev(`{"started":{"exec_id":"ex-shell"}}`)+stdout([]byte("welcome\r\n")))
		flusher.Flush()
		select {
		case <-releaseExit:
		case <-r.Context().Done():
			return
		}
		fmt.Fprint(w, execExit(7, "10"))
		flusher.Flush()
	}
	a.handlers["POST /v2/sandboxes/sb-1/exec/ex-shell/stdin"] = func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotStdin = true
		mu.Unlock()
		fmt.Fprint(w, `{"offset":"4"}`)
	}
	a.handlers["POST /v2/sandboxes/sb-1/exec/ex-shell/resize"] = func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotResize = true
		mu.Unlock()
		fmt.Fprint(w, `{}`)
	}

	local := newFakeShellIO()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	type result struct {
		code int
		err  error
	}
	done := make(chan result, 1)
	go func() {
		code, err := sandbox.ShellForTest(sb, ctx, &sandbox.ShellOptions{Cwd: "/workspace"}, local)
		done <- result{code, err}
	}()

	waitFor(t, "guest output", func() bool { return strings.Contains(local.out(), "welcome\r\n") })

	if _, err := local.stdinW.Write([]byte("pwd\n")); err != nil {
		t.Fatal(err)
	}
	local.mu.Lock()
	local.rows, local.cols = 40, 120
	local.mu.Unlock()
	local.resize <- struct{}{}
	waitFor(t, "stdin and resize", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return gotStdin && gotResize
	})

	// The stdin reader stays blocked (the pipe is never written or closed), and
	// Shell must still return as soon as the guest exits.
	start := time.Now()
	close(releaseExit)
	var res result
	select {
	case res = <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Shell did not return after the remote exit")
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("Shell took %v to return after exit", d)
	}
	if res.err != nil || res.code != 7 {
		t.Fatalf("Shell = %d, %v; want 7, nil", res.code, res.err)
	}
	if !local.wasRestored() {
		t.Error("terminal was not restored")
	}
	_ = local.stdinW.Close()

	mu.Lock()
	defer mu.Unlock()
	var startBody map[string]interface{}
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
	if _, has := startBody["argv"]; has && len(startBody["argv"].([]interface{})) > 0 {
		t.Errorf("start body has argv: %+v", startBody)
	}
	if resizeBody["rows"] != float64(40) || resizeBody["cols"] != float64(120) {
		t.Errorf("resize body = %+v", resizeBody)
	}
}

func TestShellOptionsOverrideSizeAndTerm(t *testing.T) {
	a, sb := sandboxWithCommands(t)
	a.handlers[execPath] = reply(200, ev(`{"started":{"exec_id":"ex-shell"}}`)+execExit(0, "1"))
	local := newFakeShellIO()
	code, err := sandbox.ShellForTest(sb, context.Background(),
		&sandbox.ShellOptions{Rows: 30, Cols: 100, Term: "vt100"}, local)
	if err != nil || code != 0 {
		t.Fatalf("Shell = %d, %v", code, err)
	}
	pty, _ := a.bodies[len(a.bodies)-1]["pty"].(map[string]interface{})
	if pty["rows"] != float64(30) || pty["cols"] != float64(100) || pty["term"] != "vt100" {
		t.Errorf("pty = %+v", pty)
	}
}
