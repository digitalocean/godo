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
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx := context.Background()

	// 1. Read the bucket settings. Stop with a note if any is missing.
	bucket, endpoint := os.Getenv("SPACES_BUCKET"), os.Getenv("SPACES_ENDPOINT")
	accessKey, secretKey := os.Getenv("SPACES_ACCESS_KEY"), os.Getenv("SPACES_SECRET_KEY")
	prefix := os.Getenv("SPACES_PREFIX")
	if bucket == "" || endpoint == "" || accessKey == "" || secretKey == "" {
		fmt.Println("Set SPACES_BUCKET, SPACES_ENDPOINT, SPACES_ACCESS_KEY and SPACES_SECRET_KEY to run this example.")
		return
	}
	readOnlyPath := "/workspace/readonly"
	readWritePath := "/workspace/readwrite"
	name := fmt.Sprintf("sandbox-example-%d.txt", time.Now().Unix())

	c, err := sandbox.NewClient(nil)
	if err != nil {
		panic(err)
	}

	// 2. Create a sandbox with the bucket mounted twice: once read-only, once
	// read-write. It is deleted when main returns.
	sb, err := c.Create(ctx, &sandbox.CreateParams{Mounts: []godo.SandboxMount{
		{Path: readOnlyPath, Bucket: bucket, Endpoint: endpoint, Prefix: prefix, AccessKey: accessKey, SecretKey: secretKey, ReadOnly: true},
		{Path: readWritePath, Bucket: bucket, Endpoint: endpoint, Prefix: prefix, AccessKey: accessKey, SecretKey: secretKey, ReadOnly: false},
	}})
	if err != nil {
		panic(err)
	}
	defer sb.Kill(ctx)
	// Also remove the test file from your bucket if a later step fails. This
	// runs before the sandbox is deleted.
	defer sb.Exec.RunShell(ctx, "rm -f "+readWritePath+"/"+name, nil)
	fmt.Println("sandbox", sb.ID())
	fmt.Println(readOnlyPath, "read-only")
	fmt.Println(readWritePath, "read-write")

	// 3. Write to the read-only mount. This should fail.
	denied, err := sb.Exec.RunShell(ctx, "echo hello > "+readOnlyPath+"/"+name, nil)
	if err != nil {
		panic(err)
	}
	fmt.Printf("read-only write: exit %d %s\n", denied.ExitCode, strings.TrimSpace(denied.Stderr))
	if denied.ExitCode == 0 {
		panic("the write to the read-only mount worked, which it should not")
	}

	// 4. Write to the read-write mount. This should work.
	_, err = sb.Exec.RunShell(ctx, "echo hello > "+readWritePath+"/"+name, &sandbox.ExecOptions{Check: true})
	if err != nil {
		panic(err)
	}
	fmt.Println("read-write write: wrote", readWritePath+"/"+name)

	// 5. List the read-write mount. The file should be there.
	listing, err := sb.Exec.RunShell(ctx, "ls -la "+readWritePath, &sandbox.ExecOptions{Check: true})
	if err != nil {
		panic(err)
	}
	fmt.Print(listing.Stdout)
	if !strings.Contains(listing.Stdout, name) {
		panic(name + " is not in the listing")
	}

	// 6. Delete the file and list again. It should be gone.
	_, err = sb.Exec.RunShell(ctx, "rm "+readWritePath+"/"+name, &sandbox.ExecOptions{Check: true})
	if err != nil {
		panic(err)
	}
	after, err := sb.Exec.RunShell(ctx, "ls "+readWritePath, &sandbox.ExecOptions{Check: true})
	if err != nil {
		panic(err)
	}
	fmt.Println("file still listed:", strings.Contains(after.Stdout, name))
	if strings.Contains(after.Stdout, name) {
		panic(name + " is still in the listing")
	}
}
