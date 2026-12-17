package embedding

import (
	"context"
	"strings"

	"agent-365/backend/internal/modelcenter/provider"
)

const (
	DefaultBatchSize = 64
)

type EmbeddingService struct {
	model     provider.EmbeddingModel
	batchSize int
}

func NewEmbeddingService(
	model provider.EmbeddingModel,
) *EmbeddingService {
	return &EmbeddingService{
		model:     model,
		batchSize: DefaultBatchSize,
	}
}

// Embed 将一批文本转换为向量。
func (s *EmbeddingService) Embed(
	ctx context.Context,
	req *provider.EmbeddingRequest,
) (*provider.EmbeddingResponse, error) {

	if s == nil || s.model == nil ||
		req == nil || len(req.Input) == 0 {
		return nil, provider.ErrInvalidRequest
	}

	if len(req.Input) > s.batchSize {
		return nil, provider.ErrInvalidRequest
	}

	input := make([]string, len(req.Input))

	for i, text := range req.Input {
		text = strings.TrimSpace(text)

		if text == "" {
			return nil, provider.ErrInvalidRequest
		}

		input[i] = text
	}

	result, err := s.model.Embed(ctx, &provider.EmbeddingRequest{
		Model: req.Model,
		Input: input,
	})
	if err != nil {
		return nil, err
	}

	if result == nil ||
		result.Dimension <= 0 ||
		len(result.Vectors) != len(input) {
		return nil, provider.ErrDimensionMismatch
	}

	for _, vector := range result.Vectors {
		if len(vector) != result.Dimension {
			return nil, provider.ErrDimensionMismatch
		}
	}

	return result, nil
}

// EmbedOne 单条文本向量化。
func (s *EmbeddingService) EmbedOne(
	ctx context.Context,
	model string,
	text string,
) ([]float64, error) {

	result, err := s.Embed(ctx, &provider.EmbeddingRequest{
		Model: model,
		Input: []string{text},
	})
	if err != nil {
		return nil, err
	}

	return result.Vectors[0], nil
}
