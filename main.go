package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/egoist/mygo"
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
	var result Health
	err := request(baseURL, username, password, token, http.MethodGet, "/health", nil, &result)
	return result, err
}

func (Service) Databases(baseURL, username, password, token string) ([]Database, error) {
	var result struct {
		Databases []Database `json:"databases"`
	}
	if err := request(baseURL, username, password, token, http.MethodGet, "/databases", nil, &result); err != nil {
		return nil, err
	}
	return result.Databases, nil
}

func (Service) CreateDatabase(baseURL, username, password, token, name, precision, timezone, retention, compressionWindow string) (Database, error) {
	body, err := json.Marshal(map[string]string{
		"name":               name,
		"precision":          precision,
		"timezone":           timezone,
		"retention":          retention,
		"compression_window": compressionWindow,
	})
	if err != nil {
		return Database{}, err
	}
	var result Database
	err = request(baseURL, username, password, token, http.MethodPost, "/databases", bytes.NewReader(body), &result)
	return result, err
}

func (Service) Stats(baseURL, username, password, token string) (map[string]any, error) {
	var result map[string]any
	err := request(baseURL, username, password, token, http.MethodGet, "/stats", nil, &result)
	return result, err
}

func (Service) DatabaseStats(baseURL, username, password, token, database string) (map[string]any, error) {
	var result map[string]any
	err := request(baseURL, username, password, token, http.MethodGet, "/databases/"+apiPathSegment(database)+"/stats", nil, &result)
	return result, err
}

func request(baseURL, username, password, token, method, path string, body io.Reader, target any) error {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	baseURL = strings.TrimSuffix(baseURL, apiPrefix)
	if baseURL == "" {
		return fmt.Errorf("请先填写 ETSDB 服务地址")
	}
	parsed, err := url.Parse(baseURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("服务地址须以 http:// 或 https:// 开头")
	}
	endpoint := baseURL + apiPrefix + path
	req, err := http.NewRequest(method, endpoint, body)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	} else if username != "" || password != "" {
		req.SetBasicAuth(username, password)
	}
	response, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("无法连接 ETSDB 服务：%w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		message := response.Status
		var apiError struct {
			Error json.RawMessage `json:"error"`
		}
		if decodeErr := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&apiError); decodeErr == nil && len(apiError.Error) > 0 {
			var text string
			if json.Unmarshal(apiError.Error, &text) == nil && text != "" {
				message = text
			} else {
				var detail struct {
					Message string `json:"message"`
					Code    string `json:"code"`
				}
				if json.Unmarshal(apiError.Error, &detail) == nil {
					if detail.Message != "" {
						message = detail.Message
					} else if detail.Code != "" {
						message = detail.Code
					}
				}
			}
		}
		return fmt.Errorf("ETSDB API 请求失败（HTTP %d）：%s", response.StatusCode, message)
	}
	if target == nil || response.StatusCode == http.StatusNoContent {
		return nil
	}
	decoder := json.NewDecoder(response.Body)
	decoder.UseNumber()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("无法解析 ETSDB 响应：%w", err)
	}
	return nil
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
