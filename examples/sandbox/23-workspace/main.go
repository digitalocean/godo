// Command workspace keeps a file in a persistent workspace across two
// sandboxes.
//
//	go run ./examples/sandbox/23-workspace
//
// You should see a workspace created, a file written by the first sandbox, the
// first sandbox deleted, and the same file read back by a second sandbox. The
// workspace is deleted at the end.
//
// A workspace is a persistent volume. Pass its ID as CreateParams.WorkspaceID
// and it appears under /workspace; its files outlive the sandbox. A workspace
// serves one sandbox at a time, and cannot be combined with
// RestoreFromSnapshotID or Mounts. After the sandbox is deleted the workspace
// is releasing for a moment, so wait until it is available again.
//
// Needs DIGITALOCEAN_ACCESS_TOKEN. Set DIGITALOCEAN_API_URL to use another API
// address.
package main

import (
	"bytes"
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

	// 2. Create a 1 GiB workspace and wait until it is available. It is deleted
	// when main returns, after the sandboxes are gone.
	ws, err := c.CreateWorkspace(ctx, sandbox.CreateWorkspaceParams{SizeLimitGiB: 1, Name: "example"})
	if err != nil {
		panic(err)
	}
	defer func() {
		// Wait for the release, or the delete is refused with a conflict.
		if err := ws.WaitUntilAvailable(ctx, nil); err != nil {
			fmt.Println("workspace not released:", err)
		}
		if _, err := ws.Delete(ctx); err != nil {
			fmt.Println("workspace delete failed:", err)
		}
	}()
	if err := ws.WaitUntilAvailable(ctx, nil); err != nil {
		panic(err)
	}
	fmt.Println("workspace      :", ws.ID(), ws.State())

	// 3. Create a sandbox with the workspace attached.
	first, err := c.Create(ctx, &sandbox.CreateParams{WorkspaceID: ws.ID()})
	if err != nil {
		panic(err)
	}
	defer first.Kill(ctx)
	fmt.Println("first sandbox  :", first.ID(), "workspace", first.WorkspaceID())

	// 4. Write a file under /workspace.
	if _, err := first.Files.Upload(ctx, "/workspace/note.txt", strings.NewReader("saved in the workspace\n"), nil); err != nil {
		panic(err)
	}
	fmt.Println("wrote          : /workspace/note.txt")

	// 5. Delete the first sandbox. The workspace keeps the file.
	if _, err := first.Kill(ctx); err != nil {
		panic(err)
	}
	fmt.Println("deleted        :", first.ID())

	// 6. Wait for the workspace to be released by the deleted sandbox.
	if err := ws.WaitUntilAvailable(ctx, nil); err != nil {
		panic(err)
	}
	fmt.Println("workspace      :", ws.ID(), ws.State())

	// 7. Create a second sandbox with the same workspace.
	second, err := c.Create(ctx, &sandbox.CreateParams{WorkspaceID: ws.ID()})
	if err != nil {
		panic(err)
	}
	defer second.Kill(ctx)
	fmt.Println("second sandbox :", second.ID(), "workspace", second.WorkspaceID())

	// 8. Read the file back. It was written by a sandbox that no longer exists.
	var data bytes.Buffer
	if _, err := second.Files.Download(ctx, "/workspace/note.txt", &data, nil); err != nil {
		panic(err)
	}
	fmt.Printf("read           : %q\n", data.String())

	// 9. Delete the second sandbox. The deferred calls then wait for the
	// release and delete the workspace.
	if _, err := second.Kill(ctx); err != nil {
		panic(err)
	}
	fmt.Println("deleted        :", second.ID())
}
