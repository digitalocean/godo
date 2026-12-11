// Command idempotency makes a retried create safe with an idempotency key.
//
//	go run ./examples/sandbox/26-idempotency
//
// You should see two creates with the same key return the same sandbox, a
// create with a different body and the same key fail with a 422, and two forks
// with one key return the same forks.
//
// Create and CreateWorkspace send a new random key on every call by default, so
// a retry inside one call is safe without any work. To make a retry safe across
// calls or processes, set IdempotencyKey. Within 24 hours the same key and
// params return the first result; the same key with different params fails with
// 422. Fork and Rollback send no key unless the context comes from
// sandbox.WithIdempotencyKey, because a replayed fork returns the earlier forks
// instead of starting new ones.
//
// Needs DIGITALOCEAN_ACCESS_TOKEN. Set DIGITALOCEAN_API_URL to use another API
// address.
package main

import (
	"context"
	"crypto/rand"
	"fmt"

	"github.com/digitalocean/godo/sandbox"
)

func newKey() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("example-%x", b)
}

func main() {
	ctx := context.Background()

	// 1. Make a client.
	c, err := sandbox.NewClient(nil)
	if err != nil {
		panic(err)
	}

	// 2. Create twice with the same key. The second call returns the first
	// sandbox. Delete it once, when main returns.
	key := newKey()
	first, err := c.Create(ctx, &sandbox.CreateParams{IdempotencyKey: key})
	if err != nil {
		panic(err)
	}
	defer first.Kill(ctx)
	second, err := c.Create(ctx, &sandbox.CreateParams{IdempotencyKey: key})
	if err != nil {
		panic(err)
	}
	fmt.Println("same key  :", first.ID() == second.ID(), first.ID())

	// 3. Reuse the key with a different body. The API refuses it.
	other, err := c.Create(ctx, &sandbox.CreateParams{IdempotencyKey: key, EnvVars: map[string]string{"CHANGED": "1"}})
	if err != nil {
		fmt.Println("diff body :", err, "(invalid request:", sandbox.IsInvalidRequest(err), ")")
	} else {
		defer other.Kill(ctx)
	}

	// 4. Fork twice with one key. The second call returns the same forks.
	forkCtx := sandbox.WithIdempotencyKey(ctx, newKey())
	a, err := first.Fork(forkCtx, 1)
	if err != nil {
		panic(err)
	}
	b, err := first.Fork(forkCtx, 1)
	if err != nil {
		panic(err)
	}
	snapshots := map[string]bool{}
	for _, f := range append(append([]sandbox.ForkResult{}, a...), b...) {
		if f.Sandbox != nil {
			defer f.Sandbox.Kill(ctx)
		}
		if f.SnapshotID != "" && !snapshots[f.SnapshotID] {
			snapshots[f.SnapshotID] = true
			defer c.DeleteSnapshot(ctx, f.SnapshotID)
		}
	}
	same := len(a) == 1 && len(b) == 1 && a[0].Sandbox != nil && b[0].Sandbox != nil && a[0].Sandbox.ID() == b[0].Sandbox.ID()
	fmt.Println("fork twice:", same)
}
