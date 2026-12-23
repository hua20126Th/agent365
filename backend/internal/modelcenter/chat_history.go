package modelcenter

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ChatSession 聊天会话
type ChatSession struct {
	ID                    uint64         `gorm:"primaryKey" json:"id"`
	TenantID              uint64         `gorm:"not null;index" json:"tenant_id"`
	UserID                uint64         `gorm:"not null;index" json:"user_id"`
	Title                 string         `gorm:"size:200;not null" json:"title"`
	ModelID               uint64         `gorm:"not null" json:"model_id"`
	ModelName             string         `gorm:"size:150;not null" json:"model_name"`
	TotalPromptTokens     uint64         `gorm:"not null;default:0" json:"total_prompt_tokens"`
	TotalCompletionTokens uint64         `gorm:"not null;default:0" json:"total_completion_tokens"`
	TotalTokens           uint64         `gorm:"not null;default:0" json:"total_tokens"`
	MessageCount          uint32         `gorm:"not null;default:0" json:"message_count"`
	LastMessageAt         *time.Time     `json:"last_message_at"`
	CreatedAt             time.Time      `json:"created_at"`
	UpdatedAt             time.Time      `json:"updated_at"`
	DeletedAt             gorm.DeletedAt `gorm:"index" json:"-"`
}

func (ChatSession) TableName() string {
	return "ai_chat_sessions"
}

// ChatMessageRecord 聊天消息记录
type ChatMessageRecord struct {
	ID               uint64              `gorm:"primaryKey" json:"id"`
	TenantID         uint64              `gorm:"not null" json:"tenant_id"`
	SessionID        uint64              `gorm:"not null" json:"session_id"`
	SequenceNo       uint32              `gorm:"not null" json:"sequence_no"`
	Role             string              `gorm:"size:20;not null" json:"role"`
	Content          string              `gorm:"type:longtext;not null" json:"content"`
	ModelID          uint64              `gorm:"not null;default:0" json:"model_id"`
	PromptTokens     uint32              `gorm:"not null;default:0" json:"prompt_tokens"`
	CompletionTokens uint32              `gorm:"not null;default:0" json:"completion_tokens"`
	TotalTokens      uint32              `gorm:"not null;default:0" json:"total_tokens"`
	UsageSource      string              `gorm:"size:30;not null;default:unavailable" json:"usage_source"`
	Status           int8                `gorm:"not null;default:1" json:"status"`
	CreatedAt        time.Time           `json:"created_at"`
	Sources          []ChatMessageSource `gorm:"-" json:"sources,omitempty"`
}

func (ChatMessageRecord) TableName() string {
	return "ai_chat_messages"
}

// ChatUsageLog 模型调用 Token 统计记录
type ChatUsageLog struct {
	ID               uint64    `gorm:"primaryKey" json:"id"`
	TenantID         uint64    `gorm:"not null" json:"tenant_id"`
	UserID           uint64    `gorm:"not null" json:"user_id"`
	SessionID        uint64    `gorm:"not null" json:"session_id"`
	MessageID        uint64    `gorm:"not null" json:"message_id"`
	ModelID          uint64    `gorm:"not null" json:"model_id"`
	ModelName        string    `gorm:"size:150;not null" json:"model_name"`
	ProviderID       uint64    `gorm:"not null;default:0" json:"provider_id"`
	ProviderCode     string    `gorm:"size:50;not null" json:"provider_code"`
	PromptTokens     uint32    `gorm:"not null;default:0" json:"prompt_tokens"`
	CompletionTokens uint32    `gorm:"not null;default:0" json:"completion_tokens"`
	TotalTokens      uint32    `gorm:"not null;default:0" json:"total_tokens"`
	UsageSource      string    `gorm:"size:30;not null;default:unavailable" json:"usage_source"`
	RequestStatus    int8      `gorm:"not null;default:1" json:"request_status"`
	CreatedAt        time.Time `json:"created_at"`
}

func (ChatUsageLog) TableName() string {
	return "ai_chat_usage_logs"
}

var ErrChatSessionNotFound = errors.New("聊天会话不存在")

// ChatHistoryRepository 聊天记录数据访问
type ChatHistoryRepository struct {
	db *gorm.DB
}

func NewChatHistoryRepository(db *gorm.DB) *ChatHistoryRepository {
	return &ChatHistoryRepository{db: db}
}

