package provider

import "context"

// ChatModel 统一对话模型接口。
type ChatModel interface {
	Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error)

	// ChatStream 用于流式输出。
	ChatStream(
		ctx context.Context,
		req *ChatRequest,
		onContent func(string) error,
	) error
}

// EmbeddingModel 统一向量化模型接口。
type EmbeddingModel interface {
	Embed(
		ctx context.Context,
		req *EmbeddingRequest,
	) (*EmbeddingResponse, error)
}

// RerankModel 统一重排序模型接口。
type RerankModel interface {
	Rerank(
		ctx context.Context,
		req *RerankRequest,
	) (*RerankResponse, error)
}
