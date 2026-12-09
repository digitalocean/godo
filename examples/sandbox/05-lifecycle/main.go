// Command lifecycle creates a DigitalOcean Sandbox, finds it again, pauses and
// resumes it, connects by id and deletes it.
//
//	go run ./examples/sandbox/05-lifecycle
//
// You should see the state at each step: running, paused, running again, and a
// final line saying the sandbox is gone.
//
// Needs DIGITALOCEAN_ACCESS_TOKEN. Set DIGITALOCEAN_API_URL to use another API
// address.
package main

import (
	"context"
	"fmt"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx := context.Background()

	// 1. Make a client.
	c, err := sandbox.NewClient(nil)
	if err != nil {
		panic(err)
	}

	// 2. Create a sandbox. Kill is safe to call twice, so the defer also covers
	// a failure before step 8.
	sb, err := c.Create(ctx, nil)
	if err != nil {
		panic(err)
	}
	defer sb.Kill(ctx)
	id := sb.ID()
	fmt.Println("created   :", id, sb.State())

	// 3. List: walk every page of your running sandboxes and look for this one.
	found := false
	for s, err := range c.List(&sandbox.ListParams{State: godo.SandboxStateRunning}).All(ctx) {
		if err != nil {
			panic(err)
		}
		if s.ID() == id {
			found = true
		}
	}
	fmt.Println("in list   :", found)

	// 4. Get: fetch it again by id.
	got, err := c.Get(ctx, id)
	if err != nil {
		panic(err)
	}
	fmt.Println("get       :", got.State())

	// 5. Pause: stop it without deleting it.
	if err := sb.Pause(ctx); err != nil {
		panic(err)
	}
	running, err := sb.IsRunning(ctx)
	if err != nil {
		panic(err)
	}
	fmt.Println("paused    :", sb.State(), "is running:", running)

	// 6. Resume: start it again.
	if err := sb.Resume(ctx); err != nil {
		panic(err)
	}
	fmt.Println("resumed   :", sb.State())

	// 7. Connect: fetch by id and resume if it is paused.
	other, err := c.Connect(ctx, id)
	if err != nil {
		panic(err)
	}
	fmt.Println("connect   :", other.State())

	// 8. Kill: delete it, then check that the API no longer knows it.
	if _, err := sb.Kill(ctx); err != nil {
		panic(err)
	}
	_, err = c.Get(ctx, id)
	if !sandbox.IsNotFound(err) {
		panic(fmt.Sprintf("sandbox %s still exists: %v", id, err))
	}
	fmt.Println("deleted   :", id, "is gone")
}
