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
	"fmt"
	"strings"

	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx := context.Background()

	// 1. Make a client. It reads DIGITALOCEAN_ACCESS_TOKEN from the environment.
	c, err := sandbox.NewClient(nil)
	if err != nil {
		panic(err)
	}

	// 2. Create a sandbox. It bills while it exists, so delete it when main returns.
	sb, err := c.Create(ctx, nil)
	if err != nil {
		panic(err)
	}
	defer sb.Kill(ctx)
	fmt.Printf("sandbox %s is %s\n", sb.ID(), sb.State())

	// 3. Run a command and wait for it to finish.
	res, err := sb.Exec.RunShell(ctx, "echo hello from the sandbox; uname -a", nil)
	if err != nil {
		panic(err)
	}
	fmt.Println("stdout   :", strings.TrimSpace(res.Stdout))
	fmt.Println("exit code:", res.ExitCode)
	fmt.Println("ok       :", res.OK)
}
