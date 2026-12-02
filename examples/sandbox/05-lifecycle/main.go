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
	"errors"
	"fmt"
	"log"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx := context.Background()

	c, err := sandbox.NewClient(nil) // reads DIGITALOCEAN_ACCESS_TOKEN
	if err != nil {
		fail(err)
	}

	sb, err := c.Create(ctx, nil) // coding-base, mars-2vcpu-4gb
	if err != nil {
		fail(err)
	}
	id := sb.ID()
	deleted := false
	defer func() {
		if !deleted {
			sb.Kill(ctx)
		}
	}()
	fmt.Println("created   :", id, sb.State())

	// List walks every page of your sandboxes. Filter by state with ListParams.
	found := false
	for s, err := range c.List(&sandbox.ListParams{State: godo.SandboxStateRunning}).All(ctx) {
		if err != nil {
			fail(err)
		}
		if s.ID() == id {
			found = true
		}
	}
	fmt.Println("in list   :", found)

	got, err := c.Get(ctx, id)
	if err != nil {
		fail(err)
	}
	fmt.Println("get       :", got.State())

	if err := sb.Pause(ctx); err != nil {
		fail(err)
	}
	running, err := sb.IsRunning(ctx)
	if err != nil {
		fail(err)
	}
	fmt.Println("paused    :", sb.State(), "is running:", running)

	if err := sb.Resume(ctx); err != nil {
		fail(err)
	}
	fmt.Println("resumed   :", sb.State())

	// Connect fetches by id and resumes the sandbox if it is paused.
	other, err := c.Connect(ctx, id)
	if err != nil {
		fail(err)
	}
	fmt.Println("connect   :", other.State())

	if _, err := sb.Kill(ctx); err != nil {
		fail(err)
	}
	deleted = true
	if _, err := c.Get(ctx, id); sandbox.IsNotFound(err) {
		var apiErr *godo.ErrorResponse
		errors.As(err, &apiErr)
		fmt.Printf("deleted   : %s is gone (request_id=%s)\n", id, apiErr.RequestID)
	} else {
		fail(fmt.Errorf("sandbox %s still exists: %v", id, err))
	}
}

// fail logs the error and, for an API error, the request ID to quote in a bug report.
func fail(err error) {
	var apiErr *godo.ErrorResponse
	if errors.As(err, &apiErr) {
		log.Fatalf("%v\nrequest_id: %s", err, apiErr.RequestID)
	}
	log.Fatal(err)
}
