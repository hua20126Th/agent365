package server

import (
	"context"
	"fmt"

	"agent-365/backend/internal/knowledge"
	"agent-365/backend/internal/modelcenter"
)

// NewRetrievalEmbeddingAdapter 将 ModelCenter 的 Embedding Runtime
// 适配为 Knowledge 模块需要的向量生成函数。
func NewRetrievalEmbeddingAdapter(
	runtime *modelcenter.EmbeddingRuntimeService,
) knowledge.RetrievalEmbeddingFunc {
	return func(
		ctx context.Context,
		tenantID uint64,
		modelID uint64,
		texts []string,
	) ([][]float64, error) {
		if runtime == nil {
			return nil, fmt.Errorf("embedding runtime is nil")
		}

		result, err := runtime.Embed(
			ctx,
			tenantID,
			modelcenter.EmbeddingInput{
				ModelID: modelID,
				Input:   texts,
			},
		)
		if err != nil {
			return nil, fmt.Errorf("generate embeddings: %w", err)
		}

		if result == nil {
			return nil, fmt.Errorf("embedding response is nil")
		}

		if len(result.Vectors) != len(texts) {
			return nil, fmt.Errorf(
				"embedding vector count mismatch: expected %d, got %d",
				len(texts),
				len(result.Vectors),
			)
		}

		if result.Dimension != 1024 {
			return nil, fmt.Errorf(
				"embedding dimension mismatch: expected 1024, got %d",
				result.Dimension,
			)
		}

		for i, vector := range result.Vectors {
			if len(vector) != result.Dimension {
				return nil, fmt.Errorf(
					"embedding vector %d dimension mismatch",
					i,
				)
			}
		}

		return result.Vectors, nil
	}
}
