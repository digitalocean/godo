// Command archive moves a whole directory in and out of a sandbox as a tar
// archive: WriteArchive uploads a tar into a directory, ReadArchive downloads a
// directory or a file as a tar.
//
//	go run ./examples/sandbox/14-archive
//
// You should see the files the sandbox has after the upload, then the names in
// the tar you download back. Paths must be under /workspace.
//
// Needs DIGITALOCEAN_ACCESS_TOKEN. Set DIGITALOCEAN_API_URL to use another API
// address.
package main

import (
	"archive/tar"
	"bytes"
	"context"
	"fmt"
	"io"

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

	// 2. Build a tar in memory with the standard library.
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for name, body := range map[string]string{
		"README.md":    "# my project\n",
		"src/main.py":  "print('hi from the archive')\n",
		"src/util.txt": "helper\n",
	} {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body))}); err != nil {
			panic(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			panic(err)
		}
	}
	if err := tw.Close(); err != nil {
		panic(err)
	}

	// 3. Upload: the tar is unpacked into the directory.
	info, err := sb.Files.WriteArchive(ctx, "/workspace/project", buf.Bytes())
	if err != nil {
		panic(err)
	}
	fmt.Println("uploaded :", info.Path, info.BytesWritten, "bytes")

	// 4. Look at the files inside the sandbox and run one of them.
	res, err := sb.Exec.RunShell(ctx, "cd /workspace/project && find . -type f | sort && python3 src/main.py", &sandbox.ExecOptions{Check: true})
	if err != nil {
		panic(err)
	}
	fmt.Print("in sandbox:\n", res.Stdout)

	// 5. Download the directory as a tar.
	data, err := sb.Files.ReadArchive(ctx, "/workspace/project")
	if err != nil {
		panic(err)
	}
	fmt.Println("downloaded dir:", len(data), "bytes")

	// 6. List the entries of the tar you got back.
	tr := tar.NewReader(bytes.NewReader(data))
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			panic(err)
		}
		fmt.Printf("  %s (%d bytes)\n", h.Name, h.Size)
	}

	// 7. ReadArchive needs a directory. A file path is rejected with 400; read a
	// single file with Files.Read instead.
	_, err = sb.Files.ReadArchive(ctx, "/workspace/project/README.md")
	if !sandbox.IsInvalidRequest(err) {
		panic(fmt.Sprintf("expected an invalid request error, got %v", err))
	}
	fmt.Println("file as tar: rejected,", err)
}
