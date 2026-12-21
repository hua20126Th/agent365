package knowledge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"
)

type DocumentSource struct {
	ID              uint64
	TenantID        uint64
	KnowledgeBaseID uint64
	Filename        string
	FileURL         string
}

type DocumentStatusUpdater interface {
	UpdateProcessingStatus(
		ctx context.Context,
		tenantID uint64,
		documentID uint64,
		status int8,
		errorMessage string,
	) error
}

type DocumentProcessor struct {
	storage   FileStorage
	registry  *ParserRegistry
	cleaner   *TextCleaner
	chunks    *ChunkRepository
	documents DocumentStatusUpdater
}

func NewDocumentProcessor(
	storage FileStorage,
	registry *ParserRegistry,
	cleaner *TextCleaner,
	chunks *ChunkRepository,
	documents DocumentStatusUpdater,
) *DocumentProcessor {
	return &DocumentProcessor{
		storage:   storage,
		registry:  registry,
		cleaner:   cleaner,
		chunks:    chunks,
		documents: documents,
	}
}

func (p *DocumentProcessor) Process(
	ctx context.Context,
	doc DocumentSource,
	kb KnowledgeBase,
) error {
	if doc.ID == 0 || doc.TenantID == 0 ||
		doc.KnowledgeBaseID == 0 {
		return errors.New("invalid document identity")
	}

	if doc.TenantID != kb.TenantID ||
		doc.KnowledgeBaseID != kb.ID {
		return errors.New("document knowledge base mismatch")
	}

	if err := p.documents.UpdateProcessingStatus(
		ctx,
		doc.TenantID,
		doc.ID,
		DocumentStatusProcessing,
		"",
	); err != nil {
		return fmt.Errorf("update processing status: %w", err)
	}

	if err := p.processContent(ctx, doc, kb); err != nil {
		statusCtx, cancel := context.WithTimeout(
			context.Background(),
			5*time.Second,
		)
		defer cancel()

		statusErr := p.documents.UpdateProcessingStatus(
			statusCtx,
			doc.TenantID,
			doc.ID,
			DocumentStatusFailed,
			err.Error(),
		)

		if statusErr != nil {
			return fmt.Errorf(
				"process document: %v; update failure status: %w",
				err,
				statusErr,
			)
		}

		return err
	}

	if err := p.documents.UpdateProcessingStatus(
		ctx,
		doc.TenantID,
		doc.ID,
		DocumentStatusCompleted,
		"",
	); err != nil {
		return fmt.Errorf("update completed status: %w", err)
	}

	return nil
}

func (p *DocumentProcessor) processContent(
	ctx context.Context,
	doc DocumentSource,
	kb KnowledgeBase,
) error {
	parser, err := p.registry.Get(doc.Filename)
	if err != nil {
		return err
	}

	reader, err := p.storage.Open(ctx, doc.FileURL)
	if err != nil {
		return fmt.Errorf("open document: %w", err)
	}
	defer reader.Close()

	content, err := parser.Parse(ctx, reader)
	if err != nil {
		return fmt.Errorf("parse document: %w", err)
	}

	if err := ctx.Err(); err != nil {
		return err
	}
	content = p.cleaner.Clean(content)

	if content == "" {
		return errors.New("document contains no extractable text")
	}

	options := ChunkOptions{
		ChunkSize:    kb.ChunkSize,
		ChunkOverlap: kb.ChunkOverlap,
		MinChunkSize: 50,
	}

	chunker, err := NewChunker(options)
	if err != nil {
		return fmt.Errorf("create chunker: %w", err)
	}

	parts, err := chunker.Split(content)
	if err != nil {
		return fmt.Errorf("split document: %w", err)
	}

	if len(parts) == 0 {
		return errors.New("no chunks generated")
	}

	chunks := make([]DocumentChunk, 0, len(parts))

	for _, part := range parts {
		if err := ctx.Err(); err != nil {
			return err
		}

		hash := sha256.Sum256([]byte(part.Content))

		chunks = append(chunks, DocumentChunk{
			ChunkIndex:  uint32(part.Index),
			Content:     part.Content,
			CharCount:   uint32(utf8.RuneCountInString(part.Content)),
			TokenCount:  0,
			ContentHash: hex.EncodeToString(hash[:]),
			Status:      ChunkStatusPending,
		})
	}

	if err := p.chunks.ReplaceByDocument(
		ctx,
		doc.TenantID,
		doc.KnowledgeBaseID,
		doc.ID,
		chunks,
	); err != nil {
		return fmt.Errorf("save document chunks: %w", err)
	}

	return nil
}
