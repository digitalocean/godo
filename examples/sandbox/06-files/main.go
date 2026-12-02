// Command files works with files in the sandbox: make a directory, write, read,
// list, move and remove.
//
//	go run ./examples/sandbox/06-files
//
// You should see each files call succeed. Paths must be under /workspace.
//
// Needs DIGITALOCEAN_ACCESS_TOKEN. Set DIGITALOCEAN_API_URL to use another API
// address.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"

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

	if _, _, err := sb.Files.MakeDir(ctx, "/workspace/demo"); err != nil {
		fail(err)
	}
	info, err := sb.Files.Write(ctx, "/workspace/demo/hello.txt", []byte("hello files\n"))
	if err != nil {
		fail(err)
	}
	fmt.Println("write    :", info.Path, info.BytesWritten, "bytes")

	data, err := sb.Files.Read(ctx, "/workspace/demo/hello.txt")
	if err != nil {
		fail(err)
	}
	fmt.Printf("read     : %q\n", data)

	ok, err := sb.Files.Exists(ctx, "/workspace/demo/hello.txt")
	if err != nil {
		fail(err)
	}
	fmt.Println("exists   :", ok)

	entries, err := sb.Files.List(ctx, "/workspace/demo", nil)
	if err != nil {
		fail(err)
	}
	for _, e := range entries {
		fmt.Println("list     :", e.Name, e.Type, e.Size, "bytes")
	}

	if _, err := sb.Files.Move(ctx, "/workspace/demo/hello.txt", "/workspace/demo/moved.txt"); err != nil {
		fail(err)
	}
	if err := sb.Files.Remove(ctx, "/workspace/demo/moved.txt"); err != nil {
		fail(err)
	}
	ok, err = sb.Files.Exists(ctx, "/workspace/demo/moved.txt")
	if err != nil {
		fail(err)
	}
	fmt.Println("moved and removed, exists:", ok)
}

// fail logs the error and, for an API error, the request ID to quote in a bug report.
func fail(err error) {
	var apiErr *godo.ErrorResponse
	if errors.As(err, &apiErr) {
		log.Fatalf("%v\nrequest_id: %s", err, apiErr.RequestID)
	}
	log.Fatal(err)
}
