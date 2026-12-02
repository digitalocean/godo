// Command errors catches the typed errors of the SDK.
//
//	go run ./examples/sandbox/09-errors
//
// You should see API errors told apart with the sandbox.Is helpers (not found,
// invalid request, unauthorized) with status and request id, a check done by
// the SDK itself, and a CommandError from Check.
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

const missing = "00000000-0000-0000-0000-000000000000"

// show prints the status and request ID of an API error.
func show(label string, err error) {
	var apiErr *godo.ErrorResponse
	if errors.As(err, &apiErr) {
		fmt.Printf("%s: status=%d request_id=%s\n    %v\n", label, apiErr.Response.StatusCode, apiErr.RequestID, err)
		return
	}
	fmt.Printf("%s: %v\n", label, err)
}

func main() {
	ctx := context.Background()

	c, err := sandbox.NewClient(nil)
	if err != nil {
		log.Fatal(err)
	}

	// 404: no such sandbox.
	if _, err := c.Get(ctx, missing); sandbox.IsNotFound(err) {
		show("not found ", err)
	}

	// 422: the API rejects the request. "no-such-size" is not a size.
	if _, err := c.Create(ctx, &sandbox.CreateParams{Size: "no-such-size"}); sandbox.IsInvalidRequest(err) {
		show("invalid   ", err)
	}

	// 401: use a client with a wrong token. Your real token and environment are not touched.
	bad, err := sandbox.NewClient(&sandbox.Config{Token: "not-a-real-token"})
	if err != nil {
		log.Fatal(err)
	}
	if _, err := bad.Get(ctx, missing); sandbox.IsUnauthorized(err) {
		show("auth      ", err)
	}

	sb, err := c.Create(ctx, nil)
	if err != nil {
		show("create", err)
		log.Fatal(err)
	}
	defer sb.Kill(ctx)

	// Some checks run in the SDK before any request is sent. A bad snapshot name
	// ("Bad Name": capital letter and space) is a plain error, not an API error.
	if _, err := sb.CreateSnapshot(ctx, &sandbox.SnapshotParams{Name: "Bad Name"}); err != nil {
		var apiErr *godo.ErrorResponse
		fmt.Printf("bad name  : api error=%v: %v\n", errors.As(err, &apiErr), err)
	}

	// Check turns a non-zero exit into a *CommandError that carries the result.
	_, err = sb.Exec.RunShell(ctx, "echo no >&2; exit 5", &sandbox.ExecOptions{Check: true})
	var cmdErr *sandbox.CommandError
	if errors.As(err, &cmdErr) {
		fmt.Printf("command   : exit_code=%d stderr=%q\n", cmdErr.Result.ExitCode, cmdErr.Result.Stderr)
	}
}
