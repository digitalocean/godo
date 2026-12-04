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

func wsJSON(id string, state godo.SandboxWorkspaceState) string {
	return fmt.Sprintf(`{"workspace_id":%q,"name":"data","size_limit_gib":1,"state":%q,"attached_sandbox_id":"","created_at":"2026-11-20T12:00:00Z"}`, id, state)
}

func TestCreateWorkspaceSendsOptionsAndValidatesThem(t *testing.T) {
	a, c := newAPI(t)
	ctx := context.Background()
	a.handlers["POST /v2/sandboxes/workspaces"] = reply(201, `{"workspace":`+wsJSON("ws-1", godo.SandboxWorkspaceStateCreating)+`}`)

	ws, err := c.CreateWorkspace(ctx, sandbox.CreateWorkspaceParams{SizeLimitGiB: 1, Name: "data"})
	if err != nil {
		t.Fatal(err)
	}
	if ws.ID() != "ws-1" || ws.Name() != "data" || ws.State() != godo.SandboxWorkspaceStateCreating || ws.AttachedSandboxID() != "" {
		t.Errorf("workspace = %+v", ws.Info)
	}
	body := a.bodies[len(a.bodies)-1]
	if body["name"] != "data" || body["size_limit_gib"] != float64(1) {
		t.Errorf("body = %+v", body)
	}

	calls := len(a.calls)
	for _, n := range []int{0, -1, 101} {
		if _, err := c.CreateWorkspace(ctx, sandbox.CreateWorkspaceParams{SizeLimitGiB: n}); err == nil {
			t.Errorf("SizeLimitGiB %d returned no error", n)
		}
	}
	if len(a.calls) != calls {
		t.Errorf("a request was sent for an invalid size: %v", a.calls[calls:])
	}
}

func TestCreateWithWorkspaceID(t *testing.T) {
	a, c := newAPI(t)
	ctx := context.Background()
	a.handlers["POST /v2/sandboxes"] = reply(201, `{"sandbox":{"sandbox_id":"sb-1","template":"coding-base","state":"SANDBOX_STATE_RUNNING","workspace_id":"ws-1","created_at":"2026-11-20T12:00:00Z"}}`)

	sb, err := c.Create(ctx, &sandbox.CreateParams{WorkspaceID: "ws-1"})
	if err != nil {
		t.Fatal(err)
	}
	if a.bodies[0]["workspace_id"] != "ws-1" || sb.WorkspaceID() != "ws-1" {
		t.Errorf("body = %+v, WorkspaceID = %q", a.bodies[0], sb.WorkspaceID())
	}

	mounts := []godo.SandboxMount{{Path: "/workspace/d", Bucket: "b", Endpoint: "https://nyc3.digitaloceanspaces.com", AccessKey: "k", SecretKey: "s"}}
	for _, p := range []*sandbox.CreateParams{
		{WorkspaceID: "ws-1", RestoreFromSnapshotID: "snap-1"},
		{WorkspaceID: "ws-1", Mounts: mounts},
	} {
		if _, err := c.Create(ctx, p); err == nil || !strings.Contains(err.Error(), "WorkspaceID cannot be combined") {
			t.Errorf("%+v returned %v", p, err)
		}
	}
	if len(a.calls) != 1 {
		t.Errorf("a request was sent for an invalid combination: %v", a.calls)
	}
}

func TestWorkspaceGetRefreshDelete(t *testing.T) {
	a, c := newAPI(t)
	ctx := context.Background()
	a.handlers["GET /v2/sandboxes/workspaces/ws-1"] = reply(200, `{"workspace":`+wsJSON("ws-1", godo.SandboxWorkspaceStateAvailable)+`}`)
	a.handlers["DELETE /v2/sandboxes/workspaces/ws-1"] = reply(204, ``)
	a.handlers["DELETE /v2/sandboxes/workspaces/gone"] = reply(404, `{"id":"not_found","message":"gone"}`)
	a.handlers["DELETE /v2/sandboxes/workspaces/busy"] = reply(409, `{"id":"conflict","message":"attached"}`)

	ws, err := c.GetWorkspace(ctx, "ws-1")
	if err != nil || ws.State() != godo.SandboxWorkspaceStateAvailable {
		t.Fatalf("GetWorkspace = %+v, %v", ws, err)
	}
	if err := ws.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if deleted, err := ws.Delete(ctx); err != nil || !deleted {
		t.Fatalf("Delete = %v, %v", deleted, err)
	}
	if deleted, err := c.DeleteWorkspace(ctx, "gone"); err != nil || deleted {
		t.Errorf("DeleteWorkspace = %v, %v; expected false, nil", deleted, err)
	}
	if _, err := c.DeleteWorkspace(ctx, "busy"); !sandbox.IsConflict(err) {
		t.Errorf("DeleteWorkspace of an attached workspace returned %v; expected a conflict", err)
	}
}

