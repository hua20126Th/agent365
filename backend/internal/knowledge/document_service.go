package knowledge

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"strings"
)

const MaxDocumentSize int64 = 20 * 1024 * 1024

type DocumentService struct {
	repo           *DocumentRepository
	kbRepo         *Repository
	storage        FileStorage
	cleanupService *DocumentCleanupService
}

func NewDocumentService(
	repo *DocumentRepository,
	kbRepo *Repository,
	storage FileStorage,
) *DocumentService {
	return &DocumentService{
		repo:    repo,
		kbRepo:  kbRepo,
		storage: storage,
	}
}

// SetCleanupService 注入文档清理服务。
func (s *DocumentService) SetCleanupService(
	cleanupService *DocumentCleanupService,
) {
	s.cleanupService = cleanupService
}

func (s *DocumentService) Upload(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	filename string,
	src interface{ Read([]byte) (int, error) },
) (*KnowledgeDocument, error) {
	kb, err := s.kbRepo.GetByID(ctx, tenantID, kbID)
	if err != nil {
		return nil, err
	}

	if kb.Status != 1 {
		return nil, errors.New("知识库已禁用")
	}

	ext := strings.ToLower(filepath.Ext(filename))

	allowed := map[string]bool{
		".pdf":  true,
		".docx": true,
		".txt":  true,
		".md":   true,
	}

	if !allowed[ext] {
		return nil, errors.New("不支持的文件格式")
	}

	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return nil, err
	}

	key := fmt.Sprintf(
		"%d/%d/%s%s",
		tenantID,
		kbID,
		hex.EncodeToString(random),
		ext,
	)

	size, hash, err := s.storage.Save(
		ctx, key, src, MaxDocumentSize,
	)
	if err != nil {
		return nil, err
	}

	doc := &KnowledgeDocument{
		TenantID:        tenantID,
		KnowledgeBaseID: kbID,
		Filename:        filepath.Base(filename),
		FileType:        strings.TrimPrefix(ext, "."),
		FileSize:        uint64(size),
		FileURL:         key,
		FileHash:        hash,
		Status:          0,
	}

	if err := s.repo.Create(ctx, doc); err != nil {
		if deleteErr := s.storage.Delete(context.Background(), key); deleteErr != nil {
			log.Printf("cleanup uploaded file failed: %v", deleteErr)
		}
		return nil, err
	}

	return doc, nil
}

func (s *DocumentService) Get(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	docID uint64,
) (*KnowledgeDocument, error) {
	return s.repo.GetByID(ctx, tenantID, kbID, docID)
}

func (s *DocumentService) List(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	page int,
	pageSize int,
) ([]KnowledgeDocument, int64, error) {
	if _, err := s.kbRepo.GetByID(ctx, tenantID, kbID); err != nil {
		return nil, 0, err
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

	return s.repo.List(
		ctx, tenantID, kbID, page, pageSize,
	)
}

// Delete 保留原有方法签名，统一走清理任务。
func (s *DocumentService) Delete(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	docID uint64,
) error {
	_, err := s.DeleteWithTask(ctx, tenantID, kbID, docID)
	return err
}

// DeleteWithTask 创建并执行文档清理任务。
func (s *DocumentService) DeleteWithTask(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	docID uint64,
) (*KnowledgeCleanupTask, error) {
	if s.cleanupService == nil {
		return nil, errors.New("document cleanup service is not configured")
	}

	// 创建任务、保存 Chunk 快照、标记文档 deleting。
	task, err := s.cleanupService.tasks.CreateDeleteTask(
		ctx,
		tenantID,
		kbID,
		docID,
	)
	if err != nil {
		return nil, err
	}

	// 同步执行清理。
	if err := s.cleanupService.Execute(ctx, tenantID, task.ID); err != nil {
		return task, fmt.Errorf(
			"document cleanup task %d failed: %w",
			task.ID,
			err,
		)
	}

	return task, nil
}
