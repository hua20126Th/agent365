package knowledge

import "time"

const (
	ChunkStatusPending    int8 = 0
	ChunkStatusProcessing int8 = 1
	ChunkStatusCompleted  int8 = 2
	ChunkStatusFailed     int8 = 3
)

type DocumentChunk struct {
	ID uint64 `gorm:"primaryKey;autoIncrement" json:"id"`

	TenantID        uint64 `gorm:"not null;uniqueIndex:uk_document_chunk" json:"tenant_id"`
	KnowledgeBaseID uint64 `gorm:"not null;index:idx_tenant_kb" json:"knowledge_base_id"`
	DocumentID      uint64 `gorm:"not null;uniqueIndex:uk_document_chunk" json:"document_id"`

	ChunkIndex uint32 `gorm:"not null;uniqueIndex:uk_document_chunk" json:"chunk_index"`

	Content     string `gorm:"type:mediumtext;not null" json:"content"`
	CharCount   uint32 `gorm:"not null;default:0" json:"char_count"`
	TokenCount  uint32 `gorm:"not null;default:0" json:"token_count"`
	ContentHash string `gorm:"type:char(64);not null;default:''" json:"content_hash"`

	Status int8 `gorm:"not null;default:0;index:idx_chunk_status" json:"status"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (DocumentChunk) TableName() string {
	return "document_chunks"
}