func TestListWorkspacesPagesAndFilters(t *testing.T) {
	a, c := newAPI(t)
	var queries []string
	a.handlers["GET /v2/sandboxes/workspaces"] = func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.RawQuery)
		if r.URL.Query().Get("page_token") == "" {
			fmt.Fprint(w, `{"workspaces":[`+wsJSON("a", godo.SandboxWorkspaceStateAvailable)+`],"next_page_token":"t2"}`)
			return
		}
		fmt.Fprint(w, `{"workspaces":[`+wsJSON("b", godo.SandboxWorkspaceStateAvailable)+`]}`)
	}
	pages := c.ListWorkspaces(&sandbox.ListWorkspacesParams{State: godo.SandboxWorkspaceStateAvailable, Limit: 1})
	var ids []string
	for ws, err := range pages.All(context.Background()) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, ws.ID())
	}
	if strings.Join(ids, ",") != "a,b" || pages.HasNext() {
		t.Errorf("ids = %v, HasNext = %v", ids, pages.HasNext())
	}
	if !strings.Contains(queries[0], "state=WORKSPACE_STATE_AVAILABLE") || !strings.Contains(queries[0], "page_size=1") || !strings.Contains(queries[1], "page_token=t2") {
		t.Errorf("queries = %v", queries)
	}
}

func TestWorkspaceWaitUntilAvailable(t *testing.T) {
	a, c := newAPI(t)
	ctx := context.Background()
	opts := &sandbox.WaitOptions{Timeout: 5 * time.Second, PollInterval: 5 * time.Millisecond}

	states := []godo.SandboxWorkspaceState{godo.SandboxWorkspaceStateReleasing, godo.SandboxWorkspaceStateAvailable}
	i := 0
	a.handlers["GET /v2/sandboxes/workspaces/ws-1"] = func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"workspace":`+wsJSON("ws-1", states[min(i, len(states)-1)])+`}`)
		i++
	}
	a.handlers["POST /v2/sandboxes/workspaces"] = reply(201, `{"workspace":`+wsJSON("ws-1", godo.SandboxWorkspaceStateCreating)+`}`)
	ws, err := c.CreateWorkspace(ctx, sandbox.CreateWorkspaceParams{SizeLimitGiB: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := ws.WaitUntilAvailable(ctx, opts); err != nil || ws.State() != godo.SandboxWorkspaceStateAvailable {
		t.Fatalf("WaitUntilAvailable = %v, state %s", err, ws.State())
	}

	a.handlers["GET /v2/sandboxes/workspaces/bad"] = reply(200, `{"workspace":`+wsJSON("bad", godo.SandboxWorkspaceStateFailed)+`}`)
	bad, _ := c.GetWorkspace(ctx, "bad")
	if err := bad.WaitUntilAvailable(ctx, opts); err == nil || !strings.Contains(err.Error(), "WORKSPACE_STATE_FAILED") {
		t.Errorf("failed workspace returned %v", err)
	}

	a.handlers["GET /v2/sandboxes/workspaces/slow"] = reply(200, `{"workspace":`+wsJSON("slow", godo.SandboxWorkspaceStateReleasing)+`}`)
	slow, _ := c.GetWorkspace(ctx, "slow")
	err = slow.WaitUntilAvailable(ctx, &sandbox.WaitOptions{Timeout: 50 * time.Millisecond, PollInterval: 10 * time.Millisecond})
	if err == nil || !strings.Contains(err.Error(), "was not available in time") {
		t.Errorf("slow workspace returned %v", err)
	}
}
