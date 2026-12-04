package godo

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"sync/atomic"
	"testing"
	"time"
)

const (
	transferID  = "44444444-5555-4666-8777-888888888888"
	transferSum = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
)

func decodeBody(t *testing.T, r *http.Request) map[string]interface{} {
	t.Helper()
	var got map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
		t.Fatalf("decoding the request body: %v", err)
	}
	return got
}

func TestSandboxes_StartFileUpload(t *testing.T) {
	tests := []struct {
		name     string
		req      *SandboxFileUploadStartRequest
		wantBody map[string]interface{}
	}{
		{
			name:     "path only",
			req:      &SandboxFileUploadStartRequest{Path: "/workspace/big.bin"},
			wantBody: map[string]interface{}{"path": "/workspace/big.bin"},
		},
		{
			name: "archive with size and checksum",
			req: &SandboxFileUploadStartRequest{
				Path: "/workspace", IsArchive: true, SizeBytes: 33554432, SHA256: transferSum,
			},
			wantBody: map[string]interface{}{
				"path": "/workspace", "is_archive": true, "size_bytes": float64(33554432), "sha256": transferSum,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setup()
			defer teardown()

			mux.HandleFunc("/v2/sandboxes/sb-1/files/upload", func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, http.MethodPost)
				if got := decodeBody(t, r); !reflect.DeepEqual(got, tt.wantBody) {
					t.Errorf("body = %v, want %v", got, tt.wantBody)
				}
				w.WriteHeader(http.StatusCreated)
				fmt.Fprintf(w, `{"transfer_id":%q,"status":"pending","part_size":"16777216","part_urls":[{"part_number":1,"upload_url":"https://spaces.example/p1?sig=x"},{"part_number":2,"upload_url":"https://spaces.example/p2?sig=x"}],"expires_at":"2026-11-20T13:00:00Z"}`, transferID)
			})

			got, _, err := client.Sandboxes.StartFileUpload(ctx, "sb-1", tt.req)
			if err != nil {
				t.Fatalf("StartFileUpload: %v", err)
			}
			wantURLs := []SandboxFilePartURL{
				{PartNumber: 1, UploadURL: "https://spaces.example/p1?sig=x"},
				{PartNumber: 2, UploadURL: "https://spaces.example/p2?sig=x"},
			}
			if got.TransferID != transferID || got.Status != SandboxFileTransferPending ||
				got.PartSize != 16777216 || !reflect.DeepEqual(got.PartURLs, wantURLs) {
				t.Errorf("result = %+v", got)
			}
			if want := time.Date(2026, 11, 20, 13, 0, 0, 0, time.UTC); got.ExpiresAt == nil || !got.ExpiresAt.Time.Equal(want) {
				t.Errorf("ExpiresAt = %v, want %v", got.ExpiresAt, want)
			}
		})
	}
}

func TestSandboxes_CreateFileUploadPartURLs(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes/sb-1/files/upload/"+transferID+"/part-upload-urls", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		want := map[string]interface{}{"part_numbers": []interface{}{float64(3), float64(4)}}
		if got := decodeBody(t, r); !reflect.DeepEqual(got, want) {
			t.Errorf("body = %v, want %v", got, want)
		}
		fmt.Fprintf(w, `{"transfer_id":%q,"part_urls":[{"part_number":3,"upload_url":"https://spaces.example/p3"},{"part_number":4,"upload_url":"https://spaces.example/p4"}],"expires_at":"2026-11-20T13:00:00Z"}`, transferID)
	})

	got, _, err := client.Sandboxes.CreateFileUploadPartURLs(ctx, "sb-1", transferID, []int32{3, 4})
	if err != nil {
		t.Fatalf("CreateFileUploadPartURLs: %v", err)
	}
	want := []SandboxFilePartURL{
		{PartNumber: 3, UploadURL: "https://spaces.example/p3"},
		{PartNumber: 4, UploadURL: "https://spaces.example/p4"},
	}
	if got.TransferID != transferID || !reflect.DeepEqual(got.PartURLs, want) || got.ExpiresAt == nil {
		t.Errorf("result = %+v", got)
	}
}

