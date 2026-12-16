package modelcenter

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
)

type Service struct {
	repo   *Repository
	cipher *AESGCM
}

func NewService(repo *Repository, cipher *AESGCM) *Service {
	return &Service{
		repo:   repo,
		cipher: cipher,
	}
}

func validProviderCode(code string) bool {
	switch code {
	case ProviderDeepSeek, ProviderOpenAI, ProviderCompatible:
		return true
	default:
		return false
	}
}

func validModelType(modelType string) bool {
	switch modelType {
	case ModelTypeChat, ModelTypeEmbedding, ModelTypeRerank:
		return true
	default:
		return false
	}
}

func validBaseURL(raw string) bool {
	u, err := url.ParseRequestURI(raw)
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func toProviderItem(provider *ProviderConfig) ProviderItem {
	return ProviderItem{
		ID:           provider.ID,
		Name:         provider.Name,
		ProviderCode: provider.ProviderCode,
		BaseURL:      provider.BaseURL,
		Status:       provider.Status,
		CreatedAt:    provider.CreatedAt,
		UpdatedAt:    provider.UpdatedAt,
	}
}

// ---------------- Provider ----------------

func (s *Service) CreateProvider(
	ctx context.Context,
	input CreateProviderInput,
) (*ProviderItem, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.ProviderCode = strings.TrimSpace(strings.ToLower(input.ProviderCode))
	input.BaseURL = strings.TrimSpace(input.BaseURL)
	input.APIKey = strings.TrimSpace(input.APIKey)

	if input.TenantID == 0 ||
		input.CreatedBy == 0 ||
		input.Name == "" ||
		input.APIKey == "" ||
		!validProviderCode(input.ProviderCode) ||
		!validBaseURL(input.BaseURL) {
		return nil, ErrInvalidInput
	}

	ciphertext, err := s.cipher.Encrypt(input.TenantID, input.APIKey)
	if err != nil {
		return nil, err
	}

	provider := &ProviderConfig{
		TenantID:         input.TenantID,
		CreatedBy:        input.CreatedBy,
		Name:             input.Name,
		ProviderCode:     input.ProviderCode,
		BaseURL:          strings.TrimRight(input.BaseURL, "/"),
		APIKeyCiphertext: ciphertext,
		Status:           StatusEnabled,
	}

	if err := s.repo.CreateProvider(ctx, provider); err != nil {
		return nil, err
	}

	item := toProviderItem(provider)
	return &item, nil
}

func (s *Service) ListProviders(
	ctx context.Context,
	tenantID uint64,
) ([]ProviderItem, error) {
	if tenantID == 0 {
		return nil, ErrInvalidInput
	}
	return s.repo.ListProviders(ctx, tenantID)
}

func (s *Service) GetProvider(
	ctx context.Context,
	tenantID, providerID uint64,
) (*ProviderItem, error) {
	if tenantID == 0 || providerID == 0 {
		return nil, ErrInvalidInput
	}

	provider, err := s.repo.GetProvider(ctx, tenantID, providerID)
	if err != nil {
		return nil, err
	}

	item := toProviderItem(provider)
	return &item, nil
}

func (s *Service) UpdateProvider(
	ctx context.Context,
	input UpdateProviderInput,
) error {
	if input.TenantID == 0 || input.ID == 0 {
		return ErrInvalidInput
	}

	updates := make(map[string]interface{})

	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if name == "" {
			return ErrInvalidInput
		}
		updates["name"] = name
	}

	if input.BaseURL != nil {
		baseURL := strings.TrimSpace(*input.BaseURL)
		if !validBaseURL(baseURL) {
			return ErrInvalidInput
		}
		updates["base_url"] = strings.TrimRight(baseURL, "/")
	}

	if input.Status != nil {
		if *input.Status != StatusEnabled &&
			*input.Status != StatusDisabled {
			return ErrInvalidInput
		}
		updates["status"] = *input.Status
	}

	if input.APIKey != nil {
		apiKey := strings.TrimSpace(*input.APIKey)
		if apiKey == "" {
			return ErrInvalidInput
		}

		ciphertext, err := s.cipher.Encrypt(input.TenantID, apiKey)
		if err != nil {
			return err
		}
		updates["api_key_ciphertext"] = ciphertext
	}

	if len(updates) == 0 {
		return ErrInvalidInput
	}

	return s.repo.UpdateProvider(
		ctx,
		input.TenantID,
		input.ID,
		updates,
	)
}

func (s *Service) DeleteProvider(
	ctx context.Context,
	tenantID, providerID uint64,
) error {
	if tenantID == 0 || providerID == 0 {
		return ErrInvalidInput
	}
	return s.repo.DeleteProvider(ctx, tenantID, providerID)
}

