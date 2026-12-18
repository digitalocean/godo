package godo

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"testing"
	"time"
)

const sandboxJSON = `{"sandbox_id":"sb-1","template":"coding-base","state":"SANDBOX_STATE_RUNNING","size_slug":"mars-2vcpu-4gb","created_at":"2026-11-20T12:00:00Z"}`

func sandboxWant(state SandboxState) *Sandbox {
	return &Sandbox{
		ID:        "sb-1",
		Template:  "coding-base",
		State:     state,
		SizeSlug:  "mars-2vcpu-4gb",
		CreatedAt: Timestamp{time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)},
	}
}

func TestSandboxes_Create(t *testing.T) {
	setup()
	defer teardown()

	allow := false
	mux.HandleFunc("/v2/sandboxes", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		var got map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode: %v", err)
		}
		want := map[string]interface{}{
			"template":              "coding-base",
			"size_slug":             "mars-2vcpu-4gb",
			"allow_internet_access": false,
			"env_vars":              map[string]interface{}{"A": "1"},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("request body = %+v, expected %+v", got, want)
		}
		w.WriteHeader(http.StatusCreated)
		fmt.Fprintf(w, `{"sandbox":%s}`, sandboxJSON)
	})

	sb, _, err := client.Sandboxes.Create(ctx, &SandboxCreateRequest{
		Template:            "coding-base",
		SizeSlug:            "mars-2vcpu-4gb",
		AllowInternetAccess: &allow,
		EnvVars:             map[string]string{"A": "1"},
	})
	if err != nil {
		t.Fatalf("Sandboxes.Create returned error: %v", err)
	}
	if !reflect.DeepEqual(sb, sandboxWant(SandboxStateRunning)) {
		t.Errorf("Sandboxes.Create returned %+v, expected %+v", sb, sandboxWant(SandboxStateRunning))
	}
}

func TestSandboxes_Create_omitsUnsetOptions(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes", func(w http.ResponseWriter, r *http.Request) {
		var got map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&got)
		if _, ok := got["allow_internet_access"]; ok {
			t.Errorf("allow_internet_access was sent: %+v", got)
		}
		if _, ok := got["env_vars"]; ok {
			t.Errorf("env_vars was sent: %+v", got)
		}
		fmt.Fprintf(w, `{"sandbox":%s}`, sandboxJSON)
	})

	if _, _, err := client.Sandboxes.Create(ctx, &SandboxCreateRequest{Template: "t", SizeSlug: "s"}); err != nil {
		t.Fatalf("Sandboxes.Create returned error: %v", err)
	}
}

func TestSandboxes_Get(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes/sb-1", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		fmt.Fprintf(w, `{"sandbox":%s}`, sandboxJSON)
	})

	sb, _, err := client.Sandboxes.Get(ctx, "sb-1")
	if err != nil {
		t.Fatalf("Sandboxes.Get returned error: %v", err)
	}
	if !reflect.DeepEqual(sb, sandboxWant(SandboxStateRunning)) {
		t.Errorf("Sandboxes.Get returned %+v, expected %+v", sb, sandboxWant(SandboxStateRunning))
	}
}

func TestSandboxes_List(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		testFormValues(t, r, values{
			"state":      "SANDBOX_STATE_RUNNING",
			"page_size":  "1",
			"page_token": "t1",
		})
		fmt.Fprintf(w, `{"sandboxes":[%s],"next_page_token":"t2"}`, sandboxJSON)
	})

	list, _, err := client.Sandboxes.List(ctx, &SandboxListOptions{
		State:     SandboxStateRunning,
		PageSize:  1,
		PageToken: "t1",
	})
	if err != nil {
		t.Fatalf("Sandboxes.List returned error: %v", err)
	}
	want := &SandboxList{Sandboxes: []Sandbox{*sandboxWant(SandboxStateRunning)}, NextPageToken: "t2"}
	if !reflect.DeepEqual(list, want) {
		t.Errorf("Sandboxes.List returned %+v, expected %+v", list, want)
	}
}

