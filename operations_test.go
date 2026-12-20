package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func waitOperation(t *testing.T, scope operationScope, id string) OperationTask {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, task := range (Service{}).Tasks(scope.baseURL, scope.username, scope.password, scope.token) {
			if task.ID == id && task.State != "running" {
				return task
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("task did not finish")
	return OperationTask{}
}

func TestOperationScopeAndCancellation(t *testing.T) {
	scope := operationScope{baseURL: t.Name(), token: "private"}
	id, err := startOperation(scope, "download", "db", true, func(ctx context.Context, job *operationRecord) error {
		<-ctx.Done()
		return ctx.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	service := Service{}
	if len(service.Tasks(scope.baseURL, "", "", "other")) != 0 {
		t.Fatal("tasks leaked between credentials")
	}
	if service.CancelTask(scope.baseURL, "", "", "other", id) == nil {
		t.Fatal("other credentials canceled a task")
	}
	if err := service.CancelTask(scope.baseURL, "", "", scope.token, id); err != nil {
		t.Fatal(err)
	}
	if task := waitOperation(t, scope, id); task.State != "canceled" || task.CanCancel {
		t.Fatalf("unexpected task: %+v", task)
	}
}

func TestBackups(t *testing.T) {
	for _, scenario := range []string{"populated", "empty", "failure"} {
		t.Run(scenario, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.EscapedPath() != apiPrefix+"/databases/plant%2FA/backups" {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.EscapedPath())
				}
				if r.Header.Get("Authorization") != "Bearer test-token" {
					t.Error("missing authentication")
				}
				switch scenario {
				case "failure":
					http.Error(w, `{"error":"endpoint not found"}`, http.StatusNotFound)
				case "empty":
					io.WriteString(w, `{"backups":[]}`)
				default:
					io.WriteString(w, `{"backups":[{"backup_id":"b1","database":"plant/A","kind":"full","chainable":true,"state":"succeeded","size_bytes":123,"created_at":"2026-12-20T01:02:03Z","completed_at":"2026-12-20T01:03:03Z","expires_at":"2026-12-21T01:03:03Z"},{"backup_id":"b2","database":"plant/A","kind":"incremental","base_backup_id":"b1","chainable":true,"state":"failed","error_code":"backup_interrupted"}]}`)
				}
			}))
			defer server.Close()
			rows, err := (Service{}).Backups(server.URL, "", "", "test-token", "plant/A")
			if scenario == "failure" {
				if err == nil || !strings.Contains(err.Error(), "HTTP 404") {
					t.Fatalf("expected HTTP 404, got %v", err)
				}
				return
			}
			if err != nil || rows == nil {
				t.Fatalf("rows = %+v, error = %v", rows, err)
			}
			if scenario == "empty" {
				if len(rows) != 0 {
					t.Fatalf("expected empty list, got %+v", rows)
				}
				return
			}
			if len(rows) != 2 || rows[0].ID != "b1" || rows[0].Database != "plant/A" || rows[0].SizeBytes != 123 || rows[0].CreatedAt != "2026-12-20T01:02:03Z" || rows[0].CompletedAt != "2026-12-20T01:03:03Z" || rows[0].ExpiresAt != "2026-12-21T01:03:03Z" || rows[1].ErrorCode != "backup_interrupted" || rows[1].CompletedAt != "" {
				t.Fatalf("unexpected mapping: %+v", rows)
			}
			if !rows[0].Chainable || rows[1].Kind != "incremental" || rows[1].BaseBackupID != "b1" {
				t.Fatalf("missing backup chain metadata: %+v", rows)
			}
		})
	}
}

func TestTruncateValidation(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1); w.WriteHeader(204) }))
	defer server.Close()
	for _, test := range []struct {
		tables       []string
		all          bool
		since, until string
	}{
		{nil, false, "", ""}, {[]string{"t"}, true, "", ""},
		{nil, true, "invalid", ""}, {nil, true, "2026-01-02T00:00:00Z", "2026-01-01T00:00:00Z"},
	} {
		if _, err := (Service{}).StartTruncate(server.URL, "", "", "", "db", test.tables, test.all, test.since, test.until); err == nil {
			t.Fatal("invalid truncate accepted")
		}
	}
	if requests.Load() != 0 {
		t.Fatal("invalid truncate sent an HTTP request")
	}
}

