package sandbox_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

const triggers = "/v2/harness-runtime/triggers"

const triggerReply = `{"trigger":{"trigger_id":"t-1","kind":"cron","name":"standup","status":"active"},"webhook_secret":"whsec"}`

func TestTriggerStartsAFreshSessionPerRun(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["POST "+triggers] = reply(201, triggerReply)
	out, err := c.Trigger(context.Background(), &sandbox.TriggerParams{
		Name: "standup", Prompt: "Write a status note", Cron: "0 9 * * 1-5", Timezone: "Asia/Kolkata",
		Agent:  &sandbox.Agent{Harness: "opencode", Secrets: map[string]string{"OPENAI_API_KEY": "k"}},
		Output: sandbox.Slack("https://hooks.slack.com/x"),
	})
	if err != nil || out.ID != "t-1" || out.Kind != godo.HostedAgentTriggerKindCron || out.Secret != "whsec" {
		t.Fatalf("Trigger = %+v, %v", out, err)
	}
	b := a.bodies[0]
	cron, _ := b["cron"].(map[string]interface{})
	output, _ := b["output"].(map[string]interface{})
	if b["kind"] != "cron" || b["session_mode"] != "fresh" || b["prompt_template"] != "Write a status note" ||
		cron["cron_expr"] != "0 9 * * 1-5" || cron["timezone"] != "Asia/Kolkata" || output["mode"] != "slack" ||
		!strings.Contains(b["session_template"].(string), `"harness":"opencode"`) {
		t.Errorf("body = %v", b)
	}
}

const webhookReply = `{"trigger":{"trigger_id":"t-2","kind":"webhook","name":"pr","status":"active","webhook":{"provider":"github","webhook_url":"https://hooks.example/t-2"}},"webhook_secret":"whsec"}`

func TestWebhookTriggerReturnsTheSecret(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["POST "+triggers] = reply(201, webhookReply)
	out, err := c.Trigger(context.Background(), &sandbox.TriggerParams{
		Name: "pr", Prompt: "Review it", Webhook: godo.HostedAgentWebhookProviderGitHub,
		Manifest: []byte("harness: opencode"),
	})
	if err != nil || out.Secret != "whsec" || out.URL != "https://hooks.example/t-2" {
		t.Fatalf("Trigger = %+v, %v", out, err)
	}
	if got := out.Setup(); !strings.Contains(got, "github webhook") || !strings.Contains(got, "https://hooks.example/t-2") || !strings.Contains(got, "whsec") {
		t.Errorf("Setup = %q", got)
	}
	wh, _ := a.bodies[0]["webhook"].(map[string]interface{})
	output, _ := a.bodies[0]["output"].(map[string]interface{})
	if wh["provider"] != "github" || a.bodies[0]["cron"] != nil || output["mode"] != "none" || a.bodies[0]["session_template"] != "harness: opencode" {
		t.Errorf("body = %v", a.bodies[0])
	}
}

func TestCronTriggerGeneratesAName(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["POST "+triggers] = reply(201, triggerReply)
	_, err := c.CronTrigger(context.Background(), "*/5 * * * *", &sandbox.TriggerParams{Prompt: "p", Agent: &sandbox.Agent{Harness: "opencode"}})
	if err != nil {
		t.Fatal(err)
	}
	cron, _ := a.bodies[0]["cron"].(map[string]interface{})
	if !strings.HasPrefix(a.bodies[0]["name"].(string), "cron-") || cron["timezone"] != "UTC" {
		t.Errorf("body = %v", a.bodies[0])
	}
}

