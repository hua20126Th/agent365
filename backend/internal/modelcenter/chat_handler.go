package modelcenter

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

type ChatHandler struct {
	service *ChatService
}

func NewChatHandler(service *Service) *ChatHandler {
	return &ChatHandler{
		service: NewChatService(service),
	}
}

func (h *ChatHandler) identity(c *gin.Context) (uint64, bool) {
	value, exists := c.Get("tenant_id")
	tenantID, ok := value.(uint64)

	if !exists || !ok || tenantID == 0 {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "登录身份信息无效",
			"data":    nil,
		})
		return 0, false
	}

	return tenantID, true
}

func (h *ChatHandler) fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrModelNotFound),
		errors.Is(err, ErrProviderNotFound):
		c.JSON(http.StatusNotFound, gin.H{
			"code": 404, "message": err.Error(), "data": nil,
		})

	case errors.Is(err, ErrInvalidInput),
		errors.Is(err, ErrInvalidProvider):
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": err.Error(), "data": nil,
		})

	case errors.Is(err, ErrUpstreamAuth):
		c.JSON(http.StatusBadGateway, gin.H{
			"code": 502, "message": "模型供应商鉴权失败，请检查供应商配置", "data": nil,
		})

	case errors.Is(err, ErrUpstreamRateLimit):
		c.JSON(http.StatusTooManyRequests, gin.H{
			"code": 429, "message": "模型供应商请求频率超限", "data": nil,
		})

	case errors.Is(err, ErrUpstreamFailed):
		c.JSON(http.StatusBadGateway, gin.H{
			"code": 502, "message": "模型供应商返回异常", "data": nil,
		})

	default:
		c.JSON(http.StatusBadGateway, gin.H{
			"code": 502, "message": "模型调用失败，请检查模型服务状态", "data": nil,
		})
	}
}

func (h *ChatHandler) Complete(c *gin.Context) {
	tenantID, ok := h.identity(c)
	if !ok {
		return
	}

	var input ChatInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "请求参数错误", "data": nil,
		})
		return
	}

	result, err := h.service.Complete(
		c.Request.Context(),
		tenantID,
		input,
	)
	if err != nil {
		h.fail(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "模型调用成功",
		"data":    result,
	})
}

func (h *ChatHandler) Stream(c *gin.Context) {
	tenantID, ok := h.identity(c)
	if !ok {
		return
	}

	var input ChatInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "请求参数错误", "data": nil,
		})
		return
	}

	// 先校验请求与模型配置，避免尚未开始输出就无法返回标准错误。
	if err := validateChatInput(input); err != nil {
		h.fail(c, err)
		return
	}

	// 流式调用使用 SSE。
	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	err := h.service.Stream(
		c.Request.Context(),
		tenantID,
		input,
		func(content string) error {
			c.SSEvent("message", gin.H{
				"content": content,
			})
			c.Writer.Flush()
			return nil
		},
	)

	if err != nil {
		// SSE 响应头已发送，后续错误通过 SSE event 返回。
		c.SSEvent("error", gin.H{
			"message": "模型流式调用失败",
		})
		c.Writer.Flush()
		return
	}

	c.SSEvent("done", gin.H{
		"message": "completed",
	})
	c.Writer.Flush()
}

func (h *ChatHandler) TestModel(c *gin.Context) {
	tenantID, ok := h.identity(c)
	if !ok {
		return
	}

	modelID, err := parseModelID(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": err.Error(), "data": nil,
		})
		return
	}

	result, err := h.service.Complete(
		c.Request.Context(),
		tenantID,
		ChatInput{
			ModelID: modelID,
			Messages: []ChatMessage{
				{
					Role:    "user",
					Content: "请回复：Agent 365 模型连接测试成功。",
				},
			},
			MaxTokens: 128,
		},
	)
	if err != nil {
		h.fail(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "模型连接测试成功",
		"data":    result,
	})
}
