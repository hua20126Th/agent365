package knowledge

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type TenantIDResolver func(*gin.Context) (uint64, error)

type DocumentProcessingHandler struct {
	service       *DocumentProcessingService
	resolveTenant TenantIDResolver
}

func NewDocumentProcessingHandler(
	service *DocumentProcessingService,
	resolver TenantIDResolver,
) *DocumentProcessingHandler {
	return &DocumentProcessingHandler{
		service:       service,
		resolveTenant: resolver,
	}
}

func (h *DocumentProcessingHandler) parseIDs(
	c *gin.Context,
) (uint64, uint64, uint64, error) {
	kbID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || kbID == 0 {
		return 0, 0, 0, errors.New("invalid knowledge base ID")
	}

	documentID, err := strconv.ParseUint(c.Param("document_id"), 10, 64)
	if err != nil || documentID == 0 {
		return 0, 0, 0, errors.New("invalid document ID")
	}

	tenantID, err := h.resolveTenant(c)
	if err != nil || tenantID == 0 {
		return 0, 0, 0, errors.New("unauthorized tenant")
	}

	return tenantID, kbID, documentID, nil
}

func writeProcessingError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": "document or knowledge base not found",
		})

	case errors.Is(err, ErrDocumentProcessing):
		c.JSON(http.StatusConflict, gin.H{
			"code":    409,
			"message": err.Error(),
		})

	default:
		log.Printf("document processing failed: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "文档处理失败，请查看服务端日志",
		})
	}
}

// POST /parse
func (h *DocumentProcessingHandler) Parse(c *gin.Context) {
	tenantID, kbID, documentID, err := h.parseIDs(c)
	if err != nil {
		status := http.StatusBadRequest
		if err.Error() == "unauthorized tenant" {
			status = http.StatusUnauthorized
		}
		c.JSON(status, gin.H{"code": status, "message": err.Error()})
		return
	}

	err = h.service.ParseDocument(
		c.Request.Context(),
		tenantID,
		kbID,
		documentID,
	)
	if err != nil {
		writeProcessingError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "document parsed successfully",
		"data": gin.H{
			"document_id": documentID,
			"status":      DocumentStatusCompleted,
		},
	})
}

// POST /reparse
func (h *DocumentProcessingHandler) Reparse(c *gin.Context) {
	tenantID, kbID, documentID, err := h.parseIDs(c)
	if err != nil {
		status := http.StatusBadRequest
		if err.Error() == "unauthorized tenant" {
			status = http.StatusUnauthorized
		}
		c.JSON(status, gin.H{"code": status, "message": err.Error()})
		return
	}

	err = h.service.ReparseDocument(
		c.Request.Context(),
		tenantID,
		kbID,
		documentID,
	)
	if err != nil {
		writeProcessingError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "document reparsed successfully",
		"data": gin.H{
			"document_id": documentID,
			"status":      DocumentStatusCompleted,
		},
	})
}

// GET /chunks
func (h *DocumentProcessingHandler) ListChunks(c *gin.Context) {
	tenantID, kbID, documentID, err := h.parseIDs(c)
	if err != nil {
		status := http.StatusBadRequest
		if err.Error() == "unauthorized tenant" {
			status = http.StatusUnauthorized
		}
		c.JSON(status, gin.H{"code": status, "message": err.Error()})
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	chunks, total, err := h.service.ListChunks(
		c.Request.Context(),
		tenantID,
		kbID,
		documentID,
		page,
		pageSize,
	)
	if err != nil {
		writeProcessingError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": gin.H{
			"items":     chunks,
			"total":     total,
			"page":      page,
			"page_size": pageSize,
		},
	})
}

// GET /parse-status
func (h *DocumentProcessingHandler) GetParseStatus(c *gin.Context) {
	tenantID, kbID, documentID, err := h.parseIDs(c)
	if err != nil {
		status := http.StatusBadRequest
		if err.Error() == "unauthorized tenant" {
			status = http.StatusUnauthorized
		}
		c.JSON(status, gin.H{"code": status, "message": err.Error()})
		return
	}

	doc, err := h.service.GetParseStatus(
		c.Request.Context(),
		tenantID,
		kbID,
		documentID,
	)
	if err != nil {
		writeProcessingError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": gin.H{
			"document_id":   doc.ID,
			"status":        doc.Status,
			"error_message": doc.ErrorMessage,
			"updated_at":    doc.UpdatedAt,
		},
	})
}
