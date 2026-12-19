package knowledge

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RetrievalHandler 负责知识库向量检索 HTTP 请求。
type RetrievalHandler struct {
	service       *RetrievalService
	resolveTenant TenantIDResolver
}

func NewRetrievalHandler(
	service *RetrievalService,
	resolver TenantIDResolver,
) *RetrievalHandler {
	return &RetrievalHandler{
		service:       service,
		resolveTenant: resolver,
	}
}

// RetrievalRequestBody 检索接口请求参数。
type RetrievalRequestBody struct {
	ModelID        uint64   `json:"model_id"`
	Query          string   `json:"query"`
	TopK           uint64   `json:"top_k"`
	ScoreThreshold *float64 `json:"score_threshold"`
}

// Retrieve 执行知识库向量检索。
func (h *RetrievalHandler) Retrieve(c *gin.Context) {
	// 1. 获取当前租户 ID。
	tenantID, ok := contextUint64(c, "tenant_id")
	if !ok || tenantID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "unauthorized tenant",
		})
		return
	}

	// 2. 获取知识库 ID。
	kbID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || kbID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "invalid knowledge base ID",
		})
		return
	}

	// 3. 解析请求参数。
	var req RetrievalRequestBody

	if err := c.ShouldBindJSON(&req); err != nil {
		if !errors.Is(err, io.EOF) {
			c.JSON(http.StatusBadRequest, gin.H{
				"code":    400,
				"message": "invalid request body",
			})
			return
		}
	}

	// 4. 基础参数校验。
	if req.Query == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "query is required",
		})
		return
	}

	// 5. 执行向量检索。
	result, err := h.service.Retrieve(
		c.Request.Context(),
		tenantID,
		kbID,
		RetrievalRequest{
			ModelID:        req.ModelID,
			Query:          req.Query,
			TopK:           req.TopK,
			ScoreThreshold: req.ScoreThreshold,
		},
	)

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{
				"code":    404,
				"message": "knowledge base or document not found",
			})
			return
		}

		c.JSON(http.StatusUnprocessableEntity, gin.H{
			"code":    422,
			"message": "knowledge base retrieval failed",
			"error":   err.Error(),
		})
		return
	}

	// 6. 返回检索结果。
	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "retrieval successful",
		"data":    result,
	})
}
