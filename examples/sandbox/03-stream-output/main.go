// Command stream-output streams output while a command runs, two ways: the
// OnStdout callback and the events of an Exec.Start session.
//
//	go run ./examples/sandbox/03-stream-output
//
// You should see "tick 1" to "tick 3" appear one second apart (callback), then
// the events of a second command: stdout, stderr, exit. A started event with
// the exec id appears when you keep stdin open, as in example 04.
//
// Needs DIGITALOCEAN_ACCESS_TOKEN. Set DIGITALOCEAN_API_URL to use another API
// address.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"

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

	// 2. Callbacks: each chunk of output is passed to you as it arrives.
	fmt.Println("-- OnStdout callback")
	res, err := sb.Exec.RunShell(ctx, "for i in 1 2 3; do echo tick $i; sleep 1; done", &sandbox.ExecOptions{
		OnStdout: func(text string) { fmt.Println("  got:", strings.TrimRight(text, "\n")) },
		OnStderr: func(text string) { fmt.Fprintln(os.Stderr, "  err:", strings.TrimRight(text, "\n")) },
	})
	if err != nil {
		panic(err)
	}
	fmt.Println("exit code:", res.ExitCode)

	// 3. A session: start a command and range over every event until it exits.
	fmt.Println("-- Exec.Start events")
	keep := false
	session, err := sb.Exec.Start(ctx, []string{"bash", "-c", "echo out; echo err >&2; exit 2"},
		&sandbox.ExecStartOptions{KeepStdinOpen: &keep})
	if err != nil {
		panic(err)
	}
	defer session.Close()
	for ev, err := range session.Events(ctx) {
		if err != nil {
			panic(err)
		}
		switch ev.Type {
		case sandbox.EventStarted:
			fmt.Println("  started", ev.ExecID)
		case sandbox.EventStdout, sandbox.EventStderr:
			fmt.Printf("  %s %q\n", ev.Type, ev.Text)
		case sandbox.EventExit:
			fmt.Printf("  exit %d (%d ms)\n", ev.ExitCode, ev.DurationMS)
		}
	}
}
