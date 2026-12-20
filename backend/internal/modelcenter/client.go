package modelcenter

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

var (
	ErrUpstreamAuth      = errors.New("模型供应商鉴权失败")
	ErrUpstreamRateLimit = errors.New("模型供应商请求频率超限")
	ErrUpstreamFailed    = errors.New("模型供应商调用失败")
)

type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ChatUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type ChatStreamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

type ChatCompletionRequest struct {
	Model         string             `json:"model"`
	Messages      []ChatMessage      `json:"messages"`
	Temperature   *float64           `json:"temperature,omitempty"`
	MaxTokens     uint32             `json:"max_tokens,omitempty"`
	Stream        bool               `json:"stream,omitempty"`
	StreamOptions *ChatStreamOptions `json:"stream_options,omitempty"`
}

type ChatCompletionResponse struct {
	ID      string `json:"id"`
	Model   string `json:"model"`
	Choices []struct {
		Index   int `json:"index"`
		Message struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage ChatUsage `json:"usage"`
}

type OpenAIClient struct {
	httpClient *http.Client
}

func NewOpenAIClient() *OpenAIClient {
	return &OpenAIClient{
		httpClient: &http.Client{
			Timeout: 120 * time.Second,
		},
	}
}

func chatCompletionURL(baseURL string) (string, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return "", errors.New("模型供应商 base_url 为空")
	}

	if strings.HasSuffix(baseURL, "/chat/completions") {
		return baseURL, nil
	}

	return baseURL + "/chat/completions", nil
}

func (cl *OpenAIClient) newRequest(
	ctx context.Context,
	baseURL string,
	apiKey string,
	input ChatCompletionRequest,
) (*http.Request, error) {
	endpoint, err := chatCompletionURL(baseURL)
	if err != nil {
		return nil, err
	}

	body, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		endpoint,
		bytes.NewReader(body),
	)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Accept", "application/json")

	if input.Stream {
		req.Header.Set("Accept", "text/event-stream")
	}

	return req, nil
}

func checkUpstreamStatus(status int) error {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return ErrUpstreamAuth
	case http.StatusTooManyRequests:
		return ErrUpstreamRateLimit
	}

	if status < 200 || status >= 300 {
		return ErrUpstreamFailed
	}

	return nil
}

func (cl *OpenAIClient) Complete(
	ctx context.Context,
	baseURL string,
	apiKey string,
	input ChatCompletionRequest,
) (*ChatCompletionResponse, error) {
	input.Stream = false
	input.StreamOptions = nil

	req, err := cl.newRequest(ctx, baseURL, apiKey, input)
	if err != nil {
		return nil, err
	}

	resp, err := cl.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求模型供应商失败: %w", err)
	}
	defer resp.Body.Close()

	if err := checkUpstreamStatus(resp.StatusCode); err != nil {
		return nil, err
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 5<<20))
	if err != nil {
		return nil, err
	}

	var result ChatCompletionResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, ErrUpstreamFailed
	}

	if len(result.Choices) == 0 {
		return nil, ErrUpstreamFailed
	}

	return &result, nil
}

// Stream 保留旧接口，兼容已有调用。
func (cl *OpenAIClient) Stream(
	ctx context.Context,
	baseURL string,
	apiKey string,
	input ChatCompletionRequest,
	onContent func(string) error,
) error {
	return cl.StreamWithUsage(
		ctx,
		baseURL,
		apiKey,
		input,
		onContent,
		nil,
	)
}

// StreamWithUsage 同时接收文本增量和供应商返回的 Token 用量。
// 如果供应商不返回 usage，不会自行估算。
func (cl *OpenAIClient) StreamWithUsage(
	ctx context.Context,
	baseURL string,
	apiKey string,
	input ChatCompletionRequest,
	onContent func(string) error,
	onUsage func(ChatUsage) error,
) error {
	input.Stream = true
	input.StreamOptions = &ChatStreamOptions{
		IncludeUsage: true,
	}

	req, err := cl.newRequest(ctx, baseURL, apiKey, input)
	if err != nil {
		return err
	}

	resp, err := cl.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("请求模型供应商失败: %w", err)
	}
	defer resp.Body.Close()

	if err := checkUpstreamStatus(resp.StatusCode); err != nil {
		return err
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 4096), 4<<20)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		if line == "" || !strings.HasPrefix(line, "data:") {
			continue
		}

		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			return nil
		}

		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
			Usage *ChatUsage `json:"usage"`
		}

		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return ErrUpstreamFailed
		}

		for _, choice := range chunk.Choices {
			if choice.Delta.Content == "" {
				continue
			}

			if onContent != nil {
				if err := onContent(choice.Delta.Content); err != nil {
					return err
				}
			}
		}

		if chunk.Usage != nil && onUsage != nil {
			if chunk.Usage.PromptTokens < 0 ||
				chunk.Usage.CompletionTokens < 0 ||
				chunk.Usage.TotalTokens < 0 {
				return ErrUpstreamFailed
			}

			if err := onUsage(*chunk.Usage); err != nil {
				return err
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return err
	}

	return nil
}
