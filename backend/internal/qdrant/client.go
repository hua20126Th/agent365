
package qdrant

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	DefaultVectorSize = 1024
	DefaultDistance   = "Cosine"
)

type Config struct {
	URL        string
	Collection string
	APIKey     string
	Timeout    time.Duration
	VectorSize int
	Distance   string
}

type Client struct {
	baseURL    string
	collection string
	apiKey     string
	vectorSize int
	distance   string
	httpClient *http.Client
}

type APIError struct {
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("qdrant API error: status=%d, message=%s",
		e.StatusCode, e.Message)
}

type apiResponse struct {
	Status any    `json:"status"`
	Error  string `json:"error"`
	Time   float64 `json:"time"`
}

func NewClient(cfg Config) (*Client, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.URL), "/")
	collection := strings.TrimSpace(cfg.Collection)

	if baseURL == "" {
		return nil, fmt.Errorf("qdrant URL is required")
	}

	u, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid qdrant URL: %w", err)
	}

	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("qdrant URL scheme must be http or https")
	}
	if u.Host == "" {
		return nil, fmt.Errorf("qdrant URL host is required")
	}
	if collection == "" {
		return nil, fmt.Errorf("qdrant collection is required")
	}

	if cfg.Timeout <= 0 {
		cfg.Timeout = 10 * time.Second
	}
	if cfg.VectorSize <= 0 {
		cfg.VectorSize = DefaultVectorSize
	}
	if cfg.Distance == "" {
		cfg.Distance = DefaultDistance
	}

	cfg.Distance = strings.TrimSpace(cfg.Distance)
	switch strings.ToLower(cfg.Distance) {
	case "cosine":
		cfg.Distance = "Cosine"
	case "dot":
		cfg.Distance = "Dot"
	case "euclid":
		cfg.Distance = "Euclid"
	case "manhattan":
		cfg.Distance = "Manhattan"
	default:
		return nil, fmt.Errorf("unsupported qdrant distance: %s", cfg.Distance)
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns = 100
	transport.MaxIdleConnsPerHost = 20
	transport.IdleConnTimeout = 90 * time.Second
	transport.DialContext = (&net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
	}).DialContext

	return &Client{
		baseURL:    baseURL,
		collection: collection,
		apiKey:     cfg.APIKey,
		vectorSize: cfg.VectorSize,
		distance:   cfg.Distance,
		httpClient: &http.Client{
			Timeout:   cfg.Timeout,
			Transport: transport,
		},
	}, nil
}

func (c *Client) Collection() string {
	return c.collection
}

func (c *Client) VectorSize() int {
	return c.vectorSize
}

func (c *Client) Distance() string {
	return c.distance
}

func (c *Client) Health(ctx context.Context) error {
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		c.baseURL+"/healthz",
		nil,
	)
	if err != nil {
		return fmt.Errorf("create qdrant health request: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("connect to qdrant: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return &APIError{
			StatusCode: resp.StatusCode,
			Message:    string(body),
		}
	}

	return nil
}

func (c *Client) request(
	ctx context.Context,
	method string,
	path string,
	body any,
) ([]byte, error) {
	var reader io.Reader

	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("marshal qdrant request: %w", err)
		}
		reader = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		method,
		c.baseURL+path,
		reader,
	)
	if err != nil {
		return nil, fmt.Errorf("create qdrant request: %w", err)
	}

	req.Header.Set("Accept", "application/json")

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.apiKey != "" {
		req.Header.Set("api-key", c.apiKey)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("execute qdrant request: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, fmt.Errorf("read qdrant response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		message := strings.TrimSpace(string(data))

		var apiErr apiResponse
		if json.Unmarshal(data, &apiErr) == nil && apiErr.Error != "" {
			message = apiErr.Error
		}

		return nil, &APIError{
			StatusCode: resp.StatusCode,
			Message:    message,
		}
	}

	return data, nil
}

func (c *Client) collectionPath() string {
	return "/collections/" + url.PathEscape(c.collection)
}
