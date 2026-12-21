package knowledge

import (
	"bytes"
	"errors"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type DocumentHandler struct {
	service *DocumentService
}

func NewDocumentHandler(service *DocumentService) *DocumentHandler {
	return &DocumentHandler{service: service}
}

func parsePathID(c *gin.Context, key string) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param(key), 10, 64)
	return id, err == nil && id > 0
}

func (h *DocumentHandler) Upload(c *gin.Context) {
	tenantID, ok := contextUint64(c, "tenant_id")
	if !ok {
		fail(c, http.StatusUnauthorized, "身份信息无效")
		return
	}

	kbID, ok := parsePathID(c, "id")
	if !ok {
		fail(c, http.StatusBadRequest, "知识库 ID 不正确")
		return
	}

	c.Request.Body = http.MaxBytesReader(
		c.Writer,
		c.Request.Body,
		MaxDocumentSize+(1<<20),
	)

	fh, err := c.FormFile("file")
	if err != nil {
		fail(c, http.StatusBadRequest, "请上传 file 文件")
		return
	}

	if fh.Size <= 0 || fh.Size > MaxDocumentSize {
		fail(c, http.StatusBadRequest, "文件大小必须大于 0 且不超过 20MB")
		return
	}

	filename := filepath.Base(fh.Filename)
	ext := strings.ToLower(filepath.Ext(filename))

	if filename == "." || filename == "" {
		fail(c, http.StatusBadRequest, "文件名称不正确")
		return
	}

	file, err := fh.Open()
	if err != nil {
		fail(c, http.StatusInternalServerError, "文件读取失败")
		return
	}
	defer file.Close()

	switch ext {
	case ".pdf":
		header := make([]byte, 512)
		n, readErr := io.ReadFull(file, header)

		if readErr != nil &&
			readErr != io.EOF &&
			readErr != io.ErrUnexpectedEOF {
			fail(c, http.StatusBadRequest, "文件读取失败")
			return
		}

		header = header[:n]

		if !bytes.HasPrefix(header, []byte("%PDF-")) {
			fail(c, http.StatusBadRequest, "PDF 文件格式不正确")
			return
		}

	case ".docx":
		header := make([]byte, 4)
		n, readErr := io.ReadFull(file, header)

		if readErr != nil || n != 4 ||
			!bytes.Equal(header, []byte{'P', 'K', 3, 4}) {
			fail(c, http.StatusBadRequest, "DOCX 文件格式不正确")
			return
		}

	case ".txt", ".md":
		// 读取完整文本文件
		content, readErr := io.ReadAll(file)
		if readErr != nil {
			fail(c, http.StatusBadRequest, "文件读取失败")
			return
		}

		// 移除 UTF-8 BOM
		content = bytes.TrimPrefix(
			content,
			[]byte{0xEF, 0xBB, 0xBF},
		)

		// 校验 UTF-8 编码和空字节
		if !utf8.Valid(content) ||
			bytes.IndexByte(content, 0) >= 0 {
			fail(c, http.StatusBadRequest, "文本文件编码不正确")
			return
		}

	default:
		fail(c, http.StatusBadRequest, "只支持 PDF、DOCX、TXT、MD")
		return
	}

	// 重要：重新定位到文件开头，保证 Service 能读取完整文件
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		fail(c, http.StatusInternalServerError, "文件读取失败")
		return
	}

	doc, err := h.service.Upload(
		c.Request.Context(),
		tenantID,
		kbID,
		filename,
		file,
	)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			fail(c, http.StatusNotFound, "知识库不存在")
			return
		}

		fail(c, http.StatusBadRequest, err.Error())
		return
	}

	success(c, doc)
}

