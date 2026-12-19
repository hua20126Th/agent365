package knowledge

import (
	"context"
	"fmt"
	"strings"

	"agent-365/backend/internal/qdrant"
)

// RetrievalEmbeddingFunc 通过模型中心生成查询向量。
type RetrievalEmbeddingFunc func(
	ctx context.Context,
	tenantID uint64,
	modelID uint64,
	texts []string,
) ([][]float64, error)

// VectorSearcher Qdrant 检索接口。
type VectorSearcher interface {
	Search(
		ctx context.Context,
		req qdrant.SearchRequest,
	) ([]qdrant.ScoredPoint, error)
}

// RetrievalRequest 检索请求。
type RetrievalRequest struct {
	ModelID        uint64   `json:"model_id"`
	Query          string   `json:"query"`
	TopK           uint64   `json:"top_k"`
	ScoreThreshold *float64 `json:"score_threshold"`
}

// RetrievalItem 检索结果。
type RetrievalItem struct {
	Chunk DocumentChunk `json:"chunk"`
	Score float64       `json:"score"`
}

// RetrievalResponse 检索响应。
type RetrievalResponse struct {
	Query string          `json:"query"`
	Total int             `json:"total"`
	Items []RetrievalItem `json:"items"`
}

// RetrievalService 向量检索服务。
type RetrievalService struct {
	chunks  *ChunkRepository
	vectors VectorSearcher
	embed   RetrievalEmbeddingFunc
}

// NewRetrievalService 创建检索服务。
func NewRetrievalService(
	chunks *ChunkRepository,
	vectors VectorSearcher,
	embed RetrievalEmbeddingFunc,
) *RetrievalService {
	return &RetrievalService{
		chunks:  chunks,
		vectors: vectors,
		embed:   embed,
	}
}

// Retrieve 执行知识库向量检索。
func (s *RetrievalService) Retrieve(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	req RetrievalRequest,
) (*RetrievalResponse, error) {

	// 1. 参数校验
	if tenantID == 0 || kbID == 0 {
		return nil, fmt.Errorf("invalid tenant or knowledge base")
	}

	if strings.TrimSpace(req.Query) == "" {
		return nil, fmt.Errorf("query cannot be empty")
	}

	if s.embed == nil || s.vectors == nil || s.chunks == nil {
		return nil, fmt.Errorf("retrieval service is not initialized")
	}

	topK := req.TopK
	if topK == 0 {
		topK = 5
	}

	if topK > 100 {
		return nil, fmt.Errorf("top_k cannot exceed 100")
	}

	// 2. BGE-M3 生成查询向量
	embeddings, err := s.embed(
		ctx,
		tenantID,
		req.ModelID,
		[]string{req.Query},
	)
	if err != nil {
		return nil, fmt.Errorf("generate query embedding: %w", err)
	}

	if len(embeddings) != 1 {
		return nil, fmt.Errorf("invalid embedding response")
	}

	queryVector := embeddings[0]

	// 3. 构造租户和知识库过滤条件
	filter, err := qdrant.KnowledgeBaseFilter(tenantID, kbID)
	if err != nil {
		return nil, fmt.Errorf("build knowledge base filter: %w", err)
	}

	// 4. Qdrant Top K 检索
	points, err := s.vectors.Search(
		ctx,
		qdrant.SearchRequest{
			Vector:         queryVector,
			Limit:          topK,
			Filter:         filter,
			ScoreThreshold: req.ScoreThreshold,
			WithPayload:    true,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("qdrant search failed: %w", err)
	}

	response := &RetrievalResponse{
		Query: req.Query,
		Items: make([]RetrievalItem, 0),
	}

	if len(points) == 0 {
		return response, nil
	}

	// 5. 提取 Qdrant 返回的 Chunk ID
	ids := make([]uint64, 0, len(points))

	for _, point := range points {
		id, err := point.PointID()
		if err != nil {
			return nil, fmt.Errorf("parse qdrant point ID: %w", err)
		}

		ids = append(ids, id)
	}

	// 6. MySQL 批量查询 Chunk 原文
	chunks, err := s.chunks.GetByIDs(
		ctx,
		tenantID,
		kbID,
		ids,
	)
	if err != nil {
		return nil, fmt.Errorf("query mysql chunks: %w", err)
	}

	// 7. 建立 Chunk ID 映射
	chunkMap := make(map[uint64]DocumentChunk, len(chunks))

	for _, chunk := range chunks {
		chunkMap[chunk.ID] = chunk
	}

	// 8. 按 Qdrant 相似度排序返回
	for _, point := range points {
		id, err := point.PointID()
		if err != nil {
			return nil, err
		}

		chunk, exists := chunkMap[id]
		if !exists {
			continue
		}

		response.Items = append(
			response.Items,
			RetrievalItem{
				Chunk: chunk,
				Score: point.Score,
			},
		)
	}

	response.Total = len(response.Items)

	return response, nil
}
