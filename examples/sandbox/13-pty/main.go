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

	// 2. Start a shell with a PTY. An empty argv starts the default shell.
	session, err := sb.Exec.Start(ctx, nil, &sandbox.ExecStartOptions{
		PTY: &sandbox.PTYOptions{Rows: 24, Cols: 80},
	})
	if err != nil {
		panic(err)
	}
	defer session.Close()
	fmt.Println("pty exec id:", session.ExecID)

	// 3. Read the terminal in the background and keep what it prints.
	var out strings.Builder
	done := make(chan error, 1)
	go func() {
		for ev, err := range session.Events(ctx) {
			if err != nil {
				done <- err
				return
			}
			if ev.Type == sandbox.EventStdout || ev.Type == sandbox.EventStderr {
				out.WriteString(ev.Text)
			}
			if ev.Type == sandbox.EventExit {
				break
			}
		}
		done <- nil
	}()

	// 4. Type a command, as a person would. \n is the Enter key. Wait a moment
	// for the shell to answer.
	if err := session.WriteStdin(ctx, []byte("echo hello from a terminal\n"), false); err != nil {
		panic(err)
	}
	time.Sleep(time.Second)

	// 5. Ask for the terminal size: rows, then columns.
	if err := session.WriteStdin(ctx, []byte("stty size\n"), false); err != nil {
		panic(err)
	}
	time.Sleep(time.Second)

	// 6. Resize the terminal (rows, then cols) and ask again.
	if err := session.Resize(ctx, 40, 120); err != nil {
		panic(err)
	}
	if err := session.WriteStdin(ctx, []byte("stty size\n"), false); err != nil {
		panic(err)
	}
	time.Sleep(time.Second)

	// 7. Exit the shell and wait for the output stream to end.
	if err := session.WriteStdin(ctx, []byte("exit\n"), false); err != nil {
		panic(err)
	}
	if err := <-done; err != nil {
		panic(err)
	}

	// 8. Print everything the terminal showed.
	fmt.Println("-- terminal output")
	fmt.Print(strings.ReplaceAll(out.String(), "\r\n", "\n"))
}
