package agent

import (
	"time"

	"gorm.io/gorm"
)

// AgentStatus 智能体状态。
type AgentStatus uint8

const (
	AgentStatusDisabled AgentStatus = 0
	AgentStatusEnabled  AgentStatus = 1
)

// AgentVersionStatus 智能体版本状态。
type AgentVersionStatus uint8

const (
	AgentVersionStatusDraft     AgentVersionStatus = 0
	AgentVersionStatusPublished AgentVersionStatus = 1
	AgentVersionStatusArchived  AgentVersionStatus = 2
)

// Agent 智能体主体。
//
// 对应数据库表：agents
//
// Agent 保存智能体的基本信息以及当前草稿、最新发布版本指针。
// 具体运行配置保存在 AgentVersion 中。
type Agent struct {
	ID          uint64 `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	TenantID    uint64 `gorm:"column:tenant_id;not null;index" json:"tenant_id"`
	Name        string `gorm:"column:name;size:150;not null" json:"name"`
	Description string `gorm:"column:description;size:1000;not null" json:"description"`
	Avatar      string `gorm:"column:avatar;size:500;not null" json:"avatar"`

	Status AgentStatus `gorm:"column:status;not null" json:"status"`

	CurrentDraftVersionID *uint64 `gorm:"column:current_draft_version_id" json:"current_draft_version_id"`
	PublishedVersionID    *uint64 `gorm:"column:published_version_id" json:"published_version_id"`

	CreatedBy uint64 `gorm:"column:created_by;not null" json:"created_by"`
	UpdatedBy uint64 `gorm:"column:updated_by;not null" json:"updated_by"`

	CreatedAt time.Time      `gorm:"column:created_at;not null" json:"created_at"`
	UpdatedAt time.Time      `gorm:"column:updated_at;not null" json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;index" json:"-"`
}

// TableName 指定 Agent 对应的数据库表。
func (Agent) TableName() string {
	return "agents"
}

// AgentVersion 智能体配置版本。
//
// 对应数据库表：agent_versions
//
// 每个 Agent 初次创建时生成一个 Draft。
// 发布后保留历史版本，不直接覆盖已经发布的版本。
type AgentVersion struct {
	ID       uint64 `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	TenantID uint64 `gorm:"column:tenant_id;not null" json:"tenant_id"`
	AgentID  uint64 `gorm:"column:agent_id;not null" json:"agent_id"`

	// 草稿版本为空，发布版本从 1 开始。
	VersionNo *uint32 `gorm:"column:version_no" json:"version_no"`

	Status AgentVersionStatus `gorm:"column:status;not null" json:"status"`

	// 引用模型中心中的模型 ID。
	ModelID uint64 `gorm:"column:model_id;not null" json:"model_id"`

	SystemPrompt string `gorm:"column:system_prompt;type:longtext;not null" json:"system_prompt"`

	Temperature float64 `gorm:"column:temperature;type:decimal(5,2);not null" json:"temperature"`

	MaxTokens uint32 `gorm:"column:max_tokens;not null" json:"max_tokens"`

	// Harness 最大执行迭代次数。
	MaxIterations uint16 `gorm:"column:max_iterations;not null" json:"max_iterations"`

	// 单次执行最长时间，单位秒。
	TimeoutSeconds uint32 `gorm:"column:timeout_seconds;not null" json:"timeout_seconds"`

	// MySQL JSON 类型。
	// 数据库生成的配置快照在发布阶段使用。
	ConfigSnapshot []byte `gorm:"column:config_snapshot;type:json;not null" json:"config_snapshot"`

	PublishedAt *time.Time `gorm:"column:published_at" json:"published_at"`

	CreatedBy uint64 `gorm:"column:created_by;not null" json:"created_by"`

	CreatedAt time.Time `gorm:"column:created_at;not null" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at;not null" json:"updated_at"`

	// 数据库生成列，仅用于读取，禁止写入。
	DraftAgentID *uint64 `gorm:"column:draft_agent_id;->" json:"-"`
}

// TableName 指定 AgentVersion 对应的数据库表。
func (AgentVersion) TableName() string {
	return "agent_versions"
}

// AgentVersionKnowledgeBinding Agent 版本与知识库的绑定关系。
// 对应数据库表：agent_version_knowledge_bindings。
// 绑定关系属于 AgentVersion，发布后随版本保留。
type AgentVersionKnowledgeBinding struct {
	ID              uint64    `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	TenantID        uint64    `gorm:"column:tenant_id;not null" json:"tenant_id"`
	VersionID       uint64    `gorm:"column:version_id;not null" json:"version_id"`
	KnowledgeBaseID uint64    `gorm:"column:knowledge_base_id;not null" json:"knowledge_base_id"`
	CreatedAt       time.Time `gorm:"column:created_at;not null" json:"created_at"`
}

// TableName 指定知识库绑定关系对应的数据库表。
func (AgentVersionKnowledgeBinding) TableName() string {
	return "agent_version_knowledge_bindings"
}

// AgentVersionToolBinding Agent 版本与 MCP Tool 的绑定关系。
// 绑定关系属于 AgentVersion，发布后随版本保留。
type AgentVersionToolBinding struct {
	ID        uint64 `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	TenantID  uint64 `gorm:"column:tenant_id;not null" json:"tenant_id"`
	VersionID uint64 `gorm:"column:version_id;not null" json:"version_id"`

	ServerID uint64 `gorm:"column:server_id;not null" json:"server_id"`
	ToolID   uint64 `gorm:"column:tool_id;not null" json:"tool_id"`

	ToolName   string `gorm:"column:tool_name;size:150;not null" json:"tool_name"`
	ToolPolicy []byte `gorm:"column:tool_policy;type:json" json:"tool_policy"`

	IsEnabled bool `gorm:"column:is_enabled;not null;default:true" json:"is_enabled"`

	CreatedAt time.Time `gorm:"column:created_at;not null" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at;not null" json:"updated_at"`
}

