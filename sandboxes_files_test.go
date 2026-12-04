package godo

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"testing"
	"time"
)

const sandboxFileEntryJSON = `{"name":"hello.txt","type":"FILE_ENTRY_TYPE_FILE","path":"/workspace/hello.txt","size":"12","mode":420,"permissions":"-rw-r--r--","owner":"user","group":"user","modified_time":"2026-03-25T12:00:00Z"}`

func sandboxFileEntryWant() SandboxFileEntry {
	return SandboxFileEntry{
		Name: "hello.txt", Type: SandboxFileEntryTypeFile, Path: "/workspace/hello.txt",
		Size: 12, Mode: 420, Permissions: "-rw-r--r--", Owner: "user", Group: "user",
		ModifiedTime: Timestamp{time.Date(2026, 3, 25, 12, 0, 0, 0, time.UTC)},
	}
}

func shortSandboxFileRetries(t *testing.T) {
	old := sandboxFileRetryDelays
	sandboxFileRetryDelays = []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}
	t.Cleanup(func() { sandboxFileRetryDelays = old })
}

func TestParseSandboxRetryAfter(t *testing.T) {
	for in, want := range map[string]time.Duration{"0": 0, "2": 2 * time.Second, "3600": sandboxFileMaxRetryAfter} {
		if d, ok := parseSandboxRetryAfter(in); !ok || d != want {
			t.Errorf("%q = %v, %v", in, d, ok)
		}
	}
	for _, in := range []string{"", "-1", "soon"} {
		if _, ok := parseSandboxRetryAfter(in); ok {
			t.Errorf("%q parsed", in)
		}
	}
	if d, ok := parseSandboxRetryAfter(time.Now().Add(-time.Hour).UTC().Format(http.TimeFormat)); !ok || d != 0 {
		t.Errorf("a past date = %v, %v", d, ok)
	}
}

func TestSandboxes_ListFiles(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes/sb-1/files/list", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		want := values{"path": "/workspace"}
		if r.URL.Query().Get("depth") != "" {
			want["depth"] = "2"
		}
		testFormValues(t, r, want)
		fmt.Fprintf(w, `{"entries":[%s]}`, sandboxFileEntryJSON)
	})

	got, _, err := client.Sandboxes.ListFiles(ctx, "sb-1", "/workspace", 2)
	if err != nil || !reflect.DeepEqual(got, []SandboxFileEntry{sandboxFileEntryWant()}) {
		t.Fatalf("ListFiles returned %+v, %v", got, err)
	}
	if _, _, err := client.Sandboxes.ListFiles(ctx, "sb-1", "/workspace", 0); err != nil {
		t.Fatalf("depth 0 returned %v", err)
	}
	if _, _, err := client.Sandboxes.ListFiles(ctx, "sb-1", "", 0); err == nil {
		t.Error("an empty path returned no error")
	}
	if _, _, err := client.Sandboxes.ListFiles(ctx, "sb-1", "/workspace", -1); err == nil {
		t.Error("a negative depth returned no error")
	}
}

func TestSandboxes_GetFileInfo(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes/sb-1/files/info", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		if r.URL.Query().Get("path") == "/missing" {
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"id":"not_found","message":"no such file"}`)
			return
		}
		fmt.Fprintf(w, `{"entry":%s}`, sandboxFileEntryJSON)
	})

	got, _, err := client.Sandboxes.GetFileInfo(ctx, "sb-1", "/workspace/hello.txt")
	want := sandboxFileEntryWant()
	if err != nil || !reflect.DeepEqual(got, &want) {
		t.Fatalf("GetFileInfo returned %+v, %v", got, err)
	}
	if _, resp, err := client.Sandboxes.GetFileInfo(ctx, "sb-1", "/missing"); err == nil || resp.StatusCode != http.StatusNotFound {
		t.Fatalf("a missing path returned %v", err)
	}
}

func TestSandboxes_GetFileInfoSymlink(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes/sb-1/files/info", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"entry":{"name":"link","type":"FILE_ENTRY_TYPE_SYMLINK","path":"/workspace/link","symlink_target":"/workspace/hello.txt","modified_time":"2026-03-25T12:00:00Z"}}`)
	})
	got, _, err := client.Sandboxes.GetFileInfo(ctx, "sb-1", "/workspace/link")
	if err != nil || got.Type != SandboxFileEntryTypeSymlink || got.SymlinkTarget != "/workspace/hello.txt" || got.Size != 0 {
		t.Fatalf("GetFileInfo returned %+v, %v", got, err)
	}
}

