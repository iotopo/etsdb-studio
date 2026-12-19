package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	etsdb "git.iotopo.com/iotopo/etsdb-client-go.git"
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

func (Service) Tables(baseURL, username, password, token, database, search, cursor string) (TablePage, error) {
	result, err := callClient(baseURL, username, password, token, func(c *etsdb.Client) (*etsdb.TablePage, error) {
		return c.ListTables(context.Background(), database, etsdb.TableListOptions{Limit: 100, Contains: search, Cursor: cursor})
	})
	if err != nil {
		return TablePage{}, err
	}
	return TablePage{Tables: result.Tables, Next: result.Next}, nil
}

func (Service) Schema(baseURL, username, password, token, database, table string) ([]TableField, error) {
	result, err := callClient(baseURL, username, password, token, func(c *etsdb.Client) ([]etsdb.FieldSchema, error) {
		return c.GetTableSchema(context.Background(), database, table)
	})
	if err != nil {
		return nil, err
	}
	var fields []TableField
	if result != nil {
		fields = make([]TableField, 0, len(result))
	}
	for _, field := range result {
		fields = append(fields, TableField{Name: field.Name, Type: field.Type})
	}
	return fields, nil
}

func (Service) Query(baseURL, username, password, token, database string, query QueryRequest) (QueryResult, error) {
	// The UI requests one extra row to detect whether another page exists.
	if query.Table == "" || query.Limit < 1 || query.Limit > 5001 {
		return QueryResult{}, fmt.Errorf("请选择表，单次请求条数须在 1 到 5001 之间")
	}
	if query.Offset < 0 || query.Offset > 1<<53-1 {
		return QueryResult{}, fmt.Errorf("偏移行数须为 JavaScript 安全整数范围内的非负整数")
	}
	since, err := queryTime(query.Since, "开始时间")
	if err != nil {
		return QueryResult{}, err
	}
	until, err := queryTime(query.Until, "结束时间")
	if err != nil {
		return QueryResult{}, err
	}
	input := etsdb.QueryRequest{
		Table: query.Table, Tags: query.Tags, Since: since, Until: until, Interval: query.Interval,
		Fill: etsdb.FillMode(query.Fill), Limit: int64(query.Limit), Offset: query.Offset, Reverse: query.Reverse,
	}
	if query.FillValue != nil {
		input.FillValue = *query.FillValue
	}
	for _, field := range query.Fields {
		input.Fields = append(input.Fields, etsdb.QueryField{Name: field.Name, Aggregate: etsdb.Aggregate(field.Aggregate), Alias: field.Alias})
	}
	response, err := callClient(baseURL, username, password, token, func(c *etsdb.Client) (*etsdb.QueryResult, error) {
		return c.Query(context.Background(), database, input)
	})
	if err != nil {
		return QueryResult{}, err
	}
	var result QueryResult
	if response.Series != nil {
		result.Series = make([]QuerySeries, 0, len(response.Series))
	}
	for _, series := range response.Series {
		result.Series = append(result.Series, QuerySeries{SeriesID: series.SeriesID, Tags: series.Tags, Columns: series.Columns, Values: series.Values})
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

func queryTime(value, label string) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return nil, fmt.Errorf("%s须为有效的 RFC3339 日期时间：%w", label, err)
	}
	return &parsed, nil
}

func (Service) Monitoring(baseURL, username, password, token string) (MonitoringConfig, error) {
	result, err := callClient(baseURL, username, password, token, func(c *etsdb.Client) (*etsdb.MonitoringConfig, error) {
		return c.GetMonitoringConfig(context.Background())
	})
	if err != nil {
		return MonitoringConfig{}, err
	}
	return MonitoringConfig{Enabled: result.Enabled, Interval: result.Interval, Retention: result.Retention}, nil
}
