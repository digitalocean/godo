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
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

func main() {
	if err := demo(context.Background()); err != nil {
		var apiErr *godo.ErrorResponse
		if errors.As(err, &apiErr) {
			log.Fatalf("%v\nrequest_id: %s", err, apiErr.RequestID)
		}
		log.Fatal(err)
	}
}

// demo returns errors instead of exiting, so the deferred cleanups below always run.
func demo(ctx context.Context) error {
	c, err := sandbox.NewClient(nil)
	if err != nil {
		return err
	}

	// 1. Create the sandbox.
	fmt.Println("1. create a sandbox")
	sb, err := c.Create(ctx, nil)
	if err != nil {
		return err
	}
	// 8. The sandbox bills while it exists, so it is always deleted, also on errors.
	defer func() {
		killed, err := sb.Kill(ctx)
		if err != nil {
			log.Println("delete sandbox:", err)
		}
		fmt.Println("8. delete the sandbox:", killed)
	}()
	fmt.Println("   sandbox", sb.ID())

	run := func(cmd string) (string, error) {
		res, err := sb.Exec.RunShell(ctx, cmd, &sandbox.ExecOptions{Check: true})
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(res.Stdout), nil
	}
	// files shows the three files this example plays with, on one line.
	files := func() (string, error) {
		return run(`for f in keep.txt remove-me.txt new.txt; do printf "%s=%s  " "$f" "$(cat /workspace/$f 2>/dev/null || echo "(missing)")"; done`)
	}
	check := func(label, got, want string) error {
		if got != want {
			return fmt.Errorf("%s: expected %q but got %q", label, want, got)
		}
		return nil
	}

	if _, err := run("echo original > /workspace/keep.txt && echo doomed > /workspace/remove-me.txt"); err != nil {
		return err
	}
	before, err := files()
	if err != nil {
		return err
	}
	fmt.Println("   state    ", before)

	// 2. Snapshot it. The snapshot is what we will roll back to.
	fmt.Println("2. create a snapshot and wait until it is ready")
	snap, err := sb.CreateSnapshot(ctx, &sandbox.SnapshotParams{Name: fmt.Sprintf("example-%d", time.Now().Unix()), TTL: "1h"})
	if err != nil {
		return err
	}
	// 7. The snapshot costs storage, so it is always deleted too.
	defer func() {
		deleted, err := snap.Delete(ctx)
		if err != nil {
			log.Println("delete snapshot:", err)
		}
		fmt.Println("7. delete the snapshot:", deleted)
	}()
	if err := snap.WaitUntilReady(ctx, nil); err != nil {
		return err
	}
	fmt.Println("   snapshot", snap.ID(), "state", snap.State())

	// 3. Change things: edit one file, delete another, add a new one.
	fmt.Println("3. make changes")
	if _, err := run("echo changed > /workspace/keep.txt && rm /workspace/remove-me.txt && echo added > /workspace/new.txt"); err != nil {
		return err
	}

	// 4. The changes are there.
	fmt.Println("4. verify the changes are there")
	changed, err := files()
	if err != nil {
		return err
	}
	fmt.Println("   state    ", changed)
	if err := check("after the changes", changed, "keep.txt=changed  remove-me.txt=(missing)  new.txt=added"); err != nil {
		return err
	}

	// 5. Roll back. The sandbox keeps its ID.
	fmt.Println("5. roll back to the snapshot")
	id := sb.ID()
	if err := sb.Rollback(ctx, snap.ID()); err != nil {
		return err
	}
	fmt.Printf("   same id %v, state %s, restored from %s\n", sb.ID() == id, sb.State(), sb.Info.RestoredFromSnapshotID)

	// 6. The changes are gone: the files are as they were when the snapshot was taken.
	fmt.Println("6. verify the changes are gone")
	restored, err := files()
	if err != nil {
		return err
	}
	fmt.Println("   state    ", restored)
	if err := check("after the rollback", restored, before); err != nil {
		return err
	}
	fmt.Println("   ok: the sandbox is back to its snapshot state")
	return nil
}
