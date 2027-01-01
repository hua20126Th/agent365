package agent

import (
	"agent-365/backend/internal/knowledge"
	"agent-365/backend/internal/mcp"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"agent-365/backend/internal/modelcenter"

	"gorm.io/gorm"
)

var (
	ErrInvalidInput         = errors.New("agent 参数无效")
	ErrInvalidModel         = errors.New("agent 必须绑定当前租户下启用的 Chat 模型")
	ErrInvalidKnowledgeBase = errors.New("知识库不存在、未启用或不属于当前租户")
	ErrInvalidMCPTool       = errors.New("MCP Server 或 Tool 不存在、未启用、未连接或不属于当前租户")
	ErrInvalidContextConfig = errors.New("Agent 上下文配置无效")
	ErrInvalidHarnessConfig = errors.New("Agent Harness 配置无效")
)

const defaultSystemPrompt = "你是一个专业、可靠的企业级 AI 助手。请根据用户提供的信息完成任务；当信息不足时明确说明，不要编造事实。"

type Service struct {
	repo          *Repository
	modelService  *modelcenter.Service
	knowledgeRepo *knowledge.Repository
	mcpRepo       *mcp.Repository
}

func NewService(
	repo *Repository,
	modelService *modelcenter.Service,
	knowledgeRepo *knowledge.Repository,
	mcpRepo *mcp.Repository,
) *Service {
	return &Service{
		repo:          repo,
		modelService:  modelService,
		knowledgeRepo: knowledgeRepo,
		mcpRepo:       mcpRepo,
	}
}

// CreateAgentInput 创建 Agent 的业务输入。
type CreateAgentInput struct {
	TenantID       uint64
	CreatedBy      uint64
	Name           string
	Description    string
	Avatar         string
	ModelID        uint64
	SystemPrompt   string
	Temperature    float64
	MaxTokens      uint32
	MaxIterations  uint16
	TimeoutSeconds uint32
}

// UpdateAgentInput 更新 Agent 基础信息。
type UpdateAgentInput struct {
	TenantID    uint64
	ID          uint64
	UpdatedBy   uint64
	Name        *string
	Description *string
	Avatar      *string
	Status      *AgentStatus
}

// AgentDraftConfig Agent 当前草稿配置。
type AgentDraftConfig struct {
	VersionID      uint64  `json:"version_id"`
	ModelID        uint64  `json:"model_id"`
	SystemPrompt   string  `json:"system_prompt"`
	Temperature    float64 `json:"temperature"`
	MaxTokens      uint32  `json:"max_tokens"`
	MaxIterations  uint16  `json:"max_iterations"`
	TimeoutSeconds uint32  `json:"timeout_seconds"`
}

// AgentDraftCapabilities 当前 Agent 草稿版本的完整能力配置。
type AgentDraftCapabilities struct {
	VersionID      uint64                       `json:"version_id"`
	Model          *AgentDraftConfig            `json:"model"`
	KnowledgeBases *AgentDraftKnowledgeBindings `json:"knowledge_bases"`
	Tools          *AgentDraftToolBindings      `json:"tools"`
}

// UpdateAgentDraftConfigInput 更新 Agent 草稿配置的输入。
type UpdateAgentDraftConfigInput struct {
	TenantID       uint64
	AgentID        uint64
	ModelID        uint64
	SystemPrompt   string
	Temperature    float64
	MaxTokens      uint32
	MaxIterations  uint16
	TimeoutSeconds uint32
}

// validateModel 检查 Agent 绑定的模型。
func (s *Service) validateModel(
	ctx context.Context,
	tenantID uint64,
	modelID uint64,
) error {
	if s.modelService == nil || tenantID == 0 || modelID == 0 {
		return ErrInvalidModel
	}

	model, err := s.modelService.GetModel(ctx, tenantID, modelID)
	if err != nil {
		return err
	}

	if model == nil ||
		model.ModelType != modelcenter.ModelTypeChat ||
		model.Status != modelcenter.StatusEnabled {
		return ErrInvalidModel
	}

	return nil
}

