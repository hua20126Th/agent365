package modelcenter

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

type EmbeddingHandler struct {
	service *EmbeddingRuntimeService
}

func NewEmbeddingHandler(service *Service) *EmbeddingHandler {
	return &EmbeddingHandler{
		service: NewEmbeddingRuntimeService(service),
	}
}

func (h *EmbeddingHandler) identity(c *gin.Context) (uint64, bool) {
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

func (h *EmbeddingHandler) fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrModelNotFound),
		errors.Is(err, ErrProviderNotFound):

		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": err.Error(),
			"data":    nil,
		})

	case errors.Is(err, ErrInvalidInput),
		errors.Is(err, ErrInvalidProvider):

		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": err.Error(),
			"data":    nil,
		})

	case errors.Is(err, ErrUpstreamAuth):

		c.JSON(http.StatusBadGateway, gin.H{
			"code":    502,
			"message": "Embedding 服务鉴权失败，请检查供应商配置",
			"data":    nil,
		})

	case errors.Is(err, ErrUpstreamRateLimit):

		c.JSON(http.StatusTooManyRequests, gin.H{
			"code":    429,
			"message": "Embedding 服务请求频率超限",
			"data":    nil,
		})

	case errors.Is(err, ErrUpstreamFailed):

		c.JSON(http.StatusBadGateway, gin.H{
			"code":    502,
			"message": "Embedding 服务返回异常",
			"data":    nil,
		})

	default:

		c.JSON(http.StatusBadGateway, gin.H{
			"code":    502,
			"message": "Embedding 调用失败，请检查模型服务状态",
			"data":    nil,
		})
	}
}

func (h *EmbeddingHandler) Embed(c *gin.Context) {
	tenantID, ok := h.identity(c)
	if !ok {
		return
	}

	var input EmbeddingInput

	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误",
			"data":    nil,
		})
		return
	}

	result, err := h.service.Embed(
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
		"message": "Embedding 调用成功",
		"data":    result,
	})
}
