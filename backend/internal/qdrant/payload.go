
package qdrant

import "fmt"

const (
	PayloadTenantID        = "tenant_id"
	PayloadKnowledgeBaseID = "knowledge_base_id"
	PayloadDocumentID      = "document_id"
	PayloadChunkID         = "chunk_id"
	PayloadChunkIndex      = "chunk_index"
	PayloadContentHash     = "content_hash"
)

type ChunkPayload struct {
	TenantID       uint64 `json:"tenant_id"`
	KnowledgeBaseID uint64 `json:"knowledge_base_id"`
	DocumentID     uint64 `json:"document_id"`
	ChunkID        uint64 `json:"chunk_id"`
	ChunkIndex     uint32 `json:"chunk_index"`
	ContentHash    string `json:"content_hash"`
}

func BuildChunkPayload(
	tenantID uint64,
	knowledgeBaseID uint64,
	documentID uint64,
	chunkID uint64,
	chunkIndex uint32,
	contentHash string,
) (map[string]any, error) {
	if tenantID == 0 {
		return nil, fmt.Errorf("tenant ID is required")
	}
	if knowledgeBaseID == 0 {
		return nil, fmt.Errorf("knowledge base ID is required")
	}
	if documentID == 0 {
		return nil, fmt.Errorf("document ID is required")
	}
	if chunkID == 0 {
		return nil, fmt.Errorf("chunk ID is required")
	}

	return map[string]any{
		PayloadTenantID:        tenantID,
		PayloadKnowledgeBaseID: knowledgeBaseID,
		PayloadDocumentID:      documentID,
		PayloadChunkID:         chunkID,
		PayloadChunkIndex:      chunkIndex,
		PayloadContentHash:     contentHash,
	}, nil
}

// TenantFilter 构建租户隔离过滤条件。
func TenantFilter(tenantID uint64) (map[string]any, error) {
	if tenantID == 0 {
		return nil, fmt.Errorf("tenant ID is required")
	}

	return map[string]any{
		"must": []any{
			map[string]any{
				"key": PayloadTenantID,
				"match": map[string]any{
					"value": tenantID,
				},
			},
		},
	}, nil
}

// KnowledgeBaseFilter 构建租户 + 知识库过滤条件。
func KnowledgeBaseFilter(
	tenantID uint64,
	knowledgeBaseID uint64,
) (map[string]any, error) {
	if tenantID == 0 || knowledgeBaseID == 0 {
		return nil, fmt.Errorf("tenant ID and knowledge base ID are required")
	}

	return map[string]any{
		"must": []any{
			map[string]any{
				"key": PayloadTenantID,
				"match": map[string]any{
					"value": tenantID,
				},
			},
			map[string]any{
				"key": PayloadKnowledgeBaseID,
				"match": map[string]any{
					"value": knowledgeBaseID,
				},
			},
		},
	}, nil
}
