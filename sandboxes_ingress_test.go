package godo

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"testing"
	"time"
)

func TestSandboxes_GetIngress(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes/sb-1/ingress", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		if got := r.URL.Query().Get("port"); got != "8080" {
			t.Errorf("port = %q, want 8080", got)
		}
		fmt.Fprint(w, `{
			"ingress_url": {
				"ingress_url_id": "iu-1",
				"sandbox_id": "sb-1",
				"port": 8080,
				"url": "https://preview.example/sb-1",
				"state": "INGRESS_URL_STATE_READY",
				"created_at": "2026-12-07T12:00:00Z"
			}
		}`)
	})

	got, _, err := client.Sandboxes.GetIngress(ctx, "sb-1", 8080)
	if err != nil {
		t.Fatalf("Sandboxes.GetIngress returned error: %v", err)
	}
	want := &SandboxIngressURL{
		ID:        "iu-1",
		SandboxID: "sb-1",
		Port:      8080,
		URL:       "https://preview.example/sb-1",
		State:     SandboxIngressURLStateReady,
		CreatedAt: Timestamp{time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Sandboxes.GetIngress returned %+v, expected %+v", got, want)
	}
}

func TestSandboxes_GetIngress_validation(t *testing.T) {
	setup()
	defer teardown()

	if _, _, err := client.Sandboxes.GetIngress(ctx, "", 8080); err == nil {
		t.Error("GetIngress with empty id returned no error")
	}
	if _, _, err := client.Sandboxes.GetIngress(ctx, "sb-1", 80); err == nil {
		t.Error("GetIngress with port 80 returned no error")
	}
}

func TestSandboxes_Create_ingressPorts(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		var got map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode: %v", err)
		}
		ports, ok := got["ingress_ports"].([]interface{})
		if !ok || len(ports) != 2 || ports[0] != float64(8080) || ports[1] != float64(3000) {
			t.Errorf("ingress_ports = %#v", got["ingress_ports"])
		}
		fmt.Fprintf(w, `{"sandbox":%s}`, sandboxJSON)
	})

	if _, _, err := client.Sandboxes.Create(ctx, &SandboxCreateRequest{
		Template:     "coding-base",
		SizeSlug:     "mars-2vcpu-4gb",
		IngressPorts: []int64{8080, 3000},
	}); err != nil {
		t.Fatalf("Sandboxes.Create returned error: %v", err)
	}
}