func TestTriggerChecksTheRequestBeforeSendingIt(t *testing.T) {
	a, c := newAPI(t)
	agent := &sandbox.Agent{Harness: "opencode"}
	cases := map[string]*sandbox.TriggerParams{
		"nil":          nil,
		"no name":      {Prompt: "p", Cron: "* * * * *", Agent: agent},
		"no prompt":    {Name: "n", Cron: "* * * * *", Agent: agent},
		"no schedule":  {Name: "n", Prompt: "p", Agent: agent},
		"both":         {Name: "n", Prompt: "p", Cron: "* * * * *", Webhook: "github", Agent: agent},
		"bad provider": {Name: "n", Prompt: "p", Webhook: "bitbucket", Agent: agent},
		"no agent":     {Name: "n", Prompt: "p", Cron: "* * * * *"},
		"pause":        {Name: "n", Prompt: "p", Cron: "* * * * *", Agent: agent, Pause: true},
		"empty email":  {Name: "n", Prompt: "p", Cron: "* * * * *", Agent: agent, Output: sandbox.Email(" ")},
	}
	for name, p := range cases {
		if _, err := c.Trigger(context.Background(), p); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if len(a.calls) != 0 {
		t.Errorf("requests: %v", a.calls)
	}
}

func TestBoundTriggerReusesThisSessionAndCanPauseIt(t *testing.T) {
	a, box := newAgent(t)
	a.handlers["POST "+sandboxes+"/sb-1/pause"] = reply(200, agentCreated(godo.SandboxStatePaused))
	a.handlers["POST "+triggers] = reply(201, triggerReply)
	_, err := box.Trigger(context.Background(), &sandbox.TriggerParams{
		Name: "docs-sync", Prompt: "Sync the docs", Cron: "0 * * * *", Pause: true, Output: sandbox.Email("me@example.com"),
	})
	if err != nil {
		t.Fatal(err)
	}
	b := a.bodies[len(a.bodies)-1]
	if b["session_mode"] != "reuse" || b["bound_session_id"] != "sb-1" || b["session_template"] != nil {
		t.Errorf("body = %v", b)
	}
	if got := a.calls[1]; got != "POST "+sandboxes+"/sb-1/pause" {
		t.Errorf("calls = %v", a.calls)
	}
	if _, err := box.Trigger(context.Background(), &sandbox.TriggerParams{Name: "n", Prompt: "p", Cron: "* * * * *", Agent: &sandbox.Agent{Harness: "opencode"}}); err == nil {
		t.Error("Agent accepted on a bound trigger")
	}
}

func newTrigger(t *testing.T, reply1 string) (*api, *sandbox.Trigger) {
	t.Helper()
	a, c := newAPI(t)
	a.handlers["POST "+triggers] = reply(201, reply1)
	tr, err := c.CronTrigger(context.Background(), "0 9 * * *", &sandbox.TriggerParams{Prompt: "p", Agent: &sandbox.Agent{Harness: "opencode"}})
	if err != nil {
		t.Fatal(err)
	}
	a.calls, a.bodies = nil, nil
	return a, tr
}

func TestTriggerPauseResumeSendStatus(t *testing.T) {
	a, tr := newTrigger(t, triggerReply)
	a.handlers["PATCH "+triggers+"/t-1"] = func(w http.ResponseWriter, r *http.Request) {
		status := a.bodies[len(a.bodies)-1]["status"]
		reply(200, `{"trigger":{"trigger_id":"t-1","kind":"cron","name":"standup","status":"`+status.(string)+`"}}`)(w, r)
	}
	if err := tr.Pause(context.Background()); err != nil || tr.Status != godo.HostedAgentTriggerStatusPaused {
		t.Fatalf("Pause: %v, status %q", err, tr.Status)
	}
	if err := tr.Resume(context.Background()); err != nil || tr.Status != godo.HostedAgentTriggerStatusActive {
		t.Fatalf("Resume: %v, status %q", err, tr.Status)
	}
	if tr.Secret != "whsec" {
		t.Errorf("Secret lost on update: %q", tr.Secret)
	}
}

func TestTriggerUpdateKeepsTheTimezone(t *testing.T) {
	a, tr := newTrigger(t, `{"trigger":{"trigger_id":"t-1","kind":"cron","name":"standup","status":"active","cron":{"cron_expr":"0 9 * * *","timezone":"Asia/Kolkata"}}}`)
	a.handlers["PATCH "+triggers+"/t-1"] = reply(200, `{"trigger":{"trigger_id":"t-1","kind":"cron","name":"standup","status":"active","prompt_template":"new"}}`)
	if err := tr.Update(context.Background(), &sandbox.TriggerUpdate{Prompt: "new", Cron: "0 10 * * *"}); err != nil {
		t.Fatal(err)
	}
	cron, _ := a.bodies[0]["cron"].(map[string]interface{})
	if a.bodies[0]["prompt_template"] != "new" || cron["cron_expr"] != "0 10 * * *" || cron["timezone"] != "Asia/Kolkata" {
		t.Errorf("body = %v", a.bodies[0])
	}
	if err := tr.Update(context.Background(), &sandbox.TriggerUpdate{}); err == nil {
		t.Error("empty update accepted")
	}
}

func TestTriggerRotateSecretStoresTheNewOne(t *testing.T) {
	a, tr := newTrigger(t, webhookReply)
	a.handlers["POST "+triggers+"/t-2/rotate-secret"] = func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("grace_period_seconds") != "0" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		reply(200, `{"webhook_secret":"new","previous_secret_revoked":true}`)(w, r)
	}
	zero := 0
	out, err := tr.RotateSecret(context.Background(), &sandbox.RotateOptions{GracePeriodSeconds: &zero})
	if err != nil || tr.Secret != "new" || !out.PreviousSecretRevoked {
		t.Fatalf("RotateSecret = %+v, %v, secret %q", out, err, tr.Secret)
	}
}

