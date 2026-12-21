package knowledge

import "time"

const (
	CleanupTaskTypeDeleteDocument = "delete_document"

	CleanupTaskStatusPending    int8 = 0
	CleanupTaskStatusProcessing int8 = 1
	CleanupTaskStatusCompleted  int8 = 2
	CleanupTaskStatusFailed     int8 = 3
)

type KnowledgeCleanupTask struct {
	ID uint64 `gorm:"primaryKey;autoIncrement" json:"id"`

	TenantID        uint64 `gorm:"not null" json:"tenant_id"`
	KnowledgeBaseID uint64 `gorm:"not null" json:"knowledge_base_id"`
	DocumentID      uint64 `gorm:"not null" json:"document_id"`

	TaskType string `gorm:"size:32;not null;default:delete_document" json:"task_type"`
	Status   int8   `gorm:"not null;default:0" json:"status"`

	FileURL string `gorm:"size:1024;not null;default:''" json:"file_url"`

	RetryCount   uint32 `gorm:"not null;default:0" json:"retry_count"`
	ErrorMessage string `gorm:"type:text" json:"error_message"`

	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	ProcessedAt *time.Time `json:"processed_at"`
}

func (KnowledgeCleanupTask) TableName() string {
	return "knowledge_cleanup_tasks"
}

type KnowledgeCleanupTaskChunk struct {
	ID uint64 `gorm:"primaryKey;autoIncrement" json:"id"`

	TaskID  uint64 `gorm:"not null" json:"task_id"`
	ChunkID uint64 `gorm:"not null" json:"chunk_id"`

	CreatedAt time.Time `json:"created_at"`
}

func (KnowledgeCleanupTaskChunk) TableName() string {
	return "knowledge_cleanup_task_chunks"
}
