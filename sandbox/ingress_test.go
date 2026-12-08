package sandbox_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

func TestCreateIngressPorts(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["POST /v2/sandboxes"] = reply(201, `{"sandbox":`+raw("sb-1", godo.SandboxStateRunning)+`}`)
	ctx := context.Background()

	if _, err := c.Create(ctx, &sandbox.CreateParams{IngressPorts: []int64{8080, 3000}}); err != nil {
		t.Fatal(err)
	}
	ports, ok := a.bodies[0]["ingress_ports"].([]interface{})
	if !ok || len(ports) != 2 || ports[0] != float64(8080) || ports[1] != float64(3000) {
		t.Errorf("ingress_ports = %#v", a.bodies[0]["ingress_ports"])
	}

	if _, err := c.Create(ctx, &sandbox.CreateParams{IngressPorts: []int64{8080, 8080}}); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("duplicate ports: %v", err)
	}
	if _, err := c.Create(ctx, &sandbox.CreateParams{IngressPorts: []int64{4317}}); err == nil || !strings.Contains(err.Error(), "reserved") {
		t.Fatalf("platform port: %v", err)
	}
	if _, err := c.Create(ctx, &sandbox.CreateParams{IngressPorts: []int64{8080, 3000, 9000, 8000, 9090, 8642}}); err == nil || !strings.Contains(err.Error(), "at most") {
		t.Fatalf("too many ports: %v", err)
	}
}

func TestGetPreviewURLAndWait(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["POST /v2/sandboxes"] = reply(201, `{"sandbox":`+raw("sb-1", godo.SandboxStateRunning)+`}`)
	n := 0
	a.handlers["GET /v2/sandboxes/sb-1/ingress"] = func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("port"); got != "8080" {
			t.Errorf("port = %q", got)
		}
		state := "INGRESS_URL_STATE_PENDING"
		n++
		if n >= 2 {
			state = "INGRESS_URL_STATE_READY"
		}
		fmt.Fprintf(w, `{
			"ingress_url": {
				"ingress_url_id": "iu-1",
				"sandbox_id": "sb-1",
				"port": 8080,
				"url": "https://preview.example/sb-1",
				"state": %q,
				"created_at": "2026-12-07T12:00:00Z"
			}
		}`, state)
	}

	ctx := context.Background()
	sb, err := c.Create(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := sb.GetPreviewURL(ctx, 8080)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Ready() || preview.URL() != "https://preview.example/sb-1" || preview.Port() != 8080 {
		t.Fatalf("unexpected preview %+v", preview.Info)
	}
	if err := preview.WaitUntilReady(ctx, &sandbox.WaitOptions{Timeout: 5 * time.Second, PollInterval: 5 * time.Millisecond}); err != nil {
		t.Fatal(err)
	}
	if !preview.Ready() || preview.State() != godo.SandboxIngressURLStateReady {
		t.Fatalf("not ready: %+v", preview.Info)
	}

	byID, err := c.GetPreviewURL(ctx, "sb-1", 8080)
	if err != nil || byID.ID() != "iu-1" {
		t.Fatalf("GetPreviewURL by id: %+v, %v", byID, err)
	}
}

func TestGetPreviewURLValidation(t *testing.T) {
	_, c := newAPI(t)
	ctx := context.Background()
	if _, err := c.GetPreviewURL(ctx, "", 8080); err == nil {
		t.Fatal("empty id")
	}
	if _, err := c.GetPreviewURL(ctx, "sb-1", 80); err == nil || !strings.Contains(err.Error(), "between") {
		t.Fatalf("low port: %v", err)
	}
	if _, err := c.GetPreviewURL(ctx, "sb-1", 4317); err == nil || !strings.Contains(err.Error(), "reserved") {
		t.Fatalf("platform port: %v", err)
	}
}

func TestPreviewURLWaitTimeout(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["GET /v2/sandboxes/sb-1/ingress"] = reply(200, `{
		"ingress_url": {
			"ingress_url_id": "iu-1",
			"sandbox_id": "sb-1",
			"port": 8080,
			"url": "https://preview.example/sb-1",
			"state": "INGRESS_URL_STATE_PENDING",
			"created_at": "2026-12-07T12:00:00Z"
		}
	}`)
	preview, err := c.GetPreviewURL(context.Background(), "sb-1", 8080)
	if err != nil {
		t.Fatal(err)
	}
	err = preview.WaitUntilReady(context.Background(), &sandbox.WaitOptions{
		Timeout: 40 * time.Millisecond, PollInterval: 10 * time.Millisecond,
	})
	if err == nil || !strings.Contains(err.Error(), "not ready in time") {
		t.Fatalf("timeout: %v", err)
	}
}
