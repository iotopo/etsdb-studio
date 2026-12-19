package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTablesAndSchemaEncodeNamesAndCursor(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.EscapedPath() {
		case apiPrefix + "/databases/plant%2FA/tables":
			if r.URL.Query().Get("contains") != "meter + a" || r.URL.Query().Get("cursor") != "abc/_+" {
				t.Errorf("unexpected query: %s", r.URL.RawQuery)
			}
			fmt.Fprint(w, `{"tables":[".."],"next":"next-page"}`)
		case apiPrefix + "/databases/plant%2FA/tables/%2E%2E/schema":
			fmt.Fprint(w, `{"fields":[{"name":"value","type":"int"}]}`)
		default:
			t.Errorf("unexpected path: %s", r.URL.EscapedPath())
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	service := Service{}
	page, err := service.Tables(server.URL, "", "", "", "plant/A", "meter + a", "abc/_+")
	if err != nil || len(page.Tables) != 1 || page.Next != "next-page" {
		t.Fatalf("unexpected table page: %#v, %v", page, err)
	}
	fields, err := service.Schema(server.URL, "", "", "", "plant/A", page.Tables[0])
	if err != nil || len(fields) != 1 || fields[0].Name != "value" {
		t.Fatalf("unexpected fields: %#v, %v", fields, err)
	}
}

func TestQueryPreservesIntegersOutsideJavaScriptSafeRange(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var query QueryRequest
		if err := json.NewDecoder(r.Body).Decode(&query); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if r.Method != http.MethodPost || r.URL.Path != apiPrefix+"/databases/metrics/query" || r.Header.Get("Authorization") != "Bearer sample" || query.Table != "sensors" || query.Limit != 10 {
			t.Errorf("unexpected query request: %s %s %#v", r.Method, r.URL.Path, query)
		}
		fmt.Fprint(w, `{"series":[{"series_id":"a","columns":["time","large","small"],"values":[["2026-12-19T10:00:00.123456789Z",9007199254740993,1]]}]}`)
	}))
	defer server.Close()
	result, err := (Service{}).Query(server.URL, "", "", "sample", "metrics", QueryRequest{Table: "sensors", Limit: 10})
	if err != nil || len(result.Series) != 1 || len(result.Series[0].Values) != 1 {
		t.Fatalf("unexpected query result: %#v, %v", result, err)
	}
	row := result.Series[0].Values[0]
	if row[0] != "2026-12-19T10:00:00.123456789Z" || row[1] != "9007199254740993" || row[2] != json.Number("1") {
		t.Fatalf("unexpected row: %#v", row)
	}
}

func TestQueryForwardsWindowAggregationAndZeroFill(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			http.Error(w, "invalid query", http.StatusBadRequest)
			return
		}
		if body["interval"] != "5m" || body["offset"] != float64(50) || body["limit"] != float64(5001) || body["fill"] != "number" || body["fill_value"] != float64(0) || body["reverse"] == true {
			t.Errorf("window query lost parameters: %#v", body)
		}
		if body["since"] != "2026-12-19T09:00:00.123456789+08:00" || body["until"] != "2026-12-19T10:00:00+08:00" {
			t.Errorf("query time bounds changed: %#v", body)
		}
		fields := body["fields"].([]any)
		first := fields[0].(map[string]any)
		second := fields[1].(map[string]any)
		if first["aggregate"] != "avg" || first["alias"] != "temperature_avg" || second["aggregate"] != "max" || second["name"] != first["name"] {
			t.Errorf("aggregation fields changed: %#v", fields)
		}
		fmt.Fprint(w, `{"series":[]}`)
	}))
	defer server.Close()
	zero := 0.0
	_, err := (Service{}).Query(server.URL, "", "", "", "metrics", QueryRequest{
		Table: "sensors", Since: "2026-12-19T09:00:00.123456789+08:00", Until: "2026-12-19T10:00:00+08:00",
		Interval: "5m", Offset: 50, Limit: 5001, Fill: "number", FillValue: &zero,
		Fields: []QueryField{
			{Name: "temperature", Aggregate: "avg", Alias: "temperature_avg"},
			{Name: "temperature", Aggregate: "max", Alias: "temperature_max"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
}
