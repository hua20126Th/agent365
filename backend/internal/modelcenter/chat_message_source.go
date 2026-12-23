package modelcenter

import (
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ChatMessageSource RAG 消息来源快照。
// 保存 assistant 消息生成时实际使用的检索内容。
type ChatMessageSource struct {
	ID              uint64    `gorm:"primaryKey" json:"id"`
	TenantID        uint64    `gorm:"not null" json:"tenant_id"`
	MessageID       uint64    `gorm:"not null" json:"message_id"`
	KnowledgeBaseID uint64    `gorm:"not null" json:"knowledge_base_id"`
	DocumentID      uint64    `gorm:"not null" json:"document_id"`
	ChunkID         uint64    `gorm:"not null" json:"chunk_id"`
	ChunkIndex      uint32    `gorm:"not null" json:"chunk_index"`
	Score           float64   `gorm:"not null;default:0" json:"score"`
	Content         string    `gorm:"type:longtext;not null" json:"content"`
	CreatedAt       time.Time `json:"created_at"`
}

func (ChatMessageSource) TableName() string {
	return "ai_chat_message_sources"
}

// ChatMessageSourceInput 保存消息时使用的来源输入。
// 不包含 ID 和 CreatedAt，由数据库生成。
type ChatMessageSourceInput struct {
	KnowledgeBaseID uint64
	DocumentID      uint64
	ChunkID         uint64
	ChunkIndex      uint32
	Score           float64
	Content         string
}

// ChatMessageSources 批量查询消息来源。
// 所有查询都必须带 tenant_id。
func (r *ChatHistoryRepository) ChatMessageSources(
	ctx *gin.Context,
	tenantID uint64,
	messageIDs []uint64,
) ([]ChatMessageSource, error) {
	var items []ChatMessageSource

	if tenantID == 0 || len(messageIDs) == 0 {
		return items, nil
	}

	err := r.db.WithContext(ctx.Request.Context()).
		Where("tenant_id = ? AND message_id IN ?", tenantID, messageIDs).
		Order("message_id ASC, id ASC").
		Find(&items).Error

	return items, err
}

// DeleteChatMessageSources 删除指定 assistant 消息的历史来源。
// 调用方应在已有事务中执行。
func DeleteChatMessageSources(
	tx *gorm.DB,
	tenantID uint64,
	messageID uint64,
) error {
	if tenantID == 0 || messageID == 0 {
		return nil
	}

	return tx.Where(
		"tenant_id = ? AND message_id = ?",
		tenantID,
		messageID,
	).Delete(&ChatMessageSource{}).Error
}
