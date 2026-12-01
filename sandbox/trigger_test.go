package sandbox_test

import (
	"context"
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
	if err != nil || out.Trigger.TriggerID != "t-1" {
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

func TestWebhookTriggerReturnsTheSecret(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["POST "+triggers] = reply(201, triggerReply)
	out, err := c.Trigger(context.Background(), &sandbox.TriggerParams{
		Name: "pr", Prompt: "Review it", Webhook: godo.HostedAgentWebhookProviderGitHub,
		Manifest: []byte("harness: opencode"),
	})
	if err != nil || out.WebhookSecret != "whsec" {
		t.Fatalf("Trigger = %+v, %v", out, err)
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
	a.handlers["POST "+sessions+"/s-1/pause"] = reply(204, "")
	a.handlers["GET "+sessions+"/s-1"] = reply(200, session("s-1", godo.HostedAgentSessionStatusPaused, "sb-1"))
	a.handlers["POST "+triggers] = reply(201, triggerReply)
	_, err := box.Trigger(context.Background(), &sandbox.TriggerParams{
		Name: "docs-sync", Prompt: "Sync the docs", Cron: "0 * * * *", Pause: true, Output: sandbox.Email("me@example.com"),
	})
	if err != nil {
		t.Fatal(err)
	}
	b := a.bodies[len(a.bodies)-1]
	if b["session_mode"] != "reuse" || b["bound_session_id"] != "s-1" || b["session_template"] != nil {
		t.Errorf("body = %v", b)
	}
	if got := a.calls[1]; got != "POST "+sessions+"/s-1/pause" {
		t.Errorf("calls = %v", a.calls)
	}
	if _, err := box.Trigger(context.Background(), &sandbox.TriggerParams{Name: "n", Prompt: "p", Cron: "* * * * *", Agent: &sandbox.Agent{Harness: "opencode"}}); err == nil {
		t.Error("Agent accepted on a bound trigger")
	}
}
