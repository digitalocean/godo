// Command network shows egress and secrets: a sandbox with no internet access,
// a default sandbox that has it, and environment variables as secrets.
//
//	go run ./examples/sandbox/15-network
//
// You should see exec still working in the offline sandbox while an outbound
// request fails, the same request working in a default sandbox, and an env var
// read inside the sandbox.
//
// A bare sandbox accepts only two egress settings: unrestricted (the default)
// or none (AllowInternetAccess false). Host allowlists are in 19-egress. The
// godo SDK has no separate secrets option: the values of EnvVars are the
// secrets, and the API never returns them.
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

// probe is an outbound request with a short timeout. It prints "ok" or "blocked".
const probe = "curl -sS -m 8 -o /dev/null https://example.com && echo ok || echo blocked"

func main() {
	ctx := context.Background()

	c, err := sandbox.NewClient(nil)
	if err != nil {
		fail(err)
	}

	// 1. No internet. Pass AllowInternetAccess, not an egress list.
	offline := false
	closed, err := c.Create(ctx, &sandbox.CreateParams{AllowInternetAccess: &offline})
	if err != nil {
		fail(err)
	}
	defer closed.Kill(ctx)

	r, err := closed.Exec.RunShell(ctx, "echo exec still works", nil)
	if err != nil {
		fail(err)
	}
	fmt.Println("offline exec    :", strings.TrimSpace(r.Stdout))
	r, err = closed.Exec.RunShell(ctx, probe, nil)
	if err != nil {
		fail(err)
	}
	fmt.Println("offline request :", strings.TrimSpace(r.Stdout))

	// 2. The default sandbox is open. EnvVars are set when you create it and the
	// API never returns them, so use them for secrets.
	open, err := c.Create(ctx, &sandbox.CreateParams{
		EnvVars: map[string]string{"API_KEY": "s3cret-value"},
	})
	if err != nil {
		fail(err)
	}
	defer open.Kill(ctx)

	r, err = open.Exec.RunShell(ctx, probe, nil)
	if err != nil {
		fail(err)
	}
	fmt.Println("default request :", strings.TrimSpace(r.Stdout))

	r, err = open.Exec.RunShell(ctx, `echo "API_KEY is $API_KEY inside the sandbox"`, nil)
	if err != nil {
		fail(err)
	}
	fmt.Println("env var         :", strings.TrimSpace(r.Stdout))
}

// fail logs the error and, for an API error, the request ID to quote in a bug report.
func fail(err error) {
	var apiErr *godo.ErrorResponse
	if errors.As(err, &apiErr) {
		log.Fatalf("%v\nrequest_id: %s", err, apiErr.RequestID)
	}
	log.Fatal(err)
}
