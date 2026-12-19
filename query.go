package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type TablePage struct {
	Tables []string `json:"tables"`
	Next   string   `json:"next,omitempty"`
}

type TableField struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type QueryField struct {
	Name      string `json:"name"`
	Aggregate string `json:"aggregate,omitempty"`
	Alias     string `json:"alias,omitempty"`
}

type QueryRequest struct {
	Table     string            `json:"table"`
	Fields    []QueryField      `json:"fields,omitempty"`
	Tags      map[string]string `json:"tags,omitempty"`
	Since     string            `json:"since,omitempty"`
	Until     string            `json:"until,omitempty"`
	Interval  string            `json:"interval,omitempty"`
	Fill      string            `json:"fill,omitempty"`
	FillValue *float64          `json:"fill_value,omitempty"`
	Limit     int               `json:"limit"`
	Offset    int64             `json:"offset,omitempty"`
	Reverse   bool              `json:"reverse,omitempty"`
}

type QuerySeries struct {
	SeriesID string            `json:"series_id"`
	Tags     map[string]string `json:"tags"`
	Columns  []string          `json:"columns"`
	Values   [][]any           `json:"values"`
}

type QueryResult struct {
	Series []QuerySeries `json:"series"`
}

type MonitoringConfig struct {
	Enabled   bool   `json:"enabled"`
	Interval  string `json:"interval"`
	Retention string `json:"retention"`
}

func apiPathSegment(name string) string {
	if name == "." || name == ".." {
		return strings.Repeat("%2E", len(name))
	}
	return url.PathEscape(name)
}

func (Service) Tables(baseURL, username, password, token, database, search, cursor string) (TablePage, error) {
	params := url.Values{"limit": {"100"}}
	if search != "" {
		params.Set("contains", search)
	}
	if cursor != "" {
		params.Set("cursor", cursor)
	}
	var result TablePage
	err := request(baseURL, username, password, token, http.MethodGet, "/databases/"+apiPathSegment(database)+"/tables?"+params.Encode(), nil, &result)
	return result, err
}

func (Service) Schema(baseURL, username, password, token, database, table string) ([]TableField, error) {
	var result struct {
		Fields []TableField `json:"fields"`
	}
	path := "/databases/" + apiPathSegment(database) + "/tables/" + apiPathSegment(table) + "/schema"
	err := request(baseURL, username, password, token, http.MethodGet, path, nil, &result)
	return result.Fields, err
}

func (Service) Query(baseURL, username, password, token, database string, query QueryRequest) (QueryResult, error) {
	// The UI requests one extra row to detect whether another page exists.
	if query.Table == "" || query.Limit < 1 || query.Limit > 5001 {
		return QueryResult{}, fmt.Errorf("请选择表，单次请求条数须在 1 到 5001 之间")
	}
	if query.Offset < 0 || query.Offset > 1<<53-1 {
		return QueryResult{}, fmt.Errorf("偏移行数须为 JavaScript 安全整数范围内的非负整数")
	}
	body, err := json.Marshal(query)
	if err != nil {
		return QueryResult{}, err
	}
	var result QueryResult
	path := "/databases/" + apiPathSegment(database) + "/query"
	if err := request(baseURL, username, password, token, http.MethodPost, path, bytes.NewReader(body), &result); err != nil {
		return QueryResult{}, err
	}
	// Keep integer values outside JavaScript's exact range readable in the result table.
	const maxSafeInteger = 1<<53 - 1
	for _, series := range result.Series {
		for _, row := range series.Values {
			for column, value := range row {
				if number, ok := value.(json.Number); ok && !strings.ContainsAny(string(number), ".eE") {
					integer, err := strconv.ParseInt(string(number), 10, 64)
					if err != nil || integer > maxSafeInteger || integer < -maxSafeInteger {
						row[column] = string(number)
					}
				}
			}
		}
	}
	return result, nil
}

func (Service) Monitoring(baseURL, username, password, token string) (MonitoringConfig, error) {
	var result MonitoringConfig
	err := request(baseURL, username, password, token, http.MethodGet, "/monitoring", nil, &result)
	return result, err
}