// CreateAgent 创建 Agent，并同时创建初始草稿版本。
func (s *Service) CreateAgent(
	ctx context.Context,
	input CreateAgentInput,
) (*Agent, *AgentVersion, error) {
	// 1. 基础字段清理
	input.Name = strings.TrimSpace(input.Name)
	input.Description = strings.TrimSpace(input.Description)
	input.Avatar = strings.TrimSpace(input.Avatar)
	input.SystemPrompt = strings.TrimSpace(input.SystemPrompt)

	// 2. 基础参数校验
	if input.TenantID == 0 ||
		input.CreatedBy == 0 ||
		input.ModelID == 0 ||
		input.Name == "" ||
		utf8.RuneCountInString(input.Name) > 150 ||
		utf8.RuneCountInString(input.Description) > 1000 ||
		utf8.RuneCountInString(input.Avatar) > 500 {
		return nil, nil, ErrInvalidInput
	}

	// 3. 校验模型是否属于当前租户且处于启用状态
	if err := s.validateModel(ctx, input.TenantID, input.ModelID); err != nil {
		return nil, nil, err
	}

	// 4. 设置基础配置默认值
	if input.SystemPrompt == "" {
		input.SystemPrompt = defaultSystemPrompt
	}

	if input.Temperature == 0 {
		input.Temperature = 0.70
	}

	if input.MaxTokens == 0 {
		input.MaxTokens = 4096
	}

	if input.MaxIterations == 0 {
		input.MaxIterations = 8
	}

	if input.TimeoutSeconds == 0 {
		input.TimeoutSeconds = 120
	}

	// 5. 基础配置校验
	if input.Temperature < 0 ||
		input.Temperature > 2 ||
		input.MaxTokens == 0 ||
		input.MaxIterations == 0 ||
		input.TimeoutSeconds == 0 {
		return nil, nil, ErrInvalidInput
	}

	// 6. 初始化完整 Harness 配置
	// 默认值：
	// max_iterations: 8
	// timeout_seconds: 120
	// max_tokens: 4096
	// max_tool_calls: 20
	// tool_call_policy: bound_only
	harnessConfig := DefaultAgentHarnessConfig()

	// 使用创建请求中的基础配置覆盖对应默认值
	harnessConfig.MaxIterations = input.MaxIterations
	harnessConfig.TimeoutSeconds = input.TimeoutSeconds
	harnessConfig.MaxTokens = input.MaxTokens

	// 7. 构建 Agent Version 配置快照
	configSnapshot, err := json.Marshal(map[string]interface{}{
		"harness": harnessConfig,
	})
	if err != nil {
		return nil, nil, err
	}

	// 8. 创建 Agent 主记录
	agent := &Agent{
		TenantID:    input.TenantID,
		Name:        input.Name,
		Description: input.Description,
		Avatar:      input.Avatar,
		Status:      AgentStatusEnabled,
		CreatedBy:   input.CreatedBy,
		UpdatedBy:   input.CreatedBy,
	}

	// 9. 创建初始 Draft Version
	draft := &AgentVersion{
		TenantID:       input.TenantID,
		ModelID:        input.ModelID,
		SystemPrompt:   input.SystemPrompt,
		Temperature:    input.Temperature,
		MaxTokens:      input.MaxTokens,
		MaxIterations:  input.MaxIterations,
		TimeoutSeconds: input.TimeoutSeconds,
		ConfigSnapshot: configSnapshot,
		Status:         AgentVersionStatusDraft,
		CreatedBy:      input.CreatedBy,
	}

	// 10. 在 Repository 事务中创建 Agent 和初始版本
	if err := s.repo.CreateWithDraft(ctx, agent, draft); err != nil {
		return nil, nil, err
	}

	return agent, draft, nil
}

// GetAgent 查询单个 Agent。
func (s *Service) GetAgent(
	ctx context.Context,
	tenantID uint64,
	agentID uint64,
) (*Agent, error) {
	if tenantID == 0 || agentID == 0 {
		return nil, ErrInvalidInput
	}

	return s.repo.GetByID(ctx, tenantID, agentID)
}

// ListAgents 查询 Agent 列表。
func (s *Service) ListAgents(
	ctx context.Context,
	filter AgentListFilter,
) (*AgentListResult, error) {
	if filter.TenantID == 0 {
		return nil, ErrInvalidInput
	}

	if filter.Page <= 0 {
		filter.Page = 1
	}

	if filter.PageSize <= 0 {
		filter.PageSize = 20
	}

	if filter.PageSize > 100 {
		filter.PageSize = 100
	}

	filter.Keyword = strings.TrimSpace(filter.Keyword)

	return s.repo.List(ctx, filter)
}

// UpdateAgent 更新 Agent 基础信息。
func (s *Service) UpdateAgent(
	ctx context.Context,
	input UpdateAgentInput,
) error {
	if input.TenantID == 0 ||
		input.ID == 0 ||
		input.UpdatedBy == 0 {
		return ErrInvalidInput
	}

	updates := make(map[string]interface{})

	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if name == "" || utf8.RuneCountInString(name) > 150 {
			return ErrInvalidInput
		}
		updates["name"] = name
	}

	if input.Description != nil {
		description := strings.TrimSpace(*input.Description)
		if utf8.RuneCountInString(description) > 1000 {
			return ErrInvalidInput
		}
		updates["description"] = description
	}

	if input.Avatar != nil {
		avatar := strings.TrimSpace(*input.Avatar)
		if utf8.RuneCountInString(avatar) > 500 {
			return ErrInvalidInput
		}
		updates["avatar"] = avatar
	}

	if input.Status != nil {
		if *input.Status != AgentStatusEnabled &&
			*input.Status != AgentStatusDisabled {
			return ErrInvalidInput
		}
		updates["status"] = *input.Status
	}

	if len(updates) == 0 {
		return ErrInvalidInput
	}

	updates["updated_by"] = input.UpdatedBy

	return s.repo.Update(
		ctx,
		input.TenantID,
		input.ID,
		updates,
	)
}

// DeleteAgent 软删除 Agent。
func (s *Service) DeleteAgent(
	ctx context.Context,
	tenantID uint64,
	agentID uint64,
) error {
	if tenantID == 0 || agentID == 0 {
		return ErrInvalidInput
	}

	return s.repo.SoftDelete(ctx, tenantID, agentID)
}

