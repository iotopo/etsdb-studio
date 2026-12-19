package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestUsesBearerTokenAndAcceptsAPIPrefixURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != apiPrefix+"/health" {
			t.Errorf("unexpected request path %q", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer access-token" {
			t.Errorf("unexpected Authorization header %q", got)
		}
		_, _ = fmt.Fprint(w, `{"status":"ok"}`)
	}))
	defer server.Close()

	var health Health
	if err := request(server.URL+apiPrefix, "", "", "access-token", http.MethodGet, "/health", nil, &health); err != nil {
		t.Fatalf("request returned error: %v", err)
	}
	if health.Status != "ok" {
		t.Fatalf("unexpected health status %q", health.Status)
	}
}

func TestRequestUsesBasicAuthentication(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		username, password, ok := r.BasicAuth()
		if !ok || username != "studio-user" || password != "secret" {
			t.Errorf("unexpected Basic credentials %q, %q, %v", username, password, ok)
		}
		_, _ = fmt.Fprint(w, `{"status":"ok"}`)
	}))
	defer server.Close()

	var health Health
	if err := request(server.URL, "studio-user", "secret", "", http.MethodGet, "/health", nil, &health); err != nil {
		t.Fatalf("request returned error: %v", err)
	}
}

func TestDatabasesDecodeNumericIDs(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `{"databases":[{"id":42,"name":"metrics","precision":"ms","state":"active"}]}`)
	}))
	defer server.Close()

	databases, err := (Service{}).Databases(server.URL, "", "", "")
	if err != nil {
		t.Fatalf("Databases returned error: %v", err)
	}
	if len(databases) != 1 || databases[0].ID != 42 {
		t.Fatalf("unexpected databases response: %#v", databases)
	}
}

func TestRequestReturnsNestedAPIErrorMessage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = fmt.Fprint(w, `{"error":{"code":"unauthorized","message":"authentication required"}}`)
	}))
	defer server.Close()

	err := request(server.URL, "", "", "", http.MethodGet, "/health", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "authentication required") {
		t.Fatalf("expected nested API error message, got %v", err)
	}
}

func TestDatabaseIDJSONTypeIsNumeric(t *testing.T) {
	var database Database
	if err := json.Unmarshal([]byte(`{"id":7,"name":"events"}`), &database); err != nil {
		t.Fatalf("unmarshal numeric database ID: %v", err)
	}
	if database.ID != 7 {
		t.Fatalf("unexpected database ID %d", database.ID)
	}
}
