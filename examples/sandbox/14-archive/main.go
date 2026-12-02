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
	"errors"
	"fmt"
	"io"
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

	// Build a tar in memory with the standard library.
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for name, body := range map[string]string{
		"README.md":    "# my project\n",
		"src/main.py":  "print('hi from the archive')\n",
		"src/util.txt": "helper\n",
	} {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body))}); err != nil {
			fail(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			fail(err)
		}
	}
	if err := tw.Close(); err != nil {
		fail(err)
	}

	// Upload: the tar is unpacked into the directory.
	info, err := sb.Files.WriteArchive(ctx, "/workspace/project", buf.Bytes())
	if err != nil {
		fail(err)
	}
	fmt.Println("uploaded :", info.Path, info.BytesWritten, "bytes")

	res, err := sb.Exec.RunShell(ctx, "cd /workspace/project && find . -type f | sort && python3 src/main.py", &sandbox.ExecOptions{Check: true})
	if err != nil {
		fail(err)
	}
	fmt.Print("in sandbox:\n", res.Stdout)

	// Download a directory as a tar and list its entries.
	data, err := sb.Files.ReadArchive(ctx, "/workspace/project")
	if err != nil {
		fail(err)
	}
	fmt.Println("downloaded dir:", len(data), "bytes")
	listTar(data)

	// ReadArchive needs a directory. A file path is rejected with 400 ("as_archive
	// requires a directory path"); read a single file with Files.Read instead.
	if _, err := sb.Files.ReadArchive(ctx, "/workspace/project/README.md"); sandbox.IsInvalidRequest(err) {
		var apiErr *godo.ErrorResponse
		errors.As(err, &apiErr)
		fmt.Printf("file as tar: rejected (request_id=%s)\n", apiErr.RequestID)
	} else if err != nil {
		fail(err)
	}
}

func listTar(data []byte) {
	tr := tar.NewReader(bytes.NewReader(data))
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return
		}
		if err != nil {
			fail(err)
		}
		fmt.Printf("  %s (%d bytes)\n", h.Name, h.Size)
	}
}

// fail logs the error and, for an API error, the request ID to quote in a bug report.
func fail(err error) {
	var apiErr *godo.ErrorResponse
	if errors.As(err, &apiErr) {
		log.Fatalf("%v\nrequest_id: %s", err, apiErr.RequestID)
	}
	log.Fatal(err)
}
