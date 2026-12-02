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
	"errors"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx := context.Background()

	c, err := sandbox.NewClient(nil)
	if err != nil {
		fail(err)
	}
	sb, err := c.Create(ctx, nil)
	if err != nil {
		fail(err)
	}
	defer sb.Kill(ctx)

	// 1. Callbacks get each chunk of text as it arrives.
	fmt.Println("-- OnStdout callback")
	res, err := sb.Exec.RunShell(ctx, "for i in 1 2 3; do echo tick $i; sleep 1; done", &sandbox.ExecOptions{
		OnStdout: func(text string) { fmt.Println("  got:", strings.TrimRight(text, "\n")) },
		OnStderr: func(text string) { fmt.Fprintln(os.Stderr, "  err:", strings.TrimRight(text, "\n")) },
	})
	if err != nil {
		fail(err)
	}
	fmt.Println("exit code:", res.ExitCode)

	// 2. A session gives you every event. Range over it, then it is finished.
	fmt.Println("-- Exec.Start events")
	keep := false
	session, err := sb.Exec.Start(ctx, []string{"bash", "-c", "echo out; echo err >&2; exit 2"},
		&sandbox.ExecStartOptions{KeepStdinOpen: &keep})
	if err != nil {
		fail(err)
	}
	defer session.Close()
	for ev, err := range session.Events(ctx) {
		if err != nil {
			fail(err)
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

// fail logs the error and, for an API error, the request ID to quote in a bug report.
func fail(err error) {
	var apiErr *godo.ErrorResponse
	if errors.As(err, &apiErr) {
		log.Fatalf("%v\nrequest_id: %s", err, apiErr.RequestID)
	}
	log.Fatal(err)
}
