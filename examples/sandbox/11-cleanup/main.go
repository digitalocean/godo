// Command cleanup finds your sandboxes older than MAX_AGE_HOURS and deletes
// them (dry run by default).
//
//	go run ./examples/sandbox/11-cleanup               # list only
//	DELETE=1 go run ./examples/sandbox/11-cleanup      # delete them
//	MAX_AGE_HOURS=24 go run ./examples/sandbox/11-cleanup
//
// You should see one line per old sandbox, or "nothing to clean up".
//
// Needs DIGITALOCEAN_ACCESS_TOKEN. Set DIGITALOCEAN_API_URL to use another API
// address.
package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx := context.Background()

	// 1. Read the settings: the age limit (default 1 hour) and whether to delete.
	hours := 1.0
	if v := os.Getenv("MAX_AGE_HOURS"); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			panic(err)
		}
		hours = f
	}
	maxAge := time.Duration(hours * float64(time.Hour))
	deleteThem := os.Getenv("DELETE") == "1"

	// 2. Make a client.
	c, err := sandbox.NewClient(nil)
	if err != nil {
		panic(err)
	}

	// 3. Walk all your sandboxes. Print the old ones, and delete them if asked.
	old := 0
	for sb, err := range c.List(nil).All(ctx) {
		if err != nil {
			panic(err)
		}
		age := time.Since(sb.Info.CreatedAt.Time)
		if sb.Info.CreatedAt.IsZero() || age < maxAge {
			continue
		}
		old++
		kind := "sandbox"
		if sb.HasAgent() { // the list record carries the agent: no extra request
			kind = "agent sandbox (" + sb.Info.Agent.Harness + ")"
		}
		fmt.Printf("%s  %s  %s  %s  age %s\n", sb.ID(), kind, sb.State(), sb.Template(), age.Round(time.Second))
		if deleteThem {
			if _, err := sb.Kill(ctx); err != nil {
				panic(err)
			}
			fmt.Println("  deleted")
		}
	}

	// 4. Say what happened.
	if old == 0 {
		fmt.Println("nothing to clean up")
	} else if !deleteThem {
		fmt.Printf("\n%d sandbox(es) older than %s. Run again with DELETE=1 to delete them.\n", old, maxAge)
	}
}
