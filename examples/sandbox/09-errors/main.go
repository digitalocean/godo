// Command errors catches the typed errors of the SDK.
//
//	go run ./examples/sandbox/09-errors
//
// You should see API errors told apart with the sandbox.Is helpers (not found,
// invalid request, unauthorized) with status and request id, a check done by
// the SDK itself, and a CommandError from Check.
//
// An API error is a *godo.ErrorResponse. Its Error() text already has the
// request id, but errors.As gives you the status and RequestID as fields.
//
// Needs DIGITALOCEAN_ACCESS_TOKEN. Set DIGITALOCEAN_API_URL to use another API
// address.
package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx := context.Background()
	missing := "00000000-0000-0000-0000-000000000000"

	// 1. Make a client.
	c, err := sandbox.NewClient(nil)
	if err != nil {
		panic(err)
	}

	// 2. 404: there is no sandbox with this id. errors.As unwraps the API error.
	_, err = c.Get(ctx, missing)
	var apiErr *godo.ErrorResponse
	if !sandbox.IsNotFound(err) || !errors.As(err, &apiErr) {
		panic(fmt.Sprintf("expected not found, got %v", err))
	}
	fmt.Printf("not found : status=%d request_id=%s\n", apiErr.Response.StatusCode, apiErr.RequestID)

	// 3. 422: the API rejects the request. "no-such-size" is not a size.
	_, err = c.Create(ctx, &sandbox.CreateParams{Size: "no-such-size"})
	if !sandbox.IsInvalidRequest(err) || !errors.As(err, &apiErr) {
		panic(fmt.Sprintf("expected invalid request, got %v", err))
	}
	fmt.Printf("invalid   : status=%d request_id=%s\n", apiErr.Response.StatusCode, apiErr.RequestID)

	// 4. 401: a client with a wrong token. Your real token is not touched.
	bad, err := sandbox.NewClient(&sandbox.Config{Token: "not-a-real-token"})
	if err != nil {
		panic(err)
	}
	_, err = bad.Get(ctx, missing)
	if !sandbox.IsUnauthorized(err) || !errors.As(err, &apiErr) {
		panic(fmt.Sprintf("expected unauthorized, got %v", err))
	}
	fmt.Printf("auth      : status=%d request_id=%s\n", apiErr.Response.StatusCode, apiErr.RequestID)

	// 5. Create a sandbox. It is deleted when main returns.
	sb, err := c.Create(ctx, nil)
	if err != nil {
		panic(err)
	}
	defer sb.Kill(ctx)

	// 6. The SDK checks some things before it sends a request. A bad snapshot
	// name ("Bad Name" has a capital letter and a space) is a plain error, not an
	// API error.
	_, err = sb.CreateSnapshot(ctx, &sandbox.SnapshotParams{Name: "Bad Name"})
	if err == nil {
		panic("expected an error for a bad snapshot name")
	}
	fmt.Printf("bad name  : api error=%v: %v\n", errors.As(err, &apiErr), err)

	// 7. Check turns a non-zero exit into a *CommandError that carries the result.
	_, err = sb.Exec.RunShell(ctx, "echo no >&2; exit 5", &sandbox.ExecOptions{Check: true})
	var cmdErr *sandbox.CommandError
	if !errors.As(err, &cmdErr) {
		panic(fmt.Sprintf("expected a CommandError, got %v", err))
	}
	fmt.Printf("command   : exit_code=%d stderr=%q\n", cmdErr.Result.ExitCode, cmdErr.Result.Stderr)
}