func TestSandboxes_CreateWithNameAndLabels(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		var got map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if got["name"] != "launch-7f3a" {
			t.Errorf("name = %v", got["name"])
		}
		if !reflect.DeepEqual(got["labels"], map[string]interface{}{"launch": "launch-7f3a"}) {
			t.Errorf("labels = %v", got["labels"])
		}
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{"sandbox":{"sandbox_id":"sb-1","template":"coding-base","state":"SANDBOX_STATE_RUNNING","name":"launch-7f3a","labels":{"launch":"launch-7f3a"}}}`)
	})

	sb, _, err := client.Sandboxes.Create(ctx, &SandboxCreateRequest{
		Template: "coding-base",
		SizeSlug: "mars-2vcpu-4gb",
		Name:     "launch-7f3a",
		Labels:   map[string]string{"launch": "launch-7f3a"},
	})
	if err != nil {
		t.Fatalf("Sandboxes.Create returned error: %v", err)
	}
	if sb.Name != "launch-7f3a" || !reflect.DeepEqual(sb.Labels, map[string]string{"launch": "launch-7f3a"}) {
		t.Errorf("Sandboxes.Create returned %+v", sb)
	}
}

func TestSandboxes_CreateOmitsEmptyNameAndLabels(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes", func(w http.ResponseWriter, r *http.Request) {
		var got map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&got)
		for _, k := range []string{"name", "labels"} {
			if _, ok := got[k]; ok {
				t.Errorf("%s was sent: %+v", k, got)
			}
		}
		fmt.Fprintf(w, `{"sandbox":%s}`, sandboxJSON)
	})

	if _, _, err := client.Sandboxes.Create(ctx, &SandboxCreateRequest{Template: "t", SizeSlug: "s", Labels: map[string]string{}}); err != nil {
		t.Fatalf("Sandboxes.Create returned error: %v", err)
	}
}

func TestSandboxes_CreateNameConflict(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		fmt.Fprint(w, `{"id":"name_conflict","message":"name taken","sandbox_id":"01a0ef1a-d873-793d-ae6a-5dd6239be62a","request_id":"req-1"}`)
	})

	_, _, err := client.Sandboxes.Create(ctx, &SandboxCreateRequest{Template: "t", SizeSlug: "s", Name: "taken"})
	apiErr, ok := err.(*ErrorResponse)
	if !ok {
		t.Fatalf("Sandboxes.Create returned %#v, expected an ErrorResponse", err)
	}
	if apiErr.Response.StatusCode != http.StatusConflict || apiErr.ID != SandboxErrorNameConflict ||
		apiErr.SandboxID != "01a0ef1a-d873-793d-ae6a-5dd6239be62a" || apiErr.RequestID != "req-1" {
		t.Errorf("ErrorResponse = %+v", apiErr)
	}
}

func TestSandboxes_ListFilters(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		want := url.Values{
			"label":      {"launch:l-1", "rollout:r:2026"},
			"name":       {"launch-7f3a"},
			"template":   {"coding-base"},
			"state":      {"SANDBOX_STATE_RUNNING"},
			"page_token": {"t1"},
		}
		if got := r.URL.Query(); !reflect.DeepEqual(got, want) {
			t.Errorf("query = %v, expected %v", got, want)
		}
		fmt.Fprintf(w, `{"sandboxes":[%s]}`, sandboxJSON)
	})

	_, _, err := client.Sandboxes.List(ctx, &SandboxListOptions{
		State:     SandboxStateRunning,
		Name:      "launch-7f3a",
		Template:  "coding-base",
		Labels:    map[string]string{"rollout": "r:2026", "launch": "l-1"},
		PageToken: "t1",
	})
	if err != nil {
		t.Fatalf("Sandboxes.List returned error: %v", err)
	}
}

func TestSandboxes_PauseResumeDelete(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes/sb-1/pause", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		fmt.Fprint(w, `{"sandbox":{"sandbox_id":"sb-1","state":"SANDBOX_STATE_PAUSED"}}`)
	})
	mux.HandleFunc("/v2/sandboxes/sb-1/resume", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		fmt.Fprint(w, `{"sandbox":{"sandbox_id":"sb-1","state":"SANDBOX_STATE_RUNNING"}}`)
	})
	mux.HandleFunc("/v2/sandboxes/sb-1", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodDelete)
		fmt.Fprint(w, `{}`)
	})

	paused, _, err := client.Sandboxes.Pause(ctx, "sb-1")
	if err != nil || paused.State != SandboxStatePaused {
		t.Fatalf("Sandboxes.Pause returned %+v, %v", paused, err)
	}
	resumed, _, err := client.Sandboxes.Resume(ctx, "sb-1")
	if err != nil || resumed.State != SandboxStateRunning {
		t.Fatalf("Sandboxes.Resume returned %+v, %v", resumed, err)
	}
	if _, err := client.Sandboxes.Delete(ctx, "sb-1"); err != nil {
		t.Fatalf("Sandboxes.Delete returned error: %v", err)
	}
}

func TestSandboxes_ErrorsAndValidation(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes/gone", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"id":"not_found","message":"Sandbox not found for your team.","request_id":"req-1"}`)
	})

	_, _, err := client.Sandboxes.Get(ctx, "gone")
	apiErr, ok := err.(*ErrorResponse)
	if !ok || apiErr.Response.StatusCode != http.StatusNotFound || apiErr.RequestID != "req-1" {
		t.Fatalf("Sandboxes.Get returned %#v, expected a 404 ErrorResponse", err)
	}

	if _, _, err := client.Sandboxes.Get(ctx, ""); err == nil {
		t.Error("Sandboxes.Get with an empty id returned no error")
	}
	if _, _, err := client.Sandboxes.Create(ctx, nil); err == nil {
		t.Error("Sandboxes.Create with a nil request returned no error")
	}
	if _, err := client.Sandboxes.Delete(ctx, ""); err == nil {
		t.Error("Sandboxes.Delete with an empty id returned no error")
	}
}