// GetDraftConfig 获取 Agent 当前草稿配置。
func (s *Service) GetDraftConfig(
	ctx context.Context,
	tenantID uint64,
	agentID uint64,
) (*AgentDraftConfig, error) {
	if tenantID == 0 || agentID == 0 {
		return nil, ErrInvalidInput
	}

	version, err := s.repo.GetDraftVersion(
		ctx,
		tenantID,
		agentID,
	)
	if err != nil {
		return nil, err
	}

	return &AgentDraftConfig{
		VersionID:      version.ID,
		ModelID:        version.ModelID,
		SystemPrompt:   version.SystemPrompt,
		Temperature:    version.Temperature,
		MaxTokens:      version.MaxTokens,
		MaxIterations:  version.MaxIterations,
		TimeoutSeconds: version.TimeoutSeconds,
	}, nil
}

func (s *Service) UpdateDraftConfig(
	ctx context.Context,
	input UpdateAgentDraftConfigInput,
) (*AgentDraftConfig, error) {
	if input.TenantID == 0 || input.AgentID == 0 || input.ModelID == 0 {
		return nil, ErrInvalidInput
	}

	input.SystemPrompt = strings.TrimSpace(input.SystemPrompt)

	if input.SystemPrompt == "" ||
		utf8.RuneCountInString(input.SystemPrompt) > 20000 ||
		input.Temperature < 0 ||
		input.Temperature > 2 ||
		input.MaxTokens == 0 ||
		input.MaxIterations == 0 ||
		input.TimeoutSeconds == 0 {
		return nil, ErrInvalidInput
	}

	// 1. 校验模型归属、启用状态。
	if err := s.validateModel(ctx, input.TenantID, input.ModelID); err != nil {
		return nil, err
	}

	model, err := s.modelService.GetModel(ctx, input.TenantID, input.ModelID)
	if err != nil {
		return nil, err
	}

	if model.MaxOutputTokens > 0 &&
		input.MaxTokens > model.MaxOutputTokens {
		return nil, ErrInvalidInput
	}

	// 2. 读取当前 Draft 中已有的 Prompt 变量定义。
	// 后续只更新 prompt.template，不会覆盖 prompt.variables。
	version, err := s.repo.GetDraftVersion(
		ctx,
		input.TenantID,
		input.AgentID,
	)
	if err != nil {
		return nil, err
	}

	promptConfig := AgentPromptConfig{
		Template:  input.SystemPrompt,
		Variables: []AgentPromptVariable{},
	}

	if len(version.ConfigSnapshot) > 0 {
		var snapshot map[string]json.RawMessage
		if err := json.Unmarshal(version.ConfigSnapshot, &snapshot); err != nil {
			return nil, err
		}

		if rawPrompt, exists := snapshot["prompt"]; exists &&
			len(rawPrompt) > 0 {
			if err := json.Unmarshal(rawPrompt, &promptConfig); err != nil {
				return nil, err
			}
		}
	}

	// 兼容旧配置：SystemPrompt 始终是本次更新的模板来源。
	promptConfig.Template = input.SystemPrompt
	if promptConfig.Variables == nil {
		promptConfig.Variables = []AgentPromptVariable{}
	}

	// 3. Harness 使用完整节点替换。
	harness := map[string]interface{}{
		"max_iterations":  input.MaxIterations,
		"timeout_seconds": input.TimeoutSeconds,
		"max_tokens":      input.MaxTokens,
	}

	// 4. Prompt 只更新 template，保留最新 variables。
	snapshotSections := map[string]interface{}{
		"harness": harness,
	}

	snapshotSectionFields := map[string]map[string]interface{}{
		"prompt": {
			"template": promptConfig.Template,
		},
	}

	// 5. 数据库业务字段与 Snapshot 在同一事务更新。
	updates := map[string]interface{}{
		"model_id":        input.ModelID,
		"system_prompt":   input.SystemPrompt,
		"temperature":     input.Temperature,
		"max_tokens":      input.MaxTokens,
		"max_iterations":  input.MaxIterations,
		"timeout_seconds": input.TimeoutSeconds,
	}

	updatedVersion, err := s.repo.UpdateDraftVersionSnapshotSections(
		ctx,
		input.TenantID,
		input.AgentID,
		snapshotSections,
		snapshotSectionFields,
		updates,
	)
	if err != nil {
		return nil, err
	}

	return &AgentDraftConfig{
		VersionID:      updatedVersion.ID,
		ModelID:        updatedVersion.ModelID,
		SystemPrompt:   updatedVersion.SystemPrompt,
		Temperature:    updatedVersion.Temperature,
		MaxTokens:      updatedVersion.MaxTokens,
		MaxIterations:  updatedVersion.MaxIterations,
		TimeoutSeconds: updatedVersion.TimeoutSeconds,
	}, nil
}

// AgentDraftPrompt Agent 当前 Draft 的 Prompt 配置。
type AgentDraftPrompt struct {
	VersionID uint64                `json:"version_id"`
	Template  string                `json:"template"`
	Variables []AgentPromptVariable `json:"variables"`
}