func TestSandboxes_FileExists(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes/sb-1/files/exists", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		if r.URL.Query().Get("path") == "/workspace/hello.txt" {
			fmt.Fprint(w, `{"exists":true}`)
			return
		}
		fmt.Fprint(w, `{}`)
	})

	if ok, _, err := client.Sandboxes.FileExists(ctx, "sb-1", "/workspace/hello.txt"); err != nil || !ok {
		t.Fatalf("FileExists = %v, %v", ok, err)
	}
	if ok, _, err := client.Sandboxes.FileExists(ctx, "sb-1", "/nope"); err != nil || ok {
		t.Fatalf("FileExists({}) = %v, %v", ok, err)
	}
	if _, _, err := client.Sandboxes.FileExists(ctx, "sb-1", ""); err == nil {
		t.Error("an empty path returned no error")
	}
}

func TestSandboxes_MakeDirectory(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes/sb-1/files/make-directory", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		var got map[string]string
		_ = json.NewDecoder(r.Body).Decode(&got)
		entry := `{"name":"outdir","type":"FILE_ENTRY_TYPE_DIRECTORY","path":"/workspace/outdir","size":"0","mode":493,"modified_time":"2026-03-25T12:00:00Z"}`
		switch got["path"] {
		case "/workspace/outdir":
			fmt.Fprintf(w, `{"created":true,"entry":%s}`, entry)
		case "/workspace/existing":
			fmt.Fprintf(w, `{"entry":%s}`, entry)
		default:
			fmt.Fprint(w, `{}`)
		}
	})

	got, _, err := client.Sandboxes.MakeDirectory(ctx, "sb-1", "/workspace/outdir")
	if err != nil || !got.Created || got.Entry.Type != SandboxFileEntryTypeDirectory || got.Entry.Mode != 493 {
		t.Fatalf("MakeDirectory returned %+v, %v", got, err)
	}
	if got, _, err := client.Sandboxes.MakeDirectory(ctx, "sb-1", "/workspace/existing"); err != nil || got.Created {
		t.Fatalf("an existing directory returned %+v, %v", got, err)
	}
	if _, _, err := client.Sandboxes.MakeDirectory(ctx, "sb-1", "/workspace/empty"); err == nil {
		t.Error("a response without an entry returned no error")
	}
}

func TestSandboxes_MoveAndRemoveFile(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes/sb-1/files/move", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		var got map[string]string
		_ = json.NewDecoder(r.Body).Decode(&got)
		if want := map[string]string{"source": "/workspace/old.txt", "destination": "/workspace/hello.txt"}; !reflect.DeepEqual(got, want) {
			t.Errorf("request body = %+v, expected %+v", got, want)
		}
		fmt.Fprintf(w, `{"entry":%s}`, sandboxFileEntryJSON)
	})
	mux.HandleFunc("/v2/sandboxes/sb-1/files/remove", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		var got map[string]string
		_ = json.NewDecoder(r.Body).Decode(&got)
		if got["path"] != "/workspace/old.txt" {
			t.Errorf("request body = %+v", got)
		}
		fmt.Fprint(w, `{}`)
	})

	got, _, err := client.Sandboxes.MoveFile(ctx, "sb-1", "/workspace/old.txt", "/workspace/hello.txt")
	if err != nil || got.Path != "/workspace/hello.txt" {
		t.Fatalf("MoveFile returned %+v, %v", got, err)
	}
	if _, _, err := client.Sandboxes.MoveFile(ctx, "sb-1", "/a", ""); err == nil {
		t.Error("an empty destination returned no error")
	}
	if _, err := client.Sandboxes.RemoveFile(ctx, "sb-1", "/workspace/old.txt"); err != nil {
		t.Fatalf("RemoveFile returned %v", err)
	}
	if _, err := client.Sandboxes.RemoveFile(ctx, "sb-1", ""); err == nil {
		t.Error("an empty path returned no error")
	}
}
