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
	"fmt"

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

	// 2. Make a directory.
	if _, _, err := sb.Files.MakeDir(ctx, "/workspace/demo"); err != nil {
		panic(err)
	}
	fmt.Println("mkdir    : /workspace/demo")

	// 3. Write a file.
	info, err := sb.Files.Write(ctx, "/workspace/demo/hello.txt", []byte("hello files\n"))
	if err != nil {
		panic(err)
	}
	fmt.Println("write    :", info.Path, info.BytesWritten, "bytes")

	// 4. Read it back.
	data, err := sb.Files.Read(ctx, "/workspace/demo/hello.txt")
	if err != nil {
		panic(err)
	}
	fmt.Printf("read     : %q\n", data)

	// 5. Check that it exists.
	ok, err := sb.Files.Exists(ctx, "/workspace/demo/hello.txt")
	if err != nil {
		panic(err)
	}
	fmt.Println("exists   :", ok)

	// 6. List the directory.
	entries, err := sb.Files.List(ctx, "/workspace/demo", nil)
	if err != nil {
		panic(err)
	}
	for _, e := range entries {
		fmt.Println("list     :", e.Name, e.Type, e.Size, "bytes")
	}

	// 7. Move the file to a new name.
	if _, err := sb.Files.Move(ctx, "/workspace/demo/hello.txt", "/workspace/demo/moved.txt"); err != nil {
		panic(err)
	}
	fmt.Println("move     : hello.txt -> moved.txt")

	// 8. Remove it and check that it is gone.
	if err := sb.Files.Remove(ctx, "/workspace/demo/moved.txt"); err != nil {
		panic(err)
	}
	ok, err = sb.Files.Exists(ctx, "/workspace/demo/moved.txt")
	if err != nil {
		panic(err)
	}
	fmt.Println("removed  : exists =", ok)
}
