package godo

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestMicroVMs_List(t *testing.T) {
	setup()
	defer teardown()

	jBlob := `{
		"microvms": [
			{"id": "aaa-111", "name": "one", "region": "nyc3", "state": "running"},
			{"id": "bbb-222", "name": "two", "region": "nyc3", "state": "paused"}
		],
		"links": {
			"pages": {
				"next": "http://example.com/v2/microvms?page=2"
			}
		},
		"meta": {"total": 2}
	}`

	mux.HandleFunc("/v2/microvms", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		fmt.Fprint(w, jBlob)
	})

	microVMs, resp, err := client.MicroVMs.List(ctx, nil)
	if err != nil {
		t.Fatalf("MicroVMs.List returned error: %v", err)
	}

	expected := []MicroVM{
		{ID: "aaa-111", Name: "one", Region: "nyc3", State: MicroVMStateRunning},
		{ID: "bbb-222", Name: "two", Region: "nyc3", State: MicroVMStatePaused},
	}
	if !reflect.DeepEqual(microVMs, expected) {
		t.Errorf("MicroVMs.List returned %+v, expected %+v", microVMs, expected)
	}

	if resp.Meta == nil || resp.Meta.Total != 2 {
		t.Errorf("MicroVMs.List Meta not propagated: %+v", resp.Meta)
	}
	checkCurrentPage(t, resp, 1)
}

func TestMicroVMs_List_Paginated(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		if got, want := r.URL.Query().Get("page"), "2"; got != want {
			t.Errorf("page query = %q, expected %q", got, want)
		}
		if got, want := r.URL.Query().Get("per_page"), "50"; got != want {
			t.Errorf("per_page query = %q, expected %q", got, want)
		}
		fmt.Fprint(w, `{"microvms": [], "meta": {"total": 0}}`)
	})

	_, _, err := client.MicroVMs.List(ctx, &ListOptions{Page: 2, PerPage: 50})
	if err != nil {
		t.Fatalf("MicroVMs.List returned error: %v", err)
	}
}

func TestMicroVMs_ListByRegion(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		if got, want := r.URL.Query().Get("region"), "sfo3"; got != want {
			t.Errorf("region query = %q, expected %q", got, want)
		}
		fmt.Fprint(w, `{"microvms": [{"id": "aaa-111", "region": "sfo3"}]}`)
	})

	microVMs, _, err := client.MicroVMs.ListByRegion(ctx, "sfo3", nil)
	if err != nil {
		t.Fatalf("MicroVMs.ListByRegion returned error: %v", err)
	}

	expected := []MicroVM{{ID: "aaa-111", Region: "sfo3"}}
	if !reflect.DeepEqual(microVMs, expected) {
		t.Errorf("MicroVMs.ListByRegion returned %+v, expected %+v", microVMs, expected)
	}
}

func TestMicroVMs_ListByRegion_EmptyRegion(t *testing.T) {
	_, _, err := (&MicroVMsServiceOp{}).ListByRegion(ctx, "", nil)
	if err == nil {
		t.Fatal("expected error for empty region")
	}
	if _, ok := err.(*ArgError); !ok {
		t.Errorf("expected *ArgError, got %T: %v", err, err)
	}
}

func TestMicroVMs_ListByName(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		if got, want := r.URL.Query().Get("name"), "agent-sandbox-1"; got != want {
			t.Errorf("name query = %q, expected %q", got, want)
		}
		fmt.Fprint(w, `{"microvms": [{"id": "aaa-111", "name": "agent-sandbox-1"}]}`)
	})

	microVMs, _, err := client.MicroVMs.ListByName(ctx, "agent-sandbox-1", nil)
	if err != nil {
		t.Fatalf("MicroVMs.ListByName returned error: %v", err)
	}

	expected := []MicroVM{{ID: "aaa-111", Name: "agent-sandbox-1"}}
	if !reflect.DeepEqual(microVMs, expected) {
		t.Errorf("MicroVMs.ListByName returned %+v, expected %+v", microVMs, expected)
	}
}

func TestMicroVMs_ListByTag(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		if got, want := r.URL.Query().Get("tag_name"), "prod"; got != want {
			t.Errorf("tag_name query = %q, expected %q", got, want)
		}
		fmt.Fprint(w, `{"microvms": [{"id": "aaa-111", "name": "agent-sandbox-1"}]}`)
	})

	microVMs, _, err := client.MicroVMs.ListByTag(ctx, "prod", nil)
	if err != nil {
		t.Fatalf("MicroVMs.ListByTag returned error: %v", err)
	}

	expected := []MicroVM{{ID: "aaa-111", Name: "agent-sandbox-1"}}
	if !reflect.DeepEqual(microVMs, expected) {
		t.Errorf("MicroVMs.ListByTag returned %+v, expected %+v", microVMs, expected)
	}
}

func TestMicroVMs_ListByTag_EmptyTag(t *testing.T) {
	_, _, err := (&MicroVMsServiceOp{}).ListByTag(ctx, "", nil)
	if err == nil {
		t.Fatal("expected error for empty tag")
	}
	if _, ok := err.(*ArgError); !ok {
		t.Errorf("expected *ArgError, got %T: %v", err, err)
	}
}

func TestMicroVMs_ListFiltered(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		q := r.URL.Query()
		if got, want := q.Get("region"), "nyc1"; got != want {
			t.Errorf("region query = %q, expected %q", got, want)
		}
		if got, want := q.Get("name"), "agent-sandbox-1"; got != want {
			t.Errorf("name query = %q, expected %q", got, want)
		}
		if got, want := q.Get("tag_name"), "prod"; got != want {
			t.Errorf("tag_name query = %q, expected %q", got, want)
		}
		if got, want := q.Get("fork_id"), "fork-1"; got != want {
			t.Errorf("fork_id query = %q, expected %q", got, want)
		}
		if got, want := q.Get("forked_from"), "aaa-111"; got != want {
			t.Errorf("forked_from query = %q, expected %q", got, want)
		}
		fmt.Fprint(w, `{"microvms": [{"id": "aaa-111"}]}`)
	})

	microVMs, _, err := client.MicroVMs.ListFiltered(ctx, &ListMicroVMsOptions{
		Region:     "nyc1",
		Name:       "agent-sandbox-1",
		TagName:    "prod",
		ForkID:     "fork-1",
		ForkedFrom: "aaa-111",
	})
	if err != nil {
		t.Fatalf("MicroVMs.ListFiltered returned error: %v", err)
	}
	if len(microVMs) != 1 || microVMs[0].ID != "aaa-111" {
		t.Errorf("MicroVMs.ListFiltered returned %+v", microVMs)
	}
}

func TestMicroVMs_ListByName_EmptyName(t *testing.T) {
	_, _, err := (&MicroVMsServiceOp{}).ListByName(ctx, "", nil)
	if err == nil {
		t.Fatal("expected error for empty name")
	}
	if _, ok := err.(*ArgError); !ok {
		t.Errorf("expected *ArgError, got %T: %v", err, err)
	}
}

