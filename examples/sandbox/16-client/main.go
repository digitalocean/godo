// Command client uses a Client with an explicit token and API URL read from the
// environment, for create, get, list and kill, and shows how to wrap a godo
// client you already have.
//
//	go run ./examples/sandbox/16-client
//
// You should see a sandbox created, fetched and listed through the client, a
// second client with a wrong token rejected, and the sandbox deleted.
//
// Needs DIGITALOCEAN_ACCESS_TOKEN. Set DIGITALOCEAN_API_URL to use another API
// address.
package main

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx := context.Background()

	// 1. Make a client with an explicit token and API URL. Config{} reads the
	// same two variables on its own; pass them yourself when they come from your
	// own config. An empty API URL means https://api.digitalocean.com.
	token := os.Getenv("DIGITALOCEAN_ACCESS_TOKEN")
	apiURL := os.Getenv("DIGITALOCEAN_API_URL")
	c, err := sandbox.NewClient(&sandbox.Config{Token: token, APIURL: apiURL})
	if err != nil {
		panic(err) // sandbox.ErrNoToken when no token is set
	}

	// 2. Create a sandbox. The client can delete it by id when main returns.
	sb, err := c.Create(ctx, nil)
	if err != nil {
		panic(err)
	}
	defer c.Kill(ctx, sb.ID())
	fmt.Println("create :", sb.ID(), sb.State())

	// 3. Get it by id.
	got, err := c.Get(ctx, sb.ID())
	if err != nil {
		panic(err)
	}
	fmt.Println("get    :", got.ID(), got.State())

	// 4. List your running sandboxes and look for this one.
	found := false
	for s, err := range c.List(&sandbox.ListParams{State: godo.SandboxStateRunning}).All(ctx) {
		if err != nil {
			panic(err)
		}
		if s.ID() == sb.ID() {
			found = true
		}
	}
	fmt.Println("list   :", found)

	// 5. A client owns its token. There is no per-call token in Go: to act as
	// another account, make another client. A wrong token fails with 401.
	other, err := sandbox.NewClient(&sandbox.Config{Token: "not-a-real-token", APIURL: apiURL})
	if err != nil {
		panic(err)
	}
	_, err = other.Get(ctx, sb.ID())
	fmt.Println("other client, wrong token, unauthorized:", sandbox.IsUnauthorized(err))

	// 6. Already have a godo client? Wrap it. Client.API is the godo client the
	// package uses, so auth, base URL and retries stay yours.
	api := godo.NewFromToken(token)
	if apiURL != "" {
		api.BaseURL, err = url.Parse(strings.TrimRight(apiURL, "/") + "/")
		if err != nil {
			panic(err)
		}
	}
	wrapped := &sandbox.Client{API: api}
	again, err := wrapped.Get(ctx, sb.ID())
	if err != nil {
		panic(err)
	}
	fmt.Println("wrapped:", again.ID(), again.State())

	// 7. Delete the sandbox now.
	killed, err := c.Kill(ctx, sb.ID())
	if err != nil {
		panic(err)
	}
	fmt.Println("kill   :", killed)
}