// UpdateAgentDraftPromptInput 更新 Agent Draft Prompt 的输入。
type UpdateAgentDraftPromptInput struct {
	TenantID  uint64
	AgentID   uint64
	Template  string
	Variables []AgentPromptVariable
}

var promptVariableNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

var promptVariableReferencePattern = regexp.MustCompile(`\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}`)

// AgentDraftKnowledgeBindings 当前 Agent 草稿版本的知识库绑定。
type AgentDraftKnowledgeBindings struct {
	VersionID        uint64   `json:"version_id"`
	KnowledgeBaseIDs []uint64 `json:"knowledge_base_ids"`
}

// GetDraftKnowledgeBindings 获取当前草稿版本绑定的知识库。
func (s *Service) GetDraftKnowledgeBindings(
	ctx context.Context,
	tenantID uint64,
	agentID uint64,
) (*AgentDraftKnowledgeBindings, error) {
	if tenantID == 0 || agentID == 0 {
		return nil, ErrInvalidInput
	}

	bindings, err := s.repo.ListKnowledgeBindings(
		ctx,
		tenantID,
		agentID,
	)
	if err != nil {
		return nil, err
	}

	result := &AgentDraftKnowledgeBindings{
		KnowledgeBaseIDs: make([]uint64, 0, len(bindings)),
	}

	if len(bindings) > 0 {
		result.VersionID = bindings[0].VersionID
		for _, binding := range bindings {
			result.KnowledgeBaseIDs = append(
				result.KnowledgeBaseIDs,
				binding.KnowledgeBaseID,
			)
		}
	} else {
		version, err := s.repo.GetDraftVersion(
			ctx,
			tenantID,
			agentID,
		)
		if err != nil {
			return nil, err
		}
		result.VersionID = version.ID
	}

	return result, nil
}

// ReplaceDraftKnowledgeBindings 替换当前草稿版本的知识库绑定。
func (s *Service) ReplaceDraftKnowledgeBindings(
	ctx context.Context,
	tenantID uint64,
	agentID uint64,
	knowledgeBaseIDs []uint64,
) (*AgentDraftKnowledgeBindings, error) {
	if tenantID == 0 || agentID == 0 {
		return nil, ErrInvalidInput
	}

	if s.knowledgeRepo == nil {
		return nil, errors.New("knowledge repository 未初始化")
	}

	// 去重，避免重复查询和重复绑定。
	uniqueIDs := make([]uint64, 0, len(knowledgeBaseIDs))
	seen := make(map[uint64]struct{}, len(knowledgeBaseIDs))

	for _, id := range knowledgeBaseIDs {
		if id == 0 {
			return nil, ErrInvalidInput
		}

		if _, exists := seen[id]; exists {
			continue
		}

		seen[id] = struct{}{}
		uniqueIDs = append(uniqueIDs, id)
	}

	// 校验知识库租户归属、存在性和启用状态。
	for _, id := range uniqueIDs {
		kb, err := s.knowledgeRepo.GetByID(
			ctx,
			tenantID,
			id,
		)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, ErrInvalidKnowledgeBase
			}
			return nil, err
		}

		if kb == nil || kb.Status != 1 {
			return nil, ErrInvalidKnowledgeBase
		}
	}

	// 整体替换当前 Draft 的绑定。
	if err := s.repo.ReplaceKnowledgeBindings(
		ctx,
		tenantID,
		agentID,
		uniqueIDs,
	); err != nil {
		return nil, err
	}

	return s.GetDraftKnowledgeBindings(
		ctx,
		tenantID,
		agentID,
	)
}

// AgentDraftToolBindingInput Agent 草稿版本 MCP 工具绑定输入。
type AgentDraftToolBindingInput struct {
	ServerID   uint64          `json:"server_id"`
	ToolID     uint64          `json:"tool_id"`
	ToolPolicy json.RawMessage `json:"tool_policy"`
	IsEnabled  *bool           `json:"is_enabled"`
}

// AgentDraftToolBindingItem Agent 草稿版本 MCP 工具绑定信息。
type AgentDraftToolBindingItem struct {
	ServerID   uint64          `json:"server_id"`
	ToolID     uint64          `json:"tool_id"`
	ToolName   string          `json:"tool_name"`
	ToolPolicy json.RawMessage `json:"tool_policy"`
	IsEnabled  bool            `json:"is_enabled"`
}

// AgentDraftToolBindings Agent 当前草稿版本的 MCP 工具绑定。
type AgentDraftToolBindings struct {
	VersionID uint64                      `json:"version_id"`
	Bindings  []AgentDraftToolBindingItem `json:"bindings"`
}