func TestMicroVMs_Get(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/aaa-111", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		fmt.Fprint(w, `{
			"microvm": {
				"id": "aaa-111",
				"name": "sandbox",
				"region": "nyc3",
				"state": "running",
				"size": {"cpu": 2, "memory": 4096, "disk": 80},
				"networking": "public",
				"source": {"oci_ref": "docker.io/library/nginx:1.27"},
				"urls": [{"hostname": "sandbox.example.com", "port": 8080, "default": true, "status": "ACTIVE"}],
				"ports": [8080],
				"http_protocol": "http2",
				"tags": ["env:dev"],
				"created_at": "2026-07-16T10:00:00Z"
			}
		}`)
	})

	microVM, _, err := client.MicroVMs.Get(ctx, "aaa-111")
	if err != nil {
		t.Fatalf("MicroVMs.Get returned error: %v", err)
	}

	expected := &MicroVM{
		ID:         "aaa-111",
		Name:       "sandbox",
		Region:     "nyc3",
		State:      MicroVMStateRunning,
		Size:       &MicroVMSize{CPU: 2, Memory: 4096, Disk: 80},
		Networking: MicroVMNetworkingPublic,
		Source:     &MicroVMSource{OCIRef: "docker.io/library/nginx:1.27"},
		URLs: []MicroVMURL{
			{Hostname: "sandbox.example.com", Port: 8080, Default: true, Status: MicroVMURLStatusActive},
		},
		Ports:        []uint32{8080},
		HTTPProtocol: MicroVMHTTPProtocolHTTP2,
		Tags:         []string{"env:dev"},
		Created:      "2026-07-16T10:00:00Z",
	}
	if !reflect.DeepEqual(microVM, expected) {
		t.Errorf("MicroVMs.Get returned %+v, expected %+v", microVM, expected)
	}
}

func TestMicroVMs_Get_EmptyID(t *testing.T) {
	_, _, err := (&MicroVMsServiceOp{}).Get(ctx, "")
	if err == nil {
		t.Fatal("expected error for empty id")
	}
	if _, ok := err.(*ArgError); !ok {
		t.Errorf("expected *ArgError, got %T: %v", err, err)
	}
}

func TestMicroVMs_Create(t *testing.T) {
	setup()
	defer teardown()

	autoResume := true
	autoPauseEnabled := true
	createRequest := &MicroVMCreateRequest{
		Name:         "sandbox",
		Region:       "nyc3",
		Size:         &MicroVMSizeRequest{CPU: 2, Memory: 4096},
		Source:       &MicroVMSource{OCIRef: "docker.io/library/nginx:1.27"},
		Networking:   MicroVMNetworkingVPC,
		VPCUUID:      "vpc-uuid",
		AutoPause:    &AutoPauseConfig{Enabled: &autoPauseEnabled, IdleTimeout: "5m"},
		AutoResume:   &autoResume,
		HTTPPort:     8080,
		HTTPProtocol: MicroVMHTTPProtocolHTTP2,
		Ports:        []uint32{80, 8080},
		Environment:  map[string]string{"FOO": "bar"},
		Tags:         []string{"env:dev", "team:agents"},
	}

	mux.HandleFunc("/v2/microvms", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)

		expected := map[string]interface{}{
			"name":   "sandbox",
			"region": "nyc3",
			"size": map[string]interface{}{
				"cpu":    float64(2),
				"memory": float64(4096),
			},
			"source": map[string]interface{}{
				"oci_ref": "docker.io/library/nginx:1.27",
			},
			"networking": "vpc",
			"vpc_uuid":   "vpc-uuid",
			"auto_pause": map[string]interface{}{
				"enabled":      true,
				"idle_timeout": "5m",
			},
			"auto_resume":   true,
			"http_port":     float64(8080),
			"http_protocol": "http2",
			"ports":         []interface{}{float64(80), float64(8080)},
			"environment":   map[string]interface{}{"FOO": "bar"},
			"tags":          []interface{}{"env:dev", "team:agents"},
		}

		var got map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if !reflect.DeepEqual(got, expected) {
			t.Errorf("Create body\n got=%#v\nwant=%#v", got, expected)
		}

		fmt.Fprint(w, `{"microvm": {"id": "aaa-111", "name": "sandbox", "state": "creating"}}`)
	})

	microVM, _, err := client.MicroVMs.Create(ctx, createRequest)
	if err != nil {
		t.Fatalf("MicroVMs.Create returned error: %v", err)
	}

	if microVM.ID != "aaa-111" {
		t.Errorf("MicroVMs.Create returned ID %q, expected %q", microVM.ID, "aaa-111")
	}
	if microVM.State != MicroVMStateCreating {
		t.Errorf("MicroVMs.Create returned State %q, expected %q", microVM.State, MicroVMStateCreating)
	}
}

func TestMicroVMs_Update(t *testing.T) {
	emptyTags := []string{}
	tags := []string{"env:prod"}

	tests := []struct {
		name    string
		request *MicroVMUpdateRequest
		want    map[string]interface{}
	}{
		{
			name: "all fields",
			request: &MicroVMUpdateRequest{
				Name:      "renamed",
				Tags:      &tags,
				AutoPause: &AutoPauseConfig{IdleTimeout: "10m"},
			},
			want: map[string]interface{}{
				"name":       "renamed",
				"tags":       []interface{}{"env:prod"},
				"auto_pause": map[string]interface{}{"idle_timeout": "10m"},
			},
		},
		{
			name:    "name only",
			request: &MicroVMUpdateRequest{Name: "renamed"},
			want:    map[string]interface{}{"name": "renamed"},
		},
		{
			name:    "empty tags clears every tag",
			request: &MicroVMUpdateRequest{Tags: &emptyTags},
			want:    map[string]interface{}{"tags": []interface{}{}},
		},
		{
			name:    "auto_pause only",
			request: &MicroVMUpdateRequest{AutoPause: &AutoPauseConfig{IdleTimeout: "30s"}},
			want:    map[string]interface{}{"auto_pause": map[string]interface{}{"idle_timeout": "30s"}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			setup()
			defer teardown()

			mux.HandleFunc("/v2/microvms/aaa-111", func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, http.MethodPatch)

				var got map[string]interface{}
				if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
					t.Fatalf("decode request body: %v", err)
				}
				if !reflect.DeepEqual(got, tc.want) {
					t.Errorf("Update body\n got=%#v\nwant=%#v", got, tc.want)
				}

				fmt.Fprint(w, `{"microvm": {"id": "aaa-111", "name": "renamed", "state": "running", "tags": ["env:prod"]}}`)
			})

			microVM, _, err := client.MicroVMs.Update(ctx, "aaa-111", tc.request)
			if err != nil {
				t.Fatalf("MicroVMs.Update returned error: %v", err)
			}

			want := &MicroVM{ID: "aaa-111", Name: "renamed", State: MicroVMStateRunning, Tags: []string{"env:prod"}}
			if !reflect.DeepEqual(microVM, want) {
				t.Errorf("MicroVMs.Update returned %+v, expected %+v", microVM, want)
			}
		})
	}
}

func TestMicroVMs_Fork(t *testing.T) {
	tests := []struct {
		name     string
		request  *MicroVMForkRequest
		wantBody map[string]interface{}
	}{
		{
			name:    "all fields",
			request: &MicroVMForkRequest{Count: 2, Name: "eval-worker", Tags: []string{"run-42"}},
			wantBody: map[string]interface{}{
				"count": float64(2),
				"name":  "eval-worker",
				"tags":  []interface{}{"run-42"},
			},
		},
		{
			name:     "nil request makes one copy",
			request:  nil,
			wantBody: map[string]interface{}{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			setup()
			defer teardown()

			mux.HandleFunc("/v2/microvms/aaa-111/fork", func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, http.MethodPost)

				var got map[string]interface{}
				if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
					t.Fatalf("decode request body: %v", err)
				}
				if !reflect.DeepEqual(got, tc.wantBody) {
					t.Errorf("Fork body\n got=%#v\nwant=%#v", got, tc.wantBody)
				}

				w.WriteHeader(http.StatusCreated)
				fmt.Fprint(w, `{
					"microvms": [
						{"id": "bbb-1", "name": "eval-worker-1", "state": "creating", "source": {"checkpoint_id": "cp-1"}, "fork_id": "fork-1", "forked_from": "aaa-111"},
						{"id": "bbb-2", "name": "eval-worker-2", "state": "creating", "source": {"checkpoint_id": "cp-1"}, "fork_id": "fork-1", "forked_from": "aaa-111"}
					],
					"fork_id": "fork-1",
					"checkpoint_id": "cp-1"
				}`)
			})

			fork, _, err := client.MicroVMs.Fork(ctx, "aaa-111", tc.request)
			if err != nil {
				t.Fatalf("MicroVMs.Fork returned error: %v", err)
			}

			want := &MicroVMFork{
				MicroVMs: []MicroVM{
					{ID: "bbb-1", Name: "eval-worker-1", State: MicroVMStateCreating, Source: &MicroVMSource{CheckpointID: "cp-1"}, ForkID: "fork-1", ForkedFrom: "aaa-111"},
					{ID: "bbb-2", Name: "eval-worker-2", State: MicroVMStateCreating, Source: &MicroVMSource{CheckpointID: "cp-1"}, ForkID: "fork-1", ForkedFrom: "aaa-111"},
				},
				ForkID:       "fork-1",
				CheckpointID: "cp-1",
			}
			if !reflect.DeepEqual(fork, want) {
				t.Errorf("MicroVMs.Fork returned %+v, expected %+v", fork, want)
			}
		})
	}
}

func TestMicroVMs_Fork_EmptyID(t *testing.T) {
	_, _, err := (&MicroVMsServiceOp{}).Fork(ctx, "", nil)
	if _, ok := err.(*ArgError); !ok {
		t.Errorf("expected *ArgError, got %T: %v", err, err)
	}
}

func TestMicroVMs_Update_InvalidArgs(t *testing.T) {
	setup()
	defer teardown()

	tests := []struct {
		name    string
		id      string
		request *MicroVMUpdateRequest
	}{
		{name: "empty id", id: "", request: &MicroVMUpdateRequest{Name: "renamed"}},
		{name: "nil request", id: "aaa-111", request: nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := client.MicroVMs.Update(ctx, tc.id, tc.request)
			if err == nil {
				t.Fatal("expected error")
			}
			if _, ok := err.(*ArgError); !ok {
				t.Errorf("expected *ArgError, got %T: %v", err, err)
			}
		})
	}
}

func TestMicroVMs_Create_EgressPolicy(t *testing.T) {
	setup()
	defer teardown()

	createRequest := &MicroVMCreateRequest{
		Name:   "locked-down",
		Source: &MicroVMSource{OCIRef: "docker.io/library/nginx:1.27"},
		EgressPolicy: &MicroVMEgressPolicy{
			DefaultAction: MicroVMEgressActionDeny,
			Rules: []MicroVMEgressRule{
				{Domain: "*.example.com"},
				{IP: "203.0.113.5"},
			},
		},
	}

	mux.HandleFunc("/v2/microvms", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)

		expected := map[string]interface{}{
			"name":   "locked-down",
			"source": map[string]interface{}{"oci_ref": "docker.io/library/nginx:1.27"},
			"egress_policy": map[string]interface{}{
				"default_action": "deny",
				"rules": []interface{}{
					map[string]interface{}{"domain": "*.example.com"},
					map[string]interface{}{"ip": "203.0.113.5"},
				},
			},
		}

		var got map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if !reflect.DeepEqual(got, expected) {
			t.Errorf("Create body\n got=%#v\nwant=%#v", got, expected)
		}

		fmt.Fprint(w, `{"microvm": {"id": "ccc-333", "egress_policy": {"default_action": "deny", "rules": [{"domain": "*.example.com"}, {"ip": "203.0.113.5"}]}}}`)
	})

	microVM, _, err := client.MicroVMs.Create(ctx, createRequest)
	if err != nil {
		t.Fatalf("MicroVMs.Create returned error: %v", err)
	}

	if !reflect.DeepEqual(microVM.EgressPolicy, createRequest.EgressPolicy) {
		t.Errorf("MicroVMs.Create returned EgressPolicy %+v, expected %+v", microVM.EgressPolicy, createRequest.EgressPolicy)
	}
}

func TestMicroVMs_Create_EntrypointCommand(t *testing.T) {
	setup()
	defer teardown()

	createRequest := &MicroVMCreateRequest{
		Name:       "custom-pid1",
		Source:     &MicroVMSource{OCIRef: "docker.io/library/nginx:1.27"},
		Entrypoint: []string{"/bin/sh", "-c"},
		Command:    []string{"exec nginx -g 'daemon off;'"},
	}

	mux.HandleFunc("/v2/microvms", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)

		expected := map[string]interface{}{
			"name":       "custom-pid1",
			"source":     map[string]interface{}{"oci_ref": "docker.io/library/nginx:1.27"},
			"entrypoint": []interface{}{"/bin/sh", "-c"},
			"command":    []interface{}{"exec nginx -g 'daemon off;'"},
		}

		var got map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if !reflect.DeepEqual(got, expected) {
			t.Errorf("Create body\n got=%#v\nwant=%#v", got, expected)
		}

		fmt.Fprint(w, `{"microvm": {"id": "ddd-444"}}`)
	})

	if _, _, err := client.MicroVMs.Create(ctx, createRequest); err != nil {
		t.Fatalf("MicroVMs.Create returned error: %v", err)
	}
}

// Nil must be omitted and false must be sent: the API reads an absent
// privileged as "use the team's default" and false as "not this one".
func TestMicroVMs_Create_Privileged(t *testing.T) {
	yes, no := true, false
	tests := []struct {
		name string
		sent *bool
		want interface{}
	}{
		{name: "nil is omitted"},
		{name: "false is sent", sent: &no, want: false},
		{name: "true is sent", sent: &yes, want: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			setup()
			defer teardown()

			mux.HandleFunc("/v2/microvms", func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, http.MethodPost)

				var got map[string]interface{}
				if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
					t.Fatalf("decode request body: %v", err)
				}
				value, present := got["privileged"]
				if present != (tc.sent != nil) || value != tc.want {
					t.Errorf("Create body privileged = %v (present %t), want %v", value, present, tc.want)
				}

				fmt.Fprint(w, `{"microvm": {"id": "eee-555", "privileged": true}}`)
			})

			microVM, _, err := client.MicroVMs.Create(ctx, &MicroVMCreateRequest{
				Name:       "dind",
				Source:     &MicroVMSource{OCIRef: "docker.io/library/docker:dind"},
				Privileged: tc.sent,
			})
			if err != nil {
				t.Fatalf("MicroVMs.Create returned error: %v", err)
			}
			if !microVM.Privileged {
				t.Error("MicroVMs.Create did not decode privileged from the response")
			}
		})
	}
}

func TestMicroVMs_Create_RegistryCredential(t *testing.T) {
	setup()
	defer teardown()

	createRequest := &MicroVMCreateRequest{
		Name: "private-image",
		Source: &MicroVMSource{
			OCIRef:             "123456789012.dkr.ecr.us-east-1.amazonaws.com/app:v1",
			RegistryCredential: &MicroVMRegistryCredential{Username: "AWS", Password: "registry-token"},
		},
	}

	mux.HandleFunc("/v2/microvms", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)

		expected := map[string]interface{}{
			"name": "private-image",
			"source": map[string]interface{}{
				"oci_ref":             "123456789012.dkr.ecr.us-east-1.amazonaws.com/app:v1",
				"registry_credential": map[string]interface{}{"username": "AWS", "password": "registry-token"},
			},
		}

		var got map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if !reflect.DeepEqual(got, expected) {
			t.Errorf("Create body\n got=%#v\nwant=%#v", got, expected)
		}

		fmt.Fprint(w, `{"microvm": {"id": "eee-555", "source": {"oci_ref": "123456789012.dkr.ecr.us-east-1.amazonaws.com/app:v1"}}}`)
	})

	if _, _, err := client.MicroVMs.Create(ctx, createRequest); err != nil {
		t.Fatalf("MicroVMs.Create returned error: %v", err)
	}

	if s := createRequest.String(); strings.Contains(s, "registry-token") || !strings.Contains(s, `Username:"AWS"`) {
		t.Errorf("String() must show the user name and hide the password, got %s", s)
	}
	if createRequest.Source.RegistryCredential.Password != "registry-token" {
		t.Error("String() must not change the request")
	}
}

func TestMicroVMs_Create_ImageMounts(t *testing.T) {
	setup()
	defer teardown()

	createRequest := &MicroVMCreateRequest{
		Name:   "with-supervisor",
		Source: &MicroVMSource{OCIRef: "docker.io/library/busybox:1.36"},
		ImageMounts: []MicroVMImageMount{
			{OCIRef: "registry.digitalocean.com/hedra/supervisor:1.4", Target: "/opt/supervisor"},
		},
	}

	mux.HandleFunc("/v2/microvms", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)

		expected := map[string]interface{}{
			"name":   "with-supervisor",
			"source": map[string]interface{}{"oci_ref": "docker.io/library/busybox:1.36"},
			"image_mounts": []interface{}{
				map[string]interface{}{
					"oci_ref": "registry.digitalocean.com/hedra/supervisor:1.4",
					"target":  "/opt/supervisor",
				},
			},
		}

		var got map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if !reflect.DeepEqual(got, expected) {
			t.Errorf("Create body\n got=%#v\nwant=%#v", got, expected)
		}

		fmt.Fprint(w, `{"microvm": {"id": "fff-666", "image_mounts": [{"oci_ref": "docker.io/library/supervisor:1.4", "target": "/opt/supervisor"}]}}`)
	})

	microVM, _, err := client.MicroVMs.Create(ctx, createRequest)
	if err != nil {
		t.Fatalf("MicroVMs.Create returned error: %v", err)
	}
	want := []MicroVMImageMount{
		{OCIRef: "docker.io/library/supervisor:1.4", Target: "/opt/supervisor"},
	}
	if !reflect.DeepEqual(microVM.ImageMounts, want) {
		t.Errorf("MicroVMs.Create returned ImageMounts %+v, expected %+v", microVM.ImageMounts, want)
	}
}

func TestMicroVMs_Get_ImageMounts(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/aaa-111", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		fmt.Fprint(w, `{
			"microvm": {
				"id": "aaa-111",
				"image_mounts": [
					{"oci_ref": "docker.io/library/busybox:1.36", "target": "/opt/tools"},
					{"oci_ref": "registry.digitalocean.com/hedra/supervisor:1.4", "target": "/opt/supervisor"}
				]
			}
		}`)
	})

	microVM, _, err := client.MicroVMs.Get(ctx, "aaa-111")
	if err != nil {
		t.Fatalf("MicroVMs.Get returned error: %v", err)
	}

	want := []MicroVMImageMount{
		{OCIRef: "docker.io/library/busybox:1.36", Target: "/opt/tools"},
		{OCIRef: "registry.digitalocean.com/hedra/supervisor:1.4", Target: "/opt/supervisor"},
	}
	if !reflect.DeepEqual(microVM.ImageMounts, want) {
		t.Errorf("MicroVMs.Get returned ImageMounts %+v, expected %+v", microVM.ImageMounts, want)
	}
}

func TestMicroVMs_Create_FromCheckpoint(t *testing.T) {
	setup()
	defer teardown()

	createRequest := &MicroVMCreateRequest{
		Name:   "sandbox-clone",
		Source: &MicroVMSource{CheckpointID: "chk-1"},
	}

	mux.HandleFunc("/v2/microvms", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)

		expected := map[string]interface{}{
			"name": "sandbox-clone",
			"source": map[string]interface{}{
				"checkpoint_id": "chk-1",
			},
		}

		var got map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if !reflect.DeepEqual(got, expected) {
			t.Errorf("Create (checkpoint) body\n got=%#v\nwant=%#v", got, expected)
		}

		fmt.Fprint(w, `{"microvm": {"id": "bbb-222"}}`)
	})

	if _, _, err := client.MicroVMs.Create(ctx, createRequest); err != nil {
		t.Fatalf("MicroVMs.Create returned error: %v", err)
	}
}

func TestMicroVMs_Create_NilRequest(t *testing.T) {
	_, _, err := (&MicroVMsServiceOp{}).Create(ctx, nil)
	if err == nil {
		t.Fatal("expected error for nil createRequest")
	}
	if _, ok := err.(*ArgError); !ok {
		t.Errorf("expected *ArgError, got %T: %v", err, err)
	}
}

func TestMicroVMs_Pause(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/aaa-111/pause", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		fmt.Fprint(w, `{"microvm": {"id": "aaa-111", "state": "paused"}}`)
	})

	microVM, _, err := client.MicroVMs.Pause(ctx, "aaa-111")
	if err != nil {
		t.Fatalf("MicroVMs.Pause returned error: %v", err)
	}

	if microVM.State != MicroVMStatePaused {
		t.Errorf("MicroVMs.Pause returned State %q, expected %q", microVM.State, MicroVMStatePaused)
	}
}

func TestMicroVMs_Pause_EmptyID(t *testing.T) {
	_, _, err := (&MicroVMsServiceOp{}).Pause(ctx, "")
	if err == nil {
		t.Fatal("expected error for empty id")
	}
	if _, ok := err.(*ArgError); !ok {
		t.Errorf("expected *ArgError, got %T: %v", err, err)
	}
}

func TestMicroVMs_Resume(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/aaa-111/resume", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		fmt.Fprint(w, `{"microvm": {"id": "aaa-111", "state": "running"}}`)
	})

	microVM, _, err := client.MicroVMs.Resume(ctx, "aaa-111")
	if err != nil {
		t.Fatalf("MicroVMs.Resume returned error: %v", err)
	}

	if microVM.State != MicroVMStateRunning {
		t.Errorf("MicroVMs.Resume returned State %q, expected %q", microVM.State, MicroVMStateRunning)
	}
}

func TestMicroVMs_Resume_EmptyID(t *testing.T) {
	_, _, err := (&MicroVMsServiceOp{}).Resume(ctx, "")
	if err == nil {
		t.Fatal("expected error for empty id")
	}
	if _, ok := err.(*ArgError); !ok {
		t.Errorf("expected *ArgError, got %T: %v", err, err)
	}
}

func TestMicroVMs_Delete(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/aaa-111", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodDelete)
		w.WriteHeader(http.StatusNoContent)
	})

	if _, err := client.MicroVMs.Delete(ctx, "aaa-111"); err != nil {
		t.Fatalf("MicroVMs.Delete returned error: %v", err)
	}
}

func TestMicroVMs_Delete_EmptyID(t *testing.T) {
	_, err := (&MicroVMsServiceOp{}).Delete(ctx, "")
	if err == nil {
		t.Fatal("expected error for empty id")
	}
	if _, ok := err.(*ArgError); !ok {
		t.Errorf("expected *ArgError, got %T: %v", err, err)
	}
}

func TestMicroVMs_Create_IngressFalse(t *testing.T) {
	setup()
	defer teardown()

	ingress := false
	createRequest := &MicroVMCreateRequest{
		Name:    "no-ingress",
		Source:  &MicroVMSource{OCIRef: "docker.io/library/nginx:1.27"},
		Ingress: &ingress,
	}

	mux.HandleFunc("/v2/microvms", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)

		expected := map[string]interface{}{
			"name": "no-ingress",
			"source": map[string]interface{}{
				"oci_ref": "docker.io/library/nginx:1.27",
			},
			"ingress": false,
		}

		var got map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if !reflect.DeepEqual(got, expected) {
			t.Errorf("Create (ingress) body\n got=%#v\nwant=%#v", got, expected)
		}

		fmt.Fprint(w, `{"microvm": {"id": "ccc-333", "name": "no-ingress"}}`)
	})

	if _, _, err := client.MicroVMs.Create(ctx, createRequest); err != nil {
		t.Fatalf("MicroVMs.Create returned error: %v", err)
	}
}

func TestMicroVMs_AddURL(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/aaa-111/urls", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)

		expected := map[string]interface{}{
			"port": float64(9090),
		}

		var got map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if !reflect.DeepEqual(got, expected) {
			t.Errorf("AddURL body\n got=%#v\nwant=%#v", got, expected)
		}

		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{"url": {"id": "url-1", "hostname": "foo.nyc3.microdroplet.ondigitalocean.com", "port": 9090, "status": "PENDING"}}`)
	})

	url, _, err := client.MicroVMs.AddURL(ctx, "aaa-111", &MicroVMURLCreateRequest{Port: 9090})
	if err != nil {
		t.Fatalf("MicroVMs.AddURL returned error: %v", err)
	}

	if url.ID != "url-1" {
		t.Errorf("MicroVMs.AddURL returned ID %q, expected %q", url.ID, "url-1")
	}
	if url.Port != 9090 {
		t.Errorf("MicroVMs.AddURL returned Port %d, expected %d", url.Port, 9090)
	}
	if url.Status != MicroVMURLStatusPending {
		t.Errorf("MicroVMs.AddURL returned Status %q, expected %q", url.Status, MicroVMURLStatusPending)
	}
}

