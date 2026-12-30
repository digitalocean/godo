// Command get prints the current account using the hand-written client.
//
// Same endpoint as examples/account/get-v2: GET /v2/account.
//
//	DIGITALOCEAN_TOKEN=... go run ./examples/account/get
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/digitalocean/godo"
)

func main() {
	token := os.Getenv("DIGITALOCEAN_TOKEN")
	if token == "" {
		fmt.Fprintln(os.Stderr, "DIGITALOCEAN_TOKEN is required")
		os.Exit(2)
	}

	client := godo.NewFromToken(token)
	account, _, err := client.Account.Get(context.Background())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	fmt.Printf("email=%s uuid=%s status=%s droplet_limit=%d\n",
		account.Email, account.UUID, account.Status, account.DropletLimit)
}
