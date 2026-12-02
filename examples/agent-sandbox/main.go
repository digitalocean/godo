// Command agent-sandbox creates an agent session, runs a command in its
// sandbox through the harness session, and destroys the session.
//
//	DIGITALOCEAN_ACCESS_TOKEN=... go run ./examples/agent-sandbox
//
// Set RUN_PROMPT to also send the agent a prompt (this uses model budget).
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx := context.Background()

	c, err := sandbox.NewClient(nil) // reads DIGITALOCEAN_ACCESS_TOKEN
	if err != nil {
		log.Fatal(err)
	}

	box, err := c.CreateAgent(ctx, &sandbox.AgentParams{
		Agent: &sandbox.Agent{
			Harness: "opencode",
			Model:   "anthropic-claude-sonnet-5.5",
			Permissions: &sandbox.Permissions{
				Default: sandbox.Ask,
				Allow:   []sandbox.ToolRule{sandbox.Tool("file.read"), sandbox.Bash("git *")},
				Deny:    []sandbox.ToolRule{sandbox.Bash("rm -rf *")},
			},
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	// Kill destroys the session, its sandbox, its saved config and its key.
	defer box.Kill(ctx)
	fmt.Println("session", box.SessionID(), "sandbox", box.SandboxID(), box.Status())

	// Exec runs through the harness session, as the user "agent" by default
	// (ExecOptions.User = "root" runs it as root), so the agent can write what
	// it creates. Files, Commands and the other sandbox API calls are not
	// supported on an agent sandbox.
	res, err := box.Exec.RunShell(ctx, "echo hello from $(whoami)", nil)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Print(res.Stdout)

	if prompt := os.Getenv("RUN_PROMPT"); prompt != "" {
		res, err := box.Agent.Run(ctx, prompt, &sandbox.AgentRunOptions{
			OnText: func(s string) { fmt.Print(s) },
			OnApproval: func(ctx context.Context, req *sandbox.ApprovalRequest) error {
				fmt.Printf("\n[approve %s]\n", req.Tool)
				return req.Approve(ctx, "")
			},
		})
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("\ncompleted:", res.Completed)
	}
}
