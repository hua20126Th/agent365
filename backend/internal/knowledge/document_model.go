package knowledge

import (
	"time"

	"gorm.io/gorm"
)

const (
	DocumentStatusPending    int8 = 0
	DocumentStatusProcessing int8 = 1
	DocumentStatusCompleted  int8 = 2
	DocumentStatusFailed     int8 = 3
)

const (
	DocumentDeletionStatusNormal        int8 = 0
	DocumentDeletionStatusDeleting      int8 = 1
	DocumentDeletionStatusCleanupFailed int8 = 2
	DocumentDeletionStatusDeleted       int8 = 3
)

const (
	DocumentOperationIdle        int8 = 0
	DocumentOperationParsing     int8 = 1
	DocumentOperationVectorizing int8 = 2
)

type KnowledgeDocument struct {
	ID              uint64 `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID        uint64 `gorm:"not null" json:"tenant_id"`
	KnowledgeBaseID uint64 `gorm:"not null" json:"knowledge_base_id"`

	Filename string `gorm:"size:255;not null" json:"filename"`
	FileType string `gorm:"size:32;not null" json:"file_type"`
	FileSize uint64 `gorm:"not null;default:0" json:"file_size"`
	FileURL  string `gorm:"size:1024;not null" json:"file_url"`
	FileHash string `gorm:"size:64;not null;default:''" json:"file_hash"`

	OperationStatus     int8       `gorm:"not null;default:0" json:"operation_status"`
	OperationToken      string     `gorm:"size:64;not null;default:''" json:"-"`
	OperationLeaseUntil *time.Time `json:"operation_lease_until"`

	Status         int8   `gorm:"not null;default:0" json:"status"`
	DeletionStatus int8   `gorm:"not null;default:0" json:"deletion_status"`
	ErrorMessage   string `gorm:"type:text" json:"error_message"`

	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

func (KnowledgeDocument) TableName() string {
	return "knowledge_documents"
}
