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
	source, err := c.Create(ctx, nil)
	if err != nil {
		fail(err)
	}
	defer source.Kill(ctx)
	if _, err := source.Exec.RunShell(ctx, "echo 'from the first sandbox' > /workspace/note.txt", &sandbox.ExecOptions{Check: true}); err != nil {
		fail(err)
	}
	fmt.Println("source   :", source.ID())

	name := fmt.Sprintf("example-%d", time.Now().Unix())
	snap, err := source.CreateSnapshot(ctx, &sandbox.SnapshotParams{Name: name, TTL: "1h"})
	if err != nil {
		fail(err)
	}
	// Always delete the snapshot: it costs storage.
	defer func() {
		deleted, err := snap.Delete(ctx)
		if err != nil {
			log.Println("delete snapshot:", err)
		}
		fmt.Println("deleted  :", deleted)
	}()
	if err := snap.WaitUntilReady(ctx, nil); err != nil {
		fail(err)
	}
	fmt.Println("snapshot :", snap.ID(), snap.State())

	// The snapshot is a copy: the source can go away first.
	restored, err := c.Create(ctx, &sandbox.CreateParams{RestoreFromSnapshotID: snap.ID()})
	if err != nil {
		fail(err)
	}
	defer restored.Kill(ctx)
	fmt.Println("restored :", restored.ID())
	note, err := restored.Exec.RunShell(ctx, "cat /workspace/note.txt", &sandbox.ExecOptions{Check: true})
	if err != nil {
		fail(err)
	}
	fmt.Println("file     :", strings.TrimSpace(note.Stdout))
}

// fail prints the error with the request ID when the API sent one, then exits.
func fail(err error) {
	var apiErr *godo.ErrorResponse
	if errors.As(err, &apiErr) {
		log.Fatalf("%v\nrequest_id: %s", err, apiErr.RequestID)
	}
	log.Fatal(err)
}
