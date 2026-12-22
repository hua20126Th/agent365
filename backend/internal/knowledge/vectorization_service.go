package knowledge

import (
	"context"
	"errors"
	"fmt"
	"time"

	"agent-365/backend/internal/qdrant"

	"gorm.io/gorm"
)

const (
	DefaultVectorizeBatchSize = 32
	MaxVectorizeBatchSize     = 64
)

// EmbeddingFunc 由 server 层注入现有 EmbeddingRuntimeService。
type EmbeddingFunc func(
	ctx context.Context,
	tenantID uint64,
	modelID uint64,
	texts []string,
) ([][]float64, error)

// VectorWriter 抽象 Qdrant 写入能力，方便单元测试。
type VectorWriter interface {
	UpsertPoints(ctx context.Context, points []qdrant.Point) error
}

type VectorizationService struct {
	knowledgeBases *Repository
	documents      *DocumentRepository
	chunks         *ChunkRepository
	embed          EmbeddingFunc
	vectors        VectorWriter
}

type VectorizeOptions struct {
	BatchSize   int
	RetryFailed bool
}

type VectorizeResult struct {
	DocumentID uint64 `json:"document_id"`
	Total      int    `json:"total"`
	Completed  int    `json:"completed"`
	Failed     int    `json:"failed"`
	Retried    int64  `json:"retried"`
}

func NewVectorizationService(
	db *gorm.DB,
	vectors VectorWriter,
	embed EmbeddingFunc,
) *VectorizationService {
	return &VectorizationService{
		knowledgeBases: NewRepository(db),
		documents:      NewDocumentRepository(db),
		chunks:         NewChunkRepository(db),
		vectors:        vectors,
		embed:          embed,
	}
}

// VectorizeDocument 在文档操作锁保护下执行向量化。
func (s *VectorizationService) VectorizeDocument(
	ctx context.Context,
	tenantID, kbID, documentID uint64,
	options VectorizeOptions,
) (*VectorizeResult, error) {
	if tenantID == 0 || kbID == 0 || documentID == 0 {
		return nil, errors.New("invalid document identity")
	}

	if s.knowledgeBases == nil || s.documents == nil ||
		s.chunks == nil || s.vectors == nil || s.embed == nil {
		return nil, errors.New("vectorization dependencies are not configured")
	}

	// 1. 生成独立操作令牌。
	token, err := newDocumentOperationToken()
	if err != nil {
		return nil, err
	}

	// 2. 获取文档向量化锁。
	if err := s.documents.AcquireOperation(
		ctx,
		tenantID,
		kbID,
		documentID,
		DocumentOperationVectorizing,
		token,
		documentParsingLeaseDuration,
	); err != nil {
		return nil, fmt.Errorf("acquire vectorization lock: %w", err)
	}

	// 3. 创建可取消上下文。
	opCtx, cancel := context.WithCancel(ctx)

	stopHeartbeat := make(chan struct{})
	heartbeatDone := make(chan struct{})
	heartbeatErr := make(chan error, 1)

	// 4. 定期续期。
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
						"renew vectorization lock: %w",
						err,
					)
					cancel()
					return
				}
			}
		}
	}()

	// 5. 执行原有向量化流程。
	result, runErr := s.vectorizeDocumentLocked(
		opCtx,
		tenantID,
		kbID,
		documentID,
		options,
	)

	// 6. 停止续期协程。
	close(stopHeartbeat)
	<-heartbeatDone

	var renewErr error

	select {
	case renewErr = <-heartbeatErr:
	default:
	}

	cancel()

	// 7. 使用独立上下文释放锁。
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

	// 8. 合并错误。
	var finalErr error

	if runErr != nil {
		finalErr = errors.Join(finalErr, runErr)
	}

	if renewErr != nil {
		finalErr = errors.Join(finalErr, renewErr)
	}

	if releaseErr != nil {
		finalErr = errors.Join(
			finalErr,
			fmt.Errorf("release vectorization lock: %w", releaseErr),
		)
	}

	return result, finalErr
}

