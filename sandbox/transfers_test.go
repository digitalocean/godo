package sandbox_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

// fakeTransfers is the staged-transfer routes of sandbox-api plus the Spaces
// side (presigned part URLs and the download URL), on one test server.
type fakeTransfers struct {
	t   *testing.T
	srv *httptest.Server

	mu sync.Mutex

	// configuration
	partSize    int64
	inline      int                // part URLs sent with the start response
	startStatus []int              // statuses answered before the start succeeds
	putScript   map[int][]int      // part number -> statuses before the PUT succeeds
	upStates    []string           // upload status polls, in order; the last repeats
	upSHA       string             // sha256 reported by the sandbox ("" = the real one)
	upError     string             // error_message of a failed upload
	payload     []byte             // what a download serves
	downStates  []string           // download status polls
	downError   string             // error_message of a failed download
	downSHA     string             // sha256 reported by the sandbox ("" = the real one)
	downBytes   int64              // bytes_written reported ("" = the real one)
	downGets    []http.HandlerFunc // behavior of each GET to Spaces, in order; the last repeats
	expires     time.Time

	// observations
	start       map[string]any
	startCalls  int
	parts       map[int][]byte
	putCalls    map[int]int
	urlRequests [][]int
	commits     []string
	polls       int
	cancels     int
	cancelPath  string
	storageAuth []string
	apiAuth     string
	spacesGets  int
}

func newFakeTransfers(t *testing.T) *fakeTransfers {
	t.Helper()
	f := &fakeTransfers{
		t: t, partSize: 4, inline: 1000,
		putScript: map[int][]int{}, parts: map[int][]byte{}, putCalls: map[int]int{},
		upStates:   []string{"completed"},
		downStates: []string{"completed"},
		expires:    time.Now().Add(time.Hour),
	}
	mux := http.NewServeMux()
	const base = "/v2/sandboxes/sb-1/files/"
	mux.HandleFunc("GET /v2/sandboxes/sb-1", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"sandbox":`+raw("sb-1", godo.SandboxStateRunning)+`}`)
	})
	mux.HandleFunc("POST "+base+"upload", f.handleStartUpload)
	mux.HandleFunc("POST "+base+"upload/{id}/part-upload-urls", f.handlePartURLs)
	mux.HandleFunc("POST "+base+"upload/{id}/commit", f.handleCommit)
	mux.HandleFunc("GET "+base+"upload/{id}", f.handleUploadStatus)
	mux.HandleFunc("POST "+base+"upload/{id}/cancel", f.handleCancel)
	mux.HandleFunc("POST "+base+"download", f.handleStartDownload)
	mux.HandleFunc("GET "+base+"download/{id}", f.handleDownloadStatus)
	mux.HandleFunc("POST "+base+"download/{id}/cancel", f.handleCancel)
	mux.HandleFunc("PUT /spaces/up/{n}", f.handlePut)
	mux.HandleFunc("GET /spaces/down", f.handleSpacesGet)
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

// files returns the Files of sb-1. The client has no RetryConfig, so the
// retries under test are the ones in the package, not go-retryablehttp's.
func (f *fakeTransfers) files() *sandbox.Files {
	f.t.Helper()
	tok := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		r.Header.Set("Authorization", "Bearer test-token")
		return http.DefaultTransport.RoundTrip(r)
	})}
	api, err := godo.New(tok, godo.SetBaseURL(f.srv.URL))
	if err != nil {
		f.t.Fatal(err)
	}
	sb, err := (&sandbox.Client{API: api}).Get(context.Background(), "sb-1")
	if err != nil {
		f.t.Fatal(err)
	}
	return sb.Files
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func (f *fakeTransfers) noteAuth(r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if strings.HasPrefix(r.URL.Path, "/spaces/") {
		if a := r.Header.Get("Authorization"); a != "" {
			f.storageAuth = append(f.storageAuth, a)
		}
		return
	}
	f.apiAuth = r.Header.Get("Authorization")
}

func writeJSON(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	fmt.Fprint(w, body)
}

func (f *fakeTransfers) partURLJSON(numbers []int) string {
	items := make([]string, len(numbers))
	for i, n := range numbers {
		items[i] = fmt.Sprintf(`{"part_number":%d,"upload_url":%q}`, n, f.srv.URL+"/spaces/up/"+strconv.Itoa(n))
	}
	return strings.Join(items, ",")
}

func (f *fakeTransfers) expiresJSON() string { return f.expires.UTC().Format(time.RFC3339) }

func (f *fakeTransfers) handleStartUpload(w http.ResponseWriter, r *http.Request) {
	f.noteAuth(r)
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	f.mu.Lock()
	f.startCalls++
	f.start = body
	if len(f.startStatus) > 0 {
		st := f.startStatus[0]
		f.startStatus = f.startStatus[1:]
		f.mu.Unlock()
		w.Header().Set("Retry-After", "2")
		writeJSON(w, st, `{"id":"limit","message":"busy"}`)
		return
	}
	size, _ := strconv.ParseInt(fmt.Sprint(body["size_bytes"]), 10, 64)
	count := int((size + f.partSize - 1) / f.partSize)
	if count == 0 {
		count = 1
	}
	var inline []int
	for n := 1; n <= count && n <= f.inline; n++ {
		inline = append(inline, n)
	}
	partSize, expires := f.partSize, f.expiresJSON()
	f.mu.Unlock()
	writeJSON(w, 201, fmt.Sprintf(`{"transfer_id":"tr-1","status":"pending","part_size":"%d","part_urls":[%s],"expires_at":%q}`,
		partSize, f.partURLJSON(inline), expires))
}

func (f *fakeTransfers) handlePartURLs(w http.ResponseWriter, r *http.Request) {
	f.noteAuth(r)
	var body struct {
		PartNumbers []int `json:"part_numbers"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	f.mu.Lock()
	f.urlRequests = append(f.urlRequests, body.PartNumbers)
	expires := time.Now().Add(time.Hour).UTC().Format(time.RFC3339) // refreshed URLs are fresh
	f.mu.Unlock()
	writeJSON(w, 200, fmt.Sprintf(`{"transfer_id":"tr-1","part_urls":[%s],"expires_at":%q}`, f.partURLJSON(body.PartNumbers), expires))
}

