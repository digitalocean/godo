// Command mounts mounts a Spaces or S3 bucket into a sandbox with FUSE.
//
//	SPACES_BUCKET=my-bucket SPACES_ENDPOINT=https://nyc3.digitaloceanspaces.com \
//	SPACES_ACCESS_KEY=... SPACES_SECRET_KEY=... go run ./examples/sandbox/22-mounts
//
// Needs DIGITALOCEAN_ACCESS_TOKEN (and DIGITALOCEAN_API_URL for another API
// address), and a team enrolled for S3 mounts. Without the SPACES_* variables the
// program says what is missing and exits. You should see the bucket's files
// listed under /workspace/data, read-only.
//
// CreateParams.Mounts takes up to 8. Path is a plain absolute path below
// /workspace, Bucket is the name only, Endpoint is an https:// URL, and Prefix
// limits the mount to a folder in the bucket. The keys are used for the mount
// only: they are not put in the sandbox environment and are never returned.
// Mounts cannot be combined with RestoreFromSnapshotID.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx := context.Background()

	bucket, endpoint := os.Getenv("SPACES_BUCKET"), os.Getenv("SPACES_ENDPOINT")
	accessKey, secretKey := os.Getenv("SPACES_ACCESS_KEY"), os.Getenv("SPACES_SECRET_KEY")
	if bucket == "" || endpoint == "" || accessKey == "" || secretKey == "" {
		fmt.Println("Set SPACES_BUCKET, SPACES_ENDPOINT, SPACES_ACCESS_KEY and SPACES_SECRET_KEY to run this example.")
		return
	}

	c, err := sandbox.NewClient(nil)
	if err != nil {
		fail(err)
	}
	sb, err := c.Create(ctx, &sandbox.CreateParams{
		Mounts: []godo.SandboxMount{{
			Path: "/workspace/data", Bucket: bucket, Endpoint: endpoint,
			AccessKey: accessKey, SecretKey: secretKey, ReadOnly: true,
		}},
	})
	if err != nil {
		fail(err)
	}
	defer sb.Kill(ctx)

	list, err := sb.Exec.RunShell(ctx, "ls -la /workspace/data | head -20", &sandbox.ExecOptions{Check: true})
	if err != nil {
		fail(err)
	}
	fmt.Println(strings.TrimSpace(list.Stdout))
	write, err := sb.Exec.RunShell(ctx, "touch /workspace/data/x 2>&1", nil)
	if err != nil {
		fail(err)
	}
	fmt.Printf("write     : exit %d (read-only mount): %s\n", write.ExitCode, strings.TrimSpace(write.Stdout))
}

// fail prints the error with the request ID when the API sent one, then exits.
func fail(err error) {
	var apiErr *godo.ErrorResponse
	if errors.As(err, &apiErr) {
		log.Fatalf("%v\nrequest_id: %s", err, apiErr.RequestID)
	}
	log.Fatal(err)
}