func TestServerTaskResults(t *testing.T) {
	for _, state := range []string{"succeeded", "failed"} {
		t.Run(state, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/backups") {
					fmt.Fprintf(w, `{"backup_id":"b1","state":%q,"size_bytes":12,"error_code":"test"}`, state)
					return
				}
				fmt.Fprintf(w, `{"id":"c1","state":%q,"error_code":"test"}`, state)
			}))
			defer server.Close()
			scope := operationScope{baseURL: server.URL}
			backup, err := (Service{}).StartBackup(server.URL, "", "", "", "db")
			if err != nil {
				t.Fatal(err)
			}
			compact, err := (Service{}).StartCompaction(server.URL, "", "", "", "db")
			if err != nil {
				t.Fatal(err)
			}
			for _, id := range []string{backup, compact} {
				task := waitOperation(t, scope, id)
				if task.State != state || task.RemoteID == "" {
					t.Fatalf("unexpected result: %+v", task)
				}
			}
		})
	}
}

func TestServerTaskPollingRecovers(t *testing.T) {
	for _, kind := range []string{"backup", "compact"} {
		t.Run(kind, func(t *testing.T) {
			var polls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				state := "running"
				if r.Method == http.MethodGet {
					if polls.Add(1) == 1 {
						http.Error(w, "temporary failure", http.StatusServiceUnavailable)
						return
					}
					state = "succeeded"
				}
				fmt.Fprintf(w, `{"backup_id":"b1","id":"c1","state":%q}`, state)
			}))
			defer server.Close()
			start := (Service{}).StartBackup
			if kind == "compact" {
				start = (Service{}).StartCompaction
			}
			id, err := start(server.URL, "", "", "", "db")
			if err != nil {
				t.Fatal(err)
			}
			task := waitOperation(t, operationScope{baseURL: server.URL}, id)
			if task.State != "succeeded" || task.Phase != "" || task.Message != "" || polls.Load() != 2 {
				t.Fatalf("poll did not recover: %+v, polls %d", task, polls.Load())
			}
		})
	}
}