func TestMicroVMs_AddURL_NilRequest(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/aaa-111/urls", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)

		var got map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if len(got) != 0 {
			t.Errorf("AddURL nil-request body got=%#v, want empty object", got)
		}

		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{"url": {"id": "url-2", "status": "ACTIVE"}}`)
	})

	url, _, err := client.MicroVMs.AddURL(ctx, "aaa-111", nil)
	if err != nil {
		t.Fatalf("MicroVMs.AddURL returned error: %v", err)
	}
	if url.Status != MicroVMURLStatusActive {
		t.Errorf("MicroVMs.AddURL returned Status %q, expected %q", url.Status, MicroVMURLStatusActive)
	}
}

func TestMicroVMs_AddURL_EmptyID(t *testing.T) {
	_, _, err := (&MicroVMsServiceOp{}).AddURL(ctx, "", &MicroVMURLCreateRequest{})
	if err == nil {
		t.Fatal("expected error for empty microVMID")
	}
	if _, ok := err.(*ArgError); !ok {
		t.Errorf("expected *ArgError, got %T: %v", err, err)
	}
}

func TestMicroVMs_RemoveURL(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/aaa-111/urls/url-1", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodDelete)
		w.WriteHeader(http.StatusNoContent)
	})

	if _, err := client.MicroVMs.RemoveURL(ctx, "aaa-111", "url-1"); err != nil {
		t.Fatalf("MicroVMs.RemoveURL returned error: %v", err)
	}
}

func TestMicroVMs_RemoveURL_EmptyID(t *testing.T) {
	_, err := (&MicroVMsServiceOp{}).RemoveURL(ctx, "", "url-1")
	if err == nil {
		t.Fatal("expected error for empty microVMID")
	}
	if _, ok := err.(*ArgError); !ok {
		t.Errorf("expected *ArgError, got %T: %v", err, err)
	}
}

func TestMicroVMs_RemoveURL_EmptyURLID(t *testing.T) {
	_, err := (&MicroVMsServiceOp{}).RemoveURL(ctx, "aaa-111", "")
	if err == nil {
		t.Fatal("expected error for empty urlID")
	}
	if _, ok := err.(*ArgError); !ok {
		t.Errorf("expected *ArgError, got %T: %v", err, err)
	}
}

func TestMicroVMs_CreateAccessToken(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/aaa-111/access_tokens", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)

		expected := map[string]interface{}{
			"name":               "alice-workspace",
			"expires_in_seconds": float64(2592000),
		}

		var got map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if !reflect.DeepEqual(got, expected) {
			t.Errorf("CreateAccessToken body\n got=%#v\nwant=%#v", got, expected)
		}

		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{"access_token": {"id": "tok-1", "micro_vm_id": "aaa-111", "name": "alice-workspace", "created_at": "2026-10-21T14:02:11Z", "expires_at": "2026-11-20T14:02:11Z", "token": "dop_v1_test"}}`)
	})

	created, _, err := client.MicroVMs.CreateAccessToken(ctx, "aaa-111", &MicroVMAccessTokenCreateRequest{Name: "alice-workspace", ExpiresInSeconds: 2592000})
	if err != nil {
		t.Fatalf("MicroVMs.CreateAccessToken returned error: %v", err)
	}

	if created.ID != "tok-1" {
		t.Errorf("MicroVMs.CreateAccessToken returned ID %q, expected %q", created.ID, "tok-1")
	}
	if created.MicroVMID != "aaa-111" {
		t.Errorf("MicroVMs.CreateAccessToken returned MicroVMID %q, expected %q", created.MicroVMID, "aaa-111")
	}
	if created.Name != "alice-workspace" {
		t.Errorf("MicroVMs.CreateAccessToken returned Name %q, expected %q", created.Name, "alice-workspace")
	}
	if created.Token != "dop_v1_test" {
		t.Errorf("MicroVMs.CreateAccessToken returned Token %q, expected %q", created.Token, "dop_v1_test")
	}
	if created.ExpiresAt != "2026-11-20T14:02:11Z" {
		t.Errorf("MicroVMs.CreateAccessToken returned ExpiresAt %q, expected %q", created.ExpiresAt, "2026-11-20T14:02:11Z")
	}
}

