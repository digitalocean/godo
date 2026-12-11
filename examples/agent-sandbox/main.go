// Command agent-sandbox creates a sandbox with an agent in it, runs a command
// and lists a directory in it through the sandbox API, and deletes the sandbox.
//
//	DIGITALOCEAN_ACCESS_TOKEN=... go run ./examples/agent-sandbox
//
// You should see the sandbox ID (also the session ID), the exec output, a file
// count, the state after Pause and Resume, the cancel outcome (no_turn), the
// number of stored events, and the deletion. Set RUN_PROMPT to also send the
// agent a prompt (this uses model budget).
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
			Harness: "claude-code",
			Model:   "anthropic-claude-sonnet-4",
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
	// Kill deletes the sandbox. The sandbox ID is also the agent's session ID.
	defer box.Kill(ctx)
	fmt.Println("sandbox", box.ID(), "session", box.SessionID(), box.State())

	// An agent sandbox is a bare sandbox too: Exec (with env and stdin), Files,
	// Commands, snapshots, Pause and Resume all work on it. Exec runs as root.
	res, err := box.Exec.RunShell(ctx, "echo hello from $(whoami) in $GREETING_PLACE", &sandbox.ExecOptions{
		EnvVars: map[string]string{"GREETING_PLACE": "an agent sandbox"},
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Print(res.Stdout)

	entries, err := box.Files.List(ctx, "/", nil)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("files in /:", len(entries))

	if err := box.Pause(ctx); err != nil {
		log.Fatal(err)
	}
	fmt.Println("after Pause:", box.State())
	if err := box.Resume(ctx); err != nil {
		log.Fatal(err)
	}
	fmt.Println("after Resume:", box.State())

	// Cancel with nothing running is a no_turn outcome. History replays the
	// stored events.
	cancel, err := box.Agent.Cancel(ctx, "")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("cancel outcome:", cancel.Outcome)
	events, err := box.Agent.History(ctx, "")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("history events:", len(events))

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
