package godo

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"testing"
	"time"
)

func TestSandboxes_StartExec(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes/sb-1/exec", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Errorf("Accept = %q", got)
		}
		var got map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&got)
		want := map[string]interface{}{
			"argv":            []interface{}{"bash", "-lc", "echo hello"},
			"workdir":         "/workspace",
			"env_vars":        map[string]interface{}{"A": "1"},
			"timeout_seconds": "30",
			"keep_stdin_open": true,
			"stdin":           b64("hi\n"),
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("request body = %+v, expected %+v", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		// One envelope split without a newline, a keepalive, and an exit
		// without exit_code (protobuf JSON omits zero).
		fmt.Fprint(w, `{"result":{"started":{"exec_id":"ex-1"}}}`+
			`{"result":{"keepalive":{}}}`+"\n"+
			fmt.Sprintf(`{"result":{"stdout":%q}}`, b64("hello\n"))+"\n"+
			fmt.Sprintf(`{"result":{"stderr":%q}}`, b64("oops\n"))+"\n"+
			`{"result":{"exit":{"duration_ms":"39"}}}`+"\n")
	})

	stream, _, err := client.Sandboxes.StartExec(ctx, "sb-1", &SandboxExecStartRequest{
		Argv: []string{"bash", "-lc", "echo hello"}, Workdir: "/workspace", EnvVars: map[string]string{"A": "1"},
		TimeoutSeconds: 30, KeepStdinOpen: true, Stdin: []byte("hi\n"),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()

	var kinds []string
	for {
		ev, err := stream.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case ev.Started != nil:
			kinds = append(kinds, "started:"+ev.Started.ExecID)
		case ev.Keepalive != nil:
			kinds = append(kinds, "keepalive")
		case ev.Stdout != nil:
			kinds = append(kinds, "stdout:"+string(ev.Stdout))
		case ev.Stderr != nil:
			kinds = append(kinds, "stderr:"+string(ev.Stderr))
		case ev.Exit != nil:
			kinds = append(kinds, fmt.Sprintf("exit:%d:%d", ev.Exit.ExitCode, ev.Exit.DurationMS))
		}
	}
	want := []string{"started:ex-1", "keepalive", "stdout:hello\n", "stderr:oops\n", "exit:0:39"}
	if !reflect.DeepEqual(kinds, want) {
		t.Errorf("events = %v, expected %v", kinds, want)
	}
}

func TestSandboxes_StartExec_ptyAndValidation(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes/sb-1/exec", func(w http.ResponseWriter, r *http.Request) {
		var got map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&got)
		want := map[string]interface{}{"pty": map[string]interface{}{"rows": float64(40), "cols": float64(120), "term": "xterm"}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("request body = %+v, expected %+v", got, want)
		}
		fmt.Fprint(w, `{"result":{"started":{"exec_id":"ex-1"}}}`+"\n")
	})
	stream, _, err := client.Sandboxes.StartExec(ctx, "sb-1", &SandboxExecStartRequest{PTY: &SandboxExecPTY{Rows: 40, Cols: 120, Term: "xterm"}})
	if err != nil {
		t.Fatal(err)
	}
	stream.Close()

	if _, _, err := client.Sandboxes.StartExec(ctx, "sb-1", &SandboxExecStartRequest{}); err == nil {
		t.Error("an empty argv without pty returned no error")
	}
	if _, _, err := client.Sandboxes.StartExec(ctx, "", &SandboxExecStartRequest{Argv: []string{"ls"}}); err == nil {
		t.Error("an empty sandbox id returned no error")
	}
}

