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
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx := context.Background()

	hours := 1.0
	if v := os.Getenv("MAX_AGE_HOURS"); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			log.Fatalf("MAX_AGE_HOURS: %v", err)
		}
		hours = f
	}
	maxAge := time.Duration(hours * float64(time.Hour))
	del := os.Getenv("DELETE") == "1"

	c, err := sandbox.NewClient(nil)
	if err != nil {
		fail(err)
	}

	old := 0
	for sb, err := range c.List(nil).All(ctx) {
		if err != nil {
			fail(err)
		}
		age := time.Since(sb.Info.CreatedAt.Time)
		if sb.Info.CreatedAt.IsZero() || age < maxAge {
			continue
		}
		old++
		fmt.Printf("%s  %s  %s  age %s\n", sb.ID(), sb.State(), sb.Template(), age.Round(time.Second))
		if del {
			if ok, err := sb.Kill(ctx); err != nil {
				fail(err)
			} else if ok {
				fmt.Println("  deleted")
			} else {
				fmt.Println("  already gone")
			}
		}
	}

	if old == 0 {
		fmt.Println("nothing to clean up")
	} else if !del {
		fmt.Printf("\n%d sandbox(es) older than %s. Run again with DELETE=1 to delete them.\n", old, maxAge)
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