// VectorizeDocument 对指定文档的 Pending Chunk 批量向量化。
func (s *VectorizationService) vectorizeDocumentLocked(
	ctx context.Context,
	tenantID, kbID, documentID uint64,
	options VectorizeOptions,
) (*VectorizeResult, error) {
	if tenantID == 0 || kbID == 0 || documentID == 0 {
		return nil, errors.New("invalid document identity")
	}
	if s.vectors == nil || s.embed == nil {
		return nil, errors.New("vectorization dependencies are not configured")
	}

	// 第一步：读取当前租户自己的知识库配置。
	kb, err := s.knowledgeBases.GetByID(ctx, tenantID, kbID)
	if err != nil {
		return nil, fmt.Errorf("get knowledge base: %w", err)
	}

	// 当前系统中 Status=1 表示启用。
	if kb.Status != 1 {
		return nil, errors.New("knowledge base is disabled")
	}

	// 知识库必须绑定有效的 Embedding 模型。
	if kb.EmbeddingModelID == 0 {
		return nil, errors.New("knowledge base has no embedding model configured")
	}

	// 第二步：读取当前租户、当前知识库下的文档。
	doc, err := s.documents.GetByID(ctx, tenantID, kbID, documentID)
	if err != nil {
		return nil, err
	}

	if doc.Status != DocumentStatusCompleted {
		return nil, errors.New("document must be parsed successfully before vectorization")
	}

	batchSize := options.BatchSize
	if batchSize <= 0 || batchSize > MaxVectorizeBatchSize {
		batchSize = DefaultVectorizeBatchSize
	}

	result := &VectorizeResult{
		DocumentID: documentID,
	}

	if options.RetryFailed {
		result.Retried, err = s.chunks.RetryFailedByDocument(
			ctx, tenantID, kbID, documentID,
		)
		if err != nil {
			return result, fmt.Errorf("reset failed chunks: %w", err)
		}
	}

	for {
		if err := ctx.Err(); err != nil {
			return result, err
		}

		batch, err := s.chunks.ClaimPendingByDocument(
			ctx,
			tenantID,
			kbID,
			documentID,
			batchSize,
		)
		if err != nil {
			return result, fmt.Errorf("claim pending chunks: %w", err)
		}

		if len(batch) == 0 {
			break
		}

		result.Total += len(batch)

		texts := make([]string, 0, len(batch))
		for _, chunk := range batch {
			texts = append(texts, chunk.Content)
		}

		// 第一步：调用租户当前配置的 Embedding 模型。
		vectors, embedErr := s.embed(
			ctx,
			tenantID,
			kb.EmbeddingModelID,
			texts,
		)

		if embedErr != nil {
			markErr := s.markBatch(
				ctx, tenantID, batch, ChunkStatusFailed,
			)
			result.Failed += len(batch)

			if markErr != nil {
				return result, errors.Join(
					fmt.Errorf("embedding failed: %w", embedErr),
					fmt.Errorf("mark chunks failed: %w", markErr),
				)
			}
			return result, fmt.Errorf("embedding failed: %w", embedErr)
		}

		if len(vectors) != len(batch) {
			markErr := s.markBatch(
				ctx, tenantID, batch, ChunkStatusFailed,
			)
			result.Failed += len(batch)

			dimensionErr := fmt.Errorf(
				"embedding result count mismatch: chunks=%d vectors=%d",
				len(batch), len(vectors),
			)
			if markErr != nil {
				return result, errors.Join(dimensionErr, markErr)
			}
			return result, dimensionErr
		}

		// 第二步：构建 Qdrant Point。
		points := make([]qdrant.Point, 0, len(batch))

		for i, chunk := range batch {
			points = append(points, qdrant.Point{
				// MySQL Chunk ID 作为 Qdrant Point ID，保证重试时幂等覆盖。
				ID:     chunk.ID,
				Vector: vectors[i],
				Payload: map[string]any{
					"tenant_id":         chunk.TenantID,
					"knowledge_base_id": chunk.KnowledgeBaseID,
					"document_id":       chunk.DocumentID,
					"chunk_id":          chunk.ID,
					"chunk_index":       chunk.ChunkIndex,
					"content_hash":      chunk.ContentHash,
				},
			})
		}

		// 第三步：写入 Qdrant。
		if err := s.vectors.UpsertPoints(ctx, points); err != nil {
			markErr := s.markBatch(
				ctx, tenantID, batch, ChunkStatusFailed,
			)
			result.Failed += len(batch)

			if markErr != nil {
				return result, errors.Join(
					fmt.Errorf("upsert qdrant points: %w", err),
					fmt.Errorf("mark chunks failed: %w", markErr),
				)
			}
			return result, fmt.Errorf("upsert qdrant points: %w", err)
		}

		// 第四步：Qdrant 写入成功后，更新 MySQL 状态。
		for _, chunk := range batch {
			if err := s.chunks.UpdateProcessingStatus(
				ctx,
				tenantID,
				chunk.ID,
				ChunkStatusCompleted,
			); err != nil {
				return result, fmt.Errorf(
					"update chunk %d completed: %w",
					chunk.ID, err,
				)
			}
			result.Completed++
		}
	}

	return result, nil
}

func (s *VectorizationService) markBatch(
	ctx context.Context,
	tenantID uint64,
	chunks []DocumentChunk,
	status int8,
) error {
	var errs []error

	for _, chunk := range chunks {
		if err := s.chunks.UpdateProcessingStatus(
			ctx, tenantID, chunk.ID, status,
		); err != nil {
			errs = append(errs, fmt.Errorf(
				"chunk %d: %w", chunk.ID, err,
			))
		}
	}

	return errors.Join(errs...)
}
