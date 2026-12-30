// Command get-v2 prints the current account using the generated Client.V2.
//
// Same endpoint as examples/account/get: GET /v2/account.
//
//	DIGITALOCEAN_TOKEN=... go run ./examples/account/get-v2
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
	account, _, err := client.V2.Account.Get(context.Background())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	fmt.Printf("email=%s uuid=%s status=%s droplet_limit=%d\n",
		account.Email, account.Uuid, account.Status, account.DropletLimit)
}
