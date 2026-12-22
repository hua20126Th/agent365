package knowledge

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"gorm.io/gorm"
)

type EmbeddingModelInfo struct {
	ID        uint64
	ModelCode string
	ModelType string
	Status    int8
}

type EmbeddingModelResolver interface {
	ResolveEmbeddingModel(
		ctx context.Context,
		tenantID uint64,
		modelID uint64,
	) (*EmbeddingModelInfo, error)
}

type Service struct {
	repo            *Repository
	embeddingModels EmbeddingModelResolver
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func NewServiceWithEmbeddingModelResolver(
	repo *Repository,
	resolver EmbeddingModelResolver,
) *Service {
	return &Service{
		repo:            repo,
		embeddingModels: resolver,
	}
}

var collectionPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{2,63}$`)

func (s *Service) Create(
	ctx context.Context,
	tenantID uint64,
	userID uint64,
	req CreateKnowledgeBaseRequest,
) (*KnowledgeBase, error) {
	if s.embeddingModels == nil {
		return nil, errors.New("Embedding 模型查询服务未配置")
	}

	if req.EmbeddingModelID == 0 {
		return nil, errors.New("必须选择 Embedding 模型")
	}

	embeddingModel, err := s.embeddingModels.ResolveEmbeddingModel(
		ctx,
		tenantID,
		req.EmbeddingModelID,
	)
	if err != nil {
		return nil, fmt.Errorf("查询 Embedding 模型失败: %w", err)
	}

	if embeddingModel == nil {
		return nil, errors.New("Embedding 模型不存在")
	}

	if embeddingModel.ID != req.EmbeddingModelID {
		return nil, errors.New("Embedding 模型 ID 不匹配")
	}

	if embeddingModel.ModelType != "embedding" {
		return nil, errors.New("所选模型不是 Embedding 模型")
	}

	if embeddingModel.Status != 1 {
		return nil, errors.New("所选 Embedding 模型未启用")
	}

	req.Name = strings.TrimSpace(req.Name)

	if req.Name == "" {
		return nil, errors.New("知识库名称不能为空")
	}

	if tenantID == 0 || userID == 0 {
		return nil, errors.New("用户身份无效")
	}

	if req.ChunkSize == 0 {
		req.ChunkSize = 512
	}

	if req.ChunkOverlap == 0 {
		req.ChunkOverlap = 50
	}

	if req.ChunkSize < 1 || req.ChunkSize > 8192 {
		return nil, errors.New("chunk_size 必须在 1 到 8192 之间")
	}

	if req.ChunkOverlap < 0 ||
		req.ChunkOverlap >= req.ChunkSize {
		return nil, errors.New("chunk_overlap 必须小于 chunk_size")
	}

	collection := strings.TrimSpace(req.VectorCollection)

	if collection == "" {
		suffix := make([]byte, 4)
		if _, err := rand.Read(suffix); err != nil {
			return nil, err
		}
		collection = fmt.Sprintf("kb_t%d_%s", tenantID, hex.EncodeToString(suffix))
	}

	if !collectionPattern.MatchString(collection) {
		return nil, errors.New("vector_collection 格式不正确")
	}

	exists, err := s.repo.CollectionExists(
		ctx, tenantID, collection,
	)
	if err != nil {
		return nil, err
	}

	if exists {
		return nil, errors.New("向量集合名称已存在")
	}

	item := &KnowledgeBase{
		TenantID:         tenantID,
		Name:             req.Name,
		Description:      req.Description,
		EmbeddingModel:   embeddingModel.ModelCode,
		EmbeddingModelID: embeddingModel.ID,
		VectorCollection: collection,
		ChunkSize:        req.ChunkSize,
		ChunkOverlap:     req.ChunkOverlap,
		Status:           1,
		CreatedBy:        userID,
	}

	if err := s.repo.Create(ctx, item); err != nil {
		return nil, err
	}

	return item, nil
}

func (s *Service) Get(
	ctx context.Context,
	tenantID uint64,
	id uint64,
) (*KnowledgeBase, error) {
	return s.repo.GetByID(ctx, tenantID, id)
}

func (s *Service) List(
	ctx context.Context,
	tenantID uint64,
	req KnowledgeBaseListRequest,
) (*KnowledgeBaseListResponse, error) {
	if req.Page < 1 {
		req.Page = 1
	}

	if req.PageSize < 1 {
		req.PageSize = 10
	}

	if req.PageSize > 100 {
		req.PageSize = 100
	}

	items, total, err := s.repo.List(ctx, tenantID, req)
	if err != nil {
		return nil, err
	}

	return &KnowledgeBaseListResponse{
		Items:    items,
		Total:    total,
		Page:     req.Page,
		PageSize: req.PageSize,
	}, nil
}

func (s *Service) Update(
	ctx context.Context,
	tenantID uint64,
	id uint64,
	req UpdateKnowledgeBaseRequest,
) error {
	req.Name = strings.TrimSpace(req.Name)

	if req.Name == "" {
		return errors.New("知识库名称不能为空")
	}

	if req.ChunkSize < 1 || req.ChunkSize > 8192 {
		return errors.New("chunk_size 必须在 1 到 8192 之间")
	}

	if req.ChunkOverlap < 0 ||
		req.ChunkOverlap >= req.ChunkSize {
		return errors.New("chunk_overlap 必须小于 chunk_size")
	}

	return s.repo.Update(ctx, tenantID, id, map[string]interface{}{
		"name":          req.Name,
		"description":   req.Description,
		"chunk_size":    req.ChunkSize,
		"chunk_overlap": req.ChunkOverlap,
	})
}

func (s *Service) UpdateStatus(
	ctx context.Context,
	tenantID uint64,
	id uint64,
	status int8,
) error {
	if status != 0 && status != 1 {
		return errors.New("状态值不正确")
	}

	return s.repo.Update(
		ctx, tenantID, id,
		map[string]interface{}{"status": status},
	)
}

func (s *Service) Delete(
	ctx context.Context,
	tenantID uint64,
	id uint64,
) error {
	_, err := s.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		return err
	}

	return s.repo.Delete(ctx, tenantID, id)
}