func TestTriggerDeleteAndExecutions(t *testing.T) {
	a, tr := newTrigger(t, triggerReply)
	a.handlers["DELETE "+triggers+"/t-1"] = reply(204, "")
	a.handlers["GET "+triggers+"/t-1/executions"] = func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("status") != "failed" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		if r.URL.Query().Get("page_token") == "" {
			reply(200, `{"executions":[{"execution_id":"e-1","status":"failed"}],"next_page_token":"p2"}`)(w, r)
			return
		}
		reply(200, `{"executions":[{"execution_id":"e-2","status":"failed"}]}`)(w, r)
	}
	a.handlers["GET "+triggers+"/t-1/executions/e-1"] = reply(200, `{"execution":{"execution_id":"e-1","status":"failed","failure_reason":"boom","output_text":"x"}}`)
	a.handlers["POST "+triggers+"/t-1/executions/e-1/cancel"] = reply(200, `{"execution":{"execution_id":"e-1","status":"failed"}}`)
	var ids []string
	for e, err := range tr.Executions(&sandbox.TriggerExecutionsParams{Status: godo.HostedAgentTriggerExecutionStatusFailed}).All(context.Background()) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, e.ExecutionID)
	}
	if strings.Join(ids, ",") != "e-1,e-2" {
		t.Errorf("ids = %v", ids)
	}
	if e, err := tr.Execution(context.Background(), "e-1"); err != nil || e.FailureReason != "boom" {
		t.Errorf("Execution = %+v, %v", e, err)
	}
	if e, err := tr.CancelExecution(context.Background(), "e-1"); err != nil || e.ExecutionID != "e-1" {
		t.Errorf("CancelExecution = %+v, %v", e, err)
	}
	if err := tr.Delete(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestTriggerLookupsHaveNoSecret(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["GET "+triggers+"/by-session/sb-1"] = reply(200, `{"trigger":{"trigger_id":"t-2","kind":"webhook","name":"pr","status":"paused","webhook":{"webhook_url":"https://hooks.example/t-2"}}}`)
	a.handlers["GET "+triggers+"/t-2"] = reply(200, `{"trigger":{"trigger_id":"t-2","kind":"webhook","name":"pr","status":"active","webhook":{"webhook_url":"https://hooks.example/t-2"}}}`)
	tr, err := c.TriggerForSandbox(context.Background(), "sb-1")
	if err != nil || tr.ID != "t-2" || tr.Status != godo.HostedAgentTriggerStatusPaused || tr.URL == "" || tr.Secret != "" || tr.Setup() != "" {
		t.Fatalf("TriggerForSandbox = %+v, %v", tr, err)
	}
	if err := tr.Refresh(context.Background()); err != nil || tr.Status != godo.HostedAgentTriggerStatusActive {
		t.Fatalf("Refresh: %v, %q", err, tr.Status)
	}
	got, err := c.GetTrigger(context.Background(), "t-2")
	if err != nil || got.Name != "pr" {
		t.Fatalf("GetTrigger = %+v, %v", got, err)
	}
	if _, err := c.GetTrigger(context.Background(), " "); err == nil {
		t.Error("blank id accepted")
	}
}

func TestBoundTriggerLookup(t *testing.T) {
	a, box := newAgent(t)
	a.handlers["GET "+triggers+"/by-session/sb-1"] = reply(404, `{"id":"not_found","message":"no trigger"}`)
	if _, err := box.BoundTrigger(context.Background()); !sandbox.IsNotFound(err) {
		t.Errorf("BoundTrigger error = %v", err)
	}
}

func TestTriggersUseMem1HostByDefault(t *testing.T) {
	t.Setenv("DIGITALOCEAN_API_URL", "")
	for _, apiURL := range []string{"", "https://api.digitalocean.com", "https://api.digitalocean.com/"} {
		c, err := sandbox.NewClient(&sandbox.Config{Token: "tok", APIURL: apiURL})
		if err != nil {
			t.Fatal(err)
		}
		if got := sandbox.TriggerBaseURL(c); got != "https://api-mem1.digitalocean.com/" {
			t.Errorf("APIURL %q: trigger base = %s", apiURL, got)
		}
		if got := c.API.BaseURL.String(); got != "https://api.digitalocean.com/" {
			t.Errorf("APIURL %q: sandbox base = %s", apiURL, got)
		}
	}
	t.Setenv("DIGITALOCEAN_API_URL", "https://env.example")
	c, err := sandbox.NewClient(&sandbox.Config{Token: "tok"})
	if err != nil {
		t.Fatal(err)
	}
	if got := sandbox.TriggerBaseURL(c); got != "https://env.example/" {
		t.Errorf("env URL: trigger base = %s", got)
	}
}

func TestTriggersKeepACustomURL(t *testing.T) {
	a, c := newAPI(t)
	if got := sandbox.TriggerBaseURL(c); got != c.API.BaseURL.String() {
		t.Fatalf("trigger base = %s, want %s", got, c.API.BaseURL)
	}
	a.handlers["POST "+triggers] = reply(201, triggerReply)
	a.handlers["GET "+triggers+"/t-1"] = reply(200, `{"trigger":{"trigger_id":"t-1","kind":"cron","status":"active"}}`)
	if _, err := c.CronTrigger(context.Background(), "0 9 * * *", &sandbox.TriggerParams{Prompt: "p", Manifest: []byte("harness: opencode")}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetTrigger(context.Background(), "t-1"); err != nil {
		t.Fatal(err)
	}
}
