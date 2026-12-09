// Command restore starts a new sandbox from a snapshot: the memory and disk come
// back as they were.
//
//	go run ./examples/sandbox/18-restore
//
// You should see a file written in the first sandbox, a snapshot taken, and a
// second sandbox that already has the file when it starts.
//
// Set CreateParams.RestoreFromSnapshotID to start from a snapshot. Size must
// match the source sandbox (set it if the source did not use the default).
// EnvVars must be empty: the snapshot keeps its environment.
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

	// 1. Make a client.
	c, err := sandbox.NewClient(nil)
	if err != nil {
		panic(err)
	}

	// 2. Create the source sandbox. It is deleted when main returns.
	source, err := c.Create(ctx, nil)
	if err != nil {
		panic(err)
	}
	defer source.Kill(ctx)
	fmt.Println("source   :", source.ID())

	// 3. Write a file in it. This is the state the snapshot will keep.
	_, err = source.Exec.RunShell(ctx, "echo 'from the first sandbox' > /workspace/note.txt", &sandbox.ExecOptions{Check: true})
	if err != nil {
		panic(err)
	}

	// 4. Snapshot it. A snapshot costs storage, so delete it when main returns.
	name := fmt.Sprintf("example-%d", time.Now().Unix())
	snap, err := source.CreateSnapshot(ctx, &sandbox.SnapshotParams{Name: name, TTL: "1h"})
	if err != nil {
		panic(err)
	}
	defer snap.Delete(ctx)

	// 5. Wait until the snapshot is complete.
	if err := snap.WaitUntilReady(ctx, nil); err != nil {
		panic(err)
	}
	fmt.Println("snapshot :", snap.ID(), snap.State())

	// 6. Start a new sandbox from the snapshot. The snapshot is a copy, so the
	// source could be deleted first.
	restored, err := c.Create(ctx, &sandbox.CreateParams{RestoreFromSnapshotID: snap.ID()})
	if err != nil {
		panic(err)
	}
	defer restored.Kill(ctx)
	fmt.Println("restored :", restored.ID())

	// 7. The file is already there.
	note, err := restored.Exec.RunShell(ctx, "cat /workspace/note.txt", &sandbox.ExecOptions{Check: true})
	if err != nil {
		panic(err)
	}
	fmt.Println("file     :", strings.TrimSpace(note.Stdout))
}
