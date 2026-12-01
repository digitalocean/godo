// Persistent Python snippets in a DigitalOcean Sandbox (MSANDBOX-775 MVP).
//
//	export DIGITALOCEAN_ACCESS_TOKEN=...
//	# optional: export DIGITALOCEAN_API_URL=https://ohr-agent.do-ai-test.run
//	go run .
//
// State survives across Run() calls only while this process keeps the exec
// stream open. Disconnect or Close drops the interpreter.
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
	sb, err := c.Create(ctx, nil)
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

	ci := sb.CodeInterpreter()
	defer ci.Close()

	if _, err := ci.Run(ctx, "x = 5"); err != nil {
		fatal(err)
	}
	res, err := ci.Run(ctx, "print(x * 2)")
	if err != nil {
		fatal(err)
	}
	fmt.Print(res.Stdout)
	if res.Stderr != "" {
		fmt.Fprint(os.Stderr, res.Stderr)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
