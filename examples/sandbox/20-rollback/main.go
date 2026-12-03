// Command rollback puts a sandbox back to one of its own snapshots, keeping the
// same sandbox ID.
//
//	go run ./examples/sandbox/20-rollback
//
// You should see a file written, a snapshot taken, the file changed and a second
// file added, and then Rollback put the sandbox back: the first file is as it
// was and the second is gone.
//
// Rollback restores the boot disk and memory from the snapshot and returns once
// the sandbox is running again. Running commands end and in-flight file
// transfers are cancelled. The snapshot must be a COMPLETE snapshot of this same
// sandbox. A sandbox with a workspace cannot be rolled back.
//
// Needs DIGITALOCEAN_ACCESS_TOKEN. Set DIGITALOCEAN_API_URL to use another API
// address.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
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
	run := func(cmd string) string {
		res, err := sb.Exec.RunShell(ctx, cmd, &sandbox.ExecOptions{Check: true})
		if err != nil {
			fail(err)
		}
		return strings.ReplaceAll(strings.TrimSpace(res.Stdout), "\n", ", ")
	}
	run("echo before > /workspace/a.txt")

	snap, err := sb.CreateSnapshot(ctx, &sandbox.SnapshotParams{Name: fmt.Sprintf("example-%d", time.Now().Unix()), TTL: "1h"})
	if err != nil {
		fail(err)
	}
	// Always delete the snapshot: it costs storage.
	defer func() {
		deleted, err := snap.Delete(ctx)
		if err != nil {
			log.Println("delete snapshot:", err)
		}
		fmt.Println("deleted   :", deleted)
	}()
	if err := snap.WaitUntilReady(ctx, nil); err != nil {
		fail(err)
	}
	fmt.Println("snapshot  :", snap.ID())

	run("echo after > /workspace/a.txt && echo extra > /workspace/b.txt")
	fmt.Println("changed   :", run("cat /workspace/a.txt; ls /workspace"))

	id := sb.ID()
	if err := sb.Rollback(ctx, snap.ID()); err != nil {
		fail(err)
	}
	fmt.Printf("rollback  : same id %v, state %s\n", sb.ID() == id, sb.State())
	fmt.Println("restored  :", run("cat /workspace/a.txt; ls /workspace"))
}

// fail prints the error with the request ID when the API sent one, then exits.
func fail(err error) {
	var apiErr *godo.ErrorResponse
	if errors.As(err, &apiErr) {
		log.Fatalf("%v\nrequest_id: %s", err, apiErr.RequestID)
	}
	log.Fatal(err)
}
