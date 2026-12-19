package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	etsdb "git.iotopo.com/iotopo/etsdb-client-go.git"
)

func TestClientMigrationStatsAndMonitoring(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer sample" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		}
		switch r.URL.EscapedPath() {
		case "/proxy" + apiPrefix + "/stats":
			fmt.Fprint(w, `{"run_id":"run-1","snapshot_at":"2026-12-19T10:00:00.123456789Z","uptime":"2h0m16.25s","lsm_bytes":9007199254740993,"operations":{"query":{"requests_total":42}}}`)
		case "/proxy" + apiPrefix + "/databases/%2E%2E/stats":
			fmt.Fprint(w, `{"id":42,"storage":{"estimated_storage_bytes":9007199254740993,"valid":true}}`)
		case "/proxy" + apiPrefix + "/monitoring":
			fmt.Fprint(w, `{"enabled":true,"interval":"10s","retention":"168h0m0s"}`)
		default:
			t.Errorf("unexpected path: %s", r.URL.EscapedPath())
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	base := " " + server.URL + "/proxy" + apiPrefix + "/ "
	service := Service{}
	stats, err := service.Stats(base, "", "", "sample")
	if err != nil {
		t.Fatal(err)
	}
	if stats["snapshot_at"] != "2026-12-19T10:00:00.123456789Z" || stats["uptime"] != "2h0m16.25s" || stats["lsm_bytes"] != json.Number("9007199254740993") {
		t.Fatalf("statistics contract changed: %#v", stats)
	}
	operations := stats["operations"].(map[string]any)
	if operations["query"].(map[string]any)["requests_total"] != json.Number("42") {
		t.Fatalf("operation counters changed: %#v", operations)
	}
	database, err := service.DatabaseStats(base, "", "", "sample", "..")
	if err != nil {
		t.Fatal(err)
	}
	if database["id"] != json.Number("42") || database["storage"].(map[string]any)["estimated_storage_bytes"] != json.Number("9007199254740993") {
		t.Fatalf("database statistics changed: %#v", database)
	}
	config, err := service.Monitoring(base, "", "", "sample")
	if err != nil || config != (MonitoringConfig{Enabled: true, Interval: "10s", Retention: "168h0m0s"}) {
		t.Fatalf("monitoring configuration = %#v, error = %v", config, err)
	}
}

func TestClientMigrationCreateDatabase(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input etsdb.CreateDatabaseRequest
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Error(err)
		}
		if r.Method != http.MethodPost || r.URL.Path != apiPrefix+"/databases" || input != (etsdb.CreateDatabaseRequest{Name: "metrics", Precision: "ms", Timezone: "Asia/Shanghai", Retention: "24h", CompressionWindow: "1h"}) {
			t.Errorf("unexpected create request: %s %s %#v", r.Method, r.URL, input)
		}
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{"id":42,"name":"metrics","precision":"ms","timezone":"Asia/Shanghai","retention":"24h0m0s","compression_window":"1h0m0s","state":"active","system":false,"expired_before":"2026-12-18T10:00:00.123456789+08:00"}`)
	}))
	defer server.Close()
	database, err := (Service{}).CreateDatabase(server.URL, "", "", "", "metrics", "ms", "Asia/Shanghai", "24h", "1h")
	if err != nil {
		t.Fatal(err)
	}
	want := Database{ID: 42, Name: "metrics", Precision: "ms", Timezone: "Asia/Shanghai", Retention: "24h0m0s", CompressionWindow: "1h0m0s", State: "active", ExpiredBefore: "2026-12-18T10:00:00.123456789+08:00"}
	if database != want {
		t.Fatalf("database = %#v, want %#v", database, want)
	}
}

func TestClientMigrationErrors(t *testing.T) {
	for _, status := range []int{401, 403, 404} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
				fmt.Fprint(w, `{"error":{"code":"unavailable","message":"endpoint unavailable"}}`)
			}))
			defer server.Close()
			_, err := (Service{}).Stats(server.URL, "", "", "")
			var apiError *etsdb.APIError
			if !errors.As(err, &apiError) || apiError.StatusCode != status || !strings.Contains(err.Error(), fmt.Sprintf("HTTP %d", status)) || !strings.Contains(err.Error(), "ETSDB API 请求失败") {
				t.Fatalf("API error contract changed: %v", err)
			}
		})
	}
	for _, base := range []string{"", "localhost:8083", "ftp://localhost", "http://localhost?invalid=true"} {
		if _, err := (Service{}).Health(base, "", "", ""); err == nil {
			t.Errorf("invalid address accepted: %q", base)
		}
	}
}

func TestQueryRejectsInvalidParametersBeforeRequest(t *testing.T) {
	tests := []struct {
		name      string
		query     QueryRequest
		wantError string
	}{
		{"invalid start time", QueryRequest{Table: "t", Limit: 1, Since: "invalid"}, "开始时间须为有效的 RFC3339 日期时间"},
		{"invalid end time", QueryRequest{Table: "t", Limit: 1, Until: "invalid"}, "结束时间须为有效的 RFC3339 日期时间"},
		{"missing table", QueryRequest{Limit: 1}, "请选择表，单次请求条数须在 1 到 5001 之间"},
		{"zero limit", QueryRequest{Table: "t", Limit: 0}, "请选择表，单次请求条数须在 1 到 5001 之间"},
		{"excessive limit", QueryRequest{Table: "t", Limit: 5002}, "请选择表，单次请求条数须在 1 到 5001 之间"},
		{"negative offset", QueryRequest{Table: "t", Limit: 1, Offset: -1}, "偏移行数须为 JavaScript 安全整数范围内的非负整数"},
		{"unsafe offset", QueryRequest{Table: "t", Limit: 1, Offset: 1 << 53}, "偏移行数须为 JavaScript 安全整数范围内的非负整数"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				fmt.Fprint(w, `{"series":[]}`)
			}))
			defer server.Close()
			_, err := (Service{}).Query(server.URL, "", "", "", "db", test.query)
			if err == nil || !strings.HasPrefix(err.Error(), test.wantError) {
				t.Errorf("error = %v, want validation error starting with %q", err, test.wantError)
			}
			if got := requests.Load(); got != 0 {
				t.Errorf("sent %d HTTP requests for an invalid query, want zero", got)
			}
		})
	}
}

func TestClientMigrationEmptyLists(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"databases":[],"fields":[]}`)
	}))
	defer server.Close()
	databases, err := (Service{}).Databases(server.URL, "", "", "")
	if err != nil || databases == nil || len(databases) != 0 {
		t.Fatalf("empty database list changed: %#v, %v", databases, err)
	}
	fields, err := (Service{}).Schema(server.URL, "", "", "", "db", "table")
	if err != nil || fields == nil || len(fields) != 0 {
		t.Fatalf("empty field list changed: %#v, %v", fields, err)
	}
}
