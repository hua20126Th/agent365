package modelcenter

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ChatSessionHandler struct {
	db      *gorm.DB
	service *ChatService
}

func NewChatSessionHandler(db *gorm.DB, service *Service) *ChatSessionHandler {
	return &ChatSessionHandler{
		db:      db,
		service: NewChatService(service),
	}
}

func (h *ChatSessionHandler) identity(c *gin.Context) (uint64, uint64, bool) {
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

func (h *ChatSessionHandler) Stream(c *gin.Context) {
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

	var req struct {
		Content     string   `json:"content" binding:"required"`
		Temperature *float64 `json:"temperature"`
		MaxTokens   uint32   `json:"max_tokens"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "消息内容不能为空", "data": nil,
		})
		return
	}

	req.Content = strings.TrimSpace(req.Content)
	if req.Content == "" || len([]rune(req.Content)) > 10000 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "消息内容不能为空或超过10000个字符", "data": nil,
		})
		return
	}

	if req.Temperature != nil &&
		(*req.Temperature < 0 || *req.Temperature > 2) {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "Temperature 必须在 0 到 2 之间", "data": nil,
		})
		return
	}

	ctx := c.Request.Context()

	// 必须同时匹配租户、用户和会话ID，防止跨租户或跨用户读取。
	var session ChatSession
	err = h.db.WithContext(ctx).
		Where(
			"tenant_id = ? AND user_id = ? AND id = ?",
			tenantID, userID, sessionID,
		).
		First(&session).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{
			"code": 404, "message": "聊天会话不存在", "data": nil,
		})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code": 500, "message": "读取聊天会话失败", "data": nil,
		})
		return
	}

	// 会话绑定创建时选择的模型，不允许在同一会话中切换模型。
	model, err := h.service.service.repo.GetModel(ctx, tenantID, session.ModelID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"code": 404, "message": "会话关联的模型不存在", "data": nil,
		})
		return
	}
	if model.Status != StatusEnabled || model.ModelType != ModelTypeChat {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "会话关联的模型当前不可用", "data": nil,
		})
		return
	}
	if !model.SupportsStream {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "当前模型不支持流式输出", "data": nil,
		})
		return
	}

	// 读取历史消息。
	var records []ChatMessageRecord
	if err := h.db.WithContext(ctx).
		Where("tenant_id = ? AND session_id = ?", tenantID, sessionID).
		Order("sequence_no ASC").
		Find(&records).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code": 500, "message": "读取历史消息失败", "data": nil,
		})
		return
	}

	messages := make([]ChatMessage, 0, len(records)+1)
	for _, record := range records {
		if record.Status != 1 {
			continue
		}
		if record.Role != "system" &&
			record.Role != "user" &&
			record.Role != "assistant" {
			continue
		}
		if strings.TrimSpace(record.Content) == "" {
			continue
		}

		messages = append(messages, ChatMessage{
			Role:    record.Role,
			Content: record.Content,
		})
	}

	messages = append(messages, ChatMessage{
		Role:    "user",
		Content: req.Content,
	})

	// 获取供应商信息，用于写入用量日志。
	var provider ProviderConfig
	if err := h.db.WithContext(ctx).
		Where(
			"tenant_id = ? AND id = ?",
			tenantID, model.ProviderID,
		).
		First(&provider).Error; err != nil {
		c.JSON(http.StatusBadGateway, gin.H{
			"code": 502, "message": "读取模型供应商配置失败", "data": nil,
		})
		return
	}

	var usage ChatUsage
	usageReceived := false
	var assistantContent strings.Builder

	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	err = h.service.StreamWithUsage(
		ctx,
		tenantID,
		ChatInput{
			ModelID:     session.ModelID,
			Messages:    messages,
			Temperature: req.Temperature,
			MaxTokens:   req.MaxTokens,
		},
		func(content string) error {
			assistantContent.WriteString(content)

			c.SSEvent("message", gin.H{
				"content": content,
			})
			c.Writer.Flush()
			return nil
		},
		func(value ChatUsage) error {
			usage = value
			usageReceived = true
			return nil
		},
	)

	if err != nil {
		c.SSEvent("error", gin.H{
			"message": "模型流式调用失败，请检查模型服务状态",
		})
		c.Writer.Flush()
		return
	}

	answer := assistantContent.String()
	if strings.TrimSpace(answer) == "" {
		c.SSEvent("error", gin.H{
			"message": "模型未返回有效内容",
		})
		c.Writer.Flush()
		return
	}

	usageSource := "unavailable"
	if usageReceived {
		usageSource = "provider"
	}

	// 流式输出完成后，在一个事务内保存整轮消息和统计。
	if err := h.saveTurn(
		ctx,
		tenantID,
		userID,
		sessionID,
		model,
		provider,
		req.Content,
		answer,
		usage,
		usageSource,
		nil,
	); err != nil {
		c.SSEvent("error", gin.H{
			"message": "消息生成成功，但保存聊天记录失败",
		})
		c.Writer.Flush()
		return
	}

	c.SSEvent("usage", gin.H{
		"prompt_tokens":     usage.PromptTokens,
		"completion_tokens": usage.CompletionTokens,
		"total_tokens":      usage.TotalTokens,
		"usage_source":      usageSource,
	})
	c.Writer.Flush()

	c.SSEvent("done", gin.H{
		"message":      "completed",
		"usage_source": usageSource,
	})
	c.Writer.Flush()
}

// Regenerate 重新生成当前会话最后一条 AI 回复。
func (h *ChatSessionHandler) Regenerate(c *gin.Context) {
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

	var req struct {
		Temperature *float64 `json:"temperature"`
		MaxTokens   uint32   `json:"max_tokens"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "请求参数无效", "data": nil,
		})
		return
	}

	if req.Temperature != nil &&
		(*req.Temperature < 0 || *req.Temperature > 2) {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "Temperature 必须在 0 到 2 之间", "data": nil,
		})
		return
	}

	ctx := c.Request.Context()

	// 1. 验证会话归属。
	var session ChatSession
	err = h.db.WithContext(ctx).
		Where(
			"tenant_id = ? AND user_id = ? AND id = ?",
			tenantID, userID, sessionID,
		).
		First(&session).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{
			"code": 404, "message": "聊天会话不存在", "data": nil,
		})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code": 500, "message": "读取聊天会话失败", "data": nil,
		})
		return
	}

	// 2. 获取会话绑定的模型。
	model, err := h.service.service.repo.GetModel(
		ctx, tenantID, session.ModelID,
	)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"code": 404, "message": "会话关联的模型不存在", "data": nil,
		})
		return
	}

	if model.Status != StatusEnabled || model.ModelType != ModelTypeChat {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "会话关联的模型当前不可用", "data": nil,
		})
		return
	}

	if !model.SupportsStream {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "当前模型不支持流式输出", "data": nil,
		})
		return
	}

	// 3. 读取历史消息。
	var records []ChatMessageRecord
	if err := h.db.WithContext(ctx).
		Where("tenant_id = ? AND session_id = ?", tenantID, sessionID).
		Order("sequence_no ASC").
		Find(&records).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code": 500, "message": "读取历史消息失败", "data": nil,
		})
		return
	}

	// 只使用有效消息。
	validRecords := make([]ChatMessageRecord, 0, len(records))

	for _, record := range records {
		if record.Status != 1 {
			continue
		}

		if record.Role != "system" &&
			record.Role != "user" &&
			record.Role != "assistant" {
			continue
		}

		if strings.TrimSpace(record.Content) == "" {
			continue
		}

		validRecords = append(validRecords, record)
	}

	// 必须以 user + assistant 作为最后一组消息。
	if len(validRecords) < 2 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "当前会话没有可以重新生成的 AI 回复", "data": nil,
		})
		return
	}

	lastUser := validRecords[len(validRecords)-2]
	oldAssistant := validRecords[len(validRecords)-1]

	if lastUser.Role != "user" || oldAssistant.Role != "assistant" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "最后一轮消息不是有效的用户消息和 AI 回复", "data": nil,
		})
		return
	}

	// 4. 构建上下文。
	// 保留最后一条 user 消息，但排除旧 assistant 回复。
	messages := make([]ChatMessage, 0, len(validRecords)-1)

	for _, record := range validRecords[:len(validRecords)-1] {
		messages = append(messages, ChatMessage{
			Role:    record.Role,
			Content: record.Content,
		})
	}

	// 5. 获取供应商配置。
	var provider ProviderConfig
	if err := h.db.WithContext(ctx).
		Where(
			"tenant_id = ? AND id = ?",
			tenantID, model.ProviderID,
		).
		First(&provider).Error; err != nil {
		c.JSON(http.StatusBadGateway, gin.H{
			"code": 502, "message": "读取模型供应商配置失败", "data": nil,
		})
		return
	}

	var usage ChatUsage
	usageReceived := false
	var assistantContent strings.Builder

	// 6. SSE 流式输出。
	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	err = h.service.StreamWithUsage(
		ctx,
		tenantID,
		ChatInput{
			ModelID:     session.ModelID,
			Messages:    messages,
			Temperature: req.Temperature,
			MaxTokens:   req.MaxTokens,
		},
		func(content string) error {
			assistantContent.WriteString(content)

			c.SSEvent("message", gin.H{
				"content": content,
			})
			c.Writer.Flush()
			return nil
		},
		func(value ChatUsage) error {
			usage = value
			usageReceived = true
			return nil
		},
	)

	if err != nil {
		c.SSEvent("error", gin.H{
			"message": "模型重新生成失败，请检查模型服务状态",
		})
		c.Writer.Flush()
		return
	}

	answer := assistantContent.String()
	if strings.TrimSpace(answer) == "" {
		c.SSEvent("error", gin.H{
			"message": "模型未返回有效内容",
		})
		c.Writer.Flush()
		return
	}

	// 7. 检查 Token 范围。
	if usage.PromptTokens < 0 ||
		usage.CompletionTokens < 0 ||
		usage.TotalTokens < 0 ||
		uint64(usage.PromptTokens) > uint64(^uint32(0)) ||
		uint64(usage.CompletionTokens) > uint64(^uint32(0)) ||
		uint64(usage.TotalTokens) > uint64(^uint32(0)) {
		c.SSEvent("error", gin.H{
			"message": "Token 数量超出数据库字段范围",
		})
		c.Writer.Flush()
		return
	}

	usageSource := "unavailable"
	if usageReceived {
		usageSource = "provider"
	}

	// 8. 使用事务更新原 AI 消息和原用量日志。
	// 不新增消息，不增加 message_count。
	err = h.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 锁定会话，避免保存期间发生并发修改。
		var lockedSession ChatSession
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where(
				"tenant_id = ? AND user_id = ? AND id = ?",
				tenantID, userID, sessionID,
			).
			First(&lockedSession).Error; err != nil {
			return err
		}

		// 再次读取消息，检查生成期间会话是否发生变化。
		var currentRecords []ChatMessageRecord
		if err := tx.
			Where(
				"tenant_id = ? AND session_id = ?",
				tenantID, sessionID,
			).
			Order("sequence_no ASC").
			Find(&currentRecords).Error; err != nil {
			return err
		}

		currentValid := make([]ChatMessageRecord, 0, len(currentRecords))

		for _, record := range currentRecords {
			if record.Status != 1 {
				continue
			}
			if record.Role != "system" &&
				record.Role != "user" &&
				record.Role != "assistant" {
				continue
			}
			if strings.TrimSpace(record.Content) == "" {
				continue
			}
			currentValid = append(currentValid, record)
		}

		if len(currentValid) < 2 {
			return errors.New("会话消息已经发生变化，请刷新后重试")
		}

		currentUser := currentValid[len(currentValid)-2]
		currentAssistant := currentValid[len(currentValid)-1]

		// 确保最后一组消息仍然是原来的 user + assistant。
		if currentUser.Role != "user" ||
			currentAssistant.Role != "assistant" ||
			currentUser.ID != lastUser.ID ||
			currentAssistant.ID != oldAssistant.ID ||
			currentAssistant.Content != oldAssistant.Content {
			return errors.New("会话消息已经发生变化，请刷新后重试")
		}

		// 查找原来的 Token 用量日志。
		var usageLog ChatUsageLog
		if err := tx.
			Where(
				"tenant_id = ? AND session_id = ? AND message_id = ?",
				tenantID, sessionID, oldAssistant.ID,
			).
			First(&usageLog).Error; err != nil {
			return err
		}

		// 更新原 AI 消息。
		result := tx.Model(&ChatMessageRecord{}).
			Where(
				"tenant_id = ? AND session_id = ? AND id = ? AND role = ?",
				tenantID, sessionID, oldAssistant.ID, "assistant",
			).
			Updates(map[string]interface{}{
				"content":           answer,
				"model_id":          model.ID,
				"prompt_tokens":     uint32(usage.PromptTokens),
				"completion_tokens": uint32(usage.CompletionTokens),
				"total_tokens":      uint32(usage.TotalTokens),
				"usage_source":      usageSource,
			})

		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("更新 AI 消息失败")
		}

		// 更新原 Token 用量日志，不新增日志。
		result = tx.Model(&ChatUsageLog{}).
			Where(
				"tenant_id = ? AND session_id = ? AND id = ?",
				tenantID, sessionID, usageLog.ID,
			).
			Updates(map[string]interface{}{
				"model_id":          model.ID,
				"model_name":        model.ModelName,
				"provider_id":       provider.ID,
				"provider_code":     provider.ProviderCode,
				"prompt_tokens":     uint32(usage.PromptTokens),
				"completion_tokens": uint32(usage.CompletionTokens),
				"total_tokens":      uint32(usage.TotalTokens),
				"usage_source":      usageSource,
				"request_status":    1,
			})

		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("更新 Token 用量日志失败")
		}

		// 从当前有效 AI 消息重新计算会话 Token 汇总。
		var totals struct {
			PromptTokens     uint64
			CompletionTokens uint64
			TotalTokens      uint64
		}

		if err := tx.Model(&ChatMessageRecord{}).
			Where(
				"tenant_id = ? AND session_id = ? AND role = ? AND status = ?",
				tenantID, sessionID, "assistant", 1,
			).
			Select(
				"COALESCE(SUM(prompt_tokens), 0) AS prompt_tokens, " +
					"COALESCE(SUM(completion_tokens), 0) AS completion_tokens, " +
					"COALESCE(SUM(total_tokens), 0) AS total_tokens",
			).
			Scan(&totals).Error; err != nil {
			return err
		}

		// message_count 不变，last_message_at 不变。
		return tx.Model(&ChatSession{}).
			Where(
				"tenant_id = ? AND user_id = ? AND id = ?",
				tenantID, userID, sessionID,
			).
			Updates(map[string]interface{}{
				"total_prompt_tokens":     totals.PromptTokens,
				"total_completion_tokens": totals.CompletionTokens,
				"total_tokens":            totals.TotalTokens,
				"updated_at":              time.Now(),
			}).Error
	})

	if err != nil {
		c.SSEvent("error", gin.H{
			"message": "重新生成成功，但保存聊天记录失败：" + err.Error(),
		})
		c.Writer.Flush()
		return
	}

	// 9. 返回 Token 统计和完成事件。
	c.SSEvent("usage", gin.H{
		"prompt_tokens":     usage.PromptTokens,
		"completion_tokens": usage.CompletionTokens,
		"total_tokens":      usage.TotalTokens,
		"usage_source":      usageSource,
	})
	c.Writer.Flush()

	c.SSEvent("done", gin.H{
		"message":      "completed",
		"usage_source": usageSource,
	})
	c.Writer.Flush()
}