func TestMicroVMs_ListAccessTokens(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/aaa-111/access_tokens", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		fmt.Fprint(w, `{"access_tokens": [
			{"id": "tok-1", "micro_vm_id": "aaa-111", "name": "alice-workspace", "created_at": "2026-10-21T14:02:11Z"},
			{"id": "tok-2", "micro_vm_id": "aaa-111", "name": "bob-workspace", "created_at": "2026-10-22T14:02:11Z", "expires_at": "2026-11-21T14:02:11Z"}
		]}`)
	})

	tokens, _, err := client.MicroVMs.ListAccessTokens(ctx, "aaa-111")
	if err != nil {
		t.Fatalf("MicroVMs.ListAccessTokens returned error: %v", err)
	}

	if len(tokens) != 2 {
		t.Fatalf("MicroVMs.ListAccessTokens returned %d tokens, expected 2", len(tokens))
	}
	if tokens[0].ID != "tok-1" || tokens[1].ID != "tok-2" {
		t.Errorf("MicroVMs.ListAccessTokens returned IDs %q, %q, expected tok-1, tok-2", tokens[0].ID, tokens[1].ID)
	}
	if tokens[1].ExpiresAt != "2026-11-21T14:02:11Z" {
		t.Errorf("MicroVMs.ListAccessTokens returned ExpiresAt %q, expected %q", tokens[1].ExpiresAt, "2026-11-21T14:02:11Z")
	}
}

func TestMicroVMs_RevokeAccessToken(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/aaa-111/access_tokens/tok-1", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodDelete)
		w.WriteHeader(http.StatusNoContent)
	})

	if _, err := client.MicroVMs.RevokeAccessToken(ctx, "aaa-111", "tok-1"); err != nil {
		t.Fatalf("MicroVMs.RevokeAccessToken returned error: %v", err)
	}
}

func TestMicroVMs_AccessTokens_ArgErrors(t *testing.T) {
	svc := &MicroVMsServiceOp{}

	tests := []struct {
		name string
		call func() error
	}{
		{
			name: "create empty microVMID",
			call: func() error {
				_, _, err := svc.CreateAccessToken(ctx, "", &MicroVMAccessTokenCreateRequest{Name: "x"})
				return err
			},
		},
		{
			name: "create nil request",
			call: func() error {
				_, _, err := svc.CreateAccessToken(ctx, "aaa-111", nil)
				return err
			},
		},
		{
			name: "list empty microVMID",
			call: func() error {
				_, _, err := svc.ListAccessTokens(ctx, "")
				return err
			},
		},
		{
			name: "revoke empty microVMID",
			call: func() error {
				_, err := svc.RevokeAccessToken(ctx, "", "tok-1")
				return err
			},
		},
		{
			name: "revoke empty tokenID",
			call: func() error {
				_, err := svc.RevokeAccessToken(ctx, "aaa-111", "")
				return err
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call()
			if err == nil {
				t.Fatal("expected error")
			}
			if _, ok := err.(*ArgError); !ok {
				t.Errorf("expected *ArgError, got %T: %v", err, err)
			}
		})
	}
}

func TestMicroVMs_ListCheckpoints(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/checkpoints", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		if got, want := r.URL.Query().Get("microvm_id"), "aaa-111"; got != want {
			t.Errorf("microvm_id query = %q, expected %q", got, want)
		}
		fmt.Fprint(w, `{
			"checkpoints": [
				{
					"id": "chk-1",
					"microvm_id": "aaa-111",
					"microvm_name": "sandbox",
					"region": "nyc3",
					"size": {"cpu": 2, "memory": 4096, "disk": 80},
					"status": "CHECKPOINT_AVAILABLE",
					"memory_bytes": 1024,
					"disk_bytes": 2048
				},
				{"id": "chk-2", "microvm_id": "aaa-111", "status": "CHECKPOINT_CREATING"}
			],
			"meta": {"total": 2}
		}`)
	})

	checkpoints, resp, err := client.MicroVMs.ListCheckpoints(ctx, &ListMicroVMCheckpointsOptions{
		MicroVMID: "aaa-111",
	})
	if err != nil {
		t.Fatalf("MicroVMs.ListCheckpoints returned error: %v", err)
	}

	expected := []MicroVMCheckpoint{
		{
			ID:          "chk-1",
			MicroVMID:   "aaa-111",
			MicroVMName: "sandbox",
			Region:      "nyc3",
			Size:        &MicroVMSize{CPU: 2, Memory: 4096, Disk: 80},
			Status:      MicroVMCheckpointStatusAvailable,
			MemoryBytes: 1024,
			DiskBytes:   2048,
		},
		{ID: "chk-2", MicroVMID: "aaa-111", Status: MicroVMCheckpointStatusCreating},
	}
	if !reflect.DeepEqual(checkpoints, expected) {
		t.Errorf("MicroVMs.ListCheckpoints returned %+v, expected %+v", checkpoints, expected)
	}

	if resp.Meta == nil || resp.Meta.Total != 2 {
		t.Errorf("MicroVMs.ListCheckpoints Meta not propagated: %+v", resp.Meta)
	}
}

func TestMicroVMs_ListCheckpoints_All(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/checkpoints", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		if got := r.URL.Query().Get("microvm_id"); got != "" {
			t.Errorf("unexpected microvm_id query = %q", got)
		}
		fmt.Fprint(w, `{"checkpoints": [{"id": "chk-1"}], "meta": {"total": 1}}`)
	})

	checkpoints, _, err := client.MicroVMs.ListCheckpoints(ctx, nil)
	if err != nil {
		t.Fatalf("MicroVMs.ListCheckpoints returned error: %v", err)
	}
	if len(checkpoints) != 1 || checkpoints[0].ID != "chk-1" {
		t.Errorf("MicroVMs.ListCheckpoints returned %+v", checkpoints)
	}
}

func TestMicroVMs_CreateCheckpoint(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/aaa-111/checkpoints", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)

		var got map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		expected := map[string]interface{}{"name": "chk-named"}
		if !reflect.DeepEqual(got, expected) {
			t.Errorf("CreateCheckpoint body\n got=%#v\nwant=%#v", got, expected)
		}

		fmt.Fprint(w, `{"checkpoint": {"id": "chk-1", "microvm_id": "aaa-111", "status": "CHECKPOINT_CREATING"}}`)
	})

	checkpoint, _, err := client.MicroVMs.CreateCheckpoint(ctx, "aaa-111", &MicroVMCheckpointCreateRequest{Name: "chk-named"})
	if err != nil {
		t.Fatalf("MicroVMs.CreateCheckpoint returned error: %v", err)
	}
	if checkpoint.ID != "chk-1" || checkpoint.Status != MicroVMCheckpointStatusCreating {
		t.Errorf("MicroVMs.CreateCheckpoint returned %+v", checkpoint)
	}
}

func TestMicroVMs_CreateCheckpoint_EmptyID(t *testing.T) {
	_, _, err := (&MicroVMsServiceOp{}).CreateCheckpoint(ctx, "", nil)
	if err == nil {
		t.Fatal("expected error for empty microVMID")
	}
	if _, ok := err.(*ArgError); !ok {
		t.Errorf("expected *ArgError, got %T: %v", err, err)
	}
}

func TestMicroVMs_CreateCheckpointFromImage(t *testing.T) {
	setup()
	defer teardown()

	createRequest := &MicroVMCheckpointFromImageCreateRequest{
		Name: "app-v1",
		Source: &MicroVMCheckpointImageSource{
			OCIRef:             "registry.example.com/app:v1",
			RegistryCredential: &MicroVMRegistryCredential{Username: "robot", Password: "registry-token"},
		},
		Region: "nyc3",
		Size:   &MicroVMSizeRequest{CPU: 2, Memory: 4096},
	}

	mux.HandleFunc("/v2/microvms/checkpoints", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)

		expected := map[string]interface{}{
			"name": "app-v1",
			"source": map[string]interface{}{
				"oci_ref":             "registry.example.com/app:v1",
				"registry_credential": map[string]interface{}{"username": "robot", "password": "registry-token"},
			},
			"region": "nyc3",
			"size":   map[string]interface{}{"cpu": float64(2), "memory": float64(4096)},
		}

		var got map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if !reflect.DeepEqual(got, expected) {
			t.Errorf("CreateCheckpointFromImage body\n got=%#v\nwant=%#v", got, expected)
		}

		w.WriteHeader(http.StatusAccepted)
		fmt.Fprint(w, `{"checkpoint": {"id": "chk-2", "name": "app-v1", "oci_ref": "registry.example.com/app:v1", "region": "nyc3", "status": "CHECKPOINT_CREATING"}}`)
	})

	checkpoint, _, err := client.MicroVMs.CreateCheckpointFromImage(ctx, createRequest)
	if err != nil {
		t.Fatalf("MicroVMs.CreateCheckpointFromImage returned error: %v", err)
	}
	expected := &MicroVMCheckpoint{
		ID:     "chk-2",
		Name:   "app-v1",
		OCIRef: "registry.example.com/app:v1",
		Region: "nyc3",
		Status: MicroVMCheckpointStatusCreating,
	}
	if !reflect.DeepEqual(checkpoint, expected) {
		t.Errorf("MicroVMs.CreateCheckpointFromImage returned %+v, expected %+v", checkpoint, expected)
	}

	if s := createRequest.String(); strings.Contains(s, "registry-token") || !strings.Contains(s, `Username:"robot"`) {
		t.Errorf("String() must show the user name and hide the password, got %s", s)
	}
	if createRequest.Source.RegistryCredential.Password != "registry-token" {
		t.Error("String() must not change the request")
	}
}

func TestMicroVMs_CreateCheckpointFromImage_NilRequest(t *testing.T) {
	_, _, err := (&MicroVMsServiceOp{}).CreateCheckpointFromImage(ctx, nil)
	if err == nil {
		t.Fatal("expected error for nil request")
	}
	if _, ok := err.(*ArgError); !ok {
		t.Errorf("expected *ArgError, got %T: %v", err, err)
	}
}

func TestMicroVMs_GetCheckpoint(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/checkpoints/chk-1", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		fmt.Fprint(w, `{"checkpoint": {"id": "chk-1", "oci_ref": "registry.example.com/app:v1", "status": "CHECKPOINT_FAILED", "region": "nyc3", "failure_reason": "image pull failed"}}`)
	})

	checkpoint, _, err := client.MicroVMs.GetCheckpoint(ctx, "chk-1")
	if err != nil {
		t.Fatalf("MicroVMs.GetCheckpoint returned error: %v", err)
	}
	expected := &MicroVMCheckpoint{
		ID:            "chk-1",
		OCIRef:        "registry.example.com/app:v1",
		Status:        MicroVMCheckpointStatusFailed,
		Region:        "nyc3",
		FailureReason: "image pull failed",
	}
	if !reflect.DeepEqual(checkpoint, expected) {
		t.Errorf("MicroVMs.GetCheckpoint returned %+v, expected %+v", checkpoint, expected)
	}
}

func TestMicroVMs_GetCheckpoint_EmptyID(t *testing.T) {
	_, _, err := (&MicroVMsServiceOp{}).GetCheckpoint(ctx, "")
	if err == nil {
		t.Fatal("expected error for empty id")
	}
	if _, ok := err.(*ArgError); !ok {
		t.Errorf("expected *ArgError, got %T: %v", err, err)
	}
}

func TestMicroVMs_DeleteCheckpoint(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/checkpoints/chk-1", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodDelete)
		w.WriteHeader(http.StatusNoContent)
	})

	if _, err := client.MicroVMs.DeleteCheckpoint(ctx, "chk-1"); err != nil {
		t.Fatalf("MicroVMs.DeleteCheckpoint returned error: %v", err)
	}
}

func TestMicroVMs_DeleteCheckpoint_EmptyID(t *testing.T) {
	_, err := (&MicroVMsServiceOp{}).DeleteCheckpoint(ctx, "")
	if err == nil {
		t.Fatal("expected error for empty id")
	}
	if _, ok := err.(*ArgError); !ok {
		t.Errorf("expected *ArgError, got %T: %v", err, err)
	}
}

func TestMicroVMs_GetCreateOptions(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/options", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		fmt.Fprint(w, `{
			"default_region": "nyc1",
			"sizes": [{
				"cpu": 2,
				"memory": 4096,
				"disk": 80,
				"available": true,
				"regions": ["nyc1", "sfo3"],
				"pricing": {"price_per_hour": 0.0119, "price_per_month": 8.0}
			}],
			"features": [{"name": "microvm", "enabled": true}],
			"account_limits": {"max_concurrent_running": 10, "max_total_count": 25}
		}`)
	})

	opts, _, err := client.MicroVMs.GetCreateOptions(ctx)
	if err != nil {
		t.Fatalf("MicroVMs.GetCreateOptions returned error: %v", err)
	}

	expected := &MicroVMCreateOptions{
		DefaultRegion: "nyc1",
		Sizes: []MicroVMSizeOption{{
			CPU:       2,
			Memory:    4096,
			Disk:      80,
			Available: true,
			Regions:   []string{"nyc1", "sfo3"},
			Pricing:   &MicroVMSizePricing{PricePerHour: 0.0119, PricePerMonth: 8.0},
		}},
		Features: []MicroVMFeatureOption{{Name: "microvm", Enabled: true}},
		AccountLimits: &MicroVMAccountLimits{
			MaxConcurrentRunning: 10,
			MaxTotalCount:        25,
		},
	}
	if !reflect.DeepEqual(opts, expected) {
		t.Errorf("MicroVMs.GetCreateOptions returned %+v, expected %+v", opts, expected)
	}
}

func TestMicroVM_URN(t *testing.T) {
	md := MicroVM{ID: "aaa-111"}
	want := "do:microvm:aaa-111"
	if got := md.URN(); got != want {
		t.Errorf("MicroVM.URN = %q, expected %q", got, want)
	}
}

func TestMicroVMs_Exec(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/aaa-111/exec", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		var got MicroVMExecRequest
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		want := MicroVMExecRequest{Argv: []string{"echo", "hi"}, Cwd: "/app"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("request body = %+v, expected %+v", got, want)
		}
		fmt.Fprint(w, `{"stdout":"hi\n","stderr":"","exit_code":0}`)
	})

	result, _, err := client.MicroVMs.Exec(ctx, "aaa-111", &MicroVMExecRequest{
		Argv: []string{"echo", "hi"},
		Cwd:  "/app",
	})
	if err != nil {
		t.Fatalf("MicroVMs.Exec returned error: %v", err)
	}
	expected := &MicroVMExecResult{Stdout: "hi\n", Stderr: "", ExitCode: 0}
	if !reflect.DeepEqual(result, expected) {
		t.Errorf("MicroVMs.Exec returned %+v, expected %+v", result, expected)
	}
}

func TestMicroVMs_Exec_Truncated(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/aaa-111/exec", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		fmt.Fprint(w, `{"stdout":"partial","stderr":"","exit_code":0,"truncated":true}`)
	})

	result, _, err := client.MicroVMs.Exec(ctx, "aaa-111", &MicroVMExecRequest{
		Argv: []string{"yes"},
	})
	if err != nil {
		t.Fatalf("MicroVMs.Exec returned error: %v", err)
	}
	expected := &MicroVMExecResult{Stdout: "partial", Stderr: "", ExitCode: 0, Truncated: true}
	if !reflect.DeepEqual(result, expected) {
		t.Errorf("MicroVMs.Exec returned %+v, expected %+v", result, expected)
	}
}

func TestMicroVMs_Exec_NonZeroExit(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/aaa-111/exec", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		fmt.Fprint(w, `{"stdout":"","stderr":"boom\n","exit_code":7}`)
	})

	result, _, err := client.MicroVMs.Exec(ctx, "aaa-111", &MicroVMExecRequest{
		Argv: []string{"false"},
	})
	if err != nil {
		t.Fatalf("MicroVMs.Exec returned error for non-zero exit: %v", err)
	}
	expected := &MicroVMExecResult{Stdout: "", Stderr: "boom\n", ExitCode: 7}
	if !reflect.DeepEqual(result, expected) {
		t.Errorf("MicroVMs.Exec returned %+v, expected %+v", result, expected)
	}
}

func TestMicroVMs_Exec_EmptyID(t *testing.T) {
	_, _, err := (&MicroVMsServiceOp{}).Exec(ctx, "", &MicroVMExecRequest{Argv: []string{"true"}})
	if err == nil {
		t.Fatal("expected error for empty id")
	}
	if _, ok := err.(*ArgError); !ok {
		t.Errorf("expected *ArgError, got %T: %v", err, err)
	}
}

func TestMicroVMs_Exec_NilRequest(t *testing.T) {
	_, _, err := (&MicroVMsServiceOp{}).Exec(ctx, "aaa-111", nil)
	if err == nil {
		t.Fatal("expected error for nil request")
	}
	if _, ok := err.(*ArgError); !ok {
		t.Errorf("expected *ArgError, got %T: %v", err, err)
	}
}

func TestMicroVMs_Exec_EmptyArgv(t *testing.T) {
	_, _, err := (&MicroVMsServiceOp{}).Exec(ctx, "aaa-111", &MicroVMExecRequest{})
	if err == nil {
		t.Fatal("expected error for empty argv")
	}
	if _, ok := err.(*ArgError); !ok {
		t.Errorf("expected *ArgError, got %T: %v", err, err)
	}
}

func TestMicroVMs_Exec_Forbidden(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/aaa-111/exec", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"id":"forbidden","message":"exec_pty feature gate is off"}`)
	})

	result, resp, err := client.MicroVMs.Exec(ctx, "aaa-111", &MicroVMExecRequest{
		Argv: []string{"true"},
	})
	if err == nil {
		t.Fatal("expected error for 403")
	}
	if result != nil {
		t.Errorf("expected nil result on error, got %+v", result)
	}
	if resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Errorf("expected Response with StatusForbidden, got %+v", resp)
	}
	if _, ok := err.(*ErrorResponse); !ok {
		t.Errorf("expected *ErrorResponse, got %T: %v", err, err)
	}
}

