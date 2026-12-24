// Command background-exec starts a background exec, disconnects, lists and
// gets it, attaches for output, then kills it.
//
//	go run ./examples/sandbox/29-background-exec
//
// Prefer this over Commands.Start (deprecated in favor of exec with
// Background). You should see an exec id, the exec in the list, its state from
// Get, a few lines of output on Attach, then a kill.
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

	c, err := sandbox.NewClient(nil)
	if err != nil {
		panic(err)
	}
	sb, err := c.Create(ctx, nil)
	if err != nil {
		panic(err)
	}
	defer sb.Kill(ctx)

	// 1. Start in the background. The stream begins with started (ExecID);
	//    closing the session leaves the process running.
	sess, err := sb.Exec.Start(ctx, []string{"bash", "-lc",
		"for i in 1 2 3 4 5 6 7 8 9 10; do echo tick $i; sleep 1; done; sleep 300"},
		&sandbox.ExecStartOptions{Background: true})
	if err != nil {
		panic(err)
	}
	execID := sess.ExecID
	fmt.Println("started exec:", execID)
	_ = sess.Close()

	// 2. List background (and keep-alive) execs.
	list, err := sb.Exec.List(ctx)
	if err != nil {
		panic(err)
	}
	for _, info := range list {
		fmt.Println("list       :", info.ExecID, info.State, "background=", info.Background)
	}

	// 3. Get one by id: state while running, ExitCode once exited.
	got, err := sb.Exec.Get(ctx, execID)
	if err != nil {
		panic(err)
	}
	fmt.Println("get        :", got.State, "background=", got.Background)

	// 4. Attach: for a background exec, retained output is replayed first.
	attached, err := sb.Exec.Attach(ctx, execID)
	if err != nil {
		panic(err)
	}
	seen := 0
	for ev, err := range attached.Events(ctx) {
		if err != nil {
			panic(err)
		}
		switch ev.Type {
		case sandbox.EventTruncated:
			fmt.Println("truncated : dropped", ev.DroppedBytes, "bytes")
		case sandbox.EventStdout:
			fmt.Printf("output     : %q\n", strings.TrimRight(ev.Text, "\n"))
			if seen++; seen == 2 {
				break
			}
		}
		if seen == 2 {
			break
		}
	}
	_ = attached.Close()

	// 5. Kill it.
	if err := sb.Exec.Kill(ctx, execID); err != nil {
		panic(err)
	}
	time.Sleep(time.Second)
	after, err := sb.Exec.Get(ctx, execID)
	if err != nil {
		panic(err)
	}
	var code any
	if after.ExitCode != nil {
		code = *after.ExitCode
	}
	fmt.Println("after kill :", after.State, "exit_code=", code)
}
