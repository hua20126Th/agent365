package knowledge

import (
	"time"

	"gorm.io/gorm"
)

type KnowledgeBase struct {
	ID               uint64         `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID         uint64         `gorm:"not null;uniqueIndex:uk_tenant_collection" json:"tenant_id"`
	Name             string         `gorm:"size:128;not null" json:"name"`
	Description      string         `gorm:"type:text" json:"description"`
	EmbeddingModel   string         `gorm:"size:128;not null;default:BAAI/bge-m3" json:"embedding_model"`
	VectorCollection string         `gorm:"size:128;not null;uniqueIndex:uk_tenant_collection" json:"vector_collection"`
	ChunkSize        int            `gorm:"not null;default:512" json:"chunk_size"`
	ChunkOverlap     int            `gorm:"not null;default:50" json:"chunk_overlap"`
	Status           int8           `gorm:"not null;default:1" json:"status"`
	CreatedBy        uint64         `gorm:"not null" json:"created_by"`
	CreatedAt        time.Time      `json:"created_at"`
	UpdatedAt        time.Time      `json:"updated_at"`
	DeletedAt        gorm.DeletedAt `gorm:"index" json:"-"`
	EmbeddingModelID uint64         `gorm:"not null;default:0;index:idx_kb_tenant_embedding_model" json:"embedding_model_id"`
}

func (KnowledgeBase) TableName() string {
	return "knowledge_bases"
}
