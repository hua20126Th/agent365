package knowledge

import (
	"time"

	"gorm.io/gorm"
)

type KnowledgeDocument struct {
	ID              uint64         `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID        uint64         `gorm:"not null;index" json:"tenant_id"`
	KnowledgeBaseID uint64         `gorm:"not null;index" json:"knowledge_base_id"`
	Filename        string         `gorm:"size:255;not null" json:"filename"`
	FileType        string         `gorm:"size:32;not null" json:"file_type"`
	FileSize        int64          `gorm:"not null" json:"file_size"`
	FileURL         string         `gorm:"size:1024;not null" json:"-"`
	FileHash        string         `gorm:"size:64;not null" json:"file_hash"`
	Status          int8           `gorm:"not null;default:0" json:"status"`
	ErrorMessage    string         `gorm:"type:text" json:"error_message"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	DeletedAt       gorm.DeletedAt `gorm:"index" json:"-"`
}

func (KnowledgeDocument) TableName() string {
	return "knowledge_documents"
}
