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
	"fmt"

	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx := context.Background()

	// 1. Make a client and a sandbox. The sandbox is deleted when main returns.
	c, err := sandbox.NewClient(nil)
	if err != nil {
		panic(err)
	}
	sb, err := c.Create(ctx, nil)
	if err != nil {
		panic(err)
	}
	defer sb.Kill(ctx)

	// 2. Open a shell on your terminal. It returns when you type exit.
	fmt.Println("Opening a shell. Try `ls /workspace`, then `exit`.")
	code, err := sb.Shell(ctx, nil)
	if err != nil {
		panic(err)
	}
	fmt.Println("shell exit code:", code)
}