func (h *DocumentHandler) List(c *gin.Context) {
	tenantID, ok := contextUint64(c, "tenant_id")
	if !ok {
		fail(c, http.StatusUnauthorized, "身份信息无效")
		return
	}

	kbID, ok := parsePathID(c, "id")
	if !ok {
		fail(c, http.StatusBadRequest, "知识库 ID 不正确")
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "10"))

	docs, total, err := h.service.List(
		c.Request.Context(),
		tenantID,
		kbID,
		page,
		pageSize,
	)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		fail(c, http.StatusNotFound, "知识库不存在")
		return
	}

	if err != nil {
		fail(c, http.StatusInternalServerError, "查询文档失败")
		return
	}

	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 10
	}
	if pageSize > 100 {
		pageSize = 100
	}

	success(c, gin.H{
		"items":     docs,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

func (h *DocumentHandler) Get(c *gin.Context) {
	tenantID, ok := contextUint64(c, "tenant_id")
	if !ok {
		fail(c, http.StatusUnauthorized, "身份信息无效")
		return
	}

	kbID, ok1 := parsePathID(c, "id")
	docID, ok2 := parsePathID(c, "document_id")
	if !ok1 || !ok2 {
		fail(c, http.StatusBadRequest, "ID 不正确")
		return
	}

	doc, err := h.service.Get(
		c.Request.Context(), tenantID, kbID, docID,
	)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		fail(c, http.StatusNotFound, "文档不存在")
		return
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询文档失败")
		return
	}

	success(c, doc)
}

func (h *DocumentHandler) Download(c *gin.Context) {
	tenantID, ok := contextUint64(c, "tenant_id")
	if !ok {
		fail(c, http.StatusUnauthorized, "身份信息无效")
		return
	}

	kbID, ok1 := parsePathID(c, "id")
	docID, ok2 := parsePathID(c, "document_id")
	if !ok1 || !ok2 {
		fail(c, http.StatusBadRequest, "ID 不正确")
		return
	}

	doc, err := h.service.Get(
		c.Request.Context(), tenantID, kbID, docID,
	)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		fail(c, http.StatusNotFound, "文档不存在")
		return
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询文档失败")
		return
	}

	storage, ok := h.service.storage.(FileStorage)
	if !ok {
		fail(c, http.StatusInternalServerError, "文件存储不可用")
		return
	}

	reader, err := storage.Open(
		c.Request.Context(), doc.FileURL,
	)
	if err != nil {
		fail(c, http.StatusNotFound, "文件不存在")
		return
	}
	defer reader.Close()

	contentType := mime.TypeByExtension(
		filepath.Ext(doc.Filename),
	)
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	disposition := mime.FormatMediaType(
		"attachment",
		map[string]string{"filename": doc.Filename},
	)

	c.DataFromReader(
		http.StatusOK,
		int64(doc.FileSize),
		contentType,
		reader,
		map[string]string{
			"Content-Disposition": disposition,
		},
	)
}

func (h *DocumentHandler) Delete(c *gin.Context) {
	tenantID, ok := contextUint64(c, "tenant_id")
	if !ok {
		fail(c, http.StatusUnauthorized, "身份信息无效")
		return
	}

	kbID, ok1 := parsePathID(c, "id")
	docID, ok2 := parsePathID(c, "document_id")
	if !ok1 || !ok2 {
		fail(c, http.StatusBadRequest, "ID 不正确")
		return
	}

	task, err := h.service.DeleteWithTask(
		c.Request.Context(),
		tenantID,
		kbID,
		docID,
	)

	if errors.Is(err, gorm.ErrRecordNotFound) {
		fail(c, http.StatusNotFound, "文档不存在")
		return
	}

	if errors.Is(err, ErrDocumentDeleting) ||
		errors.Is(err, ErrDocumentOperationInProgress) ||
		errors.Is(err, ErrDocumentProcessing) {
		fail(c, http.StatusConflict, err.Error())
		return
	}

	if err != nil {
		// 如果任务已经创建，向调用方返回任务 ID，便于后续排查和重试。
		if task != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":            1,
				"message":         "文档清理失败",
				"cleanup_task_id": task.ID,
				"document_id":     docID,
				"error":           err.Error(),
			})
			return
		}

		fail(c, http.StatusInternalServerError, "创建文档清理任务失败: "+err.Error())
		return
	}

	success(c, gin.H{
		"id":              docID,
		"cleanup_task_id": task.ID,
		"status":          "completed",
	})
}
