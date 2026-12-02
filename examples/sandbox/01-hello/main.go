// Command hello creates a sandbox, runs a command in it, prints the result and
// deletes the sandbox.
//
//	go run ./examples/sandbox/01-hello
//
// You should see the sandbox id, the output of echo and uname -a, exit code 0
// and ok true, then a line saying the sandbox was deleted.
//
// Needs DIGITALOCEAN_ACCESS_TOKEN. Set DIGITALOCEAN_API_URL to use another API
// address.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx := context.Background()

	c, err := sandbox.NewClient(nil) // reads DIGITALOCEAN_ACCESS_TOKEN
	if err != nil {
		fail(err)
	}

	sb, err := c.Create(ctx, nil) // template "coding-base", size "mars-2vcpu-4gb"
	if err != nil {
		fail(err)
	}
	// Kill the sandbox when main returns, also after an error.
	defer func() {
		if _, err := sb.Kill(ctx); err != nil {
			log.Println("kill:", err)
		}
		fmt.Println("sandbox deleted")
	}()
	fmt.Printf("sandbox %s is %s\n", sb.ID(), sb.State())

	res, err := sb.Exec.RunShell(ctx, "echo hello from the sandbox; uname -a", nil)
	if err != nil {
		fail(err)
	}
	fmt.Println("stdout   :", strings.TrimSpace(res.Stdout))
	fmt.Println("exit code:", res.ExitCode)
	fmt.Println("ok       :", res.OK)
}

// fail logs the error and, for an API error, the request ID to quote in a bug report.
func fail(err error) {
	var apiErr *godo.ErrorResponse
	if errors.As(err, &apiErr) {
		log.Fatalf("%v\nrequest_id: %s", err, apiErr.RequestID)
	}
	log.Fatal(err)
}
