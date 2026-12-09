// Command files works with files in the sandbox: make a directory, upload, download,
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
	"bytes"
	"context"
	"fmt"
	"strings"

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

	// 3. Upload a file. The bytes go to the sandbox through DigitalOcean
	// Spaces, so the same call also handles a file of up to 50 GiB.
	up, err := sb.Files.Upload(ctx, "/workspace/demo/hello.txt", strings.NewReader("hello files\n"), nil)
	if err != nil {
		panic(err)
	}
	fmt.Println("upload   :", up.BytesWritten, "bytes, sha256", up.SHA256[:12])

	// 4. Download it back into a buffer. The SHA-256 is checked on the way.
	var data bytes.Buffer
	if _, err := sb.Files.Download(ctx, "/workspace/demo/hello.txt", &data, nil); err != nil {
		panic(err)
	}
	fmt.Printf("download : %q\n", data.String())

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