func TestSandboxes_StartExec_errors(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes/sb-1/exec", func(w http.ResponseWriter, r *http.Request) {
		var got map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&got)
		if got["pty"] != nil {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"id":"bad_request","message":"this sandbox's template image does not support interactive stdin or PTY exec; create a new sandbox","request_id":"req-1"}`)
			return
		}
		fmt.Fprint(w, fmt.Sprintf(`{"result":{"stdout":%q}}`, b64("a"))+"\n"+`{"error":{"http_code":500,"message":"gateway failed"}}`+"\n")
	})

	_, _, err := client.Sandboxes.StartExec(ctx, "sb-1", &SandboxExecStartRequest{PTY: &SandboxExecPTY{}})
	if apiErr, ok := err.(*ErrorResponse); !ok || apiErr.Response.StatusCode != http.StatusBadRequest || apiErr.RequestID != "req-1" {
		t.Errorf("StartExec returned %#v, expected a 400 ErrorResponse", err)
	}

	stream, _, err := client.Sandboxes.StartExec(ctx, "sb-1", &SandboxExecStartRequest{Argv: []string{"ls"}})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	if _, err := stream.Next(); err != nil {
		t.Fatal(err)
	}
	_, err = stream.Next()
	if se, ok := err.(*SandboxCommandStreamError); !ok || se.HTTPCode != 500 || se.Error() != "gateway failed" {
		t.Errorf("Next returned %#v, expected the stream error", err)
	}
}

func TestSandboxes_WriteExecStdinAndResize(t *testing.T) {
	setup()
	defer teardown()

	var bodies []map[string]interface{}
	mux.HandleFunc("/v2/sandboxes/sb-1/exec/ex-1/stdin", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		var got map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&got)
		bodies = append(bodies, got)
		fmt.Fprint(w, `{"offset":"3"}`)
	})
	mux.HandleFunc("/v2/sandboxes/sb-1/exec/ex-1/resize", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		var got map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&got)
		bodies = append(bodies, got)
		fmt.Fprint(w, `{}`)
	})

	off, _, err := client.Sandboxes.WriteExecStdin(ctx, "sb-1", "ex-1", &SandboxExecStdinRequest{Data: []byte("hi\n")})
	if err != nil || off != 3 {
		t.Fatalf("WriteExecStdin returned %d, %v", off, err)
	}
	if _, _, err := client.Sandboxes.WriteExecStdin(ctx, "sb-1", "ex-1", &SandboxExecStdinRequest{Offset: 3, EOF: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Sandboxes.ResizeExec(ctx, "sb-1", "ex-1", 40, 120); err != nil {
		t.Fatal(err)
	}
	want := []map[string]interface{}{
		{"data": b64("hi\n"), "offset": "0"},
		{"offset": "3", "eof": true},
		{"rows": float64(40), "cols": float64(120)},
	}
	if !reflect.DeepEqual(bodies, want) {
		t.Errorf("bodies = %+v, expected %+v", bodies, want)
	}
	if _, _, err := client.Sandboxes.WriteExecStdin(ctx, "sb-1", "", &SandboxExecStdinRequest{}); err == nil {
		t.Error("an empty exec id returned no error")
	}
	if _, err := client.Sandboxes.ResizeExec(ctx, "sb-1", "", 1, 1); err == nil {
		t.Error("an empty exec id returned no error")
	}
}

func TestSandboxes_StartExec_timeoutWhenNoResponse(t *testing.T) {
	setup()
	defer teardown()
	prev := sandboxExecGrace
	sandboxExecGrace = 50 * time.Millisecond
	defer func() { sandboxExecGrace = prev }()

	// The API accepts the request and never answers, as a stuck gateway does.
	release := make(chan struct{})
	defer close(release)
	mux.HandleFunc("/v2/sandboxes/sb-1/exec", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})

	start := time.Now()
	_, _, err := client.Sandboxes.StartExec(ctx, "sb-1", &SandboxExecStartRequest{Argv: []string{"sleep", "30"}, TimeoutSeconds: 1})
	var te *SandboxExecTimeoutError
	if !errors.As(err, &te) || te.TimeoutSeconds != 1 {
		t.Fatalf("err = %v, want *SandboxExecTimeoutError", err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("gave up after %v, want about 1 s", d)
	}
}

func TestSandboxes_StartExec_timeoutWhenStreamGoesQuiet(t *testing.T) {
	setup()
	defer teardown()
	prev := sandboxExecGrace
	sandboxExecGrace = 50 * time.Millisecond
	defer func() { sandboxExecGrace = prev }()

	mux.HandleFunc("/v2/sandboxes/sb-1/exec", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"result":{"stdout":"`+b64("hi")+`"}}`+"\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})

	stream, _, err := client.Sandboxes.StartExec(ctx, "sb-1", &SandboxExecStartRequest{Argv: []string{"x"}, TimeoutSeconds: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	if ev, err := stream.Next(); err != nil || string(ev.Stdout) != "hi" {
		t.Fatalf("first event = %v, %v", ev, err)
	}
	var te *SandboxExecTimeoutError
	if _, err := stream.Next(); !errors.As(err, &te) {
		t.Fatalf("err = %v, want *SandboxExecTimeoutError", err)
	}
}

func TestSandboxes_StartExec_noTimeoutNoDeadline(t *testing.T) {
	setup()
	defer teardown()
	mux.HandleFunc("/v2/sandboxes/sb-1/exec", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"result":{"exit":{"exit_code":0}}}`+"\n")
	})
	stream, _, err := client.Sandboxes.StartExec(ctx, "sb-1", &SandboxExecStartRequest{Argv: []string{"x"}})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	if stream.wd != nil {
		t.Error("an exec without a timeout must have no watchdog")
	}
}

func TestSandboxes_StartExec_background(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes/sb-1/exec", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		var got map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&got)
		want := map[string]interface{}{
			"argv":       []interface{}{"bash", "-lc", "make test"},
			"background": true,
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("request body = %+v, expected %+v", got, want)
		}
		fmt.Fprint(w, `{"result":{"started":{"exec_id":"ex-bg"}}}`+"\n"+
			fmt.Sprintf(`{"result":{"stdout":%q}}`, b64("ok\n"))+"\n")
	})

	stream, _, err := client.Sandboxes.StartExec(ctx, "sb-1", &SandboxExecStartRequest{
		Argv: []string{"bash", "-lc", "make test"}, Background: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	ev, err := stream.Next()
	if err != nil || ev.Started == nil || ev.Started.ExecID != "ex-bg" {
		t.Fatalf("started = %#v, %v", ev, err)
	}
}

func TestSandboxes_GetListKillStreamExec(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes/sb-1/exec", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		fmt.Fprint(w, `{"execs":[{"exec_id":"ex-1","state":"running","background":true,"argv":["make","test"]}]}`)
	})
	mux.HandleFunc("/v2/sandboxes/sb-1/exec/ex-1", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		fmt.Fprint(w, `{"exec_id":"ex-1","state":"exited","exit_code":3,"timed_out":false,"background":true}`)
	})
	mux.HandleFunc("/v2/sandboxes/sb-1/exec/ex-1/stream", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		fmt.Fprint(w, `{"result":{"truncated":{"dropped_bytes":"10"}}}`+"\n"+
			fmt.Sprintf(`{"result":{"stdout":%q}}`, b64("tail\n"))+"\n"+
			`{"result":{"exit":{"exit_code":3,"timed_out":true}}}`+"\n")
	})
	mux.HandleFunc("/v2/sandboxes/sb-1/exec/ex-1/kill", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		fmt.Fprint(w, `{}`)
	})

	list, _, err := client.Sandboxes.ListExecs(ctx, "sb-1")
	if err != nil || len(list.Execs) != 1 || !list.Execs[0].Background {
		t.Fatalf("ListExecs = %#v, %v", list, err)
	}
	got, _, err := client.Sandboxes.GetExec(ctx, "sb-1", "ex-1")
	if err != nil || got.State != SandboxExecStateExited || got.ExitCode == nil || *got.ExitCode != 3 {
		t.Fatalf("GetExec = %#v, %v", got, err)
	}
	stream, _, err := client.Sandboxes.StreamExec(ctx, "sb-1", "ex-1")
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	ev, err := stream.Next()
	if err != nil || ev.Truncated == nil || ev.Truncated.DroppedBytes != 10 {
		t.Fatalf("truncated = %#v, %v", ev, err)
	}
	ev, err = stream.Next()
	if err != nil || string(ev.Stdout) != "tail\n" {
		t.Fatalf("stdout = %#v, %v", ev, err)
	}
	ev, err = stream.Next()
	if err != nil || ev.Exit == nil || !ev.Exit.TimedOut || ev.Exit.ExitCode != 3 {
		t.Fatalf("exit = %#v, %v", ev, err)
	}
	if _, err := client.Sandboxes.KillExec(ctx, "sb-1", "ex-1"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := client.Sandboxes.GetExec(ctx, "sb-1", ""); err == nil {
		t.Error("empty exec id returned no error")
	}
}