func (AgentVersionToolBinding) TableName() string {
	return "agent_version_tool_bindings"
}

// AgentPromptVariableSource Prompt 变量来源。
type AgentPromptVariableSource string

const (
	// AgentPromptVariableSourceSystem 由 Runtime 注入的可信系统变量。
	AgentPromptVariableSourceSystem AgentPromptVariableSource = "system"

	// AgentPromptVariableSourceInput 由调用方传入的变量。
	AgentPromptVariableSourceInput AgentPromptVariableSource = "input"
)

// AgentPromptVariableType Prompt 变量类型。
type AgentPromptVariableType string

const (
	AgentPromptVariableTypeString  AgentPromptVariableType = "string"
	AgentPromptVariableTypeNumber  AgentPromptVariableType = "number"
	AgentPromptVariableTypeBoolean AgentPromptVariableType = "boolean"
)

// AgentPromptVariable Prompt 模板变量定义。
type AgentPromptVariable struct {
	Name         string                    `json:"name"`
	Type         AgentPromptVariableType   `json:"type"`
	Description  string                    `json:"description"`
	Required     bool                      `json:"required"`
	DefaultValue interface{}               `json:"default_value"`
	Source       AgentPromptVariableSource `json:"source"`
}

// AgentPromptConfig Agent Prompt 配置。
type AgentPromptConfig struct {
	Template  string                `json:"template"`
	Variables []AgentPromptVariable `json:"variables"`
}

// AgentContextHistoryConfig 对话历史上下文配置。
type AgentContextHistoryConfig struct {
	Strategy    string `json:"strategy"`
	MaxMessages uint16 `json:"max_messages"`
	MaxTokens   uint32 `json:"max_tokens"`
}

// AgentContextKnowledgeConfig 知识库检索上下文配置。
type AgentContextKnowledgeConfig struct {
	Enabled          bool    `json:"enabled"`
	TopK             uint16  `json:"top_k"`
	ScoreThreshold   float64 `json:"score_threshold"`
	MaxContextTokens uint32  `json:"max_context_tokens"`
}

// AgentContextToolResultsConfig 工具结果上下文配置。
type AgentContextToolResultsConfig struct {
	MaxItems       uint16 `json:"max_items"`
	MaxResultChars uint32 `json:"max_result_chars"`
}

// AgentContextConfig Agent 上下文配置。
type AgentContextConfig struct {
	MaxContextTokens uint32                        `json:"max_context_tokens"`
	History          AgentContextHistoryConfig     `json:"history"`
	Knowledge        AgentContextKnowledgeConfig   `json:"knowledge"`
	ToolResults      AgentContextToolResultsConfig `json:"tool_results"`
}

// DefaultAgentContextConfig 返回 Agent 上下文默认配置。
func DefaultAgentContextConfig() AgentContextConfig {
	return AgentContextConfig{
		MaxContextTokens: 16000,
		History: AgentContextHistoryConfig{
			Strategy:    "recent",
			MaxMessages: 20,
			MaxTokens:   6000,
		},
		Knowledge: AgentContextKnowledgeConfig{
			Enabled:          true,
			TopK:             5,
			ScoreThreshold:   0.3,
			MaxContextTokens: 6000,
		},
		ToolResults: AgentContextToolResultsConfig{
			MaxItems:       10,
			MaxResultChars: 12000,
		},
	}
}

// AgentHarnessToolCallPolicy Agent 全局工具调用策略。
type AgentHarnessToolCallPolicy string

const (
	// AgentHarnessToolCallPolicyBoundOnly 仅允许调用当前版本绑定且启用的工具。
	AgentHarnessToolCallPolicyBoundOnly AgentHarnessToolCallPolicy = "bound_only"
)

// AgentHarnessConfig Agent Harness 执行治理配置。
type AgentHarnessConfig struct {
	// 最大执行迭代次数。
	MaxIterations uint16 `json:"max_iterations"`

	// 单次 Execution 最长执行时间，单位秒。
	TimeoutSeconds uint32 `json:"timeout_seconds"`

	// 单次模型输出 Token 上限。
	MaxTokens uint32 `json:"max_tokens"`

	// 单次 Execution 允许的工具调用总次数。
	MaxToolCalls uint16 `json:"max_tool_calls"`

	// Agent 全局工具调用策略。
	ToolCallPolicy AgentHarnessToolCallPolicy `json:"tool_call_policy"`
}

// DefaultAgentHarnessConfig 返回 Agent Harness 默认配置。
func DefaultAgentHarnessConfig() AgentHarnessConfig {
	return AgentHarnessConfig{
		MaxIterations:  8,
		TimeoutSeconds: 120,
		MaxTokens:      4096,
		MaxToolCalls:   20,
		ToolCallPolicy: AgentHarnessToolCallPolicyBoundOnly,
	}
}
