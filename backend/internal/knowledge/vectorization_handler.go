package knowledge

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type VectorizationHandler struct {
	service       *VectorizationService
	resolveTenant TenantIDResolver
}

func NewVectorizationHandler(
	service *VectorizationService,
	resolver TenantIDResolver,
) *VectorizationHandler {
	return &VectorizationHandler{
		service:       service,
		resolveTenant: resolver,
	}
}

type VectorizeRequest struct {
	ModelID     uint64 `json:"model_id"`
	BatchSize   int    `json:"batch_size"`
	RetryFailed bool   `json:"retry_failed"`
}

func (h *VectorizationHandler) Vectorize(c *gin.Context) {
	tenantID, ok := contextUint64(c, "tenant_id")
	if !ok || tenantID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code": 401, "message": "unauthorized tenant",
		})
		return
	}

	kbID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || kbID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "invalid knowledge base ID",
		})
		return
	}

	documentID, err := strconv.ParseUint(c.Param("document_id"), 10, 64)
	if err != nil || documentID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "invalid document ID",
		})
		return
	}

	var req VectorizeRequest
	if c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
			c.JSON(http.StatusBadRequest, gin.H{
				"code": 400, "message": "invalid request body",
			})
			return
		}
	}

	result, err := h.service.VectorizeDocument(
		c.Request.Context(),
		tenantID,
		kbID,
		documentID,
		VectorizeOptions{
			ModelID:     req.ModelID,
			BatchSize:   req.BatchSize,
			RetryFailed: req.RetryFailed,
		},
	)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{
				"code": 404, "message": "document not found",
			})
			return
		}

		c.JSON(http.StatusUnprocessableEntity, gin.H{
			"code":    422,
			"message": "document vectorization failed",
			"error":   err.Error(),
			"data":    result,
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "document vectorized successfully",
		"data":    result,
	})
}
