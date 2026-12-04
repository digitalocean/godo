package godo

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"testing"
	"time"
)

const sandboxWorkspaceJSON = `{"workspace_id":"ws-1","name":"data","size_limit_gib":5,"state":"WORKSPACE_STATE_ATTACHED","attached_sandbox_id":"sb-1","last_saved_at":"2026-11-20T13:00:00Z","created_at":"2026-11-20T12:00:00Z"}`

func sandboxWorkspaceWant() *SandboxWorkspace {
	return &SandboxWorkspace{
		ID: "ws-1", Name: "data", SizeLimitGiB: 5, State: SandboxWorkspaceStateAttached, AttachedSandboxID: "sb-1",
		LastSavedAt: Timestamp{time.Date(2026, 11, 20, 13, 0, 0, 0, time.UTC)},
		CreatedAt:   Timestamp{time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)},
	}
}

func TestSandboxes_CreateWorkspace(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes/workspaces", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		var got map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&got)
		want := map[string]interface{}{"name": "data", "size_limit_gib": float64(5)}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("request body = %+v, expected %+v", got, want)
		}
		w.WriteHeader(http.StatusCreated)
		fmt.Fprintf(w, `{"workspace":%s}`, sandboxWorkspaceJSON)
	})

	ws, _, err := client.Sandboxes.CreateWorkspace(ctx, &SandboxWorkspaceCreateRequest{Name: "data", SizeLimitGiB: 5})
	if err != nil || !reflect.DeepEqual(ws, sandboxWorkspaceWant()) {
		t.Fatalf("CreateWorkspace returned %+v, %v", ws, err)
	}
	if _, _, err := client.Sandboxes.CreateWorkspace(ctx, nil); err == nil {
		t.Error("a nil request returned no error")
	}
}

func TestSandboxes_GetWorkspace(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes/workspaces/ws-1", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		fmt.Fprintf(w, `{"workspace":%s}`, sandboxWorkspaceJSON)
	})

	ws, _, err := client.Sandboxes.GetWorkspace(ctx, "ws-1")
	if err != nil || !reflect.DeepEqual(ws, sandboxWorkspaceWant()) {
		t.Fatalf("GetWorkspace returned %+v, %v", ws, err)
	}
	if _, _, err := client.Sandboxes.GetWorkspace(ctx, ""); err == nil {
		t.Error("an empty workspace id returned no error")
	}
}

func TestSandboxes_ListWorkspaces(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes/workspaces", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		testFormValues(t, r, map[string]string{"state": "WORKSPACE_STATE_AVAILABLE", "page_size": "1", "page_token": "t1"})
		fmt.Fprintf(w, `{"workspaces":[%s],"next_page_token":"t2"}`, sandboxWorkspaceJSON)
	})

	list, _, err := client.Sandboxes.ListWorkspaces(ctx, &SandboxWorkspaceListOptions{State: SandboxWorkspaceStateAvailable, PageSize: 1, PageToken: "t1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Workspaces) != 1 || !reflect.DeepEqual(&list.Workspaces[0], sandboxWorkspaceWant()) || list.NextPageToken != "t2" {
		t.Errorf("ListWorkspaces returned %+v", list)
	}
}

func TestSandboxes_DeleteWorkspace(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes/workspaces/ws-1", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodDelete)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/v2/sandboxes/workspaces/busy", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		fmt.Fprint(w, `{"id":"conflict","message":"attached"}`)
	})

	if _, err := client.Sandboxes.DeleteWorkspace(ctx, "ws-1"); err != nil {
		t.Errorf("DeleteWorkspace returned %v", err)
	}
	if resp, err := client.Sandboxes.DeleteWorkspace(ctx, "busy"); err == nil || resp.StatusCode != http.StatusConflict {
		t.Errorf("DeleteWorkspace of an attached workspace returned %v, %v", resp, err)
	}
	if _, err := client.Sandboxes.DeleteWorkspace(ctx, ""); err == nil {
		t.Error("an empty workspace id returned no error")
	}
}

func TestSandboxCreateRequest_WorkspaceID(t *testing.T) {
	b, _ := json.Marshal(&SandboxCreateRequest{Template: "t", SizeSlug: "s", WorkspaceID: "ws-1"})
	var got map[string]interface{}
	_ = json.Unmarshal(b, &got)
	if got["workspace_id"] != "ws-1" {
		t.Errorf("body = %s", b)
	}
	b, _ = json.Marshal(&SandboxCreateRequest{Template: "t", SizeSlug: "s"})
	if string(b) != `{"template":"t","size_slug":"s"}` {
		t.Errorf("body = %s", b)
	}
}