// GetDraftToolBindings 获取 Agent 当前草稿版本绑定的 MCP 工具。
func (s *Service) GetDraftToolBindings(
	ctx context.Context,
	tenantID uint64,
	agentID uint64,
) (*AgentDraftToolBindings, error) {
	if tenantID == 0 || agentID == 0 {
		return nil, ErrInvalidInput
	}

	bindings, err := s.repo.ListToolBindings(
		ctx,
		tenantID,
		agentID,
	)
	if err != nil {
		return nil, err
	}

	result := &AgentDraftToolBindings{
		Bindings: make([]AgentDraftToolBindingItem, 0, len(bindings)),
	}

	if len(bindings) > 0 {
		result.VersionID = bindings[0].VersionID

		for _, binding := range bindings {
			result.Bindings = append(
				result.Bindings,
				AgentDraftToolBindingItem{
					ServerID:   binding.ServerID,
					ToolID:     binding.ToolID,
					ToolName:   binding.ToolName,
					ToolPolicy: json.RawMessage(binding.ToolPolicy),
					IsEnabled:  binding.IsEnabled,
				},
			)
		}
	} else {
		version, err := s.repo.GetDraftVersion(
			ctx,
			tenantID,
			agentID,
		)
		if err != nil {
			return nil, err
		}

		result.VersionID = version.ID
	}

	return result, nil
}

// GetDraftCapabilities 获取 Agent 当前草稿版本的完整能力配置。
func (s *Service) GetDraftCapabilities(
	ctx context.Context,
	tenantID uint64,
	agentID uint64,
) (*AgentDraftCapabilities, error) {
	if tenantID == 0 || agentID == 0 {
		return nil, ErrInvalidInput
	}

	// 读取模型及基础配置。
	modelConfig, err := s.GetDraftConfig(ctx, tenantID, agentID)
	if err != nil {
		return nil, err
	}

	// 读取知识库绑定。
	knowledgeBindings, err := s.GetDraftKnowledgeBindings(
		ctx,
		tenantID,
		agentID,
	)
	if err != nil {
		return nil, err
	}

	// 读取 MCP 工具绑定。
	toolBindings, err := s.GetDraftToolBindings(
		ctx,
		tenantID,
		agentID,
	)
	if err != nil {
		return nil, err
	}

	// 确保三个模块读取的是同一个草稿版本。
	versionID := modelConfig.VersionID

	if knowledgeBindings.VersionID != versionID ||
		toolBindings.VersionID != versionID {
		return nil, errors.New("Agent 草稿版本配置不一致，请重试")
	}

	return &AgentDraftCapabilities{
		VersionID:      versionID,
		Model:          modelConfig,
		KnowledgeBases: knowledgeBindings,
		Tools:          toolBindings,
	}, nil
}

// ReplaceDraftToolBindings 整体替换 Agent 当前草稿版本的 MCP 工具绑定。
func (s *Service) ReplaceDraftToolBindings(
	ctx context.Context,
	tenantID uint64,
	agentID uint64,
	inputs []AgentDraftToolBindingInput,
) (*AgentDraftToolBindings, error) {
	if tenantID == 0 || agentID == 0 {
		return nil, ErrInvalidInput
	}

	if s.mcpRepo == nil {
		return nil, errors.New("MCP repository 未初始化")
	}

	// 1. 去重，并检查基础参数。
	uniqueInputs := make([]AgentDraftToolBindingInput, 0, len(inputs))
	seen := make(map[uint64]struct{}, len(inputs))

	for _, input := range inputs {
		if input.ServerID == 0 || input.ToolID == 0 {
			return nil, ErrInvalidInput
		}

		if len(input.ToolPolicy) > 0 &&
			!json.Valid(input.ToolPolicy) {
			return nil, ErrInvalidInput
		}

		if _, exists := seen[input.ToolID]; exists {
			continue
		}

		seen[input.ToolID] = struct{}{}
		uniqueInputs = append(uniqueInputs, input)
	}

	// 2. 校验 MCP Server 和 Tool。
	bindings := make([]AgentVersionToolBinding, 0, len(uniqueInputs))

	for _, input := range uniqueInputs {
		server, err := s.mcpRepo.GetServer(
			ctx,
			tenantID,
			input.ServerID,
		)
		if err != nil {
			if errors.Is(err, mcp.ErrServerNotFound) {
				return nil, ErrInvalidMCPTool
			}
			return nil, err
		}

		if server == nil ||
			server.Status != mcp.ServerStatusEnabled ||
			server.ConnectionStatus != mcp.ConnectionStatusConnected {
			return nil, ErrInvalidMCPTool
		}

		tool, err := s.mcpRepo.GetTool(
			ctx,
			tenantID,
			input.ServerID,
			input.ToolID,
		)
		if err != nil {
			if errors.Is(err, mcp.ErrToolNotFound) {
				return nil, ErrInvalidMCPTool
			}
			return nil, err
		}

		if tool == nil ||
			!tool.IsEnabled ||
			strings.TrimSpace(tool.ToolName) == "" {
			return nil, ErrInvalidMCPTool
		}

		// Agent 层默认允许使用该工具。
		// 客户端显式传 false 时，保留禁用状态。
		isEnabled := true
		if input.IsEnabled != nil {
			isEnabled = *input.IsEnabled
		}

		bindings = append(bindings, AgentVersionToolBinding{
			ServerID:   server.ID,
			ToolID:     tool.ID,
			ToolName:   tool.ToolName,
			ToolPolicy: []byte(input.ToolPolicy),
			IsEnabled:  isEnabled,
		})
	}

	// 3. 整体替换当前 Draft 的绑定。
	if err := s.repo.ReplaceToolBindings(
		ctx,
		tenantID,
		agentID,
		bindings,
	); err != nil {
		return nil, err
	}

	// 4. 重新读取并返回数据库中的实际绑定。
	return s.GetDraftToolBindings(
		ctx,
		tenantID,
		agentID,
	)
}

