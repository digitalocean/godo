// Command pty opens an interactive terminal: start a shell with a PTY, write a
// command line, read the output, resize the terminal and close it.
//
//	go run ./examples/sandbox/13-pty
//
// You should see the exec id, the terminal size printed by stty before and
// after the resize, and the output of the commands you typed.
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

	// An empty argv with a PTY starts the guest's default shell.
	session, err := sb.Exec.Start(ctx, nil, &sandbox.ExecStartOptions{
		PTY: &sandbox.PTYOptions{Rows: 24, Cols: 80},
	})
	if err != nil {
		fail(err)
	}
	defer session.Close()
	fmt.Println("pty exec id:", session.ExecID)

	// Read the terminal in the background and keep what it prints.
	var out strings.Builder
	done := make(chan error, 1)
	go func() {
		for ev, err := range session.Events(ctx) {
			if err != nil {
				done <- err
				return
			}
			switch ev.Type {
			case sandbox.EventStdout, sandbox.EventStderr:
				out.WriteString(ev.Text)
			case sandbox.EventExit:
				done <- nil
				return
			}
		}
		done <- nil
	}()

	// Type a command line, as a person would. \n is the Enter key.
	write := func(line string) {
		if err := session.WriteStdin(ctx, []byte(line), false); err != nil {
			fail(err)
		}
		time.Sleep(time.Second) // give the shell a moment to answer
	}
	write("echo hello from a terminal\n")
	write("stty size\n") // rows cols

	// Resize takes rows, then cols.
	if err := session.Resize(ctx, 40, 120); err != nil {
		fail(err)
	}
	write("stty size\n")

	// Exit the shell, then wait for the stream to end.
	write("exit\n")
	if err := <-done; err != nil {
		fail(err)
	}

	fmt.Println("-- terminal output")
	fmt.Print(strings.ReplaceAll(out.String(), "\r\n", "\n"))
}

// fail logs the error and, for an API error, the request ID to quote in a bug report.
func fail(err error) {
	var apiErr *godo.ErrorResponse
	if errors.As(err, &apiErr) {
		log.Fatalf("%v\nrequest_id: %s", err, apiErr.RequestID)
	}
	log.Fatal(err)
}
