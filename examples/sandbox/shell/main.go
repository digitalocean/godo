// Interactive shell into a DigitalOcean Sandbox (MSANDBOX-777).
//
//	export DIGITALOCEAN_ACCESS_TOKEN=...
//	# optional: export DIGITALOCEAN_API_URL=https://ohr-agent.do-ai-test.run
//	go run . [sandbox-id]
//
// With no sandbox-id, creates a temporary coding-base sandbox, opens a shell,
// then deletes it on exit.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	c, err := sandbox.NewClient(nil)
	if err != nil {
		fatal(err)
	}

	id := ""
	if len(os.Args) > 1 {
		id = os.Args[1]
	}

	var sb *sandbox.Sandbox
	if id == "" {
		sb, err = c.Create(ctx, nil)
		if err != nil {
			fatal(err)
		}
		defer func() {
			if _, err := sb.Kill(context.Background()); err != nil {
				fmt.Fprintf(os.Stderr, "cleanup: %v\n", err)
			}
		}()
		if err := sb.WaitUntilRunning(ctx, nil); err != nil {
			fatal(err)
		}
		fmt.Fprintf(os.Stderr, "sandbox %s ready — type to interact, Ctrl-D or exit to leave\n", sb.ID())
	} else {
		sb, err = c.Get(ctx, id)
		if err != nil {
			fatal(err)
		}
	}

	if err := sb.Shell(ctx, nil); err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
