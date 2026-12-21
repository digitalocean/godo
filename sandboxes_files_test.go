package godo

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"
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

func TestSandboxes_WriteFile(t *testing.T) {
	setup()
	defer teardown()

	payload := []byte("payload")
	mux.HandleFunc("/v2/sandboxes/sb-1/files/write", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		if got := r.Header.Get("Content-Type"); got != "application/octet-stream" {
			t.Errorf("Content-Type = %q", got)
		}
		if got := r.Header.Get("X-Content-Sha256"); got != transferSum {
			t.Errorf("X-Content-Sha256 = %q", got)
		}
		if got := r.URL.Query().Get("path"); got != "/workspace/out" {
			t.Errorf("path = %q", got)
		}
		if got := r.URL.Query().Get("is_archive"); got != "true" {
			t.Errorf("is_archive = %q", got)
		}
		if r.ContentLength != int64(len(payload)) {
			t.Errorf("Content-Length = %d, want %d", r.ContentLength, len(payload))
		}
		got, err := io.ReadAll(r.Body)
		if err != nil || !bytes.Equal(got, payload) {
			t.Errorf("body = %q, %v", got, err)
		}
		fmt.Fprintf(w, `{"path":"/workspace/out","bytes_written":"%d"}`, len(payload))
	})

	body := io.NewSectionReader(bytes.NewReader(append([]byte("skip:"), payload...)), 5, int64(len(payload)))
	got, _, err := client.Sandboxes.WriteFile(ctx, "sb-1", &SandboxFileWriteRequest{
		Path: "/workspace/out", IsArchive: true, ContentSHA256: transferSum, Body: body,
	})
	if err != nil || got.Path != "/workspace/out" || got.BytesWritten != int64(len(payload)) {
		t.Fatalf("WriteFile returned %+v, %v", got, err)
	}
}

func TestSandboxes_WriteFileUnknownLength(t *testing.T) {
	setup()
	defer teardown()

	const payload = "unknown length"
	mux.HandleFunc("/v2/sandboxes/sb-1/files/write", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || string(body) != payload {
			t.Errorf("body = %q, %v", body, err)
		}
		fmt.Fprintf(w, `{"path":"/workspace/out","bytes_written":"%d"}`, len(payload))
	})

	_, _, err := client.Sandboxes.WriteFile(ctx, "sb-1", &SandboxFileWriteRequest{
		Path: "/workspace/out", Body: io.NopCloser(strings.NewReader(payload)),
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSandboxes_WriteFilePreservesFilePositionWithRetry(t *testing.T) {
	setup()
	defer teardown()

	const payload = "payload"
	name := filepath.Join(t.TempDir(), "upload")
	if err := os.WriteFile(name, []byte("skip:"+payload), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := file.Seek(5, io.SeekStart); err != nil {
		t.Fatal(err)
	}

	var bodies []string
	mux.HandleFunc("/v2/sandboxes/sb-1/files/write", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		bodies = append(bodies, string(body))
		if len(bodies) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintf(w, `{"path":"/workspace/out","bytes_written":"%d"}`, len(payload))
	})

	oauthClient := oauth2.NewClient(oauth2.NoContext, oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "token"}))
	retryClient, err := New(oauthClient, WithRetryAndBackoffs(RetryConfig{
		RetryMax: 1, RetryWaitMin: PtrTo(0.001), RetryWaitMax: PtrTo(0.001),
	}))
	if err != nil {
		t.Fatal(err)
	}
	retryClient.BaseURL, err = url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	got, _, err := retryClient.Sandboxes.WriteFile(ctx, "sb-1", &SandboxFileWriteRequest{
		Path: "/workspace/out", Body: file,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.BytesWritten != int64(len(payload)) {
		t.Errorf("bytes written = %d, want %d", got.BytesWritten, len(payload))
	}
	if !reflect.DeepEqual(bodies, []string{payload, payload}) {
		t.Errorf("upload bodies = %q, want the remaining payload on both attempts", bodies)
	}
}

func TestSandboxes_WriteFileValidates(t *testing.T) {
	setup()
	defer teardown()
	for _, input := range []*SandboxFileWriteRequest{nil, {}, {Path: "/p"}} {
		if _, _, err := client.Sandboxes.WriteFile(ctx, "sb-1", input); err == nil {
			t.Errorf("WriteFile(%+v) returned no error", input)
		}
	}
	if _, _, err := client.Sandboxes.WriteFile(ctx, "", &SandboxFileWriteRequest{Path: "/p", Body: bytes.NewReader(nil)}); err == nil {
		t.Error("an empty sandbox ID returned no error")
	}
}

func TestSandboxes_ReadFile(t *testing.T) {
	setup()
	defer teardown()

	const payload = "the quick brown fox"
	mux.HandleFunc("/v2/sandboxes/sb-1/files/read", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		if got := r.URL.Query().Get("path"); got != "/workspace/notes.txt" {
			t.Errorf("path = %q", got)
		}
		if got := r.URL.Query().Get("as_archive"); got != "true" {
			t.Errorf("as_archive = %q", got)
		}
		w.Header().Set("X-Workspace-Is-Archive", "true")
		w.Header().Set("X-Workspace-Size-Bytes", "19")
		fmt.Fprint(w, payload+workspaceDownloadFooter(payload))
	})

	got, resp, err := client.Sandboxes.ReadFile(ctx, "sb-1", &SandboxFileReadRequest{Path: "/workspace/notes.txt", AsArchive: true})
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || !got.IsArchive || got.SizeBytes != int64(len(payload)) {
		t.Errorf("ReadFile returned %+v, response %+v", got, resp)
	}
	body, err := io.ReadAll(got.Body)
	if err != nil || string(body) != payload {
		t.Errorf("body = %q, %v", body, err)
	}
	if err := got.Body.Close(); err != nil {
		t.Fatal(err)
	}

	// Closing early releases the HTTP body; integrity verification requires
	// reading through EOF, as the SandboxFileRead.Body contract states.
	partial, _, err := client.Sandboxes.ReadFile(ctx, "sb-1", &SandboxFileReadRequest{Path: "/workspace/notes.txt", AsArchive: true})
	if err != nil {
		t.Fatal(err)
	}
	one := make([]byte, 1)
	if n, err := partial.Body.Read(one); n != 1 || err != nil {
		t.Fatalf("partial read = %d, %v", n, err)
	}
	if err := partial.Body.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestSandboxes_ReadFile413IsTyped(t *testing.T) {
	setup()
	defer teardown()
	mux.HandleFunc("/v2/sandboxes/sb-1/files/read", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		fmt.Fprint(w, `{"id":"too_large","message":"use a staged transfer"}`)
	})
	got, resp, err := client.Sandboxes.ReadFile(ctx, "sb-1", &SandboxFileReadRequest{Path: "/workspace/big"})
	if got != nil || resp == nil || resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("ReadFile returned %+v, %+v, %v", got, resp, err)
	}
	var apiErr *ErrorResponse
	if !errors.As(err, &apiErr) || apiErr.Response.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("error = %T %v", err, err)
	}
}

func TestSandboxes_ReadFileValidates(t *testing.T) {
	setup()
	defer teardown()
	for _, input := range []*SandboxFileReadRequest{nil, {}} {
		if _, _, err := client.Sandboxes.ReadFile(ctx, "sb-1", input); err == nil {
			t.Errorf("ReadFile(%+v) returned no error", input)
		}
	}
	if _, _, err := client.Sandboxes.ReadFile(ctx, "", &SandboxFileReadRequest{Path: "/p"}); err == nil {
		t.Error("an empty sandbox ID returned no error")
	}
}
