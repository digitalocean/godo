// Command shell opens an interactive shell in a new sandbox.
//
//	go run ./examples/sandbox/17-shell
//
// Run it from a terminal. Try `ls /workspace`, then `exit`. The program prints
// the shell's exit code and deletes the sandbox.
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

	fmt.Println("Opening a shell. Try `ls /workspace`, then `exit`.")
	code, err := sb.Shell(ctx, nil)
	if err != nil {
		fail(err)
	}
	fmt.Println("shell exit code:", code)
}

// fail logs the error and, for an API error, the request ID to quote in a bug report.
func fail(err error) {
	var apiErr *godo.ErrorResponse
	if errors.As(err, &apiErr) {
		log.Fatalf("%v\nrequest_id: %s", err, apiErr.RequestID)
	}
	log.Fatal(err)
}