func TestMicroVMs_ConsoleURL(t *testing.T) {
	setup()
	defer teardown()

	got, err := client.MicroVMs.ConsoleURL("aaa-111", nil)
	if err != nil {
		t.Fatalf("ConsoleURL returned error: %v", err)
	}
	want := "ws://" + client.BaseURL.Host + "/v2/microvms/aaa-111/console"
	if got != want {
		t.Errorf("ConsoleURL = %q, expected %q", got, want)
	}
}

func TestMicroVMs_ConsoleURL_WithSize(t *testing.T) {
	setup()
	defer teardown()

	got, err := client.MicroVMs.ConsoleURL("aaa-111", &MicroVMConsoleOptions{Rows: 40, Cols: 120})
	if err != nil {
		t.Fatalf("ConsoleURL returned error: %v", err)
	}
	want := "ws://" + client.BaseURL.Host + "/v2/microvms/aaa-111/console?cols=120&rows=40"
	if got != want {
		t.Errorf("ConsoleURL = %q, expected %q", got, want)
	}
}

func TestMicroVMs_ConsoleURL_HTTPS(t *testing.T) {
	c := NewClient(nil)
	got, err := c.MicroVMs.ConsoleURL("aaa-111", nil)
	if err != nil {
		t.Fatalf("ConsoleURL returned error: %v", err)
	}
	want := "wss://api.digitalocean.com/v2/microvms/aaa-111/console"
	if got != want {
		t.Errorf("ConsoleURL = %q, expected %q", got, want)
	}
}

