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

	"gorm.io/gorm"
)

const MaxDocumentSize int64 = 20 * 1024 * 1024

type DocumentService struct {
	repo    *DocumentRepository
	kbRepo  *Repository
	storage FileStorage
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
		FileSize:        size,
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

func (s *DocumentService) Delete(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	docID uint64,
) error {
	doc, err := s.repo.GetByID(
		ctx, tenantID, kbID, docID,
	)
	if err != nil {
		return err
	}

	if err := s.repo.Delete(
		ctx, tenantID, kbID, docID,
	); err != nil {
		return err
	}

	// 数据库软删除成功后，再清理本地文件。
	// 清理失败时记录日志，后续可加入异步补偿任务。
	if err := s.storage.Delete(ctx, doc.FileURL); err != nil {
		log.Printf(
			"document storage cleanup failed: document_id=%d error=%v",
			docID, err,
		)
	}

	return nil
}

var _ = gorm.ErrRecordNotFound