// validatePromptVariableName 校验 Prompt 变量名称。
func validatePromptVariableName(name string) bool {
	return promptVariableNamePattern.MatchString(name)
}

// validatePromptVariableDefaultValue 校验变量默认值与声明类型是否一致。
func validatePromptVariableDefaultValue(
	variable AgentPromptVariable,
) error {
	if variable.DefaultValue == nil {
		return nil
	}

	// 必填变量不允许同时配置默认值。
	if variable.Required {
		return ErrInvalidInput
	}

	valueJSON, err := json.Marshal(variable.DefaultValue)
	if err != nil {
		return ErrInvalidInput
	}

	var value interface{}
	if err := json.Unmarshal(valueJSON, &value); err != nil {
		return ErrInvalidInput
	}

	switch variable.Type {
	case AgentPromptVariableTypeString:
		if _, ok := value.(string); !ok {
			return ErrInvalidInput
		}

	case AgentPromptVariableTypeNumber:
		if _, ok := value.(float64); !ok {
			return ErrInvalidInput
		}

	case AgentPromptVariableTypeBoolean:
		if _, ok := value.(bool); !ok {
			return ErrInvalidInput
		}

	default:
		return ErrInvalidInput
	}

	return nil
}

// validatePromptConfig 校验 Prompt 模板和变量定义。
func validatePromptConfig(config *AgentPromptConfig) error {
	if config == nil {
		return ErrInvalidInput
	}

	config.Template = strings.TrimSpace(config.Template)

	if config.Template == "" ||
		utf8.RuneCountInString(config.Template) > 20000 {
		return ErrInvalidInput
	}

	if config.Variables == nil {
		config.Variables = []AgentPromptVariable{}
	}

	variableMap := make(map[string]AgentPromptVariable, len(config.Variables))

	// 1. 校验变量定义。
	for i := range config.Variables {
		variable := &config.Variables[i]

		variable.Name = strings.TrimSpace(variable.Name)
		variable.Description = strings.TrimSpace(variable.Description)

		if !validatePromptVariableName(variable.Name) {
			return ErrInvalidInput
		}

		if _, exists := variableMap[variable.Name]; exists {
			return ErrInvalidInput
		}

		switch variable.Type {
		case AgentPromptVariableTypeString,
			AgentPromptVariableTypeNumber,
			AgentPromptVariableTypeBoolean:
		default:
			return ErrInvalidInput
		}

		switch variable.Source {
		case AgentPromptVariableSourceSystem,
			AgentPromptVariableSourceInput:
		default:
			return ErrInvalidInput
		}

		if err := validatePromptVariableDefaultValue(*variable); err != nil {
			return err
		}

		variableMap[variable.Name] = *variable
	}

	// 2. 提取模板中实际引用的变量。
	matches := promptVariableReferencePattern.FindAllStringSubmatch(
		config.Template,
		-1,
	)

	referencedVariables := make(map[string]struct{}, len(matches))

	for _, match := range matches {
		if len(match) != 2 {
			return ErrInvalidInput
		}

		name := match[1]

		if _, exists := variableMap[name]; !exists {
			// 模板引用了未定义的变量。
			return ErrInvalidInput
		}

		referencedVariables[name] = struct{}{}
	}

	// 3. 检查是否存在格式错误或未闭合的变量标记。
	remainingTemplate := promptVariableReferencePattern.ReplaceAllString(
		config.Template,
		"",
	)

	if strings.Contains(remainingTemplate, "{{") ||
		strings.Contains(remainingTemplate, "}}") {
		return ErrInvalidInput
	}

	// 4. 不允许定义模板中没有使用的变量。
	for name := range variableMap {
		if _, exists := referencedVariables[name]; !exists {
			return ErrInvalidInput
		}
	}

	return nil
}

// GetDraftPrompt 获取 Agent 当前 Draft 的 Prompt 配置。
func (s *Service) GetDraftPrompt(
	ctx context.Context,
	tenantID uint64,
	agentID uint64,
) (*AgentDraftPrompt, error) {
	if tenantID == 0 || agentID == 0 {
		return nil, ErrInvalidInput
	}

	version, err := s.repo.GetDraftVersion(ctx, tenantID, agentID)
	if err != nil {
		return nil, err
	}

	config := AgentPromptConfig{
		Template:  version.SystemPrompt,
		Variables: []AgentPromptVariable{},
	}

	if len(version.ConfigSnapshot) > 0 {
		var snapshot map[string]json.RawMessage

		if err := json.Unmarshal(version.ConfigSnapshot, &snapshot); err != nil {
			return nil, err
		}

		if rawPrompt, exists := snapshot["prompt"]; exists &&
			len(rawPrompt) > 0 {
			if err := json.Unmarshal(rawPrompt, &config); err != nil {
				return nil, err
			}
		}
	}

	// 兼容尚未初始化 prompt 节点的旧版本。
	if config.Template == "" {
		config.Template = version.SystemPrompt
	}

	if config.Variables == nil {
		config.Variables = []AgentPromptVariable{}
	}

	return &AgentDraftPrompt{
		VersionID: version.ID,
		Template:  config.Template,
		Variables: config.Variables,
	}, nil
}

