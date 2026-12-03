// Command mounts mounts one Spaces or S3 bucket twice, read-only and
// read-write, and uses both.
//
//	SPACES_BUCKET=my-bucket SPACES_ENDPOINT=https://nyc3.digitaloceanspaces.com \
//	SPACES_ACCESS_KEY=... SPACES_SECRET_KEY=... go run ./examples/sandbox/22-mounts
//
// Needs DIGITALOCEAN_ACCESS_TOKEN (and DIGITALOCEAN_API_URL for another API
// address), a team enrolled for S3 mounts, and a bucket you can write to.
// SPACES_PREFIX is optional and limits both mounts to a folder in the bucket.
// Without the SPACES_* variables the program says what is missing and exits.
// You should see a write to the read-only mount fail, a write to the read-write
// mount work, the file in the listing, then the file removed again and the
// sandbox deleted.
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
	"time"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

const (
	roPath = "/workspace/readonly"
	rwPath = "/workspace/readwrite"
)

func main() {
	bucket, endpoint := os.Getenv("SPACES_BUCKET"), os.Getenv("SPACES_ENDPOINT")
	accessKey, secretKey := os.Getenv("SPACES_ACCESS_KEY"), os.Getenv("SPACES_SECRET_KEY")
	if bucket == "" || endpoint == "" || accessKey == "" || secretKey == "" {
		fmt.Println("Set SPACES_BUCKET, SPACES_ENDPOINT, SPACES_ACCESS_KEY and SPACES_SECRET_KEY to run this example.")
		return
	}
	mount := func(path string, readOnly bool) godo.SandboxMount {
		return godo.SandboxMount{
			Path: path, Bucket: bucket, Endpoint: endpoint, Prefix: os.Getenv("SPACES_PREFIX"),
			AccessKey: accessKey, SecretKey: secretKey, ReadOnly: readOnly,
		}
	}

	if err := demo(context.Background(), mount(roPath, true), mount(rwPath, false)); err != nil {
		var apiErr *godo.ErrorResponse
		if errors.As(err, &apiErr) {
			log.Fatalf("%v\nrequest_id: %s", err, apiErr.RequestID)
		}
		log.Fatal(err)
	}
}

// demo returns errors instead of exiting, so the deferred cleanup always runs.
func demo(ctx context.Context, ro, rw godo.SandboxMount) error {
	c, err := sandbox.NewClient(nil)
	if err != nil {
		return err
	}
	name := fmt.Sprintf("sandbox-example-%d.txt", time.Now().Unix())

	// 1. Create a sandbox with the bucket mounted twice: once read-only, once read-write.
	fmt.Println("1. create a sandbox with two mounts")
	sb, err := c.Create(ctx, &sandbox.CreateParams{Mounts: []godo.SandboxMount{ro, rw}})
	if err != nil {
		return err
	}
	defer func() {
		// Best effort: do not leave the file in your bucket if a step failed.
		sb.Exec.RunShell(ctx, "rm -f "+rwPath+"/"+name, nil)
		// 6. Delete the sandbox.
		killed, err := sb.Kill(ctx)
		if err != nil {
			log.Println("delete sandbox:", err)
		}
		fmt.Println("6. delete the sandbox:", killed)
	}()
	fmt.Println("   sandbox", sb.ID())
	fmt.Println("  ", roPath, " read-only")
	fmt.Println("  ", rwPath, " read-write")

	// 2. Writing to the read-only mount fails.
	fmt.Println("2. write to the read-only mount (this should fail)")
	denied, err := sb.Exec.RunShell(ctx, "echo hello > "+roPath+"/"+name, nil)
	if err != nil {
		return err
	}
	msg := strings.TrimSpace(denied.Stderr)
	if msg == "" {
		msg = strings.TrimSpace(denied.Stdout)
	}
	fmt.Printf("   exit %d: %s\n", denied.ExitCode, msg)
	if denied.ExitCode == 0 {
		return errors.New("the write to the read-only mount worked, which it should not")
	}

	// 3. Writing to the read-write mount works.
	fmt.Println("3. write to the read-write mount (this should work)")
	if _, err := sb.Exec.RunShell(ctx, "echo hello > "+rwPath+"/"+name, &sandbox.ExecOptions{Check: true}); err != nil {
		return err
	}
	fmt.Println("   wrote", rwPath+"/"+name)

	// 4. List the read-write mount: the file is there.
	fmt.Println("4. list the read-write mount")
	listing, err := sb.Exec.RunShell(ctx, "ls -la "+rwPath, &sandbox.ExecOptions{Check: true})
	if err != nil {
		return err
	}
	for _, line := range strings.Split(strings.TrimRight(listing.Stdout, "\n"), "\n") {
		fmt.Println("  ", line)
	}
	if !strings.Contains(listing.Stdout, name) {
		return fmt.Errorf("%s is not in the listing", name)
	}

	// 5. Delete the file from the read-write mount and check it is gone.
	fmt.Println("5. delete the file from the read-write mount")
	if _, err := sb.Exec.RunShell(ctx, "rm "+rwPath+"/"+name, &sandbox.ExecOptions{Check: true}); err != nil {
		return err
	}
	after, err := sb.Exec.RunShell(ctx, "ls "+rwPath, &sandbox.ExecOptions{Check: true})
	if err != nil {
		return err
	}
	still := strings.Contains(after.Stdout, name)
	fmt.Println("   file still listed:", still)
	if still {
		return fmt.Errorf("%s is still in the listing", name)
	}
	return nil
}
