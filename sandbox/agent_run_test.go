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

func sseEvent(id, runID, kind, data string) string {
	return fmt.Sprintf("id: %s\ndata: {\"event_id\":%q,\"run_id\":%q,\"session_id\":\"s-1\",\"type\":%q,\"data\":%s}\n\n", id, id, runID, kind, data)
}

func serveRun(a *api, events ...string) {
	a.handlers["POST "+sandboxes+"/sb-1/agent/runs"] = reply(200, `{"run_id":"run-1"}`)
	a.handlers["GET "+sandboxes+"/sb-1/agent/events"] = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, strings.Join(events, ""))
	}
}

func TestRunStreamsTextAndReturnsTheResult(t *testing.T) {
	a, box := newAgent(t)
	serveRun(a,
		sseEvent("e0", "run-0", "run.token_delta", `{"text":"old"}`),
		sseEvent("e1", "run-1", "run.token_delta", `{"text":"Hel"}`),
		sseEvent("e2", "run-1", "run.token_delta", `{"text":"lo"}`),
		sseEvent("e3", "run-1", "run.completed", `{"total_tokens_in":10,"total_tokens_out":4,"run_cost_micros":7}`),
	)
	var seen []string
	res, err := box.Agent.Run(context.Background(), "hi", &sandbox.AgentRunOptions{OnText: func(s string) { seen = append(seen, s) }})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Completed || res.RunID != "run-1" || res.Text != "Hello" || strings.Join(seen, "|") != "Hel|lo" ||
		res.Usage == nil || res.Usage.TokensIn != 10 || res.Usage.TokensOut != 4 || res.Usage.CostMicros != 7 {
		t.Errorf("result = %+v usage %+v", res, res.Usage)
	}
	if a.bodies[len(a.bodies)-1]["text"] != "hi" {
		t.Errorf("input body = %v", a.bodies[len(a.bodies)-1])
	}
}

func TestRunReportsAFailedRunAsAResult(t *testing.T) {
	a, box := newAgent(t)
	serveRun(a, sseEvent("e1", "run-1", "run.failed", `{"code":3,"message":"model error"}`))
	res, err := box.Agent.Run(context.Background(), "hi", nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Completed || res.Error == nil || res.Error.Code != 3 || res.Error.Message != "model error" {
		t.Errorf("result = %+v", res)
	}
}

func TestRunFailsWhenTheStreamEndsEarly(t *testing.T) {
	a, box := newAgent(t)
	serveRun(a, sseEvent("e1", "run-1", "run.token_delta", `{"text":"x"}`))
	_, err := box.Agent.Run(context.Background(), "hi", nil)
	if err == nil || !strings.Contains(err.Error(), "ended before run run-1 finished") {
		t.Errorf("err = %v", err)
	}
}

func TestRunTimesOutWithoutStoppingTheRun(t *testing.T) {
	a, box := newAgent(t)
	a.handlers["POST "+sandboxes+"/sb-1/agent/runs"] = reply(200, `{"run_id":"run-1"}`)
	a.handlers["GET "+sandboxes+"/sb-1/agent/events"] = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}
	_, err := box.Agent.Run(context.Background(), "hi", &sandbox.AgentRunOptions{Timeout: 50 * time.Millisecond})
	if err == nil || !strings.Contains(err.Error(), "may still be running") {
		t.Errorf("err = %v", err)
	}
}

func TestRunHandsApprovalsToTheHandler(t *testing.T) {
	a, box := newAgent(t)
	serveRun(a,
		sseEvent("e1", "run-1", "run.human_input_requested", `{"hitl_id":"h-1","payload":{"category":"permission","tool_name":"bash"}}`),
		sseEvent("e2", "run-1", "run.completed", `{}`),
	)
	a.handlers["POST "+sandboxes+"/sb-1/agent/approvals/h-1"] = reply(204, "")
	box.Agent.OnApproval = func(ctx context.Context, req *sandbox.ApprovalRequest) error {
		if req.ID != "h-1" || req.Tool != "bash" || req.Category != "permission" {
			t.Errorf("request = %+v", req)
		}
		return req.Reject(ctx, "no shell")
	}
	if _, err := box.Agent.Run(context.Background(), "hi", nil); err != nil {
		t.Fatal(err)
	}
	body := a.bodies[len(a.bodies)-1]
	if body["outcome"] != string(godo.HostedAgentHITLOutcomeReject) || body["reason"] != "no shell" || body["source"] != string(godo.HostedAgentResolutionSourceOutOfBand) {
		t.Errorf("hitl body = %v", body)
	}
}

func TestApproveRejectAndDeferByRequestID(t *testing.T) {
	a, box := newAgent(t)
	a.handlers["POST "+sandboxes+"/sb-1/agent/approvals/h-1"] = reply(204, "")
	ctx := context.Background()
	for _, f := range []func(context.Context, string, string) error{box.Agent.Approve, box.Agent.Reject, box.Agent.Defer} {
		if err := f(ctx, "h-1", ""); err != nil {
			t.Fatal(err)
		}
	}
	got := []interface{}{a.bodies[1]["outcome"], a.bodies[2]["outcome"], a.bodies[3]["outcome"]}
	if fmt.Sprint(got) != "[HITL_OUTCOME_APPROVE HITL_OUTCOME_REJECT HITL_OUTCOME_DEFER]" {
		t.Errorf("outcomes = %v", got)
	}
}

func TestHistoryReplaysTheStoredEvents(t *testing.T) {
	a, box := newAgent(t)
	a.handlers["GET "+sandboxes+"/sb-1/agent/events"] = func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("replay_only") != "true" || r.URL.Query().Get("replay_from") != "e0" {
			t.Errorf("query = %v", r.URL.Query())
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, sseEvent("e1", "run-1", "run.started", `{}`)+sseEvent("e2", "run-1", "run.completed", `{}`))
	}
	events, err := box.Agent.History(context.Background(), "e0")
	if err != nil || len(events) != 2 || events[1].Kind != godo.HostedAgentEventKindRunCompleted {
		t.Errorf("events = %v, %v", events, err)
	}
}