func TestMicroVMs_ConsoleURL_EmptyID(t *testing.T) {
	_, err := (&MicroVMsServiceOp{client: NewClient(nil)}).ConsoleURL("", nil)
	if err == nil {
		t.Fatal("expected error for empty id")
	}
	if _, ok := err.(*ArgError); !ok {
		t.Errorf("expected *ArgError, got %T: %v", err, err)
	}
}

func TestMicroVMs_PortForwardURL(t *testing.T) {
	setup()
	defer teardown()

	got, err := client.MicroVMs.PortForwardURL("aaa-111", 8080)
	if err != nil {
		t.Fatalf("PortForwardURL returned error: %v", err)
	}
	want := "ws://" + client.BaseURL.Host + "/v2/microvms/aaa-111/port_forward?port=8080"
	if got != want {
		t.Errorf("PortForwardURL = %q, expected %q", got, want)
	}

	got, err = NewClient(nil).MicroVMs.PortForwardURL("aaa-111", 80)
	if err != nil {
		t.Fatalf("PortForwardURL returned error: %v", err)
	}
	want = "wss://api.digitalocean.com/v2/microvms/aaa-111/port_forward?port=80"
	if got != want {
		t.Errorf("PortForwardURL = %q, expected %q", got, want)
	}
}

func TestMicroVMs_PortForwardURL_InvalidArgs(t *testing.T) {
	c := NewClient(nil)
	for _, tc := range []struct {
		id   string
		port int
	}{
		{"aaa-111", 0},
		{"aaa-111", 65536},
		{"aaa-111", -1},
		{"", 80},
	} {
		_, err := c.MicroVMs.PortForwardURL(tc.id, tc.port)
		if _, ok := err.(*ArgError); !ok {
			t.Errorf("PortForwardURL(%q, %d): expected *ArgError, got %T: %v", tc.id, tc.port, err, err)
		}
	}
}

