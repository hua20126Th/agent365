package modelcenter

import (
	"context"
	"strings"
	"time"

	bgeclient "agent-365/backend/internal/modelcenter/embedding"
	"agent-365/backend/internal/modelcenter/provider"
)

type EmbeddingInput struct {
	// 不传 ModelID 时，使用当前租户默认的 Embedding 模型。
	ModelID uint64   `json:"model_id"`
	Input   []string `json:"input"`
}

type EmbeddingRuntimeService struct {
	service *Service
}

func NewEmbeddingRuntimeService(service *Service) *EmbeddingRuntimeService {
	return &EmbeddingRuntimeService{
		service: service,
	}
}

func validateEmbeddingInput(input EmbeddingInput) error {
	if len(input.Input) == 0 || len(input.Input) > 64 {
		return ErrInvalidInput
	}

	for _, item := range input.Input {
		if strings.TrimSpace(item) == "" {
			return ErrInvalidInput
		}
	}

	return nil
}

func (s *EmbeddingRuntimeService) Embed(
	ctx context.Context,
	tenantID uint64,
	input EmbeddingInput,
) (*provider.EmbeddingResponse, error) {
	if tenantID == 0 {
		return nil, ErrInvalidInput
	}

	if err := validateEmbeddingInput(input); err != nil {
		return nil, err
	}

	var (
		model *Model
		err   error
	)

	// 指定模型 ID，或者使用租户默认 Embedding 模型。
	if input.ModelID > 0 {
		model, err = s.service.repo.GetModel(
			ctx,
			tenantID,
			input.ModelID,
		)
	} else {
		model, err = s.service.GetDefaultModel(
			ctx,
			tenantID,
			ModelTypeEmbedding,
		)
	}

	if err != nil {
		return nil, err
	}

	if model.Status != StatusEnabled ||
		model.ModelType != ModelTypeEmbedding {
		return nil, ErrInvalidInput
	}

	// 获取当前租户模型供应商的 API Key。
	apiKey, providerConfig, err :=
		s.service.GetDecryptedProviderKey(
			ctx,
			tenantID,
			model.ProviderID,
		)
	if err != nil {
		return nil, err
	}

	// BGE-M3 是通过独立 FastAPI 服务提供 Embedding 能力。
	client, err := bgeclient.NewBGEClient(
		bgeclient.BGEConfig{
			BaseURL: providerConfig.BaseURL,
			APIKey:  apiKey,
			Timeout: 180 * time.Second,
		},
	)
	if err != nil {
		return nil, err
	}

	result, err := client.Embed(
		ctx,
		&provider.EmbeddingRequest{
			Model: model.ModelCode,
			Input: input.Input,
		},
	)
	if err != nil {
		return nil, err
	}

	return result, nil
}
