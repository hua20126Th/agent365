package modelcenter

import (
	"context"
	"errors"
	"strings"
)

type ChatInput struct {
	ModelID     uint64        `json:"model_id"`
	Messages    []ChatMessage `json:"messages"`
	Temperature *float64      `json:"temperature"`
	MaxTokens   uint32        `json:"max_tokens"`
}

type ChatOutput struct {
	ID               string `json:"id"`
	Model            string `json:"model"`
	Content          string `json:"content"`
	PromptTokens     int    `json:"prompt_tokens"`
	CompletionTokens int    `json:"completion_tokens"`
	TotalTokens      int    `json:"total_tokens"`
}

type ChatService struct {
	service *Service
	client  *OpenAIClient
}

func NewChatService(service *Service) *ChatService {
	return &ChatService{
		service: service,
		client:  NewOpenAIClient(),
	}
}

func validateChatInput(input ChatInput) error {
	if input.ModelID == 0 || len(input.Messages) == 0 {
		return ErrInvalidInput
	}

	if input.Temperature != nil &&
		(*input.Temperature < 0 || *input.Temperature > 2) {
		return ErrInvalidInput
	}

	for _, message := range input.Messages {
		if message.Role != "system" &&
			message.Role != "user" &&
			message.Role != "assistant" {
			return ErrInvalidInput
		}

		if strings.TrimSpace(message.Content) == "" {
			return ErrInvalidInput
		}
	}

	return nil
}

func (s *ChatService) prepare(
	ctx context.Context,
	tenantID uint64,
	input ChatInput,
) (*Model, *ProviderConfig, string, error) {
	if tenantID == 0 {
		return nil, nil, "", ErrInvalidInput
	}

	if err := validateChatInput(input); err != nil {
		return nil, nil, "", err
	}

	model, err := s.service.repo.GetModel(
		ctx,
		tenantID,
		input.ModelID,
	)
	if err != nil {
		return nil, nil, "", err
	}

	if model.Status != StatusEnabled || model.ModelType != ModelTypeChat {
		return nil, nil, "", ErrInvalidInput
	}

	apiKey, provider, err := s.service.GetDecryptedProviderKey(
		ctx,
		tenantID,
		model.ProviderID,
	)
	if err != nil {
		return nil, nil, "", err
	}

	return model, provider, apiKey, nil
}

func (s *ChatService) Complete(
	ctx context.Context,
	tenantID uint64,
	input ChatInput,
) (*ChatOutput, error) {
	model, provider, apiKey, err := s.prepare(ctx, tenantID, input)
	if err != nil {
		return nil, err
	}

	request := ChatCompletionRequest{
		Model:       model.ModelCode,
		Messages:    input.Messages,
		Temperature: input.Temperature,
		MaxTokens:   input.MaxTokens,
	}

	result, err := s.client.Complete(
		ctx,
		provider.BaseURL,
		apiKey,
		request,
	)
	if err != nil {
		return nil, err
	}

	if len(result.Choices) == 0 {
		return nil, errors.New("模型未返回有效内容")
	}

	return &ChatOutput{
		ID:               result.ID,
		Model:            result.Model,
		Content:          result.Choices[0].Message.Content,
		PromptTokens:     result.Usage.PromptTokens,
		CompletionTokens: result.Usage.CompletionTokens,
		TotalTokens:      result.Usage.TotalTokens,
	}, nil
}

// Stream 保留旧接口。
func (s *ChatService) Stream(
	ctx context.Context,
	tenantID uint64,
	input ChatInput,
	onContent func(string) error,
) error {
	return s.StreamWithUsage(
		ctx,
		tenantID,
		input,
		onContent,
		nil,
	)
}

// StreamWithUsage 支持接收模型供应商的真实 Token 使用量。
func (s *ChatService) StreamWithUsage(
	ctx context.Context,
	tenantID uint64,
	input ChatInput,
	onContent func(string) error,
	onUsage func(ChatUsage) error,
) error {
	model, provider, apiKey, err := s.prepare(ctx, tenantID, input)
	if err != nil {
		return err
	}

	if !model.SupportsStream {
		return ErrInvalidInput
	}

	return s.client.StreamWithUsage(
		ctx,
		provider.BaseURL,
		apiKey,
		ChatCompletionRequest{
			Model:       model.ModelCode,
			Messages:    input.Messages,
			Temperature: input.Temperature,
			MaxTokens:   input.MaxTokens,
		},
		onContent,
		onUsage,
	)
}
