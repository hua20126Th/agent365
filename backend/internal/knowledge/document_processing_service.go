package knowledge

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
)

var ErrDocumentProcessing = errors.New("document is already processing")

const (
	documentParsingLeaseDuration = 3 * time.Minute
	documentParsingRenewInterval = 1 * time.Minute
)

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

// newDocumentOperationToken 生成当前操作唯一令牌。
func newDocumentOperationToken() (string, error) {
	data := make([]byte, 32)

	if _, err := rand.Read(data); err != nil {
		return "", fmt.Errorf("generate operation token: %w", err)
	}

	return hex.EncodeToString(data), nil
}

// runWithParsingLock 在文档操作锁保护下执行解析。
func (s *DocumentProcessingService) runWithParsingLock(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	documentID uint64,
	fn func(context.Context) error,
) error {
	token, err := newDocumentOperationToken()
	if err != nil {
		return err
	}

	// 1. 获取解析操作锁。
	if err := s.documents.AcquireOperation(
		ctx,
		tenantID,
		kbID,
		documentID,
		DocumentOperationParsing,
		token,
		documentParsingLeaseDuration,
	); err != nil {
		return fmt.Errorf("acquire document parsing lock: %w", err)
	}

	// 2. 创建可取消的解析上下文。
	opCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	stopHeartbeat := make(chan struct{})
	heartbeatDone := make(chan struct{})
	heartbeatErr := make(chan error, 1)

	// 3. 定期续期，防止正常解析期间租约过期。
	go func() {
		defer close(heartbeatDone)

		ticker := time.NewTicker(documentParsingRenewInterval)
		defer ticker.Stop()

		for {
			select {
			case <-stopHeartbeat:
				return

			case <-opCtx.Done():
				return

			case <-ticker.C:
				err := s.documents.RenewOperation(
					opCtx,
					tenantID,
					kbID,
					documentID,
					token,
					documentParsingLeaseDuration,
				)

				if err != nil {
					heartbeatErr <- fmt.Errorf(
						"renew document parsing lock: %w",
						err,
					)
					cancel()
					return
				}
			}
		}
	}()

	// 4. 执行真正的文档解析。
	runErr := fn(opCtx)

	// 5. 停止续期，并等待续期协程退出。
	close(stopHeartbeat)
	<-heartbeatDone

	var renewErr error

	select {
	case renewErr = <-heartbeatErr:
	default:
	}

	cancel()

	// 6. 释放操作锁。
	// 使用独立上下文，避免原解析上下文已取消导致锁无法释放。
	releaseCtx, releaseCancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer releaseCancel()

	releaseErr := s.documents.ReleaseOperation(
		releaseCtx,
		tenantID,
		kbID,
		documentID,
		token,
	)

	if runErr != nil && renewErr != nil {
		runErr = errors.Join(runErr, renewErr)
	} else if runErr == nil && renewErr != nil {
		runErr = renewErr
	}

	if runErr != nil && releaseErr != nil {
		return errors.Join(
			runErr,
			fmt.Errorf("release document parsing lock: %w", releaseErr),
		)
	}

	if runErr != nil {
		return runErr
	}

	if releaseErr != nil {
		return fmt.Errorf(
			"release document parsing lock: %w",
			releaseErr,
		)
	}

	return nil
}

// ParseDocument 手动触发文档解析。
func (s *DocumentProcessingService) ParseDocument(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	documentID uint64,
) error {
	doc, err := s.documents.GetByID(
		ctx,
		tenantID,
		kbID,
		documentID,
	)
	if err != nil {
		return err
	}

	kb, err := s.knowledge.GetByID(ctx, tenantID, kbID)
	if err != nil {
		return err
	}

	if doc.DeletionStatus != DocumentDeletionStatusNormal {
		return ErrDocumentDeleting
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

	return s.runWithParsingLock(
		ctx,
		tenantID,
		kbID,
		documentID,
		func(opCtx context.Context) error {
			return s.processor.Process(opCtx, source, *kb)
		},
	)
}

// ReparseDocument 重新解析文档。
func (s *DocumentProcessingService) ReparseDocument(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	documentID uint64,
) error {
	return s.ParseDocument(
		ctx,
		tenantID,
		kbID,
		documentID,
	)
}

// GetParseStatus 查询解析状态。
func (s *DocumentProcessingService) GetParseStatus(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	documentID uint64,
) (*KnowledgeDocument, error) {
	return s.documents.GetByID(
		ctx,
		tenantID,
		kbID,
		documentID,
	)
}

// ListChunks 查询文档分块。
func (s *DocumentProcessingService) ListChunks(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	documentID uint64,
	page int,
	pageSize int,
) ([]DocumentChunk, int64, error) {
	// 先校验文档归属。
	_, err := s.documents.GetByID(
		ctx,
		tenantID,
		kbID,
		documentID,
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
			tenantID,
			kbID,
			documentID,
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
