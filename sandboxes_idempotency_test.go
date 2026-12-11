package godo

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"testing"
)

var uuidV4 = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestSandboxCreateSendsIdempotencyKey(t *testing.T) {
	setup()
	defer teardown()
	var got []string
	mux.HandleFunc("/v2/sandboxes", func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Header.Get("Idempotency-Key"))
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{"sandbox":{"sandbox_id":"sb-1"}}`)
	})
	ctx := context.Background()
	body := func(k string) *SandboxCreateRequest {
		return &SandboxCreateRequest{Template: "coding-base", SizeSlug: "s", IdempotencyKey: k}
	}
	for _, k := range []string{"", "", "mine"} {
		if _, _, err := client.Sandboxes.Create(ctx, body(k)); err != nil {
			t.Fatal(err)
		}
	}
	if !uuidV4.MatchString(got[0]) || !uuidV4.MatchString(got[1]) || got[0] == got[1] {
		t.Fatalf("generated keys should be distinct UUIDs, got %q and %q", got[0], got[1])
	}
	if got[2] != "mine" {
		t.Fatalf("explicit key not sent: %q", got[2])
	}
	if _, _, err := client.Sandboxes.Create(WithIdempotencyKey(ctx, "ctx-key"), body("")); err != nil {
		t.Fatal(err)
	}
	if got[3] != "ctx-key" {
		t.Fatalf("context key not sent: %q", got[3])
	}
}

func TestSandboxCreateReusesKeyAcrossRetries(t *testing.T) {
	if k := createIdempotencyKey(context.Background(), ""); k == createIdempotencyKey(context.Background(), "") {
		t.Fatal("two calls must not share a key")
	}
}

func TestSandboxForkAndRollbackKeyIsOptIn(t *testing.T) {
	setup()
	defer teardown()
	keys := map[string]string{}
	mux.HandleFunc("/v2/sandboxes/sb-1/fork", func(w http.ResponseWriter, r *http.Request) {
		keys["fork"] = r.Header.Get("Idempotency-Key")
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{"forks":[]}`)
	})
	mux.HandleFunc("/v2/sandboxes/sb-1/rollback", func(w http.ResponseWriter, r *http.Request) {
		keys["rollback"] = r.Header.Get("Idempotency-Key")
		fmt.Fprint(w, `{"sandbox":{"sandbox_id":"sb-1"}}`)
	})
	ctx := context.Background()
	client.Sandboxes.Fork(ctx, "sb-1", 1)
	client.Sandboxes.Rollback(ctx, "sb-1", "snap")
	if keys["fork"] != "" || keys["rollback"] != "" {
		t.Fatalf("no key unless the caller sets one: %v", keys)
	}
	kctx := WithIdempotencyKey(ctx, "k1")
	client.Sandboxes.Fork(kctx, "sb-1", 1)
	client.Sandboxes.Rollback(kctx, "sb-1", "snap")
	if keys["fork"] != "k1" || keys["rollback"] != "k1" {
		t.Fatalf("key not sent: %v", keys)
	}
}

func TestSandboxWorkspaceCreateSendsIdempotencyKey(t *testing.T) {
	setup()
	defer teardown()
	var got string
	mux.HandleFunc("/v2/sandboxes/workspaces", func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Idempotency-Key")
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{"workspace":{"workspace_id":"ws-1"}}`)
	})
	if _, _, err := client.Sandboxes.CreateWorkspace(context.Background(), &SandboxWorkspaceCreateRequest{SizeLimitGiB: 1}); err != nil {
		t.Fatal(err)
	}
	if !uuidV4.MatchString(got) {
		t.Fatalf("want a generated UUID, got %q", got)
	}
	if _, _, err := client.Sandboxes.CreateWorkspace(context.Background(), &SandboxWorkspaceCreateRequest{SizeLimitGiB: 1, IdempotencyKey: "w"}); err != nil {
		t.Fatal(err)
	}
	if got != "w" {
		t.Fatalf("explicit key not sent: %q", got)
	}
}