func TestSandboxes_CommitFileUpload(t *testing.T) {
	tests := []struct {
		name     string
		sha256   string
		wantBody map[string]interface{}
	}{
		{name: "without checksum", wantBody: map[string]interface{}{}},
		{name: "with checksum", sha256: transferSum, wantBody: map[string]interface{}{"sha256": transferSum}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setup()
			defer teardown()

			mux.HandleFunc("/v2/sandboxes/sb-1/files/upload/"+transferID+"/commit", func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, http.MethodPost)
				if got := decodeBody(t, r); !reflect.DeepEqual(got, tt.wantBody) {
					t.Errorf("body = %v, want %v", got, tt.wantBody)
				}
				w.WriteHeader(http.StatusAccepted)
				fmt.Fprintf(w, `{"transfer_id":%q,"status":"in_progress","size_bytes":"33554432"}`, transferID)
			})

			got, _, err := client.Sandboxes.CommitFileUpload(ctx, "sb-1", transferID, tt.sha256)
			if err != nil {
				t.Fatalf("CommitFileUpload: %v", err)
			}
			want := &SandboxFileUploadCommitted{TransferID: transferID, Status: SandboxFileTransferInProgress, SizeBytes: 33554432}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("result = %+v, want %+v", got, want)
			}
		})
	}
}

func TestSandboxes_GetFileUpload(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes/sb-1/files/upload/"+transferID, func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		fmt.Fprintf(w, `{"transfer_id":%q,"status":"completed","bytes_written":"33554432","sha256":%q}`, transferID, transferSum)
	})

	got, _, err := client.Sandboxes.GetFileUpload(ctx, "sb-1", transferID)
	if err != nil {
		t.Fatalf("GetFileUpload: %v", err)
	}
	want := &SandboxFileUploadStatus{TransferID: transferID, Status: SandboxFileTransferCompleted, BytesWritten: 33554432, SHA256: transferSum}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("result = %+v, want %+v", got, want)
	}
}

func TestSandboxes_CancelFileTransfer(t *testing.T) {
	tests := []struct {
		name      string
		direction string
		cancel    func(s SandboxesService, reason string) (*SandboxFileTransferCancel, error)
	}{
		{
			name: "upload", direction: "upload",
			cancel: func(s SandboxesService, reason string) (*SandboxFileTransferCancel, error) {
				got, _, err := s.CancelFileUpload(ctx, "sb-1", transferID, reason)
				return got, err
			},
		},
		{
			name: "download", direction: "download",
			cancel: func(s SandboxesService, reason string) (*SandboxFileTransferCancel, error) {
				got, _, err := s.CancelFileDownload(ctx, "sb-1", transferID, reason)
				return got, err
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setup()
			defer teardown()

			mux.HandleFunc("/v2/sandboxes/sb-1/files/"+tt.direction+"/"+transferID+"/cancel", func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, http.MethodPost)
				want := map[string]interface{}{"reason": "no longer needed"}
				if got := decodeBody(t, r); !reflect.DeepEqual(got, want) {
					t.Errorf("body = %v, want %v", got, want)
				}
				fmt.Fprintf(w, `{"transfer_id":%q,"aborted":true,"status":"aborted"}`, transferID)
			})

			got, err := tt.cancel(client.Sandboxes, "no longer needed")
			if err != nil {
				t.Fatalf("cancel: %v", err)
			}
			want := &SandboxFileTransferCancel{TransferID: transferID, Aborted: true, Status: SandboxFileTransferAborted}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("result = %+v, want %+v", got, want)
			}
		})
	}
}

func TestSandboxes_StartFileDownload(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes/sb-1/files/download", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		want := map[string]interface{}{"path": "/workspace/out", "as_archive": true}
		if got := decodeBody(t, r); !reflect.DeepEqual(got, want) {
			t.Errorf("body = %v, want %v", got, want)
		}
		w.WriteHeader(http.StatusAccepted)
		fmt.Fprintf(w, `{"transfer_id":%q,"status":"pending"}`, transferID)
	})

	got, _, err := client.Sandboxes.StartFileDownload(ctx, "sb-1", &SandboxFileDownloadStartRequest{Path: "/workspace/out", AsArchive: true})
	if err != nil {
		t.Fatalf("StartFileDownload: %v", err)
	}
	want := &SandboxFileDownloadStarted{TransferID: transferID, Status: SandboxFileTransferPending}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("result = %+v, want %+v", got, want)
	}
}

