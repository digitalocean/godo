// Command rollback puts a sandbox back to one of its own snapshots, keeping the
// same sandbox ID.
//
//	go run ./examples/sandbox/20-rollback
//
// You should see eight steps: create a sandbox, snapshot it, change files, check
// the changes are there, roll back, check the changes are gone, then delete the
// snapshot and the sandbox.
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
	"fmt"
	"strings"
	"time"

	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx := context.Background()

	// The three files this example plays with, printed on one line.
	showFiles := `for f in keep.txt remove-me.txt new.txt; do printf "%s=%s  " "$f" "$(cat /workspace/$f 2>/dev/null || echo "(missing)")"; done`

	c, err := sandbox.NewClient(nil)
	if err != nil {
		panic(err)
	}

	// 1. Create a sandbox. It bills while it exists, so delete it when main
	// returns (step 8).
	fmt.Println("1. create a sandbox")
	sb, err := c.Create(ctx, nil)
	if err != nil {
		panic(err)
	}
	defer sb.Kill(ctx)
	fmt.Println("   sandbox", sb.ID())
	_, err = sb.Exec.RunShell(ctx, "echo original > /workspace/keep.txt && echo doomed > /workspace/remove-me.txt", &sandbox.ExecOptions{Check: true})
	if err != nil {
		panic(err)
	}
	res, err := sb.Exec.RunShell(ctx, showFiles, &sandbox.ExecOptions{Check: true})
	if err != nil {
		panic(err)
	}
	before := strings.TrimSpace(res.Stdout)
	fmt.Println("   state    ", before)

	// 2. Snapshot it. This is the state we will roll back to. It costs storage,
	// so delete it when main returns (step 7).
	fmt.Println("2. create a snapshot and wait until it is ready")
	snap, err := sb.CreateSnapshot(ctx, &sandbox.SnapshotParams{Name: fmt.Sprintf("example-%d", time.Now().Unix()), TTL: "1h"})
	if err != nil {
		panic(err)
	}
	defer snap.Delete(ctx)
	if err := snap.WaitUntilReady(ctx, nil); err != nil {
		panic(err)
	}
	fmt.Println("   snapshot", snap.ID(), "state", snap.State())

	// 3. Make changes: edit one file, delete another, add a new one.
	fmt.Println("3. make changes")
	_, err = sb.Exec.RunShell(ctx, "echo changed > /workspace/keep.txt && rm /workspace/remove-me.txt && echo added > /workspace/new.txt", &sandbox.ExecOptions{Check: true})
	if err != nil {
		panic(err)
	}

	// 4. Check the changes are there.
	fmt.Println("4. verify the changes are there")
	res, err = sb.Exec.RunShell(ctx, showFiles, &sandbox.ExecOptions{Check: true})
	if err != nil {
		panic(err)
	}
	changed := strings.TrimSpace(res.Stdout)
	fmt.Println("   state    ", changed)
	want := "keep.txt=changed  remove-me.txt=(missing)  new.txt=added"
	if changed != want {
		panic(fmt.Sprintf("after the changes: expected %q but got %q", want, changed))
	}

	// 5. Roll back to the snapshot. The sandbox keeps its ID.
	fmt.Println("5. roll back to the snapshot")
	id := sb.ID()
	if err := sb.Rollback(ctx, snap.ID()); err != nil {
		panic(err)
	}
	fmt.Printf("   same id %v, state %s, restored from %s\n", sb.ID() == id, sb.State(), sb.Info.RestoredFromSnapshotID)

	// 6. Check the changes are gone: the files are as they were at the snapshot.
	fmt.Println("6. verify the changes are gone")
	res, err = sb.Exec.RunShell(ctx, showFiles, &sandbox.ExecOptions{Check: true})
	if err != nil {
		panic(err)
	}
	restored := strings.TrimSpace(res.Stdout)
	fmt.Println("   state    ", restored)
	if restored != before {
		panic(fmt.Sprintf("after the rollback: expected %q but got %q", before, restored))
	}
	fmt.Println("   ok: the sandbox is back to its snapshot state")

	// 7 and 8. The deferred calls delete the snapshot, then the sandbox.
	fmt.Println("7. delete the snapshot, 8. delete the sandbox")
}
