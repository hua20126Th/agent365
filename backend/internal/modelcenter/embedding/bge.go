package embedding

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"agent-365/backend/internal/modelcenter/provider"
)

type BGEConfig struct {
	BaseURL string
	APIKey  string
	Timeout time.Duration
}

type BGEClient struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

type bgeEmbedRequest struct {
	Texts []string `json:"texts"`
}

type bgeEmbedResponse struct {
	Dimension int         `json:"dimension"`
	Vectors   [][]float64 `json:"vectors"`
}

func NewBGEClient(cfg BGEConfig) (*BGEClient, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")

	if baseURL == "" {
		return nil, provider.ErrInvalidRequest
	}

	if cfg.Timeout <= 0 {
		cfg.Timeout = 180 * time.Second
	}

	return &BGEClient{
		baseURL: baseURL,
		apiKey:  cfg.APIKey,
		httpClient: &http.Client{
			Timeout: cfg.Timeout,
		},
	}, nil
}

func (c *BGEClient) Embed(
	ctx context.Context,
	req *provider.EmbeddingRequest,
) (*provider.EmbeddingResponse, error) {

	if req == nil || len(req.Input) == 0 {
		return nil, provider.ErrInvalidRequest
	}

	texts := make([]string, 0, len(req.Input))

	for _, text := range req.Input {
		text = strings.TrimSpace(text)
		if text == "" {
			return nil, provider.ErrInvalidRequest
		}
		texts = append(texts, text)
	}

	endpoint := c.baseURL
	if !strings.HasSuffix(endpoint, "/embed") {
		endpoint += "/embed"
	}

	body, err := json.Marshal(bgeEmbedRequest{
		Texts: texts,
	})
	if err != nil {
		return nil, fmt.Errorf("marshal embedding request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		endpoint,
		bytes.NewReader(body),
	)
	if err != nil {
		return nil, fmt.Errorf("create embedding request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")

	if c.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("call BGE service: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// 限制错误响应读取长度，避免异常响应占用过多内存。
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf(
			"BGE service returned status %d: %s",
			resp.StatusCode,
			string(errBody),
		)
	}

	var result bgeEmbedResponse

	if err := json.NewDecoder(
		io.LimitReader(resp.Body, 32<<20),
	).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode BGE response: %w", err)
	}

	if result.Dimension <= 0 ||
		len(result.Vectors) != len(texts) {
		return nil, provider.ErrDimensionMismatch
	}

	for _, vector := range result.Vectors {
		if len(vector) != result.Dimension {
			return nil, provider.ErrDimensionMismatch
		}
	}

	return &provider.EmbeddingResponse{
		Model:     req.Model,
		Dimension: result.Dimension,
		Vectors:   result.Vectors,
		Usage:     len(texts),
	}, nil
}
