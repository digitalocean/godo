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
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx := context.Background()

	c, err := sandbox.NewClient(nil)
	if err != nil {
		fail(err)
	}
	source, err := c.Create(ctx, nil)
	if err != nil {
		fail(err)
	}
	defer source.Kill(ctx)
	if _, err := source.Exec.RunShell(ctx, "echo 'written before the fork' > /workspace/note.txt", &sandbox.ExecOptions{Check: true}); err != nil {
		fail(err)
	}

	forks, err := source.Fork(ctx, 2)
	if err != nil {
		fail(err)
	}
	var snapshotID string
	for _, f := range forks {
		if f.Sandbox != nil {
			defer f.Sandbox.Kill(ctx)
		}
		if f.SnapshotID != "" {
			snapshotID = f.SnapshotID
		}
	}
	// Always delete the snapshot: it costs storage.
	if snapshotID != "" {
		defer func() {
			deleted, err := c.DeleteSnapshot(ctx, snapshotID)
			if err != nil {
				log.Println("delete snapshot:", err)
			}
			fmt.Println("deleted  : snapshot", deleted)
		}()
	}

	for i, f := range forks {
		if f.Err != nil {
			fmt.Printf("fork %d   : did not start: %v\n", i, f.Err)
			continue
		}
		note, err := f.Sandbox.Exec.RunShell(ctx, "cat /workspace/note.txt", &sandbox.ExecOptions{Check: true})
		if err != nil {
			fail(err)
		}
		fmt.Printf("fork %d   : %s  note: %s\n", i, f.Sandbox.ID(), strings.TrimSpace(note.Stdout))
	}
	fmt.Println("snapshot :", snapshotID, "(shared by the forks)")
}

// fail prints the error with the request ID when the API sent one, then exits.
func fail(err error) {
	var apiErr *godo.ErrorResponse
	if errors.As(err, &apiErr) {
		log.Fatalf("%v\nrequest_id: %s", err, apiErr.RequestID)
	}
	log.Fatal(err)
}