// UpdateDraftPrompt 整体更新 Agent 当前 Draft 的 Prompt 配置。
func (s *Service) UpdateDraftPrompt(
	ctx context.Context,
	input UpdateAgentDraftPromptInput,
) (*AgentDraftPrompt, error) {
	if input.TenantID == 0 || input.AgentID == 0 {
		return nil, ErrInvalidInput
	}

	config := AgentPromptConfig{
		Template:  input.Template,
		Variables: input.Variables,
	}

	if err := validatePromptConfig(&config); err != nil {
		return nil, err
	}

	// 模板、变量和兼容字段在同一个 Repository 事务中更新。
	updatedVersion, err := s.repo.UpdateDraftVersionSnapshotSections(
		ctx,
		input.TenantID,
		input.AgentID,
		map[string]interface{}{
			"prompt": config,
		},
		map[string]map[string]interface{}{},
		map[string]interface{}{
			"system_prompt": config.Template,
		},
	)
	if err != nil {
		return nil, err
	}

	return &AgentDraftPrompt{
		VersionID: updatedVersion.ID,
		Template:  config.Template,
		Variables: config.Variables,
	}, nil
}

// AgentDraftContext Agent 当前 Draft 的上下文配置。
type AgentDraftContext struct {
	VersionID uint64 `json:"version_id"`
	AgentContextConfig
}

// UpdateAgentDraftContextInput 更新 Agent 上下文配置的输入。
type UpdateAgentDraftContextInput struct {
	TenantID uint64
	AgentID  uint64
	Config   AgentContextConfig
}

// validateAgentContextConfig 校验 Agent 上下文配置。
func validateAgentContextConfig(config *AgentContextConfig) error {
	if config == nil {
		return ErrInvalidContextConfig
	}

	// 1. 总上下文预算。
	if config.MaxContextTokens == 0 ||
		config.MaxContextTokens > 200000 {
		return ErrInvalidContextConfig
	}

	// 2. 历史消息配置。
	if config.History.Strategy != "recent" ||
		config.History.MaxMessages == 0 ||
		config.History.MaxMessages > 100 ||
		config.History.MaxTokens == 0 {
		return ErrInvalidContextConfig
	}

	// 3. 知识库检索配置。
	if config.Knowledge.TopK == 0 ||
		config.Knowledge.TopK > 20 ||
		config.Knowledge.ScoreThreshold < 0 ||
		config.Knowledge.ScoreThreshold > 1 ||
		config.Knowledge.MaxContextTokens == 0 {
		return ErrInvalidContextConfig
	}

	// 4. 工具结果配置。
	if config.ToolResults.MaxItems == 0 ||
		config.ToolResults.MaxItems > 50 ||
		config.ToolResults.MaxResultChars == 0 ||
		config.ToolResults.MaxResultChars > 100000 {
		return ErrInvalidContextConfig
	}

	// 5. 历史消息与知识检索预算不能超过总预算。
	// 使用 uint64 避免 uint32 加法溢出。
	fixedBudget := uint64(config.History.MaxTokens) +
		uint64(config.Knowledge.MaxContextTokens)

	if fixedBudget > uint64(config.MaxContextTokens) {
		return ErrInvalidContextConfig
	}

	return nil
}

// GetDraftContext 获取 Agent 当前 Draft 的上下文配置。
func (s *Service) GetDraftContext(
	ctx context.Context,
	tenantID uint64,
	agentID uint64,
) (*AgentDraftContext, error) {
	if tenantID == 0 || agentID == 0 {
		return nil, ErrInvalidInput
	}

	version, err := s.repo.GetDraftVersion(
		ctx,
		tenantID,
		agentID,
	)
	if err != nil {
		return nil, err
	}

	// 默认返回配置，不在 GET 时写入数据库。
	config := DefaultAgentContextConfig()

	if len(version.ConfigSnapshot) > 0 {
		var snapshot map[string]json.RawMessage

		if err := json.Unmarshal(version.ConfigSnapshot, &snapshot); err != nil {
			return nil, err
		}

		if rawContext, exists := snapshot["context"]; exists {
			if len(rawContext) == 0 ||
				string(rawContext) == "null" {
				return nil, ErrInvalidContextConfig
			}

			if err := json.Unmarshal(rawContext, &config); err != nil {
				return nil, ErrInvalidContextConfig
			}
		}
	}

	if err := validateAgentContextConfig(&config); err != nil {
		return nil, err
	}

	return &AgentDraftContext{
		VersionID:          version.ID,
		AgentContextConfig: config,
	}, nil
}