func (f *fakeTransfers) handlePut(w http.ResponseWriter, r *http.Request) {
	f.noteAuth(r)
	n, _ := strconv.Atoi(r.PathValue("n"))
	data, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.putCalls[n]++
	if s := f.putScript[n]; len(s) > 0 {
		f.putScript[n] = s[1:]
		w.WriteHeader(s[0])
		return
	}
	f.parts[n] = data
	w.WriteHeader(200)
}

func (f *fakeTransfers) assembled() []byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	var nums []int
	for n := range f.parts {
		nums = append(nums, n)
	}
	sort.Ints(nums)
	var out []byte
	for _, n := range nums {
		out = append(out, f.parts[n]...)
	}
	return out
}

func (f *fakeTransfers) handleCommit(w http.ResponseWriter, r *http.Request) {
	f.noteAuth(r)
	var body map[string]string
	_ = json.NewDecoder(r.Body).Decode(&body)
	f.mu.Lock()
	f.commits = append(f.commits, body["sha256"])
	f.mu.Unlock()
	writeJSON(w, 202, `{"transfer_id":"tr-1","status":"in_progress"}`)
}

func (f *fakeTransfers) handleUploadStatus(w http.ResponseWriter, r *http.Request) {
	f.noteAuth(r)
	f.mu.Lock()
	i := min(f.polls, len(f.upStates)-1)
	f.polls++
	state, msg := f.upStates[i], f.upError
	sum := f.upSHA
	if sum == "" && len(f.commits) > 0 {
		sum = f.commits[0]
	}
	f.mu.Unlock()
	writeJSON(w, 200, fmt.Sprintf(`{"transfer_id":"tr-1","status":%q,"bytes_written":"%d","sha256":%q,"error_message":%q}`,
		state, len(f.assembled()), sum, msg))
}

