package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/egoist/mygo"
	etsdb "github.com/iotopo/etsdb-clients/go"
)

const apiPrefix = "/etsdb/api/v1"

var httpClient = &http.Client{Timeout: 5 * time.Second}

type Service struct{}

type Health struct {
	Status string `json:"status"`
}

type Database struct {
	ID                uint64 `json:"id"`
	Name              string `json:"name"`
	Precision         string `json:"precision"`
	Timezone          string `json:"timezone"`
	Retention         string `json:"retention"`
	CompressionWindow string `json:"compression_window"`
	State             string `json:"state"`
	System            bool   `json:"system"`
	ExpiredBefore     string `json:"expired_before"`
}

func (Service) Health(baseURL, username, password, token string) (Health, error) {
	result, err := callClient(baseURL, username, password, token, func(c *etsdb.Client) (*etsdb.HealthStatus, error) {
		return c.GetHealth(context.Background())
	})
	if err != nil {
		return Health{}, err
	}
	return Health{Status: result.Status}, nil
}

func (Service) Databases(baseURL, username, password, token string) ([]Database, error) {
	result, err := callClient(baseURL, username, password, token, func(c *etsdb.Client) ([]etsdb.DatabaseInfo, error) {
		return c.ListDatabases(context.Background())
	})
	if err != nil {
		return nil, err
	}
	var databases []Database
	if result != nil {
		databases = make([]Database, 0, len(result))
	}
	for _, database := range result {
		databases = append(databases, databaseView(database))
	}
	return databases, nil
}

func databaseView(database etsdb.DatabaseInfo) Database {
	return Database{
		ID: database.ID, Name: database.Name, Precision: database.Precision, Timezone: database.Timezone,
		Retention: database.Retention, CompressionWindow: database.CompressionWindow, State: database.State,
		System: database.System, ExpiredBefore: database.ExpiredBefore.Format(time.RFC3339Nano),
	}
}

func (Service) CreateDatabase(baseURL, username, password, token, name, precision, timezone, retention, compressionWindow string) (Database, error) {
	result, err := callClient(baseURL, username, password, token, func(c *etsdb.Client) (*etsdb.DatabaseInfo, error) {
		return c.CreateDatabase(context.Background(), etsdb.CreateDatabaseRequest{
			Name: name, Precision: precision, Timezone: timezone, Retention: retention, CompressionWindow: compressionWindow,
		})
	})
	if err != nil {
		return Database{}, err
	}
	return databaseView(*result), nil
}

func (Service) Stats(baseURL, username, password, token string) (map[string]any, error) {
	result, err := callClient(baseURL, username, password, token, func(c *etsdb.Client) (*etsdb.StoreStats, error) {
		return c.GetStats(context.Background())
	})
	if err != nil {
		return nil, err
	}
	return statsView(result)
}

func (Service) DatabaseStats(baseURL, username, password, token, database string) (map[string]any, error) {
	result, err := callClient(baseURL, username, password, token, func(c *etsdb.Client) (*etsdb.DatabaseStats, error) {
		return c.GetDatabaseStats(context.Background(), database)
	})
	if err != nil {
		return nil, err
	}
	return statsView(result)
}

// Keep the frontend's JSON-shaped statistics contract and exact JSON numbers.
func statsView(value any) (map[string]any, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var result map[string]any
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	err = decoder.Decode(&result)
	return result, err
}

func callClient[T any](baseURL, username, password, token string, call func(*etsdb.Client) (T, error)) (T, error) {
	var zero T
	client, err := studioClient(baseURL, username, password, token, httpClient)
	if err != nil {
		return zero, err
	}
	result, err := call(client)
	if err != nil {
		return zero, clientError(err)
	}
	return result, nil
}

func studioClient(baseURL, username, password, token string, transport *http.Client) (*etsdb.Client, error) {
	baseURL = strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(baseURL), "/"), apiPrefix)
	if baseURL == "" {
		return nil, fmt.Errorf("请先填写 ETSDB 服务地址")
	}
	parsed, err := url.Parse(baseURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("服务地址须以 http:// 或 https:// 开头")
	}
	client, err := etsdb.NewClient(etsdb.Config{
		BaseURL: baseURL, Username: username, Password: password, BearerToken: token, HTTPClient: transport,
	})
	if err != nil {
		return nil, fmt.Errorf("ETSDB 连接配置无效：%w", err)
	}
	return client, nil
}

func clientError(err error) error {
	var apiError *etsdb.APIError
	if errors.As(err, &apiError) {
		return fmt.Errorf("ETSDB API 请求失败（HTTP %d）：%w", apiError.StatusCode, err)
	}
	return fmt.Errorf("ETSDB 请求失败：%w", err)
}

func main() {
	mygo.Bind(Service{})
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:           "ETSDB Studio",
			Width:           1280,
			Height:          760,
			MinWidth:        1000,
			MinHeight:       620,
			BackgroundColor: "#f8fafc",
			TitleBarStyle:   mygo.TitleBarHidden,
			TitleBarHeight:  38,
			StateKey:        "main",
			URL:             "/",
		})
	})
	if err := mygo.App.Run(); err != nil {
		panic(err)
	}
}