func TestMarshalMicroVMConsoleResize(t *testing.T) {
	got, err := MarshalMicroVMConsoleResize(24, 80)
	if err != nil {
		t.Fatalf("MarshalMicroVMConsoleResize: %v", err)
	}
	want := `{"resize":{"rows":24,"cols":80}}`
	if string(got) != want {
		t.Errorf("got %s, expected %s", got, want)
	}
}

func TestParseMicroVMConsoleControl(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want *MicroVMConsoleControl
	}{
		{
			name: "error",
			in:   `{"error":{"code":"dial_failed","message":"no endpoint"}}`,
			want: &MicroVMConsoleControl{Error: &MicroVMConsoleError{Code: MicroVMConsoleErrDialFailed, Message: "no endpoint"}},
		},
		{
			name: "exit",
			in:   `{"exit":{"code":0}}`,
			want: &MicroVMConsoleControl{Exit: &MicroVMConsoleExit{Code: 0}},
		},
		{
			name: "status",
			in:   `{"status":{"state":"resuming"}}`,
			want: &MicroVMConsoleControl{Status: &MicroVMConsoleStatus{State: "resuming"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseMicroVMConsoleControl([]byte(tc.in))
			if err != nil {
				t.Fatalf("ParseMicroVMConsoleControl: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, expected %+v", got, tc.want)
			}
		})
	}
}

func TestParseMicroVMConsoleControl_Unrecognized(t *testing.T) {
	_, err := ParseMicroVMConsoleControl([]byte(`{"resize":{"rows":1,"cols":1}}`))
	if err == nil {
		t.Fatal("expected error for unrecognized control frame")
	}
}

func TestMicroVMs_UploadFile(t *testing.T) {
	setup()
	defer teardown()

	content := []byte("hello, microvm")
	sum := sha256.Sum256(content)
	digest := hex.EncodeToString(sum[:])

	mux.HandleFunc("/v2/microvms/aaa-111/files", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPut)
		q := r.URL.Query()
		for k, want := range map[string]string{"path": "/app/config.json", "mode": "0600", "uid": "1000", "gid": "1000", "sha256": digest} {
			if got := q.Get(k); got != want {
				t.Errorf("query %s = %q, expected %q", k, got, want)
			}
		}
		if got := r.Header.Get("Content-Type"); got != "application/octet-stream" {
			t.Errorf("Content-Type = %q", got)
		}
		if r.ContentLength != int64(len(content)) {
			t.Errorf("Content-Length = %d, expected %d", r.ContentLength, len(content))
		}
		body, _ := io.ReadAll(r.Body)
		if !bytes.Equal(body, content) {
			t.Errorf("body = %q, expected %q", body, content)
		}
		w.Header().Set("X-Checksum-Sha256", digest)
		fmt.Fprintf(w, `{"path":"/app/config.json","size_bytes":%d,"sha256":%q,"mode":"0600","uid":1000,"gid":1000}`, len(content), digest)
	})

	uid, gid := uint32(1000), uint32(1000)
	// A non-seekable reader: Size is what sets Content-Length.
	body := io.MultiReader(bytes.NewReader(content[:5]), bytes.NewReader(content[5:]))
	info, _, err := client.MicroVMs.UploadFile(ctx, "aaa-111", &MicroVMFileUploadRequest{
		Path:   "/app/config.json",
		Body:   body,
		Size:   int64(len(content)),
		Mode:   "0600",
		UID:    &uid,
		GID:    &gid,
		SHA256: digest,
	})
	if err != nil {
		t.Fatalf("MicroVMs.UploadFile returned error: %v", err)
	}
	expected := &MicroVMFileInfo{Path: "/app/config.json", SizeBytes: uint64(len(content)), SHA256: digest, Mode: "0600", UID: 1000, GID: 1000}
	if !reflect.DeepEqual(info, expected) {
		t.Errorf("MicroVMs.UploadFile returned %+v, expected %+v", info, expected)
	}
}

func TestMicroVMs_UploadFile_InMemoryBodyNeedsNoSize(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/aaa-111/files", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPut)
		if r.ContentLength != 3 {
			t.Errorf("Content-Length = %d, expected 3", r.ContentLength)
		}
		if q := r.URL.Query(); q.Has("mode") || q.Has("uid") || q.Has("gid") || q.Has("sha256") {
			t.Errorf("unexpected optional query params: %v", q)
		}
		fmt.Fprint(w, `{"path":"/tmp/x","size_bytes":3,"sha256":"abc","mode":"0644","uid":0,"gid":0}`)
	})

	info, _, err := client.MicroVMs.UploadFile(ctx, "aaa-111", &MicroVMFileUploadRequest{
		Path: "/tmp/x",
		Body: bytes.NewReader([]byte("abc")),
	})
	if err != nil {
		t.Fatalf("MicroVMs.UploadFile returned error: %v", err)
	}
	if info.Mode != "0644" || info.SizeBytes != 3 {
		t.Errorf("MicroVMs.UploadFile returned %+v", info)
	}
}

func TestMicroVMs_UploadFile_EmptyBody(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/aaa-111/files", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPut)
		if r.ContentLength != 0 {
			t.Errorf("Content-Length = %d, expected 0", r.ContentLength)
		}
		if r.TransferEncoding != nil {
			t.Errorf("unexpected Transfer-Encoding %v", r.TransferEncoding)
		}
		fmt.Fprint(w, `{"path":"/tmp/empty","size_bytes":0,"sha256":"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855","mode":"0644","uid":0,"gid":0}`)
	})

	info, _, err := client.MicroVMs.UploadFile(ctx, "aaa-111", &MicroVMFileUploadRequest{Path: "/tmp/empty"})
	if err != nil {
		t.Fatalf("MicroVMs.UploadFile returned error: %v", err)
	}
	if info.SizeBytes != 0 {
		t.Errorf("SizeBytes = %d, expected 0", info.SizeBytes)
	}
}

func TestMicroVMs_UploadFile_ArgErrors(t *testing.T) {
	setup()
	defer teardown()

	uid := uint32(1)
	cases := map[string]struct {
		id  string
		req *MicroVMFileUploadRequest
	}{
		"empty id":        {"", &MicroVMFileUploadRequest{Path: "/x", Body: bytes.NewReader([]byte("a"))}},
		"nil request":     {"aaa-111", nil},
		"empty path":      {"aaa-111", &MicroVMFileUploadRequest{Body: bytes.NewReader([]byte("a"))}},
		"negative size":   {"aaa-111", &MicroVMFileUploadRequest{Path: "/x", Body: bytes.NewReader([]byte("a")), Size: -1}},
		"uid without gid": {"aaa-111", &MicroVMFileUploadRequest{Path: "/x", Body: bytes.NewReader([]byte("a")), UID: &uid}},
		"unsized stream":  {"aaa-111", &MicroVMFileUploadRequest{Path: "/x", Body: io.MultiReader(bytes.NewReader([]byte("a")))}},
	}
	for name, tc := range cases {
		if _, _, err := client.MicroVMs.UploadFile(ctx, tc.id, tc.req); err == nil {
			t.Errorf("%s: expected an argument error", name)
		} else if _, ok := err.(*ArgError); !ok {
			t.Errorf("%s: expected *ArgError, got %T: %v", name, err, err)
		}
	}
}

func TestMicroVMs_UploadFile_ChecksumMismatch(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/aaa-111/files", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPut)
		w.WriteHeader(http.StatusUnprocessableEntity)
		fmt.Fprint(w, `{"id":"CHECKSUM_MISMATCH","message":"body sha256 does not match"}`)
	})

	_, resp, err := client.MicroVMs.UploadFile(ctx, "aaa-111", &MicroVMFileUploadRequest{
		Path: "/tmp/x", Body: bytes.NewReader([]byte("abc")), SHA256: "0000",
	})
	if err == nil {
		t.Fatal("expected an error")
	}
	if resp == nil || resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("expected a 422 response, got %+v", resp)
	}
	if !strings.Contains(err.Error(), "body sha256 does not match") {
		t.Errorf("error = %v", err)
	}
}

func TestMicroVMs_DownloadFile(t *testing.T) {
	setup()
	defer teardown()

	content := []byte("downloaded bytes")
	sum := sha256.Sum256(content)
	digest := hex.EncodeToString(sum[:])

	mux.HandleFunc("/v2/microvms/aaa-111/files", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		if got := r.URL.Query().Get("path"); got != "/etc/hostname" {
			t.Errorf("query path = %q", got)
		}
		if got := r.Header.Get("Accept"); got != "application/octet-stream" {
			t.Errorf("Accept = %q", got)
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.Itoa(len(content)))
		w.Header().Set("X-Checksum-Sha256", digest)
		w.Write(content)
	})

	dl, _, err := client.MicroVMs.DownloadFile(ctx, "aaa-111", "/etc/hostname")
	if err != nil {
		t.Fatalf("MicroVMs.DownloadFile returned error: %v", err)
	}
	defer dl.Body.Close()
	if dl.SizeBytes != int64(len(content)) || dl.SHA256 != digest {
		t.Errorf("download meta = %+v", dl)
	}
	got, err := io.ReadAll(dl.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if !bytes.Equal(got, content) {
		t.Errorf("body = %q, expected %q", got, content)
	}
}

