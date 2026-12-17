package provider

import "errors"

var (
	// ErrInvalidRequest 请求参数无效。
	ErrInvalidRequest = errors.New("invalid model request")

	// ErrModelNotFound 模型不存在。
	ErrModelNotFound = errors.New("model not found")

	// ErrProviderNotFound Provider 不存在。
	ErrProviderNotFound = errors.New("provider not found")

	// ErrUnsupportedModelType 不支持的模型类型。
	ErrUnsupportedModelType = errors.New("unsupported model type")

	// ErrModelDisabled 模型已禁用。
	ErrModelDisabled = errors.New("model is disabled")

	// ErrUpstreamAuth 上游模型认证失败。
	ErrUpstreamAuth = errors.New("upstream authentication failed")

	// ErrUpstreamRateLimit 上游请求频率超限。
	ErrUpstreamRateLimit = errors.New("upstream rate limit exceeded")

	// ErrUpstreamFailed 上游调用失败。
	ErrUpstreamFailed = errors.New("upstream model call failed")

	// ErrEmptyResponse 模型没有返回有效结果。
	ErrEmptyResponse = errors.New("empty model response")

	// ErrDimensionMismatch 向量维度不一致。
	ErrDimensionMismatch = errors.New("embedding dimension mismatch")
)
