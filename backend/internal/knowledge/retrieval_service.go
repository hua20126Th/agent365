package knowledge

import (
	"context"
	"fmt"
	"strings"

	"agent-365/backend/internal/qdrant"

	"gorm.io/gorm"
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
// ModelID 不再由客户端传入，而是从知识库配置读取。
type RetrievalRequest struct {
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
	knowledgeBases *Repository
	chunks         *ChunkRepository
	vectors        VectorSearcher
	embed          RetrievalEmbeddingFunc
}

// NewRetrievalService 创建检索服务。
func NewRetrievalService(
	knowledgeBases *Repository,
	chunks *ChunkRepository,
	vectors VectorSearcher,
	embed RetrievalEmbeddingFunc,
) *RetrievalService {
	return &RetrievalService{
		knowledgeBases: knowledgeBases,
		chunks:         chunks,
		vectors:        vectors,
		embed:          embed,
	}
}

// Retrieve 执行知识库向量检索。
func (s *RetrievalService) Retrieve(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	req RetrievalRequest,
) (*RetrievalResponse, error) {

	// 1. 基础参数校验。
	if tenantID == 0 || kbID == 0 {
		return nil, fmt.Errorf("invalid tenant or knowledge base")
	}

	query := strings.TrimSpace(req.Query)
	if query == "" {
		return nil, fmt.Errorf("query cannot be empty")
	}

	if s.knowledgeBases == nil ||
		s.chunks == nil ||
		s.vectors == nil ||
		s.embed == nil {
		return nil, fmt.Errorf("retrieval service is not initialized")
	}

	// 2. 根据当前租户和知识库 ID 查询知识库。
	kb, err := s.knowledgeBases.GetByID(ctx, tenantID, kbID)
	if err != nil {
		return nil, fmt.Errorf("get knowledge base: %w", err)
	}

	// 3. 检查知识库状态。
	if kb.Status != 1 {
		return nil, fmt.Errorf("knowledge base is disabled")
	}

	// 4. 从知识库读取绑定的 Embedding 模型 ID。
	modelID := kb.EmbeddingModelID
	if modelID == 0 {
		return nil, fmt.Errorf("knowledge base embedding model is not configured")
	}

	// 5. 校验 Top K。
	topK := req.TopK
	if topK == 0 {
		topK = 5
	}

	if topK > 100 {
		return nil, fmt.Errorf("top_k cannot exceed 100")
	}

	// 6. 使用知识库绑定的 Embedding 模型生成查询向量。
	embeddings, err := s.embed(
		ctx,
		tenantID,
		modelID,
		[]string{query},
	)
	if err != nil {
		return nil, fmt.Errorf("generate query embedding: %w", err)
	}

	if len(embeddings) != 1 {
		return nil, fmt.Errorf("invalid embedding response")
	}

	queryVector := embeddings[0]

	// 7. 构造租户和知识库过滤条件。
	filter, err := qdrant.KnowledgeBaseFilter(tenantID, kbID)
	if err != nil {
		return nil, fmt.Errorf("build knowledge base filter: %w", err)
	}

	// 8. Qdrant Top K 检索。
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
		Query: query,
		Items: make([]RetrievalItem, 0),
	}

	if len(points) == 0 {
		return response, nil
	}

	// 9. 提取 Qdrant 返回的 Chunk ID。
	ids := make([]uint64, 0, len(points))

	for _, point := range points {
		id, err := point.PointID()
		if err != nil {
			return nil, fmt.Errorf("parse qdrant point ID: %w", err)
		}

		ids = append(ids, id)
	}

	// 10. MySQL 查询当前租户、当前知识库中已完成向量化的 Chunk。
	chunks, err := s.chunks.GetByIDs(
		ctx,
		tenantID,
		kbID,
		ids,
	)
	if err != nil {
		return nil, fmt.Errorf("query mysql chunks: %w", err)
	}

	// 11. 建立 Chunk ID 映射。
	chunkMap := make(map[uint64]DocumentChunk, len(chunks))

	for _, chunk := range chunks {
		chunkMap[chunk.ID] = chunk
	}

	// 12. 按 Qdrant 相似度顺序组装结果。
	for _, point := range points {
		id, err := point.PointID()
		if err != nil {
			return nil, fmt.Errorf("parse qdrant point ID: %w", err)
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

// 保留 gorm 的导入，便于后续需要判断数据库错误类型时使用。
var _ = gorm.ErrRecordNotFound
