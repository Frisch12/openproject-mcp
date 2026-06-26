package openproject

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// apiPrefix is the OpenProject REST API v3 root, appended to the instance host.
const apiPrefix = "/api/v3"

// Client is a thin HTTP client for a single OpenProject instance.
type Client struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

// NewClient builds a Client from an instance config.
func NewClient(cfg InstanceConfig) *Client {
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: cfg.Insecure,
		},
	}
	return &Client{
		baseURL: strings.TrimRight(cfg.Host, "/"),
		apiKey:  cfg.APIKey,
		http: &http.Client{
			Transport: transport,
			Timeout:   30 * time.Second,
		},
	}
}

func (c *Client) BaseURL() string { return c.baseURL }

// do performs a request against the API v3 root. path is relative to /api/v3,
// e.g. "/projects" or "/work_packages/42".
func (c *Client) do(method, path string, body io.Reader, headers map[string]string) ([]byte, int, error) {
	fullURL := c.baseURL + apiPrefix + path
	req, err := http.NewRequest(method, fullURL, body)
	if err != nil {
		return nil, 0, fmt.Errorf("create request: %w", err)
	}
	// OpenProject API key auth: username "apikey", password = the token.
	req.SetBasicAuth("apikey", c.apiKey)
	req.Header.Set("Accept", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("request %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("read response: %w", err)
	}
	return data, resp.StatusCode, nil
}

// DoJSON sends an optional JSON body and returns the raw response bytes.
func (c *Client) DoJSON(method, path string, body any) ([]byte, int, error) {
	headers := map[string]string{}
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, 0, fmt.Errorf("marshal body: %w", err)
		}
		reader = bytes.NewReader(data)
		headers["Content-Type"] = "application/json"
	}
	return c.do(method, path, reader, headers)
}

// DoRaw sends raw bytes with custom headers (used for PATCH with explicit body).
func (c *Client) DoRaw(method, path string, body []byte, headers map[string]string) ([]byte, int, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	return c.do(method, path, reader, headers)
}

// Filter models a single OpenProject filter clause:
// {"<name>": {"operator": "<op>", "values": ["<v>", ...]}}
type Filter struct {
	Name     string
	Operator string
	Values   []string
}

// EncodeFilters renders filters as the JSON array expected by the `filters`
// query parameter. Returns "" for an empty filter set.
func EncodeFilters(filters []Filter) (string, error) {
	if len(filters) == 0 {
		return "", nil
	}
	arr := make([]map[string]any, 0, len(filters))
	for _, f := range filters {
		arr = append(arr, map[string]any{
			f.Name: map[string]any{
				"operator": f.Operator,
				"values":   f.Values,
			},
		})
	}
	data, err := json.Marshal(arr)
	if err != nil {
		return "", fmt.Errorf("encode filters: %w", err)
	}
	return string(data), nil
}

// CollectionQuery assembles a query string for a HAL collection endpoint from
// filters and pagination/sort parameters. extra values with empty strings are
// skipped. The returned string starts with "?" when non-empty.
func CollectionQuery(filters []Filter, extra map[string]string) (string, error) {
	vals := url.Values{}
	if len(filters) > 0 {
		encoded, err := EncodeFilters(filters)
		if err != nil {
			return "", err
		}
		vals.Set("filters", encoded)
	}
	for k, v := range extra {
		if v != "" {
			vals.Set(k, v)
		}
	}
	if len(vals) == 0 {
		return "", nil
	}
	return "?" + vals.Encode(), nil
}

// Collection is the HAL envelope for list endpoints.
type Collection struct {
	Total    int `json:"total"`
	Count    int `json:"count"`
	PageSize int `json:"pageSize"`
	Offset   int `json:"offset"`
	Embedded struct {
		Elements []json.RawMessage `json:"elements"`
	} `json:"_embedded"`
}

// UnwrapCollection parses a HAL collection response into its elements and total.
func UnwrapCollection(data []byte) ([]json.RawMessage, int, error) {
	var col Collection
	if err := json.Unmarshal(data, &col); err != nil {
		return nil, 0, fmt.Errorf("parse collection: %w", err)
	}
	return col.Embedded.Elements, col.Total, nil
}
