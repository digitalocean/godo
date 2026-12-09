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
	"fmt"
	"strings"
	"time"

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

	// 2. Start a command that keeps running. For a shell string, start bash
	// with -lc.
	ticker, err := sb.Commands.Start(ctx, "bash", &sandbox.StartOptions{
		Args: []string{"-lc", "for i in 1 2 3 4 5 6 7 8 9 10; do echo tick $i; sleep 1; done; sleep 300"},
	})
	if err != nil {
		panic(err)
	}
	fmt.Println("started pid:", ticker.PID)

	// 3. List the commands that are running.
	running, err := sb.Commands.List(ctx)
	if err != nil {
		panic(err)
	}
	for _, cmd := range running {
		fmt.Println("running    :", cmd.PID, cmd.Cmd)
	}

	// 4. Attach by pid, as another process would (Connect sends no request).
	// Read three lines of output, then stop reading. The command keeps running.
	attached := sb.Commands.Connect(ticker.PID)
	seen := 0
	for ev, err := range attached.Events(ctx) {
		if err != nil {
			panic(err)
		}
		if ev.Type == sandbox.EventStdout {
			fmt.Printf("output     : %q\n", strings.TrimRight(ev.Text, "\n"))
			if seen++; seen == 3 {
				break
			}
		}
	}

	// 5. Stop it. Output can only be read while a command runs, so start
	// waiting first, then kill. Kill sends SIGTERM; Signal with
	// godo.SandboxCommandSignalKill sends SIGKILL.
	waitDone := make(chan struct{})
	var killed *sandbox.Result
	var waitErr error
	go func() {
		killed, waitErr = attached.Wait(ctx, nil)
		close(waitDone)
	}()
	time.Sleep(time.Second) // let the wait attach before we kill
	if err := attached.Kill(ctx); err != nil {
		panic(err)
	}
	<-waitDone
	if waitErr != nil {
		panic(waitErr)
	}
	fmt.Printf("killed     : exit_code=%d status=%q\n", killed.ExitCode, killed.Status)

	// 6. A command that finishes: Wait collects its output and exit code. It
	// runs for 2 seconds, long enough to attach before it exits.
	short, err := sb.Commands.Start(ctx, "bash", &sandbox.StartOptions{
		Args: []string{"-lc", "sleep 2; echo all done"},
	})
	if err != nil {
		panic(err)
	}
	res, err := short.Wait(ctx, nil)
	if err != nil {
		panic(err)
	}
	fmt.Printf("finished   : exit_code=%d stdout=%q\n", res.ExitCode, strings.TrimSpace(res.Stdout))

	// 7. Nothing should be left running.
	time.Sleep(time.Second)
	left, err := sb.Commands.List(ctx)
	if err != nil {
		panic(err)
	}
	fmt.Println("still running:", len(left))
}
