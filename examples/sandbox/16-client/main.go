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
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx := context.Background()

	// Config{} reads the same two variables on its own. Here they are passed
	// explicitly, which is what you do when they come from your own config.
	token := os.Getenv("DIGITALOCEAN_ACCESS_TOKEN")
	apiURL := os.Getenv("DIGITALOCEAN_API_URL") // empty means https://api.digitalocean.com
	c, err := sandbox.NewClient(&sandbox.Config{Token: token, APIURL: apiURL})
	if err != nil {
		fail(err) // sandbox.ErrNoToken when no token is set
	}

	sb, err := c.Create(ctx, nil)
	if err != nil {
		fail(err)
	}
	defer c.Kill(ctx, sb.ID())
	fmt.Println("create :", sb.ID(), sb.State())

	got, err := c.Get(ctx, sb.ID())
	if err != nil {
		fail(err)
	}
	fmt.Println("get    :", got.ID(), got.State())

	found := false
	for s, err := range c.List(&sandbox.ListParams{State: godo.SandboxStateRunning}).All(ctx) {
		if err != nil {
			fail(err)
		}
		if s.ID() == sb.ID() {
			found = true
		}
	}
	fmt.Println("list   :", found)

	// A client owns its token. There is no per-call token in Go: to act as
	// another account, make another client. A wrong token fails with 401.
	other, err := sandbox.NewClient(&sandbox.Config{Token: "not-a-real-token", APIURL: apiURL})
	if err != nil {
		fail(err)
	}
	_, err = other.Get(ctx, sb.ID())
	fmt.Println("other client, wrong token, unauthorized:", sandbox.IsUnauthorized(err))

	// Already have a godo client? Wrap it. Client.API is the godo client the
	// package uses, so auth, base URL and retries stay yours.
	api := godo.NewFromToken(token)
	if apiURL != "" {
		if api.BaseURL, err = url.Parse(strings.TrimRight(apiURL, "/") + "/"); err != nil {
			fail(err)
		}
	}
	wrapped := &sandbox.Client{API: api}
	again, err := wrapped.Get(ctx, sb.ID())
	if err != nil {
		fail(err)
	}
	fmt.Println("wrapped:", again.ID(), again.State())

	killed, err := c.Kill(ctx, sb.ID())
	if err != nil {
		fail(err)
	}
	fmt.Println("kill   :", killed)
}

// fail logs the error and, for an API error, the request ID to quote in a bug report.
func fail(err error) {
	var apiErr *godo.ErrorResponse
	if errors.As(err, &apiErr) {
		log.Fatalf("%v\nrequest_id: %s", err, apiErr.RequestID)
	}
	log.Fatal(err)
}