func TestMicroVMs_DownloadFile_ChecksumMismatch(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/aaa-111/files", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Checksum-Sha256", strings.Repeat("0", 64))
		w.Write([]byte("not what was announced"))
	})

	dl, _, err := client.MicroVMs.DownloadFile(ctx, "aaa-111", "/etc/hostname")
	if err != nil {
		t.Fatalf("MicroVMs.DownloadFile returned error: %v", err)
	}
	defer dl.Body.Close()
	_, err = io.ReadAll(dl.Body)
	if !errors.Is(err, ErrMicroVMFileChecksum) {
		t.Fatalf("expected ErrMicroVMFileChecksum, got %v", err)
	}
}

func TestMicroVMs_DownloadFile_APIError(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/aaa-111/files", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		fmt.Fprint(w, `{"id":"NOT_A_REGULAR_FILE","message":"path is a directory"}`)
	})

	dl, resp, err := client.MicroVMs.DownloadFile(ctx, "aaa-111", "/etc")
	if err == nil {
		dl.Body.Close()
		t.Fatal("expected an error")
	}
	if resp == nil || resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected a 409 response, got %+v", resp)
	}
	if dl != nil {
		t.Errorf("expected nil download on error, got %+v", dl)
	}

	for name, args := range map[string][2]string{"empty id": {"", "/x"}, "empty path": {"aaa-111", ""}} {
		if _, _, err := client.MicroVMs.DownloadFile(ctx, args[0], args[1]); err == nil {
			t.Errorf("%s: expected an argument error", name)
		}
	}
}

func TestMicroVMs_ListImageCategories(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/microvm_image_categories", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		fmt.Fprint(w, `{"categories": [{"slug": "databases", "name": "Databases", "description": "Data stores."}]}`)
	})

	categories, _, err := client.MicroVMs.ListImageCategories(ctx)
	if err != nil {
		t.Fatalf("MicroVMs.ListImageCategories returned error: %v", err)
	}

	expected := []MicroVMImageCategory{{Slug: "databases", Name: "Databases", Description: "Data stores."}}
	if !reflect.DeepEqual(categories, expected) {
		t.Errorf("MicroVMs.ListImageCategories returned %+v, expected %+v", categories, expected)
	}
}

func TestMicroVMs_ListImages(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/microvm_images", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		q := r.URL.Query()
		for k, want := range map[string]string{"category": "databases", "arch": "x86_64", "page": "2", "per_page": "10"} {
			if got := q.Get(k); got != want {
				t.Errorf("%s query = %q, expected %q", k, got, want)
			}
		}
		fmt.Fprint(w, `{
			"microvm_images": [{
				"slug": "postgres-17",
				"arch": "x86_64",
				"version": "17.4-r3",
				"published_at": "2026-12-01T10:00:00Z",
				"details": {
					"name": "PostgreSQL 17",
					"category": "databases",
					"upstream": {"project": "PostgreSQL", "license": "PostgreSQL"},
					"ports": [{"port": 5432, "protocol": "tcp"}],
					"env": [{"name": "POSTGRES_PASSWORD", "description": "Superuser password"}]
				},
				"create": {
					"defaults": {
						"size": {"cpu": 2, "memory": 4096},
						"http_port": 8080,
						"http_protocol": "http2",
						"ports": [5432],
						"egress_policy": {"default_action": "deny", "rules": [{"domain": "api.example.com"}]}
					},
					"requirements": {
						"min_size": {"cpu": 1, "memory": 2048, "disk": 50},
						"regions": ["nyc1", "mkc1"],
						"required_env": [{"name": "POSTGRES_PASSWORD"}],
						"privileged": true
					}
				}
			}],
			"links": {"pages": {"next": "https://api.digitalocean.com/v2/microvms/microvm_images?page=3"}},
			"meta": {"total": 21}
		}`)
	})

	images, resp, err := client.MicroVMs.ListImages(ctx, &ListMicroVMImagesOptions{
		ListOptions: ListOptions{Page: 2, PerPage: 10},
		Category:    "databases",
		Arch:        "x86_64",
	})
	if err != nil {
		t.Fatalf("MicroVMs.ListImages returned error: %v", err)
	}

	expected := []MicroVMImage{{
		Slug:        "postgres-17",
		Arch:        "x86_64",
		Version:     "17.4-r3",
		PublishedAt: "2026-12-01T10:00:00Z",
		Details: MicroVMImageDetails{
			Name:     "PostgreSQL 17",
			Category: "databases",
			Upstream: &MicroVMImageUpstream{Project: "PostgreSQL", License: "PostgreSQL"},
			Ports:    []MicroVMImagePort{{Port: 5432, Protocol: "tcp"}},
			Env:      []MicroVMImageEnvVar{{Name: "POSTGRES_PASSWORD", Description: "Superuser password"}},
		},
		Create: MicroVMImageCreateInfo{
			Defaults: MicroVMImageCreateDefaults{
				Size:         &MicroVMSizeRequest{CPU: 2, Memory: 4096},
				HTTPPort:     8080,
				HTTPProtocol: "http2",
				Ports:        []int{5432},
				EgressPolicy: &MicroVMEgressPolicy{
					DefaultAction: "deny",
					Rules:         []MicroVMEgressRule{{Domain: "api.example.com"}},
				},
			},
			Requirements: MicroVMImageCreateRequirements{
				MinSize:     &MicroVMSize{CPU: 1, Memory: 2048, Disk: 50},
				Regions:     []string{"nyc1", "mkc1"},
				RequiredEnv: []MicroVMImageRequiredEnv{{Name: "POSTGRES_PASSWORD"}},
				Privileged:  true,
			},
		},
	}}
	if !reflect.DeepEqual(images, expected) {
		t.Errorf("MicroVMs.ListImages returned %+v, expected %+v", images, expected)
	}

	if resp.Meta == nil || resp.Meta.Total != 21 {
		t.Errorf("MicroVMs.ListImages Meta not propagated: %+v", resp.Meta)
	}
	if resp.Links == nil || resp.Links.Pages == nil || resp.Links.Pages.Next == "" {
		t.Errorf("MicroVMs.ListImages Links not propagated: %+v", resp.Links)
	}
}

func TestMicroVMs_ListImages_NoOptions(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/microvm_images", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		if r.URL.RawQuery != "" {
			t.Errorf("unexpected query = %q", r.URL.RawQuery)
		}
		fmt.Fprint(w, `{"microvm_images": [], "meta": {"total": 0}}`)
	})

	images, _, err := client.MicroVMs.ListImages(ctx, nil)
	if err != nil {
		t.Fatalf("MicroVMs.ListImages returned error: %v", err)
	}
	if len(images) != 0 {
		t.Errorf("MicroVMs.ListImages returned %+v, expected none", images)
	}
}

func TestMicroVMs_GetImage(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/microvm_images/postgres-17", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		if got, want := r.URL.Query().Get("arch"), "x86_64"; got != want {
			t.Errorf("arch query = %q, expected %q", got, want)
		}
		fmt.Fprint(w, `{
			"microvm_image": {
				"slug": "postgres-17",
				"arch": "x86_64",
				"version": "17.4-r3",
				"versions": [
					{"version": "17.4-r3", "published_at": "2026-12-01T10:00:00Z", "changelog": {"upstream_version": {"from": "17.4-r2", "to": "17.4-r3"}}},
					{"version": "17.4-r2"}
				],
				"details": {"name": "PostgreSQL 17", "category": "databases"},
				"create": {
					"defaults": {"size": {"cpu": 2, "memory": 4096}},
					"requirements": {"regions": ["nyc1"], "privileged": false}
				}
			}
		}`)
	})

	image, _, err := client.MicroVMs.GetImage(ctx, "postgres-17", &GetMicroVMImageOptions{Arch: "x86_64"})
	if err != nil {
		t.Fatalf("MicroVMs.GetImage returned error: %v", err)
	}

	if image.Slug != "postgres-17" || len(image.Versions) != 2 {
		t.Fatalf("MicroVMs.GetImage returned %+v", image)
	}
	if got, want := string(image.Versions[0].Changelog), `{"upstream_version": {"from": "17.4-r2", "to": "17.4-r3"}}`; got != want {
		t.Errorf("changelog = %s, expected %s", got, want)
	}
	if image.Versions[1].Changelog != nil {
		t.Errorf("changelog of the second version = %s, expected none", image.Versions[1].Changelog)
	}
	if image.Create.Defaults.Size == nil || image.Create.Defaults.Size.CPU != 2 {
		t.Errorf("default size = %+v", image.Create.Defaults.Size)
	}
}

func TestMicroVMs_GetImage_EscapesSlug(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/microvms/microvm_images/python-3.14", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		if r.URL.RawQuery != "" {
			t.Errorf("unexpected query = %q", r.URL.RawQuery)
		}
		fmt.Fprint(w, `{"microvm_image": {"slug": "python-3.14"}}`)
	})

	image, _, err := client.MicroVMs.GetImage(ctx, "python-3.14", nil)
	if err != nil {
		t.Fatalf("MicroVMs.GetImage returned error: %v", err)
	}
	if image.Slug != "python-3.14" {
		t.Errorf("MicroVMs.GetImage returned %+v", image)
	}
}

func TestMicroVMs_GetImage_EmptySlug(t *testing.T) {
	setup()
	defer teardown()

	if _, _, err := client.MicroVMs.GetImage(ctx, "", nil); err == nil {
		t.Error("expected an argument error")
	}
}