// EditResend 编辑当前会话最后一条用户消息，并重新生成 AI 回复。
//
// 处理规则：
// 1. 只允许编辑最后一轮 user + assistant。
// 2. 模型生成期间不修改数据库。
// 3. 模型成功返回后，在一个事务中更新 user、assistant、Usage Log 和 Session 汇总。
// 4. 不新增消息，不改变 message_count。
func (h *ChatSessionHandler) EditResend(c *gin.Context) {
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

	var req struct {
		MessageID   uint64   `json:"message_id" binding:"required"`
		Content     string   `json:"content" binding:"required"`
		Temperature *float64 `json:"temperature"`
		MaxTokens   uint32   `json:"max_tokens"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "请求参数无效", "data": nil,
		})
		return
	}

	req.Content = strings.TrimSpace(req.Content)
	if req.MessageID == 0 || req.Content == "" ||
		len([]rune(req.Content)) > 10000 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "消息ID无效，或消息内容为空、超过10000个字符", "data": nil,
		})
		return
	}

	if req.Temperature != nil &&
		(*req.Temperature < 0 || *req.Temperature > 2) {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "Temperature 必须在 0 到 2 之间", "data": nil,
		})
		return
	}

	ctx := c.Request.Context()

	// 1. 验证会话归属。
	var session ChatSession
	err = h.db.WithContext(ctx).
		Where(
			"tenant_id = ? AND user_id = ? AND id = ?",
			tenantID, userID, sessionID,
		).
		First(&session).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{
			"code": 404, "message": "聊天会话不存在", "data": nil,
		})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code": 500, "message": "读取聊天会话失败", "data": nil,
		})
		return
	}

	// 2. 获取会话绑定的模型。
	model, err := h.service.service.repo.GetModel(
		ctx, tenantID, session.ModelID,
	)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"code": 404, "message": "会话关联的模型不存在", "data": nil,
		})
		return
	}

	if model.Status != StatusEnabled || model.ModelType != ModelTypeChat {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "会话关联的模型当前不可用", "data": nil,
		})
		return
	}

	if !model.SupportsStream {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "当前模型不支持流式输出", "data": nil,
		})
		return
	}

	// 3. 读取当前会话消息。
	var records []ChatMessageRecord
	if err := h.db.WithContext(ctx).
		Where("tenant_id = ? AND session_id = ?", tenantID, sessionID).
		Order("sequence_no ASC").
		Find(&records).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code": 500, "message": "读取历史消息失败", "data": nil,
		})
		return
	}

	validRecords := make([]ChatMessageRecord, 0, len(records))

	for _, record := range records {
		if record.Status != 1 {
			continue
		}

		if record.Role != "system" &&
			record.Role != "user" &&
			record.Role != "assistant" {
			continue
		}

		if strings.TrimSpace(record.Content) == "" {
			continue
		}

		validRecords = append(validRecords, record)
	}

	// 4. 只允许编辑最后一轮 user + assistant。
	if len(validRecords) < 2 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "当前会话没有可以编辑的完整消息轮次", "data": nil,
		})
		return
	}

	lastUser := validRecords[len(validRecords)-2]
	oldAssistant := validRecords[len(validRecords)-1]

	if lastUser.Role != "user" || oldAssistant.Role != "assistant" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "最后一轮消息不是有效的用户消息和 AI 回复", "data": nil,
		})
		return
	}

	if lastUser.ID != req.MessageID {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "只能编辑当前会话最后一条用户消息",
			"data": nil,
		})
		return
	}

	// 5. 构建模型上下文。
	// 保留之前的历史消息，将最后一条 user 替换为编辑后的内容，
	// 不把旧 assistant 回复传给模型。
	messages := make([]ChatMessage, 0, len(validRecords)-1)

	for _, record := range validRecords[:len(validRecords)-1] {
		content := record.Content

		if record.ID == lastUser.ID {
			content = req.Content
		}

		messages = append(messages, ChatMessage{
			Role:    record.Role,
			Content: content,
		})
	}

	// 6. 获取供应商配置。
	var provider ProviderConfig
	if err := h.db.WithContext(ctx).
		Where(
			"tenant_id = ? AND id = ?",
			tenantID, model.ProviderID,
		).
		First(&provider).Error; err != nil {
		c.JSON(http.StatusBadGateway, gin.H{
			"code": 502, "message": "读取模型供应商配置失败", "data": nil,
		})
		return
	}

	var usage ChatUsage
	usageReceived := false
	var assistantContent strings.Builder

	// 7. SSE 流式输出。
	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	err = h.service.StreamWithUsage(
		ctx,
		tenantID,
		ChatInput{
			ModelID:     session.ModelID,
			Messages:    messages,
			Temperature: req.Temperature,
			MaxTokens:   req.MaxTokens,
		},
		func(content string) error {
			assistantContent.WriteString(content)

			c.SSEvent("message", gin.H{
				"content": content,
			})
			c.Writer.Flush()
			return nil
		},
		func(value ChatUsage) error {
			usage = value
			usageReceived = true
			return nil
		},
	)

	if err != nil {
		c.SSEvent("error", gin.H{
			"message": "编辑后重新生成失败，请检查模型服务状态",
		})
		c.Writer.Flush()
		return
	}

	answer := assistantContent.String()
	if strings.TrimSpace(answer) == "" {
		c.SSEvent("error", gin.H{
			"message": "模型未返回有效内容",
		})
		c.Writer.Flush()
		return
	}

	// 8. 检查 Token 数量范围。
	if usage.PromptTokens < 0 ||
		usage.CompletionTokens < 0 ||
		usage.TotalTokens < 0 ||
		uint64(usage.PromptTokens) > uint64(^uint32(0)) ||
		uint64(usage.CompletionTokens) > uint64(^uint32(0)) ||
		uint64(usage.TotalTokens) > uint64(^uint32(0)) {
		c.SSEvent("error", gin.H{
			"message": "Token 数量超出数据库字段范围",
		})
		c.Writer.Flush()
		return
	}

	usageSource := "unavailable"
	if usageReceived {
		usageSource = "provider"
	}

	// 9. 模型完整生成后，在一个事务中更新原消息和用量记录。
	err = h.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var lockedSession ChatSession

		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where(
				"tenant_id = ? AND user_id = ? AND id = ?",
				tenantID, userID, sessionID,
			).
			First(&lockedSession).Error; err != nil {
			return err
		}

		// 再次读取消息，防止生成期间其他请求修改了会话。
		var currentRecords []ChatMessageRecord
		if err := tx.
			Where(
				"tenant_id = ? AND session_id = ?",
				tenantID, sessionID,
			).
			Order("sequence_no ASC").
			Find(&currentRecords).Error; err != nil {
			return err
		}

		currentValid := make([]ChatMessageRecord, 0, len(currentRecords))

		for _, record := range currentRecords {
			if record.Status != 1 {
				continue
			}
			if record.Role != "system" &&
				record.Role != "user" &&
				record.Role != "assistant" {
				continue
			}
			if strings.TrimSpace(record.Content) == "" {
				continue
			}

			currentValid = append(currentValid, record)
		}

		if len(currentValid) < 2 {
			return errors.New("会话消息已经发生变化，请刷新后重试")
		}

		currentUser := currentValid[len(currentValid)-2]
		currentAssistant := currentValid[len(currentValid)-1]

		// 确认最后一轮仍然是刚才读取的原始消息。
		if currentUser.Role != "user" ||
			currentAssistant.Role != "assistant" ||
			currentUser.ID != lastUser.ID ||
			currentAssistant.ID != oldAssistant.ID ||
			currentUser.Content != lastUser.Content ||
			currentAssistant.Content != oldAssistant.Content {
			return errors.New("会话消息已经发生变化，请刷新后重试")
		}

		// 查找原 Usage Log。
		var usageLog ChatUsageLog
		if err := tx.
			Where(
				"tenant_id = ? AND session_id = ? AND message_id = ?",
				tenantID, sessionID, oldAssistant.ID,
			).
			First(&usageLog).Error; err != nil {
			return err
		}

		// 更新原 user 消息。
		result := tx.Model(&ChatMessageRecord{}).
			Where(
				"tenant_id = ? AND session_id = ? AND id = ? AND role = ? AND status = ?",
				tenantID, sessionID, lastUser.ID, "user", 1,
			).
			Update("content", req.Content)

		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("更新用户消息失败")
		}

		// 更新原 assistant 消息。
		result = tx.Model(&ChatMessageRecord{}).
			Where(
				"tenant_id = ? AND session_id = ? AND id = ? AND role = ? AND status = ?",
				tenantID, sessionID, oldAssistant.ID, "assistant", 1,
			).
			Updates(map[string]interface{}{
				"content":           answer,
				"model_id":          model.ID,
				"prompt_tokens":     uint32(usage.PromptTokens),
				"completion_tokens": uint32(usage.CompletionTokens),
				"total_tokens":      uint32(usage.TotalTokens),
				"usage_source":      usageSource,
			})

		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("更新 AI 消息失败")
		}

		// 清理原 assistant 消息的 RAG 来源。
		// Edit & Resend 重新生成的是普通 Chat 回复，不能保留旧 RAG 来源。
		if err := DeleteChatMessageSources(tx, tenantID, oldAssistant.ID); err != nil {
			return err
		}

		// 更新原 Usage Log，不新增日志。
		result = tx.Model(&ChatUsageLog{}).
			Where(
				"tenant_id = ? AND session_id = ? AND id = ? AND message_id = ?",
				tenantID, sessionID, usageLog.ID, oldAssistant.ID,
			).
			Updates(map[string]interface{}{
				"model_id":          model.ID,
				"model_name":        model.ModelName,
				"provider_id":       provider.ID,
				"provider_code":     provider.ProviderCode,
				"prompt_tokens":     uint32(usage.PromptTokens),
				"completion_tokens": uint32(usage.CompletionTokens),
				"total_tokens":      uint32(usage.TotalTokens),
				"usage_source":      usageSource,
				"request_status":    1,
			})

		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("更新 Token 用量日志失败")
		}

		// 重新统计有效 assistant 消息的 Token 汇总。
		var totals struct {
			PromptTokens     uint64
			CompletionTokens uint64
			TotalTokens      uint64
		}

		if err := tx.Model(&ChatMessageRecord{}).
			Where(
				"tenant_id = ? AND session_id = ? AND role = ? AND status = ?",
				tenantID, sessionID, "assistant", 1,
			).
			Select(
				"COALESCE(SUM(prompt_tokens), 0) AS prompt_tokens, " +
					"COALESCE(SUM(completion_tokens), 0) AS completion_tokens, " +
					"COALESCE(SUM(total_tokens), 0) AS total_tokens",
			).
			Scan(&totals).Error; err != nil {
			return err
		}

		// 编辑重发不增加 message_count，也不改变 last_message_at。
		return tx.Model(&ChatSession{}).
			Where(
				"tenant_id = ? AND user_id = ? AND id = ?",
				tenantID, userID, sessionID,
			).
			Updates(map[string]interface{}{
				"total_prompt_tokens":     totals.PromptTokens,
				"total_completion_tokens": totals.CompletionTokens,
				"total_tokens":            totals.TotalTokens,
				"updated_at":              time.Now(),
			}).Error
	})

	if err != nil {
		c.SSEvent("error", gin.H{
			"message": "编辑后生成成功，但保存聊天记录失败",
		})
		c.Writer.Flush()
		return
	}

	// 10. 返回本轮 Token 用量和完成事件。
	c.SSEvent("usage", gin.H{
		"prompt_tokens":     usage.PromptTokens,
		"completion_tokens": usage.CompletionTokens,
		"total_tokens":      usage.TotalTokens,
		"usage_source":      usageSource,
	})
	c.Writer.Flush()

	c.SSEvent("done", gin.H{
		"message":      "completed",
		"usage_source": usageSource,
	})
	c.Writer.Flush()
}

func (h *ChatSessionHandler) saveTurn(
	ctx context.Context,
	tenantID uint64,
	userID uint64,
	sessionID uint64,
	model *Model,
	provider ProviderConfig,
	userContent string,
	assistantContent string,
	usage ChatUsage,
	usageSource string,
	sources []ChatMessageSourceInput,
) error {
	// 检查 Token 数量，避免超出数据库 INT UNSIGNED 范围。
	if usage.PromptTokens < 0 ||
		usage.CompletionTokens < 0 ||
		usage.TotalTokens < 0 ||
		uint64(usage.PromptTokens) > uint64(^uint32(0)) ||
		uint64(usage.CompletionTokens) > uint64(^uint32(0)) ||
		uint64(usage.TotalTokens) > uint64(^uint32(0)) {
		return errors.New("Token 数量超出数据库字段范围")
	}

	// 在同一个事务中保存用户消息、AI回复、Token日志和会话统计。
	return h.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 锁定当前会话，避免并发发送消息时产生相同的 sequence_no。
		var session ChatSession
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where(
				"tenant_id = ? AND user_id = ? AND id = ?",
				tenantID,
				userID,
				sessionID,
			).
			First(&session).Error; err != nil {
			return err
		}

		// 查询当前会话最后一条消息序号。
		var lastSequence uint32
		if err := tx.Model(&ChatMessageRecord{}).
			Where(
				"tenant_id = ? AND session_id = ?",
				tenantID,
				sessionID,
			).
			Select("COALESCE(MAX(sequence_no), 0)").
			Scan(&lastSequence).Error; err != nil {
			return err
		}

		if lastSequence > ^uint32(0)-2 {
			return errors.New("消息序号超出范围")
		}

		// 保存用户消息。
		userMessage := ChatMessageRecord{
			TenantID:    tenantID,
			SessionID:   sessionID,
			SequenceNo:  lastSequence + 1,
			Role:        "user",
			Content:     userContent,
			ModelID:     model.ID,
			UsageSource: "unavailable",
			Status:      1,
		}

		if err := tx.Create(&userMessage).Error; err != nil {
			return err
		}

		// 保存 AI 回复。
		assistantMessage := ChatMessageRecord{
			TenantID:         tenantID,
			SessionID:        sessionID,
			SequenceNo:       lastSequence + 2,
			Role:             "assistant",
			Content:          assistantContent,
			ModelID:          model.ID,
			PromptTokens:     uint32(usage.PromptTokens),
			CompletionTokens: uint32(usage.CompletionTokens),
			TotalTokens:      uint32(usage.TotalTokens),
			UsageSource:      usageSource,
			Status:           1,
		}

		if err := tx.Create(&assistantMessage).Error; err != nil {
			return err
		}

		// 在同一事务中保存 RAG 检索来源。
		if len(sources) > 0 {
			sourceRows := make([]ChatMessageSource, 0, len(sources))

			for _, source := range sources {
				if strings.TrimSpace(source.Content) == "" {
					continue
				}

				sourceRows = append(sourceRows, ChatMessageSource{
					TenantID:        tenantID,
					MessageID:       assistantMessage.ID,
					KnowledgeBaseID: source.KnowledgeBaseID,
					DocumentID:      source.DocumentID,
					ChunkID:         source.ChunkID,
					ChunkIndex:      source.ChunkIndex,
					Score:           source.Score,
					Content:         source.Content,
				})
			}

			if len(sourceRows) > 0 {
				if err := tx.Create(&sourceRows).Error; err != nil {
					return err
				}
			}
		}

		// 保存本次模型调用的 Token 用量日志。
		usageLog := ChatUsageLog{
			TenantID:         tenantID,
			UserID:           userID,
			SessionID:        sessionID,
			MessageID:        assistantMessage.ID,
			ModelID:          model.ID,
			ModelName:        model.ModelName,
			ProviderID:       provider.ID,
			ProviderCode:     provider.ProviderCode,
			PromptTokens:     uint32(usage.PromptTokens),
			CompletionTokens: uint32(usage.CompletionTokens),
			TotalTokens:      uint32(usage.TotalTokens),
			UsageSource:      usageSource,
			RequestStatus:    1,
		}

		if err := tx.Create(&usageLog).Error; err != nil {
			return err
		}

		// 更新会话消息数量、Token 汇总和最后消息时间。
		now := time.Now()

		if err := tx.Model(&ChatSession{}).
			Where(
				"tenant_id = ? AND user_id = ? AND id = ?",
				tenantID,
				userID,
				sessionID,
			).
			Updates(map[string]interface{}{
				"message_count":           gorm.Expr("message_count + ?", 2),
				"total_prompt_tokens":     gorm.Expr("total_prompt_tokens + ?", uint64(usage.PromptTokens)),
				"total_completion_tokens": gorm.Expr("total_completion_tokens + ?", uint64(usage.CompletionTokens)),
				"total_tokens":            gorm.Expr("total_tokens + ?", uint64(usage.TotalTokens)),
				"last_message_at":         now,
				"updated_at":              now,
			}).Error; err != nil {
			return err
		}

		return nil
	})
}