func TestDetachIsUnsupported(t *testing.T) {
	_, box := newAgent(t)
	if err := box.Agent.Detach(); !sandbox.IsUnsupported(err) {
		t.Errorf("err = %v", err)
	}
}

func TestEventsDropsRepeatedEventIDs(t *testing.T) {
	a, box := newAgent(t)
	a.handlers["GET "+sandboxes+"/sb-1/agent/events"] = func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Last-Event-ID") != "e0" {
			t.Errorf("Last-Event-ID = %q", r.Header.Get("Last-Event-ID"))
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, ": keepalive\n\n"+sseEvent("e1", "run-1", "run.started", `{}`)+sseEvent("e1", "run-1", "run.started", `{}`)+sseEvent("e2", "run-1", "run.completed", `{}`))
	}
	stream, err := box.Agent.Events(context.Background(), &godo.SandboxAgentEventsOptions{ReplayFrom: "e0"})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	var ids []string
	for stream.Next() {
		ids = append(ids, stream.Current().EventID)
	}
	if stream.Err() != nil || strings.Join(ids, ",") != "e1,e2" {
		t.Errorf("ids = %v, err = %v", ids, stream.Err())
	}
}

func TestCancelPostsToTheAgentRoute(t *testing.T) {
	a, box := newAgent(t)
	a.handlers["POST "+sandboxes+"/sb-1/agent/cancel"] = reply(200, `{"outcome":"acked","run_id":"run-1"}`)
	out, err := box.Agent.Cancel(context.Background(), "run-1")
	if err != nil || out.Outcome != godo.SandboxAgentCancelAcked || a.bodies[1]["run_id"] != "run-1" {
		t.Errorf("cancel = %+v, %v, body %v", out, err, a.bodies[1])
	}
}

func TestAgentLifecycleCallsUseTheSandboxRoutes(t *testing.T) {
	a, box := newAgent(t)
	a.handlers["POST "+sandboxes+"/sb-1/snapshots"] = reply(202, `{"snapshot":`+snapJSON("snap-1", godo.SandboxSnapshotStateCreating, "")+`}`)
	a.handlers["POST "+sandboxes+"/sb-1/rollback"] = reply(200, agentCreated(godo.SandboxStateRunning))
	a.handlers["POST "+sandboxes+"/sb-1/fork"] = reply(201, `{"forks":[{"sandbox":{"sandbox_id":"sb-2","state":"SANDBOX_STATE_RUNNING","snapshot_id":"snap-2"}},{"error":{"id":"x","message":"no capacity"}}]}`)
	a.handlers["POST "+sandboxes+"/sb-1/exec"] = reply(200, stdout([]byte("hi\n"))+execExit(0, "5"))
	ctx := context.Background()
	cp, err := box.Agent.Checkpoint(ctx, "before")
	if err != nil || cp.ID() != "snap-1" || a.bodies[1]["name"] != "before" {
		t.Errorf("checkpoint = %+v, %v", cp, err)
	}
	if err := box.Agent.Rollback(ctx, "snap-1"); err != nil || a.bodies[2]["snapshot_id"] != "snap-1" {
		t.Errorf("rollback: %v", err)
	}
	forks, err := box.Agent.Fork(ctx, "", 2)
	if len(forks) != 1 || forks[0].SessionID() != "sb-2" || forks[0].Agent == nil || err == nil {
		t.Errorf("forks = %v, err = %v", forks, err)
	}
	if _, err := box.Agent.Fork(ctx, "cp-1", 1); !sandbox.IsUnsupported(err) {
		t.Errorf("fork from checkpoint: %v", err)
	}
	out, err := box.Agent.Exec(ctx, []string{"echo", "hi"}, &godo.HostedAgentSandboxExecRequest{Workdir: "/w"})
	if err != nil || out.Stdout != "hi\n" {
		t.Errorf("exec = %+v, %v", out, err)
	}
	if _, err := box.Agent.Exec(ctx, nil, nil); err == nil {
		t.Error("empty argv accepted")
	}
}

func TestABareSandboxHasNoAgent(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["POST /v2/sandboxes"] = reply(201, `{"sandbox":`+raw("sb-1", godo.SandboxStateRunning)+`}`)
	sb, err := c.Create(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = sb.Agent.Run(context.Background(), "hi", nil)
	if !sandbox.IsUnsupported(err) || !strings.Contains(err.Error(), "has no agent") {
		t.Errorf("err = %v", err)
	}
	if !sandbox.IsUnsupported(sb.Agent.Detach()) || !sandbox.IsUnsupported(sb.Agent.Refresh(context.Background())) {
		t.Error("agent calls on a bare sandbox did not fail")
	}
	if len(a.calls) != 1 {
		t.Errorf("calls = %v", a.calls)
	}
}

func TestDeleteOnABareSandbox(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["POST /v2/sandboxes"] = reply(201, `{"sandbox":`+raw("sb-1", godo.SandboxStateRunning)+`}`)
	a.handlers["DELETE /v2/sandboxes/sb-1"] = reply(204, "")
	sb, _ := c.Create(context.Background(), nil)
	if _, err := sb.Delete(context.Background(), &sandbox.DeleteOptions{PurgeHistory: true}); !sandbox.IsUnsupported(err) {
		t.Errorf("err = %v", err)
	}
	if ok, err := sb.Delete(context.Background(), nil); err != nil || !ok {
		t.Errorf("Delete = %v, %v", ok, err)
	}
}