func TestServerTaskPollingUnknown(t *testing.T) {
	scope := operationScope{baseURL: t.Name()}
	id, err := startOperation(scope, "backup", "db", false, func(ctx context.Context, job *operationRecord) error {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Millisecond)
		defer cancel()
		return pollServerTask(ctx, job, func(context.Context) (bool, error) {
			t.Error("poll ran after deadline")
			return false, nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if task := waitOperation(t, scope, id); task.State != "unknown" {
		t.Fatalf("task = %+v", task)
	}
}

func TestRestoreFileChain(t *testing.T) {
	var received strings.Builder
	var offset int64
	var completed, deleted bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Upload-Length", "16")
		w.Header().Set("Upload-Expires", time.Now().Add(time.Hour).UTC().Format(http.TimeFormat))
		w.Header().Set("Upload-State", "uploading")
		switch {
		case r.Method == http.MethodDelete:
			deleted = true
			w.WriteHeader(204)
		case strings.HasSuffix(r.URL.Path, "/complete"):
			completed = true
			w.Header().Set("Upload-State", "restored")
			w.Header().Set("Upload-Offset", strconv.FormatInt(offset, 10))
			w.WriteHeader(201)
		case r.Method == http.MethodPatch:
			if r.Header.Get("Upload-Offset") != strconv.FormatInt(offset, 10) {
				t.Errorf("wrong upload offset: %s", r.Header.Get("Upload-Offset"))
			}
			// Simulate a partial acknowledgement, including at file boundaries.
			data, _ := io.ReadAll(io.LimitReader(r.Body, 3))
			received.Write(data)
			offset += int64(len(data))
			w.Header().Set("Upload-Offset", strconv.FormatInt(offset, 10))
			w.WriteHeader(204)
		default:
			var request struct {
				SizeBytes int64   `json:"size_bytes"`
				PartSizes []int64 `json:"part_sizes"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
			}
			if request.SizeBytes != 16 || !reflect.DeepEqual(request.PartSizes, []int64{4, 6, 6}) {
				t.Errorf("request = %+v", request)
			}
			w.Header().Set("Location", apiPrefix+"/databases/db/restore/uploads/u1")
			w.Header().Set("Upload-Offset", "0")
			w.WriteHeader(201)
		}
	}))
	defer server.Close()
	var paths []string
	for i, content := range []string{"base", "delta1", "delta2"} {
		path := filepath.Join(t.TempDir(), fmt.Sprintf("%d.etsdb", i))
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	id, err := (Service{}).StartRestoreFiles(server.URL, "", "", "", "db", paths)
	if err != nil {
		t.Fatal(err)
	}
	task := waitOperation(t, operationScope{baseURL: server.URL}, id)
	if task.State != "succeeded" || task.Bytes != 16 || received.String() != "basedelta1delta2" || !completed || !deleted {
		t.Fatalf("chain restore = %+v, data %q, completed %v, deleted %v", task, received.String(), completed, deleted)
	}
}

func TestDownloadPreservesDestinationOnFailure(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprint(fail), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Length", "6")
				if r.Method == http.MethodHead {
					return
				}
				if fail {
					io.WriteString(w, "bad")
					return
				}
				io.WriteString(w, "backup")
			}))
			defer server.Close()
			client, err := operationClient(operationScope{baseURL: server.URL}, 0)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "backup.etsdb")
			if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
			err = downloadToFile(context.Background(), client, &operationRecord{}, "db", "b1", path)
			if (err != nil) != fail {
				t.Fatalf("download error: %v", err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			want := "backup"
			if fail {
				want = "original"
			}
			if string(data) != want {
				t.Fatalf("file = %q, want %q", data, want)
			}
			files, err := os.ReadDir(filepath.Dir(path))
			if err != nil || len(files) != 1 {
				t.Fatalf("temporary files left behind: %v, %v", files, err)
			}
		})
	}
}

func TestRestoreFailureCleanup(t *testing.T) {
	for _, failure := range []string{"", "append", "complete"} {
		t.Run(failure, func(t *testing.T) {
			var deleted atomic.Bool
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Upload-Length", "6")
				w.Header().Set("Upload-Offset", "0")
				w.Header().Set("Upload-Expires", time.Now().Add(time.Hour).UTC().Format(http.TimeFormat))
				w.Header().Set("Upload-State", "uploading")
				switch {
				case r.Method == http.MethodDelete:
					deleted.Store(true)
					w.WriteHeader(204)
				case strings.HasSuffix(r.URL.Path, "/complete"):
					if failure == "complete" {
						http.Error(w, "failed", 500)
						return
					}
					w.Header().Set("Upload-Offset", "6")
					w.Header().Set("Upload-State", "restored")
					w.WriteHeader(201)
				case r.Method == http.MethodPatch:
					if failure == "append" {
						http.Error(w, "failed", 500)
						return
					}
					data, _ := io.ReadAll(r.Body)
					if string(data) != "backup" {
						t.Errorf("upload = %q", data)
					}
					w.Header().Set("Upload-Offset", "6")
					w.WriteHeader(204)
				default:
					w.Header().Set("Location", apiPrefix+"/databases/db/restore/uploads/u1")
					w.WriteHeader(201)
				}
			}))
			defer server.Close()
			path := filepath.Join(t.TempDir(), "restore.etsdb")
			if err := os.WriteFile(path, []byte("backup"), 0600); err != nil {
				t.Fatal(err)
			}
			id, err := (Service{}).StartRestore(server.URL, "", "", "", "db", path)
			if err != nil {
				t.Fatal(err)
			}
			task := waitOperation(t, operationScope{baseURL: server.URL}, id)
			want := "succeeded"
			if failure == "append" {
				want = "failed"
			}
			if failure == "complete" {
				want = "attention"
			}
			if task.State != want {
				t.Fatalf("task = %+v", task)
			}
			if deleted.Load() != (failure != "complete") {
				t.Fatalf("unexpected session cleanup for %q", failure)
			}
		})
	}
}
