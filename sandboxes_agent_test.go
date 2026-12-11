package godo

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSandboxCreateWithAgent(t *testing.T) {
	setup()
	defer teardown()
	mux.HandleFunc("/v2/sandboxes", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		var got map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&got))
		want := map[string]any{
			"template": "coding-claude-code", "size_slug": "s",
			"agent": map[string]any{
				"harness": "claude-code", "model": "m", "system_prompt": "p",
				"permissions": map[string]any{"default": "ask", "rules": []any{
					map[string]any{"tool": "bash", "match": map[string]any{"command": "git *"}, "action": "allow", "enforcement": "strict"}}},
				"secrets": map[string]any{
					"A": map[string]any{"value": "v", "url": "https://x.example/", "scheme": "raw"},
					"B": map[string]any{"oauth": map[string]any{"provider": "github", "actor": "me"}}},
				"skills": []any{map[string]any{"name": "n", "description": "d", "instructions": "i", "allowed_tools": []any{"bash"}}},
				"tools":  []any{map[string]any{"name": "t", "url": "https://m.example", "auth": map[string]any{"header": "Authorization", "secret": "A"}}},
			},
		}
		assert.Equal(t, want, got)
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{"sandbox":{"sandbox_id":"sb-1","state":"SANDBOX_STATE_RUNNING"}}`)
	})
	sb, _, err := client.Sandboxes.Create(context.Background(), &SandboxCreateRequest{
		Template: "coding-claude-code", SizeSlug: "s",
		Agent: &SandboxAgent{
			Harness: "claude-code", Model: "m", SystemPrompt: "p",
			Permissions: &SandboxAgentPermissions{Default: "ask", Rules: []SandboxAgentPermissionRule{
				{Tool: "bash", Match: map[string]string{"command": "git *"}, Action: "allow", Enforcement: "strict"}}},
			Secrets: map[string]SandboxAgentSecret{
				"A": {Value: "v", URL: "https://x.example/", Scheme: "raw"},
				"B": {OAuth: &SandboxAgentOAuth{Provider: "github", Actor: "me"}}},
			Skills: []SandboxAgentSkill{{Name: "n", Description: "d", Instructions: "i", AllowedTools: []string{"bash"}}},
			Tools:  []SandboxAgentTool{{Name: "t", URL: "https://m.example", Auth: &SandboxAgentToolAuth{Header: "Authorization", Secret: "A"}}},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, "sb-1", sb.ID)
}

func TestSandboxAgentRunApprovalCancel(t *testing.T) {
	setup()
	defer teardown()
	ctx := context.Background()
	var keys []string
	mux.HandleFunc("/v2/sandboxes/sb-1/agent/runs", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		keys = append(keys, r.Header.Get("Idempotency-Key"))
		b, _ := io.ReadAll(r.Body)
		assert.JSONEq(t, `{"text":"hi"}`, string(b))
		fmt.Fprint(w, `{"run_id":"run-1"}`)
	})
	mux.HandleFunc("/v2/sandboxes/sb-1/agent/approvals/h-1", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		keys = append(keys, r.Header.Get("Idempotency-Key"))
		b, _ := io.ReadAll(r.Body)
		assert.JSONEq(t, `{"outcome":"HITL_OUTCOME_APPROVE"}`, string(b))
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/v2/sandboxes/sb-1/agent/cancel", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		keys = append(keys, r.Header.Get("Idempotency-Key"))
		b, _ := io.ReadAll(r.Body)
		assert.JSONEq(t, `{"run_id":"run-1"}`, string(b))
		fmt.Fprint(w, `{"outcome":"acked","run_id":"run-1"}`)
	})
	run, _, err := client.Sandboxes.StartAgentRun(ctx, "sb-1", &HostedAgentSendInputRequest{Text: "hi"})
	require.NoError(t, err)
	assert.Equal(t, "run-1", run.RunID)
	resp, err := client.Sandboxes.ResolveAgentApproval(ctx, "sb-1", "h-1", &HostedAgentResolveHITLRequest{Outcome: HostedAgentHITLOutcomeApprove})
	require.NoError(t, err)
	assert.Equal(t, http.StatusNoContent, resp.StatusCode)
	cancel, _, err := client.Sandboxes.CancelAgentRun(ctx, "sb-1", &SandboxAgentCancelRequest{RunID: "run-1"})
	require.NoError(t, err)
	assert.Equal(t, SandboxAgentCancelAcked, cancel.Outcome)
	assert.Equal(t, []string{"", "", ""}, keys, "agent calls send no idempotency key")

	_, _, err = client.Sandboxes.StartAgentRun(ctx, "", &HostedAgentSendInputRequest{Text: "x"})
	assert.Error(t, err)
	_, _, err = client.Sandboxes.StartAgentRun(ctx, "sb-1", &HostedAgentSendInputRequest{})
	assert.Error(t, err)
	_, err = client.Sandboxes.ResolveAgentApproval(ctx, "sb-1", "h-1", &HostedAgentResolveHITLRequest{})
	assert.Error(t, err)
}

func TestSandboxStreamAgentEvents(t *testing.T) {
	setup()
	defer teardown()
	ctx := context.Background()
	ev := func(id string) string {
		return fmt.Sprintf("id: %s\ndata: {\"event_id\":%q,\"run_id\":\"r\",\"type\":\"run.started\",\"data\":{}}\n\n", id, id)
	}
	mux.HandleFunc("/v2/sandboxes/sb-1/agent/events", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		assert.Equal(t, "text/event-stream", r.Header.Get("Accept"))
		if r.URL.Query().Get("replay_only") == "true" {
			assert.Equal(t, "e0", r.URL.Query().Get("replay_from"))
			assert.Equal(t, "d1", r.URL.Query().Get("device_id"))
			assert.Empty(t, r.Header.Get("Last-Event-ID"))
		} else {
			assert.Equal(t, "e0", r.Header.Get("Last-Event-ID"))
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, ": keepalive\n\n"+ev("e1")+ev("e2")+ev("e1")+": keepalive\n\n"+ev("e3"))
	})
	for _, opt := range []*SandboxAgentEventsOptions{
		{ReplayFrom: "e0"},
		{ReplayOnly: true, ReplayFrom: "e0", DeviceID: "d1"},
	} {
		stream, _, err := client.Sandboxes.StreamAgentEvents(ctx, "sb-1", opt)
		require.NoError(t, err)
		var ids []string
		for stream.Next() {
			ids = append(ids, stream.Current().EventID)
		}
		require.NoError(t, stream.Err())
		require.NoError(t, stream.Close())
		assert.Equal(t, []string{"e1", "e2", "e3"}, ids, "a repeated event_id is dropped")
	}
}

func TestEventIDSetIsBounded(t *testing.T) {
	s := newEventIDSet()
	for i := 0; i < maxSeenEventIDs+10; i++ {
		require.True(t, s.add(fmt.Sprint(i)))
	}
	assert.Len(t, s.seen, maxSeenEventIDs)
	assert.False(t, s.add(fmt.Sprint(maxSeenEventIDs+9)))
	assert.True(t, s.add("0"), "the oldest id was forgotten")
}
