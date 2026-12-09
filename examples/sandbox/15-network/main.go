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
	"fmt"
	"strings"

	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx := context.Background()

	// 1. Make a client.
	c, err := sandbox.NewClient(nil)
	if err != nil {
		panic(err)
	}

	// 2. Create a sandbox with no internet. Pass AllowInternetAccess, not an
	// egress list. It is deleted when main returns.
	offline := false
	closed, err := c.Create(ctx, &sandbox.CreateParams{AllowInternetAccess: &offline})
	if err != nil {
		panic(err)
	}
	defer closed.Kill(ctx)

	// 3. Exec still works without internet.
	r, err := closed.Exec.RunShell(ctx, "echo exec still works", nil)
	if err != nil {
		panic(err)
	}
	fmt.Println("offline exec    :", strings.TrimSpace(r.Stdout))

	// 4. An outbound request fails. It prints "ok" or "blocked".
	r, err = closed.Exec.RunShell(ctx, "curl -sS -m 8 -o /dev/null https://example.com && echo ok || echo blocked", nil)
	if err != nil {
		panic(err)
	}
	fmt.Println("offline request :", strings.TrimSpace(r.Stdout))

	// 5. Create a default sandbox. It is open. EnvVars are set when you create
	// it and the API never returns them, so use them for secrets.
	open, err := c.Create(ctx, &sandbox.CreateParams{
		EnvVars: map[string]string{"API_KEY": "s3cret-value"},
	})
	if err != nil {
		panic(err)
	}
	defer open.Kill(ctx)

	// 6. The same request works here.
	r, err = open.Exec.RunShell(ctx, "curl -sS -m 8 -o /dev/null https://example.com && echo ok || echo blocked", nil)
	if err != nil {
		panic(err)
	}
	fmt.Println("default request :", strings.TrimSpace(r.Stdout))

	// 7. Read the secret from inside the sandbox.
	r, err = open.Exec.RunShell(ctx, `echo "API_KEY is $API_KEY inside the sandbox"`, nil)
	if err != nil {
		panic(err)
	}
	fmt.Println("env var         :", strings.TrimSpace(r.Stdout))
}
