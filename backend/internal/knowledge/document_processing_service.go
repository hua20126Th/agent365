package knowledge

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

var ErrDocumentProcessing = errors.New("document is already processing")

type DocumentProcessingService struct {
	documents *DocumentRepository
	knowledge *Repository
	chunks    *ChunkRepository
	processor *DocumentProcessor
}

func NewDocumentProcessingService(
	db *gorm.DB,
	storage FileStorage,
) *DocumentProcessingService {
	documentRepo := NewDocumentRepository(db)
	knowledgeRepo := NewRepository(db)
	chunkRepo := NewChunkRepository(db)

	registry := NewDefaultParserRegistry()
	cleaner := NewTextCleaner()

	processor := NewDocumentProcessor(
		storage,
		registry,
		cleaner,
		chunkRepo,
		documentRepo,
	)

	return &DocumentProcessingService{
		documents: documentRepo,
		knowledge: knowledgeRepo,
		chunks:    chunkRepo,
		processor: processor,
	}
}

// ParseDocument 手动触发文档解析
func (s *DocumentProcessingService) ParseDocument(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	documentID uint64,
) error {
	doc, err := s.documents.GetByID(
		ctx, tenantID, kbID, documentID,
	)
	if err != nil {
		return err
	}

	kb, err := s.knowledge.GetByID(ctx, tenantID, kbID)
	if err != nil {
		return err
	}

	if doc.Status == DocumentStatusProcessing {
		return ErrDocumentProcessing
	}

	source := DocumentSource{
		ID:              doc.ID,
		TenantID:        doc.TenantID,
		KnowledgeBaseID: doc.KnowledgeBaseID,
		Filename:        doc.Filename,
		FileURL:         doc.FileURL,
	}

	return s.processor.Process(ctx, source, *kb)
}

// ReparseDocument 重新解析文档
func (s *DocumentProcessingService) ReparseDocument(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	documentID uint64,
) error {
	doc, err := s.documents.GetByID(
		ctx, tenantID, kbID, documentID,
	)
	if err != nil {
		return err
	}

	if doc.Status == DocumentStatusProcessing {
		return ErrDocumentProcessing
	}

	return s.ParseDocument(ctx, tenantID, kbID, documentID)
}

// GetParseStatus 查询解析状态
func (s *DocumentProcessingService) GetParseStatus(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	documentID uint64,
) (*KnowledgeDocument, error) {
	return s.documents.GetByID(
		ctx, tenantID, kbID, documentID,
	)
}

// ListChunks 查询文档分块
func (s *DocumentProcessingService) ListChunks(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	documentID uint64,
	page int,
	pageSize int,
) ([]DocumentChunk, int64, error) {
	// 先校验文档归属
	_, err := s.documents.GetByID(
		ctx, tenantID, kbID, documentID,
	)
	if err != nil {
		return nil, 0, err
	}

	if page < 1 {
		page = 1
	}

	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	var chunks []DocumentChunk
	var total int64

	query := s.chunks.db.WithContext(ctx).
		Model(&DocumentChunk{}).
		Where(
			"tenant_id = ? AND knowledge_base_id = ? AND document_id = ?",
			tenantID, kbID, documentID,
		)

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	err = query.
		Order("chunk_index ASC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&chunks).Error

	if err != nil {
		return nil, 0, err
	}

	if chunks == nil {
		chunks = []DocumentChunk{}
	}

	return chunks, total, nil
}
