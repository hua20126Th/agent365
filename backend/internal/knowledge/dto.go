package knowledge

type CreateKnowledgeBaseRequest struct {
	Name             string `json:"name" binding:"required,max=128"`
	Description      string `json:"description"`
	EmbeddingModel   string `json:"embedding_model"`
	EmbeddingModelID uint64 `json:"embedding_model_id" binding:"required"`
	VectorCollection string `json:"vector_collection"`
	ChunkSize        int    `json:"chunk_size"`
	ChunkOverlap     int    `json:"chunk_overlap"`
}

type UpdateKnowledgeBaseRequest struct {
	Name         string `json:"name" binding:"required,max=128"`
	Description  string `json:"description"`
	ChunkSize    int    `json:"chunk_size"`
	ChunkOverlap int    `json:"chunk_overlap"`
}

type UpdateKnowledgeBaseStatusRequest struct {
	Status int8 `json:"status" binding:"oneof=0 1"`
}

type KnowledgeBaseListRequest struct {
	Page     int    `form:"page"`
	PageSize int    `form:"page_size"`
	Keyword  string `form:"keyword"`
	Status   *int8  `form:"status"`
}

type KnowledgeBaseListResponse struct {
	Items    []KnowledgeBase `json:"items"`
	Total    int64           `json:"total"`
	Page     int             `json:"page"`
	PageSize int             `json:"page_size"`
}
