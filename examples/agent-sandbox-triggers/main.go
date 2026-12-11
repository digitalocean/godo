// Command agent-sandbox-triggers creates a cron trigger and a webhook trigger,
// reads and pauses them, then deletes both.
//
//	MODEL_ACCESS_KEY=... go run ./examples/agent-sandbox-triggers
//
// You should see the cron trigger and its schedule, the webhook URL with its
// one-time secret, the status after Pause and Resume, an empty execution list
// (nothing runs until a trigger fires), and a line for each deletion.
//
// Needs DIGITALOCEAN_ACCESS_TOKEN and MODEL_ACCESS_KEY: a trigger's sessions get
// no managed inference key, so the agent brings its own. Set DIGITALOCEAN_API_URL
// to use another API address.
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx := context.Background()
	key := os.Getenv("MODEL_ACCESS_KEY")
	if key == "" {
		panic("set MODEL_ACCESS_KEY")
	}
	c, err := sandbox.NewClient(nil)
	if err != nil {
		panic(err)
	}
	// A run has no person to ask, so a fresh trigger needs permissions that never ask:
	// the API refuses the default ask policy.
	agent := &sandbox.Agent{
		Harness: "opencode",
		Secrets: map[string]string{"MODEL_ACCESS_KEY": key},
		Permissions: &sandbox.Permissions{
			Default: sandbox.Allow,
			Deny:    []sandbox.ToolRule{sandbox.Bash("rm -rf *")},
		},
	}
	suffix := fmt.Sprint(time.Now().Unix())

	// A fresh session for every firing.
	cron, err := c.Trigger(ctx, &sandbox.TriggerParams{
		Name: "godo-hourly-" + suffix, Prompt: "Summarise what changed in /workspace.",
		Cron: "0 * * * *", Timezone: "UTC", Agent: agent,
	})
	if err != nil {
		panic(err)
	}
	defer func() { _ = cron.Delete(ctx); fmt.Println("deleted", cron.ID) }()
	fmt.Println("cron trigger", cron.ID, "next run", cron.Info.Cron.NextRunAt)

	// A webhook trigger shows its secret once: store it now.
	hook, err := c.Trigger(ctx, &sandbox.TriggerParams{
		Name: "godo-hook-" + suffix, Prompt: "Review this event: {{payload}}",
		Webhook: godo.HostedAgentWebhookProviderCustom, Agent: agent,
	})
	if err != nil {
		panic(err)
	}
	defer func() { _ = hook.Delete(ctx); fmt.Println("deleted", hook.ID) }()
	fmt.Println(hook.Setup())

	// Pause, resume and read the executions (one per firing).
	if err := cron.Pause(ctx); err != nil {
		panic(err)
	}
	fmt.Println("status after pause:", cron.Status)
	if err := cron.Resume(ctx); err != nil {
		panic(err)
	}
	fmt.Println("status after resume:", cron.Status)
	n := 0
	for _, err := range cron.Executions(nil).All(ctx) {
		if err != nil {
			panic(err)
		}
		n++
	}
	fmt.Println("executions:", n)

	// Rotate the secret: the old one works for 5 more minutes.
	if _, err := hook.RotateSecret(ctx, nil); err != nil {
		panic(err)
	}
	fmt.Println("new secret issued")

	// Look one up again by id (c.TriggerForSandbox finds the one bound to a session). It has no secret.
	again, err := c.GetTrigger(ctx, hook.ID)
	if err != nil {
		panic(err)
	}
	fmt.Println("looked up", again.Name, "secret kept:", again.Secret != "")
}