func TestSandboxes_GetFileDownload(t *testing.T) {
	tests := []struct {
		name string
		body string
		want SandboxFileDownloadStatus
	}{
		{
			name: "in progress",
			body: fmt.Sprintf(`{"transfer_id":%q,"status":"in_progress"}`, transferID),
			want: SandboxFileDownloadStatus{TransferID: transferID, Status: SandboxFileTransferInProgress},
		},
		{
			name: "completed has the download url",
			body: fmt.Sprintf(`{"transfer_id":%q,"status":"completed","bytes_written":"33554432","sha256":%q,"download_url":"https://spaces.example/payload?sig=x","expires_at":"2026-11-20T13:00:00Z"}`, transferID, transferSum),
			want: SandboxFileDownloadStatus{
				TransferID: transferID, Status: SandboxFileTransferCompleted, BytesWritten: 33554432,
				SHA256: transferSum, DownloadURL: "https://spaces.example/payload?sig=x",
				ExpiresAt: &Timestamp{time.Date(2026, 11, 20, 13, 0, 0, 0, time.UTC)},
			},
		},
		{
			name: "failed has the reason",
			body: fmt.Sprintf(`{"transfer_id":%q,"status":"failed","error_message":"file not found"}`, transferID),
			want: SandboxFileDownloadStatus{TransferID: transferID, Status: SandboxFileTransferFailed, ErrorMessage: "file not found"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setup()
			defer teardown()

			mux.HandleFunc("/v2/sandboxes/sb-1/files/download/"+transferID, func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, http.MethodGet)
				fmt.Fprint(w, tt.body)
			})

			got, _, err := client.Sandboxes.GetFileDownload(ctx, "sb-1", transferID)
			if err != nil {
				t.Fatalf("GetFileDownload: %v", err)
			}
			if !reflect.DeepEqual(*got, tt.want) {
				t.Errorf("result = %+v, want %+v", *got, tt.want)
			}
		})
	}
}