// GetDecryptedProviderKey 供后续模型运行时内部使用。
// 不要在普通 HTTP 查询接口中调用并返回结果。
func (s *Service) GetDecryptedProviderKey(
	ctx context.Context,
	tenantID, providerID uint64,
) (string, *ProviderConfig, error) {
	if tenantID == 0 || providerID == 0 {
		return "", nil, ErrInvalidInput
	}

	provider, err := s.repo.GetProvider(ctx, tenantID, providerID)
	if err != nil {
		return "", nil, err
	}

	if provider.Status != StatusEnabled {
		return "", nil, ErrInvalidProvider
	}

	apiKey, err := s.cipher.Decrypt(
		tenantID,
		provider.APIKeyCiphertext,
	)
	if err != nil {
		return "", nil, err
	}

	return apiKey, provider, nil
}

// ---------------- Model ----------------

func (s *Service) CreateModel(
	ctx context.Context,
	input CreateModelInput,
) (*Model, error) {
	input.ModelCode = strings.TrimSpace(input.ModelCode)
	input.ModelName = strings.TrimSpace(input.ModelName)
	input.ModelType = strings.TrimSpace(input.ModelType)

	if input.TenantID == 0 ||
		input.ProviderID == 0 ||
		input.ModelCode == "" ||
		input.ModelName == "" ||
		!validModelType(input.ModelType) {
		return nil, ErrInvalidInput
	}

	if len(input.Parameters) > 0 && !json.Valid(input.Parameters) {
		return nil, ErrInvalidInput
	}

	model := &Model{
		TenantID:        input.TenantID,
		ProviderID:      input.ProviderID,
		ModelCode:       input.ModelCode,
		ModelName:       input.ModelName,
		ModelType:       input.ModelType,
		ContextWindow:   input.ContextWindow,
		MaxOutputTokens: input.MaxOutputTokens,
		SupportsStream:  input.SupportsStream,
		Parameters:      input.Parameters,
		IsDefault:       input.IsDefault,
		Status:          StatusEnabled,
	}

	if err := s.repo.CreateModel(ctx, model); err != nil {
		return nil, err
	}

	return model, nil
}

func (s *Service) ListModels(
	ctx context.Context,
	tenantID uint64,
	modelType string,
) ([]Model, error) {
	if tenantID == 0 {
		return nil, ErrInvalidInput
	}

	modelType = strings.TrimSpace(modelType)
	if modelType != "" && !validModelType(modelType) {
		return nil, ErrInvalidModelType
	}

	return s.repo.ListModels(ctx, tenantID, modelType)
}

func (s *Service) GetModel(
	ctx context.Context,
	tenantID, modelID uint64,
) (*Model, error) {
	if tenantID == 0 || modelID == 0 {
		return nil, ErrInvalidInput
	}
	return s.repo.GetModel(ctx, tenantID, modelID)
}

func (s *Service) GetDefaultModel(
	ctx context.Context,
	tenantID uint64,
	modelType string,
) (*Model, error) {
	if tenantID == 0 || !validModelType(modelType) {
		return nil, ErrInvalidInput
	}
	return s.repo.GetDefaultModel(ctx, tenantID, modelType)
}

func (s *Service) UpdateModel(
	ctx context.Context,
	input UpdateModelInput,
) error {
	if input.TenantID == 0 || input.ID == 0 {
		return ErrInvalidInput
	}

	updates := make(map[string]interface{})

	if input.ProviderID != nil {
		if *input.ProviderID == 0 {
			return ErrInvalidInput
		}
		updates["provider_id"] = *input.ProviderID
	}

	if input.ModelName != nil {
		name := strings.TrimSpace(*input.ModelName)
		if name == "" {
			return ErrInvalidInput
		}
		updates["model_name"] = name
	}

	if input.ModelType != nil {
		modelType := strings.TrimSpace(*input.ModelType)
		if !validModelType(modelType) {
			return ErrInvalidModelType
		}
		updates["model_type"] = modelType
	}

	if input.ContextWindow != nil {
		updates["context_window"] = *input.ContextWindow
	}

	if input.MaxOutputTokens != nil {
		updates["max_output_tokens"] = *input.MaxOutputTokens
	}

	if input.SupportsStream != nil {
		updates["supports_stream"] = *input.SupportsStream
	}

	if input.Parameters != nil {
		if len(*input.Parameters) > 0 &&
			!json.Valid(*input.Parameters) {
			return ErrInvalidInput
		}
		updates["parameters"] = *input.Parameters
	}

	if input.IsDefault != nil {
		updates["is_default"] = *input.IsDefault
	}

	if input.Status != nil {
		if *input.Status != StatusEnabled &&
			*input.Status != StatusDisabled {
			return ErrInvalidInput
		}
		updates["status"] = *input.Status
	}

	if len(updates) == 0 {
		return ErrInvalidInput
	}

	return s.repo.UpdateModel(ctx, input.TenantID, input.ID, updates)
}

func (s *Service) DeleteModel(
	ctx context.Context,
	tenantID, modelID uint64,
) error {
	if tenantID == 0 || modelID == 0 {
		return ErrInvalidInput
	}
	return s.repo.DeleteModel(ctx, tenantID, modelID)
}
