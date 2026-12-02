// Command snapshots snapshots a sandbox, waits for it, fetches it, lists it and
// deletes it.
//
//	go run ./examples/sandbox/07-snapshots
//
// You should see the snapshot go from creating to complete, a get by id, a
// list of the snapshots of this sandbox, and its deletion.
//
// Needs DIGITALOCEAN_ACCESS_TOKEN. Set DIGITALOCEAN_API_URL to use another API
// address.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx := context.Background()

	c, err := sandbox.NewClient(nil)
	if err != nil {
		fail(err)
	}
	sb, err := c.Create(ctx, nil)
	if err != nil {
		fail(err)
	}
	defer sb.Kill(ctx)

	if _, err := sb.Exec.RunShell(ctx, "echo saved state > /tmp/state.txt", &sandbox.ExecOptions{Check: true}); err != nil {
		fail(err)
	}

	// Snapshot names are 1 to 63 lowercase letters, digits and hyphens. Make yours unique.
	name := fmt.Sprintf("example-%d", time.Now().Unix())
	snap, err := sb.CreateSnapshot(ctx, &sandbox.SnapshotParams{Name: name, TTL: "1h"})
	if err != nil {
		fail(err)
	}
	// Always delete the snapshot: it costs storage.
	defer func() {
		deleted, err := snap.Delete(ctx)
		if err != nil {
			log.Println("delete snapshot:", err)
		}
		fmt.Println("deleted :", deleted)
	}()
	fmt.Println("created :", snap.ID(), snap.State())

	if err := snap.WaitUntilReady(ctx, nil); err != nil { // polls until complete
		fail(err)
	}
	fmt.Println("ready   :", snap.State())

	again, err := c.GetSnapshot(ctx, snap.ID())
	if err != nil {
		fail(err)
	}
	fmt.Println("get     :", again.Name(), again.State())

	var names []string
	for s, err := range c.ListSnapshots(&sandbox.ListSnapshotsParams{SandboxID: sb.ID()}).All(ctx) {
		if err != nil {
			fail(err)
		}
		names = append(names, s.Name())
	}
	fmt.Println("list    :", names)
}

// fail logs the error and, for an API error, the request ID to quote in a bug report.
func fail(err error) {
	var apiErr *godo.ErrorResponse
	if errors.As(err, &apiErr) {
		log.Fatalf("%v\nrequest_id: %s", err, apiErr.RequestID)
	}
	log.Fatal(err)
}