func (r *ChatHistoryRepository) Create(
	ctx *gin.Context,
	session *ChatSession,
) error {
	return r.db.WithContext(ctx.Request.Context()).Create(session).Error
}

func (r *ChatHistoryRepository) List(
	ctx *gin.Context,
	tenantID, userID uint64,
	limit int,
) ([]ChatSession, error) {
	var items []ChatSession

	err := r.db.WithContext(ctx.Request.Context()).
		Where("tenant_id = ? AND user_id = ?", tenantID, userID).
		Order("COALESCE(last_message_at, updated_at) DESC").
		Limit(limit).
		Find(&items).Error

	return items, err
}

func (r *ChatHistoryRepository) Get(
	ctx *gin.Context,
	tenantID, userID, sessionID uint64,
) (*ChatSession, error) {
	var session ChatSession

	err := r.db.WithContext(ctx.Request.Context()).
		Where(
			"tenant_id = ? AND user_id = ? AND id = ?",
			tenantID, userID, sessionID,
		).
		First(&session).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrChatSessionNotFound
	}
	if err != nil {
		return nil, err
	}

	return &session, nil
}

func (r *ChatHistoryRepository) Messages(
	ctx *gin.Context,
	tenantID, sessionID uint64,
) ([]ChatMessageRecord, error) {
	var items []ChatMessageRecord

	err := r.db.WithContext(ctx.Request.Context()).
		Where("tenant_id = ? AND session_id = ?", tenantID, sessionID).
		Order("sequence_no ASC").
		Find(&items).Error
	if err != nil {
		return nil, err
	}

	if len(items) == 0 {
		return items, nil
	}

	messageIDs := make([]uint64, 0, len(items))
	for _, item := range items {
		if item.Role == "assistant" {
			messageIDs = append(messageIDs, item.ID)
		}
	}

	if len(messageIDs) == 0 {
		return items, nil
	}

	sources, err := r.ChatMessageSources(
		ctx,
		tenantID,
		messageIDs,
	)
	if err != nil {
		return nil, err
	}

	sourceMap := make(map[uint64][]ChatMessageSource)
	for _, source := range sources {
		sourceMap[source.MessageID] = append(
			sourceMap[source.MessageID],
			source,
		)
	}

	for i := range items {
		if items[i].Role == "assistant" {
			items[i].Sources = sourceMap[items[i].ID]
		}
	}

	return items, nil
}

func (r *ChatHistoryRepository) Delete(
	ctx *gin.Context,
	tenantID, userID, sessionID uint64,
) error {
	result := r.db.WithContext(ctx.Request.Context()).
		Where(
			"tenant_id = ? AND user_id = ? AND id = ?",
			tenantID, userID, sessionID,
		).
		Delete(&ChatSession{})

	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrChatSessionNotFound
	}
	return nil
}

// ChatHistoryService 聊天记录业务逻辑
type ChatHistoryService struct {
	db   *gorm.DB
	repo *ChatHistoryRepository
}

func NewChatHistoryService(db *gorm.DB) *ChatHistoryService {
	return &ChatHistoryService{
		db:   db,
		repo: NewChatHistoryRepository(db),
	}
}

func (s *ChatHistoryService) Create(
	ctx *gin.Context,
	tenantID, userID, modelID uint64,
	title string,
) (*ChatSession, error) {
	if tenantID == 0 || userID == 0 || modelID == 0 {
		return nil, ErrInvalidInput
	}

	var model Model
	err := s.db.WithContext(ctx.Request.Context()).
		Where(
			"tenant_id = ? AND id = ? AND model_type = ? AND status = ?",
			tenantID, modelID, ModelTypeChat, StatusEnabled,
		).
		First(&model).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrModelNotFound
	}
	if err != nil {
		return nil, err
	}

	title = strings.TrimSpace(title)
	if title == "" {
		title = "新对话"
	}
	if len([]rune(title)) > 200 {
		title = string([]rune(title)[:200])
	}

	session := &ChatSession{
		TenantID:  tenantID,
		UserID:    userID,
		Title:     title,
		ModelID:   model.ID,
		ModelName: model.ModelName,
	}

	if err := s.repo.Create(ctx, session); err != nil {
		return nil, err
	}

	return session, nil
}

