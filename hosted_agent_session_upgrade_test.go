package godo

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var hostedAgentSessionUpgradeJSON = `
{
	"upgrade_id": "upg_01",
	"session_id": "sess-abc123",
	"team_id": 42,
	"from_config_id": "cfg_old",
	"to_config_id": "cfg_new",
	"from_template": "claude-code",
	"to_template": "claude-code-v2",
	"swap_id": "swap_01",
	"when": "immediate",
	"state": "SUCCEEDED",
	"force": true,
	"created_at": "2026-08-12T21:04:05.123Z",
	"started_at": "2026-08-12T21:04:06.123Z",
	"finished_at": "2026-08-12T21:05:05.123Z"
}
`

func hostedAgentSessionUpgradeWant() HostedAgentSessionUpgrade {
	started := Timestamp{Time: time.Date(2026, 8, 12, 21, 4, 6, 123000000, time.UTC)}
	finished := Timestamp{Time: time.Date(2026, 8, 12, 21, 5, 5, 123000000, time.UTC)}
	return HostedAgentSessionUpgrade{
		UpgradeID:    "upg_01",
		SessionID:    "sess-abc123",
		TeamID:       42,
		FromConfigID: "cfg_old",
		ToConfigID:   "cfg_new",
		FromTemplate: "claude-code",
		ToTemplate:   "claude-code-v2",
		SwapID:       "swap_01",
		When:         HostedAgentSessionUpgradeWhenImmediate,
		State:        HostedAgentSessionUpgradeStateSucceeded,
		CreatedAt:    Timestamp{Time: time.Date(2026, 8, 12, 21, 4, 5, 123000000, time.UTC)},
		Force:        true,
		StartedAt:    &started,
		FinishedAt:   &finished,
	}
}

func TestHostedAgents_UpgradeSession(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/harness-runtime/sessions/sess-abc123/upgrade", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, map[string]any{
			"to_config_id": "cfg_new",
			"when":         "next_resume",
			"force":        true,
		}, body)
		w.WriteHeader(http.StatusAccepted)
		fmt.Fprintf(w, `{"upgrade":%s}`, hostedAgentSessionUpgradeJSON)
	})

	got, resp, err := client.HostedAgents.UpgradeSession(ctx, "sess-abc123", &HostedAgentSessionUpgradeRequest{
		ToConfigID: "cfg_new",
		When:       HostedAgentSessionUpgradeWhenNextResume,
		Force:      true,
	})
	require.NoError(t, err)
	assert.Equal(t, http.StatusAccepted, resp.StatusCode)
	assert.Equal(t, hostedAgentSessionUpgradeWant(), *got)
}

func TestHostedAgents_UpgradeSession_OmitsOptionalFields(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/harness-runtime/sessions/sess-abc123/upgrade", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, map[string]any{"to_config_id": "cfg_new"}, body)
		fmt.Fprintf(w, `{"upgrade":%s}`, hostedAgentSessionUpgradeJSON)
	})

	_, _, err := client.HostedAgents.UpgradeSession(ctx, "sess-abc123", &HostedAgentSessionUpgradeRequest{ToConfigID: "cfg_new"})
	require.NoError(t, err)
}

func TestHostedAgents_UpgradeSession_Errors(t *testing.T) {
	tests := []struct {
		name      string
		sessionID string
		req       *HostedAgentSessionUpgradeRequest
		handler   http.HandlerFunc
		wantErr   string
	}{
		{name: "empty session id", req: &HostedAgentSessionUpgradeRequest{ToConfigID: "c"}, wantErr: "session id is required"},
		{name: "nil request", sessionID: "s", wantErr: "to_config_id is required"},
		{name: "empty to_config_id", sessionID: "s", req: &HostedAgentSessionUpgradeRequest{}, wantErr: "to_config_id is required"},
		{
			name:      "empty response",
			sessionID: "s",
			req:       &HostedAgentSessionUpgradeRequest{ToConfigID: "c"},
			handler:   func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `{}`) },
			wantErr:   "returned no upgrade",
		},
		{
			name:      "server error",
			sessionID: "s",
			req:       &HostedAgentSessionUpgradeRequest{ToConfigID: "c"},
			handler: func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, `{"message":"conflict"}`, http.StatusConflict)
			},
			wantErr: "conflict",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setup()
			defer teardown()
			if tt.handler != nil {
				mux.HandleFunc("/v2/harness-runtime/sessions/s/upgrade", tt.handler)
			}
			got, _, err := client.HostedAgents.UpgradeSession(ctx, tt.sessionID, tt.req)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
			assert.Nil(t, got)
		})
	}
}

func TestHostedAgents_GetSessionUpgrade(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/harness-runtime/sessions/sess-abc123/upgrades/upg_01", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		fmt.Fprintf(w, `{"upgrade":%s}`, hostedAgentSessionUpgradeJSON)
	})

	got, resp, err := client.HostedAgents.GetSessionUpgrade(ctx, "sess-abc123", "upg_01")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, hostedAgentSessionUpgradeWant(), *got)
}

func TestHostedAgents_GetSessionUpgrade_Errors(t *testing.T) {
	tests := []struct {
		name      string
		sessionID string
		upgradeID string
		handler   http.HandlerFunc
		wantErr   string
	}{
		{name: "empty session id", upgradeID: "u", wantErr: "session id is required"},
		{name: "empty upgrade id", sessionID: "s", wantErr: "upgrade id is required"},
		{
			name:      "empty response",
			sessionID: "s",
			upgradeID: "u",
			handler:   func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `{}`) },
			wantErr:   "returned no upgrade",
		},
		{
			name:      "not found",
			sessionID: "s",
			upgradeID: "u",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, `{"message":"missing"}`, http.StatusNotFound)
			},
			wantErr: "missing",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setup()
			defer teardown()
			if tt.handler != nil {
				mux.HandleFunc("/v2/harness-runtime/sessions/s/upgrades/u", tt.handler)
			}
			got, _, err := client.HostedAgents.GetSessionUpgrade(ctx, tt.sessionID, tt.upgradeID)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
			assert.Nil(t, got)
		})
	}
}