// UpdateDraftContext 更新 Agent 当前 Draft 的上下文配置。
func (s *Service) UpdateDraftContext(
	ctx context.Context,
	input UpdateAgentDraftContextInput,
) (*AgentDraftContext, error) {
	if input.TenantID == 0 || input.AgentID == 0 {
		return nil, ErrInvalidInput
	}

	config := input.Config

	if err := validateAgentContextConfig(&config); err != nil {
		return nil, err
	}

	// 仅完整替换 context 节点。
	// Repository 会在事务中读取最新 Snapshot，
	// 因此不会覆盖 prompt、harness 等其他配置节点。
	updatedVersion, err := s.repo.UpdateDraftVersionSnapshotSections(
		ctx,
		input.TenantID,
		input.AgentID,
		map[string]interface{}{
			"context": config,
		},
		map[string]map[string]interface{}{},
		map[string]interface{}{},
	)
	if err != nil {
		return nil, err
	}

	return &AgentDraftContext{
		VersionID:          updatedVersion.ID,
		AgentContextConfig: config,
	}, nil
}

// AgentDraftHarness Agent 当前草稿版本的 Harness 配置。
type AgentDraftHarness struct {
	VersionID uint64 `json:"version_id"`
	AgentHarnessConfig
}

// UpdateAgentDraftHarnessInput 更新 Agent Harness 的输入。
type UpdateAgentDraftHarnessInput struct {
	TenantID uint64
	AgentID  uint64
	Config   AgentHarnessConfig
}

// validateAgentHarnessConfig 校验 Agent Harness 配置。
func validateAgentHarnessConfig(config *AgentHarnessConfig) error {
	if config == nil {
		return ErrInvalidHarnessConfig
	}

	if config.MaxIterations == 0 || config.MaxIterations > 100 {
		return ErrInvalidHarnessConfig
	}

	if config.TimeoutSeconds == 0 || config.TimeoutSeconds > 3600 {
		return ErrInvalidHarnessConfig
	}

	if config.MaxTokens == 0 {
		return ErrInvalidHarnessConfig
	}

	if config.MaxToolCalls > 1000 {
		return ErrInvalidHarnessConfig
	}

	switch config.ToolCallPolicy {
	case AgentHarnessToolCallPolicyBoundOnly:
	default:
		return ErrInvalidHarnessConfig
	}

	return nil
}

// GetDraftHarness 获取 Agent 当前 Draft 的 Harness 配置。
func (s *Service) GetDraftHarness(
	ctx context.Context,
	tenantID uint64,
	agentID uint64,
) (*AgentDraftHarness, error) {
	if tenantID == 0 || agentID == 0 {
		return nil, ErrInvalidInput
	}

	version, err := s.repo.GetDraftVersion(
		ctx,
		tenantID,
		agentID,
	)
	if err != nil {
		return nil, err
	}

	// 先加载默认配置，兼容历史 Snapshot 中缺少 Harness 字段的情况。
	config := DefaultAgentHarnessConfig()

	if len(version.ConfigSnapshot) > 0 {
		var snapshot map[string]json.RawMessage

		if err := json.Unmarshal(version.ConfigSnapshot, &snapshot); err != nil {
			return nil, err
		}

		if rawHarness, exists := snapshot["harness"]; exists {
			if len(rawHarness) == 0 || string(rawHarness) == "null" {
				return nil, ErrInvalidHarnessConfig
			}

			if err := json.Unmarshal(rawHarness, &config); err != nil {
				return nil, ErrInvalidHarnessConfig
			}
		}
	}

	// 数据库镜像字段是前三个基础配置的权威来源。
	config.MaxIterations = version.MaxIterations
	config.TimeoutSeconds = version.TimeoutSeconds
	config.MaxTokens = version.MaxTokens

	if err := validateAgentHarnessConfig(&config); err != nil {
		return nil, err
	}

	return &AgentDraftHarness{
		VersionID:          version.ID,
		AgentHarnessConfig: config,
	}, nil
}

// UpdateDraftHarness 更新 Agent 当前 Draft 的 Harness 配置。
func (s *Service) UpdateDraftHarness(
	ctx context.Context,
	input UpdateAgentDraftHarnessInput,
) (*AgentDraftHarness, error) {
	if input.TenantID == 0 || input.AgentID == 0 {
		return nil, ErrInvalidInput
	}

	config := input.Config

	if err := validateAgentHarnessConfig(&config); err != nil {
		return nil, err
	}

	// 仅合并 Harness 节点中的指定字段。
	// 不覆盖 Prompt、Context 等其他 Snapshot 节点。
	updatedVersion, err := s.repo.UpdateDraftVersionSnapshotSections(
		ctx,
		input.TenantID,
		input.AgentID,
		map[string]interface{}{},
		map[string]map[string]interface{}{
			"harness": {
				"max_iterations":   config.MaxIterations,
				"timeout_seconds":  config.TimeoutSeconds,
				"max_tokens":       config.MaxTokens,
				"max_tool_calls":   config.MaxToolCalls,
				"tool_call_policy": config.ToolCallPolicy,
			},
		},
		map[string]interface{}{
			"max_iterations":  config.MaxIterations,
			"timeout_seconds": config.TimeoutSeconds,
			"max_tokens":      config.MaxTokens,
		},
	)
	if err != nil {
		return nil, err
	}

	return &AgentDraftHarness{
		VersionID:          updatedVersion.ID,
		AgentHarnessConfig: config,
	}, nil
}