func TestSandboxFileTransferStatus_Done(t *testing.T) {
	tests := []struct {
		status SandboxFileTransferStatus
		want   bool
	}{
		{SandboxFileTransferPending, false},
		{SandboxFileTransferInProgress, false},
		{SandboxFileTransferCompleted, true},
		{SandboxFileTransferFailed, true},
		{SandboxFileTransferAborted, true},
		{"something_new", false},
	}
	for _, tt := range tests {
		t.Run(string(tt.status), func(t *testing.T) {
			if got := tt.status.Done(); got != tt.want {
				t.Errorf("Done() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSandboxes_FileTransferValidates(t *testing.T) {
	setup()
	defer teardown()

	s := client.Sandboxes
	tests := []struct {
		name string
		call func() error
	}{
		{"start upload without sandbox id", func() error {
			_, _, err := s.StartFileUpload(ctx, "", &SandboxFileUploadStartRequest{Path: "/x"})
			return err
		}},
		{"start upload without request", func() error { _, _, err := s.StartFileUpload(ctx, "sb-1", nil); return err }},
		{"start upload without path", func() error {
			_, _, err := s.StartFileUpload(ctx, "sb-1", &SandboxFileUploadStartRequest{})
			return err
		}},
		{"start upload with negative size", func() error {
			_, _, err := s.StartFileUpload(ctx, "sb-1", &SandboxFileUploadStartRequest{Path: "/x", SizeBytes: -1})
			return err
		}},
		{"part urls without transfer id", func() error {
			_, _, err := s.CreateFileUploadPartURLs(ctx, "sb-1", "", []int32{1})
			return err
		}},
		{"part urls without parts", func() error {
			_, _, err := s.CreateFileUploadPartURLs(ctx, "sb-1", transferID, nil)
			return err
		}},
		{"part urls with part zero", func() error {
			_, _, err := s.CreateFileUploadPartURLs(ctx, "sb-1", transferID, []int32{1, 0})
			return err
		}},
		{"commit without sandbox id", func() error { _, _, err := s.CommitFileUpload(ctx, "", transferID, ""); return err }},
		{"get upload without transfer id", func() error { _, _, err := s.GetFileUpload(ctx, "sb-1", ""); return err }},
		{"cancel upload without transfer id", func() error { _, _, err := s.CancelFileUpload(ctx, "sb-1", "", ""); return err }},
		{"start download without path", func() error {
			_, _, err := s.StartFileDownload(ctx, "sb-1", &SandboxFileDownloadStartRequest{})
			return err
		}},
		{"start download without sandbox id", func() error {
			_, _, err := s.StartFileDownload(ctx, "", &SandboxFileDownloadStartRequest{Path: "/x"})
			return err
		}},
		{"get download without transfer id", func() error { _, _, err := s.GetFileDownload(ctx, "sb-1", ""); return err }},
		{"cancel download without sandbox id", func() error { _, _, err := s.CancelFileDownload(ctx, "", transferID, ""); return err }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.call(); err == nil {
				t.Error("want an error, got nil")
			}
		})
	}
}

func TestSandboxes_FileTransferEscapesTheTransferID(t *testing.T) {
	setup()
	defer teardown()

	mux.HandleFunc("/v2/sandboxes/sb-1/files/upload/", func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.EscapedPath(), "/v2/sandboxes/sb-1/files/upload/a%2Fb"; got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
		fmt.Fprint(w, `{"transfer_id":"a/b","status":"pending"}`)
	})

	if _, _, err := client.Sandboxes.GetFileUpload(ctx, "sb-1", "a/b"); err != nil {
		t.Fatalf("GetFileUpload: %v", err)
	}
}

func TestSandboxes_FileTransferStartRetries503(t *testing.T) {
	tests := []struct {
		name string
		path string
		call func() error
	}{
		{"start upload", "/v2/sandboxes/sb-1/files/upload", func() error {
			_, _, err := client.Sandboxes.StartFileUpload(ctx, "sb-1", &SandboxFileUploadStartRequest{Path: "/x"})
			return err
		}},
		{"part urls", "/v2/sandboxes/sb-1/files/upload/" + transferID + "/part-upload-urls", func() error {
			_, _, err := client.Sandboxes.CreateFileUploadPartURLs(ctx, "sb-1", transferID, []int32{1})
			return err
		}},
		{"commit", "/v2/sandboxes/sb-1/files/upload/" + transferID + "/commit", func() error {
			_, _, err := client.Sandboxes.CommitFileUpload(ctx, "sb-1", transferID, "")
			return err
		}},
		{"start download", "/v2/sandboxes/sb-1/files/download", func() error {
			_, _, err := client.Sandboxes.StartFileDownload(ctx, "sb-1", &SandboxFileDownloadStartRequest{Path: "/x"})
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setup()
			defer teardown()
			shortSandboxFileRetries(t)

			var calls int32
			mux.HandleFunc(tt.path, func(w http.ResponseWriter, r *http.Request) {
				if atomic.AddInt32(&calls, 1) == 1 {
					w.WriteHeader(http.StatusServiceUnavailable)
					fmt.Fprint(w, `{"id":"service_unavailable","message":"too many transfers"}`)
					return
				}
				fmt.Fprintf(w, `{"transfer_id":%q,"status":"pending"}`, transferID)
			})

			if err := tt.call(); err != nil {
				t.Fatalf("call: %v", err)
			}
			if got := atomic.LoadInt32(&calls); got != 2 {
				t.Errorf("calls = %d, want 2", got)
			}
		})
	}
}

func TestSandboxes_FileTransferDoesNotRetryOtherErrors(t *testing.T) {
	tests := []struct {
		name   string
		status int
		call   func() error
	}{
		{"429 on start upload", http.StatusTooManyRequests, func() error {
			_, _, err := client.Sandboxes.StartFileUpload(ctx, "sb-1", &SandboxFileUploadStartRequest{Path: "/x"})
			return err
		}},
		{"404 on get upload", http.StatusNotFound, func() error {
			_, _, err := client.Sandboxes.GetFileUpload(ctx, "sb-1", transferID)
			return err
		}},
		{"503 on get download", http.StatusServiceUnavailable, func() error {
			_, _, err := client.Sandboxes.GetFileDownload(ctx, "sb-1", transferID)
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setup()
			defer teardown()
			shortSandboxFileRetries(t)

			var calls int32
			handler := func(w http.ResponseWriter, r *http.Request) {
				atomic.AddInt32(&calls, 1)
				w.WriteHeader(tt.status)
				fmt.Fprint(w, `{"id":"x","message":"nope"}`)
			}
			mux.HandleFunc("/v2/sandboxes/sb-1/files/upload", handler)
			mux.HandleFunc("/v2/sandboxes/sb-1/files/upload/"+transferID, handler)
			mux.HandleFunc("/v2/sandboxes/sb-1/files/download/"+transferID, handler)

			err := tt.call()
			errResp, ok := err.(*ErrorResponse)
			if !ok || errResp.Response.StatusCode != tt.status {
				t.Fatalf("err = %v, want an *ErrorResponse with status %d", err, tt.status)
			}
			if got := atomic.LoadInt32(&calls); got != 1 {
				t.Errorf("calls = %d, want 1", got)
			}
		})
	}
}
