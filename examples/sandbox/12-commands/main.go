// Command commands runs background commands: start one that keeps running, list
// the running commands, attach by pid and read output, stop it, and wait for a
// command that finishes.
//
//	go run ./examples/sandbox/12-commands
//
// You should see the pid of a long-running command, the command list, a few
// ticks of output read after attaching, the command stopped, and a short
// command whose result comes from Wait.
//
// Known limits of the service: a command that exits at once cannot be read
// afterwards (output only streams while it runs), so Commands.Run on `echo hi`
// can fail. Use Exec.RunShell for short commands. Stdin on commands answers
// 404: use Exec.Start for stdin (example 04). So this example uses sleep and
// loops that run for a few seconds.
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
	"time"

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

	// 1. Start a command that keeps running. Start returns once it runs. For a
	// shell string, start bash with -lc.
	ticker, err := sb.Commands.Start(ctx, "bash", &sandbox.StartOptions{
		Args: []string{"-lc", "for i in 1 2 3 4 5 6 7 8 9 10; do echo tick $i; sleep 1; done; sleep 300"},
	})
	if err != nil {
		fail(err)
	}
	fmt.Println("started pid:", ticker.PID)

	// 2. List the commands that are running.
	running, err := sb.Commands.List(ctx)
	if err != nil {
		fail(err)
	}
	for _, cmd := range running {
		fmt.Println("running    :", cmd.PID, cmd.Cmd)
	}

	// 3. Attach by pid, as another process would: Connect makes no request.
	// Read events until we have seen three lines, then stop reading. The command
	// keeps running.
	attached := sb.Commands.Connect(ticker.PID)
	seen := 0
	for ev, err := range attached.Events(ctx) {
		if err != nil {
			fail(err)
		}
		if ev.Type == sandbox.EventStdout {
			fmt.Printf("output     : %q\n", strings.TrimRight(ev.Text, "\n"))
			if seen++; seen == 3 {
				break
			}
		}
	}

	// 4. Stop it. Output can only be read while a command runs, so attach again
	// first, then stop it. Kill sends SIGTERM; Signal(ctx,
	// godo.SandboxCommandSignalKill) sends SIGKILL. Wait returns how it ended.
	type outcome struct {
		res *sandbox.Result
		err error
	}
	waited := make(chan outcome, 1)
	go func() {
		res, err := attached.Wait(ctx, nil)
		waited <- outcome{res, err}
	}()
	time.Sleep(time.Second) // let the stream attach
	if err := attached.Kill(ctx); err != nil {
		fail(err)
	}
	o := <-waited
	if o.err != nil {
		fail(o.err)
	}
	fmt.Printf("killed     : exit_code=%d status=%q\n", o.res.ExitCode, o.res.Status)

	// 5. A command that finishes: Wait collects its output and exit code. It runs
	// for 2 seconds, long enough to attach before it exits.
	short, err := sb.Commands.Start(ctx, "bash", &sandbox.StartOptions{
		Args: []string{"-lc", "sleep 2; echo all done"},
	})
	if err != nil {
		fail(err)
	}
	res, err := short.Wait(ctx, nil)
	if err != nil {
		fail(err)
	}
	fmt.Printf("finished   : exit_code=%d stdout=%q\n", res.ExitCode, strings.TrimSpace(res.Stdout))

	// Nothing should be left running.
	time.Sleep(time.Second)
	left, err := sb.Commands.List(ctx)
	if err != nil {
		fail(err)
	}
	fmt.Println("still running:", len(left))
}

// fail logs the error and, for an API error, the request ID to quote in a bug report.
func fail(err error) {
	var apiErr *godo.ErrorResponse
	if errors.As(err, &apiErr) {
		log.Fatalf("%v\nrequest_id: %s", err, apiErr.RequestID)
	}
	log.Fatal(err)
}