func (f *fakeTransfers) handleCancel(w http.ResponseWriter, r *http.Request) {
	f.noteAuth(r)
	f.mu.Lock()
	f.cancels++
	f.cancelPath = r.URL.Path
	f.mu.Unlock()
	writeJSON(w, 200, `{"transfer_id":"tr-1","aborted":true,"status":"aborted"}`)
}

func (f *fakeTransfers) handleStartDownload(w http.ResponseWriter, r *http.Request) {
	f.noteAuth(r)
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	f.mu.Lock()
	f.start = body
	f.mu.Unlock()
	writeJSON(w, 202, `{"transfer_id":"tr-1","status":"pending"}`)
}

func (f *fakeTransfers) handleDownloadStatus(w http.ResponseWriter, r *http.Request) {
	f.noteAuth(r)
	f.mu.Lock()
	i := min(f.polls, len(f.downStates)-1)
	f.polls++
	state, msg := f.downStates[i], f.downError
	sum, n := f.downSHA, f.downBytes
	if sum == "" {
		sum = sha(f.payload)
	}
	if n == 0 {
		n = int64(len(f.payload))
	}
	expires := f.expiresJSON()
	f.mu.Unlock()
	url := ""
	if state == "completed" {
		url = f.srv.URL + "/spaces/down"
	}
	writeJSON(w, 200, fmt.Sprintf(`{"transfer_id":"tr-1","status":%q,"bytes_written":"%d","sha256":%q,"download_url":%q,"expires_at":%q,"error_message":%q}`,
		state, n, sum, url, expires, msg))
}

func (f *fakeTransfers) handleSpacesGet(w http.ResponseWriter, r *http.Request) {
	f.noteAuth(r)
	f.mu.Lock()
	i := min(f.spacesGets, len(f.downGets)-1)
	f.spacesGets++
	var h http.HandlerFunc
	if i >= 0 {
		h = f.downGets[i]
	}
	payload := f.payload
	f.mu.Unlock()
	if h == nil {
		_, _ = w.Write(payload)
		return
	}
	h(w, r)
}

// recordSleeps replaces the retry wait with a recorder, so no test really
// waits. The returned func reads the waits so far.
func recordSleeps(t *testing.T) func() []time.Duration {
	t.Helper()
	var mu sync.Mutex
	var got []time.Duration
	t.Cleanup(sandbox.SetSleep(func(ctx context.Context, d time.Duration) error {
		mu.Lock()
		got = append(got, d)
		mu.Unlock()
		return ctx.Err()
	}))
	return func() []time.Duration {
		mu.Lock()
		defer mu.Unlock()
		return append([]time.Duration(nil), got...)
	}
}

func transferID(t *testing.T, err error) string {
	t.Helper()
	var te *sandbox.TransferError
	if !errors.As(err, &te) {
		t.Fatalf("error %v is not a *TransferError", err)
	}
	return te.TransferID
}

// -- upload ------------------------------------------------------------------

