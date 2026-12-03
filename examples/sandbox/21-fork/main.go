// Command fork starts copies of a sandbox from its current state.
//
//	go run ./examples/sandbox/21-fork
//
// You should see two forks start, each already holding the file written before
// the fork, and the one snapshot they share.
//
// Fork takes a count from 1 to 4. Every fork starts from one snapshot that you
// own: it counts against your snapshot quota until you delete it, and deleting
// it does not affect the forks. A fork that cannot start comes back with Err set
// while the others start, so check each result. The source must be running or
// paused and have no workspace. A retry creates new forks.
//
// Needs DIGITALOCEAN_ACCESS_TOKEN. Set DIGITALOCEAN_API_URL to use another API
// address.
package main

import (
	"context"
	"fmt"
	"strings"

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

	// 3. Write a file in it. Every fork should start with this file.
	_, err = source.Exec.RunShell(ctx, "echo 'written before the fork' > /workspace/note.txt", &sandbox.ExecOptions{Check: true})
	if err != nil {
		panic(err)
	}

	// 4. Fork it twice. The forks share one snapshot.
	forks, err := source.Fork(ctx, 2)
	if err != nil {
		panic(err)
	}

	// 5. Delete the forks and the snapshot when main returns. A fork that did
	// not start has no sandbox. The snapshot costs storage, so delete it too.
	snapshotID := ""
	for _, f := range forks {
		if f.Sandbox != nil {
			defer f.Sandbox.Kill(ctx)
		}
		if f.SnapshotID != "" {
			snapshotID = f.SnapshotID
		}
	}
	if snapshotID != "" {
		defer c.DeleteSnapshot(ctx, snapshotID)
	}

	// 6. Check each fork: it should hold the file. Check Err first.
	for i, f := range forks {
		if f.Err != nil {
			fmt.Printf("fork %d   : did not start: %v\n", i, f.Err)
			continue
		}
		note, err := f.Sandbox.Exec.RunShell(ctx, "cat /workspace/note.txt", &sandbox.ExecOptions{Check: true})
		if err != nil {
			panic(err)
		}
		fmt.Printf("fork %d   : %s  note: %s\n", i, f.Sandbox.ID(), strings.TrimSpace(note.Stdout))
	}
	fmt.Println("snapshot :", snapshotID, "(shared by the forks)")
}
