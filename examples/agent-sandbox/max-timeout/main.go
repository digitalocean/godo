// Command max-timeout creates an agent sandbox with a max lifetime, prints its
// initial expires_at, extends the lifetime with Update (PATCH), and deletes it.
//
//	DIGITALOCEAN_ACCESS_TOKEN=... go run ./examples/agent-sandbox/max-timeout
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx := context.Background()

	c, err := sandbox.NewClient(nil) // reads DIGITALOCEAN_ACCESS_TOKEN
	if err != nil {
		log.Fatal(err)
	}

	initial := int32(600)
	box, err := c.CreateAgent(ctx, &sandbox.AgentParams{
		Agent: &sandbox.Agent{
			Harness: "claude-code",
			Model:   "anthropic-claude-sonnet-4",
		},
		MaxTimeoutSeconds: &initial,
	})
	if err != nil {
		log.Fatal(err)
	}
	defer box.Kill(ctx)

	fmt.Printf("created %s max_timeout_seconds=%d expires_at=%v\n",
		box.ID(), box.Info.MaxTimeoutSeconds, box.Info.ExpiresAt)

	extended := int32(3600)
	if err := box.Update(ctx, &godo.SandboxUpdateRequest{
		MaxTimeoutSeconds: &extended,
	}); err != nil {
		log.Fatal(err)
	}

	fmt.Printf("updated %s max_timeout_seconds=%d expires_at=%v\n",
		box.ID(), box.Info.MaxTimeoutSeconds, box.Info.ExpiresAt)
}