func TestUploadSendsPartsToStorageAndChecksTheResult(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	data := []byte("0123456789")
	var progress []int64
	res, err := f.files().Upload(context.Background(), "/workspace/big.bin", bytes.NewReader(data), &sandbox.UploadOptions{
		OnProgress: func(done, total int64) {
			progress = append(progress, done)
			if total != 10 {
				t.Errorf("total = %d", total)
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.TransferID != "tr-1" || res.BytesWritten != 10 || res.SHA256 != sha(data) {
		t.Errorf("result = %+v", res)
	}
	if string(f.assembled()) != string(data) || len(f.parts) != 3 {
		t.Errorf("storage got %d parts %q", len(f.parts), f.assembled())
	}
	if f.start["path"] != "/workspace/big.bin" || f.start["sha256"] != sha(data) || fmt.Sprint(f.start["size_bytes"]) != "10" {
		t.Errorf("start body = %+v", f.start)
	}
	if _, ok := f.start["is_archive"]; ok {
		t.Errorf("is_archive sent for a file: %+v", f.start)
	}
	if len(f.commits) != 1 || f.commits[0] != sha(data) {
		t.Errorf("commit sha = %v", f.commits)
	}
	if f.apiAuth != "Bearer test-token" {
		t.Errorf("API Authorization = %q", f.apiAuth)
	}
	if len(f.storageAuth) != 0 {
		t.Errorf("the token reached storage: %v", f.storageAuth)
	}
	if len(progress) != 3 || progress[2] != 10 {
		t.Errorf("progress = %v", progress)
	}
	if f.cancels != 0 {
		t.Errorf("a successful upload was canceled")
	}
}

func TestUploadEmptyFileIsOneEmptyPart(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	res, err := f.files().Upload(context.Background(), "/workspace/empty", strings.NewReader(""), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := f.start["size_bytes"]; ok {
		t.Errorf("size_bytes sent for an empty file: %+v", f.start)
	}
	if len(f.parts) != 1 || len(f.parts[1]) != 0 || res.BytesWritten != 0 || res.SHA256 != sha(nil) {
		t.Errorf("parts = %v result = %+v", f.parts, res)
	}
}

func TestUploadReadsFromTheCurrentPosition(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	r := strings.NewReader("skip-this:payload")
	if _, err := r.Seek(10, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	if _, err := f.files().Upload(context.Background(), "/p", r, nil); err != nil {
		t.Fatal(err)
	}
	if string(f.assembled()) != "payload" {
		t.Errorf("uploaded %q", f.assembled())
	}
}

func TestUploadArchiveFlag(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	if _, err := f.files().Upload(context.Background(), "/workspace/out", strings.NewReader("tar"), &sandbox.UploadOptions{IsArchive: true}); err != nil {
		t.Fatal(err)
	}
	if f.start["is_archive"] != true {
		t.Errorf("start body = %+v", f.start)
	}
}

func TestUploadFetchesPartURLsBeyondTheInlineOnes(t *testing.T) {
	recordSleeps(t)
	defer sandbox.SetPartURLBatch(2)()
	f := newFakeTransfers(t)
	f.inline = 2
	data := []byte("0123456789") // 3 parts of 4 bytes, windows of 2
	if _, err := f.files().Upload(context.Background(), "/p", bytes.NewReader(data), &sandbox.UploadOptions{Concurrency: 1}); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(f.urlRequests); got != "[[3]]" {
		t.Errorf("part URL requests = %s", got)
	}
	if string(f.assembled()) != string(data) {
		t.Errorf("uploaded %q", f.assembled())
	}
}

func TestUploadRefreshesAnExpiredPartURL(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	f.putScript[2] = []int{403}
	data := []byte("0123456789")
	if _, err := f.files().Upload(context.Background(), "/p", bytes.NewReader(data), nil); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(f.urlRequests); got != "[[2]]" || f.putCalls[2] != 2 {
		t.Errorf("part URL requests = %s, PUTs of part 2 = %d", got, f.putCalls[2])
	}
	if string(f.assembled()) != string(data) {
		t.Errorf("uploaded %q", f.assembled())
	}
}

func TestUploadRefreshesPartURLsThatAreAboutToExpire(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	f.expires = time.Now().Add(10 * time.Second) // inside the 30 s margin
	if _, err := f.files().Upload(context.Background(), "/p", strings.NewReader("abcdefgh"), nil); err != nil {
		t.Fatal(err)
	}
	if len(f.urlRequests) == 0 {
		t.Error("URLs that expire within the margin were used as they were")
	}
}

func TestUploadGivesUpWhenStorageKeepsRefusingTheURLs(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	f.putScript[1] = []int{403, 403, 403, 403, 403}
	_, err := f.files().Upload(context.Background(), "/p", strings.NewReader("abcd"), nil)
	if err == nil || !strings.Contains(err.Error(), "keeps refusing") {
		t.Fatalf("err = %v", err)
	}
	if transferID(t, err) != "tr-1" || f.cancels != 1 {
		t.Errorf("transfer id / cancels = %q / %d", transferID(t, err), f.cancels)
	}
}

func TestUploadRetriesAPartThatStorageFailsOnce(t *testing.T) {
	waits := recordSleeps(t)
	f := newFakeTransfers(t)
	f.putScript[1] = []int{503, 500}
	if _, err := f.files().Upload(context.Background(), "/p", strings.NewReader("abcd"), nil); err != nil {
		t.Fatal(err)
	}
	if f.putCalls[1] != 3 {
		t.Errorf("PUTs = %d", f.putCalls[1])
	}
	want := []time.Duration{500 * time.Millisecond, time.Second}
	if got := waits(); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("waits = %v, want %v", got, want)
	}
}

func TestUploadFailsAfterThreeRetriesOfAPartAndCancels(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	f.putScript[1] = []int{503, 503, 503, 503, 503}
	_, err := f.files().Upload(context.Background(), "/p", strings.NewReader("abcd"), nil)
	if err == nil || !strings.Contains(err.Error(), "HTTP 503") {
		t.Fatalf("err = %v", err)
	}
	if f.putCalls[1] != 4 || f.cancels != 1 || transferID(t, err) != "tr-1" || len(f.commits) != 0 {
		t.Errorf("PUTs %d cancels %d commits %v", f.putCalls[1], f.cancels, f.commits)
	}
}

func TestUploadDoesNotRetryAPermanentStorageRefusal(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	f.putScript[1] = []int{400}
	if _, err := f.files().Upload(context.Background(), "/p", strings.NewReader("abcd"), nil); err == nil || f.putCalls[1] != 1 {
		t.Fatalf("err = %v, PUTs = %d", err, f.putCalls[1])
	}
}

func TestUploadPollsUntilTheSandboxHasTheFile(t *testing.T) {
	waits := recordSleeps(t)
	f := newFakeTransfers(t)
	f.upStates = []string{"pending", "in_progress", "in_progress", "completed"}
	if _, err := f.files().Upload(context.Background(), "/p", strings.NewReader("abcd"), nil); err != nil {
		t.Fatal(err)
	}
	want := []time.Duration{time.Second, 1500 * time.Millisecond, 2250 * time.Millisecond}
	if got := waits(); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("waits = %v, want %v", got, want)
	}
}

func TestUploadReportsAFailedTransfer(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	f.upStates = []string{"in_progress", "failed"}
	f.upError = "disk quota exceeded"
	_, err := f.files().Upload(context.Background(), "/p", strings.NewReader("abcd"), nil)
	if err == nil || err.Error() != "disk quota exceeded" || transferID(t, err) != "tr-1" || f.cancels != 1 {
		t.Fatalf("err = %v cancels = %d", err, f.cancels)
	}
}

func TestUploadRejectsASandboxChecksumMismatch(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	f.upSHA = strings.Repeat("a", 64)
	_, err := f.files().Upload(context.Background(), "/p", strings.NewReader("abcd"), nil)
	if err == nil || !strings.Contains(err.Error(), "integrity") || f.cancels != 1 {
		t.Fatalf("err = %v cancels = %d", err, f.cancels)
	}
}

func TestUploadRetriesA429OnTheStartCall(t *testing.T) {
	waits := recordSleeps(t)
	f := newFakeTransfers(t)
	f.startStatus = []int{429, 429}
	if _, err := f.files().Upload(context.Background(), "/p", strings.NewReader("abcd"), nil); err != nil {
		t.Fatal(err)
	}
	// Retry-After: 2 wins over the default backoff
	want := []time.Duration{2 * time.Second, 2 * time.Second}
	if got := waits(); f.startCalls != 3 || fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("calls = %d, waits = %v", f.startCalls, got)
	}
}

func TestUploadGivesUpOnA429AfterThreeRetriesWithoutCancel(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	f.startStatus = []int{429, 429, 429, 429, 429}
	_, err := f.files().Upload(context.Background(), "/p", strings.NewReader("abcd"), nil)
	if !sandbox.IsRateLimited(err) || f.startCalls != 4 {
		t.Fatalf("err = %v after %d calls", err, f.startCalls)
	}
	var te *sandbox.TransferError
	if errors.As(err, &te) || f.cancels != 0 {
		t.Errorf("a transfer that never started was stamped or canceled")
	}
}

func TestUploadTooLarge(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	f.startStatus = []int{413}
	if _, err := f.files().Upload(context.Background(), "/p", strings.NewReader("abcd"), nil); !sandbox.IsTooLarge(err) {
		t.Fatalf("err = %v", err)
	}
}

func TestUploadCancelsWhenTheContextEnds(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	f.upStates = []string{"in_progress"}
	ctx, cancel := context.WithCancel(context.Background())
	// the commit lands, then the caller gives up while the poll loop waits
	restore := sandbox.SetSleep(func(ctx context.Context, d time.Duration) error {
		cancel()
		return ctx.Err()
	})
	defer restore()
	_, err := f.files().Upload(ctx, "/p", strings.NewReader("abcd"), nil)
	if !errors.Is(err, context.Canceled) || transferID(t, err) != "tr-1" {
		t.Fatalf("err = %v", err)
	}
	if f.cancels != 1 || !strings.HasSuffix(f.cancelPath, "/upload/tr-1/cancel") {
		t.Errorf("cancels = %d at %q: the cancel must still be sent when ctx is done", f.cancels, f.cancelPath)
	}
}

func TestUploadValidatesBeforeSending(t *testing.T) {
	f := newFakeTransfers(t)
	files := f.files()
	ctx := context.Background()
	tests := []struct {
		name string
		run  func() error
	}{
		{"empty path", func() error { _, err := files.Upload(ctx, " ", strings.NewReader("x"), nil); return err }},
		{"nil source", func() error { _, err := files.Upload(ctx, "/p", nil, nil); return err }},
		{"negative concurrency", func() error {
			_, err := files.Upload(ctx, "/p", strings.NewReader("x"), &sandbox.UploadOptions{Concurrency: -1})
			return err
		}},
	}
	for _, tt := range tests {
		if err := tt.run(); err == nil {
			t.Errorf("%s: no error", tt.name)
		}
	}
	if f.startCalls != 0 {
		t.Errorf("a request was sent: %d", f.startCalls)
	}
}

func TestUploadRefusesAFileThatNeedsTooManyParts(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	f.partSize = 1
	f.inline = 0
	_, err := f.files().Upload(context.Background(), "/p", bytes.NewReader(make([]byte, 10_001)), nil)
	if err == nil || !strings.Contains(err.Error(), "10000 parts") || f.cancels != 1 {
		t.Fatalf("err = %v cancels = %d", err, f.cancels)
	}
}

func TestUploadManyPartsRunsConcurrently(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	f.partSize = 3
	data := bytes.Repeat([]byte("abcdefghij"), 30)
	res, err := f.files().Upload(context.Background(), "/p", bytes.NewReader(data), &sandbox.UploadOptions{Concurrency: 8})
	if err != nil {
		t.Fatal(err)
	}
	if string(f.assembled()) != string(data) || res.BytesWritten != int64(len(data)) {
		t.Errorf("uploaded %d bytes", len(f.assembled()))
	}
}

// -- download ----------------------------------------------------------------

func TestDownloadStreamsFromStorageAndChecksTheResult(t *testing.T) {
	waits := recordSleeps(t)
	f := newFakeTransfers(t)
	f.payload = []byte("hello world\n")
	f.downStates = []string{"pending", "in_progress", "completed"}
	var buf bytes.Buffer
	var seen int64
	res, err := f.files().Download(context.Background(), "/workspace/hello.txt", &buf, &sandbox.DownloadOptions{
		OnProgress: func(done, total int64) {
			seen = done
			if total != 12 {
				t.Errorf("total = %d", total)
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if buf.String() != "hello world\n" || res.BytesWritten != 12 || res.SHA256 != sha(f.payload) || res.TransferID != "tr-1" || seen != 12 {
		t.Errorf("result = %+v body = %q seen = %d", res, buf.String(), seen)
	}
	if f.start["path"] != "/workspace/hello.txt" {
		t.Errorf("start body = %+v", f.start)
	}
	if _, ok := f.start["as_archive"]; ok {
		t.Errorf("as_archive sent for a file: %+v", f.start)
	}
	if len(f.storageAuth) != 0 || f.apiAuth != "Bearer test-token" {
		t.Errorf("auth: storage %v api %q", f.storageAuth, f.apiAuth)
	}
	if got := waits(); fmt.Sprint(got) != fmt.Sprint([]time.Duration{time.Second, 1500 * time.Millisecond}) {
		t.Errorf("waits = %v", got)
	}
	if f.cancels != 0 {
		t.Error("a successful download was canceled")
	}
}

func TestDownloadAsArchive(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	f.payload = []byte("tarball")
	if _, err := f.files().Download(context.Background(), "/workspace", io.Discard, &sandbox.DownloadOptions{AsArchive: true}); err != nil {
		t.Fatal(err)
	}
	if f.start["as_archive"] != true {
		t.Errorf("start body = %+v", f.start)
	}
}

func TestDownloadEmptyFile(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	f.payload = nil
	var buf bytes.Buffer
	res, err := f.files().Download(context.Background(), "/p", &buf, nil)
	if err != nil || res.BytesWritten != 0 || res.SHA256 != sha(nil) {
		t.Fatalf("result = %+v, %v", res, err)
	}
}

func TestDownloadRejectsAChecksumMismatchAndCancels(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	f.payload = []byte("hello")
	f.downSHA = strings.Repeat("b", 64)
	_, err := f.files().Download(context.Background(), "/p", io.Discard, nil)
	if err == nil || !strings.Contains(err.Error(), "integrity") || f.cancels != 1 || transferID(t, err) != "tr-1" {
		t.Fatalf("err = %v cancels = %d", err, f.cancels)
	}
}

func TestDownloadRejectsAShortFile(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	f.payload = []byte("hello")
	f.downBytes = 99
	f.downSHA = sha(f.payload)
	if _, err := f.files().Download(context.Background(), "/p", io.Discard, nil); err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Fatalf("err = %v", err)
	}
}

func TestDownloadOfAMissingFileIsNotFound(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	f.downStates = []string{"in_progress", "failed"}
	f.downError = "file not found: /nope"
	_, err := f.files().Download(context.Background(), "/nope", io.Discard, nil)
	if !sandbox.IsNotFound(err) || transferID(t, err) != "tr-1" || f.cancels != 1 {
		t.Fatalf("err = %v cancels = %d", err, f.cancels)
	}
}

func TestDownloadReportsAFailedTransfer(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	f.downStates = []string{"failed"}
	f.downError = "export timed out"
	_, err := f.files().Download(context.Background(), "/p", io.Discard, nil)
	if err == nil || err.Error() != "export timed out" || sandbox.IsNotFound(err) {
		t.Fatalf("err = %v", err)
	}
}

func TestDownloadRefreshesAnExpiredURLFromTheStatusRoute(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	f.payload = []byte("hello world\n")
	f.downGets = []http.HandlerFunc{func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(403) }, nil}
	var buf bytes.Buffer
	if _, err := f.files().Download(context.Background(), "/p", &buf, nil); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "hello world\n" || f.spacesGets != 2 || f.polls != 2 {
		t.Errorf("body %q GETs %d polls %d", buf.String(), f.spacesGets, f.polls)
	}
}

func TestDownloadGivesUpWhenStorageKeepsRefusingTheURL(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	f.payload = []byte("x")
	f.downGets = []http.HandlerFunc{func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(403) }}
	_, err := f.files().Download(context.Background(), "/p", io.Discard, nil)
	if err == nil || !strings.Contains(err.Error(), "keeps refusing") || f.cancels != 1 {
		t.Fatalf("err = %v cancels = %d", err, f.cancels)
	}
}

func TestDownloadRetriesATransientStorageError(t *testing.T) {
	waits := recordSleeps(t)
	f := newFakeTransfers(t)
	f.payload = []byte("hello")
	f.downGets = []http.HandlerFunc{func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }, nil}
	var buf bytes.Buffer
	if _, err := f.files().Download(context.Background(), "/p", &buf, nil); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "hello" || fmt.Sprint(waits()) != fmt.Sprint([]time.Duration{500 * time.Millisecond}) {
		t.Errorf("body %q waits %v", buf.String(), waits())
	}
}

// breakOff declares the whole payload and sends only half, so the client sees
// the connection die part way.
func breakOff(payload []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		_, _ = w.Write(payload[:len(payload)/2])
		w.(http.Flusher).Flush()
		if h, ok := w.(http.Hijacker); ok {
			conn, _, _ := h.Hijack()
			conn.Close()
		}
	}
}

func TestDownloadStartsOverIntoABufferAfterABrokenConnection(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	f.payload = []byte("hello world\n")
	f.downGets = []http.HandlerFunc{breakOff(f.payload), nil}
	var buf bytes.Buffer
	buf.WriteString("keep:")
	if _, err := f.files().Download(context.Background(), "/p", &buf, nil); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "keep:hello world\n" {
		t.Errorf("body = %q: the partial first attempt was not discarded", buf.String())
	}
}

// plainWriter cannot be rewound.
type plainWriter struct{ bytes.Buffer }

func TestDownloadFailsInsteadOfDuplicatingIntoAWriterThatCannotRewind(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	f.payload = []byte("hello world\n")
	f.downGets = []http.HandlerFunc{breakOff(f.payload), nil}
	_, err := f.files().Download(context.Background(), "/p", &plainWriter{}, nil)
	if err == nil || !strings.Contains(err.Error(), "cannot be rewound") || f.cancels != 1 {
		t.Fatalf("err = %v cancels = %d", err, f.cancels)
	}
}

func TestDownloadSurfacesAWriteError(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	f.payload = []byte("hello")
	_, err := f.files().Download(context.Background(), "/p", failingWriter{}, nil)
	if err == nil || !strings.Contains(err.Error(), "disk full") || f.cancels != 1 {
		t.Fatalf("err = %v cancels = %d", err, f.cancels)
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestDownloadValidatesBeforeSending(t *testing.T) {
	f := newFakeTransfers(t)
	files := f.files()
	if _, err := files.Download(context.Background(), "/p", nil, nil); err == nil {
		t.Error("a nil destination returned no error")
	}
}

func TestDownloadRetriesA429OnThePoll(t *testing.T) {
	// the status route is not retried by the route-level call, so a 429 or a
	// 503 on it is this package's to retry
	waits := recordSleeps(t)
	f := newFakeTransfers(t)
	f.payload = []byte("hi")
	var mu sync.Mutex
	fails := 2
	inner := f.srv.Config.Handler
	f.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		fail := r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/download/tr-1") && fails > 0
		if fail {
			fails--
		}
		mu.Unlock()
		if fail {
			w.Header().Set("Retry-After", "1")
			writeJSON(w, 503, `{"id":"unavailable","message":"busy"}`)
			return
		}
		inner.ServeHTTP(w, r)
	})
	if _, err := f.files().Download(context.Background(), "/p", io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	if got := waits(); fmt.Sprint(got) != fmt.Sprint([]time.Duration{time.Second, time.Second}) {
		t.Errorf("waits = %v", got)
	}
}

// -- helpers -----------------------------------------------------------------

func TestPollDelayGrowsToTheCap(t *testing.T) {
	want := []time.Duration{time.Second, 1500 * time.Millisecond, 2250 * time.Millisecond, 3375 * time.Millisecond, 5 * time.Second, 5 * time.Second}
	for i, w := range want {
		if got := sandbox.PollDelay(i); got != w {
			t.Errorf("PollDelay(%d) = %v, want %v", i, got, w)
		}
	}
}

func TestTransferErrorStatusesAreReachableThroughTheHelpers(t *testing.T) {
	err := &sandbox.TransferError{TransferID: "tr-1", Status: http.StatusNotFound, Err: errors.New("file not found")}
	if !sandbox.IsNotFound(fmt.Errorf("wrapped: %w", err)) {
		t.Error("IsNotFound missed a TransferError")
	}
	if sandbox.IsTooLarge(err) {
		t.Error("IsTooLarge matched a 404")
	}
}

func TestClientFilesNeedsNoLookupOfTheSandbox(t *testing.T) {
	recordSleeps(t)
	f := newFakeTransfers(t)
	api, err := godo.New(nil, godo.SetBaseURL(f.srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	// the fake serves GET /v2/sandboxes/sb-1, but Files must not call it
	files := (&sandbox.Client{API: api}).Files("sb-1")
	if _, err := files.Upload(context.Background(), "/p", strings.NewReader("abcd"), nil); err != nil {
		t.Fatal(err)
	}
}
