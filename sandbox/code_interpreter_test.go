package sandbox_test

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCodeInterpreterRejectsBlankCode(t *testing.T) {
	_, sb := sandboxWithCommands(t)
	ci := sb.CodeInterpreter()
	defer ci.Close()
	if _, err := ci.Run(context.Background(), "  "); err == nil {
		t.Fatal("blank code returned no error")
	}
}

func TestCodeInterpreterPersistsStateAcrossRuns(t *testing.T) {
	a, sb := sandboxWithCommands(t)

	var mu sync.Mutex
	stdinBodies := []map[string]interface{}{}
	releaseSecond := make(chan struct{})
	phase := 0

	a.handlers[execPath] = func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Fatal("ResponseWriter is not a Flusher")
		}
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, ev(`{"started":{"exec_id":"ex-code"}}`))
		flusher.Flush()

		// First snippet: no stdout besides the done marker.
		fmt.Fprint(w, stdout([]byte("__DO_SBX_CODE_DONE__\n")))
		flusher.Flush()

		<-releaseSecond
		fmt.Fprint(w, stdout([]byte("10\n__DO_SBX_CODE_DONE__\n")))
		flusher.Flush()
		fmt.Fprint(w, execExit(0, "20"))
		flusher.Flush()
	}
	a.handlers["POST /v2/sandboxes/sb-1/exec/ex-code/stdin"] = func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		body := a.bodies[len(a.bodies)-1]
		stdinBodies = append(stdinBodies, body)
		phase++
		fmt.Fprint(w, fmt.Sprintf(`{"offset":"%d"}`, phase*10))
	}

	ci := sb.CodeInterpreter()
	defer ci.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, err := ci.Run(ctx, "x = 5"); err != nil {
		t.Fatalf("first Run: %v", err)
	}
	close(releaseSecond)
	res, err := ci.Run(ctx, "print(x * 2)")
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if strings.TrimSpace(res.Stdout) != "10" {
		t.Fatalf("stdout = %q, want 10", res.Stdout)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(stdinBodies) < 2 {
		t.Fatalf("stdin writes = %d, want >= 2", len(stdinBodies))
	}
	first := decodeStdinData(t, stdinBodies[0])
	second := decodeStdinData(t, stdinBodies[1])
	if !strings.Contains(first, "x = 5") || !strings.HasPrefix(first, "5\n") {
		t.Errorf("first stdin = %q", first)
	}
	if !strings.Contains(second, "print(x * 2)") {
		t.Errorf("second stdin = %q", second)
	}

	start := findBody(a, execPath)
	if start["keep_stdin_open"] != true {
		t.Errorf("start body = %+v", start)
	}
	argv, _ := start["argv"].([]interface{})
	if len(argv) < 3 || argv[0] != "python3" || argv[1] != "-u" || argv[2] != "-c" {
		t.Errorf("argv = %v", argv)
	}
}

func TestCodeInterpreterClosed(t *testing.T) {
	_, sb := sandboxWithCommands(t)
	ci := sb.CodeInterpreter()
	_ = ci.Close()
	if _, err := ci.Run(context.Background(), "x = 1"); err == nil || !strings.Contains(err.Error(), "closed") {
		t.Fatalf("err = %v", err)
	}
}

func decodeStdinData(t *testing.T, body map[string]interface{}) string {
	t.Helper()
	encData, _ := body["data"].(string)
	if encData == "" {
		return ""
	}
	raw, err := base64.StdEncoding.DecodeString(encData)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func findBody(a *api, call string) map[string]interface{} {
	for i, c := range a.calls {
		if c == call {
			return a.bodies[i]
		}
	}
	return nil
}