func (s *ChatHistoryService) List(
	ctx *gin.Context,
	tenantID, userID uint64,
) ([]ChatSession, error) {
	if tenantID == 0 || userID == 0 {
		return nil, ErrInvalidInput
	}
	return s.repo.List(ctx, tenantID, userID, 50)
}

func (s *ChatHistoryService) Get(
	ctx *gin.Context,
	tenantID, userID, sessionID uint64,
) (*ChatSession, []ChatMessageRecord, error) {
	if tenantID == 0 || userID == 0 || sessionID == 0 {
		return nil, nil, ErrInvalidInput
	}

	session, err := s.repo.Get(ctx, tenantID, userID, sessionID)
	if err != nil {
		return nil, nil, err
	}

	messages, err := s.repo.Messages(ctx, tenantID, sessionID)
	if err != nil {
		return nil, nil, err
	}

	return session, messages, nil
}

func (s *ChatHistoryService) Delete(
	ctx *gin.Context,
	tenantID, userID, sessionID uint64,
) error {
	if tenantID == 0 || userID == 0 || sessionID == 0 {
		return ErrInvalidInput
	}
	return s.repo.Delete(ctx, tenantID, userID, sessionID)
}

// ChatHistoryHandler HTTP 接口
type ChatHistoryHandler struct {
	service *ChatHistoryService
}

func NewChatHistoryHandler(db *gorm.DB) *ChatHistoryHandler {
	return &ChatHistoryHandler{
		service: NewChatHistoryService(db),
	}
}

func (h *ChatHistoryHandler) identity(
	c *gin.Context,
) (uint64, uint64, bool) {
	tenantValue, tenantOK := c.Get("tenant_id")
	userValue, userOK := c.Get("user_id")

	tenantID, tenantTypeOK := tenantValue.(uint64)
	userID, userTypeOK := userValue.(uint64)

	if !tenantOK || !userOK ||
		!tenantTypeOK || !userTypeOK ||
		tenantID == 0 || userID == 0 {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
			"code": 401, "message": "登录身份信息无效", "data": nil,
		})
		return 0, 0, false
	}

	return tenantID, userID, true
}

func (h *ChatHistoryHandler) fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrChatSessionNotFound),
		errors.Is(err, ErrModelNotFound):
		c.JSON(http.StatusNotFound, gin.H{
			"code": 404, "message": err.Error(), "data": nil,
		})
	case errors.Is(err, ErrInvalidInput):
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": err.Error(), "data": nil,
		})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{
			"code": 500, "message": "聊天记录操作失败", "data": nil,
		})
	}
}

// POST /chat/sessions
func (h *ChatHistoryHandler) Create(c *gin.Context) {
	tenantID, userID, ok := h.identity(c)
	if !ok {
		return
	}

	var req struct {
		ModelID uint64 `json:"model_id" binding:"required"`
		Title   string `json:"title"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "model_id不能为空", "data": nil,
		})
		return
	}

	result, err := h.service.Create(
		c, tenantID, userID, req.ModelID, req.Title,
	)
	if err != nil {
		h.fail(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"code": 0, "message": "会话创建成功", "data": result,
	})
}

// GET /chat/sessions
func (h *ChatHistoryHandler) List(c *gin.Context) {
	tenantID, userID, ok := h.identity(c)
	if !ok {
		return
	}

	result, err := h.service.List(c, tenantID, userID)
	if err != nil {
		h.fail(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0, "message": "ok", "data": result,
	})
}

// GET /chat/sessions/:id
func (h *ChatHistoryHandler) Get(c *gin.Context) {
	tenantID, userID, ok := h.identity(c)
	if !ok {
		return
	}

	sessionID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || sessionID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "会话ID无效", "data": nil,
		})
		return
	}

	session, messages, err := h.service.Get(
		c, tenantID, userID, sessionID,
	)
	if err != nil {
		h.fail(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "ok",
		"data": gin.H{
			"session":  session,
			"messages": messages,
		},
	})
}

// DELETE /chat/sessions/:id
func (h *ChatHistoryHandler) Delete(c *gin.Context) {
	tenantID, userID, ok := h.identity(c)
	if !ok {
		return
	}

	sessionID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || sessionID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "会话ID无效", "data": nil,
		})
		return
	}

	if err := h.service.Delete(c, tenantID, userID, sessionID); err != nil {
		h.fail(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0, "message": "会话删除成功", "data": nil,
	})
}
