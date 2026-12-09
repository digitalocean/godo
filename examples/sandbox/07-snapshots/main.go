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
	"fmt"
	"time"

	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx := context.Background()

	// 1. Make a client and a sandbox. The sandbox is deleted when main returns.
	c, err := sandbox.NewClient(nil)
	if err != nil {
		panic(err)
	}
	sb, err := c.Create(ctx, nil)
	if err != nil {
		panic(err)
	}
	defer sb.Kill(ctx)

	// 2. Change something, so the snapshot has state worth saving.
	_, err = sb.Exec.RunShell(ctx, "echo saved state > /tmp/state.txt", &sandbox.ExecOptions{Check: true})
	if err != nil {
		panic(err)
	}

	// 3. Take a snapshot. Names are 1 to 63 lowercase letters, digits and
	// hyphens, so add the time to make it unique. A snapshot costs storage, so
	// delete it when main returns.
	name := fmt.Sprintf("example-%d", time.Now().Unix())
	snap, err := sb.CreateSnapshot(ctx, &sandbox.SnapshotParams{Name: name, TTL: "1h"})
	if err != nil {
		panic(err)
	}
	defer snap.Delete(ctx)
	fmt.Println("created :", snap.ID(), snap.State())

	// 4. Wait until the snapshot is complete.
	if err := snap.WaitUntilReady(ctx, nil); err != nil {
		panic(err)
	}
	fmt.Println("ready   :", snap.State())

	// 5. Get it again by id.
	again, err := c.GetSnapshot(ctx, snap.ID())
	if err != nil {
		panic(err)
	}
	fmt.Println("get     :", again.Name(), again.State())

	// 6. List the snapshots of this sandbox.
	var names []string
	for s, err := range c.ListSnapshots(&sandbox.ListSnapshotsParams{SandboxID: sb.ID()}).All(ctx) {
		if err != nil {
			panic(err)
		}
		names = append(names, s.Name())
	}
	fmt.Println("list    :", names)
}
